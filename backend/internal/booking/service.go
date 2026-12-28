package booking

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"

	"ticketapp/internal/outbox"
	"ticketapp/internal/ticket"
	"ticketapp/internal/web"
)

const (
	// holdDuration is how long a buyer has to pay. The UI counts down from two
	// seconds more, so its countdown never ends before the hold does.
	holdDuration = 60 * time.Second

	// paymentHold replaces the remaining hold once payment starts, so the tickets
	// cannot expire while the buyer is being charged. It must be longer than
	// chargeTimeout and finalizeTimeout together.
	paymentHold     = 30 * time.Second
	chargeTimeout   = 10 * time.Second
	finalizeTimeout = 5 * time.Second
)

// ChargeFunc charges a buyer and reports whether the payment was accepted. An error
// means the outcome is unknown.
type ChargeFunc func(ctx context.Context, bookingID string, cents int, accept bool) (bool, error)

// Service books tickets in short transactions. None is open while the buyer thinks
// or pays; in between, the "held" status protects the tickets:
//
//	Reserve   holds the tickets
//	Pay       marks the booking as paying, charges, then finalizes
//	finalize  turns the hold into a sale, or releases the tickets
//
// If a server dies in between, the hold runs out and the tickets are free again.
type Service struct {
	db     *gorm.DB
	charge ChargeFunc
}

func NewService(db *gorm.DB, charge ChargeFunc) *Service {
	return &Service{db: db, charge: charge}
}

// Reserve holds tickets for a new booking, all or nothing. If the idempotency key
// was used before, it returns that booking and created is false.
func (s *Service) Reserve(ctx context.Context, userID, key string, items Items, picks Picks) (view View, created bool, err error) {
	var bookingID string
	var total int
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		now, err := databaseNow(tx)
		if err != nil {
			return err
		}
		total, err = price(tx, items)
		if err != nil {
			return err
		}

		b := Booking{
			UserID: userID, IdempotencyKey: key, Items: items, Picks: picks, TotalCents: total,
			Status: StatusPending, ExpiresAt: now.Add(holdDuration),
		}
		created, err = insertOnce(tx, &b)
		if err != nil {
			return err
		}
		if !created {
			bookingID, err = findOriginal(tx, userID, key, items, picks)
			return err
		}
		bookingID = b.ID

		for _, tierID := range slices.Sorted(maps.Keys(items)) {
			err := ticket.Claim(tx, b.ID, tierID, items[tierID], picks[tierID], b.ExpiresAt)
			if errors.Is(err, ticket.ErrSoldOut) {
				slog.Info("sold out", "tier", tierID)
				// Rolls back the booking too, so the same key can be tried again.
				return &web.Error{
					Status: http.StatusConflict, Code: "sold_out",
					Message: "Not enough tickets left in tier " + tierID,
				}
			}
			var taken *ticket.TakenError
			if errors.As(err, &taken) {
				slog.Info("tickets taken", "tier", tierID, "tickets", taken.Labels)
				return &web.Error{
					Status: http.StatusConflict, Code: "ticket_taken",
					Message: "Just taken by someone else: " + strings.Join(taken.Labels, ", "),
				}
			}
			if errors.Is(err, ticket.ErrUnknown) {
				return web.Invalid("Unknown ticket in tier " + tierID)
			}
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return View{}, false, err
	}
	if created {
		slog.Info("booking reserved", "booking", bookingID, "items", items, "cents", total)
	}
	view, err = s.Get(ctx, userID, bookingID)
	return view, created, err
}

// Pay charges the buyer and settles the booking. Only the request that moves the
// booking from pending to paying charges; any other gets the current status.
func (s *Service) Pay(ctx context.Context, userID, bookingID string, accept bool) (View, error) {
	b, started, err := s.startPayment(ctx, userID, bookingID)
	if err != nil {
		return View{}, err
	}
	if started {
		// From here on the buyer may be charged, so the booking has to be settled
		// even if they close the tab and the request is cancelled.
		if err := s.chargeAndFinalize(context.WithoutCancel(ctx), b, accept); err != nil {
			return View{}, err
		}
	}
	return s.Get(ctx, userID, bookingID)
}

func (s *Service) startPayment(ctx context.Context, userID, bookingID string) (b Booking, started bool, err error) {
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		b, err = lockOwn(tx, userID, bookingID)
		if err != nil || b.Status != StatusPending {
			return err
		}
		now, err := databaseNow(tx)
		if err != nil {
			return err
		}
		owned, err := ticket.LockOwned(tx, b.ID)
		if err != nil {
			return err
		}

		// Check ownership too: another buyer may claim a ticket at the very moment
		// the hold ends. Never charge without having all tickets.
		if now.After(b.ExpiresAt) || len(owned) < b.Items.count() {
			return expire(tx, &b, owned)
		}

		started = true
		expiresAt := now.Add(paymentHold)
		if err := ticket.Extend(tx, owned, expiresAt); err != nil {
			return err
		}
		return tx.Model(&Booking{}).Where("id = ?", b.ID).
			Updates(map[string]any{"status": StatusPaying, "expires_at": expiresAt}).Error
	})
	if err != nil {
		return b, false, err
	}
	if started {
		slog.Info("booking paying", "booking", b.ID)
	}
	logSettled(b)
	return b, started, nil
}

type outcome int

const (
	paid outcome = iota
	declined
	unknown // the provider did not answer, so the buyer may have been charged
)

func (s *Service) chargeAndFinalize(ctx context.Context, b Booking, accept bool) error {
	chargeCtx, cancel := context.WithTimeout(ctx, chargeTimeout)
	defer cancel()

	result := declined
	accepted, err := s.charge(chargeCtx, b.ID, b.TotalCents, accept)
	if err != nil {
		slog.Warn("payment outcome unknown, releasing tickets", "booking", b.ID, "error", err)
		result = unknown
	} else if accepted {
		result = paid
	}

	finalizeCtx, cancel := context.WithTimeout(ctx, finalizeTimeout)
	defer cancel()
	return s.finalize(finalizeCtx, b.ID, result)
}

// finalize settles a booking once the payment has ended. The booking, its tickets
// and a refund, if one is due, change in one transaction.
func (s *Service) finalize(ctx context.Context, bookingID string, result outcome) error {
	var b Booking
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) (err error) {
		b, err = lock(tx, bookingID)
		if err != nil {
			return err
		}
		if b.Status != StatusPaying {
			// The payment took so long that the booking was given up. It is final.
			if result == declined {
				return nil
			}
			return outbox.AddRefund(tx, b.ID, b.TotalCents)
		}
		owned, err := ticket.LockOwned(tx, b.ID)
		if err != nil {
			return err
		}

		// An expired hold that nobody else claimed is still good to confirm.
		if result == paid && len(owned) == b.Items.count() {
			if err := ticket.Confirm(tx, owned); err != nil {
				return err
			}
			return setStatus(tx, &b, StatusConfirmed)
		}

		if err := ticket.Release(tx, owned); err != nil {
			return err
		}
		if result != declined {
			if err := outbox.AddRefund(tx, b.ID, b.TotalCents); err != nil {
				return err
			}
		}
		if result == paid { // but some tickets were lost
			return setStatus(tx, &b, StatusExpired)
		}
		return setStatus(tx, &b, StatusDeclined)
	})
	if err != nil {
		return err
	}
	logSettled(b)
	return nil
}

// Cancel releases the tickets of a pending booking. A booking in any other status
// stays as it is; the returned status tells the caller which it was.
func (s *Service) Cancel(ctx context.Context, userID, bookingID string) (View, error) {
	var b Booking
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) (err error) {
		b, err = lockOwn(tx, userID, bookingID)
		if err != nil || b.Status != StatusPending {
			return err
		}
		now, err := databaseNow(tx)
		if err != nil {
			return err
		}
		owned, err := ticket.LockOwned(tx, b.ID)
		if err != nil {
			return err
		}
		if now.After(b.ExpiresAt) {
			return expire(tx, &b, owned)
		}
		if err := ticket.Release(tx, owned); err != nil {
			return err
		}
		return setStatus(tx, &b, StatusCancelled)
	})
	if err != nil {
		return View{}, err
	}
	logSettled(b)
	return s.Get(ctx, userID, bookingID)
}

// Get returns a user's own booking. If its hold has run out in the meantime, the
// booking is settled first, so nobody sees "pending" forever.
func (s *Service) Get(ctx context.Context, userID, bookingID string) (View, error) {
	b, now, err := s.read(ctx, userID, bookingID)
	if err != nil {
		return View{}, err
	}
	if isOverdue(b, now) {
		if err := s.giveUp(ctx, b.ID); err != nil {
			return View{}, err
		}
		if b, now, err = s.read(ctx, userID, bookingID); err != nil {
			return View{}, err
		}
	}

	view := View{
		ID: b.ID, Status: b.Status, Items: b.Items, TotalCents: b.TotalCents, Tickets: []string{},
	}
	err = s.db.WithContext(ctx).Model(&ticket.Ticket{}).
		Where("booking_id = ?", b.ID).Order("id").Pluck("label", &view.Tickets).Error
	if err != nil {
		return View{}, err
	}
	if b.Status == StatusPending {
		seconds := max(0, int(math.Ceil(b.ExpiresAt.Sub(now).Seconds())))
		view.ExpiresInSeconds = &seconds
	}
	return view, nil
}

func (s *Service) read(ctx context.Context, userID, bookingID string) (b Booking, now time.Time, err error) {
	db := s.db.WithContext(ctx)
	err = db.Where("id = ? AND user_id = ?", bookingID, userID).Take(&b).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return b, now, errNotFound
	}
	if err != nil {
		return b, now, err
	}
	now, err = databaseNow(db)
	return b, now, err
}

// SweepStuckPayments settles bookings whose server died while charging. Without it,
// the refund would wait until someone looks at the booking.
func (s *Service) SweepStuckPayments(ctx context.Context) error {
	var ids []string
	err := s.db.WithContext(ctx).Model(&Booking{}).
		Where("status = ? AND expires_at < now()", StatusPaying).
		Order("expires_at").Limit(100).
		Pluck("id", &ids).Error
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := s.giveUp(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

// giveUp expires a booking that is overdue. It checks again under the lock, since
// the booking may have been settled since the caller looked.
func (s *Service) giveUp(ctx context.Context, bookingID string) error {
	var b Booking
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) (err error) {
		b, err = lock(tx, bookingID)
		if err != nil {
			return err
		}
		now, err := databaseNow(tx)
		if err != nil || !isOverdue(b, now) {
			return err
		}
		owned, err := ticket.LockOwned(tx, b.ID)
		if err != nil {
			return err
		}
		return expire(tx, &b, owned)
	})
	if err != nil {
		return err
	}
	logSettled(b)
	return nil
}

// logSettled logs the final status of a booking if it has just been set. Call it
// after the transaction, so nothing is logged that was rolled back.
func logSettled(b Booking) {
	if b.settled {
		slog.Info("booking "+b.Status, "booking", b.ID)
	}
}

func isOverdue(b Booking, now time.Time) bool {
	return (b.Status == StatusPending || b.Status == StatusPaying) && now.After(b.ExpiresAt)
}

// expire ends an unfinished booking and frees the tickets it still owns. If payment
// had started, the buyer may have been charged, so a refund is requested as well.
func expire(tx *gorm.DB, b *Booking, owned []ticket.Ticket) error {
	if err := ticket.Expire(tx, owned); err != nil {
		return err
	}
	if b.Status == StatusPaying {
		if err := outbox.AddRefund(tx, b.ID, b.TotalCents); err != nil {
			return err
		}
	}
	return setStatus(tx, b, StatusExpired)
}
