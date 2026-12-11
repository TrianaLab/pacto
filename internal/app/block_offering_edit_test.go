package app

import (
	"io/fs"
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

// TestWrapPublishes: a wrapped draft publishes from its plan, as every
// other start does: signed by the caller to <registry>/<name> at the
// version the draft pins, with every drafted file, while its files keep
// the reviewed intent digest.
func TestWrapPublishes(t *testing.T) {
	e := newRevisionEnv(t)
	ctx := e.ctx(t, nil)
	pl := offeringPlanner{e.svc}
	c := objectsWrapChange(2)
	p, err := pl.Plan(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	p.Change = c
	ref, err := pl.Publish(ctx, p, block.Approval{})
	if err != nil || ref.Repo != e.registry+"/web" || ref.Version != "0.1.0" || ref.Digest == "" {
		t.Fatalf("%+v %v", ref, err)
	}
	b, err := e.reg.Pull(t.Context(), ref.Repo+"@"+ref.Digest)
	if err != nil || b.Contract.Service.Offering != "web" {
		t.Fatalf("the published offering: %+v %v", b, err)
	}
	if _, err := fs.Stat(b.FS, block.ProducersFile); err != nil {
		t.Fatalf("the producers file was not published: %v", err)
	}
	if _, err := pl.Publish(ctx, p, block.Approval{}); !isRefusal(err, refusal.VersionConflict) {
		t.Fatalf("a second publish: %v", err)
	}
}
