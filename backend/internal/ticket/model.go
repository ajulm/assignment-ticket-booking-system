// Package ticket owns the tickets: their states, who holds them and which are free.
package ticket

import "time"

type Tier struct {
	ID         string
	Name       string
	PriceCents int
	Tickets    []Ticket
}

// Ticket is one physical ticket. A CHECK constraint keeps BookingID and
// HoldExpiresAt consistent with Status.
type Ticket struct {
	ID            int
	TierID        string
	Label         string
	Status        string
	BookingID     *string
	HoldExpiresAt *time.Time
}
