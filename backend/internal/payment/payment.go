// Package payment simulates a payment provider.
package payment

import (
	"context"
	"log/slog"
	"time"
)

// Charge simulates a payment that takes 100 ms. The caller chooses whether it is
// accepted. An error means the outcome is unknown: the customer may have been
// charged.
func Charge(ctx context.Context, bookingID string, cents int, accept bool) (bool, error) {
	select {
	case <-time.After(100 * time.Millisecond):
		return accept, nil
	case <-ctx.Done():
		return false, ctx.Err()
	}
}

// Refund simulates a refund. It can be called more than once for a booking, and for
// bookings that were never charged. A real provider would get the booking ID as
// idempotency key, so that it refunds at most once.
func Refund(_ context.Context, bookingID string, cents int) error {
	slog.Info("refunding any charge", "booking", bookingID, "cents", cents)
	return nil
}
