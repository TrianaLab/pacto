package fleet_test

import (
	"context"
	"encoding/json"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/internal/fleetgen"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestBuildGolden pins the snapshot and the indexes Build yields for
// generated fleets, so a faster Build is held to the same result. Rewrite
// with PACTO_UPDATE_GOLDEN=1 only when a change means to alter the graph.
func TestBuildGolden(t *testing.T) {
	got := map[string]string{}
	for _, n := range []int{40, 400, 3000} {
		p := fleetgen.ProfileFor(n)
		p.Members = 3
		p.LongNames = n == 400
		snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return scaleNow }},
			fleet.NewMemorySource("fleetgen", fleet.SourceKindKubernetes, fleetgen.CollectionWith(p, 1, scaleNow)))
		if err != nil {
			t.Fatal(err)
		}
		got[strconv.Itoa(n)] = fleet.BuildDigest(snap)
	}
	const path = "testdata/build.golden.json"
	if os.Getenv("PACTO_UPDATE_GOLDEN") == "1" {
		b, _ := json.MarshalIndent(got, "", "  ")
		if err := os.WriteFile(path, append(b, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]string
	if err := json.Unmarshal(b, &want); err != nil {
		t.Fatal(err)
	}
	for n, d := range got {
		if want[n] != d {
			t.Errorf("n=%s: Build yields %s, the golden says %s", n, d, want[n])
		}
	}
}
