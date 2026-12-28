// Package booking reserves tickets, takes the payment and settles the result.
package booking

import "time"

const (
	StatusPending   = "pending"   // tickets held, waiting for the buyer to pay
	StatusPaying    = "paying"    // one request is charging the buyer
	StatusConfirmed = "confirmed" // paid, tickets sold
	StatusDeclined  = "declined"  // payment failed
	StatusCancelled = "cancelled" // given up by the buyer
	StatusExpired   = "expired"   // the hold ran out
)

// Items is the requested quantity per tier ID, e.g. {"vip": 2, "ga": 1}.
type Items map[string]int

// Picks are the IDs of the tickets the buyer chose per tier, in ascending order. The
// server picks the rest of the quantity.
type Picks map[string][]int

func (items Items) count() int {
	total := 0
	for _, quantity := range items {
		total += quantity
	}
	return total
}

type Booking struct {
	ID             string `gorm:"default:gen_random_uuid()"`
	UserID         string
	IdempotencyKey string
	Items          Items `gorm:"serializer:json"`
	Picks          Picks `gorm:"serializer:json"`
	TotalCents     int
	Status         string
	ExpiresAt      time.Time

	settled bool // set by setStatus; not a column
}

// View is a booking as the API returns it.
type View struct {
	ID         string `json:"id"`
	Status     string `json:"status"`
	Items      Items  `json:"items"`
	TotalCents int    `json:"totalCents"`
	// Labels of the tickets that are held by or sold to this booking.
	Tickets []string `json:"tickets"`
	// Only set while pending. Seconds instead of a timestamp, so that a wrong clock
	// on the user's device does not matter.
	ExpiresInSeconds *int `json:"expiresInSeconds,omitempty"`
}
