package app

import (
	"context"
	"errors"
	"os"
	"strconv"
	"testing"
	"time"

	"hili/internal/auth"
	"hili/internal/config"
	"hili/internal/database"
)

func TestDeviceSessions(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the session test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	db, err := database.Open(ctx, config.Database{URL: appDSN, AdminURL: adminDSN, MaxConns: 4})
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer db.Close()

	if _, err := db.Admin.Exec(ctx,
		`UPDATE site_settings SET value = 'true'::jsonb WHERE key IN ('setup_completed', 'registration_open')`); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{}
	cfg.Auth.JWTSecret = "session-test-secret-that-is-long-enough-for-hs256"
	cfg.Server.BaseURL = "http://127.0.0.1:8080"
	a := New(db, cfg)

	suffix := strconv.FormatInt(time.Now().UnixNano(), 36)
	username := "sess_" + suffix
	first, err := a.Register(ctx, RegisterInput{
		Username: username, Password: "initial-password-123",
	}, "127.0.0.1", "Browser One")
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	accountID := first.Account.ID
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id = $1`, accountID)
	}()
	if first.SessionID.String() == "00000000-0000-0000-0000-000000000000" {
		t.Fatal("register did not return a session id")
	}

	second, err := a.Login(ctx, username, "initial-password-123", "10.0.0.2", "Browser Two")
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if second.SessionID == first.SessionID {
		t.Fatal("two logins shared a session id")
	}

	list, err := a.ListSessions(ctx, accountID, second.SessionID)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("sessions = %+v", list)
	}
	currentCount := 0
	for _, item := range list {
		if item.Current {
			currentCount++
			if item.ID != second.SessionID {
				t.Fatalf("wrong current session: %+v", item)
			}
		}
	}
	if currentCount != 1 {
		t.Fatalf("current sessions = %d", currentCount)
	}

	ok, err := a.SessionValid(ctx, second.SessionID, accountID, second.Account.TokenVersion)
	if err != nil || !ok {
		t.Fatalf("second session valid = %v err=%v", ok, err)
	}
	if err := a.RevokeSession(ctx, accountID, second.DefaultProfileID, first.SessionID, "127.0.0.1"); err != nil {
		t.Fatalf("revoke first: %v", err)
	}
	if ok, _ := a.SessionValid(ctx, first.SessionID, accountID, first.Account.TokenVersion); ok {
		t.Fatal("revoked session still valid")
	}
	if err := a.RevokeSession(ctx, accountID, second.DefaultProfileID, first.SessionID, "127.0.0.1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("double revoke = %v", err)
	}

	third, err := a.Login(ctx, username, "initial-password-123", "10.0.0.3", "Browser Three")
	if err != nil {
		t.Fatal(err)
	}
	revoked, err := a.RevokeOtherSessions(ctx, accountID, third.DefaultProfileID, third.SessionID, "127.0.0.1")
	if err != nil || revoked != 1 {
		t.Fatalf("revoke others = %d err=%v", revoked, err)
	}
	if ok, _ := a.SessionValid(ctx, second.SessionID, accountID, second.Account.TokenVersion); ok {
		t.Fatal("other session survived revoke-others")
	}
	if ok, _ := a.SessionValid(ctx, third.SessionID, accountID, third.Account.TokenVersion); !ok {
		t.Fatal("current session was revoked by revoke-others")
	}

	// Password change revokes every old session and issues a new one.
	newToken, newSession, err := a.ChangePassword(ctx, accountID, third.DefaultProfileID,
		"initial-password-123", "changed-password-456", "10.0.0.3", "Browser Three")
	if err != nil {
		t.Fatalf("change password: %v", err)
	}
	if ok, _ := a.SessionValid(ctx, third.SessionID, accountID, third.Account.TokenVersion); ok {
		t.Fatal("old session survived password change")
	}
	claims, err := auth.ParseToken(cfg.Auth.JWTSecret, newToken)
	if err != nil {
		t.Fatal(err)
	}
	if ok, _ := a.SessionValid(ctx, newSession, accountID, claims.TokenVersion); !ok {
		t.Fatal("new session after password change is invalid")
	}

	// Active sessions are capped: a new login keeps the current session and
	// revokes the oldest excess rows.
	if _, err := db.Admin.Exec(ctx,
		`INSERT INTO account_sessions (account_id, token_version, user_agent)
		 SELECT $1, 0, 'bulk-' || g FROM generate_series(1, 60) g`, accountID); err != nil {
		t.Fatalf("insert bulk sessions: %v", err)
	}
	fourth, err := a.Login(ctx, username, "changed-password-456", "10.0.0.4", "Browser Four")
	if err != nil {
		t.Fatalf("login after bulk sessions: %v", err)
	}
	var active int
	if err := db.Admin.QueryRow(ctx,
		`SELECT count(*) FROM account_sessions WHERE account_id = $1 AND revoked_at IS NULL`,
		accountID).Scan(&active); err != nil {
		t.Fatal(err)
	}
	if active != maxActiveSessionsPerAccount {
		t.Fatalf("active sessions = %d, want %d", active, maxActiveSessionsPerAccount)
	}
	if ok, _ := a.SessionValid(ctx, fourth.SessionID, accountID, fourth.Account.TokenVersion); !ok {
		t.Fatal("new session was revoked by cap")
	}
}
