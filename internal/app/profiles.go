package app

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"hili/internal/database"
)

const maxProfilesPerAccount = 20

func (a *App) ListProfiles(ctx context.Context, accountID int64) ([]Profile, error) {
	tx, err := a.DB.BeginAccountTx(ctx, accountID)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx,
		`SELECT id, name, is_default, settings, created_at
		 FROM profiles WHERE account_id = $1 AND deleted_at IS NULL
		 ORDER BY is_default DESC, created_at ASC, id ASC`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	profiles := make([]Profile, 0, 4)
	for rows.Next() {
		var p Profile
		if err := rows.Scan(&p.ID, &p.Name, &p.IsDefault, &p.Settings, &p.CreatedAt); err != nil {
			return nil, err
		}
		profiles = append(profiles, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return profiles, nil
}

// ResolveProfile turns the X-Profile-Id header into a profile that belongs to
// the account. An empty value means the default profile. Ownership is checked
// here, not just by RLS, so a stale header from another account fails closed.
func (a *App) ResolveProfile(ctx context.Context, accountID int64, requested string) (uuid.UUID, error) {
	if requested == "" {
		return a.defaultProfileID(ctx, accountID)
	}
	id, err := uuid.Parse(requested)
	if err != nil {
		return uuid.Nil, ErrForbidden
	}
	// profiles is protected by account-level RLS, so the ownership check must
	// run inside an account-scoped transaction. Calling a.queryRow directly on
	// the pool would see no rows whenever RLS is enforced.
	tx, err := a.DB.BeginAccountTx(ctx, accountID)
	if err != nil {
		return uuid.Nil, err
	}
	defer tx.Rollback(ctx)
	var exists bool
	err = tx.QueryRow(ctx,
		`SELECT true FROM profiles WHERE id = $1 AND account_id = $2 AND deleted_at IS NULL`,
		id, accountID).Scan(&exists)
	if isNoRows(err) {
		return uuid.Nil, ErrForbidden
	}
	if err != nil {
		return uuid.Nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

func (a *App) CreateProfile(ctx context.Context, accountID int64, name, ip string) (*Profile, error) {
	name = strings.TrimSpace(name)
	if n := len([]rune(name)); n < 1 || n > 24 {
		return nil, Invalid("画像名需为 1 到 24 个字符")
	}

	tx, err := a.DB.BeginAccountTx(ctx, accountID)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	// Serialise profile creation for this account so the 20 profile ceiling
	// cannot be exceeded by two requests that both read 19.
	if _, err := tx.Exec(ctx, `SELECT id FROM accounts WHERE id = $1 FOR UPDATE`, accountID); err != nil {
		return nil, err
	}

	var count int
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FROM profiles WHERE account_id = $1 AND deleted_at IS NULL`,
		accountID).Scan(&count); err != nil {
		return nil, err
	}
	if count >= maxProfilesPerAccount {
		return nil, Invalid("一个账号最多创建 20 个画像")
	}

	var p Profile
	err = tx.QueryRow(ctx,
		`INSERT INTO profiles (account_id, name) VALUES ($1, $2)
		 RETURNING id, name, is_default, settings, created_at`,
		accountID, name).Scan(&p.ID, &p.Name, &p.IsDefault, &p.Settings, &p.CreatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, Invalid("已经有同名画像了")
		}
		return nil, err
	}
	if err := database.SetScope(ctx, tx, accountID, p.ID); err != nil {
		return nil, err
	}
	if err := a.LogTx(ctx, tx, accountID, p.ID, "profile.create", "profile", 0,
		map[string]any{"name": name}, ip); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &p, nil
}

func (a *App) RenameProfile(ctx context.Context, accountID int64, profileID uuid.UUID, name, ip string) (*Profile, error) {
	name = strings.TrimSpace(name)
	if n := len([]rune(name)); n < 1 || n > 24 {
		return nil, Invalid("画像名需为 1 到 24 个字符")
	}
	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var p Profile
	err = tx.QueryRow(ctx,
		`UPDATE profiles SET name = $2, updated_at = now()
		 WHERE id = $1 AND account_id = $3 AND deleted_at IS NULL
		 RETURNING id, name, is_default, settings, created_at`,
		profileID, name, accountID).Scan(&p.ID, &p.Name, &p.IsDefault, &p.Settings, &p.CreatedAt)
	if isNoRows(err) {
		return nil, ErrNotFound
	}
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, Invalid("已经有同名画像了")
		}
		return nil, err
	}
	if err := a.LogTx(ctx, tx, accountID, profileID, "profile.rename", "profile", 0,
		map[string]any{"name": name}, ip); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &p, nil
}

func (a *App) DeleteProfile(ctx context.Context, accountID int64, profileID uuid.UUID, ip string) error {
	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var isDefault bool
	if err := tx.QueryRow(ctx,
		`SELECT is_default FROM profiles WHERE id = $1 AND account_id = $2 AND deleted_at IS NULL`,
		profileID, accountID).Scan(&isDefault); err != nil {
		if isNoRows(err) {
			return ErrNotFound
		}
		return err
	}
	if isDefault {
		return Invalid("默认画像不能删除")
	}
	if _, err := tx.Exec(ctx,
		`UPDATE profiles SET deleted_at = now() WHERE id = $1 AND account_id = $2`,
		profileID, accountID); err != nil {
		return err
	}
	if err := a.LogTx(ctx, tx, accountID, profileID, "profile.delete", "profile", 0, nil, ip); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
