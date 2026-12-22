package block

import (
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestCorrectedNextIsTheCallersOwnCall (unified audit V20): every refusal of
// the parameters family whose next step is still the catalog's generic one
// is given the caller's own call with the field it names set, on the CLI
// and over MCP; a document kind's message names its kind, never an
// offering; a refusal with a concrete next keeps it.
func TestCorrectedNextIsTheCallersOwnCall(t *testing.T) {
	c := Change{Kind: KindLadder, Name: "main", Registry: "reg.io/acme", Edit: &Edit{Set: map[string]any{"environments.prod.offerings": []any{"postgresql"}}}}
	for _, code := range refusal.CodesOf(refusal.FamilyParameters) {
		r := refusal.New(code, "values.ladders", "values.ladders is outside this offering's parameters")
		p := Plan{Refusals: []refusal.Refusal{*r}}
		corrected(c, &p, &p.Refusals[0])
		got := p.Refusals[0]
		if !strings.HasPrefix(got.CLI, "pacto block plan ladder/main ") || !strings.Contains(got.CLI, "--set 'ladders=<value>'") ||
			!strings.Contains(got.MCP, `"ladders":"<value>"`) || strings.Contains(got.Message, "offering") {
			t.Errorf("%s: %+v", code, got)
		}
	}
	kept := refusal.New(refusal.ParameterRequired, "values.x", "x").WithCLI("pacto block get x --detail schema")
	p := Plan{Refusals: []refusal.Refusal{*kept}}
	corrected(c, &p, nil)
	if p.Refusals[0].CLI != "pacto block get x --detail schema" {
		t.Errorf("a concrete next was replaced: %+v", p.Refusals[0])
	}
}

// TestCorrectedCallFixesTheCallersOwnValue: a refused field inside a value
// the caller set is fixed in that value, never added as a second path, and
// a service edit's environments[i] is its add_environments[i].
func TestCorrectedCallFixesTheCallersOwnValue(t *testing.T) {
	c := Change{Kind: KindOffering, Name: "pg", Edit: &Edit{Set: map[string]any{"adapterValues.securityGroups": []any{"sg-1"}}}}
	if got := CallOf(c, map[string]any{"adapterValues.securityGroups.0": "<value>"}); !strings.Contains(got.CLI, `--set 'adapterValues.securityGroups=["<value>"]'`) || strings.Contains(got.CLI, "securityGroups.0") {
		t.Errorf("%s", got.CLI)
	}
	if c.Edit.Set["adapterValues.securityGroups"].([]any)[0] != "sg-1" {
		t.Error("the caller's change was changed")
	}
	svc := Change{Kind: KindService, Name: "pay", Edit: &Edit{Set: map[string]any{"add_environments": []any{map[string]any{"name": "pr-1", "offering": map[string]any{"ref": "x"}}}}}}
	if got := CallOf(svc, map[string]any{"environments[0].offering.values.class": "<value>"}); !strings.Contains(got.MCP, `"offering":{"ref":"x","values":{"class":"<value>"}}`) {
		t.Errorf("%s", got.MCP)
	}
}
