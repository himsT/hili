package app

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

type NotificationActor struct {
	UID       int64   `json:"uid"`
	Username  string  `json:"username"`
	AvatarURL *string `json:"avatar_url"`
}

type NotificationVideo struct {
	ID       int64   `json:"id"`
	Title    string  `json:"title"`
	CoverURL *string `json:"cover_url"`
}

type Notification struct {
	ID        int64              `json:"id"`
	Kind      string             `json:"kind"`
	Read      bool               `json:"read"`
	CreatedAt time.Time          `json:"created_at"`
	CommentID *int64             `json:"comment_id"`
	Actor     NotificationActor  `json:"actor"`
	Video     *NotificationVideo `json:"video"`
}

// NotifyTx writes one notification inside the caller's transaction. The
// definer function skips self-notifications and recipient = actor.
func (a *App) NotifyTx(ctx context.Context, tx pgx.Tx, accountID, actorUID int64,
	kind string, videoID, commentID *int64) error {
	var id int64
	err := tx.QueryRow(ctx,
		`SELECT notify_account($1, $2, $3, $4, $5)`,
		accountID, actorUID, kind, videoID, commentID).Scan(&id)
	if isNoRows(err) {
		return nil
	}
	return err
}

func (a *App) Notifications(ctx context.Context, limit, offset int) ([]Notification, int, error) {
	return a.NotificationsFiltered(ctx, limit, offset, false)
}

// NotificationsFiltered optionally limits the list and total to unread rows.
// The global unread badge count is still returned separately by the API.
func (a *App) NotificationsFiltered(ctx context.Context, limit, offset int, unreadOnly bool) ([]Notification, int, error) {
	if limit < 1 || limit > 50 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	q := a.q(ctx)
	rows, err := q.Query(ctx,
		`SELECT n.id, n.kind, n.read_at IS NOT NULL, n.created_at, n.comment_id,
		        a.uid, a.username, a.avatar_url,
		        v.id, v.title, v.cover_url
		 FROM notifications n
		 JOIN accounts a ON a.uid = n.actor_uid
		 LEFT JOIN videos v ON v.id = n.video_id
		   AND v.deleted_at IS NULL AND v.visibility = 'public'
		   AND (v.publish_at IS NULL OR v.publish_at <= now())
		 WHERE n.account_id = app_current_account()
		   AND (NOT $3::boolean OR n.read_at IS NULL)
		 ORDER BY n.created_at DESC, n.id DESC
		 LIMIT $1 OFFSET $2`, limit, offset, unreadOnly)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]Notification, 0, limit)
	for rows.Next() {
		var n Notification
		var videoID *int64
		var videoTitle, videoCover *string
		if err := rows.Scan(&n.ID, &n.Kind, &n.Read, &n.CreatedAt, &n.CommentID,
			&n.Actor.UID, &n.Actor.Username, &n.Actor.AvatarURL,
			&videoID, &videoTitle, &videoCover); err != nil {
			return nil, 0, err
		}
		n.Actor.AvatarURL = sanitizeAvatarURL(n.Actor.AvatarURL)
		if videoID != nil {
			n.Video = &NotificationVideo{ID: *videoID, CoverURL: videoCover}
			if videoTitle != nil {
				n.Video.Title = *videoTitle
			}
		}
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	var total int
	if err := q.QueryRow(ctx,
		`SELECT count(*) FROM notifications
		 WHERE account_id = app_current_account()
		   AND (NOT $1::boolean OR read_at IS NULL)`, unreadOnly).
		Scan(&total); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

func (a *App) UnreadNotifications(ctx context.Context) (int, error) {
	var count int
	err := a.q(ctx).QueryRow(ctx,
		`SELECT count(*) FROM notifications
		 WHERE account_id = app_current_account() AND read_at IS NULL`).Scan(&count)
	return count, err
}

func (a *App) MarkNotificationRead(ctx context.Context, id int64) error {
	tag, err := a.q(ctx).Exec(ctx,
		`UPDATE notifications SET read_at = now()
		 WHERE id = $1 AND account_id = app_current_account() AND read_at IS NULL`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (a *App) MarkAllNotificationsRead(ctx context.Context) error {
	_, err := a.q(ctx).Exec(ctx,
		`UPDATE notifications SET read_at = now()
		 WHERE account_id = app_current_account() AND read_at IS NULL`)
	return err
}
