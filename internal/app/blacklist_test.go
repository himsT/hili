package app

import (
	"context"
	"encoding/json"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"

	"hili/internal/config"
	"hili/internal/database"
)

func TestBlacklistFiltersFeedAndComments(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the blacklist test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := database.Open(ctx, config.Database{URL: appDSN, AdminURL: adminDSN, MaxConns: 4})
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer db.Close()

	suffix := strconv.FormatInt(time.Now().UnixNano(), 36)
	newAccount := func(prefix string) (int64, int64, string) {
		name := prefix + "_" + suffix
		var accountID, uid int64
		if err := db.Admin.QueryRow(ctx,
			`INSERT INTO accounts (username, password_hash) VALUES ($1, 'x') RETURNING id, uid`,
			name).Scan(&accountID, &uid); err != nil {
			t.Fatalf("insert %s: %v", prefix, err)
		}
		return accountID, uid, name
	}

	viewerAccount, viewerUID, _ := newAccount("viewer")
	authorAccount, authorUID, authorName := newAccount("author")
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM videos WHERE uploader_uid IN ($1, $2)`, viewerUID, authorUID)
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id IN ($1, $2)`, viewerAccount, authorAccount)
	}()
	viewerProfile := mustProfile(t, ctx, db, viewerAccount)
	authorProfile := mustProfile(t, ctx, db, authorAccount)

	a := New(db, config.Config{})
	viewerPost, err := a.PublishPost(ctx, viewerAccount, viewerUID, viewerProfile, PostInput{
		ContentType: "text", Title: "我自己的稿子", BodyMD: "正文",
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("viewer post: %v", err)
	}
	authorPost, err := a.PublishPost(ctx, authorAccount, authorUID, authorProfile, PostInput{
		ContentType: "text", Title: "作者的新稿", BodyMD: "正文",
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("author post: %v", err)
	}
	keywordPost, err := a.PublishPost(ctx, authorAccount, authorUID, authorProfile, PostInput{
		ContentType: "text", Title: "剧透：大结局", BodyMD: "正文",
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("keyword post: %v", err)
	}

	if _, err := a.AddComment(ctx, authorAccount, authorProfile, viewerPost.ID, "这里有广告", "127.0.0.1"); err != nil {
		t.Fatalf("author comment: %v", err)
	}
	if _, err := a.AddComment(ctx, viewerAccount, viewerProfile, viewerPost.ID, "我自己的评论", "127.0.0.1"); err != nil {
		t.Fatalf("viewer comment: %v", err)
	}

	settings, err := json.Marshal(map[string]any{
		"blacklist_users":    []string{authorName},
		"blacklist_keywords": []string{"剧透", "%"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Admin.Exec(ctx,
		`UPDATE accounts SET global_settings = $2::jsonb WHERE id = $1`,
		viewerAccount, string(settings)); err != nil {
		t.Fatalf("set blacklist: %v", err)
	}

	bl, err := a.BlacklistFor(ctx, viewerAccount)
	if err != nil {
		t.Fatalf("read blacklist: %v", err)
	}
	if len(bl.Users) != 1 || len(bl.Keywords) != 2 {
		t.Fatalf("blacklist = %+v", bl)
	}

	feed, err := a.PublicFeedFiltered(ctx, 48, "", bl)
	if err != nil {
		t.Fatalf("filtered feed: %v", err)
	}
	seen := map[int64]bool{}
	for _, item := range feed {
		seen[item.ID] = true
	}
	if !seen[viewerPost.ID] {
		t.Fatal("viewer post missing after filtering")
	}
	if seen[authorPost.ID] || seen[keywordPost.ID] {
		t.Fatal("blocked author or keyword post is still in the feed")
	}

	comments, total, err := a.CommentsVisible(ctx, viewerPost.ID, 20, 0, bl)
	if err != nil {
		t.Fatalf("filtered comments: %v", err)
	}
	if total != 1 || len(comments) != 1 || comments[0].Content != "我自己的评论" {
		t.Fatalf("comments = %+v total=%d", comments, total)
	}
	suggestions, err := a.SuggestionsFiltered(ctx, "稿", 20, bl)
	if err != nil {
		t.Fatalf("filtered suggestions: %v", err)
	}
	if len(suggestions) != 1 || suggestions[0].ID != viewerPost.ID {
		t.Fatalf("suggestions = %+v", suggestions)
	}
	blockedSuggestions, err := a.SuggestionsFiltered(ctx, "剧透", 20, bl)
	if err != nil || len(blockedSuggestions) != 0 {
		t.Fatalf("blocked suggestions = %+v err=%v", blockedSuggestions, err)
	}
}

func TestNormalizeBlacklist(t *testing.T) {
	bl := normalizeBlacklist(
		[]string{"  Alice ", "alice", "", "bob"},
		[]string{" 剧透 ", "剧透", ""},
		[]string{" HTTPS://Bad.Example/path ", "bad.example", ""},
	)
	if len(bl.Users) != 2 || bl.Users[0] != "alice" || bl.Users[1] != "bob" {
		t.Fatalf("users = %v", bl.Users)
	}
	if len(bl.Keywords) != 1 || bl.Keywords[0] != "剧透" {
		t.Fatalf("keywords = %v", bl.Keywords)
	}
	if len(bl.Domains) != 1 || bl.Domains[0] != "bad.example" {
		t.Fatalf("domains = %v", bl.Domains)
	}
}

func TestNotInterestedDownranksVideo(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the not-interested test")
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
		"notint_"+suffix).Scan(&accountID, &uid); err != nil {
		t.Fatalf("insert account: %v", err)
	}
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM videos WHERE uploader_uid = $1`, uid)
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id = $1`, accountID)
	}()
	profileID := mustProfile(t, ctx, db, accountID)

	a := New(db, config.Config{})
	kept, err := a.PublishPost(ctx, accountID, uid, profileID, PostInput{
		ContentType: "text", Title: "还想看的稿子", BodyMD: "正文",
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("kept post: %v", err)
	}
	downranked, err := a.PublishPost(ctx, accountID, uid, profileID, PostInput{
		ContentType: "text", Title: "不太想看的稿子", BodyMD: "正文",
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("downranked post: %v", err)
	}

	if err := a.MarkNotInterested(ctx, accountID, profileID, downranked.ID, "127.0.0.1"); err != nil {
		t.Fatalf("mark not interested: %v", err)
	}
	if err := a.MarkNotInterested(ctx, accountID, profileID, downranked.ID, "127.0.0.1"); err != nil {
		t.Fatalf("mark twice: %v", err)
	}

	tx, err := db.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		t.Fatalf("scoped tx: %v", err)
	}
	feed, err := a.PublicFeedFor(database.WithTx(ctx, tx), 48, "", Blacklist{}, &profileID)
	_ = tx.Rollback(ctx)
	if err != nil {
		t.Fatalf("filtered feed: %v", err)
	}
	pos := map[int64]int{}
	for i, item := range feed {
		pos[item.ID] = i
	}
	if _, ok := pos[downranked.ID]; !ok {
		t.Fatal("downranked video should stay in the feed")
	}
	if pos[downranked.ID] < pos[kept.ID] {
		t.Fatalf("downranked video still ranked above the kept one: %d < %d", pos[downranked.ID], pos[kept.ID])
	}

	unfiltered, err := a.PublicFeedFor(ctx, 48, "", Blacklist{}, nil)
	if err != nil {
		t.Fatalf("unfiltered feed: %v", err)
	}
	pos = map[int64]int{}
	for i, item := range unfiltered {
		pos[item.ID] = i
	}
	if pos[downranked.ID] > pos[kept.ID] {
		t.Fatal("without personalization the newer video should stay above the older one")
	}
}

func TestNotInterestedIsPerProfile(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the per-profile test")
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
		"profiles_"+suffix).Scan(&accountID, &uid); err != nil {
		t.Fatalf("insert account: %v", err)
	}
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM videos WHERE uploader_uid = $1`, uid)
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id = $1`, accountID)
	}()
	profileA := mustProfile(t, ctx, db, accountID)
	var profileB uuid.UUID
	if err := db.Admin.QueryRow(ctx,
		`INSERT INTO profiles (account_id, name) VALUES ($1, 'second') RETURNING id`,
		accountID).Scan(&profileB); err != nil {
		t.Fatalf("insert second profile: %v", err)
	}

	a := New(db, config.Config{})
	kept, err := a.PublishPost(ctx, accountID, uid, profileA, PostInput{
		ContentType: "text", Title: "保留的稿子", BodyMD: "正文",
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("kept post: %v", err)
	}
	down, err := a.PublishPost(ctx, accountID, uid, profileA, PostInput{
		ContentType: "text", Title: "降权的稿子", BodyMD: "正文",
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("down post: %v", err)
	}
	if err := a.MarkNotInterested(ctx, accountID, profileA, down.ID, "127.0.0.1"); err != nil {
		t.Fatalf("mark: %v", err)
	}

	feedFor := func(profileID uuid.UUID) []FeedVideo {
		t.Helper()
		tx, err := db.BeginScoped(ctx, accountID, profileID)
		if err != nil {
			t.Fatalf("scope: %v", err)
		}
		items, err := a.PublicFeedFor(database.WithTx(ctx, tx), 48, "", Blacklist{}, &profileID)
		_ = tx.Rollback(ctx)
		if err != nil {
			t.Fatalf("feed: %v", err)
		}
		return items
	}
	pos := func(items []FeedVideo, id int64) int {
		for i, item := range items {
			if item.ID == id {
				return i
			}
		}
		return -1
	}

	aFeed := feedFor(profileA)
	if pos(aFeed, down.ID) <= pos(aFeed, kept.ID) {
		t.Fatal("profile A did not downrank the marked video")
	}
	bFeed := feedFor(profileB)
	if pos(bFeed, down.ID) >= pos(bFeed, kept.ID) {
		t.Fatal("profile B was affected by another profile's signal")
	}

	tx, err := db.BeginScoped(ctx, accountID, profileA)
	if err != nil {
		t.Fatalf("count scope A: %v", err)
	}
	count, err := a.CountNotInterested(database.WithTx(ctx, tx), profileA)
	_ = tx.Rollback(ctx)
	if err != nil || count != 1 {
		t.Fatalf("count A=%d err=%v", count, err)
	}
	tx, err = db.BeginScoped(ctx, accountID, profileB)
	if err != nil {
		t.Fatalf("count scope B: %v", err)
	}
	count, err = a.CountNotInterested(database.WithTx(ctx, tx), profileB)
	_ = tx.Rollback(ctx)
	if err != nil || count != 0 {
		t.Fatalf("count B=%d err=%v", count, err)
	}

	if _, err := a.ClearNotInterested(ctx, accountID, profileA, "127.0.0.1"); err != nil {
		t.Fatalf("clear: %v", err)
	}
	aFeed = feedFor(profileA)
	if pos(aFeed, down.ID) >= pos(aFeed, kept.ID) {
		t.Fatal("clearing the signal did not restore chronological order")
	}
}

func TestBlacklistDomainFilter(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the domain test")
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
		"domain_"+suffix).Scan(&accountID, &uid); err != nil {
		t.Fatalf("insert account: %v", err)
	}
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM videos WHERE uploader_uid = $1`, uid)
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id = $1`, accountID)
	}()
	profileID := mustProfile(t, ctx, db, accountID)

	a := New(db, config.Config{})
	keep, err := a.PublishPost(ctx, accountID, uid, profileID, PostInput{
		ContentType: "text", Title: "域名保留稿", BodyMD: "正文",
	}, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	blocked, err := a.PublishPost(ctx, accountID, uid, profileID, PostInput{
		ContentType: "text", Title: "域名屏蔽稿", BodyMD: "正文",
	}, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Admin.Exec(ctx,
		`UPDATE videos SET source_url = 'https://bad.example/video' WHERE id = $1`, blocked.ID); err != nil {
		t.Fatalf("set source_url: %v", err)
	}
	if _, err := db.Admin.Exec(ctx,
		`UPDATE accounts SET global_settings = jsonb_build_object('blacklist_domains', '["bad.example"]'::jsonb)
		 WHERE id = $1`, accountID); err != nil {
		t.Fatalf("set blacklist: %v", err)
	}
	bl, err := a.BlacklistFor(ctx, accountID)
	if err != nil || len(bl.Domains) != 1 {
		t.Fatalf("blacklist = %+v err=%v", bl, err)
	}
	feed, err := a.PublicFeedFiltered(ctx, 48, "", bl)
	if err != nil {
		t.Fatalf("feed: %v", err)
	}
	seen := map[int64]bool{}
	for _, item := range feed {
		seen[item.ID] = true
	}
	if seen[blocked.ID] {
		t.Fatal("blocked source domain is still in the feed")
	}
	if !seen[keep.ID] {
		t.Fatal("unrelated post was filtered out")
	}
	suggestions, err := a.SuggestionsFiltered(ctx, "域名", 10, bl)
	if err != nil {
		t.Fatalf("suggestions: %v", err)
	}
	seenSuggestion := map[int64]bool{}
	for _, item := range suggestions {
		seenSuggestion[item.ID] = true
	}
	if seenSuggestion[blocked.ID] || !seenSuggestion[keep.ID] {
		t.Fatalf("domain-filtered suggestions = %+v", suggestions)
	}
}
