package app

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"strconv"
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
	ID               int64     `json:"id"`
	ParentID         *int64    `json:"parent_id"`
	Content          string    `json:"content"`
	AuthorUID        int64     `json:"author_uid"`
	AuthorName       string    `json:"author_name"`
	AuthorLocation   *string   `json:"author_location"`
	AuthorIPLocation *string   `json:"author_ip_location"`
	IsMine           bool      `json:"is_mine"`
	Likes            int64     `json:"likes"`
	Liked            bool      `json:"liked"`
	CreatedAt        time.Time `json:"created_at"`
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
		return nil, false, Invalid("不支持这个互动类型")
	}

	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback(ctx)

	// Serialize reactions for one profile so concurrent clicks cannot race the
	// toggle check or bypass the two-coin ceiling.
	var locked int
	if err := tx.QueryRow(ctx,
		`SELECT 1 FROM profiles WHERE id = $1 FOR UPDATE`, profileID).Scan(&locked); err != nil {
		return nil, false, err
	}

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
			return nil, false, Invalid("最多投 2 枚硬币")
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

	if kind == "like" && active {
		var recipient, actorUID int64
		if err := tx.QueryRow(ctx,
			`SELECT a.id FROM videos v JOIN accounts a ON a.uid = v.uploader_uid
			 WHERE v.id = $1`, videoID).Scan(&recipient); err == nil {
			if err := tx.QueryRow(ctx, `SELECT uid FROM accounts WHERE id = $1`, accountID).Scan(&actorUID); err == nil {
				videoRef := videoID
				_ = a.NotifyTx(ctx, tx, recipient, actorUID, "like", &videoRef, nil)
			}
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
	if err := a.FireTriggers(ctx, accountID, profileID, videoID, TriggerEvent{
		Action: kind, Active: active,
	}); err != nil {
		log.Printf("fire triggers after %s: %v", kind, err)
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
	return a.AddCommentTo(ctx, accountID, profileID, videoID, nil, content, ip)
}

// AddCommentTo creates a top-level comment or one reply. Replies are limited
// to one level: a parent that already has a parent is rejected.
func (a *App) AddCommentTo(ctx context.Context, accountID int64, profileID uuid.UUID, videoID int64,
	parentID *int64, content, ip string) (*Comment, error) {
	content = strings.TrimSpace(content)
	if n := len([]rune(content)); n < 1 || n > 1000 {
		return nil, Invalid("评论需为 1 到 1000 个字符")
	}

	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if err := a.ensurePublicVideo(ctx, tx, videoID); err != nil {
		return nil, err
	}

	if parentID != nil {
		var grandParent *int64
		err := tx.QueryRow(ctx,
			`SELECT parent_id FROM profile_comments
			 WHERE id = $1 AND video_id = $2 AND deleted_at IS NULL`,
			*parentID, videoID).Scan(&grandParent)
		if isNoRows(err) {
			return nil, Invalid("要回复的评论不存在")
		}
		if err != nil {
			return nil, err
		}
		if grandParent != nil {
			return nil, Invalid("回复只支持一层")
		}
	}

	var c Comment
	if err := tx.QueryRow(ctx,
		`INSERT INTO profile_comments (profile_id, video_id, parent_id, content)
		 VALUES ($1, $2, $3, $4) RETURNING id, parent_id, content, created_at`,
		profileID, videoID, parentID, content).Scan(&c.ID, &c.ParentID, &c.Content, &c.CreatedAt); err != nil {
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
	// Comments are positive interest signals for the profile's recommender.
	if _, err := tx.Exec(ctx,
		`INSERT INTO profile_events (profile_id, video_id, event_type)
		 VALUES ($1, $2, 'comment')`, profileID, videoID); err != nil {
		return nil, err
	}

	if parentID != nil {
		var recipient int64
		if err := tx.QueryRow(ctx,
			`SELECT comment_author_account($1)`, *parentID).Scan(&recipient); err == nil {
			videoRef := videoID
			_ = a.NotifyTx(ctx, tx, recipient, uid, "reply", &videoRef, &c.ID)
		}
	} else {
		var recipient int64
		if err := tx.QueryRow(ctx,
			`SELECT a.id FROM videos v JOIN accounts a ON a.uid = v.uploader_uid
			 WHERE v.id = $1`, videoID).Scan(&recipient); err == nil {
			videoRef := videoID
			_ = a.NotifyTx(ctx, tx, recipient, uid, "comment", &videoRef, &c.ID)
		}
	}

	if err := a.LogTx(ctx, tx, accountID, profileID, "comment.create", "comment", c.ID,
		map[string]any{"video_id": videoID, "parent_id": parentID}, ip); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	if err := a.FireTriggers(ctx, accountID, profileID, videoID, TriggerEvent{
		Action: "comment", Comment: content, Active: true,
	}); err != nil {
		log.Printf("fire triggers after comment: %v", err)
	}
	return &c, nil
}

// MarkNotInterested records one negative signal per profile and video. The
// signal stores the author and source platform so the feed can lower related
// items without hiding anything.
func (a *App) MarkNotInterested(ctx context.Context, accountID int64, profileID uuid.UUID, videoID int64, ip string) error {
	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if err := a.ensurePublicVideo(ctx, tx, videoID); err != nil {
		return err
	}

	var authorUID int64
	var platform, contentType string
	if err := tx.QueryRow(ctx,
		`SELECT uploader_uid, coalesce(source_platform, ''), content_type
		 FROM videos WHERE id = $1`, videoID).Scan(&authorUID, &platform, &contentType); err != nil {
		return err
	}
	metadata, err := json.Marshal(map[string]any{
		"uploader_uid":    authorUID,
		"source_platform": platform,
		"content_type":    contentType,
	})
	if err != nil {
		return err
	}

	var eventID int64
	err = tx.QueryRow(ctx,
		`INSERT INTO profile_events (profile_id, video_id, event_type, metadata)
		 VALUES ($1, $2, 'not_interested', $3)
		 ON CONFLICT DO NOTHING RETURNING id`,
		profileID, videoID, string(metadata)).Scan(&eventID)
	if isNoRows(err) {
		// This profile already weighted this video; do not lower it twice.
		return tx.Commit(ctx)
	}
	if err != nil {
		return err
	}

	weights := []struct {
		dimension string
		value     string
		weight    float64
	}{
		{"video", strconv.FormatInt(videoID, 10), -50},
		{"author", strconv.FormatInt(authorUID, 10), -10},
		{"content_type", contentType, -1},
	}
	if platform != "" {
		weights = append(weights, struct {
			dimension string
			value     string
			weight    float64
		}{"platform", platform, -2})
	}
	for _, item := range weights {
		if _, err := tx.Exec(ctx,
			`INSERT INTO profile_interest_weights (profile_id, dimension, value, weight)
			 VALUES ($1, $2, $3, $4)
			 ON CONFLICT (profile_id, dimension, value)
			 DO UPDATE SET weight = profile_interest_weights.weight + EXCLUDED.weight,
			               updated_at = now()`,
			profileID, item.dimension, item.value, item.weight); err != nil {
			return err
		}
	}

	if err := a.LogTx(ctx, tx, accountID, profileID, "video.not_interested", "video", videoID,
		map[string]any{"video_id": videoID, "uploader_uid": authorUID}, ip); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// CountNotInterested returns how many negative signals the profile has.
func (a *App) CountNotInterested(ctx context.Context, profileID uuid.UUID) (int, error) {
	var count int
	err := a.q(ctx).QueryRow(ctx,
		`SELECT count(*) FROM profile_events
		 WHERE profile_id = $1 AND event_type = 'not_interested'`, profileID).Scan(&count)
	return count, err
}

// ClearNotInterested removes only this profile's signals. Other profiles keep
// their own weights.
func (a *App) ClearNotInterested(ctx context.Context, accountID int64, profileID uuid.UUID, ip string) (int64, error) {
	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	tag, err := tx.Exec(ctx,
		`DELETE FROM profile_events
		 WHERE profile_id = $1 AND event_type = 'not_interested'`, profileID)
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx,
		`DELETE FROM profile_interest_weights WHERE profile_id = $1`, profileID); err != nil {
		return 0, err
	}
	if err := a.LogTx(ctx, tx, accountID, profileID, "video.not_interested.clear", "profile", 0,
		map[string]any{"cleared": tag.RowsAffected()}, ip); err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func (a *App) Comments(ctx context.Context, videoID int64, limit, offset int) ([]Comment, int, error) {
	return a.CommentsVisible(ctx, videoID, limit, offset, Blacklist{})
}

// CommentsVisible keeps the old call shape for the blacklist tests.
func (a *App) CommentsVisible(ctx context.Context, videoID int64, limit, offset int, bl Blacklist) ([]Comment, int, error) {
	return a.CommentsPage(ctx, videoID, limit, offset, "new", bl)
}

type commentLocation struct {
	city    string
	ip      string
	hasCity bool
	hasIP   bool
}

// attachCommentLocations fills the public location fields for authors in one
// batched accounts query. The values are already shown on the user's space.
func attachCommentLocations(ctx context.Context, q queryer, items []Comment) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(items))
	seen := make(map[int64]struct{}, len(items))
	for _, item := range items {
		if _, ok := seen[item.AuthorUID]; ok {
			continue
		}
		seen[item.AuthorUID] = struct{}{}
		ids = append(ids, item.AuthorUID)
	}
	rows, err := q.Query(ctx,
		`SELECT uid, NULLIF(location_city, ''), NULLIF(ip_location, '')
		 FROM accounts WHERE uid = ANY($1::bigint[])`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	locations := make(map[int64]commentLocation, len(ids))
	for rows.Next() {
		var uid int64
		var city, ip *string
		if err := rows.Scan(&uid, &city, &ip); err != nil {
			return err
		}
		var loc commentLocation
		if city != nil && *city != "" {
			loc.city = *city
			loc.hasCity = true
		}
		if ip != nil && *ip != "" {
			loc.ip = *ip
			loc.hasIP = true
		}
		locations[uid] = loc
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range items {
		loc, ok := locations[items[i].AuthorUID]
		if !ok {
			continue
		}
		if loc.hasCity {
			value := loc.city
			items[i].AuthorLocation = &value
		}
		if loc.hasIP {
			value := loc.ip
			items[i].AuthorIPLocation = &value
		}
	}
	return nil
}

// CommentsPage paginates top-level comments and returns their replies with
// each page. Sorting is "new" or "hot" (likes first, then time).
func (a *App) CommentsPage(ctx context.Context, videoID int64, limit, offset int, sortBy string,
	bl Blacklist) ([]Comment, int, error) {
	if limit < 1 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	if sortBy != "hot" {
		sortBy = "new"
	}
	q := a.q(ctx)
	if err := a.ensurePublicVideo(ctx, q, videoID); err != nil {
		return nil, 0, err
	}

	users, keywords := bl.lists()
	rows, err := q.Query(ctx,
		`SELECT id, parent_id, content, author_uid, author_name, is_mine, created_at, total, likes, liked
		 FROM video_comments_page($1, $2, $3, $4, $5, $6)`,
		videoID, users, keywords, sortBy, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]Comment, 0, limit)
	parents := make([]int64, 0, limit)
	var total int64
	for rows.Next() {
		var c Comment
		if err := rows.Scan(&c.ID, &c.ParentID, &c.Content, &c.AuthorUID,
			&c.AuthorName, &c.IsMine, &c.CreatedAt, &total, &c.Likes, &c.Liked); err != nil {
			return nil, 0, err
		}
		out = append(out, c)
		parents = append(parents, c.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if len(parents) == 0 {
		return out, int(total), nil
	}

	replyRows, err := q.Query(ctx,
		`SELECT id, parent_id, content, author_uid, author_name, is_mine, created_at, likes, liked
		 FROM video_comment_replies($1, $2, $3)`, parents, users, keywords)
	if err != nil {
		return nil, 0, err
	}
	defer replyRows.Close()
	for replyRows.Next() {
		var c Comment
		if err := replyRows.Scan(&c.ID, &c.ParentID, &c.Content, &c.AuthorUID,
			&c.AuthorName, &c.IsMine, &c.CreatedAt, &c.Likes, &c.Liked); err != nil {
			return nil, 0, err
		}
		out = append(out, c)
	}
	if err := replyRows.Err(); err != nil {
		return nil, 0, err
	}
	if err := attachCommentLocations(ctx, q, out); err != nil {
		return nil, 0, err
	}
	return out, int(total), nil
}

// ToggleCommentLike flips one like for the current profile and returns the new
// state with the total count for the comment.
func (a *App) ToggleCommentLike(ctx context.Context, accountID int64, profileID uuid.UUID,
	commentID int64, ip string) (bool, int64, error) {
	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return false, 0, err
	}
	defer tx.Rollback(ctx)

	var locked int
	if err := tx.QueryRow(ctx,
		`SELECT 1 FROM profiles WHERE id = $1 FOR UPDATE`, profileID).Scan(&locked); err != nil {
		return false, 0, err
	}

	var videoID int64
	err = tx.QueryRow(ctx,
		`SELECT c.video_id
		 FROM profile_comments c
		 JOIN videos v ON v.id = c.video_id
		 WHERE c.id = $1 AND c.deleted_at IS NULL
		   AND v.deleted_at IS NULL AND v.visibility = 'public'
		   AND (v.publish_at IS NULL OR v.publish_at <= now())`, commentID).Scan(&videoID)
	if isNoRows(err) {
		return false, 0, ErrNotFound
	}
	if err != nil {
		return false, 0, err
	}

	tag, err := tx.Exec(ctx,
		`DELETE FROM comment_likes WHERE profile_id = $1 AND comment_id = $2`,
		profileID, commentID)
	if err != nil {
		return false, 0, err
	}
	liked := tag.RowsAffected() == 0
	if liked {
		if _, err := tx.Exec(ctx,
			`INSERT INTO comment_likes (profile_id, comment_id) VALUES ($1, $2)
			 ON CONFLICT DO NOTHING`, profileID, commentID); err != nil {
			return false, 0, err
		}
	}

	var count int64
	if err := tx.QueryRow(ctx, `SELECT comment_like_count($1)`, commentID).Scan(&count); err != nil {
		return false, 0, err
	}

	action := "comment.unlike"
	if liked {
		action = "comment.like"
	}
	if err := a.LogTx(ctx, tx, accountID, profileID, action, "comment", commentID,
		map[string]any{"video_id": videoID, "likes": count}, ip); err != nil {
		return false, 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, 0, err
	}
	return liked, count, nil
}

func (a *App) DeleteComment(ctx context.Context, accountID int64, profileID uuid.UUID, commentID int64, ip string) error {
	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var videoID int64
	var parentID *int64
	err = tx.QueryRow(ctx,
		`DELETE FROM profile_comments WHERE id = $1 AND profile_id = $2 RETURNING video_id, parent_id`,
		commentID, profileID).Scan(&videoID, &parentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if parentID == nil {
		if _, err := tx.Exec(ctx,
			`UPDATE profile_comments SET deleted_at = now()
			 WHERE parent_id = $1 AND deleted_at IS NULL`, commentID); err != nil {
			return err
		}
	}
	if err := a.LogTx(ctx, tx, accountID, profileID, "comment.delete", "comment", commentID,
		map[string]any{"video_id": videoID}, ip); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
