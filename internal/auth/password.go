// Package auth handles passwords, tokens and sessions.
package auth

import (
	"crypto/rand"
	"errors"
	"net/mail"
	"strings"
	"sync"

	"golang.org/x/crypto/bcrypt"
)

const (
	bcryptCost  = 12
	minPassword = 8
	maxPassword = 72 // bcrypt ignores anything longer
)

// Validation errors. Their text is safe to show to clients.
var (
	ErrInvalidEmail    = errors.New("invalid email")
	ErrInvalidPassword = errors.New("password must be 8 to 72 bytes")
)

// NormalizeEmail validates an address and returns it in lowercase.
func NormalizeEmail(email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email || len(email) > 254 {
		return "", ErrInvalidEmail
	}
	return email, nil
}

// HashPassword validates a password and returns its bcrypt hash.
func HashPassword(password string) (string, error) {
	if len(password) < minPassword || len(password) > maxPassword {
		return "", ErrInvalidPassword
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	return string(hash), err
}

// dummyHash lets a login for a missing account cost as much as a real one.
var dummyHash = sync.OnceValue(func() []byte {
	hash, err := bcrypt.GenerateFromPassword([]byte(rand.Text()), bcryptCost)
	if err != nil {
		panic(err)
	}
	return hash
})

// CheckPassword reports whether password matches hash. An empty hash never
// matches, but takes the same time as a wrong password.
func CheckPassword(hash, password string) bool {
	known := hash != "" && len(password) <= maxPassword
	target := []byte(hash)
	if !known {
		target = dummyHash()
	}
	err := bcrypt.CompareHashAndPassword(target, []byte(password))
	return known && err == nil
}
