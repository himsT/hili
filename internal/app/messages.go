package app

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

type ConversationSummary struct {
	UID         int64     `json:"uid"`
	Username    string    `json:"username"`
	AvatarURL   *string   `json:"avatar_url"`
	LastMessage string    `json:"last_message"`
	Unread      int64     `json:"unread"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type DirectMessage struct {
	ID        int64     `json:"id"`
	Mine      bool      `json:"mine"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
}

type MessageUser struct {
	UID       int64   `json:"uid"`
	Username  string  `json:"username"`
	AvatarURL *string `json:"avatar_url"`
}

type MessageThread struct {
	User     MessageUser     `json:"user"`
	Messages []DirectMessage `json:"messages"`
}

func (a *App) ListConversations(ctx context.Context, accountID int64, profileID uuid.UUID) ([]ConversationSummary, error) {
	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx,
		`SELECT a.uid, a.username, a.avatar_url,
		        coalesce((SELECT m.body FROM direct_messages m
		                  WHERE m.conversation_id = c.id
		                  ORDER BY m.created_at DESC, m.id DESC LIMIT 1), ''),
		        (SELECT count(*) FROM direct_messages m
		         WHERE m.conversation_id = c.id
		           AND m.recipient_account_id = $1 AND m.read_at IS NULL),
		        c.updated_at
		 FROM conversations c
		 JOIN accounts a ON a.id = CASE WHEN c.account_a = $1 THEN c.account_b ELSE c.account_a END
		 WHERE (c.account_a = $1 OR c.account_b = $1)
		   AND a.disabled_at IS NULL
		 ORDER BY c.updated_at DESC, c.id DESC
		 LIMIT 100`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ConversationSummary, 0, 16)
	for rows.Next() {
		var item ConversationSummary
		if err := rows.Scan(&item.UID, &item.Username, &item.AvatarURL,
			&item.LastMessage, &item.Unread, &item.UpdatedAt); err != nil {
			return nil, err
		}
		item.AvatarURL = sanitizeAvatarURL(item.AvatarURL)
		out = append(out, item)
	}
	return out, rows.Err()
}

func (a *App) MessageUnread(ctx context.Context, accountID int64, profileID uuid.UUID) (int64, error) {
	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	var count int64
	err = tx.QueryRow(ctx,
		`SELECT count(*) FROM direct_messages m
		 JOIN conversations c ON c.id = m.conversation_id
		 JOIN accounts a ON a.id = CASE WHEN c.account_a = $1 THEN c.account_b ELSE c.account_a END
		 WHERE m.recipient_account_id = $1 AND m.read_at IS NULL
		   AND a.disabled_at IS NULL`, accountID).Scan(&count)
	return count, err
}

func (a *App) otherAccountTx(ctx context.Context, tx queryer, accountID int64, otherUID int64) (int64, MessageUser, error) {
	if otherUID == 0 {
		return 0, MessageUser{}, ErrNotFound
	}
	var id int64
	var user MessageUser
	err := tx.QueryRow(ctx,
		`SELECT id, uid, username, avatar_url FROM accounts
		 WHERE uid = $1 AND disabled_at IS NULL AND id <> $2`,
		otherUID, accountID).Scan(&id, &user.UID, &user.Username, &user.AvatarURL)
	if isNoRows(err) {
		return 0, MessageUser{}, ErrNotFound
	}
	user.AvatarURL = sanitizeAvatarURL(user.AvatarURL)
	return id, user, err
}

// OpenThread returns the conversation with another account and marks incoming
// messages as read.
func (a *App) OpenThread(ctx context.Context, accountID int64, profileID uuid.UUID,
	otherUID int64) (*MessageThread, error) {
	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	otherID, user, err := a.otherAccountTx(ctx, tx, accountID, otherUID)
	if err != nil {
		return nil, err
	}
	lo, hi := accountID, otherID
	if lo > hi {
		lo, hi = hi, lo
	}
	var conversationID int64
	err = tx.QueryRow(ctx,
		`SELECT id FROM conversations WHERE account_a = $1 AND account_b = $2`, lo, hi).
		Scan(&conversationID)
	thread := &MessageThread{User: user, Messages: []DirectMessage{}}
	if isNoRows(err) {
		return thread, tx.Commit(ctx)
	}
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE direct_messages SET read_at = now()
		 WHERE conversation_id = $1 AND recipient_account_id = $2 AND read_at IS NULL`,
		conversationID, accountID); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx,
		`SELECT id, sender_account_id, body, created_at FROM (
		     SELECT id, sender_account_id, body, created_at
		     FROM direct_messages
		     WHERE conversation_id = $1
		     ORDER BY created_at DESC, id DESC
		     LIMIT 200
		 ) t
		 ORDER BY created_at ASC, id ASC`, conversationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var msg DirectMessage
		var senderID int64
		if err := rows.Scan(&msg.ID, &senderID, &msg.Body, &msg.CreatedAt); err != nil {
			return nil, err
		}
		msg.Mine = senderID == accountID
		thread.Messages = append(thread.Messages, msg)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return thread, nil
}

func (a *App) SendMessage(ctx context.Context, accountID, uid int64, profileID uuid.UUID,
	otherUID int64, content, ip string) (*DirectMessage, error) {
	content = strings.TrimSpace(content)
	if n := utf8.RuneCountInString(content); n < 1 || n > 2000 {
		return nil, Invalid("私信需为 1 到 2000 个字符")
	}
	if otherUID == uid {
		return nil, Invalid("不能给自己发私信")
	}
	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	otherID, _, err := a.otherAccountTx(ctx, tx, accountID, otherUID)
	if err != nil {
		return nil, err
	}
	lo, hi := accountID, otherID
	if lo > hi {
		lo, hi = hi, lo
	}
	var conversationID int64
	if err := tx.QueryRow(ctx,
		`INSERT INTO conversations (account_a, account_b, updated_at)
		 VALUES ($1, $2, now())
		 ON CONFLICT (account_a, account_b) DO UPDATE SET updated_at = now()
		 RETURNING id`, lo, hi).Scan(&conversationID); err != nil {
		return nil, err
	}
	msg := DirectMessage{Mine: true}
	if err := tx.QueryRow(ctx,
		`INSERT INTO direct_messages (conversation_id, sender_account_id, recipient_account_id, body)
		 VALUES ($1, $2, $3, $4)
		 RETURNING id, body, created_at`, conversationID, accountID, otherID, content).
		Scan(&msg.ID, &msg.Body, &msg.CreatedAt); err != nil {
		return nil, err
	}
	_ = a.NotifyTx(ctx, tx, otherID, uid, "message", nil, nil)
	if err := a.LogTx(ctx, tx, accountID, profileID, "message.send", "account", otherUID,
		map[string]any{}, ip); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &msg, nil
}
