// Package proxy forwards authenticated requests to upstream services.
package proxy

import (
	"context"
	"errors"
	"net/http"
	"net/http/httputil"
	"net/url"
	"slices"
	"strings"

	"github.com/rs/zerolog"
)

// Identity is the authenticated user that is announced to the upstream.
type Identity struct {
	UserID string
	Roles  []string
}

type identityKey struct{}

// WithIdentity attaches the user to the context of a request to be forwarded.
func WithIdentity(ctx context.Context, id Identity) context.Context {
	return context.WithValue(ctx, identityKey{}, id)
}

// New returns a handler that forwards requests to upstream. Credentials and
// identity headers sent by the client never reach it.
func New(upstream *url.URL, transport http.RoundTripper, log zerolog.Logger) http.Handler {
	forward := &httputil.ReverseProxy{
		Transport: transport,
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(upstream)
			r.SetXForwarded()
			r.Out.Header.Del("Authorization")
			for name := range r.Out.Header {
				// Some servers treat "_" and "-" in header names as the same.
				if strings.HasPrefix(strings.ToLower(strings.ReplaceAll(name, "_", "-")), "x-user-") {
					delete(r.Out.Header, name)
				}
			}
			if id, ok := r.In.Context().Value(identityKey{}).(Identity); ok {
				r.Out.Header.Set("X-User-ID", id.UserID)
				r.Out.Header.Set("X-User-Roles", strings.Join(id.Roles, ","))
			}
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
			if errors.Is(err, ErrCircuitOpen) {
				writeError(w, http.StatusServiceUnavailable, `{"error":"upstream unavailable"}`)
				return
			}
			log.Warn().Err(err).Str("upstream", upstream.Host).Msg("upstream request failed")
			writeError(w, http.StatusBadGateway, `{"error":"upstream unavailable"}`)
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// "." and ".." could make the upstream resolve a path that belongs to a
		// route with a stricter role.
		segments := strings.Split(r.URL.Path, "/")
		if slices.Contains(segments, ".") || slices.Contains(segments, "..") {
			writeError(w, http.StatusBadRequest, `{"error":"invalid path"}`)
			return
		}
		forward.ServeHTTP(w, r)
	})
}

func writeError(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(body))
}
