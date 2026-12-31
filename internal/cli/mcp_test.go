package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/rest"

	"github.com/trianalab/pacto/v5/internal/app"
	pactomcp "github.com/trianalab/pacto/v5/internal/mcp"
	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/impact"
	"github.com/trianalab/pacto/v5/pkg/tasks"
)

func TestMCPCommand_Help(t *testing.T) {
	svc := app.NewService(nil, nil)
	root := NewRootCommand(svc, VersionInfo{Version: "test"})
	root.SetArgs([]string{"mcp", "--help"})
	var out bytes.Buffer
	root.SetOut(&out)

	if err := root.Execute(); err != nil {
		t.Fatalf("mcp --help failed: %v", err)
	}

	output := out.String()
	if !strings.Contains(output, "Model Context Protocol") {
		t.Errorf("expected MCP description, got: %s", output)
	}
	if !strings.Contains(output, "stdio") {
		t.Errorf("expected stdio mention, got: %s", output)
	} // Cold test r3 B6: the help names the one whole-change server once.
	if strings.Count(output, tasks.RestartCommand("<registry>")) != 1 || !strings.Contains(output, "restartAs") {
		t.Errorf("mcp --help does not name the whole-change server once: %s", output)
	}
}

// TestPlanFlagsTakeAFile (cold test r3 M26): every --plan says it takes a
// file path and how to save one.
func TestPlanFlagsTakeAFile(t *testing.T) {
	root := NewRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"})
	for _, path := range [][]string{{"block", "publish"}, {"block", "preview"}, {"block", "test"}} {
		cmd, _, err := root.Find(path)
		if err != nil {
			t.Fatal(err)
		}
		if u := cmd.Flags().Lookup("plan").Usage; !strings.Contains(u, "a file path") || !strings.Contains(u, "-o json > plan.json") {
			t.Errorf("%v --plan: %s", path, u)
		}
	}
}

func TestMCPCommand_Registered(t *testing.T) {
	svc := app.NewService(nil, nil)
	root := NewRootCommand(svc, VersionInfo{Version: "test"})

	found := false
	for _, cmd := range root.Commands() {
		if cmd.Name() == "mcp" {
			found = true
			break
		}
	}
	if !found {
		t.Error("mcp command not registered")
	}
}

func TestMCPCommand_TooManyArgs(t *testing.T) {
	svc := app.NewService(nil, nil)
	root := NewRootCommand(svc, VersionInfo{Version: "test"})
	root.SetArgs([]string{"mcp", "a", "b"})

	err := root.Execute()
	if err == nil {
		t.Error("expected error for more than one argument")
	}
}

func TestMCPCommand_BundleResolveError(t *testing.T) {
	svc := app.NewService(nil, nil)
	root := NewRootCommand(svc, VersionInfo{Version: "test"})
	root.SetArgs([]string{"mcp", "/nonexistent/bundle/xyz"})
	root.SetErr(&bytes.Buffer{})

	if err := root.Execute(); err == nil {
		t.Error("expected error resolving a nonexistent bundle")
	}
}

func TestMCPCommand_UnknownTransport(t *testing.T) {
	svc := app.NewService(nil, nil)
	root := NewRootCommand(svc, VersionInfo{Version: "test"})
	root.SetArgs([]string{"mcp", "-t", "bogus"})
	var stderr bytes.Buffer
	root.SetErr(&stderr)

	err := root.Execute()
	if err == nil {
		t.Fatal("expected error for an unknown transport")
	}
	for _, want := range []string{`"bogus"`, "stdio", "http"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("expected error naming %s, got: %v", want, err)
		}
	}
	if stderr.String() != "" {
		t.Errorf("expected no server to start, got stderr: %s", stderr.String())
	}
}

// The transport is checked before the bundle is resolved, so a typo reports the
// typo instead of whatever the server build would have failed on afterwards.
func TestMCPCommand_UnknownTransportBeforeBuild(t *testing.T) {
	svc := app.NewService(nil, nil)
	root := NewRootCommand(svc, VersionInfo{Version: "test"})
	root.SetArgs([]string{"mcp", "/nonexistent/bundle/xyz", "-t", "bogus"})
	root.SetErr(&bytes.Buffer{})

	err := root.Execute()
	if err == nil || !strings.Contains(err.Error(), "unsupported transport") {
		t.Fatalf("expected transport error, got: %v", err)
	}
}

func TestRunMCPServer_UnknownTransport(t *testing.T) {
	server := mustNewMCP("test", pactomcp.Authoring{Validate: app.NewService(nil, nil).ValidationReport}, pactomcp.Modes{})
	var stderr bytes.Buffer

	err := runMCPServer(context.Background(), mcpServe{server: server, transport: "bogus"}, &stderr)
	if err == nil {
		t.Fatal("expected error for an unknown transport")
	}
	if stderr.String() != "" {
		t.Errorf("expected no server to start, got stderr: %s", stderr.String())
	}
}

func TestParseAuthFlags(t *testing.T) {
	if creds, err := parseAuthFlags(nil); err != nil || creds != nil {
		t.Fatalf("empty = %v,%v", creds, err)
	}
	creds, err := parseAuthFlags([]string{"bearerAuth=tok", "apiKey=k=with=eq"})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if creds["bearerAuth"] != "tok" || creds["apiKey"] != "k=with=eq" {
		t.Fatalf("creds = %v", creds)
	}
	if _, err := parseAuthFlags([]string{"noequals"}); err == nil {
		t.Error("expected error for missing =")
	}
	if _, err := parseAuthFlags([]string{"=value"}); err == nil {
		t.Error("expected error for empty name")
	}
}

func TestBuildMCPServer_NoArg(t *testing.T) {
	cmd := newMCPCommand(app.NewService(nil, nil), "v", defaultDeps())
	cmd.SetContext(context.Background())
	server, err := buildMCPServer(cmd, app.NewService(nil, nil), "v", nil, defaultDeps())
	if err != nil || server == nil {
		t.Fatalf("no-arg build = %v,%v", server, err)
	}
}

func TestBuildMCPServer_WithBundle(t *testing.T) {
	dir := writeCapabilityBundle(t)
	svc := app.NewService(nil, nil)
	cmd := newMCPCommand(svc, "v", defaultDeps())
	cmd.SetContext(context.Background())
	_ = cmd.Flags().Set("base-url", "http://example.com")

	server, err := buildMCPServer(cmd, svc, "v", []string{dir}, defaultDeps())
	if err != nil || server == nil {
		t.Fatalf("with-bundle build = %v,%v", server, err)
	}
}

func TestBuildMCPServer_AuthError(t *testing.T) {
	dir := writeCapabilityBundle(t)
	svc := app.NewService(nil, nil)
	cmd := newMCPCommand(svc, "v", defaultDeps())
	cmd.SetContext(context.Background())
	_ = cmd.Flags().Set("auth", "bogus")

	if _, err := buildMCPServer(cmd, svc, "v", []string{dir}, defaultDeps()); err == nil {
		t.Error("expected auth parse error")
	}
}

func TestBuildMCPServer_RegisterError(t *testing.T) {
	dir := writeCapabilityBundle(t)
	svc := app.NewService(nil, nil)
	cmd := newMCPCommand(svc, "v", defaultDeps())
	cmd.SetContext(context.Background())
	// no base-url and the spec has no servers → RegisterCapabilities fails
	if _, err := buildMCPServer(cmd, svc, "v", []string{dir}, defaultDeps()); err == nil {
		t.Error("expected register error when no base URL is available")
	}
}

// writeCapabilityBundle writes a minimal bundle dir with an http interface and
// an OpenAPI contract, returning its path.
func writeCapabilityBundle(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	pactoYAML := `pactoVersion: "2.0"
service:
  name: demo
  version: 1.0.0
interfaces:
  - name: http
    type: openapi
    ref: interfaces/openapi.json
`
	if err := os.WriteFile(filepath.Join(dir, "pacto.yaml"), []byte(pactoYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "interfaces"), 0o755); err != nil {
		t.Fatal(err)
	}
	spec := `{"paths":{"/ping":{"get":{"operationId":"ping","summary":"ping"}}}}`
	if err := os.WriteFile(filepath.Join(dir, "interfaces", "openapi.json"), []byte(spec), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestMCPCommand_Flags(t *testing.T) {
	svc := app.NewService(nil, nil)
	root := NewRootCommand(svc, VersionInfo{Version: "test"})

	for _, cmd := range root.Commands() {
		if cmd.Name() == "mcp" {
			transportFlag := cmd.Flags().Lookup("transport")
			if transportFlag == nil {
				t.Fatal("expected --transport flag")
			}
			if transportFlag.DefValue != "stdio" {
				t.Errorf("expected default transport=stdio, got %s", transportFlag.DefValue)
			}
			if transportFlag.Shorthand != "t" {
				t.Errorf("expected shorthand -t, got %s", transportFlag.Shorthand)
			}

			portFlag := cmd.Flags().Lookup("port")
			if portFlag == nil {
				t.Fatal("expected --port flag")
			}
			if portFlag.DefValue != "8585" {
				t.Errorf("expected default port=8585, got %s", portFlag.DefValue)
			}
			return
		}
	}
	t.Error("mcp command not found")
}

func TestMCPCommand_RunE_HTTP(t *testing.T) {
	svc := app.NewService(nil, nil)
	root := NewRootCommand(svc, VersionInfo{Version: "test"})

	ctx, cancel := context.WithCancel(context.Background())
	root.SetArgs([]string{"mcp", "-t", "http", "--port", "0"})
	var stderr bytes.Buffer
	root.SetErr(&stderr)

	go func() {
		time.Sleep(50 * time.Millisecond)
		cancel()
	}()

	_ = root.ExecuteContext(ctx)

	output := stderr.String()
	if !strings.Contains(output, "MCP server listening on http://") {
		t.Errorf("expected listening message, got: %s", output)
	}
}

func TestRunMCPServer_HTTP(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	server := mustNewMCP("test", pactomcp.Authoring{Validate: app.NewService(nil, nil).ValidationReport}, pactomcp.Modes{})
	var stderr bytes.Buffer

	cancel()
	err := runMCPServer(ctx, mcpServe{server: server, transport: "http"}, &stderr)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	output := stderr.String()
	if !strings.Contains(output, "MCP server listening on http://") {
		t.Errorf("expected listening message, got: %s", output)
	}
}

func TestRunMCPServer_StdioMessage(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	server := mustNewMCP("test", pactomcp.Authoring{Validate: app.NewService(nil, nil).ValidationReport}, pactomcp.Modes{})
	var stderr bytes.Buffer

	_ = runMCPServer(ctx, mcpServe{server: server, transport: "stdio"}, &stderr)

	output := stderr.String()
	if !strings.Contains(output, "MCP server running on stdio") {
		t.Errorf("expected stdio message, got: %s", output)
	}
}

func TestRunMCPServer_InvalidPort(t *testing.T) {
	server := mustNewMCP("test", pactomcp.Authoring{Validate: app.NewService(nil, nil).ValidationReport}, pactomcp.Modes{})
	var stderr bytes.Buffer

	err := runMCPServer(context.Background(), mcpServe{server: server, transport: "http", port: -1}, &stderr)
	if err == nil {
		t.Error("expected error for invalid port")
	}
}

func TestServeHTTP_ContextCancel(t *testing.T) {
	server := mustNewMCP("test", pactomcp.Authoring{Validate: app.NewService(nil, nil).ValidationReport}, pactomcp.Modes{})

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errCh := make(chan error, 1)
	go func() { errCh <- serveHTTP(ctx, mcpHandler(mcpServe{server: server}), ln) }()

	// Wait for server to be ready
	addr := fmt.Sprintf("http://127.0.0.1:%d", port)
	waitForServer(t, addr+"/mcp", 2*time.Second)

	// Send a valid MCP request to exercise the getServer callback and handler
	initReq := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"test","version":"1.0"}}}`
	req, _ := http.NewRequest("POST", addr+"/mcp", strings.NewReader(initReq))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST /mcp failed: %v", err)
	}
	_ = resp.Body.Close()

	// Test 404 path
	resp, err = http.Get(addr + "/other")
	if err != nil {
		t.Fatalf("GET /other failed: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("expected 404, got %d", resp.StatusCode)
	}

	cancel()
	if serverErr := <-errCh; serverErr != nil {
		t.Errorf("unexpected error: %v", serverErr)
	}
}

func TestServeHTTP_ListenerClosed(t *testing.T) {
	server := mustNewMCP("test", pactomcp.Authoring{Validate: app.NewService(nil, nil).ValidationReport}, pactomcp.Modes{})

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	// Close the listener immediately so srv.Serve returns an error,
	// exercising the errCh path in the select.
	_ = ln.Close()

	err = serveHTTP(context.Background(), mcpHandler(mcpServe{server: server}), ln)
	if err == nil {
		t.Error("expected error for closed listener")
	}
}

func waitForServer(t *testing.T, url string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		resp, err := http.Get(url)
		if err == nil {
			_ = resp.Body.Close()
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("server not ready at %s after %s", url, timeout)
}

// mcpImpactSession builds a fleet MCP server over a local fleet holding
// orders with flags set, and connects a client to it.
func mcpImpactSession(t *testing.T, flags map[string]string) *mcpsdk.ClientSession {
	t.Helper()
	svc := app.NewService(nil, nil)
	cmd := newMCPCommand(svc, "v", defaultDeps())
	cmd.SetContext(context.Background())
	local := t.TempDir()
	if err := os.MkdirAll(filepath.Join(local, "orders"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(local, "orders", "pacto.yaml"), []byte("pactoVersion: \"2.0\"\nservice:\n  name: orders\n  version: \"1.0.0\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	flags["fleet"], flags["local"] = "true", local
	for k, v := range flags {
		if err := cmd.Flags().Set(k, v); err != nil {
			t.Fatal(err)
		}
	}
	server, err := buildMCPServer(cmd, svc, "v", nil, defaultDeps())
	if err != nil {
		t.Fatal(err)
	}
	ct, st := mcpsdk.NewInMemoryTransports()
	if _, err := server.Connect(context.Background(), st, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "c", Version: "1"}, nil).Connect(context.Background(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// callImpact calls pacto_impact and returns its text and whether it failed.
func callImpact(t *testing.T, s *mcpsdk.ClientSession, args map[string]any) (string, bool) {
	t.Helper()
	res, err := s.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: "pacto_impact", Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	return res.Content[0].(*mcpsdk.TextContent).Text, res.IsError
}

// writeTraces writes an empty OTLP/JSON trace document.
func writeTraces(t *testing.T) string {
	t.Helper()
	tf := filepath.Join(t.TempDir(), "traces.json")
	if err := os.WriteFile(tf, []byte(`{"resourceSpans":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	return tf
}

// TestMCPImpactHTTPNoAuthNoDelivery: an HTTP server without --auth-issuer
// answers a regressed event without reading delivery as itself.
func TestMCPImpactHTTPNoAuthNoDelivery(t *testing.T) {
	s := mcpImpactSession(t, map[string]string{"transport": "http"})
	text, failed := callImpact(t, s, map[string]any{"event": "regressed", "service": "orders", "revision": "sha256:a"})
	if failed || !strings.Contains(text, "DELIVERY_EVIDENCE_UNAVAILABLE") || !strings.Contains(text, "reads no delivery for its callers") {
		t.Fatalf("regressed over HTTP:\n%s", text)
	}
}

// TestMCPImpactHTTPNoAuthRefusesTraces: an HTTP server without --auth-issuer
// reads no traces path and no local ref a caller names.
func TestMCPImpactHTTPNoAuthRefusesTraces(t *testing.T) {
	s := mcpImpactSession(t, map[string]string{"transport": "http"})
	if text, failed := callImpact(t, s, map[string]any{"event": "unavailable", "service": "orders", "traces": writeTraces(t)}); !failed || !strings.Contains(text, "reads no file path") {
		t.Fatalf("traces over HTTP:\n%s", text)
	}
	if text, failed := callImpact(t, s, map[string]any{"old_ref": "./a", "new_ref": "oci://x/a:1"}); !failed || !strings.Contains(text, "pass oci:// references") {
		t.Fatalf("local ref over HTTP:\n%s", text)
	}
}

// TestMCPImpactStdioReadsTraces: a stdio server is its own user's, so it
// reads the traces file and answers the event.
func TestMCPImpactStdioReadsTraces(t *testing.T) {
	s := mcpImpactSession(t, map[string]string{})
	text, failed := callImpact(t, s, map[string]any{"event": "unavailable", "service": "orders", "traces": writeTraces(t)})
	if failed || !strings.Contains(text, `"gate":"clear"`) {
		t.Fatalf("stdio event with traces:\n%s", text)
	}
	// The file is read: a document that is not OTLP/JSON fails the call.
	bad := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(bad, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if text, failed := callImpact(t, s, map[string]any{"event": "unavailable", "service": "orders", "traces": bad}); !failed || !strings.Contains(text, "Parse traces") {
		t.Fatalf("a bad traces file is read and refused:\n%s", text)
	}
	if text, failed := callImpact(t, s, map[string]any{"event": "unavailable", "service": "orders", "traces": "/nonexistent/traces.json"}); !failed {
		t.Fatalf("a missing traces file is an error:\n%s", text)
	}
}

// signedInImpact is the provider a server whose callers sign in gets: it adds
// no revision and is not trusted.
func signedInImpact(t *testing.T, d deps) func(context.Context, *fleet.FleetSnapshot, pactomcp.ImpactRequest) (*impact.Result, error) {
	t.Helper()
	svc := app.NewService(nil, nil)
	cmd := newMCPCommand(svc, "v", d)
	cmd.SetContext(context.Background())
	return mcpImpactProvider(cmd, svc, d, false, false)
}

func TestMCPImpactSignedInRefusesTraces(t *testing.T) {
	_, err := signedInImpact(t, defaultDeps())(context.Background(), &fleet.FleetSnapshot{}, pactomcp.ImpactRequest{OldRef: "oci://x/a:1", NewRef: "oci://x/a:2", TracesPath: writeTraces(t)})
	if err == nil || !strings.Contains(err.Error(), "reads no file path") {
		t.Fatalf("traces for a signed-in caller: %v", err)
	}
}

func TestMCPImpactSignedInRefusesLocalRefs(t *testing.T) {
	provide := signedInImpact(t, defaultDeps())
	for _, req := range []pactomcp.ImpactRequest{{OldRef: "./old", NewRef: "oci://x/a:2"}, {OldRef: "oci://x/a:1", NewRef: "/tmp/new"}} {
		if _, err := provide(context.Background(), &fleet.FleetSnapshot{}, req); err == nil || !strings.Contains(err.Error(), "pass oci:// references") {
			t.Errorf("%+v: %v", req, err)
		}
	}
}

// TestMCPImpactSignedInEditIsUnknown: the edit's impact asks the provider
// about local directories, which an untrusted provider refuses, so the edit
// answers with impact unknown rather than with an empty impact.
func TestMCPImpactSignedInEditIsUnknown(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "orders")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pacto.yaml"), []byte("pactoVersion: \"2.0\"\nservice:\n  name: orders\n  version: \"1.0.0\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("oci", "oci", &fleet.Collection{Revisions: []fleet.RawRevision{
		{Bundle: &contract.Bundle{Contract: &contract.Contract{PactoVersion: "2.0", Service: contract.Service{Name: "orders", Version: "1.0.0"}}}, Domain: "reg.example", Digest: "sha256:o"},
	}}))
	if err != nil {
		t.Fatal(err)
	}
	src := func(context.Context) (*fleet.Query, error) { return fleet.NewQuery(snap), nil }
	server, err := pactomcp.New("v", pactomcp.Authoring{}, pactomcp.Modes{Fleet: &pactomcp.FleetMode{Src: src, Opts: pactomcp.FleetOptions{Impact: signedInImpact(t, defaultDeps())}}})
	if err != nil {
		t.Fatal(err)
	}
	ct, st := mcpsdk.NewInMemoryTransports()
	if _, err := server.Connect(context.Background(), st, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "c", Version: "1"}, nil).Connect(context.Background(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = session.Close() }()
	res, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: "pacto_edit", Arguments: map[string]any{"path": dir, "version": "1.1.0", "dry_run": true}})
	if err != nil {
		t.Fatal(err)
	}
	text := res.Content[0].(*mcpsdk.TextContent).Text
	if strings.Contains(text, `"impact"`) || !strings.Contains(text, "pass oci:// references") || !strings.Contains(text, "is not known") {
		t.Fatalf("an untrusted provider's edit:\n%s", text)
	}
}

// viewSnapshot is a caller's view: orders is visible with a digest-pinned
// ResolvedRef, and a local-source revision has a path for its ResolvedRef.
func viewSnapshot() *fleet.FleetSnapshot {
	return &fleet.FleetSnapshot{
		GeneratedAt: time.Date(2026, 11, 13, 10, 0, 0, 0, time.UTC),
		Revisions: map[fleet.RevisionKey]*fleet.ContractRevision{
			"orders@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa": {Service: "orders", RequestedRef: "oci://reg.example/orders:1", ResolvedRef: "oci://reg.example/orders@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Digest: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
			"orders@sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb": {Service: "orders", RequestedRef: "oci://reg.example/orders:2", ResolvedRef: "oci://reg.example/orders@sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", Digest: "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"},
			"local@sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc":  {Service: "local", RequestedRef: "oci://reg.example/local:1", ResolvedRef: "/srv/local", Digest: "sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"},
		},
	}
}

// pullRecorder is a service whose registry records every ref it is asked for
// and serves none, so an impact call stops right after resolution starts.
func pullRecorder() (*app.Service, *[]string) {
	var pulled []string
	store := &testutil.MockBundleStore{PullFn: func(_ context.Context, ref string) (*contract.Bundle, error) {
		pulled = append(pulled, ref)
		return nil, errors.New("not served")
	}}
	return app.NewService(store, nil), &pulled
}

// httpImpact is the provider of an HTTP server whose callers sign in, over svc.
func httpImpact(svc *app.Service, trusted bool) func(context.Context, *fleet.FleetSnapshot, pactomcp.ImpactRequest) (*impact.Result, error) {
	cmd := newMCPCommand(svc, "v", defaultDeps())
	cmd.SetContext(context.Background())
	return mcpImpactProvider(cmd, svc, defaultDeps(), false, trusted)
}

const outsideView = "is not a revision in your fleet view (asOf 2026-11-13T10:00:00Z); over HTTP, name a revision you can see, or run pacto impact locally"

func TestMCPImpactHTTPRefusesRefOutsideView(t *testing.T) {
	svc, pulled := pullRecorder()
	_, err := httpImpact(svc, false)(context.Background(), viewSnapshot(), pactomcp.ImpactRequest{OldRef: "oci://reg.example/orders:1", NewRef: "oci://reg.example/ledger:2"})
	if err == nil || !strings.HasSuffix(err.Error(), ": The argument new_ref "+outsideView+".") {
		t.Fatalf("hidden ref: %v", err)
	}
	if len(*pulled) != 0 {
		t.Fatalf("a refused request resolved %v", *pulled)
	}
}

func TestMCPImpactHTTPAcceptsVisibleRevisionRef(t *testing.T) {
	svc, pulled := pullRecorder()
	_, _ = httpImpact(svc, false)(context.Background(), viewSnapshot(), pactomcp.ImpactRequest{OldRef: "oci://reg.example/orders@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", NewRef: "oci://reg.example/orders:2"})
	if len(*pulled) != 1 || !strings.Contains((*pulled)[0], "reg.example/orders@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa") {
		t.Fatalf("resolved %v, want the visible revision's ResolvedRef", *pulled)
	}
}

func TestMCPImpactHTTPAcceptsDigestRef(t *testing.T) {
	svc, pulled := pullRecorder()
	if _, err := httpImpact(svc, false)(context.Background(), viewSnapshot(), pactomcp.ImpactRequest{OldRef: "oci://reg.example/orders@sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", NewRef: "oci://reg.example/orders@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}); err == nil || strings.Contains(err.Error(), "fleet view") {
		t.Fatalf("digest refs: %v", err)
	}
	if len(*pulled) != 1 || !strings.Contains((*pulled)[0], "orders@sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb") {
		t.Fatalf("resolved %v", *pulled)
	}
}

func TestMCPImpactHTTPDigestOnForeignHostResolvesPinnedRef(t *testing.T) {
	svc, pulled := pullRecorder()
	_, _ = httpImpact(svc, false)(context.Background(), viewSnapshot(), pactomcp.ImpactRequest{OldRef: "oci://attacker.example/x@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", NewRef: "oci://reg.example/orders:2"})
	if len(*pulled) != 1 || strings.Contains((*pulled)[0], "attacker.example") || !strings.Contains((*pulled)[0], "reg.example/orders@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa") {
		t.Fatalf("resolved %v, want only the visible revision's own registry", *pulled)
	}
}

func TestMCPImpactHTTPRefusesLocalSourceRevision(t *testing.T) {
	svc, pulled := pullRecorder()
	_, err := httpImpact(svc, false)(context.Background(), viewSnapshot(), pactomcp.ImpactRequest{OldRef: "oci://reg.example/local:1", NewRef: "oci://reg.example/orders:2"})
	if err == nil || !strings.HasPrefix(err.Error(), "old_ref: The argument old_ref "+outsideView) || !strings.Contains(err.Error(), "local filesystem path") || len(*pulled) != 0 {
		t.Fatalf("local-source revision: %v (resolved %v)", err, *pulled)
	}
}

// TestMCPImpactHTTPRefusesMutableRevisionRef: a visible revision whose
// ResolvedRef is a mutable tag, or a digest that disagrees with the recorded
// one, is refused: the server would resolve whatever the tag points at now.
func TestMCPImpactHTTPRefusesMutableRevisionRef(t *testing.T) {
	snap := viewSnapshot()
	snap.Revisions[fleet.RevisionKey("tagged@sha256:"+strings.Repeat("d", 64))] = &fleet.ContractRevision{Service: "tagged", RequestedRef: "oci://reg.example/tagged:1",
		ResolvedRef: "oci://reg.example/tagged:1", Digest: "sha256:" + strings.Repeat("d", 64)}
	snap.Revisions[fleet.RevisionKey("skewed@sha256:"+strings.Repeat("e", 64))] = &fleet.ContractRevision{Service: "skewed", RequestedRef: "oci://reg.example/skewed:1",
		ResolvedRef: "oci://reg.example/skewed@sha256:" + strings.Repeat("f", 64), Digest: "sha256:" + strings.Repeat("e", 64)}
	for _, ref := range []string{"oci://reg.example/tagged:1", "oci://reg.example/skewed:1"} {
		svc, pulled := pullRecorder()
		_, err := httpImpact(svc, false)(context.Background(), snap, pactomcp.ImpactRequest{OldRef: ref, NewRef: "oci://reg.example/orders:2"})
		if err == nil || !strings.Contains(err.Error(), "has no immutable ref") || len(*pulled) != 0 {
			t.Errorf("%s: %v (resolved %v)", ref, err, *pulled)
		}
	}
}

// TestMCPImpactHTTPNoAuthRefusesUnknownRef: a loopback HTTP server without
// --auth-issuer adds a missing revision, so a ref no source holds is refused
// before anything is added.
func TestMCPImpactHTTPNoAuthRefusesUnknownRef(t *testing.T) {
	s := mcpImpactSession(t, map[string]string{"transport": "http"})
	if text, failed := callImpact(t, s, map[string]any{"old_ref": "oci://x/a:1", "new_ref": "oci://x/a:2"}); !failed || !strings.Contains(text, "old_ref is not a revision in your fleet view") {
		t.Fatalf("unknown ref over HTTP:\n%s", text)
	}
}

// TestMCPImpactStdioRefsUnchanged: a stdio server resolves the caller's refs
// as given, in the view or not.
func TestMCPImpactStdioRefsUnchanged(t *testing.T) {
	svc, pulled := pullRecorder()
	_, _ = httpImpact(svc, true)(context.Background(), viewSnapshot(), pactomcp.ImpactRequest{OldRef: "oci://other.example/x:1", NewRef: "oci://other.example/x:2"})
	if len(*pulled) != 1 || !strings.Contains((*pulled)[0], "other.example/x:1") {
		t.Fatalf("stdio resolved %v, want the caller's ref", *pulled)
	}
}

func TestMCPImpactSignedInNoDelivery(t *testing.T) {
	d := defaultDeps()
	d.newDynamic = func() (dynamic.Interface, error) {
		t.Fatal("a signed-in caller's request never reads delivery as this process")
		return nil, nil
	}
	res, err := signedInImpact(t, d)(context.Background(), &fleet.FleetSnapshot{},
		pactomcp.ImpactRequest{Event: &impact.Event{Kind: impact.EventRegressed, Service: "orders", Revision: "sha256:a"}})
	if err != nil || !strings.Contains(res.GateReason, "not read in full") {
		t.Fatalf("signed-in regressed = %+v %v", res, err)
	}
}

// TestMCPImpactStdioReadsDelivery: a stdio server reads delivery for a
// regressed event with its own kubeconfig.
func TestMCPImpactStdioReadsDelivery(t *testing.T) {
	d := defaultDeps()
	d.newDynamic = func() (dynamic.Interface, error) { return nil, errors.New("no kubeconfig") }
	svc := app.NewService(nil, nil)
	cmd := newMCPCommand(svc, "v", d)
	cmd.SetContext(context.Background())
	res, err := mcpImpactProvider(cmd, svc, d, true, true)(context.Background(), &fleet.FleetSnapshot{},
		pactomcp.ImpactRequest{Event: &impact.Event{Kind: impact.EventRegressed, Service: "orders", Revision: "sha256:a"}})
	if err != nil || len(res.Limitations) == 0 || !strings.Contains(res.Limitations[len(res.Limitations)-1].Message+res.Limitations[0].Message, "no cluster to read delivery from") {
		t.Fatalf("stdio regressed = %+v %v", res, err)
	}
}

var fileTools = []string{"pacto_edit", "pacto_check"}

// builtTools builds the server the flags select and lists its tool names.
func builtTools(t *testing.T, args []string, flags map[string]string) map[string]bool {
	t.Helper()
	svc := app.NewService(nil, nil)
	cmd := newMCPCommand(svc, "v", defaultDeps())
	cmd.SetContext(context.Background())
	for k, v := range flags {
		if err := cmd.Flags().Set(k, v); err != nil {
			t.Fatal(err)
		}
	}
	server, err := buildMCPServer(cmd, svc, "v", args, defaultDeps())
	if err != nil {
		t.Fatal(err)
	}
	return toolSet(t, server)
}

// authoringServers are the fleet, bundle and default servers for one transport.
func authoringServers(t *testing.T, transport string) map[string]map[string]bool {
	t.Helper()
	local := t.TempDir()
	return map[string]map[string]bool{
		"default": builtTools(t, nil, map[string]string{"transport": transport}),
		"fleet":   builtTools(t, nil, map[string]string{"transport": transport, "fleet": "true", "local": local}),
		"bundle":  builtTools(t, []string{writeCapabilityBundle(t)}, map[string]string{"transport": transport, "base-url": "http://example.com"}),
	}
}

func TestHTTPServersRegisterOnlySchemaFromAuthoring(t *testing.T) {
	for name, tools := range authoringServers(t, "http") {
		for _, ft := range fileTools {
			expect(t, !tools[ft], "%s over HTTP registers %s", name, ft)
		}
		expect(t, tools["pacto_schema"], "%s over HTTP lacks pacto_schema", name)
	}
	// The per-request remote delivery server, for an agent and for a person.
	w := newRemoteWorld(t)
	for _, user := range []string{w.user, "https://idp#carol"} {
		w.user = user
		body := post(t, w.h, "good", listTools).Body.String()
		expect(t, strings.Contains(body, `"pacto_schema"`) && strings.Contains(body, "pacto_delivery_get"), "remote delivery tools for %s: %s", user, body)
		for _, ft := range fileTools {
			expect(t, !strings.Contains(body, `"name":"`+ft+`"`), "remote delivery for %s registers %s", user, ft)
		}
	}
}

func TestStdioServersKeepEveryAuthoringTool(t *testing.T) {
	for name, tools := range authoringServers(t, "stdio") {
		for _, ft := range append(fileTools, "pacto_schema") {
			expect(t, tools[ft], "%s over stdio lacks %s", name, ft)
		}
	}
}

const schemaOnlyLine = "contract tools: pacto_schema only over HTTP"

func TestMCPHTTPStartupSaysSchemaOnly(t *testing.T) {
	run := func(args ...string) string {
		root := NewRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"})
		ctx, cancel := context.WithCancel(context.Background())
		root.SetArgs(append([]string{"mcp", "--port", "0"}, args...))
		var stderr bytes.Buffer
		root.SetErr(&stderr)
		go func() {
			time.Sleep(50 * time.Millisecond)
			cancel()
		}()
		_ = root.ExecuteContext(ctx)
		return stderr.String()
	}
	expect(t, strings.Contains(run("-t", "http"), schemaOnlyLine), "HTTP startup must say pacto_schema only")
	expect(t, !strings.Contains(run(), schemaOnlyLine), "stdio startup offers every contract tool")
	// The catalog server registers no contract tools, so it says nothing about them.
	var stderr bytes.Buffer
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_ = runMCPServer(ctx, mcpServe{transport: "http", port: 0}, &stderr)
	expect(t, !strings.Contains(stderr.String(), schemaOnlyLine), "no contract tools, no line: %s", stderr.String())
	// Remote delivery serves per request and offers only pacto_schema too.
	d := deliveryDeps("system:serviceaccount:agents:bot", nil)
	// Never the ambient kubeconfig: CI has none.
	d.clusterConfig = func() (*rest.Config, error) { return &rest.Config{Host: "https://k"}, nil }
	s := mcpServe{auth: &fakeMCPAuth{exchange: true}}
	dcmd := newMCPCommand(app.NewService(nil, nil), "v", d)
	_ = dcmd.Flags().Set("delivery", "true")
	expect(t, remoteCallerFor(dcmd, app.NewService(nil, nil), "v", nil, d, &s) == nil && s.remoteAuthoring,
		"remote delivery must report schema-only authoring")
}

// mustNewMCP is pactomcp.New for modes that cannot fail to register.
func mustNewMCP(version string, a pactomcp.Authoring, m pactomcp.Modes) *mcpsdk.Server {
	s, err := pactomcp.New(version, a, m)
	if err != nil {
		panic(err)
	}
	return s
}

// TestMCPFleetOptionsLocalDefault: stdio scans the working directory's bundles
// by default; over HTTP the server scans none unless --local names a root.
func TestMCPFleetOptionsLocalDefault(t *testing.T) {
	for _, tc := range []struct {
		flags map[string]string
		want  []string
	}{
		{map[string]string{}, []string{"."}},
		{map[string]string{"transport": "http"}, nil},
		{map[string]string{"transport": "http", "local": "bundles"}, []string{"bundles"}},
	} {
		cmd := newMCPCommand(app.NewService(nil, nil), "v", defaultDeps())
		for k, v := range tc.flags {
			if err := cmd.Flags().Set(k, v); err != nil {
				t.Fatal(err)
			}
		}
		if got := mcpFleetOptions(cmd).LocalRoots; !slices.Equal(got, tc.want) {
			t.Errorf("%v: local roots %q, want %q", tc.flags, got, tc.want)
		}
	}
}

// TestImpactInferredNameNeverClears is the pacto_impact half of the gate rule
// app's test of the same name pins: a BREAKING change to a service whose name
// is only inferred never clears, though nothing depends on that name.
func TestImpactInferredNameNeverClears(t *testing.T) {
	write := func(dir, body string) string {
		t.Helper()
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "pacto.yaml"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	oldDir := write(filepath.Join(t.TempDir(), "payments-api"), "pactoVersion: \"2.5\"\nservice:\n  version: \"1.0.0\"\n"+
		"dependencies:\n  - name: ledger\n    ref: oci://ghcr.io/acme/ledger\n    compatibility: \"^1.0.0\"\n")
	newDir := write(filepath.Join(t.TempDir(), "payments-api"), "pactoVersion: \"2.5\"\nservice:\n  version: \"2.0.0\"\n")
	fleetRoot := t.TempDir()
	write(filepath.Join(fleetRoot, "webapp"), "pactoVersion: \"2.5\"\nservice:\n  name: webapp\n  version: \"1.0.0\"\n"+
		"dependencies:\n  - name: payments\n    ref: oci://ghcr.io/acme/payments\n    compatibility: \"^1.0.0\"\n")

	svc := app.NewService(nil, nil)
	cmd := newMCPCommand(svc, "v", defaultDeps())
	cmd.SetContext(context.Background())
	if err := cmd.Flags().Set("local", fleetRoot); err != nil {
		t.Fatal(err)
	}
	res, err := mcpImpactProvider(cmd, svc, defaultDeps(), true, true)(context.Background(), &fleet.FleetSnapshot{},
		pactomcp.ImpactRequest{OldRef: oldDir, NewRef: newDir})
	if err != nil {
		t.Fatal(err)
	}
	if res.Classification != "BREAKING" || res.Gate != impact.GateUnverified || res.GateCode() != impact.GateCodeServiceNameInferred {
		t.Fatalf("classification %s gate %s %s (%s), want unverified SERVICE_NAME_INFERRED", res.Classification, res.Gate, res.GateCode(), res.GateReason)
	}
}
