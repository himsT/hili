package app

import (
	"context"
	"time"
)

type FeedVideo struct {
	ID              int64     `json:"id"`
	ContentType     string    `json:"content_type"`
	Title           string    `json:"title"`
	CoverURL        *string   `json:"cover_url"`
	Description     *string   `json:"description"`
	AuthorName      *string   `json:"author_name"`
	SourcePlatform  *string   `json:"source_platform"`
	DurationSeconds float64   `json:"duration_seconds"`
	Views           int64     `json:"views"`
	CreatedAt       time.Time `json:"created_at"`
}

func (a *App) PublicFeed(ctx context.Context, limit int, query string) ([]FeedVideo, error) {
	return a.publicVideos(ctx, limit, query, 0)
}

func (a *App) publicVideos(ctx context.Context, limit int, query string, uploaderUID int64) ([]FeedVideo, error) {
	if limit < 1 || limit > 48 {
		limit = 24
	}
	rows, err := a.q(ctx).Query(ctx,
		`SELECT v.id, v.content_type, v.title, v.cover_url, v.description, v.author_name, v.source_platform,
		        coalesce(v.duration_seconds, 0),
		        coalesce(nullif(s.source_stats->>'view','')::bigint, 0) + coalesce(ls.views, 0) AS views,
		        v.created_at
		 FROM videos v
		 LEFT JOIN source_snapshots s ON s.video_id = v.id
		 LEFT JOIN LATERAL video_local_stats(v.id) ls ON true
		 WHERE v.deleted_at IS NULL AND v.visibility = 'public'
		   AND v.content_type IN ('video', 'text', 'image_text')
		   AND (v.publish_at IS NULL OR v.publish_at <= now())
		   AND ($3 = 0 OR v.uploader_uid = $3)
		   AND ($2 = '' OR v.title ILIKE '%' || $2 || '%'
		        OR coalesce(v.author_name,'') ILIKE '%' || $2 || '%'
		        OR coalesce(v.description,'') ILIKE '%' || $2 || '%')
		 ORDER BY v.created_at DESC
		 LIMIT $1`, limit, query, uploaderUID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]FeedVideo, 0, limit)
	for rows.Next() {
		var v FeedVideo
		if err := rows.Scan(&v.ID, &v.ContentType, &v.Title, &v.CoverURL, &v.Description, &v.AuthorName,
			&v.SourcePlatform, &v.DurationSeconds, &v.Views, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
