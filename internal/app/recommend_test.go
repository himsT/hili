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
)

func TestRecommendationSignalsAndRelated(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the recommendation test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := database.Open(ctx, config.Database{URL: appDSN, AdminURL: adminDSN, MaxConns: 4})
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer db.Close()

	suffix := strconv.FormatInt(time.Now().UnixNano(), 36)
	newAccount := func(prefix string) (int64, int64) {
		t.Helper()
		var accountID, uid int64
		if err := db.Admin.QueryRow(ctx,
			`INSERT INTO accounts (username, password_hash) VALUES ($1, 'x') RETURNING id, uid`,
			prefix+"_"+suffix).Scan(&accountID, &uid); err != nil {
			t.Fatalf("insert %s: %v", prefix, err)
		}
		return accountID, uid
	}
	viewerID, viewerUID := newAccount("recviewer")
	authorAID, authorAUID := newAccount("recauthor")
	authorBID, authorBUID := newAccount("recother")
	defer func() {
		_, _ = db.Admin.Exec(context.Background(),
			`DELETE FROM videos WHERE uploader_uid IN ($1, $2)`, authorAUID, authorBUID)
		_, _ = db.Admin.Exec(context.Background(),
			`DELETE FROM accounts WHERE id IN ($1, $2, $3)`, viewerID, authorAID, authorBID)
	}()
	profileA := mustProfile(t, ctx, db, viewerID)
	var profileB uuid.UUID
	if err := db.Admin.QueryRow(ctx,
		`INSERT INTO profiles (account_id, name) VALUES ($1, 'second') RETURNING id`,
		viewerID).Scan(&profileB); err != nil {
		t.Fatalf("insert second profile: %v", err)
	}
	authorAProfile := mustProfile(t, ctx, db, authorAID)
	authorBProfile := mustProfile(t, ctx, db, authorBID)

	a := New(db, config.Config{})
	publish := func(accountID, uid int64, profileID uuid.UUID, title string) *Video {
		t.Helper()
		post, err := a.PublishPost(ctx, accountID, uid, profileID, PostInput{
			ContentType: "text", Title: title, BodyMD: "正文",
		}, "127.0.0.1")
		if err != nil {
			t.Fatalf("publish %q: %v", title, err)
		}
		return post
	}
	oldA := publish(authorAID, authorAUID, authorAProfile, "推荐旧稿A"+suffix)
	newB := publish(authorBID, authorBUID, authorBProfile, "推荐新稿B"+suffix)
	target := publish(authorAID, authorAUID, authorAProfile, "推荐锚点"+suffix)
	if _, err := db.Admin.Exec(ctx,
		`UPDATE videos SET created_at = now() - interval '2 days' WHERE id = $1`, oldA.ID); err != nil {
		t.Fatalf("age oldA: %v", err)
	}
	if _, err := db.Admin.Exec(ctx,
		`UPDATE videos SET created_at = now() - interval '1 hour' WHERE id = $1`, newB.ID); err != nil {
		t.Fatalf("age newB: %v", err)
	}
	if _, err := db.Admin.Exec(ctx,
		`UPDATE videos SET created_at = now() - interval '5 minutes' WHERE id = $1`, target.ID); err != nil {
		t.Fatalf("age target: %v", err)
	}
	if _, err := db.Admin.Exec(ctx,
		`UPDATE videos SET source_platform = 'recplatform' WHERE id IN ($1, $2)`, newB.ID, target.ID); err != nil {
		t.Fatalf("set related platform: %v", err)
	}

	// Give both candidates one like so their global engagement is equal; only
	// profile A's like on oldA should create a personal author preference.
	if _, _, err := a.ToggleReaction(ctx, viewerID, profileA, oldA.ID, "like", "127.0.0.1"); err != nil {
		t.Fatalf("viewer like: %v", err)
	}
	if _, _, err := a.ToggleReaction(ctx, authorBID, authorBProfile, newB.ID, "like", "127.0.0.1"); err != nil {
		t.Fatalf("baseline like: %v", err)
	}

	feedFor := func(profileID uuid.UUID) []FeedVideo {
		t.Helper()
		tx, err := db.BeginScoped(ctx, viewerID, profileID)
		if err != nil {
			t.Fatalf("scope feed: %v", err)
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
	feedA := feedFor(profileA)
	if pos(feedA, oldA.ID) < 0 || pos(feedA, newB.ID) < 0 || pos(feedA, oldA.ID) >= pos(feedA, newB.ID) {
		t.Fatalf("profile A positive affinity order oldA=%d newB=%d", pos(feedA, oldA.ID), pos(feedA, newB.ID))
	}
	feedB := feedFor(profileB)
	if pos(feedB, oldA.ID) < 0 || pos(feedB, newB.ID) < 0 || pos(feedB, newB.ID) >= pos(feedB, oldA.ID) {
		t.Fatalf("profile B was affected by profile A: oldA=%d newB=%d", pos(feedB, oldA.ID), pos(feedB, newB.ID))
	}

	// Following an author boosts their content even without a like event.
	if _, err := a.ToggleFollow(ctx, viewerID, viewerUID, authorAUID, profileB, "127.0.0.1"); err != nil {
		t.Fatalf("follow: %v", err)
	}
	feedB = feedFor(profileB)
	if pos(feedB, oldA.ID) >= pos(feedB, newB.ID) {
		t.Fatalf("follow boost order oldA=%d newB=%d", pos(feedB, oldA.ID), pos(feedB, newB.ID))
	}

	// Related videos exclude the anchor, prefer the same author, and obey the
	// viewer blacklist.
	related, err := a.RelatedVideos(ctx, target.ID, 4, Blacklist{}, nil)
	if err != nil {
		t.Fatalf("related: %v", err)
	}
	if pos(related, target.ID) >= 0 {
		t.Fatal("related list included the current video")
	}
	if pos(related, oldA.ID) < 0 || pos(related, oldA.ID) >= pos(related, newB.ID) {
		t.Fatalf("related order = %+v", related)
	}
	filtered, err := a.RelatedVideos(ctx, target.ID, 4, Blacklist{Keywords: []string{"推荐旧稿a"}}, nil)
	if err != nil {
		t.Fatalf("filtered related: %v", err)
	}
	if pos(filtered, oldA.ID) >= 0 || pos(filtered, newB.ID) < 0 {
		t.Fatalf("related blacklist = %+v", filtered)
	}
	if _, err := a.RelatedVideos(ctx, 999999999, 4, Blacklist{}, nil); err == nil {
		t.Fatal("related accepted a missing video")
	}

	comment, err := a.AddComment(ctx, viewerID, profileA, oldA.ID, "评论也是正向信号", "127.0.0.1")
	if err != nil {
		t.Fatalf("comment: %v", err)
	}
	var commentEvents int
	if err := db.Admin.QueryRow(ctx,
		`SELECT count(*) FROM profile_events
		 WHERE profile_id = $1 AND video_id = $2 AND event_type = 'comment'`,
		profileA, oldA.ID).Scan(&commentEvents); err != nil {
		t.Fatalf("comment event count: %v", err)
	}
	if commentEvents != 1 {
		t.Fatalf("comment events = %d", commentEvents)
	}
	_ = comment
}
