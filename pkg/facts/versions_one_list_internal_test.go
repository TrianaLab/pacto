package facts

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/internal/fleetgen"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestOneVersionListPerService (B7): service.versionStates is the only def that
// lists one service's versions, and each published row names the key of a
// revision of that version, so a picker, a default pair and an approval link
// read the one list and compare revisions by key, never a second list.
func TestOneVersionListPerService(t *testing.T) {
	for _, k := range Keys() {
		d := defs[k]
		if d.Unit == "version" && k != "service.versionStates" {
			t.Errorf("%s lists versions (unit %q): a service's one version list is service.versionStates", k, d.Unit)
		}
	}
	now := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return now }},
		fleet.NewMemorySource("fleetgen", fleet.SourceKindKubernetes, fleetgen.Collection(30, 1, now)))
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	checked := 0
	for _, sv := range snap.Services {
		f, err := Compute(Input{Q: q}, "service.versionStates", Scope{Object: sv.Name})
		if err != nil {
			continue // a name two services share is refused, not listed
		}
		for _, row := range f.Rows {
			parts := strings.Split(row, "\t")
			if len(parts) != 4 {
				t.Fatalf("%s: row %q is not version, state, environments and revision key", sv.Name, row)
			}
			v, state, key := parts[0], parts[1], parts[3]
			if state == "unpublished" {
				if key != "" {
					t.Errorf("%s %s: unpublished, yet it names revision %q", sv.Name, v, key)
				}
				continue
			}
			r := snap.Revisions[fleet.RevisionKey(key)]
			if r == nil || r.Version != v || r.ServiceKey != sv.Key {
				t.Errorf("%s %s (%s): key %q names no revision of that version of the service", sv.Name, v, state, key)
			}
			checked++
		}
	}
	if checked == 0 {
		t.Fatal("no published version was checked")
	}
}
