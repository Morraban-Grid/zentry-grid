// Package server builds the HTTP handlers of the gateway.
package server

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/rs/zerolog"

	"github.com/Morraban-Grid/zentry-grid/internal/auth"
	"github.com/Morraban-Grid/zentry-grid/internal/config"
	"github.com/Morraban-Grid/zentry-grid/internal/limit"
	"github.com/Morraban-Grid/zentry-grid/internal/proxy"
	"github.com/Morraban-Grid/zentry-grid/internal/store"
)

// Check reports whether a dependency is reachable.
type Check func(context.Context) error

// Options configures the router.
type Options struct {
	Logger zerolog.Logger
	// Checks are the dependencies that must answer for the service to be ready.
	Checks   map[string]Check
	Users    Users
	Sessions *auth.Sessions
	Tokens   *auth.Tokens
	Routes   []config.Route
	// Metrics records the requests when set.
	Metrics *Metrics
	// GitHub enables GitHub login when set.
	GitHub  *auth.GitHub
	Limiter *limit.Limiter
	// Transport sends the proxied requests. Nil means the default one.
	Transport       http.RoundTripper
	BreakerFailures uint32
	BreakerCooldown time.Duration
}

// New returns the gateway router.
func New(o Options) http.Handler {
	r := chi.NewRouter()
	r.Use(logRequests(o.Logger))
	if o.Metrics != nil {
		r.Use(o.Metrics.record)
	}
	r.Use(middleware.Recoverer)
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	r.Get("/readyz", ready(o))

	h := handlers{log: o.Logger, users: o.Users, sessions: o.Sessions, tokens: o.Tokens, limiter: o.Limiter, github: o.GitHub}
	r.Group(func(r chi.Router) {
		r.Use(h.limitByIP)
		r.Post("/auth/register", h.register)
		r.Post("/auth/login", h.login)
		r.Post("/auth/refresh", h.refresh)
		if o.GitHub != nil {
			r.Get("/auth/github/login", h.githubLogin)
			r.Get("/auth/github/callback", h.githubCallback)
		}
	})
	r.With(h.authenticate, h.limitByUser).Post("/auth/logout", h.logout)
	r.Route("/admin/users/{id}/roles/{role}", func(r chi.Router) {
		r.Use(h.authenticate, h.limitByUser, require(store.RoleAdmin))
		r.Put("/", h.assignRole)
		r.Delete("/", h.removeRole)
	})
	proxyRoutes(r, h, o)
	return r
}

// proxyRoutes registers the configured routes. Routes with the same upstream
// share its circuit breaker.
func proxyRoutes(r chi.Router, h handlers, o Options) {
	transport := o.Transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	breakers := map[string]http.RoundTripper{}
	for _, route := range o.Routes {
		key := route.Upstream.Scheme + "://" + route.Upstream.Host
		if breakers[key] == nil {
			breakers[key] = proxy.NewBreaker(transport, o.BreakerFailures, o.BreakerCooldown)
		}
		forward := proxy.New(route.Upstream, breakers[key], o.Logger)
		guarded := h.authenticate(h.limitByUser(require(route.Role)(identify(forward))))
		r.Handle(route.Prefix, guarded)
		r.Handle(route.Prefix+"/*", guarded)
	}
}

// identify passes the authenticated user on to the proxy.
func identify(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims := claimsFrom(r.Context())
		ctx := proxy.WithIdentity(r.Context(), proxy.Identity{UserID: claims.Subject, Roles: claims.Roles})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func ready(o Options) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		for name, check := range o.Checks {
			if err := check(ctx); err != nil {
				o.Logger.Warn().Err(err).Str("dependency", name).Msg("not ready")
				writeError(w, http.StatusServiceUnavailable, "not ready")
				return
			}
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	}
}

// logRequests logs one line per request. Only the path is recorded: query
// strings and headers can carry credentials.
func logRequests(log zerolog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(ww, r)
			log.Info().
				Str("method", r.Method).
				Str("path", r.URL.Path).
				Int("status", ww.Status()).
				Dur("duration_ms", time.Since(start)).
				Msg("request")
		})
	}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	// The status is already sent, so a write error cannot be reported to the client.
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
