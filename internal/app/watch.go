package app

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type ContinueItem struct {
	FeedVideo
	PositionSeconds float64   `json:"position_seconds"`
	Progress        float64   `json:"progress"`
	UpdatedAt       time.Time `json:"updated_at"`
}

func (a *App) SaveWatchProgress(ctx context.Context, accountID int64, profileID uuid.UUID, videoID int64, position, duration float64) error {
	if position < 0 {
		position = 0
	}
	if duration > 0 && position > duration {
		position = duration
	}
	if duration < 0 {
		duration = 0
	}
	if position > 86400*12 {
		position = 86400 * 12
	}

	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if err := a.ensurePublicVideo(ctx, tx, videoID); err != nil {
		return err
	}
	var isVideo bool
	if err := tx.QueryRow(ctx,
		`SELECT content_type = 'video' FROM videos WHERE id = $1`, videoID).Scan(&isVideo); err != nil {
		return err
	}
	if !isVideo {
		return Invalid("只有视频稿件会记录观看进度")
	}

	tag, err := tx.Exec(ctx,
		`INSERT INTO watch_progress (profile_id, video_id, position_seconds, duration_seconds)
		 VALUES ($1, $2, $3, $4)
		 ON CONFLICT (profile_id, video_id) DO NOTHING`,
		profileID, videoID, position, duration)
	if err != nil {
		return err
	}
	if tag.RowsAffected() > 0 {
		// One view event per profile and video keeps the count meaningful even
		// though the player reports progress every few seconds.
		if _, err := tx.Exec(ctx,
			`INSERT INTO profile_events (profile_id, video_id, event_type, metadata)
			 VALUES ($1, $2, 'watch', jsonb_build_object('duration', $3::float8))`,
			profileID, videoID, duration); err != nil {
			return err
		}
	} else {
		if _, err := tx.Exec(ctx,
			`UPDATE watch_progress
			 SET position_seconds = $3, duration_seconds = GREATEST(duration_seconds, $4), updated_at = now()
			 WHERE profile_id = $1 AND video_id = $2`,
			profileID, videoID, position, duration); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (a *App) ContinueWatching(ctx context.Context, profileID uuid.UUID, limit int) ([]ContinueItem, error) {
	return a.ContinueWatchingFiltered(ctx, profileID, limit, Blacklist{})
}

// ContinueWatchingFiltered excludes the viewer's blacklisted authors, keywords
// and source domains so the home "continue watching" rail obeys the same
// visibility rules as the feed.
func (a *App) ContinueWatchingFiltered(ctx context.Context, profileID uuid.UUID, limit int, bl Blacklist) ([]ContinueItem, error) {
	if limit < 1 || limit > 24 {
		limit = 12
	}
	users, keywords := bl.lists()
	domains := bl.domainList()
	rows, err := a.q(ctx).Query(ctx,
		`SELECT v.id, v.content_type, v.title, v.cover_url, v.description, v.author_name, v.source_platform,
		        coalesce(v.duration_seconds, 0),
		        coalesce(nullif(s.source_stats->>'view','')::bigint, 0) + coalesce(ls.views, 0),
		        w.position_seconds, w.updated_at
		 FROM watch_progress w
		 JOIN videos v ON v.id = w.video_id
		 JOIN accounts up ON up.uid = v.uploader_uid
		 LEFT JOIN source_snapshots s ON s.video_id = v.id
		 LEFT JOIN LATERAL video_local_stats(v.id) ls ON true
		 WHERE w.profile_id = $1
		   AND v.deleted_at IS NULL AND v.visibility = 'public'
		   AND v.content_type = 'video'
		   AND (v.publish_at IS NULL OR v.publish_at <= now())
		   AND w.position_seconds > 5
		   AND (w.duration_seconds = 0 OR w.position_seconds < w.duration_seconds * 0.95)
		   AND (cardinality($3::text[]) = 0 OR NOT (lower(up.username) = ANY($3)))
		   AND (cardinality($4::text[]) = 0 OR NOT EXISTS (
		       SELECT 1 FROM unnest($4::text[]) kw
		       WHERE position(kw in lower(v.title)) > 0
		          OR position(kw in lower(coalesce(v.description,''))) > 0
		   ))
		   AND (cardinality($5::text[]) = 0 OR v.source_url IS NULL OR NOT (
		       lower(split_part(split_part(v.source_url, '://', 2), '/', 1)) = ANY($5)
		   ))
		 ORDER BY w.updated_at DESC, w.video_id DESC
		 LIMIT $2`, profileID, limit, users, keywords, domains)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]ContinueItem, 0, limit)
	for rows.Next() {
		var it ContinueItem
		if err := rows.Scan(&it.ID, &it.ContentType, &it.Title, &it.CoverURL, &it.Description,
			&it.AuthorName, &it.SourcePlatform, &it.DurationSeconds, &it.Views,
			&it.PositionSeconds, &it.UpdatedAt); err != nil {
			return nil, err
		}
		if it.DurationSeconds > 0 {
			it.Progress = it.PositionSeconds / it.DurationSeconds
		}
		out = append(out, it)
	}
	return out, rows.Err()
}
