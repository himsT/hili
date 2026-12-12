package app

import (
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"hili/internal/config"
	"hili/internal/database"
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
	settings *settingsCache
}

func New(db *database.DB, cfg config.Config) *App {
	return &App{
		DB:       db,
		Cfg:      cfg,
		settings: newSettingsCache(db, 30*time.Second),
	}
}

func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }
