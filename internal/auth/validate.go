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
		return errors.New("邮箱不能为空")
	}
	if len(email) > 254 {
		return errors.New("邮箱地址过长")
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || !strings.Contains(email, "@") {
		return errors.New("邮箱格式不正确")
	}
	return nil
}
