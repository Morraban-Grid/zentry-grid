// Command gateway runs the zentry-grid API gateway.
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog"

	"github.com/Morraban-Grid/zentry-grid/internal/auth"
	"github.com/Morraban-Grid/zentry-grid/internal/config"
	"github.com/Morraban-Grid/zentry-grid/internal/server"
	"github.com/Morraban-Grid/zentry-grid/internal/store"
)

func main() {
	log := zerolog.New(os.Stdout).With().Timestamp().Logger()
	if err := run(log); err != nil {
		log.Error().Err(err).Msg("gateway stopped")
		os.Exit(1)
	}
}

func run(log zerolog.Logger) error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("database settings: %w", err)
	}
	defer db.Close()

	users := store.New(db)
	if err := users.Migrate(ctx); err != nil {
		return err
	}

	redisOptions, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		return errors.New("invalid REDIS_URL")
	}
	cache := redis.NewClient(redisOptions)
	defer func() { _ = cache.Close() }()

	pem, err := os.ReadFile(cfg.JWTKeyFile)
	if err != nil {
		return fmt.Errorf("signing key: %w", err)
	}
	tokens, err := auth.NewTokens(pem)
	if err != nil {
		return err
	}

	srv := &http.Server{
		Addr: cfg.HTTPAddr,
		Handler: server.New(server.Options{
			Logger:   log,
			Users:    users,
			Sessions: auth.NewSessions(cache),
			Tokens:   tokens,
			Checks: map[string]server.Check{
				"postgres": db.Ping,
				"redis":    func(ctx context.Context) error { return cache.Ping(ctx).Err() },
			},
		}),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       time.Minute,
	}
	return serve(ctx, log, srv)
}

// serve runs srv until it fails or ctx is cancelled, then drains it.
func serve(ctx context.Context, log zerolog.Logger, srv *http.Server) error {
	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()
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
