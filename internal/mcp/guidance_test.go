package mcp

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/positioning"
	"github.com/trianalab/pacto/v5/pkg/tasks"
)

// defaultModes is the server pacto mcp builds with no flag: the contract
// tools, the block tools and local impact over stdio (decision D6).
func defaultModes() Modes {
	return Modes{Transport: "stdio", Blocks: &BlockMode{Kernel: block.NewKernel(block.Options{}), Writes: true},
		LocalImpact: &FleetMode{Src: staticFleet(fleet.NewQuery(&fleet.FleetSnapshot{})), Opts: FleetOptions{Impact: stubImpact(nil, nil, nil)}}}
}

// TestBlockListTakesConsumable (cold test r3 C14): pacto_block_list takes
// consumable as pacto block list --consumable does.
func TestBlockListTakesConsumable(t *testing.T) {
	s := blockServer(t, false, &echoPlanner{}, pgBlock(t))
	res := blockCall(t, s, "pacto_block_list", map[string]any{"consumable": true, "kind": "service"})
	if !res.IsError || !strings.Contains(contentText(res), "only offerings are consumed") {
		t.Fatalf("consumable of a service: %s", contentText(res))
	}
	if res := blockCall(t, s, "pacto_block_list", map[string]any{"consumable": true}); res.IsError {
		t.Fatalf("consumable: %s", contentText(res))
	}
}

// TestCapabilitiesRestartAs (cold test r3 B6): a server that lacks the
// fleet or delivery answers the one command to ask the person for, with
// the registry filled in when it knows it.
func TestCapabilitiesRestartAs(t *testing.T) {
	if got := capabilitiesOf(t, Authoring{}, defaultModes())["restartAs"]; got != "pacto mcp --fleet --delivery --index <registry>/pacto-index --registry <registry>" {
		t.Errorf("default: %v", got)
	}
	m := defaultModes()
	m.Blocks.Registry = "ghcr.io/acme"
	if got := capabilitiesOf(t, Authoring{}, m)["restartAs"]; got != "pacto mcp --fleet --delivery --index ghcr.io/acme/pacto-index --registry ghcr.io/acme" {
		t.Errorf("known registry: %v", got)
	}
	full := composedModes(t, true)
	full.Bundle = nil
	if got, ok := capabilitiesOf(t, Authoring{}, full)["restartAs"]; ok {
		t.Errorf("a whole-change server: %v", got)
	}
}

// TestCapabilitiesSayWritesInOneSentence (cold test r3 C14): writes,
// caller.proposesDelivery and a null registry read as one sentence.
func TestCapabilitiesSayWritesInOneSentence(t *testing.T) {
	// with no registry the block tools write nothing until a call names one:
	// writes is false beside registry null (unified audit R6-38)
	caps := capabilitiesOf(t, Authoring{}, defaultModes())
	got, _ := caps["writesSummary"].(string)
	for _, want := range []string{"You may write block drafts a person accepts, once a call names the registry", "you may not propose or cancel delivery operations", "no registry"} {
		if !strings.Contains(got, want) {
			t.Errorf("writesSummary lacks %q: %s", want, got)
		}
	}
	if caps["writes"] != false || caps["registry"] != nil {
		t.Errorf("writes %v beside registry %v", caps["writes"], caps["registry"])
	}
	m := defaultModes()
	m.Blocks.Registry = "ghcr.io/acme"
	m.Blocks.Kernel = block.NewKernel(block.Options{Registry: downResolver{up: true}}) // a registry that answers: writes read it live (R13-36)
	if caps := capabilitiesOf(t, Authoring{}, m); caps["writes"] != true || !strings.Contains(caps["writesSummary"].(string), "You may write block drafts") {
		t.Errorf("a known registry: %v %v", caps["writes"], caps["writesSummary"])
	}
	full := composedModes(t, true)
	full.Bundle = nil
	full.Blocks.Registry = "ghcr.io/acme"
	got, _ = capabilitiesOf(t, Authoring{}, full)["writesSummary"].(string)
	if !strings.Contains(got, "propose and cancel delivery operations") || strings.Contains(got, "may not") || strings.Contains(got, "no registry") {
		t.Errorf("a writing delivery server: %s", got)
	}
}

// TestUnservedToolsNamedOnceWithOneRestartLine (cold test r3 C14): no tool
// description repeats where an unserved tool runs; the instructions carry
// the one restart line, once.
func TestUnservedToolsNamedOnceWithOneRestartLine(t *testing.T) {
	s := catalogSession(t, mustNew("test", Authoring{}, defaultModes()))
	for tool, err := range s.Tools(context.Background(), nil) {
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(tool.Description, "does not serve") || strings.Contains(tool.Description, "cannot restart") {
			t.Errorf("%s repeats where tools run: %s", tool.Name, tool.Description)
		}
	}
	instr := s.InitializeResult().Instructions
	if n := strings.Count(instr, tasks.RestartCommand("<registry>")); n != 1 {
		t.Errorf("the instructions name the restart command %d times:\n%s", n, instr)
	}
	// cold test 6, B5: the restart comes right after the promise and what this server serves, before the rules
	if !strings.HasPrefix(instr, positioning.Text()+"\n\nThis server serves ") || !strings.Contains(instr, ".\n"+tasks.RestartLine(servedNames(context.Background(), mustNew("test", Authoring{}, defaultModes())))+"\n\n- ") {
		t.Errorf("the restart line does not follow the promise and the served families:\n%s", instr)
	}
}

// TestServedOverIsWhatServersServe (cold test r3 C14): pacto skills names
// exactly the tools the server its flags start serves.
func TestServedOverIsWhatServersServe(t *testing.T) {
	full := composedModes(t, true)
	full.Bundle, full.Transport = nil, "stdio"
	// --fleet --delivery alone reads no --oci repository and no detected
	// hub, so it serves neither the Audit log nor the members (W25).
	fleetOnly := *full.Fleet
	fleetOnly.Opts.Audit, fleetOnly.Opts.Clusters = nil, nil
	full.Fleet = &fleetOnly
	for name, c := range map[string]struct {
		m               Modes
		fleet, delivery bool
	}{"default": {defaultModes(), false, false}, "fleet and delivery": {full, true, true}} {
		s, err := ServedOver("stdio", c.fleet, c.delivery)
		if err != nil {
			t.Fatal(err)
		}
		real := servedNames(context.Background(), mustNew("test", Authoring{}, c.m))
		for _, f := range tasks.Families {
			for _, tool := range f.Tools {
				if s(tool) != real(tool) {
					t.Errorf("%s: %s served %v, pacto skills says %v", name, tool, real(tool), s(tool))
				}
			}
		}
	}
	def, _ := ServedOver("stdio", false, false)
	text := AgentContext(def)
	if strings.Contains(text, "pacto_fleet_search") || !strings.Contains(text, tasks.RestartCommand("<registry>")) {
		t.Errorf("the default agent context:\n%s", text)
	}
}

// createSteps is the text and _meta of pacto_add_to_service on m.
func createSteps(t *testing.T, m Modes, args map[string]string) ([]stepCall, string) {
	t.Helper()
	return promptSteps(t, mustNew("test", Authoring{}, m), "pacto_add_to_service", args)
}

// callsOf are the calls of tool in calls.
func callsOf(calls []stepCall, tool string) []stepCall {
	var out []stepCall
	for _, c := range calls {
		if c.Tool == tool {
			out = append(out, c)
		}
	}
	return out
}

// TestCreateInfrastructureBranchesOnModes (cold test r3 C14, M25, M26):
// the prompt finds offerings with what this server serves, checks only a
// checkout, publishes an edit by reference with no pacto publish, calls
// pacto_impact only after a local edit, numbers its steps without a gap,
// takes several offerings, previews, attaches and asks what it cannot know.
func TestCreateInfrastructureBranchesOnModes(t *testing.T) {
	args := map[string]string{"service": "payments", "offering": "postgresql, backup"}
	calls, text := createSteps(t, defaultModes(), args)
	if strings.Contains(text, "pacto_fleet_entities") || len(callsOf(calls, "pacto_block_list")) == 0 ||
		!strings.Contains(text, "pacto_block_list with kind offering, consumable true") {
		t.Errorf("a server with no fleet finds offerings with pacto_block_list:\n%s", text)
	}
	for _, c := range callsOf(calls, "pacto_check") {
		if c.Required {
			t.Errorf("pacto_check is required on the no-checkout path: %+v", c)
		}
	}
	for _, c := range callsOf(calls, "pacto_impact") {
		if !strings.Contains(c.When, "pacto_edit") {
			t.Errorf("pacto_impact follows something other than a local edit: %+v", c)
		}
	}
	for _, want := range []string{"postgresql", "backup", "no pacto publish follows", "preview", "attach", block.RulesWhereMCP,
		"which environment", "Stop once the draft is accepted", "the delivery status of payments", "pacto_block_get detail input_schema",
		"vcluster-small", "two-person rule"} {
		if !strings.Contains(text, want) {
			t.Errorf("the prompt lacks %q:\n%s", want, text)
		}
	}
	live := liveDeliveryModes(t)
	live.Bundle = nil
	for name, m := range map[string]Modes{"default": defaultModes(), "live": live, "fleet": fleetOnlyModes(t)} {
		calls, text := createSteps(t, m, args)
		stepsNumbered(t, name, calls, text)
	}
	_, text = createSteps(t, live, args)
	if strings.Contains(text, "pacto_fleet_entity ") || !strings.Contains(text, "pacto_fleet_get") || !strings.Contains(text, "pacto_fleet_entities with consumable true") {
		t.Errorf("the live prompt reads with the canonical tools:\n%s", text)
	}
}

// stepsNumbered fails t when the calls' steps skip a number or a numbered
// step of text carries no call.
func stepsNumbered(t *testing.T, name string, calls []stepCall, text string) {
	t.Helper()
	var steps []int
	for _, c := range calls {
		if !slices.Contains(steps, c.Step) {
			steps = append(steps, c.Step)
		}
	}
	for i := 1; i <= len(steps); i++ {
		if !slices.Contains(steps, i) {
			t.Errorf("%s: _meta skips step %d: %v", name, i, steps)
		}
	}
	if strings.Contains(text, "\n"+strconv.Itoa(len(steps)+1)+". ") {
		t.Errorf("%s: a numbered step carries no call:\n%s", name, text)
	}
}

// TestAgentContextStatesTheRules (cold test r3 C14, M25, M26): one read
// tool per object, the preview rule, the starter offerings and the two
// people every agent write takes.
func TestAgentContextStatesTheRules(t *testing.T) {
	text := AgentContext(func(string) bool { return true })
	for _, want := range []string{
		"Read a service, a target, an offering or a preview environment with pacto_fleet_get",
		"backup, bucket, cache, certificate", "vcluster-small",
		"A preview never moves the head", "two-person rule",
		"pacto delivery status --service", "which environment",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the agent context lacks %q", want)
		}
	}
	if strings.Contains(text, "starts, extends and discards a preview of its own plans on its own") {
		t.Error("the agent context keeps the preview rule that contradicts the drafts")
	}
}

// TestDeliveryPlanTakesShortTypes (cold test r3 C14): the plan tool takes
// a short type name as pacto delivery plan --type does.
func TestDeliveryPlanTakesShortTypes(t *testing.T) {
	api := &stubDelivery{}
	server := mustNew("v", Authoring{}, Modes{Delivery: &DeliveryMode{API: api}})
	res := callToolOn(t, server, "pacto_delivery_operation_plan", map[string]any{"namespace": "prod", "stage": "s", "type": "provision"})
	if res.IsError || api.req.Type != "delivery.pacto.trianalab.io/provision" {
		t.Fatalf("%+v %s", api.req, contentText(res))
	}
}
