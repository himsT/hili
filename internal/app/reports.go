package app

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

type Report struct {
	ID            int64  `json:"id"`
	ReporterUID   int64  `json:"reporter_uid"`
	ReporterName  string `json:"reporter_name"`
	TargetType    string `json:"target_type"`
	TargetID      int64  `json:"target_id"`
	TargetLabel   string `json:"target_label"`
	TargetVideoID *int64 `json:"target_video_id,omitempty"`
	Reason        string `json:"reason"`
	Status        string `json:"status"`
	CreatedAt     string `json:"created_at"`
}

func (a *App) CreateReport(ctx context.Context, accountID int64, profileID uuid.UUID,
	targetType string, targetID int64, reason, ip string) error {
	if targetType != "video" && targetType != "comment" && targetType != "danmaku" && targetType != "user" {
		return Invalid("举报对象只能是稿件、评论、弹幕或用户")
	}
	if targetID <= 0 {
		return Invalid("举报对象 ID 无效")
	}
	reason = strings.TrimSpace(reason)
	if n := utf8.RuneCountInString(reason); n < 1 || n > 500 {
		return Invalid("举报原因需为 1 到 500 个字符")
	}

	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var exists bool
	switch targetType {
	case "video":
		err = tx.QueryRow(ctx,
			`SELECT true FROM videos
			 WHERE id = $1 AND deleted_at IS NULL AND visibility = 'public'
			   AND (publish_at IS NULL OR publish_at <= now())`,
			targetID).Scan(&exists)
	case "comment":
		err = tx.QueryRow(ctx,
			`SELECT true FROM profile_comments c
			 JOIN videos v ON v.id = c.video_id
			 WHERE c.id = $1 AND c.deleted_at IS NULL
			   AND v.deleted_at IS NULL AND v.visibility = 'public'
			   AND (v.publish_at IS NULL OR v.publish_at <= now())`,
			targetID).Scan(&exists)
	case "danmaku":
		err = tx.QueryRow(ctx,
			`SELECT true FROM danmaku d
			 JOIN videos v ON v.id = d.video_id
			 WHERE d.id = $1 AND v.deleted_at IS NULL AND v.visibility = 'public'
			   AND (v.publish_at IS NULL OR v.publish_at <= now())`, targetID).Scan(&exists)
	case "user":
		err = tx.QueryRow(ctx, `SELECT true FROM accounts WHERE uid = $1`, targetID).Scan(&exists)
	}
	if isNoRows(err) {
		return Invalid("被举报的内容不存在")
	}
	if err != nil {
		return err
	}

	_, err = tx.Exec(ctx,
		`INSERT INTO reports (reporter_account_id, target_type, target_id, reason)
		 VALUES ($1, $2, $3, $4)`,
		accountID, targetType, targetID, reason)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return Invalid("你已经举报过这项内容")
		}
		return err
	}
	if err := a.LogTx(ctx, tx, accountID, profileID, "report.create", targetType, targetID,
		map[string]any{"reason": reason}, ip); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (a *App) AdminReports(ctx context.Context, status string, limit, offset int) ([]Report, int, error) {
	if status != "open" && status != "resolved" && status != "dismissed" {
		status = "open"
	}
	if limit < 1 || limit > 100 {
		limit = 50
	}
	rows, err := a.DB.Admin.Query(ctx,
		`SELECT r.id, a.uid, a.username, r.target_type, r.target_id,
		        coalesce(v.title, left(pc.content, 80), left(d.content, 80), tu.username, ''),
		        coalesce(pc.video_id, d.video_id),
		        r.reason, r.status, r.created_at::text
		 FROM reports r
		 JOIN accounts a ON a.id = r.reporter_account_id
		 LEFT JOIN videos v ON r.target_type = 'video' AND v.id = r.target_id
		 LEFT JOIN profile_comments pc ON r.target_type = 'comment' AND pc.id = r.target_id
		 LEFT JOIN danmaku d ON r.target_type = 'danmaku' AND d.id = r.target_id
		 LEFT JOIN accounts tu ON r.target_type = 'user' AND tu.uid = r.target_id
		 WHERE r.status = $1
		 ORDER BY r.created_at DESC, r.id DESC
		 LIMIT $2 OFFSET $3`, status, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]Report, 0, limit)
	for rows.Next() {
		var item Report
		if err := rows.Scan(&item.ID, &item.ReporterUID, &item.ReporterName,
			&item.TargetType, &item.TargetID, &item.TargetLabel, &item.TargetVideoID,
			&item.Reason, &item.Status, &item.CreatedAt); err != nil {
			return nil, 0, err
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	var total int
	if err := a.DB.Admin.QueryRow(ctx,
		`SELECT count(*) FROM reports WHERE status = $1`, status).Scan(&total); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

func (a *App) AdminResolveReport(ctx context.Context, adminAccountID int64, profileID uuid.UUID,
	reportID int64, status, ip string) error {
	if status != "resolved" && status != "dismissed" {
		return Invalid("处理状态只能是已处理或已忽略")
	}
	tx, err := a.DB.Admin.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx,
		`UPDATE reports SET status = $2, handled_at = now(), handled_by = $3
		 WHERE id = $1 AND status = 'open'`, reportID, status, adminAccountID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if err := a.LogTx(ctx, tx, adminAccountID, profileID, "report."+status, "report", reportID, nil, ip); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
