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
					if writeDecidesByTheRule(t, spec.Kind, signer, surface, agent, behalf) {
						written++
					}
				}
			}
		}
	}
	if written == 0 {
		t.Fatal("no write reached a planner")
	}
}

// writeDecidesByTheRule plans and publishes one kind as one signer from one surface on behalf of behalf, checks the gate's
// decision, and reports whether the write reached the planner.
func writeDecidesByTheRule(t *testing.T, kind Kind, signer Signer, surface string, agent bool, behalf string) bool {
	t.Helper()
	pl := &fakePlanner{files: maps.Clone(observed)}
	pl.files["producer.yaml"] = []byte("kind: Producer\nname: provider-aws\nversion: 1.14.0\nspec:\n  type: provider\n  package: " + installPackage + "\n  install:\n    - member: hub\n")
	k := NewKernel(Options{Planners: map[Kind]Planner{kind: pl}, Signer: func(context.Context, Kind) Signer { return signer }})
	p, err := k.PlanChange(t.Context(), Change{Kind: kind, Name: "x"})
	if err != nil {
		return false // a kind that plans nothing here has nothing to write
	}
	_, err = k.Publish(t.Context(), p, Approval{Agent: agent, OnBehalfOf: behalf})
	return checkWriteDecision(t, pl, Decide(signer, Approval{Agent: agent}, p.NeedsPerson), err, kind, signer, surface, agent, behalf)
}

// checkWriteDecision checks what one publish did against the gate's decision d, and reports whether it reached the
// planner.
func checkWriteDecision(t *testing.T, pl *fakePlanner, d Decision, err error, kind Kind, signer Signer, surface string, agent bool, behalf string) bool {
	t.Helper()
	var held *HeldForPerson
	switch {
	case errors.As(err, &held):
		if !d.Held || len(pl.approvals) != 0 {
			t.Errorf("%s %s %s: held, decision %+v", kind, signer, surface, d)
		}
	case (agent || signer == SignerKey) && !refusal.PersonNamed(behalf), d.Approval.Agent && behalf != "" && !refusal.PersonNamed(behalf):
		if !refusedOnBehalfOf(err, pl) {
			t.Errorf("%s %s %s %q: an agent's draft for nobody: %v", kind, signer, surface, behalf, err)
		}
	case err != nil:
		t.Errorf("%s %s %s %q: %v", kind, signer, surface, behalf, err)
	default:
		if !wroteAsDecided(pl, d, signer) {
			t.Errorf("%s %s %s: the planner wrote %+v, want agent %v", kind, signer, surface, pl.approvals, d.Approval.Agent)
		}
		return true
	}
	return false
}

// refusedOnBehalfOf reports whether err refuses ArgumentInvalid at on_behalf_of with nothing written.
func refusedOnBehalfOf(err error, pl *fakePlanner) bool {
	r, ok := refusal.As(err)
	return ok && r.Code == refusal.ArgumentInvalid && r.Path == "on_behalf_of" && len(pl.approvals) == 0
}

// wroteAsDecided reports whether the planner wrote once, as the decision d says, and a key or no signer only a draft.
func wroteAsDecided(pl *fakePlanner, d Decision, signer Signer) bool {
	return len(pl.approvals) == 1 && pl.approvals[0].Agent == d.Approval.Agent && (signer != SignerKey && signer != SignerToken && signer != SignerNone || pl.approvals[0].Agent)
}

// TestCatalogImportNamesNobody: a catalog import copies and rewrites the catalog's signed bundles under the publish's
// signer and writes no draft, so a key's or an agent's import is never refused for naming no person it is written for.
func TestCatalogImportNamesNobody(t *testing.T) {
	for _, agent := range []bool{false, true} {
		pl := &fakePlanner{files: maps.Clone(observed)}
		k := NewKernel(Options{Planners: map[Kind]Planner{KindAdapter: pl}, Signer: func(context.Context, Kind) Signer { return SignerKey }})
		p, err := k.PlanChange(t.Context(), Change{Kind: KindAdapter, Start: &Start{Catalog: &Ref{Repo: "reg/upstream/starter-catalog", Version: "1.0.0"}}})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := k.Publish(t.Context(), p, Approval{Agent: agent}); err != nil || len(pl.approvals) != 1 {
			t.Fatalf("agent %v: a catalog import was refused or not written: %v %+v", agent, err, pl.approvals)
		}
	}
}
