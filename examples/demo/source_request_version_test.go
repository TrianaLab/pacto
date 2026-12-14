package main

import (
	"net/http"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/refusal"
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
