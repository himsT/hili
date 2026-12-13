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

func TestParsePreviewFlow(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the parse preview test")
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
		"parse_"+suffix).Scan(&accountID, &uid); err != nil {
		t.Fatalf("insert account: %v", err)
	}
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM videos WHERE uploader_uid = $1`, uid)
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id = $1`, accountID)
	}()
	profileID := mustProfile(t, ctx, db, accountID)

	a := New(db, config.Config{})
	a.Source = fakeResolver{result: &source.Result{
		Platform: "bilibili", VideoID: "preview" + suffix, SourceURL: "https://example.com/preview",
		Title: "源标题", Description: "源简介", CoverURL: "https://example.com/cover.jpg",
		AuthorName: "源作者", DurationSeconds: 10,
		Streams: []source.Stream{{Quality: "720p", Mode: "dash", URL: "https://cdn.example/a.m4s",
			AudioURL: "https://cdn.example/a.m4a", Height: 720, Width: 1280, VideoCodec: "avc1.4d401f", AudioCodec: "mp4a.40.2"}},
	}}

	preview, err := a.PrepareParse(ctx, accountID, "https://example.com/preview")
	if err != nil {
		t.Fatalf("prepare parse: %v", err)
	}
	if preview.ParseID == "" || preview.Title != "源标题" || len(preview.Streams) != 1 {
		t.Fatalf("preview = %+v", preview)
	}
	if preview.Streams[0].HasAudio != true {
		t.Fatalf("stream preview = %+v", preview.Streams[0])
	}

	resolved, err := a.TakeParse(accountID, preview.ParseID)
	if err != nil {
		t.Fatalf("take parse: %v", err)
	}
	if resolved.Title != "源标题" {
		t.Fatalf("resolved = %+v", resolved)
	}
	if _, err := a.TakeParse(accountID, preview.ParseID); err == nil {
		t.Fatal("parse token reused")
	}

	title := "改过的标题"
	video, err := a.PublishParsed(ctx, accountID, uid, profileID, resolved, PublishVideoInput{
		URL:   "https://example.com/preview",
		Title: &title,
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("publish parsed: %v", err)
	}
	detail, err := a.PublicVideo(ctx, video.ID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Video.Title != title || detail.Video.SourceTitle == nil || *detail.Video.SourceTitle != "源标题" {
		t.Fatalf("override lost: %+v", detail.Video)
	}
}
