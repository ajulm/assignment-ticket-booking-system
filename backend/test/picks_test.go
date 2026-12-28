package test

import (
	"math"
	"net/http"
	"slices"
	"testing"
)

// pick reserves `quantity` VIP tickets, including the ones with the given labels.
func (a *api) pick(user, key string, quantity int, labels ...string) response {
	a.t.Helper()
	ids := make([]int, len(labels))
	for i, label := range labels {
		ids[i] = count(a.t, "SELECT id FROM tickets WHERE label = ?", label)
	}
	return a.pickIDs(user, key, quantity, ids...)
}

func (a *api) pickIDs(user, key string, quantity int, ids ...int) response {
	a.t.Helper()
	return a.call("POST", "/api/bookings", user, key, map[string]any{
		"items": []any{map[string]any{"tier": "vip", "quantity": quantity, "ticketIds": ids}},
	})
}

func TestChosenTicketsAreReserved(t *testing.T) {
	a := start(t, accept)
	r := a.pick("alice", "k", 3, "VIP-001", "VIP-007")
	expect(t, r, http.StatusCreated, "pending")
	if want := []string{"VIP-001", "VIP-002", "VIP-007"}; !slices.Equal(r.Booking.Tickets, want) {
		t.Errorf("tickets are %v, want %v", r.Booking.Tickets, want)
	}
}

func TestTakenTicketRefusesTheWholeOrder(t *testing.T) {
	a := start(t, accept)
	a.pick("bob", "k", 1, "VIP-007")

	r := a.pick("alice", "k", 3, "VIP-006", "VIP-007")
	if r.status != http.StatusConflict || r.Error != "ticket_taken" {
		t.Fatalf("got HTTP %d %q, want 409 ticket_taken", r.status, r.Error)
	}
	a.expectAvailable("vip", 19)

	// Nothing was saved, so the key is still free. A hold that ran out can be taken.
	expireHolds(t)
	expect(t, a.pick("alice", "k", 1, "VIP-007"), http.StatusCreated, "pending")
}

func TestIdempotencyKeyCoversChosenTickets(t *testing.T) {
	a := start(t, accept)
	first := a.pick("alice", "k", 2, "VIP-003", "VIP-004")
	again := a.pick("alice", "k", 2, "VIP-004", "VIP-003")
	expect(t, again, http.StatusOK, "pending")
	if again.Booking.ID != first.Booking.ID {
		t.Error("the same key created another booking")
	}
	for name, r := range map[string]response{
		"other ticket": a.pick("alice", "k", 2, "VIP-003", "VIP-005"),
		"any tickets":  a.reserve("alice", "k", items{"vip": 2}),
	} {
		if r.status != http.StatusUnprocessableEntity {
			t.Errorf("%s: HTTP %d, want 422", name, r.status)
		}
	}
}

func TestInvalidPicks(t *testing.T) {
	a := start(t, accept)
	vip := count(t, "SELECT id FROM tickets WHERE label = 'VIP-001'")
	ga := count(t, "SELECT id FROM tickets WHERE label = 'GA-001'")
	for name, r := range map[string]response{
		"more than quantity": a.pickIDs("alice", "k", 1, vip, vip+1),
		"twice":              a.pickIDs("alice", "k", 2, vip, vip),
		"other tier":         a.pickIDs("alice", "k", 1, ga),
		"unknown":            a.pickIDs("alice", "k", 1, 999_999),
		"zero":               a.pickIDs("alice", "k", 1, 0),
		"too large":          a.pickIDs("alice", "k", 1, math.MaxInt32+1),
	} {
		if r.status != http.StatusBadRequest {
			t.Errorf("%s: HTTP %d, want 400", name, r.status)
		}
	}
	a.expectAvailable("vip", 20)
}

func TestManyBuyersChooseTheSameTicket(t *testing.T) {
	a := start(t, accept)
	won := 0
	for _, r := range together(50, func(i int) response { return a.pick(user(i), "k", 1, "VIP-005") }) {
		switch {
		case r.status == http.StatusCreated:
			won++
		case r.Error != "ticket_taken":
			t.Errorf("HTTP %d %q, want ticket_taken", r.status, r.Error)
		}
	}
	if won != 1 {
		t.Errorf("%d buyers got the ticket, want 1", won)
	}
	a.expectAvailable("vip", 19)
}

func TestOverlappingChoicesNeitherDeadlockNorOversell(t *testing.T) {
	a := start(t, accept)
	orders := [][]string{
		{"VIP-001", "VIP-002"}, {"VIP-002", "VIP-003"}, {"VIP-003", "VIP-001"}, {"VIP-003", "VIP-002"},
	}
	results := together(60, func(i int) response {
		if i%5 == 4 {
			return a.reserve(user(i), "k", items{"vip": 2}) // competes for the same tickets
		}
		return a.pick(user(i), "k", 3, orders[i%5]...)
	})

	held := 0
	labels := map[string]bool{}
	for _, r := range results {
		if r.status != http.StatusCreated && r.status != http.StatusConflict {
			t.Errorf("HTTP %d %s", r.status, r.Error)
		}
		held += len(r.Booking.Tickets)
		for _, label := range r.Booking.Tickets {
			labels[label] = true
		}
	}
	if held == 0 || held != len(labels) {
		t.Errorf("%d tickets reserved, but only %d different ones", held, len(labels))
	}
	a.expectAvailable("vip", 20-held)
}
