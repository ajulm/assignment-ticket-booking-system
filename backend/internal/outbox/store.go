package outbox

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// lease is how long a worker has to deliver an event before others may try. It must
// be longer than refundTimeout.
const lease = 30 * time.Second

// AddRefund records that a booking has to be refunded. `tx` must be the transaction
// that settles the booking. Repeated calls for a booking keep a single event.
func AddRefund(tx *gorm.DB, bookingID string, amountCents int) error {
	return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&Event{
		Type:      typeRefundRequested,
		BookingID: bookingID,
		Payload:   Payload{AmountCents: amountCents},
	}).Error
}

// claim reserves the next due event for this worker, or returns nil if there is
// none. The transaction ends before the event is delivered, so a slow provider
// keeps no row locked. If this worker dies, the event is due again after the lease.
func claim(ctx context.Context, db *gorm.DB) (*Event, error) {
	var due []Event
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// SKIP LOCKED lets several workers run at once without waiting for each other.
		err := tx.
			Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Where("processed_at IS NULL AND next_attempt_at <= now()").
			Order("next_attempt_at").
			Limit(1).
			Find(&due).Error
		if err != nil || len(due) == 0 {
			return err
		}
		due[0].Attempts++
		return tx.Model(&Event{}).Where("id = ?", due[0].ID).Updates(map[string]any{
			"attempts":        due[0].Attempts,
			"next_attempt_at": inFuture(lease),
		}).Error
	})
	if err != nil || len(due) == 0 {
		return nil, err
	}
	return &due[0], nil
}

func markDone(ctx context.Context, db *gorm.DB, event *Event) error {
	return db.WithContext(ctx).Model(&Event{}).Where("id = ?", event.ID).
		Updates(map[string]any{"processed_at": gorm.Expr("now()"), "last_error": nil}).Error
}

func markFailed(ctx context.Context, db *gorm.DB, event *Event, cause error) error {
	return db.WithContext(ctx).Model(&Event{}).Where("id = ?", event.ID).
		Updates(map[string]any{
			"last_error":      cause.Error(),
			"next_attempt_at": inFuture(retryDelay(event.Attempts)),
		}).Error
}

// retryDelay doubles from two seconds up to five minutes.
func retryDelay(attempts int) time.Duration {
	const longest = 5 * time.Minute
	if attempts > 8 {
		return longest
	}
	return min(time.Second<<attempts, longest)
}

func inFuture(d time.Duration) clause.Expr {
	return gorm.Expr("now() + make_interval(secs => ?)", d.Seconds())
}
