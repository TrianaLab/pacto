package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

const internalCause = "dial tcp 10.0.0.1:5000: connect: connection refused"

// TestHTTPServerServesRefusals: over HTTP a tool's RegistryUnreadable
// refusal reads its catalog meaning, never what answered at the address the
// server dialed; over stdio the person beside the server reads the cause
// (sec-c p12 F4).
func TestHTTPServerServesRefusals(t *testing.T) {
	src := func(context.Context) (*fleet.Query, error) {
		return nil, refusal.New(refusal.RegistryUnreadable, "reg.io/acme", internalCause)
	}
	for transport, leaks := range map[string]bool{"http": false, "stdio": true} {
		res := callToolOn(t, mustNew("test", Authoring{}, Modes{Transport: transport, Fleet: &FleetMode{Src: src}}), "pacto_fleet_status", nil)
		raw, _ := json.Marshal(res)
		if !res.IsError || !strings.Contains(string(raw), "RegistryUnreadable") || strings.Contains(string(raw), "10.0.0.1") != leaks {
			t.Errorf("%s: %s", transport, raw)
		}
	}
}

// TestServedRefusalsMiddleware: the middleware serves the refusal, its text
// and the refusals list, and leaves a result with no typed refusal alone.
func TestServedRefusalsMiddleware(t *testing.T) {
	r := refusal.New(refusal.RegistryUnreadable, "reg.io/acme", internalCause)
	for name, res := range map[string]*mcpsdk.CallToolResult{
		"refusal":       refusalResult(r, map[string]any{"refusals": []refusal.Refusal{*r}}),
		"untyped":       {IsError: true, StructuredContent: map[string]any{"refusal": map[string]any{"message": "kept"}}},
		"not a refusal": textResult("plain"),
	} {
		out, _ := servedRefusals(func(context.Context, string, mcpsdk.Request) (mcpsdk.Result, error) { return res, nil })(t.Context(), "tools/call", nil)
		raw, _ := json.Marshal(out)
		if strings.Contains(string(raw), "10.0.0.1") {
			t.Errorf("%s: %s", name, raw)
		}
	}
	// A gate verdict the promoter persisted with a failed call's error as
	// its cause, as pacto_delivery_get or explain answers it, reads fixed
	// words in its text and structured content (sec-c p12 fixI).
	for name, v := range map[string]any{"object": map[string]any{"verdicts": []map[string]string{{"gate": "health", "result": "Unknown", "cause": internalCause}}},
		"list": []map[string]string{{"gate": "health", "result": "Unknown", "cause": internalCause}}} {
		res, _ := jsonResult(v)
		out, _ := servedRefusals(func(context.Context, string, mcpsdk.Request) (mcpsdk.Result, error) { return res, nil })(t.Context(), "tools/call", nil)
		raw, _ := json.Marshal(out)
		if strings.Contains(string(raw), "10.0.0.1") || !strings.Contains(string(raw), refusal.CauseHidden) {
			t.Errorf("verdict cause (%s): %s", name, raw)
		}
	}
	for _, res := range []*mcpsdk.CallToolResult{{}, {Content: []mcpsdk.Content{&mcpsdk.ImageContent{}}}} {
		if servedCauses(res) != res {
			t.Errorf("an answer with no JSON text is kept: %+v", res)
		}
	}
}

// TestHTTPServerHidesPlainErrors: over HTTP a tool's plain error (no
// refusal) reads fixed words, never the registry or cluster call's error
// behind it; over stdio the person beside the server reads the cause
// (sec-c p12 fixD).
func TestHTTPServerHidesPlainErrors(t *testing.T) {
	src := func(context.Context) (*fleet.Query, error) { return nil, errors.New(internalCause) }
	for transport, leaks := range map[string]bool{"http": false, "stdio": true} {
		res := callToolOn(t, mustNew("test", Authoring{}, Modes{Transport: transport, Fleet: &FleetMode{Src: src}}), "pacto_fleet_status", nil)
		raw, _ := json.Marshal(res)
		if !res.IsError || strings.Contains(string(raw), "10.0.0.1") != leaks {
			t.Errorf("%s: %s", transport, raw)
		}
	}
}

// TestEveryRemoteToolHidesTheCauseAndKeepsTheArgumentRefusal walks every
// tool an HTTP server lists, each on a fleet whose read fails with an
// address the server dialed: no answer carries it. A caller's own mistake is
// a typed refusal and reads its message, so the caller can fix the call
// (sec-c p12 fixE item 2).
func TestEveryRemoteToolHidesTheCauseAndKeepsTheArgumentRefusal(t *testing.T) {
	src := func(context.Context) (*fleet.Query, error) { return nil, errors.New(internalCause) }
	server := mustNew("test", Authoring{}, Modes{Transport: "http", Fleet: &FleetMode{Src: src}})
	ctx := t.Context()
	st, ct := mcpsdk.NewInMemoryTransports()
	if _, err := server.Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "remote", Version: "1"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = session.Close() }()
	tools, err := session.ListTools(ctx, nil)
	if err != nil || len(tools.Tools) < 10 {
		t.Fatalf("tools/list = %d tools, %v", len(tools.Tools), err)
	}
	for _, tool := range tools.Tools {
		res, err := session.CallTool(ctx, &mcpsdk.CallToolParams{Name: tool.Name, Arguments: map[string]any{}})
		raw, _ := json.Marshal(res)
		if strings.Contains(string(raw), "10.0.0.1") || err != nil && strings.Contains(err.Error(), "10.0.0.1") {
			t.Errorf("%s answers the cause: %s %v", tool.Name, raw, err)
		}
	}
	res, err := session.CallTool(ctx, &mcpsdk.CallToolParams{Name: "pacto_check", Arguments: map[string]any{"environments": "test,,production"}})
	raw, _ := json.Marshal(res)
	if err != nil || !res.IsError || !strings.Contains(string(raw), "ArgumentInvalid") || !strings.Contains(string(raw), "holds an empty name") {
		t.Fatalf("the caller's own mistake reads its message: %s %v", raw, err)
	}
}

// TestRemoteCallerReadsACodedPlainError: a handler error worded "Code: why"
// (how pkg/delivery and the delivery tools still word some refusals) is the
// caller's to act on: over HTTP it is that typed refusal with its message,
// never the hidden cause a registry or cluster call's error reads (sec-c p12
// fixF item 3).
func TestRemoteCallerReadsACodedPlainError(t *testing.T) {
	tool := &mcpsdk.Tool{Name: "pacto_delivery_plan", Annotations: &mcpsdk.ToolAnnotations{ReadOnlyHint: true}}
	h := audited(tool, func(context.Context, *mcpsdk.CallToolRequest, struct{}) (*mcpsdk.CallToolResult, any, error) {
		return nil, nil, errNoNamespace
	})
	res, _, err := h(refusal.Remote(t.Context()), &mcpsdk.CallToolRequest{Params: &mcpsdk.CallToolParamsRaw{Name: tool.Name}}, struct{}{})
	raw, _ := json.Marshal(res)
	if err != nil || !strings.Contains(string(raw), `"code":"StageOrMembers"`) || !strings.Contains(string(raw), "name the namespace of the Stage") || strings.Contains(string(raw), refusal.CauseHidden) {
		t.Fatalf("%s %v", raw, err)
	}
}
