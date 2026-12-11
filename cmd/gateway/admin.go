package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/Morraban-Grid/zentry-grid/internal/auth"
	"github.com/Morraban-Grid/zentry-grid/internal/config"
	"github.com/Morraban-Grid/zentry-grid/internal/store"
)

// grantAdmin makes an existing account an administrator. It is how the first
// one is created, so that no default account is needed.
func grantAdmin(ctx context.Context, email string) error {
	cfg, err := config.LoadStorage(os.Getenv)
	if err != nil {
		return err
	}
	email, err = auth.NormalizeEmail(email)
	if err != nil {
		return err
	}
	db, cache, err := connect(ctx, cfg)
	if err != nil {
		return err
	}
	defer db.Close()
	defer func() { _ = cache.Close() }()

	users := store.New(db)
	user, err := users.UserByEmail(ctx, email)
	if errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("no account for %s: register it first", email)
	}
	if err != nil {
		return err
	}
	if err := users.AddRole(ctx, user.ID, store.RoleAdmin); err != nil {
		return err
	}
	return auth.NewSessions(cache).RevokeAll(ctx, user.ID)
}

func connect(ctx context.Context, cfg config.Storage) (*pgxpool.Pool, *redis.Client, error) {
	redisOptions, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		return nil, nil, errors.New("invalid REDIS_URL")
	}
	db, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, nil, fmt.Errorf("database settings: %w", err)
	}
	return db, redis.NewClient(redisOptions), nil
}
