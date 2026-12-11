// Package config loads the gateway settings from environment variables.
package config

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Storage holds the connection settings.
type Storage struct {
	DatabaseURL string
	RedisURL    string
}

// GitHub holds the OAuth app settings.
type GitHub struct {
	ClientID, ClientSecret, RedirectURL string
}

// Config holds the gateway settings.
type Config struct {
	Storage
	HTTPAddr    string
	MetricsAddr string
	// TLS is enabled when both files are set.
	TLSCertFile string
	TLSKeyFile  string
	JWTKeyFile  string
	RoutesFile  string
	// GitHub is empty when GitHub login is disabled.
	GitHub GitHub

	RateLimitRequests int
	RateLimitWindow   time.Duration
	UpstreamTimeout   time.Duration
	BreakerFailures   uint32
	BreakerCooldown   time.Duration
}

// reader collects the names of missing variables, to report them all at once.
type reader struct {
	getenv  func(string) string
	missing []string
	invalid []string
}

func (r *reader) required(name string) string {
	v := strings.TrimSpace(r.getenv(name))
	if v == "" {
		r.missing = append(r.missing, name)
	}
	return v
}

// count reads a whole number greater than zero.
func (r *reader) count(name string) uint32 {
	v := r.required(name)
	n, err := strconv.ParseUint(v, 10, 32)
	if v != "" && (err != nil || n == 0) {
		r.invalid = append(r.invalid, name)
	}
	return uint32(n)
}

// duration reads a time such as "30s", of at least one millisecond.
func (r *reader) duration(name string) time.Duration {
	v := r.required(name)
	d, err := time.ParseDuration(v)
	if v != "" && (err != nil || d < time.Millisecond) {
		r.invalid = append(r.invalid, name)
	}
	return d
}

func (r *reader) storage() Storage {
	return Storage{DatabaseURL: r.required("DATABASE_URL"), RedisURL: r.required("REDIS_URL")}
}

func (r *reader) err() error {
	if len(r.missing) > 0 {
		return fmt.Errorf("missing environment variables: %s", strings.Join(r.missing, ", "))
	}
	if len(r.invalid) > 0 {
		return fmt.Errorf("invalid environment variables: %s", strings.Join(r.invalid, ", "))
	}
	return nil
}

// LoadStorage reads only the connection settings.
func LoadStorage(getenv func(string) string) (Storage, error) {
	r := &reader{getenv: getenv}
	s := r.storage()
	return s, r.err()
}

// Load reads all the settings using getenv.
func Load(getenv func(string) string) (Config, error) {
	r := &reader{getenv: getenv}
	cfg := Config{
		Storage:     r.storage(),
		HTTPAddr:    r.required("HTTP_ADDR"),
		MetricsAddr: r.required("METRICS_ADDR"),
		JWTKeyFile:  r.required("JWT_PRIVATE_KEY_FILE"),
		RoutesFile:  r.required("ROUTES_FILE"),

		RateLimitRequests: int(r.count("RATE_LIMIT_REQUESTS")),
		RateLimitWindow:   r.duration("RATE_LIMIT_WINDOW"),
		UpstreamTimeout:   r.duration("UPSTREAM_TIMEOUT"),
		BreakerFailures:   r.count("BREAKER_FAILURES"),
		BreakerCooldown:   r.duration("BREAKER_COOLDOWN"),
	}
	if r.getenv("TLS_CERT_FILE") != "" || r.getenv("TLS_KEY_FILE") != "" {
		cfg.TLSCertFile, cfg.TLSKeyFile = r.required("TLS_CERT_FILE"), r.required("TLS_KEY_FILE")
	}

	// GitHub login is optional, but a partial setup is a mistake. The redirect
	// URL alone does not enable it.
	if r.getenv("GITHUB_CLIENT_ID") != "" || r.getenv("GITHUB_CLIENT_SECRET") != "" {
		cfg.GitHub = GitHub{
			ClientID:     r.required("GITHUB_CLIENT_ID"),
			ClientSecret: r.required("GITHUB_CLIENT_SECRET"),
			RedirectURL:  r.required("GITHUB_REDIRECT_URL"),
		}
	}
	return cfg, r.err()
}
