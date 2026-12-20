package app

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type FollowState struct {
	Following      bool  `json:"following"`
	Followers      int64 `json:"followers"`
	FollowingCount int64 `json:"following_count"`
}

func (a *App) ToggleFollow(ctx context.Context, accountID, uid, targetUID int64, profileID uuid.UUID, ip string) (*FollowState, error) {
	if targetUID == uid {
		return nil, Invalid("不能关注自己")
	}
	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var targetID int64
	if err := tx.QueryRow(ctx,
		`SELECT id FROM accounts WHERE uid = $1 AND disabled_at IS NULL`, targetUID).Scan(&targetID); err != nil {
		if isNoRows(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}

	tag, err := tx.Exec(ctx,
		`DELETE FROM follows WHERE follower_profile_id = $1 AND target_uid = $2`,
		profileID, targetUID)
	if err != nil {
		return nil, err
	}
	following := tag.RowsAffected() == 0
	if following {
		if _, err := tx.Exec(ctx,
			`INSERT INTO follows (follower_profile_id, target_uid) VALUES ($1, $2)`,
			profileID, targetUID); err != nil {
			return nil, err
		}
		_ = a.NotifyTx(ctx, tx, targetID, uid, "follow", nil, nil)
	}

	action := "user.follow"
	if !following {
		action = "user.unfollow"
	}
	if err := a.LogTx(ctx, tx, accountID, profileID, action, "user", targetID,
		map[string]any{"target_uid": targetUID}, ip); err != nil {
		return nil, err
	}

	state := &FollowState{Following: following}
	if err := tx.QueryRow(ctx,
		`SELECT followers, following FROM user_follow_stats($1)`, targetUID).
		Scan(&state.Followers, &state.FollowingCount); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return state, nil
}

type FollowUser struct {
	UID         int64     `json:"uid"`
	Username    string    `json:"username"`
	AvatarURL   *string   `json:"avatar_url"`
	Bio         *string   `json:"bio"`
	IsFollowing bool      `json:"is_following"`
	FollowedAt  time.Time `json:"followed_at"`
}

func (a *App) FollowList(ctx context.Context, uid int64, kind string, limit, offset int) ([]FollowUser, int, error) {
	if limit < 1 || limit > 100 {
		limit = 30
	}
	if offset < 0 {
		offset = 0
	}
	var query string
	switch kind {
	case "following":
		query = `SELECT uid, username, avatar_url, bio, is_following, followed_at
		         FROM user_following_public($1, $2, $3)`
	case "followers":
		query = `SELECT uid, username, avatar_url, bio, is_following, followed_at
		         FROM user_followers_public($1, $2, $3)`
	default:
		return nil, 0, Invalid("不支持这个关注列表")
	}

	q := a.q(ctx)
	rows, err := q.Query(ctx, query, uid, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]FollowUser, 0, limit)
	for rows.Next() {
		var u FollowUser
		if err := rows.Scan(&u.UID, &u.Username, &u.AvatarURL, &u.Bio, &u.IsFollowing, &u.FollowedAt); err != nil {
			return nil, 0, err
		}
		u.AvatarURL = sanitizeAvatarURL(u.AvatarURL)
		out = append(out, u)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	var followers, following int64
	if err := q.QueryRow(ctx,
		`SELECT followers, following FROM user_follow_stats($1)`, uid).Scan(&followers, &following); err != nil {
		return nil, 0, err
	}
	total := followers
	if kind == "following" {
		total = following
	}
	return out, int(total), nil
}
