package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/github"
)

// Errors of a GitHub login.
var (
	ErrGitHubRejected  = errors.New("GitHub login failed")
	ErrNoVerifiedEmail = errors.New("the GitHub account has no verified primary email")
)

const githubAPI = "https://api.github.com"

// GitHubAccount identifies a GitHub user.
type GitHubAccount struct {
	ID    int64
	Email string
}

// GitHub signs users in with their GitHub account.
type GitHub struct {
	oauth  oauth2.Config
	apiURL string
	client *http.Client
}

// NewGitHub returns the login of an OAuth app.
func NewGitHub(clientID, clientSecret, redirectURL string) *GitHub {
	return &GitHub{
		oauth: oauth2.Config{
			ClientID:     clientID,
			ClientSecret: clientSecret,
			RedirectURL:  redirectURL,
			Scopes:       []string{"read:user", "user:email"},
			Endpoint:     github.Endpoint,
		},
		apiURL: githubAPI,
		client: &http.Client{Timeout: 10 * time.Second},
	}
}

// UseServer points the login at another server, such as a fake one in tests.
func (g *GitHub) UseServer(url string) {
	g.oauth.Endpoint = oauth2.Endpoint{
		AuthURL:  url + "/login/oauth/authorize",
		TokenURL: url + "/login/oauth/access_token",
	}
	g.apiURL = url
}

// AuthURL is where the user authorizes the app.
func (g *GitHub) AuthURL(state string) string { return g.oauth.AuthCodeURL(state) }

// Account exchanges the code of a callback for the account that authorized it.
// The GitHub token is only used here and is not kept.
func (g *GitHub) Account(ctx context.Context, code string) (GitHubAccount, error) {
	ctx = context.WithValue(ctx, oauth2.HTTPClient, g.client)
	token, err := g.oauth.Exchange(ctx, code)
	var refused *oauth2.RetrieveError
	if errors.As(err, &refused) {
		return GitHubAccount{}, ErrGitHubRejected
	}
	if err != nil {
		return GitHubAccount{}, fmt.Errorf("exchange code: %w", err)
	}

	client := g.oauth.Client(ctx, token)
	var user struct {
		ID int64 `json:"id"`
	}
	if err := g.get(ctx, client, "/user", &user); err != nil {
		return GitHubAccount{}, err
	}
	if user.ID == 0 {
		return GitHubAccount{}, errors.New("GitHub returned no user ID")
	}
	var emails []struct {
		Email    string `json:"email"`
		Primary  bool   `json:"primary"`
		Verified bool   `json:"verified"`
	}
	if err := g.get(ctx, client, "/user/emails", &emails); err != nil {
		return GitHubAccount{}, err
	}
	for _, e := range emails {
		if e.Primary && e.Verified {
			return GitHubAccount{ID: user.ID, Email: e.Email}, nil
		}
	}
	return GitHubAccount{}, ErrNoVerifiedEmail
}

func (g *GitHub) get(ctx context.Context, client *http.Client, path string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.apiURL+path, nil)
	if err != nil {
		return err
	}
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("GitHub %s: %w", path, err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("GitHub %s: status %d", path, res.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(v)
}
