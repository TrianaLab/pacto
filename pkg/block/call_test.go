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
