package app

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"hili/internal/auth"
	"hili/internal/database"
)

type Account struct {
	ID              int64           `json:"-"`
	UID             int64           `json:"uid"`
	Username        string          `json:"username"`
	Email           *string         `json:"email"`
	EmailVerifiedAt *time.Time      `json:"email_verified_at"`
	IsAdmin         bool            `json:"is_admin"`
	DisabledAt      *time.Time      `json:"-"`
	TokenVersion    int             `json:"-"`
	PasswordHash    string          `json:"-"`
	APIKeyHash      *string         `json:"-"`
	APIKey2Hash     *string         `json:"-"`
	APIKeyNote      *string         `json:"-"`
	APIKey2Note     *string         `json:"-"`
	APIKeyCreated   *time.Time      `json:"-"`
	APIKey2Created  *time.Time      `json:"-"`
	GlobalSettings  json.RawMessage `json:"global_settings"`
	LocationCity    *string         `json:"location_city"`
	IPLocation      *string         `json:"ip_location"`
	AvatarURL       *string         `json:"avatar_url"`
	Bio             *string         `json:"bio"`
	SpaceSettings   json.RawMessage `json:"space_settings"`
	CreatedAt       time.Time       `json:"created_at"`
}

type Profile struct {
	ID        uuid.UUID       `json:"id"`
	Name      string          `json:"name"`
	IsDefault bool            `json:"is_default"`
	Settings  json.RawMessage `json:"settings"`
	CreatedAt time.Time       `json:"created_at"`
}

type Session struct {
	Token            string    `json:"token"`
	SessionID        uuid.UUID `json:"session_id"`
	Account          *Account  `json:"account"`
	Profiles         []Profile `json:"profiles"`
	DefaultProfileID uuid.UUID `json:"default_profile_id"`
}

type RegisterInput struct {
	Username string
	Password string
	Email    string
}

const accountColumns = `id, uid, username, email, email_verified_at, is_admin, disabled_at, token_version,
	coalesce(password_hash, ''), apikey_hash, apikey2_hash, apikey_note, apikey2_note,
	apikey_created_at, apikey2_created_at, global_settings, location_city, ip_location,
	avatar_url, bio, space_settings, created_at`

func scanAccount(row pgx.Row) (*Account, error) {
	var a Account
	var spaceSettings []byte
	err := row.Scan(&a.ID, &a.UID, &a.Username, &a.Email, &a.EmailVerifiedAt, &a.IsAdmin, &a.DisabledAt,
		&a.TokenVersion, &a.PasswordHash, &a.APIKeyHash, &a.APIKey2Hash,
		&a.APIKeyNote, &a.APIKey2Note, &a.APIKeyCreated, &a.APIKey2Created,
		&a.GlobalSettings, &a.LocationCity, &a.IPLocation, &a.AvatarURL, &a.Bio, &spaceSettings, &a.CreatedAt)
	if err != nil {
		return nil, err
	}
	a.AvatarURL = sanitizeAvatarURL(a.AvatarURL)
	a.SpaceSettings = sanitizeSpaceSettings(spaceSettings)
	return &a, nil
}

func (a *App) queryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if tx, ok := database.Tx(ctx); ok {
		return tx.QueryRow(ctx, sql, args...)
	}
	return a.DB.App.QueryRow(ctx, sql, args...)
}

func (a *App) AccountByID(ctx context.Context, id int64) (*Account, error) {
	acc, err := scanAccount(a.queryRow(ctx,
		`SELECT `+accountColumns+` FROM accounts WHERE id = $1`, id))
	if isNoRows(err) {
		return nil, ErrNotFound
	}
	return acc, err
}

func (a *App) AccountByUID(ctx context.Context, uid int64) (*Account, error) {
	acc, err := scanAccount(a.queryRow(ctx,
		`SELECT `+accountColumns+` FROM accounts WHERE uid = $1`, uid))
	if isNoRows(err) {
		return nil, ErrNotFound
	}
	return acc, err
}

func (a *App) Register(ctx context.Context, in RegisterInput, ip, userAgent string) (*Session, error) {
	if err := auth.ValidUsername(in.Username); err != nil {
		return nil, Invalid(err.Error())
	}
	if err := auth.ValidPassword(in.Password); err != nil {
		return nil, Invalid(err.Error())
	}
	in.Username = strings.TrimSpace(in.Username)
	in.Email = strings.TrimSpace(in.Email)
	if in.Email != "" {
		if err := auth.ValidEmail(in.Email); err != nil {
			return nil, Invalid(err.Error())
		}
	}

	var setupDone bool
	if err := a.SiteSetting(ctx, "setup_completed", &setupDone); err != nil || !setupDone {
		return nil, ErrForbidden
	}
	var registrationOpen bool
	if err := a.SiteSetting(ctx, "registration_open", &registrationOpen); err == nil && !registrationOpen {
		return nil, Invalid("本站目前关闭了注册")
	}

	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		return nil, err
	}

	tx, err := a.DB.App.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var accountID, uid int64
	var email *string
	if in.Email != "" {
		email = &in.Email
	}
	err = tx.QueryRow(ctx,
		`INSERT INTO accounts (username, password_hash, email)
		 VALUES ($1, $2, $3) RETURNING id, uid`,
		in.Username, hash, email).Scan(&accountID, &uid)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			if pgErr.ConstraintName == "accounts_email_lower_key" {
				return nil, Invalid("这个邮箱已经注册过了")
			}
			return nil, Invalid("这个账号名已经被占用了")
		}
		return nil, err
	}

	if _, err := tx.Exec(ctx,
		`SELECT set_config('app.current_account_id', $1, true)`,
		strconv.FormatInt(accountID, 10)); err != nil {
		return nil, err
	}

	var profileID uuid.UUID
	if err := tx.QueryRow(ctx,
		`INSERT INTO profiles (account_id, name, is_default) VALUES ($1, $2, true) RETURNING id`,
		accountID, "默认").Scan(&profileID); err != nil {
		return nil, err
	}
	if err := database.SetScope(ctx, tx, accountID, profileID); err != nil {
		return nil, err
	}

	if err := a.LogTx(ctx, tx, accountID, profileID, "account.register", "account", accountID,
		map[string]any{"username": in.Username}, ip); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	a.applyIPLocation(ctx, accountID, ip, false)

	acc, err := a.AccountByID(ctx, accountID)
	if err != nil {
		return nil, err
	}
	var verify bool
	if err := a.SiteSetting(ctx, "email_verification_enabled", &verify); err == nil && verify && email != nil {
		if err := a.SendVerificationEmail(ctx, accountID, ip); err != nil {
			log.Printf("send verification email: %v", err)
		}
	}
	return a.sessionFor(ctx, acc, profileID, ip, userAgent)
}

func (a *App) Login(ctx context.Context, username, password, ip, userAgent string) (*Session, error) {
	username = strings.TrimSpace(username)
	acc, err := scanAccount(a.DB.App.QueryRow(ctx,
		`SELECT `+accountColumns+` FROM accounts WHERE lower(username) = lower($1)`, username))
	if isNoRows(err) {
		auth.DummyVerify(password)
		return nil, ErrUnauthorized
	}
	if err != nil {
		return nil, err
	}

	ok, err := auth.VerifyPassword(password, acc.PasswordHash)
	if err != nil || !ok {
		return nil, ErrUnauthorized
	}
	if acc.DisabledAt != nil {
		return nil, ErrForbidden
	}

	profileID, err := a.defaultProfileID(ctx, acc.ID)
	if err != nil {
		return nil, err
	}
	if loc := a.lookupLocation(ip); loc != "" {
		if _, err := a.DB.App.Exec(ctx,
			`UPDATE accounts SET ip_location = $2, updated_at = now() WHERE id = $1`,
			acc.ID, loc); err == nil {
			acc.IPLocation = &loc
		}
	}
	_ = a.logScoped(ctx, acc.ID, profileID, "account.login", "account", acc.ID,
		map[string]any{}, ip)
	return a.sessionFor(ctx, acc, profileID, ip, userAgent)
}

func (a *App) sessionFor(ctx context.Context, acc *Account, profileID uuid.UUID, ip, userAgent string) (*Session, error) {
	profiles, err := a.ListProfiles(ctx, acc.ID)
	if err != nil {
		return nil, err
	}
	sessionID, err := a.createSession(ctx, acc.ID, acc.TokenVersion, ip, userAgent)
	if err != nil {
		return nil, err
	}
	token, err := auth.IssueToken(a.Cfg.Auth.JWTSecret, a.Cfg.Auth.TokenTTL(),
		acc.ID, acc.UID, acc.TokenVersion, sessionID.String())
	if err != nil {
		return nil, err
	}
	acc.PasswordHash = ""
	return &Session{
		Token: token, SessionID: sessionID, Account: acc,
		Profiles: profiles, DefaultProfileID: profileID,
	}, nil
}

func (a *App) defaultProfileID(ctx context.Context, accountID int64) (uuid.UUID, error) {
	tx, err := a.DB.BeginAccountTx(ctx, accountID)
	if err != nil {
		return uuid.Nil, err
	}
	defer tx.Rollback(ctx)
	var id uuid.UUID
	err = tx.QueryRow(ctx,
		`SELECT id FROM profiles WHERE account_id = $1 AND is_default AND deleted_at IS NULL`,
		accountID).Scan(&id)
	if isNoRows(err) {
		return uuid.Nil, ErrNotFound
	}
	if err != nil {
		return uuid.Nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

func (a *App) ChangeUsername(ctx context.Context, accountID int64, profileID uuid.UUID, newName, ip string) (*Account, error) {
	newName = strings.TrimSpace(newName)
	if err := auth.ValidUsername(newName); err != nil {
		return nil, Invalid(err.Error())
	}
	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var changedAt *time.Time
	if err := tx.QueryRow(ctx,
		`SELECT username_changed_at FROM accounts WHERE id = $1 FOR UPDATE`, accountID).Scan(&changedAt); err != nil {
		return nil, err
	}
	if changedAt != nil && time.Since(*changedAt) < 7*24*time.Hour {
		return nil, Invalid("账号名每 7 天只能修改一次")
	}

	tag, err := tx.Exec(ctx,
		`UPDATE accounts SET username = $2, username_changed_at = now(), updated_at = now()
		 WHERE id = $1`, accountID, newName)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, Invalid("这个账号名已经被占用了")
		}
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrNotFound
	}
	if err := a.LogTx(ctx, tx, accountID, profileID, "account.username_change", "account", accountID,
		map[string]any{"new_username": newName}, ip); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return a.AccountByID(ctx, accountID)
}

func (a *App) ChangePassword(ctx context.Context, accountID int64, profileID uuid.UUID, oldPassword, newPassword, ip, userAgent string) (string, uuid.UUID, error) {
	if err := auth.ValidPassword(newPassword); err != nil {
		return "", uuid.Nil, Invalid(err.Error())
	}
	acc, err := a.AccountByID(ctx, accountID)
	if err != nil {
		return "", uuid.Nil, err
	}
	ok, err := auth.VerifyPassword(oldPassword, acc.PasswordHash)
	if err != nil || !ok {
		return "", uuid.Nil, Invalid("当前密码不正确")
	}
	hash, err := auth.HashPassword(newPassword)
	if err != nil {
		return "", uuid.Nil, err
	}

	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return "", uuid.Nil, err
	}
	defer tx.Rollback(ctx)

	var tokenVersion int
	if err := tx.QueryRow(ctx,
		`UPDATE accounts SET password_hash = $2, token_version = token_version + 1, updated_at = now()
		 WHERE id = $1 RETURNING token_version`, accountID, hash).Scan(&tokenVersion); err != nil {
		return "", uuid.Nil, err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE account_sessions SET revoked_at = now()
		 WHERE account_id = $1 AND revoked_at IS NULL`, accountID); err != nil {
		return "", uuid.Nil, err
	}
	if _, err := tx.Exec(ctx,
		`DELETE FROM account_tokens
		 WHERE account_id = $1 AND purpose = $2 AND used_at IS NULL`,
		accountID, tokenPurposeResetPassword); err != nil {
		return "", uuid.Nil, err
	}
	sessionID, err := insertSessionTx(ctx, tx, accountID, tokenVersion, ip, userAgent)
	if err != nil {
		return "", uuid.Nil, err
	}
	if err := a.LogTx(ctx, tx, accountID, profileID, "account.password_change", "account", accountID,
		nil, ip); err != nil {
		return "", uuid.Nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", uuid.Nil, err
	}
	token, err := auth.IssueToken(a.Cfg.Auth.JWTSecret, a.Cfg.Auth.TokenTTL(),
		accountID, acc.UID, tokenVersion, sessionID.String())
	return token, sessionID, err
}

// MergeGlobalSettings applies a shallow merge patch. A null value removes the
// key, which lets the client clear a setting without sending the whole object.
func (a *App) MergeGlobalSettings(ctx context.Context, accountID int64, profileID uuid.UUID, patch map[string]any, ip string) (*Account, error) {
	if len(patch) > 64 {
		return nil, Invalid("单次提交的设置项过多")
	}
	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var current []byte
	if err := tx.QueryRow(ctx,
		`SELECT global_settings FROM accounts WHERE id = $1 FOR UPDATE`, accountID).Scan(&current); err != nil {
		return nil, err
	}
	merged := map[string]any{}
	if len(current) > 0 {
		_ = json.Unmarshal(current, &merged)
	}
	for k, v := range patch {
		if v == nil {
			delete(merged, k)
			continue
		}
		merged[k] = v
	}
	encoded, err := json.Marshal(merged)
	if err != nil {
		return nil, err
	}
	if len(encoded) > 32*1024 {
		return nil, Invalid("设置内容过大")
	}
	if _, err := tx.Exec(ctx,
		`UPDATE accounts SET global_settings = $2, updated_at = now() WHERE id = $1`,
		accountID, string(encoded)); err != nil {
		return nil, err
	}
	if err := a.LogTx(ctx, tx, accountID, profileID, "account.settings_change", "account", accountID,
		map[string]any{"keys": keysOf(patch)}, ip); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return a.AccountByID(ctx, accountID)
}

func keysOf(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func (a *App) lookupLocation(ip string) string {
	if a.Geo == nil {
		return ""
	}
	return strings.TrimSpace(a.Geo.Lookup(ip))
}

func (a *App) applyIPLocation(ctx context.Context, accountID int64, ip string, overwrite bool) {
	loc := a.lookupLocation(ip)
	if loc == "" {
		return
	}
	query := `UPDATE accounts SET ip_location = $2, updated_at = now() WHERE id = $1`
	if !overwrite {
		query = `UPDATE accounts SET ip_location = $2, updated_at = now() WHERE id = $1 AND (ip_location IS NULL OR ip_location = '')`
	}
	_, _ = a.DB.App.Exec(ctx, query, accountID, loc)
}
