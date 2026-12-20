package app

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestAuthenticateKeysRejectsOversizedKeys(t *testing.T) {
	a := &App{}
	_, err := a.AuthenticateKeys(context.Background(), 1,
		strings.Repeat("k", 513), strings.Repeat("k", 513))
	if !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("oversized key error = %v", err)
	}
}
