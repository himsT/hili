package app

import (
	"context"
	"errors"
	"os"
	"strconv"
	"testing"
	"time"

	"hili/internal/config"
	"hili/internal/database"
)

func TestVideoStats(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the stats test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := database.Open(ctx, config.Database{URL: appDSN, AdminURL: adminDSN, MaxConns: 4})
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer db.Close()

	suffix := strconv.FormatInt(time.Now().UnixNano(), 36)
	var ownerID, ownerUID int64
	if err := db.Admin.QueryRow(ctx,
		`INSERT INTO accounts (username, password_hash) VALUES ($1, 'x') RETURNING id, uid`,
		"stats_"+suffix).Scan(&ownerID, &ownerUID); err != nil {
		t.Fatalf("insert owner: %v", err)
	}
	var otherID int64
	if err := db.Admin.QueryRow(ctx,
		`INSERT INTO accounts (username, password_hash) VALUES ($1, 'x') RETURNING id`,
		"statsother_"+suffix).Scan(&otherID); err != nil {
		t.Fatalf("insert other: %v", err)
	}
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM videos WHERE uploader_uid = $1`, ownerUID)
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id IN ($1, $2)`, ownerID, otherID)
	}()
	ownerProfile := mustProfile(t, ctx, db, ownerID)

	a := New(db, config.Config{})
	post, err := a.PublishPost(ctx, ownerID, ownerUID, ownerProfile, PostInput{
		ContentType: "text", Title: "统计测试", BodyMD: "正文",
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	if _, err := a.AddComment(ctx, ownerID, ownerProfile, post.ID, "一条评论", "127.0.0.1"); err != nil {
		t.Fatalf("comment: %v", err)
	}

	// Backdate a few events so the daily series has more than today.
	for _, event := range []struct {
		kind string
		ago  int
	}{
		{"watch", 2}, {"like", 2}, {"favorite", 1}, {"coin", 1}, {"share", 0},
	} {
		if _, err := db.Admin.Exec(ctx,
			`INSERT INTO profile_events (profile_id, video_id, event_type, created_at)
			 VALUES ($1, $2, $3, now() - make_interval(days => $4))`,
			ownerProfile, post.ID, event.kind, event.ago); err != nil {
			t.Fatalf("insert %s event: %v", event.kind, err)
		}
	}

	if _, err := a.RollupVideoStats(ctx, 7); err != nil {
		t.Fatalf("rollup: %v", err)
	}

	stats, err := a.VideoStats(ctx, ownerUID, post.ID, 7)
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	if len(stats.Days) != 7 {
		t.Fatalf("days = %d, want 7", len(stats.Days))
	}
	if stats.Totals.Likes != 1 || stats.Totals.Favorites != 1 || stats.Totals.Coins != 1 ||
		stats.Totals.Shares != 1 || stats.Totals.Views != 1 || stats.Totals.Comments != 1 {
		t.Fatalf("totals = %+v", stats.Totals)
	}

	var views, likes, favorites, coins, shares, comments int64
	for _, day := range stats.Days {
		views += day.Views
		likes += day.Likes
		favorites += day.Favorites
		coins += day.Coins
		shares += day.Shares
		comments += day.Comments
	}
	if views != 1 || likes != 1 || favorites != 1 || coins != 1 || shares != 1 || comments != 1 {
		t.Fatalf("daily sums = views %d likes %d favorites %d coins %d shares %d comments %d",
			views, likes, favorites, coins, shares, comments)
	}

	var otherUID int64
	if err := db.Admin.QueryRow(ctx, `SELECT uid FROM accounts WHERE id = $1`, otherID).Scan(&otherUID); err != nil {
		t.Fatalf("other uid: %v", err)
	}
	if _, err := a.VideoStats(ctx, otherUID, post.ID, 7); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other account read stats: %v", err)
	}
}
