package test

import (
	"context"
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"
	"time"
)

func user(i int) string { return fmt.Sprintf("user-%d", i) }

func TestManyBuyersCompeteForTheLastTickets(t *testing.T) {
	a := start(t, accept)
	a.reserve("early", "k", items{"vip": 10})

	results := together(100, func(i int) response {
		r := a.reserve(user(i), "k", items{"vip": 1})
		if r.status != http.StatusCreated {
			return r
		}
		return a.pay(user(i), r.Booking.ID, "success")
	})

	confirmed, soldOut := 0, 0
	labels := map[string]bool{}
	for _, r := range results {
		switch {
		case r.Booking.Status == "confirmed":
			confirmed++
			for _, label := range r.Booking.Tickets {
				labels[label] = true
			}
		case r.Error == "sold_out":
			soldOut++
		}
	}
	if confirmed != 10 || soldOut != 90 || len(labels) != 10 {
		t.Errorf("%d confirmed with %d different tickets, %d sold out; want 10, 10, 90",
			confirmed, len(labels), soldOut)
	}
	a.expectAvailable("vip", 0)
}

func TestLargeOrdersNeitherDeadlockNorOversell(t *testing.T) {
	a := start(t, accept)
	results := together(40, func(i int) response {
		// The API gets the tiers in random order, as Go maps have none.
		return a.reserve(user(i), "k", items{"vip": 3, "front_row": 7})
	})

	reserved := 0
	labels := map[string]bool{}
	for _, r := range results {
		if r.status != http.StatusCreated && r.status != http.StatusConflict {
			t.Errorf("HTTP %d %s", r.status, r.Error)
		}
		if r.status == http.StatusCreated {
			reserved++
			for _, label := range r.Booking.Tickets {
				labels[label] = true
			}
		}
	}
	if reserved == 0 || len(labels) != reserved*10 {
		t.Errorf("%d orders hold %d different tickets, want %d", reserved, len(labels), reserved*10)
	}
	a.expectAvailable("vip", 20-3*reserved)
	a.expectAvailable("front_row", 50-7*reserved)
}

func TestSimultaneousRequestsWithOneKeyCreateOneBooking(t *testing.T) {
	a := start(t, accept)
	results := together(20, func(int) response { return a.reserve("alice", "k", items{"ga": 2}) })

	created := 0
	for _, r := range results {
		if r.status == http.StatusCreated {
			created++
		}
		if r.Booking.ID == "" || r.Booking.ID != results[0].Booking.ID {
			t.Errorf("HTTP %d with booking %q, want %q", r.status, r.Booking.ID, results[0].Booking.ID)
		}
	}
	if created != 1 {
		t.Errorf("%d requests created a booking, want 1", created)
	}
	a.expectAvailable("ga", 198)
}

func TestSimultaneousPaymentsChargeOnce(t *testing.T) {
	var charges atomic.Int32
	a := start(t, func(context.Context, string, int, bool) (bool, error) {
		charges.Add(1)
		time.Sleep(50 * time.Millisecond)
		return true, nil
	})
	id := a.reserve("alice", "k", items{"ga": 1}).Booking.ID

	for _, r := range together(20, func(int) response { return a.pay("alice", id, "success") }) {
		if r.status != http.StatusOK && r.status != http.StatusAccepted {
			t.Errorf("HTTP %d %s", r.status, r.Booking.Status)
		}
	}
	if n := charges.Load(); n != 1 {
		t.Errorf("charged %d times, want 1", n)
	}
	expect(t, a.get("alice", id), http.StatusOK, "confirmed")
}

func TestCancelAgainstPayHasOneWinner(t *testing.T) {
	for range 25 {
		var charges atomic.Int32
		a := start(t, func(context.Context, string, int, bool) (bool, error) {
			charges.Add(1)
			return true, nil
		})
		id := a.reserve("alice", "k", items{"vip": 2}).Booking.ID

		results := together(2, func(i int) response {
			if i == 0 {
				return a.pay("alice", id, "success")
			}
			return a.cancel("alice", id)
		})

		paid, cancelled := results[0].status == http.StatusOK, results[1].status == http.StatusOK
		if paid == cancelled || (charges.Load() == 1) != paid {
			t.Fatalf("paid %v, cancelled %v, %d charges", paid, cancelled, charges.Load())
		}
		if paid {
			a.expectAvailable("vip", 18)
		} else {
			a.expectAvailable("vip", 20)
		}
	}
}

// Alice pays at about the moment her hold ends, while Bob wants the same tickets.
func TestPayingAtTheMomentOfExpiryNeverChargesForLostTickets(t *testing.T) {
	for round := range 25 {
		var charges atomic.Int32
		a := start(t, func(context.Context, string, int, bool) (bool, error) {
			charges.Add(1)
			return true, nil
		})
		id := a.reserve("alice", "k", items{"vip": 10}).Booking.ID
		a.reserve("other", "k", items{"vip": 10})
		delay := fmt.Sprintf("%d milliseconds", round%5)
		exec(t, "UPDATE tickets SET hold_expires_at = clock_timestamp() + ?::interval WHERE booking_id = ?", delay, id)
		exec(t, "UPDATE bookings SET expires_at = (SELECT min(hold_expires_at) FROM tickets WHERE booking_id = bookings.id) WHERE id = ?", id)

		results := together(2, func(i int) response {
			if i == 0 {
				return a.pay("alice", id, "success")
			}
			return a.reserve("bob", "k", items{"vip": 10})
		})

		alice, bob := results[0].status == http.StatusOK, results[1].status == http.StatusCreated
		if alice && bob {
			t.Fatal("both buyers got the same tickets")
		}
		if (charges.Load() == 1) != alice {
			t.Fatalf("alice confirmed: %v, charges: %d", alice, charges.Load())
		}
	}
}

// The three tests below let the hold run out while the payment is still running.

func TestLatePaymentCannotTakeTicketsBack(t *testing.T) {
	var a *api
	a = start(t, func(_ context.Context, _ string, _ int, _ bool) (bool, error) {
		expireHolds(t)
		expect(t, a.reserve("bob", "k", items{"vip": 1}), http.StatusCreated, "pending")
		return true, nil
	})
	id := a.reserve("alice", "k", items{"vip": 10}).Booking.ID

	expect(t, a.pay("alice", id, "success"), http.StatusConflict, "expired")
	expectRefunds(t, 1)
	a.expectAvailable("vip", 19)
}

func TestLatePaymentSucceedsIfNobodyClaimedTheTickets(t *testing.T) {
	a := start(t, func(context.Context, string, int, bool) (bool, error) {
		expireHolds(t)
		return true, nil
	})
	id := a.reserve("alice", "k", items{"vip": 2}).Booking.ID

	expect(t, a.pay("alice", id, "success"), http.StatusOK, "confirmed")
	expectRefunds(t, 0)
	a.expectAvailable("vip", 18)
}

func TestPaymentThatEndsAfterTheBookingWasGivenUpIsRefundedOnce(t *testing.T) {
	var a *api
	a = start(t, func(_ context.Context, id string, _ int, _ bool) (bool, error) {
		expireHolds(t)
		expect(t, a.get("alice", id), http.StatusOK, "expired") // gives the booking up
		return true, nil
	})
	id := a.reserve("alice", "k", items{"vip": 2}).Booking.ID

	expect(t, a.pay("alice", id, "success"), http.StatusConflict, "expired")
	expectRefunds(t, 1)
	a.expectAvailable("vip", 20)
}
