package auth

import (
	"errors"
	"net/mail"
	"strings"
)

// ValidEmail rejects display-name forms and surrounding whitespace. It is a
// format check, not deliverability.
func ValidEmail(email string) error {
	email = strings.TrimSpace(email)
	if email == "" {
		return errors.New("email is required")
	}
	if len(email) > 254 {
		return errors.New("email is too long")
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || !strings.Contains(email, "@") {
		return errors.New("email is not valid")
	}
	return nil
}
