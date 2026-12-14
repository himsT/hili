package app

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"hili/internal/config"
	"hili/internal/database"
)

func TestAuditCleanup(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the cleanup test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := database.Open(ctx, config.Database{URL: appDSN, AdminURL: adminDSN, MaxConns: 4})
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer db.Close()

	suffix := strconv.FormatInt(time.Now().UnixNano(), 36)
	var accountID int64
	if err := db.Admin.QueryRow(ctx,
		`INSERT INTO accounts (username, password_hash) VALUES ($1, 'x') RETURNING id`,
		"cleanup_"+suffix).Scan(&accountID); err != nil {
		t.Fatalf("insert account: %v", err)
	}
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id = $1`, accountID)
		_ = aResetRetention(ctx, db)
	}()
	profileID := mustProfile(t, ctx, db, accountID)

	var oldID, newID int64
	if err := db.Admin.QueryRow(ctx,
		`INSERT INTO audit_logs (profile_id, account_id, action, created_at)
		 VALUES ($1, $2, 'test.old', now() - interval '60 days') RETURNING id`,
		profileID, accountID).Scan(&oldID); err != nil {
		t.Fatalf("insert old log: %v", err)
	}
	if err := db.Admin.QueryRow(ctx,
		`INSERT INTO audit_logs (profile_id, account_id, action, created_at)
		 VALUES ($1, $2, 'test.new', now()) RETURNING id`,
		profileID, accountID).Scan(&newID); err != nil {
		t.Fatalf("insert new log: %v", err)
	}

	a := New(db, config.Config{})
	if err := a.SetSiteSetting(ctx, "audit_log_retention_days", 30); err != nil {
		t.Fatalf("set retention: %v", err)
	}
	deleted, err := a.CleanupAuditLogs(ctx)
	if err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	if deleted < 1 {
		t.Fatalf("deleted = %d, want at least the old row", deleted)
	}
	var oldCount, newCount int
	if err := db.Admin.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE id = $1`, oldID).Scan(&oldCount); err != nil {
		t.Fatal(err)
	}
	if err := db.Admin.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE id = $1`, newID).Scan(&newCount); err != nil {
		t.Fatal(err)
	}
	if oldCount != 0 || newCount != 1 {
		t.Fatalf("old=%d new=%d", oldCount, newCount)
	}
}

func aResetRetention(ctx context.Context, db *database.DB) error {
	_, err := db.Admin.Exec(ctx,
		`UPDATE site_settings SET value = 'null'::jsonb WHERE key = 'audit_log_retention_days'`)
	return err
}
