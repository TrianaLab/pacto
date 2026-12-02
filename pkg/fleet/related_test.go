package fleet

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v4/pkg/contract"
)

const relSigner = "https://github.com/acme/pay/.github/workflows/release.yml@refs/heads/main"

// relFleet: pay (owner team-pay, domain payments) publishes 1.0.0, running in
// production, and 2.0.0, running nowhere, which adds a dependency on ledger. shop accepts >=1.0.0, cart ^3.0.0,
// and extra more consumers accept ^1.0.0.
func relFleet(t *testing.T, extra int) *Query {
	t.Helper()
	signed := &BundleProvenance{Signature: BundleSignature{Status: SignatureVerified, Signer: relSigner, Bundles: 1}, Source: "oci"}
	pay := func(v string, deps ...contract.Dependency) *contract.Contract {
		return &contract.Contract{PactoVersion: "2.0", Service: contract.Service{Name: "pay", Version: v, Domain: "payments", Owner: contract.Owner{Team: "team-pay"}}, Dependencies: deps, Readiness: readyContract()}
	}
	consumer := func(name, rng string) *contract.Contract {
		return &contract.Contract{PactoVersion: "2.0", Service: contract.Service{Name: name, Version: "1.0.0", Owner: contract.Owner{Team: "team-" + name}},
			Dependencies: []contract.Dependency{{Name: "pay", Ref: "oci://x/pay", Required: true, Compatibility: rng}}, Readiness: readyContract()}
	}
	col := &Collection{
		Revisions: []RawRevision{
			{Bundle: &contract.Bundle{Contract: pay("1.0.0"), FS: fstest.MapFS{}}, Digest: "sha256:pay1", Provenance: signed},
			{Bundle: &contract.Bundle{Contract: pay("2.0.0", contract.Dependency{Name: "ledger", Ref: "oci://x/ledger"}), FS: fstest.MapFS{}}, Digest: "sha256:pay2", Provenance: signed},
			{Bundle: &contract.Bundle{Contract: consumer("shop", ">=1.0.0"), FS: fstest.MapFS{}}, Digest: "sha256:shop"},
			{Bundle: &contract.Bundle{Contract: consumer("cart", "^3.0.0"), FS: fstest.MapFS{}}, Digest: "sha256:cart"},
		},
		Targets: []RawTarget{
			{Scope: "prod", Kind: "k8s", Name: "pay", Service: "pay", Digest: "sha256:pay1", Compliance: StatusCompliant,
				EvidenceAt: ptrTime(fixedNow().Add(-1)), Labels: map[string]string{TargetEnvironmentLabel: "production"}},
		},
	}
	for i := range extra {
		name := fmt.Sprintf("c%02d", i)
		col.Revisions = append(col.Revisions, RawRevision{Bundle: &contract.Bundle{Contract: consumer(name, "^1.0.0"), FS: fstest.MapFS{}}, Digest: "sha256:" + name})
	}
	snap, err := Build(context.Background(), BuildOptions{Now: fixedNow}, NewMemorySource("oci", "oci", col))
	if err != nil {
		t.Fatal(err)
	}
	return NewQuery(snap)
}

func related(t *testing.T, q *Query, rq RelatedQuery) *Related {
	t.Helper()
	r, err := q.Related(rq)
	if err != nil {
		t.Fatalf("Related(%+v): %v", rq, err)
	}
	return r
}

func itemKeys(l RelatedList) []string {
	var out []string
	for _, it := range l.Items {
		out = append(out, it.Entity.Key)
	}
	return out
}

func itemByKey(t *testing.T, l RelatedList, key string) RelatedItem {
	t.Helper()
	for _, it := range l.Items {
		if it.Entity.Key == key {
			return it
		}
	}
	t.Fatalf("no item %q in %v", key, itemKeys(l))
	return RelatedItem{}
}

func TestRelatedServiceLists(t *testing.T) {
	q := relFleet(t, 0)
	r := related(t, q, RelatedQuery{Kind: KindService, Key: "pay"})
	if r.Owner == nil || r.Owner.Key != "team:team-pay" || r.Domain == nil || r.Domain.Key != "payments" || r.Entity.Key != "pay" {
		t.Fatalf("owner %+v domain %+v entity %+v", r.Owner, r.Domain, r.Entity)
	}
	got := slices.Sorted(func(yield func(string) bool) {
		for k := range r.Lists {
			yield(k)
		}
	})
	if want := slices.Sorted(slices.Values(RelatedLists(KindService))); !slices.Equal(got, want) || len(got) != 7 {
		t.Fatalf("lists = %v, want %v", got, want)
	}
	if k := itemKeys(r.Lists[RelatedConsumers]); !slices.Equal(k, []string{"cart", "shop"}) {
		t.Errorf("consumers = %v", k)
	}
	env := r.Lists[RelatedEnvironments].Items
	if len(env) != 1 || string(env[0].Entity.Kind)+"/"+env[0].Entity.Key != "environment/production" || env[0].Note != "runs pay 1.0.0 on 1 targets" || env[0].ObservedAt == nil || env[0].Provenance != ProvenanceObserved {
		t.Errorf("environments = %+v", env)
	}
}

func TestRelatedServiceListItems(t *testing.T) {
	q := relFleet(t, 0)
	r := related(t, q, RelatedQuery{Kind: KindService, Key: "pay"})
	if p := r.Lists[RelatedPendingChanges].Items; len(p) != 1 || p[0].Entity.Version != "2.0.0" {
		t.Errorf("pending = %+v", p)
	}
	if s := itemKeys(r.Lists[RelatedSources]); !slices.Equal(s, []string{"oci"}) {
		t.Errorf("sources = %v", s)
	}
	if l := r.Lists[RelatedConsumers]; l.Completeness != CompletenessComplete || strings.Contains(l.Note, "unknown") {
		t.Errorf("a complete snapshot's list = %+v", l)
	}
	if a := r.Lists[RelatedAttention]; a.Total == 0 || a.Items[0].Drill == nil || a.Items[0].Code == "" {
		t.Errorf("attention = %+v", a)
	}
	if shop := related(t, q, RelatedQuery{Kind: KindService, Key: "shop"}); itemKeys(shop.Lists[RelatedDependencies])[0] != "pay" {
		t.Errorf("shop dependencies = %+v", shop.Lists[RelatedDependencies])
	}
	if _, err := q.Related(RelatedQuery{Kind: KindService, Key: "nobody"}); err == nil {
		t.Error("an unknown service must error")
	}
}

func TestRelatedConsumersCarryRangeStatus(t *testing.T) {
	r := related(t, relFleet(t, 0), RelatedQuery{Kind: KindService, Key: "pay"})
	l := r.Lists[RelatedConsumers]
	shop, cart := itemByKey(t, l, "shop"), itemByKey(t, l, "cart")
	if shop.Range == nil || shop.Range.Status != RangeSatisfied || shop.Range.Compatibility != ">=1.0.0" || shop.Range.Version == "" || shop.Provenance != ProvenanceDeclared {
		t.Errorf("shop = %+v %+v", shop, shop.Range)
	}
	if cart.Range == nil || cart.Range.Status != RangeUnsatisfied {
		t.Errorf("cart = %+v", cart.Range)
	}
}

func TestRelatedConsumersObservedCaller(t *testing.T) {
	r := related(t, productFleet(t), RelatedQuery{Kind: KindService, Key: "alpha"})
	beta := itemByKey(t, r.Lists[RelatedConsumers], "beta")
	if beta.Provenance != ProvenanceObserved || beta.Range != nil {
		t.Errorf("an observed caller = %+v", beta)
	}
}

func TestRelatedDependenciesInferredProviderUnverified(t *testing.T) {
	q := ledgerFleet(t, "^9.0.0", []string{"9.0.0"}, map[string]bool{"9.0.0": true})
	r := related(t, q, RelatedQuery{Kind: KindService, Key: "billing"})
	deps := r.Lists[RelatedDependencies]
	if len(deps.Items) != 1 {
		t.Fatalf("dependencies = %+v", deps)
	}
	if rg := deps.Items[0].Range; rg == nil || rg.Status != RangeUnknown || rg.Reason != RangeReasonInferredProvider {
		t.Errorf("an inferred provider's range = %+v, want unknown with INFERRED_PROVIDER", rg)
	}
}

func TestRelatedPendingChanges(t *testing.T) {
	q := relFleet(t, 0)
	r := related(t, q, RelatedQuery{Kind: KindService, Key: "pay"})
	p := r.Lists[RelatedPendingChanges].Items
	if len(p) != 1 || p[0].Drill == nil || p[0].Note != "newer than pay 1.0.0" {
		t.Fatalf("pending = %+v", p)
	}
	out := p[0].Drill.Out
	if out.From != "pay@sha256:pay1" || out.To != "pay@sha256:pay2" || out.Event != "" || out.Total != 2 || len(out.Consumers) != 2 {
		t.Errorf("drill out = %+v", out)
	}
	// Nothing runs: nothing is pending.
	if r := related(t, q, RelatedQuery{Kind: KindService, Key: "shop"}); len(r.Lists[RelatedPendingChanges].Items) != 0 {
		t.Errorf("shop pending = %+v", r.Lists[RelatedPendingChanges])
	}
}

func TestRelatedSummaryFiveItems(t *testing.T) {
	r := related(t, relFleet(t, 5), RelatedQuery{Kind: KindService, Key: "pay"})
	l := r.Lists[RelatedConsumers]
	if len(l.Items) != RelatedSummaryItems || l.Total != 7 || !l.Truncated || l.NextOffset != RelatedSummaryItems {
		t.Errorf("summary consumers = total %d items %d truncated %v next %d", l.Total, len(l.Items), l.Truncated, l.NextOffset)
	}
}

func TestRelatedListPaging(t *testing.T) {
	q := relFleet(t, 5)
	r := related(t, q, RelatedQuery{Kind: KindService, Key: "pay", List: RelatedConsumers, Offset: 5, Limit: 5})
	l := r.Lists[RelatedConsumers]
	if len(r.Lists) != 1 || len(l.Items) != 2 || l.NextOffset != 0 || l.Truncated || l.Total != 7 {
		t.Errorf("second page = %d lists, %+v", len(r.Lists), l)
	}
	first := related(t, q, RelatedQuery{Kind: KindService, Key: "pay", List: RelatedConsumers, Limit: 5})
	if k := append(itemKeys(first.Lists[RelatedConsumers]), itemKeys(l)...); !slices.IsSorted(k) || len(k) != 7 {
		t.Errorf("pages = %v, want every consumer once in order", k)
	}
	full := related(t, q, RelatedQuery{Kind: KindService, Key: "pay", Full: true, Limit: 3, Offset: 4})
	if c := full.Lists[RelatedConsumers]; len(full.Lists) != 7 || len(c.Items) != 3 || c.Items[0].Entity.Key != "c00" {
		t.Errorf("full = %+v", c)
	}
	if d := related(t, q, RelatedQuery{Kind: KindService, Key: "pay", Full: true}); len(d.Lists[RelatedConsumers].Items) != 7 {
		t.Errorf("full default page = %+v", d.Lists[RelatedConsumers])
	}
	for _, bad := range []RelatedQuery{
		{Kind: KindService, Key: "pay", List: "users"},
		{Kind: KindService, Key: "pay", Offset: -1},
		{Kind: KindService, Key: "pay", Full: true, Limit: 501},
	} {
		var iq *InvalidQueryError
		if _, err := q.Related(bad); !errors.As(err, &iq) {
			t.Errorf("Related(%+v) = %v, want an InvalidQueryError", bad, err)
		}
	}
}

func TestRelatedHiddenCounted(t *testing.T) {
	_, r, _, _ := restrictShop(t)
	got := related(t, r, RelatedQuery{Kind: KindService, Key: "web"})
	c := got.Lists[RelatedConsumers]
	if c.Hidden != 2 || slices.Contains(itemKeys(c), "api") {
		t.Errorf("consumers = %+v, want 2 hidden and api never named", c)
	}
	if d := got.Lists[RelatedDependencies]; d.Hidden != 1 || slices.Contains(itemKeys(d), "api") {
		t.Errorf("dependencies = %+v", d)
	}
	raw, _ := json.Marshal(got)
	if strings.Contains(string(raw), `"api"`) {
		t.Errorf("the restricted answer names api: %s", raw)
	}
}

func TestRelatedPartialMeansUnknown(t *testing.T) {
	r := related(t, productFleet(t), RelatedQuery{Kind: KindService, Key: "alpha"})
	if r.Meta.Completeness != CompletenessPartial {
		t.Fatalf("fixture must be partial, got %s", r.Meta.Completeness)
	}
	for name, l := range r.Lists {
		if l.Completeness != CompletenessPartial || !strings.Contains(l.Note, "unknown") {
			t.Errorf("%s = %s %q, want partial and unknown", name, l.Completeness, l.Note)
		}
	}
	if n := r.Lists[RelatedDependencies].Note; !strings.Contains(n, "1 declared dependencies resolve to no service") {
		t.Errorf("unresolved note = %q", n)
	}
}

func TestDrillInNamesRevisionOrigin(t *testing.T) {
	r := related(t, relFleet(t, 0), RelatedQuery{Kind: KindService, Key: "pay"})
	in := r.Lists[RelatedPendingChanges].Items[0].Drill.In
	if in.Revision == nil || in.Revision.Key != "pay@sha256:pay2" || in.Publisher != relSigner || in.Signature != SignatureVerified {
		t.Errorf("origin = %+v", in)
	}
	if in.Change == nil || in.Change.Revision.Key != "pay@sha256:pay2" {
		t.Errorf("origin change = %+v", in.Change)
	}
	// An unsigned revision's signature is unknown; a key no revision has cites nothing.
	c := &serviceCtx{detail: &ServiceDetailData{}}
	q := productFleet(t)
	if o := c.revisionOrigin(q, revKeyOf(t, q, "alpha")); o.Signature != SignatureUnknown || o.Publisher != "" {
		t.Errorf("unsigned origin = %+v", o)
	}
	if o := c.revisionOrigin(q, "nope"); o.Revision != nil {
		t.Errorf("missing revision origin = %+v", o)
	}
}

func TestDrillInNamesEvidenceSource(t *testing.T) {
	r := related(t, productFleet(t), RelatedQuery{Kind: KindService, Key: "beta"})
	var found bool
	for _, it := range r.Lists[RelatedAttention].Items {
		if it.Entity.Kind == KindTarget && it.Code == "NON_COMPLIANT" {
			found = true
			if it.Drill.In.Source != "local" || it.Drill.In.ObservedAt == nil {
				t.Errorf("evidence origin = %+v", it.Drill.In)
			}
			if it.Drill.Out.Event != ImpactEventUnavailable {
				t.Errorf("an ambiguous running revision has nothing to compare: %+v", it.Drill.Out)
			}
		}
	}
	if !found {
		t.Fatalf("no NON_COMPLIANT target item: %+v", r.Lists[RelatedAttention])
	}
}

func TestDrillOutCallsImpactNeverComputes(t *testing.T) {
	r := related(t, relFleet(t, 0), RelatedQuery{Kind: KindService, Key: "pay"})
	raw, _ := json.Marshal(r)
	if strings.Contains(string(raw), "pacto_") || strings.Contains(string(raw), "pacto impact") {
		t.Errorf("the model names a tool: %s", raw)
	}
	if out := r.Lists[RelatedPendingChanges].Items[0].Drill.Out; out.From == "" || out.To == "" {
		t.Errorf("drill out lacks the structured revisions: %+v", out)
	}
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		af, err := parser.ParseFile(token.NewFileSet(), f, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, im := range af.Imports {
			if strings.Contains(im.Path.Value, "/pkg/impact") {
				t.Errorf("%s imports %s: drill out must never compute impact", f, im.Path.Value)
			}
		}
	}
}

func TestDrillOutZeroPartialIsUnknown(t *testing.T) {
	r := related(t, productFleet(t), RelatedQuery{Kind: KindService, Key: "solo"})
	a := r.Lists[RelatedAttention]
	if len(a.Items) == 0 {
		t.Fatal("solo has no attention item")
	}
	if out := a.Items[0].Drill.Out; out.Total != 0 || out.Completeness != CompletenessPartial || !strings.Contains(out.Note, "unknown") {
		t.Errorf("partial zero = %+v", out)
	}
	complete := (&serviceCtx{meta: CompletenessComplete}).impact("a", "a")
	if complete.Note != "No consumer depends on this service." || complete.Event != ImpactEventUnavailable {
		t.Errorf("complete zero = %+v", complete)
	}
	hidden := (&serviceCtx{meta: CompletenessComplete, consumers: relatedSource{hidden: 1}}).impact("", "b")
	if hidden.Note != "" || hidden.Hidden != 1 {
		t.Errorf("hidden zero = %+v", hidden)
	}
}

func TestDrillForRevisionItem(t *testing.T) {
	q := relFleet(t, 0)
	d, _ := q.serviceDetail("pay")
	c := &serviceCtx{key: "pay", detail: d.Service, running: "pay@sha256:pay1", meta: CompletenessComplete}
	got := q.drillFor(c, AttentionItem{Entity: EntityRef{Kind: KindRevision, Key: "pay@sha256:pay2"}, Category: "invalid", Source: "oci"})
	if got.In.Source != "oci" || got.In.Revision == nil || got.Out.From != "pay@sha256:pay1" || got.Out.To != "pay@sha256:pay2" {
		t.Errorf("revision drill = %+v", got)
	}
	// A target no longer in the snapshot cites only the item's source.
	got = q.drillFor(c, AttentionItem{Entity: EntityRef{Kind: KindTarget, Key: "gone"}, Category: "health", Source: "k8s"})
	if got.In.Source != "k8s" || got.In.Revision != nil || got.Out.Event != ImpactEventUnavailable {
		t.Errorf("gone target drill = %+v", got)
	}
}

func TestRelatedOwnerListsServices(t *testing.T) {
	q := relFleet(t, 0)
	r := related(t, q, RelatedQuery{Kind: KindOwner, Key: "team:team-pay"})
	if k := itemKeys(r.Lists[RelatedServices]); !slices.Equal(k, []string{"pay"}) || len(r.Lists) != 1 {
		t.Errorf("owner services = %v", k)
	}
	d := related(t, q, RelatedQuery{Kind: KindDomain, Key: "payments"})
	if k := itemKeys(d.Lists[RelatedServices]); !slices.Equal(k, []string{"pay"}) {
		t.Errorf("domain services = %v", k)
	}
	for _, k := range []EntityKind{KindOwner, KindDomain, KindOffering, KindExternal, KindTarget} {
		if _, err := q.Related(RelatedQuery{Kind: k, Key: "nobody-at-all"}); err == nil {
			t.Errorf("an unknown %s must error", k)
		}
	}
}

func TestRelatedOfferingListsProvidersAndUsers(t *testing.T) {
	r := related(t, lifecycleFleet(t), RelatedQuery{Kind: KindOffering, Key: "postgresql"})
	if s := r.Lists[RelatedServices]; len(s.Items) == 0 || s.Items[0].Entity.Kind != KindService {
		t.Errorf("providers = %+v", s)
	}
	u := r.Lists[RelatedUsers]
	if len(u.Items) == 0 || u.Items[0].Entity.Label != "app" || !strings.HasPrefix(u.Items[0].Note, "uses ") {
		t.Errorf("users = %+v", u)
	}
}

func TestRelatedExternalListsUsers(t *testing.T) {
	q := egressFleet(t, map[string]string{"checkout": "shop"}, []ObservedEdge{{From: "checkout", To: "api.stripe.com", Count: 1}}, nil)
	r := related(t, q, RelatedQuery{Kind: KindExternal, Key: "stripe"})
	if u := r.Lists[RelatedUsers]; len(u.Items) != 1 || u.Items[0].Entity.Label != "checkout" || u.Items[0].Provenance == "" {
		t.Errorf("users = %+v", u)
	}
}

func TestRelatedTargetListsServiceAndRevision(t *testing.T) {
	q := relFleet(t, 0)
	r := related(t, q, RelatedQuery{Kind: KindTarget, Key: "prod/k8s/pay"})
	if k := itemKeys(r.Lists[RelatedServices]); !slices.Equal(k, []string{"pay"}) {
		t.Errorf("target service = %v", k)
	}
	if e := r.Lists[RelatedEnvironments].Items; len(e) != 1 || e[0].Entity.Key != "pay@sha256:pay1" || e[0].Note != "production" {
		t.Errorf("target revision = %+v", e)
	}
	// A target with no linked revision lists none.
	p := productFleet(t)
	if e := related(t, p, RelatedQuery{Kind: KindTarget, Key: "prod/k8s/solo-app"}).Lists[RelatedEnvironments]; len(e.Items) != 0 {
		t.Errorf("unlinked target revision = %+v", e)
	}
}

func TestRelatedEnvironmentsUnlinkedAndDeclared(t *testing.T) {
	r := related(t, productFleet(t), RelatedQuery{Kind: KindService, Key: "beta"})
	e := r.Lists[RelatedEnvironments].Items
	if len(e) != 1 || e[0].Entity.Kind != KindService || !strings.Contains(e[0].Note, "no exact link") {
		t.Errorf("unlinked environment = %+v", e)
	}
	d, _ := productFleet(t).serviceDetail("alpha")
	cur := *d.Service.CurrentRevision
	c := &serviceCtx{key: "alpha", detail: &ServiceDetailData{Placement: PlacementPreview{CurrentRevision: &cur, Items: []EnvironmentPlacement{{Environment: "staging"}, {}}}}}
	c2 := &serviceCtx{key: "alpha", detail: &ServiceDetailData{Placement: PlacementPreview{Items: []EnvironmentPlacement{{Environment: "staging"}}}}}
	q := productFleet(t)
	if got := q.relatedEnvironments(c).items; len(got) != 2 || got[0].Provenance != ProvenanceDeclared || !strings.Contains(got[0].Note, "declared") {
		t.Errorf("declared environment = %+v", got)
	}
	if got := q.relatedEnvironments(c2).items; len(got) != 0 {
		t.Errorf("an environment with nothing to name = %+v", got)
	}
}

func TestRelatedOfferingsCarryProvisioning(t *testing.T) {
	got := relatedOfferings(OfferingUsesPreview{Total: 2, Items: []OfferingUse{
		{Offering: "postgresql", Provider: EntityRef{Kind: KindService, Key: "pg", Label: "pg"}, Via: "dependency", Provisioning: []ProvisioningStatus{{Environment: "prod", Phase: "Ready"}, {Phase: "Unknown"}}},
		{Provider: EntityRef{Kind: KindService, Key: "cfg", Label: "cfg"}, Via: "configuration_reference"},
	}})
	if got.total != 2 || got.items[0].Entity.Kind != KindOffering || got.items[0].Note != "provided by pg via dependency; provisioning prod: Ready, any environment: Unknown" {
		t.Errorf("offering use = %+v", got.items[0])
	}
	if got.items[1].Entity.Key != "cfg" || got.items[1].Note != "provided by cfg via configuration_reference" {
		t.Errorf("provider-only use = %+v", got.items[1])
	}
}

func TestRelatedReusesProductReads(t *testing.T) {
	q := relFleet(t, 0)
	r := related(t, q, RelatedQuery{Kind: KindService, Key: "pay", Full: true})
	d, err := q.EntityDetail(KindService, "pay")
	if err != nil {
		t.Fatal(err)
	}
	refKeys := func(p RefPreview) []string {
		var out []string
		for _, it := range p.Items {
			out = append(out, it.Key)
		}
		slices.Sort(out)
		return out
	}
	if got, want := itemKeys(r.Lists[RelatedConsumers]), refKeys(d.Service.Dependents); !slices.Equal(got, want) {
		t.Errorf("consumers %v, detail dependents %v", got, want)
	}
	if got, want := itemKeys(r.Lists[RelatedSources]), refKeys(d.Service.Sources); !slices.Equal(got, want) {
		t.Errorf("sources %v, detail sources %v", got, want)
	}
	if got := r.Lists[RelatedOfferings].Total; got != d.Service.ConsumedOfferings.Total {
		t.Errorf("offerings %d, detail %d", got, d.Service.ConsumedOfferings.Total)
	}
	if it := r.Lists[RelatedEnvironments].Items[0]; it.Entity.Key != d.Service.Placement.Items[0].Environment ||
		!strings.HasPrefix(it.Note, "runs "+d.Service.Placement.Items[0].Revisions[0].Label+" on ") {
		t.Errorf("environment %v, placement %+v", it, d.Service.Placement.Items[0])
	}
	att, _ := q.Attention(AttentionFilter{Service: "pay", Limit: MaxAttentionLimit})
	var codes, want []string
	for _, it := range r.Lists[RelatedAttention].Items {
		codes = append(codes, it.Code)
	}
	for _, it := range att.Items {
		want = append(want, it.Code)
	}
	if !slices.Equal(codes, want) {
		t.Errorf("attention %v, product attention %v", codes, want)
	}
	shop := related(t, q, RelatedQuery{Kind: KindService, Key: "shop"})
	sd, _ := q.EntityDetail(KindService, "shop")
	if got, want := itemKeys(shop.Lists[RelatedDependencies]), refKeys(sd.Service.Dependencies); !slices.Equal(got, want) {
		t.Errorf("dependencies %v, detail %v", got, want)
	}
}

func TestRelatedUnknownKindRefused(t *testing.T) {
	q := relFleet(t, 0)
	for _, k := range []EntityKind{"bogus", KindRevision, KindSource} {
		var iq *InvalidQueryError
		if _, err := q.Related(RelatedQuery{Kind: k, Key: "pay"}); !errors.As(err, &iq) || iq.Field != "kind" {
			t.Errorf("kind %q: %v", k, err)
		}
		if RelatedLists(k) != nil {
			t.Errorf("RelatedLists(%q) must be nil", k)
		}
	}
}

func TestRelatedImmutable(t *testing.T) {
	q := relFleet(t, 0)
	rq := RelatedQuery{Kind: KindService, Key: "pay"}
	first := related(t, q, rq)
	before, _ := json.Marshal(first)
	first.Lists[RelatedConsumers].Items[0].Entity.Key = "mutated"
	first.Lists[RelatedPendingChanges].Items[0].Drill.In.Revision.Key = "mutated"
	first.Owner.Key = "mutated"
	delete(first.Lists, RelatedSources)
	after, _ := json.Marshal(related(t, q, rq))
	if string(before) != string(after) {
		t.Error("mutating an answer changed the next one")
	}
	RelatedLists(KindService)[0] = "mutated"
	if RelatedLists(KindService)[0] != RelatedConsumers {
		t.Error("RelatedLists must return a copy")
	}
}

func TestRelatedProvenanceAndNewestRef(t *testing.T) {
	d := &ServiceDetailData{Relationships: RelationshipsPreview{Items: []NeighborhoodEdge{
		{From: EntityRef{Key: "a"}, To: EntityRef{Key: "b"}, Relation: RelationDependency, Provenance: ProvenanceObserved},
		{From: EntityRef{Key: "a"}, To: EntityRef{Key: "b"}, Relation: RelationConfigurationReference, Provenance: ProvenanceDeclared},
	}}}
	if got := relationProvenance(d); len(got) != 1 || got["a>b"] != ProvenanceObserved {
		t.Errorf("provenance = %v, want the dependency edge only", got)
	}
	chrono := []EntityRef{{Key: "r2"}, {Key: "r1"}}
	if got := newestRef(chrono, map[string]EntityRef{"prod": {Key: "r1"}}); got != "r1" {
		t.Errorf("newest = %q", got)
	}
	if got := newestRef(chrono, map[string]EntityRef{"prod": {Key: "beyond-the-preview"}}); got != "" {
		t.Errorf("a revision outside the preview = %q", got)
	}
}
