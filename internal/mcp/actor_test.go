package mcp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestAuditLineCarriesActorKind(t *testing.T) {
	buf := &strings.Builder{}
	ctx := jsonLogger(buf)
	q := buildFleetQuery(t)
	server := mustNew("test", Authoring{}, Modes{Fleet: &FleetMode{Src: staticFleet(q), Opts: FleetOptions{}}})
	if _, err := loggedSession(t, ctx, server).CallTool(ctx, &mcpsdk.CallToolParams{Name: "pacto_fleet_attention", Arguments: map[string]any{}}); err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	lines := auditLines(t, buf)
	if len(lines) != 1 || lines[0]["actorKind"] != "agent" || lines[0]["client"] != "audit" || lines[0]["clientVersion"] != "1" {
		t.Fatalf("audit line: %v", lines)
	}
}

func TestActorKindStripsControlChars(t *testing.T) {
	long := strings.Repeat("é", 40) // 80 bytes
	for in, want := range map[string]string{
		"claude\r\nfake=1\x1b[31m": "claudefake=1[31m",
		long:                       strings.Repeat("é", 32),
		"ok\xffname":               "okname",
	} {
		if got := actorLabel(in); got != want || len(got) > maxActorLabel {
			t.Errorf("actorLabel(%q) = %q, want %q", in, got, want)
		}
	}
	req := &mcpsdk.CallToolRequest{Extra: &mcpsdk.RequestExtra{Header: http.Header{"User-Agent": {"agent-cl\naude"}}}}
	if kind, client, _, by := actorKindOf(context.Background(), req); kind != ActorAgent || client != "claude" || by != "user-agent" {
		t.Fatalf("User-Agent actor = %s %s", kind, client)
	}
}

func TestActorKindOfSources(t *testing.T) {
	meta := &mcpsdk.CallToolRequest{Params: &mcpsdk.CallToolParamsRaw{Meta: mcpsdk.Meta{mcpsdk.MetaKeyClientInfo: map[string]any{"name": "codex", "version": "2"}}}}
	for name, c := range map[string]struct {
		req                   *mcpsdk.CallToolRequest
		kind, client, version string
	}{
		"nil":            {nil, ActorUnknown, "", ""},
		"no params":      {&mcpsdk.CallToolRequest{}, ActorUnknown, "", ""},
		"meta":           {meta, ActorAgent, "codex", "2"},
		"no client meta": {&mcpsdk.CallToolRequest{Params: &mcpsdk.CallToolParamsRaw{}}, ActorUnknown, "", ""},
		"browser ua":     {&mcpsdk.CallToolRequest{Extra: &mcpsdk.RequestExtra{Header: http.Header{"User-Agent": {"Mozilla/5.0"}}}}, ActorUnknown, "", ""},
	} {
		if k, cl, v, _ := actorKindOf(context.Background(), c.req); k != c.kind || cl != c.client || v != c.version {
			t.Errorf("%s: %s %s %s", name, k, cl, v)
		}
	}
	// Stateless HTTP keeps no clientInfo: the reviewed class decides, with
	// the User-Agent as the client name (the run-3 HTTP agent read unknown).
	reviewed := WithCallerClass(context.Background(), "agent", "service-account")
	browser := &mcpsdk.CallToolRequest{Extra: &mcpsdk.RequestExtra{Header: http.Header{"User-Agent": {"Go-http-client/1.1"}}}}
	if k, cl, _, by := actorKindOf(reviewed, browser); k != ActorAgent || cl != "Go-http-client/1.1" || by != "service-account" {
		t.Errorf("reviewed: %s %s %s", k, cl, by)
	}
	if k, _, _, by := actorKindOf(reviewed, meta); k != ActorAgent || by != "client-info" {
		t.Errorf("clientInfo first: %s %s", k, by)
	}
	if k, cl, _, _ := actorKindOf(reviewed, nil); k != ActorAgent || cl != "" {
		t.Errorf("reviewed, no request: %s %s", k, cl)
	}
	if WithCallerClass(context.Background(), "", "user") != context.Background() {
		t.Error("an empty class says nothing")
	}
	if ActorKindFrom(context.Background()) != ActorUnknown || ActorKindFrom(WithActorKind(context.Background(), ActorHuman)) != ActorHuman {
		t.Fatal("ActorKindFrom")
	}
}

// statelessCall posts one tools/call to url without initialize, as a
// stateless client does, with ua as its User-Agent, and returns the result.
func statelessCall(t *testing.T, url, ua, tool string, args map[string]any) map[string]any {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": tool, "arguments": args}})
	req, _ := http.NewRequest(http.MethodPost, url, strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Mcp-Protocol-Version", "2025-06-18")
	if ua != "" {
		req.Header.Set("User-Agent", ua)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, _ := io.ReadAll(resp.Body)
	var msg struct {
		Result map[string]any `json:"result"`
	}
	if err := json.Unmarshal(data, &msg); err != nil || msg.Result == nil {
		t.Fatalf("%s: %s (%v)", tool, data, err)
	}
	return msg.Result
}

// TestActorKindNeverChangesAuthorization: the same call with clientInfo,
// with User-Agent: agent-x and with neither gets the same answer and the
// same refusal; only the audit line differs.
func TestActorKindNeverChangesAuthorization(t *testing.T) {
	buf := &strings.Builder{}
	ctx := jsonLogger(buf)
	q := buildFleetQuery(t)
	server := mustNew("test", Authoring{}, Modes{Fleet: &FleetMode{Src: staticFleet(q), Opts: FleetOptions{}}})
	srv := httptest.NewServer(mcpsdk.NewStreamableHTTPHandler(func(*http.Request) *mcpsdk.Server { return server },
		&mcpsdk.StreamableHTTPOptions{Stateless: true, JSONResponse: true}))
	t.Cleanup(srv.Close)
	session := loggedSession(t, ctx, server)
	for _, call := range []struct {
		tool string
		args map[string]any
	}{
		{"pacto_fleet_attention", map[string]any{}},
		{"pacto_fleet_get", map[string]any{"service": "orders"}},
		{"pacto_fleet_get", map[string]any{"service": "no-such-service"}},
		{"pacto_fleet_get", map[string]any{"kind": "service"}},
	} {
		res, err := session.CallTool(ctx, &mcpsdk.CallToolParams{Name: call.tool, Arguments: call.args})
		if err != nil {
			t.Fatalf("%s: %v", call.tool, err)
		}
		data, _ := json.Marshal(res)
		var withInfo map[string]any
		_ = json.Unmarshal(data, &withInfo)
		delete(withInfo, "_meta") // the in-memory session's server info, not the answer
		delete(withInfo, "resultType")
		plain := statelessCall(t, srv.URL, "", call.tool, call.args)
		agent := statelessCall(t, srv.URL, "agent-x", call.tool, call.args)
		if !sameJSON(withInfo, plain) || !sameJSON(plain, agent) {
			t.Errorf("%s answers differ by actor:\nclientInfo %v\nplain      %v\nagent-x    %v", call.tool, withInfo, plain, agent)
		}
	}
	for _, l := range auditLines(t, buf) {
		if l["actorKind"] != ActorAgent {
			t.Errorf("a session call is not an agent's: %v", l)
		}
	}
}

func sameJSON(a, b map[string]any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

// TestHandlersSeeActorKind: a tool handler reads the actor kind from its
// context, so the write logs it reaches say who drove the call.
func TestHandlersSeeActorKind(t *testing.T) {
	var seen string
	tool := &mcpsdk.Tool{Name: "pacto_test", Annotations: readOnly(false)}
	req := &mcpsdk.CallToolRequest{Extra: &mcpsdk.RequestExtra{Header: http.Header{"User-Agent": {"agent-x"}}}}
	_, _, _ = audited(tool, func(ctx context.Context, _ *mcpsdk.CallToolRequest, _ map[string]any) (*mcpsdk.CallToolResult, any, error) {
		seen = ActorKindFrom(ctx)
		return textResult("ok"), nil, nil
	})(context.Background(), req, nil)
	if seen != ActorAgent {
		t.Fatalf("handler saw %q", seen)
	}
}

// TestCallerClassFrom: the class WithCallerClass stored, empty when nothing
// classified the caller.
func TestCallerClassFrom(t *testing.T) {
	if CallerClassFrom(WithCallerClass(context.Background(), "agent", "service-account")) != "agent" || CallerClassFrom(context.Background()) != "" {
		t.Error("CallerClassFrom")
	}
}
