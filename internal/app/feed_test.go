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

	items, err := a.PublicFeedPage(ctx, 10, 0, keyword, "", Blacklist{}, nil)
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

	first, err := a.PublicFeedPage(ctx, 1, 0, keyword, "", Blacklist{}, nil)
	if err != nil || len(first) != 1 {
		t.Fatalf("page one: %+v err=%v", first, err)
	}
	second, err := a.PublicFeedPage(ctx, 1, 1, keyword, "", Blacklist{}, nil)
	if err != nil || len(second) != 1 {
		t.Fatalf("page two: %+v err=%v", second, err)
	}
	if first[0].ID == second[0].ID {
		t.Fatal("pagination returned the same row twice")
	}

	literal := makePost("百分%号_"+suffix, "")
	wild := makePost("百分X号Y"+suffix, "")
	literalItems, err := a.PublicFeedPage(ctx, 10, 0, "百分%号_"+suffix, "", Blacklist{}, nil)
	if err != nil {
		t.Fatalf("literal search: %v", err)
	}
	if len(literalItems) != 1 || literalItems[0].ID != literal.ID {
		t.Fatalf("literal search returned %+v, want only %d (not %d)", literalItems, literal.ID, wild.ID)
	}
	literalSuggestions, err := a.Suggestions(ctx, "百分%号_"+suffix, 6)
	if err != nil || len(literalSuggestions) != 1 || literalSuggestions[0].ID != literal.ID {
		t.Fatalf("literal suggestions = %+v err=%v", literalSuggestions, err)
	}
}

func TestPopularFallbackOrder(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the popular test")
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
		"popular_"+suffix).Scan(&accountID, &uid); err != nil {
		t.Fatalf("insert account: %v", err)
	}
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM videos WHERE uploader_uid = $1`, uid)
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id = $1`, accountID)
	}()
	profileID := mustProfile(t, ctx, db, accountID)

	a := New(db, config.Config{})
	hot, err := a.PublishPost(ctx, accountID, uid, profileID, PostInput{
		ContentType: "text", Title: "热度高的旧稿", BodyMD: "正文",
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("hot post: %v", err)
	}
	fresh, err := a.PublishPost(ctx, accountID, uid, profileID, PostInput{
		ContentType: "text", Title: "没有互动的新稿", BodyMD: "正文",
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("fresh post: %v", err)
	}
	if _, err := a.AddComment(ctx, accountID, profileID, hot.ID, "让旧稿热起来", "127.0.0.1"); err != nil {
		t.Fatalf("comment: %v", err)
	}

	chrono, err := a.publicVideos(ctx, 10, 0, "", "", "", uid, Blacklist{}, nil, false)
	if err != nil {
		t.Fatalf("chrono feed: %v", err)
	}
	popular, err := a.publicVideos(ctx, 10, 0, "", "", "", uid, Blacklist{}, nil, true)
	if err != nil {
		t.Fatalf("popular feed: %v", err)
	}
	if len(chrono) < 2 || len(popular) < 2 {
		t.Fatalf("feeds too short: chrono=%d popular=%d", len(chrono), len(popular))
	}
	if chrono[0].ID != fresh.ID {
		t.Fatalf("chronological feed should start with the newer post")
	}
	if popular[0].ID != hot.ID {
		t.Fatalf("popular feed should start with the interacted post")
	}
}

func TestSuggestionsPrefixOrder(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the suggestion test")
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
		"suggest_"+suffix).Scan(&accountID, &uid); err != nil {
		t.Fatalf("insert account: %v", err)
	}
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM videos WHERE uploader_uid = $1`, uid)
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id = $1`, accountID)
	}()
	profileID := mustProfile(t, ctx, db, accountID)
	a := New(db, config.Config{})

	keyword := "建议词" + suffix
	prefix, err := a.PublishPost(ctx, accountID, uid, profileID, PostInput{
		ContentType: "text", Title: keyword + "开头", BodyMD: "正文",
	}, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	contains, err := a.PublishPost(ctx, accountID, uid, profileID, PostInput{
		ContentType: "text", Title: "中间" + keyword, BodyMD: "正文",
	}, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}

	items, err := a.Suggestions(ctx, keyword, 6)
	if err != nil || len(items) != 2 {
		t.Fatalf("suggestions = %+v err=%v", items, err)
	}
	if items[0].ID != prefix.ID || items[1].ID != contains.ID {
		t.Fatalf("suggestion order = %+v", items)
	}
}

func TestFeedContentTypeFilter(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the type filter test")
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
		"type_"+suffix).Scan(&accountID, &uid); err != nil {
		t.Fatalf("insert account: %v", err)
	}
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM videos WHERE uploader_uid = $1`, uid)
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id = $1`, accountID)
	}()
	profileID := mustProfile(t, ctx, db, accountID)
	a := New(db, config.Config{})
	keyword := "类型筛选" + suffix
	post, err := a.PublishPost(ctx, accountID, uid, profileID, PostInput{
		ContentType: "text", Title: keyword, BodyMD: "正文",
	}, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}

	texts, err := a.PublicFeedPage(ctx, 10, 0, keyword, "text", Blacklist{}, nil)
	if err != nil || len(texts) != 1 || texts[0].ID != post.ID {
		t.Fatalf("text filter = %+v err=%v", texts, err)
	}
	videos, err := a.PublicFeedPage(ctx, 10, 0, keyword, "video", Blacklist{}, nil)
	if err != nil || len(videos) != 0 {
		t.Fatalf("video filter = %+v err=%v", videos, err)
	}
}

func TestSearchTokenFallback(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the search fallback test")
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
		"tsfallback_"+suffix).Scan(&accountID, &uid); err != nil {
		t.Fatalf("insert account: %v", err)
	}
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM videos WHERE uploader_uid = $1`, uid)
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id = $1`, accountID)
	}()
	profileID := mustProfile(t, ctx, db, accountID)
	a := New(db, config.Config{})
	post, err := a.PublishPost(ctx, accountID, uid, profileID, PostInput{
		ContentType: "text", Title: "go lang " + suffix + " 分词", BodyMD: "正文",
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("publish: %v", err)
	}

	items, err := a.PublicFeedPage(ctx, 20, 0, "go-lang-"+suffix, "", Blacklist{}, nil)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	found := false
	for _, item := range items {
		if item.ID == post.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("tsvector token fallback did not return %d: %+v", post.ID, items)
	}
	if normalizeSearchTSQuery("go-lang_") != "go lang" {
		t.Fatalf("normalized query = %q", normalizeSearchTSQuery("go-lang_"))
	}
}
