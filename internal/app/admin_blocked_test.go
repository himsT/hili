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

func TestAdminBlocked(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the blocked test")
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
		"blocked_"+suffix).Scan(&accountID, &uid); err != nil {
		t.Fatalf("insert account: %v", err)
	}
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM videos WHERE uploader_uid = $1`, uid)
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id = $1`, accountID)
	}()
	profileID := mustProfile(t, ctx, db, accountID)

	a := New(db, config.Config{})
	post, err := a.PublishPost(ctx, accountID, uid, profileID, PostInput{
		ContentType: "text", Title: "受阻测试", BodyMD: "正文",
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	if _, err := db.Admin.Exec(ctx,
		`INSERT INTO video_streams (video_id, quality_label, manifest_mode, stream_url, blocked_count)
		 VALUES ($1, '720p', 'direct', 'https://example.com/a.mp4', 3),
		        ($1, '480p', 'direct', 'https://example.com/b.mp4', 0)`, post.ID); err != nil {
		t.Fatalf("insert streams: %v", err)
	}

	items, err := a.AdminBlocked(ctx, 10)
	if err != nil {
		t.Fatalf("admin blocked: %v", err)
	}
	var found *AdminBlocked
	for i := range items {
		if items[i].VideoID == post.ID {
			found = &items[i]
		}
	}
	if found == nil {
		t.Fatalf("blocked video missing: %+v", items)
	}
	if found.Blocked != 3 || found.Streams != 1 {
		t.Fatalf("blocked = %+v", found)
	}
}
