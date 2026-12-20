package app

import (
	"context"
	"errors"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"hili/internal/config"
	"hili/internal/database"
	"hili/internal/mail"
)

type fakeMailer struct {
	sent []mail.Message
	err  error
}

func (f *fakeMailer) Send(_ context.Context, msg mail.Message) error {
	if f.err != nil {
		return f.err
	}
	f.sent = append(f.sent, msg)
	return nil
}

func (f *fakeMailer) lastToken(t *testing.T, path string) string {
	t.Helper()
	if len(f.sent) == 0 {
		t.Fatal("no mail was sent")
	}
	body := f.sent[len(f.sent)-1].Text
	re := regexp.MustCompile(regexp.QuoteMeta(path) + `\?token=([A-Za-z0-9_-]+)`)
	match := re.FindStringSubmatch(body)
	if len(match) != 2 {
		t.Fatalf("no token in mail: %s", body)
	}
	raw, err := url.QueryUnescape(match[1])
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestEmailVerificationAndPasswordReset(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the token test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	db, err := database.Open(ctx, config.Database{URL: appDSN, AdminURL: adminDSN, MaxConns: 4})
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer db.Close()

	// Registration needs setup to be marked complete and registration open.
	// Leave those on: SetupRequired also checks whether any account exists, so
	// other tests do not depend on them being false.
	if _, err := db.Admin.Exec(ctx,
		`UPDATE site_settings SET value = 'true'::jsonb WHERE key IN ('setup_completed', 'registration_open')`); err != nil {
		t.Fatal(err)
	}

	cfg := config.Config{}
	cfg.Server.BaseURL = "http://127.0.0.1:8080"
	a := New(db, cfg)
	mailer := &fakeMailer{}
	a.Mail = mailer
	a.settings.invalidate()

	suffix := strconv.FormatInt(time.Now().UnixNano(), 36)
	username := "mail_" + suffix
	email := username + "@example.test"
	password := "initial-password-123"
	session, err := a.Register(ctx, RegisterInput{Username: username, Password: password, Email: email}, "127.0.0.1", "test-agent")
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	accountID := session.Account.ID
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id = $1`, accountID)
	}()
	if session.Account.EmailVerifiedAt != nil {
		t.Fatal("new account should be unverified")
	}

	// The setting may or may not be enabled while packages run in parallel.
	// Send explicitly and use the newest token either way.
	if err := a.SendVerificationEmail(ctx, accountID, "127.0.0.1"); err != nil {
		t.Fatalf("send verification: %v", err)
	}
	verifyToken := mailer.lastToken(t, "/verify-email")
	if err := a.VerifyEmail(ctx, verifyToken, "127.0.0.1"); err != nil {
		t.Fatalf("verify: %v", err)
	}
	verified, err := a.AccountByID(ctx, accountID)
	if err != nil {
		t.Fatal(err)
	}
	if verified.EmailVerifiedAt == nil {
		t.Fatal("email_verified_at was not set")
	}
	if err := a.VerifyEmail(ctx, verifyToken, "127.0.0.1"); err == nil {
		t.Fatal("verification token reused")
	}
	if err := a.VerifyEmail(ctx, "not-a-token", "127.0.0.1"); err == nil {
		t.Fatal("bogus verification token accepted")
	}

	plain1, err := a.IssueAPIKey(ctx, accountID, session.DefaultProfileID, 1, "127.0.0.1")
	if err != nil {
		t.Fatalf("issue key 1: %v", err)
	}
	plain2, err := a.IssueAPIKey(ctx, accountID, session.DefaultProfileID, 2, "127.0.0.1")
	if err != nil {
		t.Fatalf("issue key 2: %v", err)
	}
	if _, err := a.AuthenticateKeys(ctx, session.Account.UID, plain1, plain2); err != nil {
		t.Fatalf("api keys before reset: %v", err)
	}

	beforeReset := len(mailer.sent)
	if err := a.ForgotPassword(ctx, strings.ToUpper(email), "127.0.0.1"); err != nil {
		t.Fatalf("forgot: %v", err)
	}
	if len(mailer.sent) != beforeReset+1 {
		t.Fatalf("reset mail count = %d", len(mailer.sent)-beforeReset)
	}
	resetToken := mailer.lastToken(t, "/reset-password")
	newPassword := "brand-new-password-456"
	if err := a.ResetPassword(ctx, resetToken, newPassword, "127.0.0.1"); err != nil {
		t.Fatalf("reset: %v", err)
	}
	if _, err := a.Login(ctx, username, password, "127.0.0.1", "test-agent"); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("old password still works: %v", err)
	}
	if _, err := a.Login(ctx, username, newPassword, "127.0.0.1", "test-agent"); err != nil {
		t.Fatalf("new password login: %v", err)
	}
	if err := a.ResetPassword(ctx, resetToken, "another-password-789", "127.0.0.1"); err == nil {
		t.Fatal("reset token reused")
	}
	if _, err := a.AuthenticateKeys(ctx, session.Account.UID, plain1, plain2); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("api keys survived password reset: %v", err)
	}
	keys, err := a.ListAPIKeys(ctx, accountID)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range keys {
		if key.Present || key.Note != nil || key.CreatedAt != nil {
			t.Fatalf("api key metadata survived reset: %+v", key)
		}
	}

	// Unknown addresses must not reveal anything and must not send mail.
	count := len(mailer.sent)
	if err := a.ForgotPassword(ctx, "missing-"+suffix+"@example.test", "127.0.0.1"); err != nil {
		t.Fatalf("unknown forgot: %v", err)
	}
	if len(mailer.sent) != count {
		t.Fatal("mail sent for unknown address")
	}

	// Expired tokens are rejected.
	rawExpired, hashExpired, err := newAccountToken()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Admin.Exec(ctx,
		`INSERT INTO account_tokens (account_id, purpose, token_hash, email, expires_at)
		 VALUES ($1, 'verify_email', $2, $3, $4)`,
		accountID, hashExpired, email, time.Now().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := a.VerifyEmail(ctx, rawExpired, "127.0.0.1"); err == nil {
		t.Fatal("expired token accepted")
	}

	// Changing email requires the current password and resets verification.
	if _, err := a.UpdateEmail(ctx, accountID, session.DefaultProfileID, "new-"+email, "wrong-password", "127.0.0.1"); err == nil {
		t.Fatal("email changed without correct password")
	}
	updated, err := a.UpdateEmail(ctx, accountID, session.DefaultProfileID, "new-"+email, newPassword, "127.0.0.1")
	if err != nil {
		t.Fatalf("update email: %v", err)
	}
	if updated.Email == nil || *updated.Email != "new-"+email || updated.EmailVerifiedAt != nil {
		t.Fatalf("updated account = %+v", updated)
	}
}
