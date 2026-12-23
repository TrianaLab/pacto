package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// mcpRPCServer answers like the dashboard's /mcp: SSE answers to POSTs, a
// session id on initialize, and a notification stream on GET.
type mcpRPCServer struct {
	mu       sync.Mutex
	requests []*http.Request
	bodies   []string
}

func (m *mcpRPCServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	m.mu.Lock()
	m.requests, m.bodies = append(m.requests, r), append(m.bodies, string(body))
	m.mu.Unlock()
	if r.Method == http.MethodGet {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "event: message\ndata: {\"method\":\"notifications/resources/updated\"}\n\n: comment\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
		return
	}
	var req struct {
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
	}
	_ = json.Unmarshal(body, &req)
	answer := `{"jsonrpc":"2.0","id":1,"result":{"tools":[{"name":"pacto_fleet_status"}]}}`
	switch {
	case req.Method == "initialize" && strings.Contains(string(req.Params), "kind"):
		if r.Header.Get("Authorization") == "Bearer tok" {
			w.Header().Set("Mcp-Session-Id", "sid-1")
		}
	case strings.Contains(string(req.Params), `"name":"refused"`):
		answer = `{"jsonrpc":"2.0","id":1,"result":{"isError":true,"content":[{"type":"text","text":"no"}]}}`
	case strings.Contains(string(req.Params), `"name":"broken"`):
		answer = `{"jsonrpc":"2.0","id":1,"error":{"message":"bad tool"}}`
	case strings.Contains(string(req.Params), `"name":"empty"`):
		answer = `{"jsonrpc":"2.0","id":1,"result":{}}`
	case strings.Contains(string(req.Params), `"name":"plain"`):
		_, _ = io.WriteString(w, "not json\n")
		return
	case req.Method == "tools/call":
		answer = `{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"{\"asOf\":\"now\"}"}]}}`
	case req.Method == "plain/json":
		_, _ = io.WriteString(w, answer+"\n")
		return
	}
	_, _ = io.WriteString(w, "event: message\r\ndata: "+answer+"\r\n\r\n")
}

func mcpRunner(t *testing.T, actions string) (*testRunner, *mcpRPCServer) {
	t.Helper()
	m := &mcpRPCServer{}
	srv := httptest.NewServer(m)
	t.Cleanup(srv.Close)
	body := strings.Replace(steps(actions), "steps:", "vars: {MCP: '"+srv.URL+"/mcp'}\nsteps:", 1)
	return newRawRunner(t, body, &fake{}, nil), m
}

func TestMCPSession(t *testing.T) {
	tr, m := mcpRunner(t, `      - mcpCall: {url: '${MCP}', token: tok, method: tools/list}
        expect: {json: [{path: '{.result.tools[*].name}', equals: pacto_fleet_status}]}
      - mcpCall: {url: '${MCP}', method: plain/json}
        expect: {contains: [pacto_fleet_status]}
      - mcpCall: {url: '${MCP}', token: tok, tool: pacto_fleet_status, args: '{"a":1}'}
        expect: {contains: ['"asOf"']}
      - mcpCall: {url: '${MCP}', tool: refused}
        expect: {exit: "1", equals: 'ERROR: no'}
      - mcpCall: {url: '${MCP}', tool: broken}
        expect: {exit: failure, equals: 'ERROR: bad tool'}
      - mcpCall: {url: '${MCP}', tool: empty}
        expect: {equals: ''}
      - mcpCall: {url: '${MCP}', tool: plain}
        expect: {exit: failure, contains: ['no JSON-RPC answer: not json']}
      - check:
          step: {mcpCall: {url: '${MCP}', tool: refused}}
          expect: {exit: "1", contains: ['ERROR: no']}
      - check:
          not: {step: {mcpCall: {url: '${MCP}', tool: refused}}}
      - mcpCall: {url: '${MCP}', token: tok, initialize: true}
        save: SID
      - mcpCall: {url: '${MCP}', token: tok, session: '${SID}', method: notifications/initialized}
      - mcpCall: {url: '${MCP}', token: tok, session: '${SID}', listen: '${WORK}/events.jsonl'}
`)
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	checkMCPRequests(t, m, tr.vars.saved["WORK"])
}

// checkMCPRequests reads what TestMCPSession sent.
func checkMCPRequests(t *testing.T, m *mcpRPCServer, work string) {
	t.Helper()
	r0 := m.requests[0]
	if r0.Header.Get("Authorization") != "Bearer tok" || r0.Header.Get("Mcp-Protocol-Version") != "2025-06-18" || r0.Header.Get("Mcp-Session-Id") != "" ||
		m.bodies[0] != `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}` || m.requests[1].Header.Get("Authorization") != "" {
		t.Errorf("first request %v %s", r0.Header, m.bodies[0])
	}
	if m.bodies[2] != `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"pacto_fleet_status","arguments":{"a":1}}}` {
		t.Errorf("tool call %s", m.bodies[2])
	}
	n := len(m.requests)
	note := m.requests[n-2]
	if note.Header.Get("Mcp-Session-Id") != "sid-1" || note.Header.Get("Mcp-Protocol-Version") != "2025-11-25" || m.bodies[n-2] != `{"jsonrpc":"2.0","method":"notifications/initialized","params":{}}` {
		t.Errorf("notification %v %s", note.Header, m.bodies[n-2])
	}
	if l := m.requests[n-1]; l.Method != http.MethodGet || l.Header.Get("Accept") != "text/event-stream" {
		t.Errorf("listen %v", l.Header)
	}
	// The stream was stopped when the run ended (TestMCPListenStops reads
	// what one carries).
	if got := readOr(t, filepath.Join(work, "events.jsonl")); got == "<missing>" {
		t.Error("no events file")
	}
}

func TestMCPSessionFailures(t *testing.T) {
	for name, tc := range map[string]struct{ actions, want string }{
		"no session":  {"      - mcpCall: {url: '${MCP}', token: other, initialize: true}\n", "opens no session (Mcp-Session-Id)"},
		"bad var":     {"      - mcpCall: {url: '${NOPE}', method: m}\n", "undefined variable NOPE"},
		"bad listen":  {"      - mcpCall: {url: '${MCP}', session: s, listen: /nonexistent/dir/x}\n", "no such file"},
		"unreachable": {"      - mcpCall: {url: 'http://127.0.0.1:1/mcp', method: m}\n", "the MCP endpoint http://127.0.0.1:1/mcp answers m"},
		"bad url":     {"      - mcpCall: {url: '%zz', method: m}\n", "the MCP endpoint %zz answers m"},
		"no stream":   {"      - mcpCall: {url: 'http://127.0.0.1:1/mcp', session: s, listen: '${WORK}/e'}\n", "the notification stream of http://127.0.0.1:1/mcp opens"},
		"bad stream":  {"      - mcpCall: {url: '%zz', session: s, listen: '${WORK}/e'}\n", "the notification stream of %zz opens"},
	} {
		tr, _ := mcpRunner(t, tc.actions)
		if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
			t.Errorf("%s: %v", name, fl)
		}
	}
}

func TestMCPSessionValidate(t *testing.T) {
	errs := (&mcpStep{Listen: "f"}).Validate()
	if len(errs) != 2 || !strings.Contains(errs[0].Error(), "url") || !strings.Contains(errs[1].Error(), "session") {
		t.Errorf("%v", errs)
	}
	if errs := (&mcpStep{URL: "u", Method: "m", Tool: "t"}).Validate(); len(errs) != 1 || !strings.Contains(errs[0].Error(), "exactly one") {
		t.Errorf("%v", errs)
	}
}

// TestMCPListenStops: a listener whose stream ends on its own leaves the
// stop with nothing to wait for.
func TestMCPListenStops(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "data: {}\n") }))
	defer srv.Close()
	r := newRunner(&Scenario{Name: "t"}, &fake{}, io.Discard, t.TempDir())
	file := filepath.Join(t.TempDir(), "e")
	if err := r.mcpListen(context.Background(), srv.URL, map[string]string{}, file); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for readOr(t, file) != "{}\n" && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	r.stops[0]()
	if b, _ := os.ReadFile(file); string(b) != "{}\n" {
		t.Errorf("%q", b)
	}
}

// TestRPCBody: a request carries id 1, a notification none, HTML characters
// stay as they are, and invalid params encode nothing.
func TestRPCBody(t *testing.T) {
	if got := rpcBody("tools/call", `{"q":"<a>"}`); got != `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"q":"<a>"}}` {
		t.Errorf("request %s", got)
	}
	if got := rpcBody("notifications/initialized", `{}`); got != `{"jsonrpc":"2.0","method":"notifications/initialized","params":{}}` {
		t.Errorf("notification %s", got)
	}
	if got := rpcBody("x", `{`); got != "" {
		t.Errorf("invalid %s", got)
	}
}
