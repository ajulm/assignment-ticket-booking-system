package test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"gorm.io/gorm"

	"ticketapp/internal/booking"
	"ticketapp/internal/outbox"
)

func deliver(t *testing.T, refund outbox.RefundFunc) int {
	t.Helper()
	n, err := outbox.DeliverDue(ctx, db, refund)
	if err != nil {
		t.Error(err)
	}
	return n
}

func TestRolledBackBookingLeavesNoRefund(t *testing.T) {
	a := start(t, accept)
	id := a.reserve("alice", "k", items{"ga": 1}).Booking.ID

	rollback := errors.New("rollback")
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := outbox.AddRefund(tx, id, 1000); err != nil {
			return err
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	expectRefunds(t, 0)
}

func TestFailedRefundIsRetried(t *testing.T) {
	a := start(t, accept)
	id := a.reserve("alice", "k", items{"ga": 1}).Booking.ID
	if err := outbox.AddRefund(db, id, 1000); err != nil {
		t.Fatal(err)
	}

	deliver(t, func(context.Context, string, int) error { return errors.New("provider down") })
	if n := count(t, `SELECT count(*) FROM outbox WHERE processed_at IS NULL AND attempts = 1
		AND last_error = 'provider down' AND next_attempt_at > now()`); n != 1 {
		t.Fatal("the failed attempt was not recorded")
	}

	refunded := 0
	refund := func(_ context.Context, bookingID string, cents int) error {
		if bookingID != id || cents != 1000 {
			t.Errorf("refunding %d cents for %s", cents, bookingID)
		}
		refunded++
		return nil
	}
	if n := deliver(t, refund); n != 0 {
		t.Error("retried without waiting")
	}
	exec(t, "UPDATE outbox SET next_attempt_at = now()")
	deliver(t, refund)
	deliver(t, refund)
	if refunded != 1 {
		t.Errorf("refunded %d times, want 1", refunded)
	}
}

func TestSeveralWorkersDeliverEachRefundOnce(t *testing.T) {
	a := start(t, accept)
	const events = 30
	for i := range events {
		id := a.reserve(user(i), "k", items{"ga": 1}).Booking.ID
		if err := outbox.AddRefund(db, id, 1000); err != nil {
			t.Fatal(err)
		}
	}

	var mu sync.Mutex
	refunds := map[string]int{}
	together(4, func(int) int {
		return deliver(t, func(_ context.Context, bookingID string, _ int) error {
			mu.Lock()
			defer mu.Unlock()
			refunds[bookingID]++
			return nil
		})
	})

	if len(refunds) != events {
		t.Errorf("%d bookings refunded, want %d", len(refunds), events)
	}
	for id, n := range refunds {
		if n != 1 {
			t.Errorf("booking %s refunded %d times", id, n)
		}
	}
}

func TestSweepSettlesPaymentsInterruptedByACrash(t *testing.T) {
	a := start(t, accept)
	crashed := a.reserve("alice", "k", items{"vip": 2}).Booking.ID
	running := a.reserve("bob", "k", items{"vip": 1}).Booking.ID
	exec(t, "UPDATE bookings SET status = 'paying'")
	exec(t, "UPDATE bookings SET expires_at = now() - interval '1 second' WHERE id = ?", crashed)

	if err := booking.NewService(db, accept).SweepStuckPayments(ctx); err != nil {
		t.Fatal(err)
	}

	if n := count(t, "SELECT count(*) FROM bookings WHERE id = ? AND status = 'expired'", crashed); n != 1 {
		t.Error("the interrupted booking was not settled")
	}
	if n := count(t, "SELECT count(*) FROM bookings WHERE id = ? AND status = 'paying'", running); n != 1 {
		t.Error("a payment that is still running was touched")
	}
	if n := count(t, "SELECT count(*) FROM outbox WHERE booking_id = ?", crashed); n != 1 {
		t.Error("no refund was requested")
	}
	a.expectAvailable("vip", 19)
}
