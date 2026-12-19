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

func TestLibrary(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the library test")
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
		"library_"+suffix).Scan(&accountID, &uid); err != nil {
		t.Fatalf("insert account: %v", err)
	}
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM videos WHERE uploader_uid = $1`, uid)
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id = $1`, accountID)
	}()
	profileID := mustProfile(t, ctx, db, accountID)

	a := New(db, config.Config{})
	fav, err := a.PublishPost(ctx, accountID, uid, profileID, PostInput{
		ContentType: "text", Title: "收藏的稿子", BodyMD: "正文",
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("fav post: %v", err)
	}
	liked, err := a.PublishPost(ctx, accountID, uid, profileID, PostInput{
		ContentType: "text", Title: "点赞的稿子", BodyMD: "正文",
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("liked post: %v", err)
	}
	if _, _, err := a.ToggleReaction(ctx, accountID, profileID, fav.ID, "favorite", "127.0.0.1"); err != nil {
		t.Fatalf("favorite: %v", err)
	}
	if _, _, err := a.ToggleReaction(ctx, accountID, profileID, liked.ID, "like", "127.0.0.1"); err != nil {
		t.Fatalf("like: %v", err)
	}

	tx, err := db.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		t.Fatalf("scope: %v", err)
	}
	favorites, total, err := a.Library(database.WithTx(ctx, tx), profileID, "favorite", 24, 0)
	_ = tx.Rollback(ctx)
	if err != nil || total != 1 || len(favorites) != 1 || favorites[0].ID != fav.ID {
		t.Fatalf("favorites=%+v total=%d err=%v", favorites, total, err)
	}

	tx, err = db.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		t.Fatalf("scope: %v", err)
	}
	likes, total, err := a.Library(database.WithTx(ctx, tx), profileID, "like", 24, 0)
	_ = tx.Rollback(ctx)
	if err != nil || total != 1 || len(likes) != 1 || likes[0].ID != liked.ID {
		t.Fatalf("likes=%+v total=%d err=%v", likes, total, err)
	}

	tx, err = db.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		t.Fatalf("search scope: %v", err)
	}
	searched, searchTotal, err := a.LibraryFilteredQuery(database.WithTx(ctx, tx), profileID, "favorite", nil, false, "收藏的", 24, 0)
	_ = tx.Rollback(ctx)
	if err != nil || searchTotal != 1 || len(searched) != 1 || searched[0].ID != fav.ID {
		t.Fatalf("library search = %+v total=%d err=%v", searched, searchTotal, err)
	}
	tx, err = db.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		t.Fatalf("miss scope: %v", err)
	}
	missed, missTotal, err := a.LibraryFilteredQuery(database.WithTx(ctx, tx), profileID, "favorite", nil, false, "不存在的词", 24, 0)
	_ = tx.Rollback(ctx)
	if err != nil || missTotal != 0 || len(missed) != 0 {
		t.Fatalf("library miss = %+v total=%d err=%v", missed, missTotal, err)
	}

	if _, _, err := a.ToggleReaction(ctx, accountID, profileID, fav.ID, "favorite", "127.0.0.1"); err != nil {
		t.Fatalf("unfavorite: %v", err)
	}
	tx, err = db.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		t.Fatalf("scope: %v", err)
	}
	favorites, total, err = a.Library(database.WithTx(ctx, tx), profileID, "favorite", 24, 0)
	_ = tx.Rollback(ctx)
	if err != nil || total != 0 || len(favorites) != 0 {
		t.Fatalf("after unfavorite: %+v total=%d err=%v", favorites, total, err)
	}
}
