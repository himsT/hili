package database

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"hili/internal/config"
)

// DB keeps two pools. App is the only pool regular requests may touch.
// Admin is used by /setup and /admin writes, which have to get past RLS.
type DB struct {
	App   *pgxpool.Pool
	Admin *pgxpool.Pool
}

func Open(ctx context.Context, cfg config.Database) (*DB, error) {
	app, err := openPool(ctx, cfg.URL, cfg.MaxConns, "hili_app")
	if err != nil {
		return nil, fmt.Errorf("open app pool: %w", err)
	}

	adminURL := cfg.AdminURL
	if adminURL == "" {
		adminURL = cfg.URL
	}
	admin, err := openPool(ctx, adminURL, 4, "hili_admin")
	if err != nil {
		app.Close()
		return nil, fmt.Errorf("open admin pool: %w", err)
	}

	return &DB{App: app, Admin: admin}, nil
}

func openPool(ctx context.Context, dsn string, maxConns int32, appName string) (*pgxpool.Pool, error) {
	pc, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	if maxConns > 0 {
		pc.MaxConns = maxConns
	}
	if pc.ConnConfig.RuntimeParams == nil {
		pc.ConnConfig.RuntimeParams = map[string]string{}
	}
	pc.ConnConfig.RuntimeParams["application_name"] = appName

	pool, err := pgxpool.NewWithConfig(ctx, pc)
	if err != nil {
		return nil, err
	}

	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}

func (d *DB) Close() {
	if d.App != nil {
		d.App.Close()
	}
	if d.Admin != nil {
		d.Admin.Close()
	}
}

// BeginScoped opens a transaction and pins the RLS context to this profile.
// set_config's third argument is true, so the values die with the transaction.
// The connection may have served another account a millisecond ago; a plain
// SET would leak that account's id into RLS here.
func (d *DB) BeginScoped(ctx context.Context, accountID int64, profileID uuid.UUID) (pgx.Tx, error) {
	if outer, ok := Tx(ctx); ok {
		if err := SetScope(ctx, outer, accountID, profileID); err != nil {
			return nil, err
		}
		return joinedTx{Tx: outer}, nil
	}

	tx, err := d.App.Begin(ctx)
	if err != nil {
		return nil, err
	}
	if err := SetScope(ctx, tx, accountID, profileID); err != nil {
		_ = tx.Rollback(ctx)
		return nil, err
	}
	return tx, nil
}

// joinedTx lets a service call Commit or Rollback on a transaction it joined
// without ending the request transaction. The middleware owns the real one.
type joinedTx struct {
	pgx.Tx
}

func (joinedTx) Commit(context.Context) error   { return nil }
func (joinedTx) Rollback(context.Context) error { return nil }

// BeginAccountTx isolates profile listing and creation, which need the account
// id but no single profile.
func (d *DB) BeginAccountTx(ctx context.Context, accountID int64) (pgx.Tx, error) {
	if outer, ok := Tx(ctx); ok {
		if _, err := outer.Exec(ctx,
			`SELECT set_config('app.current_account_id', $1, true)`,
			strconv.FormatInt(accountID, 10),
		); err != nil {
			return nil, err
		}
		return joinedTx{Tx: outer}, nil
	}

	tx, err := d.App.Begin(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx,
		`SELECT set_config('app.current_account_id', $1, true)`,
		strconv.FormatInt(accountID, 10),
	); err != nil {
		_ = tx.Rollback(ctx)
		return nil, err
	}
	return tx, nil
}

func SetScope(ctx context.Context, tx pgx.Tx, accountID int64, profileID uuid.UUID) error {
	_, err := tx.Exec(ctx,
		`SELECT set_config('app.current_account_id', $1, true),
		        set_config('app.current_profile_id', $2, true)`,
		strconv.FormatInt(accountID, 10), profileID.String(),
	)
	return err
}

type txKey struct{}

func WithTx(ctx context.Context, tx pgx.Tx) context.Context {
	return context.WithValue(ctx, txKey{}, tx)
}

// Tx returns the request transaction installed by the profile middleware.
func Tx(ctx context.Context) (pgx.Tx, bool) {
	tx, ok := ctx.Value(txKey{}).(pgx.Tx)
	return tx, ok
}
