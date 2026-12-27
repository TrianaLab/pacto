package main

import (
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/semver"
)

// demoFleetRefs is the demo fleet and the bundles it read, by resolved ref.
func demoFleetRefs(t *testing.T) (*fleet.Query, func(string) *contract.Bundle) {
	t.Helper()
	partners, err := NewEmbedSource(os.DirFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	snap, byRef, err := buildDemoFleet(bundlesFS(t), partners)
	if err != nil {
		t.Fatal(err)
	}
	return fleet.NewQuery(snap), func(ref string) *contract.Bundle { return byRef[ref] }
}

// TestDemoBlockClaimContinuesStanding (R15-claim): the Builder's
// service/stripe-api --start external:stripe claims stripe under the
// contract standing for it, continuing its series migrated to the current
// pactoVersion, as the server's claim path does; another name starts its own
// series, and a claim of the standing contract names its owner.
func TestDemoBlockClaimContinuesStanding(t *testing.T) {
	q, bundle := demoFleetRefs(t)
	stripe := &block.Start{External: &block.ExternalRef{Identity: "stripe"}}
	p, ok, err := demoNewService(block.Change{Kind: block.KindService, Name: "stripe-api", Owner: "team-platform", Start: stripe}, q, bundle)
	if !ok || err != nil {
		t.Fatal(ok, err)
	}
	c, _, err := contract.ParseDocument(p.Declarations)
	if err != nil || semver.Compare(c.Service.Version, "2024.01.03") <= 0 || c.PactoVersion != contract.Current() || c.Service.External != "stripe" ||
		c.Service.Owner.Team != "team-platform" || p.Files["interfaces/openapi.json"] == nil {
		t.Fatalf("%v\n%s", err, p.Declarations)
	}
	if p, _, _ := demoNewService(block.Change{Kind: block.KindService, Name: "pay", Start: stripe}, q, bundle); !strings.Contains(string(p.Declarations), "version: 0.1.0") {
		t.Fatalf("a name no contract stands for starts its own series:\n%s", p.Declarations)
	}
	if _, _, err := demoNewService(block.Change{Kind: block.KindService, Name: "stripe-api", Start: stripe}, q, bundle); !isCode(err, refusal.OwnerRequired) {
		t.Fatal(err)
	}
}

// TestDemoClaimUnmigratableRefused: a standing contract the migration
// cannot raise refuses the claim, in the declarer and in the Builder.
func TestDemoClaimUnmigratableRefused(t *testing.T) {
	q, _ := demoFleetRefs(t)
	raw := "pactoVersion: \"2.3\"\nservice:\n  name: stripe-api\n  version: 2024.01.03\nconfigurations:\n  - {name: db, schema: db.json, required: true}\n" +
		"environments:\n  - {name: prod, file: prod.yaml}\n"
	ct, err := contract.Parse(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	bad := &contract.Bundle{Contract: ct, RawYAML: []byte(raw), FS: fstest.MapFS{"pacto.yaml": {Data: []byte(raw)},
		"db.json": {Data: []byte(`{"type":"object","properties":{"size":{"enum":["small"]}},"required":["size"]}`)}, "prod.yaml": {Data: []byte("{}\n")}}}
	bundle := func(string) *contract.Bundle { return bad }
	d := newDemoDeclarer(nil)
	d.bundle = bundle
	a, _ := d.planClaim("alice@example.com", "stripe", dashboard.ClaimInput{Owner: "team-platform"}, "", q)
	if a.Plan != nil || a.Refusal == nil || a.Refusal.Code != refusal.BaselineNeedsMigration {
		t.Fatalf("%+v", a)
	}
	_, ok, err := demoNewService(block.Change{Kind: block.KindService, Name: "stripe-api", Owner: "team-platform", Start: &block.Start{External: &block.ExternalRef{Identity: "stripe"}}}, q, bundle)
	if !ok || !isCode(err, refusal.BaselineNeedsMigration) {
		t.Fatal(ok, err)
	}
}
