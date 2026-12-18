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

func reportTotal(t *testing.T, ctx context.Context, db *database.DB, status string) int {
	t.Helper()
	var total int
	if err := db.Admin.QueryRow(ctx,
		`SELECT count(*) FROM reports WHERE status = $1`, status).Scan(&total); err != nil {
		t.Fatalf("count %s reports: %v", status, err)
	}
	return total
}

func TestReportsFlow(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the report test")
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
		"report_"+suffix).Scan(&accountID, &uid); err != nil {
		t.Fatalf("insert account: %v", err)
	}
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM videos WHERE uploader_uid = $1`, uid)
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id = $1`, accountID)
	}()
	profileID := mustProfile(t, ctx, db, accountID)
	a := New(db, config.Config{})
	openBefore := reportTotal(t, ctx, db, "open")
	resolvedBefore := reportTotal(t, ctx, db, "resolved")
	post, err := a.PublishPost(ctx, accountID, uid, profileID, PostInput{
		ContentType: "text", Title: "举报测试", BodyMD: "正文",
	}, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}

	if err := a.CreateReport(ctx, accountID, profileID, "video", post.ID, "不合适", "127.0.0.1"); err != nil {
		t.Fatalf("create report: %v", err)
	}
	if err := a.CreateReport(ctx, accountID, profileID, "video", post.ID, "重复", "127.0.0.1"); err == nil {
		t.Fatal("duplicate open report accepted")
	}
	if err := a.CreateReport(ctx, accountID, profileID, "video", 99999999, "不存在", "127.0.0.1"); err == nil {
		t.Fatal("missing target accepted")
	}

	items, total, err := a.AdminReports(ctx, "open", 100, 0)
	if err != nil || total != openBefore+1 {
		t.Fatalf("open reports = %+v total=%d err=%v", items, total, err)
	}
	var created *Report
	for i := range items {
		if items[i].ReporterUID == uid && items[i].TargetType == "video" && items[i].TargetID == post.ID {
			created = &items[i]
			break
		}
	}
	if created == nil || created.Reason != "不合适" {
		t.Fatalf("created report missing from open reports: %+v", items)
	}
	if err := a.AdminResolveReport(ctx, accountID, profileID, created.ID, "resolved", "127.0.0.1"); err != nil {
		t.Fatalf("resolve: %v", err)
	}
	items, total, err = a.AdminReports(ctx, "open", 100, 0)
	if err != nil || total != openBefore {
		t.Fatalf("open after resolve = %+v total=%d err=%v", items, total, err)
	}
	items, total, err = a.AdminReports(ctx, "resolved", 100, 0)
	if err != nil || total != resolvedBefore+1 {
		t.Fatalf("resolved reports = %+v total=%d err=%v", items, total, err)
	}
	found := false
	for _, item := range items {
		if item.ID == created.ID {
			found = item.Status == "resolved"
			break
		}
	}
	if !found {
		t.Fatalf("resolved report %d missing: %+v", created.ID, items)
	}
}

func TestAdminReportTargetContext(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the report context test")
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
		"ctx_"+suffix).Scan(&accountID, &uid); err != nil {
		t.Fatalf("insert account: %v", err)
	}
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM videos WHERE uploader_uid = $1`, uid)
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id = $1`, accountID)
	}()
	profileID := mustProfile(t, ctx, db, accountID)
	a := New(db, config.Config{})
	openBefore := reportTotal(t, ctx, db, "open")
	post, err := a.PublishPost(ctx, accountID, uid, profileID, PostInput{
		ContentType: "text", Title: "被举报的文字稿", BodyMD: "正文",
	}, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	comment, err := a.AddComment(ctx, accountID, profileID, post.ID, "被举报的评论内容", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	danmaku, err := a.SendDanmaku(ctx, accountID, profileID, post.ID, 12.5, "被举报的弹幕内容", "#ffffff", "scroll", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}

	if err := a.CreateReport(ctx, accountID, profileID, "video", post.ID, "稿件原因", "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	if err := a.CreateReport(ctx, accountID, profileID, "comment", comment.ID, "评论原因", "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	if err := a.CreateReport(ctx, accountID, profileID, "danmaku", danmaku.ID, "弹幕原因", "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	if err := a.CreateReport(ctx, accountID, profileID, "user", uid, "用户原因", "127.0.0.1"); err != nil {
		t.Fatal(err)
	}

	items, total, err := a.AdminReports(ctx, "open", 100, 0)
	if err != nil || total != openBefore+4 {
		t.Fatalf("open reports = %+v total=%d err=%v", items, total, err)
	}
	byType := map[string]Report{}
	for _, item := range items {
		if item.ReporterUID == uid {
			byType[item.TargetType] = item
		}
	}
	if got := byType["video"].TargetLabel; got != "被举报的文字稿" {
		t.Fatalf("video label = %q", got)
	}
	if got := byType["comment"].TargetLabel; got != "被举报的评论内容" {
		t.Fatalf("comment label = %q", got)
	}
	if got := byType["comment"].TargetVideoID; got == nil || *got != post.ID {
		t.Fatalf("comment video id = %v", got)
	}
	if got := byType["danmaku"].TargetLabel; got != "被举报的弹幕内容" {
		t.Fatalf("danmaku label = %q", got)
	}
	if got := byType["danmaku"].TargetVideoID; got == nil || *got != post.ID {
		t.Fatalf("danmaku video id = %v", got)
	}
	if got := byType["user"].TargetLabel; got == "" || got != "ctx_"+suffix {
		t.Fatalf("user label = %q", got)
	}
}
