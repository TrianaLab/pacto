package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/block"
)

// seenPlanner publishes as the engine does: it records on the caller's
// BlockSeen the draft it wrote (a declaration, an acceptance or neither).
type seenPlanner struct {
	echoPlanner
	declared *app.DeclareResult
	accepted *app.AcceptResult
}

func (p *seenPlanner) Publish(ctx context.Context, pl block.Plan, a block.Approval) (block.Ref, error) {
	s := app.BlockCallerOf(ctx).Seen
	s.Declared, s.Accepted = p.declared, p.accepted
	return p.echoPlanner.Publish(ctx, pl, a)
}

// TestBlockPublishAnswersAcceptCommand: a draft the engine names an accept
// command for answers that exact command in acceptCommand, a declaration's
// and an acceptance's alike; a write that names none answers no
// acceptCommand guessed from the engine: it answers the person's own
// publish of the plans it carries, or, on a server that keeps pending
// drafts, pacto block publish --pending of the one it kept (cold test r15
// C20). Every draft-writing answer carries acceptCommand and next.
func TestBlockPublishAnswersAcceptCommand(t *testing.T) {
	const declare = "pacto block publish service --start workload:orders --registry reg.io/acme --from-draft draft-1"
	const accept = "pacto block publish service/oci://reg.io/acme/orders --from-draft reg.io/acme/orders:pacto-accept-draft-1"
	for name, tc := range map[string]struct {
		pl   *seenPlanner
		want any
	}{
		"declaration": {&seenPlanner{declared: &app.DeclareResult{Plan: app.DeclarePlan{AcceptCLI: declare}}}, declare},
		"acceptance":  {&seenPlanner{accepted: &app.AcceptResult{AcceptCLI: accept}}, accept},
		"none":        {&seenPlanner{}, "save plans[i] of this answer as plan-<i+1>.json, then run pacto block publish --plan plan-1.json"},
	} {
		t.Run(name, func(t *testing.T) {
			k := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: tc.pl}})
			plans := &blockPlans{plans: map[string]block.Plan{}}
			plans.put("local", block.Plan{Kind: block.KindService, Name: "orders", IntentDigest: "sha256:orders"})
			caller := func(ctx context.Context, _ block.Change, _ block.Approval) (context.Context, error) {
				return app.WithBlockCaller(ctx, app.BlockCaller{Seen: &app.BlockSeen{}}), nil
			}
			server := newBareServer("test", mcpsdk.ServerOptions{})
			registerBlockTools(server, &BlockMode{Kernel: k, Writes: true, Caller: caller}, plans)
			m := blockAnswer(t, blockCall(t, catalogSession(t, server), "pacto_block_publish", map[string]any{"intent_digest": "sha256:orders", "on_behalf_of": "ana"}))
			if m["written"] != true || m["acceptCommand"] != tc.want || m["next"] == nil || (name == "none") != (m["plans"] != nil) {
				t.Fatalf("%v", m)
			}
		})
	}
}

// TestAgentHelpNamesTheMissingSteps: the help a cold agent missed is in the
// descriptions: the backup schedule and the shared gateway examples, where
// an offering's parameters are read, that a plan already carries its
// impact, the person's accept command, what name and registry take, how
// the writes of pacto_capabilities differ and the chain from a plan to
// what runs.
func TestAgentHelpNamesTheMissingSteps(t *testing.T) {
	res, err := catalogSession(t, mustNew("test", Authoring{}, composedModes(t, true))).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	desc := map[string]string{}
	for _, tool := range res.Tools {
		in, _ := json.Marshal(tool.InputSchema)
		desc[tool.Name] = tool.Description + string(in)
	}
	for tool, wants := range map[string][]string{
		"pacto_block_plan": {`schedule: "0 2 * * *"`, "attach [{attachable: nightly, target: db}]", `"gateway":"edge-gateway"`, "attach [{attachable: tls, target: web}]",
			"pacto_block_get detail input_schema", "the service's repository under registry", "default the registry pacto_capabilities reports",
			block.RuleBackup, block.RuleAttach, block.RuleGateway, block.ServiceEditNoTLSExample, "Only when the app serves TLS itself", "pacto_create_infrastructure", `pacto_fleet_get {service: "payments-webhooks"}`},
		"pacto_edit":          {"schedule", "pacto_block_get detail input_schema", "pacto_block_plan kind service", block.RuleBackup, block.RuleImpact},
		"pacto_block_publish": {block.RuleTwoPeople, block.RuleDeliver, "acceptCommand", "pacto block preview", "lifetime temporary", block.RulePreview, block.RuleOnBehalfOf[1:], block.RulePreviewValues},
		"pacto_capabilities":  {"caller.proposesDelivery (whether you may propose and cancel delivery operations"},
	} {
		for _, w := range wants {
			if !strings.Contains(desc[tool], w) {
				t.Errorf("%s lacks %q", tool, w)
			}
		}
	}
	if strings.Contains(desc["pacto_block_publish"], "Run pacto_impact first") {
		t.Error("pacto_block_publish still asks for pacto_impact, which takes no plan")
	}
	if ctx := AgentContext(func(string) bool { return true }); !strings.Contains(ctx, block.ChangeChain) || !strings.Contains(ctx, block.RuleImpact) {
		t.Error("the agent context lacks the chain from a plan to what runs")
	}
}

// TestBlockPublishKeepsPendingDraft: on a server that keeps pending drafts
// an agent's draft is kept as one, so pacto block drafts lists it, and its
// acceptCommand publishes it (cold test r15 C20, M20).
func TestBlockPublishKeepsPendingDraft(t *testing.T) {
	fail := false
	st := draftStore(t, func(r *http.Request) bool { return fail && r.Method != http.MethodGet && r.Method != http.MethodHead })
	k := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: &seenPlanner{}}})
	plans := &blockPlans{plans: map[string]block.Plan{}}
	plans.put("local", block.Plan{Kind: block.KindService, Name: "orders", IntentDigest: "sha256:orders"})
	caller := func(ctx context.Context, _ block.Change, _ block.Approval) (context.Context, error) {
		return app.WithBlockCaller(ctx, app.BlockCaller{Seen: &app.BlockSeen{}}), nil
	}
	server := newBareServer("test", mcpsdk.ServerOptions{})
	registerBlockTools(server, &BlockMode{Kernel: k, Writes: true, Caller: caller, Pending: st}, plans)
	m := blockAnswer(t, blockCall(t, catalogSession(t, server), "pacto_block_publish", map[string]any{"intent_digest": "sha256:orders", "on_behalf_of": "ana"}))
	ds, err := st.List(t.Context())
	if err != nil || len(ds) != 1 || m["acceptCommand"] != "pacto block publish --pending "+ds[0].ID+" --registry "+st.Registry || m["pending"] == nil {
		t.Fatalf("%v %+v %v", m, ds, err)
	}
	// a store that cannot keep it says so, and the person publishes the plan
	// the answer carries instead
	fail = true
	plans.put("local", block.Plan{Kind: block.KindService, Name: "billing", IntentDigest: "sha256:billing"})
	m = blockAnswer(t, blockCall(t, catalogSession(t, server), "pacto_block_publish", map[string]any{"intent_digest": "sha256:billing", "on_behalf_of": "ana"}))
	if m["pendingUnstored"] == nil || m["plans"] == nil || !strings.HasPrefix(m["acceptCommand"].(string), "save plans[i]") {
		t.Fatalf("%v", m)
	}
}
