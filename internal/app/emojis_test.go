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

func TestEmojiPacks(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the emoji test")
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
	ownerID, _ := newAccount("emoji")
	viewerID, _ := newAccount("emojiview")
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM emojis WHERE uploader_profile_id IN (SELECT id FROM profiles WHERE account_id IN ($1, $2))`, ownerID, viewerID)
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id IN ($1, $2)`, ownerID, viewerID)
	}()
	ownerProfile := mustProfile(t, ctx, db, ownerID)
	viewerProfile := mustProfile(t, ctx, db, viewerID)

	a := New(db, config.Config{})
	pubName := "wave" + suffix
	privName := "secret" + suffix
	public, err := a.CreateEmoji(ctx, ownerID, ownerProfile, pubName, "https://example.com/wave.png", true, "127.0.0.1")
	if err != nil {
		t.Fatalf("create public emoji: %v", err)
	}
	private, err := a.CreateEmoji(ctx, ownerID, ownerProfile, privName, "https://example.com/secret.png", false, "127.0.0.1")
	if err != nil {
		t.Fatalf("create private emoji: %v", err)
	}

	tx, err := db.BeginScoped(ctx, ownerID, ownerProfile)
	if err != nil {
		t.Fatalf("owner tx: %v", err)
	}
	mine, err := a.ListEmojis(database.WithTx(ctx, tx))
	_ = tx.Rollback(ctx)
	if err != nil {
		t.Fatalf("owner list: %v", err)
	}
	seen := map[string]bool{}
	for _, e := range mine {
		if e.IsMine {
			seen[e.Name] = true
		}
	}
	if !seen[pubName] || !seen[privName] {
		t.Fatalf("owner missing emojis: %+v", mine)
	}

	tx, err = db.BeginScoped(ctx, viewerID, viewerProfile)
	if err != nil {
		t.Fatalf("viewer tx: %v", err)
	}
	visible, err := a.ListEmojis(database.WithTx(ctx, tx))
	_ = tx.Rollback(ctx)
	if err != nil {
		t.Fatalf("viewer list: %v", err)
	}
	visibleNames := map[string]bool{}
	for _, e := range visible {
		visibleNames[e.Name] = e.IsMine
	}
	if _, ok := visibleNames[pubName]; !ok {
		t.Fatalf("viewer cannot see public emoji: %+v", visible)
	}
	if _, ok := visibleNames[privName]; ok {
		t.Fatalf("viewer sees a private emoji: %+v", visible)
	}

	if _, err := a.CreateEmoji(ctx, ownerID, ownerProfile, pubName, "https://example.com/dup.png", true, "127.0.0.1"); err == nil {
		t.Fatal("duplicate emoji name accepted")
	}
	if _, err := a.CreateEmoji(ctx, viewerID, viewerProfile, pubName, public.URL, false, "127.0.0.1"); err != nil {
		t.Fatalf("viewer copy public emoji: %v", err)
	}
	tx, err = db.BeginScoped(ctx, viewerID, viewerProfile)
	if err != nil {
		t.Fatalf("viewer copy list tx: %v", err)
	}
	copied, err := a.ListEmojis(database.WithTx(ctx, tx))
	_ = tx.Rollback(ctx)
	if err != nil {
		t.Fatalf("viewer copy list: %v", err)
	}
	copies := 0
	for _, e := range copied {
		if e.Name == pubName {
			copies++
			if !e.IsMine {
				t.Fatalf("viewer copy not preferred: %+v", e)
			}
		}
	}
	if copies != 1 {
		t.Fatalf("viewer sees %d entries for copied emoji", copies)
	}

	if _, err := a.CreateEmoji(ctx, ownerID, ownerProfile, "bad name!", "https://example.com/x.png", true, "127.0.0.1"); err == nil {
		t.Fatal("invalid emoji name accepted")
	}
	if _, err := a.CreateEmoji(ctx, ownerID, ownerProfile, "badurl", "javascript:alert(1)", true, "127.0.0.1"); err == nil {
		t.Fatal("invalid emoji URL accepted")
	}

	if err := a.DeleteEmoji(ctx, ownerID, ownerProfile, private.ID, "127.0.0.1"); err != nil {
		t.Fatalf("delete private emoji: %v", err)
	}
	if err := a.DeleteEmoji(ctx, viewerID, viewerProfile, public.ID, "127.0.0.1"); err == nil {
		t.Fatal("another profile deleted a public emoji")
	}
}
