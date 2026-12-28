// Package web holds small helpers shared by the HTTP handlers.
package web

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
)

// Error is an expected failure that is reported to the client as
// {"error": code, "message": message}.
type Error struct {
	Status  int
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Message }

// Invalid is a 400 error for a request that does not make sense.
func Invalid(message string) *Error {
	return &Error{http.StatusBadRequest, "invalid_request", message}
}

// WriteJSON sends body as JSON with the given status code.
func WriteJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Debug("write response", "error", err) // the client has gone away
	}
}

// WriteError reports err to the client. Details of unexpected errors are logged,
// not sent.
func WriteError(w http.ResponseWriter, err error) {
	var expected *Error
	if !errors.As(err, &expected) {
		if !errors.Is(err, context.Canceled) { // canceled: the client has gone away
			slog.Error("request failed", "error", err)
		}
		expected = &Error{http.StatusInternalServerError, "internal_error", "Something went wrong"}
	}
	WriteJSON(w, expected.Status, map[string]string{
		"error": expected.Code, "message": expected.Message,
	})
}
