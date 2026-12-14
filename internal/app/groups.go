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
	return kind == "favorite" || kind == "follow"
}

func cleanGroupName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if n := utf8.RuneCountInString(name); n < 1 || n > 20 {
		return "", Invalid("group name must be 1 to 20 characters")
	}
	return name, nil
}

func (a *App) Groups(ctx context.Context, profileID uuid.UUID, groupType string) ([]InteractionGroup, error) {
	if !validGroupType(groupType) {
		return nil, Invalid("unknown group type")
	}
	rows, err := a.q(ctx).Query(ctx,
		`SELECT g.id, g.group_type, g.name,
		        CASE WHEN g.group_type = 'favorite' THEN
		          (SELECT count(*) FROM profile_events e
		           WHERE e.group_id = g.id AND e.event_type = 'favorite')
		        ELSE
		          (SELECT count(*) FROM follows f WHERE f.group_id = g.id)
		        END
		 FROM interaction_groups g
		 WHERE g.profile_id = $1 AND g.group_type = $2
		 ORDER BY g.created_at ASC`, profileID, groupType)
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

func (a *App) CreateGroup(ctx context.Context, accountID int64, profileID uuid.UUID,
	groupType, name, ip string) (*InteractionGroup, error) {
	if !validGroupType(groupType) {
		return nil, Invalid("unknown group type")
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
		return nil, Invalid("this profile already has 20 groups of this type")
	}

	var g InteractionGroup
	err = tx.QueryRow(ctx,
		`INSERT INTO interaction_groups (profile_id, group_type, name)
		 VALUES ($1, $2, $3) RETURNING id, group_type, name`,
		profileID, groupType, name).Scan(&g.ID, &g.GroupType, &g.Name)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, Invalid("a group with this name already exists")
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
			return Invalid("a group with this name already exists")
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
		return Invalid("group not found")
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
		return Invalid("favorite this video first")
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
		return Invalid("follow this user first")
	}
	if err := a.LogTx(ctx, tx, accountID, profileID, "follow.group", "user", targetUID,
		map[string]any{"group_id": groupID}, ip); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
