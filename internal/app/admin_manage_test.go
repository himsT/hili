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
	extraID, extraUID := mk("bulk", false)
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM videos WHERE uploader_uid = $1`, targetUID)
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id IN ($1,$2,$3)`, adminID, targetID, extraID)
	}()
	adminProfile := mustProfile(t, ctx, db, adminID)
	targetProfile := mustProfile(t, ctx, db, targetID)
	_, tokenHash, err := newAccountToken()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Admin.Exec(ctx,
		`INSERT INTO account_tokens (account_id, purpose, token_hash, expires_at)
		 VALUES ($1, 'reset_password', $2, now() + interval '1 hour')`,
		targetID, tokenHash); err != nil {
		t.Fatal(err)
	}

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

	// Every admin mutation must write its audit row in the same transaction.
	// A missing audit profile makes the log insert fail, so the action itself
	// has to roll back as well.
	rollbackProfile := uuid.Nil
	comment2, err := a.AddComment(ctx, targetID, targetProfile, video.ID, "回滚检查评论", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if err := a.AdminDeleteComment(ctx, adminID, rollbackProfile, comment2.ID, "127.0.0.1"); err == nil {
		t.Fatal("delete comment without audit profile succeeded")
	}
	if err := a.AdminDeleteComment(ctx, adminID, adminProfile, comment2.ID, "127.0.0.1"); err != nil {
		t.Fatalf("cleanup rollback comment: %v", err)
	}
	if err := a.AdminSetVideoVisibility(ctx, adminID, rollbackProfile, video.ID, "private", "127.0.0.1"); err == nil {
		t.Fatal("video visibility without audit profile succeeded")
	}
	if _, err := a.PublicVideo(ctx, video.ID); err != nil {
		t.Fatalf("video visibility did not roll back: %v", err)
	}
	if _, err := a.AdminBulkVideos(ctx, adminID, rollbackProfile, []int64{video.ID}, "hide", "127.0.0.1"); err == nil {
		t.Fatal("bulk hide without audit profile succeeded")
	}
	if _, err := a.PublicVideo(ctx, video.ID); err != nil {
		t.Fatalf("bulk hide did not roll back: %v", err)
	}
	if err := a.AdminSetUserDisabled(ctx, adminID, rollbackProfile, targetUID, true, "127.0.0.1"); err == nil {
		t.Fatal("ban without audit profile succeeded")
	}
	var stillDisabled *time.Time
	if err := db.Admin.QueryRow(ctx, `SELECT disabled_at FROM accounts WHERE uid = $1`, targetUID).Scan(&stillDisabled); err != nil {
		t.Fatal(err)
	}
	if stillDisabled != nil {
		t.Fatal("ban did not roll back")
	}
	var reportID int64
	if err := db.Admin.QueryRow(ctx,
		`INSERT INTO reports (reporter_account_id, target_type, target_id, reason)
		 VALUES ($1, 'video', $2, '回滚检查') RETURNING id`, targetID, video.ID).Scan(&reportID); err != nil {
		t.Fatal(err)
	}
	if err := a.AdminResolveReport(ctx, adminID, rollbackProfile, reportID, "resolved", "127.0.0.1"); err == nil {
		t.Fatal("resolve report without audit profile succeeded")
	}
	var reportStatus string
	if err := db.Admin.QueryRow(ctx, `SELECT status FROM reports WHERE id = $1`, reportID).Scan(&reportStatus); err != nil {
		t.Fatal(err)
	}
	if reportStatus != "open" {
		t.Fatalf("report status = %q after rollback", reportStatus)
	}

	if _, err := a.AdminBulkSetUsersDisabled(ctx, adminID, adminProfile, []int64{targetUID, extraUID, extraUID}, true, "127.0.0.1"); err != nil {
		t.Fatalf("bulk ban: %v", err)
	}
	var disabledCount int
	if err := db.Admin.QueryRow(ctx,
		`SELECT count(*) FROM accounts WHERE uid = ANY($1::bigint[]) AND disabled_at IS NOT NULL`,
		[]int64{targetUID, extraUID}).Scan(&disabledCount); err != nil {
		t.Fatal(err)
	}
	if disabledCount != 2 {
		t.Fatalf("bulk disabled count = %d", disabledCount)
	}
	var activeTokens int
	if err := db.Admin.QueryRow(ctx,
		`SELECT count(*) FROM account_tokens WHERE account_id = $1 AND used_at IS NULL`, targetID).
		Scan(&activeTokens); err != nil {
		t.Fatal(err)
	}
	if activeTokens != 0 {
		t.Fatalf("bulk ban left %d unused tokens", activeTokens)
	}
	if _, err := a.AdminBulkSetUsersDisabled(ctx, adminID, adminProfile, []int64{targetUID, adminUID}, true, "127.0.0.1"); err == nil {
		t.Fatal("bulk ban with self succeeded")
	}
	if _, err := a.AdminBulkSetUsersDisabled(ctx, adminID, adminProfile, []int64{targetUID, 999999999}, false, "127.0.0.1"); err == nil {
		t.Fatal("bulk unban with missing uid succeeded")
	}
	if _, err := a.AdminBulkSetUsersDisabled(ctx, adminID, adminProfile, nil, false, "127.0.0.1"); err == nil {
		t.Fatal("empty bulk list succeeded")
	}
	if affected, err := a.AdminBulkSetUsersDisabled(ctx, adminID, adminProfile, []int64{targetUID, extraUID}, false, "127.0.0.1"); err != nil || affected != 2 {
		t.Fatalf("bulk unban affected=%d err=%v", affected, err)
	}
	if err := db.Admin.QueryRow(ctx,
		`SELECT count(*) FROM accounts WHERE uid = ANY($1::bigint[]) AND disabled_at IS NOT NULL`,
		[]int64{targetUID, extraUID}).Scan(&disabledCount); err != nil {
		t.Fatal(err)
	}
	if disabledCount != 0 {
		t.Fatalf("bulk unban left %d disabled", disabledCount)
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
