package app

import (
	"context"
	"fmt"

	"github.com/google/uuid"
)

const (
	recommendationHalfLifeDays = 14
	recommendationEventWindow  = "180 days"
)

// affinityCTE builds the per-profile positive affinity table used by the home
// feed and related videos. Events decay with a 14-day half-life, and the
// profile parameter must be a positional placeholder such as "$6".
//
// The CTE reads profile_events inside the caller's RLS-scoped transaction; an
// anonymous profile passes NULL and every affinity becomes zero. Negative
// "not interested" weights remain in profile_interest_weights so clearing
// those records never erases positive interaction history.
func affinityCTE(profileParam string) string {
	return fmt.Sprintf(`WITH affinity_events AS (
		SELECT e.event_type, e.created_at, v.uploader_uid,
		       coalesce(v.source_platform, '') AS platform, v.content_type,
		       power(0.5, greatest(0, extract(epoch FROM (now() - e.created_at)) / 86400.0 / %d.0)) AS decay
		FROM profile_events e
		JOIN videos v ON v.id = e.video_id
		WHERE e.profile_id = %s::uuid
		  AND v.deleted_at IS NULL
		  AND e.created_at > now() - interval '%s'
		  AND e.event_type IN ('like', 'favorite', 'coin', 'share', 'comment', 'watch')
	), event_scores AS (
		SELECT uploader_uid, platform, content_type,
		       CASE event_type
		           WHEN 'favorite' THEN 8.0
		           WHEN 'like' THEN 6.0
		           WHEN 'coin' THEN 5.0
		           WHEN 'share' THEN 4.0
		           WHEN 'comment' THEN 4.0
		           ELSE 1.0
		       END * decay AS score
		FROM affinity_events
	), author_affinity AS (
		SELECT uploader_uid, sum(score) AS score
		FROM event_scores GROUP BY uploader_uid
	), platform_affinity AS (
		SELECT platform, sum(score) AS score
		FROM event_scores WHERE platform <> '' GROUP BY platform
	), content_affinity AS (
		SELECT content_type, sum(score) AS score
		FROM event_scores GROUP BY content_type
	) `, recommendationHalfLifeDays, profileParam, recommendationEventWindow)
}

// RelatedVideos ranks other public videos near the current one. Similarity
// (same author, source platform and content type) is blended with the signed-in
// profile's positive affinity and negative weights, while the blacklist still
// applies to every viewer. The current video is always excluded.
func (a *App) RelatedVideos(ctx context.Context, videoID int64, limit int, bl Blacklist, profileID *uuid.UUID) ([]FeedVideo, error) {
	if limit < 1 || limit > 12 {
		limit = 4
	}
	var uploaderUID int64
	var platform, contentType string
	err := a.q(ctx).QueryRow(ctx,
		`SELECT uploader_uid, coalesce(source_platform, ''), content_type
		 FROM videos
		 WHERE id = $1 AND deleted_at IS NULL AND visibility = 'public'
		   AND (publish_at IS NULL OR publish_at <= now())`, videoID).
		Scan(&uploaderUID, &platform, &contentType)
	if isNoRows(err) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	users, keywords := bl.lists()
	domains := bl.domainList()
	query := affinityCTE("$6") + `
		SELECT v.id, v.content_type, v.title, v.cover_url, v.description, v.author_name, v.source_platform,
		       coalesce(v.duration_seconds, 0),
		       coalesce(nullif(s.source_stats->>'view','')::bigint, 0) + coalesce(ls.views, 0) AS views,
		       v.created_at
		FROM videos v
		JOIN accounts up ON up.uid = v.uploader_uid
		LEFT JOIN source_snapshots s ON s.video_id = v.id
		LEFT JOIN LATERAL video_local_stats(v.id) ls ON true
		LEFT JOIN author_affinity aa ON aa.uploader_uid = v.uploader_uid
		LEFT JOIN platform_affinity pa ON pa.platform = coalesce(v.source_platform, '')
		LEFT JOIN content_affinity ca ON ca.content_type = v.content_type
		LEFT JOIN LATERAL (
		    SELECT coalesce(sum(w.weight), 0) AS weight
		    FROM profile_interest_weights w
		    WHERE w.profile_id = $6::uuid AND (
		      (w.dimension = 'video' AND w.value = v.id::text)
		      OR (w.dimension = 'author' AND w.value = v.uploader_uid::text)
		      OR (w.dimension = 'platform' AND v.source_platform IS NOT NULL
		          AND w.value = v.source_platform)
		      OR (w.dimension = 'content_type' AND w.value = v.content_type)
		    )
		) iw ON true
		WHERE v.deleted_at IS NULL AND v.visibility = 'public'
		  AND v.content_type IN ('video', 'text', 'image_text')
		  AND (v.publish_at IS NULL OR v.publish_at <= now())
		  AND v.id <> $1
		  AND (cardinality($7::text[]) = 0 OR NOT (lower(up.username) = ANY($7)))
		  AND (cardinality($8::text[]) = 0 OR NOT EXISTS (
		      SELECT 1 FROM unnest($8::text[]) kw
		      WHERE position(kw in lower(v.title)) > 0
		         OR position(kw in lower(coalesce(v.description,''))) > 0
		  ))
		  AND (cardinality($9::text[]) = 0 OR v.source_url IS NULL OR NOT (
		      lower(split_part(split_part(v.source_url, '://', 2), '/', 1)) = ANY($9)
		  ))
		ORDER BY (
		    CASE WHEN v.uploader_uid = $3 THEN 12.0 ELSE 0.0 END
		    + CASE WHEN $4 <> '' AND coalesce(v.source_platform, '') = $4 THEN 5.0 ELSE 0.0 END
		    + CASE WHEN v.content_type = $5 THEN 2.5 ELSE 0.0 END
		    + LEAST(coalesce(aa.score, 0), 30.0)
		    + LEAST(coalesce(pa.score, 0), 20.0) * 0.35
		    + LEAST(coalesce(ca.score, 0), 20.0) * 0.25
		    + CASE WHEN $6::uuid IS NOT NULL AND EXISTS (
		        SELECT 1 FROM follows f
		        WHERE f.follower_profile_id = $6::uuid AND f.target_uid = v.uploader_uid
		      ) THEN 10.0 ELSE 0.0 END
		    + coalesce(iw.weight, 0)
		    + CASE WHEN $6::uuid IS NOT NULL AND EXISTS (
		        SELECT 1 FROM watch_progress wp
		        WHERE wp.profile_id = $6::uuid AND wp.video_id = v.id
		      ) THEN -6.0 ELSE 0.0 END
		    + LEAST(6.0, LN(1.0 + (
		        coalesce(ls.likes, 0) * 3.0 + coalesce(ls.comments, 0) * 5.0
		        + coalesce(ls.favorites, 0) * 4.0 + coalesce(ls.coins, 0) * 3.0
		        + coalesce(ls.shares, 0) * 2.0 + coalesce(ls.views, 0) * 0.1
		      )::float8) * 0.8)
		  ) DESC,
		  v.created_at DESC, v.id DESC
		LIMIT $2`
	rows, err := a.q(ctx).Query(ctx, query, videoID, limit, uploaderUID, platform, contentType, profileID, users, keywords, domains)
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
