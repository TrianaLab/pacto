package dashboard

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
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
}

// Holding is the one undo window rule (cold test 13 B1). A write that carries
// X-Pacto-Hold is answered 202 with its hold id at once and runs after
// HoldWindow, unless DELETE /api/holds/{id} cancels it first; GET
// /api/holds/{id} reads its state and, once sent, its answer. Nothing waits on
// the page: the server keeps the write, so leaving needs no flush. The id is
// random and unguessable: it is the only handle on the write.
func Holding(next http.Handler) http.Handler {
	h := &holds{m: map[string]*heldWrite{}, next: next, now: time.Now}
	return h
}

type holds struct {
	mu   sync.Mutex
	m    map[string]*heldWrite
	next http.Handler
	now  func() time.Time
}

func (h *holds) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if id, ok := strings.CutPrefix(r.URL.Path, holdsPath); ok && id != "" {
		h.serveHold(w, r, id)
		return
	}
	if r.Header.Get(holdHeader) == "" || r.Method == http.MethodGet || r.Method == http.MethodHead {
		h.next.ServeHTTP(w, r)
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "could not read the write", http.StatusBadRequest)
		return
	}
	held := r.Clone(context.WithoutCancel(r.Context()))
	held.Header.Del(holdHeader)
	now := h.now()
	until := now.Add(HoldWindow)
	if at, err := strconv.ParseInt(r.Header.Get(holdAtHeader), 10, 64); err == nil && at > 0 {
		until = time.UnixMilli(at).Add(HoldWindow)
	}
	run := func() *httptest.ResponseRecorder {
		req := held.Clone(held.Context())
		req.Body = io.NopCloser(bytes.NewReader(body))
		rec := httptest.NewRecorder()
		func() {
			defer func() {
				if v := recover(); v != nil {
					rec = httptest.NewRecorder()
					http.Error(rec, fmt.Sprintf("the held write failed: %v", v), http.StatusInternalServerError)
				}
			}()
			h.next.ServeHTTP(rec, req)
		}()
		return rec
	}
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
	hw := &heldWrite{State: "held", Until: until.UnixMilli()}
	h.mu.Lock()
	h.prune(now)
	h.m[id] = hw
	hw.timer = time.AfterFunc(until.Sub(now), func() { h.fire(hw, run) })
	h.mu.Unlock()
	writeHoldJSON(w, http.StatusAccepted, map[string]any{"hold": map[string]any{"id": id, "until": hw.Until}})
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
	hw.State, hw.Status, hw.Body, hw.ContentType, hw.ended = "sent", rec.Code, rec.Body.String(), rec.Header().Get("Content-Type"), h.now()
	h.mu.Unlock()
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
		hw.State, hw.ended = "cancelled", h.now()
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
