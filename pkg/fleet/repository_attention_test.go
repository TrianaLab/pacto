package fleet

import (
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/contract"
)

// gapItems are q's adoption attention items under f.
func gapItems(t *testing.T, q *Query, f AttentionFilter) []AttentionItem {
	t.Helper()
	f.Category = categoryAdoption
	return attentionOf(t, q, f).Items
}

func TestRepositoryNoCIAttention(t *testing.T) {
	q := ciRepoFleet(t, ciRepoSvc{name: "invoices", ns: "shop", prov: unsignedProv(), repo: named(invoiceURL, contract.RepositoryRungImageLabel)})
	items := gapItems(t, q, AttentionFilter{})
	if len(items) != 1 {
		t.Fatalf("items = %+v", items)
	}
	it := items[0]
	if it.Code != CodeRepositoryNoCI || it.Category != "adoption" || it.Severity != severityWarning || it.Service != "invoices" ||
		it.Entity.Kind != KindRepository || it.Entity.Key != "github.com/acme/invoices" || it.Entity.Label != "invoices" ||
		it.Source != contract.RepositoryRungImageLabel || !strings.Contains(it.NextStep, "pacto ci init") || it.NextAction != nil {
		t.Fatalf("item = %+v", it)
	}
}

func TestNoGapForInferredOnlyService(t *testing.T) {
	snap := &FleetSnapshot{
		Services: map[ServiceKey]*ServiceRecord{"cart": {Key: "cart", Name: "cart", Declaration: DeclarationInferred, Revisions: []RevisionKey{"cart@1"}}},
		Revisions: map[RevisionKey]*ContractRevision{"cart@1": {Key: "cart@1", ServiceKey: "cart", Provenance: unsignedProv(),
			Record: &contract.InferredRecord{Declaration: &contract.InferredDeclaration{Repository: named(invoiceURL, contract.RepositoryRungImageLabel)}}}},
	}
	q := &Query{snap: snap}
	q.repos = func() map[string]*repositoryEntry { return buildRepositoryIndex(snap) }
	if items := q.repositoryAttention(); len(items) != 0 {
		t.Fatalf("an inferred-only service raised %+v", items)
	}
}

func TestNoGapWhenAttested(t *testing.T) {
	q := ciRepoFleet(t,
		ciRepoSvc{name: "invoices", ns: "shop", prov: ciRepoSigned(acmeX, v2Signer)},
		ciRepoSvc{name: "refunds", ns: "shop", prov: unsignedProv(), repo: named(acmeX, contract.RepositoryRungImageLabel)})
	if items := gapItems(t, q, AttentionFilter{}); len(items) != 0 {
		t.Fatalf("an attested repository raised %+v", items)
	}
}

func TestNoGapWhenSignatureUnverified(t *testing.T) {
	for name, prov := range map[string]*BundleProvenance{
		"no check":   nil,
		"unverified": {Signature: BundleSignature{Status: SignatureUnverified}},
		"unknown":    {Signature: BundleSignature{Status: SignatureUnknown}},
	} {
		q := ciRepoFleet(t, ciRepoSvc{name: "invoices", ns: "shop", prov: prov, repo: named(invoiceURL, contract.RepositoryRungGiven)})
		if items := gapItems(t, q, AttentionFilter{}); len(items) != 0 {
			t.Errorf("%s: raised %+v", name, items)
		}
	}
}

func TestGapWordingNamesRung(t *testing.T) {
	for _, rung := range []string{contract.RepositoryRungGiven, contract.RepositoryRungImageLabel, contract.RepositoryRungGitOps, contract.RepositoryRungMap} {
		q := ciRepoFleet(t, ciRepoSvc{name: "invoices", ns: "shop", prov: unsignedProv(), repo: named(invoiceURL, rung)})
		items := gapItems(t, q, AttentionFilter{})
		want := "github.com/acme/invoices is named as the source of invoices (from " + rung + ") and no CI publish from it was verified"
		if len(items) != 1 || items[0].Reason != want || items[0].Source != rung {
			t.Errorf("%s: %+v", rung, items)
		}
	}
	// Two versions naming it through two rungs: one item, the same rung every time.
	q := ciRepoFleet(t,
		ciRepoSvc{name: "invoices", version: "1.0.0", ns: "shop", prov: unsignedProv(), repo: named(invoiceURL, contract.RepositoryRungMap)},
		ciRepoSvc{name: "invoices", version: "1.1.0", prov: unsignedProv(), repo: named(invoiceURL, contract.RepositoryRungGiven)})
	if items := gapItems(t, q, AttentionFilter{}); len(items) != 1 || items[0].Source != contract.RepositoryRungGiven {
		t.Errorf("two rungs: %+v", items)
	}
}

func TestGapFromImageLabelIsMarkedInferred(t *testing.T) {
	q := ciRepoFleet(t, ciRepoSvc{name: "invoices", ns: "shop", prov: unsignedProv(), repo: named(invoiceURL, contract.RepositoryRungImageLabel)})
	it := gapItems(t, q, AttentionFilter{})[0]
	if it.Source != contract.RepositoryRungImageLabel || !strings.Contains(it.Reason, "is named as the source") || strings.Contains(it.Reason, "has no CI") {
		t.Fatalf("an inferred gap claims what it cannot see: %+v", it)
	}
	if r := oneRepo(t, q); r.RepositoryFacts.Provenance != ProvenanceInferred {
		t.Errorf("its repository reads %s", r.RepositoryFacts.Provenance)
	}
}

// twoTeamGapFleet: invoices (billing) and refunds (payments) name one
// repository with no CI; web (billing) names another.
func twoTeamGapFleet(t *testing.T) *Query {
	return ciRepoFleet(t,
		ciRepoSvc{name: "invoices", team: "billing", ns: "shop", prov: unsignedProv(), repo: named(invoiceURL, contract.RepositoryRungImageLabel)},
		ciRepoSvc{name: "refunds", team: "payments", ns: "shop", prov: unsignedProv(), repo: named(invoiceURL, contract.RepositoryRungGitOps)},
		ciRepoSvc{name: "web", team: "billing", ns: "shop", prov: unsignedProv(), repo: named("https://github.com/acme/web", contract.RepositoryRungGiven)},
		ciRepoSvc{name: "x", team: "billing", ns: "shop", prov: ciRepoSigned(acmeX, v2Signer)})
}

func TestAdoptionAttentionOwnerScoped(t *testing.T) {
	q := twoTeamGapFleet(t)
	services := func(items []AttentionItem) []string {
		var out []string
		for _, it := range items {
			out = append(out, it.Service)
		}
		slices.Sort(out)
		return out
	}
	if got := services(gapItems(t, q, AttentionFilter{OwnerKey: "team:billing"})); !slices.Equal(got, []string{"invoices", "web"}) {
		t.Errorf("billing: %v", got)
	}
	if got := services(gapItems(t, q, AttentionFilter{Service: "refunds"})); !slices.Equal(got, []string{"refunds"}) {
		t.Errorf("service: %v", got)
	}
}

func TestAdoptionGapVisibleToEveryOwningTeam(t *testing.T) {
	q := twoTeamGapFleet(t)
	for _, team := range []string{"team:billing", "team:payments"} {
		items := gapItems(t, q, AttentionFilter{OwnerKey: team, Key: "github.com/acme/invoices"})
		if len(items) != 1 {
			t.Errorf("%s sees %+v", team, items)
		}
		if l := repoList(t, q, EntityFilter{OwnerKey: team, NoCI: true}); !slices.ContainsFunc(l.Entities, func(r EntityRef) bool { return r.Key == "github.com/acme/invoices" }) {
			t.Errorf("%s: the repository list misses it: %+v", team, l.Entities)
		}
	}
}

func TestGapCountsAgree(t *testing.T) {
	q := twoTeamGapFleet(t)
	l := repoList(t, q, EntityFilter{})
	gaps := repoList(t, q, EntityFilter{NoCI: true})
	entities := map[string]bool{}
	for _, it := range gapItems(t, q, AttentionFilter{}) {
		entities[it.Entity.Key] = true
	}
	if l.Aggregate.Repositories.Gaps != 2 || gaps.Total != 2 || len(entities) != 2 {
		t.Fatalf("aggregate %d, filtered %d, attention entities %d", l.Aggregate.Repositories.Gaps, gaps.Total, len(entities))
	}
}

func TestStatusIncludesAdoption(t *testing.T) {
	q := twoTeamGapFleet(t)
	for _, sq := range []StatusQuery{{}, {NeedsAttention: true}} {
		if !slices.ContainsFunc(q.Status(sq).Items, func(it StatusItem) bool { return it.Code == CodeRepositoryNoCI }) {
			t.Errorf("status %+v lacks %s", sq, CodeRepositoryNoCI)
		}
	}
}
