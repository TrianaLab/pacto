package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestPanickingRequestAnswers500 pins what keeps the tab's engine alive: in the
// browser a panic that escapes a request ends the Go program, and every later
// call fails with "Go program has already exited". A panicking handler answers
// 500 and is reported, as net/http does on a real server, and a panicking timer
// is reported instead of ending the program.
func TestPanickingRequestAnswers500(t *testing.T) {
	var got []string
	old := reportPanic
	reportPanic = func(msg string) { got = append(got, msg) }
	t.Cleanup(func() { reportPanic = old })

	h := recovering(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") }))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/fleet/map?x=1", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status %d, want 500", rec.Code)
	}
	if len(got) != 1 || !strings.Contains(got[0], "GET /api/fleet/map?x=1") || !strings.Contains(got[0], "boom") {
		t.Fatalf("report %q", got)
	}

	guarded("org tick", func() { panic("tick") })()
	if len(got) != 2 || !strings.Contains(got[1], "org tick") || !strings.Contains(got[1], "tick") {
		t.Fatalf("timer report %q", got)
	}
}
