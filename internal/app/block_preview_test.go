package app

import (
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/envoffering"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestPreviewKeepsTheReviewedPlan: a preview publishes the reviewed edit
// again as a prerelease 0.3.1-preview.<id>; the reviewed plan planned again
// has the same intent digest and publishes 0.3.1 afterwards, and the
// discard publishes right after the preview revision.
func TestPreviewKeepsTheReviewedPlan(t *testing.T) {
	e := newRevisionEnv(t)
	ctx := e.ctx(t, nil)
	pl := servicePlanner{e.svc}
	c := summarize("Invoices for every order")
	reviewed, err := pl.Plan(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	reviewed.Change, reviewed.Kind = c, block.KindService
	head := func() string {
		h, err := blockRegistry{e.svc}.Head(ctx, e.registry+"/invoices")
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	base := head() // the head the kernel binds into the reviewed intent digest
	o := contract.EnvironmentOffering{Ref: "oci://" + e.registry + "/vcluster@sha256:ab", Compatibility: "^2.0.0"}
	pv, err := block.RunPreview([]block.Plan{reviewed}, o, time.Hour, "cs-1", time.Now(),
		func(_ int, c block.Change) (block.Plan, error) {
			p, err := pl.Plan(ctx, c)
			p.Change = c
			return p, err
		},
		func(_ int, p block.Plan) (block.Ref, error) { return pl.Publish(ctx, p, block.Approval{}) })
	if err != nil || pv.Steps[0].Status != block.StepPublished {
		t.Fatalf("%v %+v", err, pv)
	}
	ref := block.ParseRef(pv.Steps[0].Ref)
	if ref.Version != "0.3.1-preview."+pv.ID || pv.Reviewed[0] != reviewed.IntentDigest {
		t.Fatalf("%+v %+v", ref, pv)
	}
	if head() != base {
		t.Fatal("the preview moved the head the reviewed plan was planned from")
	}
	again, err := pl.Plan(ctx, c)
	if err != nil || again.IntentDigest != reviewed.IntentDigest {
		t.Fatalf("the reviewed plan moved: %v %s %s", err, again.IntentDigest, reviewed.IntentDigest)
	}
	if r, err := pl.Publish(ctx, reviewed, block.Approval{}); err != nil || r.Version != "0.3.1" {
		t.Fatalf("publish after the preview: %+v %v", r, err)
	}
	dc, err := block.DiscardChange(ref)
	if err != nil {
		t.Fatal(err)
	}
	dp, err := pl.Plan(ctx, dc)
	if err != nil {
		t.Fatal(err)
	}
	dp.Change = dc
	if r, err := pl.Publish(ctx, dp, block.Approval{}); err != nil || r.Version != ref.Version+".discarded" {
		t.Fatalf("discard: %+v %v", r, err)
	}
}

// TestServicePreviewOffering: the offering is read from the caller's view
// of the fleet; with neither a view nor a registry it is NoRegistry.
func TestServicePreviewOffering(t *testing.T) {
	c := &contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: "vcluster", Version: "2.0.0", Offering: "vcluster"},
		Capabilities: []contract.Capability{{Type: contract.CapabilityExtension, Ref: envoffering.Capability}}}
	snap, err := fleet.Build(t.Context(), fleet.BuildOptions{}, fleet.NewMemorySource("oci", "oci", &fleet.Collection{Revisions: []fleet.RawRevision{
		{Bundle: &contract.Bundle{Contract: c}, Domain: "acme", RequestedRef: "oci://r/vcluster:2.0.0", Digest: "sha256:ab"}}}))
	if err != nil {
		t.Fatal(err)
	}
	s := &Service{}
	o, err := s.PreviewOffering(WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Fleet: snap}}), "", "")
	if err != nil || o.Ref != "oci://r/vcluster@sha256:ab" || o.Compatibility != "^2.0.0" {
		t.Fatalf("%v %+v", err, o)
	}
	if _, err := s.PreviewOffering(WithBlockCaller(t.Context(), BlockCaller{}), "", ""); !isRefusal(err, refusal.NoRegistry) {
		t.Fatalf("%v", err)
	}
}
