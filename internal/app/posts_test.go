package app

import (
	"context"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"hili/internal/config"
	"hili/internal/database"
)

func TestPublishPostFlow(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the post test")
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
		"post_"+suffix).Scan(&accountID, &uid); err != nil {
		t.Fatalf("insert account: %v", err)
	}
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM videos WHERE uploader_uid = $1`, uid)
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM audit_logs WHERE account_id = $1`, accountID)
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id = $1`, accountID)
	}()
	profileID := mustProfile(t, ctx, db, accountID)

	a := New(db, config.Config{})

	post, err := a.PublishPost(ctx, accountID, uid, profileID, PostInput{
		ContentType: "text",
		Title:       "第一篇文字稿",
		BodyMD:      "# 小标题\n\n正文 **加粗**。\n\n<script>alert(1)</script>\n\n[外链](https://example.com/a)",
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("publish post: %v", err)
	}
	if post.ID == 0 || post.ContentType != "text" {
		t.Fatalf("bad post: %+v", post)
	}

	detail, err := a.PublicVideo(ctx, post.ID)
	if err != nil {
		t.Fatalf("detail: %v", err)
	}
	if detail.Video.ContentType != "text" {
		t.Fatalf("content type = %q", detail.Video.ContentType)
	}
	if !strings.Contains(detail.BodyHTML, "<h1") || !strings.Contains(detail.BodyHTML, "<strong>加粗</strong>") {
		t.Fatalf("markdown not rendered: %s", detail.BodyHTML)
	}
	if strings.Contains(strings.ToLower(detail.BodyHTML), "<script") {
		t.Fatalf("script survived: %s", detail.BodyHTML)
	}
	if !strings.Contains(detail.BodyHTML, "https://example.com/a") {
		t.Fatalf("safe link removed: %s", detail.BodyHTML)
	}

	feed, err := a.PublicFeed(ctx, 24, "")
	if err != nil {
		t.Fatalf("feed: %v", err)
	}
	found := false
	for _, item := range feed {
		if item.ID == post.ID {
			found = true
			if item.ContentType != "text" {
				t.Fatalf("feed content type = %q", item.ContentType)
			}
		}
	}
	if !found {
		t.Fatal("text post missing from the public feed")
	}

	var audits int
	if err := db.Admin.QueryRow(ctx,
		`SELECT count(*) FROM audit_logs WHERE account_id = $1 AND action = 'post.publish'`,
		accountID).Scan(&audits); err != nil {
		t.Fatalf("audit count: %v", err)
	}
	if audits != 1 {
		t.Fatalf("audit rows = %d, want 1", audits)
	}

	cases := []struct {
		name string
		in   PostInput
	}{
		{"empty title", PostInput{ContentType: "text", Title: " ", BodyMD: "x"}},
		{"empty body", PostInput{ContentType: "text", Title: "t", BodyMD: " "}},
		{"bad type", PostInput{ContentType: "video", Title: "t", BodyMD: "x"}},
		{"image without cover", PostInput{ContentType: "image_text", Title: "t", BodyMD: "x"}},
		{"cover scheme", PostInput{ContentType: "image_text", Title: "t", BodyMD: "x", CoverURL: "javascript:alert(1)"}},
		{"oversize body", PostInput{ContentType: "text", Title: "t", BodyMD: strings.Repeat("字", maxPostBody)}},
	}
	for _, tc := range cases {
		if _, err := a.PublishPost(ctx, accountID, uid, profileID, tc.in, "127.0.0.1"); err == nil {
			t.Fatalf("%s was accepted", tc.name)
		}
	}

	future := time.Now().Add(24 * time.Hour)
	hidden, err := a.PublishPost(ctx, accountID, uid, profileID, PostInput{
		ContentType: "text",
		Title:       "明天见",
		BodyMD:      "定时发布",
		PublishAt:   &future,
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("scheduled post: %v", err)
	}
	if _, err := a.PublicVideo(ctx, hidden.ID); err == nil {
		t.Fatal("scheduled post is visible before its time")
	}
}
