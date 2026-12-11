package auth

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/leanovate/gopter"
	"github.com/leanovate/gopter/gen"
	"github.com/leanovate/gopter/prop"
)

// testKey generates a key so that none is stored in the repository.
func testKey(t *testing.T, bits int) []byte {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, bits)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
}

func testTokens(t *testing.T) *Tokens {
	t.Helper()
	tokens, err := NewTokens(testKey(t, 2048))
	if err != nil {
		t.Fatal(err)
	}
	return tokens
}

func TestTokenProperties(t *testing.T) {
	tokens, other := testTokens(t), testTokens(t)
	properties := gopter.NewProperties(nil)
	id := gen.Identifier()

	properties.Property("a signed token verifies with the same content", prop.ForAll(
		func(user, session string, roles []string) bool {
			token, err := tokens.Sign(user, session, roles, time.Now())
			if err != nil {
				return false
			}
			c, err := tokens.Verify(token)
			return err == nil && c.Subject == user && c.SessionID == session && slices.Equal(c.Roles, roles)
		}, id, id, gen.SliceOf(id)))

	properties.Property("a changed token is rejected", prop.ForAll(
		func(user string, position int) bool {
			token, err := tokens.Sign(user, "session", nil, time.Now())
			if err != nil {
				return false
			}
			i := position % len(token)
			replacement := byte('A')
			if token[i] == replacement {
				replacement = 'B'
			}
			_, err = tokens.Verify(token[:i] + string(replacement) + token[i+1:])
			return err != nil
		}, id, gen.IntRange(0, 10000)))

	properties.Property("an expired token or another key is rejected", prop.ForAll(
		func(user string, age int64) bool {
			expired, err1 := tokens.Sign(user, "session", nil, time.Now().Add(-AccessTTL-time.Duration(age)*time.Second))
			foreign, err2 := other.Sign(user, "session", nil, time.Now())
			if err1 != nil || err2 != nil {
				return false
			}
			_, err1 = tokens.Verify(expired)
			_, err2 = tokens.Verify(foreign)
			return err1 != nil && err2 != nil
		}, id, gen.Int64Range(1, 1_000_000)))

	properties.TestingRun(t)
}

func TestVerifyAcceptsOnlyRS256(t *testing.T) {
	tokens := testTokens(t)
	claims := Claims{
		RegisteredClaims: jwt.RegisteredClaims{Issuer: issuer, Subject: "u", ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute))},
		SessionID:        "s",
	}
	hmac, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(rand.Text()))
	if err != nil {
		t.Fatal(err)
	}
	none, err := jwt.NewWithClaims(jwt.SigningMethodNone, claims).SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatal(err)
	}
	rs512, err := jwt.NewWithClaims(jwt.SigningMethodRS512, claims).SignedString(tokens.key)
	if err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{hmac, none, rs512, strings.Repeat("x", 20)} {
		if _, err := tokens.Verify(token); err == nil {
			t.Errorf("Verify(%.20s...) accepted", token)
		}
	}
}

func TestNewTokensRejectsBadKeys(t *testing.T) {
	for _, key := range [][]byte{nil, testKey(t, 1024)} {
		if _, err := NewTokens(key); err == nil {
			t.Error("NewTokens accepted a bad key")
		}
	}
}
