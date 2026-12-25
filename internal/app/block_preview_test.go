package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/envoffering"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// previewEnvironmentOf is the environment named preview-<id> in the bundle
// at ref, and the bundle's version.
func previewEnvironmentOf(t *testing.T, s *Service, ref block.Ref, id string) (*contract.Environment, string) {
	t.Helper()
	b, err := s.store(DeclareRequest{}).Pull(t.Context(), ref.Repo+"@"+ref.Digest)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range b.Contract.Environments {
		if e.Name == block.PreviewEnvironment(id) {
			return &e, b.Contract.Service.Version
		}
	}
	return nil, b.Contract.Service.Version
}

// runPreview previews reviewed through k under ctx.
func runPreview(t *testing.T, ctx context.Context, k *block.Kernel, reviewed block.Plan, o contract.EnvironmentOffering) block.Preview {
	t.Helper()
	pv, err := block.RunPreview([]block.Plan{reviewed}, o, time.Hour, "cs-1", time.Now(),
		func(_ int, c block.Change) (block.Plan, error) {
			p, err := k.PlanChange(ctx, c)
			p.Kind, p.Change = c.Kind, c
			return p, err
		},
		func(_ int, p block.Plan) (block.Ref, error) { return k.Publish(ctx, p, block.Approval{}) })
	if err != nil || pv.Steps[0].Status != block.StepPublished {
		t.Fatalf("%v %+v", err, pv)
	}
	return pv
}

// environmentsDropper is a contract editor that drops every environment,
// as remove_environments does for the one a preview added.
func environmentsDropper(_ context.Context, dir string, _ map[string]any, _ *fleet.FleetSnapshot) (any, error) {
	p := filepath.Join(dir, DefaultContractPath)
	raw, err := os.ReadFile(p)
	if err == nil {
		raw, err = producer.SetYAML(raw, []string{"environments"}, nil)
	}
	if err != nil {
		return nil, err
	}
	return nil, os.WriteFile(p, raw, 0o600)
}

// TestPreviewKeepsANewService: a new service from scratch previews as the
// prerelease 1.0.0-preview.<id> declaring the preview's environment; the
// repository's head stays empty, the reviewed plan planned again has the
// same intent digest, an extend publishes the next revision
// 1.0.0-preview.<id>.1 and the discard publishes right after it, with no
// published version beside either, and the reviewed plan publishes 1.0.0
// afterwards.
func TestPreviewKeepsANewService(t *testing.T) {
	e := newRevisionEnv(t)
	ctx := e.ctx(t, func(c *BlockCaller) { c.EditContract = environmentsDropper })
	k := e.svc.BlockKernel()
	c := block.Change{Kind: block.KindService, Name: "gw", Registry: e.registry, Owner: "team-edge", Start: &block.Start{Scratch: &block.Scratch{}}}
	reviewed, err := k.PlanChange(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	reviewed.Kind, reviewed.Change = c.Kind, c
	o := contract.EnvironmentOffering{Ref: "oci://" + e.registry + "/vcluster@sha256:ab", Compatibility: "^2.0.0"}
	pv := runPreview(t, ctx, k, reviewed, o)
	ref := block.ParseRef(pv.Steps[0].Ref)
	if env, v := previewEnvironmentOf(t, e.svc, ref, pv.ID); ref.Version != "1.0.0-preview."+pv.ID || v != ref.Version || env == nil || env.Lifetime != contract.EnvironmentTemporary {
		t.Fatalf("%+v %v %s", ref, env, v)
	}
	if h, err := (blockRegistry{e.svc}).Head(ctx, e.registry+"/gw"); err != nil || h != "" {
		t.Fatalf("the preview became the head: %q %v", h, err)
	}
	if again, err := k.PlanChange(ctx, c); err != nil || again.IntentDigest != reviewed.IntentDigest {
		t.Fatalf("the reviewed plan moved: %v %s %s", err, again.IntentDigest, reviewed.IntentDigest)
	}
	xc, _ := block.ExtendChange(ref, "2026-12-31T00:00:00Z")
	discardThroughKernel(t, ctx, k, publishThroughKernel(t, ctx, k, xc, ref.Version+".1"))
	if r, err := k.Publish(ctx, reviewed, block.Approval{}); err != nil || r.Version != "1.0.0" {
		t.Fatalf("publish after the preview: %+v %v", r, err)
	}
	if prev, err := (blockRegistry{e.svc}).Previous(ctx, block.Ref{Repo: e.registry + "/gw", Version: "1.0.0"}); err != nil || prev.Digest != "" {
		t.Fatalf("a preview is a previous version: %+v %v", prev, err)
	}
}

// discardThroughKernel: the discard of the preview revision at ref plans
// and publishes right after it through k.
func discardThroughKernel(t *testing.T, ctx context.Context, k *block.Kernel, ref block.Ref) {
	t.Helper()
	dc, _ := block.DiscardChange(ref)
	publishThroughKernel(t, ctx, k, dc, ref.Version+".discarded")
}

// publishThroughKernel: preview change c plans and publishes version
// through k, answering its ref.
func publishThroughKernel(t *testing.T, ctx context.Context, k *block.Kernel, c block.Change, version string) block.Ref {
	t.Helper()
	p, err := k.PlanChange(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	p.Kind, p.Change = c.Kind, c
	r, err := k.Publish(ctx, p, block.Approval{})
	if err != nil || r.Version != version {
		t.Fatalf("%s: %+v %v", version, r, err)
	}
	return r
}

// TestPreviewKeepsAClaim: a new service the declare engine drafts (an
// external system claimed) previews as 0.1.0-preview.<id> with the
// preview's environment; the reviewed claim planned again has the same
// intent digest and publishes 0.1.0 afterwards, the preview's revision no
// baseline of it.
func TestPreviewKeepsAClaim(t *testing.T) {
	e := newDeclareEnv(t)
	e.withOwnerPolicy(t)
	e.login(personToken("admin@acme.com"))
	ctx, k := kernelCtx(t.Context(), claimBase(e)), e.svc.BlockKernel()
	c := claimChange(e)
	reviewed, err := k.PlanChange(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	reviewed.Kind, reviewed.Change = c.Kind, c
	pv := runPreview(t, ctx, k, reviewed, contract.EnvironmentOffering{Ref: "oci://r/vcluster@sha256:ab", Compatibility: "^2.0.0"})
	ref := block.ParseRef(pv.Steps[0].Ref)
	if env, _ := previewEnvironmentOf(t, e.svc, ref, pv.ID); ref.Version != firstDeclaration+"-preview."+pv.ID || env == nil {
		t.Fatalf("%+v %v", ref, env)
	}
	if again, err := k.PlanChange(ctx, c); err != nil || again.IntentDigest != reviewed.IntentDigest {
		t.Fatalf("the reviewed plan moved: %v %s %s", err, again.IntentDigest, reviewed.IntentDigest)
	}
	if r, err := k.Publish(ctx, reviewed, block.Approval{}); err != nil || r.Version != firstDeclaration || r.Digest == "" {
		t.Fatalf("publish after the preview: %+v %v", r, err)
	}
}

// TestGoldenPathRequestPreview: a golden path's create request carries the
// preview's id and environments; one with no preview carries none.
func TestGoldenPathRequestPreview(t *testing.T) {
	c := block.Change{Kind: block.KindGoldenPath, Name: "gw", Start: &block.Start{GoldenPath: &block.Ref{Repo: "r/shared-gateway", Digest: "sha256:1"}}}
	cs, _ := block.PreviewChanges([]block.Change{c}, "ab", map[string]any{"name": "preview-ab"})
	req, err := goldenPathRequest(WithBlockCaller(t.Context(), BlockCaller{}), cs[0])
	if err != nil || req.Preview != "ab" || len(req.PreviewEnvironments) != 1 || !strings.HasPrefix(req.Create.Path, "oci://") {
		t.Fatalf("%v %+v", err, req)
	}
	if req, _ := goldenPathRequest(WithBlockCaller(t.Context(), BlockCaller{}), c); req.Preview != "" || req.PreviewEnvironments != nil {
		t.Fatalf("%+v", req)
	}
}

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
	discardThroughPlanner(t, ctx, pl, ref)
}

// discardThroughPlanner: the discard of the preview revision at ref plans
// and publishes right after it through pl.
func discardThroughPlanner(t *testing.T, ctx context.Context, pl servicePlanner, ref block.Ref) {
	t.Helper()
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

// TestPreviewRunsAGoldenPath (cold test r13 B4): a service created from a
// golden path previews like every other start the help names: the
// preview's environment is preview metadata, outside the golden path's
// edit paths, so its plan is not refused and its revision declares the
// environment; the reviewed plan planned again keeps its intent digest.
func TestPreviewRunsAGoldenPath(t *testing.T) {
	e := newCreateEnv(t, nil)
	e.at()
	e.withOwnerPolicy(t)
	legacy := e.createReq(t, OfferingPick{Offering: "postgresql", Values: map[string]any{"storageGi": 40}}, OfferingPick{Offering: "redis", Values: map[string]any{"memoryMi": 128}})
	legacy.Create.Trust = e.signPath(t)
	base := claimBase(e.declareEnv)
	from := *legacy.Create
	from.Path, from.Owner, from.Offerings = "", "", nil
	base.Create = &from
	c := block.Change{Kind: block.KindGoldenPath, Name: "invoices", Registry: e.host + "/acme", Owner: "billing", Start: &block.Start{GoldenPath: ptr(block.ParseRef(e.path))},
		Edit: &block.Edit{Values: map[string]any{"postgresql": map[string]any{"storageGi": 40}, "redis": map[string]any{"memoryMi": 128}}}}
	ctx, k := kernelCtx(t.Context(), base), e.svc.BlockKernel()
	e.login(personToken("admin@acme.com"))
	reviewed, err := k.PlanChange(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	reviewed.Kind, reviewed.Change = c.Kind, c
	pv := runPreview(t, ctx, k, reviewed, contract.EnvironmentOffering{Ref: "oci://r/vcluster@sha256:ab", Compatibility: "^2.0.0"})
	ref := block.ParseRef(pv.Steps[0].Ref)
	if env, _ := previewEnvironmentOf(t, e.svc, ref, pv.ID); env == nil || !strings.Contains(ref.Version, "-preview."+pv.ID) {
		t.Fatalf("%+v %v", ref, env)
	}
	if again, err := k.PlanChange(ctx, c); err != nil || again.IntentDigest != reviewed.IntentDigest {
		t.Fatalf("the reviewed plan moved: %v", err)
	}
}
