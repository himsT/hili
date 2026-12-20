package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"hili/internal/auth"
)

type APIKeyInfo struct {
	Slot      int        `json:"slot"`
	Present   bool       `json:"present"`
	Note      *string    `json:"note"`
	CreatedAt *time.Time `json:"created_at"`
}

func (a *App) ListAPIKeys(ctx context.Context, accountID int64) ([]APIKeyInfo, error) {
	acc, err := a.AccountByID(ctx, accountID)
	if err != nil {
		return nil, err
	}
	return []APIKeyInfo{
		{Slot: 1, Present: acc.APIKeyHash != nil, Note: acc.APIKeyNote, CreatedAt: acc.APIKeyCreated},
		{Slot: 2, Present: acc.APIKey2Hash != nil, Note: acc.APIKey2Note, CreatedAt: acc.APIKey2Created},
	}, nil
}

// IssueAPIKey replaces one slot. The plaintext is returned exactly once and
// never stored. Replacing a slot invalidates the old key at the same instant.
func (a *App) IssueAPIKey(ctx context.Context, accountID int64, profileID uuid.UUID, slot int, ip string) (string, error) {
	if slot != 1 && slot != 2 {
		return "", Invalid("密钥槽位只能是 1 或 2")
	}
	plain, hash, err := auth.GenerateAPIKey()
	if err != nil {
		return "", err
	}
	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)

	if slot == 1 {
		_, err = tx.Exec(ctx,
			`UPDATE accounts SET apikey_hash = $2, apikey_created_at = now(), updated_at = now() WHERE id = $1`,
			accountID, hash)
	} else {
		_, err = tx.Exec(ctx,
			`UPDATE accounts SET apikey2_hash = $2, apikey2_created_at = now(), updated_at = now() WHERE id = $1`,
			accountID, hash)
	}
	if err != nil {
		return "", err
	}
	if err := a.LogTx(ctx, tx, accountID, profileID, "apikey.issue", "apikey", int64(slot),
		map[string]any{"slot": slot}, ip); err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return plain, nil
}

func (a *App) DeleteAPIKey(ctx context.Context, accountID int64, profileID uuid.UUID, slot int, ip string) error {
	if slot != 1 && slot != 2 {
		return Invalid("密钥槽位只能是 1 或 2")
	}
	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var tag interface{ RowsAffected() int64 }
	if slot == 1 {
		tag, err = tx.Exec(ctx,
			`UPDATE accounts SET apikey_hash = NULL, apikey_created_at = NULL, apikey_note = NULL,
			 updated_at = now() WHERE id = $1 AND apikey_hash IS NOT NULL`, accountID)
	} else {
		tag, err = tx.Exec(ctx,
			`UPDATE accounts SET apikey2_hash = NULL, apikey2_created_at = NULL, apikey2_note = NULL,
			 updated_at = now() WHERE id = $1 AND apikey2_hash IS NOT NULL`, accountID)
	}
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if err := a.LogTx(ctx, tx, accountID, profileID, "apikey.delete", "apikey", int64(slot),
		map[string]any{"slot": slot}, ip); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (a *App) SetAPIKeyNote(ctx context.Context, accountID int64, profileID uuid.UUID, slot int, note string, ip string) error {
	if slot != 1 && slot != 2 {
		return Invalid("密钥槽位只能是 1 或 2")
	}
	if len(note) > 120 {
		return Invalid("备注最多 120 个字符")
	}
	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var tag interface{ RowsAffected() int64 }
	var notePtr *string
	if note != "" {
		notePtr = &note
	}
	if slot == 1 {
		tag, err = tx.Exec(ctx,
			`UPDATE accounts SET apikey_note = $2 WHERE id = $1 AND apikey_hash IS NOT NULL`, accountID, notePtr)
	} else {
		tag, err = tx.Exec(ctx,
			`UPDATE accounts SET apikey2_note = $2 WHERE id = $1 AND apikey2_hash IS NOT NULL`, accountID, notePtr)
	}
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if err := a.LogTx(ctx, tx, accountID, profileID, "apikey.note", "apikey", int64(slot),
		map[string]any{"slot": slot}, ip); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// AuthenticateKeys checks uid plus both keys. Every failure returns the same
// error, so callers cannot tell which part was wrong.
func (a *App) AuthenticateKeys(ctx context.Context, uid int64, key1, key2 string) (*Account, error) {
	if len(key1) > 512 || len(key2) > 512 {
		auth.DummyVerify("oversized-api-key")
		auth.DummyVerify("oversized-api-key")
		return nil, ErrUnauthorized
	}
	acc, err := a.AccountByUID(ctx, uid)
	if err != nil {
		auth.DummyVerify(key1)
		auth.DummyVerify(key2)
		return nil, ErrUnauthorized
	}
	if acc.DisabledAt != nil || acc.APIKeyHash == nil || acc.APIKey2Hash == nil {
		auth.DummyVerify(key1)
		auth.DummyVerify(key2)
		return nil, ErrUnauthorized
	}
	ok1 := auth.VerifyAPIKey(key1, *acc.APIKeyHash)
	ok2 := auth.VerifyAPIKey(key2, *acc.APIKey2Hash)
	if !ok1 || !ok2 {
		return nil, ErrUnauthorized
	}
	acc.PasswordHash = ""
	return acc, nil
}
