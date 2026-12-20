package app

import (
	"context"
	"errors"
	"os"
	"strconv"
	"testing"
	"time"

	"hili/internal/config"
	"hili/internal/database"
	"hili/internal/source"
)

func TestAlternateSources(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the alternate source test")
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
		"alt_"+suffix).Scan(&accountID, &uid); err != nil {
		t.Fatalf("insert account: %v", err)
	}
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM videos WHERE uploader_uid = $1`, uid)
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id = $1`, accountID)
	}()
	profileID := mustProfile(t, ctx, db, accountID)
	a := New(db, config.Config{})
	resolver := &switchResolver{result: &source.Result{
		Platform: "one", VideoID: "orig" + suffix, SourceURL: "https://one.example/v",
		Title: "原始", DurationSeconds: 60,
		Streams: []source.Stream{{Quality: "720p", Mode: "direct", URL: "https://one.example/720.mp4"}},
	}}
	a.Source = resolver
	video, err := a.PublishVideo(ctx, accountID, uid, profileID, PublishVideoInput{URL: "https://one.example/v"}, "127.0.0.1")
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	resolver.mu.Lock()
	resolver.result = &source.Result{
		Platform: "two", VideoID: "alt" + suffix, SourceURL: "https://two.example/v",
		Title: "备用", DurationSeconds: 60,
		Streams: []source.Stream{{Quality: "480p", Mode: "direct", URL: "https://two.example/480.mp4"}},
	}
	resolver.mu.Unlock()

	alt, err := a.AddAlternateSource(ctx, accountID, uid, profileID, video.ID, "https://two.example/v", "127.0.0.1")
	if err != nil || alt.Platform != "two" {
		t.Fatalf("add alternate: %+v err=%v", alt, err)
	}
	if _, err := a.AddAlternateSource(ctx, accountID, uid, profileID, video.ID, "https://two.example/v", "127.0.0.1"); err == nil {
		t.Fatal("duplicate alternate accepted")
	}
	if _, err := a.StreamSource(ctx, video.ID, "two-480p", "video"); err != nil {
		t.Fatalf("alternate stream missing: %v", err)
	}
	detail, err := a.PublicVideo(ctx, video.ID)
	if err != nil || len(detail.Alternates) != 1 {
		t.Fatalf("detail alternates = %+v err=%v", detail.Alternates, err)
	}
	resolver.mu.Lock()
	callsBefore := resolver.calls
	resolver.mu.Unlock()
	if _, err := a.AddAlternateSource(ctx, accountID, uid+1000, profileID, video.ID, "https://two.example/v", "127.0.0.1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("non-owner add = %v", err)
	}
	resolver.mu.Lock()
	callsAfter := resolver.calls
	resolver.mu.Unlock()
	if callsAfter != callsBefore {
		t.Fatalf("non-owner add triggered parser: calls %d -> %d", callsBefore, callsAfter)
	}
	// A platform name containing LIKE wildcards must not delete streams from
	// other alternate sources.
	resolver.mu.Lock()
	resolver.result = &source.Result{
		Platform: "two", VideoID: "alt2" + suffix, SourceURL: "https://two.example/v2",
		Title: "备用2", DurationSeconds: 60,
		Streams: []source.Stream{{Quality: "360p", Mode: "direct", URL: "https://two.example/360.mp4"}},
	}
	resolver.mu.Unlock()
	if _, err := a.AddAlternateSource(ctx, accountID, uid, profileID, video.ID, "https://two.example/v2", "127.0.0.1"); err != nil {
		t.Fatalf("add second alternate: %v", err)
	}
	resolver.mu.Lock()
	resolver.result = &source.Result{
		Platform: "%", VideoID: "wild" + suffix, SourceURL: "https://wild.example/v",
		Title: "通配符", DurationSeconds: 60,
		Streams: []source.Stream{{Quality: "144p", Mode: "direct", URL: "https://wild.example/144.mp4"}},
	}
	resolver.mu.Unlock()
	wild, err := a.AddAlternateSource(ctx, accountID, uid, profileID, video.ID, "https://wild.example/v", "127.0.0.1")
	if err != nil {
		t.Fatalf("add wildcard alternate: %v", err)
	}
	if err := a.DeleteAlternateSource(ctx, accountID, uid, profileID, video.ID, wild.ID, "127.0.0.1"); err != nil {
		t.Fatalf("delete wildcard alternate: %v", err)
	}
	if _, err := a.StreamSource(ctx, video.ID, "two-360p", "video"); err != nil {
		t.Fatalf("wildcard delete removed other alternate stream: %v", err)
	}
	if _, err := a.StreamSource(ctx, video.ID, "%-144p", "video"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("wildcard alternate stream survived: %v", err)
	}

	if err := a.DeleteAlternateSource(ctx, accountID, uid, profileID, video.ID, alt.ID, "127.0.0.1"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := a.StreamSource(ctx, video.ID, "two-480p", "video"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("alternate stream survived delete: %v", err)
	}
}
