package config

import (
	"fmt"
	"testing"
)

func TestParseRoutes(t *testing.T) {
	routes, err := ParseRoutes([]byte(`{"routes":[{"prefix":"/api/orders","upstream":"http://orders:9000","role":"user"}]}`))
	if err != nil || len(routes) != 1 || routes[0].Upstream.Host != "orders:9000" {
		t.Fatalf("ParseRoutes() = %v, %v", routes, err)
	}
}

func TestParseRoutesRejectsInvalid(t *testing.T) {
	route := func(prefix, upstream, role string) string {
		return fmt.Sprintf(`{"prefix":%q,"upstream":%q,"role":%q}`, prefix, upstream, role)
	}
	ok := route("/api", "http://a", "user")
	for name, routes := range map[string]string{
		"none":          "",
		"root":          route("/", "http://a", "user"),
		"reserved":      route("/auth/x", "http://a", "user"),
		"relative":      route("api", "http://a", "user"),
		"wildcard":      route("/api/*", "http://a", "user"),
		"overlap":       ok + "," + route("/api/x", "http://a", "admin"),
		"upstream":      route("/api", "ftp://a", "user"),
		"unknown role":  route("/api", "http://a", "root"),
		"trailing path": route("/api/", "http://a", "user"),
	} {
		if _, err := ParseRoutes([]byte(`{"routes":[` + routes + `]}`)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := ParseRoutes([]byte("x")); err == nil {
		t.Error("invalid JSON accepted")
	}
}
