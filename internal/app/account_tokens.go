package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"hili/internal/auth"
	"hili/internal/database"
	"hili/internal/mail"
)

const (
	tokenPurposeVerifyEmail   = "verify_email"
	tokenPurposeResetPassword = "reset_password"
	verifyTokenTTL            = 24 * time.Hour
	resetTokenTTL             = 30 * time.Minute
)

func newAccountToken() (string, []byte, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", nil, err
	}
	raw := base64.RawURLEncoding.EncodeToString(buf)
	sum := sha256.Sum256([]byte(raw))
	return raw, sum[:], nil
}

func tokenHash(raw string) []byte {
	sum := sha256.Sum256([]byte(raw))
	return sum[:]
}

func (a *App) sendMail(ctx context.Context, to, subject, text string) error {
	if a.Mail == nil {
		return errors.New("mail is not configured")
	}
	return a.Mail.Send(ctx, mail.Message{To: to, Subject: subject, Text: text})
}

func (a *App) baseURL() string {
	base := strings.TrimRight(strings.TrimSpace(a.Cfg.Server.BaseURL), "/")
	if base == "" {
		base = "http://localhost:8080"
	}
	return base
}

func (a *App) siteLabel(ctx context.Context) string {
	if name := strings.TrimSpace(a.SiteName(ctx)); name != "" {
		return name
	}
	return "hili"
}

func (a *App) storeToken(ctx context.Context, accountID int64, purpose, email string, ttl time.Duration) (string, error) {
	raw, hash, err := newAccountToken()
	if err != nil {
		return "", err
	}
	var emailPtr *string
	if email != "" {
		emailPtr = &email
	}
	// Drop tokens that expired or were used more than a day ago so the table
	// does not grow without bound.
	_, _ = a.q(ctx).Exec(ctx,
		`DELETE FROM account_tokens
		 WHERE account_id = $1 AND purpose = $2
		   AND (used_at IS NULL OR expires_at < now() OR used_at < now() - interval '1 day')`,
		accountID, purpose)
	_, err = a.q(ctx).Exec(ctx,
		`INSERT INTO account_tokens (account_id, purpose, token_hash, email, expires_at)
		 VALUES ($1, $2, $3, $4, $5)`,
		accountID, purpose, hash, emailPtr, time.Now().Add(ttl))
	if err != nil {
		return "", err
	}
	return raw, nil
}

// SendVerificationEmail creates a one-time token and mails the confirmation
// link. It is also called after registration when verification is enabled.
func (a *App) SendVerificationEmail(ctx context.Context, accountID int64, ip string) error {
	acc, err := a.AccountByID(ctx, accountID)
	if err != nil {
		return err
	}
	if acc.Email == nil || strings.TrimSpace(*acc.Email) == "" {
		return InvalidCode("email_missing", "请先绑定邮箱")
	}
	if acc.EmailVerifiedAt != nil {
		return InvalidCode("email_verified", "邮箱已经验证过了")
	}
	raw, err := a.storeToken(ctx, accountID, tokenPurposeVerifyEmail, *acc.Email, verifyTokenTTL)
	if err != nil {
		return err
	}
	link := a.baseURL() + "/verify-email?token=" + url.QueryEscape(raw)
	subject := a.siteLabel(ctx) + " 邮箱验证"
	text := fmt.Sprintf("打开下面的链接验证邮箱，24 小时内有效：\n\n%s\n\n如果不是你本人操作，忽略这封邮件即可。\n", link)
	if err := a.sendMail(ctx, *acc.Email, subject, text); err != nil {
		return err
	}
	return nil
}

func (a *App) defaultProfileInTx(ctx context.Context, tx pgx.Tx, accountID int64) (uuid.UUID, error) {
	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_account_id', $1, true)`,
		strconv.FormatInt(accountID, 10)); err != nil {
		return uuid.Nil, err
	}
	var profileID uuid.UUID
	err := tx.QueryRow(ctx,
		`SELECT id FROM profiles WHERE account_id = $1 AND is_default AND deleted_at IS NULL`,
		accountID).Scan(&profileID)
	if isNoRows(err) {
		return uuid.Nil, ErrNotFound
	}
	return profileID, err
}

func (a *App) VerifyEmail(ctx context.Context, rawToken, ip string) error {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return InvalidCode("invalid_token", "验证链接无效或已过期")
	}
	tx, err := a.DB.App.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var accountID int64
	var tokenEmail *string
	err = tx.QueryRow(ctx,
		`UPDATE account_tokens SET used_at = now()
		 WHERE token_hash = $1 AND purpose = $2 AND used_at IS NULL AND expires_at > now()
		 RETURNING account_id, email`,
		tokenHash(rawToken), tokenPurposeVerifyEmail).Scan(&accountID, &tokenEmail)
	if isNoRows(err) {
		return InvalidCode("invalid_token", "验证链接无效或已过期")
	}
	if err != nil {
		return err
	}
	profileID, err := a.defaultProfileInTx(ctx, tx, accountID)
	if err != nil {
		return err
	}
	if err := database.SetScope(ctx, tx, accountID, profileID); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx,
		`UPDATE accounts SET email_verified_at = now(), updated_at = now()
		 WHERE id = $1 AND email IS NOT NULL AND ($2::text IS NULL OR lower(email) = lower($2))`,
		accountID, tokenEmail)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return InvalidCode("invalid_token", "邮箱地址已经变更，请重新申请链接")
	}
	if err := a.LogTx(ctx, tx, accountID, profileID, "account.verify_email", "account", accountID,
		map[string]any{}, ip); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (a *App) ForgotPassword(ctx context.Context, email string, ip string) error {
	email = strings.TrimSpace(email)
	if email == "" || auth.ValidEmail(email) != nil {
		return Invalid("请填写有效的邮箱地址")
	}
	var accountID int64
	var storedEmail *string
	err := a.DB.App.QueryRow(ctx,
		`SELECT id, email FROM accounts WHERE lower(email) = lower($1) AND disabled_at IS NULL`,
		email).Scan(&accountID, &storedEmail)
	if isNoRows(err) {
		// Do not reveal whether the address is registered.
		return nil
	}
	if err != nil {
		return err
	}
	if storedEmail == nil {
		return nil
	}
	raw, err := a.storeToken(ctx, accountID, tokenPurposeResetPassword, *storedEmail, resetTokenTTL)
	if err != nil {
		return err
	}
	link := a.baseURL() + "/reset-password?token=" + url.QueryEscape(raw)
	subject := a.siteLabel(ctx) + " 重置密码"
	text := fmt.Sprintf("打开下面的链接重置密码，30 分钟内有效：\n\n%s\n\n如果这不是你本人操作，忽略这封邮件，原密码不会改变。\n", link)
	if err := a.sendMail(ctx, *storedEmail, subject, text); err != nil {
		log.Printf("send password reset email: %v", err)
		_, _ = a.DB.App.Exec(ctx, `DELETE FROM account_tokens WHERE token_hash = $1`, tokenHash(raw))
		return nil
	}
	if profileID, err := a.defaultProfileID(ctx, accountID); err == nil {
		_ = a.logScoped(ctx, accountID, profileID, "account.password_reset_request", "account", accountID,
			map[string]any{}, ip)
	}
	return nil
}

func (a *App) ResetPassword(ctx context.Context, rawToken, newPassword, ip string) error {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return InvalidCode("invalid_token", "重置链接无效或已过期")
	}
	if err := auth.ValidPassword(newPassword); err != nil {
		return Invalid(err.Error())
	}
	// Cheap token/account check before the 64 MiB argon2 hash so random or
	// disabled-account attempts cannot amplify CPU cost.
	var enabled bool
	err := a.DB.App.QueryRow(ctx,
		`SELECT a.disabled_at IS NULL
		 FROM account_tokens t
		 JOIN accounts a ON a.id = t.account_id
		 WHERE t.token_hash = $1 AND t.purpose = $2
		   AND t.used_at IS NULL AND t.expires_at > now()
		   AND t.email IS NOT NULL AND a.email IS NOT NULL
		   AND lower(t.email) = lower(a.email)`,
		tokenHash(rawToken), tokenPurposeResetPassword).Scan(&enabled)
	if isNoRows(err) || (err == nil && !enabled) {
		return InvalidCode("invalid_token", "重置链接无效或已过期")
	}
	if err != nil {
		return err
	}
	hash, err := auth.HashPassword(newPassword)
	if err != nil {
		return err
	}
	tx, err := a.DB.App.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var accountID int64
	err = tx.QueryRow(ctx,
		`UPDATE account_tokens t SET used_at = now()
		 FROM accounts a
		 WHERE t.token_hash = $1 AND t.purpose = $2
		   AND t.used_at IS NULL AND t.expires_at > now()
		   AND a.id = t.account_id AND a.disabled_at IS NULL
		   AND t.email IS NOT NULL AND a.email IS NOT NULL
		   AND lower(t.email) = lower(a.email)
		 RETURNING t.account_id`,
		tokenHash(rawToken), tokenPurposeResetPassword).Scan(&accountID)
	if isNoRows(err) {
		return InvalidCode("invalid_token", "重置链接无效或已过期")
	}
	if err != nil {
		return err
	}
	profileID, err := a.defaultProfileInTx(ctx, tx, accountID)
	if err != nil {
		return err
	}
	if err := database.SetScope(ctx, tx, accountID, profileID); err != nil {
		return err
	}
	var updatedID int64
	err = tx.QueryRow(ctx,
		`UPDATE accounts
		 SET password_hash = $1, token_version = token_version + 1,
		     apikey_hash = NULL, apikey2_hash = NULL,
		     apikey_note = NULL, apikey2_note = NULL,
		     apikey_created_at = NULL, apikey2_created_at = NULL,
		     updated_at = now()
		 WHERE id = $2 AND disabled_at IS NULL
		 RETURNING id`, hash, accountID).Scan(&updatedID)
	if isNoRows(err) {
		return InvalidCode("invalid_token", "重置链接无效或已过期")
	}
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE account_tokens SET used_at = now()
		 WHERE account_id = $1 AND purpose = $2 AND used_at IS NULL`,
		accountID, tokenPurposeResetPassword); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE account_sessions SET revoked_at = now()
		 WHERE account_id = $1 AND revoked_at IS NULL`, accountID); err != nil {
		return err
	}
	if err := a.LogTx(ctx, tx, accountID, profileID, "account.reset_password", "account", accountID,
		map[string]any{"api_keys_revoked": true}, ip); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// UpdateEmail changes the account email. The current password is required so a
// stolen session cannot silently redirect password recovery mail.
func (a *App) UpdateEmail(ctx context.Context, accountID int64, profileID uuid.UUID,
	email, password, ip string) (*Account, error) {
	email = strings.TrimSpace(email)
	if err := auth.ValidEmail(email); err != nil {
		return nil, Invalid(err.Error())
	}
	acc, err := a.AccountByID(ctx, accountID)
	if err != nil {
		return nil, err
	}
	ok, err := auth.VerifyPassword(password, acc.PasswordHash)
	if err != nil || !ok {
		return nil, InvalidCode("wrong_password", "密码不正确")
	}

	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx,
		`UPDATE accounts SET email = $1, email_verified_at = NULL, updated_at = now() WHERE id = $2`,
		email, accountID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, Invalid("这个邮箱已经注册过了")
		}
		return nil, err
	}
	if _, err := tx.Exec(ctx,
		`DELETE FROM account_tokens WHERE account_id = $1 AND used_at IS NULL`, accountID); err != nil {
		return nil, err
	}
	if err := a.LogTx(ctx, tx, accountID, profileID, "account.email_change", "account", accountID,
		map[string]any{}, ip); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	updated, err := a.AccountByID(ctx, accountID)
	if err != nil {
		return nil, err
	}
	var verify bool
	_ = a.SiteSetting(ctx, "email_verification_enabled", &verify)
	if verify {
		if err := a.SendVerificationEmail(ctx, accountID, ip); err != nil {
			log.Printf("send verification email: %v", err)
		}
	}
	return updated, nil
}
