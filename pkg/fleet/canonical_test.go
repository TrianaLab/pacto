package fleet_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// list answers f on q, failing the test on an error.
func list(t *testing.T, q *fleet.Query, f fleet.EntityFilter) []fleet.EntityRef {
	t.Helper()
	res, err := q.Entities(f)
	if err != nil {
		t.Fatal(err)
	}
	return res.Entities
}

// row is the row of kind and label in refs.
func row(t *testing.T, refs []fleet.EntityRef, kind fleet.EntityKind, label string) fleet.EntityRef {
	t.Helper()
	for _, r := range refs {
		if r.Kind == kind && r.Label == label {
			return r
		}
	}
	t.Fatalf("no %s %s in %+v", kind, label, refs)
	return fleet.EntityRef{}
}

// implementation is the canonical fleet's postgresql offering row's
// implementation, built from col.
func implementation(t *testing.T, q *fleet.Query) *fleet.OfferingImplementation {
	t.Helper()
	r := row(t, list(t, q, fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindOffering}}), fleet.KindOffering, "postgresql")
	if r.Implementation == nil {
		t.Fatalf("postgresql carries no implementation: %+v", r)
	}
	return r.Implementation
}

// TestFleetOfferingsListsOnlyOrganizationOfferings: an offering list holds
// the organization's offerings, never an interface or an adapter, and only
// an offering that implements an interface carries an implementation.
func TestFleetOfferingsListsOnlyOrganizationOfferings(t *testing.T) {
	q := fleet.NewQuery(testutil.CanonicalFleet(t))
	rows := list(t, q, fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindOffering}})
	var names []string
	for _, r := range rows {
		names = append(names, r.Label)
	}
	if !slices.Equal(names, []string{"cache", "postgresql", "xpostgres"}) {
		t.Fatalf("offerings = %v, want cache, postgresql and xpostgres alone", names)
	}
	if c := row(t, rows, fleet.KindOffering, "cache"); c.Implementation != nil || c.Category != "" {
		t.Errorf("cache implements no interface: %+v", c)
	}
	if p := row(t, rows, fleet.KindOffering, "postgresql"); p.Category != "database" || p.Family != "relational" {
		t.Errorf("postgresql's taxonomy is its interface's: %+v", p)
	}
}

// TestCanonicalEntityKinds: interfaces and adapters are their own entity
// kinds of one shape, listed only when asked for, each with the offerings
// that use it.
func TestCanonicalEntityKinds(t *testing.T) {
	q := fleet.NewQuery(testutil.CanonicalFleet(t))
	for _, r := range list(t, q, fleet.EntityFilter{}) {
		if r.Kind == fleet.KindInterface || r.Kind == fleet.KindAdapter {
			t.Fatalf("a kind-less list holds %s %s", r.Kind, r.Label)
		}
	}
	rows := list(t, q, fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindInterface, fleet.KindAdapter}})
	iface := row(t, rows, fleet.KindInterface, "postgresql")
	if iface.Category != "database" || iface.Family != "relational" || len(iface.Canonical.Adapters) != 2 || !slices.Equal(iface.Canonical.Offerings, []string{"postgresql"}) {
		t.Errorf("interface = %+v %+v", iface, iface.Canonical)
	}
	aws := row(t, rows, fleet.KindAdapter, "postgresql-aws-rds")
	if c := aws.Canonical; c.Adapter != "awsRds" || c.Interface != "postgresql" || c.Implements != testutil.CanonicalInterfaceRef ||
		c.Target != "catalog.pacto.trianalab.io/v1 PostgreSQL" || !slices.Equal(c.Offerings, []string{"postgresql"}) || aws.Category != "database" {
		t.Errorf("adapter = %+v %+v", aws, c)
	}
	// cold test W8: an adapter's row says what an instance costs, as its producers file declares (an undeclared cost is
	// unknown, never free)
	if c := aws.Canonical.Cost; c == nil || (c.Runs == "" && c.FreeTier != "unknown") {
		t.Errorf("adapter cost = %+v", c)
	}
	if reflect.TypeOf(iface.Canonical) != reflect.TypeOf(aws.Canonical) {
		t.Error("the two kinds answer different shapes")
	}
}

// TestCanonicalEntityDetail: a detail of an interface or an adapter answers
// its row, and neither kind answers for the other.
func TestCanonicalEntityDetail(t *testing.T) {
	q := fleet.NewQuery(testutil.CanonicalFleet(t))
	rows := list(t, q, fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindInterface, fleet.KindAdapter}})
	iface := row(t, rows, fleet.KindInterface, "postgresql")
	aws := row(t, rows, fleet.KindAdapter, "postgresql-aws-rds")
	for _, r := range []fleet.EntityRef{iface, aws} {
		d, err := q.EntityDetail(r.Kind, r.Key)
		if err != nil || !reflect.DeepEqual(d.Entity, r) {
			t.Errorf("%s detail = %+v, %v; want its row %+v", r.Kind, d, err, r)
		}
	}
	nf := new(fleet.NotFoundError)
	if _, err := q.EntityDetail(fleet.KindAdapter, iface.Key); !errors.As(err, &nf) {
		t.Errorf("an interface asked for as an adapter: %v", err)
	}
	if _, err := q.EntityDetail(fleet.KindInterface, "nobody"); !errors.As(err, &nf) {
		t.Errorf("an unknown interface: %v", err)
	}
}

// TestOfferingImplementation: the offering names its interface, every
// adapter its producers file binds per environment and class and the
// platform's existing composites.
func TestOfferingImplementation(t *testing.T) {
	q := fleet.NewQuery(testutil.CanonicalFleet(t))
	im := implementation(t, q)
	if i := im.Interface; !i.Read || i.Name != "postgresql" || i.Version != "1.0.0" || i.Category != "database" {
		t.Errorf("interface = %+v", i)
	}
	type bound struct{ env, class, at, adapter, state string }
	var got []bound
	for _, a := range im.Adapters {
		got = append(got, bound{a.Environment, a.Class, a.At, a.Adapter, a.Conformance.State})
	}
	want := []bound{
		{"", "", "adapter", "awsRds", fleet.ConformanceConformant},
		{"", "large", "adapterByClass.large", "awsRds", fleet.ConformanceConformant},
		{"dev", "", "adapters.dev.ref", "", fleet.ConformanceUnknown},
		{"production", "small", "adapters.production.classes.small", "awsRds", fleet.ConformanceConformant},
		{"staging", "", "adapters.staging.ref", "acmeXpostgres", fleet.ConformanceUnknown},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("adapters = %+v\nwant %+v", got, want)
	}
	if im.Resources.Total != 1 || im.Resources.Items[0].Name != "ledger-db" {
		t.Errorf("resources = %+v", im.Resources)
	}
}

// TestOfferingImplementationJoinsXRs: the XRs of the platform's XRD that an
// adapter targets are the offering's resources, beside a managed resource of
// the same type and never twice when both read one; another type is not.
func TestOfferingImplementationJoinsXRs(t *testing.T) {
	col := testutil.CanonicalCollection(t)
	col.OfferingResources = []fleet.RawOfferingResource{
		{Offering: "xpostgres", Type: "platform.acme.io/XPostgres", Namespace: "team-shop", Name: "orders-db", Ready: "True"},
		{Offering: "xpostgres", Type: "platform.acme.io/XPostgres", Namespace: "finance", Name: "ledger-db"},
		{Offering: "xcache", Type: "platform.acme.io/XCache", Namespace: "team-shop", Name: "orders-cache"},
	}
	res := implementation(t, fleet.NewQuery(testutil.BuildCanonical(t, col))).Resources
	var got []string
	for _, r := range res.Items {
		got = append(got, r.Namespace+"/"+r.Name)
	}
	if want := []string{"finance/ledger-db", "team-shop/orders-db"}; res.Total != 2 || !slices.Equal(got, want) {
		t.Fatalf("resources = %+v, want %v", res, want)
	}
	r := res.Items[1]
	if r.Source != "crossplane" || r.Type != "platform.acme.io/XPostgres" || r.Provenance != fleet.ProvenanceInferred {
		t.Errorf("the joined XR = %+v", r)
	}
}

// TestOfferingImplementationConformance: each bound adapter carries the
// conformance its proofs earn.
func TestOfferingImplementationConformance(t *testing.T) {
	im := implementation(t, fleet.NewQuery(testutil.CanonicalFleet(t)))
	aws, acme := im.Adapters[0].Conformance, im.Adapters[4].Conformance
	if aws.Guarantees[0].Status != "verified" || aws.SelfAttested || aws.Brownfield || !slices.Contains(aws.Serves, "medium") {
		t.Errorf("awsRds conformance = %+v", aws)
	}
	if acme.Reason != "no source read its conformance proofs" || slices.Contains(acme.Serves, "medium") || acme.Guarantees[0].Status != adapterkit.GuaranteeAttested {
		t.Errorf("acmeXpostgres conformance = %+v", acme)
	}
	if !strings.Contains(im.Adapters[2].Conformance.Reason, "holds no revision of the adapter") {
		t.Errorf("an adapter not in view = %+v", im.Adapters[2].Conformance)
	}
}

// TestOfferingImplementationPortability: every consumer configuration's
// portability, an interface reference resolved per environment through the
// platform map.
func TestOfferingImplementationPortability(t *testing.T) {
	p := implementation(t, fleet.NewQuery(testutil.CanonicalFleet(t))).Portability
	if p.Portable != 2 || p.NonPortable != 1 || len(p.Items) != 3 {
		t.Fatalf("portability = %+v", p)
	}
	billing, orders, payments := p.Items[0], p.Items[1], p.Items[2]
	if billing.Via != fleet.ViaInterface || !billing.Portable || !slices.Equal(billing.Environments, []string{"staging"}) {
		t.Errorf("billing = %+v", billing)
	}
	if payments.Via != fleet.ViaInterface || !slices.Equal(payments.Environments, []string{"staging", "production"}) {
		t.Errorf("payments resolves where the map serves the interface by the offering, never dev or qa: %+v", payments)
	}
	var codes []string
	for _, r := range orders.Reasons {
		codes = append(codes, r.Code)
	}
	if orders.Via != fleet.ViaOffering || orders.Portable || !slices.Equal(orders.Adapters, []string{"awsRds"}) ||
		!slices.Equal(codes, []string{"OFFERING_NOT_PORTABLE", "EXTENSION_NOT_PORTABLE", "EXTENSION_NOT_PORTABLE", "ADAPTER_PARTIAL_COVERAGE"}) ||
		!strings.Contains(orders.Reasons[2].Message, "awsRds.readerHost") {
		t.Errorf("orders = %+v", orders)
	}
}

// TestOfferingImplementationLookups: the detail, the per-offering lookups
// and the adapter binding answer the same implementation as the row.
func TestOfferingImplementationLookups(t *testing.T) {
	q := fleet.NewQuery(testutil.CanonicalFleet(t))
	im := implementation(t, q)
	p := im.Portability
	d, err := q.EntityDetail(fleet.KindOffering, "postgresql")
	if err != nil || !reflect.DeepEqual(d.Entity.Implementation, im) {
		t.Errorf("the detail answers another implementation than the row: %v", err)
	}
	if !reflect.DeepEqual(q.OfferingImplementation("postgresql"), im) || q.OfferingImplementation("cache") != nil {
		t.Error("OfferingImplementation differs from the row")
	}
	if all := q.OfferingConsumers("postgresql"); !reflect.DeepEqual(all, p.Items) || q.OfferingConsumers("cache") != nil {
		t.Errorf("OfferingConsumers = %+v", all)
	}
	if ad, ok := q.BoundAdapter(testutil.CanonicalAcmeRef); !ok || ad.Key != "acmeXpostgres" {
		t.Errorf("BoundAdapter = %+v %v", ad, ok)
	}
	if _, ok := q.BoundAdapter(testutil.CanonicalMissingRef); ok {
		t.Error("an adapter no revision holds read")
	}
	if _, ok := q.BoundAdapter(testutil.CanonicalOfferingRef); ok {
		t.Error("an offering read as an adapter")
	}
	if got := q.MovesTo("xpostgres"); got != "postgresql" {
		t.Errorf("xpostgres's consumers move to %q, want postgresql", got)
	}
	if got := q.MovesTo("cache"); got != "" {
		t.Errorf("cache was accepted from no inferred offering, yet moves to %q", got)
	}
}

// TestAdapterConformanceStates: the static leg refuses an adapter whose
// target is another interface's; proofs that do not hold, that cannot be
// read or that only the adapter's publisher attests say so; a brownfield
// proof is marked; no interface in view leaves every adapter unknown.
func TestAdapterConformanceStates(t *testing.T) {
	awsState := func(edit func(p *adapterkit.Proofs)) fleet.AdapterConformance {
		col := testutil.CanonicalCollection(t)
		edit(col.Revisions[testutil.CanonicalAwsRdsRev].Provenance.Conformance)
		return implementation(t, fleet.NewQuery(testutil.BuildCanonical(t, col))).Adapters[0].Conformance
	}
	if c := awsState(func(p *adapterkit.Proofs) { p.Proofs[0].Attests = false }); c.State != fleet.ConformanceNotConformant || !strings.Contains(c.Reason, "not trusted to attest") {
		t.Errorf("an untrusted attester = %+v", c)
	}
	if c := awsState(func(p *adapterkit.Proofs) { p.Err = "the registry is down" }); c.State != fleet.ConformanceUnknown || !strings.Contains(c.Reason, "the registry is down") {
		t.Errorf("unread proofs = %+v", c)
	}
	if c := awsState(func(p *adapterkit.Proofs) { p.Publisher = p.Proofs[0].Signer }); c.State != fleet.ConformanceConformant || !c.SelfAttested {
		t.Errorf("a self-attested proof = %+v", c)
	}
	if c := awsState(func(p *adapterkit.Proofs) {
		p.Proofs[0].Proof.Brownfield = &adapterkit.Brownfield{XRD: "x", Cluster: "c"}
	}); c.State != fleet.ConformanceUnknown || !c.Brownfield {
		t.Errorf("a brownfield proof with no cluster read = %+v", c)
	}
}

// TestAdapterConformanceBrownfieldDrift: the cluster's XRD and Compositions
// as a source reads them now, against the ones the proof was taken on; the
// proofs' own cluster read wins over the fleet's.
func TestAdapterConformanceBrownfieldDrift(t *testing.T) {
	xrd := map[string]any{"spec": map[string]any{"group": "catalog.pacto.trianalab.io"}}
	comps := map[string]map[string]any{"pg-small": {"spec": map[string]any{"mode": "Pipeline"}}}
	proven := adapterkit.BrownfieldOf("uid-a", xrd, comps)
	drift := func(now adapterkit.Brownfield) fleet.AdapterConformance {
		col := testutil.CanonicalCollection(t)
		col.Revisions[testutil.CanonicalAwsRdsRev].Provenance.Conformance.Proofs[0].Proof.Brownfield = &proven
		col.Brownfield = []fleet.BrownfieldTarget{{Target: "catalog.pacto.trianalab.io/PostgreSQL", Brownfield: now}}
		return implementation(t, fleet.NewQuery(testutil.BuildCanonical(t, col))).Adapters[0].Conformance
	}
	if c := drift(proven); c.State != fleet.ConformanceConformant || !c.Brownfield {
		t.Errorf("no drift = %+v", c)
	}
	comps["pg-small"]["spec"] = map[string]any{"mode": "Resources"}
	if c := drift(adapterkit.BrownfieldOf("uid-a", xrd, comps)); c.State != fleet.ConformanceNotConformant || !strings.Contains(c.Reason, "the Composition pg-small changed") {
		t.Errorf("a changed Composition = %+v", c)
	}
	if c := drift(adapterkit.BrownfieldOf("uid-b", xrd, comps)); c.State != fleet.ConformanceUnknown {
		t.Errorf("the target read on another cluster only = %+v", c)
	}
	// Proofs that carry their own cluster read keep it over the fleet's.
	col := testutil.CanonicalCollection(t)
	conf := col.Revisions[testutil.CanonicalAwsRdsRev].Provenance.Conformance
	conf.Proofs[0].Proof.Brownfield, conf.Cluster = &proven, &proven
	col.Brownfield = []fleet.BrownfieldTarget{{Target: "catalog.pacto.trianalab.io/PostgreSQL", Brownfield: adapterkit.BrownfieldOf("uid-a", xrd, comps)}}
	if c := implementation(t, fleet.NewQuery(testutil.BuildCanonical(t, col))).Adapters[0].Conformance; c.State != fleet.ConformanceConformant {
		t.Errorf("the proofs' own cluster read = %+v", c)
	}
}

// TestBrownfieldTargets: the targets a cluster was read in key by target.
func TestBrownfieldTargets(t *testing.T) {
	a, b := adapterkit.Brownfield{XRD: "x1", Cluster: "c"}, adapterkit.Brownfield{XRD: "x2", Cluster: "c"}
	got := fleet.BrownfieldTargets([]fleet.BrownfieldTarget{{Target: "g/A", Brownfield: a}, {Target: "g/B", Brownfield: b}})
	if len(got) != 2 || got["g/A"].XRD != "x1" || got["g/B"].XRD != "x2" {
		t.Fatalf("%+v", got)
	}
	if got := fleet.BrownfieldTargets(nil); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
}

// TestAdapterConformanceTargetAndInterface: an adapter of another target is
// refused, and with no interface in view every adapter is unknown.
func TestAdapterConformanceTargetAndInterface(t *testing.T) {
	col := testutil.CanonicalCollection(t)
	acme := col.Revisions[testutil.CanonicalAcmeRev].Bundle
	acme.FS = testutil.Overlay(acme.FS, map[string]string{"producers.yaml": "target: {apiVersion: other.acme.io/v1, kind: Other}\nclasses: {small: x}\n"})
	if c := implementation(t, fleet.NewQuery(testutil.BuildCanonical(t, col))).Adapters[4].Conformance; c.State != fleet.ConformanceNotConformant {
		t.Errorf("an adapter of another target = %+v", c)
	}

	col = testutil.CanonicalCollection(t)
	col.Revisions = slices.Delete(col.Revisions, testutil.CanonicalInterfaceRev, testutil.CanonicalInterfaceRev+1)
	im := implementation(t, fleet.NewQuery(testutil.BuildCanonical(t, col)))
	if im.Interface.Read || !strings.Contains(im.Adapters[0].Conformance.Reason, "holds no revision of the interface") {
		t.Errorf("no interface in view = %+v", im)
	}
}

// TestImplementationWithoutPlatformMapOrProducers: with no platform map no
// interface reference resolves to the offering, and a producers file that
// does not read leaves the adapters unknown, said so.
func TestImplementationWithoutPlatformMapOrProducers(t *testing.T) {
	col := testutil.CanonicalCollection(t)
	col.PlatformMap = nil
	o := col.Revisions[testutil.CanonicalOfferingRev].Bundle
	o.FS = testutil.Overlay(o.FS, map[string]string{"producers.yaml": "adapter: " + testutil.CanonicalAwsRdsRef + "\n"})
	q := fleet.NewQuery(testutil.BuildCanonical(t, col))
	if p := implementation(t, q).Portability; len(p.Items) != 1 || p.Items[0].Via != fleet.ViaOffering {
		t.Errorf("with no platform map only the offering reference counts: %+v", p)
	}
	if acme := row(t, list(t, q, fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindAdapter}}), fleet.KindAdapter, "acme-xpostgres"); len(acme.Canonical.Offerings) != 0 {
		t.Errorf("an adapter no offering binds: %+v", acme.Canonical)
	}
	col = testutil.CanonicalCollection(t)
	o = col.Revisions[testutil.CanonicalOfferingRev].Bundle
	o.FS = testutil.Overlay(o.FS, map[string]string{"producers.yaml": "adapter: [not, a, ref]\n"})
	q = fleet.NewQuery(testutil.BuildCanonical(t, col))
	im := implementation(t, q)
	if im.Unread == "" || len(im.Adapters) != 0 {
		t.Errorf("an unread producers file = %+v", im)
	}
	if aws := row(t, list(t, q, fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindAdapter}}), fleet.KindAdapter, "postgresql-aws-rds"); len(aws.Canonical.Offerings) != 0 {
		t.Errorf("an offering whose producers file does not read binds no adapter: %+v", aws.Canonical)
	}
}

// TestImplementationValuesAndAccounts: each binding carries the platform
// values set beside it and the implementation the cloud accounts its
// claims may reach (builder round 10 B6, B7), so the binding editor starts
// from what is set.
func TestImplementationValuesAndAccounts(t *testing.T) {
	col := testutil.CanonicalCollection(t)
	o := col.Revisions[testutil.CanonicalOfferingRev].Bundle
	o.FS = testutil.Overlay(o.FS, map[string]string{"producers.yaml": "adapter: " + testutil.CanonicalAwsRdsRef + "\nadapterValues: {region: eu-west-1}\n" +
		"adapters:\n  prod:\n    ref: " + testutil.CanonicalAwsRdsRef + "\n    values: {region: us-east-1}\nallowedAccounts: ['123456789012']\n"})
	im := implementation(t, fleet.NewQuery(testutil.BuildCanonical(t, col)))
	if !slices.Equal(im.AllowedAccounts, []string{"123456789012"}) || len(im.Adapters) != 2 ||
		im.Adapters[0].Values["region"] != "eu-west-1" || im.Adapters[1].Values["region"] != "us-east-1" || im.Adapters[0].Version == "" {
		t.Fatalf("%+v", im)
	}
}

// TestTaxonomyFilter: category and family keep the interfaces, adapters and
// implementing offerings so classified, list those three kinds when no
// kind is asked, apply to no other kind and take only the schema's values.
func TestTaxonomyFilter(t *testing.T) {
	q := fleet.NewQuery(testutil.CanonicalFleet(t))
	f := fleet.EntityFilter{Category: "database"}
	f.Kinds = fleet.ListKinds("", f)
	if got := list(t, q, f); len(got) != 4 {
		t.Errorf("category database = %+v, want the offering, the interface and two adapters", got)
	}
	f = fleet.EntityFilter{Family: "queue", Kinds: fleet.ListKinds("", fleet.EntityFilter{Family: "queue"})}
	if got := list(t, q, f); len(got) != 0 {
		t.Errorf("family queue = %+v", got)
	}
	if got := list(t, q, fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindOffering}, Family: "relational"}); len(got) != 1 || got[0].Label != "postgresql" {
		t.Errorf("family relational offerings = %+v", got)
	}
	inv := new(fleet.InvalidQueryError)
	for _, bad := range []fleet.EntityFilter{
		{Kinds: []fleet.EntityKind{fleet.KindOffering}, Category: "databases"},
		{Kinds: []fleet.EntityKind{fleet.KindOffering}, Family: "relationals"},
		{Kinds: []fleet.EntityKind{fleet.KindService}, Category: "database"},
	} {
		if _, err := q.Entities(bad); !errors.As(err, &inv) {
			t.Errorf("%+v: %v", bad, err)
		}
	}
	if !strings.Contains(fleet.TaxonomyText(), "database (relational, document, keyValue, wideColumn, graph, timeSeries)") {
		t.Errorf("TaxonomyText = %s", fleet.TaxonomyText())
	}
}

// TestCanonicalNeverServiceRows walks every listing the fleet answers:
// each entity kind, search, the overview, attention, status and the map.
// No interface or adapter is a service row there, and none counts in a
// service tally: Build classifies them once, as their own kinds.
func TestCanonicalNeverServiceRows(t *testing.T) {
	q := fleet.NewQuery(testutil.CanonicalFleet(t))
	canonical := list(t, q, fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindInterface, fleet.KindAdapter}})
	if len(canonical) != 3 {
		t.Fatalf("canonical rows = %+v", canonical)
	}
	answers := map[string]any{}
	for _, k := range fleet.EntityKinds() {
		if kind := fleet.EntityKind(k); kind != fleet.KindInterface && kind != fleet.KindAdapter {
			answers["entities "+k] = list(t, q, fleet.EntityFilter{Kinds: []fleet.EntityKind{kind}, Limit: fleet.MaxEntityLimit})
		}
	}
	answers["entities"] = list(t, q, fleet.EntityFilter{})
	search, err := q.Search(fleet.SearchFilter{})
	answers["search"] = search
	ov := q.Overview()
	answers["overview"] = ov
	att, err2 := q.Attention(fleet.AttentionFilter{})
	answers["attention"] = att
	answers["status"] = q.Status(fleet.StatusQuery{})
	m, err3 := q.Map(fleet.MapQuery{})
	answers["map"] = m
	owner, err4 := q.EntityDetail(fleet.KindOwner, "team:platform")
	answers["owner detail"] = owner
	if err := errors.Join(err, err2, err3, err4); err != nil {
		t.Fatal(err)
	}
	for name, a := range answers {
		data, _ := json.Marshal(a)
		for _, c := range canonical {
			if strings.Contains(string(data), `"`+c.Key+`"`) {
				t.Errorf("%s names %s %s", name, c.Kind, c.Label)
			}
		}
	}
	owners := list(t, q, fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindOwner}})
	if p := row(t, owners, fleet.KindOwner, "platform"); p.Services != 3 {
		t.Errorf("team platform owns %d services, want its three offerings alone", p.Services)
	}
	declared, _ := q.EntityKeys(fleet.ServicesFilter(fleet.EntityFilter{}, fleet.DeclarationDeclared))
	inferred, _ := q.EntityKeys(fleet.ServicesFilter(fleet.EntityFilter{}, fleet.DeclarationInferred))
	if search.Total != len(declared)+ov.Summary.GoldenPaths+len(inferred) {
		t.Errorf("search %d services, overview %+v", search.Total, ov.Summary)
	}
}

// TestPortabilityKeysUnread: a workload that reads a managed resource's
// connection Secret whole leaves the adapter-prefixed keys it uses
// unknown, said so on its configuration; one that reads another Secret
// whole says nothing.
func TestPortabilityKeysUnread(t *testing.T) {
	read := func(connection string) fleet.ConfigurationPortability {
		col := testutil.CanonicalCollection(t)
		col.ManagedResources[0].ConnectionSecrets = []string{connection}
		col.SecretRefs = append(col.SecretRefs, fleet.RawSecretRef{Namespace: "shop", Kind: "Deployment", Name: "orders", Secret: "orders-db", Key: "*"})
		for _, c := range implementation(t, fleet.NewQuery(testutil.BuildCanonical(t, col))).Portability.Items {
			if c.Consumer.Label == "orders" {
				return c
			}
		}
		t.Fatal("no orders")
		return fleet.ConfigurationPortability{}
	}
	if c := read("shop/orders-db"); !strings.Contains(c.KeysUnread, "shop/orders-db") {
		t.Errorf("a whole connection Secret read = %+v", c)
	}
	if c := read("finance/ledger-db"); c.KeysUnread != "" {
		t.Errorf("another Secret read whole = %+v", c)
	}
}

// TestObservedNameSkipsTheInterface: telemetry naming postgresql names the
// offering, never the interface of the same name it implements, which runs
// nowhere.
func TestObservedNameSkipsTheInterface(t *testing.T) {
	snap := testutil.CanonicalFleet(t)
	k, res := snap.ObservedNameResolver()("postgresql")
	if res != fleet.ObservedResolved || snap.Services[k].Offering != "postgresql" {
		t.Fatalf("postgresql resolves to %q (%v), want the offering", k, res)
	}
}
