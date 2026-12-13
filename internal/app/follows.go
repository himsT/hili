package app

import (
	"context"

	"github.com/google/uuid"
)

type FollowState struct {
	Following      bool  `json:"following"`
	Followers      int64 `json:"followers"`
	FollowingCount int64 `json:"following_count"`
}

func (a *App) ToggleFollow(ctx context.Context, accountID, uid, targetUID int64, profileID uuid.UUID, ip string) (*FollowState, error) {
	if targetUID == uid {
		return nil, Invalid("you cannot follow yourself")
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
