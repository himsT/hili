package app

import (
	"context"
	"sort"
	"sync"
	"time"
)

// RankItem is one row on the heat board. LocalHeat only counts interactions on
// this site; TotalHeat adds the source platform's counters.
type RankItem struct {
	FeedVideo
	Stats     LocalStats `json:"stats"`
	LocalHeat float64    `json:"local_heat"`
	TotalHeat float64    `json:"total_heat"`
}

type HeatWeights struct {
	Like     float64
	Comment  float64
	Favorite float64
	Coin     float64
	Share    float64
	View     float64
}

type rankCache struct {
	mu       sync.Mutex
	local    []RankItem
	total    []RankItem
	halfLife float64
	loadedAt time.Time
	ttl      time.Duration
}

func newRankCache(ttl time.Duration) *rankCache { return &rankCache{ttl: ttl} }

func defaultHeatWeights() HeatWeights {
	return HeatWeights{Like: 3, Comment: 5, Favorite: 4, Coin: 3, Share: 2, View: 0.1}
}

func (a *App) heatConfig(ctx context.Context) (HeatWeights, float64) {
	weights := defaultHeatWeights()
	var raw map[string]float64
	if err := a.SiteSetting(ctx, "heat_weights", &raw); err == nil {
		set := func(dst *float64, key string) {
			if v, ok := raw[key]; ok && v >= 0 {
				*dst = v
			}
		}
		set(&weights.Like, "like")
		set(&weights.Comment, "comment")
		set(&weights.Favorite, "favorite")
		set(&weights.Coin, "coin")
		set(&weights.Share, "share")
		set(&weights.View, "view")
	}

	halfLife := 7.0
	var days float64
	if err := a.SiteSetting(ctx, "heat_half_life_days", &days); err == nil && days > 0 {
		halfLife = days
	}
	return weights, halfLife
}

// RankBoards returns both boards from one snapshot. Results are cached for a
// minute: the query touches every public video and the numbers do not need to
// be fresher than that.
func (a *App) RankBoards(ctx context.Context, limit int) ([]RankItem, []RankItem, float64, error) {
	if limit < 1 || limit > 100 {
		limit = 50
	}

	a.rank.mu.Lock()
	defer a.rank.mu.Unlock()

	if len(a.rank.local) >= limit && time.Since(a.rank.loadedAt) < a.rank.ttl {
		return append([]RankItem(nil), a.rank.local[:limit]...),
			append([]RankItem(nil), a.rank.total[:limit]...), a.rank.halfLife, nil
	}

	weights, halfLife := a.heatConfig(ctx)
	rows, err := a.DB.App.Query(ctx,
		`WITH stats AS (
		    SELECT v.id, v.content_type, v.title, v.cover_url, v.description, v.author_name,
		           v.source_platform, coalesce(v.duration_seconds, 0) AS duration_seconds, v.created_at,
		           coalesce(ls.likes, 0) AS likes,
		           coalesce(ls.comments, 0) AS comments,
		           coalesce(ls.favorites, 0) AS favorites,
		           coalesce(ls.coins, 0) AS coins,
		           coalesce(ls.shares, 0) AS shares,
		           coalesce(ls.views, 0) AS views,
		           coalesce(nullif(s.source_stats->>'like', '')::bigint, 0) AS src_like,
		           coalesce(nullif(s.source_stats->>'comment', '')::bigint, 0) AS src_comment,
		           coalesce(nullif(s.source_stats->>'favorite', '')::bigint, 0) AS src_favorite,
		           coalesce(nullif(s.source_stats->>'coin', '')::bigint, 0) AS src_coin,
		           coalesce(nullif(s.source_stats->>'share', '')::bigint, 0) AS src_share,
		           coalesce(nullif(s.source_stats->>'view', '')::bigint, 0) AS src_view
		    FROM videos v
		    JOIN accounts up ON up.uid = v.uploader_uid
		    LEFT JOIN source_snapshots s ON s.video_id = v.id
		    LEFT JOIN LATERAL video_local_stats(v.id) ls ON true
		    WHERE v.deleted_at IS NULL AND v.visibility = 'public'
		      AND (v.publish_at IS NULL OR v.publish_at <= now())
		), scored AS (
		    SELECT *,
		           (likes*$1::float8 + comments*$2::float8 + favorites*$3::float8 +
		            coins*$4::float8 + shares*$5::float8 + views*$6::float8)
		             * power(0.5, extract(epoch FROM (now() - created_at)) / 86400.0 / $7::float8) AS local_heat,
		           ((likes + src_like)*$1::float8 + (comments + src_comment)*$2::float8 +
		            (favorites + src_favorite)*$3::float8 + (coins + src_coin)*$4::float8 +
		            (shares + src_share)*$5::float8 + (views + src_view)*$6::float8)
		             * power(0.5, extract(epoch FROM (now() - created_at)) / 86400.0 / $7::float8) AS total_heat
		    FROM stats
		)
		SELECT id, content_type, title, cover_url, description, author_name, source_platform,
		       duration_seconds, created_at,
		       likes, comments, favorites, coins, shares, views,
		       local_heat, total_heat
		FROM scored
		ORDER BY greatest(local_heat, total_heat) DESC
		LIMIT 300`,
		weights.Like, weights.Comment, weights.Favorite, weights.Coin, weights.Share, weights.View,
		halfLife)
	if err != nil {
		return nil, nil, 0, err
	}
	defer rows.Close()

	all := make([]RankItem, 0, 300)
	for rows.Next() {
		var item RankItem
		if err := rows.Scan(&item.ID, &item.ContentType, &item.Title, &item.CoverURL,
			&item.Description, &item.AuthorName, &item.SourcePlatform,
			&item.DurationSeconds, &item.CreatedAt,
			&item.Stats.Likes, &item.Stats.Comments, &item.Stats.Favorites,
			&item.Stats.Coins, &item.Stats.Shares, &item.Stats.Views,
			&item.LocalHeat, &item.TotalHeat); err != nil {
			return nil, nil, 0, err
		}
		all = append(all, item)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, 0, err
	}

	local := append([]RankItem(nil), all...)
	total := append([]RankItem(nil), all...)
	sort.SliceStable(local, func(i, j int) bool {
		if local[i].LocalHeat == local[j].LocalHeat {
			return local[i].CreatedAt.After(local[j].CreatedAt)
		}
		return local[i].LocalHeat > local[j].LocalHeat
	})
	sort.SliceStable(total, func(i, j int) bool {
		if total[i].TotalHeat == total[j].TotalHeat {
			return total[i].CreatedAt.After(total[j].CreatedAt)
		}
		return total[i].TotalHeat > total[j].TotalHeat
	})

	a.rank.local = local
	a.rank.total = total
	a.rank.halfLife = halfLife
	a.rank.loadedAt = time.Now()

	n := limit
	if len(local) < n {
		n = len(local)
	}
	return append([]RankItem(nil), local[:n]...), append([]RankItem(nil), total[:n]...), halfLife, nil
}
