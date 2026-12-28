package ticket

import (
	"log/slog"
	"net/http"

	"ticketapp/internal/web"
)

// RegisterRoutes adds GET /api/tickets.
func RegisterRoutes(mux *http.ServeMux, availability *Availability) {
	mux.HandleFunc("GET /api/tickets", func(w http.ResponseWriter, r *http.Request) {
		body, err := availability.JSON(r.Context())
		if err != nil {
			web.WriteError(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if _, err := w.Write(body); err != nil {
			slog.Debug("write response", "error", err)
		}
	})
}
