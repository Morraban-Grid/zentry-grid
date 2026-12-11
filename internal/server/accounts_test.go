package server

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"github.com/Morraban-Grid/zentry-grid/internal/auth"
	"github.com/Morraban-Grid/zentry-grid/internal/limit"
	"github.com/Morraban-Grid/zentry-grid/internal/store"
	"github.com/Morraban-Grid/zentry-grid/internal/testenv"
)

// testPassword is random so that no password is written in the repository.
var testPassword = rand.Text()

type fixture struct {
	handler http.Handler
	users   *store.Store
	tokens  *auth.Tokens
}

func newFixture(t *testing.T, configure ...func(*Options)) fixture {
	t.Helper()
	users := store.New(testenv.Postgres(t))
	if err := users.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tokens, err := auth.NewTokens(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}))
	if err != nil {
		t.Fatal(err)
	}
	cache := testenv.Redis(t)
	sessions := auth.NewSessions(cache)
	options := Options{Logger: zerolog.Nop(), Users: users, Sessions: sessions, Tokens: tokens,
		// High enough not to interfere with the other tests.
		Limiter:         limit.New(cache, 1_000_000, time.Minute),
		BreakerFailures: 5,
		BreakerCooldown: time.Minute,
	}
	for _, c := range configure {
		c(&options)
	}
	return fixture{users: users, tokens: options.Tokens, handler: New(options)}
}

func newEmail() string { return strings.ToLower(rand.Text()) + "@example.com" }

// call sends a JSON request and returns the status and decoded body.
func (f fixture) call(t *testing.T, method, path, token string, body any) (int, map[string]any) {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(method, path, strings.NewReader(string(raw)))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, req)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func TestRegister(t *testing.T) {
	f := newFixture(t)
	email := newEmail()

	status, body := f.call(t, http.MethodPost, "/auth/register", "", credentials{strings.ToUpper(email), testPassword})
	if status != http.StatusCreated || body["email"] != email {
		t.Fatalf("register = %d %v", status, body)
	}

	user, err := f.users.UserByEmail(context.Background(), email)
	if err != nil || !strings.HasPrefix(user.PasswordHash, "$2a$12$") {
		t.Fatalf("stored user has no bcrypt hash: %v", err)
	}
	roles, err := f.users.Roles(context.Background(), user.ID)
	if err != nil || len(roles) != 1 || roles[0] != "user" {
		t.Fatalf("roles = %v, %v", roles, err)
	}

	if status, _ := f.call(t, http.MethodPost, "/auth/register", "", credentials{email, testPassword}); status != http.StatusConflict {
		t.Fatalf("duplicate register = %d, want 409", status)
	}
}

func TestRegisterRejectsBadInput(t *testing.T) {
	f := newFixture(t)
	for name, body := range map[string]any{
		"email":    credentials{"nobody", testPassword},
		"password": credentials{newEmail(), "short"},
		"body":     "text",
	} {
		if status, _ := f.call(t, http.MethodPost, "/auth/register", "", body); status != http.StatusBadRequest {
			t.Errorf("bad %s = %d, want 400", name, status)
		}
	}
}
