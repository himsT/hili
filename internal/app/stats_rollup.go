package app

import (
	"context"
	"time"
)

// RollupVideoStats writes completed days into video_stats_daily. It never
// touches today, so the live query and the rollup never fight over the same
// day.
func (a *App) RollupVideoStats(ctx context.Context, days int) (int64, error) {
	if days < 1 || days > 90 {
		days = 30
	}
	tag, err := a.DB.Admin.Exec(ctx,
		`WITH ev AS (
		     SELECT video_id, created_at::date AS day,
		            count(*) FILTER (WHERE event_type = 'watch') AS views,
		            count(*) FILTER (WHERE event_type = 'like') AS likes,
		            count(*) FILTER (WHERE event_type = 'favorite') AS favorites,
		            count(*) FILTER (WHERE event_type = 'coin') AS coins,
		            count(*) FILTER (WHERE event_type = 'share') AS shares
		     FROM profile_events
		     WHERE video_id IS NOT NULL
		       AND created_at >= current_date - $1::int AND created_at < current_date
		     GROUP BY video_id, created_at::date
		 ), cm AS (
		     SELECT video_id, created_at::date AS day, count(*) AS comments
		     FROM profile_comments
		     WHERE deleted_at IS NULL
		       AND created_at >= current_date - $1::int AND created_at < current_date
		     GROUP BY video_id, created_at::date
		 ), keys AS (
		     SELECT video_id, day FROM ev
		     UNION
		     SELECT video_id, day FROM cm
		 )
		 INSERT INTO video_stats_daily (video_id, day, views, likes, comments, favorites, coins, shares)
		 SELECT k.video_id, k.day,
		        coalesce(ev.views, 0), coalesce(ev.likes, 0), coalesce(cm.comments, 0),
		        coalesce(ev.favorites, 0), coalesce(ev.coins, 0), coalesce(ev.shares, 0)
		 FROM keys k
		 LEFT JOIN ev ON ev.video_id = k.video_id AND ev.day = k.day
		 LEFT JOIN cm ON cm.video_id = k.video_id AND cm.day = k.day
		 ON CONFLICT (video_id, day) DO UPDATE SET
		     views = EXCLUDED.views,
		     likes = EXCLUDED.likes,
		     comments = EXCLUDED.comments,
		     favorites = EXCLUDED.favorites,
		     coins = EXCLUDED.coins,
		     shares = EXCLUDED.shares`, days)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// StartStatsRollup runs a first pass at startup and then every six hours.
func (a *App) StartStatsRollup(ctx context.Context) {
	go func() {
		_, _ = a.RollupVideoStats(ctx, 30)
		timer := time.NewTicker(6 * time.Hour)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				_, _ = a.RollupVideoStats(ctx, 30)
			}
		}
	}()
}
