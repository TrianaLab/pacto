package main

import (
	"slices"
	"testing"
	"time"
)

// TestTargetsRunWhereStagesDeliver: a service's targets report the
// environments its Stages deliver to, so every screen names the same
// environments for one service (cold test round 2, C1).
func TestTargetsRunWhereStagesDeliver(t *testing.T) {
	src, snap := demoNarrativeFleet(t)
	d, _ := demoServer(t)
	d.orgDelivery(time.Now())
	d.flagship(src, time.Now())
	envs := map[string][]string{}
	for _, s := range d.stages {
		envs[s.Spec.Service.Name] = append(envs[s.Spec.Service.Name], s.Spec.Environment)
	}
	for _, tr := range snap.Targets {
		// notification-worker's staging copy is the demo's one workload outside
		// its Stages (TestDemoPlacement); a target that names no environment
		// cannot disagree.
		if tr.Environment == "" || tr.Service == "notification-worker" {
			continue
		}
		if want, ok := envs[tr.Service]; ok && !slices.Contains(want, tr.Environment) {
			t.Errorf("%s target %s runs in %q, while its Stages deliver to %v", tr.Service, tr.Key, tr.Environment, want)
		}
	}
}
