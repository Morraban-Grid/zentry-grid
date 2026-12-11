// Package config loads the gateway settings from environment variables.
package config

import (
	"fmt"
	"strings"
)

// Config holds the gateway settings.
type Config struct {
	HTTPAddr    string
	DatabaseURL string
	RedisURL    string
	JWTKeyFile  string
}

// Load reads the settings using getenv and reports every missing variable.
func Load(getenv func(string) string) (Config, error) {
	var missing []string
	required := func(name string) string {
		v := strings.TrimSpace(getenv(name))
		if v == "" {
			missing = append(missing, name)
		}
		return v
	}

	cfg := Config{
		HTTPAddr:    required("HTTP_ADDR"),
		DatabaseURL: required("DATABASE_URL"),
		RedisURL:    required("REDIS_URL"),
		JWTKeyFile:  required("JWT_PRIVATE_KEY_FILE"),
	}
	if len(missing) > 0 {
		return Config{}, fmt.Errorf("missing environment variables: %s", strings.Join(missing, ", "))
	}
	return cfg, nil
}
