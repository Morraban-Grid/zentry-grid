package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// UserByGitHubID returns the account linked to a GitHub user.
func (s *Store) UserByGitHubID(ctx context.Context, githubID int64) (User, error) {
	var u User
	err := s.db.QueryRow(ctx, "SELECT id, email FROM users WHERE github_id = $1", githubID).Scan(&u.ID, &u.Email)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("find GitHub user: %w", err)
	}
	return u, nil
}

// CreateGitHubUser adds an account without password and with the "user" role.
func (s *Store) CreateGitHubUser(ctx context.Context, email string, githubID int64) (User, error) {
	u := User{Email: email}
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx,
			"INSERT INTO users (email, github_id) VALUES ($1, $2) RETURNING id", email, githubID).Scan(&u.ID)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "INSERT INTO user_roles (user_id, role) VALUES ($1, $2)", u.ID, RoleUser)
		return err
	})
	if isUniqueViolation(err) {
		return User{}, ErrEmailTaken
	}
	if err != nil {
		return User{}, fmt.Errorf("create GitHub user: %w", err)
	}
	return u, nil
}
