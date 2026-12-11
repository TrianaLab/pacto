package main

import (
	"slices"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// search-indexer moves on its own while the tab is open: each version climbs
// test, prod-eu and prod-us, one verified step at a time, and the next one
// follows it onto test, with no person asked.
func TestRolloutMovesAVersionUpItsLadder(t *testing.T) {
	var queued []func()
	d, err := newDemoDelivery(time.Now, nil)
	if err != nil {
		t.Fatal(err)
	}
	d.rollout(func(f func()) { queued = append(queued, f) })
	seen := map[string][]string{} // version -> environments it moved through, in order
	for range 12 {                // 12 steps: two Stages each, so the first version reaches prod-us
		ops, _ := d.Operations(t.Context(), "")
		for _, o := range ops {
			if o.Spec.Stage != rolloutService || o.Status.Phase == delivery.PhaseConcluded {
				continue
			}
			if o.Status.Phase == delivery.PhaseHeld {
				t.Fatalf("%s waits in %s: %s", o.Metadata.Name, o.Metadata.Namespace, o.Status.Question+o.Status.Message)
			}
			v := versionOf(rolloutService, o.Spec.Params.To)
			if r, ok := rolloutRevision(rolloutService, o.Spec.Params.To); ok {
				v = r.Bundle.Contract.Service.Version
			}
			if !slices.Contains(seen[v], o.Metadata.Namespace) {
				seen[v] = append(seen[v], o.Metadata.Namespace)
			}
		}
		step := queued
		queued = nil
		for _, f := range step {
			f()
		}
	}
	if !slices.Equal(seen["1.1.0"], rolloutPath) || len(seen["1.2.0"]) < 2 {
		t.Fatalf("the versions did not climb test, prod-eu, prod-us one after another: %v", seen)
	}
	if st, _ := d.Stage(t.Context(), "prod-us", rolloutService); st.Status.Pointer == rolloutDigest(0) {
		t.Fatalf("prod-us still runs 1.0.0")
	}
}
