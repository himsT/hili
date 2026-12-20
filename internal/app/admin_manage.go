package app

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

type AdminUser struct {
	UID          int64      `json:"uid"`
	Username     string     `json:"username"`
	Email        *string    `json:"email"`
	IsAdmin      bool       `json:"is_admin"`
	DisabledAt   *time.Time `json:"disabled_at"`
	VideoCount   int        `json:"video_count"`
	ProfileCount int        `json:"profile_count"`
	CreatedAt    time.Time  `json:"created_at"`
}

type AdminVideo struct {
	ID             int64     `json:"id"`
	Title          string    `json:"title"`
	UploaderUID    int64     `json:"uploader_uid"`
	UploaderName   string    `json:"uploader_name"`
	Visibility     string    `json:"visibility"`
	SourcePlatform *string   `json:"source_platform"`
	Views          int64     `json:"views"`
	CreatedAt      time.Time `json:"created_at"`
}

type AdminComment struct {
	ID         int64     `json:"id"`
	VideoID    int64     `json:"video_id"`
	VideoTitle string    `json:"video_title"`
	AuthorUID  int64     `json:"author_uid"`
	AuthorName string    `json:"author_name"`
	Content    string    `json:"content"`
	CreatedAt  time.Time `json:"created_at"`
}

func (a *App) AdminUsers(ctx context.Context, query string, limit, offset int) ([]AdminUser, int, error) {
	query = strings.TrimSpace(query)
	pattern := "%" + escapeLike(query) + "%"
	rows, err := a.DB.Admin.Query(ctx,
		`SELECT a.uid, a.username, a.email, a.is_admin, a.disabled_at, a.created_at,
		        (SELECT count(*) FROM videos v WHERE v.uploader_uid = a.uid AND v.deleted_at IS NULL),
		        (SELECT count(*) FROM profiles p WHERE p.account_id = a.id AND p.deleted_at IS NULL)
		 FROM accounts a
		 WHERE ($1 = '' OR a.username ILIKE $2 ESCAPE '\' OR a.uid::text = $1)
		 ORDER BY a.created_at DESC, a.uid DESC LIMIT $3 OFFSET $4`, query, pattern, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]AdminUser, 0, limit)
	for rows.Next() {
		var u AdminUser
		if err := rows.Scan(&u.UID, &u.Username, &u.Email, &u.IsAdmin, &u.DisabledAt,
			&u.CreatedAt, &u.VideoCount, &u.ProfileCount); err != nil {
			return nil, 0, err
		}
		out = append(out, u)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	var total int
	if err := a.DB.Admin.QueryRow(ctx,
		`SELECT count(*) FROM accounts a
		 WHERE ($1 = '' OR a.username ILIKE $2 ESCAPE '\' OR a.uid::text = $1)`, query, pattern).Scan(&total); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

func (a *App) AdminSetUserDisabled(ctx context.Context, adminAccountID int64, profileID uuid.UUID, targetUID int64, disabled bool, ip string) error {
	tx, err := a.DB.Admin.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var targetID int64
	var targetUsername string
	if err := tx.QueryRow(ctx,
		`SELECT id, username FROM accounts WHERE uid = $1`, targetUID).Scan(&targetID, &targetUsername); err != nil {
		if isNoRows(err) {
			return ErrNotFound
		}
		return err
	}
	var adminUID int64
	if err := tx.QueryRow(ctx, `SELECT uid FROM accounts WHERE id = $1`, adminAccountID).Scan(&adminUID); err != nil {
		return err
	}
	if adminUID == targetUID {
		return Invalid("不能封禁自己的账号")
	}

	if disabled {
		_, err = tx.Exec(ctx,
			`UPDATE accounts SET disabled_at = now(), token_version = token_version + 1, updated_at = now()
			 WHERE uid = $1`, targetUID)
		if err == nil {
			_, err = tx.Exec(ctx,
				`UPDATE account_sessions SET revoked_at = now()
				 WHERE account_id = $1 AND revoked_at IS NULL`, targetID)
		}
		if err == nil {
			_, err = tx.Exec(ctx,
				`DELETE FROM account_tokens WHERE account_id = $1 AND used_at IS NULL`, targetID)
		}
	} else {
		_, err = tx.Exec(ctx,
			`UPDATE accounts SET disabled_at = NULL, updated_at = now() WHERE uid = $1`, targetUID)
	}
	if err != nil {
		return err
	}
	action := "admin.user_disable"
	if !disabled {
		action = "admin.user_enable"
	}
	if err := a.LogTx(ctx, tx, adminAccountID, profileID, action, "user", targetID,
		map[string]any{"uid": targetUID, "username": targetUsername}, ip); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func cleanAdminUIDs(uids []int64) ([]int64, error) {
	if len(uids) == 0 {
		return nil, Invalid("没有选择账号")
	}
	if len(uids) > 100 {
		return nil, Invalid("单次最多批量操作 100 个账号")
	}
	seen := make(map[int64]struct{}, len(uids))
	out := make([]int64, 0, len(uids))
	for _, uid := range uids {
		if uid <= 0 {
			return nil, Invalid("用户 ID 无效")
		}
		if _, ok := seen[uid]; ok {
			continue
		}
		seen[uid] = struct{}{}
		out = append(out, uid)
	}
	return out, nil
}

// AdminBulkSetUsersDisabled bans or unbans up to 100 accounts in one
// transaction, together with the audit row.
func (a *App) AdminBulkSetUsersDisabled(ctx context.Context, adminAccountID int64, profileID uuid.UUID,
	uids []int64, disabled bool, ip string) (int64, error) {
	ids, err := cleanAdminUIDs(uids)
	if err != nil {
		return 0, err
	}
	tx, err := a.DB.Admin.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	var adminUID int64
	if err := tx.QueryRow(ctx, `SELECT uid FROM accounts WHERE id = $1`, adminAccountID).Scan(&adminUID); err != nil {
		return 0, err
	}
	for _, uid := range ids {
		if uid == adminUID {
			if disabled {
				return 0, Invalid("不能封禁自己的账号")
			}
			return 0, Invalid("不能修改自己的账号状态")
		}
	}
	var existing int
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FROM accounts WHERE uid = ANY($1::bigint[])`, ids).Scan(&existing); err != nil {
		return 0, err
	}
	if existing != len(ids) {
		return 0, ErrNotFound
	}

	var tag pgconn.CommandTag
	if disabled {
		tag, err = tx.Exec(ctx,
			`UPDATE accounts SET disabled_at = now(), token_version = token_version + 1, updated_at = now()
			 WHERE uid = ANY($1::bigint[]) AND disabled_at IS NULL`, ids)
		if err == nil {
			_, err = tx.Exec(ctx,
				`UPDATE account_sessions s SET revoked_at = now()
				 FROM accounts a
				 WHERE s.account_id = a.id AND s.revoked_at IS NULL
				   AND a.uid = ANY($1::bigint[]) AND a.disabled_at IS NOT NULL`, ids)
		}
		if err == nil {
			_, err = tx.Exec(ctx,
				`DELETE FROM account_tokens
				 WHERE used_at IS NULL
				   AND account_id IN (SELECT id FROM accounts WHERE uid = ANY($1::bigint[]))`, ids)
		}
	} else {
		tag, err = tx.Exec(ctx,
			`UPDATE accounts SET disabled_at = NULL, updated_at = now()
			 WHERE uid = ANY($1::bigint[]) AND disabled_at IS NOT NULL`, ids)
	}
	if err != nil {
		return 0, err
	}
	affected := tag.RowsAffected()
	action := "admin.user_bulk_enable"
	if disabled {
		action = "admin.user_bulk_disable"
	}
	if err := a.LogTx(ctx, tx, adminAccountID, profileID, action, "user", 0,
		map[string]any{"uids": ids, "affected": affected}, ip); err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return affected, nil
}

type AdminBlocked struct {
	VideoID        int64      `json:"video_id"`
	Title          string     `json:"title"`
	UploaderUID    int64      `json:"uploader_uid"`
	SourcePlatform string     `json:"source_platform"`
	Blocked        int64      `json:"blocked"`
	Streams        int64      `json:"streams"`
	LastRefreshed  *time.Time `json:"last_refreshed"`
}

// AdminBlocked lists videos whose streams hit 403/410 most often.
func (a *App) AdminBlocked(ctx context.Context, limit int) ([]AdminBlocked, error) {
	if limit < 1 || limit > 100 {
		limit = 50
	}
	rows, err := a.DB.Admin.Query(ctx,
		`SELECT v.id, v.title, v.uploader_uid, coalesce(v.source_platform, ''),
		        sum(s.blocked_count)::bigint,
		        count(*) FILTER (WHERE s.blocked_count > 0),
		        max(s.last_refreshed)
		 FROM video_streams s
		 JOIN videos v ON v.id = s.video_id
		 WHERE v.deleted_at IS NULL AND s.blocked_count > 0
		 GROUP BY v.id, v.title, v.uploader_uid, v.source_platform
		 ORDER BY sum(s.blocked_count) DESC
		 LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]AdminBlocked, 0, limit)
	for rows.Next() {
		var item AdminBlocked
		if err := rows.Scan(&item.VideoID, &item.Title, &item.UploaderUID, &item.SourcePlatform,
			&item.Blocked, &item.Streams, &item.LastRefreshed); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (a *App) AdminVideos(ctx context.Context, query string, limit, offset int) ([]AdminVideo, int, error) {
	query = strings.TrimSpace(query)
	pattern := "%" + escapeLike(query) + "%"
	rows, err := a.DB.Admin.Query(ctx,
		`SELECT v.id, v.title, a.uid, a.username, v.visibility, v.source_platform,
		        coalesce(ls.views, 0) + coalesce(nullif(s.source_stats->>'view','')::bigint, 0),
		        v.created_at
		 FROM videos v
		 JOIN accounts a ON a.uid = v.uploader_uid
		 LEFT JOIN source_snapshots s ON s.video_id = v.id
		 LEFT JOIN LATERAL video_local_stats(v.id) ls ON true
		 WHERE v.deleted_at IS NULL
		   AND ($1 = '' OR v.title ILIKE $2 ESCAPE '\' OR v.id::text = $1)
		 ORDER BY v.created_at DESC, v.id DESC LIMIT $3 OFFSET $4`, query, pattern, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]AdminVideo, 0, limit)
	for rows.Next() {
		var v AdminVideo
		if err := rows.Scan(&v.ID, &v.Title, &v.UploaderUID, &v.UploaderName, &v.Visibility,
			&v.SourcePlatform, &v.Views, &v.CreatedAt); err != nil {
			return nil, 0, err
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	var total int
	if err := a.DB.Admin.QueryRow(ctx,
		`SELECT count(*) FROM videos v WHERE v.deleted_at IS NULL
		   AND ($1 = '' OR v.title ILIKE $2 ESCAPE '\' OR v.id::text = $1)`, query, pattern).Scan(&total); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

func (a *App) AdminSetVideoVisibility(ctx context.Context, adminAccountID int64, profileID uuid.UUID, videoID int64, visibility, ip string) error {
	if visibility != "public" && visibility != "unlisted" && visibility != "private" {
		return Invalid("不支持的可见性")
	}
	tx, err := a.DB.Admin.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx,
		`UPDATE videos SET visibility = $2, updated_at = now() WHERE id = $1 AND deleted_at IS NULL`,
		videoID, visibility)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if err := a.LogTx(ctx, tx, adminAccountID, profileID, "admin.video_visibility", "video", videoID,
		map[string]any{"visibility": visibility}, ip); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (a *App) AdminBulkVideos(ctx context.Context, adminAccountID int64, profileID uuid.UUID, ids []int64, action, ip string) (int64, error) {
	if len(ids) == 0 {
		return 0, Invalid("没有选择稿件")
	}
	if len(ids) > 100 {
		return 0, Invalid("单次最多批量操作 100 条稿件")
	}
	if action != "hide" && action != "restore" && action != "delete" {
		return 0, Invalid("不支持的批量操作")
	}
	tx, err := a.DB.Admin.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	var tag pgconn.CommandTag
	switch action {
	case "hide":
		tag, err = tx.Exec(ctx,
			`UPDATE videos SET visibility = 'private', updated_at = now()
			 WHERE id = ANY($1::bigint[]) AND deleted_at IS NULL`, ids)
	case "restore":
		tag, err = tx.Exec(ctx,
			`UPDATE videos SET visibility = 'public', updated_at = now()
			 WHERE id = ANY($1::bigint[]) AND deleted_at IS NULL`, ids)
	case "delete":
		tag, err = tx.Exec(ctx,
			`UPDATE videos SET deleted_at = now(), visibility = 'private', updated_at = now()
			 WHERE id = ANY($1::bigint[]) AND deleted_at IS NULL`, ids)
	}
	if err != nil {
		return 0, err
	}
	if tag.RowsAffected() == 0 {
		return 0, ErrNotFound
	}
	if err := a.LogTx(ctx, tx, adminAccountID, profileID, "admin.video_bulk", "video", 0,
		map[string]any{"action": action, "count": tag.RowsAffected()}, ip); err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func (a *App) AdminComments(ctx context.Context, query string, limit, offset int) ([]AdminComment, int, error) {
	query = strings.TrimSpace(query)
	pattern := "%" + escapeLike(query) + "%"
	rows, err := a.DB.Admin.Query(ctx,
		`SELECT c.id, c.video_id, v.title, a.uid, a.username, c.content, c.created_at
		 FROM profile_comments c
		 JOIN videos v ON v.id = c.video_id
		 JOIN profiles p ON p.id = c.profile_id
		 JOIN accounts a ON a.id = p.account_id
		 WHERE c.deleted_at IS NULL
		   AND ($1 = '' OR c.content ILIKE $2 ESCAPE '\')
		 ORDER BY c.created_at DESC, c.id DESC LIMIT $3 OFFSET $4`, query, pattern, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]AdminComment, 0, limit)
	for rows.Next() {
		var c AdminComment
		if err := rows.Scan(&c.ID, &c.VideoID, &c.VideoTitle, &c.AuthorUID, &c.AuthorName,
			&c.Content, &c.CreatedAt); err != nil {
			return nil, 0, err
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	var total int
	if err := a.DB.Admin.QueryRow(ctx,
		`SELECT count(*) FROM profile_comments c
		 WHERE c.deleted_at IS NULL AND ($1 = '' OR c.content ILIKE $2 ESCAPE '\')`, query, pattern).Scan(&total); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

func (a *App) AdminDeleteComment(ctx context.Context, adminAccountID int64, profileID uuid.UUID, commentID int64, ip string) error {
	tx, err := a.DB.Admin.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var parentID *int64
	err = tx.QueryRow(ctx,
		`UPDATE profile_comments SET deleted_at = now()
		 WHERE id = $1 AND deleted_at IS NULL RETURNING parent_id`, commentID).Scan(&parentID)
	if isNoRows(err) {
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
	if err := a.LogTx(ctx, tx, adminAccountID, profileID, "admin.comment_delete", "comment", commentID, nil, ip); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
