package auth

import (
	"crypto/rsa"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// AccessTTL is the lifetime of an access token.
const AccessTTL = 15 * time.Minute

const issuer = "zentry-grid"

// ErrInvalidToken covers every reason to reject a token.
var ErrInvalidToken = errors.New("invalid token")

// Claims is the content of an access token.
type Claims struct {
	jwt.RegisteredClaims
	SessionID string   `json:"sid"`
	Roles     []string `json:"roles"`
}

// Tokens signs and verifies RS256 access tokens.
type Tokens struct {
	key *rsa.PrivateKey
}

// NewTokens reads a PEM encoded RSA private key.
func NewTokens(pem []byte) (*Tokens, error) {
	key, err := jwt.ParseRSAPrivateKeyFromPEM(pem)
	if err != nil {
		return nil, fmt.Errorf("signing key: %w", err)
	}
	if key.N.BitLen() < 2048 {
		return nil, errors.New("signing key: at least 2048 bits are required")
	}
	return &Tokens{key: key}, nil
}

// Sign issues an access token that expires AccessTTL after now.
func (t *Tokens) Sign(userID, sessionID string, roles []string, now time.Time) (string, error) {
	claims := Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    issuer,
			Subject:   userID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(AccessTTL)),
		},
		SessionID: sessionID,
		Roles:     roles,
	}
	return jwt.NewWithClaims(jwt.SigningMethodRS256, claims).SignedString(t.key)
}

// Verify checks the signature, algorithm, issuer and expiry of a token.
func (t *Tokens) Verify(token string) (Claims, error) {
	var claims Claims
	_, err := jwt.ParseWithClaims(token, &claims,
		func(*jwt.Token) (any, error) { return &t.key.PublicKey, nil },
		jwt.WithValidMethods([]string{"RS256"}),
		jwt.WithIssuer(issuer),
		jwt.WithExpirationRequired(),
		jwt.WithStrictDecoding(),
	)
	if err != nil || claims.Subject == "" || claims.SessionID == "" {
		return Claims{}, ErrInvalidToken
	}
	return claims, nil
}
