package main

import (
	"context"
	"net/http"
	"testing"
)

// TestDemoDraftsSeedAPendingDraft: the tab opens with one pending agent
// draft whose intent digest the tab's writer plans again; closing it takes
// it off the list once.
func TestDemoDraftsSeedAPendingDraft(t *testing.T) {
	w := demoBlockWriter{k: demoBlocks(nil), who: func(*http.Request) string { return "alice" }}
	s := newDemoDrafts(w)
	ds, _ := s.List(context.Background())
	if len(ds) != 1 || ds[0].ActorClass != "agent" || ds[0].Author != demoDraftAgent || ds[0].IntentDigest == "" {
		t.Fatalf("drafts = %+v", ds)
	}
	p, _, err := w.PlanPending(nil, ds[0].Change)
	if err != nil || p.IntentDigest != ds[0].IntentDigest {
		t.Fatalf("planned again: %v, %q vs %q", err, p.IntentDigest, ds[0].IntentDigest)
	}
	if err := s.Close(context.Background(), ds[0].ID, "withdrawn", "alice", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(context.Background(), ds[0].ID); err == nil {
		t.Error("a closed draft is still pending")
	}
	if err := s.Close(context.Background(), ds[0].ID, "withdrawn", "alice", ""); err == nil {
		t.Error("closed twice")
	}
}
