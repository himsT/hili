package app

import (
	"context"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"hili/internal/config"
	"hili/internal/database"
)

func TestDirectMessages(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the message test")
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
	aID, aUID := insert("msga")
	bID, bUID := insert("msgb")
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id IN ($1, $2)`, aID, bID)
	}()
	aProfile := mustProfile(t, ctx, db, aID)
	bProfile := mustProfile(t, ctx, db, bID)
	app := New(db, config.Config{})

	msg, err := app.SendMessage(ctx, aID, aUID, aProfile, bUID, "你好，第一条私信", "127.0.0.1")
	if err != nil || !msg.Mine || msg.Body != "你好，第一条私信" {
		t.Fatalf("send: %+v err=%v", msg, err)
	}
	if _, err := app.SendMessage(ctx, aID, aUID, aProfile, aUID, "给自己", "127.0.0.1"); err == nil {
		t.Fatal("self message accepted")
	}
	if _, err := app.SendMessage(ctx, aID, aUID, aProfile, bUID, strings.Repeat("x", 2001), "127.0.0.1"); err == nil {
		t.Fatal("overlong message accepted")
	}

	list, err := app.ListConversations(ctx, bID, bProfile)
	if err != nil || len(list) != 1 {
		t.Fatalf("conversations = %+v err=%v", list, err)
	}
	if list[0].UID != aUID || list[0].Unread != 1 || list[0].LastMessage != "你好，第一条私信" {
		t.Fatalf("conversation = %+v", list[0])
	}
	if _, err := db.Admin.Exec(ctx, `UPDATE accounts SET disabled_at = now() WHERE id = $1`, aID); err != nil {
		t.Fatalf("disable sender: %v", err)
	}
	hidden, err := app.ListConversations(ctx, bID, bProfile)
	if err != nil || len(hidden) != 0 {
		t.Fatalf("conversations with disabled sender = %+v err=%v", hidden, err)
	}
	hiddenUnread, err := app.MessageUnread(ctx, bID, bProfile)
	if err != nil || hiddenUnread != 0 {
		t.Fatalf("unread with disabled sender = %d err=%v", hiddenUnread, err)
	}
	if _, err := app.OpenThread(ctx, bID, bProfile, aUID); err == nil {
		t.Fatal("thread with disabled sender accepted")
	}
	if _, err := db.Admin.Exec(ctx, `UPDATE accounts SET disabled_at = NULL WHERE id = $1`, aID); err != nil {
		t.Fatalf("enable sender: %v", err)
	}
	list, err = app.ListConversations(ctx, bID, bProfile)
	if err != nil || len(list) != 1 || list[0].Unread != 1 {
		t.Fatalf("conversations after re-enable = %+v err=%v", list, err)
	}
	thread, err := app.OpenThread(ctx, bID, bProfile, aUID)
	if err != nil || len(thread.Messages) != 1 || thread.Messages[0].Mine {
		t.Fatalf("thread = %+v err=%v", thread, err)
	}
	unread, err := app.MessageUnread(ctx, bID, bProfile)
	if err != nil || unread != 0 {
		t.Fatalf("unread after open = %d err=%v", unread, err)
	}
	reply, err := app.SendMessage(ctx, bID, bUID, bProfile, aUID, "收到", "127.0.0.1")
	if err != nil || !reply.Mine {
		t.Fatalf("reply: %+v err=%v", reply, err)
	}
	aList, err := app.ListConversations(ctx, aID, aProfile)
	if err != nil || len(aList) != 1 || aList[0].Unread != 1 || aList[0].LastMessage != "收到" {
		t.Fatalf("a conversations = %+v err=%v", aList, err)
	}
	var notices int
	if err := db.Admin.QueryRow(ctx,
		`SELECT count(*) FROM notifications WHERE account_id = $1 AND kind = 'message'`, bID).Scan(&notices); err != nil {
		t.Fatal(err)
	}
	if notices != 1 {
		t.Fatalf("message notices = %d", notices)
	}
	tx, err := db.BeginScoped(ctx, aID, aProfile)
	if err != nil {
		t.Fatalf("badge scope: %v", err)
	}
	badgeNotices, badgeMessages, err := app.BadgeCounts(database.WithTx(ctx, tx), aID)
	_ = tx.Rollback(ctx)
	if err != nil || badgeNotices != 1 || badgeMessages != 1 {
		t.Fatalf("badge counts = %d/%d err=%v, want 1/1", badgeNotices, badgeMessages, err)
	}
	if _, err := app.OpenThread(ctx, bID, bProfile, 99999999); err == nil {
		t.Fatal("missing user thread accepted")
	}
}
