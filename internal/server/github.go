package server

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"net/http"

	"github.com/Morraban-Grid/zentry-grid/internal/auth"
	"github.com/Morraban-Grid/zentry-grid/internal/store"
)

const stateCookie = "oauth_state"

// githubLogin remembers a random state in a cookie, which ties the callback to
// the browser that started the login.
func (h handlers) githubLogin(w http.ResponseWriter, r *http.Request) {
	state := rand.Text()
	h.setState(w, state, 600)
	http.Redirect(w, r, h.github.AuthURL(state), http.StatusFound)
}

func (h handlers) setState(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     stateCookie,
		Value:    value,
		Path:     "/auth/github",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   true, // browsers also accept it on http://localhost
		SameSite: http.SameSiteLaxMode,
	})
}

func (h handlers) githubCallback(w http.ResponseWriter, r *http.Request) {
	state := r.URL.Query().Get("state")
	cookie, err := r.Cookie(stateCookie)
	if err != nil || state == "" || subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(state)) != 1 {
		writeError(w, http.StatusBadRequest, "invalid state")
		return
	}
	h.setState(w, "", -1)

	account, err := h.github.Account(r.Context(), r.URL.Query().Get("code"))
	switch {
	case errors.Is(err, auth.ErrGitHubRejected):
		writeError(w, http.StatusUnauthorized, err.Error())
		return
	case errors.Is(err, auth.ErrNoVerifiedEmail):
		writeError(w, http.StatusForbidden, err.Error())
		return
	case err != nil:
		h.log.Error().Err(err).Msg("GitHub unavailable")
		writeError(w, http.StatusBadGateway, "GitHub is unavailable")
		return
	}

	user, err := h.githubUser(r.Context(), account)
	if errors.Is(err, store.ErrEmailTaken) {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	h.startSession(w, r, user.ID)
}

// githubUser finds or creates the account. An existing password account with
// the same email is not linked, because its email was never verified.
func (h handlers) githubUser(ctx context.Context, account auth.GitHubAccount) (store.User, error) {
	user, err := h.users.UserByGitHubID(ctx, account.ID)
	if !errors.Is(err, store.ErrNotFound) {
		return user, err
	}
	email, err := auth.NormalizeEmail(account.Email)
	if err != nil {
		return store.User{}, err
	}
	return h.users.CreateGitHubUser(ctx, email, account.ID)
}
