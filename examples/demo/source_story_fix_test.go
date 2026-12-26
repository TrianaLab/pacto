package main

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/auditlog"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestStoryFixReachesProd is the demo story's chapters 1 to 3 and 5 (#600 M16
// phase 12), wired as main_wasm.go wires them: alice's Fix of payments-
// service's postgresql range publishes 2.2.1 (2.2.0 is already on its way,
// so the draft takes the next patch), the fleet reads it at once, the Audit
// log records her publish, and the promoter's plan holds 2.2.1 in test: the
// widened range is POTENTIAL_BREAKING on a patch bump, so the impact gate
// cannot judge it and asks team payments to accept the unknown. Once alice
// accepts it, test takes it and the promote into prod that waited for 2.2.0
// gives way to 2.2.1's, which waits for team payments.
func TestStoryFixReachesProd(t *testing.T) {
	if storyPerson != story.Alice.User {
		t.Fatalf("the agent works for %s, the demo's Alice is %s: one person, one name", storyPerson, story.Alice.User)
	}
	w := testStoryWorld(t)
	d := w.delivery
	d.flagship(w.src, time.Now())
	rev := publishStoryFix(t, w)
	held := heldInTest(d, rev.Digest)
	if held == nil || held.Status.Plan.Floor.Decision != delivery.AcceptUnknown {
		t.Fatalf("2.2.1 in test: %+v", held)
	}
	d.mu.Lock()
	d.decide(held, d.callerOf(story.Alice), delivery.AcceptUnknown, "the wider range only adds PostgreSQL 17", "recorder")
	d.mu.Unlock()
	assertProdWaitsFor(t, d, "2.2.1")
	if got := d.stage(story.Test, "payments-service").Status.Pointer; got != rev.Digest {
		t.Errorf("test runs %s, want 2.2.1 (%s)", got, rev.Digest)
	}
	pg, err := w.audit.reader.Read(auditlog.Filter{Repositories: []string{"payments-service"}, Limit: 5}, nil)
	if err != nil || len(pg.Events) == 0 || pg.Events[0].Action != "published" || pg.Events[0].Actor != story.Alice.User || pg.Events[0].Digest != rev.Digest {
		t.Fatalf("the Audit log reads %+v (%v), want alice's publish of 2.2.1 first", pg.Events, err)
	}
	// a person's other changes of a service stay what they were: an owner change is no Fix
	owner := block.Change{Kind: block.KindService, Name: "payments-service", Edit: &block.Edit{Set: map[string]any{"service.owner.team": "payments"}}}
	if fixesRange(owner) {
		t.Error("an owner change counts as a Fix")
	}
}

// heldInTest is payments-service's held operation in test toward digest, or nil.
func heldInTest(d *demoDelivery, digest string) *delivery.OperationObject {
	var held *delivery.OperationObject
	for _, o := range d.ops {
		if o.Metadata.Namespace == story.Test && o.Spec.Stage == "payments-service" && o.Spec.Params.To == digest && o.Status.Phase == delivery.PhaseHeld {
			held = o
		}
	}
	return held
}

// publishStoryFix is alice's Fix of payments-service's postgresql range,
// planned and published through the tab as main_wasm.go wires it; it
// answers the one revision the fleet folded.
func publishStoryFix(t *testing.T, w *storyWorld) fleet.RawRevision {
	t.Helper()
	d := w.delivery
	var folded []fleet.RawRevision
	tab := newTab(w.fold, w, d, func(err error) { t.Error(err) })
	tab.onRevision = func(r fleet.RawRevision) error { folded = append(folded, r); return nil }
	wr := demoBlockWriter{k: demoTabKernel(w.fold.byRef, w.fold.cur.Load, tab), who: func(*http.Request) string { return story.Alice.User }, tab: tab}

	fix := block.Change{Kind: block.KindService, Name: "payments-service", Edit: &block.Edit{Set: map[string]any{"dependencies.postgresql.compatibility": "^16.0.0 || ^17.0.0"}}}
	p, _, err := wr.Plan(nil, nil, fix)
	if err != nil || !strings.Contains(string(p.Declarations), "version: 2.2.1") || !strings.Contains(string(p.Declarations), "^16.0.0 || ^17.0.0") {
		t.Fatalf("plan: %v\n%s", err, p.Declarations)
	}
	if len(p.Files) < 2 {
		t.Errorf("the draft keeps only %d files of the bundle", len(p.Files))
	}
	ref, draft, err := wr.Publish(nil, nil, p, "")
	if err != nil || draft || ref.Version != "2.2.1" || len(folded) != 1 {
		t.Fatalf("publish: %+v %v %v, %d folded", ref, draft, err, len(folded))
	}
	return folded[0]
}

// assertProdWaitsFor checks that payments-service's only held promote into
// prod is version's, waiting for team payments.
func assertProdWaitsFor(t *testing.T, d *demoDelivery, version string) {
	t.Helper()
	var waits []string
	for _, o := range d.ops {
		if o.Spec.Stage != "payments-service" || o.Metadata.Namespace != story.Prod || o.Status.Phase != delivery.PhaseHeld {
			continue
		}
		waits = append(waits, d.Describe(t.Context(), d.stage(story.Prod, "payments-service"), o.Spec.Params.To).Bundle.Contract.Service.Version)
		if o.Status.Plan == nil || len(o.Status.Plan.Floor.Owners) != 1 || o.Status.Plan.Floor.Owners[0] != "payments" {
			t.Errorf("%s waits for %+v", version, o.Status.Plan)
		}
	}
	if len(waits) != 1 || waits[0] != version {
		t.Fatalf("prod waits for %v, want only %s", waits, version)
	}
}
