package app

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"hili/internal/config"
	"hili/internal/database"
	"hili/internal/source"
)

func TestDanmakuFlow(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the danmaku test")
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
		"dm_"+suffix).Scan(&accountID, &uid); err != nil {
		t.Fatalf("insert account: %v", err)
	}
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM videos WHERE uploader_uid = $1`, uid)
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id = $1`, accountID)
	}()
	profileID := mustProfile(t, ctx, db, accountID)

	a := New(db, config.Config{})
	a.Source = fakeResolver{result: &source.Result{
		Platform: "demo", VideoID: "dm" + suffix, SourceURL: "https://example.com/dm",
		Title:   "弹幕测试",
		Streams: []source.Stream{{Quality: "720p", Mode: "direct", URL: "https://cdn.example/d.mp4"}},
	}}
	video, err := a.PublishVideo(ctx, accountID, uid, profileID, PublishVideoInput{URL: "https://example.com/dm"}, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}

	d, err := a.SendDanmaku(ctx, accountID, profileID, video.ID, 1.5, "第一条弹幕", "#ffffff", "scroll", "127.0.0.1")
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	if d.Content != "第一条弹幕" || d.Time != 1.5 {
		t.Fatalf("danmaku = %+v", d)
	}
	items, err := a.Danmaku(ctx, video.ID)
	if err != nil || len(items) != 1 {
		t.Fatalf("list len=%d err=%v", len(items), err)
	}
	if _, err := a.SendDanmaku(ctx, accountID, profileID, video.ID, 1, "x", "not-a-color", "scroll", ""); err == nil {
		t.Fatal("invalid color accepted")
	}
}
