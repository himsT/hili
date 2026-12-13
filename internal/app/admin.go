package app

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type SiteSetting struct {
	Key       string          `json:"key"`
	Value     json.RawMessage `json:"value"`
	UpdatedAt time.Time       `json:"updated_at"`
}

// Editable keys. New settings must be added here as well as to the migration
// seed, so the admin UI can never write an unknown key.
var editableSettings = map[string]string{
	"site_name":                  "string",
	"registration_open":          "bool",
	"email_verification_enabled": "bool",
	"audit_log_retention_days":   "number_or_null",
	"personalized_feed_enabled":  "bool",
	"ytdlp_concurrency":          "number",
	"ip_rate_limit":              "number",
	"heat_weights":               "object",
	"heat_half_life_days":        "number",
	"default_profile_template":   "object",
	"server_port":                "number",
}

func (a *App) ListSiteSettings(ctx context.Context) ([]SiteSetting, error) {
	rows, err := a.DB.Admin.Query(ctx,
		`SELECT key, value, updated_at FROM site_settings ORDER BY key`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]SiteSetting, 0, len(editableSettings))
	for rows.Next() {
		var s SiteSetting
		if err := rows.Scan(&s.Key, &s.Value, &s.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (a *App) UpdateSiteSettings(ctx context.Context, accountID int64, profileID uuid.UUID, updates map[string]any, ip string) error {
	if len(updates) == 0 {
		return Invalid("no settings supplied")
	}
	for key, value := range updates {
		kind, ok := editableSettings[key]
		if !ok {
			return Invalid("unknown setting: " + key)
		}
		if !valueMatches(kind, value) {
			return Invalid("wrong value type for " + key)
		}
		if key == "site_name" {
			name, _ := value.(string)
			if len([]rune(name)) < 1 || len([]rune(name)) > 40 {
				return Invalid("site name must be 1 to 40 characters")
			}
		}
	}

	tx, err := a.DB.Admin.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	for key, value := range updates {
		encoded, err := json.Marshal(value)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO site_settings (key, value, updated_at) VALUES ($1, $2, now())
			 ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now()`,
			key, string(encoded)); err != nil {
			return err
		}
	}
	detail, err := json.Marshal(map[string]any{"keys": keysOf(updates)})
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO audit_logs (profile_id, account_id, action, target_type, detail, ip_address)
		 VALUES ($1, $2, 'admin.settings_change', 'site', $3, NULLIF($4, '')::inet)`,
		profileID, accountID, string(detail), ip); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	a.settings.invalidate()
	return nil
}

func valueMatches(kind string, v any) bool {
	switch kind {
	case "string":
		_, ok := v.(string)
		return ok
	case "bool":
		_, ok := v.(bool)
		return ok
	case "number":
		_, ok := v.(float64)
		return ok
	case "number_or_null":
		if v == nil {
			return true
		}
		_, ok := v.(float64)
		return ok
	case "object":
		_, ok := v.(map[string]any)
		return ok
	}
	return false
}

type AdminStats struct {
	Accounts       int   `json:"accounts"`
	Profiles       int   `json:"profiles"`
	Videos         int   `json:"videos"`
	Comments       int   `json:"comments"`
	BlockedStreams int   `json:"blocked_streams"`
	BlockedEvents  int64 `json:"blocked_events"`
}

func (a *App) AdminStats(ctx context.Context) (*AdminStats, error) {
	var s AdminStats
	err := a.DB.Admin.QueryRow(ctx, `
		SELECT
		  (SELECT count(*) FROM accounts),
		  (SELECT count(*) FROM profiles WHERE deleted_at IS NULL),
		  (SELECT count(*) FROM videos WHERE deleted_at IS NULL),
		  (SELECT count(*) FROM profile_comments WHERE deleted_at IS NULL),
		  (SELECT count(*) FROM video_streams WHERE is_available = false),
		  (SELECT coalesce(sum(blocked_count), 0) FROM video_streams)
	`).Scan(&s.Accounts, &s.Profiles, &s.Videos, &s.Comments, &s.BlockedStreams, &s.BlockedEvents)
	if err != nil {
		return nil, err
	}
	return &s, nil
}
