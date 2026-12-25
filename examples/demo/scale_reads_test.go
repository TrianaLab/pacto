package main

import (
	"context"
	"os"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/runrecord"
)

// R4-12 (RC23), R11-02 (RC13): the scale fixture reaches the run records from the one set of chains the grown fleet
// and Delivery are made of: a scaled read differs from the story's, every generated service has its promotions, each
// in an environment its own targets run in (prod-us where the fleet says prod-us, never a test/prod of its own), every
// Delivery ladder's Stage has its promotions too, and with no scale the read is the story's exactly.
func TestScaleReachesTheRunRecords(t *testing.T) {
	partners, err := NewEmbedSource(os.DirFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	was := scale
	t.Cleanup(func() { scale = was })
	scale = demoScale{"services": 120, "ladders": 4, "envs": 6}
	snap, _, err := buildDemoFleet(bundlesFS(t), partners)
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	count := func(extra []runrecord.Record) (all, promotes int, envs map[string][]string) {
		read, err := demoStats(story.Now, nil, extra...)
		if err != nil {
			t.Fatal(err)
		}
		set, err := read(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		envs = map[string][]string{}
		for _, e := range set.Entries {
			if r := e.Record; r.Kind == runrecord.KindOperation {
				promotes++
				if !slices.Contains(envs[r.Service], r.Environment) {
					envs[r.Service] = append(envs[r.Service], r.Environment)
				}
			}
		}
		return len(set.Entries), promotes, envs
	}
	none, err := demoScale{}.runRecords(story.Now, demoScale{}.chains(fleet.NewQuery(demoFleet(t))))
	if err != nil || len(none) != 0 {
		t.Fatalf("no scale adds %d records (%v)", len(none), err)
	}
	grown, err := scale.runRecords(story.Now, scale.chains(q))
	if err != nil {
		t.Fatal(err)
	}
	a, pa, _ := count(nil)
	b, pb, envs := count(grown)
	if b <= a || pb <= pa {
		t.Fatalf("at scale the run records read %d (%d promotions), the story's %d (%d)", b, pb, a, pa)
	}
	// where each generated service runs, as the fleet's targets say
	runs := map[string][]string{}
	for _, tg := range snap.Targets {
		runs[tg.Service] = append(runs[tg.Service], tg.Environment)
	}
	for _, n := range scaledServices(q) {
		if len(envs[n]) == 0 {
			t.Fatalf("generated service %s has no promotion", n)
		}
		for _, e := range envs[n] {
			if !slices.Contains(runs[n], e) {
				t.Errorf("%s is promoted in %s, where none of its targets runs (%v)", n, e, runs[n])
			}
		}
	}
	for _, st := range scale.ladders() {
		if !slices.Contains(envs[st.Spec.Service.Name], st.Spec.Environment) {
			t.Errorf("Delivery's Stage %s/%s has no promotion in Metrics", st.Spec.Environment, st.Spec.Service.Name)
		}
	}
}
