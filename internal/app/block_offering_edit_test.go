package app

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/refusal"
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

// TestAgentPublishNeverTagsAVersion: an agent's approval (MCP, --draft)
// of a bundle writes the repository's next draft-<n> tag through
// pushVersionOrDraft, the write every version-pushing planner shares, and
// never the version a person publishes (unified audit R9-14); the person
// then publishes that version.
func TestAgentPublishNeverTagsAVersion(t *testing.T) {
	e := newRevisionEnv(t)
	ctx := e.ctx(t, nil)
	pl := offeringPlanner{e.svc}
	c := objectsWrapChange(2)
	p, err := pl.Plan(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	p.Change = c
	ref, err := pl.Publish(ctx, p, block.Approval{Agent: true, OnBehalfOf: "ana"})
	if err != nil || !strings.HasPrefix(ref.Version, "draft-") {
		t.Fatalf("an agent's publish: %+v %v", ref, err)
	}
	if h, _ := e.reg.Head(t.Context(), ref.Repo+":0.1.0"); h != nil {
		t.Fatal("an agent's publish tagged the version")
	}
	if ref, err := pl.Publish(ctx, p, block.Approval{}); err != nil || ref.Version != "0.1.0" {
		t.Fatalf("the person's publish after the draft: %+v %v", ref, err)
	}
}

// TestKeyTransparencyIsOneRule: a key signs in no transparency log unless
// one is named, on every surface; a login keeps its log.
func TestKeyTransparencyIsOneRule(t *testing.T) {
	for _, tc := range []struct {
		key  string
		set  bool
		want string
	}{{"k", false, ""}, {"k", true, "https://rekor.example"}, {"", false, "https://rekor.example"}} {
		r := DeclareRequest{Signing: declareSigning{Key: tc.key, RekorURL: "https://rekor.example"}}
		r.KeyTransparency(tc.set)
		if r.Signing.RekorURL != tc.want {
			t.Errorf("%+v: %q", tc, r.Signing.RekorURL)
		}
	}
}

// TestKeyPublishWithoutDraftWritesADraft: a key names no person, so
// pacto block publish signed by a key, without --draft (a person's
// approval), writes the repository's next draft-<n> tag through the
// kernel's one gate (block.Decide), never the version (unified audit
// R12-13: three agent-key publishes without --draft wrote real tags).
func TestKeyPublishWithoutDraftWritesADraft(t *testing.T) {
	e := newRevisionEnv(t)
	e.svc.sys.keyIsPerson = false
	ctx := e.ctx(t, nil)
	k := e.svc.BlockKernel()
	c := objectsWrapChange(2)
	p, err := k.PlanChange(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	p.Kind, p.Change = c.Kind, c
	ref, err := k.Publish(ctx, p, block.Approval{OnBehalfOf: "dana"})
	if err != nil || !strings.HasPrefix(ref.Version, "draft-") {
		t.Fatalf("a key's publish: %+v %v", ref, err)
	}
	if h, _ := e.reg.Head(t.Context(), ref.Repo+":0.1.0"); h != nil {
		t.Fatal("a key's publish tagged the version")
	}
}

// TestServiceSummaryEditIsNoLifecycleChange (unified audit R12-34): a
// service.summary edit of a published service is its next version,
// published as one, never refused as a lifecycle change that asks for an
// --action.
func TestServiceSummaryEditIsNoLifecycleChange(t *testing.T) {
	e := newRevisionEnv(t)
	ctx := e.ctx(t, nil)
	k := e.svc.BlockKernel()
	c := block.Change{Kind: block.KindService, Name: "invoices", Registry: e.registry, Edit: &block.Edit{Set: map[string]any{"service.summary": "AX test"}}}
	p, err := k.PlanChange(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	p.Kind, p.Change = c.Kind, c
	if r, err := k.Publish(ctx, p, block.Approval{}); err != nil || r.Version != "0.4.0" {
		t.Fatalf("%+v %v", r, err)
	}
}

// TestFirstOfferingNamesItsOwner: the first version of an offering names
// the team that owns it, OwnerRequired at owner otherwise, as the demo
// answers; a wrapped draft writes the owner it names into its contract.
// An offering the registry holds a version of plans with no owner, and a
// plan that cannot tell whether it is the first (no registry is named, or
// the registry does not read) does not invent the refusal.
func TestFirstOfferingNamesItsOwner(t *testing.T) {
	e := newRevisionEnv(t)
	ctx := e.ctx(t, nil)
	k := e.svc.BlockKernel()
	c := objectsWrapChange(2)
	c.Owner = ""
	_, err := k.PlanChange(ctx, c)
	if r, ok := refusal.As(err); !ok || r.Code != refusal.OwnerRequired || r.Path != "owner" || r.Message != "Name the team that owns web: it is offered for the first time." {
		t.Fatalf("a first wrap with no owner: %v", err)
	}
	c.Owner = "platform"
	p, err := k.PlanChange(ctx, c)
	if err != nil || !strings.Contains(string(p.Declarations), "team: platform") {
		t.Fatalf("a first wrap with its owner: %v\n%s", err, p.Declarations)
	}
	p.Kind, p.Change = c.Kind, c
	if _, err := k.Publish(ctx, p, block.Approval{}); err != nil {
		t.Fatal(err)
	}
	c.Owner = ""
	if _, err := k.PlanChange(ctx, c); err != nil {
		t.Fatalf("a wrap of a published offering: %v", err)
	}
	c.Name = "other"
	if _, err := NewService(nil, nil).BlockKernel().PlanChange(t.Context(), c); err != nil {
		t.Fatalf("no registry: %v", err)
	}
	if _, err := k.PlanChange(e.ctx(t, func(bc *BlockCaller) { bc.Declare.Store = failingTags{e.reg} }), c); err != nil {
		t.Fatalf("a registry that does not read: %v", err)
	}
}
