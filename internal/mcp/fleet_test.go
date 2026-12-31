package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/finding"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/tasks"
)

var fixedNow = time.Date(2026, 7, 29, 12, 0, 0, 0, time.UTC)

// buildFleetQuery assembles a rich in-memory snapshot: orders (with an OpenAPI
// interface → tools, a skill, and a declared dependency on payments), payments,
// plus targets covering a confirmed non-compliant finding, missing evidence and
// stale evidence.
func buildFleetQuery(t *testing.T) *fleet.Query {
	t.Helper()
	ordersFS := fstest.MapFS{
		"openapi.yaml":       {Data: testutil.TestOpenAPI()},
		"skills/checkout.md": {Data: []byte("# Checkout\n")},
	}
	orders := &contract.Contract{
		PactoVersion: "2.0",
		Service:      contract.Service{Name: "orders", Version: "1.0.0", Owner: contract.Owner{Team: "commerce"}},
		Interfaces:   []contract.Interface{{Name: "api", Type: contract.InterfaceTypeOpenAPI, Ref: "openapi.yaml"}},
		Dependencies: []contract.Dependency{{Name: "payments", Ref: "oci://ghcr.io/acme/payments", Required: true, Compatibility: "^1.0.0"}},
		Workload:     contract.WorkloadService,
	}
	payments := &contract.Contract{
		PactoVersion: "2.0",
		Service:      contract.Service{Name: "payments", Version: "2.0.0", Owner: contract.Owner{Team: "billing"}},
		Workload:     contract.WorkloadService,
	}
	old := fixedNow.Add(-48 * time.Hour)
	recent := fixedNow.Add(-1 * time.Hour)

	src := fleet.NewMemorySource("local", "local", &fleet.Collection{
		Revisions: []fleet.RawRevision{
			{Bundle: &contract.Bundle{Contract: orders, FS: ordersFS}, ResolvedRef: "oci://ghcr.io/acme/orders@sha256:o", Digest: "sha256:o"},
			{Bundle: &contract.Bundle{Contract: payments}, Digest: "sha256:p"},
		},
		Targets: []fleet.RawTarget{
			{
				Scope: "prod", Kind: "k8s", Name: "orders", Service: "orders",
				Compliance: fleet.StatusNonCompliant, Digest: "sha256:o", EvidenceAt: &recent,
				Findings: []finding.Finding{{
					Code: finding.CodeStatelessPersistent, Severity: finding.SeverityError,
					Category: finding.CategoryStateMismatch,
					Subject:  finding.SubjectRef{Kind: "service", Name: "orders"}, Message: "drift detected",
				}},
				Coverage: &fleet.Coverage{Evaluated: 2, Required: 3},
			},
			// Missing evidence: Unknown compliance with no EvidenceAt.
			{Scope: "prod", Kind: "k8s", Name: "payments", Service: "payments", Compliance: fleet.StatusUnknown},
			// Stale: old evidence older than the freshness window.
			{Scope: "eu", Kind: "k8s", Name: "orders-eu", Service: "orders", Compliance: fleet.StatusCompliant, EvidenceAt: &old},
		},
	})

	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{
		Now: func() time.Time { return fixedNow }, FreshnessWindow: 24 * time.Hour,
	}, src)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	return fleet.NewQuery(snap)
}

// callHandler registers one tool on a bare server and calls it through a real
// client session. Calling the handler function directly would bypass the SDK's
// schema validation, which is the layer that turns a wrong-typed argument into
// an error instead of a zero value, so the tests would not exercise it.
func callHandler[In any](t *testing.T, tool *mcpsdk.Tool, h mcpsdk.ToolHandlerFor[In, any], args map[string]any) *mcpsdk.CallToolResult {
	t.Helper()
	server := newBareServer("test", mcpsdk.ServerOptions{})
	mcpsdk.AddTool(server, tool, h)
	return callToolOn(t, server, tool.Name, args)
}

// decode parses a (non-error) handler result's JSON text into v.
func decode(t *testing.T, res *mcpsdk.CallToolResult, v any) {
	t.Helper()
	if res.IsError {
		t.Fatalf("unexpected error result: %s", resultText(t, res))
	}
	if err := json.Unmarshal([]byte(resultText(t, res)), v); err != nil {
		t.Fatalf("decode result: %v\ntext: %s", err, resultText(t, res))
	}
}

func TestFleetSearchHandler(t *testing.T) {
	q := buildFleetQuery(t)
	res := callHandler(t, fleetSearchTool(), fleetSearchHandler(q), map[string]any{"limit": 1})
	var out fleet.SearchResult
	decode(t, res, &out)
	if out.Count > 1 {
		t.Errorf("count = %d, want <= 1 (limit honored)", out.Count)
	}
	if out.Meta.AsOf.IsZero() {
		t.Error("expected meta.asOf to be set")
	}
	if out.Meta.Completeness == "" {
		t.Error("expected meta.completeness to be set")
	}
	if out.Total < 2 {
		t.Errorf("total = %d, want >= 2 services", out.Total)
	}
}

// TestFleetSearchHandler_InvalidFilter covers what the declared schema cannot:
// "integer" admits -1, and only the query knows a limit must be non-negative.
// A wrong TYPE is now rejected before the handler (see
// TestFleetTools_WrongTypedArgumentIsAnError); a wrong VALUE of the right type
// still has to come back as a visible error rather than a silent default.
func TestFleetSearchHandler_InvalidFilter(t *testing.T) {
	q := buildFleetQuery(t)
	res := callHandler(t, fleetSearchTool(), fleetSearchHandler(q), map[string]any{"limit": -1})
	if !res.IsError {
		t.Error("expected an error result for a negative limit")
	}
	// A label pair with no = is refused, never dropped into an unfiltered answer.
	if res := callHandler(t, fleetSearchTool(), fleetSearchHandler(q), map[string]any{"label": []string{"env:prod"}}); !res.IsError {
		t.Error("expected an error result for a label with no =")
	}
}

func TestFleetGetHandler_Service(t *testing.T) {
	q := buildFleetQuery(t)
	res := callHandler(t, fleetGetTool(), fleetGetHandler(q, nil, nil), map[string]any{"service": "orders"})
	var out fleet.ServiceView
	decode(t, res, &out)
	if out.Service == nil || out.Service.Name != "orders" {
		t.Fatalf("unexpected service view: %+v", out.Service)
	}
	tools := 0
	for _, c := range out.Capabilities {
		tools += len(c.Tools)
	}
	if tools == 0 {
		t.Error("expected tools derived from the OpenAPI interface")
	}
	if len(out.Dependencies) == 0 {
		t.Error("expected a declared dependency edge")
	}
}

func TestFleetGetHandler_Target(t *testing.T) {
	q := buildFleetQuery(t)
	res := callHandler(t, fleetGetTool(), fleetGetHandler(q, nil, nil), map[string]any{"target": "prod/k8s/orders"})
	var out fleet.TargetView
	decode(t, res, &out)
	if out.Target == nil || out.Target.Name != "orders" {
		t.Fatalf("unexpected target view: %+v", out.Target)
	}
	if out.Target.Compliance != fleet.StatusNonCompliant {
		t.Errorf("compliance = %q", out.Target.Compliance)
	}
}

func TestFleetGetHandler_Neither(t *testing.T) {
	q := buildFleetQuery(t)
	res := callHandler(t, fleetGetTool(), fleetGetHandler(q, nil, nil), map[string]any{})
	if !res.IsError {
		t.Error("expected error when neither service nor target is provided")
	}
}

func TestFleetGetHandler_TargetNotFound(t *testing.T) {
	q := buildFleetQuery(t)
	res := callHandler(t, fleetGetTool(), fleetGetHandler(q, nil, nil), map[string]any{"target": "ghost"})
	if !res.IsError {
		t.Error("expected error result for unknown target")
	}
}

func TestFleetGetHandler_ServiceNotFound(t *testing.T) {
	q := buildFleetQuery(t)
	res := callHandler(t, fleetGetTool(), fleetGetHandler(q, nil, nil), map[string]any{"service": "ghost"})
	if !res.IsError {
		t.Error("expected error result for unknown service")
	}
}

func TestFleetGraphHandler(t *testing.T) {
	q := buildFleetQuery(t)
	res := callHandler(t, fleetGraphTool(), fleetGraphHandler(q), map[string]any{"service": "orders", "transitive": true})
	var out fleet.GraphResult
	decode(t, res, &out)
	if out.Root != "orders" {
		t.Errorf("root = %q", out.Root)
	}
	found := false
	for _, n := range out.Nodes {
		if n.Name == "payments" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected payments among reached nodes, got %+v", out.Nodes)
	}
}

func TestFleetGraphHandler_Dependents(t *testing.T) {
	q := buildFleetQuery(t)
	res := callHandler(t, fleetGraphTool(), fleetGraphHandler(q), map[string]any{"service": "payments", "direction": "dependents"})
	var out fleet.GraphResult
	decode(t, res, &out)
	if out.Direction != fleet.DirectionDependents {
		t.Errorf("direction = %q", out.Direction)
	}
}

// The graph tool follows observed runtime calls, so an agent asking who calls a
// service also sees the callers no contract declares.
func TestFleetGraphHandler_IncludesObservedCallers(t *testing.T) {
	svc := func(name string) fleet.RawRevision {
		c := &contract.Contract{PactoVersion: "2.0", Service: contract.Service{Name: name, Version: "1.0.0", Owner: contract.Owner{Team: "t"}}}
		return fleet.RawRevision{Bundle: &contract.Bundle{Contract: c}, Digest: "sha256:" + name}
	}
	src := fleet.NewMemorySource("local", "local", &fleet.Collection{
		Revisions: []fleet.RawRevision{svc("payments"), svc("audit-log")},
		Observed:  []fleet.ObservedEdge{{From: "audit-log", To: "payments", Count: 1}},
	})
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return fixedNow }}, src)
	if err != nil {
		t.Fatal(err)
	}
	res := callHandler(t, fleetGraphTool(), fleetGraphHandler(fleet.NewQuery(snap)), map[string]any{"service": "payments", "direction": "dependents"})
	var out fleet.GraphResult
	decode(t, res, &out)
	if len(out.Nodes) != 1 || out.Nodes[0].Key != "audit-log" || out.Nodes[0].Provenance != fleet.ProvenanceObserved {
		t.Errorf("nodes = %+v, want audit-log reached by an observed edge", out.Nodes)
	}
}

func TestFleetGraphHandler_NotFound(t *testing.T) {
	q := buildFleetQuery(t)
	res := callHandler(t, fleetGraphTool(), fleetGraphHandler(q), map[string]any{"service": "ghost"})
	if !res.IsError {
		t.Error("expected error result for unknown graph root")
	}
}

func TestFleetStatusHandler(t *testing.T) {
	q := buildFleetQuery(t)
	res := callHandler(t, fleetStatusTool(), fleetStatusHandler(q), map[string]any{"needs_attention": true})
	var out fleet.StatusResult
	decode(t, res, &out)
	if len(out.Items) == 0 {
		t.Fatal("expected attention items in the union report")
	}
	codes := map[string]bool{}
	for _, it := range out.Items {
		codes[it.Code] = true
	}
	if !codes["NON_COMPLIANT"] {
		t.Errorf("expected a NON_COMPLIANT item, got codes %v", codes)
	}
}

// An agent that asks pacto_fleet_status with no arguments means "everything that
// needs attention", exactly as `pacto fleet status` with no flags does. The
// handler used to pass the all-false query through, so the answer was items:null
// while the CLI listed every item.
func TestFleetStatusHandler_EmptyInputMeansAll(t *testing.T) {
	q := buildFleetQuery(t)
	res := callHandler(t, fleetStatusTool(), fleetStatusHandler(q), map[string]any{})
	if strings.Contains(resultText(t, res), `"items": null`) {
		t.Fatalf("empty input answered items:null: %s", resultText(t, res))
	}
	var out fleet.StatusResult
	decode(t, res, &out)
	want := q.Status(fleet.StatusQuery{NeedsAttention: true})
	if len(out.Items) == 0 || len(out.Items) != len(want.Items) {
		t.Fatalf("empty input reported %d items, the union reports %d", len(out.Items), len(want.Items))
	}
}

func TestFleetExplainHandler(t *testing.T) {
	q := buildFleetQuery(t)
	res := callHandler(t, fleetExplainTool(), fleetExplainHandler(q, nil), map[string]any{"subject": "orders"})
	var out fleet.ExplainResult
	decode(t, res, &out)
	if out.Subject != "orders" || out.Kind != "service" {
		t.Errorf("unexpected explain result: %+v", out)
	}
	if len(out.Reasons) == 0 {
		t.Error("expected at least one reason for orders")
	}
}

func TestFleetExplainHandler_NotFound(t *testing.T) {
	q := buildFleetQuery(t)
	res := callHandler(t, fleetExplainTool(), fleetExplainHandler(q, nil), map[string]any{"subject": "ghost"})
	if !res.IsError {
		t.Error("expected error result for unknown explain subject")
	}
}

// --- server registration ---------------------------------------------------

// staticFleet is a source that always answers q; a nil q is no source.
func staticFleet(q *fleet.Query) FleetQuerySource {
	if q == nil {
		return nil
	}
	return func(context.Context) (*fleet.Query, error) { return q, nil }
}

// connectFleetServer wires an in-memory client to a fleet server and returns the
// session for tool/instruction inspection.
func connectFleetServer(t *testing.T, q *fleet.Query, provideImpact impactProvider) *mcpsdk.ClientSession {
	t.Helper()
	ctx := context.Background()
	var m Modes
	if q != nil {
		m.Fleet = &FleetMode{Src: staticFleet(q), Opts: FleetOptions{Impact: provideImpact}}
	}
	server := mustNew("test", Authoring{}, m)
	client := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "c", Version: "1"}, nil)
	t1, t2 := mcpsdk.NewInMemoryTransports()
	if _, err := server.Connect(ctx, t1, nil); err != nil {
		t.Fatalf("server connect: %v", err)
	}
	session, err := client.Connect(ctx, t2, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func TestNoFleetMode_OnlyAuthoringTools(t *testing.T) {
	session := connectFleetServer(t, nil, nil)
	names := toolNames(t, session)
	if !names["pacto_edit"] {
		t.Error("expected authoring tools to be registered")
	}
	for _, ft := range fleetToolNames {
		if names[ft] {
			t.Errorf("did not expect %s without a fleet mode", ft)
		}
	}
	if strings.Contains(readAgentContext(t, session), fleetInstructions) {
		t.Error("the fleet guidance should not be in the agent context without a fleet mode")
	}
}

func TestFleetMode_WithQuery_RegistersFleetTools(t *testing.T) {
	session := connectFleetServer(t, buildFleetQuery(t), nil)
	names := toolNames(t, session)
	if !names["pacto_edit"] {
		t.Error("expected authoring tools alongside fleet tools")
	}
	for _, ft := range fleetToolNames {
		if !names[ft] {
			t.Errorf("expected fleet tool %s to be registered", ft)
		}
	}
	// Where a tool this server lacks runs is marked in the text (markUnserved).
	if first, _, _ := strings.Cut(fleetInstructions, ". "); !strings.Contains(strings.ReplaceAll(readAgentContext(t, session), notServedHere, ""), first) {
		t.Error("the fleet guidance should be in the agent context when a query is set")
	}
}

// fleetToolNames enumerates the read-only fleet tools for the safety assertions.
var fleetToolNames = []string{
	"pacto_fleet_search", "pacto_fleet_get", "pacto_fleet_graph",
	"pacto_fleet_status", "pacto_fleet_explain",
	"pacto_fleet_entities", "pacto_fleet_entity", "pacto_fleet_attention",
	"pacto_fleet_neighborhood", "pacto_fleet_versions", "pacto_fleet_revision_document",
	"pacto_fleet_overview", "pacto_fleet_map",
}

// --- SAFETY ----------------------------------------------------------------

// (a) Read-only: no fleet tool implies mutation, and invoking every handler
// leaves the snapshot byte-for-byte unchanged.
func TestSafety_ReadOnly(t *testing.T) {
	for _, name := range append([]string{}, fleetToolNames...) {
		lower := strings.ToLower(name)
		for _, verb := range []string{"create", "edit", "delete", "write", "deploy", "apply", "set", "update", "invoke", "grant"} {
			if strings.Contains(lower, verb) {
				t.Errorf("fleet tool %q implies mutation (%q)", name, verb)
			}
		}
	}

	q := buildFleetQuery(t)
	before, err := json.Marshal(q.Snapshot())
	if err != nil {
		t.Fatal(err)
	}
	// Exercise every handler, including read paths that build derived views.
	_ = callHandler(t, fleetSearchTool(), fleetSearchHandler(q), map[string]any{})
	_ = callHandler(t, fleetGetTool(), fleetGetHandler(q, nil, nil), map[string]any{"service": "orders"})
	_ = callHandler(t, fleetGetTool(), fleetGetHandler(q, nil, nil), map[string]any{"target": "prod/k8s/orders"})
	_ = callHandler(t, fleetGraphTool(), fleetGraphHandler(q), map[string]any{"service": "orders", "transitive": true})
	_ = callHandler(t, fleetGraphTool(), fleetGraphHandler(q), map[string]any{"service": "payments", "direction": "dependents"})
	_ = callHandler(t, fleetStatusTool(), fleetStatusHandler(q), map[string]any{"needs_attention": true})
	_ = callHandler(t, fleetExplainTool(), fleetExplainHandler(q, nil), map[string]any{"subject": "orders"})

	after, err := json.Marshal(q.Snapshot())
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Error("snapshot mutated by a read-only handler")
	}
}

// (b) No secret leakage: a source error containing a fake secret must be
// sanitized to a generic category message before it reaches a consumer.
func TestSafety_NoSecretLeakage(t *testing.T) {
	const secret = "SUPERSECRET123"
	failing := fleet.NewFailingSource("oci", "oci", errors.New("token="+secret+" unauthorized"))
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, failing)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	for _, s := range snap.Sources {
		if s.Error != nil && strings.Contains(s.Error.Message, secret) {
			t.Fatalf("source error leaked the secret: %q", s.Error.Message)
		}
	}
	// Confirm it stays sanitized through a handler's meta.sources JSON.
	q := fleet.NewQuery(snap)
	res := callHandler(t, fleetSearchTool(), fleetSearchHandler(q), map[string]any{})
	if strings.Contains(resultText(t, res), secret) {
		t.Error("handler output leaked the secret")
	}
}

// (c) Bounded results: a snapshot with more than MaxSearchLimit services still
// returns at most MaxSearchLimit hits, even when the caller requests more.
func TestSafety_BoundedResults(t *testing.T) {
	n := fleet.MaxSearchLimit + 100
	revs := make([]fleet.RawRevision, 0, n)
	for i := 0; i < n; i++ {
		c := &contract.Contract{
			PactoVersion: "2.0",
			Service:      contract.Service{Name: fmt.Sprintf("svc-%04d", i), Version: "1.0.0"},
		}
		revs = append(revs, fleet.RawRevision{Bundle: &contract.Bundle{Contract: c}, Digest: fmt.Sprintf("sha256:%04d", i)})
	}
	src := fleet.NewMemorySource("local", "local", &fleet.Collection{Revisions: revs})
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, src)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	q := fleet.NewQuery(snap)
	res := callHandler(t, fleetSearchTool(), fleetSearchHandler(q), map[string]any{"limit": 100000})
	var out fleet.SearchResult
	decode(t, res, &out)
	if out.Count > fleet.MaxSearchLimit {
		t.Errorf("count = %d, want <= MaxSearchLimit (%d)", out.Count, fleet.MaxSearchLimit)
	}
}

// (d) Cyclic graph safety: a dependency cycle A→B→A must terminate and record
// the cycle rather than hang or panic.
func TestSafety_CyclicGraph(t *testing.T) {
	mk := func(name, dep string) *contract.Contract {
		return &contract.Contract{
			PactoVersion: "2.0",
			Service:      contract.Service{Name: name, Version: "1.0.0"},
			Dependencies: []contract.Dependency{{Name: dep, Ref: "oci://x/" + dep, Required: true}},
		}
	}
	src := fleet.NewMemorySource("local", "local", &fleet.Collection{
		Revisions: []fleet.RawRevision{
			{Bundle: &contract.Bundle{Contract: mk("a", "b")}, Digest: "sha256:a"},
			{Bundle: &contract.Bundle{Contract: mk("b", "a")}, Digest: "sha256:b"},
		},
	})
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, src)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	q := fleet.NewQuery(snap)
	res := callHandler(t, fleetGraphTool(), fleetGraphHandler(q), map[string]any{"service": "a", "transitive": true})
	var out fleet.GraphResult
	decode(t, res, &out)
	if len(out.Cycles) == 0 {
		t.Error("expected the A→B→A cycle to be recorded")
	}
}

// (e) Query text is a literal substring filter — never a shell command or path.
func TestSafety_QueryTextIsData(t *testing.T) {
	q := buildFleetQuery(t)
	for _, text := range []string{"$(rm -rf /)", "../../etc/passwd", "; DROP TABLE services;--"} {
		res := callHandler(t, fleetSearchTool(), fleetSearchHandler(q), map[string]any{"text": text})
		var out fleet.SearchResult
		decode(t, res, &out)
		if out.Count != 0 {
			t.Errorf("text %q matched %d services; expected literal (0) matches", text, out.Count)
		}
	}
}

// TestFleetSearch_StatusEnumIsTheWholeVocabulary pins the advertised closed set to
// the fleet's own table. An enum is a promise that nothing outside it is askable,
// and the hand-kept copy had drifted to five values: an agent sweeping status by
// status over the enum it was given omitted every Warning and Reference service
// from its "whole fleet" answer, with nothing in the response saying so.
func TestFleetSearch_StatusEnumIsTheWholeVocabulary(t *testing.T) {
	schema, ok := fleetSearchTool().InputSchema.(map[string]any)
	if !ok {
		t.Fatalf("expected an object schema, got %T", fleetSearchTool().InputSchema)
	}
	props, ok := schema["properties"].(map[string]any)
	if !ok {
		t.Fatal("expected a properties map on the search tool schema")
	}
	status, ok := props["status"].(map[string]any)
	if !ok {
		t.Fatal("expected a status property")
	}
	got := enumStrings(t, status)
	if want := fleet.CanonicalStatuses(); !slices.Equal(got, want) {
		t.Errorf("status enum = %v, want the canonical vocabulary %v", got, want)
	}
	// And every advertised value is one the filter really accepts, so the promise
	// holds in both directions.
	for _, s := range got {
		if !fleet.ValidStatus(s) {
			t.Errorf("enum advertises %q, which the fleet does not accept", s)
		}
	}
}

// TestFleetTools_WrongTypedArgumentIsAnError pins that the declared schema is
// enforced, not advisory. Each of these used to decode to the zero value and be
// read as "the caller did not ask for this", so the tool answered a different
// question than the one it was given and said nothing about it.
func TestFleetTools_WrongTypedArgumentIsAnError(t *testing.T) {
	q := buildFleetQuery(t)

	t.Run("max_depth as a string", func(t *testing.T) {
		// "3" became 0, which the traversal reads as unlimited: a caller bounding
		// a graph walk got an unbounded one.
		res := callHandler(t, fleetGraphTool(), fleetGraphHandler(q), map[string]any{
			"service": "orders", "transitive": true, "max_depth": "3",
		})
		if !res.IsError {
			t.Errorf("got %s, want an error result", resultText(t, res))
		}
	})

	t.Run("limit as a string", func(t *testing.T) {
		// "50" became 0, silently replaced by the default page size.
		res := callHandler(t, fleetSearchTool(), fleetSearchHandler(q), map[string]any{"limit": "50"})
		if !res.IsError {
			t.Errorf("got %s, want an error result", resultText(t, res))
		}
	})

	t.Run("status as a number", func(t *testing.T) {
		// 42 became "", dropping the filter and returning the whole fleet as if
		// every service matched.
		res := callHandler(t, fleetSearchTool(), fleetSearchHandler(q), map[string]any{"status": 42})
		if !res.IsError {
			t.Errorf("got %s, want an error result", resultText(t, res))
		}
	})
}

func TestFleetSearchHandler_BusinessDomain(t *testing.T) {
	q := buildFleetQuery(t)
	total := func(args map[string]any) int {
		var out fleet.SearchResult
		decode(t, callHandler(t, fleetSearchTool(), fleetSearchHandler(q), args), &out)
		return out.Total
	}
	all := total(map[string]any{})
	if got := total(map[string]any{"business_domain": fleet.NoBusinessDomain}); got != all {
		t.Errorf("(none) = %d, want every service (%d): the fixture declares no domain", got, all)
	}
	if got := total(map[string]any{"business_domain": "nope"}); got != 0 {
		t.Errorf("an undeclared domain = %d, want 0", got)
	}
}

func TestFleetSearchHandler_Offering(t *testing.T) {
	redis := &contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: "redis", Version: "7.0.0", Offering: "redis", Summary: "A shared cache"}}
	pay := &contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: "payments", Version: "1.0.0"}}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return fixedNow }},
		fleet.NewMemorySource("local", "local", &fleet.Collection{Revisions: []fleet.RawRevision{
			{Bundle: &contract.Bundle{Contract: redis}, Digest: "sha256:r"},
			{Bundle: &contract.Bundle{Contract: pay}, Digest: "sha256:p"},
		}}))
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	var out fleet.SearchResult
	decode(t, callHandler(t, fleetSearchTool(), fleetSearchHandler(q), map[string]any{"offering": "redis"}), &out)
	if out.Total != 1 || out.Services[0].Offering != "redis" || out.Services[0].Summary != "A shared cache" {
		t.Errorf("offering search = %+v", out.Services)
	}
	if res := callHandler(t, fleetSearchTool(), fleetSearchHandler(q), map[string]any{"offerings": "redis"}); !res.IsError {
		t.Errorf("an undeclared argument = %s, want an error result", resultText(t, res))
	}
	if !strings.Contains(fleetInstructions, "platform offering") {
		t.Error("the fleet instructions never mention a platform offering")
	}
}

// offeringFleet: postgresql 16.0.0 (deprecated) and 16.1.0 provide the
// postgresql offering; app depends on it, in the shop namespace, and vault in
// secretns.
func offeringFleet(t *testing.T) *fleet.Query {
	t.Helper()
	pg := func(v string, l *contract.InterfaceLifecycle) *contract.Contract {
		return &contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: "postgresql", Version: v, Offering: "postgresql", Lifecycle: l}}
	}
	consumer := func(name string) *contract.Contract {
		return &contract.Contract{PactoVersion: "2.4", Workload: contract.WorkloadService, Service: contract.Service{Name: name, Version: "1.0.0"},
			Dependencies: []contract.Dependency{{Name: "postgresql", Ref: "oci://ghcr.io/acme/postgresql", Required: true, Compatibility: "^16.0.0"}}}
	}
	k := fleet.SourceKindKubernetes
	src := fleet.NewMemorySource("k8s", "kubernetes", &fleet.Collection{
		Revisions: []fleet.RawRevision{
			{Bundle: &contract.Bundle{Contract: pg("16.0.0", &contract.InterfaceLifecycle{Deprecated: "2026-01-01"})}, Digest: "sha256:p0"},
			{Bundle: &contract.Bundle{Contract: pg("16.1.0", nil)}, Digest: "sha256:p1"},
			{Bundle: &contract.Bundle{Contract: consumer("app")}, Digest: "sha256:a"},
			{Bundle: &contract.Bundle{Contract: consumer("vault")}, Digest: "sha256:v"},
		},
		Targets: []fleet.RawTarget{
			{Scope: "shop", Kind: k, Name: "app", Service: "app", Compliance: fleet.StatusCompliant},
			{Scope: "secretns", Kind: k, Name: "vault", Service: "vault", Compliance: fleet.StatusCompliant},
		},
	})
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return fixedNow }}, src)
	if err != nil {
		t.Fatal(err)
	}
	return fleet.NewQuery(snap)
}

func TestFleetVersionsTool(t *testing.T) {
	q := offeringFleet(t)
	var out fleet.OfferingVersionsResult
	decode(t, callHandler(t, fleetVersionsTool(), fleetVersionsHandler(q), map[string]any{"offering": "postgresql", "range": "^16.1.0"}), &out)
	if len(out.Providers) != 1 {
		t.Fatalf("providers = %+v", out.Providers)
	}
	v := out.Providers[0].Versions
	if v.LatestCompatible == nil || v.LatestCompatible.Label != "postgresql 16.1.0" || v.Note == "" ||
		v.Items[0].RangeStatus != fleet.RangeSatisfied || v.Items[1].RangeStatus != fleet.RangeUnsatisfied || v.Items[1].Lifecycle == nil {
		t.Errorf("versions = %+v", v)
	}
	for _, args := range []map[string]any{{"offering": "postgresql", "range": "not a range"}, {"offering": "ghost"}, {}} {
		if res := callHandler(t, fleetVersionsTool(), fleetVersionsHandler(q), args); !res.IsError {
			t.Errorf("%v = %s, want an error result", args, resultText(t, res))
		}
	}
	if !strings.Contains(fleetInstructions, "Unknown means no current report") {
		t.Error("the fleet instructions never say what an Unknown provisioning status means")
	}
}

// TestFleetVersionsToolLinks: with a dashboard URL, the provider, each version
// and the latest compatible version link to their entity pages.
func TestFleetVersionsToolLinks(t *testing.T) {
	server := mustNew("test", Authoring{}, Modes{Fleet: &FleetMode{Src: staticFleet(offeringFleet(t)), Opts: FleetOptions{DashboardURL: "https://pacto.example"}}})
	text := resultText(t, callToolOn(t, server, "pacto_fleet_versions", map[string]any{"offering": "postgresql", "range": "^16.0.0"}))
	for _, want := range []string{`"href":"https://pacto.example/#/fleet/services/`, `"href":"https://pacto.example/#/fleet/revisions/`} {
		if !strings.Contains(strings.ReplaceAll(text, " ", ""), want) {
			t.Errorf("versions answer lacks %s:\n%s", want, text)
		}
	}
	if n := strings.Count(text, "/#/fleet/revisions/"); n != 3 {
		t.Errorf("revision hrefs = %d, want 3 (two versions and the latest compatible):\n%s", n, text)
	}
}

func TestFleetEntitiesConsumes(t *testing.T) {
	q := offeringFleet(t)
	var out fleet.EntityList
	decode(t, callHandler(t, fleetEntitiesTool(), fleetEntitiesHandler(q, false, nil, nil), map[string]any{"consumes": "postgresql"}), &out)
	var keys []string
	for _, e := range out.Entities {
		keys = append(keys, e.Key)
	}
	if !slices.Equal(keys, []string{"app", "vault"}) {
		t.Errorf("consumes = %v, want app and vault", keys)
	}
	if res := callHandler(t, fleetEntitiesTool(), fleetEntitiesHandler(q, false, nil, nil), map[string]any{"consumes": "Not A Slug"}); !res.IsError {
		t.Errorf("a bad slug = %s, want an error result", resultText(t, res))
	}
}

// TestFleetOfferingToolsAnswerFromTheView: under a restricted view the versions
// and consumes answers come from the view, so a consumer in a hidden namespace
// is never named.
func TestFleetOfferingToolsAnswerFromTheView(t *testing.T) {
	view := func(_ context.Context, _ *auth.TokenInfo, q *fleet.Query) (*fleet.Query, error) {
		return q.Restrict(func(_, ns string) bool { return ns != "secretns" }, nil), nil
	}
	server := mustNew("test", Authoring{}, Modes{Fleet: &FleetMode{Src: staticFleet(offeringFleet(t)), Opts: FleetOptions{View: view}}})
	for _, c := range []struct {
		tool string
		args map[string]any
	}{
		{"pacto_fleet_versions", map[string]any{"offering": "postgresql"}},
		{"pacto_fleet_entities", map[string]any{"consumes": "postgresql"}},
	} {
		text := resultText(t, callToolOn(t, server, c.tool, c.args))
		if strings.Contains(text, "vault") || strings.Contains(text, "secretns") {
			t.Errorf("%s names a hidden consumer:\n%s", c.tool, text)
		}
		if c.tool == "pacto_fleet_entities" && !strings.Contains(text, `"app"`) {
			t.Errorf("consumes lacks the visible consumer:\n%s", text)
		}
	}
}

// goldenPathFleet: the http-service golden path depends on postgresql, a
// running app consumes postgresql and gift-cards was created from the path.
func goldenPathFleet(t *testing.T) *fleet.Query {
	t.Helper()
	digest := "sha256:" + strings.Repeat("a", 64)
	pg := &contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: "postgresql", Version: "16.1.0", Offering: "postgresql"}}
	dep := []contract.Dependency{{Name: "postgresql", Ref: "oci://ghcr.io/acme/postgresql", Required: true, Compatibility: "^16.0.0"}}
	path := &contract.Contract{PactoVersion: "2.4", Dependencies: dep,
		Service: contract.Service{Name: "http-service", Version: "1.0.0", Template: &contract.Template{}}}
	app := &contract.Contract{PactoVersion: "2.4", Dependencies: dep, Service: contract.Service{Name: "app", Version: "1.0.0"}}
	created := &contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: "gift-cards", Version: "0.1.0",
		Origin: &contract.Origin{Ref: "oci://ghcr.io/acme/http-service:1.0.0", Digest: digest}}}
	src := fleet.NewMemorySource("k8s", fleet.SourceKindKubernetes, &fleet.Collection{
		Revisions: []fleet.RawRevision{
			{Bundle: &contract.Bundle{Contract: pg}, Digest: "sha256:p"},
			{Bundle: &contract.Bundle{Contract: path}, Digest: digest},
			{Bundle: &contract.Bundle{Contract: app}, Digest: "sha256:a"},
			{Bundle: &contract.Bundle{Contract: created}, Digest: "sha256:g"},
		},
		Targets: []fleet.RawTarget{{Scope: "shop", Kind: fleet.SourceKindKubernetes, Name: "app", Service: "app", Compliance: fleet.StatusCompliant}},
	})
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return fixedNow }}, src)
	if err != nil {
		t.Fatal(err)
	}
	return fleet.NewQuery(snap)
}

// listedKeys decodes an entities answer into its kind/key pairs.
func listedKeys(t *testing.T, res *mcpsdk.CallToolResult) []string {
	t.Helper()
	var out fleet.EntityList
	decode(t, res, &out)
	return entityKeys(out)
}

func TestFleetEntitiesTemplateArgs(t *testing.T) {
	q := goldenPathFleet(t)
	call := func(args map[string]any) []string {
		return listedKeys(t, callHandler(t, fleetEntitiesTool(), fleetEntitiesHandler(q, false, nil, nil), args))
	}
	if got := call(map[string]any{"template": "only"}); !slices.Equal(got, []string{"service/http-service"}) {
		t.Errorf("template=only = %v, want only the golden path", got)
	}
	if got := call(map[string]any{"template": "exclude", "kind": "service"}); slices.Contains(got, "service/http-service") || !slices.Contains(got, "service/app") {
		t.Errorf("template=exclude = %v", got)
	}
	if got := call(map[string]any{"created_from": "http-service"}); !slices.Equal(got, []string{"service/gift-cards"}) {
		t.Errorf("created_from = %v, want gift-cards", got)
	}
	if got := call(map[string]any{"consumes": "postgresql"}); !slices.Equal(got, []string{"service/app"}) {
		t.Errorf("consumes = %v, the golden path is never a consumer", got)
	}
	if res := callHandler(t, fleetEntitiesTool(), fleetEntitiesHandler(q, false, nil, nil), map[string]any{"template": "bogus"}); !res.IsError {
		t.Errorf("template=bogus = %s, want an error result", resultText(t, res))
	}
	if !strings.Contains(fleetInstructions, "template=only") {
		t.Error("the fleet instructions never mention golden paths")
	}
}

func TestFleetSearchTemplateArg(t *testing.T) {
	q := goldenPathFleet(t)
	var out fleet.SearchResult
	decode(t, callHandler(t, fleetSearchTool(), fleetSearchHandler(q), map[string]any{"template": "only"}), &out)
	if out.Total != 1 || out.Services[0].Name != "http-service" || !out.Services[0].Template {
		t.Errorf("template=only search = %+v", out.Services)
	}
	var rest fleet.SearchResult
	decode(t, callHandler(t, fleetSearchTool(), fleetSearchHandler(q), map[string]any{"template": "exclude"}), &rest)
	if out := rest; out.Total != 3 || slices.ContainsFunc(out.Services, func(s fleet.ServiceHit) bool { return s.Template }) {
		t.Errorf("template=exclude search = %+v", out.Services)
	}
}

func TestFleetEntitiesEnvironmentArg(t *testing.T) {
	props := fleetEntitiesTool().InputSchema.(map[string]any)["properties"].(map[string]any)
	env, _ := props["environment"].(map[string]any)
	if d, _ := env["description"].(string); !strings.HasPrefix(d, "With kind=target, the targets in this environment; otherwise it needs consumes and phase") || strings.Contains(d, "filters targets") {
		t.Errorf("environment property = %v", env)
	}
	q := offeringFleet(t)
	for _, args := range []map[string]any{{"environment": "production"}, {"kind": "service", "consumes": "postgresql", "environment": "production"}} {
		res := callHandler(t, fleetEntitiesTool(), fleetEntitiesHandler(q, false, nil, nil), args)
		if text := resultText(t, res); !res.IsError || !strings.Contains(text, "needs consumes and phase") || strings.Contains(text, "target") {
			t.Errorf("%v = %s, want the consumes and phase error without a target hint this tool cannot follow", args, text)
		}
	}
	if res := callHandler(t, fleetEntitiesTool(), fleetEntitiesHandler(q, false, nil, nil), map[string]any{"kind": "target", "environment": "production"}); res.IsError {
		t.Errorf("kind=target environment = %s, want the targets in that environment", resultText(t, res))
	}
	var out fleet.EntityList
	decode(t, callHandler(t, fleetEntitiesTool(), fleetEntitiesHandler(q, false, nil, nil),
		map[string]any{"consumes": "postgresql", "phase": "unknown", "environment": "production"}), &out)
	if !slices.ContainsFunc(out.Meta.Limitations, func(l fleet.Limitation) bool { return l.Code == fleet.LimitationProvisioningEnvironmentScoped }) {
		t.Errorf("meta = %+v, want the environment-scoped limitation", out.Meta.Limitations)
	}
}

// The entity tool names the service fields that carry environment provenance
// and the changes, in version order timed only from delivery history when reached is asked.
func TestFleetEntityDescriptionNamesChanges(t *testing.T) {
	d := fleetEntityTool().Description
	for _, want := range []string{"'placement'", "'changes'", "version order", "'provenance'", "'previous'", "'reached'", "'times'", "is signed", "'gaps'", "inferred or unknown"} {
		if !strings.Contains(d, want) {
			t.Errorf("description lacks %s", want)
		}
	}
}

// The entity tool names the resource fields of a service's uses, says the
// hidden count is a lower bound and that a resource's phase is no health.
func TestFleetEntityToolDescribesResources(t *testing.T) {
	d := fleetEntityTool().Description
	for _, want := range []string{"'providerOwner'", "'providerAvailability'", "'requested'", "configuration_reference row", "'consumption'", "not-reported", "'figures'", "'reported'", "never sums or converts", "'hiddenProviders'", "at least", "never the service's health", "elsewhere it runs in the provider's tools"} {
		if !strings.Contains(d, want) {
			t.Errorf("description lacks %s", want)
		}
	}
}

// The entity and neighborhood tools describe replaced services and the
// runtime-inferred edges the default views now show.
func TestFleetToolsDescribeInferredEdgesAndReplacements(t *testing.T) {
	for d, wants := range map[string][]string{
		fleetEntityTool().Description:       {"'replaces'", "'replacesTotal'", "'replacedFrom'"},
		fleetNeighborhoodTool().Description: {"default views with provenance inferred", "never satisfies a"},
	} {
		for _, want := range wants {
			if !strings.Contains(d, want) {
				t.Errorf("description lacks %s", want)
			}
		}
	}
}

// The attention and status tools name the provisioning category and its codes.
func TestFleetAttentionToolDescribesProvisioning(t *testing.T) {
	for _, d := range []string{fleetAttentionTool().Description, fleetStatusTool().Description} {
		for _, want := range []string{"provisioning", "PROVISIONING_FAILED", "PROVISIONING_STALE", "PROVISIONING_EXPIRING", "PROVISIONING_NOT_READY"} {
			if !strings.Contains(d, want) {
				t.Errorf("description lacks %s:\n%s", want, d)
			}
		}
	}
	if !strings.Contains(fleetInstructions, "unless a resource carries reported consumption") {
		t.Error("instructions lack the consumption clause in the Mira sentence")
	}
}

// TestFleetStatusToolNeverRecords pins that pacto_fleet_status has no
// run-record path: only pacto fleet status, with its own flag, writes coverage.
// pacto_stats reads records and pacto_feedback writes only feedback ones.
func TestFleetStatusToolNeverRecords(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("glob: %v", err)
	}
	for _, f := range files {
		if f == "stats.go" || f == "feedback.go" || strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(src), "runrecord") {
			t.Errorf("%s references runrecord; the fleet status tool must never record", f)
		}
	}
}

// TestFleetStatusScopedNamesNamespaces: an agent reading pacto_fleet_status
// over a source that watches a namespace list sees the namespaces and the
// limitation that says the rest is unknown.
func TestFleetStatusScopedNamesNamespaces(t *testing.T) {
	read := []string{"ledger", "payments"}
	src := fleet.NewMemorySource("c1", fleet.SourceKindKubernetes, &fleet.Collection{
		State:       &fleet.SourceState{Status: fleet.SourcePartial, Namespaces: read, NamespacesTotal: 2},
		Limitations: []fleet.Limitation{fleet.NamespaceScopeLimitation("c1", read, 0)},
	})
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, src)
	if err != nil {
		t.Fatal(err)
	}
	res := callHandler(t, fleetStatusTool(), fleetStatusHandler(fleet.NewQuery(snap)), map[string]any{})
	var out fleet.StatusResult
	decode(t, res, &out)
	if out.Meta.Completeness != fleet.CompletenessPartial || len(out.Meta.Sources) != 1 || !slices.Equal(out.Meta.Sources[0].Namespaces, read) {
		t.Fatalf("meta = %+v, want partial over [ledger payments]", out.Meta)
	}
	if !slices.ContainsFunc(out.Meta.Limitations, func(l fleet.Limitation) bool {
		return l.Code == fleet.LimitationK8sNamespaceScoped && strings.Contains(l.Message, "(ledger and payments)")
	}) {
		t.Errorf("limitations = %+v, want the scope", out.Meta.Limitations)
	}
}

// providerQuery: a Kubernetes source with targets in shop and hidden-ns and a
// provider row whose object and limitation name hidden-ns.
func providerQuery(t *testing.T) *fleet.Query {
	t.Helper()
	src := fleet.NewMemorySource("k8s", fleet.SourceKindKubernetes, &fleet.Collection{
		Targets: []fleet.RawTarget{
			{Scope: "shop", Kind: fleet.SourceKindKubernetes, Name: "app", Service: "app"},
			{Scope: "hidden-ns", Kind: fleet.SourceKindKubernetes, Name: "vault", Service: "vault"},
		},
		Providers: []fleet.Provider{{ID: "prometheus", Name: "Prometheus", Evidence: "served (monitoring.coreos.com/v1)", UsedFor: []string{"observed-calls"},
			Status: fleet.SourcePartial, Objects: []fleet.ProviderObject{{Kind: "Prometheus", Namespace: "hidden-ns", Name: "prom"}, {Kind: "Prometheus", Namespace: "shop", Name: "shop-prom"}},
			Limitations: []fleet.Limitation{{Code: "SCRAPE", Message: "hidden-ns scrape failed"}}}},
	})
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return fixedNow }}, src)
	if err != nil {
		t.Fatal(err)
	}
	return fleet.NewQuery(snap)
}

func TestFleetStatusCarriesProviders(t *testing.T) {
	var out fleet.StatusResult
	decode(t, callHandler(t, fleetStatusTool(), fleetStatusHandler(providerQuery(t)), map[string]any{}), &out)
	if len(out.Providers) != 1 || out.Providers[0].ID != "prometheus" || out.Providers[0].Source != "k8s" {
		t.Errorf("status providers = %+v", out.Providers)
	}
	if !strings.Contains(fleetStatusTool().Description, "'providers'") {
		t.Error("the tool description does not name providers")
	}
	if d := fleetStatusTool().Description; !strings.Contains(d, "'registry:<host>' row") || !strings.Contains(d, "separate from the operator's inferred registry row") {
		t.Error("the tool description does not tell the probed registry row from the operator's inferred one")
	}
}

// TestFleetStatusProvidersRestricted: a signed-in view keeps the row and drops
// what names a namespace the caller may not read.
func TestFleetStatusProvidersRestricted(t *testing.T) {
	view := func(_ context.Context, _ *auth.TokenInfo, q *fleet.Query) (*fleet.Query, error) {
		return q.Restrict(func(_, ns string) bool { return ns == "shop" }, nil), nil
	}
	server := mustNew("test", Authoring{}, Modes{Fleet: &FleetMode{Src: staticFleet(providerQuery(t)), Opts: FleetOptions{View: view}}})
	text := resultText(t, callToolOn(t, server, "pacto_fleet_status", map[string]any{}))
	if strings.Contains(text, "hidden-ns") || !strings.Contains(text, `"prometheus"`) || !strings.Contains(text, "shop-prom") {
		t.Errorf("restricted status providers:\n%s", text)
	}
}

func TestFleetGetDescribesOwnerProvenance(t *testing.T) {
	d := fleetGetTool().Description
	for _, want := range []string{"'ownerProvenance'", "declared-via-target", "attested", "inferred", "never fills 'owner'"} {
		if !strings.Contains(d, want) {
			t.Errorf("pacto_fleet_get description lacks %q: %s", want, d)
		}
	}
}

// The service owner's provenance and its attested source are named for agents.
func TestFleetGetDescriptionNamesOwnerSource(t *testing.T) {
	d := fleetGetTool().Description
	for _, want := range []string{"'ownerSource'", "declared (", "declared-via-target (", "attested (", "or inferred;"} {
		if !strings.Contains(d, want) {
			t.Errorf("pacto_fleet_get description lacks %q", want)
		}
	}
}

// pacto_fleet_get hands an agent the link of a workload the operator linked
// with no Pacto.
func TestMCPFleetGetCarriesLink(t *testing.T) {
	src := fleet.NewMemorySource("linked", "kubernetes-linked", &fleet.Collection{
		Targets: []fleet.RawTarget{{Scope: "shop", Kind: fleet.SourceKindKubernetes, Name: "Deployment/payments", Service: "payments", Compliance: fleet.StatusUnknown,
			Link: &fleet.ObservedLink{Signal: fleet.LinkSignalAnnotation, Value: "oci://ghcr.io/acme/contracts/payments:2.3.0"}}},
	})
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return fixedNow }}, src)
	if err != nil {
		t.Fatal(err)
	}
	res := callHandler(t, fleetGetTool(), fleetGetHandler(fleet.NewQuery(snap), nil, nil), map[string]any{"target": string(fleet.NewTargetKey("shop", fleet.SourceKindKubernetes, "Deployment/payments"))})
	var out struct {
		Target struct {
			Link *struct {
				Signal string `json:"signal"`
				Value  string `json:"value"`
			} `json:"link"`
		} `json:"target"`
	}
	decode(t, res, &out)
	if l := out.Target.Link; l == nil || l.Signal != fleet.LinkSignalAnnotation || l.Value != "oci://ghcr.io/acme/contracts/payments:2.3.0" {
		t.Fatalf("link = %+v\n%s", l, resultText(t, res))
	}
}

// pacto_fleet_get hands an agent the producer that contributed a service.
func TestMCPFleetGetCarriesContribution(t *testing.T) {
	const repo = "ghcr.io/acme/pacto-inferred/my-idp/services"
	raw := "pactoVersion: \"2.5\"\nservice:\n  name: checkout\n  version: 0.1.0\n"
	rev := fleet.RawRevision{
		Bundle:      &contract.Bundle{Contract: &contract.Contract{PactoVersion: "2.5", Service: contract.Service{Name: "checkout", Version: "0.1.0"}}, RawYAML: []byte(raw), FS: fstest.MapFS{}},
		ResolvedRef: repo + "@sha256:c", Digest: "sha256:c",
		Contributor: &fleet.Contributor{Producer: "my-idp", KeyID: "k", ReadAt: fixedNow, AsOf: fixedNow.Add(-time.Hour)},
	}
	src := fleet.NewMemorySource("evidence", fleet.SourceKindEvidenceHTTP, &fleet.Collection{Revisions: []fleet.RawRevision{rev}})
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return fixedNow }}, src)
	if err != nil {
		t.Fatal(err)
	}
	res := callHandler(t, fleetGetTool(), fleetGetHandler(fleet.NewQuery(snap), nil, nil), map[string]any{"service": "checkout"})
	var out struct {
		Service struct {
			Declaration  string `json:"declaration"`
			Contribution *struct {
				Producer string `json:"producer"`
			} `json:"contribution"`
		} `json:"service"`
	}
	decode(t, res, &out)
	if c := out.Service.Contribution; c == nil || c.Producer != "my-idp" || out.Service.Declaration != fleet.DeclarationInferred {
		t.Fatalf("service = %+v\n%s", out.Service, resultText(t, res))
	}
}

// The pacto_fleet_get description tells an agent a contributed service is a
// producer's record.
func TestFleetToolDescriptionNamesContributions(t *testing.T) {
	d := fleetGetTool().Description
	for _, want := range []string{"A contributed service is inferred: a producer's record, never a contract", "'contribution'", "'reportedBy'"} {
		if !strings.Contains(d, want) {
			t.Errorf("pacto_fleet_get description lacks %q", want)
		}
	}
}

// TestClosestRespectsRestrict: a restricted caller asking for a near miss of
// a service hidden from them reads no name of it in the refusal.
func TestClosestRespectsRestrict(t *testing.T) {
	view := func(_ context.Context, _ *auth.TokenInfo, q *fleet.Query) (*fleet.Query, error) {
		return q.Restrict(func(_, ns string) bool { return ns != "secretns" }, nil), nil
	}
	server := mustNew("test", Authoring{}, Modes{Fleet: &FleetMode{Src: staticFleet(offeringFleet(t)), Opts: FleetOptions{View: view}}})
	res := callToolOn(t, server, "pacto_fleet_get", map[string]any{"service": "vaul"})
	r := structuredRefusal(t, res)
	if !res.IsError || r == nil || r.Closest != "" {
		t.Fatalf("%+v %s", r, resultText(t, res))
	}
	for _, s := range []string{r.Closest, r.Message, r.Path, resultText(t, res)} {
		if strings.Contains(s, "vault") || strings.Contains(s, "secretns") {
			t.Errorf("the refusal names a hidden service: %q", s)
		}
	}
}

// dg is a digest of s.
func dg(s string) string { return fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(s))) }

// consumersQuery holds obs-platform (its lgtm stack admitting
// payments/checkout@dev) and n collector services, checkout first, in dev
// on cluster B, each sending to obs-platform@ops.
func consumersQuery(t *testing.T, n int) *fleet.Query {
	t.Helper()
	rev := func(c *contract.Contract, files fstest.MapFS) fleet.RawRevision {
		d := dg(c.Service.Name)
		return fleet.RawRevision{Bundle: &contract.Bundle{Contract: c, FS: files}, Domain: "ghcr.io/acme", ResolvedRef: "oci://ghcr.io/acme/" + c.Service.Name + "@" + d, Digest: d}
	}
	ref := func(name string) string { return "oci://ghcr.io/acme/" + name + "@" + dg(name) }
	svc := func(name, domain string) *contract.Contract {
		return &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: name, Version: "1.0.0", Domain: domain}}
	}
	iface := svc("lgtm", "")
	iface.Interface = &contract.CanonicalInterface{Serves: []contract.InterfaceServe{{Name: "otlp", Protocol: "grpc", Port: 4317, Allow: "ingest.allow"}}}
	collector := svc("collector", "")
	collector.Configurations = []contract.Configuration{{Name: "provisioning", Schema: "s.json"}}
	obs := svc("obs-platform", "platform")
	obs.Configurations = []contract.Configuration{{Name: "lgtm", Ref: ref("lgtm"), Values: map[string]any{"ingest": map[string]any{"allow": []any{"payments/checkout@dev"}}}}}
	revs := []fleet.RawRevision{rev(iface, nil), rev(obs, nil),
		rev(collector, fstest.MapFS{"s.json": {Data: []byte(`{"type":"object","properties":{"backend":{"type":"string","x-pacto-service":"otlp"}}}`)}})}
	var targets []fleet.RawTarget
	for i := range n {
		name := "checkout"
		if i > 0 {
			name = fmt.Sprintf("checkout-%02d", i)
		}
		c := svc(name, "payments")
		c.Configurations = []contract.Configuration{{Name: "telemetry", Ref: ref("collector"), Values: map[string]any{"backend": "obs-platform@ops"}}}
		revs = append(revs, rev(c, nil))
		targets = append(targets, fleet.RawTarget{Scope: "payments", Kind: "k8s", Name: name, Service: name, Domain: "ghcr.io/acme", Digest: dg(name),
			Compliance: fleet.StatusCompliant, EvidenceAt: &fixedNow, Labels: map[string]string{fleet.TargetEnvironmentLabel: "dev"},
			Cluster: &fleet.Cluster{ID: "B", Name: "B", NameSource: fleet.ClusterNameFromContext}})
	}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return fixedNow }},
		fleet.NewMemorySource("oci", "oci", &fleet.Collection{Revisions: revs}), fleet.NewMemorySource("k8s", "k8s", &fleet.Collection{Targets: targets}))
	if err != nil {
		t.Fatal(err)
	}
	return fleet.NewQuery(snap)
}

// TestFleetGetListsServiceRefConsumers: obs-platform names checkout, in
// dev on cluster B, its tenant and that it is admitted.
func TestFleetGetListsServiceRefConsumers(t *testing.T) {
	res := callHandler(t, fleetGetTool(), fleetGetHandler(consumersQuery(t, 1), nil, nil), map[string]any{"service": "obs-platform"})
	var out struct {
		Consumers []fleet.UseConsumer `json:"consumers"`
	}
	decode(t, res, &out)
	if c := out.Consumers; len(c) != 1 || !strings.HasSuffix(string(c[0].Service), "checkout") || c[0].Environment != "dev" || c[0].Cluster != "B" ||
		c[0].Tenant != "payments.checkout.dev" || c[0].Admitted == nil || !*c[0].Admitted || c[0].Serves != "otlp" || c[0].Via != "telemetry.backend" {
		t.Fatalf("%+v", c)
	}
}

// TestFleetGetWithinBudget: a stack with more collectors than the answer
// lists answers within pacto_fleet_get's row, counting the rest.
func TestFleetGetWithinBudget(t *testing.T) {
	res := callHandler(t, fleetGetTool(), fleetGetHandler(consumersQuery(t, maxConsumers+2), nil, nil), map[string]any{"service": "obs-platform"})
	var out struct {
		Consumers      []fleet.UseConsumer `json:"consumers"`
		ConsumersTotal int                 `json:"consumersTotal"`
	}
	decode(t, res, &out)
	budget := 0
	for _, r := range fleet.Budgets().Reads {
		if r.Surface == "mcp" && r.Read == "pacto_fleet_get" {
			budget = r.Bytes
		}
	}
	if len(out.Consumers) != maxConsumers || out.ConsumersTotal != maxConsumers+2 || answerBytes(res) > budget {
		t.Fatalf("%d consumers of %d in %d bytes (budget %d)", len(out.Consumers), out.ConsumersTotal, answerBytes(res), budget)
	}
}

// TestFleetGetBackups: with backups, pacto_fleet_get answers the data box's
// policy, restores, runs and range as Query.Backups does, reading runs with
// the server's reader; backups without a service is refused.
func TestFleetGetBackups(t *testing.T) {
	q := fleet.NewQuery(testutil.BuildCanonical(t, testutil.CanonicalBackups(t, "")))
	read := func(context.Context, string) ([]fleet.BackupRun, []fleet.ContinuousLog, error) {
		return []fleet.BackupRun{{Name: "orders-db-0", Kind: "Backup.postgresql.cnpg.io", At: "2026-12-14T02:00:00Z", Status: fleet.BackupSucceeded}}, nil, nil
	}
	var v fleet.BackupsView
	decode(t, callHandler(t, fleetGetTool(), fleetGetHandler(q, nil, read), map[string]any{"service": "orders", "backups": "db"}), &v)
	if v.Policy == nil || v.Policy.Configuration != "nightly" || len(v.Runs) != 1 || v.Range == nil || len(v.Restore) != 2 {
		t.Fatalf("backups = %+v", v)
	}
	if res := callHandler(t, fleetGetTool(), fleetGetHandler(q, nil, read), map[string]any{"backups": "db"}); !res.IsError {
		t.Fatal("backups without a service")
	}
}

// TestFleetGetPrerequisites (R15-fields): with prerequisites, pacto_fleet_get
// answers what a service's newest revision needs that Pacto does not make by
// the one rule GET /api/fleet/prerequisites and a service plan answer;
// without a service it is refused.
func TestFleetGetPrerequisites(t *testing.T) {
	q := fleet.NewQuery(testutil.BuildCanonical(t, testutil.CanonicalPrerequisites(t)))
	var v fleet.PrerequisitesView
	decode(t, callHandler(t, fleetGetTool(), fleetGetHandler(q, nil, nil), map[string]any{"service": "orders", "prerequisites": true}), &v)
	if len(v.Findings) != 3 || v.Findings[0].Code != "GatewayCertMissing" || v.Findings[0].Who != "team edge" {
		t.Fatalf("prerequisites = %+v", v)
	}
	// the served route answer the service page draws reaches an agent the same (R15-fields)
	if want, _ := q.Prerequisites(fleet.PrerequisitesQuery{Service: "orders"}); !reflect.DeepEqual(v.Routes, want.Routes) || len(v.Routes) != 2 || v.Routes[0].Said == "" {
		t.Fatalf("routes = %+v, want %+v", v.Routes, want.Routes)
	}
	if res := callHandler(t, fleetGetTool(), fleetGetHandler(q, nil, nil), map[string]any{"prerequisites": true}); !res.IsError {
		t.Fatal("prerequisites without a service")
	}
}

// TestWithCheckout (cold test r13 M19): a service a local read found in a
// folder is marked local with the name pacto_block_plan takes; a published
// one is answered as it is.
func TestWithCheckout(t *testing.T) {
	v := &fleet.ServiceView{Revisions: []*fleet.ContractRevision{{RequestedRef: "oci://r/pay:1.0.0"}, {RequestedRef: "file://payments-webhooks"}, {RequestedRef: "file:///abs/x"}}}
	l, ok := withCheckout(serviceAnswer{ServiceView: v}).(localService)
	if !ok || l.Checkout != "./payments-webhooks" || l.PlanAs != "service/./payments-webhooks" || !strings.Contains(l.Local, "not a registry") {
		t.Fatalf("%+v", l)
	}
	if v := (&fleet.ServiceView{Revisions: []*fleet.ContractRevision{{RequestedRef: "file://./a"}}}); withCheckout(serviceAnswer{ServiceView: v}).(localService).Checkout != "./a" {
		t.Fatal("a ./ folder")
	}
	if _, local := withCheckout(serviceAnswer{ServiceView: &fleet.ServiceView{}}).(localService); local {
		t.Fatal("a published service marked local")
	}
}

// TestFleetNothingFoundOnFoldersOnly (cold test r14 C19): on a server that
// reads only folders, a NotFound and an empty search or listing name the
// restart command that reads a registry; a server with a registry source
// keeps its plain answers.
func TestFleetNothingFoundOnFoldersOnly(t *testing.T) {
	folders := fleet.NewQuery(&fleet.FleetSnapshot{Sources: []fleet.SourceState{{ID: "local", Kind: "local"}}})
	res := callHandler(t, fleetGetTool(), fleetGetHandler(folders, nil, nil), map[string]any{"service": "ghost"})
	if txt := resultText(t, res); !res.IsError || !strings.Contains(txt, tasks.RestartCommand("<registry>")) {
		t.Errorf("NotFound on folders only = %s", txt)
	}
	for _, r := range []*mcpsdk.CallToolResult{
		callHandler(t, fleetSearchTool(), fleetSearchHandler(folders), map[string]any{"text": "ghost"}),
		callHandler(t, fleetEntitiesTool(), fleetEntitiesHandler(folders, false, nil, nil), map[string]any{"text": "ghost"}),
	} {
		if txt := resultText(t, r); !strings.Contains(txt, `"next"`) || !strings.Contains(txt, "/pacto-index --registry") {
			t.Errorf("empty answer on folders only = %s", txt)
		}
	}
	q := fleet.NewQuery(&fleet.FleetSnapshot{Sources: []fleet.SourceState{{ID: "local", Kind: "local"}, {ID: "registry-index", Kind: "index"}}})
	if txt := resultText(t, callHandler(t, fleetGetTool(), fleetGetHandler(q, nil, nil), map[string]any{"service": "ghost"})); strings.Contains(txt, "restart") {
		t.Errorf("a server with a registry source still sends a restart: %s", txt)
	}
	if txt := resultText(t, callHandler(t, fleetSearchTool(), fleetSearchHandler(q), map[string]any{"text": "zzz-nothing"})); strings.Contains(txt, "reads only local folders") {
		t.Errorf("empty search beside a registry = %s", txt)
	}
}
