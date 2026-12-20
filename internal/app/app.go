package app

import (
	"context"
	"errors"
	"log"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"hili/internal/config"
	"hili/internal/database"
	"hili/internal/geo"
	"hili/internal/mail"
	"hili/internal/source"
)

var (
	ErrNotFound     = errors.New("not found")
	ErrConflict     = errors.New("conflict")
	ErrUnauthorized = errors.New("unauthorized")
	ErrForbidden    = errors.New("forbidden")
	ErrSetupDone    = errors.New("setup already completed")
)

// ValidationError carries a message meant for the person using the site.
// ValidationError is a user-facing rejection. Code is optional and lets the
// HTTP layer return a stable machine-readable reason instead of a generic
// "invalid", so the client can explain what to fix.
type ValidationError struct {
	Message string
	Code    string
}

func (e *ValidationError) Error() string { return e.Message }

func Invalid(msg string) error { return &ValidationError{Message: msg} }

func InvalidCode(code, msg string) error { return &ValidationError{Message: msg, Code: code} }

type App struct {
	DB               *database.DB
	Cfg              config.Config
	Source           SourceResolver
	Mail             mail.Mailer
	Geo              geo.Locator
	settings         *settingsCache
	parsed           *parseCache
	rank             *rankCache
	refreshMu        sync.Mutex
	refreshing       map[int64]bool
	sourceMu         sync.Mutex
	sourceCache      map[string]sourceCacheEntry
	sourceCacheBytes int64
}

// SourceResolver is implemented by source.YTDLP. Tests substitute a fixture.
type SourceResolver interface {
	Resolve(ctx context.Context, rawURL string) (*source.Result, error)
}

func New(db *database.DB, cfg config.Config) *App {
	a := &App{
		DB:          db,
		Cfg:         cfg,
		settings:    newSettingsCache(db, 30*time.Second),
		parsed:      newParseCache(),
		rank:        newRankCache(time.Minute),
		Mail:        mail.New(cfg.Mail),
		refreshing:  map[int64]bool{},
		sourceCache: map[string]sourceCacheEntry{},
	}
	if cfg.GeoIP.DBPath != "" {
		if locator, err := geo.Open(cfg.GeoIP.DBPath); err == nil {
			a.Geo = locator
		} else {
			log.Printf("geoip database: %v", err)
		}
	}
	a.Source = source.NewYTDLP(
		cfg.Parsing.YtdlpConcurrency,
		time.Duration(cfg.Parsing.ParseTimeoutSeconds)*time.Second,
		time.Duration(cfg.Parsing.SocketTimeoutSeconds)*time.Second,
		cfg.Parsing.YtdlpPath,
		cfg.Parsing.BilibiliCookie,
	)
	return a
}

type concurrencySetter interface {
	SetConcurrency(int)
}

// SetParseConcurrency updates the source resolver ceiling when it supports
// live resizing. Fixture resolvers in tests can ignore it.
func (a *App) SetParseConcurrency(concurrency int) {
	if setter, ok := a.Source.(concurrencySetter); ok {
		setter.SetConcurrency(concurrency)
	}
}

// ApplyRuntimeSettings applies database-backed settings that are not read on
// every request. The config file remains the fallback when a row is missing.
func (a *App) ApplyRuntimeSettings(ctx context.Context) {
	var concurrency int
	if err := a.SiteSetting(ctx, "ytdlp_concurrency", &concurrency); err == nil && concurrency >= 1 && concurrency <= 100 {
		a.SetParseConcurrency(concurrency)
	}
}

func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }
