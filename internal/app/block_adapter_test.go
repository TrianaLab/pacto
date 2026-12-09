package app

import (
	"errors"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// TestAdapterPlannerNeedsImplements: an adapter's inferred start names the
// interface it implements, and only an adapter takes an inferred start on
// the canonical planner.
func TestAdapterPlannerNeedsImplements(t *testing.T) {
	from := block.ParseRef("reg.io/acme/pacto-inferred/idp-x/contributions:g1")
	pl := canonicalPlanner{importPlanner{NewService(nil, nil), block.KindAdapter}}
	_, err := pl.Plan(t.Context(), block.Change{Kind: block.KindAdapter, Name: "acme-xpostgres", Start: &block.Start{Inferred: &from}})
	var r *refusal.Refusal
	if !errors.As(err, &r) || r.Code != refusal.ArgumentInvalid || r.Path != "edit.implements" {
		t.Fatalf("no implements: %v", err)
	}
	if _, err := pl.Plan(t.Context(), block.Change{Kind: block.KindInterface, Name: "postgresql", Start: &block.Start{Inferred: &from}}); err == nil {
		t.Fatal("an interface took an inferred start")
	}
	if _, err := pl.Publish(t.Context(), block.Plan{Change: block.Change{Kind: block.KindAdapter, Start: &block.Start{Inferred: &from}}}, block.Approval{}); !errors.As(err, &r) {
		t.Fatalf("publish without implements: %v", err)
	}
}
