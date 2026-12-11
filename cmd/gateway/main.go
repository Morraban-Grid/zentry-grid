// Command gateway runs the zentry-grid API gateway.
package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/rs/zerolog"

	"github.com/Morraban-Grid/zentry-grid/internal/auth"
	"github.com/Morraban-Grid/zentry-grid/internal/config"
	"github.com/Morraban-Grid/zentry-grid/internal/limit"
	"github.com/Morraban-Grid/zentry-grid/internal/server"
	"github.com/Morraban-Grid/zentry-grid/internal/store"
)

func main() {
	log := zerolog.New(os.Stdout).With().Timestamp().Logger()
	if err := command(log, os.Args[1:]); err != nil {
		log.Error().Err(err).Msg("gateway stopped")
		os.Exit(1)
	}
}

func command(log zerolog.Logger, args []string) error {
	switch {
	case len(args) == 0:
		return run(log)
	case len(args) == 2 && args[0] == "grant-admin":
		if err := grantAdmin(context.Background(), args[1]); err != nil {
			return err
		}
		log.Info().Msg("admin role granted")
		return nil
	default:
		return errors.New("usage: gateway [grant-admin <email>]")
	}
}

func run(log zerolog.Logger) error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, cache, err := connect(ctx, cfg.Storage)
	if err != nil {
		return err
	}
	defer db.Close()
	defer func() { _ = cache.Close() }()

	users := store.New(db)
	if err := users.Migrate(ctx); err != nil {
		return err
	}

	pem, err := os.ReadFile(cfg.JWTKeyFile)
	if err != nil {
		return fmt.Errorf("signing key: %w", err)
	}
	tokens, err := auth.NewTokens(pem)
	if err != nil {
		return err
	}

	routeFile, err := os.ReadFile(cfg.RoutesFile)
	if err != nil {
		return fmt.Errorf("route file: %w", err)
	}
	routes, err := config.ParseRoutes(routeFile)
	if err != nil {
		return err
	}

	transport, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return errors.New("unexpected default transport")
	}
	transport = transport.Clone()
	transport.ResponseHeaderTimeout = cfg.UpstreamTimeout

	var github *auth.GitHub
	if cfg.GitHub.ClientID != "" {
		github = auth.NewGitHub(cfg.GitHub.ClientID, cfg.GitHub.ClientSecret, cfg.GitHub.RedirectURL)
	}

	metrics := server.NewMetrics()
	srv := &http.Server{
		Addr: cfg.HTTPAddr,
		Handler: server.New(server.Options{
			Logger:   log,
			Users:    users,
			Sessions: auth.NewSessions(cache),
			Tokens:   tokens,
			Routes:   routes,
			Metrics:  metrics,
			GitHub:   github,
			Limiter:  limit.New(cache, cfg.RateLimitRequests, cfg.RateLimitWindow),

			Transport:       transport,
			BreakerFailures: cfg.BreakerFailures,
			BreakerCooldown: cfg.BreakerCooldown,
			Checks: map[string]server.Check{
				"postgres": db.Ping,
				"redis":    func(ctx context.Context) error { return cache.Ping(ctx).Err() },
			},
		}),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       time.Minute,
	}
	if cfg.TLSCertFile != "" {
		certificate, err := tls.LoadX509KeyPair(cfg.TLSCertFile, cfg.TLSKeyFile)
		if err != nil {
			return fmt.Errorf("TLS certificate: %w", err)
		}
		srv.TLSConfig = server.TLSConfig()
		srv.TLSConfig.Certificates = []tls.Certificate{certificate}
	}

	// Metrics have their own port, so that they are not exposed with the API.
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", metrics.Handler())
	metricsSrv := &http.Server{Addr: cfg.MetricsAddr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	failed := make(chan error, 2)
	for _, s := range []*http.Server{srv, metricsSrv} {
		// A failure of one server stops the other.
		go func() {
			defer cancel()
			failed <- serve(ctx, log, s)
		}()
	}
	return errors.Join(<-failed, <-failed)
}

// serve runs srv until it fails or ctx is cancelled, then drains it.
func serve(ctx context.Context, log zerolog.Logger, srv *http.Server) error {
	failed := make(chan error, 1)
	go func() {
		if srv.TLSConfig != nil {
			failed <- srv.ListenAndServeTLS("", "")
			return
		}
		failed <- srv.ListenAndServe()
	}()
	log.Info().Str("addr", srv.Addr).Msg("listening")

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}

	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdown); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
