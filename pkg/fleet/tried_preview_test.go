package fleet

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/pkg/contract"
)

// triedFleet is cache (offering cache) and ledger, and shop at each of
// versions: a preview's revision of shop (and its discard) claims the cache
// and calls ledger, which no other revision does.
func triedFleet(t *testing.T, versions ...string) (*Query, map[string]ServiceKey, map[string]RevisionKey) {
	t.Helper()
	const acme = "ghcr.io/acme"
	digest := func(s string) string { return fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(s))) }
	rev := func(c *contract.Contract) RawRevision {
		return RawRevision{Bundle: &contract.Bundle{Contract: c, FS: fstest.MapFS{}}, Domain: acme,
			RequestedRef: "oci://" + acme + "/" + c.Service.Name + ":" + c.Service.Version, Digest: digest(c.Service.Name + c.Service.Version)}
	}
	revs := []RawRevision{
		rev(&contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: "cache", Version: "7.0.0", Offering: "cache"}, Configurations: []contract.Configuration{{Name: "c", Schema: "s.json"}}}),
		rev(&contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: "ledger", Version: "1.0.0"}}),
	}
	for _, v := range versions {
		c := &contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: "shop", Version: v}}
		if isPreview(&ContractRevision{Version: v}) {
			c.Configurations = []contract.Configuration{{Name: "cache", Ref: "oci://" + acme + "/cache@" + digest("cache7.0.0")}}
			c.Dependencies = []contract.Dependency{{Name: "ledger", Ref: "oci://" + acme + "/ledger:1.0.0", Compatibility: "^1.0.0", Required: true}}
		}
		revs = append(revs, rev(c))
	}
	snap, err := Build(t.Context(), BuildOptions{}, NewMemorySource("oci", "oci", &Collection{Revisions: revs}))
	if err != nil {
		t.Fatal(err)
	}
	svcs, rks := map[string]ServiceKey{}, map[string]RevisionKey{}
	for k, s := range snap.Services {
		svcs[s.Name] = k
	}
	for k, r := range snap.Revisions {
		rks[r.Version] = k
	}
	return NewQuery(snap), svcs, rks
}

// triedUses is everything that says shop uses a service: its consumed
// offerings, its graph edges, its dependency indexes and declared dependencies.
func triedUses(t *testing.T, q *Query, svcs map[string]ServiceKey) []string {
	t.Helper()
	var out []string
	d, err := q.EntityDetail(KindService, string(svcs["shop"]))
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range d.Service.ConsumedOfferings.Items {
		out = append(out, "offering "+u.Provider.Label)
	}
	nb, err := q.Neighborhood(NeighborhoodQuery{Kind: KindService, Key: string(svcs["shop"]), Direction: DirectionBoth, Views: allViews()})
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range nb.Edges {
		out = append(out, "edge "+e.To.Label)
	}
	for _, k := range q.snap.forwardDeps[svcs["shop"]] {
		out = append(out, "dep "+string(k))
	}
	for _, k := range []string{"cache", "ledger"} {
		if slices.Contains(q.snap.reverseDeps[svcs[k]], svcs["shop"]) {
			out = append(out, "dependent of "+k)
		}
	}
	v, err := q.GetService(string(svcs["shop"]))
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range v.Dependencies {
		out = append(out, "declared "+r.To)
	}
	return out
}

// TestPreviewTryIsNotTheServicesState (cold test 5 B2): what only a preview
// tried, its discard too, never reads as the service's dependencies,
// dependents or uses while the service has a published version; the
// preview's own revision still shows it, and a service only previews
// published keeps it.
func TestPreviewTryIsNotTheServicesState(t *testing.T) {
	q, svcs, rks := triedFleet(t, "1.0.0", "1.1.0-preview.ab12", "1.1.0-preview.ab12.discarded")
	if got := triedUses(t, q, svcs); len(got) != 0 {
		t.Errorf("a published service reads what only a preview tried: %v", got)
	}
	for _, v := range []string{"1.1.0-preview.ab12", "1.1.0-preview.ab12.discarded"} {
		if es := q.revisionEdges(rks[v]); len(es) != 2 {
			t.Errorf("the preview revision %s shows %d edges, want its 2", v, len(es))
		}
		if ds := q.snap.forwardDepsByRevision[rks[v]]; len(ds) != 2 {
			t.Errorf("the preview revision %s indexes %v, want cache and ledger", v, ds)
		}
	}
	q, svcs, _ = triedFleet(t, "1.1.0-preview.ab12")
	if got := triedUses(t, q, svcs); len(got) < 6 {
		t.Errorf("a service only a preview published keeps what it declares: %v", got)
	}
}

// TestPreviewTryRaisesNoAttention (R17-02, rule 7 unmoved): what only a preview tried is no live revision, so its findings
// (no readiness assessment) are never the service's open problems while the service has a version of its own.
func TestPreviewTryRaisesNoAttention(t *testing.T) {
	q, _, rks := triedFleet(t, "1.0.0", "1.1.0-preview.ab12")
	about := map[RevisionKey]bool{}
	for _, it := range q.collectAttention() {
		if it.Entity.Kind == KindRevision {
			about[RevisionKey(it.Entity.Key)] = true
		}
	}
	if about[rks["1.1.0-preview.ab12"]] || !about[rks["1.0.0"]] {
		t.Errorf("attention is about the published revision only: %v", about)
	}
}
