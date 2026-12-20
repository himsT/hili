package app

import (
	"context"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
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

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// escapeLike keeps user search text literal in ILIKE patterns, including
// when query contains %, _ or a backslash.
const maxSearchQueryRunes = 100

func clipSearchQuery(value string) string {
	value = strings.TrimSpace(value)
	if utf8.RuneCountInString(value) <= maxSearchQueryRunes {
		return value
	}
	return string([]rune(value)[:maxSearchQueryRunes])
}

func escapeLike(value string) string {
	return likeEscaper.Replace(value)
}

// normalizeSearchTSQuery turns punctuation such as '-' or '%' into spaces so
// the same term can still match the tsvector index when the raw ILIKE pattern
// does not. Chinese characters are unicode letters and stay in one token;
// word segmentation still depends on the installed text-search dictionary.
func normalizeSearchTSQuery(value string) string {
	var b strings.Builder
	b.Grow(len(value))
	space := false
	for _, r := range value {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			space = false
			continue
		}
		if !space {
			b.WriteByte(' ')
			space = true
		}
	}
	return strings.TrimSpace(b.String())
}

func (a *App) PublicFeed(ctx context.Context, limit int, query string) ([]FeedVideo, error) {
	return a.PublicFeedPage(ctx, limit, 0, query, "", Blacklist{}, nil)
}

// PublicFeedFiltered applies the viewer's blacklist to the home feed and
// search results. Spaces stay unfiltered: they show what the owner published.
func (a *App) PublicFeedFiltered(ctx context.Context, limit int, query string, bl Blacklist) ([]FeedVideo, error) {
	return a.PublicFeedPage(ctx, limit, 0, query, "", bl, nil)
}

// PublicFeedFor lowers videos the profile marked as not interested: the exact
// video first, then the same author, then the same source platform. Nothing is
// hidden; the caller passes nil when personalization is off or the visitor is
// not signed in.
func (a *App) PublicFeedFor(ctx context.Context, limit int, query string, bl Blacklist, profileID *uuid.UUID) ([]FeedVideo, error) {
	return a.PublicFeedPage(ctx, limit, 0, query, "", bl, profileID)
}

// PublicFeedPage adds an offset for the home feed and search results.
func (a *App) PublicFeedPage(ctx context.Context, limit, offset int, query, contentType string, bl Blacklist, profileID *uuid.UUID) ([]FeedVideo, error) {
	return a.PublicFeedPageTag(ctx, limit, offset, query, contentType, "", bl, profileID)
}

// PublicFeedPageTag adds a tag filter on top of the personalized feed.
func (a *App) PublicFeedPageTag(ctx context.Context, limit, offset int, query, contentType, tag string, bl Blacklist, profileID *uuid.UUID) ([]FeedVideo, error) {
	return a.publicVideos(ctx, limit, offset, query, contentType, tag, 0, bl, profileID, false)
}

// PublicFeedPopular is the fallback when a viewer turns personalization off:
// interactions decide the order instead of publish time.
func (a *App) PublicFeedPopular(ctx context.Context, limit, offset int, query, contentType string, bl Blacklist) ([]FeedVideo, error) {
	return a.PublicFeedPopularTag(ctx, limit, offset, query, contentType, "", bl)
}

// PublicFeedPopularTag keeps the tag filter in the non-personalized fallback.
func (a *App) PublicFeedPopularTag(ctx context.Context, limit, offset int, query, contentType, tag string, bl Blacklist) ([]FeedVideo, error) {
	return a.publicVideos(ctx, limit, offset, query, contentType, tag, 0, bl, nil, true)
}

type Suggestion struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
}

func (a *App) Suggestions(ctx context.Context, query string, limit int) ([]Suggestion, error) {
	return a.SuggestionsFiltered(ctx, query, limit, Blacklist{})
}

// SuggestionsFiltered applies the same viewer blacklist as the search results
// so blocked authors, keywords and source domains do not leak through titles.
func (a *App) SuggestionsFiltered(ctx context.Context, query string, limit int, bl Blacklist) ([]Suggestion, error) {
	query = clipSearchQuery(query)
	if query == "" {
		return []Suggestion{}, nil
	}
	if limit < 1 || limit > 10 {
		limit = 6
	}
	users, keywords := bl.lists()
	domains := bl.domainList()
	contains := "%" + escapeLike(query) + "%"
	prefix := escapeLike(query) + "%"
	rows, err := a.q(ctx).Query(ctx,
		`SELECT v.id, v.title FROM videos v
		 JOIN accounts up ON up.uid = v.uploader_uid
		 LEFT JOIN source_snapshots s ON s.video_id = v.id
		 WHERE v.deleted_at IS NULL AND v.visibility = 'public'
		   AND (v.publish_at IS NULL OR v.publish_at <= now())
		   AND (cardinality($4::text[]) = 0 OR NOT (lower(up.username) = ANY($4)))
		   AND (cardinality($5::text[]) = 0 OR NOT EXISTS (
		       SELECT 1 FROM unnest($5::text[]) kw
		       WHERE position(kw in lower(v.title)) > 0
		          OR position(kw in lower(coalesce(v.description,''))) > 0
		   ))
		   AND (cardinality($6::text[]) = 0 OR v.source_url IS NULL OR NOT (
		       lower(split_part(split_part(v.source_url, '://', 2), '/', 1)) = ANY($6)
		   ))
		   AND v.title ILIKE $1 ESCAPE '\'
		 ORDER BY CASE WHEN v.title ILIKE $2 ESCAPE '\' THEN 0 ELSE 1 END,
		          v.created_at DESC, v.id DESC
		 LIMIT $3`, contains, prefix, limit, users, keywords, domains)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Suggestion, 0, limit)
	for rows.Next() {
		var item Suggestion
		if err := rows.Scan(&item.ID, &item.Title); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (a *App) publicVideos(ctx context.Context, limit, offset int, query, contentType, tag string, uploaderUID int64, bl Blacklist, profileID *uuid.UUID, popular bool) ([]FeedVideo, error) {
	query = clipSearchQuery(query)
	if limit < 1 || limit > 48 {
		limit = 24
	}
	if offset < 0 {
		offset = 0
	}
	users, keywords := bl.lists()
	domains := bl.domainList()
	contains := "%" + escapeLike(query) + "%"
	prefix := escapeLike(query) + "%"
	tsQuery := normalizeSearchTSQuery(query)
	sqlText := affinityCTE("$6") + `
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
		  AND ($3 = 0 OR v.uploader_uid = $3)
		  AND (cardinality($4::text[]) = 0 OR NOT (lower(up.username) = ANY($4)))
		  AND (cardinality($5::text[]) = 0 OR NOT EXISTS (
		      SELECT 1 FROM unnest($5::text[]) kw
		      WHERE position(kw in lower(v.title)) > 0
		         OR position(kw in lower(coalesce(v.description,''))) > 0
		  ))
		  AND (cardinality($9::text[]) = 0 OR v.source_url IS NULL OR NOT (
		      lower(split_part(split_part(v.source_url, '://', 2), '/', 1)) = ANY($9)
		  ))
		  AND ($10 = '' OR v.content_type = $10)
		  AND ($13 = '' OR $13 = ANY(v.tags))
		  AND ($2 = '' OR v.title ILIKE $11 ESCAPE '\'
		       OR coalesce(v.author_name,'') ILIKE $11 ESCAPE '\'
		       OR coalesce(v.description,'') ILIKE $11 ESCAPE '\'
		       OR ($14 <> '' AND v.search_vec @@ plainto_tsquery('simple', $14)))
		ORDER BY
		  CASE WHEN $2 <> '' THEN
		    CASE WHEN lower(v.title) = lower($2) THEN 0
		         WHEN v.title ILIKE $12 ESCAPE '\' THEN 1
		         WHEN v.title ILIKE $11 ESCAPE '\' THEN 2
		         WHEN coalesce(v.author_name, '') ILIKE $11 ESCAPE '\' THEN 3
		         ELSE 4 END
		  ELSE 0 END ASC,
		  CASE WHEN $2 <> '' THEN
		    ts_rank_cd(v.search_vec, plainto_tsquery('simple', $14))
		  ELSE 0.0 END DESC,
		  CASE WHEN $2 = '' AND $8::boolean THEN
		    coalesce(ls.likes, 0) * 3.0 + coalesce(ls.comments, 0) * 5.0
		      + coalesce(ls.favorites, 0) * 4.0 + coalesce(ls.coins, 0) * 3.0
		      + coalesce(ls.shares, 0) * 2.0 + coalesce(ls.views, 0) * 0.1
		  ELSE 0.0 END DESC,
		  CASE WHEN $2 = '' AND NOT $8::boolean THEN
		    coalesce(iw.weight, 0)
		    + CASE WHEN $6::uuid IS NULL THEN 0.0 ELSE
		        LEAST(coalesce(aa.score, 0), 30.0)
		        + LEAST(coalesce(pa.score, 0), 20.0) * 0.35
		        + LEAST(coalesce(ca.score, 0), 20.0) * 0.25
		        + CASE WHEN EXISTS (
		            SELECT 1 FROM follows f
		            WHERE f.follower_profile_id = $6::uuid AND f.target_uid = v.uploader_uid
		          ) THEN 10.0 ELSE 0.0 END
		        - CASE WHEN EXISTS (
		            SELECT 1 FROM watch_progress wp
		            WHERE wp.profile_id = $6::uuid AND wp.video_id = v.id
		          ) THEN 6.0 ELSE 0.0 END
		        + LEAST(6.0, LN(1.0 + (
		            coalesce(ls.likes, 0) * 3.0 + coalesce(ls.comments, 0) * 5.0
		            + coalesce(ls.favorites, 0) * 4.0 + coalesce(ls.coins, 0) * 3.0
		            + coalesce(ls.shares, 0) * 2.0 + coalesce(ls.views, 0) * 0.1
		          )::float8) * 0.8)
		      END
		  ELSE 0.0 END DESC,
		  v.created_at DESC, v.id DESC
		LIMIT $1 OFFSET $7`
	rows, err := a.q(ctx).Query(ctx, sqlText, limit, query, uploaderUID, users, keywords, profileID, offset, popular, domains, contentType, contains, prefix, tag, tsQuery)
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
