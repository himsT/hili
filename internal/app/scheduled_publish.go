package app

import (
	"context"
	"log"
	"time"
)

// DispatchScheduledPublish finds scheduled videos that have just gone live and
// notifies their followers once. Row locks and publish_notified_at make it safe
// to retry after a crash or run in multiple instances.
func (a *App) DispatchScheduledPublish(ctx context.Context, limit int) (int, error) {
	if limit < 1 || limit > 100 {
		limit = 20
	}
	tx, err := a.DB.Admin.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx,
		`SELECT id, uploader_uid
		 FROM videos
		 WHERE deleted_at IS NULL AND visibility = 'public'
		   AND publish_at IS NOT NULL AND publish_at <= now()
		   AND publish_notified_at IS NULL
		 ORDER BY publish_at ASC
		 LIMIT $1
		 FOR UPDATE SKIP LOCKED`, limit)
	if err != nil {
		return 0, err
	}
	type due struct {
		id          int64
		uploaderUID int64
	}
	items := make([]due, 0, limit)
	for rows.Next() {
		var item due
		if err := rows.Scan(&item.id, &item.uploaderUID); err != nil {
			rows.Close()
			return 0, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()
	if len(items) == 0 {
		return 0, nil
	}

	for _, item := range items {
		if _, err := tx.Exec(ctx,
			`UPDATE videos SET publish_notified_at = now() WHERE id = $1`, item.id); err != nil {
			return 0, err
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO notifications (account_id, actor_uid, kind, video_id)
			 SELECT DISTINCT p.account_id, $1::bigint, 'publish'::text, $2::bigint
			 FROM follows f
			 JOIN profiles p ON p.id = f.follower_profile_id AND p.deleted_at IS NULL
			 WHERE f.target_uid = $1::bigint
			   AND p.account_id <> (SELECT id FROM accounts WHERE uid = $1::bigint)`,
			item.uploaderUID, item.id); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return len(items), nil
}

// StartScheduledPublish runs a pass at startup and then once a minute.
func (a *App) StartScheduledPublish(ctx context.Context) {
	go func() {
		run := func() {
			if _, err := a.DispatchScheduledPublish(ctx, 20); err != nil && ctx.Err() == nil {
				log.Printf("scheduled publish dispatch: %v", err)
			}
		}
		run()
		timer := time.NewTicker(time.Minute)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				run()
			}
		}
	}()
}
