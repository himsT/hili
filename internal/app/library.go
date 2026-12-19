package app

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
)

type LibraryItem struct {
	FeedVideo
	SavedAt time.Time `json:"saved_at"`
	GroupID *int64    `json:"group_id"`
}

// Library lists the viewer's favourites or likes. profile_events is RLS-scoped
// to the current profile, so this runs inside the request transaction.
func (a *App) Library(ctx context.Context, profileID uuid.UUID, kind string, limit, offset int) ([]LibraryItem, int, error) {
	return a.LibraryFiltered(ctx, profileID, kind, nil, false, limit, offset)
}

// LibraryFiltered can restrict favourites to one group or to ungrouped items.
func (a *App) LibraryFiltered(ctx context.Context, profileID uuid.UUID, kind string,
	groupID *int64, ungrouped bool, limit, offset int) ([]LibraryItem, int, error) {
	return a.LibraryFilteredQuery(ctx, profileID, kind, groupID, ungrouped, "", limit, offset)
}

// LibraryFilteredQuery adds literal title/author/description search on top of
// the group filter. Matching uses the same escaped ILIKE rules as the feed.
func (a *App) LibraryFilteredQuery(ctx context.Context, profileID uuid.UUID, kind string,
	groupID *int64, ungrouped bool, query string, limit, offset int) ([]LibraryItem, int, error) {
	if kind != "favorite" && kind != "like" {
		return nil, 0, Invalid("不支持的收藏类型")
	}
	query = strings.TrimSpace(query)
	pattern := "%" + escapeLike(query) + "%"
	if limit < 1 || limit > 48 {
		limit = 24
	}
	if offset < 0 {
		offset = 0
	}
	q := a.q(ctx)

	rows, err := q.Query(ctx,
		`SELECT v.id, v.content_type, v.title, v.cover_url, v.description, v.author_name, v.source_platform,
		        coalesce(v.duration_seconds, 0),
		        coalesce(nullif(s.source_stats->>'view','')::bigint, 0) + coalesce(ls.views, 0),
		        v.created_at, e.created_at, e.group_id
		 FROM profile_events e
		 JOIN videos v ON v.id = e.video_id
		 LEFT JOIN source_snapshots s ON s.video_id = v.id
		 LEFT JOIN LATERAL video_local_stats(v.id) ls ON true
		 WHERE e.profile_id = $1 AND e.event_type = $2
		   AND v.deleted_at IS NULL AND v.visibility = 'public'
		   AND (v.publish_at IS NULL OR v.publish_at <= now())
		   AND (($5::boolean AND e.group_id IS NULL)
		        OR (NOT $5::boolean AND ($6::bigint IS NULL OR e.group_id = $6)))
		   AND ($7 = '' OR v.title ILIKE $8 ESCAPE '\'
		        OR coalesce(v.author_name, '') ILIKE $8 ESCAPE '\'
		        OR coalesce(v.description, '') ILIKE $8 ESCAPE '\')
		 ORDER BY e.created_at DESC, e.id DESC
		 LIMIT $3 OFFSET $4`, profileID, kind, limit, offset, ungrouped, groupID, query, pattern)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]LibraryItem, 0, limit)
	for rows.Next() {
		var item LibraryItem
		if err := rows.Scan(&item.ID, &item.ContentType, &item.Title, &item.CoverURL,
			&item.Description, &item.AuthorName, &item.SourcePlatform,
			&item.DurationSeconds, &item.Views, &item.CreatedAt, &item.SavedAt, &item.GroupID); err != nil {
			return nil, 0, err
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	var total int
	if err := q.QueryRow(ctx,
		`SELECT count(*) FROM profile_events e
		 JOIN videos v ON v.id = e.video_id
		 WHERE e.profile_id = $1 AND e.event_type = $2
		   AND v.deleted_at IS NULL AND v.visibility = 'public'
		   AND (v.publish_at IS NULL OR v.publish_at <= now())
		   AND (($3::boolean AND e.group_id IS NULL)
		        OR (NOT $3::boolean AND ($4::bigint IS NULL OR e.group_id = $4)))
		   AND ($5 = '' OR v.title ILIKE $6 ESCAPE '\'
		        OR coalesce(v.author_name, '') ILIKE $6 ESCAPE '\'
		        OR coalesce(v.description, '') ILIKE $6 ESCAPE '\')`,
		profileID, kind, ungrouped, groupID, query, pattern).Scan(&total); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}
