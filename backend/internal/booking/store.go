package booking

import (
	"errors"
	"maps"
	"net/http"
	"slices"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"ticketapp/internal/ticket"
	"ticketapp/internal/web"
)

var errNotFound = &web.Error{
	Status: http.StatusNotFound, Code: "not_found", Message: "Booking not found",
}

// databaseNow returns the time at which the transaction started. All expiry checks
// use it instead of time.Now(), so servers with different clocks agree.
func databaseNow(tx *gorm.DB) (time.Time, error) {
	var now time.Time
	err := tx.Raw("SELECT now()").Scan(&now).Error
	return now, err
}

// insertOnce saves a new booking, or returns false if this user has already used
// the idempotency key.
//
// IDEMPOTENCY: the query is INSERT ... ON CONFLICT DO NOTHING on the unique
// (user_id, idempotency_key), so only one of several identical requests inserts. If
// another one is mid-transaction, this waits for it. When that one commits, we get
// no row. When it rolls back (sold out), we insert and make our own attempt.
func insertOnce(tx *gorm.DB, b *Booking) (bool, error) {
	result := tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}, {Name: "idempotency_key"}},
		DoNothing: true,
	}).Create(b)
	return result.RowsAffected == 1, result.Error
}

// findOriginal returns the ID of the booking a key was first used for.
func findOriginal(tx *gorm.DB, userID, key string, items Items, picks Picks) (string, error) {
	var original Booking
	err := tx.Where("user_id = ? AND idempotency_key = ?", userID, key).Take(&original).Error
	if err != nil {
		return "", err
	}
	if !maps.Equal(original.Items, items) || !maps.EqualFunc(original.Picks, picks, slices.Equal) {
		return "", &web.Error{
			Status:  http.StatusUnprocessableEntity,
			Code:    "idempotency_key_reused",
			Message: "This Idempotency-Key was already used for a different order",
		}
	}
	return original.ID, nil
}

// lock reads a booking and locks its row until the transaction ends. Every status
// change starts with this, so competing requests go one after the other and each
// sees what the previous one did.
func lock(tx *gorm.DB, bookingID string) (Booking, error) {
	var b Booking
	err := tx.
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ?", bookingID).
		Take(&b).Error
	return b, err
}

// lockOwn is lock for a booking that must belong to the user.
func lockOwn(tx *gorm.DB, userID, bookingID string) (Booking, error) {
	b, err := lock(tx.Where("user_id = ?", userID), bookingID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return b, errNotFound
	}
	return b, err
}

// setStatus gives a booking its final status.
func setStatus(tx *gorm.DB, b *Booking, status string) error {
	b.Status = status
	b.settled = true
	return tx.Model(&Booking{}).Where("id = ?", b.ID).Update("status", status).Error
}

// price adds up an order. Prices always come from the database, not the client.
func price(tx *gorm.DB, items Items) (int, error) {
	var tiers []ticket.Tier
	if err := tx.Find(&tiers).Error; err != nil {
		return 0, err
	}
	prices := make(map[string]int, len(tiers))
	for _, tier := range tiers {
		prices[tier.ID] = tier.PriceCents
	}

	total := 0
	for tierID, quantity := range items {
		cents, ok := prices[tierID]
		if !ok {
			return 0, web.Invalid("Unknown tier: " + tierID)
		}
		total += cents * quantity
	}
	return total, nil
}
