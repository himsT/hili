package app

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"hili/internal/config"
	"hili/internal/database"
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
type ValidationError struct{ Message string }

func (e *ValidationError) Error() string { return e.Message }

func Invalid(msg string) error { return &ValidationError{Message: msg} }

type App struct {
	DB       *database.DB
	Cfg      config.Config
	Source   SourceResolver
	settings *settingsCache
	parsed   *parseCache
	rank     *rankCache
}

// SourceResolver is implemented by source.YTDLP. Tests substitute a fixture.
type SourceResolver interface {
	Resolve(ctx context.Context, rawURL string) (*source.Result, error)
}

func New(db *database.DB, cfg config.Config) *App {
	a := &App{
		DB:       db,
		Cfg:      cfg,
		settings: newSettingsCache(db, 30*time.Second),
		parsed:   newParseCache(),
		rank:     newRankCache(time.Minute),
	}
	a.Source = source.NewYTDLP(
		cfg.Parsing.YtdlpConcurrency,
		time.Duration(cfg.Parsing.ParseTimeoutSeconds)*time.Second,
		time.Duration(cfg.Parsing.SocketTimeoutSeconds)*time.Second,
		cfg.Parsing.YtdlpPath,
	)
	return a
}

func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }
