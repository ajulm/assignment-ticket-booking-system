package ticket

import (
	"errors"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// All changes to tickets happen in this file. Every function that takes a `tx` must
// run inside a transaction, because row locks last only until it ends.

// ErrSoldOut means a tier has fewer free tickets than requested.
var ErrSoldOut = errors.New("not enough tickets left")

// ErrUnknown means a chosen ticket does not exist in the tier.
var ErrUnknown = errors.New("unknown ticket")

// TakenError means that tickets the buyer chose are not free.
type TakenError struct{ Labels []string }

func (e *TakenError) Error() string {
	return "no longer available: " + strings.Join(e.Labels, ", ")
}

// isFree matches tickets that can be claimed. A hold that ran out counts as free
// although its row still says "held": no job updates it at that moment, the next
// claim does. It uses the database clock, so API servers cannot disagree.
const isFree = "(status = 'available' OR (status = 'held' AND hold_expires_at < now()))"

// Claim puts a hold on `quantity` free tickets of a tier for a booking: the tickets
// in `picks`, which the buyer chose, and any others to make up the number. If that is
// not possible it returns an error. The caller must then roll back, so nobody gets
// part of an order.
//
// NO DOUBLE-BOOKING: this is where concurrent buyers compete. The query is
//
//	SELECT * FROM tickets WHERE tier_id = ? AND <free>
//	ORDER BY id LIMIT ? FOR UPDATE SKIP LOCKED
//
// with "AND id IN (picks)" for the chosen tickets.
//
//   - FOR UPDATE locks the chosen rows until the transaction ends, so no other
//     buyer can claim them in the meantime.
//   - SKIP LOCKED makes buyers pass over rows someone else is claiming and take the
//     next free ones. Nobody queues behind another buyer, and since claims never
//     wait for ticket locks, they cannot deadlock on them.
//   - If a row was changed and committed after our snapshot was taken, Postgres
//     checks the WHERE clause again on the new version once it has the lock (READ
//     COMMITTED, the default). A ticket that was just taken is not returned.
//
// Trade-off: skipped rows become free again if the other transaction rolls back.
// Close to selling out, a buyer can be told "sold out" slightly too early. We may
// briefly undersell, but never oversell. In the same way, a chosen ticket counts as
// taken while someone else is claiming it.
func Claim(tx *gorm.DB, bookingID, tierID string, quantity int, picks []int, expiresAt time.Time) error {
	lockFree := func() *gorm.DB {
		return tx.
			Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Where("tier_id = ?", tierID).
			Where(isFree).
			Order("id")
	}

	var free []Ticket
	if len(picks) > 0 {
		if err := lockFree().Where("id IN ?", picks).Find(&free).Error; err != nil {
			return err
		}
		if len(free) < len(picks) {
			return explainMissing(tx, tierID, picks, free)
		}
	}
	if rest := quantity - len(picks); rest > 0 {
		query := lockFree().Limit(rest)
		if len(picks) > 0 {
			query = query.Where("id NOT IN ?", picks)
		}
		var others []Ticket
		if err := query.Find(&others).Error; err != nil {
			return err
		}
		if len(others) < rest {
			return ErrSoldOut
		}
		free = append(free, others...)
	}

	for i := range free {
		if free[i].Status == StatusHeld {
			if err := apply(tx, free[i:i+1], eventExpire); err != nil {
				return err
			}
		}
	}
	if err := apply(tx, free, eventHold); err != nil {
		return err
	}
	return update(tx, free, map[string]any{
		"status": StatusHeld, "booking_id": bookingID, "hold_expires_at": expiresAt,
	})
}

// explainMissing returns the error for chosen tickets that could not be locked.
func explainMissing(tx *gorm.DB, tierID string, picks []int, locked []Ticket) error {
	missing := slices.Clone(picks)
	for _, t := range locked {
		missing = slices.DeleteFunc(missing, func(id int) bool { return id == t.ID })
	}
	var labels []string
	err := tx.Model(&Ticket{}).Where("tier_id = ? AND id IN ?", tierID, missing).
		Order("id").Pluck("label", &labels).Error
	if err != nil {
		return err
	}
	if len(labels) < len(missing) {
		return ErrUnknown
	}
	return &TakenError{labels}
}

// LockOwned locks and returns the tickets a booking still owns. That can be fewer
// than it reserved: once a hold has run out, other buyers may claim them.
func LockOwned(tx *gorm.DB, bookingID string) ([]Ticket, error) {
	var owned []Ticket
	err := tx.
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("booking_id = ?", bookingID).
		Order("id").
		Find(&owned).Error
	return owned, err
}

// The functions below expect tickets that were returned by LockOwned in the same
// transaction.

// Extend moves the end of a hold. The tickets stay held.
func Extend(tx *gorm.DB, tickets []Ticket, expiresAt time.Time) error {
	return update(tx, tickets, map[string]any{"hold_expires_at": expiresAt})
}

// Confirm turns held tickets into sold ones.
func Confirm(tx *gorm.DB, tickets []Ticket) error {
	if err := apply(tx, tickets, eventConfirm); err != nil {
		return err
	}
	return update(tx, tickets, map[string]any{"status": StatusSold, "hold_expires_at": nil})
}

// Release puts tickets back on sale before their hold has run out.
func Release(tx *gorm.DB, tickets []Ticket) error {
	return putBack(tx, tickets, eventRelease)
}

// Expire puts tickets back on sale after their hold has run out.
func Expire(tx *gorm.DB, tickets []Ticket) error {
	return putBack(tx, tickets, eventExpire)
}

func putBack(tx *gorm.DB, tickets []Ticket, event string) error {
	if err := apply(tx, tickets, event); err != nil {
		return err
	}
	return update(tx, tickets, map[string]any{
		"status": StatusAvailable, "booking_id": nil, "hold_expires_at": nil,
	})
}

// apply runs an event through the state machine for each ticket, in memory. An
// illegal event returns an error, which rolls back the caller's transaction.
func apply(tx *gorm.DB, tickets []Ticket, event string) error {
	for i := range tickets {
		status, err := next(tx.Statement.Context, tickets[i].Status, event)
		if err != nil {
			return err
		}
		tickets[i].Status = status
	}
	return nil
}

func update(tx *gorm.DB, tickets []Ticket, values map[string]any) error {
	if len(tickets) == 0 {
		return nil
	}
	ids := make([]int, len(tickets))
	for i, t := range tickets {
		ids[i] = t.ID
	}
	return tx.Model(&Ticket{}).Where("id IN ?", ids).Updates(values).Error
}
