package main

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/facts"
)

// TestPreviewNeverMovesLiveFacts is R17-02 (rule 7, the registry's unmoved relations): a draft running in a temporary
// environment is the reader's trial, never the fleet's state. Every fact an unmoved relation names reads the same over
// every live scope (the fleet, the service's team, the service, each live environment of it) with the preview running as
// without it: an unpublished draft in a preview turned payments-webhooks' live Runtime conforms to Problem and raised the
// To do by one, even after the draft was published.
func TestPreviewNeverMovesLiveFacts(t *testing.T) {
	const svc = "payments-webhooks"
	srv, h, w := reachDemoWith(t, func(o *dashboard.Options, w *storyWorld) { w.delivery.wire(o) })
	if err := w.delivery.SetPersona("alice", false); err != nil {
		t.Fatal(err)
	}
	var unmoved []facts.Relation
	for _, r := range facts.Relations() {
		if r.Kind == facts.RelUnmoved {
			unmoved = append(unmoved, r)
		}
	}
	if len(unmoved) == 0 {
		t.Fatal("the registry declares no unmoved relation")
	}
	read := func() map[string][]string {
		q := w.fold.cur.Load()
		in := facts.Input{Q: q, Live: srv.FactsLive(context.Background(), q)}
		out := map[string][]string{}
		for _, r := range unmoved {
			for _, s := range []facts.Scope{{}, {Team: "team:payments"}, {Service: svc}, {Object: svc}, {Object: svc + "/test"}, {Object: svc + "/prod"}} {
				f, err := facts.Compute(in, r.Key, s)
				if err != nil {
					continue // a scope the key takes no field of
				}
				out[r.Key+" "+s.Object+s.Team+s.Service] = slices.DeleteFunc(slices.Clone(f.Rows), temporaryRow)
			}
		}
		return out
	}
	before := read()
	change := offeringChange(t, w.fold.cur.Load(), svc, "cache")
	var plan struct {
		IntentDigest string `json:"intentDigest"`
	}
	post(t, h, "/api/block/plan", change, &plan)
	var pv block.Preview
	post(t, h, "/api/block/preview", dashboard.BlockPreviewInput{Changes: []dashboard.BlockPublishInput{{BlockChangeInput: change, IntentDigest: plan.IntentDigest}}}, &pv)
	if len(pv.Steps) == 0 {
		t.Fatalf("no preview started: %+v", pv)
	}
	if err := w.fold.fold(); err != nil {
		t.Fatal(err)
	}
	after := read()
	for k, was := range before {
		if !slices.Equal(was, after[k]) {
			t.Errorf("%s moved with a preview running: %q, was %q", k, after[k], was)
		}
	}
}

// temporaryRow: a row about a temporary environment (a preview's own), which a preview may add
func temporaryRow(r string) bool { return strings.Contains(r, "preview-") }
