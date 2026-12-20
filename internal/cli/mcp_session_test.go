package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/rest"
	k8stesting "k8s.io/client-go/testing"

	"github.com/trianalab/pacto/v5/internal/authn"
	pactomcp "github.com/trianalab/pacto/v5/internal/mcp"
	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

var sessionNow = time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)

// sessionFleet is a Kubernetes snapshot built at now: each service of svcs
// runs in the namespace it maps to.
func sessionFleet(t *testing.T, now time.Time, svcs map[string]string) *fleet.Query {
	t.Helper()
	col := &fleet.Collection{}
	for name, ns := range svcs {
		c := &contract.Contract{PactoVersion: "2.0", Service: contract.Service{Name: name, Version: "1.0.0", Owner: contract.Owner{Team: "t"}}}
		digest := "sha256:" + name
		col.Revisions = append(col.Revisions, fleet.RawRevision{Bundle: &contract.Bundle{Contract: c, FS: fstest.MapFS{}}, Digest: digest})
		col.Targets = append(col.Targets, fleet.RawTarget{Scope: ns, Kind: fleet.SourceKindKubernetes, Name: name, Service: name, Digest: digest})
	}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return now }}, fleet.NewMemorySource("k8s", fleet.SourceKindKubernetes, col))
	if err != nil {
		t.Fatal(err)
	}
	return fleet.NewQuery(snap)
}

// sessionAuth verifies any bearer as the user it names. Each user's token
// expires at expiry[user] (an hour from now otherwise). With fleetOnly every
// token reads the fleet only; else it is exchanged for "ex:<user>".
type sessionAuth struct {
	mu        sync.Mutex
	expiry    map[string]time.Time
	fleetOnly bool
}

func (a *sessionAuth) Verify(_ context.Context, token string, _ *http.Request) (*auth.TokenInfo, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	exp, ok := a.expiry[token]
	if !ok {
		exp = time.Now().Add(time.Hour)
	}
	return &auth.TokenInfo{UserID: token, Expiration: exp}, nil
}

func (a *sessionAuth) CanExchange() bool { return true }

func (a *sessionAuth) Exchange(_ context.Context, info *auth.TokenInfo) (string, error) {
	if a.fleetOnly {
		return "", authn.ErrNoCredential
	}
	return "ex:" + info.UserID, nil
}

func (a *sessionAuth) PersonOf(info *auth.TokenInfo) authn.Person {
	return authn.Person{User: info.UserID}
}

// sessionWorld is a live remote fleet server: each user reads the namespaces
// reads names, and the fleet is swapped with set.
type sessionWorld struct {
	t     *testing.T
	auth  *sessionAuth
	mu    sync.Mutex
	q     *fleet.Query
	reads map[string]string
	serve mcpServe
	url   string
}

func newSessionWorld(t *testing.T, fleetOnly bool, refresh time.Duration) *sessionWorld {
	t.Helper()
	w := &sessionWorld{t: t, auth: &sessionAuth{expiry: map[string]time.Time{}, fleetOnly: fleetOnly},
		q: sessionFleet(t, sessionNow, map[string]string{"web": "a"}), reads: map[string]string{"alice": "a", "bob": "b"}}
	viewer := authn.NewViewer(oneReview(func(_ context.Context, p authn.Person, ns string, _ authn.ResourceAttributes) (bool, error) {
		w.mu.Lock()
		defer w.mu.Unlock()
		return ns != "" && w.reads[p.User] == ns, nil
	}))
	rm := remoteMCP{version: "v", auth: w.auth, cluster: &rest.Config{Host: "https://k"}, newClient: sessionClient,
		authoring: pactomcp.Authoring{Remote: true},
		modes: pactomcp.Modes{Transport: "http", Fleet: &pactomcp.FleetMode{Src: func(context.Context) (*fleet.Query, error) {
			w.mu.Lock()
			defer w.mu.Unlock()
			return w.q, nil
		}, Live: true, Refresh: refresh, Opts: pactomcp.FleetOptions{View: viewerFleetView(viewer)}}}}
	w.serve = mcpServe{auth: w.auth, issuer: "https://idp", resource: "https://mcp.example/mcp"}
	expect(t, rm.serve(&w.serve) == nil, "serve")
	ts := testutil.NewServer(t, mcpHandler(w.serve))
	w.url = ts.URL + "/mcp"
	return w
}

// sessionClient is a cluster whose SelfSubjectReview names the user an
// exchanged token was minted for.
func sessionClient(c *rest.Config) (dynamic.Interface, error) {
	dyn := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())
	dyn.PrependReactor("create", "selfsubjectreviews", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, &unstructured.Unstructured{Object: map[string]any{"status": map[string]any{"userInfo": map[string]any{
			"username": strings.TrimPrefix(c.BearerToken, "ex:")}}}}, nil
	})
	return dyn, nil
}

func (w *sessionWorld) set(q *fleet.Query) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.q = q
}

// withBearer adds a bearer to every request.
type withBearer string

func (b withBearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+string(b))
	return http.DefaultTransport.RoundTrip(r)
}

// connect opens a session as user; got receives its notifications.
func (w *sessionWorld) connect(user string) (*mcpsdk.ClientSession, chan *mcpsdk.ResourceUpdatedNotificationParams) {
	w.t.Helper()
	return connectAs(w.t, w.url, user, "2025-11-25")
}

// connectAs connects to url as user over protocol version; got receives
// its notifications. Sessions are the 2025-11-25 protocol's: a 2026-07-28
// client discovers the server statelessly.
func connectAs(t *testing.T, url, user, version string) (*mcpsdk.ClientSession, chan *mcpsdk.ResourceUpdatedNotificationParams) {
	t.Helper()
	got := make(chan *mcpsdk.ResourceUpdatedNotificationParams, 8)
	client := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "agent", Version: "1"}, &mcpsdk.ClientOptions{
		ResourceUpdatedHandler: func(_ context.Context, req *mcpsdk.ResourceUpdatedNotificationRequest) { got <- req.Params },
	})
	s, err := client.Connect(context.Background(), &mcpsdk.StreamableClientTransport{Endpoint: url, HTTPClient: &http.Client{Transport: withBearer(user)}},
		&mcpsdk.ClientSessionOptions{ProtocolVersion: version})
	expect(t, err == nil, "connect as %s: %v", user, err)
	t.Cleanup(func() { _ = s.Close() })
	return s, got
}

// subscribe subscribes s to the fleet topic.
func (w *sessionWorld) subscribe(s *mcpsdk.ClientSession) {
	w.t.Helper()
	expect(w.t, s.Subscribe(context.Background(), &mcpsdk.SubscribeParams{URI: "pacto://changes/fleet"}) == nil, "subscribe")
}

// raw posts body to the server as user with headers, returning the answer.
func (w *sessionWorld) raw(method, user, body string, headers map[string]string) *http.Response {
	w.t.Helper()
	r, _ := http.NewRequest(method, w.url, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json, text/event-stream")
	r.Header.Set("Authorization", "Bearer "+user)
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(r)
	expect(w.t, err == nil, "post: %v", err)
	w.t.Cleanup(func() { _ = res.Body.Close() })
	return res
}

const initialize = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"curl","version":"1"}}}`

// held is how many sessions the guard holds.
func (w *sessionWorld) held() int {
	g := w.serve.sessions
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(g.sessions)
}

// noticed is the next notification on got, nil when none arrives within wait.
func noticed(got chan *mcpsdk.ResourceUpdatedNotificationParams, wait time.Duration) *mcpsdk.ResourceUpdatedNotificationParams {
	select {
	case n := <-got:
		return n
	case <-time.After(wait):
		return nil
	}
}

func TestStatelessPathUnchanged(t *testing.T) {
	w := newSessionWorld(t, false, time.Hour)
	res := w.raw(http.MethodPost, "alice", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"pacto_fleet_entities","arguments":{}}}`, nil)
	var body bytes.Buffer
	_, _ = body.ReadFrom(res.Body)
	expect(t, res.StatusCode == http.StatusOK && strings.Contains(body.String(), "web") && res.Header.Get("Mcp-Session-Id") == "",
		"a stateless call: %d %v %s", res.StatusCode, res.Header, body.String())
	expect(t, w.held() == 0, "a stateless call opened a session")
}

func TestNoInitializeCallStaysStateless(t *testing.T) {
	w := newSessionWorld(t, false, time.Hour)
	res := w.raw(http.MethodPost, "alice", listTools, nil)
	expect(t, res.StatusCode == http.StatusOK && res.Header.Get("Mcp-Session-Id") == "", "tools/list: %d %v", res.StatusCode, res.Header)
	// A GET with no session is the stateless handler's: no stream.
	res = w.raw(http.MethodGet, "alice", "", nil)
	expect(t, res.StatusCode == http.StatusMethodNotAllowed, "GET: %d", res.StatusCode)
	// A body that is no JSON object, or too large to read, is no initialize.
	res = w.raw(http.MethodPost, "alice", `[`+initialize+`]`, nil)
	expect(t, res.Header.Get("Mcp-Session-Id") == "", "a batch opened a session")
	res = w.raw(http.MethodPost, "alice", `{"pad":"`+strings.Repeat("x", mcpInitPeek)+`","method":"initialize"}`, nil)
	expect(t, res.Header.Get("Mcp-Session-Id") == "", "a large body opened a session")
	expect(t, w.held() == 0, "a stateless call opened a session")
}

func TestInitializeOpensSession(t *testing.T) {
	w := newSessionWorld(t, false, time.Hour)
	s, _ := w.connect("alice")
	r := s.InitializeResult().Capabilities.Resources
	expect(t, s.ID() != "" && r != nil && r.Subscribe && w.held() == 1, "session %q, resources %+v, held %d", s.ID(), r, w.held())
	res, err := s.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: "pacto_fleet_entities", Arguments: map[string]any{}})
	expect(t, err == nil && !res.IsError, "a call over the session: %v %+v", err, res)
	// A deleted session is forgotten.
	expect(t, s.Close() == nil, "close")
	expect(t, w.held() == 0, "a deleted session is held")
}

func TestSessionGuardRefusesOtherReviewedUser(t *testing.T) {
	w := newSessionWorld(t, false, time.Hour)
	s, _ := w.connect("alice")
	res := w.raw(http.MethodPost, "bob", listTools, map[string]string{"Mcp-Session-Id": s.ID(), "Mcp-Protocol-Version": "2025-06-18"})
	expect(t, res.StatusCode == http.StatusNotFound, "bob continued alice's session: %d", res.StatusCode)
	_, err := s.ListTools(context.Background(), nil)
	expect(t, err == nil && w.held() == 1, "alice's session ended: %v", err)
}

func TestSessionGuardClosesAtExpiry(t *testing.T) {
	w := newSessionWorld(t, false, time.Hour)
	s, _ := w.connect("alice")
	w.serve.sessions.now = func() time.Time { return time.Now().Add(mcpSessionFor) }
	res := w.raw(http.MethodPost, "alice", listTools, map[string]string{"Mcp-Session-Id": s.ID(), "Mcp-Protocol-Version": "2025-06-18"})
	expect(t, res.StatusCode == http.StatusNotFound && w.held() == 0, "a session after its deadline: %d, held %d", res.StatusCode, w.held())
	// A token that expires sooner sets the deadline.
	w.serve.sessions.now = time.Now
	w.auth.expiry["carol"] = time.Now().Add(time.Minute)
	w.connect("carol")
	g := w.serve.sessions
	g.mu.Lock()
	for _, sess := range g.sessions {
		expect(t, sess.deadline.Equal(w.auth.expiry["carol"]), "deadline %v, token %v", sess.deadline, w.auth.expiry["carol"])
	}
	g.mu.Unlock()
	// The guard marks carol's session opened once its initialize handler
	// returns, which may be after her client read the answer: wait for it,
	// as the prune skips a session still opening.
	opened := func() bool {
		g.mu.Lock()
		defer g.mu.Unlock()
		for _, sess := range g.sessions {
			if sess.opening {
				return false
			}
		}
		return true
	}
	for deadline := time.Now().Add(5 * time.Second); !opened() && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond)
	}
	// The prune at the next initialize closes a session past its deadline.
	g.now = func() time.Time { return time.Now().Add(2 * time.Minute) }
	w.connect("dave")
	expect(t, w.held() == 1, "held %d", w.held())
}

func TestSessionCapPerUser(t *testing.T) {
	w := newSessionWorld(t, false, time.Hour)
	for range MaxMCPSessionsPerUser {
		w.connect("alice")
	}
	res := w.raw(http.MethodPost, "alice", initialize, nil)
	var body bytes.Buffer
	_, _ = body.ReadFrom(res.Body)
	expect(t, res.StatusCode == http.StatusOK && res.Header.Get("Mcp-Session-Id") == "" && !strings.Contains(body.String(), `"subscribe"`),
		"a fifth initialize: %d %v %s", res.StatusCode, res.Header, body.String())
	s, _ := w.connect("bob")
	expect(t, s.ID() != "" && w.held() == MaxMCPSessionsPerUser+1, "bob opens a session: %q, held %d", s.ID(), w.held())
}

func TestCapFallsBackToStateless(t *testing.T) {
	w := newSessionWorld(t, false, time.Hour)
	g := w.serve.sessions
	g.mu.Lock()
	for i := range MaxMCPSessions {
		g.sessions[string(rune('A'+i))] = &mcpSession{server: mcpsdk.NewServer(&mcpsdk.Implementation{Name: "x"}, nil), who: sessionCaller{user: "x"},
			deadline: time.Now().Add(time.Hour), opening: true}
	}
	g.mu.Unlock()
	res := w.raw(http.MethodPost, "alice", initialize, nil)
	var body bytes.Buffer
	_, _ = body.ReadFrom(res.Body)
	expect(t, res.StatusCode == http.StatusOK && res.Header.Get("Mcp-Session-Id") == "" && strings.Contains(body.String(), `"serverInfo"`) &&
		!strings.Contains(body.String(), `"subscribe"`), "over the global cap: %d %v %s", res.StatusCode, res.Header, body.String())
}

// TestNotificationsFilteredByView: a change in a namespace only alice reads
// reaches alice's session alone, for credentialed and fleet-only callers.
func TestNotificationsFilteredByView(t *testing.T) {
	for _, fleetOnly := range []bool{false, true} {
		w := newSessionWorld(t, fleetOnly, time.Hour)
		alice, toAlice := w.connect("alice")
		bob, toBob := w.connect("bob")
		w.subscribe(alice)
		w.subscribe(bob)
		w.set(sessionFleet(t, sessionNow.Add(time.Minute), map[string]string{"web": "a", "pay": "a"}))
		_, err := bob.ReadResource(context.Background(), &mcpsdk.ReadResourceParams{URI: "pacto://changes/fleet"})
		expect(t, err == nil, "read: %v", err)
		n := noticed(toAlice, 2*time.Second)
		data, _ := json.Marshal(n)
		expect(t, n != nil && strings.Contains(string(data), `"name":"pay"`), "fleetOnly %v: alice's notification %s", fleetOnly, data)
		expect(t, noticed(toBob, 300*time.Millisecond) == nil, "fleetOnly %v: bob was told of a change he may not read", fleetOnly)
	}
}

// TestFleetOnlySessionsGetSeparateServers: two fleet-only callers each get a
// server of their own, so a notification never crosses between them.
func TestFleetOnlySessionsGetSeparateServers(t *testing.T) {
	w := newSessionWorld(t, true, time.Hour)
	w.connect("alice")
	w.connect("bob")
	g := w.serve.sessions
	g.mu.Lock()
	defer g.mu.Unlock()
	servers := map[*mcpsdk.Server]bool{}
	for _, s := range g.sessions {
		expect(t, s.who.fleetOnly, "a fleet-only session: %+v", s.who)
		servers[s.server] = true
	}
	expect(t, len(servers) == 2, "the sessions share a server")
}

// TestHubTickUsesCapturedReviewedCaller: the hub's own ticker runs outside
// any request, and the session's view still names the person reviewed at
// initialize.
func TestHubTickUsesCapturedReviewedCaller(t *testing.T) {
	w := newSessionWorld(t, false, 20*time.Millisecond)
	alice, toAlice := w.connect("alice")
	w.subscribe(alice)
	w.set(sessionFleet(t, sessionNow.Add(time.Minute), map[string]string{"web": "a", "pay": "a"}))
	n := noticed(toAlice, 5*time.Second)
	data, _ := json.Marshal(n)
	expect(t, n != nil && strings.Contains(string(data), `"name":"pay"`), "the ticker's notification: %s", data)
}

// TestHubStopsAfterDeadline: a session past its deadline is notified of
// nothing and closed.
func TestHubStopsAfterDeadline(t *testing.T) {
	w := newSessionWorld(t, false, time.Hour)
	w.reads["carol"] = "a"
	// Long enough for both sessions to connect and subscribe under -race.
	w.auth.expiry["carol"] = time.Now().Add(3 * time.Second)
	carol, toCarol := w.connect("carol")
	alice, toAlice := w.connect("alice")
	w.subscribe(carol)
	w.subscribe(alice)
	time.Sleep(time.Until(w.auth.expiry["carol"]))
	w.set(sessionFleet(t, sessionNow.Add(time.Minute), map[string]string{"web": "a", "pay": "a"}))
	_, err := alice.ReadResource(context.Background(), &mcpsdk.ReadResourceParams{URI: "pacto://changes/fleet"})
	expect(t, err == nil, "read: %v", err)
	expect(t, noticed(toAlice, 2*time.Second) != nil, "alice was not notified")
	expect(t, noticed(toCarol, 300*time.Millisecond) == nil, "carol was notified after her deadline")
	g := w.serve.sessions
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, s := range g.sessions {
		if s.who.user == "carol" {
			expect(t, !hasSession(s.server), "carol's session stays open")
		}
	}
}

// TestSessionToolUsesPerRequestReview: every request of a session is
// reviewed again; one whose review takes a right away (a write revoked)
// ends the session, so its next call never runs with the old right.
func TestSessionToolUsesPerRequestReview(t *testing.T) {
	who := reviewed{person: authn.Person{User: "bot"}, writes: true}
	var mu sync.Mutex
	g := newSessionGuard(func(_ context.Context, id string) *mcpsdk.Server {
		return mustNewMCP("v", pactomcp.Authoring{Remote: true}, pactomcp.Modes{SessionID: id})
	})
	stateless := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		ctx := context.WithValue(r.Context(), reviewedKey{}, who)
		mu.Unlock()
		g.handler(stateless).ServeHTTP(w, r.WithContext(ctx))
	})
	rec := post(t, h, "", initialize)
	id := rec.Header().Get("Mcp-Session-Id")
	expect(t, rec.Code == http.StatusOK && id != "", "initialize: %d %v", rec.Code, rec.Header())
	call := func() int {
		r := httptest.NewRequest(http.MethodPost, "http://mcp.example/mcp", strings.NewReader(listTools))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept", "application/json, text/event-stream")
		r.Header.Set("Mcp-Session-Id", id)
		r.Header.Set("Mcp-Protocol-Version", "2025-06-18")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec.Code
	}
	expect(t, call() == http.StatusOK, "the same review continues")
	mu.Lock()
	who.writes = false
	mu.Unlock()
	expect(t, call() == http.StatusNotFound, "a revoked write right continued the session")
	mu.Lock()
	who.writes = true
	mu.Unlock()
	expect(t, call() == http.StatusNotFound, "an ended session came back")
	expect(t, post(t, h, "", listTools).Code == http.StatusTeapot, "a sessionless call is stateless")
}

// TestStaticHTTPServerStaysStateless: pacto mcp -t http over local folders
// opens no subscription session and declares no subscribe.
func TestStaticHTTPServerStaysStateless(t *testing.T) {
	f := newIndexFixture(t)
	static := indexFleetMode(t, f, defaultDeps(), "http", nil)
	expect(t, !static.Live && !subscribes(t, static), "a static HTTP server declares subscribe")
	s := loopbackServe(t)
	expect(t, s.sessions == nil, "a static HTTP server guards sessions")
}

func TestSessionCallerIgnoresGroupOrder(t *testing.T) {
	a := sessionCallerOf(reviewed{person: authn.Person{User: "u", Groups: []string{"b", "a"}}})
	b := sessionCallerOf(reviewed{person: authn.Person{User: "u", Groups: []string{"a", "b"}}})
	expect(t, a == b, "%+v != %+v", a, b)
}
