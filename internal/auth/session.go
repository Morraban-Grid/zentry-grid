package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// RefreshTTL is how long a session lives without being refreshed.
const RefreshTTL = 7 * 24 * time.Hour

// Sessions keeps login sessions in Redis. A refresh token is
// "{session id}.{secret}" and only the hash of the secret is stored.
type Sessions struct {
	db *redis.Client
}

// NewSessions returns a session store that uses db.
func NewSessions(db *redis.Client) *Sessions { return &Sessions{db: db} }

func sessionKey(id string) string  { return "session:" + id }
func userKey(userID string) string { return "user_sessions:" + userID }
func hashSecret(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// Create starts a session and returns its ID and refresh token.
func (s *Sessions) Create(ctx context.Context, userID string) (sessionID, refresh string, err error) {
	sessionID, secret := rand.Text(), rand.Text()
	_, err = s.db.TxPipelined(ctx, func(p redis.Pipeliner) error {
		p.HSet(ctx, sessionKey(sessionID), "user", userID, "hash", hashSecret(secret))
		p.Expire(ctx, sessionKey(sessionID), RefreshTTL)
		p.SAdd(ctx, userKey(userID), sessionID)
		p.Expire(ctx, userKey(userID), RefreshTTL)
		return nil
	})
	if err != nil {
		return "", "", fmt.Errorf("create session: %w", err)
	}
	return sessionID, sessionID + "." + secret, nil
}

// rotate replaces the secret of a session in one step. A wrong secret means the
// token was already used, so the whole session is deleted.
var rotate = redis.NewScript(`
local s = redis.call('HMGET', KEYS[1], 'user', 'hash')
if not s[1] then return false end
local index = 'user_sessions:' .. s[1]
if s[2] ~= ARGV[1] then
  redis.call('DEL', KEYS[1])
  redis.call('SREM', index, ARGV[4])
  return false
end
redis.call('HSET', KEYS[1], 'hash', ARGV[2])
redis.call('EXPIRE', KEYS[1], ARGV[3])
redis.call('EXPIRE', index, ARGV[3])
return s[1]
`)

// Rotate exchanges a refresh token for a new one.
func (s *Sessions) Rotate(ctx context.Context, refresh string) (userID, sessionID, next string, err error) {
	sessionID, secret, ok := strings.Cut(refresh, ".")
	if !ok || sessionID == "" || secret == "" {
		return "", "", "", ErrInvalidToken
	}
	newSecret := rand.Text()
	userID, err = rotate.Run(ctx, s.db, []string{sessionKey(sessionID)},
		hashSecret(secret), hashSecret(newSecret), int(RefreshTTL.Seconds()), sessionID).Text()
	if errors.Is(err, redis.Nil) {
		return "", "", "", ErrInvalidToken
	}
	if err != nil {
		return "", "", "", fmt.Errorf("rotate session: %w", err)
	}
	return userID, sessionID, sessionID + "." + newSecret, nil
}

// Active reports whether the session still exists.
func (s *Sessions) Active(ctx context.Context, sessionID string) (bool, error) {
	n, err := s.db.Exists(ctx, sessionKey(sessionID)).Result()
	if err != nil {
		return false, fmt.Errorf("check session: %w", err)
	}
	return n == 1, nil
}

// Revoke ends one session.
func (s *Sessions) Revoke(ctx context.Context, userID, sessionID string) error {
	_, err := s.db.TxPipelined(ctx, func(p redis.Pipeliner) error {
		p.Del(ctx, sessionKey(sessionID))
		p.SRem(ctx, userKey(userID), sessionID)
		return nil
	})
	if err != nil {
		return fmt.Errorf("revoke session: %w", err)
	}
	return nil
}

var revokeAll = redis.NewScript(`
for _, id in ipairs(redis.call('SMEMBERS', KEYS[1])) do
  redis.call('DEL', 'session:' .. id)
end
return redis.call('DEL', KEYS[1])
`)

// RevokeAll ends every session of a user.
func (s *Sessions) RevokeAll(ctx context.Context, userID string) error {
	if err := revokeAll.Run(ctx, s.db, []string{userKey(userID)}).Err(); err != nil {
		return fmt.Errorf("revoke sessions: %w", err)
	}
	return nil
}
