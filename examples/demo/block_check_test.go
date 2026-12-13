package main

import (
	"context"
	"os"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestDemoChecksRequestValues: the tab's kernel reads every consumable
// offering a request pins, so POST /api/block/check judges the values a
// person sets in Use in a service against the offering's own schema: the
// snippet's values pass, a value past a bound answers its parameter code at
// its field, and a reference the demo does not embed is not found, never
// passed.
func TestDemoChecksRequestValues(t *testing.T) {
	src := bundlesFS(t)
	partners, err := NewEmbedSource(os.DirFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	snap, byRef, err := buildDemoFleet(src, partners)
	if err != nil {
		t.Fatal(err)
	}
	k := demoBlockKernel(byRef, nil) // the kernel the tab serves (main_wasm.go)
	var res *fleet.EntityList
	res, err = fleet.NewQuery(snap).Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindOffering}, Consumable: true})
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, e := range res.Entities {
		// a starter offering's snippet leaves the values it requires to the
		// requester: it is refused for those, never for a value it sets
		starter := slices.Contains(e.ImportedFrom, starterCatalog)
		for _, p := range e.Consumable.Providers {
			for _, c := range p.Snippet.Entries.Configurations {
				got, _ := k.CheckValues(context.Background(), block.ParseRef(c.Ref), c.Values, nil)
				if starter {
					got = slices.DeleteFunc(got, func(r refusal.Refusal) bool { return r.Code == refusal.ParameterRequired })
				}
				if len(got) != 0 {
					t.Errorf("%s: its own snippet values %v are refused: %+v", c.Ref, c.Values, got)
				}
				checked++
			}
		}
	}
	if checked < 2 {
		t.Fatalf("checked %d configurations, want postgresql's and objectstore's", checked)
	}
	pg := "oci://demo.pacto.local/postgresql:17.0.1@sha256:" + src.byName["postgresql"]["17.0.1"].hash
	if got, _ := k.CheckValues(context.Background(), block.ParseRef(pg), map[string]any{"storageGi": 1 << 20}, nil); !slices.ContainsFunc(got, func(r refusal.Refusal) bool {
		return r.Code == refusal.ParameterOutOfRange && r.Path == "values.storageGi"
	}) {
		t.Errorf("storageGi past its maximum answered %+v", got)
	}
	if got, _ := k.CheckValues(context.Background(), block.ParseRef("oci://demo.pacto.local/postgresql:17.0.1@sha256:0"), nil, nil); len(got) != 1 || got[0].Code == "" {
		t.Errorf("an unknown digest answered %+v", got)
	}
}
