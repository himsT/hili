package app

import (
	"context"
	"strconv"
)

type AuditExportRow struct {
	CreatedAt  string
	AccountID  int64
	Action     string
	TargetType string
	TargetID   int64
	IPAddress  string
	Detail     string
}

func (a *App) AuditExport(ctx context.Context, action string, limit int) ([]AuditExportRow, error) {
	if limit < 1 || limit > 10000 {
		limit = 5000
	}
	rows, err := a.DB.Admin.Query(ctx,
		`SELECT created_at::text, account_id, action,
		        coalesce(target_type, ''), coalesce(target_id, 0),
		        coalesce(host(ip_address), ''), detail::text
		 FROM audit_logs
		 WHERE ($1 = '' OR action = $1)
		 ORDER BY created_at DESC, id DESC
		 LIMIT $2`, action, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]AuditExportRow, 0, 128)
	for rows.Next() {
		var item AuditExportRow
		if err := rows.Scan(&item.CreatedAt, &item.AccountID, &item.Action,
			&item.TargetType, &item.TargetID, &item.IPAddress, &item.Detail); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (a *App) AuditExportCSV(ctx context.Context, action string, limit int) ([][]string, error) {
	items, err := a.AuditExport(ctx, action, limit)
	if err != nil {
		return nil, err
	}
	out := make([][]string, 0, len(items)+1)
	out = append(out, []string{"created_at", "account_id", "action", "target_type", "target_id", "ip", "detail"})
	for _, item := range items {
		targetID := ""
		if item.TargetID != 0 {
			targetID = strconv.FormatInt(item.TargetID, 10)
		}
		out = append(out, []string{
			item.CreatedAt,
			strconv.FormatInt(item.AccountID, 10),
			item.Action,
			item.TargetType,
			targetID,
			item.IPAddress,
			item.Detail,
		})
	}
	return out, nil
}
