package app

import (
	"context"

	"github.com/google/uuid"
)

// WatchHistory returns every video with saved progress, including completed
// ones. ContinueWatching stays a filtered subset.
func (a *App) WatchHistory(ctx context.Context, profileID uuid.UUID, limit, offset int) ([]ContinueItem, int, error) {
	if limit < 1 || limit > 48 {
		limit = 24
	}
	if offset < 0 {
		offset = 0
	}
	q := a.q(ctx)
	rows, err := q.Query(ctx,
		`SELECT v.id, v.content_type, v.title, v.cover_url, v.description, v.author_name,
		        v.source_platform, coalesce(v.duration_seconds, 0),
		        coalesce(nullif(s.source_stats->>'view','')::bigint, 0) + coalesce(ls.views, 0),
		        w.position_seconds, w.updated_at
		 FROM watch_progress w
		 JOIN videos v ON v.id = w.video_id
		 LEFT JOIN source_snapshots s ON s.video_id = v.id
		 LEFT JOIN LATERAL video_local_stats(v.id) ls ON true
		 WHERE w.profile_id = $1
		   AND v.deleted_at IS NULL AND v.visibility = 'public'
		   AND (v.publish_at IS NULL OR v.publish_at <= now())
		 ORDER BY w.updated_at DESC, w.video_id DESC
		 LIMIT $2 OFFSET $3`, profileID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]ContinueItem, 0, limit)
	for rows.Next() {
		var item ContinueItem
		if err := rows.Scan(&item.ID, &item.ContentType, &item.Title, &item.CoverURL,
			&item.Description, &item.AuthorName, &item.SourcePlatform,
			&item.DurationSeconds, &item.Views, &item.PositionSeconds, &item.UpdatedAt); err != nil {
			return nil, 0, err
		}
		if item.DurationSeconds > 0 {
			item.Progress = item.PositionSeconds / item.DurationSeconds
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	var total int
	if err := q.QueryRow(ctx,
		`SELECT count(*) FROM watch_progress w
		 JOIN videos v ON v.id = w.video_id
		 WHERE w.profile_id = $1
		   AND v.deleted_at IS NULL AND v.visibility = 'public'
		   AND (v.publish_at IS NULL OR v.publish_at <= now())`, profileID).Scan(&total); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

// RemoveWatchHistory forgets one video's saved position for the current
// profile. Profile events remain so aggregate view statistics stay accurate.
func (a *App) RemoveWatchHistory(ctx context.Context, accountID int64, profileID uuid.UUID, videoID int64, ip string) error {
	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx,
		`DELETE FROM watch_progress WHERE profile_id = $1 AND video_id = $2`,
		profileID, videoID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if err := a.LogTx(ctx, tx, accountID, profileID, "watch.remove", "video", videoID, nil, ip); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ClearWatchHistory removes every saved position for the current profile.
func (a *App) ClearWatchHistory(ctx context.Context, accountID int64, profileID uuid.UUID, ip string) (int64, error) {
	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx,
		`DELETE FROM watch_progress WHERE profile_id = $1`, profileID)
	if err != nil {
		return 0, err
	}
	cleared := tag.RowsAffected()
	if err := a.LogTx(ctx, tx, accountID, profileID, "watch.clear", "profile", 0,
		map[string]any{"cleared": cleared}, ip); err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return cleared, nil
}
