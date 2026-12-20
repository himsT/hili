package auth

import (
	"strings"
	"testing"
	"time"
)

func TestTokenRoundTrip(t *testing.T) {
	secret := "a-secret-long-enough-for-hs256-signing"
	raw, err := IssueToken(secret, time.Hour, 42, 7, 3, "session-1")
	if err != nil {
		t.Fatal(err)
	}
	claims, err := ParseToken(secret, raw)
	if err != nil {
		t.Fatal(err)
	}
	id, err := AccountID(claims)
	if err != nil {
		t.Fatal(err)
	}
	if id != 42 || claims.UID != 7 || claims.TokenVersion != 3 || claims.SessionID != "session-1" {
		t.Fatalf("claims mismatch: id=%d uid=%d tv=%d", id, claims.UID, claims.TokenVersion)
	}
}

func TestTokenWrongSecret(t *testing.T) {
	raw, _ := IssueToken("secret-one-long-enough-for-hs256-xxxx", time.Hour, 1, 1, 0, "session-1")
	if _, err := ParseToken("secret-two-long-enough-for-hs256-yyyy", raw); err == nil {
		t.Fatal("token accepted with a different secret")
	}
}

func TestTokenExpired(t *testing.T) {
	secret := "a-secret-long-enough-for-hs256-signing"
	raw, err := IssueToken(secret, -time.Minute, 1, 1, 0, "session-1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseToken(secret, raw); err == nil {
		t.Fatal("expired token accepted")
	}
}

func TestTokenOversizedRejected(t *testing.T) {
	secret := "a-secret-long-enough-for-hs256-signing"
	if _, err := ParseToken(secret, "a"+strings.Repeat("b", 5000)); err == nil {
		t.Fatal("oversized token accepted")
	}
}
