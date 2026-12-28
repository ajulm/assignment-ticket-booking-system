// Command migrate applies pending database migrations and exits.
package main

import (
	"context"
	"log/slog"
	"os"

	"ticketapp/internal/config"
	"ticketapp/internal/database"
)

func main() {
	if err := run(); err != nil {
		slog.Error("migrate failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	db, err := database.Open(cfg.DatabaseURL, 1)
	if err != nil {
		return err
	}
	applied, err := database.Migrate(context.Background(), db)
	if err != nil {
		return err
	}
	slog.Info("database is up to date", "applied", applied)
	return nil
}
