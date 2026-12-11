package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// Route forwards the requests under a path prefix to an upstream service.
type Route struct {
	Prefix   string
	Upstream *url.URL
	Role     string
}

// reserved are the path prefixes served by the gateway itself.
var reserved = []string{"/auth", "/admin", "/healthz", "/readyz", "/metrics"}

// ParseRoutes reads and validates the route file.
func ParseRoutes(data []byte) ([]Route, error) {
	var file struct {
		Routes []struct {
			Prefix   string `json:"prefix"`
			Upstream string `json:"upstream"`
			Role     string `json:"role"`
		} `json:"routes"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("route file: %w", err)
	}
	if len(file.Routes) == 0 {
		return nil, errors.New("route file: no routes")
	}

	taken := append([]string(nil), reserved...)
	routes := make([]Route, 0, len(file.Routes))
	for _, r := range file.Routes {
		if !strings.HasPrefix(r.Prefix, "/") || strings.HasSuffix(r.Prefix, "/") || strings.ContainsAny(r.Prefix, "{}*") {
			return nil, fmt.Errorf("route %q: prefix must look like /api/name", r.Prefix)
		}
		for _, other := range taken {
			if under(r.Prefix, other) || under(other, r.Prefix) {
				return nil, fmt.Errorf("route %q: overlaps %q", r.Prefix, other)
			}
		}
		upstream, err := url.Parse(r.Upstream)
		if err != nil || (upstream.Scheme != "http" && upstream.Scheme != "https") || upstream.Host == "" {
			return nil, fmt.Errorf("route %q: upstream must be an http or https URL", r.Prefix)
		}
		if r.Role != "user" && r.Role != "admin" {
			return nil, fmt.Errorf("route %q: role must be user or admin", r.Prefix)
		}
		taken = append(taken, r.Prefix)
		routes = append(routes, Route{Prefix: r.Prefix, Upstream: upstream, Role: r.Role})
	}
	return routes, nil
}

// under reports whether path is base or lies below it.
func under(path, base string) bool {
	return path == base || strings.HasPrefix(path, base+"/")
}
