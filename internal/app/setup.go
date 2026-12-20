package app

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/google/uuid"

	"hili/internal/auth"
)

type SetupStatus struct {
	Required bool   `json:"required"`
	SiteName string `json:"site_name"`
}

type SetupInput struct {
	SiteName      string
	AdminUsername string
	AdminPassword string
	AdminEmail    string
}

func (a *App) SetupRequired(ctx context.Context) (bool, error) {
	// completed sites are cached in settings, avoiding an accounts count on
	// every page boot. The count is only needed before the first setup.
	var done bool
	if err := a.SiteSetting(ctx, "setup_completed", &done); err == nil && done {
		return false, nil
	}
	var count int
	if err := a.DB.Admin.QueryRow(ctx, `SELECT count(*) FROM accounts`).Scan(&count); err != nil {
		return false, err
	}
	if count > 0 {
		return false, nil
	}
	return !done, nil
}

// CompleteSetup creates the first account as the administrator and writes the
// site name. It is the only write path that does not require a logged-in user,
// so it locks the accounts table and refuses to run twice.
func (a *App) CompleteSetup(ctx context.Context, in SetupInput, ip, userAgent string) (*Session, error) {
	required, err := a.SetupRequired(ctx)
	if err != nil {
		return nil, err
	}
	if !required {
		return nil, ErrSetupDone
	}
	in.SiteName = strings.TrimSpace(in.SiteName)
	in.AdminUsername = strings.TrimSpace(in.AdminUsername)
	in.AdminEmail = strings.TrimSpace(in.AdminEmail)
	if n := len([]rune(in.SiteName)); n < 1 || n > 40 {
		return nil, Invalid("站点名称需为 1 到 40 个字符")
	}
	if err := auth.ValidUsername(in.AdminUsername); err != nil {
		return nil, Invalid(err.Error())
	}
	if err := auth.ValidPassword(in.AdminPassword); err != nil {
		return nil, Invalid(err.Error())
	}
	if in.AdminEmail != "" {
		if err := auth.ValidEmail(in.AdminEmail); err != nil {
			return nil, Invalid(err.Error())
		}
	}

	hash, err := auth.HashPassword(in.AdminPassword)
	if err != nil {
		return nil, err
	}

	tx, err := a.DB.Admin.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(0x68696c69)`); err != nil {
		return nil, err
	}
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM accounts`).Scan(&count); err != nil {
		return nil, err
	}
	if count > 0 {
		return nil, ErrSetupDone
	}

	var accountID, uid int64
	var emailPtr *string
	if in.AdminEmail != "" {
		emailPtr = &in.AdminEmail
	}
	if err := tx.QueryRow(ctx,
		`INSERT INTO accounts (username, password_hash, email, is_admin)
		 VALUES ($1, $2, $3, true) RETURNING id, uid`,
		in.AdminUsername, hash, emailPtr).Scan(&accountID, &uid); err != nil {
		return nil, err
	}

	var profileID uuid.UUID
	if err := tx.QueryRow(ctx,
		`INSERT INTO profiles (account_id, name, is_default) VALUES ($1, $2, true) RETURNING id`,
		accountID, "默认").Scan(&profileID); err != nil {
		return nil, err
	}

	if _, err := tx.Exec(ctx,
		`INSERT INTO site_settings (key, value, updated_at) VALUES
		   ('site_name', to_jsonb($1::text), now()),
		   ('setup_completed', 'true'::jsonb, now())
		 ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now()`,
		in.SiteName); err != nil {
		return nil, err
	}

	detail, _ := json.Marshal(map[string]any{"site_name": in.SiteName})
	if _, err := tx.Exec(ctx,
		`INSERT INTO audit_logs (profile_id, account_id, action, target_type, target_id, detail, ip_address)
		 VALUES ($1, $2, 'setup.complete', 'account', $2, $3, NULLIF($4, '')::inet)`,
		profileID, accountID, string(detail), normalizeAuditIP(ip)); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	a.settings.invalidate()

	acc, err := a.AccountByID(ctx, accountID)
	if err != nil {
		return nil, err
	}
	return a.sessionFor(ctx, acc, profileID, ip, userAgent)
}
