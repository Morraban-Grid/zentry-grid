package server

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/Morraban-Grid/zentry-grid/internal/store"
)

// allows reports whether the roles satisfy the required one. An admin can do
// everything a user can.
func allows(roles []string, required string) bool {
	return slices.Contains(roles, required) || slices.Contains(roles, store.RoleAdmin)
}

// require rejects authenticated requests that lack the role.
func require(role string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !allows(claimsFrom(r.Context()).Roles, role) {
				writeError(w, http.StatusForbidden, "insufficient role")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func (h handlers) assignRole(w http.ResponseWriter, r *http.Request) {
	h.changeRole(w, r, h.users.AddRole)
}

func (h handlers) removeRole(w http.ResponseWriter, r *http.Request) {
	h.changeRole(w, r, h.users.RemoveRole)
}

// changeRole applies the change and ends the sessions of the user, whose
// tokens still carry the old roles. Repeating the request is safe.
func (h handlers) changeRole(w http.ResponseWriter, r *http.Request, change func(context.Context, string, string) error) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	role := chi.URLParam(r, "role")
	if role != store.RoleUser && role != store.RoleAdmin {
		writeError(w, http.StatusBadRequest, "unknown role")
		return
	}

	switch err := change(r.Context(), id.String(), role); {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "user not found")
	case errors.Is(err, store.ErrLastRole):
		writeError(w, http.StatusConflict, store.ErrLastRole.Error())
	case err != nil:
		h.fail(w, err)
	default:
		if err := h.sessions.RevokeAll(r.Context(), id.String()); err != nil {
			h.fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
