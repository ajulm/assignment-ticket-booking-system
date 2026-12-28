package server

import (
	"log/slog"
	"net/http"
	"time"
)

// quiet paths are requested all the time, by health checks and by every open tab.
// They are only logged when they fail.
var quiet = map[string]bool{"/api/health": true, "/api/tickets": true}

// logRequests logs one line per request. Headers and bodies are left out, because
// they contain user data.
func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		recorder := &statusRecorder{w, http.StatusOK}
		next.ServeHTTP(recorder, r)

		if quiet[r.URL.Path] && recorder.status < 400 {
			return
		}
		level := slog.LevelInfo
		// If the client has gone away, a 5xx is not a fault of the server.
		if recorder.status >= 500 && r.Context().Err() == nil {
			level = slog.LevelError
		}
		slog.Log(r.Context(), level, "request", "method", r.Method, "path", r.URL.Path,
			"status", recorder.status, "ms", time.Since(start).Milliseconds())
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (w *statusRecorder) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}
