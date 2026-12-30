package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/positioning"

	"github.com/modelcontextprotocol/go-sdk/auth"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/block"
	draftstore "github.com/trianalab/pacto/v5/pkg/blockdraft/registry"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/runrecord/stats"
	"github.com/trianalab/pacto/v5/pkg/tasks"
)

// composedModes is fleet, delivery and the shadow bundle in one server.
func composedModes(t *testing.T, writes bool) Modes {
	t.Helper()
	return Modes{
		Fleet: &FleetMode{Src: staticFleet(buildFleetQuery(t)), Opts: FleetOptions{Impact: stubImpact(nil, nil, nil), Stats: noStats, Clusters: noClusters, Audit: testAuditReader(t),
			Export: func(context.Context, ExportArgs) (any, error) { return map[string]any{}, nil }}},
		Delivery: &DeliveryMode{API: &stubDelivery{}, Writes: writes, Reads: (&stubReads{}).reads},
		Bundle:   &BundleMode{Bundle: shadowBundle(), Opts: CapabilityOptions{BaseURL: "http://x"}, Stderr: io.Discard},
		Blocks:   &BlockMode{Kernel: block.NewKernel(block.Options{}), Writes: true},
	}
}

// unreachableDrafts is a drafts store no call reaches: opening one dials
// nothing, so a server registers its tools.
func unreachableDrafts(t *testing.T) *draftstore.Store {
	t.Helper()
	s, err := draftstore.Open("reg.invalid/acme", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// noClusters is a cluster list provider that answers an empty list.
func noClusters(context.Context) (delivery.ClusterJoinList, error) {
	return delivery.ClusterJoinList{Clusters: []delivery.ClusterJoinState{}}, nil
}

// noStats is a stats provider that answers an empty envelope.
func noStats(context.Context, *auth.TokenInfo, *fleet.Query, *fleet.Query, StatsRequest) (*StatsAnswer, error) {
	return &StatsAnswer{Stats: &stats.Stats{}}, nil
}

func TestComposedFleetDeliveryBundle(t *testing.T) {
	res, err := catalogSession(t, mustNew("test", Authoring{}, composedModes(t, true))).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]int{}
	for _, tl := range res.Tools {
		seen[tl.Name]++
	}
	for _, want := range []string{"pacto_schema", "pacto_fleet_get", "pacto_impact", "pacto_delivery_get",
		"pacto_delivery_operation_propose", "lookup", "pacto_bundle_notes", "pacto_capabilities", "pacto_stats", "pacto_fleet_clusters"} {
		if seen[want] != 1 {
			t.Errorf("%s registered %d times, want once", want, seen[want])
		}
	}
	for name, n := range seen {
		if n != 1 {
			t.Errorf("%s listed %d times", name, n)
		}
	}
}

func TestComposedBundleCannotShadow(t *testing.T) {
	var stderr strings.Builder
	m := composedModes(t, false)
	m.Bundle.Stderr = &stderr
	server := mustNew("test", Authoring{}, m)
	tools := listTools(t, server)
	if tools["pacto_future_tool"] != nil || tools["pacto_publish"] != nil {
		t.Error("a bundle operation took a pacto_ name")
	}
	if !strings.Contains(tools["pacto_delivery_get"].Description, "Read an operation") {
		t.Errorf("pacto_delivery_get is not the delivery tool: %q", tools["pacto_delivery_get"].Description)
	}
	if !strings.Contains(stderr.String(), `skipped operation "pacto_delivery_get"`) {
		t.Errorf("no skip line: %q", stderr.String())
	}
	// The delivery tool answers, never the bundle's endpoint.
	var op struct {
		Metadata struct{ Name string } `json:"metadata"`
	}
	decode(t, callToolOn(t, server, "pacto_delivery_get", map[string]any{"namespace": "prod", "name": "op-1"}), &op)
	if op.Metadata.Name != "op-1" {
		t.Errorf("pacto_delivery_get answered %+v", op)
	}
}

// instructionCombos are every server checkMCPMode allows, over both
// transports, plus the catalog and publish servers.
func instructionCombos(t *testing.T) map[string]*mcpsdk.Server {
	t.Helper()
	out := map[string]*mcpsdk.Server{}
	cat, _ := platformCatalog(t)
	out["catalog"] = NewCatalogServer("test", cat)
	for _, remote := range []bool{false, true} {
		a := Authoring{Remote: remote}
		tr := map[bool]string{false: "stdio", true: "http"}[remote]
		out["publish/"+tr] = NewPublishServer("test", nil, a)
		// A fleet server whose stats provider is unset names no pacto_stats.
		k := block.NewKernel(block.Options{})
		out[tr+"+blocks"] = mustNew("test", a, Modes{Blocks: &BlockMode{Kernel: k, Writes: !remote, Plans: remote}})
		out[tr+"+block-reads"] = mustNew("test", a, Modes{Blocks: &BlockMode{Kernel: k}})
		out[tr+"+fleet-without-stats"] = mustNew("test", a, Modes{Fleet: &FleetMode{Src: staticFleet(buildFleetQuery(t)), Opts: FleetOptions{Impact: stubImpact(nil, nil, nil)}}})
		for mask := range 16 {
			full := composedModes(t, mask&8 != 0)
			m := Modes{}
			name := tr
			if mask&1 != 0 {
				m.Fleet, name = full.Fleet, name+"+fleet"
			}
			if mask&2 != 0 {
				m.Delivery, name = full.Delivery, name+"+delivery"
			}
			if mask&4 != 0 {
				m.Bundle, name = full.Bundle, name+"+bundle"
			}
			if mask&8 != 0 {
				if m.Delivery == nil {
					continue
				}
				name += "-writes"
			}
			out[name] = mustNew("test", a, m)
		}
	}
	return out
}

var pactoName = regexp.MustCompile(`pacto_[a-z_]+`)

// everyShape is every server shape a session can start: instructionCombos,
// the drafts server and an HTTP server whose agent-access grant narrows
// the caller to two tools (product review #706, finding B3).
func everyShape(t *testing.T) map[string]*mcpsdk.Server {
	t.Helper()
	out := instructionCombos(t)
	out["drafts"] = mustNew("test", Authoring{Remote: true}, Modes{Transport: "http",
		Blocks: &BlockMode{Kernel: block.NewKernel(block.Options{}), Plans: true, Drafts: true, Pending: unreachableDrafts(t)}})
	out["http+granted"] = mustNew("test", Authoring{Remote: true}, Modes{Transport: "http", Fleet: composedModes(t, false).Fleet,
		ToolGrant: func(context.Context) (block.AgentGrant, bool) {
			return block.AgentGrant{Tools: []string{"pacto_schema", "pacto_fleet_get"}}, true
		}})
	return out
}

// sessionServed is what session lists: its tools and prompts.
func sessionServed(t *testing.T, session *mcpsdk.ClientSession) served {
	t.Helper()
	names := map[string]bool{}
	for tl, err := range session.Tools(context.Background(), nil) {
		if err != nil {
			t.Fatal(err)
		}
		names[tl.Name] = !IsStub(tl)
	}
	for p, err := range session.Prompts(context.Background(), nil) {
		if err == nil {
			names[p.Name] = true
		}
	}
	return func(n string) bool { return names[n] }
}

// TestInstructionsNameOnlyServedTools (product review #706, finding B3):
// on every server shape, every tool or prompt the instructions name is one
// the session lists; no "not served here" and no other server's flags
// excuse one.
func TestInstructionsNameOnlyServedTools(t *testing.T) {
	for name, server := range everyShape(t) {
		session := catalogSession(t, server)
		s := sessionServed(t, session)
		instr := session.InitializeResult().Instructions
		for _, tool := range pactoName.FindAllString(instr, -1) {
			if tool = strings.TrimRight(tool, "_"); !s(tool) {
				t.Errorf("%s: the instructions name %s, which this session is not served:\n%s", name, tool, instr)
			}
		}
		if instr != tasks.Instructions(s) {
			t.Errorf("%s: the instructions are not the registry's rendering of what the session is served", name)
		}
	}
}

// TestInstructionsFitTheBudget (product review #706, section 4.5): every
// shape's instructions are at most 20 lines of text, open with the
// promise and hold the three rules and the agent context to read.
func TestInstructionsFitTheBudget(t *testing.T) {
	for name, server := range everyShape(t) {
		instr := catalogSession(t, server).InitializeResult().Instructions
		lines := 0
		for _, l := range strings.Split(instr, "\n") {
			if strings.TrimSpace(l) != "" {
				lines++
			}
		}
		if lines > 20 {
			t.Errorf("%s: the instructions are %d lines, over 20:\n%s", name, lines, instr)
		}
		if !strings.HasPrefix(instr, positioning.Text()) {
			t.Errorf("%s: the instructions do not open with the promise", name)
		}
		for _, want := range append(slices.Clone(tasks.Rules), tasks.AgentContextURI) {
			if !strings.Contains(instr, want) {
				t.Errorf("%s: the instructions lack %q", name, want)
			}
		}
	}
}

// agentContextOf is the agent context server serves.
func agentContextOf(t *testing.T, server *mcpsdk.Server) string {
	t.Helper()
	return readAgentContext(t, catalogSession(t, server))
}

// readAgentContext is the agent context session reads.
func readAgentContext(t *testing.T, session *mcpsdk.ClientSession) string {
	t.Helper()
	res, err := session.ReadResource(context.Background(), &mcpsdk.ReadResourceParams{URI: tasks.AgentContextURI})
	if err != nil || len(res.Contents) != 1 {
		t.Fatalf("read %s: %v", tasks.AgentContextURI, err)
	}
	return res.Contents[0].Text
}

// contextOf is the agent context of a server with contract tools a and
// modes m: where the guidance of each mode lives (the instructions name
// only what the session is served).
func contextOf(t *testing.T, a Authoring, m Modes) string {
	t.Helper()
	return agentContextOf(t, mustNew("test", a, m))
}

// TestMutatingToolsPointAtTheirFlow: every Pacto tool that changes
// something names the flow prompt that leads it or pacto_impact, on every
// server and on the drafts server, where pacto_block_plan stores drafts.
// pacto_feedback is the report itself.
func TestMutatingToolsPointAtTheirFlow(t *testing.T) {
	servers := instructionCombos(t)
	servers["drafts"] = mustNew("test", Authoring{Remote: true}, Modes{Transport: "http",
		Blocks: &BlockMode{Kernel: block.NewKernel(block.Options{}), Plans: true, Drafts: true, Pending: unreachableDrafts(t)}})
	pointers := []string{"pacto_impact"}
	for _, p := range flowPrompts {
		pointers = append(pointers, p.prompt.Name)
	}
	seen := map[string]bool{}
	for name, server := range servers {
		res, err := catalogSession(t, server).ListTools(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, tool := range res.Tools {
			if tool.Annotations.ReadOnlyHint || !strings.HasPrefix(tool.Name, "pacto_") || tool.Name == "pacto_feedback" {
				continue
			}
			seen[tool.Name] = true
			if !slices.ContainsFunc(pointers, func(p string) bool { return strings.Contains(tool.Description, p) }) {
				t.Errorf("%s: %s changes something and names no flow prompt or pacto_impact", name, tool.Name)
			}
		}
	}
	for _, want := range []string{"pacto_edit", "pacto_publish", "pacto_block_plan", "pacto_block_publish", "pacto_block_withdraw",
		"pacto_delivery_operation_propose", "pacto_delivery_cancel"} {
		if !seen[want] {
			t.Errorf("no server registers %s as a mutating tool", want)
		}
	}
}

// capabilitiesOf calls pacto_capabilities through the server.
func capabilitiesOf(t *testing.T, a Authoring, m Modes) map[string]any {
	t.Helper()
	var got map[string]any
	decode(t, callToolOn(t, mustNew("test", a, m), "pacto_capabilities", map[string]any{}), &got)
	return got
}

func TestCapabilitiesReportsModes(t *testing.T) {
	m := composedModes(t, true)
	m.Transport = "stdio"
	m.Delivery.Caller = delivery.Caller{Identity: delivery.Identity{User: "system:serviceaccount:agents:bot"}, Class: delivery.ClassAgent}
	got := capabilitiesOf(t, Authoring{}, m)
	modes, _ := json.Marshal(got["modes"])
	if string(modes) != `["fleet","delivery","bundle"]` {
		t.Errorf("modes = %s", modes)
	}
	for key, want := range map[string]any{"fleet": true, "impact": true, "observed": buildFleetQuery(t).HasObserved(),
		"delivery": true, "writes": true, "transport": "stdio"} {
		if got[key] != want {
			t.Errorf("%s = %#v, want %#v", key, got[key], want)
		}
	}
	if _, ok := got["provenance"]; ok {
		t.Error("pacto_capabilities carries a blanket provenance field")
	}
	if s, _ := got["asOf"].(string); s == "" {
		t.Error("no asOf")
	}
	assertInstallationParts(t, got)
	caller := got["caller"].(map[string]any)
	for key, want := range map[string]any{"user": "local", "callerSource": "local", "class": "agent", "policyError": "", "proposesDelivery": true, "writes": nil} {
		if caller[key] != want {
			t.Errorf("caller.%s = %#v, want %#v", key, caller[key], want)
		}
	}
	authoring, _ := json.Marshal(got["authoring"])
	if string(authoring) != `["pacto_edit","pacto_check","pacto_schema","pacto_ci_init",`+
		`"pacto_block_list","pacto_block_get","pacto_block_check","pacto_block_test","pacto_block_plan","pacto_block_publish"]` {
		t.Errorf("stdio authoring = %s", authoring)
	}
	remote := capabilitiesOf(t, Authoring{Remote: true}, Modes{Transport: "http"})
	if authoring, _ := json.Marshal(remote["authoring"]); string(authoring) != `["pacto_schema"]` {
		t.Errorf("remote authoring = %s", authoring)
	}
	// Over HTTP the block tools only plan new contracts: the server writes nothing.
	blocks := capabilitiesOf(t, Authoring{Remote: true}, Modes{Transport: "http", Blocks: &BlockMode{Kernel: block.NewKernel(block.Options{}), Plans: true}})
	if blocks["writes"] != false || blocks["writesReason"] != "this server exposes no write tool to you" {
		t.Errorf("http plan-only blocks write: %v %v", blocks["writes"], blocks["writesReason"])
	}
	// One writes field, with the reason (flow audit B14).
	if _, ok := caller["writes"]; ok || !strings.Contains(got["writesReason"].(string), "delivery propose and cancel for you") {
		t.Errorf("caller = %v, writesReason = %v", caller, got["writesReason"])
	}
	t.Run("unreadable policy", capabilitiesUnreadablePolicy)
	t.Run("remote callers", capabilitiesRemoteCallers)
}

// capabilitiesUnreadablePolicy: the class comes from the defaults and
// policyError says why.
func capabilitiesUnreadablePolicy(t *testing.T) {
	m := composedModes(t, false)
	m.Delivery.Caller = delivery.Caller{Identity: delivery.Identity{User: "alice"}, Class: delivery.DefaultClassPolicy().Classify(delivery.Identity{User: "alice"}),
		PolicyErr: "configmaps is forbidden"}
	caller := capabilitiesOf(t, Authoring{}, m)["caller"].(map[string]any)
	if caller["policyError"] != "configmaps is forbidden" || caller["class"] != string(delivery.DefaultClassPolicy().Classify(delivery.Identity{User: "alice"})) || caller["proposesDelivery"] != false || caller["writes"] != nil {
		t.Errorf("unreadable policy caller = %+v", caller)
	}
}

// capabilitiesRemoteCallers: a reviewed remote caller, and one only a token
// names.
func capabilitiesRemoteCallers(t *testing.T) {
	ctx := WithCaller(context.Background(), "dave")
	out, err := capabilities(ctx, nil, Authoring{Remote: true}, Modes{Transport: "http"})
	if err != nil || out.Caller.User != "dave" || out.Caller.CallerSource != "reviewed" {
		t.Errorf("reviewed caller = %+v %v", out.Caller, err)
	}
	req := &mcpsdk.CallToolRequest{Extra: &mcpsdk.RequestExtra{TokenInfo: &auth.TokenInfo{UserID: "opaque-sub"}}}
	out, err = capabilities(context.Background(), req, Authoring{Remote: true}, Modes{Transport: "http"})
	if err != nil || out.Caller.User != "unknown" || out.Caller.CallerSource != "token" {
		t.Errorf("unreviewed caller = %+v %v", out.Caller, err)
	}
}

func TestCapabilitiesWithoutDelivery(t *testing.T) {
	got := capabilitiesOf(t, Authoring{}, Modes{Transport: "stdio"})
	for key, want := range map[string]any{"fleet": false, "impact": false, "observed": false, "delivery": false, "writes": false} {
		if got[key] != want {
			t.Errorf("%s = %#v, want %#v", key, got[key], want)
		}
	}
	if modes, _ := json.Marshal(got["modes"]); string(modes) != `[]` {
		t.Errorf("modes = %s", modes)
	}
	caller := got["caller"].(map[string]any)
	if _, ok := caller["class"]; ok {
		t.Errorf("class without delivery: %+v", caller)
	}
	if _, ok := caller["policyError"]; ok {
		t.Errorf("policyError without delivery: %+v", caller)
	}
	// A bundle with --allow-writes exposes writes.
	bundle := &BundleMode{Bundle: shadowBundle(), Opts: CapabilityOptions{BaseURL: "http://x", AllowWrites: true}, Stderr: io.Discard}
	if got := capabilitiesOf(t, Authoring{}, Modes{Bundle: bundle}); got["writes"] != true {
		t.Errorf("bundle writes = %v", got["writes"])
	}
}

// The caller's view decides observed, and a view that refuses refuses the
// answer.
func TestCapabilitiesFollowTheView(t *testing.T) {
	refuse := func(context.Context, *auth.TokenInfo, *fleet.Query) (*fleet.Query, error) {
		return nil, errors.New("not reviewed")
	}
	m := Modes{Fleet: &FleetMode{Src: staticFleet(buildFleetQuery(t)), Opts: FleetOptions{View: refuse}}}
	res := callToolOn(t, mustNew("test", Authoring{}, m), "pacto_capabilities", map[string]any{})
	if !res.IsError || !strings.Contains(res.Content[0].(*mcpsdk.TextContent).Text, "not reviewed") {
		t.Errorf("a refused view must refuse: %+v", res)
	}
}

// TestCapabilitiesDeliveryFollowsInstalledProbe: delivery is reported as the
// dashboard reports it, from the cluster's discovery probe; a probe that
// fails is not proof of absence.
func TestCapabilitiesDeliveryFollowsInstalledProbe(t *testing.T) {
	for _, c := range []struct {
		installed bool
		err       error
		want      bool
	}{{false, nil, false}, {true, nil, true}, {false, errors.New("discovery down"), true}} {
		m := Modes{Delivery: &DeliveryMode{Installed: func(context.Context) (bool, error) { return c.installed, c.err }}}
		out, err := capabilities(context.Background(), nil, Authoring{}, m)
		if err != nil || out.Delivery != c.want || out.Caller.ClassAsOf == nil {
			t.Errorf("installed=%v err=%v: delivery = %v, classAsOf %v, %v", c.installed, c.err, out.Delivery, out.Caller.ClassAsOf, err)
		}
	}
}

// TestNoLadderWriteTool: agents propose, people decide. Even with writes on,
// no tool confirms the installation ladder, and every tool that speaks of it
// only reads.
func TestNoLadderWriteTool(t *testing.T) {
	res, err := catalogSession(t, mustNew("test", Authoring{}, composedModes(t, true))).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	mentions := 0
	for _, tl := range res.Tools {
		if strings.Contains(tl.Name, "ladder") {
			t.Errorf("%s writes nothing a person must sign, yet is named for the ladder", tl.Name)
		}
		if strings.Contains(tl.Description, "installation ladder") {
			mentions++
			if tl.Annotations == nil || !tl.Annotations.ReadOnlyHint {
				t.Errorf("%s speaks of the installation ladder and is not read-only", tl.Name)
			}
		}
	}
	if mentions < 1 {
		t.Fatalf("the inbox read describes the installation ladder: %d tools do", mentions)
	}
}

// TestCapabilitiesSaysWhatTurnedTheFleetOn (cold test r15 M21): a fleet the
// person never passed --fleet for says which flag turned it on and the
// index it reads; one --fleet turned on says so.
func TestCapabilitiesSaysWhatTurnedTheFleetOn(t *testing.T) {
	m := composedModes(t, false)
	m.Fleet.TurnedOnBy, m.Fleet.Index = "--registry", "reg.io/acme/pacto-index"
	if got := capabilitiesOf(t, Authoring{}, m)["fleetSource"]; got != "--registry, which turns on the fleet reads without --fleet; it reads every service the organization index reg.io/acme/pacto-index lists" {
		t.Fatalf("%v", got)
	}
	m.Fleet.TurnedOnBy, m.Fleet.Index = "", ""
	if got := capabilitiesOf(t, Authoring{}, m)["fleetSource"]; got != "--fleet" {
		t.Fatalf("%v", got)
	}
}
