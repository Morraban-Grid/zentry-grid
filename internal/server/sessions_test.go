package server

import (
	"net/http"
	"testing"
)

// login registers an account and returns its email, user ID and token pair.
func (f fixture) login(t *testing.T) (email, id, access, refresh string) {
	t.Helper()
	email = newEmail()
	status, body := f.call(t, http.MethodPost, "/auth/register", "", credentials{email, testPassword})
	if status != http.StatusCreated {
		t.Fatalf("register = %d %v", status, body)
	}
	id, _ = body["id"].(string)
	access, refresh = f.loginAs(t, email)
	return email, id, access, refresh
}

func (f fixture) loginAs(t *testing.T, email string) (access, refresh string) {
	t.Helper()
	status, body := f.call(t, http.MethodPost, "/auth/login", "", credentials{email, testPassword})
	if status != http.StatusOK {
		t.Fatalf("login = %d %v", status, body)
	}
	return pair(t, body)
}

func pair(t *testing.T, body map[string]any) (access, refresh string) {
	t.Helper()
	access, _ = body["access_token"].(string)
	refresh, _ = body["refresh_token"].(string)
	if access == "" || refresh == "" {
		t.Fatal("token pair is incomplete")
	}
	return access, refresh
}

func (f fixture) refresh(t *testing.T, token string) (int, map[string]any) {
	t.Helper()
	return f.call(t, http.MethodPost, "/auth/refresh", "", map[string]string{"refresh_token": token})
}

func (f fixture) logout(t *testing.T, access string) int {
	t.Helper()
	status, _ := f.call(t, http.MethodPost, "/auth/logout", access, nil)
	return status
}

func TestLoginFailuresLookTheSame(t *testing.T) {
	f := newFixture(t)
	email, _, _, _ := f.login(t)

	s1, wrongPassword := f.call(t, http.MethodPost, "/auth/login", "", credentials{email, testPassword + "x"})
	s2, unknownEmail := f.call(t, http.MethodPost, "/auth/login", "", credentials{newEmail(), testPassword})
	if s1 != http.StatusUnauthorized || s2 != s1 || wrongPassword["error"] != unknownEmail["error"] {
		t.Fatalf("responses differ: %d %v, %d %v", s1, wrongPassword, s2, unknownEmail)
	}
}

func TestRefreshTokenWorksOnce(t *testing.T) {
	f := newFixture(t)
	_, _, _, first := f.login(t)

	status, body := f.refresh(t, first)
	if status != http.StatusOK {
		t.Fatalf("refresh = %d %v", status, body)
	}
	access, second := pair(t, body)

	if status, _ := f.refresh(t, first); status != http.StatusUnauthorized {
		t.Fatalf("reused refresh token = %d, want 401", status)
	}
	// Reuse revokes the whole session.
	if status, _ := f.refresh(t, second); status != http.StatusUnauthorized {
		t.Fatalf("refresh after reuse = %d, want 401", status)
	}
	if status := f.logout(t, access); status != http.StatusUnauthorized {
		t.Fatalf("access token after reuse = %d, want 401", status)
	}
}

func TestLogoutEndsOnlyThatSession(t *testing.T) {
	f := newFixture(t)
	email, _, access, refresh := f.login(t)
	otherAccess, _ := f.loginAs(t, email)

	if status := f.logout(t, access); status != http.StatusNoContent {
		t.Fatalf("logout = %d", status)
	}
	if status := f.logout(t, access); status != http.StatusUnauthorized {
		t.Fatalf("access token after logout = %d, want 401", status)
	}
	if status, _ := f.refresh(t, refresh); status != http.StatusUnauthorized {
		t.Fatalf("refresh token after logout = %d, want 401", status)
	}
	if status := f.logout(t, otherAccess); status != http.StatusNoContent {
		t.Fatalf("other session = %d, want 204", status)
	}
}
