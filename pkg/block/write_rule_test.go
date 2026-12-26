package block

import (
	"context"
	"errors"
	"maps"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestEveryWriteDecidesByOneRule (unified audit R13-35, RC89; replays
// R12-13): for every registered kind, every signer the surfaces resolve
// (a person's login, an agent key or token, no signer, the organization's
// release identity), every way a surface asks (a publish, --draft on the
// CLI, pacto_block_publish over MCP: an agent's draft) and with and without
// on_behalf_of, the one gate decides: a key or no signer never writes a
// real tag (the planner is only ever asked for a draft), and a draft the
// caller asks for (--draft, pacto_block_publish), or a key's signature
// makes (R14-32), names the person it is for or is refused ArgumentInvalid
// at on_behalf_of before anything is written, a hold included. The CLI and MCP pass the same
// Approval through Kernel.Publish, so both reach the same decision.
func TestEveryWriteDecidesByOneRule(t *testing.T) {
	written := 0
	surfaces := map[string]bool{"cli publish": false, "cli --draft": true, "mcp pacto_block_publish": true}
	for _, spec := range Kinds() {
		for _, signer := range []Signer{SignerPerson, SignerKey, SignerToken, SignerNone, SignerRelease} {
			for surface, agent := range surfaces {
				for _, behalf := range []string{"", refusal.AskPerson, "dana"} {
					pl := &fakePlanner{files: maps.Clone(observed)}
					pl.files["producer.yaml"] = []byte("kind: Producer\nname: provider-aws\nversion: 1.14.0\nspec:\n  type: provider\n  package: " + installPackage + "\n  install:\n    - member: hub\n")
					s := signer
					k := NewKernel(Options{Planners: map[Kind]Planner{spec.Kind: pl}, Signer: func(context.Context, Kind) Signer { return s }})
					p, err := k.PlanChange(t.Context(), Change{Kind: spec.Kind, Name: "x"})
					if err != nil {
						continue // a kind that plans nothing here has nothing to write
					}
					_, err = k.Publish(t.Context(), p, Approval{Agent: agent, OnBehalfOf: behalf})
					d := Decide(signer, Approval{Agent: agent}, p.NeedsPerson)
					var held *HeldForPerson
					switch {
					case errors.As(err, &held):
						if !d.Held || len(pl.approvals) != 0 {
							t.Errorf("%s %s %s: held, decision %+v", spec.Kind, signer, surface, d)
						}
					case (agent || signer == SignerKey) && !refusal.PersonNamed(behalf), d.Approval.Agent && behalf != "" && !refusal.PersonNamed(behalf):
						if r, ok := refusal.As(err); !ok || r.Code != refusal.ArgumentInvalid || r.Path != "on_behalf_of" || len(pl.approvals) != 0 {
							t.Errorf("%s %s %s %q: an agent's draft for nobody: %v", spec.Kind, signer, surface, behalf, err)
						}
					case err != nil:
						t.Errorf("%s %s %s %q: %v", spec.Kind, signer, surface, behalf, err)
					default:
						written++
						if len(pl.approvals) != 1 || pl.approvals[0].Agent != d.Approval.Agent || (signer == SignerKey || signer == SignerToken || signer == SignerNone) && !pl.approvals[0].Agent {
							t.Errorf("%s %s %s: the planner wrote %+v, want agent %v", spec.Kind, signer, surface, pl.approvals, d.Approval.Agent)
						}
					}
				}
			}
		}
	}
	if written == 0 {
		t.Fatal("no write reached a planner")
	}
}
