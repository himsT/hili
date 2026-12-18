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

func TestDispatchScheduledPublish(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the scheduled publish test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	db, err := database.Open(ctx, config.Database{URL: appDSN, AdminURL: adminDSN, MaxConns: 4})
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer db.Close()

	suffix := strconv.FormatInt(time.Now().UnixNano(), 36)
	insert := func(prefix string) (int64, int64) {
		t.Helper()
		var id, uid int64
		if err := db.Admin.QueryRow(ctx,
			`INSERT INTO accounts (username, password_hash) VALUES ($1, 'x') RETURNING id, uid`,
			prefix+"_"+suffix).Scan(&id, &uid); err != nil {
			t.Fatalf("insert account: %v", err)
		}
		return id, uid
	}
	uploaderID, uploaderUID := insert("schup")
	followerID, followerUID := insert("schfan")
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM videos WHERE uploader_uid = $1`, uploaderUID)
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id IN ($1, $2)`, uploaderID, followerID)
	}()
	uploaderProfile := mustProfile(t, ctx, db, uploaderID)
	followerProfile := mustProfile(t, ctx, db, followerID)
	a := New(db, config.Config{})
	if _, err := a.ToggleFollow(ctx, followerID, followerUID, uploaderUID, followerProfile, "127.0.0.1"); err != nil {
		t.Fatalf("follow: %v", err)
	}

	past := time.Now().Add(-time.Minute)
	due, err := a.PublishPost(ctx, uploaderID, uploaderUID, uploaderProfile, PostInput{
		ContentType: "text", Title: "到点的定时稿", BodyMD: "正文", PublishAt: &past,
	}, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(time.Hour)
	later, err := a.PublishPost(ctx, uploaderID, uploaderUID, uploaderProfile, PostInput{
		ContentType: "text", Title: "还没到点", BodyMD: "正文", PublishAt: &future,
	}, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}

	dispatched, err := a.DispatchScheduledPublish(ctx, 20)
	if err != nil || dispatched != 1 {
		t.Fatalf("dispatch = %d err=%v", dispatched, err)
	}
	var count int
	if err := db.Admin.QueryRow(ctx,
		`SELECT count(*) FROM notifications
		 WHERE account_id = $1 AND kind = 'publish' AND video_id = $2`, followerID, due.ID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("publish notifications = %d", count)
	}
	if err := db.Admin.QueryRow(ctx,
		`SELECT count(*) FROM notifications WHERE video_id = $1 AND kind = 'publish'`, later.ID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("future video notified: %d", count)
	}
	again, err := a.DispatchScheduledPublish(ctx, 20)
	if err != nil || again != 0 {
		t.Fatalf("second dispatch = %d err=%v", again, err)
	}
	var notified *time.Time
	if err := db.Admin.QueryRow(ctx,
		`SELECT publish_notified_at FROM videos WHERE id = $1`, due.ID).Scan(&notified); err != nil {
		t.Fatal(err)
	}
	if notified == nil {
		t.Fatal("publish_notified_at was not set")
	}
}
