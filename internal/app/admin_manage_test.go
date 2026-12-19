package app

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"hili/internal/config"
	"hili/internal/database"
	"hili/internal/source"
)

func TestAdminManageFlow(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the admin test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := database.Open(ctx, config.Database{URL: appDSN, AdminURL: adminDSN, MaxConns: 4})
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer db.Close()

	suffix := strconv.FormatInt(time.Now().UnixNano(), 36)
	mk := func(name string, admin bool) (int64, int64) {
		var id, uid int64
		if err := db.Admin.QueryRow(ctx,
			`INSERT INTO accounts (username, password_hash, is_admin) VALUES ($1, 'x', $2) RETURNING id, uid`,
			name+"_"+suffix, admin).Scan(&id, &uid); err != nil {
			t.Fatalf("insert account: %v", err)
		}
		return id, uid
	}
	adminID, adminUID := mk("adm", true)
	targetID, targetUID := mk("tgt", false)
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM videos WHERE uploader_uid = $1`, targetUID)
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id IN ($1,$2)`, adminID, targetID)
	}()
	adminProfile := mustProfile(t, ctx, db, adminID)
	targetProfile := mustProfile(t, ctx, db, targetID)

	a := New(db, config.Config{})
	a.Source = fakeResolver{result: &source.Result{
		Platform: "demo", VideoID: "adm" + suffix, SourceURL: "https://example.com/adm",
		Title:   "后台测试稿件",
		Streams: []source.Stream{{Quality: "720p", Mode: "direct", URL: "https://cdn.example/a.mp4"}},
	}}
	video, err := a.PublishVideo(ctx, targetID, targetUID, targetProfile, PublishVideoInput{URL: "https://example.com/adm"}, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	comment, err := a.AddComment(ctx, targetID, targetProfile, video.ID, "后台要删的评论", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	reply, err := a.AddCommentTo(ctx, targetID, targetProfile, video.ID, &comment.ID, "后台要删的回复", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}

	users, total, err := a.AdminUsers(ctx, "tgt", 30, 0)
	if err != nil || total != 1 || len(users) != 1 || users[0].UID != targetUID {
		t.Fatalf("users=%+v total=%d err=%v", users, total, err)
	}
	videos, total, err := a.AdminVideos(ctx, "后台测试", 30, 0)
	if err != nil || total != 1 || len(videos) != 1 || videos[0].ID != video.ID {
		t.Fatalf("videos=%+v total=%d err=%v", videos, total, err)
	}

	if err := a.AdminSetVideoVisibility(ctx, adminID, adminProfile, video.ID, "private", "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.PublicVideo(ctx, video.ID); err == nil {
		t.Fatal("private video still public")
	}
	if _, err := a.AdminBulkVideos(ctx, adminID, adminProfile, []int64{video.ID}, "restore", "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.PublicVideo(ctx, video.ID); err != nil {
		t.Fatalf("restored video not public: %v", err)
	}

	if err := a.AdminDeleteComment(ctx, adminID, adminProfile, comment.ID, "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	var activeReplies int
	if err := db.Admin.QueryRow(ctx,
		`SELECT count(*) FROM profile_comments WHERE id = $1 AND deleted_at IS NULL`, reply.ID).
		Scan(&activeReplies); err != nil {
		t.Fatal(err)
	}
	if activeReplies != 0 {
		t.Fatal("reply to deleted comment is still visible")
	}
	comments, total, err := a.AdminComments(ctx, "后台要删", 30, 0)
	if err != nil || total != 0 || len(comments) != 0 {
		t.Fatalf("comments=%+v total=%d err=%v", comments, total, err)
	}

	if err := a.AdminSetUserDisabled(ctx, adminID, adminProfile, targetUID, true, "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	var disabled *time.Time
	if err := db.Admin.QueryRow(ctx, `SELECT disabled_at FROM accounts WHERE uid = $1`, targetUID).Scan(&disabled); err != nil {
		t.Fatal(err)
	}
	if disabled == nil {
		t.Fatal("target not disabled")
	}
	if err := a.AdminSetUserDisabled(ctx, adminID, adminProfile, adminUID, true, "127.0.0.1"); err == nil {
		t.Fatal("admin disabled self")
	}
}
