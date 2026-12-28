// Package server wires the routes into an HTTP server.
package server

import (
	"net/http"
	"time"

	"ticketapp/internal/booking"
	"ticketapp/internal/ticket"
	"ticketapp/internal/web"
)

const maxBodyBytes = 64 << 10

// New returns a server that is ready to listen on the given port.
func New(port string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              ":" + port,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		// Longer than a payment may take (10 s charge, 5 s finalize).
		WriteTimeout: 20 * time.Second,
		IdleTimeout:  60 * time.Second,
	}
}

// Routes returns the handler for the whole API.
func Routes(availability *ticket.Availability, bookings *booking.Service) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", health)
	ticket.RegisterRoutes(mux, availability)
	booking.RegisterRoutes(mux, bookings)
	return http.MaxBytesHandler(logRequests(mux), maxBodyBytes)
}

func health(w http.ResponseWriter, _ *http.Request) {
	web.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
