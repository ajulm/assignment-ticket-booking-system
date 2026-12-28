package test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestReserveThenPay(t *testing.T) {
	a := start(t, accept)

	r := a.reserve("alice", "k", items{"vip": 2, "ga": 1})
	expect(t, r, http.StatusCreated, "pending")
	if r.Booking.TotalCents != 21000 {
		t.Errorf("total is %d, want 21000", r.Booking.TotalCents)
	}
	if want := []string{"VIP-001", "VIP-002", "GA-001"}; !slices.Equal(r.Booking.Tickets, want) {
		t.Errorf("tickets are %v, want %v", r.Booking.Tickets, want)
	}
	a.expectAvailable("vip", 18) // held tickets are already off sale

	paid := a.pay("alice", r.Booking.ID, "success")
	expect(t, paid, http.StatusOK, "confirmed")
	if len(paid.Booking.Tickets) != 3 || paid.Booking.ExpiresInSeconds != nil {
		t.Errorf("unexpected confirmed booking: %+v", paid.Booking)
	}
	expect(t, a.pay("alice", r.Booking.ID, "success"), http.StatusOK, "confirmed")

	// A sale is final: the end of the original hold does not bring tickets back.
	expireHolds(t)
	a.expectAvailable("vip", 18)
	a.expectAvailable("ga", 199)
}

func TestCountdown(t *testing.T) {
	a := start(t, accept)
	r := a.reserve("alice", "k", items{"vip": 1})
	if s := r.Booking.ExpiresInSeconds; s == nil || *s != 60 {
		t.Fatalf("countdown starts at %v, want 60", s)
	}

	exec(t, "UPDATE bookings SET expires_at = expires_at - interval '20 seconds'")
	got := a.get("alice", r.Booking.ID)
	if s := got.Booking.ExpiresInSeconds; s == nil || *s < 38 || *s > 40 {
		t.Fatalf("20 s later the countdown is %v, want about 40", s)
	}
}

func TestPayAfterExpiryIsRefusedWithoutCharging(t *testing.T) {
	charged := false
	a := start(t, func(context.Context, string, int, bool) (bool, error) {
		charged = true
		return true, nil
	})
	r := a.reserve("alice", "k", items{"vip": 2})
	expireHolds(t)
	a.expectAvailable("vip", 20) // free again although nothing has updated the rows

	expect(t, a.pay("alice", r.Booking.ID, "success"), http.StatusConflict, "expired")
	if charged {
		t.Error("the buyer was charged")
	}
	expectRefunds(t, 0)
	expect(t, a.cancel("alice", r.Booking.ID), http.StatusConflict, "expired")
}

func TestReadingAnExpiredBookingSettlesIt(t *testing.T) {
	a := start(t, accept)
	r := a.reserve("alice", "k", items{"vip": 2})
	expireHolds(t)

	expect(t, a.get("alice", r.Booking.ID), http.StatusOK, "expired")
	if n := count(t, "SELECT count(*) FROM tickets WHERE status <> 'available'"); n != 0 {
		t.Errorf("%d tickets are not available", n)
	}
}

func TestDeclinedPaymentReleasesTickets(t *testing.T) {
	a := start(t, accept)
	r := a.reserve("alice", "k", items{"vip": 2})

	declined := a.pay("alice", r.Booking.ID, "failure")
	expect(t, declined, http.StatusPaymentRequired, "declined")
	if len(declined.Booking.Tickets) != 0 {
		t.Errorf("declined booking still has %v", declined.Booking.Tickets)
	}
	a.expectAvailable("vip", 20)
	expectRefunds(t, 0)
}

func TestUnknownPaymentOutcomeReleasesTicketsAndRefunds(t *testing.T) {
	a := start(t, func(context.Context, string, int, bool) (bool, error) {
		return false, errors.New("timeout")
	})
	r := a.reserve("alice", "k", items{"vip": 2})

	expect(t, a.pay("alice", r.Booking.ID, "success"), http.StatusPaymentRequired, "declined")
	a.expectAvailable("vip", 20)
	expectRefunds(t, 1)
}

func TestCancel(t *testing.T) {
	a := start(t, accept)
	r := a.reserve("alice", "k", items{"vip": 2})

	expect(t, a.cancel("alice", r.Booking.ID), http.StatusOK, "cancelled")
	expect(t, a.cancel("alice", r.Booking.ID), http.StatusOK, "cancelled")
	a.expectAvailable("vip", 20)
	expect(t, a.pay("alice", r.Booking.ID, "success"), http.StatusConflict, "cancelled")

	bought := a.reserve("alice", "k2", items{"vip": 1})
	a.pay("alice", bought.Booking.ID, "success")
	expect(t, a.cancel("alice", bought.Booking.ID), http.StatusConflict, "confirmed")
}

func TestOrderIsAllOrNothing(t *testing.T) {
	a := start(t, accept)
	a.reserve("bob", "k1", items{"vip": 10})
	a.reserve("bob", "k2", items{"vip": 9})

	r := a.reserve("alice", "k", items{"ga": 1, "vip": 2})
	if r.status != http.StatusConflict || r.Error != "sold_out" {
		t.Fatalf("got HTTP %d %q, want 409 sold_out", r.status, r.Error)
	}
	a.expectAvailable("vip", 1)
	a.expectAvailable("ga", 200)

	// Nothing was saved, so the key is still free.
	expect(t, a.reserve("alice", "k", items{"vip": 1}), http.StatusCreated, "pending")
}

func TestIdempotencyKey(t *testing.T) {
	a := start(t, accept)
	first := a.reserve("alice", "k", items{"ga": 1})

	again := a.reserve("alice", "k", items{"ga": 1})
	expect(t, again, http.StatusOK, "pending")
	if again.Booking.ID != first.Booking.ID {
		t.Error("the same key created another booking")
	}
	if r := a.reserve("alice", "k", items{"ga": 2}); r.status != http.StatusUnprocessableEntity {
		t.Errorf("key reused for a different order: HTTP %d, want 422", r.status)
	}
	expect(t, a.reserve("bob", "k", items{"ga": 1}), http.StatusCreated, "pending")
	a.expectAvailable("ga", 198)
}

func TestBookingsArePrivate(t *testing.T) {
	a := start(t, accept)
	id := a.reserve("alice", "k", items{"ga": 1}).Booking.ID

	for name, r := range map[string]response{
		"get":       a.get("bob", id),
		"pay":       a.pay("bob", id, "success"),
		"cancel":    a.cancel("bob", id),
		"not an id": a.get("alice", "nope"),
	} {
		if r.status != http.StatusNotFound {
			t.Errorf("%s: HTTP %d, want 404", name, r.status)
		}
	}
	expect(t, a.get("alice", id), http.StatusOK, "pending")
}

func TestInvalidRequests(t *testing.T) {
	a := start(t, accept)
	item := func(tier any, quantity any) map[string]any {
		return map[string]any{"tier": tier, "quantity": quantity}
	}
	for name, list := range map[string]any{
		"no items":            []any{},
		"not a list":          "vip",
		"null item":           []any{nil},
		"zero quantity":       []any{item("vip", 0)},
		"negative quantity":   []any{item("vip", -1)},
		"fractional quantity": []any{item("vip", 1.5)},
		"quantity as text":    []any{item("vip", "1")},
		"too many":            []any{item("vip", 11)},
		"unknown tier":        []any{item("backstage", 1)},
		"tier listed twice":   []any{item("ga", 1), item("ga", 1)},
	} {
		r := a.call("POST", "/api/bookings", "alice", "k", map[string]any{"items": list})
		if r.status != http.StatusBadRequest {
			t.Errorf("%s: HTTP %d, want 400", name, r.status)
		}
	}

	good := map[string]any{"items": []any{item("ga", 1)}}
	if r := a.call("POST", "/api/bookings", "", "k", good); r.status != http.StatusBadRequest {
		t.Errorf("no user: HTTP %d, want 400", r.status)
	}
	if r := a.call("POST", "/api/bookings", "alice", "", good); r.status != http.StatusBadRequest {
		t.Errorf("no idempotency key: HTTP %d, want 400", r.status)
	}
	huge := map[string]any{"items": []any{item(strings.Repeat("x", 70_000), 1)}}
	if r := a.call("POST", "/api/bookings", "alice", "k", huge); r.status != http.StatusRequestEntityTooLarge {
		t.Errorf("huge body: HTTP %d, want 413", r.status)
	}

	id := a.reserve("alice", "ok", items{"ga": 1}).Booking.ID
	if r := a.pay("alice", id, "maybe"); r.status != http.StatusBadRequest {
		t.Errorf("unknown payment result: HTTP %d, want 400", r.status)
	}
}

func TestBookingSettlesWhenTheClientDisconnects(t *testing.T) {
	charging := make(chan struct{})
	disconnected := make(chan struct{})
	a := start(t, func(ctx context.Context, _ string, _ int, _ bool) (bool, error) {
		close(charging)
		<-disconnected
		time.Sleep(100 * time.Millisecond) // time for the server to notice
		return true, ctx.Err()
	})
	id := a.reserve("alice", "k", items{"vip": 1}).Booking.ID

	reqCtx, disconnect := context.WithCancel(ctx)
	go func() {
		<-charging
		disconnect()
		close(disconnected)
	}()
	req, _ := http.NewRequestWithContext(reqCtx, "POST", a.url+"/api/bookings/"+id+"/pay",
		strings.NewReader(`{"simulatePayment":"success"}`))
	req.Header.Set("X-User-Id", "alice")
	if res, err := http.DefaultClient.Do(req); err == nil {
		res.Body.Close()
		t.Fatal("the request was not cancelled")
	}

	for range 50 {
		if a.get("alice", id).Booking.Status == "confirmed" {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("the booking was not confirmed")
}
