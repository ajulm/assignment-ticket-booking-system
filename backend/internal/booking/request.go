package booking

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"ticketapp/internal/web"
)

const (
	maxPerTier      = 10
	maxHeaderLength = 200
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)

// parseReserve reads a body like
// {"items": [{"tier": "vip", "quantity": 2, "ticketIds": [3]}]}.
func parseReserve(r *http.Request) (Items, Picks, error) {
	var body struct {
		Items []struct {
			Tier      string `json:"tier"`
			Quantity  int    `json:"quantity"`
			TicketIDs []int  `json:"ticketIds"`
		} `json:"items"`
	}
	if err := decode(r, &body); err != nil {
		return nil, nil, err
	}
	if len(body.Items) == 0 {
		return nil, nil, web.Invalid("items must be a non-empty array")
	}

	items, picks := Items{}, Picks{}
	for _, item := range body.Items {
		if _, ok := items[item.Tier]; ok {
			return nil, nil, web.Invalid("Tier is listed more than once: " + item.Tier)
		}
		if item.Quantity < 1 || item.Quantity > maxPerTier {
			return nil, nil, web.Invalid(fmt.Sprintf("quantity must be from 1 to %d", maxPerTier))
		}
		items[item.Tier] = item.Quantity

		if len(item.TicketIDs) == 0 {
			continue
		}
		if len(item.TicketIDs) > item.Quantity {
			return nil, nil, web.Invalid("quantity must include all ticketIds")
		}
		slices.Sort(item.TicketIDs) // the order does not matter for the idempotency key
		if len(slices.Compact(slices.Clone(item.TicketIDs))) < len(item.TicketIDs) {
			return nil, nil, web.Invalid("ticketIds must be different")
		}
		if item.TicketIDs[0] < 1 || item.TicketIDs[len(item.TicketIDs)-1] > math.MaxInt32 {
			return nil, nil, web.Invalid("Unknown ticket in tier " + item.Tier)
		}
		picks[item.Tier] = item.TicketIDs
	}
	return items, picks, nil
}

// parsePay reads a body like {"simulatePayment": "success"} and returns whether the
// simulated payment is accepted.
func parsePay(r *http.Request) (accept bool, err error) {
	var body struct {
		SimulatePayment string `json:"simulatePayment"`
	}
	if err := decode(r, &body); err != nil {
		return false, err
	}
	switch body.SimulatePayment {
	case "success":
		return true, nil
	case "failure":
		return false, nil
	}
	return false, web.Invalid(`simulatePayment must be "success" or "failure"`)
}

func decode(r *http.Request, into any) error {
	err := json.NewDecoder(r.Body).Decode(into)
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return &web.Error{
			Status: http.StatusRequestEntityTooLarge, Code: "too_large", Message: "Request body is too large",
		}
	}
	if err != nil {
		return web.Invalid("Request body is not valid JSON for this request")
	}
	return nil
}

func requireHeader(r *http.Request, name string) (string, error) {
	value := strings.TrimSpace(r.Header.Get(name))
	if value == "" || len(value) > maxHeaderLength || !utf8.ValidString(value) {
		return "", web.Invalid(fmt.Sprintf("%s header is required (at most %d bytes)", name, maxHeaderLength))
	}
	return value, nil
}

// parseTarget returns the user and the booking a request is about. Users are mocked:
// the client simply says who it is.
func parseTarget(r *http.Request) (userID, bookingID string, err error) {
	userID, err = requireHeader(r, "X-User-Id")
	if err != nil {
		return "", "", err
	}
	bookingID = r.PathValue("id")
	if !uuidPattern.MatchString(bookingID) {
		return "", "", errNotFound
	}
	return userID, bookingID, nil
}
