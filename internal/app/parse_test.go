package app

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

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

func TestPublishOverridesValidation(t *testing.T) {
	ptr := func(v string) *string { return &v }
	valid := PublishVideoInput{
		Title:       ptr("  标题  "),
		CoverURL:    ptr(" https://example.com/cover.jpg "),
		Description: ptr("  简介  "),
		AuthorName:  ptr("  作者  "),
	}
	got, err := normalizePublishOverrides(valid)
	if err != nil {
		t.Fatalf("valid overrides rejected: %v", err)
	}
	if got.Title == nil || *got.Title != "标题" || got.CoverURL == nil || *got.CoverURL != "https://example.com/cover.jpg" ||
		got.Description == nil || *got.Description != "简介" || got.AuthorName == nil || *got.AuthorName != "作者" {
		t.Fatalf("overrides not trimmed: %+v", got)
	}

	empty, err := normalizePublishOverrides(PublishVideoInput{
		Title: ptr("   "), CoverURL: ptr(""), Description: ptr(""), AuthorName: ptr(""),
	})
	if err != nil {
		t.Fatalf("empty overrides rejected: %v", err)
	}
	if empty.Title != nil || empty.CoverURL != nil || empty.Description != nil || empty.AuthorName != nil {
		t.Fatalf("empty overrides should fall back to source: %+v", empty)
	}

	long := strings.Repeat("长", maxVideoTitle+1)
	desc := strings.Repeat("简", maxVideoDescription+1)
	author := strings.Repeat("作", maxVideoAuthor+1)
	cases := []PublishVideoInput{
		{Title: &long},
		{CoverURL: ptr("javascript:alert(1)")},
		{CoverURL: ptr("/relative.png")},
		{Description: &desc},
		{AuthorName: &author},
	}
	for _, in := range cases {
		if _, err := normalizePublishOverrides(in); err == nil {
			t.Fatalf("invalid override accepted: %+v", in)
		}
	}
}

func TestParseCacheWrongAccountDoesNotConsumeToken(t *testing.T) {
	cache := newParseCache()
	result := &source.Result{Platform: "x", VideoID: "v", Title: "t"}
	token, _, err := cache.put(1, result)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cache.take(2, token); !errors.Is(err, ErrForbidden) {
		t.Fatalf("wrong account error = %v", err)
	}
	got, err := cache.take(1, token)
	if err != nil || got != result {
		t.Fatalf("owner take = %#v, %v", got, err)
	}
}

func TestParsingSwitchBlocksSourceWork(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the parsing switch test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := database.Open(ctx, config.Database{URL: appDSN, AdminURL: adminDSN, MaxConns: 4})
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer db.Close()

	a := New(db, config.Config{})
	original := a.ParsingEnabled(ctx)
	defer func() { _ = a.SetSiteSetting(context.Background(), "parsing_enabled", original) }()
	if err := a.SetSiteSetting(ctx, "parsing_enabled", false); err != nil {
		t.Fatalf("disable parsing: %v", err)
	}
	a.Source = fakeResolver{result: &source.Result{
		Platform: "direct", VideoID: "off" + strconv.FormatInt(time.Now().UnixNano(), 36),
		SourceURL: "https://example.com/off", Title: "关闭",
	}}
	if _, err := a.PrepareParse(ctx, 1, "https://example.com/off"); err == nil {
		t.Fatal("parse allowed while parsing disabled")
	} else {
		var v *ValidationError
		if !errors.As(err, &v) || v.Code != "parsing_disabled" {
			t.Fatalf("parse error = %v", err)
		}
	}
	if _, err := a.PublishVideo(ctx, 1, 1, uuid.Nil, PublishVideoInput{URL: "https://example.com/off"}, "127.0.0.1"); err == nil {
		t.Fatal("publish allowed while parsing disabled")
	} else {
		var v *ValidationError
		if !errors.As(err, &v) || v.Code != "parsing_disabled" {
			t.Fatalf("publish error = %v", err)
		}
	}
}
