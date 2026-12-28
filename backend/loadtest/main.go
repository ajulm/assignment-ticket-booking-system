// Command loadtest measures how long reserve and pay take with many buyers at once.
//
// It uses the test database, filled with extra tickets, and runs the API in the same
// process. The result is a sanity check on one machine, not a production load test.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/joho/godotenv"

	"ticketapp/internal/booking"
	"ticketapp/internal/payment"
	"ticketapp/internal/server"
	"ticketapp/internal/testdb"
	"ticketapp/internal/ticket"
)

func main() {
	buyers := flag.Int("buyers", 50, "buyers at the same time")
	bookings := flag.Int("bookings", 2000, "bookings in total")
	flag.Parse()
	slog.SetLogLoggerLevel(slog.LevelWarn) // no line per request
	if err := run(*buyers, *bookings); err != nil {
		log.Fatal(err)
	}
}

func run(buyers, bookings int) error {
	_ = godotenv.Load() // optional: the variables may already be set
	db, err := testdb.Create(context.Background())
	if err != nil {
		return err
	}
	err = db.Exec(`INSERT INTO tickets (tier_id, label)
		SELECT 'ga', 'LOAD-' || n FROM generate_series(1, ?::int) AS n`, bookings).Error
	if err != nil {
		return err
	}
	srv := httptest.NewServer(server.Routes(
		ticket.NewAvailability(db), booking.NewService(db, payment.Charge),
	))
	defer srv.Close()
	client := &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: buyers}}

	var (
		mu           sync.Mutex
		reserve, pay []time.Duration
		firstErr     error
		next         = make(chan int)
		wg           sync.WaitGroup
		began        = time.Now()
	)
	for range buyers {
		wg.Go(func() {
			for i := range next {
				r, p, err := book(client, srv.URL, fmt.Sprintf("buyer-%d", i))
				mu.Lock()
				if err != nil && firstErr == nil {
					firstErr = err
				}
				reserve, pay = append(reserve, r), append(pay, p)
				mu.Unlock()
			}
		})
	}
	for i := range bookings {
		next <- i
	}
	close(next)
	wg.Wait()
	if firstErr != nil {
		return firstErr
	}

	elapsed := time.Since(began)
	fmt.Printf("%d bookings, %d buyers at a time, %.1f s, %.0f bookings/s\n",
		bookings, buyers, elapsed.Seconds(), float64(bookings)/elapsed.Seconds())
	report("reserve", reserve)
	report("pay (includes 100 ms simulated payment)", pay)
	return nil
}

func book(client *http.Client, url, user string) (reserve, pay time.Duration, err error) {
	start := time.Now()
	id, err := post(client, url+"/api/bookings", user,
		`{"items":[{"tier":"ga","quantity":1}]}`, http.StatusCreated)
	reserve = time.Since(start)
	if err != nil {
		return reserve, 0, err
	}

	start = time.Now()
	_, err = post(client, url+"/api/bookings/"+id+"/pay", user,
		`{"simulatePayment":"success"}`, http.StatusOK)
	return reserve, time.Since(start), err
}

func post(client *http.Client, url, user, body string, want int) (bookingID string, err error) {
	req, err := http.NewRequest("POST", url, strings.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("X-User-Id", user)
	req.Header.Set("Idempotency-Key", "load")
	res, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	answer, err := io.ReadAll(res.Body)
	if err != nil {
		return "", err
	}
	if res.StatusCode != want {
		return "", fmt.Errorf("POST %s: HTTP %d: %s", url, res.StatusCode, answer)
	}
	var parsed struct{ Booking booking.View }
	err = json.Unmarshal(answer, &parsed)
	return parsed.Booking.ID, err
}

func report(name string, times []time.Duration) {
	slices.Sort(times)
	at := func(percent int) time.Duration {
		return times[(len(times)-1)*percent/100].Round(time.Millisecond)
	}
	fmt.Printf("%-42s p50 %-7s p95 %-7s max %s\n", name, at(50), at(95), at(100))
}
