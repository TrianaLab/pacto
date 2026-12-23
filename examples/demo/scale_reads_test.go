package main

import (
	"context"
	"fmt"
	"testing"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/runrecord"
)

// R4-12 (RC23): the scale fixture reaches the run records, so Metrics, its drills and every per-view Metrics section
// count the grown fleet: a scaled read differs from the story's, every generated service has its promotions, and with
// no scale the read is the story's exactly.
func TestScaleReachesTheRunRecords(t *testing.T) {
	names := make([]string, 120)
	for i := range names {
		names[i] = fmt.Sprintf("scale-svc-%03d", i)
	}
	count := func(extra []runrecord.Record) (all, promotes int, svcs map[string]bool) {
		read, err := demoStats(story.Now, nil, extra...)
		if err != nil {
			t.Fatal(err)
		}
		set, err := read(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		svcs = map[string]bool{}
		for _, e := range set.Entries {
			if e.Record.Kind == runrecord.KindOperation {
				promotes++
			}
			svcs[e.Record.Service] = true
		}
		return len(set.Entries), promotes, svcs
	}
	none, err := demoScale{}.runRecords(story.Now, nil)
	if err != nil || len(none) != 0 {
		t.Fatalf("no scale adds %d records (%v)", len(none), err)
	}
	grown, err := parseScale("1000").runRecords(story.Now, names)
	if err != nil {
		t.Fatal(err)
	}
	a, pa, _ := count(nil)
	b, pb, svcs := count(grown)
	if b <= a || pb <= pa {
		t.Fatalf("at scale the run records read %d (%d promotions), the story's %d (%d)", b, pb, a, pa)
	}
	for _, n := range names {
		if !svcs[n] {
			t.Fatalf("generated service %s has no run record", n)
		}
	}
}
