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

func TestWatchHistory(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the history test")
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
		"history_"+suffix).Scan(&accountID, &uid); err != nil {
		t.Fatalf("insert account: %v", err)
	}
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM videos WHERE uploader_uid = $1`, uid)
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id = $1`, accountID)
	}()
	profileID := mustProfile(t, ctx, db, accountID)
	a := New(db, config.Config{})
	a.Source = fakeResolver{result: &source.Result{
		Platform: "demo", VideoID: "history" + suffix, SourceURL: "https://example.com/history",
		Title: "历史测试", DurationSeconds: 100,
		Streams: []source.Stream{{Quality: "720p", Mode: "direct", URL: "https://cdn.example/h.mp4"}},
	}}
	post, err := a.PublishVideo(ctx, accountID, uid, profileID, PublishVideoInput{
		URL: "https://example.com/history",
	}, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if err := a.SaveWatchProgress(ctx, accountID, profileID, post.ID, 10, 100); err != nil {
		t.Fatalf("save: %v", err)
	}
	if err := a.SaveWatchProgress(ctx, accountID, profileID, post.ID, 99, 100); err != nil {
		t.Fatalf("save completed: %v", err)
	}

	tx, err := db.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		t.Fatalf("scope: %v", err)
	}
	items, total, err := a.WatchHistory(database.WithTx(ctx, tx), profileID, 24, 0)
	_ = tx.Rollback(ctx)
	if err != nil || total != 1 || len(items) != 1 {
		t.Fatalf("history = %+v total=%d err=%v", items, total, err)
	}
	if items[0].ID != post.ID || items[0].PositionSeconds != 99 {
		t.Fatalf("history item = %+v", items[0])
	}

	if err := a.RemoveWatchHistory(ctx, accountID, profileID, post.ID, "127.0.0.1"); err != nil {
		t.Fatalf("remove history: %v", err)
	}
	tx, err = db.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		t.Fatalf("scope after remove: %v", err)
	}
	items, total, err = a.WatchHistory(database.WithTx(ctx, tx), profileID, 24, 0)
	_ = tx.Rollback(ctx)
	if err != nil || total != 0 || len(items) != 0 {
		t.Fatalf("history after remove = %+v total=%d err=%v", items, total, err)
	}
	if err := a.RemoveWatchHistory(ctx, accountID, profileID, post.ID, "127.0.0.1"); err == nil {
		t.Fatal("removing missing history succeeded")
	}

	if err := a.SaveWatchProgress(ctx, accountID, profileID, post.ID, 25, 100); err != nil {
		t.Fatalf("save before clear: %v", err)
	}
	cleared, err := a.ClearWatchHistory(ctx, accountID, profileID, "127.0.0.1")
	if err != nil || cleared != 1 {
		t.Fatalf("clear history cleared=%d err=%v", cleared, err)
	}
	tx, err = db.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		t.Fatalf("scope after clear: %v", err)
	}
	items, total, err = a.WatchHistory(database.WithTx(ctx, tx), profileID, 24, 0)
	_ = tx.Rollback(ctx)
	if err != nil || total != 0 || len(items) != 0 {
		t.Fatalf("history after clear = %+v total=%d err=%v", items, total, err)
	}
}
