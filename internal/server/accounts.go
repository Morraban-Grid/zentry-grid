package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/rs/zerolog"

	"github.com/Morraban-Grid/zentry-grid/internal/auth"
	"github.com/Morraban-Grid/zentry-grid/internal/limit"
	"github.com/Morraban-Grid/zentry-grid/internal/store"
)

// Users is the account storage the handlers need.
type Users interface {
	CreateUser(ctx context.Context, email, passwordHash string) (store.User, error)
	UserByEmail(ctx context.Context, email string) (store.User, error)
	Roles(ctx context.Context, userID string) ([]string, error)
	AddRole(ctx context.Context, userID, role string) error
	RemoveRole(ctx context.Context, userID, role string) error
	UserByGitHubID(ctx context.Context, githubID int64) (store.User, error)
	CreateGitHubUser(ctx context.Context, email string, githubID int64) (store.User, error)
}

type handlers struct {
	log      zerolog.Logger
	users    Users
	sessions *auth.Sessions
	tokens   *auth.Tokens
	limiter  *limit.Limiter
	github   *auth.GitHub
}

type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h handlers) register(w http.ResponseWriter, r *http.Request) {
	var in credentials
	if !readJSON(w, r, &in) {
		return
	}
	email, err := auth.NormalizeEmail(in.Email)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	hash, err := auth.HashPassword(in.Password)
	if errors.Is(err, auth.ErrInvalidPassword) {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	user, err := h.users.CreateUser(r.Context(), email, hash)
	if errors.Is(err, store.ErrEmailTaken) {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": user.ID, "email": user.Email})
}

// fail logs an unexpected error and hides its detail from the client.
func (h handlers) fail(w http.ResponseWriter, err error) {
	h.log.Error().Err(err).Msg("request failed")
	writeError(w, http.StatusInternalServerError, "internal error")
}

// readJSON decodes a small JSON body, answering 400 if it cannot.
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return false
	}
	return true
}
