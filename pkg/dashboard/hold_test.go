package dashboard

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// holdServer counts the writes that reached the handler and answers each with its body.
func holdServer(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var n atomic.Int32
	srv := httptest.NewServer(Holding(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/panic" {
			panic("boom")
		}
		b, _ := io.ReadAll(r.Body)
		n.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write(b)
	})))
	t.Cleanup(srv.Close)
	return srv, &n
}

func holdDo(t *testing.T, method, url, body string, hdr map[string]string) (int, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest(method, url, strings.NewReader(body))
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	var out map[string]any
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

// TestHoldingRunsAfterTheWindowWithNoPage: the write runs on the server once
// its window ends, though nobody reads or keeps the page (cold test 13 B1).
func TestHoldingRunsAfterTheWindowWithNoPage(t *testing.T) {
	srv, n := holdServer(t)
	// the window counts from X-Pacto-At: one that ends in 50 ms
	at := strconv.FormatInt(time.Now().Add(50*time.Millisecond-HoldWindow).UnixMilli(), 10)
	code, out := holdDo(t, http.MethodPost, srv.URL+"/api/x", `{"a":1}`, map[string]string{holdHeader: "1", holdAtHeader: at})
	if code != http.StatusAccepted || n.Load() != 0 {
		t.Fatalf("held write answered %d and ran %d times, want 202 and 0", code, n.Load())
	}
	id := out["hold"].(map[string]any)["id"].(string)
	deadline := time.Now().Add(5 * time.Second)
	for {
		_, st := holdDo(t, http.MethodGet, srv.URL+holdsPath+id, "", nil)
		if st["state"] == "sent" {
			if st["status"].(float64) != http.StatusCreated || st["body"] != `{"a":1}` {
				t.Fatalf("sent hold = %v", st)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the held write never ran: %v", st)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if code, _ := holdDo(t, http.MethodDelete, srv.URL+holdsPath+id, "", nil); code != http.StatusConflict {
		t.Fatalf("cancel after send = %d, want 409", code)
	}
}

// TestHoldingCancelInsideTheWindow: Undo inside the window writes nothing.
func TestHoldingCancelInsideTheWindow(t *testing.T) {
	srv, n := holdServer(t)
	_, out := holdDo(t, http.MethodPost, srv.URL+"/api/x", `{}`, map[string]string{holdHeader: "1"})
	id := out["hold"].(map[string]any)["id"].(string)
	if code, st := holdDo(t, http.MethodDelete, srv.URL+holdsPath+id, "", nil); code != http.StatusOK || st["state"] != "cancelled" {
		t.Fatalf("cancel = %d %v", code, st)
	}
	if _, st := holdDo(t, http.MethodGet, srv.URL+holdsPath+id, "", nil); st["state"] != "cancelled" || n.Load() != 0 {
		t.Fatalf("after cancel: %v, ran %d", st, n.Load())
	}
	if code, _ := holdDo(t, http.MethodPut, srv.URL+holdsPath+id, "", nil); code != http.StatusMethodNotAllowed {
		t.Fatalf("PUT on a hold = %d", code)
	}
	if code, _ := holdDo(t, http.MethodGet, srv.URL+holdsPath+"nope", "", nil); code != http.StatusNotFound {
		t.Fatalf("unknown hold = %d", code)
	}
}

// TestHoldingPassThroughAndReplay: an unheld write and a read pass through; a
// kept write replayed after its window runs at once and answers as itself.
func TestHoldingPassThroughAndReplay(t *testing.T) {
	srv, n := holdServer(t)
	if code, _ := holdDo(t, http.MethodPost, srv.URL+"/api/x", `{"b":2}`, nil); code != http.StatusCreated {
		t.Fatalf("plain write = %d", code)
	}
	if code, _ := holdDo(t, http.MethodGet, srv.URL+"/api/x", "", map[string]string{holdHeader: "1"}); code != http.StatusCreated {
		t.Fatalf("held read = %d", code)
	}
	old := strconv.FormatInt(time.Now().Add(-time.Minute).UnixMilli(), 10)
	code, out := holdDo(t, http.MethodPost, srv.URL+"/api/x", `{"c":3}`, map[string]string{holdHeader: "1", holdAtHeader: old})
	if code != http.StatusCreated || out["c"].(float64) != 3 || n.Load() != 3 {
		t.Fatalf("replayed write = %d %v (ran %d)", code, out, n.Load())
	}
	if code, _ := holdDo(t, http.MethodPost, srv.URL+"/panic", `{}`, map[string]string{holdHeader: "1", holdAtHeader: old}); code != http.StatusInternalServerError {
		t.Fatalf("panicking held write = %d, want 500", code)
	}
}

// TestHoldingPrunesEndedHolds: a finished hold is dropped after holdKeep.
func TestHoldingPrunesEndedHolds(t *testing.T) {
	h := Holding(http.NotFoundHandler()).(*holds)
	h.m["old"] = &heldWrite{State: "sent", ended: time.Now().Add(-2 * holdKeep)}
	h.m["live"] = &heldWrite{State: "held"}
	h.prune(time.Now())
	if _, ok := h.m["old"]; ok {
		t.Fatal("an ended hold outlived holdKeep")
	}
	if _, ok := h.m["live"]; !ok {
		t.Fatal("a held write was pruned")
	}
	// a cancel that won the lock before a fired timer: the write stays unsent
	cancelled := &heldWrite{State: "cancelled"}
	h.fire(cancelled, func() *httptest.ResponseRecorder { t.Fatal("a cancelled write ran"); return nil })
	if cancelled.State != "cancelled" {
		t.Fatalf("state = %s", cancelled.State)
	}
}

type errBody struct{}

func (errBody) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

// TestHoldingUnreadableBody: a write whose body cannot be read is refused.
func TestHoldingUnreadableBody(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/x", errBody{})
	req.Header.Set(holdHeader, "1")
	Holding(http.NotFoundHandler()).ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unreadable body = %d", rec.Code)
	}
}
