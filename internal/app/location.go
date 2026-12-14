package app

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

func (a *App) UpdateLocation(ctx context.Context, accountID int64, profileID uuid.UUID, city, ip string) (*Account, error) {
	city = strings.TrimSpace(city)
	if utf8.RuneCountInString(city) > 40 {
		return nil, Invalid("city must be 40 characters or fewer")
	}
	tx, err := a.DB.BeginScoped(ctx, accountID, profileID)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	acc, err := scanAccount(tx.QueryRow(ctx,
		`UPDATE accounts SET location_city = NULLIF($2, ''), updated_at = now()
		 WHERE id = $1 RETURNING `+accountColumns, accountID, city))
	if err != nil {
		return nil, err
	}
	if err := a.LogTx(ctx, tx, accountID, profileID, "account.location", "account", accountID,
		map[string]any{"city": city}, ip); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	acc.PasswordHash = ""
	return acc, nil
}
