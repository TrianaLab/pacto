package cli

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	pactomcp "github.com/trianalab/pacto/v4/internal/mcp"
)

// Bounds of the stateful /mcp sessions a live server opens for agents that
// subscribe to change topics.
const (
	// MaxMCPSessionsPerUser is how many sessions one reviewed user holds at
	// once; MaxMCPSessions how many the process holds. An initialize over
	// either is answered statelessly, with no subscriptions, never refused.
	MaxMCPSessionsPerUser = 4
	MaxMCPSessions        = 64
	// mcpSessionFor bounds how long one review names a session's caller: the
	// client initializes again and is reviewed again.
	mcpSessionFor = 15 * time.Minute
	// mcpSessionIdle closes a session no request reached for that long.
	mcpSessionIdle = 10 * time.Minute
	// mcpInitPeek is how much of a POST body is read to see whether it is an
	// initialize.
	mcpInitPeek = 64 << 10
)

// sessionGuard serves the stateful /mcp sessions: an initialize gets a
// server built for that session alone, and every later request of the
// session must come from the caller the apiserver reviewed at initialize,
// with the same rights, before its deadline. Any other request goes to the
// stateless handler exactly as before.
type sessionGuard struct {
	// build is the dedicated server of a session opened with ctx under id.
	build    func(ctx context.Context, id string) *mcpsdk.Server
	now      func() time.Time
	stateful http.Handler

	mu       sync.Mutex
	sessions map[string]*mcpSession
}

// mcpSession is one open session: its own server, whom it was opened for
// and until when.
type mcpSession struct {
	server   *mcpsdk.Server
	who      sessionCaller
	deadline time.Time
	// opening: the initialize is still being answered, so the server holds
	// no session yet.
	opening bool
}

// sessionCaller is what a session is bound to: a request whose review says
// anything else is another caller, or the same caller with other rights.
type sessionCaller struct {
	user, groups, class string
	writes, fleetOnly   bool
}

func sessionCallerOf(r reviewed) sessionCaller {
	return sessionCaller{user: r.person.User, groups: strings.Join(slices.Sorted(slices.Values(r.person.Groups)), "\n"), class: string(r.caller.Class),
		writes: r.writes, fleetOnly: r.fleetOnly}
}

type sessionServerKey struct{}

func newSessionGuard(build func(context.Context, string) *mcpsdk.Server) *sessionGuard {
	g := &sessionGuard{build: build, now: time.Now, sessions: map[string]*mcpSession{}}
	g.stateful = mcpsdk.NewStreamableHTTPHandler(func(r *http.Request) *mcpsdk.Server {
		s, _ := r.Context().Value(sessionServerKey{}).(*mcpsdk.Server)
		return s
	}, &mcpsdk.StreamableHTTPOptions{EventStore: mcpsdk.NewMemoryEventStore(nil), SessionTimeout: mcpSessionIdle})
	return g
}

// handler sends session requests and initializes to the stateful handler
// and every other request to stateless. It runs after the per-request
// middleware, so each request carries its reviewed caller.
func (g *sessionGuard) handler(stateless http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if id := r.Header.Get("Mcp-Session-Id"); id != "" {
			s := g.continued(id, reviewedFrom(r.Context()))
			if s == nil {
				// The protocol reads 404 as "session gone: initialize again".
				http.Error(w, "this session is gone: initialize again", http.StatusNotFound)
				return
			}
			g.stateful.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), sessionServerKey{}, s.server)))
			if r.Method == http.MethodDelete {
				g.forget(id)
			}
			return
		}
		if r.Method != http.MethodPost || !initializes(r) {
			stateless.ServeHTTP(w, r)
			return
		}
		id, ctx := g.open(r)
		if id == "" {
			stateless.ServeHTTP(w, r)
			return
		}
		defer g.opened(id)
		g.stateful.ServeHTTP(w, r.WithContext(ctx))
	})
}

// initializes reports whether r's body is one initialize request, reading
// at most mcpInitPeek of it and leaving the body whole for the handler.
func initializes(r *http.Request) bool {
	head, err := io.ReadAll(io.LimitReader(r.Body, mcpInitPeek))
	r.Body = io.NopCloser(io.MultiReader(bytes.NewReader(head), r.Body))
	var msg struct {
		Method string `json:"method"`
	}
	return err == nil && json.NewDecoder(bytes.NewReader(head)).Decode(&msg) == nil && msg.Method == "initialize"
}

// open opens a session for r's reviewed caller and returns its id and the
// context its server is reached with; no id when a cap is reached.
func (g *sessionGuard) open(r *http.Request) (string, context.Context) {
	who, now := reviewedFrom(r.Context()), g.now()
	deadline := now.Add(mcpSessionFor)
	if ti := auth.TokenInfoFromContext(r.Context()); ti != nil && !ti.Expiration.IsZero() && ti.Expiration.Before(deadline) {
		deadline = ti.Expiration
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.prune(now)
	held := 0
	for _, s := range g.sessions {
		if s.who.user == who.person.User {
			held++
		}
	}
	if len(g.sessions) >= MaxMCPSessions || held >= MaxMCPSessionsPerUser {
		return "", nil
	}
	id := rand.Text()
	// The session's requests run in this context: the hub reads the
	// reviewed caller and the deadline from it.
	ctx := pactomcp.WithSessionDeadline(r.Context(), deadline)
	server := g.build(ctx, id)
	g.sessions[id] = &mcpSession{server: server, who: sessionCallerOf(who), deadline: deadline, opening: true}
	return id, context.WithValue(ctx, sessionServerKey{}, server)
}

// opened marks the session id answered its initialize.
func (g *sessionGuard) opened(id string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if s := g.sessions[id]; s != nil {
		s.opening = false
	}
}

// continued is session id when who may continue it. Another user is refused
// and the session left alone; the same user with other rights, or a request
// after the deadline, ends the session.
func (g *sessionGuard) continued(id string, who reviewed) *mcpSession {
	g.mu.Lock()
	defer g.mu.Unlock()
	s := g.sessions[id]
	switch {
	case s == nil || s.who.user != who.person.User:
		return nil
	case s.who != sessionCallerOf(who) || !g.now().Before(s.deadline):
		delete(g.sessions, id)
		closeSessions(s.server)
		return nil
	}
	return s
}

// forget drops session id, which its client deleted.
func (g *sessionGuard) forget(id string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.sessions, id)
}

// prune drops the sessions that ended (the SDK closed them after
// mcpSessionIdle, or the hub at their deadline) and closes those past their
// deadline. Callers hold g.mu.
func (g *sessionGuard) prune(now time.Time) {
	for id, s := range g.sessions {
		if s.opening {
			continue
		}
		past := !now.Before(s.deadline)
		if past || !hasSession(s.server) {
			delete(g.sessions, id)
			closeSessions(s.server)
		}
	}
}

func hasSession(server *mcpsdk.Server) bool {
	for range server.Sessions() {
		return true
	}
	return false
}

func closeSessions(server *mcpsdk.Server) {
	for ss := range server.Sessions() {
		_ = ss.Close()
	}
}
