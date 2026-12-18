package app

import (
	"context"
	"time"

	"hili/internal/markdown"
)

type StatDay struct {
	Date      string `json:"date"`
	Views     int64  `json:"views"`
	Likes     int64  `json:"likes"`
	Comments  int64  `json:"comments"`
	Favorites int64  `json:"favorites"`
	Coins     int64  `json:"coins"`
	Shares    int64  `json:"shares"`
}

type StatsVideo struct {
	ID          int64   `json:"id"`
	ContentType string  `json:"content_type"`
	Title       string  `json:"title"`
	CoverURL    *string `json:"cover_url"`
	ImageCount  int     `json:"image_count,omitempty"`
}

type VideoStats struct {
	Video  StatsVideo `json:"video"`
	Totals LocalStats `json:"totals"`
	Days   []StatDay  `json:"days"`
}

// VideoStats returns the uploader's daily series for one video. The daily
// counts come from a definer function because profile_events is RLS-scoped and
// the uploader must not see other people's rows.
func (a *App) VideoStats(ctx context.Context, uploaderUID, videoID int64, days int) (*VideoStats, error) {
	if days < 1 || days > 90 {
		days = 30
	}

	var out VideoStats
	var bodyMD *string
	err := a.DB.App.QueryRow(ctx,
		`SELECT id, content_type, title, cover_url, body_md
		 FROM videos
		 WHERE id = $1 AND uploader_uid = $2 AND deleted_at IS NULL`,
		videoID, uploaderUID).
		Scan(&out.Video.ID, &out.Video.ContentType, &out.Video.Title, &out.Video.CoverURL, &bodyMD)
	if isNoRows(err) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if bodyMD != nil {
		out.Video.ImageCount = markdown.CountImages(markdown.Render(*bodyMD))
	}

	if err := a.DB.App.QueryRow(ctx,
		`SELECT likes, comments, favorites, coins, shares, views FROM video_local_stats($1)`,
		videoID).Scan(&out.Totals.Likes, &out.Totals.Comments, &out.Totals.Favorites,
		&out.Totals.Coins, &out.Totals.Shares, &out.Totals.Views); err != nil {
		return nil, err
	}

	rollup, err := a.DB.App.Query(ctx,
		`SELECT day, views, likes, comments, favorites, coins, shares
		 FROM video_stats_daily
		 WHERE video_id = $1 AND day >= current_date - $2::int AND day < current_date
		 ORDER BY day`, videoID, days)
	if err != nil {
		return nil, err
	}
	rolled := map[string]StatDay{}
	for rollup.Next() {
		var day time.Time
		var item StatDay
		if err := rollup.Scan(&day, &item.Views, &item.Likes, &item.Comments,
			&item.Favorites, &item.Coins, &item.Shares); err != nil {
			rollup.Close()
			return nil, err
		}
		item.Date = day.Format("2006-01-02")
		rolled[item.Date] = item
	}
	err = rollup.Err()
	rollup.Close()
	if err != nil {
		return nil, err
	}

	if len(rolled) == 0 {
		// No completed day has been rolled up yet; fall back to the live scan.
		rows, err := a.DB.App.Query(ctx,
			`SELECT day, views, likes, comments, favorites, coins, shares
			 FROM video_stats_series($1, $2)`, videoID, days)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out.Days = make([]StatDay, 0, days)
		for rows.Next() {
			var day time.Time
			var item StatDay
			if err := rows.Scan(&day, &item.Views, &item.Likes, &item.Comments,
				&item.Favorites, &item.Coins, &item.Shares); err != nil {
				return nil, err
			}
			item.Date = day.Format("2006-01-02")
			out.Days = append(out.Days, item)
		}
		return &out, rows.Err()
	}

	out.Days = make([]StatDay, 0, days)
	today := time.Now().UTC()
	for i := days - 1; i >= 1; i-- {
		date := today.AddDate(0, 0, -i).Format("2006-01-02")
		item := rolled[date]
		item.Date = date
		out.Days = append(out.Days, item)
	}
	todayRow, err := a.DB.App.Query(ctx,
		`SELECT day, views, likes, comments, favorites, coins, shares
		 FROM video_stats_series($1, 1)`, videoID)
	if err != nil {
		return nil, err
	}
	defer todayRow.Close()
	for todayRow.Next() {
		var day time.Time
		var item StatDay
		if err := todayRow.Scan(&day, &item.Views, &item.Likes, &item.Comments,
			&item.Favorites, &item.Coins, &item.Shares); err != nil {
			return nil, err
		}
		item.Date = day.Format("2006-01-02")
		out.Days = append(out.Days, item)
	}
	return &out, todayRow.Err()
}
