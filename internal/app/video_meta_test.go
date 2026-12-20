package app

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"hili/internal/config"
	"hili/internal/database"
	"hili/internal/source"
)

func TestVideoMetaFlow(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the video meta test")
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
		"edit_"+suffix).Scan(&accountID, &uid); err != nil {
		t.Fatalf("insert account: %v", err)
	}
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM videos WHERE uploader_uid = $1`, uid)
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id = $1`, accountID)
	}()
	profileID := mustProfile(t, ctx, db, accountID)

	a := New(db, config.Config{})
	a.Source = fakeResolver{result: &source.Result{
		Platform: "bilibili", VideoID: "meta" + suffix, SourceURL: "https://example.com/meta",
		Title: "源标题", Description: "源简介", CoverURL: "https://example.com/source.jpg",
		AuthorName: "源作者", DurationSeconds: 10,
		Streams: []source.Stream{{Quality: "720p", Mode: "direct", URL: "https://cdn.example/v.mp4", Height: 720, Width: 1280}},
	}}
	video, err := a.PublishVideo(ctx, accountID, uid, profileID, PublishVideoInput{URL: "https://example.com/meta"}, "127.0.0.1")
	if err != nil {
		t.Fatalf("publish: %v", err)
	}

	draft, err := a.VideoDraft(ctx, uid, video.ID)
	if err != nil {
		t.Fatalf("draft: %v", err)
	}
	if draft.Title != "源标题" || draft.SourceTitle != "源标题" || draft.CoverURL != "https://example.com/source.jpg" ||
		draft.AuthorName != "源作者" || draft.Description != "源简介" {
		t.Fatalf("draft = %+v", draft)
	}

	updated, err := a.UpdateVideoMeta(ctx, accountID, uid, profileID, video.ID, VideoMetaInput{
		Title: "  新标题  ", CoverURL: " https://example.com/new.jpg ", Description: "  新简介 ", AuthorName: "  新作者 ",
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.Title != "新标题" || updated.CoverURL != "https://example.com/new.jpg" ||
		updated.Description != "新简介" || updated.AuthorName != "新作者" {
		t.Fatalf("updated = %+v", updated)
	}
	detail, err := a.PublicVideo(ctx, video.ID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Video.Title != "新标题" || detail.Video.CoverURL == nil || *detail.Video.CoverURL != "https://example.com/new.jpg" ||
		detail.Video.AuthorName == nil || *detail.Video.AuthorName != "新作者" || detail.Video.SourceTitle == nil || *detail.Video.SourceTitle != "源标题" {
		t.Fatalf("public detail = %+v", detail.Video)
	}

	fallback, err := a.UpdateVideoMeta(ctx, accountID, uid, profileID, video.ID, VideoMetaInput{
		Title: "保留标题", CoverURL: "", Description: " ", AuthorName: "",
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("fallback update: %v", err)
	}
	if fallback.CoverURL != "https://example.com/source.jpg" || fallback.Description != "源简介" || fallback.AuthorName != "源作者" {
		t.Fatalf("fallback = %+v", fallback)
	}

	if _, err := a.UpdateVideoMeta(ctx, accountID, uid, profileID, 999999999, VideoMetaInput{Title: "x"}, "127.0.0.1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing video err = %v", err)
	}
	if _, err := a.UpdateVideoMeta(ctx, accountID, uid, profileID, video.ID, VideoMetaInput{Title: " "}, "127.0.0.1"); err == nil {
		t.Fatal("empty title accepted")
	}
	if _, err := a.UpdateVideoMeta(ctx, accountID, uid, profileID, video.ID, VideoMetaInput{Title: "x", CoverURL: "javascript:alert(1)"}, "127.0.0.1"); err == nil {
		t.Fatal("unsafe cover accepted")
	}
	if _, err := a.UpdateVideoMeta(ctx, accountID, uid, profileID, video.ID, VideoMetaInput{
		Title: "x", Description: strings.Repeat("长", maxVideoDescription+1),
	}, "127.0.0.1"); err == nil {
		t.Fatal("long description accepted")
	}
	if _, err := a.VideoDraft(ctx, uid+999, video.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("non-owner draft err = %v", err)
	}
	if _, err := db.Admin.Exec(ctx,
		`UPDATE videos SET source_cover_url = 'javascript:alert(1)' WHERE id = $1`, video.ID); err != nil {
		t.Fatal(err)
	}
	legacy, err := a.VideoDraft(ctx, uid, video.ID)
	if err != nil {
		t.Fatalf("legacy draft: %v", err)
	}
	if legacy.SourceCoverURL != "" {
		t.Fatalf("legacy unsafe source cover survived: %q", legacy.SourceCoverURL)
	}
	var audits int
	if err := db.Admin.QueryRow(ctx,
		`SELECT count(*) FROM audit_logs WHERE account_id = $1 AND action = 'video.update' AND target_id = $2`,
		accountID, video.ID).Scan(&audits); err != nil {
		t.Fatal(err)
	}
	if audits != 2 {
		t.Fatalf("video.update audits = %d", audits)
	}
}
