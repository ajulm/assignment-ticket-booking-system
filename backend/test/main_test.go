// Package test runs the API against a real Postgres.
package test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"

	"github.com/joho/godotenv"
	"gorm.io/gorm"

	"ticketapp/internal/booking"
	"ticketapp/internal/server"
	"ticketapp/internal/testdb"
	"ticketapp/internal/ticket"
)

var (
	db  *gorm.DB
	ctx = context.Background()
)

func TestMain(m *testing.M) {
	_ = godotenv.Load("../.env") // optional: the variables may already be set
	var err error
	db, err = testdb.Create(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, "prepare test database:", err)
		os.Exit(1)
	}
	os.Exit(m.Run())
}

type api struct {
	t   *testing.T
	url string
}

type response struct {
	status  int
	Booking booking.View `json:"booking"`
	Error   string       `json:"error"`
}

type items map[string]int

// accept is a payment that is decided at once.
func accept(_ context.Context, _ string, _ int, ok bool) (bool, error) { return ok, nil }

// start resets all data and starts an API with the given payment provider.
func start(t *testing.T, charge booking.ChargeFunc) *api {
	t.Helper()
	exec(t, "DELETE FROM outbox")
	exec(t, "UPDATE tickets SET status = 'available', booking_id = NULL, hold_expires_at = NULL")
	exec(t, "DELETE FROM bookings")

	srv := httptest.NewServer(server.Routes(
		ticket.NewAvailability(db), booking.NewService(db, charge),
	))
	t.Cleanup(srv.Close)
	return &api{t, srv.URL}
}

func (a *api) call(method, path, user, key string, body any) response {
	a.t.Helper()
	encoded, _ := json.Marshal(body)
	req, _ := http.NewRequest(method, a.url+path, bytes.NewReader(encoded))
	req.Header.Set("X-User-Id", user)
	req.Header.Set("Idempotency-Key", key)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Errorf("%s %s: %v", method, path, err)
		return response{}
	}
	defer res.Body.Close()
	out := response{status: res.StatusCode}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		a.t.Errorf("%s %s: invalid JSON: %v", method, path, err)
	}
	return out
}

func (a *api) reserve(user, key string, order items) response {
	a.t.Helper()
	list := []map[string]any{}
	for tier, quantity := range order {
		list = append(list, map[string]any{"tier": tier, "quantity": quantity})
	}
	return a.call("POST", "/api/bookings", user, key, map[string]any{"items": list})
}

func (a *api) pay(user, id, result string) response {
	a.t.Helper()
	return a.call("POST", "/api/bookings/"+id+"/pay", user, "", map[string]string{"simulatePayment": result})
}

func (a *api) cancel(user, id string) response {
	a.t.Helper()
	return a.call("POST", "/api/bookings/"+id+"/cancel", user, "", nil)
}

func (a *api) get(user, id string) response {
	a.t.Helper()
	return a.call("GET", "/api/bookings/"+id, user, "", nil)
}

// listed returns how many tickets of a tier the API lists, possibly from its cache.
func (a *api) listed(tier string) int {
	a.t.Helper()
	res, err := http.Get(a.url + "/api/tickets")
	if err != nil {
		a.t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		a.t.Fatal(err)
	}
	return availableIn(a.t, body, tier)
}

// expectAvailable checks the current number of free tickets, without the cache.
func (a *api) expectAvailable(tier string, want int) {
	a.t.Helper()
	body, err := ticket.NewAvailability(db).JSON(ctx)
	if err != nil {
		a.t.Fatal(err)
	}
	if got := availableIn(a.t, body, tier); got != want {
		a.t.Errorf("%s: %d tickets available, want %d", tier, got, want)
	}
}

func availableIn(t *testing.T, ticketList []byte, tier string) int {
	t.Helper()
	var body struct {
		Tiers []struct {
			ID        string
			Available int
			Tickets   []struct{ Label string }
		}
	}
	if err := json.Unmarshal(ticketList, &body); err != nil {
		t.Fatal(err)
	}
	for _, entry := range body.Tiers {
		if entry.ID == tier {
			if entry.Available != len(entry.Tickets) {
				t.Errorf("%s: available is %d but %d tickets are listed", tier, entry.Available, len(entry.Tickets))
			}
			return entry.Available
		}
	}
	t.Fatalf("tier %s is not listed", tier)
	return 0
}

func expect(t *testing.T, r response, status int, bookingStatus string) {
	t.Helper()
	if r.status != status || r.Booking.Status != bookingStatus {
		t.Fatalf("got HTTP %d, booking %q, error %q; want HTTP %d, booking %q",
			r.status, r.Booking.Status, r.Error, status, bookingStatus)
	}
}

func expectRefunds(t *testing.T, want int) {
	t.Helper()
	if got := count(t, "SELECT count(*) FROM outbox"); got != want {
		t.Errorf("%d refunds requested, want %d", got, want)
	}
}

// expireHolds makes all current holds look as if they ran out a minute ago.
func expireHolds(t *testing.T) {
	t.Helper()
	exec(t, "UPDATE bookings SET expires_at = expires_at - interval '2 minutes'")
	exec(t, "UPDATE tickets SET hold_expires_at = hold_expires_at - interval '2 minutes'")
}

func exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if err := db.Exec(sql, args...).Error; err != nil {
		t.Fatal(err)
	}
}

func count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := db.Raw(sql, args...).Scan(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

// together runs fn n times at once and returns all results.
func together[T any](n int, fn func(i int) T) []T {
	results := make([]T, n)
	ready := make(chan struct{})
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			<-ready
			results[i] = fn(i)
		})
	}
	close(ready)
	wg.Wait()
	return results
}
