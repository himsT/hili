package app

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"hili/internal/database"
)

// settingsCache avoids a site_settings read on every request. Writes through
// SetSiteSetting invalidate it immediately; the TTL is only a safety net for
// changes made directly in SQL.
type settingsCache struct {
	db       *database.DB
	ttl      time.Duration
	mu       sync.RWMutex
	values   map[string]json.RawMessage
	loadedAt time.Time
}

func newSettingsCache(db *database.DB, ttl time.Duration) *settingsCache {
	return &settingsCache{db: db, ttl: ttl}
}

func (s *settingsCache) all(ctx context.Context) (map[string]json.RawMessage, error) {
	s.mu.RLock()
	if s.values != nil && time.Since(s.loadedAt) < s.ttl {
		v := s.values
		s.mu.RUnlock()
		return v, nil
	}
	s.mu.RUnlock()

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.values != nil && time.Since(s.loadedAt) < s.ttl {
		return s.values, nil
	}

	query := `SELECT key, value FROM site_settings`
	var rows pgx.Rows
	var err error
	if tx, ok := database.Tx(ctx); ok {
		rows, err = tx.Query(ctx, query)
	} else {
		rows, err = s.db.App.Query(ctx, query)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	values := make(map[string]json.RawMessage, 16)
	for rows.Next() {
		var k string
		var v []byte
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		values[k] = json.RawMessage(v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	s.values = values
	s.loadedAt = time.Now()
	return values, nil
}

func (s *settingsCache) raw(ctx context.Context, key string, dst any) error {
	values, err := s.all(ctx)
	if err != nil {
		return err
	}
	raw, ok := values[key]
	if !ok {
		return ErrNotFound
	}
	return json.Unmarshal(raw, dst)
}

func (s *settingsCache) invalidate() {
	s.mu.Lock()
	s.values = nil
	s.mu.Unlock()
}

func (a *App) SiteName(ctx context.Context) string {
	var name string
	if err := a.settings.raw(ctx, "site_name", &name); err != nil {
		return ""
	}
	return name
}

func (a *App) SiteSetting(ctx context.Context, key string, dst any) error {
	return a.settings.raw(ctx, key, dst)
}

func (a *App) SetSiteSetting(ctx context.Context, key string, value any) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if _, err := a.DB.Admin.Exec(ctx,
		`INSERT INTO site_settings (key, value, updated_at) VALUES ($1, $2, now())
		 ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now()`,
		key, string(encoded),
	); err != nil {
		return err
	}
	a.settings.invalidate()
	return nil
}
