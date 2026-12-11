package server

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/Morraban-Grid/zentry-grid/internal/store"
)

// admin returns the access token of a new administrator.
func (f fixture) admin(t *testing.T) string {
	t.Helper()
	email, id, _, _ := f.login(t)
	if err := f.users.AddRole(context.Background(), id, store.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	access, _ := f.loginAs(t, email)
	return access
}

func rolePath(id, role string) string { return "/admin/users/" + id + "/roles/" + role }

func TestAdminRoutesRequireAdmin(t *testing.T) {
	f := newFixture(t)
	_, id, access, _ := f.login(t)

	for token, want := range map[string]int{"": http.StatusUnauthorized, "junk": http.StatusUnauthorized, access: http.StatusForbidden} {
		if status, _ := f.call(t, http.MethodPut, rolePath(id, "admin"), token, nil); status != want {
			t.Errorf("status = %d, want %d", status, want)
		}
	}
}

func TestAdminChangesRoles(t *testing.T) {
	f := newFixture(t)
	admin := f.admin(t)
	email, id, access, refresh := f.login(t)

	if status, _ := f.call(t, http.MethodPut, rolePath(id, "admin"), admin, nil); status != http.StatusNoContent {
		t.Fatalf("assign = %d", status)
	}
	// The old tokens stop working at once.
	if status := f.logout(t, access); status != http.StatusUnauthorized {
		t.Fatalf("old access token = %d, want 401", status)
	}
	if status, _ := f.refresh(t, refresh); status != http.StatusUnauthorized {
		t.Fatalf("old refresh token = %d, want 401", status)
	}
	promoted, _ := f.loginAs(t, email)
	if status, _ := f.call(t, http.MethodDelete, rolePath(id, "admin"), promoted, nil); status != http.StatusNoContent {
		t.Fatalf("remove = %d", status)
	}
	roles, err := f.users.Roles(context.Background(), id)
	if err != nil || len(roles) != 1 || roles[0] != store.RoleUser {
		t.Fatalf("roles = %v, %v", roles, err)
	}
}

func TestRoleChangeErrors(t *testing.T) {
	f := newFixture(t)
	admin := f.admin(t)
	_, id, _, _ := f.login(t)

	tests := []struct {
		method, path string
		want         int
	}{
		{http.MethodPut, rolePath(id, "root"), http.StatusBadRequest},
		{http.MethodPut, rolePath("123", "admin"), http.StatusNotFound},
		{http.MethodPut, rolePath(uuid.NewString(), "admin"), http.StatusNotFound},
		{http.MethodDelete, rolePath(id, "user"), http.StatusConflict},
	}
	for _, tt := range tests {
		if status, _ := f.call(t, tt.method, tt.path, admin, nil); status != tt.want {
			t.Errorf("%s %s = %d, want %d", tt.method, tt.path, status, tt.want)
		}
	}
}
