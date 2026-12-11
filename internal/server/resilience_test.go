package server

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Morraban-Grid/zentry-grid/internal/config"
	"github.com/Morraban-Grid/zentry-grid/internal/limit"
	"github.com/Morraban-Grid/zentry-grid/internal/testenv"
)

func TestRateLimit(t *testing.T) {
	f := newFixture(t)
	_, _, access, _ := f.login(t)

	limited := newFixture(t, func(o *Options) {
		o.Tokens = f.tokens
		o.Limiter = limit.New(testenv.Redis(t), 2, time.Hour)
	})
	// Each run uses a new address, so earlier runs do not count.
	address := newEmail() + ":1234"
	send := func(token string) *httptest.ResponseRecorder {
		method, path := http.MethodPost, "/auth/login"
		if token != "" {
			path = "/auth/logout"
		}
		req := httptest.NewRequest(method, path, nil)
		req.RemoteAddr = address
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		limited.handler.ServeHTTP(w, req)
		return w
	}

	for range 2 {
		if w := send(""); w.Code == http.StatusTooManyRequests {
			t.Fatal("limited too early")
		}
	}
	w := send("")
	if seconds, err := strconv.Atoi(w.Header().Get("Retry-After")); w.Code != http.StatusTooManyRequests || err != nil || seconds < 1 {
		t.Fatalf("status = %d, Retry-After = %q", w.Code, w.Header().Get("Retry-After"))
	}
	// A signed in user has a separate limit from the address.
	if w := send(access); w.Code == http.StatusTooManyRequests || w.Code == http.StatusUnauthorized {
		t.Fatalf("authenticated request = %d", w.Code)
	}
}

func TestCircuitBreakerIsolatesUpstreams(t *testing.T) {
	var failing atomic.Bool
	var calls atomic.Int32
	failing.Store(true)
	bad := upstream(t, func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		if failing.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	})[0]
	good := upstream(t, func(http.ResponseWriter, *http.Request) {})[0]
	good.Prefix = "/api/other"
	down := config.Route{Prefix: "/api/down", Upstream: &url.URL{Scheme: "http", Host: "127.0.0.1:1"}, Role: "user"}

	const cooldown = 200 * time.Millisecond
	f := newFixture(t, func(o *Options) {
		o.Routes = []config.Route{bad, good, down}
		o.BreakerFailures, o.BreakerCooldown = 3, cooldown
	})
	_, _, access, _ := f.login(t)
	get := func(path string) int {
		status, _ := f.call(t, http.MethodGet, path, access, nil)
		return status
	}

	for range 3 {
		if status := get("/api/orders"); status != http.StatusServiceUnavailable {
			t.Fatalf("failing upstream = %d", status)
		}
		if status := get("/api/down"); status != http.StatusBadGateway {
			t.Fatalf("unreachable upstream = %d", status)
		}
	}
	if status := get("/api/orders"); status != http.StatusServiceUnavailable || calls.Load() != 3 {
		t.Fatalf("open circuit = %d after %d calls", status, calls.Load())
	}
	if status := get("/api/down"); status != http.StatusServiceUnavailable {
		t.Fatalf("open circuit of unreachable upstream = %d", status)
	}
	if status := get("/api/other"); status != http.StatusOK {
		t.Fatalf("other upstream = %d", status)
	}

	failing.Store(false)
	time.Sleep(2 * cooldown)
	if status := get("/api/orders"); status != http.StatusOK {
		t.Fatalf("trial request = %d", status)
	}
}
