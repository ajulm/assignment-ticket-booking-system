package ticket

import (
	"context"
	"encoding/json"
	"sync/atomic"
	"time"

	"golang.org/x/sync/singleflight"
	"gorm.io/gorm"
)

const (
	// cacheTTL must stay below the two seconds that the UI countdown runs longer
	// than the hold. Then a buyer whose countdown ends sees up-to-date tickets.
	cacheTTL = time.Second

	queryTimeout = 5 * time.Second
)

type tierView struct {
	ID         string       `json:"id"`
	Name       string       `json:"name"`
	PriceCents int          `json:"priceCents"`
	Available  int          `json:"available"`
	Tickets    []ticketView `json:"tickets"`
}

type ticketView struct {
	ID    int    `json:"id"`
	Label string `json:"label"`
}

// Availability lists the free tickets, kept in memory for a second.
//
// Each API server has its own copy. Sharing one, e.g. in Redis, would save only a
// few queries per second and add a service to run.
//
// The list is for display only. A ticket shown here may be gone by the time the
// user books it; Claim decides that, and it always asks Postgres.
type Availability struct {
	db     *gorm.DB
	cached atomic.Pointer[snapshot]
	group  singleflight.Group
}

type snapshot struct {
	body    []byte
	expires time.Time
}

func NewAvailability(db *gorm.DB) *Availability {
	return &Availability{db: db}
}

// JSON returns the response body for the ticket list.
func (a *Availability) JSON(ctx context.Context) ([]byte, error) {
	if body := a.fresh(); body != nil {
		return body, nil
	}

	// Everyone who gets here at the same time shares one query, so an expired list
	// does not send thousands of requests to Postgres.
	result := a.group.DoChan("", func() (any, error) {
		// The result is shared, so it must not depend on the first caller staying.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), queryTimeout)
		defer cancel()
		return a.load(ctx)
	})
	select {
	case r := <-result:
		if r.Err != nil {
			return nil, r.Err
		}
		return r.Val.([]byte), nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// fresh returns the cached list, or nil if there is none or it is too old.
func (a *Availability) fresh() []byte {
	if s := a.cached.Load(); s != nil && time.Now().Before(s.expires) {
		return s.body
	}
	return nil
}

func (a *Availability) load(ctx context.Context) ([]byte, error) {
	// Another request may have loaded the list since the caller looked.
	if body := a.fresh(); body != nil {
		return body, nil
	}

	// Counted from before the query, so the data is never older than cacheTTL.
	expires := time.Now().Add(cacheTTL)
	tiers, err := a.query(ctx)
	if err != nil {
		return nil, err
	}
	body, err := json.Marshal(map[string]any{"tiers": tiers})
	if err != nil {
		return nil, err
	}
	a.cached.Store(&snapshot{body, expires})
	return body, nil
}

func (a *Availability) query(ctx context.Context) ([]tierView, error) {
	var tiers []Tier
	err := a.db.WithContext(ctx).
		Preload("Tickets", func(db *gorm.DB) *gorm.DB { return db.Where(isFree).Order("id") }).
		Order("price_cents DESC").
		Find(&tiers).Error
	if err != nil {
		return nil, err
	}

	views := make([]tierView, len(tiers))
	for i, tier := range tiers {
		tickets := make([]ticketView, len(tier.Tickets))
		for j, t := range tier.Tickets {
			tickets[j] = ticketView{ID: t.ID, Label: t.Label}
		}
		views[i] = tierView{
			ID: tier.ID, Name: tier.Name, PriceCents: tier.PriceCents,
			Available: len(tickets), Tickets: tickets,
		}
	}
	return views, nil
}
