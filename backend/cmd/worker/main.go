// Command worker delivers refunds from the outbox and settles bookings whose server
// died during payment. Several workers can run at the same time.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"ticketapp/internal/booking"
	"ticketapp/internal/config"
	"ticketapp/internal/database"
	"ticketapp/internal/outbox"
	"ticketapp/internal/payment"
)

const interval = time.Second

func main() {
	if err := run(); err != nil {
		slog.Error("worker stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	db, err := database.Open(cfg.DatabaseURL, 2)
	if err != nil {
		return err
	}
	bookings := booking.NewService(db, payment.Charge)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	slog.Info("worker started")
	for {
		select {
		case <-ctx.Done():
			slog.Info("worker stopped")
			return nil
		case <-ticker.C:
		}
		// Errors are temporary, e.g. a database restart. The next round tries again.
		if err := bookings.SweepStuckPayments(ctx); err != nil && ctx.Err() == nil {
			slog.Error("sweep stuck payments", "error", err)
		}
		if _, err := outbox.DeliverDue(ctx, db, payment.Refund); err != nil && ctx.Err() == nil {
			slog.Error("deliver outbox events", "error", err)
		}
	}
}
