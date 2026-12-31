package refusal_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/tasks"
)

// surfaceStep is, for each CLI command a catalog next step names, the MCP
// tools that take the same step (unified audit R10-30, RC18). An agent may
// not run a person's command (approve, a key, a login), so the agent's step
// is the read that explains what the person decides.
var surfaceStep = map[string][]string{
	"pacto validate":         {"pacto_check"},
	"pacto block get":        {"pacto_block_get"},
	"pacto block list":       {"pacto_block_list", "pacto_fleet_entities"},
	"pacto block plan":       {"pacto_block_plan"},
	"pacto block publish":    {"pacto_block_publish", "pacto_block_plan"},
	"pacto block test":       {"pacto_block_test"},
	"pacto block starter":    {"pacto_block_list"},
	"pacto delivery approve": {"pacto_delivery_explain"},
	"pacto delivery explain": {"pacto_delivery_explain"},
	"pacto delivery get":     {"pacto_delivery_get"},
	"pacto delivery history": {"pacto_delivery_history", "pacto_delivery_lifecycle"},
	"pacto delivery plan":    {"pacto_delivery_operation_plan", "pacto_delivery_status"},
	"pacto delivery propose": {"pacto_delivery_operation_plan", "pacto_delivery_explain", "pacto_delivery_get", "pacto_delivery_status"},
	"pacto delivery record":  {"pacto_delivery_record_get"},
	"pacto delivery status":  {"pacto_delivery_status", "pacto_delivery_candidates"},
	"pacto delivery trust":   {"pacto_delivery_operation_plan"},
	"pacto delivery types":   {"pacto_delivery_operation_types"},
	"pacto delivery undo":    {"pacto_delivery_undo_plan"},
	"pacto delivery ladder":  {"pacto_delivery_status"},
	"pacto delivery":         {"pacto_delivery_get"},
	"pacto export helm":      {"pacto_export"},
	"pacto fleet affected":   {"pacto_fleet_affected"},
	"pacto fleet get":        {"pacto_fleet_get"},
	"pacto fleet offerings":  {"pacto_fleet_entities", "pacto_fleet_search"},
	"pacto fleet search":     {"pacto_fleet_search"},
	"pacto impact":           {"pacto_impact"},
	"pacto cluster list":     {"pacto_fleet_clusters", "pacto_delivery_status"},
	"pacto init":             {"pacto_block_plan", "pacto_block_get"},
	"pacto migrate":          {"pacto_block_plan"},
	"pacto publish":          {"pacto_block_publish", "pacto_publish_plan"},
	"pacto lock":             {"pacto_publish_plan"},
	"pacto ci scan":          {"pacto_delivery_explain"},
	"pacto ci":               {"pacto_block_plan"},
	"pacto key generate":     {"pacto_publish_plan", "pacto_delivery_explain"},
	"pacto login":            {"pacto_delivery_explain"},
	"pacto mcp":              {},
}

var cliStep = regexp.MustCompile(`pacto( [a-z][a-z-]*){1,2}`)

// TestEveryCodeNamesOneStepOnBothSurfaces: for every catalog code, the step
// its CLI next names and the tool its MCP next calls are the same step
// (surfaceStep), so an agent on MCP and a person on the CLI are sent to the
// same place. A CLI command the table does not know fails, so a new code
// cannot name a step with no MCP twin.
func TestEveryCodeNamesOneStepOnBothSurfaces(t *testing.T) {
	for _, e := range refusal.Catalog() {
		cli := cliStep.FindString(e.Next)
		tool := tasks.LeadingTool(e.MCP)
		if cli == "" || tool == "" || e.Person {
			// a person's step has no agent twin: its MCP next is the agent-safe read (TestEveryNextIsSafeForEachActor)
			continue
		}
		want, ok := lookupStep(cli)
		if !ok {
			t.Errorf("%s: its CLI next names %q, which surfaceStep does not map to an MCP tool", e.Code, cli)
			continue
		}
		if !slices.Contains(want, tool) {
			t.Errorf("%s: CLI next %q but MCP next %q: name the same step on both surfaces (one of %v)", e.Code, cli, tool, want)
		}
	}
}

// lookupStep is the longest command of surfaceStep that cli starts with.
func lookupStep(cli string) ([]string, bool) {
	for c := cli; c != ""; c = c[:max(0, strings.LastIndex(c, " "))] {
		if w, ok := surfaceStep[c]; ok {
			return w, true
		}
		if !strings.Contains(c, " ") {
			break
		}
	}
	return nil, false
}
