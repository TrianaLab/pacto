package impact

import (
	"context"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/internal/testutil"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/diff"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// canonicalBundle is revision i of the canonical collection, with the
// snapshot built from it.
func canonicalBundle(t *testing.T, i int) (*contract.Bundle, *fleet.FleetSnapshot) {
	t.Helper()
	col := testutil.CanonicalCollection(t)
	return col.Revisions[i].Bundle, testutil.BuildCanonical(t, col)
}

// rebind is the impact of the canonical offering moving to producers, its
// file in place of the one it publishes.
func rebind(t *testing.T, producers string) *Result {
	t.Helper()
	o, snap := canonicalBundle(t, testutil.CanonicalOfferingRev)
	return Analyze(context.Background(), o.Contract, o.Contract, o.FS, testutil.Overlay(o.FS, map[string]string{"producers.yaml": producers}), snap, Options{})
}

// lineCodes is the code of every line of p for consumer, in order.
func lineCodes(p *PortabilityImpact, consumer string) []string {
	var out []string
	for _, l := range p.Lines {
		if strings.HasSuffix(l.Consumer, "/"+consumer) {
			out = append(out, l.Code)
		}
	}
	return out
}

// TestImpactRebindOverLiveResourcesIsBreaking: moving staging from the
// brownfield adapter to awsRds while orders holds a Ready resource there is
// BREAKING and lists the resource; the consumers keep their portability
// lines, an offering reference included.
func TestImpactRebindOverLiveResourcesIsBreaking(t *testing.T) {
	res := rebind(t, "adapter: "+testutil.CanonicalAwsRdsRef+"\nadapters:\n  staging: {ref: "+testutil.CanonicalAwsRdsRef+"}\n")
	p := res.Portability
	if res.Classification != "BREAKING" || p == nil || p.Offering != "postgresql" {
		t.Fatalf("classification %s, portability %+v", res.Classification, p)
	}
	i := slices.IndexFunc(p.Rebinds, func(r Rebind) bool { return r.At == "adapters.staging.ref" })
	if i < 0 || len(p.Rebinds[i].Live) != 1 || p.Rebinds[i].Live[0].Environment != "staging" || p.Rebinds[i].To != testutil.CanonicalAwsRdsRef {
		t.Fatalf("rebinds = %+v", p.Rebinds)
	}
	if !slices.ContainsFunc(res.BreakingChanges, func(c diff.Change) bool { return c.Path == "producers.yaml adapters.staging.ref" }) {
		t.Errorf("breaking changes = %+v", res.BreakingChanges)
	}
	if got := lineCodes(p, "orders"); !slices.Contains(got, "OFFERING_NOT_PORTABLE") {
		t.Errorf("an offering-pinned consumer is not said non-portable: %v", got)
	}
}

// TestImpactRebindListsExtensionUsers: moving the default adapter from
// awsRds to the brownfield one, where orders holds no live resource, is no
// break, and names what it does to orders: its awsRds extensions are
// dropped, its class is not served and its workload reads awsRds.readerHost,
// a key only awsRds writes.
func TestImpactRebindListsExtensionUsers(t *testing.T) {
	res := rebind(t, "adapter: "+testutil.CanonicalAcmeRef+"\nadapterByClass: {large: "+testutil.CanonicalAwsRdsRef+"}\nadapters:\n  staging: {ref: "+testutil.CanonicalAcmeRef+"}\n"+
		"  production: {classes: {small: "+testutil.CanonicalAwsRdsRef+"}}\n  dev: {ref: "+testutil.CanonicalMissingRef+"}\n")
	if res.Classification == "BREAKING" {
		t.Fatalf("a rebinding over no live resource broke: %+v", res.BreakingChanges)
	}
	got := lineCodes(res.Portability, "orders")
	for _, want := range []string{"EXTENSION_NOT_APPLIED", "ADAPTER_PARTIAL_COVERAGE"} {
		if !slices.Contains(got, want) {
			t.Errorf("orders lines %v lack %s", got, want)
		}
	}
	if !slices.ContainsFunc(res.Portability.Lines, func(l PortabilityLine) bool {
		return l.Breaking && l.Code == "EXTENSION_NOT_PORTABLE" && strings.Contains(l.Message, "awsRds.readerHost")
	}) {
		t.Errorf("the workload reading awsRds.readerHost is not named: %+v", res.Portability.Lines)
	}
	if got := lineCodes(res.Portability, "billing"); slices.Contains(got, "EXTENSION_NOT_APPLIED") {
		t.Errorf("billing sets no extension: %v", got)
	}
}

// TestImpactNarrowingBreaksOnlyUsers: an awsRds release that narrows
// instanceClass, which orders sets, is BREAKING; removing region, which no
// consumer sets, alone is not.
func TestImpactNarrowingBreaksOnlyUsers(t *testing.T) {
	aws, snap := canonicalBundle(t, testutil.CanonicalAwsRdsRev)
	old, err := fs.ReadFile(aws.FS, "configuration/extensions.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	region := `,
    "region": {"type": "string", "maxLength": 32, "x-pacto-tier": "contract", "x-pacto-owner": "platform"}`
	analyze := func(schema string) *Result {
		return Analyze(context.Background(), aws.Contract, aws.Contract, aws.FS,
			testutil.Overlay(aws.FS, map[string]string{"configuration/extensions.schema.json": schema}), snap, Options{})
	}
	res := analyze(strings.Replace(strings.Replace(string(old), `"maxLength": 64`, `"maxLength": 16`, 1), region, "", 1))
	if res.Classification != "BREAKING" || res.Portability == nil || res.Portability.Offering != "postgresql" {
		t.Fatalf("narrowing a field orders sets: %s %+v", res.Classification, res.Portability)
	}
	if len(res.Portability.Lines) != 1 || !res.Portability.Lines[0].Breaking || !strings.Contains(res.Portability.Lines[0].Message, "extensions.awsRds.instanceClass") {
		t.Errorf("lines = %+v", res.Portability.Lines)
	}
	if !slices.ContainsFunc(res.NonBreakingChanges, func(c diff.Change) bool { return strings.Contains(c.Reason, "no consumer sets it") }) {
		t.Errorf("removing region, which no consumer sets, stays breaking: %+v %+v", res.BreakingChanges, res.PotentiallyBreakingChanges)
	}
	res = analyze(strings.Replace(string(old), region, "", 1))
	if res.Classification != "NON_BREAKING" || len(res.Portability.Lines) != 0 {
		t.Errorf("removing a field no consumer sets: %s %+v", res.Classification, res.Portability)
	}
	if res = analyze(string(old)); res.Portability != nil {
		t.Errorf("an unchanged adapter has a portability section: %+v", res.Portability)
	}
}

// TestImpactCoreChangeUnchanged: a change of the vendored core is
// classified like any offering diff: the portability section moves no
// change and rebinds nothing.
func TestImpactCoreChangeUnchanged(t *testing.T) {
	o, snap := canonicalBundle(t, testutil.CanonicalOfferingRev)
	core, err := fs.ReadFile(o.FS, "configuration/provisioning.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	newFS := testutil.Overlay(o.FS, map[string]string{"configuration/provisioning.schema.json": strings.Replace(string(core), `"maximum": 1000`, `"maximum": 100`, 1)})
	res := Analyze(context.Background(), o.Contract, o.Contract, o.FS, newFS, snap, Options{})
	plain := diff.Compare(context.Background(), o.Contract, o.Contract, o.FS, newFS)
	if res.Classification != plain.Classification.String() || len(res.Portability.Rebinds) != 0 {
		t.Errorf("classification %s, want %s; rebinds %+v", res.Classification, plain.Classification, res.Portability.Rebinds)
	}
	if plain := Analyze(context.Background(), o.Contract, o.Contract, o.FS, o.FS, snap, Options{}); plain.Classification != "NON_BREAKING" || len(plain.Portability.Lines) == 0 {
		t.Errorf("an unchanged offering = %s %+v", plain.Classification, plain.Portability)
	}
}

// TestImpactRetiredBrownfieldOffering: removing xpostgres, the offering a
// person accepted from the platform's inferred XPostgres and has since
// mapped to the interface, lists legacy, its consumer, with the canonical
// offering it moves to.
func TestImpactRetiredBrownfieldOffering(t *testing.T) {
	snap := testutil.CanonicalFleet(t)
	res := Analyze(context.Background(), nil, nil, nil, nil, snap, Options{Event: &Event{Kind: EventRemoved, Offering: "xpostgres"}})
	if res.Portability == nil || res.Portability.MovesTo != "postgresql" {
		t.Fatalf("portability = %+v", res.Portability)
	}
	i := slices.IndexFunc(res.Consumers, func(c AffectedConsumer) bool { return c.Service == "legacy" })
	if i < 0 || !strings.Contains(res.Consumers[i].Note, "moves to the canonical offering postgresql") {
		t.Fatalf("consumers = %+v", res.Consumers)
	}
	if res := Analyze(context.Background(), nil, nil, nil, nil, snap, Options{Event: &Event{Kind: EventUnavailable, Offering: "xpostgres"}}); res.Portability != nil {
		t.Errorf("an unavailable offering moves nowhere: %+v", res.Portability)
	}
}

// TestPortabilityEdges: a narrowing section keeps every change that is no
// extension field where diff put it; a producers file that is absent binds
// nothing; an offering or a consumer the view lacks has no live resource
// and no values.
func TestPortabilityEdges(t *testing.T) {
	q := fleet.NewQuery(testutil.CanonicalFleet(t))
	res := &Result{
		BreakingChanges: []diff.Change{{Path: "state.type", Classification: diff.Breaking},
			{Path: "schema.properties.instanceClass.enum", Type: diff.Added, Classification: diff.Breaking}},
		PotentiallyBreakingChanges: []diff.Change{{Path: "schema.properties.zone", Type: diff.Added, Classification: diff.PotentialBreaking}},
	}
	adapterNarrowing(q, "awsRds", res)
	if len(res.BreakingChanges) != 2 || len(res.PotentiallyBreakingChanges) != 1 || res.Classification != "BREAKING" {
		t.Errorf("breaking %+v, potential %+v, %s", res.BreakingChanges, res.PotentiallyBreakingChanges, res.Classification)
	}
	res = &Result{PotentiallyBreakingChanges: []diff.Change{{Path: "interfaces[0]", Classification: diff.PotentialBreaking}}}
	if res.reclassify(); res.Classification != "POTENTIAL_BREAKING" {
		t.Errorf("classification %s", res.Classification)
	}
	if b := bindingIn(nil); b.Adapter != "" {
		t.Errorf("no file bound %+v", b)
	}
	if liveResources(q, "nothing") != nil {
		t.Error("an offering the view lacks holds resources")
	}
	for _, c := range []fleet.ConfigurationPortability{{Consumer: fleet.EntityRef{Key: "nobody"}},
		{Consumer: fleet.EntityRef{Key: string(fleet.NewServiceKeyDomain("registry.acme.io", "orders"))}, Configuration: "cache"}} {
		if v := consumerValues(q, c); v != nil {
			t.Errorf("%+v has values %v", c, v)
		}
	}
}

// TestPortabilityText: pacto impact prints the section, a rebinding over
// live resources and a breaking line marked so; nothing for none.
func TestPortabilityText(t *testing.T) {
	p := &PortabilityImpact{Offering: "postgresql", MovesTo: "pg", Rebinds: []Rebind{{At: "adapter", To: "oci://r/a@sha256:1", Live: []fleet.ProvisioningStatus{{Phase: "Ready"}}}},
		Lines: []PortabilityLine{{Code: "EXTENSION_NOT_PORTABLE", Consumer: "orders", Configuration: "db", Breaking: true, Message: "m"}}}
	want := []string{"Portability of postgresql:", "  consumers move to the canonical offering pg", "  rebinds adapter: none -> oci://r/a@sha256:1, over 1 live resources (breaking)",
		"  [EXTENSION_NOT_PORTABLE] orders db: m (breaking)"}
	if got := p.Text(); !slices.Equal(got, want) {
		t.Errorf("text = %q", got)
	}
	if (*PortabilityImpact)(nil).Text() != nil {
		t.Error("no section printed lines")
	}
}
