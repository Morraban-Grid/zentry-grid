package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// ErrLastRole is returned instead of leaving a user without roles.
var ErrLastRole = errors.New("a user needs at least one role")

// AddRole gives a role to a user. Adding it twice is not an error.
func (s *Store) AddRole(ctx context.Context, userID, role string) error {
	return s.changeRoles(ctx, userID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx,
			"INSERT INTO user_roles (user_id, role) VALUES ($1, $2) ON CONFLICT DO NOTHING", userID, role)
		return err
	})
}

// RemoveRole takes a role from a user. Removing a missing role is not an error.
func (s *Store) RemoveRole(ctx context.Context, userID, role string) error {
	return s.changeRoles(ctx, userID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "DELETE FROM user_roles WHERE user_id = $1 AND role = $2", userID, role); err != nil {
			return err
		}
		var left int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM user_roles WHERE user_id = $1", userID).Scan(&left); err != nil {
			return err
		}
		if left == 0 {
			return ErrLastRole
		}
		return nil
	})
}

// changeRoles runs change while holding a lock on the user, so that concurrent
// removals cannot both pass the last role check.
func (s *Store) changeRoles(ctx context.Context, userID string, change func(pgx.Tx) error) error {
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var id string
		err := tx.QueryRow(ctx, "SELECT id FROM users WHERE id = $1 FOR UPDATE", userID).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return change(tx)
	})
	if err != nil {
		return fmt.Errorf("change roles: %w", err)
	}
	return nil
}
