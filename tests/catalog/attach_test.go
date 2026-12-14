package catalog

import (
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestStarterAttachTargetsAreConsumed: every target a starter interface
// lists in interface.attaches.to is taken by some input of the catalog, so
// the canvas never offers a drop target the plan then refuses. The pairs
// are the ones GET /api/block/attachments answers for the built pack
// (fleet.Query.Attachments, which judges each pair with block.Attach): a
// word of attaches.to names a target by its offering name, its interface's
// name or family, or the reserved service or environment.
func TestStarterAttachTargetsAreConsumed(t *testing.T) {
	built, err := source(t).Build(t.Context(), "registry.test/acme", "1.2.0", t.TempDir(), fakeXpkg)
	if err != nil {
		t.Fatal(err)
	}
	col := &fleet.Collection{}
	for _, e := range built.Pack.Entries {
		b := built.Bundles[e.Path()]
		if b == nil {
			continue // a package
		}
		ref := contract.OCIScheme + contract.TrimOCIScheme(e.Ref)
		repo, digest, _ := strings.Cut(contract.TrimOCIScheme(ref), "@")
		col.Revisions = append(col.Revisions, fleet.RawRevision{Bundle: b, Domain: path.Dir(repo), RequestedRef: ref, ResolvedRef: ref, Digest: digest})
	}
	snap, err := fleet.Build(t.Context(), fleet.BuildOptions{}, fleet.NewMemorySource("catalog", fleet.SourceKindKubernetes, col))
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	// words is every word of attaches.to that names an offering.
	words := map[string][]string{contract.AttachService: {contract.AttachService}, contract.AttachEnvironment: {contract.AttachEnvironment}}
	byInterface := map[string][]string{} // the offerings implementing each interface
	for _, b := range built.Bundles {
		o := b.Contract.Service.Offering
		if o == "" {
			continue
		}
		im := q.OfferingImplementation(o)
		if im == nil || !im.Interface.Read {
			t.Fatalf("offering %s implements no interface the pack holds", o)
		}
		words[o] = []string{o, im.Interface.Name, im.Interface.Family}
		byInterface[im.Interface.Name] = append(byInterface[im.Interface.Name], o)
	}
	pairs := q.Attachments()
	checked := 0
	for _, b := range built.Bundles {
		iface := b.Contract.Interface
		if iface == nil || iface.Attaches == nil {
			continue
		}
		for _, to := range iface.Attaches.To {
			checked++
			if !slices.ContainsFunc(pairs, func(p fleet.AttachPair) bool {
				return slices.Contains(byInterface[b.Contract.Service.Name], p.Attachable) && slices.Contains(words[p.Target], to)
			}) {
				t.Errorf("the %s interface attaches to %s, and no input of the catalog takes it there", b.Contract.Service.Name, to)
			}
		}
	}
	if checked == 0 {
		t.Fatal("no starter interface declares interface.attaches")
	}
}
