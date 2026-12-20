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

func TestTriggerRules(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the trigger test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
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
			t.Fatalf("insert account: %v", err)
		}
		return id, uid
	}
	viewerID, _ := insertAccount("trigview")
	uploaderID, uploaderUID := insertAccount("trigupload")
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM videos WHERE uploader_uid = $1`, uploaderUID)
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id IN ($1, $2)`, viewerID, uploaderID)
	}()
	viewerProfile := mustProfile(t, ctx, db, viewerID)
	uploaderProfile := mustProfile(t, ctx, db, uploaderID)
	a := New(db, config.Config{})
	video, err := a.PublishPost(ctx, uploaderID, uploaderUID, uploaderProfile, PostInput{
		ContentType: "text", Title: "规则测试视频", BodyMD: "正文",
	}, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := a.CreateTriggerRule(ctx, viewerID, viewerProfile, TriggerInput{
		Name: "bad", Condition: "action ==", Action: "log", Enabled: true,
	}, "127.0.0.1"); err == nil {
		t.Fatal("broken CEL accepted")
	}
	if _, err := a.CreateTriggerRule(ctx, viewerID, viewerProfile, TriggerInput{
		Name: "bad2", Condition: "action == 1", Action: "log", Enabled: true,
	}, "127.0.0.1"); err == nil {
		t.Fatal("type mismatch CEL accepted")
	}
	if _, err := a.CreateTriggerRule(ctx, viewerID, viewerProfile, TriggerInput{
		Name: "bad3", Condition: "likes > 0", Action: "explode", Enabled: true,
	}, "127.0.0.1"); err == nil {
		t.Fatal("unknown action accepted")
	}

	likeRule, err := a.CreateTriggerRule(ctx, viewerID, viewerProfile, TriggerInput{
		Name: "点赞记录", Condition: `action == "like" && likes >= 0`, Action: "log", Enabled: true,
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("create like rule: %v", err)
	}
	notifyRule, err := a.CreateTriggerRule(ctx, viewerID, viewerProfile, TriggerInput{
		Name: "评论提醒", Condition: `action == "comment" && comment.contains("重要")`, Action: "notify", Enabled: true,
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("create notify rule: %v", err)
	}
	rules, err := a.ListTriggerRules(ctx, viewerID, viewerProfile)
	if err != nil || len(rules) != 2 {
		t.Fatalf("rules = %+v err=%v", rules, err)
	}

	// Like fires the log rule once.
	if _, active, err := a.ToggleReaction(ctx, viewerID, viewerProfile, video.ID, "like", "127.0.0.1"); err != nil || !active {
		t.Fatalf("like: active=%v err=%v", active, err)
	}
	var fired int
	if err := db.Admin.QueryRow(ctx,
		`SELECT count(*) FROM audit_logs WHERE account_id = $1 AND action = 'trigger.fire'`,
		viewerID).Scan(&fired); err != nil {
		t.Fatal(err)
	}
	if fired != 1 {
		t.Fatalf("trigger.fire count = %d", fired)
	}
	var lastFired *time.Time
	if err := db.Admin.QueryRow(ctx,
		`SELECT last_fired FROM trigger_rules WHERE id = $1`, likeRule.ID).Scan(&lastFired); err != nil {
		t.Fatal(err)
	}
	if lastFired == nil {
		t.Fatal("last_fired was not updated")
	}

	// Toggle off and on again inside the one-minute cooldown: no second fire.
	if _, active, err := a.ToggleReaction(ctx, viewerID, viewerProfile, video.ID, "like", "127.0.0.1"); err != nil || active {
		t.Fatalf("unlike: active=%v err=%v", active, err)
	}
	if _, active, err := a.ToggleReaction(ctx, viewerID, viewerProfile, video.ID, "like", "127.0.0.1"); err != nil || !active {
		t.Fatalf("re-like: active=%v err=%v", active, err)
	}
	if err := db.Admin.QueryRow(ctx,
		`SELECT count(*) FROM audit_logs WHERE account_id = $1 AND action = 'trigger.fire'`,
		viewerID).Scan(&fired); err != nil {
		t.Fatal(err)
	}
	if fired != 1 {
		t.Fatalf("cooldown failed, trigger.fire count = %d", fired)
	}

	// A matching comment sends a trigger notification to the rule owner.
	if _, err := a.AddComment(ctx, viewerID, viewerProfile, video.ID, "这条很重要", "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	var notices int
	if err := db.Admin.QueryRow(ctx,
		`SELECT count(*) FROM notifications WHERE account_id = $1 AND kind = 'trigger'`,
		viewerID).Scan(&notices); err != nil {
		t.Fatal(err)
	}
	if notices != 1 {
		t.Fatalf("trigger notifications = %d", notices)
	}
	if _, err := a.AddComment(ctx, viewerID, viewerProfile, video.ID, "普通评论", "127.0.0.1"); err != nil {
		t.Fatal(err)
	}

	// Update, disable, and delete.
	disabled := notifyRule
	disabled.Enabled = false
	updated, err := a.UpdateTriggerRule(ctx, viewerID, viewerProfile, disabled.ID, TriggerInput{
		Name: disabled.Name, Condition: disabled.Condition, Action: disabled.Action, Enabled: false,
	}, "127.0.0.1")
	if err != nil || updated.Enabled {
		t.Fatalf("disable rule: %+v err=%v", updated, err)
	}
	if err := a.DeleteTriggerRule(ctx, viewerID, viewerProfile, likeRule.ID, "127.0.0.1"); err != nil {
		t.Fatalf("delete rule: %v", err)
	}
	if err := a.DeleteTriggerRule(ctx, viewerID, viewerProfile, likeRule.ID, "127.0.0.1"); err == nil {
		t.Fatal("deleted rule deleted twice")
	}

	// A profile cannot grow trigger rules without bound.
	if _, err := db.Admin.Exec(ctx,
		`INSERT INTO trigger_rules (profile_id, name, condition, action, action_config, enabled)
		 SELECT $1, 'bulk-' || g, 'true', 'log', '{}'::jsonb, false
		 FROM generate_series(1, 50) g`, viewerProfile); err != nil {
		t.Fatalf("insert bulk rules: %v", err)
	}
	if _, err := a.CreateTriggerRule(ctx, viewerID, viewerProfile, TriggerInput{
		Name: "over limit", Condition: "true", Action: "log", Enabled: true,
	}, "127.0.0.1"); err == nil {
		t.Fatal("trigger rule over profile limit accepted")
	}
}
