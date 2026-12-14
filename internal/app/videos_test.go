package app

import (
	"context"
	"errors"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"

	"hili/internal/config"
	"hili/internal/database"
	"hili/internal/source"
)

type fakeResolver struct {
	result *source.Result
	err    error
}

func (f fakeResolver) Resolve(context.Context, string) (*source.Result, error) {
	return f.result, f.err
}

func ptr(v int64) *int64 { return &v }

func TestPublishVideoFlow(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the publish flow test")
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
		"pub_"+suffix).Scan(&accountID, &uid); err != nil {
		t.Fatalf("insert account: %v", err)
	}
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM videos WHERE uploader_uid = $1`, uid)
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id = $1`, accountID)
	}()

	var profileID uuid.UUID
	if err := db.Admin.QueryRow(ctx,
		`INSERT INTO profiles (account_id, name, is_default) VALUES ($1, 'p', true) RETURNING id`,
		accountID).Scan(&profileID); err != nil {
		t.Fatalf("insert profile: %v", err)
	}

	a := New(db, config.Config{})
	a.Source = fakeResolver{result: &source.Result{
		Platform:        "bilibili",
		VideoID:         "BVtest" + suffix,
		SourceURL:       "https://www.bilibili.com/video/BVtest" + suffix,
		Title:           "源标题",
		Description:     "源简介",
		CoverURL:        "https://i0.hdslb.com/cover.jpg",
		AuthorName:      "源作者",
		AuthorAvatar:    "https://i0.hdslb.com/avatar.jpg",
		AuthorBio:       "源作者简介",
		MusicURL:        "https://cdn.example/music.m4a",
		DurationSeconds: 60,
		Stats:           source.Stats{View: ptr(100), Like: ptr(5), Comment: nil},
		Streams: []source.Stream{{
			Quality: "720p", Mode: "direct", URL: "https://cdn.example/720.mp4",
			Height: 720, Width: 1280, Bandwidth: 1000000,
			VideoCodec: "avc1.4d401f", AudioCodec: "mp4a.40.2", MimeType: "video/mp4",
		}},
	}}

	video, err := a.PublishVideo(ctx, accountID, uid, profileID, PublishVideoInput{
		URL: "https://www.bilibili.com/video/BVtest" + suffix,
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	if video.ID == 0 || video.Title != "源标题" {
		t.Fatalf("bad video: %+v", video)
	}

	if _, err := a.PublishVideo(ctx, accountID, uid, profileID, PublishVideoInput{
		URL: "https://www.bilibili.com/video/BVtest" + suffix,
	}, "127.0.0.1"); err == nil {
		t.Fatal("duplicate publish accepted")
	} else {
		var already *AlreadyPublishedError
		if !errors.As(err, &already) || already.VideoID != video.ID {
			t.Fatalf("duplicate error = %v", err)
		}
	}

	detail, err := a.PublicVideo(ctx, video.ID)
	if err != nil {
		t.Fatalf("detail: %v", err)
	}
	if detail.Video.Title != "源标题" || detail.Video.SourcePlatform == nil || *detail.Video.SourcePlatform != "bilibili" {
		t.Fatalf("detail video = %+v", detail.Video)
	}
	if detail.Local.Likes != 0 {
		t.Fatalf("local likes = %d", detail.Local.Likes)
	}
	if detail.Combined.Views != 100 || detail.Combined.Likes != 5 {
		t.Fatalf("combined = %+v", detail.Combined)
	}
	if detail.Source.AuthorAvatar == "" || detail.Source.AuthorBio != "源作者简介" || detail.Source.MusicURL == "" {
		t.Fatalf("source meta = %+v", detail.Source)
	}
	if len(detail.Streams) != 1 || detail.Streams[0].Quality != "720p" {
		t.Fatalf("streams = %+v", detail.Streams)
	}

	duration, parts, err := a.ManifestParts(ctx, video.ID)
	if err != nil {
		t.Fatalf("manifest parts: %v", err)
	}
	if duration != 60 || len(parts) != 1 {
		t.Fatalf("duration=%v parts=%d", duration, len(parts))
	}
	if parts[0].VideoPath != "/api/stream/"+strconv.FormatInt(video.ID, 10)+"/720p/video" {
		t.Fatalf("video path = %q", parts[0].VideoPath)
	}
	if parts[0].VideoCodec != "avc1.4d401f" || parts[0].MimeType != "video/mp4" {
		t.Fatalf("codecs = %+v", parts[0])
	}

	target, err := a.StreamSource(ctx, video.ID, "720p", "video")
	if err != nil {
		t.Fatalf("stream source: %v", err)
	}
	if target.URL != "https://cdn.example/720.mp4" {
		t.Fatalf("target = %+v", target)
	}

	a.MarkStreamBlocked(ctx, target.RowID)
	var blocked int
	if err := db.Admin.QueryRow(ctx,
		`SELECT blocked_count FROM video_streams WHERE id = $1`, target.RowID).Scan(&blocked); err != nil {
		t.Fatal(err)
	}
	if blocked != 1 {
		t.Fatalf("blocked = %d", blocked)
	}
}
