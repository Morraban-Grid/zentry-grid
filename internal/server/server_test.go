package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rs/zerolog"
)

func get(h http.Handler, target string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, target, nil))
	return w
}

func TestHealthEndpoints(t *testing.T) {
	up := func(context.Context) error { return nil }
	down := func(context.Context) error { return errors.New("down") }

	tests := []struct {
		name, path string
		check      Check
		want       int
	}{
		{"alive without dependencies", "/healthz", down, http.StatusOK},
		{"ready", "/readyz", up, http.StatusOK},
		{"not ready", "/readyz", down, http.StatusServiceUnavailable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := New(Options{Logger: zerolog.Nop(), Checks: map[string]Check{"db": tt.check}})
			if got := get(h, tt.path).Code; got != tt.want {
				t.Fatalf("GET %s = %d, want %d", tt.path, got, tt.want)
			}
		})
	}
}

func TestRequestLogIsStructuredAndOmitsQuery(t *testing.T) {
	var buf bytes.Buffer
	get(New(Options{Logger: zerolog.New(&buf)}), "/healthz?token=sensitive")

	var line map[string]any
	if err := json.Unmarshal(buf.Bytes(), &line); err != nil {
		t.Fatalf("log is not JSON: %v", err)
	}
	if line["path"] != "/healthz" || strings.Contains(buf.String(), "sensitive") {
		t.Fatalf("unexpected log line: %s", buf.String())
	}
}
