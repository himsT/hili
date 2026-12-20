package app

import (
	"context"
	"net"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type LoginSession struct {
	ID         uuid.UUID `json:"id"`
	UserAgent  string    `json:"user_agent"`
	IP         string    `json:"ip"`
	CreatedAt  time.Time `json:"created_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
	Current    bool      `json:"current"`
}

func cleanUserAgent(ua string) string {
	ua = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(ua, "\n", " "), "\r", " "))
	runes := []rune(ua)
	if len(runes) > 300 {
		return string(runes[:300])
	}
	return ua
}

const maxActiveSessionsPerAccount = 50

func insertSessionTx(ctx context.Context, tx pgx.Tx, accountID int64, tokenVersion int, ip, ua string) (uuid.UUID, error) {
	_, _ = tx.Exec(ctx,
		`DELETE FROM account_sessions
		 WHERE account_id = $1 AND revoked_at IS NOT NULL AND revoked_at < now() - interval '30 days'`,
		accountID)
	ipText := strings.TrimSpace(ip)
	if net.ParseIP(ipText) == nil {
		ipText = ""
	}
	var id uuid.UUID
	err := tx.QueryRow(ctx,
		`INSERT INTO account_sessions (account_id, token_version, user_agent, ip_address)
		 VALUES ($1, $2, $3, NULLIF($4, '')::inet)
		 RETURNING id`,
		accountID, tokenVersion, cleanUserAgent(ua), ipText).Scan(&id)
	if err != nil {
		return uuid.Nil, err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE account_sessions SET revoked_at = now()
		 WHERE account_id = $1 AND revoked_at IS NULL AND id <> $2
		   AND id NOT IN (
		       SELECT id FROM account_sessions
		       WHERE account_id = $1 AND revoked_at IS NULL
		       ORDER BY last_seen_at DESC, created_at DESC, id DESC
		       LIMIT $3
		   )`,
		accountID, id, maxActiveSessionsPerAccount); err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

func (a *App) createSession(ctx context.Context, accountID int64, tokenVersion int, ip, ua string) (uuid.UUID, error) {
	tx, err := a.DB.BeginAccountTx(ctx, accountID)
	if err != nil {
		return uuid.Nil, err
	}
	defer tx.Rollback(ctx)
	id, err := insertSessionTx(ctx, tx, accountID, tokenVersion, ip, ua)
	if err != nil {
		return uuid.Nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

// SessionValid is called by the auth middleware on every token request through
// a definer function because no profile transaction is open yet.
func (a *App) SessionValid(ctx context.Context, sessionID uuid.UUID, accountID int64, tokenVersion int) (bool, error) {
	if sessionID == uuid.Nil {
		return false, nil
	}
	var ok bool
	err := a.DB.App.QueryRow(ctx,
		`SELECT auth_session_valid($1, $2, $3)`, sessionID, accountID, tokenVersion).Scan(&ok)
	return ok, err
}

func (a *App) ListSessions(ctx context.Context, accountID int64, current uuid.UUID) ([]LoginSession, error) {
	tx, err := a.DB.BeginAccountTx(ctx, accountID)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx,
		`SELECT id, user_agent, coalesce(host(ip_address), ''), created_at, last_seen_at
		 FROM account_sessions
		 WHERE account_id = $1 AND revoked_at IS NULL
		 ORDER BY last_seen_at DESC, created_at DESC, id DESC`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]LoginSession, 0, 8)
	for rows.Next() {
		var item LoginSession
		if err := rows.Scan(&item.ID, &item.UserAgent, &item.IP, &item.CreatedAt, &item.LastSeenAt); err != nil {
			return nil, err
		}
		item.Current = item.ID == current
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return out, nil
}

func (a *App) RevokeSession(ctx context.Context, accountID int64, profileID uuid.UUID,
	sessionID uuid.UUID, ip string) error {
	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx,
		`UPDATE account_sessions SET revoked_at = now()
		 WHERE id = $1 AND account_id = $2 AND revoked_at IS NULL`, sessionID, accountID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if err := a.LogTx(ctx, tx, accountID, profileID, "account.session_revoke", "session", 0,
		map[string]any{"session_id": sessionID.String()}, ip); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (a *App) RevokeOtherSessions(ctx context.Context, accountID int64, profileID uuid.UUID,
	current uuid.UUID, ip string) (int64, error) {
	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx,
		`UPDATE account_sessions SET revoked_at = now()
		 WHERE account_id = $1 AND revoked_at IS NULL AND id <> $2`, accountID, current)
	if err != nil {
		return 0, err
	}
	count := tag.RowsAffected()
	if count > 0 {
		if err := a.LogTx(ctx, tx, accountID, profileID, "account.session_revoke_others", "account", accountID,
			map[string]any{"count": count}, ip); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return count, nil
}
