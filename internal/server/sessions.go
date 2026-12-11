package server

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/Morraban-Grid/zentry-grid/internal/auth"
	"github.com/Morraban-Grid/zentry-grid/internal/store"
)

func (h handlers) login(w http.ResponseWriter, r *http.Request) {
	var in credentials
	if !readJSON(w, r, &in) {
		return
	}
	// An unusable email simply matches no account.
	email, _ := auth.NormalizeEmail(in.Email)
	user, err := h.users.UserByEmail(r.Context(), email)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		h.fail(w, err)
		return
	}
	if !auth.CheckPassword(user.PasswordHash, in.Password) {
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	h.startSession(w, r, user.ID)
}

// startSession creates a session and answers with its token pair.
func (h handlers) startSession(w http.ResponseWriter, r *http.Request, userID string) {
	sessionID, refresh, err := h.sessions.Create(r.Context(), userID)
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeTokens(w, r.Context(), userID, sessionID, refresh)
}

// writeTokens reads the roles after the session exists, so that a role change
// happening now either is seen here or revokes this session.
func (h handlers) writeTokens(w http.ResponseWriter, ctx context.Context, userID, sessionID, refresh string) {
	roles, err := h.users.Roles(ctx, userID)
	if err != nil {
		h.fail(w, err)
		return
	}
	access, err := h.tokens.Sign(userID, sessionID, roles, time.Now())
	if err != nil {
		h.fail(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token":  access,
		"refresh_token": refresh,
		"token_type":    "Bearer",
		"expires_in":    int(auth.AccessTTL.Seconds()),
	})
}

func (h handlers) refresh(w http.ResponseWriter, r *http.Request) {
	var in struct {
		RefreshToken string `json:"refresh_token"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	userID, sessionID, next, err := h.sessions.Rotate(r.Context(), in.RefreshToken)
	if errors.Is(err, auth.ErrInvalidToken) {
		writeError(w, http.StatusUnauthorized, err.Error())
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeTokens(w, r.Context(), userID, sessionID, next)
}

func (h handlers) logout(w http.ResponseWriter, r *http.Request) {
	claims := claimsFrom(r.Context())
	if err := h.sessions.Revoke(r.Context(), claims.Subject, claims.SessionID); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type claimsKey struct{}

func claimsFrom(ctx context.Context) auth.Claims {
	claims, _ := ctx.Value(claimsKey{}).(auth.Claims)
	return claims
}

// authenticate requires a valid access token that belongs to a live session.
func (h handlers) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
		claims, err := h.tokens.Verify(token)
		if !strings.EqualFold(scheme, "Bearer") || err != nil {
			unauthorized(w)
			return
		}
		active, err := h.sessions.Active(r.Context(), claims.SessionID)
		if err != nil {
			h.fail(w, err)
			return
		}
		if !active {
			unauthorized(w)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), claimsKey{}, claims)))
	})
}

func unauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	writeError(w, http.StatusUnauthorized, "missing or invalid token")
}
