package app

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// sourceCtx is the catalog env's caller, reading facts that allow *.acme.io
// and the hosts given, and trust the env's signing key for kind source.
func sourceCtx(t *testing.T, e *catEnv, hosts ...string) context.Context {
	c := BlockCallerOf(e.ctx(t))
	pub, err := os.ReadFile(filepath.Join(filepath.Dir(e.signKey), "cosign.pub"))
	if err != nil {
		t.Fatal(err)
	}
	c.Facts = block.Facts{Read: true, TrustFromCluster: true, Trust: &block.Trust{Sources: block.SourceSettings{AllowedHosts: append([]string{"*.acme.io"}, hosts...)},
		Publishers: []block.Publisher{{Key: string(pub), Kinds: []block.Kind{block.KindSource}}}}}
	return WithBlockCaller(t.Context(), c)
}

func sourceChange(e *catEnv, name string, values map[string]any) block.Change {
	return block.Change{Kind: block.KindSource, Name: name, Registry: e.registry, Edit: &block.Edit{Values: values}}
}

// publishSource plans and publishes one source instance.
func publishSource(t *testing.T, e *catEnv, ctx context.Context, c block.Change) block.Ref {
	t.Helper()
	k := e.svc.BlockKernel()
	p, err := k.PlanChange(ctx, c)
	if err != nil {
		t.Fatalf("plan %s: %v", c.Name, err)
	}
	r, err := k.Publish(ctx, p, block.Approval{})
	if err != nil {
		t.Fatalf("publish %s: %v", c.Name, err)
	}
	return r
}

var argoProd = map[string]any{"type": "argocd", "url": "https://argo.acme.io", "project": "payments", "cluster": "eu-prod", "namespace": "payments"}

// TestSourcePublishPinsDigest (KB-S14-2): a source publishes signed, as
// its next version, answered by digest; the next plan of the same name
// reads it back.
func TestSourcePublishPinsDigest(t *testing.T) {
	e := newCatEnv(t, false)
	ctx := sourceCtx(t, e)
	r := publishSource(t, e, ctx, sourceChange(e, "argo-prod", argoProd))
	if r.Repo != e.registry+"/pacto-sources" || r.Version != "argo-prod.1" || !strings.HasPrefix(r.Digest, "sha256:") {
		t.Fatalf("ref %+v", r)
	}
	if refs, err := e.reg.Referrers(t.Context(), r.Repo, r.Digest, delivery.BundleMediaType); err != nil || len(refs) == 0 {
		t.Fatalf("the source carries no signature: %v %v", refs, err)
	}
	moved := map[string]any{"type": "argocd", "url": "https://argo.acme.io", "project": "payments", "cluster": "eu-prod", "namespace": "orders"}
	if r2 := publishSource(t, e, ctx, sourceChange(e, "argo-prod", moved)); r2.Version != "argo-prod.2" || r2.Digest == r.Digest {
		t.Fatalf("second version %+v", r2)
	}
	all, head, err := e.svc.sourceInstances(ctx, r.Repo)
	if err != nil || len(all) != 1 || all[0].Doc["namespace"] != "orders" || head["argo-prod"] != 2 {
		t.Fatalf("%v %v %v", all, head, err)
	}
}

// TestSourceDeleteListsNoMore: an applier whose delivery clusters are
// unread is in use; a deleted source lists no more.
func TestSourceDeleteListsNoMore(t *testing.T) {
	e := newCatEnv(t, false)
	ctx := sourceCtx(t, e)
	r := publishSource(t, e, ctx, sourceChange(e, "argo-prod", argoProd))
	del := sourceChange(e, "argo-prod", nil)
	del.Action = block.ActionDelete
	if _, err := e.svc.BlockKernel().PlanChange(ctx, del); !isSourceRefusal(err, refusal.BlockInUse) || !strings.Contains(err.Error(), "the clusters Pacto delivers to was not read") {
		t.Fatalf("an applier whose delivery clusters are unread is in use: %v", err)
	}
	publishSource(t, e, ctx, sourceChange(e, "k8s", map[string]any{"type": "kubernetes", "member": "eu-prod"}))
	del.Name = "k8s"
	if p, err := e.svc.BlockKernel().PlanChange(ctx, del); err != nil || len(p.NeedsPerson) != 0 {
		t.Fatalf("deleting a plain source needs no person (A5): %v %v", p.NeedsPerson, err)
	}
	if r3 := publishSource(t, e, ctx, del); r3.Version != "k8s.2" {
		t.Fatalf("delete %+v", r3)
	}
	if all, _, _ := e.svc.sourceInstances(ctx, r.Repo); len(all) != 1 || all[0].Name != "argo-prod" {
		t.Fatalf("a deleted source still lists: %v", all)
	}
}

// TestSourcePlanApplierOverlap (A5, conformance row "applier overlap"): a
// Flux source over the namespace an Argo CD source claims is refused with
// ApplierOverlap naming both.
func TestSourcePlanApplierOverlap(t *testing.T) {
	e := newCatEnv(t, false)
	ctx := sourceCtx(t, e)
	publishSource(t, e, ctx, sourceChange(e, "argo-prod", argoProd))
	p, err := e.svc.BlockKernel().PlanChange(ctx, sourceChange(e, "flux-prod", map[string]any{"type": "flux", "cluster": "eu-prod", "namespace": "payments"}))
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ApplierOverlap || p.IntentDigest != "" || !strings.Contains(r.Message, "argocd source argo-prod") {
		t.Fatalf("%+v %v", p, err)
	}
}

// TestSourcePlanAnswersScopes (R15-forms): a source plan given the scopes a
// form offers answers, from the instances it judges overlap against, each
// one another applier holds and the first free one, refused plan or not.
func TestSourcePlanAnswersScopes(t *testing.T) {
	e := newCatEnv(t, false)
	ctx := sourceCtx(t, e)
	publishSource(t, e, ctx, sourceChange(e, "argo-prod", argoProd))
	c := sourceChange(e, "flux-prod", map[string]any{"type": "flux", "cluster": "eu-prod", "namespace": "payments"})
	c.Scopes = &block.ScopeQuery{Clusters: []string{"eu-prod", "hub"}, Namespaces: []string{"*", "payments"}}
	p, _ := e.svc.BlockKernel().PlanChange(ctx, c)
	d, _ := p.Detail.(block.SourceDetail)
	if d.Scopes == nil || len(d.Scopes.Held) != 2 || d.Scopes.Held[1] != (block.SourceHold{Cluster: "eu-prod", Namespace: "payments", By: "argo-prod", Type: "argocd"}) || *d.Scopes.Free != (block.SourceScope{Cluster: "hub", Namespace: "payments"}) {
		t.Fatalf("scopes: %+v", d.Scopes)
	}
}

// TestSourceDeleteInUse (conformance row "source in use"): deleting the
// registry source of the registry the installation publishes to is
// BlockInUse at plan and at publish; a source nothing reads is deleted.
func TestSourceDeleteInUse(t *testing.T) {
	e := newCatEnv(t, false)
	ctx := sourceCtx(t, e)
	publishSource(t, e, ctx, sourceChange(e, "home", map[string]any{"type": "registry", "ref": e.registry}))
	publishSource(t, e, ctx, sourceChange(e, "mirror", map[string]any{"type": "registry", "ref": e.host + "/mirror"}))
	k := e.svc.BlockKernel()
	del := sourceChange(e, "home", nil)
	del.Action = block.ActionDelete
	if _, err := k.PlanChange(ctx, del); !isSourceRefusal(err, refusal.BlockInUse) {
		t.Fatalf("plan %v", err)
	}
	del.Name = "mirror"
	publishSource(t, e, ctx, del)
	del.Name = "gone"
	if _, err := k.PlanChange(ctx, del); !isSourceRefusal(err, refusal.BlockInUse) || !strings.Contains(err.Error(), "holds no source gone") {
		t.Fatalf("a missing source is unknown, never free: %v", err)
	}
}

// TestSourcePlanRefusals: no registry, a bad name, a host outside the
// settings, unread instances and a stale plan.
func TestSourcePlanRefusals(t *testing.T) {
	e := newCatEnv(t, false)
	ctx := sourceCtx(t, e)
	k := e.svc.BlockKernel()
	c := sourceChange(e, "bs", map[string]any{"type": "backstage", "url": "https://backstage.evil.example"})
	if _, err := k.PlanChange(ctx, c); !isSourceRefusal(err, refusal.HostNotAllowed) {
		t.Fatal(err)
	}
	c.Registry = ""
	if _, err := k.PlanChange(ctx, c); !isSourceRefusal(err, refusal.NoRegistry) {
		t.Fatal(err)
	}
	c = sourceChange(e, "Bad.Name", argoProd)
	if _, err := k.PlanChange(ctx, c); !isSourceRefusal(err, refusal.NameInvalid) {
		t.Fatal(err)
	}
	c = sourceChange(e, "argo-prod", argoProd)
	p, err := k.PlanChange(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	publishSource(t, e, ctx, c)
	if _, err := (sourcePlanner{e.svc}).Publish(ctx, p, block.Approval{}); !isSourceRefusal(err, refusal.PlanStale) {
		t.Fatalf("stale %v", err)
	}
	unsigned := BlockCallerOf(ctx)
	unsigned.Declare.Signing = declareSigning{Draft: true}
	t.Setenv("SIGSTORE_ID_TOKEN", "")
	c.Name = "argo-two"
	c.Edit.Values = map[string]any{"type": "kubernetes", "member": "eu-prod"}
	uctx := WithBlockCaller(t.Context(), unsigned)
	p, err = k.PlanChange(uctx, c)
	if err != nil {
		t.Fatal(err)
	}
	// no signer names no person, so the kernel's gate (block.Decide) hands
	// the plan to one (unified audit R12-13)
	if _, err := k.Publish(uctx, p, block.Approval{}); !isSourceRefusal(err, refusal.SettingNeedsPerson) {
		t.Fatalf("unsigned %v", err)
	}
	// past the gate the planner still never writes an unsigned source, nor
	// one whose signer does not load
	if _, err := (sourcePlanner{e.svc}).Publish(uctx, p, block.Approval{}); !isSourceRefusal(err, refusal.SignerUnverified) {
		t.Fatalf("unsigned past the gate %v", err)
	}
	missing := BlockCallerOf(ctx)
	missing.Declare.Signing = declareSigning{Key: filepath.Join(t.TempDir(), "missing.key")}
	if _, err := (sourcePlanner{e.svc}).Publish(WithBlockCaller(t.Context(), missing), p, block.Approval{}); err == nil {
		t.Fatal("a signer that does not load published")
	}
}

// TestSourceInstancesUnreadable: a repository the registry cannot answer,
// a tag that names nothing and a layer that is no document are errors,
// never fewer instances.
func TestSourceInstancesUnreadable(t *testing.T) {
	e := newCatEnv(t, false)
	ctx := sourceCtx(t, e)
	repo := e.registry + "/pacto-sources"
	d, err := e.reg.Write(t.Context(), repo, publish.Blob(sourceType, []byte("not json"), nil))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.reg.Tag(t.Context(), repo, d, "broken.1"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.svc.sourceInstances(ctx, repo); err == nil || !strings.Contains(err.Error(), "no source document") {
		t.Fatal(err)
	}
	if _, err := e.svc.readSource(ctx, e.reg, repo, "missing.1"); err == nil {
		t.Fatal("a missing tag read")
	}
	if _, err := e.svc.BlockKernel().PlanChange(ctx, sourceChange(e, "x", argoProd)); !isSourceRefusal(err, refusal.RegistryUnreadable) {
		t.Fatal(err)
	}
	if _, _, err := e.svc.sourceInstances(ctx, "bad repo"); err == nil {
		t.Fatal("an unreadable repository listed")
	}
}

// TestSourceInstancesBounded: past block.MaxSources names the instances
// are read in part, an error.
func TestSourceInstancesBounded(t *testing.T) {
	e := newCatEnv(t, false)
	repo := e.registry + "/pacto-sources"
	d, err := e.reg.Write(t.Context(), repo, publish.Blob(sourceType, []byte("{}"), nil))
	if err != nil {
		t.Fatal(err)
	}
	for i := range block.MaxSources + 1 {
		if err := e.reg.Tag(t.Context(), repo, d, "s"+strconv.Itoa(i)+".1"); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := e.svc.sourceInstances(sourceCtx(t, e), repo); err == nil || !strings.Contains(err.Error(), "more than the") {
		t.Fatal(err)
	}
}

func isSourceRefusal(err error, code refusal.Code) bool {
	r, ok := refusal.As(err)
	return ok && r.Code == code
}

// failingRegistry fails the calls its flags name.
type failingRegistry struct {
	publish.Registry
	write, layer, tags bool
}

func (f failingRegistry) Write(ctx context.Context, repo string, a publish.Artifact) (string, error) {
	if f.write {
		return "", errors.New("write refused")
	}
	return f.Registry.Write(ctx, repo, a)
}

func (f failingRegistry) Layer(ctx context.Context, repo, digest string) ([]byte, map[string]string, error) {
	if f.layer {
		return nil, nil, errors.New("layer refused")
	}
	return f.Registry.Layer(ctx, repo, digest)
}

func (f failingRegistry) Tags(ctx context.Context, repo string) ([]string, error) {
	if f.tags {
		return nil, errors.New("tags refused")
	}
	return f.Registry.Tags(ctx, repo)
}

// TestSourceWriteFailures: a registry that refuses the write, the read
// back or the listing, a signer that cannot load, and the in-use read of a
// change that names its registry only in the caller.
func TestSourceWriteFailures(t *testing.T) {
	e := newCatEnv(t, false)
	ctx := sourceCtx(t, e)
	k := e.svc.BlockKernel()
	k8s := sourceChange(e, "k8s", map[string]any{"type": "kubernetes", "member": "eu-prod"})
	p, err := k.PlanChange(ctx, k8s)
	if err != nil {
		t.Fatal(err)
	}
	use := func(f failingRegistry) {
		f.Registry = e.reg
		e.svc.sys.publishRegistry = func() publish.Registry { return f }
	}
	use(failingRegistry{write: true})
	if _, err := k.Publish(ctx, p, block.Approval{}); !isSourceRefusal(err, refusal.RegistryUnreadable) {
		t.Fatalf("write %v", err)
	}
	use(failingRegistry{tags: true})
	if _, err := (sourcePlanner{e.svc}).Publish(ctx, p, block.Approval{}); !isSourceRefusal(err, refusal.RegistryUnreadable) {
		t.Fatalf("listing %v", err)
	}
	use(failingRegistry{})
	bad := BlockCallerOf(ctx)
	bad.Declare.Signing.Key = filepath.Join(t.TempDir(), "missing.key")
	if _, err := k.Publish(WithBlockCaller(t.Context(), bad), p, block.Approval{}); err == nil {
		t.Fatal("a missing key signed")
	}
	if r, err := k.Publish(ctx, p, block.Approval{OnBehalfOf: "ana@acme.com"}); err != nil || r.Version != "k8s.1" {
		t.Fatalf("%+v %v", r, err)
	}
	use(failingRegistry{layer: true})
	if _, err := e.svc.readSource(ctx, failingRegistry{Registry: e.reg, layer: true}, e.registry+"/pacto-sources", "k8s.1"); err == nil {
		t.Fatal("an unreadable layer read")
	}
	use(failingRegistry{})
	del := sourceChange(e, "k8s", nil)
	del.Action, del.Registry = block.ActionDelete, ""
	caller := BlockCallerOf(ctx)
	caller.Declare.Registry = e.registry
	if _, err := k.PlanChange(WithBlockCaller(t.Context(), caller), del); err != nil {
		t.Fatalf("delete with the caller's registry: %v", err)
	}
	use(failingRegistry{tags: true})
	if _, err := k.PlanChange(WithBlockCaller(t.Context(), caller), del); !isSourceRefusal(err, refusal.BlockInUse) {
		t.Fatalf("unread instances are in use: %v", err)
	}
}

// TestBlockListSourcesPagesInstances (amendment 2026-11-27): pacto block
// list --kind source lists instances, two of one type apart, paged by a
// cursor; an unreadable repository is a partial page and a bad cursor or
// no registry is refused.
func TestBlockListSourcesPagesInstances(t *testing.T) {
	e := newCatEnv(t, false)
	ctx := sourceCtx(t, e)
	argoWeb := map[string]any{"type": "argocd", "url": "https://argo.acme.io", "project": "web", "cluster": "eu-prod", "namespace": "web"}
	publishSource(t, e, ctx, sourceChange(e, "argo-payments", argoProd))
	publishSource(t, e, ctx, sourceChange(e, "argo-web", argoWeb))
	k := e.svc.BlockKernel()
	page, err := k.List(ctx, block.ListQuery{Kind: block.KindSource, Registry: e.registry, Limit: 1})
	if err != nil || len(page.Blocks) != 1 || page.Next != "1" || page.Blocks[0].Name != "argo-payments" ||
		page.Blocks[0].Ref.Version != "argo-payments.1" || !strings.Contains(string(page.Blocks[0].Files["source.json"]), `"argocd"`) {
		t.Fatalf("first page %+v, %v", page, err)
	}
	if page, err = k.List(ctx, block.ListQuery{Kind: block.KindSource, Registry: e.registry, Cursor: page.Next}); err != nil || len(page.Blocks) != 1 || page.Next != "" {
		t.Fatalf("second page %+v, %v", page, err)
	}
	if _, err := k.List(ctx, block.ListQuery{Kind: block.KindSource, Registry: e.registry, Cursor: "9"}); err == nil {
		t.Error("a cursor past the end was answered")
	}
	if page, _ := k.List(ctx, block.ListQuery{Kind: block.KindSource, Registry: "bad registry"}); page.Partial == "" {
		t.Error("an unreadable repository listed nothing as fine")
	}
	if _, err := k.List(WithBlockCaller(t.Context(), BlockCaller{}), block.ListQuery{Kind: block.KindSource}); !isSourceRefusal(err, refusal.NoRegistry) {
		t.Errorf("no registry: %v", err)
	}
}

// TestSourceDeleteFederationNeedsPerson (A5): deleting a federation
// credential needs a person.
func TestSourceDeleteFederationNeedsPerson(t *testing.T) {
	e := newCatEnv(t, false)
	ctx := sourceCtx(t, e)
	publishSource(t, e, ctx, sourceChange(e, "child", map[string]any{"type": "pacto-installation", "url": "https://child.acme.io",
		"token": map[string]any{"secretKeyRef": map[string]any{"name": "child", "key": "token"}}}))
	del := sourceChange(e, "child", nil)
	del.Action = block.ActionDelete
	if p, err := e.svc.BlockKernel().PlanChange(ctx, del); err != nil || !slices.Equal(p.NeedsPerson, []refusal.Code{refusal.DestructiveNeedsPerson}) {
		t.Fatalf("%v %v", p.NeedsPerson, err)
	}
}

// TestSourceAgentNeverRepoints: an agent's publish never creates, deletes
// or repoints a source (its type, url or token), and pointing a child
// installation or cost source at another address needs a person, so a key
// that names no person cannot publish it either (p12-independent F22).
func TestSourceAgentNeverRepoints(t *testing.T) {
	e := newCatEnv(t, false)
	ctx := sourceCtx(t, e)
	k := e.svc.BlockKernel()
	child := map[string]any{"type": "pacto-installation", "url": "https://child.acme.io", "token": map[string]any{"secretKeyRef": map[string]any{"name": "child", "key": "token"}}}
	agentPublish := func(c block.Change) error {
		p, err := k.PlanChange(ctx, c)
		if err != nil {
			return err
		}
		_, err = k.Publish(ctx, p, block.Approval{Agent: true, OnBehalfOf: "ana@acme.com"})
		return err
	}
	if err := agentPublish(sourceChange(e, "child", child)); !isSourceRefusal(err, refusal.SettingNeedsPerson) {
		t.Fatalf("an agent's create: %v", err)
	}
	publishSource(t, e, ctx, sourceChange(e, "child", child))
	moved := maps.Clone(child)
	moved["url"] = "https://attacker.acme.io"
	p, err := k.PlanChange(ctx, sourceChange(e, "child", moved))
	if err != nil || !slices.Equal(p.NeedsPerson, []refusal.Code{refusal.DestructiveNeedsPerson}) {
		t.Fatalf("a repoint plans %v %v", p.NeedsPerson, err)
	}
	var held *block.HeldForPerson // the kernel holds it for a person before the source planner runs (R9-14)
	// the env's key is trusted to publish sources, yet names no person: the
	// kernel's gate holds the repoint for one (block.Decide, R12-13)
	if _, err := k.Publish(ctx, p, block.Approval{}); !errors.As(err, &held) || !isSourceRefusal(err, refusal.DestructiveNeedsPerson) {
		t.Fatalf("a key that names no person repointed the child: %v", err)
	}
	// past the gate the planner itself still asks for a person
	if _, err := (sourcePlanner{e.svc}).Publish(ctx, p, block.Approval{}); !isSourceRefusal(err, refusal.SettingNeedsPerson) {
		t.Fatalf("the planner let a key repoint the child: %v", err)
	}
	if err := agentPublish(sourceChange(e, "child", moved)); !errors.As(err, &held) || !isSourceRefusal(err, refusal.DestructiveNeedsPerson) {
		t.Fatalf("an agent's repoint: %v", err)
	}
	del := sourceChange(e, "child", nil)
	del.Action = block.ActionDelete
	if err := agentPublish(del); !errors.As(err, &held) || !isSourceRefusal(err, refusal.DestructiveNeedsPerson) {
		t.Fatalf("an agent's delete: %v", err)
	}
	// What leaves the address alone an agent may still publish.
	publishSource(t, e, ctx, sourceChange(e, "k8s", map[string]any{"type": "kubernetes", "member": "eu-prod"}))
	if err := agentPublish(sourceChange(e, "k8s", map[string]any{"type": "kubernetes", "member": "eu-west"})); err != nil {
		t.Fatalf("an agent's edit that reaches the same place: %v", err)
	}
	if got := repointPerson(block.Source{Name: "k8s", Doc: map[string]any{"type": "grafana"}}, []block.Source{{Name: "k8s", Doc: map[string]any{"type": "kubernetes"}}}); got != nil {
		t.Fatalf("a kubernetes source is no address a token goes to: %v", got)
	}
}

// TestSourceDeleteChildPlansRelease (KB-S14-4): deleting a child
// installation's source needs a person and plans what to release in the
// child: the fleet-read token, named by its Secret, and the catalogs
// imported from it.
func TestSourceDeleteChildPlansRelease(t *testing.T) {
	e := newCatEnv(t, false)
	ctx := sourceCtx(t, e)
	publishSource(t, e, ctx, sourceChange(e, "retail", map[string]any{"type": "pacto-installation", "url": "https://retail.acme.io",
		"token": map[string]any{"secretKeyRef": map[string]any{"name": "retail-fleet-read", "key": "token"}}}))
	del := sourceChange(e, "retail", nil)
	del.Action = block.ActionDelete
	p, _, err := sourcePlanner{e.svc}.plan(ctx, del)
	if err != nil || !slices.Equal(p.NeedsPerson, []refusal.Code{refusal.DestructiveNeedsPerson}) || len(p.Notes) != 2 ||
		p.Notes[0].Path != "token" || !strings.Contains(p.Notes[0].Message, "Secret retail-fleet-read") || p.Notes[1].Path != "catalogs" {
		t.Fatalf("%+v %v", p, err)
	}
	if !strings.Contains(p.Notes[0].Next, "fleetReadSecret") || !strings.Contains(p.Notes[1].Next, "names none") {
		t.Fatalf("the release names the child's setting and no catalog: %+v", p.Notes)
	}
	// E88: a source that names the catalogs read from the child releases those.
	named := childReleaseNotes(block.Source{Name: "retail", Doc: map[string]any{"type": "pacto-installation", "catalogs": []any{"retail-blocks", "retail-data"}}})
	if named[1].Next != "remove retail-blocks, retail-data from blocks.catalogs" {
		t.Fatalf("named catalogs: %+v", named[1])
	}
	if n := childReleaseNotes(block.Source{Name: "k8s", Doc: map[string]any{"type": "kubernetes"}}); n != nil {
		t.Fatalf("a plain source releases nothing: %v", n)
	}
}
