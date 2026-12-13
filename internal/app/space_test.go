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
)

func TestSpaceFlow(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the space test")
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
		"space_"+suffix).Scan(&accountID, &uid); err != nil {
		t.Fatalf("insert account: %v", err)
	}
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id = $1`, accountID)
	}()

	var profileID = mustProfile(t, ctx, db, accountID)
	a := New(db, config.Config{})

	avatar := "https://example.com/avatar.png"
	bio := "这是空间简介"
	upper := "#f6f6f7"
	overall := "https://example.com/bg.jpg"
	acc, err := a.UpdateSpace(ctx, accountID, profileID, SpaceInput{
		AvatarURL: &avatar,
		Bio:       &bio,
		SpaceSettings: map[string]any{
			"upper_bg":   upper,
			"overall_bg": overall,
		},
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("update space: %v", err)
	}
	if acc.AvatarURL == nil || *acc.AvatarURL != avatar || acc.Bio == nil || *acc.Bio != bio {
		t.Fatalf("account fields = %+v", acc)
	}

	space, err := a.UserSpace(ctx, uid)
	if err != nil {
		t.Fatalf("user space: %v", err)
	}
	if space.User.Username == "" || space.User.AvatarURL == nil || space.User.Bio == nil {
		t.Fatalf("space user = %+v", space.User)
	}
	if space.VideoCount != 0 {
		t.Fatalf("video count = %d", space.VideoCount)
	}

	bad := "javascript:alert(1)"
	if _, err := a.UpdateSpace(ctx, accountID, profileID, SpaceInput{
		SpaceSettings: map[string]any{"upper_bg": bad},
	}, "127.0.0.1"); err == nil {
		t.Fatal("unsafe background accepted")
	}
}

func mustProfile(t *testing.T, ctx context.Context, db *database.DB, accountID int64) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := db.Admin.QueryRow(ctx,
		`INSERT INTO profiles (account_id, name, is_default) VALUES ($1, 'p', true) RETURNING id`,
		accountID).Scan(&id); err != nil {
		t.Fatalf("insert profile: %v", err)
	}
	return id
}
