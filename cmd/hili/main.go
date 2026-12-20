package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"hili/internal/api"
	"hili/internal/app"
	"hili/internal/config"
	"hili/internal/database"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	var configPath string
	fs := flag.NewFlagSet("hili", flag.ExitOnError)
	fs.StringVar(&configPath, "config", envOr("HILI_CONFIG", "config.toml"), "path to config.toml")
	args := os.Args[1:]
	command := "serve"
	if len(args) > 0 && args[0] != "" && args[0][0] != '-' {
		command = args[0]
		args = args[1:]
	}
	if err := fs.Parse(args); err != nil {
		return err
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}

	if command == "migrate" {
		if err := database.Migrate(cfg.Database.AdminURL); err != nil {
			return err
		}
		fmt.Println("migrations applied")
		return nil
	}
	if command != "serve" {
		return fmt.Errorf("unknown command %q; use serve or migrate", command)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := database.Open(ctx, cfg.Database)
	if err != nil {
		return err
	}
	defer db.Close()

	a := app.New(db, cfg)
	a.ApplyRuntimeSettings(ctx)
	a.StartAuditCleanup(ctx)
	a.StartStatsRollup(ctx)
	a.StartScheduledPublish(ctx)
	router := api.New(a, cfg)

	srv := &http.Server{
		Addr:              fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port),
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      90 * time.Second,
		IdleTimeout:       90 * time.Second,
	}

	go func() {
		log.Printf("%s listening on %s", "hili", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("server: %v", err)
			stop()
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
