package app

import (
	"bytes"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestBindingWritesTheOfferingOverlay (D2): an offering plan writes the
// overlay, once and per environment, into producers.yaml; a team's claim
// past its limit is refused with the overlay's bound as closest, and an
// overlay that widens the interface refuses the plan with OverlayWidens.
func TestBindingWritesTheOfferingOverlay(t *testing.T) {
	e := newCanonEnv(t)
	ctx := e.bindingCtx(t, nil)
	pl := offeringPlanner{e.svc}
	all := map[string]any{"properties": map[string]any{"storageGi": map[string]any{"default": 20, "maximum": 100}}}
	prod := map[string]any{"properties": map[string]any{"version": map[string]any{"x-pacto-hidden": true}}}
	p, err := pl.Plan(ctx, bindingChange("pg", map[string]any{implementsPath: ociPinned(e.iface), "adapter": ociPinned(e.adapter),
		"overlay": all, "adapters.prod.overlay": prod}))
	if err != nil {
		t.Fatal(err)
	}
	b, err := producer.ParseBinding(p.Files[producer.OfferingFile])
	if err != nil || b.Overlay == nil || b.Adapters["prod"].Overlay == nil {
		t.Fatalf("%v\n%s", err, p.Files[producer.OfferingFile])
	}
	c, err := contract.Parse(bytes.NewReader(p.Declarations))
	if err != nil {
		t.Fatal(err)
	}
	offering := block.FromBundle(block.Ref{}, c, p.Files)
	got := block.Check(ctx, block.Input{Block: offering, Values: map[string]any{"class": "small", "storageGi": 200}})
	if len(got) != 1 || got[0].Code != refusal.ParameterOutOfRange || got[0].Closest != "100" {
		t.Fatalf("a claim past the limit: %+v", got)
	}
	got = block.Check(ctx, block.Input{Block: offering, Values: map[string]any{"class": "small", "version": "16"}})
	if len(got) != 1 || got[0].Code != refusal.ParameterHidden || got[0].Closest != "17" {
		t.Fatalf("a field prod hides, set once: %+v", got)
	}
	wide := map[string]any{"properties": map[string]any{"storageGi": map[string]any{"default": 2000}}}
	p, err = pl.Plan(ctx, bindingChange("pg", map[string]any{implementsPath: ociPinned(e.iface), "adapter": ociPinned(e.adapter), "overlay": wide}))
	if !isRefusal(err, refusal.OverlayWidens) || len(p.Refusals) != 1 || p.Refusals[0].Path != "overlay.properties.storageGi.default" {
		t.Fatalf("a widening overlay: %v %+v", err, p.Refusals)
	}
}
