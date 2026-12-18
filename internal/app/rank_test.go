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

func TestRankBoardsOrderByLocalHeat(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the rank test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := database.Open(ctx, config.Database{URL: appDSN, AdminURL: adminDSN, MaxConns: 4})
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer db.Close()

	suffix := strconv.FormatInt(time.Now().UnixNano(), 36)
	var authorID, authorUID int64
	if err := db.Admin.QueryRow(ctx,
		`INSERT INTO accounts (username, password_hash) VALUES ($1, 'x') RETURNING id, uid`,
		"rank_"+suffix).Scan(&authorID, &authorUID); err != nil {
		t.Fatalf("insert author: %v", err)
	}
	var fanID, fanUID int64
	if err := db.Admin.QueryRow(ctx,
		`INSERT INTO accounts (username, password_hash) VALUES ($1, 'x') RETURNING id, uid`,
		"rankfan_"+suffix).Scan(&fanID, &fanUID); err != nil {
		t.Fatalf("insert fan: %v", err)
	}
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM videos WHERE uploader_uid = $1`, authorUID)
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id IN ($1, $2)`, authorID, fanID)
	}()
	authorProfile := mustProfile(t, ctx, db, authorID)
	fanProfile := mustProfile(t, ctx, db, fanID)

	a := New(db, config.Config{})
	quiet, err := a.PublishPost(ctx, authorID, authorUID, authorProfile, PostInput{
		ContentType: "text", Title: "热度低的那篇", BodyMD: "正文",
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("quiet post: %v", err)
	}
	busy, err := a.PublishPost(ctx, authorID, authorUID, authorProfile, PostInput{
		ContentType: "text", Title: "热度高的那篇", BodyMD: "正文",
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("busy post: %v", err)
	}

	if _, err := a.AddComment(ctx, fanID, fanProfile, busy.ID, "第一条", "127.0.0.1"); err != nil {
		t.Fatalf("comment one: %v", err)
	}
	if _, err := a.AddComment(ctx, fanID, fanProfile, busy.ID, "第二条", "127.0.0.1"); err != nil {
		t.Fatalf("comment two: %v", err)
	}

	local, total, halfLife, err := a.RankBoards(ctx, 100)
	if err != nil {
		t.Fatalf("rank boards: %v", err)
	}
	if len(local) == 0 || len(total) == 0 {
		t.Fatal("empty boards")
	}
	if halfLife <= 0 {
		t.Fatalf("half life = %v", halfLife)
	}

	pos := map[int64]int{}
	for i, item := range local {
		pos[item.ID] = i
	}
	if pos[busy.ID] >= pos[quiet.ID] {
		t.Fatalf("busy post ranked below quiet post: busy=%d quiet=%d", pos[busy.ID], pos[quiet.ID])
	}
	if local[pos[busy.ID]].LocalHeat <= local[pos[quiet.ID]].LocalHeat {
		t.Fatalf("heat did not increase with comments: %+v", local)
	}
}
