package test

import (
	"bytes"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"ticketapp/internal/booking"
)

// Each status change is logged once, and nothing that was rolled back or repeated.
func TestBookingLogs(t *testing.T) {
	start(t, accept) // resets the data
	service := booking.NewService(db, accept)

	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	reserve := func(key string, quantity int) string {
		view, _, _ := service.Reserve(ctx, "alice", key, booking.Items{"vip": quantity}, booking.Picks{})
		return view.ID
	}
	must := func(_ booking.View, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	expectLogs := func(want ...string) {
		t.Helper()
		var got []string
		for line := range strings.Lines(logs.String()) {
			_, message, _ := strings.Cut(line, `msg="`)
			message, _, _ = strings.Cut(message, `"`)
			got = append(got, message)
		}
		if !slices.Equal(got, want) {
			t.Errorf("logged %q, want %q", got, want)
		}
		if strings.Contains(logs.String(), "alice") {
			t.Error("user ID was logged")
		}
		logs.Reset()
	}

	id := reserve("paid", 1)
	reserve("paid", 1)
	must(service.Pay(ctx, "alice", id, true))
	must(service.Pay(ctx, "alice", id, true))
	expectLogs("booking reserved", "booking paying", "booking confirmed")

	must(service.Pay(ctx, "alice", reserve("declined", 1), false))
	expectLogs("booking reserved", "booking paying", "booking declined")

	id = reserve("cancelled", 1)
	must(service.Cancel(ctx, "alice", id))
	must(service.Cancel(ctx, "alice", id))
	expectLogs("booking reserved", "booking cancelled")

	id = reserve("expired", 1)
	expireHolds(t)
	must(service.Get(ctx, "alice", id))
	must(service.Get(ctx, "alice", id))
	expectLogs("booking reserved", "booking expired")

	reserve("too many", 20) // one VIP ticket is sold
	expectLogs("sold out")
}
