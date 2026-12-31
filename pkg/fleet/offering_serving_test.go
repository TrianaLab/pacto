package fleet

import (
	"context"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
)

// TestOfferingServing: a use reaches the offering its provider provides, or,
// for a canonical interface, the one the published platform map serves it
// with; an interface the map names no offering for reaches none (cold test
// W8: the starter golden paths read "bundles nothing yet").
func TestOfferingServing(t *testing.T) {
	iface := svc24("bucket", "1.0.0", "")
	iface.Interface = &contract.CanonicalInterface{}
	revs := []RawRevision{ociRev("acme.io", iface, nil), ociRev("acme.io", svc24("objectstore", "1.0.0", "objectstore"), nil)}
	build := func(m *block.PlatformMap) *Query {
		snap, err := Build(context.Background(), BuildOptions{Now: fixedNow}, NewMemorySource("oci", "oci", &Collection{Revisions: revs, PlatformMap: m}))
		if err != nil {
			t.Fatal(err)
		}
		return NewQuery(snap)
	}
	key := func(q *Query, name string) ServiceKey {
		for k, s := range q.snap.Services {
			if s.Name == name {
				return k
			}
		}
		t.Fatalf("no service %s", name)
		return ""
	}
	q := build(&block.PlatformMap{Environments: []block.MapEnvironment{{Name: "test", Offerings: []string{"objectstore"}, Interfaces: map[string]string{"bucket": "objectstore"}}}})
	if got := q.OfferingServing(key(q, "bucket")); got != "objectstore" {
		t.Errorf("bucket serves %q, want objectstore, the platform map's", got)
	}
	if got := q.OfferingServing(key(q, "objectstore")); got != "objectstore" {
		t.Errorf("objectstore serves %q, want its own offering", got)
	}
	if q := build(nil); q.OfferingServing(key(q, "bucket")) != "" {
		t.Error("an interface no platform map serves reaches an offering")
	}
}
