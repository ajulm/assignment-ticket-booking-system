package outbox

import (
	"context"
	"log/slog"
	"time"

	"gorm.io/gorm"
)

const (
	refundTimeout = 10 * time.Second

	// From this attempt on, a failing refund is logged as an error for a person to
	// look at. It is still retried.
	alertAfterAttempts = 10
)

// RefundFunc refunds a booking. It must be safe to repeat: delivery is at least
// once, because a worker can die after the refund but before recording it.
type RefundFunc func(ctx context.Context, bookingID string, cents int) error

// DeliverDue delivers all events that are due and returns how many it attempted.
func DeliverDue(ctx context.Context, db *gorm.DB, refund RefundFunc) (int, error) {
	for count := 0; ; count++ {
		event, err := claim(ctx, db)
		if err != nil || event == nil {
			return count, err
		}
		if err := deliver(ctx, db, event, refund); err != nil {
			return count + 1, err
		}
	}
}

func deliver(ctx context.Context, db *gorm.DB, event *Event, refund RefundFunc) error {
	refundCtx, cancel := context.WithTimeout(ctx, refundTimeout)
	defer cancel()

	if err := refund(refundCtx, event.BookingID, event.Payload.AmountCents); err != nil {
		level := slog.LevelWarn
		if event.Attempts >= alertAfterAttempts {
			level = slog.LevelError
		}
		slog.Log(ctx, level, "refund failed, will retry",
			"booking", event.BookingID, "attempt", event.Attempts, "error", err)
		return markFailed(ctx, db, event, err)
	}
	return markDone(ctx, db, event)
}
