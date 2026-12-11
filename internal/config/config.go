// Package config loads the gateway settings from environment variables.
package config

import (
	"fmt"
	"strings"
)

// Storage holds the connection settings.
type Storage struct {
	DatabaseURL string
	RedisURL    string
}

// Config holds the gateway settings.
type Config struct {
	Storage
	HTTPAddr   string
	JWTKeyFile string
	RoutesFile string
}

// reader collects the names of missing variables, to report them all at once.
type reader struct {
	getenv  func(string) string
	missing []string
}

func (r *reader) required(name string) string {
	v := strings.TrimSpace(r.getenv(name))
	if v == "" {
		r.missing = append(r.missing, name)
	}
	return v
}

func (r *reader) storage() Storage {
	return Storage{DatabaseURL: r.required("DATABASE_URL"), RedisURL: r.required("REDIS_URL")}
}

func (r *reader) err() error {
	if len(r.missing) > 0 {
		return fmt.Errorf("missing environment variables: %s", strings.Join(r.missing, ", "))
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
		Storage:    r.storage(),
		HTTPAddr:   r.required("HTTP_ADDR"),
		JWTKeyFile: r.required("JWT_PRIVATE_KEY_FILE"),
		RoutesFile: r.required("ROUTES_FILE"),
	}
	return cfg, r.err()
}
