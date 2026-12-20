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

func TestNotificationsFlow(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the notification test")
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
		var accountID, uid int64
		if err := db.Admin.QueryRow(ctx,
			`INSERT INTO accounts (username, password_hash) VALUES ($1, 'x') RETURNING id, uid`,
			prefix+"_"+suffix).Scan(&accountID, &uid); err != nil {
			t.Fatalf("insert %s: %v", prefix, err)
		}
		return accountID, uid
	}
	authorID, authorUID := newAccount("notify")
	fanID, fanUID := newAccount("notifyfan")
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM videos WHERE uploader_uid = $1`, authorUID)
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id IN ($1, $2)`, authorID, fanID)
	}()
	authorProfile := mustProfile(t, ctx, db, authorID)
	fanProfile := mustProfile(t, ctx, db, fanID)

	a := New(db, config.Config{})
	post, err := a.PublishPost(ctx, authorID, authorUID, authorProfile, PostInput{
		ContentType: "text", Title: "通知测试", BodyMD: "正文",
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("publish: %v", err)
	}

	if _, _, err := a.ToggleReaction(ctx, fanID, fanProfile, post.ID, "like", "127.0.0.1"); err != nil {
		t.Fatalf("fan like: %v", err)
	}
	if _, err := a.AddComment(ctx, fanID, fanProfile, post.ID, "粉丝评论", "127.0.0.1"); err != nil {
		t.Fatalf("fan comment: %v", err)
	}
	top, err := a.AddComment(ctx, authorID, authorProfile, post.ID, "作者评论", "127.0.0.1")
	if err != nil {
		t.Fatalf("author comment: %v", err)
	}
	if _, err := a.AddCommentTo(ctx, fanID, fanProfile, post.ID, &top.ID, "粉丝回复", "127.0.0.1"); err != nil {
		t.Fatalf("fan reply: %v", err)
	}
	if _, err := a.ToggleFollow(ctx, fanID, fanUID, authorUID, fanProfile, "127.0.0.1"); err != nil {
		t.Fatalf("fan follow: %v", err)
	}

	tx, err := db.BeginScoped(ctx, authorID, authorProfile)
	if err != nil {
		t.Fatalf("author scope: %v", err)
	}
	items, total, err := a.Notifications(database.WithTx(ctx, tx), 20, 0)
	if err != nil {
		_ = tx.Rollback(ctx)
		t.Fatalf("notifications: %v", err)
	}
	unread, err := a.UnreadNotifications(database.WithTx(ctx, tx))
	if err != nil {
		_ = tx.Rollback(ctx)
		t.Fatalf("unread: %v", err)
	}
	_ = tx.Rollback(ctx)
	if total != 4 || unread != 4 || len(items) != 4 {
		t.Fatalf("notifications total=%d unread=%d items=%d", total, unread, len(items))
	}
	kinds := map[string]bool{}
	for _, n := range items {
		kinds[n.Kind] = true
		if n.Actor.UID != fanUID {
			t.Fatalf("actor = %+v", n.Actor)
		}
	}
	for _, kind := range []string{"like", "comment", "reply", "follow"} {
		if !kinds[kind] {
			t.Fatalf("missing notification kind %q: %+v", kind, items)
		}
	}

	// Once a video is private, old notifications must not keep exposing its
	// title, cover or id.
	if _, err := db.Admin.Exec(ctx, `UPDATE videos SET visibility = 'private' WHERE id = $1`, post.ID); err != nil {
		t.Fatal(err)
	}
	tx, err = db.BeginScoped(ctx, authorID, authorProfile)
	if err != nil {
		t.Fatalf("private video scope: %v", err)
	}
	privateItems, privateTotal, err := a.Notifications(database.WithTx(ctx, tx), 20, 0)
	_ = tx.Rollback(ctx)
	if err != nil || privateTotal != 4 {
		t.Fatalf("private notifications total=%d err=%v", privateTotal, err)
	}
	for _, n := range privateItems {
		if n.Video != nil {
			t.Fatalf("private video metadata leaked in notification: %+v", n)
		}
	}
	if _, err := db.Admin.Exec(ctx, `UPDATE videos SET visibility = 'public' WHERE id = $1`, post.ID); err != nil {
		t.Fatal(err)
	}

	tx, err = db.BeginScoped(ctx, authorID, authorProfile)
	if err != nil {
		t.Fatalf("read scope: %v", err)
	}
	if err := a.MarkNotificationRead(database.WithTx(ctx, tx), items[0].ID); err != nil {
		_ = tx.Rollback(ctx)
		t.Fatalf("mark read: %v", err)
	}
	_ = tx.Commit(ctx)

	tx, err = db.BeginScoped(ctx, authorID, authorProfile)
	if err != nil {
		t.Fatalf("count scope: %v", err)
	}
	unread, err = a.UnreadNotifications(database.WithTx(ctx, tx))
	_ = tx.Rollback(ctx)
	if err != nil || unread != 3 {
		t.Fatalf("unread after one read = %d err=%v", unread, err)
	}
	tx, err = db.BeginScoped(ctx, authorID, authorProfile)
	if err != nil {
		t.Fatalf("unread filter scope: %v", err)
	}
	unreadItems, unreadTotal, err := a.NotificationsFiltered(database.WithTx(ctx, tx), 20, 0, true)
	_ = tx.Rollback(ctx)
	if err != nil || unreadTotal != 3 || len(unreadItems) != 3 {
		t.Fatalf("unread filtered total=%d items=%d err=%v", unreadTotal, len(unreadItems), err)
	}
	for _, n := range unreadItems {
		if n.Read {
			t.Fatalf("read notification in unread filter: %+v", n)
		}
	}

	tx, err = db.BeginScoped(ctx, authorID, authorProfile)
	if err != nil {
		t.Fatalf("read all scope: %v", err)
	}
	if err := a.MarkAllNotificationsRead(database.WithTx(ctx, tx)); err != nil {
		_ = tx.Rollback(ctx)
		t.Fatalf("mark all: %v", err)
	}
	_ = tx.Commit(ctx)

	tx, err = db.BeginScoped(ctx, authorID, authorProfile)
	if err != nil {
		t.Fatalf("final count scope: %v", err)
	}
	unread, err = a.UnreadNotifications(database.WithTx(ctx, tx))
	_ = tx.Rollback(ctx)
	if err != nil || unread != 0 {
		t.Fatalf("unread after all = %d err=%v", unread, err)
	}

	// The fan should not see notifications meant for the author.
	tx, err = db.BeginScoped(ctx, fanID, fanProfile)
	if err != nil {
		t.Fatalf("fan scope: %v", err)
	}
	_, fanTotal, err := a.Notifications(database.WithTx(ctx, tx), 20, 0)
	_ = tx.Rollback(ctx)
	if err != nil || fanTotal != 0 {
		t.Fatalf("fan notifications total=%d err=%v", fanTotal, err)
	}
}
