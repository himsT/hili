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

func TestNormalizeTags(t *testing.T) {
	tags, err := normalizeTags([]string{" #Go ", "go", "测试", ""})
	if err != nil {
		t.Fatal(err)
	}
	if len(tags) != 2 || tags[0] != "go" || tags[1] != "测试" {
		t.Fatalf("tags = %#v", tags)
	}
	if _, err := normalizeTags([]string{"a b"}); err == nil {
		t.Fatal("tag with whitespace accepted")
	}
	if _, err := normalizeTags([]string{strings.Repeat("字", maxVideoTagRunes+1)}); err == nil {
		t.Fatal("oversized tag accepted")
	}
	many := make([]string, 0, maxVideoTags+1)
	for i := 0; i <= maxVideoTags; i++ {
		many = append(many, "tag"+strconv.Itoa(i))
	}
	if _, err := normalizeTags(many); err == nil {
		t.Fatal("too many tags accepted")
	}
}

func TestVideoTagsFlow(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the tags test")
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
		"tags_"+suffix).Scan(&accountID, &uid); err != nil {
		t.Fatalf("insert account: %v", err)
	}
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM videos WHERE uploader_uid = $1`, uid)
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id = $1`, accountID)
	}()
	profileID := mustProfile(t, ctx, db, accountID)
	a := New(db, config.Config{})
	post, err := a.PublishPost(ctx, accountID, uid, profileID, PostInput{
		ContentType: "text", Title: "标签测试" + suffix, BodyMD: "正文",
		Tags: []string{"#Go", "go", "测试"},
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("publish tagged post: %v", err)
	}
	if len(post.Tags) != 2 || post.Tags[0] != "go" || post.Tags[1] != "测试" {
		t.Fatalf("published tags = %#v", post.Tags)
	}
	detail, err := a.PublicVideo(ctx, post.ID)
	if err != nil {
		t.Fatalf("detail: %v", err)
	}
	if len(detail.Video.Tags) != 2 || detail.Video.Tags[0] != "go" {
		t.Fatalf("detail tags = %#v", detail.Video.Tags)
	}

	matched, err := a.PublicFeedPageTag(ctx, 20, 0, "", "", "go", Blacklist{}, nil)
	if err != nil {
		t.Fatalf("tag feed: %v", err)
	}
	found := false
	for _, item := range matched {
		if item.ID == post.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("tag go did not return tagged post: %+v", matched)
	}
	missing, err := a.PublicFeedPageTag(ctx, 20, 0, "", "", "no-such-tag"+suffix, Blacklist{}, nil)
	if err != nil || len(missing) != 0 {
		t.Fatalf("missing tag = %+v err=%v", missing, err)
	}

	tags, err := a.PopularTags(ctx, 50)
	if err != nil {
		t.Fatalf("popular tags: %v", err)
	}
	counts := map[string]int64{}
	for _, item := range tags {
		counts[item.Tag] = item.Count
	}
	if counts["go"] < 1 || counts["测试"] < 1 {
		t.Fatalf("tag counts = %+v", counts)
	}

	draft, err := a.PostDraft(ctx, uid, post.ID)
	if err != nil {
		t.Fatalf("draft: %v", err)
	}
	if len(draft.Tags) != 2 || draft.Tags[1] != "测试" {
		t.Fatalf("draft tags = %#v", draft.Tags)
	}
	updated, err := a.UpdatePost(ctx, accountID, uid, profileID, post.ID, PostInput{
		Title: "改过的标签标题", BodyMD: "正文", Tags: []string{"新标签"},
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("update post: %v", err)
	}
	if len(updated.Tags) != 1 || updated.Tags[0] != "新标签" {
		t.Fatalf("updated tags = %#v", updated.Tags)
	}
}
