package app

import (
	"context"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	"hili/internal/config"
	"hili/internal/database"
	"hili/internal/source"
)

type switchResolver struct {
	mu     sync.Mutex
	result *source.Result
	calls  int
}

func (s *switchResolver) Resolve(context.Context, string) (*source.Result, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	return s.result, nil
}

func TestStreamRefreshStateMachine(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the stream refresh test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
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
		"refresh_"+suffix).Scan(&accountID, &uid); err != nil {
		t.Fatalf("insert account: %v", err)
	}
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM videos WHERE uploader_uid = $1`, uid)
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id = $1`, accountID)
	}()
	profileID := mustProfile(t, ctx, db, accountID)
	a := New(db, config.Config{})
	resolver := &switchResolver{result: &source.Result{
		Platform: "demo", VideoID: "refresh" + suffix, SourceURL: "https://example.com/refresh",
		Title: "刷新测试", DurationSeconds: 60,
		Streams: []source.Stream{{Quality: "720p", Mode: "direct", URL: "https://cdn.example/old.mp4"}},
	}}
	a.Source = resolver
	video, err := a.PublishVideo(ctx, accountID, uid, profileID,
		PublishVideoInput{URL: "https://example.com/refresh"}, "127.0.0.1")
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	target, err := a.StreamSource(ctx, video.ID, "720p", "video")
	if err != nil {
		t.Fatal(err)
	}

	// Move last refresh beyond the twenty-minute cooldown.
	if _, err := db.Admin.Exec(ctx,
		`UPDATE video_streams SET last_refreshed = now() - interval '21 minutes' WHERE id = $1`,
		target.RowID); err != nil {
		t.Fatal(err)
	}
	videoID, should, err := a.recordStreamBlocked(ctx, target.RowID)
	if err != nil || should || videoID != video.ID {
		t.Fatalf("first block: video=%d should=%v err=%v", videoID, should, err)
	}
	videoID, should, err = a.recordStreamBlocked(ctx, target.RowID)
	if err != nil || !should || videoID != video.ID {
		t.Fatalf("second block: video=%d should=%v err=%v", videoID, should, err)
	}

	resolver.mu.Lock()
	resolver.result = &source.Result{
		Platform: "demo", VideoID: "refresh" + suffix, SourceURL: "https://example.com/refresh",
		Title: "刷新测试", DurationSeconds: 60,
		Streams: []source.Stream{
			{Quality: "720p", Mode: "direct", URL: "https://cdn.example/new.mp4"},
			{Quality: "480p", Mode: "direct", URL: "https://cdn.example/new480.mp4"},
		},
	}
	resolver.mu.Unlock()
	if err := a.RefreshVideoStreams(ctx, video.ID); err != nil {
		t.Fatalf("refresh: %v", err)
	}
	target, err = a.StreamSource(ctx, video.ID, "720p", "video")
	if err != nil || target.URL != "https://cdn.example/new.mp4" {
		t.Fatalf("refreshed target = %+v err=%v", target, err)
	}
	if _, err := a.StreamSource(ctx, video.ID, "480p", "video"); err != nil {
		t.Fatalf("new quality missing: %v", err)
	}

	// A second pair of blocks inside the cooldown must not trigger again.
	videoID, should, err = a.recordStreamBlocked(ctx, target.RowID)
	if err != nil || should {
		t.Fatalf("post-refresh block 1: should=%v err=%v", should, err)
	}
	videoID, should, err = a.recordStreamBlocked(ctx, target.RowID)
	if err != nil || should || videoID != video.ID {
		t.Fatalf("post-refresh block 2: should=%v err=%v", should, err)
	}
}
