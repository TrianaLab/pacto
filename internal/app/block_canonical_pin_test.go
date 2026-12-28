package app

import (
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestCanonicalEditPublishPinsImplements: a publish of an adapter edit pins
// its implements as the plan does, so another interface is refused there
// too; an adapter the registry holds no revision of is left to the draft,
// which refuses what does not read.
func TestCanonicalEditPublishPinsImplements(t *testing.T) {
	e, _, _, _ := adapterRefsEnv(t)
	ctx := e.ctx(t, nil)
	other := "oci://" + e.registry + "/interfaces/other:1.0.0@sha256:" + strings.Repeat("0", 64)
	c := block.Change{Kind: block.KindAdapter, Name: "cache-valkey", Registry: e.registry, Edit: &block.Edit{Set: map[string]any{"implements": other}}}
	if _, err := publishCanonicalEdit(ctx, e.svc, block.Plan{Change: c}, block.Approval{}); !isRefusal(err, refusal.ArgumentInvalid) {
		t.Fatalf("a publish implementing another interface: %v", err)
	}
	none := c
	none.Name = "no-such-adapter"
	if got, err := e.svc.pinImplements(ctx, none); err != nil || got.Edit.Set["implements"] != other {
		t.Fatalf("an adapter with no published revision: %v %+v", err, got)
	}
}

// atRegistryDetail is an edit's impact detail: it names the consumers it reaches.
type atRegistryDetail struct{}

func (atRegistryDetail) AtRegistry(string) any { return nil }

// TestShownPlanDropsAnEditsImpactDetail: a refused plan keeps no impact
// detail that names the consumers an edit reaches.
func TestShownPlanDropsAnEditsImpactDetail(t *testing.T) {
	p := ShownPlan(block.Plan{Refusals: []refusal.Refusal{*refusal.New(refusal.ArgumentInvalid, "x", "refused")}, Detail: atRegistryDetail{}})
	if p.Detail != nil {
		t.Fatalf("a refused plan keeps its impact detail: %+v", p.Detail)
	}
}
