package app

import (
	"context"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"hili/internal/config"
	"hili/internal/database"
)

func TestUpdateLocation(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the location test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := database.Open(ctx, config.Database{URL: appDSN, AdminURL: adminDSN, MaxConns: 4})
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer db.Close()

	suffix := strconv.FormatInt(time.Now().UnixNano(), 36)
	var accountID, uid int64
	if err := db.Admin.QueryRow(ctx,
		`INSERT INTO accounts (username, password_hash) VALUES ($1, 'x') RETURNING id, uid`,
		"loc_"+suffix).Scan(&accountID, &uid); err != nil {
		t.Fatalf("insert account: %v", err)
	}
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id = $1`, accountID)
	}()
	profileID := mustProfile(t, ctx, db, accountID)

	a := New(db, config.Config{})
	acc, err := a.UpdateLocation(ctx, accountID, profileID, " 杭州 ", "127.0.0.1")
	if err != nil {
		t.Fatalf("update location: %v", err)
	}
	if acc.LocationCity == nil || *acc.LocationCity != "杭州" {
		t.Fatalf("account location = %+v", acc.LocationCity)
	}
	space, err := a.UserSpace(ctx, uid)
	if err != nil || space.User.LocationCity == nil || *space.User.LocationCity != "杭州" {
		t.Fatalf("space location = %+v err=%v", space, err)
	}
	if _, err := a.UpdateLocation(ctx, accountID, profileID, strings.Repeat("城", 41), "127.0.0.1"); err == nil {
		t.Fatal("overlong city accepted")
	}
}
