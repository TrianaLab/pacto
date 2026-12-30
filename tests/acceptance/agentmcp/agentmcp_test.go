package agentmcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// fixtureBudgets caps small at the table default and big at 50 bytes;
// write and unrowed have no row.
const fixtureBudgets = `{"defaults": {"answerBytes": 8192, "fullAnswerBytes": 65536},
 "reads": [{"surface": "mcp", "read": "small", "bytes": 8192}, {"surface": "mcp", "read": "big", "bytes": 50},
  {"surface": "mcp", "read": "defaulted"}, {"surface": "cli", "read": "write", "bytes": 10}]}`

// infraPrompt is the text the dashboard /mcp serves for
// pacto_add_to_service (internal/mcp prompts.go), where pacto_edit
// is not served.
const infraPrompt = `Create infrastructure from an offering

1. Find the offering: call pacto_fleet_entities with consumable true. Each row's consumable lists the providers with version, digest, parameters and a snippet.
2. Add the offering to the contract of invoices with pacto_edit, from the row's snippet. Set only the parameters the offering schema marks x-pacto-tier: tunable. This server does not serve pacto_edit: start pacto mcp --transport stdio beside the contract files.
3. Draft the contract with pacto_block_plan.
4. Check the contract with pacto_check until it reports valid.
5. Plan the provision: call pacto_delivery_operation_plan with type delivery.pacto.trianalab.io/provision and the Stage. Every entry in verdicts (the gates pacto.provisionTarget, pacto.offering) reads Pass; pacto_delivery_refusals lists refused provisions.
6. To tell the person which consumers the change affects, call pacto_impact.
7. Confirm: show the person the plan.
8. Propose with pacto_delivery_operation_propose: pass the plan's intent_digest and a correlation_id you keep.
9. Follow the outcome: subscribe to pacto://changes/delivery. Then read the offering use's provisioning status on pacto_fleet_get {entity: true}.
10. Every write follows one pattern: plan, impact, confirm or sign, result and the outcome by subscription with the correlation id.`

// investigatePrompt names tools in conditional sentences: a drill out
// only some items have and a fix only some problems need.
const investigatePrompt = `Investigate a problem

1. Start at pacto_fleet_attention with service reports. Items come most severe first.
2. Drill in: call pacto_fleet_explain on the item's entity.
3. Drill out: the item's drill out lists the direct consumers and, where this server serves it, the exact pacto_impact call; run it.
4. When the fix is an operation, plan it with pacto_delivery_operation_plan. This server does not serve pacto_fleet_map {traverse: true}: start pacto mcp --fleet.
5. Read the graph with pacto_fleet_map {traverse: true}.`

const changesURI = "pacto://changes/delivery"

// fixture is an MCP server over HTTP that records what each request
// carried.
type fixture struct {
	url    string
	server *mcpsdk.Server
	mu     sync.Mutex
	auth   []string
	client string
	// ended are the session ids the server ended: it answers 404.
	ended map[string]bool
	// subs are the sessions that subscribed, in order.
	subs []string
	// logged is what a read of the changes topic with ?since= lists.
	logged []map[string]any
}

// end ends session id as Pacto does at its deadline: closed on the server,
// and every later request answered 404.
func (f *fixture) end(id string) {
	f.mu.Lock()
	f.ended = map[string]bool{id: true}
	f.mu.Unlock()
	for ss := range f.server.Sessions() {
		if ss.ID() == id {
			_ = ss.Close()
		}
	}
}

func (f *fixture) subscribers() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.subs)
}

func (f *fixture) seen() ([]string, string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.auth), f.client
}

func text(s string) *mcpsdk.CallToolResult {
	return &mcpsdk.CallToolResult{Content: []mcpsdk.Content{&mcpsdk.TextContent{Text: s}}}
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{}
	s := mcpsdk.NewServer(&mcpsdk.Implementation{Name: "fixture", Version: "1"}, &mcpsdk.ServerOptions{
		SubscribeHandler: func(_ context.Context, req *mcpsdk.SubscribeRequest) error {
			f.mu.Lock()
			f.subs = append(f.subs, req.Session.ID())
			f.mu.Unlock()
			return nil
		},
		UnsubscribeHandler: func(context.Context, *mcpsdk.UnsubscribeRequest) error { return nil },
	})
	read := &mcpsdk.ToolAnnotations{ReadOnlyHint: true}
	add := func(name string, ann *mcpsdk.ToolAnnotations, res func(*mcpsdk.CallToolRequest) *mcpsdk.CallToolResult) {
		s.AddTool(&mcpsdk.Tool{Name: name, InputSchema: map[string]any{"type": "object"}, Annotations: ann}, func(_ context.Context, req *mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
			return res(req), nil
		})
	}
	add("small", read, func(req *mcpsdk.CallToolRequest) *mcpsdk.CallToolResult {
		f.mu.Lock()
		f.client = req.Session.InitializeParams().ClientInfo.Name
		f.mu.Unlock()
		return text(strings.Repeat("a", 100))
	})
	add("big", read, func(*mcpsdk.CallToolRequest) *mcpsdk.CallToolResult {
		return &mcpsdk.CallToolResult{Content: []mcpsdk.Content{&mcpsdk.TextContent{Text: "{}"}},
			StructuredContent: map[string]any{"items": strings.Repeat("b", 200)}}
	})
	add("write", nil, func(*mcpsdk.CallToolRequest) *mcpsdk.CallToolResult { return text(strings.Repeat("w", 9000)) })
	add("unrowed", read, func(*mcpsdk.CallToolRequest) *mcpsdk.CallToolResult { return text("{}") })
	add("refuse", nil, func(*mcpsdk.CallToolRequest) *mcpsdk.CallToolResult {
		return &mcpsdk.CallToolResult{IsError: true, Content: []mcpsdk.Content{&mcpsdk.TextContent{Text: "OfferingNotAccepted: refused"}},
			StructuredContent: map[string]any{"plan": map[string]any{}, "refusal": map[string]any{
				"code": "OfferingNotAccepted", "subject": "invoices", "path": "dependencies[0].offering", "message": "refused",
				"closest": "postgresql", "cli": "pacto block plan offering/postgresql", "mcp": "pacto_block_plan"}}}
	})
	add("refuse_bare", nil, func(*mcpsdk.CallToolRequest) *mcpsdk.CallToolResult {
		return &mcpsdk.CallToolResult{IsError: true, StructuredContent: map[string]any{"refusal": map[string]any{
			"code": "CallFailed", "path": "", "message": "failed", "cli": "", "mcp": ""}}}
	})
	add("refuse_mcp_only", nil, func(*mcpsdk.CallToolRequest) *mcpsdk.CallToolResult {
		return &mcpsdk.CallToolResult{IsError: true, StructuredContent: map[string]any{"refusal": map[string]any{
			"code": "PlanStale", "path": "intent_digest", "message": "moved", "cli": "pacto block plan service/invoices", "mcp": ""}}}
	})
	s.AddPrompt(&mcpsdk.Prompt{Name: "pacto_add_to_service"}, func(context.Context, *mcpsdk.GetPromptRequest) (*mcpsdk.GetPromptResult, error) {
		return &mcpsdk.GetPromptResult{Messages: []*mcpsdk.PromptMessage{{Role: "user", Content: &mcpsdk.TextContent{Text: infraPrompt}}}}, nil
	})
	s.AddPrompt(&mcpsdk.Prompt{Name: "pacto_investigate", Description: "Investigate a problem"}, func(context.Context, *mcpsdk.GetPromptRequest) (*mcpsdk.GetPromptResult, error) {
		return &mcpsdk.GetPromptResult{Messages: []*mcpsdk.PromptMessage{{Role: "user", Content: &mcpsdk.TextContent{Text: investigatePrompt}}}}, nil
	})
	s.AddPrompt(&mcpsdk.Prompt{Name: "pacto_promote"}, func(context.Context, *mcpsdk.GetPromptRequest) (*mcpsdk.GetPromptResult, error) {
		return &mcpsdk.GetPromptResult{Meta: mcpsdk.Meta{StepsMeta: []map[string]any{
			{"tool": "pacto_fleet_explain", "required": true}, {"tool": "pacto_delivery_refusals", "required": false, "when": "the plan refuses"},
			{"tool": "pacto_delivery_operation_plan", "required": true, "stopWhen": "the plan is refused"},
			{"tool": "pacto_delivery_operation_propose", "required": true}}},
			Messages: []*mcpsdk.PromptMessage{{Role: "user", Content: &mcpsdk.TextContent{Text: "Plan with pacto_delivery_status {view: candidates}."}}}}, nil
	})
	s.AddResource(&mcpsdk.Resource{URI: changesURI, Name: "delivery changes"}, func(context.Context, *mcpsdk.ReadResourceRequest) (*mcpsdk.ReadResourceResult, error) {
		return &mcpsdk.ReadResourceResult{Contents: []*mcpsdk.ResourceContents{{URI: changesURI, Text: "{}"}}}, nil
	})
	s.AddResourceTemplate(&mcpsdk.ResourceTemplate{URITemplate: "pacto://changes/{topic}{?since}", Name: "changes"},
		func(_ context.Context, req *mcpsdk.ReadResourceRequest) (*mcpsdk.ReadResourceResult, error) {
			f.mu.Lock()
			body, err := json.Marshal(map[string]any{"complete": true, "changes": f.logged})
			f.mu.Unlock()
			return &mcpsdk.ReadResourceResult{Contents: []*mcpsdk.ResourceContents{{URI: req.Params.URI, Text: string(body)}}}, err
		})
	h := mcpsdk.NewStreamableHTTPHandler(func(*http.Request) *mcpsdk.Server { return s }, &mcpsdk.StreamableHTTPOptions{Stateless: false})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.auth = append(f.auth, r.Header.Get("Authorization"))
		gone := f.ended[r.Header.Get("Mcp-Session-Id")]
		f.mu.Unlock()
		if gone {
			http.Error(w, "this session is gone: initialize again", http.StatusNotFound)
			return
		}
		h.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	f.url, f.server = srv.URL, s
	return f
}

// dial connects to f as the e2e agent with the fixture's budgets.
func dial(t *testing.T, f *fixture) *Session {
	t.Helper()
	path := filepath.Join(t.TempDir(), "budgets.json")
	if err := os.WriteFile(path, []byte(fixtureBudgets), 0o600); err != nil {
		t.Fatal(err)
	}
	b, err := LoadBudgets(path)
	if err != nil {
		t.Fatal(err)
	}
	s, err := Dial(t.Context(), f.url, "agent-token", "pacto-e2e-agent", b)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestDialSendsBearerAndClientName(t *testing.T) {
	f := newFixture(t)
	s := dial(t, f)
	if _, err := s.Call(t.Context(), "small", nil); err != nil {
		t.Fatal(err)
	}
	auth, client := f.seen()
	if len(auth) == 0 || slices.ContainsFunc(auth, func(a string) bool { return a != "Bearer agent-token" }) {
		t.Fatalf("authorization headers %q", auth)
	}
	if client != "pacto-e2e-agent" {
		t.Fatalf("client name %q", client)
	}
}

// A server that ends the session (Pacto at its bounded lifetime) answers
// 404; the agent initializes again and the call runs on the new session.
func TestCallInitializesAgainWhenTheServerEndsTheSession(t *testing.T) {
	f := newFixture(t)
	s := dial(t, f)
	if _, err := s.Call(t.Context(), "small", nil); err != nil {
		t.Fatal(err)
	}
	old := s.cs.ID()
	f.mu.Lock()
	f.ended = map[string]bool{old: true}
	f.mu.Unlock()
	if _, err := s.Call(t.Context(), "small", nil); err != nil {
		t.Fatalf("call after the server ended the session: %v", err)
	}
	if s.cs.ID() == old || len(s.Calls) != 2 {
		t.Fatalf("session %q (was %q), %d calls", s.cs.ID(), old, len(s.Calls))
	}
}

func TestCallRecordsBytesAndBudget(t *testing.T) {
	s := dial(t, newFixture(t))
	if _, err := s.Call(t.Context(), "small", map[string]any{}); err != nil {
		t.Fatal(err)
	}
	c := s.Calls[0]
	if c.Tool != "small" || c.Bytes < 100 || c.Bytes > 300 || c.Budget != 8192 || c.Over || c.Unbudgeted {
		t.Fatalf("%+v", c)
	}
}

func TestCallOverBudgetMarksOver(t *testing.T) {
	s := dial(t, newFixture(t))
	a, err := s.Call(t.Context(), "big", nil)
	if err != nil || !strings.Contains(string(a.Structured), "bbbb") {
		t.Fatalf("the answer is still returned: %s %v", a.Structured, err)
	}
	if c := s.Calls[0]; !c.Over || c.Budget != 50 || c.Bytes <= 50 {
		t.Fatalf("%+v", c)
	}
}

func TestCallFullDetailUsesTheFullDefault(t *testing.T) {
	s := dial(t, newFixture(t))
	if _, err := s.Call(t.Context(), "big", map[string]any{"detail": "full"}); err != nil {
		t.Fatal(err)
	}
	if c := s.Calls[0]; c.Over || c.Budget != 65536 {
		t.Fatalf("%+v", c)
	}
}

func TestUncappedToolNeverOver(t *testing.T) {
	s := dial(t, newFixture(t))
	if _, err := s.Call(t.Context(), "write", nil); err != nil {
		t.Fatal(err)
	}
	if c := s.Calls[0]; c.Bytes < 9000 || c.Budget != 0 || c.Over || c.Unbudgeted {
		t.Fatalf("%+v", c)
	}
}

func TestReadWithoutRowIsUnbudgeted(t *testing.T) {
	s := dial(t, newFixture(t))
	if _, err := s.Call(t.Context(), "unrowed", nil); err != nil {
		t.Fatal(err)
	}
	if c := s.Calls[0]; !c.Unbudgeted || c.Budget != 0 || c.Over {
		t.Fatalf("%+v", c)
	}
}

func TestRefusalDecodedFromStructuredContent(t *testing.T) {
	s := dial(t, newFixture(t))
	a, err := s.Call(t.Context(), "refuse", nil)
	if err != nil || a.Refusal == nil || !a.IsError {
		t.Fatalf("%+v %v", a, err)
	}
	want := Refusal{Code: "OfferingNotAccepted", Subject: "invoices", Path: "dependencies[0].offering", Message: "refused",
		Closest: "postgresql", CLI: "pacto block plan offering/postgresql", MCP: "pacto_block_plan"}
	if *a.Refusal != want || !a.Refusal.HasNext() {
		t.Fatalf("%+v", *a.Refusal)
	}
	if len(s.Calls) != 1 || s.Calls[0].Bytes == 0 {
		t.Fatalf("a refusal is a call too: %+v", s.Calls)
	}
}

func TestRefusalWithoutNextIsReported(t *testing.T) {
	s := dial(t, newFixture(t))
	a, err := s.Call(t.Context(), "refuse_bare", nil)
	if err != nil || a.Refusal == nil || a.Refusal.HasNext() {
		t.Fatalf("%+v %v", a.Refusal, err)
	}
	a, err = s.Call(t.Context(), "refuse_mcp_only", nil)
	if err != nil || a.Refusal == nil || !a.Refusal.HasNext() || a.Refusal.MCP != "" {
		t.Fatalf("an empty mcp alone still has a next step: %+v %v", a.Refusal, err)
	}
}

func TestAnswerWithoutRefusal(t *testing.T) {
	s := dial(t, newFixture(t))
	a, err := s.Call(t.Context(), "small", nil)
	if err != nil || a.Refusal != nil || a.IsError || !strings.HasPrefix(a.Text, "aaa") {
		t.Fatalf("%+v %v", a, err)
	}
}

func TestPromptListsToolsInOrder(t *testing.T) {
	s := dial(t, newFixture(t))
	got, err := s.Prompt(t.Context(), "pacto_add_to_service", map[string]string{"service": "invoices", "offering": "postgresql"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"pacto_fleet_entities", "pacto_block_plan", "pacto_check", "pacto_delivery_operation_plan", "pacto_delivery_refusals",
		"pacto_impact", "pacto_delivery_operation_propose", "pacto_fleet_get"}
	if !slices.Equal(got, want) {
		t.Fatalf("got  %v\nwant %v", got, want)
	}
}

// TestRequiredStepsLeavesConditionalToolsOut: with no structured steps,
// only the tools a prompt names outside a conditional sentence, and served,
// are required.
func TestRequiredStepsLeavesConditionalToolsOut(t *testing.T) {
	s := dial(t, newFixture(t))
	steps, err := s.FlowSteps(t.Context(), "pacto_investigate", nil)
	got := steps.Required
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"pacto_fleet_attention", "pacto_fleet_explain"}; !slices.Equal(got, want) {
		t.Fatalf("got  %v\nwant %v", got, want)
	}
}

// TestRequiredStepsReadsStructuredSteps: the prompt's structured steps
// decide over its text.
func TestRequiredStepsReadsStructuredSteps(t *testing.T) {
	s := dial(t, newFixture(t))
	steps, err := s.FlowSteps(t.Context(), "pacto_promote", nil)
	got := steps.Required
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"pacto_fleet_explain", "pacto_delivery_operation_plan", "pacto_delivery_operation_propose"}; !slices.Equal(got, want) {
		t.Fatalf("got  %v\nwant %v", got, want)
	}
}

// TestFlowStepsStopAtTheStopStep: Stop holds the required steps up to and
// including the first call whose stopWhen ends the flow; a prompt with no
// such call has none.
func TestFlowStepsStopAtTheStopStep(t *testing.T) {
	s := dial(t, newFixture(t))
	got, err := s.FlowSteps(t.Context(), "pacto_promote", nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"pacto_fleet_explain", "pacto_delivery_operation_plan"}; !slices.Equal(got.Stop, want) || len(got.Required) != 3 {
		t.Fatalf("got %+v, want stop %v", got, want)
	}
	if got, err := s.FlowSteps(t.Context(), "pacto_investigate", nil); err != nil || got.Stop != nil {
		t.Fatalf("a prompt with no stop step read %+v, %v", got, err)
	}
}

func TestPromptsListsServedPrompts(t *testing.T) {
	s := dial(t, newFixture(t))
	got, err := s.Prompts(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, p := range got {
		names = append(names, p.Name)
	}
	slices.Sort(names)
	if want := []string{"pacto_add_to_service", "pacto_investigate", "pacto_promote"}; !slices.Equal(names, want) {
		t.Fatalf("got %v, want %v", names, want)
	}
}

func TestToolsListsServedTools(t *testing.T) {
	s := dial(t, newFixture(t))
	got, err := s.Tools(t.Context())
	if err != nil || !slices.Contains(got, "small") || !slices.Contains(got, "refuse") {
		t.Fatalf("%v %v", got, err)
	}
}

// notify sends one delivery-change notice per id until stop closes.
func notify(f *fixture, stop <-chan struct{}, ids ...string) {
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	for {
		for _, id := range ids {
			meta := mcpsdk.Meta{"pacto/changes": map[string]any{"topic": "delivery", "changes": []map[string]any{
				{"kind": "operation", "operation": "team-a/provision-staging-" + id, "correlationId": id}}}}
			_ = f.server.ResourceUpdated(context.Background(), &mcpsdk.ResourceUpdatedNotificationParams{URI: changesURI, Meta: meta})
		}
		select {
		case <-stop:
			return
		case <-tick.C:
		}
	}
}

func TestWaitUpdatedMatchesCorrelationID(t *testing.T) {
	f := newFixture(t)
	s := dial(t, f)
	stop := make(chan struct{})
	defer close(stop)
	go notify(f, stop, "other", "corr-1")
	raw, err := s.WaitUpdated(t.Context(), changesURI, "corr-1", 10*time.Second)
	if err != nil || !strings.Contains(string(raw), "corr-1") || strings.Contains(string(raw), "other") {
		t.Fatalf("%s %v", raw, err)
	}
	raw, err = s.WaitUpdated(t.Context(), changesURI, "team-a/provision-staging-corr-1", 10*time.Second)
	if err != nil || !json.Valid(raw) {
		t.Fatalf("an operation name matches too: %s %v", raw, err)
	}
}

// fastProbe makes waits probe their session every 20ms; call it before a
// wait starts.
func fastProbe(t *testing.T) {
	probeEvery = 20 * time.Millisecond
	t.Cleanup(func() { probeEvery = 30 * time.Second })
}

// waitOver ends the session a wait subscribed on and returns once the wait
// subscribed again on a new session.
func waitOver(t *testing.T, f *fixture) {
	t.Helper()
	until := time.Now().Add(5 * time.Second)
	for len(f.subscribers()) == 0 {
		if time.Now().After(until) {
			t.Fatal("the wait never subscribed")
		}
		time.Sleep(5 * time.Millisecond)
	}
	old := f.subscribers()[0]
	f.end(old)
	for len(f.subscribers()) < 2 {
		if time.Now().After(until) {
			t.Fatal("the wait never subscribed on a new session")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if f.subscribers()[1] == old {
		t.Fatalf("subscribed again on the ended session %s", old)
	}
}

// The server ends the session mid-wait; the update arrives on the new one.
func TestWaitUpdatedSurvivesTheEndOfItsSession(t *testing.T) {
	f := newFixture(t)
	s := dial(t, f)
	fastProbe(t)
	got := make(chan error, 1)
	go func() {
		raw, err := s.WaitUpdated(t.Context(), changesURI, "corr-1", 10*time.Second)
		if err == nil && !strings.Contains(string(raw), "corr-1") {
			err = errors.New("the update does not name corr-1: " + string(raw))
		}
		got <- err
	}()
	waitOver(t, f)
	stop := make(chan struct{})
	defer close(stop)
	go notify(f, stop, "corr-1")
	if err := <-got; err != nil {
		t.Fatal(err)
	}
}

// A change notified while no session subscribed is read back after the wait
// subscribes again.
func TestWaitUpdatedReadsWhatTheSwitchMissed(t *testing.T) {
	f := newFixture(t)
	f.logged = []map[string]any{{"kind": "operation", "operation": "team-a/other", "correlationId": "other"},
		{"kind": "operation", "operation": "team-a/provision-staging-corr-2", "correlationId": "corr-2"}}
	s := dial(t, f)
	fastProbe(t)
	got := make(chan error, 1)
	go func() {
		raw, err := s.WaitUpdated(t.Context(), changesURI, "corr-2", 10*time.Second)
		if err == nil && (!strings.Contains(string(raw), "corr-2") || strings.Contains(string(raw), "other")) {
			err = errors.New("the read back names " + string(raw))
		}
		got <- err
	}()
	waitOver(t, f)
	if err := <-got; err != nil {
		t.Fatal(err)
	}
}

func TestWaitUpdatedTimesOut(t *testing.T) {
	f := newFixture(t)
	s := dial(t, f)
	stop := make(chan struct{})
	defer close(stop)
	go notify(f, stop, "other")
	if _, err := s.WaitUpdated(t.Context(), changesURI, "corr-1", 300*time.Millisecond); err == nil {
		t.Fatal("an update with another id matched")
	}
}

func TestLoadBudgetsReadsCommittedTable(t *testing.T) {
	b, err := LoadBudgets("../../../pkg/fleet/budgets.json")
	if err != nil {
		t.Fatal(err)
	}
	if got := b.capFor("pacto_fleet_entities", false); got != 8192 {
		t.Fatalf("pacto_fleet_entities %d, #624 states 8192", got)
	}
	if got := b.capFor("pacto_fleet_entities", true); got != 65536 {
		t.Fatalf("detail full %d", got)
	}
	if got := b.capFor("pacto_delivery_operation_propose", false); got != 0 {
		t.Fatalf("a write tool is uncapped, got %d", got)
	}
}

func TestLoadBudgetsDefaultsARowWithoutBytes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "b.json")
	if err := os.WriteFile(path, []byte(fixtureBudgets), 0o600); err != nil {
		t.Fatal(err)
	}
	b, err := LoadBudgets(path)
	if err != nil || b.capFor("defaulted", false) != 8192 || b.capFor("write", false) != 0 {
		t.Fatalf("%+v %v", b, err)
	}
	if _, err := LoadBudgets(filepath.Join(t.TempDir(), "none.json")); err == nil {
		t.Fatal("a missing table loaded")
	}
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadBudgets(path); err == nil {
		t.Fatal("a broken table loaded")
	}
}

// memServer is a server with instructions and one described tool, reached
// over in-memory transports through Connect; it records the client name.
func memServer(t *testing.T) (*Session, *string) {
	t.Helper()
	client := new(string)
	s := mcpsdk.NewServer(&mcpsdk.Implementation{Name: "mem", Version: "1"}, &mcpsdk.ServerOptions{Instructions: "use the fleet tools"})
	schema := map[string]any{"type": "object", "properties": map[string]any{"q": map[string]any{"type": "string"}}}
	s.AddTool(&mcpsdk.Tool{Name: "search", Description: "find entities", InputSchema: schema},
		func(_ context.Context, req *mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
			*client = req.Session.InitializeParams().ClientInfo.Name
			return &mcpsdk.CallToolResult{IsError: true, Content: []mcpsdk.Content{&mcpsdk.TextContent{Text: "refused"}},
				StructuredContent: map[string]any{"refusal": map[string]any{"code": "X"}}}, nil
		})
	ct, st := mcpsdk.NewInMemoryTransports()
	if _, err := s.Connect(t.Context(), st, nil); err != nil {
		t.Fatal(err)
	}
	sess, err := Connect(t.Context(), ct, "mem-client", Budgets{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sess.Close() })
	return sess, client
}

func TestConnectOverInMemoryTransport(t *testing.T) {
	s, client := memServer(t)
	names, err := s.Tools(t.Context())
	if err != nil || !slices.Equal(names, []string{"search"}) {
		t.Fatalf("%v %v", names, err)
	}
	if _, err := s.Call(t.Context(), "search", nil); err != nil {
		t.Fatal(err)
	}
	if *client != "mem-client" {
		t.Fatalf("client name %q", *client)
	}
}

func TestToolDefsCarryDescriptionAndSchema(t *testing.T) {
	s, _ := memServer(t)
	defs, err := s.ToolDefs(t.Context())
	if err != nil || len(defs) != 1 {
		t.Fatalf("%v %v", defs, err)
	}
	raw, _ := json.Marshal(defs[0].InputSchema)
	if defs[0].Description != "find entities" || !strings.Contains(string(raw), `"q"`) {
		t.Fatalf("%+v %s", defs[0], raw)
	}
}

func TestInstructionsFromInitialize(t *testing.T) {
	s, _ := memServer(t)
	if got := s.Instructions(); got != "use the fleet tools" {
		t.Fatalf("%q", got)
	}
}

func TestCallRawKeepsTextStructuredAndIsError(t *testing.T) {
	s, _ := memServer(t)
	res, err := s.CallRaw(t.Context(), "search", map[string]any{"q": "x"})
	if err != nil {
		t.Fatal(err)
	}
	sc, _ := json.Marshal(res.StructuredContent)
	if !res.IsError || len(res.Content) != 1 || res.Content[0].(*mcpsdk.TextContent).Text != "refused" || !strings.Contains(string(sc), `"X"`) {
		t.Fatalf("%+v %s", res, sc)
	}
	if len(s.Calls) != 1 || s.Calls[0].Tool != "search" || s.Calls[0].Bytes == 0 || s.Calls[0].Budget != 0 {
		t.Fatalf("%+v", s.Calls)
	}
}
