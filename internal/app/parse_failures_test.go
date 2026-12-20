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

func TestParseFailures(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the parse failure test")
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
		"parsefail_"+suffix).Scan(&accountID); err != nil {
		t.Fatalf("insert account: %v", err)
	}
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id = $1`, accountID)
	}()

	a := New(db, config.Config{})
	host := "bad-" + suffix + ".example"
	if err := a.RecordParseFailure(ctx, accountID, "https://"+host+"/video", "timeout"); err != nil {
		t.Fatalf("record: %v", err)
	}
	var recordedAccount int64
	if err := db.Admin.QueryRow(ctx,
		`SELECT account_id FROM parse_failures WHERE host = $1 AND error_code = 'timeout'`,
		host).Scan(&recordedAccount); err != nil {
		t.Fatalf("recorded row: %v", err)
	}
	if recordedAccount != accountID {
		t.Fatalf("recorded account = %d, want %d", recordedAccount, accountID)
	}
	items, err := a.AdminParseFailures(ctx, 50)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	found := false
	for _, item := range items {
		if item.Host == host && item.ErrorCode == "timeout" && item.Count == 1 {
			found = true
		}
	}
	if !found {
		t.Fatalf("failure missing: %+v", items)
	}
}
