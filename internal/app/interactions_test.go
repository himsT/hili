package app

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"

	"hili/internal/config"
	"hili/internal/database"
	"hili/internal/source"
)

func TestInteractionsFlow(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the interactions test")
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
		"act_"+suffix).Scan(&accountID, &uid); err != nil {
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
		Platform: "demo", VideoID: "act" + suffix, SourceURL: "https://example.com/act",
		Title: "互动测试", DurationSeconds: 10,
		Streams: []source.Stream{{Quality: "720p", Mode: "direct", URL: "https://cdn.example/a.mp4"}},
	}}
	video, err := a.PublishVideo(ctx, accountID, uid, profileID, PublishVideoInput{URL: "https://example.com/act"}, "127.0.0.1")
	if err != nil {
		t.Fatalf("publish: %v", err)
	}

	stateTx, err := db.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		t.Fatal(err)
	}
	state, err := a.ViewerReactions(database.WithTx(ctx, stateTx), profileID, video.ID)
	_ = stateTx.Rollback(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if state.Liked || state.Favorited || state.Coins != 0 {
		t.Fatalf("initial state = %+v", state)
	}

	stats, active, err := a.ToggleReaction(ctx, accountID, profileID, video.ID, "like", "127.0.0.1")
	if err != nil || !active || stats.Likes != 1 {
		t.Fatalf("like: stats=%+v active=%v err=%v", stats, active, err)
	}
	stateTx, err = db.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		t.Fatal(err)
	}
	state, _ = a.ViewerReactions(database.WithTx(ctx, stateTx), profileID, video.ID)
	_ = stateTx.Rollback(ctx)
	if !state.Liked {
		t.Fatal("viewer state did not record like")
	}
	stats, active, err = a.ToggleReaction(ctx, accountID, profileID, video.ID, "like", "127.0.0.1")
	if err != nil || active || stats.Likes != 0 {
		t.Fatalf("unlike: stats=%+v active=%v err=%v", stats, active, err)
	}

	if _, _, err := a.ToggleReaction(ctx, accountID, profileID, video.ID, "coin", "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	stats, _, err = a.ToggleReaction(ctx, accountID, profileID, video.ID, "coin", "127.0.0.1")
	if err != nil || stats.Coins != 2 {
		t.Fatalf("coins: stats=%+v err=%v", stats, err)
	}
	if _, _, err := a.ToggleReaction(ctx, accountID, profileID, video.ID, "coin", "127.0.0.1"); err == nil {
		t.Fatal("third coin accepted")
	}

	if _, err := db.Admin.Exec(ctx,
		`UPDATE accounts SET location_city = '杭州', ip_location = '英国 · 英格兰 · 伦敦' WHERE id = $1`,
		accountID); err != nil {
		t.Fatalf("set comment author location: %v", err)
	}
	comment, err := a.AddComment(ctx, accountID, profileID, video.ID, "第一条评论", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		t.Fatal(err)
	}
	scoped := database.WithTx(ctx, tx)
	items, total, err := a.Comments(scoped, video.ID, 20, 0)
	if err != nil {
		t.Fatal(err)
	}
	_ = tx.Rollback(ctx)
	if total != 1 || len(items) != 1 || !items[0].IsMine || items[0].AuthorName == "" {
		t.Fatalf("comments = %+v total=%d", items, total)
	}
	if items[0].AuthorLocation == nil || *items[0].AuthorLocation != "杭州" ||
		items[0].AuthorIPLocation == nil || *items[0].AuthorIPLocation != "英国 · 英格兰 · 伦敦" {
		t.Fatalf("comment locations = %+v", items[0])
	}

	if err := a.DeleteComment(ctx, accountID, profileID, comment.ID, "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	tx, err = db.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		t.Fatal(err)
	}
	_, total, err = a.Comments(database.WithTx(ctx, tx), video.ID, 20, 0)
	_ = tx.Rollback(ctx)
	if err != nil || total != 0 {
		t.Fatalf("after delete total=%d err=%v", total, err)
	}
}

func TestCommentPaginationNoDuplicates(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the pagination test")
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
		"page_"+suffix).Scan(&accountID, &uid); err != nil {
		t.Fatalf("insert account: %v", err)
	}
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM videos WHERE uploader_uid = $1`, uid)
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id = $1`, accountID)
	}()
	profileID := mustProfile(t, ctx, db, accountID)
	a := New(db, config.Config{})

	post, err := a.PublishPost(ctx, accountID, uid, profileID, PostInput{
		ContentType: "text", Title: "分页测试", BodyMD: "正文",
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("publish: %v", err)
	}

	ids := make([]int64, 0, 23)
	for i := 0; i < 23; i++ {
		c, err := a.AddComment(ctx, accountID, profileID, post.ID,
			"分页评论 "+strconv.Itoa(i), "127.0.0.1")
		if err != nil {
			t.Fatalf("comment %d: %v", i, err)
		}
		ids = append(ids, c.ID)
	}
	// Give everything the same timestamp so ordering relies on the id
	// tie-breaker; without it offset pages can repeat rows.
	if _, err := db.Admin.Exec(ctx,
		`UPDATE profile_comments SET created_at = '2026-01-01T00:00:00Z' WHERE video_id = $1`,
		post.ID); err != nil {
		t.Fatalf("tie timestamps: %v", err)
	}
	if _, err := a.AddCommentTo(ctx, accountID, profileID, post.ID, &ids[0],
		"一条回复", "127.0.0.1"); err != nil {
		t.Fatalf("reply: %v", err)
	}

	fetch := func(offset int) ([]Comment, int) {
		t.Helper()
		tx, err := db.BeginScoped(ctx, accountID, profileID)
		if err != nil {
			t.Fatalf("scope: %v", err)
		}
		items, total, err := a.Comments(database.WithTx(ctx, tx), post.ID, 10, offset)
		_ = tx.Rollback(ctx)
		if err != nil {
			t.Fatalf("comments offset %d: %v", offset, err)
		}
		return items, total
	}

	seen := map[int64]bool{}
	parents := 0
	total := 0
	for offset := 0; offset < 30; offset += 10 {
		items, count := fetch(offset)
		total = count
		if len(items) == 0 {
			break
		}
		for _, item := range items {
			if seen[item.ID] {
				t.Fatalf("comment %d repeated across pages", item.ID)
			}
			seen[item.ID] = true
			if item.ParentID == nil {
				parents++
			}
		}
	}
	if total != 24 {
		t.Fatalf("total = %d, want 24 (23 top-level + 1 reply)", total)
	}
	if parents != 23 {
		t.Fatalf("top-level = %d, want 23", parents)
	}
	if len(seen) != 24 {
		t.Fatalf("unique = %d, want 24", len(seen))
	}
}
