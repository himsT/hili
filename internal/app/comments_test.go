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

func TestCommentThreadsAndLikes(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the comment test")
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
	authorID, authorUID := newAccount("thread")
	replierID, _ := newAccount("replier")
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM videos WHERE uploader_uid = $1`, authorUID)
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id IN ($1, $2)`, authorID, replierID)
	}()
	authorProfile := mustProfile(t, ctx, db, authorID)
	replierProfile := mustProfile(t, ctx, db, replierID)

	a := New(db, config.Config{})
	post, err := a.PublishPost(ctx, authorID, authorUID, authorProfile, PostInput{
		ContentType: "text", Title: "评论线程测试", BodyMD: "正文",
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("publish: %v", err)
	}

	top, err := a.AddComment(ctx, authorID, authorProfile, post.ID, "顶层评论", "127.0.0.1")
	if err != nil {
		t.Fatalf("top comment: %v", err)
	}
	reply, err := a.AddCommentTo(ctx, replierID, replierProfile, post.ID, &top.ID, "回复一层", "127.0.0.1")
	if err != nil {
		t.Fatalf("reply: %v", err)
	}
	if reply.ParentID == nil || *reply.ParentID != top.ID {
		t.Fatalf("reply parent = %v", reply.ParentID)
	}
	if _, err := a.AddCommentTo(ctx, authorID, authorProfile, post.ID, &reply.ID, "回复二层", "127.0.0.1"); err == nil {
		t.Fatal("nested reply was accepted")
	}

	items, total, err := a.CommentsPage(ctx, post.ID, 20, 0, "new", Blacklist{})
	if err != nil {
		t.Fatalf("comments page: %v", err)
	}
	if total != 2 || len(items) != 2 {
		t.Fatalf("page total=%d items=%d", total, len(items))
	}
	if items[1].ParentID == nil || *items[1].ParentID != top.ID {
		t.Fatalf("reply missing from page: %+v", items)
	}

	liked, count, err := a.ToggleCommentLike(ctx, authorID, authorProfile, reply.ID, "127.0.0.1")
	if err != nil || !liked || count != 1 {
		t.Fatalf("like: liked=%v count=%d err=%v", liked, count, err)
	}

	tx, err := db.BeginScoped(ctx, authorID, authorProfile)
	if err != nil {
		t.Fatalf("scoped tx: %v", err)
	}
	items, _, err = a.CommentsPage(database.WithTx(ctx, tx), post.ID, 20, 0, "hot", Blacklist{})
	_ = tx.Rollback(ctx)
	if err != nil {
		t.Fatalf("comments page with like: %v", err)
	}
	var got *Comment
	for i := range items {
		if items[i].ID == reply.ID {
			got = &items[i]
		}
	}
	if got == nil || got.Likes != 1 || !got.Liked {
		t.Fatalf("reply like state = %+v", got)
	}

	liked, count, err = a.ToggleCommentLike(ctx, authorID, authorProfile, reply.ID, "127.0.0.1")
	if err != nil || liked || count != 0 {
		t.Fatalf("unlike: liked=%v count=%d err=%v", liked, count, err)
	}

	// Another profile cannot delete this comment, and content on a private
	// video cannot be liked or reported.
	if err := a.DeleteComment(ctx, replierID, replierProfile, top.ID, "127.0.0.1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-profile comment delete = %v", err)
	}
	if _, err := db.Admin.Exec(ctx, `UPDATE videos SET visibility = 'private' WHERE id = $1`, post.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := a.ToggleCommentLike(ctx, replierID, replierProfile, top.ID, "127.0.0.1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("like on private video comment = %v", err)
	}
	if err := a.CreateReport(ctx, replierID, replierProfile, "comment", top.ID, "spam", "127.0.0.1"); err == nil {
		t.Fatal("report on private video comment accepted")
	}
	if err := a.CreateReport(ctx, replierID, replierProfile, "video", post.ID, "spam", "127.0.0.1"); err == nil {
		t.Fatal("report on private video accepted")
	}
	if _, err := db.Admin.Exec(ctx, `UPDATE videos SET visibility = 'public' WHERE id = $1`, post.ID); err != nil {
		t.Fatal(err)
	}

	if err := a.DeleteComment(ctx, authorID, authorProfile, top.ID, "127.0.0.1"); err != nil {
		t.Fatalf("delete top: %v", err)
	}
	items, total, err = a.CommentsPage(ctx, post.ID, 20, 0, "new", Blacklist{})
	if err != nil {
		t.Fatalf("comments after delete: %v", err)
	}
	if total != 0 || len(items) != 0 {
		t.Fatalf("soft deleted thread still visible: total=%d items=%+v", total, items)
	}
}
