package app

import (
	"context"
	"encoding/json"
	"net"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// normalizeAuditIP keeps malformed forwarded addresses from failing the
// surrounding business transaction when Postgres casts them to inet.
func normalizeAuditIP(ip string) string {
	ip = strings.TrimSpace(ip)
	if net.ParseIP(ip) == nil {
		return ""
	}
	return ip
}

// LogTx writes an audit row inside the caller's transaction, so the log and
// the action either both land or neither does.
func (a *App) LogTx(ctx context.Context, tx pgx.Tx, accountID int64, profileID uuid.UUID,
	action, targetType string, targetID int64, detail map[string]any, ip string) error {
	if detail == nil {
		detail = map[string]any{}
	}
	encoded, err := json.Marshal(detail)
	if err != nil {
		return err
	}
	var tid *int64
	if targetID != 0 {
		tid = &targetID
	}
	_, err = tx.Exec(ctx,
		`INSERT INTO audit_logs (profile_id, account_id, action, target_type, target_id, detail, ip_address)
		 VALUES ($1, $2, $3, NULLIF($4, ''), $5, $6, NULLIF($7, '')::inet)`,
		profileID, accountID, action, targetType, tid, string(encoded), normalizeAuditIP(ip))
	return err
}

func (a *App) logScoped(ctx context.Context, accountID int64, profileID uuid.UUID,
	action, targetType string, targetID int64, detail map[string]any, ip string) error {
	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := a.LogTx(ctx, tx, accountID, profileID, action, targetType, targetID, detail, ip); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// LogAdmin writes without RLS. Only /setup and admin routes may call this.
func (a *App) LogAdmin(ctx context.Context, accountID int64, profileID uuid.UUID,
	action, targetType string, targetID int64, detail map[string]any, ip string) error {
	if detail == nil {
		detail = map[string]any{}
	}
	encoded, err := json.Marshal(detail)
	if err != nil {
		return err
	}
	var tid *int64
	if targetID != 0 {
		tid = &targetID
	}
	_, err = a.DB.Admin.Exec(ctx,
		`INSERT INTO audit_logs (profile_id, account_id, action, target_type, target_id, detail, ip_address)
		 VALUES ($1, $2, $3, NULLIF($4, ''), $5, $6, NULLIF($7, '')::inet)`,
		profileID, accountID, action, targetType, tid, string(encoded), normalizeAuditIP(ip))
	return err
}

type AuditEntry struct {
	ID         int64           `json:"id"`
	Action     string          `json:"action"`
	TargetType *string         `json:"target_type"`
	TargetID   *int64          `json:"target_id"`
	Detail     json.RawMessage `json:"detail"`
	IPAddress  *string         `json:"ip_address"`
	CreatedAt  string          `json:"created_at"`
}

func (a *App) ListLogs(ctx context.Context, tx pgx.Tx, action string, limit, offset int) ([]AuditEntry, int, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := tx.Query(ctx,
		`SELECT id, action, target_type, target_id, detail, host(ip_address), created_at::text
		 FROM audit_logs
		 WHERE ($1 = '' OR action = $1)
		 ORDER BY created_at DESC, id DESC
		 LIMIT $2 OFFSET $3`, action, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	entries := make([]AuditEntry, 0, limit)
	for rows.Next() {
		var e AuditEntry
		if err := rows.Scan(&e.ID, &e.Action, &e.TargetType, &e.TargetID, &e.Detail, &e.IPAddress, &e.CreatedAt); err != nil {
			return nil, 0, err
		}
		entries = append(entries, e)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	var total int
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FROM audit_logs WHERE ($1 = '' OR action = $1)`, action).Scan(&total); err != nil {
		return nil, 0, err
	}
	return entries, total, nil
}
