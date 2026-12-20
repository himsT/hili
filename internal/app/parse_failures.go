package app

import (
	"context"
	"net/url"
	"strings"
	"time"
)

type ParseFailure struct {
	Host      string    `json:"host"`
	ErrorCode string    `json:"error_code"`
	Count     int64     `json:"count"`
	LastSeen  time.Time `json:"last_seen"`
}

func (a *App) RecordParseFailure(ctx context.Context, accountID int64, rawURL, code string) error {
	host := "unknown"
	if u, err := url.Parse(rawURL); err == nil && u.Hostname() != "" {
		host = strings.ToLower(u.Hostname())
		if runes := []rune(host); len(runes) > 253 {
			host = string(runes[:253])
		}
	}
	if code == "" {
		code = "parse_failed"
	}
	tx, err := a.DB.BeginAccountTx(ctx, accountID)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx,
		`INSERT INTO parse_failures (account_id, host, error_code) VALUES ($1, $2, $3)`,
		accountID, host, code); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (a *App) AdminParseFailures(ctx context.Context, limit int) ([]ParseFailure, error) {
	if limit < 1 || limit > 100 {
		limit = 50
	}
	rows, err := a.DB.Admin.Query(ctx,
		`SELECT host, error_code, count(*)::bigint, max(created_at)
		 FROM parse_failures
		 GROUP BY host, error_code
		 ORDER BY count(*) DESC, max(created_at) DESC
		 LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ParseFailure, 0, limit)
	for rows.Next() {
		var item ParseFailure
		if err := rows.Scan(&item.Host, &item.ErrorCode, &item.Count, &item.LastSeen); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
