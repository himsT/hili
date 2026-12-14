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

func TestUserVideosSortAndPage(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the space videos test")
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
		"spacevideos_"+suffix).Scan(&accountID, &uid); err != nil {
		t.Fatalf("insert account: %v", err)
	}
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM videos WHERE uploader_uid = $1`, uid)
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id = $1`, accountID)
	}()
	profileID := mustProfile(t, ctx, db, accountID)

	a := New(db, config.Config{})
	var posts []*Video
	for _, title := range []string{"最早", "中间", "最新"} {
		post, err := a.PublishPost(ctx, accountID, uid, profileID, PostInput{
			ContentType: "text", Title: "空间排序" + title, BodyMD: "正文",
		}, "127.0.0.1")
		if err != nil {
			t.Fatalf("publish: %v", err)
		}
		posts = append(posts, post)
	}
	for i := 0; i < 3; i++ {
		if _, err := db.Admin.Exec(ctx,
			`INSERT INTO profile_events (profile_id, video_id, event_type) VALUES ($1, $2, 'watch')`,
			profileID, posts[0].ID); err != nil {
			t.Fatalf("watch event: %v", err)
		}
	}

	latest, err := a.UserVideos(ctx, uid, "latest", 24, 0)
	if err != nil || len(latest) != 3 || latest[0].ID != posts[2].ID {
		t.Fatalf("latest = %+v err=%v", latest, err)
	}
	views, err := a.UserVideos(ctx, uid, "views", 24, 0)
	if err != nil || len(views) != 3 || views[0].ID != posts[0].ID {
		t.Fatalf("views = %+v err=%v", views, err)
	}
	page1, err := a.UserVideos(ctx, uid, "latest", 1, 0)
	if err != nil || len(page1) != 1 || page1[0].ID != posts[2].ID {
		t.Fatalf("page1 = %+v err=%v", page1, err)
	}
	page2, err := a.UserVideos(ctx, uid, "latest", 1, 1)
	if err != nil || len(page2) != 1 || page2[0].ID == page1[0].ID {
		t.Fatalf("page2 = %+v err=%v", page2, err)
	}
}
