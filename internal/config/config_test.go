package config

import (
	"strings"
	"testing"
)

func env(m map[string]string) func(string) string {
	return func(name string) string { return m[name] }
}

func TestLoad(t *testing.T) {
	cfg, err := Load(env(map[string]string{"HTTP_ADDR": ":8080", "DATABASE_URL": "db", "REDIS_URL": "redis", "JWT_PRIVATE_KEY_FILE": "key", "ROUTES_FILE": "routes"}))
	if err != nil || cfg.HTTPAddr != ":8080" {
		t.Fatalf("Load() = %+v, %v", cfg, err)
	}
}

func TestLoadReportsMissingVariables(t *testing.T) {
	_, err := Load(env(nil))
	if err == nil || !strings.Contains(err.Error(), "HTTP_ADDR") {
		t.Fatalf("Load() error = %v, want it to name HTTP_ADDR", err)
	}
}
