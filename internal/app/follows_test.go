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

func TestFollowFlow(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the follow test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := database.Open(ctx, config.Database{URL: appDSN, AdminURL: adminDSN, MaxConns: 4})
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer db.Close()

	suffix := strconv.FormatInt(time.Now().UnixNano(), 36)
	mk := func(name string) (int64, int64) {
		var id, uid int64
		if err := db.Admin.QueryRow(ctx,
			`INSERT INTO accounts (username, password_hash) VALUES ($1, 'x') RETURNING id, uid`,
			name+"_"+suffix).Scan(&id, &uid); err != nil {
			t.Fatalf("insert account: %v", err)
		}
		return id, uid
	}
	accA, uidA := mk("fa")
	accB, uidB := mk("fb")
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id IN ($1,$2)`, accA, accB)
	}()
	profileA := mustProfile(t, ctx, db, accA)
	_ = mustProfile(t, ctx, db, accB)

	a := New(db, config.Config{})
	state, err := a.ToggleFollow(ctx, accA, uidA, uidB, profileA, "127.0.0.1")
	if err != nil {
		t.Fatalf("follow: %v", err)
	}
	if !state.Following || state.Followers != 1 {
		t.Fatalf("state = %+v", state)
	}

	tx, err := db.BeginScoped(ctx, accA, profileA)
	if err != nil {
		t.Fatal(err)
	}
	space, err := a.UserSpace(database.WithTx(ctx, tx), uidB)
	_ = tx.Rollback(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !space.IsFollowing || space.Followers != 1 {
		t.Fatalf("space follow state = %+v", space)
	}

	tx, err = db.BeginScoped(ctx, accA, profileA)
	if err != nil {
		t.Fatal(err)
	}
	list, total, err := a.FollowList(database.WithTx(ctx, tx), uidA, "following", 30, 0)
	_ = tx.Rollback(ctx)
	if err != nil || total != 1 || len(list) != 1 || list[0].UID != uidB || !list[0].IsFollowing {
		t.Fatalf("following list=%+v total=%d err=%v", list, total, err)
	}

	tx, err = db.BeginScoped(ctx, accA, profileA)
	if err != nil {
		t.Fatal(err)
	}
	followers, total, err := a.FollowList(database.WithTx(ctx, tx), uidB, "followers", 30, 0)
	_ = tx.Rollback(ctx)
	if err != nil || total != 1 || len(followers) != 1 || followers[0].UID != uidA {
		t.Fatalf("followers list=%+v total=%d err=%v", followers, total, err)
	}

	if _, err := db.Admin.Exec(ctx, `UPDATE accounts SET disabled_at = now() WHERE id = $1`, accA); err != nil {
		t.Fatalf("disable follower: %v", err)
	}
	tx, err = db.BeginScoped(ctx, accA, profileA)
	if err != nil {
		t.Fatal(err)
	}
	followers, total, err = a.FollowList(database.WithTx(ctx, tx), uidB, "followers", 30, 0)
	_ = tx.Rollback(ctx)
	if err != nil || total != 0 || len(followers) != 0 {
		t.Fatalf("followers with disabled account=%+v total=%d err=%v", followers, total, err)
	}
	tx, err = db.BeginScoped(ctx, accA, profileA)
	if err != nil {
		t.Fatal(err)
	}
	space, err = a.UserSpace(database.WithTx(ctx, tx), uidB)
	_ = tx.Rollback(ctx)
	if err != nil || space.Followers != 0 {
		t.Fatalf("space followers with disabled follower=%+v err=%v", space, err)
	}
	if _, err := db.Admin.Exec(ctx, `UPDATE accounts SET disabled_at = NULL WHERE id = $1`, accA); err != nil {
		t.Fatalf("enable follower: %v", err)
	}

	if _, err := db.Admin.Exec(ctx, `UPDATE accounts SET disabled_at = now() WHERE id = $1`, accB); err != nil {
		t.Fatalf("disable target: %v", err)
	}
	tx, err = db.BeginScoped(ctx, accA, profileA)
	if err != nil {
		t.Fatal(err)
	}
	list, total, err = a.FollowList(database.WithTx(ctx, tx), uidA, "following", 30, 0)
	_ = tx.Rollback(ctx)
	if err != nil || total != 0 || len(list) != 0 {
		t.Fatalf("following with disabled target=%+v total=%d err=%v", list, total, err)
	}
	if _, err := db.Admin.Exec(ctx, `UPDATE accounts SET disabled_at = NULL WHERE id = $1`, accB); err != nil {
		t.Fatalf("enable target: %v", err)
	}

	state, err = a.ToggleFollow(ctx, accA, uidA, uidB, profileA, "127.0.0.1")
	if err != nil {
		t.Fatalf("unfollow: %v", err)
	}
	if state.Following || state.Followers != 0 {
		t.Fatalf("state after unfollow = %+v", state)
	}

	if _, err := a.ToggleFollow(ctx, accA, uidA, uidA, profileA, "127.0.0.1"); err == nil {
		t.Fatal("self follow accepted")
	}
}
