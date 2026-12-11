package app

import (
	"testing"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// TestOfferingRetireIsPublishedFromItsFolder: a retire of an offering is a
// lifecycle change of its contract, so the kernel never publishes it: a
// person publishes the next version from the offering's folder, as a
// service's.
func TestOfferingRetireIsPublishedFromItsFolder(t *testing.T) {
	p := block.Plan{Change: block.Change{Kind: block.KindOffering, Name: "pg", Action: block.ActionRetire}}
	_, err := offeringPlanner{}.Publish(t.Context(), p, block.Approval{})
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ArgumentInvalid || r.Message != block.LifecycleFromFolder {
		t.Fatal(err)
	}
}
