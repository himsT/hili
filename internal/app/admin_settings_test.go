package app

import (
	"context"
	"errors"
	"os"
	"strconv"
	"testing"
	"time"

	"hili/internal/config"
	"hili/internal/database"
	"hili/internal/source"
)

func TestValidateSiteSettingValue(t *testing.T) {
	valid := []struct {
		key   string
		value any
	}{
		{"site_name", " 站点 "},
		{"parsing_enabled", false},
		{"audit_log_retention_days", nil},
		{"audit_log_retention_days", float64(0)},
		{"audit_log_retention_days", float64(30)},
		{"ytdlp_concurrency", float64(5)},
		{"ip_rate_limit", float64(3)},
		{"heat_half_life_days", 7.5},
		{"server_port", float64(8080)},
		{"heat_weights", map[string]any{"like": float64(3), "view": 0.1}},
		{"default_profile_template", map[string]any{"version": float64(1), "custom_css": ".space { padding: 20px; }"}},
	}
	for _, tc := range valid {
		if err := validateSiteSettingValue(tc.key, tc.value); err != nil {
			t.Errorf("%s %v rejected: %v", tc.key, tc.value, err)
		}
	}

	invalid := []struct {
		key   string
		value any
	}{
		{"site_name", "   "},
		{"audit_log_retention_days", float64(-1)},
		{"audit_log_retention_days", 1.5},
		{"ytdlp_concurrency", float64(0)},
		{"ytdlp_concurrency", 2.5},
		{"ytdlp_concurrency", float64(101)},
		{"ip_rate_limit", float64(0)},
		{"ip_rate_limit", float64(10001)},
		{"heat_half_life_days", float64(0)},
		{"heat_half_life_days", float64(-3)},
		{"server_port", float64(0)},
		{"server_port", float64(70000)},
		{"server_port", 8080.5},
		{"heat_weights", map[string]any{"like": float64(-1)}},
		{"heat_weights", map[string]any{"unknown": float64(1)}},
		{"default_profile_template", map[string]any{"custom_css": 12}},
		{"default_profile_template", map[string]any{"custom_css": "@import url(x)"}},
		{"unknown_key", true},
		{"registration_open", "yes"},
		{"parsing_enabled", "no"},
	}
	for _, tc := range invalid {
		if err := validateSiteSettingValue(tc.key, tc.value); err == nil {
			t.Errorf("%s %v accepted", tc.key, tc.value)
		}
	}
}

type concurrencyFixture struct {
	limit int
}

func (c *concurrencyFixture) Resolve(context.Context, string) (*source.Result, error) {
	return nil, errors.New("unused")
}

func (c *concurrencyFixture) SetConcurrency(limit int) { c.limit = limit }

func TestSetParseConcurrency(t *testing.T) {
	resolver := &concurrencyFixture{}
	a := &App{Source: resolver}
	a.SetParseConcurrency(9)
	if resolver.limit != 9 {
		t.Fatalf("limit = %d", resolver.limit)
	}
}

func TestUpdateSiteSettingsAppliesParseConcurrency(t *testing.T) {
	appDSN := os.Getenv("HILI_TEST_DATABASE_URL")
	adminDSN := os.Getenv("HILI_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("set HILI_TEST_DATABASE_URL and HILI_TEST_ADMIN_URL to run the settings test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := database.Open(ctx, config.Database{URL: appDSN, AdminURL: adminDSN, MaxConns: 4})
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer db.Close()

	suffix := strconv.FormatInt(time.Now().UnixNano(), 36)
	var accountID int64
	if err := db.Admin.QueryRow(ctx,
		`INSERT INTO accounts (username, password_hash) VALUES ($1, 'x') RETURNING id`,
		"settings_"+suffix).Scan(&accountID); err != nil {
		t.Fatalf("insert account: %v", err)
	}
	defer func() {
		_, _ = db.Admin.Exec(context.Background(), `DELETE FROM accounts WHERE id = $1`, accountID)
	}()
	profileID := mustProfile(t, ctx, db, accountID)
	a := New(db, config.Config{})
	resolver := &concurrencyFixture{}
	a.Source = resolver

	var original float64
	if err := a.SiteSetting(ctx, "ytdlp_concurrency", &original); err != nil {
		original = 5
	}
	defer func() {
		_ = a.SetSiteSetting(context.Background(), "ytdlp_concurrency", original)
	}()

	if err := a.UpdateSiteSettings(ctx, accountID, profileID,
		map[string]any{"ytdlp_concurrency": float64(7)}, "127.0.0.1"); err != nil {
		t.Fatalf("update settings: %v", err)
	}
	if resolver.limit != 7 {
		t.Fatalf("parse concurrency = %d, want 7", resolver.limit)
	}
	if err := a.UpdateSiteSettings(ctx, accountID, profileID,
		map[string]any{"ytdlp_concurrency": float64(0)}, "127.0.0.1"); err == nil {
		t.Fatal("invalid concurrency accepted")
	}
	if resolver.limit != 7 {
		t.Fatalf("invalid update changed concurrency to %d", resolver.limit)
	}
}
