package database_test

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// TestProfileIsolation is the acceptance test for the RLS contract.
// It needs a migrated database and two roles: the runtime role must not have
// BYPASSRLS, the admin role must have it.
//
//	HILI_TEST_DATABASE_URL=postgres://hili_app:...@127.0.0.1:5432/hili?sslmode=disable
//	HILI_TEST_ADMIN_URL=postgres://hili_admin:...@127.0.0.1:5432/hili?sslmode=disable
//	go test ./internal/database -run TestProfileIsolation -v
func TestProfileIsolation(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the RLS test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	app, err := pgx.Connect(ctx, appDSN)
	if err != nil {
		t.Fatalf("connect app role: %v", err)
	}
	defer app.Close(ctx)
	admin, err := pgx.Connect(ctx, adminDSN)
	if err != nil {
		t.Fatalf("connect admin role: %v", err)
	}
	defer admin.Close(ctx)

	suffix := strconv.FormatInt(time.Now().UnixNano(), 36)
	makeProfile := func(label string) (accountID int64, profileID uuid.UUID) {
		var uid int64
		if err := admin.QueryRow(ctx,
			`INSERT INTO accounts (username, password_hash) VALUES ($1, 'x') RETURNING id, uid`,
			"rls_"+label+"_"+suffix).Scan(&accountID, &uid); err != nil {
			t.Fatalf("insert account: %v", err)
		}
		if err := admin.QueryRow(ctx,
			`INSERT INTO profiles (account_id, name, is_default) VALUES ($1, $2, true) RETURNING id`,
			accountID, "p_"+label).Scan(&profileID); err != nil {
			t.Fatalf("insert profile: %v", err)
		}
		return accountID, profileID
	}

	accA, profileA := makeProfile("a")
	accB, profileB := makeProfile("b")
	defer func() {
		_, _ = admin.Exec(context.Background(), `DELETE FROM accounts WHERE id IN ($1, $2)`, accA, accB)
	}()

	// Seed one like per profile through the bypass role.
	for _, pid := range []uuid.UUID{profileA, profileB} {
		if _, err := admin.Exec(ctx,
			`INSERT INTO profile_events (profile_id, event_type) VALUES ($1, 'like')`, pid); err != nil {
			t.Fatalf("seed event: %v", err)
		}
	}

	scope := func(accountID int64, profileID uuid.UUID) pgx.Tx {
		t.Helper()
		tx, err := app.Begin(ctx)
		if err != nil {
			t.Fatalf("begin: %v", err)
		}
		if _, err := tx.Exec(ctx,
			`SELECT set_config('app.current_account_id', $1, true),
			        set_config('app.current_profile_id', $2, true)`,
			strconv.FormatInt(accountID, 10), profileID.String()); err != nil {
			t.Fatalf("set scope: %v", err)
		}
		return tx
	}

	// 1. Profile A only sees its own event.
	tx := scope(accA, profileA)
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM profile_events`).Scan(&count); err != nil {
		t.Fatalf("count as A: %v", err)
	}
	if count != 1 {
		t.Fatalf("profile A sees %d events, want 1", count)
	}

	// 2. Profiles are filtered by account, not by profile.
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM profiles`).Scan(&count); err != nil {
		t.Fatalf("count profiles: %v", err)
	}
	if count != 1 {
		t.Fatalf("account A sees %d profiles, want 1", count)
	}

	// 3. Writing a row for another profile is rejected by WITH CHECK.
	// The failed statement aborts this transaction, so roll it back before
	// running anything else.
	if _, err := tx.Exec(ctx,
		`INSERT INTO profile_events (profile_id, event_type) VALUES ($1, 'like')`, profileB); err == nil {
		t.Fatal("insert for profile B succeeded under profile A scope")
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatalf("rollback after expected violation: %v", err)
	}

	// 4. The setting was transaction local. A fresh unscoped transaction sees
	// nothing, which is the failure-closed path.
	if err := app.QueryRow(ctx, `SELECT count(*) FROM profile_events`).Scan(&count); err != nil {
		t.Fatalf("unscoped count: %v", err)
	}
	if count != 0 {
		t.Fatalf("unscoped transaction sees %d events, want 0", count)
	}

	// 5. Profile B sees its own row and not A's.
	tx = scope(accB, profileB)
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM profile_events`).Scan(&count); err != nil {
		t.Fatalf("count as B: %v", err)
	}
	if count != 1 {
		t.Fatalf("profile B sees %d events, want 1", count)
	}
	_ = tx.Rollback(ctx)
}
