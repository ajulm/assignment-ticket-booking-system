// Package outbox makes sure that refunds are not lost when a server crashes.
//
// The event is saved in the same transaction as the booking change that causes it,
// so either both exist or neither does. A worker delivers it afterwards.
package outbox

import "time"

const typeRefundRequested = "refund_requested"

// Event is one side effect that still has to happen, or has happened.
type Event struct {
	ID            int64
	Type          string
	BookingID     string
	Payload       Payload `gorm:"serializer:json"`
	Attempts      int
	NextAttemptAt time.Time `gorm:"default:now()"`
	ProcessedAt   *time.Time
	LastError     *string
}

type Payload struct {
	AmountCents int `json:"amountCents"`
}

func (Event) TableName() string { return "outbox" }
