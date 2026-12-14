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
)

func TestEditTextPost(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the post edit test")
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

	post, err := a.PublishPost(ctx, accountID, uid, profileID, PostInput{
		ContentType: "text", Title: "旧标题", BodyMD: "旧正文", Description: "旧简介",
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("publish: %v", err)
	}

	draft, err := a.PostDraft(ctx, uid, post.ID)
	if err != nil {
		t.Fatalf("draft: %v", err)
	}
	if draft.Title != "旧标题" || draft.BodyMD != "旧正文" || draft.ContentType != "text" {
		t.Fatalf("draft = %+v", draft)
	}

	when := time.Now().Add(2 * time.Hour).UTC().Truncate(time.Second)
	updated, err := a.UpdatePost(ctx, accountID, uid, profileID, post.ID, PostInput{
		Title: "新标题", BodyMD: "# 新正文\n\n改过了", Description: "新简介", PublishAt: &when,
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.Title != "新标题" || updated.PublishAt == nil || !updated.PublishAt.Equal(when) {
		t.Fatalf("updated = %+v", updated)
	}

	// Scheduled in the future, so the public detail stays hidden until then.
	if _, err := a.PublicVideo(ctx, post.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("public before publish = %v", err)
	}

	// Clearing the schedule makes it public again; the body must be re-rendered
	// from the new Markdown source instead of the old HTML.
	if _, err := a.UpdatePost(ctx, accountID, uid, profileID, post.ID, PostInput{
		Title: "公开标题", BodyMD: "**第二版** 正文",
	}, "127.0.0.1"); err != nil {
		t.Fatalf("publish now: %v", err)
	}
	detail, err := a.PublicVideo(ctx, post.ID)
	if err != nil {
		t.Fatalf("public after edit: %v", err)
	}
	if detail.Video.Title != "公开标题" || !strings.Contains(detail.BodyHTML, "<strong>第二版</strong>") {
		t.Fatalf("detail = %+v", detail)
	}

	if _, err := a.UpdatePost(ctx, accountID, uid, profileID, post.ID, PostInput{
		Title: "", BodyMD: "x",
	}, "127.0.0.1"); err == nil {
		t.Fatal("empty title accepted")
	}

	otherUID := uid + 100000
	if _, err := a.PostDraft(ctx, otherUID, post.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other owner draft = %v", err)
	}
}
