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

func TestWatchProgressFlow(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the watch test")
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
		"watch_"+suffix).Scan(&accountID, &uid); err != nil {
		t.Fatalf("insert account: %v", err)
	}
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM videos WHERE uploader_uid = $1`, uid)
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id = $1`, accountID)
	}()
	profileID := mustProfile(t, ctx, db, accountID)

	a := New(db, config.Config{})
	a.Source = fakeResolver{result: &source.Result{
		Platform: "demo", VideoID: "watch" + suffix, SourceURL: "https://example.com/watch",
		Title: "续看测试", DurationSeconds: 100,
		Streams: []source.Stream{{Quality: "720p", Mode: "direct", URL: "https://cdn.example/w.mp4"}},
	}}
	video, err := a.PublishVideo(ctx, accountID, uid, profileID, PublishVideoInput{URL: "https://example.com/watch"}, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}

	if err := a.SaveWatchProgress(ctx, accountID, profileID, video.ID, 10, 100); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		t.Fatal(err)
	}
	items, err := a.ContinueWatching(database.WithTx(ctx, tx), profileID, 12)
	_ = tx.Rollback(ctx)
	if err != nil || len(items) != 1 || items[0].PositionSeconds != 10 || items[0].Progress != 0.1 {
		t.Fatalf("items=%+v err=%v", items, err)
	}
	for _, bl := range []Blacklist{
		{Users: []string{"watch_" + suffix}},
		{Keywords: []string{"续看测试"}},
		{Domains: []string{"example.com"}},
	} {
		tx, err := db.BeginScoped(ctx, accountID, profileID)
		if err != nil {
			t.Fatal(err)
		}
		items, err := a.ContinueWatchingFiltered(database.WithTx(ctx, tx), profileID, 12, bl)
		_ = tx.Rollback(ctx)
		if err != nil || len(items) != 0 {
			t.Fatalf("blacklisted continue item = %+v err=%v filter=%+v", items, err, bl)
		}
	}

	if err := a.SaveWatchProgress(ctx, accountID, profileID, video.ID, 20, 100); err != nil {
		t.Fatal(err)
	}
	stats, err := a.localStats(ctx, db.App, video.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Views != 1 {
		t.Fatalf("views = %d, want 1", stats.Views)
	}

	if err := a.SaveWatchProgress(ctx, accountID, profileID, video.ID, 99, 100); err != nil {
		t.Fatal(err)
	}
	tx, err = db.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		t.Fatal(err)
	}
	items, err = a.ContinueWatching(database.WithTx(ctx, tx), profileID, 12)
	_ = tx.Rollback(ctx)
	if err != nil || len(items) != 0 {
		t.Fatalf("completed item still in continue list: %+v err=%v", items, err)
	}
}
