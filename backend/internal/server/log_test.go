package server

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLogRequests(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	for _, test := range []struct {
		path   string
		status int
		want   string // empty: nothing is logged
	}{
		{"/api/bookings", 201, `level=INFO msg=request method=POST path=/api/bookings status=201`},
		{"/api/bookings", 409, `level=INFO msg=request method=POST path=/api/bookings status=409`},
		{"/api/bookings", 500, `level=ERROR msg=request method=POST path=/api/bookings status=500`},
		{"/api/tickets", 200, ``},
		{"/api/tickets", 500, `level=ERROR msg=request method=POST path=/api/tickets status=500`},
		{"/api/health", 200, ``},
	} {
		logs.Reset()
		handler := logRequests(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(test.status)
		}))
		req := httptest.NewRequest("POST", test.path, nil)
		req.Header.Set("X-User-Id", "alice")
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)

		if res.Code != test.status {
			t.Errorf("%s: client got %d, want %d", test.path, res.Code, test.status)
		}
		got := logs.String()
		if (test.want == "" && got != "") || !strings.Contains(got, test.want) {
			t.Errorf("%s %d: logged %q, want %q", test.path, test.status, got, test.want)
		}
		if strings.Contains(got, "alice") {
			t.Errorf("user ID was logged: %q", got)
		}
	}
}
