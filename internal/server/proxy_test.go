package server

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/Morraban-Grid/zentry-grid/internal/config"
)

// upstream starts a test service and returns routes that point to it.
func upstream(t *testing.T, handler http.HandlerFunc) []config.Route {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	target, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	return []config.Route{
		{Prefix: "/api/orders", Upstream: target, Role: "user"},
		{Prefix: "/api/reports", Upstream: target, Role: "admin"},
	}
}

func TestProxyForwardsIdentity(t *testing.T) {
	var got *http.Request
	f := newFixture(t, func(o *Options) {
		o.Routes = upstream(t, func(_ http.ResponseWriter, r *http.Request) { got = r })
	})
	_, id, access, _ := f.login(t)

	req := httptest.NewRequest(http.MethodPost, "/api/orders/7?page=2", nil)
	req.Header.Set("Authorization", "Bearer "+access)
	req.Header.Set("X-User-ID", "forged")
	req.Header.Set("X-User-Email", "forged")
	req.Header["X_User_Roles"] = []string{"admin"}
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK || got == nil {
		t.Fatalf("status = %d", w.Code)
	}
	if got.URL.Path != "/api/orders/7" || got.URL.RawQuery != "page=2" || got.Method != http.MethodPost {
		t.Errorf("forwarded %s %s", got.Method, got.URL)
	}
	if got.Header.Get("X-User-ID") != id || got.Header.Get("X-User-Roles") != "user" {
		t.Errorf("identity = %q %q", got.Header.Get("X-User-ID"), got.Header.Get("X-User-Roles"))
	}
	for _, name := range []string{"Authorization", "X-User-Email", "X_user_roles"} {
		if len(got.Header.Values(name)) != 0 || got.Header[name] != nil {
			t.Errorf("%s reached the upstream", name)
		}
	}
}

func TestProxyEnforcesAccess(t *testing.T) {
	f := newFixture(t, func(o *Options) {
		o.Routes = upstream(t, func(http.ResponseWriter, *http.Request) {})
	})
	_, _, user, _ := f.login(t)
	admin := f.admin(t)

	tests := []struct {
		path, token string
		want        int
	}{
		{"/api/orders", "", http.StatusUnauthorized},
		{"/api/orders", user, http.StatusOK},
		{"/api/reports", user, http.StatusForbidden},
		{"/api/reports", admin, http.StatusOK},
		{"/api/orders", admin, http.StatusOK},
		{"/api/orders/../reports", user, http.StatusBadRequest},
		{"/api/orders/%2e%2e/reports", user, http.StatusBadRequest},
		{"/api/ordersx", user, http.StatusNotFound},
	}
	for _, tt := range tests {
		if status, _ := f.call(t, http.MethodGet, tt.path, tt.token, nil); status != tt.want {
			t.Errorf("GET %s = %d, want %d", tt.path, status, tt.want)
		}
	}
}
