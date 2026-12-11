// Package testenv connects integration tests to real PostgreSQL and Redis.
package testenv

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

// lookup returns a required test setting. Without it the test is skipped
// locally, and fails in CI so that nothing is silently left out.
func lookup(t testing.TB, name string) string {
	t.Helper()
	v := os.Getenv(name)
	if v == "" {
		if os.Getenv("CI") != "" {
			t.Fatalf("%s is not set", name)
		}
		t.Skipf("%s is not set; run scripts/test.sh", name)
	}
	return v
}

// Postgres returns a pool for the test database.
func Postgres(t testing.TB) *pgxpool.Pool {
	t.Helper()
	db, err := pgxpool.New(context.Background(), lookup(t, "TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	return db
}

// Redis returns a client for the test Redis.
func Redis(t testing.TB) *redis.Client {
	t.Helper()
	options, err := redis.ParseURL(lookup(t, "TEST_REDIS_URL"))
	if err != nil {
		t.Fatal("invalid TEST_REDIS_URL")
	}
	client := redis.NewClient(options)
	t.Cleanup(func() { _ = client.Close() })
	return client
}
