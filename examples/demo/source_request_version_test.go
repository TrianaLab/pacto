package main

import (
	"net/http"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// TestDemoRequestTwiceFromOneBase (B3): two requests planned from the same
// published revision never take one version. The first publish folds its
// revision; the second, planned before it, is refused as stale, and planned
// again it starts from the revision just published, one minor above it.
func TestDemoRequestTwiceFromOneBase(t *testing.T) {
	w := testStoryWorld(t)
	f := w.fold
	tab := &tabPublished{taken: w.delivery.versionsOf, onRevision: f.publish}
	k := demoTabKernel(f.byRef, f.cur.Load, tab)
	wr := demoBlockWriter{k: k, who: func(*http.Request) string { return story.Alice.User }, tab: tab}
	req := func(name string) block.Change {
		return block.Change{Kind: block.KindService, Name: "payments-webhooks", Edit: &block.Edit{Set: map[string]any{
			"add_configuration_refs": []any{map[string]any{"name": name, "ref": "oci://ghcr.io/trianalab/pacto/postgresql:16.1.0", "required": true}}}}}
	}
	plan := func(c block.Change) block.Plan {
		t.Helper()
		p, _, err := wr.Plan(nil, nil, c)
		if err != nil {
			t.Fatal(err)
		}
		p.Change = c
		return p
	}
	first, second := plan(req("first")), plan(req("second"))
	ref, _, err := wr.Publish(nil, nil, first, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := wr.Publish(nil, nil, second, ""); !isRefusalCode(err, refusal.PlanStale) {
		t.Fatalf("a plan from before %s published: %v", ref.Version, err)
	}
	again := plan(req("second"))
	ref2, _, err := wr.Publish(nil, nil, again, "")
	if err != nil || ref2.Version == ref.Version || !strings.Contains(string(again.Declarations), "name: first") {
		t.Fatalf("planned again: %s after %s, %v\n%s", ref2.Version, ref.Version, err, again.Declarations)
	}
}

func isRefusalCode(err error, code refusal.Code) bool {
	r, ok := refusal.As(err)
	return ok && r.Code == code
}

// TestDemoTabNeverFoldsAPublishedVersionTwice (cold test 6, B3): the tab's
// history is append-only, so a revision under a version already published is
// refused and folds nothing.
func TestDemoTabNeverFoldsAPublishedVersionTwice(t *testing.T) {
	folded := 0
	tab := &tabPublished{taken: func(string) []string { return []string{"1.9.0"} }, onRevision: func(fleet.RawRevision) error { folded++; return nil }}
	rev := func(v string) fleet.RawRevision {
		return fleet.RawRevision{Bundle: &contract.Bundle{Contract: &contract.Contract{Service: contract.Service{Name: "payments-webhooks", Version: v}}}}
	}
	if err := tab.fold(rev("1.9.0"), story.Alice.User); !isRefusalCode(err, refusal.VersionConflict) || folded != 0 {
		t.Fatalf("1.9.0 again: %v, folded %d", err, folded)
	}
	if err := tab.fold(rev("1.10.0"), story.Alice.User); err != nil || folded != 1 {
		t.Fatalf("1.10.0: %v, folded %d", err, folded)
	}
}

// TestDemoPublishedRevisionNamesItsOfferings (cold test 6, B2): a revision a
// person published is locked with what its configuration refs resolve to,
// so a Back up now or a Restore on it finds the offering, as on a seeded one.
func TestDemoPublishedRevisionNamesItsOfferings(t *testing.T) {
	w := testStoryWorld(t)
	f := w.fold
	w.delivery.dataStages(f.src, f.byRef)
	tab := &tabPublished{taken: w.delivery.versionsOf, onRevision: f.publish, onRelease: w.delivery.release}
	k := demoTabKernel(f.byRef, f.cur.Load, tab)
	wr := demoBlockWriter{k: k, who: func(*http.Request) string { return story.Alice.User }, tab: tab}
	c := block.Change{Kind: block.KindService, Name: "payments-webhooks", Edit: &block.Edit{Set: map[string]any{
		"add_configuration_refs": []any{map[string]any{"name": "db", "ref": "oci://ghcr.io/trianalab/pacto/postgresql:16.1.0", "required": true}}}}}
	p, _, err := wr.Plan(nil, nil, c)
	if err != nil {
		t.Fatal(err)
	}
	p.Change = c
	ref, _, err := wr.Publish(nil, nil, p, "")
	if err != nil {
		t.Fatal(err)
	}
	var got validation.ConfigRefs
	for _, r := range w.delivery.locked {
		if r.Bundle.Contract.Service.Name == "payments-webhooks" && r.Bundle.Contract.Service.Version == ref.Version {
			got = r.ConfigRefs
		}
	}
	if _, ok := got["db"]; !ok {
		t.Fatalf("%s locked with config refs %v, want db", ref.Version, got)
	}
	if (&demoDelivery{}).configRefs(nil) != nil {
		t.Error("no resolver: no refs")
	}
}
