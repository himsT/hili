package app

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

type Emoji struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	URL       string    `json:"url"`
	IsPublic  bool      `json:"is_public"`
	IsMine    bool      `json:"is_mine"`
	CreatedAt time.Time `json:"created_at"`
}

const maxEmojisPerProfile = 100

var emojiNamePattern = regexp.MustCompile(`^[A-Za-z0-9_\-\p{Han}]{1,32}$`)

// ListEmojis returns public emojis plus the viewer's private ones. Without a
// profile scope the policy only exposes public rows.
func (a *App) ListEmojis(ctx context.Context) ([]Emoji, error) {
	rows, err := a.q(ctx).Query(ctx,
		`SELECT id, name, url, is_public, is_mine, created_at FROM (
		     SELECT DISTINCT ON (name) id, name, url, is_public,
		            coalesce(uploader_profile_id = app_current_profile(), false) AS is_mine,
		            created_at
		     FROM emojis
		     WHERE is_public OR uploader_profile_id = app_current_profile()
		     ORDER BY name, is_mine DESC, created_at DESC
		 ) picked
		 ORDER BY is_mine DESC, created_at DESC
		 LIMIT 300`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Emoji, 0, 32)
	for rows.Next() {
		var e Emoji
		if err := rows.Scan(&e.ID, &e.Name, &e.URL, &e.IsPublic, &e.IsMine, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (a *App) CreateEmoji(ctx context.Context, accountID int64, profileID uuid.UUID,
	name, rawURL string, isPublic bool, ip string) (*Emoji, error) {
	name = strings.TrimSpace(name)
	if !emojiNamePattern.MatchString(name) {
		return nil, Invalid("表情名需为 1 到 32 个字母、数字、下划线或连字符")
	}
	rawURL = strings.TrimSpace(rawURL)
	if !validHTTPURL(rawURL, 500) {
		return nil, Invalid("表情地址需为 http 或 https 链接")
	}

	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var count int
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FROM emojis WHERE uploader_profile_id = $1`, profileID).Scan(&count); err != nil {
		return nil, err
	}
	if count >= maxEmojisPerProfile {
		return nil, Invalid("当前画像最多添加 100 个表情")
	}

	var e Emoji
	err = tx.QueryRow(ctx,
		`INSERT INTO emojis (uploader_profile_id, name, url, is_public)
		 VALUES ($1, $2, $3, $4)
		 RETURNING id, name, url, is_public, created_at`,
		profileID, name, rawURL, isPublic).
		Scan(&e.ID, &e.Name, &e.URL, &e.IsPublic, &e.CreatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, Invalid("已经有同名表情了")
		}
		return nil, err
	}
	e.IsMine = true

	if err := a.LogTx(ctx, tx, accountID, profileID, "emoji.create", "emoji", e.ID,
		map[string]any{"name": e.Name, "public": e.IsPublic}, ip); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &e, nil
}

func (a *App) DeleteEmoji(ctx context.Context, accountID int64, profileID uuid.UUID, emojiID int64, ip string) error {
	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var name string
	err = tx.QueryRow(ctx,
		`DELETE FROM emojis WHERE id = $1 AND uploader_profile_id = $2 RETURNING name`,
		emojiID, profileID).Scan(&name)
	if isNoRows(err) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if err := a.LogTx(ctx, tx, accountID, profileID, "emoji.delete", "emoji", emojiID,
		map[string]any{"name": name}, ip); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
