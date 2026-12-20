package app

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

type InteractionGroup struct {
	ID        int64  `json:"id"`
	GroupType string `json:"group_type"`
	Name      string `json:"name"`
	Count     int64  `json:"count"`
}

const maxGroupsPerType = 20

func validGroupType(kind string) bool {
	return kind == "favorite" || kind == "follow" || kind == "fan"
}

func cleanGroupName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if n := utf8.RuneCountInString(name); n < 1 || n > 20 {
		return "", Invalid("分组名需为 1 到 20 个字符")
	}
	return name, nil
}

func (a *App) Groups(ctx context.Context, profileID uuid.UUID, groupType string) ([]InteractionGroup, error) {
	if !validGroupType(groupType) {
		return nil, Invalid("不支持这个分组类型")
	}
	rows, err := a.q(ctx).Query(ctx,
		`SELECT g.id, g.group_type, g.name,
		        CASE WHEN g.group_type = 'favorite' THEN
		          (SELECT count(*) FROM profile_events e
		           JOIN videos v ON v.id = e.video_id
		           WHERE e.group_id = g.id AND e.event_type = 'favorite'
		             AND v.deleted_at IS NULL AND v.visibility = 'public'
		             AND (v.publish_at IS NULL OR v.publish_at <= now()))
		        WHEN g.group_type = 'follow' THEN
		          (SELECT count(*) FROM follows f
		           JOIN accounts a ON a.uid = f.target_uid
		           WHERE f.group_id = g.id AND a.disabled_at IS NULL)
		        ELSE
		          fan_group_member_count(g.id)
		        END
		 FROM interaction_groups g
		 WHERE g.profile_id = $1 AND g.group_type = $2
		 ORDER BY g.created_at ASC, g.id ASC`, profileID, groupType)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]InteractionGroup, 0, 8)
	for rows.Next() {
		var g InteractionGroup
		if err := rows.Scan(&g.ID, &g.GroupType, &g.Name, &g.Count); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

type FollowGroupAssignment struct {
	UID     int64 `json:"uid"`
	GroupID int64 `json:"group_id"`
}

func (a *App) FollowGroupAssignments(ctx context.Context, profileID uuid.UUID) ([]FollowGroupAssignment, error) {
	rows, err := a.q(ctx).Query(ctx,
		`SELECT target_uid, group_id FROM follows
		 WHERE follower_profile_id = $1 AND group_id IS NOT NULL`, profileID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]FollowGroupAssignment, 0, 16)
	for rows.Next() {
		var item FollowGroupAssignment
		if err := rows.Scan(&item.UID, &item.GroupID); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// FanGroupAssignments returns the current profile's active follower group
// assignments. Inactive follows, disabled accounts and deleted groups are
// filtered by the definer function so stale rows never leak into the editor.
func (a *App) FanGroupAssignments(ctx context.Context, profileID uuid.UUID) ([]FollowGroupAssignment, error) {
	rows, err := a.q(ctx).Query(ctx,
		`SELECT uid, group_id FROM fan_group_assignments_current()`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]FollowGroupAssignment, 0, 16)
	for rows.Next() {
		var item FollowGroupAssignment
		if err := rows.Scan(&item.UID, &item.GroupID); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (a *App) CreateGroup(ctx context.Context, accountID int64, profileID uuid.UUID,
	groupType, name, ip string) (*InteractionGroup, error) {
	if !validGroupType(groupType) {
		return nil, Invalid("不支持这个分组类型")
	}
	name, err := cleanGroupName(name)
	if err != nil {
		return nil, err
	}

	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var count int
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FROM interaction_groups WHERE profile_id = $1 AND group_type = $2`,
		profileID, groupType).Scan(&count); err != nil {
		return nil, err
	}
	if count >= maxGroupsPerType {
		return nil, Invalid("当前画像的这类分组最多 20 个")
	}

	var g InteractionGroup
	err = tx.QueryRow(ctx,
		`INSERT INTO interaction_groups (profile_id, group_type, name)
		 VALUES ($1, $2, $3) RETURNING id, group_type, name`,
		profileID, groupType, name).Scan(&g.ID, &g.GroupType, &g.Name)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, Invalid("已经有同名分组了")
		}
		return nil, err
	}
	if err := a.LogTx(ctx, tx, accountID, profileID, "group.create", "group", g.ID,
		map[string]any{"type": groupType, "name": name}, ip); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &g, nil
}

func (a *App) RenameGroup(ctx context.Context, accountID int64, profileID uuid.UUID,
	groupID int64, name, ip string) error {
	name, err := cleanGroupName(name)
	if err != nil {
		return err
	}
	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	tag, err := tx.Exec(ctx,
		`UPDATE interaction_groups SET name = $3 WHERE id = $1 AND profile_id = $2`,
		groupID, profileID, name)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return Invalid("已经有同名分组了")
		}
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if err := a.LogTx(ctx, tx, accountID, profileID, "group.rename", "group", groupID,
		map[string]any{"name": name}, ip); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (a *App) DeleteGroup(ctx context.Context, accountID int64, profileID uuid.UUID, groupID int64, ip string) error {
	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	tag, err := tx.Exec(ctx,
		`DELETE FROM interaction_groups WHERE id = $1 AND profile_id = $2`, groupID, profileID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if err := a.LogTx(ctx, tx, accountID, profileID, "group.delete", "group", groupID, nil, ip); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func ensureGroup(ctx context.Context, tx queryer, profileID uuid.UUID, groupID int64, groupType string) error {
	var ok bool
	err := tx.QueryRow(ctx,
		`SELECT true FROM interaction_groups
		 WHERE id = $1 AND profile_id = $2 AND group_type = $3`, groupID, profileID, groupType).Scan(&ok)
	if isNoRows(err) {
		return Invalid("分组不存在")
	}
	return err
}

func (a *App) AssignFavoriteGroup(ctx context.Context, accountID int64, profileID uuid.UUID,
	videoID int64, groupID *int64, ip string) error {
	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if groupID != nil {
		if err := ensureGroup(ctx, tx, profileID, *groupID, "favorite"); err != nil {
			return err
		}
	}
	tag, err := tx.Exec(ctx,
		`UPDATE profile_events SET group_id = $3
		 WHERE profile_id = $1 AND video_id = $2 AND event_type = 'favorite'`,
		profileID, videoID, groupID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return Invalid("请先收藏这条稿件")
	}
	if err := a.LogTx(ctx, tx, accountID, profileID, "favorite.group", "video", videoID,
		map[string]any{"group_id": groupID}, ip); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (a *App) AssignFollowGroup(ctx context.Context, accountID int64, profileID uuid.UUID,
	targetUID int64, groupID *int64, ip string) error {
	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if groupID != nil {
		if err := ensureGroup(ctx, tx, profileID, *groupID, "follow"); err != nil {
			return err
		}
	}
	tag, err := tx.Exec(ctx,
		`UPDATE follows SET group_id = $3
		 WHERE follower_profile_id = $1 AND target_uid = $2`,
		profileID, targetUID, groupID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return Invalid("请先关注这个用户")
	}
	if err := a.LogTx(ctx, tx, accountID, profileID, "follow.group", "user", targetUID,
		map[string]any{"group_id": groupID}, ip); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (a *App) AssignFanGroup(ctx context.Context, accountID int64, profileID uuid.UUID,
	followerUID int64, groupID *int64, ip string) error {
	if followerUID <= 0 {
		return Invalid("用户 ID 无效")
	}
	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if groupID != nil {
		if err := ensureGroup(ctx, tx, profileID, *groupID, "fan"); err != nil {
			return err
		}
	}
	var isFollower bool
	if err := tx.QueryRow(ctx,
		`SELECT profile_has_follower($1, $2)`, profileID, followerUID).Scan(&isFollower); err != nil {
		return err
	}
	if !isFollower {
		return Invalid("对方还没有关注你，不能加入粉丝分组")
	}
	if groupID == nil {
		if _, err := tx.Exec(ctx,
			`DELETE FROM fan_group_members WHERE profile_id = $1 AND follower_uid = $2`,
			profileID, followerUID); err != nil {
			return err
		}
	} else {
		if _, err := tx.Exec(ctx,
			`INSERT INTO fan_group_members (profile_id, follower_uid, group_id)
			 VALUES ($1, $2, $3)
			 ON CONFLICT (profile_id, follower_uid) DO UPDATE
			 SET group_id = EXCLUDED.group_id, updated_at = now()`,
			profileID, followerUID, *groupID); err != nil {
			return err
		}
	}
	if err := a.LogTx(ctx, tx, accountID, profileID, "fan.group", "user", followerUID,
		map[string]any{"group_id": groupID}, ip); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
