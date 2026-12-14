package app

import (
	"context"
	"encoding/json"
	"os"
	"strconv"
	"strings"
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
	if space.HasCustomSpace {
		t.Fatal("space unexpectedly has custom CSS")
	}
	if err := a.SetSiteSetting(ctx, "default_profile_template", map[string]any{"custom_css": ".space { padding: 40px; }"}); err != nil {
		t.Fatalf("set default template: %v", err)
	}
	space, err = a.UserSpace(ctx, uid)
	if err != nil || !space.HasCustomSpace {
		t.Fatalf("default template not detected: %+v err=%v", space, err)
	}
	if err := a.SetSiteSetting(ctx, "default_profile_template", map[string]any{"version": 1}); err != nil {
		t.Fatalf("restore default template: %v", err)
	}

	bad := "javascript:alert(1)"
	if _, err := a.UpdateSpace(ctx, accountID, profileID, SpaceInput{
		SpaceSettings: map[string]any{"upper_bg": bad},
	}, "127.0.0.1"); err == nil {
		t.Fatal("unsafe background accepted")
	}

	css := ".space { padding: 40px; }\n.name { font-size: 28px; }"
	if _, err := a.UpdateSpace(ctx, accountID, profileID, SpaceInput{
		SpaceSettings: map[string]any{"custom_css": css},
	}, "127.0.0.1"); err != nil {
		t.Fatalf("save custom css: %v", err)
	}
	space, err = a.UserSpace(ctx, uid)
	if err != nil {
		t.Fatalf("user space after css: %v", err)
	}
	var settings map[string]any
	if err := json.Unmarshal(space.User.SpaceSettings, &settings); err != nil {
		t.Fatalf("decode settings: %v", err)
	}
	if settings["custom_css"] != css {
		t.Fatalf("custom css = %v", settings["custom_css"])
	}

	for _, raw := range []string{
		"</style><script>alert(1)</script>",
		"@import url(https://example.com/x.css);",
		"body { background: url(javascript:alert(1)); }",
		strings.Repeat("a", 8*1024+1),
	} {
		if _, err := a.UpdateSpace(ctx, accountID, profileID, SpaceInput{
			SpaceSettings: map[string]any{"custom_css": raw},
		}, "127.0.0.1"); err == nil {
			t.Fatalf("unsafe custom CSS accepted: %.40q", raw)
		}
	}

	if _, err := a.UpdateSpace(ctx, accountID, profileID, SpaceInput{
		SpaceSettings: map[string]any{"custom_css": ""},
	}, "127.0.0.1"); err != nil {
		t.Fatalf("clear custom css: %v", err)
	}
	space, err = a.UserSpace(ctx, uid)
	if err != nil {
		t.Fatalf("user space after clear: %v", err)
	}
	settings = nil
	if err := json.Unmarshal(space.User.SpaceSettings, &settings); err != nil {
		t.Fatalf("decode cleared settings: %v", err)
	}
	if _, ok := settings["custom_css"]; ok {
		t.Fatal("custom css was not cleared")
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
