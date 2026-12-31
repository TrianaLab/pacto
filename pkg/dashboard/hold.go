package dashboard

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"time"
)

// HoldWindow is the Undo window of every write the dashboard offers Undo for
// (cold test 13 B1): the server keeps the write that long, so a person who
// leaves the page has nothing left to send.
const HoldWindow = 10 * time.Second

// holdHeader marks a write the server holds for HoldWindow before it runs it.
// holdAtHeader, when present, is when the person made the write (Unix ms): the
// demo replays a kept write with it, and a write whose window has passed runs
// at once.
const (
	holdHeader   = "X-Pacto-Hold"
	holdAtHeader = "X-Pacto-At"
	holdsPath    = "/api/holds/"
	// holdKeep is how long a finished hold stays readable for its page.
	holdKeep = 10 * time.Minute
	// maxHeldBody is the largest write the server holds: the API's own body
	// limit (huma's default), answered 413 above it.
	maxHeldBody = 1 << 20
	// maxHolds bounds every hold the server keeps, held or finished, and
	// maxHoldsPerCaller the writes one caller holds at once; a write over
	// either is answered 429.
	maxHolds          = 128
	maxHoldsPerCaller = 16
)

// heldWrite is one write in its window, then what it answered.
type heldWrite struct {
	State       string `json:"state"` // held, sent or cancelled
	Until       int64  `json:"until"` // Unix ms the window ends
	Status      int    `json:"status,omitempty"`
	Body        string `json:"body,omitempty"`
	ContentType string `json:"contentType,omitempty"`
	timer       *time.Timer
	ended       time.Time
	caller      string
}

// Holding is the one undo window rule (cold test 13 B1). A write that carries
// X-Pacto-Hold is answered 202 with its hold id at once and runs after
// HoldWindow, unless DELETE /api/holds/{id} cancels it first; GET
// /api/holds/{id} reads its state and, once sent, its answer. Nothing waits on
// the page: the server keeps the write, so leaving needs no flush. The id is
// random and unguessable: it is the only handle on the write. Like every
// host's handler (withRequest), next's operations read their request
// (requestFrom), so a host that serves them through Holding (the demo) never
// hands a step a nil request.
func Holding(next http.Handler) http.Handler {
	return holding(withRequest(next), nil, nil)
}

// holding is Holding that holds only a write of a caller who (who) names
// signed in, and runs it once its window ends through reauth, which
// resolves the caller again from the request (the identity layer's
// middleware): a write whose session ended since runs nothing and records
// what the identity layer answered. A nil who holds every write, a nil
// reauth runs it as it was signed in.
func holding(next http.Handler, who func(*http.Request) (string, bool), reauth func(http.Handler) http.Handler) http.Handler {
	if who == nil {
		who = func(*http.Request) (string, bool) { return "", true }
	}
	run := next
	if reauth != nil {
		run = reauth(next)
	}
	return &holds{m: map[string]*heldWrite{}, next: next, run: run, who: who, now: time.Now}
}

type holds struct {
	mu   sync.Mutex
	m    map[string]*heldWrite
	next http.Handler
	run  http.Handler
	who  func(*http.Request) (string, bool)
	now  func() time.Time
}

func (h *holds) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if id, ok := strings.CutPrefix(r.URL.Path, holdsPath); ok && id != "" {
		h.serveHold(w, r, id)
		return
	}
	caller, signedIn := h.who(r)
	if !holdable(r, signedIn) {
		// only a signed-in caller's API write is held; any other runs as itself
		h.next.ServeHTTP(w, r)
		return
	}
	body, ok := readHeld(w, r)
	if !ok {
		return
	}
	held := r.Clone(context.WithoutCancel(r.Context()))
	held.Header.Del(holdHeader)
	now := h.now()
	until := holdUntil(r, now)
	run := func() *httptest.ResponseRecorder { return h.runHeld(held, body) }
	// a write whose window passed already (a kept write replayed after it) runs now and answers as itself
	if !until.After(now) {
		rec := run()
		for k, v := range rec.Header() {
			w.Header()[k] = v
		}
		w.WriteHeader(rec.Code)
		_, _ = w.Write(rec.Body.Bytes())
		return
	}
	id := holdID()
	hw := &heldWrite{State: "held", Until: until.UnixMilli(), caller: caller}
	h.mu.Lock()
	h.prune(now)
	if !h.room(caller) {
		h.mu.Unlock()
		http.Error(w, "too many writes are held: wait for one to end and send it again", http.StatusTooManyRequests)
		return
	}
	h.m[id] = hw
	hw.timer = time.AfterFunc(until.Sub(now), func() { h.fire(hw, run) })
	h.mu.Unlock()
	writeHoldJSON(w, http.StatusAccepted, map[string]any{"hold": map[string]any{"id": id, "until": hw.Until}})
}

// holdable reports whether r is a write the server holds: only a signed-in caller's API write that asks to be held;
// any other runs as itself.
func holdable(r *http.Request, signedIn bool) bool {
	return r.Header.Get(holdHeader) != "" && r.Method != http.MethodGet && r.Method != http.MethodHead && strings.HasPrefix(r.URL.Path, "/api/") && signedIn
}

// readHeld reads the write's body, answering the refusal itself when it is too large or unreadable.
func readHeld(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxHeldBody))
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &tooBig):
		http.Error(w, "the write is larger than the server holds", http.StatusRequestEntityTooLarge)
		return nil, false
	case err != nil:
		http.Error(w, "could not read the write", http.StatusBadRequest)
		return nil, false
	}
	return body, true
}

// holdUntil is when the write's window ends: HoldWindow from now, or from when a kept write replayed was made (never
// past now+HoldWindow).
func holdUntil(r *http.Request, now time.Time) time.Time {
	if at, err := strconv.ParseInt(r.Header.Get(holdAtHeader), 10, 64); err == nil && at > 0 && time.UnixMilli(at).Before(now) {
		return time.UnixMilli(at).Add(HoldWindow)
	}
	return now.Add(HoldWindow)
}

// runHeld runs the held write with its body; a panic answers 500 with what failed.
func (h *holds) runHeld(held *http.Request, body []byte) (rec *httptest.ResponseRecorder) {
	req := held.Clone(held.Context())
	req.Body = io.NopCloser(bytes.NewReader(body))
	rec = httptest.NewRecorder()
	defer func() {
		if v := recover(); v != nil {
			rec = httptest.NewRecorder()
			http.Error(rec, fmt.Sprintf("the held write failed: %v", v), http.StatusInternalServerError)
		}
	}()
	h.run.ServeHTTP(rec, req)
	return rec
}

// fire runs a held write once its window ends. A cancel that won the lock
// first (its timer had fired already) leaves it unsent.
func (h *holds) fire(hw *heldWrite, run func() *httptest.ResponseRecorder) {
	h.mu.Lock()
	if hw.State != "held" {
		h.mu.Unlock()
		return
	}
	hw.State = "sending"
	h.mu.Unlock()
	rec := run()
	h.mu.Lock()
	hw.State, hw.Status, hw.Body, hw.ContentType, hw.ended, hw.timer = "sent", rec.Code, rec.Body.String(), rec.Header().Get("Content-Type"), h.now(), nil
	h.mu.Unlock()
}

// room says whether caller may hold one more write: fewer than maxHolds
// kept in all and fewer than maxHoldsPerCaller of theirs still unsent; the
// caller holds mu.
func (h *holds) room(caller string) bool {
	mine := 0
	for _, hw := range h.m {
		if hw.caller == caller && hw.ended.IsZero() {
			mine++
		}
	}
	return len(h.m) < maxHolds && mine < maxHoldsPerCaller
}

// serveHold reads (GET) or cancels (DELETE) one held write.
func (h *holds) serveHold(w http.ResponseWriter, r *http.Request, id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	hw := h.m[id]
	if hw == nil {
		http.Error(w, "no held write has this id: it ended long ago or never was", http.StatusNotFound)
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeHoldJSON(w, http.StatusOK, hw)
	case http.MethodDelete:
		if hw.State != "held" {
			// sent already (or on its way): the page takes it back with the write's own undo
			writeHoldJSON(w, http.StatusConflict, hw)
			return
		}
		hw.timer.Stop()
		hw.State, hw.ended, hw.timer = "cancelled", h.now(), nil
		writeHoldJSON(w, http.StatusOK, hw)
	default:
		http.Error(w, "a held write is read or cancelled", http.StatusMethodNotAllowed)
	}
}

// prune drops finished holds older than holdKeep; the caller holds mu.
func (h *holds) prune(now time.Time) {
	for id, hw := range h.m {
		if !hw.ended.IsZero() && now.Sub(hw.ended) > holdKeep {
			delete(h.m, id)
		}
	}
}

func holdID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b) // crypto/rand.Read never fails (Go 1.24+)
	return hex.EncodeToString(b)
}

func writeHoldJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
