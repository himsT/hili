package app

import (
	"context"
	"time"
)

type SitemapEntry struct {
	ID        int64
	UpdatedAt time.Time
}

func (a *App) SitemapEntries(ctx context.Context, limit int) ([]SitemapEntry, error) {
	if limit < 1 || limit > 1000 {
		limit = 500
	}
	rows, err := a.DB.App.Query(ctx,
		`SELECT id, updated_at FROM videos
		 WHERE deleted_at IS NULL AND visibility = 'public'
		   AND (publish_at IS NULL OR publish_at <= now())
		 ORDER BY created_at DESC, id DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SitemapEntry, 0, limit)
	for rows.Next() {
		var item SitemapEntry
		if err := rows.Scan(&item.ID, &item.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
