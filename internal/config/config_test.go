package config

import (
	"strings"
	"testing"
	"time"
)

func env(m map[string]string) func(string) string {
	return func(name string) string { return m[name] }
}

func complete() map[string]string {
	return map[string]string{
		"HTTP_ADDR": ":8080", "METRICS_ADDR": ":9090", "DATABASE_URL": "db", "REDIS_URL": "redis",
		"JWT_PRIVATE_KEY_FILE": "key", "ROUTES_FILE": "routes",
		"RATE_LIMIT_REQUESTS": "100", "RATE_LIMIT_WINDOW": "1m",
		"UPSTREAM_TIMEOUT": "10s", "BREAKER_FAILURES": "5", "BREAKER_COOLDOWN": "30s",
	}
}

func TestLoad(t *testing.T) {
	cfg, err := Load(env(complete()))
	if err != nil || cfg.HTTPAddr != ":8080" || cfg.RateLimitRequests != 100 || cfg.BreakerCooldown != 30*time.Second {
		t.Fatalf("Load() = %+v, %v", cfg, err)
	}
}

func TestLoadRejectsInvalidValues(t *testing.T) {
	for name, value := range map[string]string{"RATE_LIMIT_REQUESTS": "0", "RATE_LIMIT_WINDOW": "soon", "BREAKER_COOLDOWN": "-1s"} {
		values := complete()
		values[name] = value
		if _, err := Load(env(values)); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s=%s: error = %v", name, value, err)
		}
	}
}

func TestLoadReportsMissingVariables(t *testing.T) {
	_, err := Load(env(nil))
	if err == nil || !strings.Contains(err.Error(), "HTTP_ADDR") {
		t.Fatalf("Load() error = %v, want it to name HTTP_ADDR", err)
	}
}

func TestLoadGitHubIsAllOrNothing(t *testing.T) {
	values := complete()
	values["GITHUB_CLIENT_ID"] = "id"
	if _, err := Load(env(values)); err == nil || !strings.Contains(err.Error(), "GITHUB_CLIENT_SECRET") {
		t.Fatalf("Load() error = %v", err)
	}
}

func TestLoadTLSNeedsBothFiles(t *testing.T) {
	values := complete()
	values["TLS_CERT_FILE"] = "cert"
	if _, err := Load(env(values)); err == nil || !strings.Contains(err.Error(), "TLS_KEY_FILE") {
		t.Fatalf("Load() error = %v", err)
	}
}
