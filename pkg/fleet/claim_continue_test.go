package fleet

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/semver"
)

func TestExternalKeyServiceName(t *testing.T) {
	long := strings.Repeat("a", 62) + ".bcdefgh"
	for id, want := range map[ExternalKey]string{
		"stripe":                           "stripe",
		"host/corp-legacy.example":         "corp-legacy-example",
		"aws/rds/123456789012/eu-west-1/x": "x",
		ExternalKey("host/" + long):        strings.Repeat("a", 62),
	} {
		if got := id.ServiceName(); got != want {
			t.Errorf("ServiceName(%s) = %q, want %q", id, got, want)
		}
	}
}

// TestStandingContract: a visible claimer stands first, then the vendor's
// contract, then the first one named by identity or catalog alias; a
// snapshot with no record of the system, or none standing, has none.
func TestStandingContract(t *testing.T) {
	snap := &FleetSnapshot{
		Services: map[ServiceKey]*ServiceRecord{
			"claimer":    {Key: "claimer", Name: "claimer"},
			"stripe-api": {Key: "stripe-api", Name: "stripe-api"},
			"stripe":     {Key: "stripe", Name: "stripe"},
		},
		Externals: map[ExternalKey]*ExternalRecord{
			"stripe": {Key: "stripe", Aliases: []string{"stripe-api"}, Catalog: &ExternalCatalogMatch{Entry: "stripe"}, Claim: &ExternalClaim{Service: "claimer"},
				Vendor: &ExternalVendor{Service: "stripe-api"}},
			"twilio": {Key: "twilio"},
		},
	}
	names := func() string {
		return snap.ClaimName("stripe") + " " + snap.ClaimName("twilio") + " " + snap.ClaimName("gone")
	}
	if got := names(); got != "claimer twilio gone" {
		t.Fatal(got)
	}
	snap.Externals["stripe"].Claim = &ExternalClaim{Service: "hidden", Hidden: true}
	if got := snap.ClaimName("stripe"); got != "stripe-api" {
		t.Fatal("a claimer the snapshot does not hold:", got)
	}
	snap.Externals["stripe"].Vendor = nil
	if got := snap.ClaimName("stripe"); got != "stripe" {
		t.Fatal("identity and alias, first by key:", got)
	}
	// sec-c SEC-C3-SUPPLY-01: an identity no catalog entry classifies is a
	// name a dependency declares, so the service of that name stands for none
	snap.Services["twilio"] = &ServiceRecord{Key: "twilio", Name: "twilio"}
	if snap.Standing("twilio") != nil {
		t.Fatal("an unclassified identity names a standing contract")
	}
	if (*FleetSnapshot)(nil).Standing("stripe") != nil {
		t.Fatal("a nil snapshot holds no standing contract")
	}
}

// standingBundle is a stripe-api bundle at pactoVersion v.
func standingBundle(t *testing.T, v string, extra string, files fstest.MapFS) *contract.Bundle {
	t.Helper()
	raw := "pactoVersion: \"" + v + "\"\nservice:\n  name: stripe-api\n  version: 2024.01.03\n  owner:\n    team: external/stripe\n" + extra
	c, err := contract.Parse(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	fsys := fstest.MapFS{"pacto.yaml": {Data: []byte(raw)}}
	for k, f := range files {
		fsys[k] = f
	}
	return &contract.Bundle{Contract: c, RawYAML: []byte(raw), FS: fsys}
}

// TestContinueClaim (R15-claim): a claim that continues an older standing
// contract migrates it to the current pactoVersion and says so, describes
// the system, names the claim's owner and publishes above the baseline.
func TestContinueClaim(t *testing.T) {
	ctx, now := context.Background(), time.Now()
	owner := contract.Owner{Team: "team-platform"}
	got, err := ContinueClaim(ctx, standingBundle(t, "2.4", "", nil), "stripe", owner, now)
	if err != nil {
		t.Fatal(err)
	}
	c, err := contract.Parse(strings.NewReader(string(got.Raw)))
	if err != nil || c.PactoVersion != contract.Current() || c.Service.External != "stripe" || c.Service.Owner.Team != owner.Team || c.Service.Version != "2024.01.03" {
		t.Fatalf("%v\n%s", err, got.Raw)
	}
	if semver.Compare(got.Version, "2024.1.3") <= 0 {
		t.Fatalf("version %s is not above the baseline", got.Version)
	}
	if want := "the baseline stripe-api 2024.01.03 is at pactoVersion 2.4; this claim migrates it to " + contract.Current(); got.Note != want {
		t.Fatalf("note %q, want %q", got.Note, want)
	}
	cur, err := ContinueClaim(ctx, standingBundle(t, contract.Current(), "", nil), "stripe", owner, now)
	if err != nil || cur.Note != "" {
		t.Fatalf("a current baseline migrates nothing: %v %q", err, cur.Note)
	}
	checkContinueClaimRefusesUnmigratable(t, ctx, owner, now)
}

// checkContinueClaimRefusesUnmigratable holds a claim refused, naming the
// change, when raising its baseline adds a finding or cannot be checked.
func checkContinueClaimRefusesUnmigratable(t *testing.T, ctx context.Context, owner contract.Owner, now time.Time) {
	t.Helper()
	// A raise that adds a finding keeps the baseline (a required ref
	// configuration nothing resolves is CONFIG_REF_UNRESOLVED from 2.4), so
	// the claim is refused naming the change.
	kept := standingBundle(t, "2.3", "configurations:\n  - {name: db, ref: \"oci://r/pg:16.1.0\", required: true}\nenvironments:\n  - {name: prod, file: prod.yaml}\n",
		fstest.MapFS{"prod.yaml": {Data: []byte("{}\n")}})
	_, err := ContinueClaim(ctx, kept, "stripe", owner, now)
	if err == nil || !strings.Contains(err.Error(), "the baseline stripe-api 2024.01.03 cannot be migrated to pactoVersion "+contract.Current()+": kept at 2.3: CONFIG_REF_UNRESOLVED") {
		t.Fatalf("kept: %v", err)
	}
	// A check that cannot tell what the baseline means refuses it too.
	broken := standingBundle(t, "2.3", "configurations:\n  - {name: db, schema: db.json, required: true}\nenvironments:\n  - {name: prod, file: prod.yaml}\n",
		fstest.MapFS{"db.json": {Data: []byte(`{"type":"object","properties":{"size":{"enum":["small"]}},"required":["size"]}`)}, "prod.yaml": {Data: []byte("{}\n")}})
	if _, err := ContinueClaim(ctx, broken, "stripe", owner, now); err == nil || !strings.Contains(err.Error(), "cannot be migrated") || strings.Contains(err.Error(), "kept at") {
		t.Fatalf("unverified: %v", err)
	}
}
