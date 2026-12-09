package main

import (
	"os"
	"regexp"
	"testing"
	"time"
)

// TestTourOperationsExistInTheDemo: every Operation the tours (tours.js) and
// their browser spec (tour.spec.ts, the replay among them) name by hand is one
// the demo raises when it loads, wired as main_wasm.go wires it, so a renamed
// or renumbered Operation fails here instead of on a reader's tour.
func TestTourOperationsExistInTheDemo(t *testing.T) {
	src, snap := demoNarrativeFleet(t)
	d, err := newDemoDelivery(time.Now, nil)
	if err != nil {
		t.Fatal(err)
	}
	d.orgDelivery(time.Now())
	d.useOrg("")
	d.provisioning(src, snap)
	d.adoption()
	byName := map[string][]string{}
	for _, o := range d.ops {
		byName[o.Metadata.Name] = append(byName[o.Metadata.Name], o.Metadata.Namespace)
	}

	tours, err := os.ReadFile("tours.js")
	if err != nil {
		t.Fatal(err)
	}
	named := regexp.MustCompile(`#/delivery/decisions/([a-z0-9-]+)`).FindAllStringSubmatch(string(tours), -1)
	spec, err := os.ReadFile("../../pkg/dashboard/frontend/e2e/tour.spec.ts")
	if err != nil {
		t.Fatal(err)
	}
	placed := regexp.MustCompile(`/api/delivery/operations/([a-z0-9-]+)/([a-z0-9-]+)`).FindAllStringSubmatch(string(spec), -1)
	if len(named) < 5 || len(placed) < 1 {
		t.Fatalf("found %d Operations named in tours.js and %d in tour.spec.ts; the patterns lost them", len(named), len(placed))
	}
	for _, m := range named {
		if len(byName[m[1]]) == 0 {
			t.Errorf("tours.js opens the decision %s, which the demo does not raise", m[1])
		}
	}
	for _, m := range placed {
		if o := d.op(m[1], m[2]); o == nil {
			t.Errorf("tour.spec.ts reads the Operation %s/%s, which the demo does not raise (it raises %s in %v)", m[1], m[2], m[2], byName[m[2]])
		}
	}
}
