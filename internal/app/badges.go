package app

import "context"

// BadgeCounts reads the unread notification and direct-message counts in a
// single SQL roundtrip. The caller must run inside the account/profile RLS
// scope (the API handler does via profileScope).
func (a *App) BadgeCounts(ctx context.Context, accountID int64) (int, int64, error) {
	var notifications int
	var messages int64
	err := a.q(ctx).QueryRow(ctx,
		`SELECT
		   (SELECT count(*) FROM notifications
		    WHERE account_id = app_current_account() AND read_at IS NULL),
		   (SELECT count(*) FROM direct_messages m
		    JOIN conversations c ON c.id = m.conversation_id
		    JOIN accounts a ON a.id = CASE WHEN c.account_a = $1 THEN c.account_b ELSE c.account_a END
		    WHERE m.recipient_account_id = $1 AND m.read_at IS NULL
		      AND a.disabled_at IS NULL)`, accountID).Scan(&notifications, &messages)
	return notifications, messages, err
}
