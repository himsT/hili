package app

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

type Danmaku struct {
	ID        int64     `json:"id"`
	Time      float64   `json:"time_seconds"`
	Content   string    `json:"content"`
	Color     string    `json:"color"`
	Mode      string    `json:"mode"`
	CreatedAt time.Time `json:"created_at"`
}

var danmakuColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func (a *App) Danmaku(ctx context.Context, videoID int64) ([]Danmaku, error) {
	q := a.q(ctx)
	if err := a.ensurePublicVideo(ctx, q, videoID); err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx,
		`SELECT id, time_seconds, content, color, mode, created_at
		 FROM danmaku WHERE video_id = $1
		 ORDER BY time_seconds ASC
		 LIMIT 3000`, videoID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Danmaku, 0, 64)
	for rows.Next() {
		var d Danmaku
		if err := rows.Scan(&d.ID, &d.Time, &d.Content, &d.Color, &d.Mode, &d.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (a *App) SendDanmaku(ctx context.Context, accountID int64, profileID uuid.UUID, videoID int64, timeSeconds float64, content, color, mode, ip string) (*Danmaku, error) {
	content = strings.TrimSpace(content)
	if n := len([]rune(content)); n < 1 || n > 100 {
		return nil, Invalid("danmaku must be 1 to 100 characters")
	}
	if color == "" {
		color = "#ffffff"
	}
	if !danmakuColor.MatchString(color) {
		return nil, Invalid("color must be #rrggbb")
	}
	if mode == "" {
		mode = "scroll"
	}
	if mode != "scroll" && mode != "top" && mode != "bottom" {
		return nil, Invalid("unknown danmaku mode")
	}
	if timeSeconds < 0 || timeSeconds > 86400 {
		return nil, Invalid("time is out of range")
	}

	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if err := a.ensurePublicVideo(ctx, tx, videoID); err != nil {
		return nil, err
	}
	var d Danmaku
	if err := tx.QueryRow(ctx,
		`INSERT INTO danmaku (profile_id, video_id, time_seconds, content, color, mode)
		 VALUES ($1, $2, $3, $4, $5, $6)
		 RETURNING id, time_seconds, content, color, mode, created_at`,
		profileID, videoID, timeSeconds, content, color, mode).
		Scan(&d.ID, &d.Time, &d.Content, &d.Color, &d.Mode, &d.CreatedAt); err != nil {
		return nil, err
	}
	if err := a.LogTx(ctx, tx, accountID, profileID, "danmaku.send", "video", videoID,
		map[string]any{"time": timeSeconds, "mode": mode}, ip); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &d, nil
}
