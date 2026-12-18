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

type fakeGeo struct{ value string }

func (f fakeGeo) Lookup(string) string { return f.value }

func TestIPLocationOnLoginAndSpace(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the geo test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := database.Open(ctx, config.Database{URL: appDSN, AdminURL: adminDSN, MaxConns: 4})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Admin.Exec(ctx,
		`UPDATE site_settings SET value = 'true'::jsonb WHERE key IN ('setup_completed','registration_open')`); err != nil {
		t.Fatal(err)
	}
	a := New(db, config.Config{})
	a.Geo = fakeGeo{value: "中国 · 浙江 · 杭州"}
	suffix := strconv.FormatInt(time.Now().UnixNano(), 36)
	username := "geo_" + suffix
	session, err := a.Register(ctx, RegisterInput{Username: username, Password: "password-123456"}, "203.0.113.9", "test")
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id = $1`, session.Account.ID)
	}()
	if session.Account.IPLocation == nil || *session.Account.IPLocation != "中国 · 浙江 · 杭州" {
		t.Fatalf("register location = %v", session.Account.IPLocation)
	}
	login, err := a.Login(ctx, username, "password-123456", "203.0.113.10", "test")
	if err != nil {
		t.Fatal(err)
	}
	if login.Account.IPLocation == nil || *login.Account.IPLocation != "中国 · 浙江 · 杭州" {
		t.Fatalf("login location = %v", login.Account.IPLocation)
	}
	space, err := a.UserSpace(ctx, session.Account.UID)
	if err != nil || space.User.IPLocation == nil || *space.User.IPLocation != "中国 · 浙江 · 杭州" {
		t.Fatalf("space location = %+v err=%v", space, err)
	}
}
