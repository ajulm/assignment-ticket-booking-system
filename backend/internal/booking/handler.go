package booking

import (
	"net/http"

	"ticketapp/internal/web"
)

type handler struct {
	service *Service
}

// RegisterRoutes adds the /api/bookings routes.
func RegisterRoutes(mux *http.ServeMux, service *Service) {
	h := handler{service}
	mux.HandleFunc("POST /api/bookings", h.reserve)
	mux.HandleFunc("GET /api/bookings/{id}", h.get)
	mux.HandleFunc("POST /api/bookings/{id}/pay", h.pay)
	mux.HandleFunc("POST /api/bookings/{id}/cancel", h.cancel)
}

func (h handler) reserve(w http.ResponseWriter, r *http.Request) {
	userID, err := requireHeader(r, "X-User-Id")
	if err != nil {
		web.WriteError(w, err)
		return
	}
	key, err := requireHeader(r, "Idempotency-Key")
	if err != nil {
		web.WriteError(w, err)
		return
	}
	items, picks, err := parseReserve(r)
	if err != nil {
		web.WriteError(w, err)
		return
	}

	view, created, err := h.service.Reserve(r.Context(), userID, key, items, picks)
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	respond(w, status, view, err)
}

func (h handler) get(w http.ResponseWriter, r *http.Request) {
	userID, bookingID, err := parseTarget(r)
	if err != nil {
		web.WriteError(w, err)
		return
	}
	view, err := h.service.Get(r.Context(), userID, bookingID)
	respond(w, http.StatusOK, view, err)
}

func (h handler) pay(w http.ResponseWriter, r *http.Request) {
	userID, bookingID, err := parseTarget(r)
	if err != nil {
		web.WriteError(w, err)
		return
	}
	accept, err := parsePay(r)
	if err != nil {
		web.WriteError(w, err)
		return
	}

	view, err := h.service.Pay(r.Context(), userID, bookingID, accept)
	status := http.StatusConflict // expired or cancelled
	switch view.Status {
	case StatusConfirmed:
		status = http.StatusOK
	case StatusPaying: // by another request
		status = http.StatusAccepted
	case StatusDeclined:
		status = http.StatusPaymentRequired
	}
	respond(w, status, view, err)
}

func (h handler) cancel(w http.ResponseWriter, r *http.Request) {
	userID, bookingID, err := parseTarget(r)
	if err != nil {
		web.WriteError(w, err)
		return
	}
	view, err := h.service.Cancel(r.Context(), userID, bookingID)
	status := http.StatusConflict // too late to cancel
	if view.Status == StatusCancelled {
		status = http.StatusOK
	}
	respond(w, status, view, err)
}

func respond(w http.ResponseWriter, status int, view View, err error) {
	if err != nil {
		web.WriteError(w, err)
		return
	}
	web.WriteJSON(w, status, map[string]View{"booking": view})
}
