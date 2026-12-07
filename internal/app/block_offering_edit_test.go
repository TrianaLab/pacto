package app

import (
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// TestOfferingEditPathsBesideAStart: the binding paths an offering change
// sets bind a published offering; beside any start they are
// ArgumentInvalid at edit, naming the start, never dropped.
func TestOfferingEditPathsBesideAStart(t *testing.T) {
	inferred := block.ParseRef("r/acme/pacto-inferred/xrd/services:g1")
	set := map[string]any{"adapter": "oci://r/a@sha256:1"}
	wrap := objectsWrapChange(2)
	wrap.Edit = &block.Edit{Set: set}
	for start, c := range map[string]block.Change{
		"inferred": {Kind: block.KindOffering, Name: "pg", Start: &block.Start{Inferred: &inferred}, Edit: &block.Edit{Set: set}},
		"catalog":  {Kind: block.KindOffering, Start: &block.Start{Catalog: &inferred}, Edit: &block.Edit{Set: set}},
		"import":   {Kind: block.KindOffering, Start: &block.Start{Import: &inferred}, Edit: &block.Edit{Set: set}},
		"wrap":     wrap,
	} {
		_, err := NewService(nil, nil).BlockKernel().PlanChange(t.Context(), c)
		if r, ok := refusal.As(err); !ok || r.Code != refusal.ArgumentInvalid || r.Path != "edit" || !strings.Contains(r.Message, start) {
			t.Errorf("%s: %v", start, err)
		}
	}
}
