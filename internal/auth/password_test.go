package auth

import (
	"errors"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestNormalizeEmail(t *testing.T) {
	if got, err := NormalizeEmail(" Ana@Example.com "); err != nil || got != "ana@example.com" {
		t.Fatalf("NormalizeEmail() = %q, %v", got, err)
	}
	for _, bad := range []string{"", "ana", "Ana <ana@example.com>", strings.Repeat("a", 250) + "@example.com"} {
		if _, err := NormalizeEmail(bad); !errors.Is(err, ErrInvalidEmail) {
			t.Errorf("NormalizeEmail(%q) error = %v", bad, err)
		}
	}
}

func TestHashPassword(t *testing.T) {
	password := strings.Repeat("p", 12)
	hash, err := HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	if cost, err := bcrypt.Cost([]byte(hash)); err != nil || cost != 12 {
		t.Fatalf("cost = %d, %v", cost, err)
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		t.Fatal("hash does not match the password")
	}
	for _, bad := range []string{"short", strings.Repeat("p", 73)} {
		if _, err := HashPassword(bad); !errors.Is(err, ErrInvalidPassword) {
			t.Errorf("HashPassword(%d bytes) error = %v", len(bad), err)
		}
	}
}
