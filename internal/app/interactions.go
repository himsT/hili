package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"hili/internal/database"
)

type queryer interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

func (a *App) q(ctx context.Context) queryer {
	if tx, ok := database.Tx(ctx); ok {
		return tx
	}
	return a.DB.App
}

type ViewerState struct {
	Liked     bool `json:"liked"`
	Favorited bool `json:"favorited"`
	Coins     int  `json:"coins"`
}

type Comment struct {
	ID         int64     `json:"id"`
	ParentID   *int64    `json:"parent_id"`
	Content    string    `json:"content"`
	AuthorUID  int64     `json:"author_uid"`
	AuthorName string    `json:"author_name"`
	IsMine     bool      `json:"is_mine"`
	CreatedAt  time.Time `json:"created_at"`
}

func (a *App) ensurePublicVideo(ctx context.Context, q queryer, videoID int64) error {
	var ok bool
	err := q.QueryRow(ctx,
		`SELECT true FROM videos
		 WHERE id = $1 AND deleted_at IS NULL AND visibility = 'public'
		   AND (publish_at IS NULL OR publish_at <= now())`, videoID).Scan(&ok)
	if isNoRows(err) {
		return ErrNotFound
	}
	return err
}

func (a *App) localStats(ctx context.Context, q queryer, videoID int64) (LocalStats, error) {
	var s LocalStats
	err := q.QueryRow(ctx,
		`SELECT likes, comments, favorites, coins, shares, views
		 FROM video_local_stats($1)`, videoID).
		Scan(&s.Likes, &s.Comments, &s.Favorites, &s.Coins, &s.Shares, &s.Views)
	return s, err
}

// ToggleReaction handles the small set of actions the watch page exposes.
// like and favorite toggle; coin adds one up to two; share appends an event.
func (a *App) ToggleReaction(ctx context.Context, accountID int64, profileID uuid.UUID, videoID int64, kind, ip string) (*LocalStats, bool, error) {
	switch kind {
	case "like", "favorite", "coin", "share":
	default:
		return nil, false, Invalid("unknown reaction")
	}

	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback(ctx)

	if err := a.ensurePublicVideo(ctx, tx, videoID); err != nil {
		return nil, false, err
	}

	active := true
	switch kind {
	case "like", "favorite":
		tag, err := tx.Exec(ctx,
			`DELETE FROM profile_events
			 WHERE profile_id = $1 AND video_id = $2 AND event_type = $3`,
			profileID, videoID, kind)
		if err != nil {
			return nil, false, err
		}
		if tag.RowsAffected() == 0 {
			_, err = tx.Exec(ctx,
				`INSERT INTO profile_events (profile_id, video_id, event_type)
				 VALUES ($1, $2, $3)`, profileID, videoID, kind)
			if err != nil {
				return nil, false, err
			}
		} else {
			active = false
		}
	case "coin":
		var coins int
		if err := tx.QueryRow(ctx,
			`SELECT count(*) FROM profile_events
			 WHERE profile_id = $1 AND video_id = $2 AND event_type = 'coin'`,
			profileID, videoID).Scan(&coins); err != nil {
			return nil, false, err
		}
		if coins >= 2 {
			return nil, false, Invalid("two coins is the maximum")
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO profile_events (profile_id, video_id, event_type)
			 VALUES ($1, $2, 'coin')`, profileID, videoID); err != nil {
			return nil, false, err
		}
	case "share":
		if _, err := tx.Exec(ctx,
			`INSERT INTO profile_events (profile_id, video_id, event_type)
			 VALUES ($1, $2, 'share')`, profileID, videoID); err != nil {
			return nil, false, err
		}
	}

	if err := a.LogTx(ctx, tx, accountID, profileID, "video.reaction", "video", videoID,
		map[string]any{"type": kind, "active": active}, ip); err != nil {
		return nil, false, err
	}
	stats, err := a.localStats(ctx, tx, videoID)
	if err != nil {
		return nil, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, false, err
	}
	return &stats, active, nil
}

func (a *App) ViewerReactions(ctx context.Context, profileID uuid.UUID, videoID int64) (*ViewerState, error) {
	var s ViewerState
	err := a.q(ctx).QueryRow(ctx,
		`SELECT
		    count(*) FILTER (WHERE event_type = 'like') > 0,
		    count(*) FILTER (WHERE event_type = 'favorite') > 0,
		    count(*) FILTER (WHERE event_type = 'coin')
		 FROM profile_events WHERE profile_id = $1 AND video_id = $2`,
		profileID, videoID).Scan(&s.Liked, &s.Favorited, &s.Coins)
	return &s, err
}

func (a *App) AddComment(ctx context.Context, accountID int64, profileID uuid.UUID, videoID int64, content, ip string) (*Comment, error) {
	content = strings.TrimSpace(content)
	if n := len([]rune(content)); n < 1 || n > 1000 {
		return nil, Invalid("comment must be 1 to 1000 characters")
	}

	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if err := a.ensurePublicVideo(ctx, tx, videoID); err != nil {
		return nil, err
	}

	var c Comment
	if err := tx.QueryRow(ctx,
		`INSERT INTO profile_comments (profile_id, video_id, content)
		 VALUES ($1, $2, $3) RETURNING id, parent_id, content, created_at`,
		profileID, videoID, content).Scan(&c.ID, &c.ParentID, &c.Content, &c.CreatedAt); err != nil {
		return nil, err
	}
	c.IsMine = true
	var uid int64
	var name string
	if err := tx.QueryRow(ctx,
		`SELECT a.uid, a.username
		 FROM profiles p JOIN accounts a ON a.id = p.account_id
		 WHERE p.id = $1`, profileID).Scan(&uid, &name); err != nil {
		return nil, err
	}
	c.AuthorUID, c.AuthorName = uid, name

	if err := a.LogTx(ctx, tx, accountID, profileID, "comment.create", "comment", c.ID,
		map[string]any{"video_id": videoID}, ip); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &c, nil
}

// MarkNotInterested records one negative signal per profile and video. The
// feed hides the video while personalized filtering is on.
func (a *App) MarkNotInterested(ctx context.Context, accountID int64, profileID uuid.UUID, videoID int64, ip string) error {
	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if err := a.ensurePublicVideo(ctx, tx, videoID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO profile_events (profile_id, video_id, event_type)
		 VALUES ($1, $2, 'not_interested')
		 ON CONFLICT DO NOTHING`, profileID, videoID); err != nil {
		return err
	}
	if err := a.LogTx(ctx, tx, accountID, profileID, "video.not_interested", "video", videoID,
		map[string]any{"video_id": videoID}, ip); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (a *App) Comments(ctx context.Context, videoID int64, limit, offset int) ([]Comment, int, error) {
	return a.CommentsVisible(ctx, videoID, limit, offset, Blacklist{})
}

// CommentsVisible hides comments from blocked accounts and comments that hit
// a keyword. The definer function also returns the filtered total, so "load
// more" counts match what the viewer can actually see.
func (a *App) CommentsVisible(ctx context.Context, videoID int64, limit, offset int, bl Blacklist) ([]Comment, int, error) {
	if limit < 1 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	q := a.q(ctx)
	if err := a.ensurePublicVideo(ctx, q, videoID); err != nil {
		return nil, 0, err
	}

	users, keywords := bl.lists()
	rows, err := q.Query(ctx,
		`SELECT id, parent_id, content, author_uid, author_name, is_mine, created_at, total
		 FROM video_comments_visible($1, $2, $3, $4, $5)`,
		videoID, users, keywords, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]Comment, 0, limit)
	var total int64
	for rows.Next() {
		var c Comment
		if err := rows.Scan(&c.ID, &c.ParentID, &c.Content, &c.AuthorUID,
			&c.AuthorName, &c.IsMine, &c.CreatedAt, &total); err != nil {
			return nil, 0, err
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return out, int(total), nil
}

func (a *App) DeleteComment(ctx context.Context, accountID int64, profileID uuid.UUID, commentID int64, ip string) error {
	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var videoID int64
	err = tx.QueryRow(ctx,
		`DELETE FROM profile_comments WHERE id = $1 RETURNING video_id`, commentID).Scan(&videoID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if err := a.LogTx(ctx, tx, accountID, profileID, "comment.delete", "comment", commentID,
		map[string]any{"video_id": videoID}, ip); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
