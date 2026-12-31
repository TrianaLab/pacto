package facts

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/internal/fleetgen"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestServicesUndelivered (#706 B8): for generated fleets, services.undelivered is the declared services in scope with a
// published version and no Stage that delivered it or holds its first delivery (a Stage the ladder placed that is still
// empty delivers nothing; what runs outside Pacto is no Stage either), each row "<service>\t<version>\t<first environment>\t<digest>", the
// first environment the first rung of the ladder the platform map assigns it (PlatformMap.FirstEnvironment). With the
// Stages unread it is unknown, never every published service.
func TestServicesUndelivered(t *testing.T) {
	now := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	// half the targets dropped, so some published services run nowhere
	col := fleetgen.Collection(60, 1, now)
	col.Targets = col.Targets[:len(col.Targets)/2]
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return now }},
		fleet.NewMemorySource("fleetgen", fleet.SourceKindKubernetes, col))
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	pm := block.PlatformMap{Ladders: []block.MapLadder{{Name: "main", Path: []string{"test", "prod"}}}}
	if _, _, known, _ := defs["services.undelivered"].list(Input{Q: q, Live: &Live{}}, Scope{}); known {
		t.Fatal("services.undelivered is known with the Stages unread")
	}
	// every third service has a Stage that runs a version, the next one a Stage its ladder placed that is still empty
	var staged []Stage
	names := slices.Sorted(func(yield func(string) bool) {
		for _, sv := range snap.Services {
			if !yield(sv.Name) {
				return
			}
		}
	})
	for i, n := range names {
		switch i % 3 {
		case 0:
			staged = append(staged, Stage{Service: n, Environment: "test", State: "verified", Pointer: "sha256:x"})
		case 1:
			staged = append(staged, Stage{Service: n, Environment: "test", State: "empty"})
		}
	}
	in := Input{Q: q, Live: &Live{
		Stages: func() ([]Stage, error) { return staged, nil },
		Blocks: func(kind string) ([]Block, error) {
			return []Block{{Name: "platform-map", Values: pm.Values()}}, nil
		},
	}}
	f, err := Compute(in, "services.undelivered", Scope{})
	if err != nil || !f.Known {
		t.Fatalf("services.undelivered = %v %v", f, err)
	}
	want := 0
	for _, sv := range snap.Services {
		rev := fleet.NewestRevision(snap, sv, publishedRevision)
		if sv.Template || sv.Offering != "" || sv.Inferred() || rev == nil || slices.ContainsFunc(staged, delivers(sv.Name)) {
			continue
		}
		want++
		row := sv.Name + "\t" + rev.Version + "\ttest\t" + rev.Digest
		if !slices.Contains(f.Rows, row) {
			t.Errorf("missing %q", row)
		}
	}
	if want == 0 || f.Total != want {
		t.Fatalf("%d rows, want %d (%v)", f.Total, want, f.Rows)
	}
	for _, r := range f.Rows {
		if svc, _, _ := strings.Cut(r, "\t"); slices.ContainsFunc(staged, delivers(svc)) {
			t.Errorf("%s has a Stage that delivers it, yet it is not delivered yet", svc)
		}
	}
	// with no platform map, the first rung of the installation ladder, as the operator places it
	in.Live.Blocks = nil
	in.Live.Ladders = func() ([]Ladder, error) {
		return []Ladder{{Name: "installation", Steps: []LadderStep{{From: "dev", To: "prod"}}}}, nil
	}
	g, _ := Compute(in, "services.undelivered", Scope{})
	for _, r := range g.Rows {
		if p := strings.Split(r, "\t"); p[2] != "dev" {
			t.Errorf("with no platform map %q names %q, want the installation ladder's dev", r, p[2])
		}
	}
}

// delivers is whether a Stage delivered svc or holds its first delivery: any state past the empty one a placed Stage has.
func delivers(svc string) func(Stage) bool {
	return func(s Stage) bool { return s.Service == svc && s.State != "empty" }
}
