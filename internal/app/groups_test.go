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

func TestFavoriteAndFollowGroups(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the groups test")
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
		"groups_"+suffix).Scan(&accountID, &uid); err != nil {
		t.Fatalf("insert account: %v", err)
	}
	var targetID, targetUID int64
	if err := db.Admin.QueryRow(ctx,
		`INSERT INTO accounts (username, password_hash) VALUES ($1, 'x') RETURNING id, uid`,
		"grouptarget_"+suffix).Scan(&targetID, &targetUID); err != nil {
		t.Fatalf("insert target: %v", err)
	}
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM videos WHERE uploader_uid = $1`, uid)
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id IN ($1, $2)`, accountID, targetID)
	}()
	profileID := mustProfile(t, ctx, db, accountID)

	a := New(db, config.Config{})
	var posts []*Video
	for i, title := range []string{"一", "二", "三"} {
		post, err := a.PublishPost(ctx, accountID, uid, profileID, PostInput{
			ContentType: "text", Title: "分组测试" + title, BodyMD: "正文",
		}, "127.0.0.1")
		if err != nil {
			t.Fatalf("post %d: %v", i, err)
		}
		if _, _, err := a.ToggleReaction(ctx, accountID, profileID, post.ID, "favorite", "127.0.0.1"); err != nil {
			t.Fatalf("favorite %d: %v", i, err)
		}
		posts = append(posts, post)
	}

	group, err := a.CreateGroup(ctx, accountID, profileID, "favorite", "稍后看", "127.0.0.1")
	if err != nil {
		t.Fatalf("create group: %v", err)
	}
	if _, err := a.CreateGroup(ctx, accountID, profileID, "favorite", "稍后看", "127.0.0.1"); err == nil {
		t.Fatal("duplicate group name accepted")
	}

	if err := a.AssignFavoriteGroup(ctx, accountID, profileID, posts[0].ID, &group.ID, "127.0.0.1"); err != nil {
		t.Fatalf("assign favorite: %v", err)
	}
	tx, err := db.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		t.Fatalf("group scope: %v", err)
	}
	groups, err := a.Groups(database.WithTx(ctx, tx), profileID, "favorite")
	_ = tx.Rollback(ctx)
	if err != nil || len(groups) != 1 || groups[0].Count != 1 {
		t.Fatalf("groups = %+v err=%v", groups, err)
	}
	// A hidden/deleted favorite must disappear from both the library and the
	// group count, just like it already does from the filtered list.
	if _, err := db.Admin.Exec(ctx, `UPDATE videos SET deleted_at = now() WHERE id = $1`, posts[0].ID); err != nil {
		t.Fatalf("soft delete favorite: %v", err)
	}
	tx, err = db.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		t.Fatalf("hidden group scope: %v", err)
	}
	groups, err = a.Groups(database.WithTx(ctx, tx), profileID, "favorite")
	_ = tx.Rollback(ctx)
	if err != nil || len(groups) != 1 || groups[0].Count != 0 {
		t.Fatalf("hidden favorite groups = %+v err=%v", groups, err)
	}
	tx, err = db.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		t.Fatalf("hidden library scope: %v", err)
	}
	hiddenItems, hiddenTotal, err := a.LibraryFiltered(database.WithTx(ctx, tx), profileID, "favorite", &group.ID, false, 20, 0)
	_ = tx.Rollback(ctx)
	if err != nil || hiddenTotal != 0 || len(hiddenItems) != 0 {
		t.Fatalf("hidden group items = %+v total=%d err=%v", hiddenItems, hiddenTotal, err)
	}
	if _, err := db.Admin.Exec(ctx, `UPDATE videos SET deleted_at = NULL WHERE id = $1`, posts[0].ID); err != nil {
		t.Fatalf("restore favorite: %v", err)
	}

	tx, err = db.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		t.Fatalf("scope: %v", err)
	}
	inGroup, total, err := a.LibraryFiltered(database.WithTx(ctx, tx), profileID, "favorite", &group.ID, false, 20, 0)
	_ = tx.Rollback(ctx)
	if err != nil || total != 1 || len(inGroup) != 1 || inGroup[0].GroupID == nil || *inGroup[0].GroupID != group.ID {
		t.Fatalf("group items = %+v total=%d err=%v", inGroup, total, err)
	}

	tx, err = db.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		t.Fatalf("scope: %v", err)
	}
	ungrouped, total, err := a.LibraryFiltered(database.WithTx(ctx, tx), profileID, "favorite", nil, true, 20, 0)
	_ = tx.Rollback(ctx)
	if err != nil || total != 2 || len(ungrouped) != 2 {
		t.Fatalf("ungrouped = %+v total=%d err=%v", ungrouped, total, err)
	}

	if err := a.RenameGroup(ctx, accountID, profileID, group.ID, "晚上看", "127.0.0.1"); err != nil {
		t.Fatalf("rename: %v", err)
	}
	if err := a.DeleteGroup(ctx, accountID, profileID, group.ID, "127.0.0.1"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	tx, err = db.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		t.Fatalf("scope: %v", err)
	}
	ungrouped, total, err = a.LibraryFiltered(database.WithTx(ctx, tx), profileID, "favorite", nil, true, 20, 0)
	_ = tx.Rollback(ctx)
	if err != nil || total != 3 || len(ungrouped) != 3 {
		t.Fatalf("after delete ungrouped = %+v total=%d err=%v", ungrouped, total, err)
	}

	followGroup, err := a.CreateGroup(ctx, accountID, profileID, "follow", "常看", "127.0.0.1")
	if err != nil {
		t.Fatalf("follow group: %v", err)
	}
	if _, err := a.ToggleFollow(ctx, accountID, uid, targetUID, profileID, "127.0.0.1"); err != nil {
		t.Fatalf("follow: %v", err)
	}
	if err := a.AssignFollowGroup(ctx, accountID, profileID, targetUID, &followGroup.ID, "127.0.0.1"); err != nil {
		t.Fatalf("assign follow: %v", err)
	}
	tx, err = db.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		t.Fatalf("follow group scope: %v", err)
	}
	groups, err = a.Groups(database.WithTx(ctx, tx), profileID, "follow")
	_ = tx.Rollback(ctx)
	if err != nil || len(groups) != 1 || groups[0].Count != 1 {
		t.Fatalf("follow groups = %+v err=%v", groups, err)
	}
	// Disabled accounts are already hidden from the follow list and stats;
	// their saved group assignment must not keep contributing to the chip count.
	if _, err := db.Admin.Exec(ctx, `UPDATE accounts SET disabled_at = now() WHERE id = $1`, targetID); err != nil {
		t.Fatalf("disable follow target: %v", err)
	}
	tx, err = db.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		t.Fatalf("disabled follow group scope: %v", err)
	}
	groups, err = a.Groups(database.WithTx(ctx, tx), profileID, "follow")
	_ = tx.Rollback(ctx)
	if err != nil || len(groups) != 1 || groups[0].Count != 0 {
		t.Fatalf("disabled follow groups = %+v err=%v", groups, err)
	}
	if _, err := db.Admin.Exec(ctx, `UPDATE accounts SET disabled_at = NULL WHERE id = $1`, targetID); err != nil {
		t.Fatalf("restore follow target: %v", err)
	}
	tx, err = db.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		t.Fatalf("restored follow group scope: %v", err)
	}
	groups, err = a.Groups(database.WithTx(ctx, tx), profileID, "follow")
	_ = tx.Rollback(ctx)
	if err != nil || len(groups) != 1 || groups[0].Count != 1 {
		t.Fatalf("restored follow groups = %+v err=%v", groups, err)
	}
}
