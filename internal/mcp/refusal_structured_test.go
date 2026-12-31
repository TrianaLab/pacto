package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/auth"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// errDown is what every backend of the failing world answers.
var errDown = errors.New("backend down")

// failingWorld is every Pacto tool on a server whose backends all fail, so
// a call that passes a tool's schema still meets a check that refuses it.
func failingWorld(t *testing.T) map[string]*mcpsdk.Server {
	t.Helper()
	down := func(context.Context) (*fleet.Query, error) { return nil, errDown }
	cat, _ := platformCatalog(t)
	publishDown := func(context.Context, PublishArgs, bool) (*publish.Result, error) { return nil, errDown }
	return map[string]*mcpsdk.Server{
		"authoring": mustNew("test", Authoring{}, Modes{
			Bundle: &BundleMode{Bundle: shadowBundle(), Opts: CapabilityOptions{BaseURL: "http://x"}, Stderr: io.Discard}}),
		"remote": mustNew("test", Authoring{Remote: true}, Modes{}),
		"fleet": mustNew("test", Authoring{}, Modes{Fleet: &FleetMode{Src: down, Opts: FleetOptions{Impact: stubImpact(nil, errDown, nil),
			Stats: func(context.Context, *auth.TokenInfo, *fleet.Query, *fleet.Query, StatsRequest) (*StatsAnswer, error) {
				return nil, errDown
			},
			Clusters: func(context.Context) (delivery.ClusterJoinList, error) { return delivery.ClusterJoinList{}, errDown }}}}),
		"delivery": mustNew("test", Authoring{}, Modes{Delivery: &DeliveryMode{API: &stubDelivery{err: errDown}, Writes: true,
			Reads: (&stubReads{err: errDown}).reads}}),
		"publish": NewPublishServer("test", publishDown, Authoring{}),
		"catalog": NewCatalogServer("test", cat),
	}
}

// semanticArgs are the arguments that pass a tool's schema and still meet
// one of its checks; a tool not listed gets its required arguments filled.
var semanticArgs = map[string]map[string]any{
	"pacto_check":                    {"path": "/nonexistent"},
	"pacto_edit":                     {"add_interfaces": "not-json"},
	"pacto_bundle_notes":             {"name": "missing.md"},
	"pacto_delivery_operation_types": {"type": "nope"},
	"pacto_delivery_record_get":      {"namespace": "", "stage": "", "record": ""},
	"pacto_catalog_revision":         {"name": "x", "scheme": "oci", "digest": "latest"},
}

// noSemanticCheck are the Pacto tools no well-typed call refuses; their
// argument check is TestSchemaInvalidArgumentsAreArgumentInvalid's.
var noSemanticCheck = map[string]string{
	"pacto_schema":       "answers the schema whatever it is asked",
	"pacto_capabilities": "reads only what the server was started with",
}

// fillRequired is args, or a value of the declared type for every required
// argument of a tool's input schema.
func fillRequired(tl *mcpsdk.Tool) map[string]any {
	if a, ok := semanticArgs[tl.Name]; ok {
		return a
	}
	s, _ := json.Marshal(tl.InputSchema)
	var schema struct {
		Required   []string                  `json:"required"`
		Properties map[string]map[string]any `json:"properties"`
	}
	_ = json.Unmarshal(s, &schema)
	args := map[string]any{}
	for _, name := range schema.Required {
		switch schema.Properties[name]["type"] {
		case "boolean":
			args[name] = false
		case "integer", "number":
			args[name] = 1
		case "array":
			args[name] = []string{}
		default:
			args[name] = "x"
		}
	}
	return args
}

// structuredRefusal is the refusal a result carries in structured content.
func structuredRefusal(t *testing.T, res *mcpsdk.CallToolResult) *refusal.Refusal {
	t.Helper()
	b, _ := json.Marshal(res.StructuredContent)
	var sc struct {
		Refusal *refusal.Refusal `json:"refusal"`
	}
	_ = json.Unmarshal(b, &sc)
	return sc.Refusal
}

// TestEveryToolRefusalIsStructured: every Pacto tool answers a refusal with
// isError, a catalog code, the input it is about and the next steps.
func TestEveryToolRefusalIsStructured(t *testing.T) {
	called := map[string]bool{}
	for world, server := range failingWorld(t) {
		for name, tl := range listTools(t, server) {
			if !strings.HasPrefix(name, "pacto_") || noSemanticCheck[name] != "" || called[name] {
				continue
			}
			called[name] = true
			res := callToolOn(t, server, name, fillRequired(tl))
			r := structuredRefusal(t, res)
			if !res.IsError || r == nil {
				t.Errorf("%s/%s: no structured refusal: %s", world, name, resultText(t, res))
				continue
			}
			if miss := checkNextSteps(r); miss != "" {
				t.Errorf("%s/%s: %s: %+v", world, name, miss, r)
			}
			if resultText(t, res) != r.MCPText() {
				t.Errorf("%s/%s: first text block is not the refusal's text", world, name)
			}
		}
	}
	if len(called) < 40 {
		t.Fatalf("only %d tools called: %v", len(called), called)
	}
}

// TestSchemaInvalidArgumentsAreArgumentInvalid: an argument the SDK refuses
// before the handler runs answers ArgumentInvalid, over stdio and /mcp
// (TestDashboardMCPServesCatalogSchemas covers the HTTP server).
func TestSchemaInvalidArgumentsAreArgumentInvalid(t *testing.T) {
	cases := map[string]struct {
		server *mcpsdk.Server
		tool   string
		args   map[string]any
	}{
		"authoring": {mustNew("test", Authoring{}, Modes{}), "pacto_check", map[string]any{"path": 1}},
		"fleet":     {mustNew("test", Authoring{}, Modes{Fleet: &FleetMode{Src: staticFleet(buildFleetQuery(t))}}), "pacto_fleet_map", map[string]any{"traverse": true, "max_depth": "3"}},
		"delivery":  {mustNew("test", Authoring{}, Modes{Delivery: &DeliveryMode{API: &stubDelivery{}}}), "pacto_delivery_get", map[string]any{"namespace": 1}},
		"schema":    {mustNew("test", Authoring{}, Modes{}), "pacto_schema", map[string]any{"x": 1}},
	}
	for name, c := range cases {
		res := callToolOn(t, c.server, c.tool, c.args)
		r := structuredRefusal(t, res)
		if !res.IsError || r == nil || r.Code != refusal.ArgumentInvalid || r.Path != c.tool || !strings.HasPrefix(r.Closest, "the arguments "+c.tool+" accepts: ") {
			t.Errorf("%s: %+v %s", name, r, resultText(t, res))
		}
	}
	// The closest names every argument the tool accepts.
	r := structuredRefusal(t, callToolOn(t, cases["fleet"].server, "pacto_fleet_get", map[string]any{"name": "x"}))
	for _, arg := range []string{"service", "target", "offering", "installation"} {
		if !strings.Contains(r.Closest, arg) {
			t.Errorf("fleet_get's accepted arguments lack %s: %q", arg, r.Closest)
		}
	}
	// A list that does not name the tool, or a tool that declares no
	// properties, says no closest.
	none := func(context.Context, string, mcpsdk.Request) (mcpsdk.Result, error) {
		return &mcpsdk.ListToolsResult{Tools: []*mcpsdk.Tool{{Name: "pacto_x", InputSchema: map[string]any{"type": "object"}}}}, nil
	}
	for _, name := range []string{"pacto_x", "pacto_y"} {
		if got := acceptedArguments(context.Background(), none, &mcpsdk.CallToolRequest{Params: &mcpsdk.CallToolParamsRaw{Name: name}}); got != "" {
			t.Errorf("%s: %q", name, got)
		}
	}
	failing := func(context.Context, string, mcpsdk.Request) (mcpsdk.Result, error) {
		return nil, errors.New("no list")
	}
	if got := acceptedArguments(context.Background(), failing, &mcpsdk.CallToolRequest{Params: &mcpsdk.CallToolParamsRaw{Name: "pacto_x"}}); got != "" {
		t.Errorf("an unread list: %q", got)
	}
}

// TestFleetSearchFirstGuessShowsARightCall: fleet_search's first guess,
// {query}, is still refused, with the accepted arguments and one right call
// (agents tried it first in five run-9 sessions).
func TestFleetSearchFirstGuessShowsARightCall(t *testing.T) {
	server := mustNew("test", Authoring{}, Modes{Fleet: &FleetMode{Src: staticFleet(buildFleetQuery(t))}})
	res := callToolOn(t, server, "pacto_fleet_search", map[string]any{"query": "agent"})
	if r := structuredRefusal(t, res); r == nil || r.Code != refusal.ArgumentInvalid || !strings.Contains(r.Closest, "text, workload") ||
		!strings.HasSuffix(r.Closest, `; for example pacto_fleet_search {"text": "payments"}`) || !strings.Contains(resultText(t, res), `{"text": "payments"}`) {
		t.Errorf("fleet_search {query}: %+v", r)
	}
}

// TestGeneratedToolKeepsUpstreamError: a generated service tool answers the
// service's own error, with no refusal and no injected output schema.
func TestGeneratedToolKeepsUpstreamError(t *testing.T) {
	server := mustNew("test", Authoring{}, Modes{Bundle: &BundleMode{Bundle: shadowBundle(), Opts: CapabilityOptions{BaseURL: "http://127.0.0.1:1"}, Stderr: io.Discard}})
	tools := listTools(t, server)
	if tools["lookup"] == nil || tools["lookup"].OutputSchema != nil {
		t.Fatalf("lookup: %+v", tools["lookup"])
	}
	res := callToolOn(t, server, "lookup", fillRequired(tools["lookup"]))
	if !res.IsError || res.StructuredContent != nil || strings.HasPrefix(resultText(t, res), "refused") {
		t.Fatalf("%+v %s", res.StructuredContent, resultText(t, res))
	}
	// A schema-invalid call keeps the SDK's own answer too.
	if res := callToolOn(t, server, "lookup", map[string]any{"id": map[string]any{}}); res.IsError && res.StructuredContent != nil {
		t.Fatalf("%+v", res.StructuredContent)
	}
}

// TestUnavailableOperationIsInterfaceUnavailable: an operation Pacto could
// not expose answers InterfaceUnavailable at its own name.
func TestUnavailableOperationIsInterfaceUnavailable(t *testing.T) {
	server := newBareServer("test", mcpsdk.ServerOptions{})
	registerUnavailable(server, &mcpsdk.Tool{Name: "broken", Description: "d"}, errDown)
	res := callToolOn(t, server, "broken", nil)
	if r := structuredRefusal(t, res); !res.IsError || r == nil || r.Code != refusal.InterfaceUnavailable || r.Path != "broken" {
		t.Fatalf("%+v", r)
	}
	if tl := listTools(t, server)["broken"]; tl.OutputSchema != nil {
		t.Fatalf("%+v", tl.OutputSchema)
	}
}

// TestEveryToolOutputSchemaHasCatalog: every Pacto tool's output schema
// names the catalog on refusal.code, which pacto://refusals serves once
// (cold test r18 R18-8); generated tools carry none.
func TestEveryToolOutputSchemaHasCatalog(t *testing.T) {
	for world, server := range failingWorld(t) {
		for name, tl := range listTools(t, server) {
			if !strings.HasPrefix(name, "pacto_") {
				if tl.OutputSchema != nil {
					t.Errorf("%s/%s: a generated tool has an output schema", world, name)
				}
				continue
			}
			if got := codeDescription(t, tl); !strings.Contains(got, refusal.CatalogVersion) || !strings.Contains(got, "pacto://refusals") {
				t.Errorf("%s/%s: %q", world, name, got)
			}
		}
	}
}

// codeEnum is refusal.properties.code.enum of tl's output schema.
func codeDescription(t *testing.T, tl *mcpsdk.Tool) string {
	t.Helper()
	b, _ := json.Marshal(tl.OutputSchema)
	var s struct {
		Properties struct {
			Refusal struct {
				Properties struct {
					Code struct {
						Description string `json:"description"`
					} `json:"code"`
				} `json:"properties"`
			} `json:"refusal"`
		} `json:"properties"`
	}
	_ = json.Unmarshal(b, &s)
	return s.Properties.Refusal.Properties.Code.Description
}

// toolsListCeiling is the most tools/list may weigh on the largest server:
// the size before refusal schemas (about 125 KB; about 300 KB with them) plus 300 KB. 510-S10
// tightens it for its token budgets; the wave-8 merge of 511-S9 (pacto_export,
// the installation's own kinds, day-2 parameters) raised it by 10 KB; the
// merge of 515-S15 raised it by 15 KB: pacto_fleet_affected (about 8 KB) and
// four refusal codes in the refusal schema every tool repeats (about 100 bytes
// on each of 55 tools). The error budget gate raised it by 5 KB: its two
// refusal codes on every tool and its note on the plan tool. The merge of
// release C security raised it by 5 KB: its refusal codes (post-quantum
// among them) in the refusal schema every tool repeats.
// ConnectionContainerAmbiguous and ConnectionContainersUnread raised it by
// 5 KB, the same refusal schema repeated on every tool.
// Canonical interfaces (CI1) raised it by 5 KB: six
// refusal codes the refusal schema of every tool repeats. The conformance
// kit (CI2) raised it by 5 KB: five more. Adapter bindings (CI3) raised it
// by 2 KB: two more. The interface taxonomy (CI7a) raised it by 2 KB: one
// more. The canonical fleet reads (CI10) raised it by 2.5 KB: the category
// and family filters of pacto_fleet_entities and the offering argument of
// pacto_fleet_get. BindingNeedsPerson (CI8) joined the code enums. The
// brownfield live leg (CI9) raised it by 3 KB: LiveTestNeedsLocalCredentials
// in the code enum every tool repeats and the live, binding, values and
// namespace arguments of pacto_block_test. Merging them with the wave-8
// follow-ups' codes added 2 KB. The release-C security round merged
// DeclarationReplayed and the other refusals both its branches added, 1.5 KB;
// HandoffRepositoryNotAllowed added 1.4 KB. A gate verdict's cause, the
// failed call kept apart from its message (sec-c p12 fixI), added 1.3 KB.
// Merging main's ForeignWriter into the code enum every tool repeats added
// 0.6 KB. The #600 integration raised it by 10 KB: the pacto_block detail
// consumers and history (wave 8) and the refusal codes the fix lines added,
// repeated on each tool, and joining it with the interfaces line 5 KB more;
// joining it with the release-C security round, 4 KB more; merging #647 (the
// revision edit and its dotted lifecycle paths named apart) 3 KB more.
// Merging release C's backlog (ReplicasNeedPersistence, WrittenOutsideBlock,
// ToolNotGranted and the Stage block codes in the code enum every tool
// repeats) over that adds about 3 KB.
// Merging the canvas backend (#668: its gateway, network and preview codes,
// the ordered publish arguments and inline interfaces) measures 519.8 KB.
// Moldable attachments (AttachmentNotAccepted in the code enum every tool
// repeats and pacto_block_plan's edit.attach) measure 521.3 KB. A
// configuration's env (ConnectionEnvInvalid in the code enum every tool
// repeats and env on add_configuration_refs) measures 522.8 KB. Back up now
// and a data box's backups (the backup type on pacto_delivery_operation_plan
// and backups on pacto_fleet_get) measure 523.2 KB. Extending a preview
// (extend_preview and extend_minutes on pacto_block_publish) measures
// 523.8 KB. The help a cold agent test found missing (the backup and shared
// gateway examples on pacto_block_plan and pacto_edit, what name and
// registry take, acceptCommand and the three kinds of temporary environment
// on pacto_block_publish, and writes apart from caller.proposesDelivery on
// pacto_capabilities) measures 526.2 KB. Cold test round 2 (the shared
// rules on impact, previews, on_behalf_of, backups, attachments and the
// gateway, the several-offerings example, the registry pacto_capabilities
// reports and pacto_block_get by kind/name) brings it to 531.4 KB. The
// installation's storage locations (StorageLocationNotAllowed in the code
// enum every tool repeats and storage-locations on allowedList) bring it to
// 532.9 KB. Cold test round 3 (the consumable argument, the two-person,
// delivery and preview rules, writesSummary and restartAs, and a backup's own
// refusal, BackupNotAllowed, in the code enum every tool repeats) brings it to
// 534.8 KB. Cold test round 5 (one preview section with the person's three
// acts and what a preview provisions, one certificate rule per route
// visibility, the example's tiers, the kinds and paging a listing takes)
// brings it to 536.2 KB. Cold test round 9 (pacto_edit's set_publish, which
// sets the publish.deploy pacto init --delivery needs) brings it to 536.9
// KB. The gate-removed reason's refusal code (GateRemoved, in the code enum
// every tool repeats) brings it to 537.7 KB. The starter-catalog end-to-end
// codes (DataKept and the delete-data arguments) add about 0.5 KB. Cold
// test round 12 (IndexMissing and PlannedOnCheckout in the code enum every
// tool repeats) brings it to 539.4 KB. Cold test round 13's
// pacto_delivery_logs (one more tool, with the refusal schema every tool
// repeats) and GoldenPathRefNotPinned (in the code enum every tool repeats)
// bring it to 548.8 KB. Cold test round 14 (GatewayUnknown in the code
// enum every tool repeats, and the shared-gateway exception in the attach
// rule) brings it to 549.9 KB. The composable blocks' codes (UseNotAllowed,
// OfferingClaimsDirectly, HostsDisagree), the needs and serves
// pacto_block_get answers and the consumers of pacto_fleet_get add about
// 3.6 KB, to 553.5 KB. Cold test round 17 (NothingToChange in the code enum
// every tool repeats) brings it to 554.5 KB; the ceiling keeps about 0.5 KB
// of headroom.
const toolsListCeiling = 555_000

func TestToolsListSizeBudget(t *testing.T) {
	m := composedModes(t, true)
	server := mustNew("test", Authoring{}, m)
	res, err := catalogSession(t, server).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(res)
	if len(b) > toolsListCeiling {
		t.Fatalf("tools/list is %d bytes, over %d", len(b), toolsListCeiling)
	}
}

// toolChoiceCeiling is the most the descriptions and input schemas of the
// largest server's tools, what an agent reads to choose a tool, may weigh
// together: about 153 KB when the agent eval measured them, plus room for
// the tools still to come. The cold agent test's missing help (see
// toolsListCeiling) brought them to 165.8 KB, so the ceiling moves 1 KB;
// cold test round 2 brought them to 171.0 KB, round 3 to 171.8 KB and
// round 5 to 173.1 KB and round 9 (set_publish) to 173.8 KB. Round 11's
// agent help and main's delete-data arguments bring them to 174.7 KB, and
// round 13's pacto_delivery_logs to 176.0 KB, and unified audit round 10's
// field-owner rule on pacto_block_plan (R9-26) to 176.8 KB, and the
// facts lane's pacto_fleet_facts (the dashboard's figures, RC12) to 178.1 KB,
// and pacto_fleet_get's prerequisites (the served prerequisite rule,
// R15-fields: the MCP twin of GET /api/fleet/prerequisites) to 178.35 KB.
const toolChoiceCeiling = 178_350

// TestToolDescriptionsWithinBudget: on the largest server every tool's
// description fits one answer's budget, so a client that shows one tool at a
// time shows it whole, and the descriptions with the input schemas stay
// under toolChoiceCeiling. Nothing is cut to fit: a description over its
// budget fails here.
func TestToolDescriptionsWithinBudget(t *testing.T) {
	res, err := catalogSession(t, mustNew("test", Authoring{}, composedModes(t, true))).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, tool := range res.Tools {
		in, _ := json.Marshal(tool.InputSchema)
		total += len(tool.Description) + len(in)
		if len(tool.Description) > fleet.Budgets().Defaults.AnswerBytes {
			t.Errorf("%s's description is %d bytes, over %d", tool.Name, len(tool.Description), fleet.Budgets().Defaults.AnswerBytes)
		}
	}
	if total > toolChoiceCeiling {
		t.Errorf("the descriptions and input schemas weigh %d bytes, over %d", total, toolChoiceCeiling)
	}
}

// TestRefusalsResourceServesMeanings: pacto://refusals lists every code with
// its meaning and next step.
func TestRefusalsResourceServesMeanings(t *testing.T) {
	s := catalogSession(t, mustNew("test", Authoring{}, Modes{}))
	res, err := s.ReadResource(context.Background(), &mcpsdk.ReadResourceParams{URI: refusalsURI})
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		ID    string `json:"$id"`
		Codes []struct {
			Code, Meaning, Next string
		} `json:"codes"`
	}
	if err := json.Unmarshal([]byte(res.Contents[0].Text), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.ID != refusal.CatalogVersion || len(doc.Codes) != len(refusal.Catalog()) {
		t.Fatalf("%s %d", doc.ID, len(doc.Codes))
	}
	for i, e := range refusal.Catalog() {
		if c := doc.Codes[i]; c.Code != string(e.Code) || c.Meaning != e.Meaning || c.Next != e.Next {
			t.Errorf("%+v", c)
		}
	}
}

// TestAuditedCodesPlainErrors: a handler's plain error answers CallFailed
// with the error's words; a refusal it returns answers as itself.
func TestAuditedCodesPlainErrors(t *testing.T) {
	tool := &mcpsdk.Tool{Name: "pacto_fleet_get", Annotations: readOnly(false),
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{"service": map[string]any{"type": "string"}}}}
	res, _, err := audited(tool, func(context.Context, *mcpsdk.CallToolRequest, map[string]any) (*mcpsdk.CallToolResult, any, error) {
		return nil, nil, errDown
	})(context.Background(), rawReq(`{}`), nil)
	if r := structuredRefusal(t, res); err != nil || r.Code != refusal.CallFailed || r.Message != "backend down" || r.Path != "pacto_fleet_get" {
		t.Fatalf("%+v %v", r, err)
	}
	given := refusal.New(refusal.ArgumentInvalid, "service", "m")
	res, _, _ = audited(tool, func(context.Context, *mcpsdk.CallToolRequest, map[string]any) (*mcpsdk.CallToolResult, any, error) {
		return nil, nil, given
	})(context.Background(), rawReq(`{}`), nil)
	// It is this call with the argument it left out at its placeholder,
	// where the catalog says "the same tool with a valid argument" and the
	// call holds no argument to drop: never prose after the call (unified
	// audit R16-13).
	if r := structuredRefusal(t, res); r.MCP != `pacto_fleet_get {"service":"`+refusal.AskPerson+`"}` || r.Code != given.Code || r.Path != given.Path ||
		given.MCP != "the same tool with a valid argument" {
		t.Fatalf("%+v", r)
	}
	// An error result with no refusal is CallFailed with its text.
	res, _, _ = audited(tool, func(context.Context, *mcpsdk.CallToolRequest, map[string]any) (*mcpsdk.CallToolResult, any, error) {
		r := textResult("odd")
		r.IsError = true
		return r, nil, nil
	})(context.Background(), rawReq(`{}`), nil)
	if r := structuredRefusal(t, res); r.Code != refusal.CallFailed || r.Message != "odd" {
		t.Fatalf("%+v", r)
	}
}

// TestAuditedCodesWordedAndMissing: a "Code: why" error keeps its code, and
// an object the cluster does not hold is NotFound.
func TestAuditedCodesWordedAndMissing(t *testing.T) {
	tool := &mcpsdk.Tool{Name: "pacto_fleet_get", Annotations: readOnly(false)}
	// A "Code: why" error from a layer that words its refusals so keeps its code.
	res, _, _ := audited(tool, func(context.Context, *mcpsdk.CallToolRequest, map[string]any) (*mcpsdk.CallToolResult, any, error) {
		return nil, nil, errors.New("PlanStale: moved")
	})(context.Background(), rawReq(`{}`), nil)
	if r := structuredRefusal(t, res); r.Code != refusal.PlanStale || r.Message != "moved" {
		t.Fatalf("%+v", r)
	}
	// An object the cluster does not hold is NotFound, with the next step
	// that lists the Stages.
	gone := apierrors.NewNotFound(schema.GroupResource{Group: "delivery.pacto.trianalab.io", Resource: "stages"}, "invoices-production")
	res, _, _ = audited(tool, func(context.Context, *mcpsdk.CallToolRequest, map[string]any) (*mcpsdk.CallToolResult, any, error) {
		return nil, nil, fmt.Errorf("reading Stage team-a/invoices-production: %w", gone)
	})(context.Background(), rawReq(`{}`), nil)
	if r := structuredRefusal(t, res); r.Code != refusal.NotFound || r.MCP != "pacto_delivery_status" ||
		!strings.Contains(r.Message, "invoices-production") || r.Path != "pacto_fleet_get" {
		t.Fatalf("%+v", r)
	}
}

// TestFleetQueryErrorsAreCoded: a value the fleet query refuses is
// ArgumentInvalid at its argument, a name it does not hold is NotFound.
func TestFleetQueryErrorsAreCoded(t *testing.T) {
	for err, want := range map[error]refusal.Refusal{
		&fleet.InvalidQueryError{Field: "kind", Value: "x", Reason: "r"}: {Code: refusal.ArgumentInvalid, Path: "kind"},
		&fleet.NotFoundError{Kind: "service", ID: "x"}:                   {Code: refusal.NotFound, Path: "service", CLI: "pacto fleet search", MCP: "pacto_fleet_search"},
		&fleet.AmbiguousError{Kind: "service", ID: "x"}:                  {Code: refusal.ArgumentInvalid, Path: "service"},
		&fleet.TargetKeyAmbiguousError{Key: "a/b/c"}:                     {Code: refusal.ArgumentInvalid, Path: "target"},
	} {
		r, ok := asRefusal(err)
		if !ok || r.Code != want.Code || r.Path != want.Path || want.CLI != "" && (r.CLI != want.CLI || r.MCP != want.MCP) {
			t.Errorf("%T: %+v", err, r)
		}
	}
	if _, ok := asRefusal(errDown); ok {
		t.Error("a plain error is no refusal")
	}
	if r := argumentInvalid("p", refusal.New(refusal.ArgumentInvalid, "until", "m")); r.Path != "until" {
		t.Errorf("%+v", r)
	}
}

// TestCallFailedSaysWhatFailed: CallFailed names the failure and says
// whether the call wrote anything is unknown.
func TestCallFailedSaysWhatFailed(t *testing.T) {
	r := failed("pacto_fleet_get", "backend down")
	e, _ := refusal.Lookup(refusal.CallFailed)
	if r.Code != refusal.CallFailed || !strings.Contains(r.Text(), "backend down") || !strings.Contains(e.Meaning, "unknown") {
		t.Fatalf("%+v %s", r, e.Meaning)
	}
	// A read wrote nothing: its next step is the read itself, never a plan.
	if r.MCP != "pacto_fleet_get" || strings.Contains(e.MCP, "pacto_block_plan") {
		t.Fatalf("a read's next step: %q, catalog %q", r.MCP, e.MCP)
	}
}

// TestCallFailedReadsAKnownCodePrefix: a failure worded "Code: why" with a
// code of the catalog is that refusal, not CallFailed.
func TestCallFailedReadsAKnownCodePrefix(t *testing.T) {
	if r := failed("pacto_fleet_get", "PlanStale: the plan moved"); r.Code != refusal.PlanStale || r.Message != "the plan moved" {
		t.Fatalf("%+v", r)
	}
}

// TestCallFailedOnWriteToolNamesReadBack: a write tool that failed midway
// names the call to read back with; every tool that changes something has
// one.
func TestCallFailedOnWriteToolNamesReadBack(t *testing.T) {
	for name, back := range writeTools {
		if r := failed(name, "x"); r.MCP != back || back == "" {
			t.Errorf("%s: %s", name, r.MCP)
		}
	}
	for world, server := range failingWorld(t) {
		for name, tl := range listTools(t, server) {
			if strings.HasPrefix(name, "pacto_") && !tl.Annotations.ReadOnlyHint && writeTools[name] == "" {
				t.Errorf("%s/%s changes something and names no read-back", world, name)
			}
		}
	}
}

// TestNoToolUsesCallFailedForKnownRefusal: only audited builds CallFailed.
func TestNoToolUsesCallFailedForKnownRefusal(t *testing.T) {
	entries, _ := os.ReadDir(".")
	n := 0
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		b, _ := os.ReadFile(e.Name())
		c := strings.Count(string(b), "refusal.New(refusal.CallFailed")
		if c > 0 && e.Name() != "tool.go" {
			t.Errorf("%s builds CallFailed", e.Name())
		}
		n += c
	}
	if n != 1 {
		t.Fatalf("CallFailed is built %d times", n)
	}
}

// TestPersonCodesNeverNameAWriteTool: a code only a person clears never
// routes an agent to a tool that changes something.
func TestPersonCodesNeverNameAWriteTool(t *testing.T) {
	for _, e := range refusal.Catalog() {
		if !e.Person {
			continue
		}
		for name := range writeTools {
			// the one exception: the agent's publish keeps the plan as a
			// draft the person accepts (refusal.PersonHandoffMCP, R6-17)
			if strings.Contains(e.MCP, name) && e.MCP != refusal.PersonHandoffMCP {
				t.Errorf("%s: %s names %s", e.Code, e.MCP, name)
			}
		}
	}
}

// TestPlanStaleNextIsAPlan: a plan-binding code points at a plan or a dry
// run, never at a write carrying a digest.
func TestPlanStaleNextIsAPlan(t *testing.T) {
	for _, c := range []refusal.Code{refusal.PlanStale, refusal.IntentRequired} {
		e, _ := refusal.Lookup(c)
		if !strings.Contains(e.MCP, "plan") && !strings.Contains(e.MCP, `"dry_run":true`) || strings.Contains(e.MCP, "sha256") ||
			strings.Contains(e.MCP, "intent_digest") {
			t.Errorf("%s: %s", c, e.MCP)
		}
	}
}

// TestStructuredContentMatchesOutputSchema: a success and a refusal of each
// Pacto tool validate against its output schema.
func TestStructuredContentMatchesOutputSchema(t *testing.T) {
	check := func(world, name string, tl *mcpsdk.Tool, res *mcpsdk.CallToolResult) {
		t.Helper()
		if res.StructuredContent == nil {
			t.Errorf("%s/%s: no structured content", world, name)
			return
		}
		b, _ := json.Marshal(tl.OutputSchema)
		var s jsonschema.Schema
		if err := json.Unmarshal(b, &s); err != nil {
			t.Fatal(err)
		}
		rs, err := s.Resolve(nil)
		if err != nil {
			t.Fatal(err)
		}
		v, _ := json.Marshal(res.StructuredContent)
		var inst any
		_ = json.Unmarshal(v, &inst)
		if err := rs.Validate(inst); err != nil {
			t.Errorf("%s/%s: %v", world, name, err)
		}
	}
	for world, server := range failingWorld(t) {
		for name, tl := range listTools(t, server) {
			if strings.HasPrefix(name, "pacto_") {
				check(world, name, tl, callToolOn(t, server, name, fillRequired(tl)))
			}
		}
	}
	// Successes: the golden tools.
	good := mustNew("test", Authoring{}, Modes{Fleet: &FleetMode{Src: staticFleet(buildFleetQuery(t))},
		Delivery: &DeliveryMode{API: &stubDelivery{}, Reads: (&stubReads{}).reads}})
	tools := listTools(t, good)
	for name, args := range map[string]map[string]any{
		"pacto_schema": {}, "pacto_fleet_search": {}, "pacto_fleet_entities": {},
		"pacto_delivery_get":    {"namespace": "prod", "name": "op-1"},
		"pacto_delivery_inbox":  {},
		"pacto_delivery_caller": {},
	} {
		res := callToolOn(t, good, name, args)
		if res.IsError {
			t.Fatalf("%s: %s", name, resultText(t, res))
		}
		check("good", name, tools[name], res)
	}
	// Every other success, whatever arguments its schema requires.
	for name, tl := range tools {
		if !strings.HasPrefix(name, "pacto_") {
			continue
		}
		if res := callToolOn(t, good, name, fillRequired(tl)); !res.IsError {
			check("good", name, tl, res)
		}
	}
}

// TestTextSuccessHasStructuredContent: a success a handler answers as text
// only (a named skill's markdown, a delivery read's JSON) still carries the
// structured content its output schema promises.
func TestTextSuccessHasStructuredContent(t *testing.T) {
	if got := structuredOf("# Refund flow"); !reflect.DeepEqual(got, map[string]any{"content": "# Refund flow"}) {
		t.Errorf("markdown: %#v", got)
	}
	if got, ok := structuredOf(`{"a":1}`).(json.RawMessage); !ok || string(got) != `{"a":1}` {
		t.Errorf("object: %#v", got)
	}
	if got, ok := structuredOf(`[1]`).(map[string]any); !ok || string(got["result"].(json.RawMessage)) != `[1]` {
		t.Errorf("list: %#v", got)
	}
}

// TestJSONResultWrapsNonObjects: a list or a scalar is structured content
// under result.
func TestJSONResultWrapsNonObjects(t *testing.T) {
	r, _ := jsonResult([]string{"a"})
	if m, ok := r.StructuredContent.(map[string]any); !ok || string(m["result"].(json.RawMessage)) != `["a"]` {
		t.Fatalf("%#v", r.StructuredContent)
	}
}

// TestRefusedWithMarshalError: a value that does not marshal is the tool's
// Go error, as jsonResult answers.
func TestRefusedWithMarshalError(t *testing.T) {
	if _, _, err := refusedWith(failed("pacto_publish", "x"), "result", nil, make(chan int)); err == nil {
		t.Fatal("a channel marshalled")
	}
}

// TestUncataloguedRefusalStaysInSchema: a refusal kept with a code a newer
// writer recorded reaches an agent as CallFailed with that code in its
// message, never outside the output schema's enum.
func TestUncataloguedRefusalStaysInSchema(t *testing.T) {
	r := refusal.Uncatalogued("FutureCode", refusal.FamilyCall, "p", "m")
	res, _, _ := audited(&mcpsdk.Tool{Name: "pacto_fleet_search", Annotations: readOnly(true)}, func(context.Context, *mcpsdk.CallToolRequest, any) (*mcpsdk.CallToolResult, any, error) {
		return nil, nil, r
	})(context.Background(), &mcpsdk.CallToolRequest{Params: &mcpsdk.CallToolParamsRaw{}}, nil)
	got := res.StructuredContent.(map[string]any)["refusal"].(*refusal.Refusal)
	if got.Code != refusal.CallFailed || !strings.HasPrefix(got.Message, "FutureCode: m") {
		t.Fatalf("%+v", got)
	}
}

// TestCallFailedKeepsAKnownCode: a failure worded "Code: why" with a code
// from the catalog keeps that code; CallFailed in the prefix stays CallFailed.
func TestCallFailedKeepsAKnownCode(t *testing.T) {
	if r := failed("pacto_block_publish", string(refusal.SecretInBlock)+": values.yaml line 3"); r.Code != refusal.SecretInBlock || r.Path != "pacto_block_publish" {
		t.Fatalf("%+v", r)
	}
	if r := failed("pacto_fleet_get", string(refusal.CallFailed)+": down"); r.Code != refusal.CallFailed {
		t.Fatalf("%+v", r)
	}
	if r := failed("pacto_fleet_get", "NotACode: down"); r.Code != refusal.CallFailed {
		t.Fatalf("%+v", r)
	}
}

// TestRefusalNextStepIsTheSameCall: a refusal at an argument the call left
// out, as a handler returns it or answers it as a result, names the same
// call with only that argument added, the CLI flag read as the argument
// (cold test 5, B6); an argument the call gave or the tool does not take
// keeps the catalog step.
func TestRefusalNextStepIsTheSameCall(t *testing.T) {
	tool := &mcpsdk.Tool{Name: "pacto_block_plan", Annotations: readOnly(false), InputSchema: inputSchema(map[string]property{
		"kind": {Type: "string"}, "name": {Type: "string"}, "registry": {Type: "string"}, "on_behalf_of": {Type: "string"}}, nil)}
	call := func(args string, r *refusal.Refusal, asResult bool) *refusal.Refusal {
		t.Helper()
		res, _, _ := audited(tool, func(context.Context, *mcpsdk.CallToolRequest, map[string]any) (*mcpsdk.CallToolResult, any, error) {
			if asResult {
				return refusalResult(r, nil), nil, nil
			}
			return nil, nil, r
		})(context.Background(), rawReq(args), nil)
		return structuredRefusal(t, res)
	}
	for _, asResult := range []bool{false, true} {
		got := call(`{"kind":"service","name":"payments-webhooks"}`, refusal.New(refusal.NoRegistry, "--registry", "pass --registry"), asResult)
		if got.MCP != `pacto_block_plan {"kind":"service","name":"payments-webhooks","registry":"<host/path>"}` { // one registry placeholder on every surface (unified audit U20)
			t.Fatalf("as result %v: %q", asResult, got.MCP)
		}
	}
	// a registry the caller named fills the registry placeholder of its next step (unified audit U20)
	if got := call(`{"kind":"stage","registry":"r.io/acme"}`, refusal.New(refusal.RegistryUnreadable, "r.io/acme/pacto-stages", "down"), false); got.MCP != `pacto_block_list {"registry":"r.io/acme"}, which reads the registry: check its address and your credentials, then call again` ||
		got.CLI != "pacto block list --registry r.io/acme, which reads the registry: check its address and your credentials, then call again" { // one record on both surfaces (R6-17)
		t.Fatalf("%+v", got)
	}
	// a registry the server read itself, which the CLI next names, fills the
	// MCP next as well: never <host/path> beside a filled CLI (unified audit R12-34)
	read := refusal.New(refusal.RegistryUnreadable, "registry", "down").WithCLI("pacto block list --registry 127.0.0.1:5127/acme --kind offering, which reads the registry: check its address and your credentials, then call again")
	if got := call(`{"kind":"offering"}`, read, false); strings.Contains(got.MCP, refusal.RegistryPlaceholder) || !strings.Contains(got.MCP, `"registry":"127.0.0.1:5127/acme"`) {
		t.Fatalf("%+v", got)
	}
	if got := call(`{"kind":"service","registry":null}`, refusal.New(refusal.ArgumentInvalid, "--on-behalf-of", "m"), false); got.MCP != `pacto_block_plan {"kind":"service","on_behalf_of":"<ask the person>","registry":null}` {
		t.Fatalf("a flag with dashes: %q", got.MCP)
	}
	// the catalog's step, naming the tool and the caller's registry (unified audit R5-35)
	for args, want := range map[string]struct {
		r    *refusal.Refusal
		next string
	}{
		`{"registry":"reg.io/acme"}`: {refusal.New(refusal.NoRegistry, "registry", "m"), "pacto_block_plan with registry set to reg.io/acme"},
		`{}`:                         {refusal.New(refusal.NoRegistry, "configurations.db.values.registry", "m"), "pacto_block_plan with registry set to <host/path>"},
	} {
		if got := call(args, want.r, false); got.MCP != want.next {
			t.Errorf("%s at %s: %q", args, want.r.Path, got.MCP)
		}
	}
}
