package app

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"hili/internal/config"
	"hili/internal/database"
)

func TestSearchOrderAndPaging(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the search test")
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
		"search_"+suffix).Scan(&accountID, &uid); err != nil {
		t.Fatalf("insert account: %v", err)
	}
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM videos WHERE uploader_uid = $1`, uid)
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id = $1`, accountID)
	}()
	profileID := mustProfile(t, ctx, db, accountID)

	a := New(db, config.Config{})
	keyword := "搜索词" + suffix
	makePost := func(title, description string) *Video {
		t.Helper()
		post, err := a.PublishPost(ctx, accountID, uid, profileID, PostInput{
			ContentType: "text", Title: title, BodyMD: "正文", Description: description,
		}, "127.0.0.1")
		if err != nil {
			t.Fatalf("publish %q: %v", title, err)
		}
		return post
	}

	prefix := makePost(keyword+"开头", "")
	contains := makePost("中间"+keyword+"中间", "")
	described := makePost("标题无关", keyword)
	_ = makePost("完全无关", "")

	items, err := a.PublicFeedPage(ctx, 10, 0, keyword, Blacklist{}, nil)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	pos := map[int64]int{}
	for i, item := range items {
		pos[item.ID] = i
	}
	if _, ok := pos[prefix.ID]; !ok {
		t.Fatalf("prefix result missing: %+v", items)
	}
	if pos[prefix.ID] > pos[contains.ID] || pos[contains.ID] > pos[described.ID] {
		t.Fatalf("unexpected search order: prefix=%d contains=%d described=%d",
			pos[prefix.ID], pos[contains.ID], pos[described.ID])
	}

	first, err := a.PublicFeedPage(ctx, 1, 0, keyword, Blacklist{}, nil)
	if err != nil || len(first) != 1 {
		t.Fatalf("page one: %+v err=%v", first, err)
	}
	second, err := a.PublicFeedPage(ctx, 1, 1, keyword, Blacklist{}, nil)
	if err != nil || len(second) != 1 {
		t.Fatalf("page two: %+v err=%v", second, err)
	}
	if first[0].ID == second[0].ID {
		t.Fatal("pagination returned the same row twice")
	}
}
