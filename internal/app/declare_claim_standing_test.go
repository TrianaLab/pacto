package app

import (
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/semver"
)

// standingFleet is a fleet where stripe-api, stripe's vendor contract,
// stands for the outside system stripe, and twilio-api for twilio.
func standingFleet() *fleet.FleetSnapshot {
	return &fleet.FleetSnapshot{
		Services: map[fleet.ServiceKey]*fleet.ServiceRecord{
			"stripe-api": {Key: "stripe-api", Name: "stripe-api"},
			"twilio-api": {Key: "twilio-api", Name: "twilio-api"},
		},
		Externals: map[fleet.ExternalKey]*fleet.ExternalRecord{
			"stripe": {Key: "stripe", Vendor: &fleet.ExternalVendor{Owner: "external/stripe", Service: "stripe-api"}},
			"twilio": {Key: "twilio", Vendor: &fleet.ExternalVendor{Owner: "external/twilio", Service: "twilio-api"}},
		},
	}
}

// publishStanding publishes name 1.2.0 at pactoVersion 2.4, owned by its
// vendor and describing no external, signed by a person the policy allows.
func (e *declareEnv) publishStanding(t *testing.T, name, vendor string) {
	t.Helper()
	person := e.signer(t, personToken("ana@acme.com"))
	e.publishBundle(t, e.host+"/acme/"+name, "1.2.0", map[string]string{
		"pacto.yaml": "pactoVersion: \"2.4\"\nservice:\n  name: " + name + "\n  version: 1.2.0\n  owner:\n    team: external/" + vendor + "\n"}, &person)
}

// TestClaimContinuesStandingContract (R15-claim): claiming stripe, which
// stripe-api already stands for, continues stripe-api's series: the claim
// publishes under stripe-api above its newest version, migrates the 2.4
// baseline to the current pactoVersion and says so, never 0.1.0 under a
// second name.
func TestClaimContinuesStandingContract(t *testing.T) {
	t.Parallel()
	e := newDeclareEnv(t)
	e.publishStanding(t, "stripe-api", "stripe")
	req := e.claimReq("team-platform")
	req.Fleet = standingFleet()
	p, d := e.plan(t, req)
	if p.Service != "stripe-api" || p.BundleRepo != e.host+"/acme/stripe-api" || p.Baseline == nil || p.Baseline.Version != "1.2.0" {
		t.Fatalf("%+v", p)
	}
	if semver.Compare(p.Version, "1.2.0") <= 0 {
		t.Fatalf("the claim publishes %s, not above the standing contract's 1.2.0", p.Version)
	}
	want := "the baseline stripe-api 1.2.0 is at pactoVersion 2.4; this claim migrates it to " + contract.Current()
	if !slices.Contains(p.Notes, want) {
		t.Fatalf("no migration note %q in %q", want, p.Notes)
	}
	c := d.bundle.Contract
	if c.PactoVersion != contract.Current() || c.Service.External != "stripe" || c.Service.Owner.Team != "team-platform" || c.Service.Version != p.Version {
		t.Fatalf("%s", d.raw)
	}
	if !strings.Contains(req.command(""), "service/stripe-api ") {
		t.Fatalf("the command does not name the standing contract: %s", req.command(""))
	}
	// The attention item's command names the standing contract: the same plan.
	req.Name = "stripe-api"
	if named, _ := e.plan(t, req); named.Version != p.Version || named.Service != "stripe-api" {
		t.Fatalf("%+v", named)
	}
}

// TestClaimStandingUnmigratableRefused: a standing baseline the migration
// cannot raise refuses the claim, naming pacto migrate.
func TestClaimStandingUnmigratableRefused(t *testing.T) {
	t.Parallel()
	e := newDeclareEnv(t)
	person := e.signer(t, personToken("ana@acme.com"))
	e.publishBundle(t, e.host+"/acme/stripe-api", "1.2.0", map[string]string{
		"pacto.yaml": "pactoVersion: \"2.3\"\nservice:\n  name: stripe-api\n  version: 1.2.0\nconfigurations:\n  - {name: db, schema: db.json, required: true}\n" +
			"environments:\n  - {name: prod, file: prod.yaml}\n",
		"db.json":   `{"type":"object","properties":{"size":{"enum":["small"]}},"required":["size"]}`,
		"prod.yaml": "{}\n"}, &person)
	req := e.claimReq("team-platform")
	req.Fleet = standingFleet()
	_, _, err := e.svc.PlanDeclare(t.Context(), req)
	if de := refusalOf(t, err); de.Code != refusal.BaselineNeedsMigration || de.CLI != "pacto migrate <dir>" ||
		!strings.Contains(de.Message, "The baseline stripe-api 1.2.0 cannot be migrated to pactoVersion "+contract.Current()) {
		t.Fatalf("%+v", de)
	}
}

// TestClaimStandingForAnotherSystemRefused: a baseline that stands for
// another system stays refused, and with no fleet nothing is known to stand
// for the claimed one.
func TestClaimStandingForAnotherSystemRefused(t *testing.T) {
	t.Parallel()
	e := newDeclareEnv(t)
	e.publishStanding(t, "twilio-api", "twilio")
	req := e.claimReq("team-platform")
	req.Fleet, req.Name = standingFleet(), "twilio-api"
	_, _, err := e.svc.PlanDeclare(t.Context(), req)
	if de := refusalOf(t, err); de.Code != refusal.ExternalMismatch || !strings.Contains(de.Message, "which describes no external") {
		t.Fatalf("%+v", de)
	}
	req.Fleet = nil
	if p, _ := e.plan(t, e.claimReq("team-platform")); p.Service != "stripe" || p.Version != firstDeclaration {
		t.Fatalf("a system no contract stands for starts its own series: %+v", p)
	}
}
