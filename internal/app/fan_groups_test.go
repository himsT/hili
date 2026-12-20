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

func TestFanGroups(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the fan groups test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := database.Open(ctx, config.Database{URL: appDSN, AdminURL: adminDSN, MaxConns: 4})
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer db.Close()

	suffix := strconv.FormatInt(time.Now().UnixNano(), 36)
	insertAccount := func(prefix string) (int64, int64) {
		t.Helper()
		var id, uid int64
		if err := db.Admin.QueryRow(ctx,
			`INSERT INTO accounts (username, password_hash) VALUES ($1, 'x') RETURNING id, uid`,
			prefix+"_"+suffix).Scan(&id, &uid); err != nil {
			t.Fatalf("insert %s: %v", prefix, err)
		}
		return id, uid
	}
	ownerID, ownerUID := insertAccount("fangroup")
	fanID, fanUID := insertAccount("fangroupfan")
	otherID, otherUID := insertAccount("fagroupother")
	defer func() {
		_, _ = db.Admin.Exec(context.Background(),
			`DELETE FROM accounts WHERE id IN ($1, $2, $3)`, ownerID, fanID, otherID)
	}()

	ownerProfile := mustProfile(t, ctx, db, ownerID)
	fanProfile := mustProfile(t, ctx, db, fanID)
	a := New(db, config.Config{})

	if _, err := a.ToggleFollow(ctx, fanID, fanUID, ownerUID, fanProfile, "127.0.0.1"); err != nil {
		t.Fatalf("fan follow: %v", err)
	}

	group, err := a.CreateGroup(ctx, ownerID, ownerProfile, "fan", "活跃粉丝", "127.0.0.1")
	if err != nil {
		t.Fatalf("create fan group: %v", err)
	}
	if err := a.AssignFanGroup(ctx, ownerID, ownerProfile, fanUID, &group.ID, "127.0.0.1"); err != nil {
		t.Fatalf("assign fan group: %v", err)
	}
	if err := a.AssignFanGroup(ctx, ownerID, ownerProfile, otherUID, &group.ID, "127.0.0.1"); err == nil {
		t.Fatal("non-follower accepted into fan group")
	}

	favorite, err := a.CreateGroup(ctx, ownerID, ownerProfile, "favorite", "收藏", "127.0.0.1")
	if err != nil {
		t.Fatalf("create favorite group: %v", err)
	}
	if err := a.AssignFanGroup(ctx, ownerID, ownerProfile, fanUID, &favorite.ID, "127.0.0.1"); err == nil {
		t.Fatal("favorite group accepted as fan group")
	}

	check := func(expected int64, assignments int) {
		t.Helper()
		tx, err := db.BeginScoped(ctx, ownerID, ownerProfile)
		if err != nil {
			t.Fatalf("fan scope: %v", err)
		}
		groups, err := a.Groups(database.WithTx(ctx, tx), ownerProfile, "fan")
		if err != nil {
			_ = tx.Rollback(ctx)
			t.Fatalf("fan groups: %v", err)
		}
		if len(groups) != 1 || groups[0].Count != expected {
			_ = tx.Rollback(ctx)
			t.Fatalf("fan groups = %+v, want count %d", groups, expected)
		}
		items, err := a.FanGroupAssignments(database.WithTx(ctx, tx), ownerProfile)
		_ = tx.Rollback(ctx)
		if err != nil || len(items) != assignments {
			t.Fatalf("fan assignments = %+v len=%d err=%v", items, len(items), err)
		}
	}
	check(1, 1)

	tx, err := db.BeginScoped(ctx, ownerID, ownerProfile)
	if err != nil {
		t.Fatalf("assign scope: %v", err)
	}
	items, err := a.FanGroupAssignments(database.WithTx(ctx, tx), ownerProfile)
	_ = tx.Rollback(ctx)
	if err != nil || len(items) != 1 || items[0].UID != fanUID || items[0].GroupID != group.ID {
		t.Fatalf("assignments = %+v err=%v", items, err)
	}

	// A different profile of the same owner cannot be inspected from another
	// profile, and only its own fan group assignments are returned.
	second, err := a.CreateProfile(ctx, ownerID, "第二画像", "127.0.0.1")
	if err != nil {
		t.Fatalf("create second profile: %v", err)
	}
	secondGroup, err := a.CreateGroup(ctx, ownerID, second.ID, "fan", "第二组", "127.0.0.1")
	if err != nil {
		t.Fatalf("second fan group: %v", err)
	}
	if err := a.AssignFanGroup(ctx, ownerID, second.ID, fanUID, &secondGroup.ID, "127.0.0.1"); err != nil {
		t.Fatalf("assign second fan group: %v", err)
	}
	tx, err = db.BeginScoped(ctx, ownerID, ownerProfile)
	if err != nil {
		t.Fatalf("isolation scope: %v", err)
	}
	var crossProfile bool
	if err := tx.QueryRow(ctx, `SELECT profile_has_follower($1, $2)`, second.ID, fanUID).Scan(&crossProfile); err != nil {
		_ = tx.Rollback(ctx)
		t.Fatalf("cross profile check: %v", err)
	}
	_ = tx.Rollback(ctx)
	if crossProfile {
		t.Fatal("profile_has_follower allowed a non-current profile")
	}
	check(1, 1)

	if _, err := db.Admin.Exec(ctx, `UPDATE accounts SET disabled_at = now() WHERE id = $1`, fanID); err != nil {
		t.Fatalf("disable fan: %v", err)
	}
	check(0, 0)
	if _, err := db.Admin.Exec(ctx, `UPDATE accounts SET disabled_at = NULL WHERE id = $1`, fanID); err != nil {
		t.Fatalf("enable fan: %v", err)
	}
	check(1, 1)

	if _, err := a.ToggleFollow(ctx, fanID, fanUID, ownerUID, fanProfile, "127.0.0.1"); err != nil {
		t.Fatalf("fan unfollow: %v", err)
	}
	check(0, 0)
	if _, err := a.ToggleFollow(ctx, fanID, fanUID, ownerUID, fanProfile, "127.0.0.1"); err != nil {
		t.Fatalf("fan re-follow: %v", err)
	}
	check(1, 1)

	if err := a.DeleteGroup(ctx, ownerID, ownerProfile, group.ID, "127.0.0.1"); err != nil {
		t.Fatalf("delete fan group: %v", err)
	}
	tx, err = db.BeginScoped(ctx, ownerID, ownerProfile)
	if err != nil {
		t.Fatalf("deleted scope: %v", err)
	}
	groups, err := a.Groups(database.WithTx(ctx, tx), ownerProfile, "fan")
	_ = tx.Rollback(ctx)
	if err != nil || len(groups) != 0 {
		t.Fatalf("after delete fan groups = %+v err=%v", groups, err)
	}
}
