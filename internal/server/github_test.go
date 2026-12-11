package server

import (
	"crypto/rand"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/Morraban-Grid/zentry-grid/internal/auth"
)

type fakeGitHub struct {
	id       int64
	email    string
	verified bool
}

// start serves the three GitHub endpoints and accepts only the code "good".
func (g *fakeGitHub) start(t *testing.T) fixture {
	t.Helper()
	token := rand.Text()
	mux := http.NewServeMux()
	reply := func(w http.ResponseWriter, status int, body any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	}
	mux.HandleFunc("POST /login/oauth/access_token", func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("code") != "good" {
			reply(w, http.StatusBadRequest, map[string]string{"error": "bad_verification_code"})
			return
		}
		reply(w, http.StatusOK, map[string]string{"access_token": token, "token_type": "bearer"})
	})
	api := func(body func() any) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer "+token {
				reply(w, http.StatusUnauthorized, nil)
				return
			}
			reply(w, http.StatusOK, body())
		}
	}
	mux.HandleFunc("GET /user", api(func() any { return map[string]any{"id": g.id} }))
	mux.HandleFunc("GET /user/emails", api(func() any {
		return []map[string]any{{"email": g.email, "primary": true, "verified": g.verified}}
	}))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	client := auth.NewGitHub("test-client", rand.Text(), "http://localhost/auth/github/callback")
	client.UseServer(srv.URL)
	return newFixture(t, func(o *Options) { o.GitHub = client })
}

func newGitHubAccount(t *testing.T) *fakeGitHub {
	t.Helper()
	n, err := rand.Int(rand.Reader, big.NewInt(1<<62))
	if err != nil {
		t.Fatal(err)
	}
	return &fakeGitHub{id: n.Int64() + 1, email: newEmail(), verified: true}
}

// signIn runs the redirect and the callback.
func signIn(t *testing.T, f fixture, code string) (int, map[string]any) {
	t.Helper()
	start := httptest.NewRecorder()
	f.handler.ServeHTTP(start, httptest.NewRequest(http.MethodGet, "/auth/github/login", nil))
	location, err := url.Parse(start.Header().Get("Location"))
	cookies := start.Result().Cookies()
	if start.Code != http.StatusFound || err != nil || len(cookies) != 1 || !cookies[0].HttpOnly {
		t.Fatalf("login = %d, %v", start.Code, err)
	}

	query := url.Values{"code": {code}, "state": {location.Query().Get("state")}}
	req := httptest.NewRequest(http.MethodGet, "/auth/github/callback?"+query.Encode(), nil)
	req.AddCookie(cookies[0])
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, req)
	var body map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	return w.Code, body
}

func TestGitHubLoginCreatesOneAccount(t *testing.T) {
	g := newGitHubAccount(t)
	f := g.start(t)

	for range 2 {
		status, body := signIn(t, f, "good")
		if status != http.StatusOK {
			t.Fatalf("callback = %d %v", status, body)
		}
		pair(t, body)
	}
	// The account has no password to log in with.
	if status, _ := f.call(t, http.MethodPost, "/auth/login", "", credentials{g.email, testPassword}); status != http.StatusUnauthorized {
		t.Fatalf("password login = %d, want 401", status)
	}
}

func TestGitHubLoginFailures(t *testing.T) {
	g := newGitHubAccount(t)
	f := g.start(t)

	if status, _ := signIn(t, f, "bad"); status != http.StatusUnauthorized {
		t.Errorf("bad code = %d, want 401", status)
	}
	if status, _ := f.call(t, http.MethodGet, "/auth/github/callback?code=good&state=forged", "", nil); status != http.StatusBadRequest {
		t.Errorf("callback without cookie = %d, want 400", status)
	}
	g.verified = false
	if status, _ := signIn(t, f, "good"); status != http.StatusForbidden {
		t.Errorf("unverified email = %d, want 403", status)
	}
	g.verified = true
	if status, _ := f.call(t, http.MethodPost, "/auth/register", "", credentials{strings.ToUpper(g.email), testPassword}); status != http.StatusCreated {
		t.Fatalf("register = %d", status)
	}
	if status, _ := signIn(t, f, "good"); status != http.StatusConflict {
		t.Errorf("email of a password account = %d, want 409", status)
	}
}
