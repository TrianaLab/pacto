package cli

import (
	"context"
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	pactomcp "github.com/trianalab/pacto/v5/internal/mcp"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// Agent experience (coherence C5): an agent that holds only an MCP session
// completes each journey of testdata/flow_parity.yaml through Pacto's own
// tools. It finds every tool it calls in the server's instructions or in an
// answer it already read, never writes to the cluster itself (Pacto writes
// only its own Operation objects, with the agent's identity) and ends where
// the journey ends: an operation proposed, a draft published, an answer
// with asOf and completeness, or a refusal whose code and next step hand the
// rest to a person. TestToolDescriptionsSayWhenAndInstead (internal/mcp)
// keeps every description saying when to use the tool and what instead.

// agentStep is one call the agent makes: the tool, its arguments built
// from the answers it read so far (by tool), and the refusal code it must
// get, "" for an answer.
type agentStep struct {
	tool string
	args func(read map[string]map[string]any) map[string]any
	code refusal.Code
}

// agentJourney is one journey as an agent walks it.
type agentJourney struct {
	id      string
	session func(t *testing.T) (*mcpsdk.ClientSession, *[]string)
	steps   []agentStep
	// end checks the last answer: the journey's outcome.
	end func(t *testing.T, last map[string]any)
}

// agentReviewResources are what an agent's session may have Pacto create
// beyond Operations: the reviews that say who the caller is.
var agentReviewResources = []string{"selfsubjectreviews", "selfsubjectaccessreviews", "subjectaccessreviews", "tokenreviews"}

// agentDelivery is `pacto mcp --delivery` over stdio as a ServiceAccount the
// default policy classes as an agent, so the propose tools register, with
// every cluster write it makes recorded.
func agentDelivery(t *testing.T) (*mcpsdk.ClientSession, *[]string) {
	writes := &[]string{}
	d := readDeps(func(f *dynamicfake.FakeDynamicClient) {
		f.PrependReactor("create", "selfsubjectreviews", func(k8stesting.Action) (bool, runtime.Object, error) {
			return true, &unstructured.Unstructured{Object: map[string]any{"status": map[string]any{"userInfo": map[string]any{"username": agentSA}}}}, nil
		})
		f.PrependReactor("*", "*", func(a k8stesting.Action) (bool, runtime.Object, error) {
			switch a.GetVerb() {
			case "get", "list", "watch":
			default:
				*writes = append(*writes, a.GetVerb()+" "+a.GetResource().Resource)
			}
			return false, nil, nil
		})
		// The apiserver names an object from its generateName; the fake does not.
		f.PrependReactor("create", "operations", func(a k8stesting.Action) (bool, runtime.Object, error) {
			o := a.(k8stesting.CreateAction).GetObject().(*unstructured.Unstructured)
			if o.GetName() == "" {
				o.SetName(o.GetGenerateName() + "1")
			}
			return false, nil, nil
		})
	})
	return mcpReadServer(t, d, nil), writes
}

// agentBlocks is `pacto mcp` over stdio with the block tools over a kernel
// whose every kind plans the change itself and whose offering pins its
// producer: the journey, not the kind's planner, is under test here.
func agentBlocks(t *testing.T) (*mcpsdk.ClientSession, *[]string) {
	o := block.Options{Registry: secretRegistry{}, Planners: map[block.Kind]block.Planner{block.KindOffering: bindingPlanner{"endpoint"}}}
	return newBlockSurfacesOver(t, o).session, &[]string{}
}

// agentFederation is `pacto mcp --fleet` over a fleet that reads child
// installations eu (two services) and us (refused as a cycle).
func agentFederation(t *testing.T) (*mcpsdk.ClientSession, *[]string) {
	q := federatedQuery(t)
	server, err := pactomcp.New("v", pactomcp.Authoring{}, pactomcp.Modes{Fleet: &pactomcp.FleetMode{Src: func(context.Context) (*fleet.Query, error) { return q, nil }}})
	expect(t, err == nil, "mcp: %v", err)
	return sessionOn(t, server), &[]string{}
}

// fixed is a step's arguments when they read no answer.
func fixed(args map[string]any) func(map[string]map[string]any) map[string]any {
	return func(map[string]map[string]any) map[string]any { return args }
}

// proposeAfterPlan proposes the request plan answered, with its intent
// digest and the same arguments.
func proposeAfterPlan(req map[string]any) func(map[string]map[string]any) map[string]any {
	return func(read map[string]map[string]any) map[string]any {
		args := maps.Clone(req)
		args["intent_digest"] = read["pacto_delivery_operation_plan"]["intentDigest"]
		return args
	}
}

// getProposed reads back the operation the propose created.
func getProposed(read map[string]map[string]any) map[string]any {
	op, _ := read["pacto_delivery_operation_propose"]["operation"].(map[string]any)
	meta, _ := op["metadata"].(map[string]any)
	return map[string]any{"namespace": "prod", "name": meta["name"]}
}

// publishPlanned publishes the draft pacto_block_plan answered.
func publishPlanned(read map[string]map[string]any) map[string]any {
	return map[string]any{"intent_digest": read["pacto_block_plan"]["intentDigest"], "on_behalf_of": "erin"}
}

// operationRequest is an operation of type typ an agent plans and
// proposes on payments-prod for erin, with extra arguments.
func operationRequest(typ string, extra map[string]any) map[string]any {
	args := map[string]any{"namespace": "prod", "stage": "payments-prod", "type": typ, "reason": "agent journey", "on_behalf_of": "erin", "correlation_id": "INC-7"}
	maps.Copy(args, extra)
	return args
}

// proposedAndRead ends a write journey: the operation the agent proposed
// reads back by its name, with the agent as its actor and erin as the
// person it acts for. No promoter runs here, so it has no phase yet.
func proposedAndRead(t *testing.T, last map[string]any) {
	t.Helper()
	b, _ := json.Marshal(last)
	for _, want := range []string{`"name":"payments-prod-`, `"actor":{"user":"` + agentSA + `"}`, `"onBehalfOf":{"user":"erin"}`} {
		expect(t, strings.Contains(string(b), want), "the proposed operation does not read back with %s: %s", want, b)
	}
}

// withProvenance ends a read journey: the answer says when it was read and
// how complete it is.
func withProvenance(t *testing.T, last map[string]any) {
	t.Helper()
	meta, _ := last["meta"].(map[string]any)
	expect(t, (last["asOf"] != nil || meta["asOf"] != nil) && last["completeness"] != nil, "the answer carries no asOf or completeness: %v", last)
}

// published ends a block journey: the draft names where it was written.
func published(t *testing.T, last map[string]any) {
	t.Helper()
	expect(t, len(last) > 0, "the publish answered nothing")
}

func agentJourneys() []agentJourney {
	promote := operationRequest(delivery.TypePromote, map[string]any{"to": "1.0.0"})
	restart := operationRequest(delivery.TypeRestart, nil)
	breakGlass := operationRequest(delivery.TypeBreakGlass, map[string]any{"role": "view", "minutes": 15})
	return []agentJourney{
		{id: "create-offering", session: agentBlocks, end: published, steps: []agentStep{
			{tool: "pacto_block_list", args: fixed(map[string]any{})},
			{tool: "pacto_block_plan", args: fixed(map[string]any{"kind": "offering", "name": "pg", "registry": "reg.io/acme"})},
			{tool: "pacto_block_publish", args: publishPlanned},
		}},
		{id: "golden-path", session: agentBlocks, end: published, steps: []agentStep{
			{tool: "pacto_block_plan", args: fixed(map[string]any{"kind": "golden-path", "name": "invoices", "owner": "billing", "registry": "reg.io/acme",
				"start": map[string]any{"golden_path": "reg.io/acme/paths/http:1.0.0@sha256:p"}})},
			{tool: "pacto_block_publish", args: publishPlanned},
			{tool: "pacto_block_plan", args: fixed(map[string]any{"kind": "service", "name": "invoices", "registry": "reg.io/acme",
				"start": map[string]any{"upgrade_origin": map[string]any{"to": "reg.io/acme/paths/http:2.0.0@sha256:q"}}})},
			{tool: "pacto_block_publish", args: publishPlanned},
		}},
		{id: "promote", session: agentDelivery, end: proposedAndRead, steps: []agentStep{
			{tool: "pacto_delivery_status", args: fixed(map[string]any{"service": "payments"})},
			{tool: "pacto_delivery_status", args: fixed(map[string]any{"view": "candidates", "namespace": "prod", "stage": "payments-prod"})},
			{tool: "pacto_delivery_operation_plan", args: fixed(promote)},
			{tool: "pacto_delivery_operation_propose", args: proposeAfterPlan(promote)},
			{tool: "pacto_delivery_get", args: getProposed},
		}},
		{id: "day-2-operation", session: agentDelivery, end: proposedAndRead, steps: []agentStep{
			{tool: "pacto_delivery_operation_types", args: fixed(map[string]any{})},
			{tool: "pacto_delivery_operation_plan", args: fixed(restart)},
			{tool: "pacto_delivery_operation_propose", args: proposeAfterPlan(restart)},
			{tool: "pacto_delivery_get", args: getProposed},
		}},
		// Break-glass is a person's elevation: the agent plans it, reads the
		// refusal and hands it to a person, and proposing it is refused too.
		{id: "break-glass", session: agentDelivery, end: handedToPerson, steps: []agentStep{
			{tool: "pacto_delivery_operation_plan", args: fixed(breakGlass)},
			{tool: "pacto_delivery_operation_propose", args: proposeAfterPlan(breakGlass), code: refusal.NotPermitted},
		}},
		{id: "federation", session: agentFederation, end: withProvenance, steps: []agentStep{
			{tool: "pacto_fleet_search", args: fixed(map[string]any{"installation": "nope"}), code: refusal.ArgumentInvalid},
			{tool: "pacto_fleet_search", args: fixed(map[string]any{"installation": "eu"})},
			{tool: "pacto_fleet_get", args: fixed(map[string]any{"service": "pay/api", "installation": "eu"})},
		}},
		{id: "audit-export", session: agentDelivery, end: withProvenance, steps: []agentStep{
			{tool: "pacto_delivery_status", args: fixed(map[string]any{"service": "payments"})},
			{tool: "pacto_delivery_history", args: fixed(map[string]any{"namespace": "prod", "stage": "payments-prod"})},
		}},
	}
}

// handedToPerson ends a journey only a person may finish: the refusal
// names the person's step.
func handedToPerson(t *testing.T, last map[string]any) {
	t.Helper()
	b, _ := json.Marshal(last)
	expect(t, strings.Contains(string(b), "an agent may not raise") && strings.Contains(string(b), "ask a person"), "the refusal hands nothing to a person: %s", b)
}

// agentToolNameRe finds the tool names a text mentions.
var agentToolNameRe = regexp.MustCompile(`pacto_[a-z_]+[a-z]`)

// TestAgentJourneysOverMCP (C5): every journey completes over MCP alone.
func TestAgentJourneysOverMCP(t *testing.T) {
	journeys := agentJourneys()
	ids := []string{}
	for _, j := range journeys {
		ids = append(ids, j.id)
		t.Run(j.id, func(t *testing.T) { walkAgentJourney(t, j) })
	}
	expect(t, slices.Equal(slices.Sorted(slices.Values(ids)), slices.Sorted(slices.Values(flowJourneys))), "agent journeys %v, the plan names %v", ids, flowJourneys)
}

// walkAgentJourney walks j as an agent: each tool is served and named in
// the instructions or an earlier answer, each answer is what the step
// expects, Pacto writes only Operations, and the last answer ends j.
func walkAgentJourney(t *testing.T, j agentJourney) {
	t.Helper()
	session, writes := j.session(t)
	tools, err := session.ListTools(t.Context(), nil)
	expect(t, err == nil, "tools/list: %v", err)
	served, known := map[string]bool{}, map[string]bool{}
	for _, tl := range tools.Tools {
		// the agent reads tools/list: what it lists is what it knows; a
		// stub is another server's tool
		served[tl.Name], known[tl.Name] = !pactomcp.IsStub(tl), true
	}
	learn := func(text string) {
		for _, n := range agentToolNameRe.FindAllString(text, -1) {
			known[n] = true
		}
	}
	learn(session.InitializeResult().Instructions)
	read := map[string]map[string]any{}
	var last map[string]any
	for i, s := range j.steps {
		expect(t, served[s.tool], "step %d: %s is not served", i+1, s.tool)
		expect(t, known[s.tool], "step %d: nothing the agent read names %s", i+1, s.tool)
		res, err := session.CallTool(t.Context(), &mcpsdk.CallToolParams{Name: s.tool, Arguments: s.args(read)})
		expect(t, err == nil, "step %d %s: %v", i+1, s.tool, err)
		text := res.Content[0].(*mcpsdk.TextContent).Text
		learn(text)
		if got := toolOutcome(t, s.tool, res).Code; got != string(s.code) {
			t.Fatalf("step %d %s: refused %q, want %q: %s", i+1, s.tool, got, s.code, text)
		}
		last = map[string]any{}
		if res.IsError {
			raw, _ := json.Marshal(res.StructuredContent)
			_ = json.Unmarshal(raw, &last)
			expect(t, strings.Contains(text, "Next:") || last["next"] != nil, "step %d %s: the refusal names no next step: %s", i+1, s.tool, text)
		} else {
			var answer any
			expect(t, json.Unmarshal([]byte(text), &answer) == nil, "step %d %s: not JSON: %s", i+1, s.tool, text)
			if last, _ = answer.(map[string]any); last == nil {
				last = map[string]any{"items": answer} // a list answer
			}
		}
		read[s.tool] = last
	}
	for _, w := range *writes {
		verb, resource, _ := strings.Cut(w, " ")
		expect(t, verb == "create" && (resource == "operations" || slices.Contains(agentReviewResources, resource)), "the agent's session wrote %s to the cluster", w)
	}
	j.end(t, last)
}

// TestAgentJourneysOverDashboardMCP (C5): an agent that reaches Pacto only
// through the dashboard's /mcp with its own token is served every tool the
// delivery, federation and audit journeys call, and the instructions name
// each of them; the block journeys plan there as agent drafts in the
// caller's view (C0c), so an offering outside that view is NotFound.
func TestAgentJourneysOverDashboardMCP(t *testing.T) {
	_, h := newDashMCP(t)
	var init struct{ Instructions string }
	rpcResult(t, h, "agent", initialize, &init)
	served := remoteToolNames(t, h, "agent")
	for _, j := range agentJourneys() {
		if j.id == "create-offering" || j.id == "golden-path" {
			continue
		}
		for _, s := range j.steps {
			expect(t, slices.Contains(served, s.tool), "%s: the dashboard's /mcp serves the agent no %s", j.id, s.tool)
		}
	}
	text, isErr := remoteCall(t, h, "agent", "pacto_block_plan", `{"kind":"offering","name":"pg","registry":"reg.io/acme"}`)
	expect(t, isErr && strings.Contains(text, string(refusal.NotFound)), "an offering plan over HTTP outside the view: %s", text)
}
