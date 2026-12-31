package app

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/positioning"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// kernelCtx is ctx carrying base as the caller's declare request.
func kernelCtx(ctx context.Context, base DeclareRequest) context.Context {
	return WithBlockCaller(ctx, BlockCaller{Declare: base})
}

// claimChange claims stripe for team-platform under e's registry.
func claimChange(e *declareEnv) block.Change {
	return block.Change{Kind: block.KindService, Registry: e.host + "/acme", Owner: "team-platform", Start: &block.Start{External: &block.ExternalRef{Identity: "stripe"}}}
}

// claimBase is the caller context of a claim: the cluster client that reads
// the signer policy and the test Sigstore.
func claimBase(e *declareEnv) DeclareRequest {
	return DeclareRequest{Dynamic: e.dyn, Signing: declareSigning{TrustedRoot: e.root, FulcioURL: e.ss.Fulcio, TimestampURL: e.ss.TSA}}
}

// wantParity: the kernel's plan holds exactly the declarations and intent
// digest the legacy entry point plans for req.
func wantParity(t *testing.T, s *Service, req DeclareRequest, p block.Plan) {
	t.Helper()
	lp, d, err := s.PlanDeclare(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	if string(p.Declarations) != string(d.Contract()) || p.IntentDigest != lp.IntentDigest || p.IntentDigest == "" || p.Name != lp.Service {
		t.Fatalf("kernel %s %s\nlegacy %s %s", p.Declarations, p.IntentDigest, d.Contract(), lp.IntentDigest)
	}
}

// TestBlockStartParity (app half): each start gives through
// Kernel.PlanChange the same declarations and intent digest as the legacy
// entry point it replaces.
func TestBlockStartParity(t *testing.T) {
	t.Run("workload", func(t *testing.T) {
		e := newDeclareEnv(t)
		now := time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC)
		e.svc.sys.now = func() time.Time { return now }
		base := claimBase(e)
		base.Namespace = "billing"
		w := "invoices"
		p, err := e.svc.BlockKernel().PlanChange(kernelCtx(t.Context(), base), block.Change{Kind: block.KindService, Registry: e.host + "/acme", Start: &block.Start{Workload: &w}})
		if err != nil {
			t.Fatal(err)
		}
		wantParity(t, e.svc, e.req(), p)
	})
	t.Run("external", func(t *testing.T) {
		e := newDeclareEnv(t)
		p, err := e.svc.BlockKernel().PlanChange(kernelCtx(t.Context(), claimBase(e)), claimChange(e))
		if err != nil {
			t.Fatal(err)
		}
		wantParity(t, e.svc, e.claimReq("team-platform"), p)
	})
	t.Run("golden-path", func(t *testing.T) {
		e := newCreateEnv(t, nil)
		e.at()
		legacy := e.createReq(t, OfferingPick{Offering: "postgresql", Values: map[string]any{"storageGi": 40}, Environments: map[string]map[string]any{"prod": {"storageGi": 60}}},
			OfferingPick{Offering: "redis", Values: map[string]any{"memoryMi": 128}})
		legacy.Create.Trust = e.signPath(t)
		base := claimBase(e.declareEnv)
		from := *legacy.Create
		from.Path, from.Owner, from.Offerings = "", "", nil
		base.Create = &from
		c := block.Change{Kind: block.KindGoldenPath, Name: "invoices", Registry: e.host + "/acme", Owner: "billing", Start: &block.Start{GoldenPath: ptr(block.ParseRef(e.path))},
			Edit: &block.Edit{Values: map[string]any{"postgresql": map[string]any{"storageGi": 40}, "redis": map[string]any{"memoryMi": 128}}, Environments: map[string]map[string]any{"prod": {"postgresql": map[string]any{"storageGi": 60}}}}}
		k := e.svc.BlockKernel()
		p, err := k.PlanChange(kernelCtx(t.Context(), base), c)
		if err != nil {
			t.Fatal(err)
		}
		wantParity(t, e.svc, legacy, p)
		e.login(personToken("ana@acme.com"))
		r, err := k.Publish(kernelCtx(t.Context(), base), p, block.Approval{Agent: true, OnBehalfOf: "ana@acme.com"})
		if err != nil || r.Repo != e.host+"/acme/invoices" || r.Version != "draft-1" {
			t.Fatalf("%+v %v", r, err)
		}
	})
	t.Run("template", func(t *testing.T) {
		e := newDeclareEnv(t)
		base := e.templateReq()
		legacy := base
		base.Service, base.TemplateSubject = "", ""
		c := block.Change{Kind: block.KindGoldenPath, Registry: e.host + "/acme", Start: &block.Start{Inferred: &block.Ref{Repo: "default/springboot-service"}}}
		p, err := e.svc.BlockKernel().PlanChange(kernelCtx(t.Context(), base), c)
		if err != nil {
			t.Fatal(err)
		}
		wantParity(t, e.svc, legacy, p)
	})
}

// TestInferredOfferingHasObservedProducer: an offering started from what
// the cluster runs names its producer as observed, plans as the legacy
// offer does and publishes.
func TestInferredOfferingHasObservedProducer(t *testing.T) {
	w := newOfferingWorld(t)
	w.withOwnerPolicy(t)
	from, _ := w.xbucket(t, 2)
	base := claimBase(w.declareEnv)
	base.Detected = w.detected
	c := block.Change{Kind: block.KindOffering, Name: "xbucket", Registry: w.host + "/acme/offerings", Version: "1.0.0", Owner: "team-storage", Start: &block.Start{Inferred: ptr(block.ParseRef(from))}}
	p, err := w.svc.BlockKernel().PlanChange(kernelCtx(t.Context(), base), c)
	if err != nil {
		t.Fatal(err)
	}
	wantParity(t, w.svc, w.offerReq(from), p)
	if got := string(p.Files[block.ProducersFile]); !strings.Contains(got, `name: "xbucket"`) || !strings.Contains(got, "observed:\n") {
		t.Fatalf("producers: %q", got)
	}
	// The draft carries the files the accept publishes, so the kernel judges
	// the parameter space its configuration schema declares, never nothing.
	if len(p.Files[DefaultContractPath]) == 0 || len(p.Files["configuration/provisioning.schema.json"]) == 0 {
		t.Fatalf("draft files: %v", slices.Collect(maps.Keys(p.Files)))
	}
	w.login(personToken("admin@acme.com"))
	r, err := w.svc.BlockKernel().Publish(kernelCtx(t.Context(), base), p, block.Approval{})
	if err != nil || r.Repo != w.host+"/acme/offerings/xbucket" || r.Version != "1.0.0" || r.Digest == "" {
		t.Fatalf("%+v %v", r, err)
	}
	// One audit record per publish, of the offering kind's predicate.
	refs, err := w.reg.Referrers(t.Context(), r.Repo, r.Digest, delivery.BundleMediaType)
	i := slices.IndexFunc(block.Kinds(), func(s block.KindSpec) bool { return s.Kind == block.KindOffering })
	if err != nil || len(refs) != 1 || block.Kinds()[i].AuditPredicate != publish.SignPredicate || len(w.signers(t, r.Repo+"@"+r.Digest)) != 1 {
		t.Fatalf("audit records: %v %v", refs, err)
	}
}

func ptr[T any](v T) *T { return &v }

// TestKernelPublishSignsOrDrafts (app): through the kernel, an agent's
// approval writes a draft on behalf of the person it names, and a person's
// login signs the declared version; a plan whose intent no longer holds
// writes nothing.
func TestKernelPublishSignsOrDrafts(t *testing.T) {
	e := newDeclareEnv(t)
	e.withOwnerPolicy(t)
	ctx, k := kernelCtx(t.Context(), claimBase(e)), e.svc.BlockKernel()
	p, err := k.PlanChange(ctx, claimChange(e))
	if err != nil {
		t.Fatal(err)
	}
	r, err := k.Publish(ctx, p, block.Approval{Agent: true, OnBehalfOf: "ana"})
	if err != nil || r.Version != "draft-1" || r.Repo != e.host+"/acme/stripe" {
		t.Fatalf("%+v %v", r, err)
	}
	_, rec := e.pulledStripe(t, "draft-1")
	if rec.Declaration.State != contract.DeclarationDraft || rec.Declaration.OnBehalfOf != "ana" {
		t.Fatalf("%s", rec.Marshal())
	}
	e.login(personToken("admin@acme.com"))
	p, _ = k.PlanChange(ctx, claimChange(e))
	r, err = k.Publish(ctx, p, block.Approval{})
	if err != nil || r.Version != firstDeclaration || r.Digest == "" {
		t.Fatalf("%+v %v", r, err)
	}
	// The same plan again: the version it planned is published now, so
	// nothing is written.
	if r, err := k.Publish(ctx, p, block.Approval{}); err != nil || r.Version != firstDeclaration || r.Digest != "" {
		t.Fatalf("unchanged: %+v %v", r, err)
	}
	p, _ = k.PlanChange(ctx, block.Change{Kind: block.KindService, Registry: e.host + "/acme", Owner: "team-billing", Start: &block.Start{External: &block.ExternalRef{Identity: "stripe"}}})
	p.IntentDigest = "sha256:00"
	if _, err := k.Publish(ctx, p, block.Approval{}); refusalOf(t, err).Code != refusal.PlanStale {
		t.Fatal(err)
	}
}

// TestKernelServiceLifecycle: the next version of a published service that
// sets its lifecycle is planned from the newest version its repository
// holds and published from its folder, never here; a path the service
// kind does not list is refused before any read.
func TestKernelServiceLifecycle(t *testing.T) {
	e := newDeclareEnv(t)
	e.withOwnerPolicy(t)
	ctx, k := kernelCtx(t.Context(), claimBase(e)), e.svc.BlockKernel()
	e.login(personToken("admin@acme.com"))
	p, _ := k.PlanChange(ctx, claimChange(e))
	if _, err := k.Publish(ctx, p, block.Approval{}); err != nil {
		t.Fatal(err)
	}
	c := block.Change{Kind: block.KindService, Registry: e.host + "/acme", Name: "stripe", Edit: &block.Edit{Set: map[string]any{"service.lifecycle.deprecated": "2026-12-03"}}}
	p, err := k.PlanChange(ctx, c)
	if err != nil || !strings.Contains(string(p.Declarations), `deprecated: "2026-12-03"`) || p.IntentDigest == "" {
		t.Fatalf("%s %v", p.Declarations, err)
	}
	if _, err := k.Publish(ctx, p, block.Approval{}); refusalOf(t, err).Code != refusal.ArgumentInvalid {
		t.Fatal(err)
	}
	c.Edit.Set = map[string]any{"service.owner": "x"}
	if _, err := k.PlanChange(ctx, c); refusalOf(t, err).Code != refusal.ArgumentInvalid {
		t.Fatal(err)
	}
}

// TestKernelGoldenPathDropsBundle: the next version of a published golden
// path that drops an offering it bundles is planned as a service's, from
// the newest version its repository holds, and published from its folder.
func TestKernelGoldenPathDropsBundle(t *testing.T) {
	e := newDeclareEnv(t)
	e.withOwnerPolicy(t)
	ctx, k := kernelCtx(t.Context(), claimBase(e)), e.svc.BlockKernel()
	e.login(personToken("admin@acme.com"))
	p, _ := k.PlanChange(ctx, claimChange(e))
	if _, err := k.Publish(ctx, p, block.Approval{}); err != nil {
		t.Fatal(err)
	}
	c := block.Change{Kind: block.KindGoldenPath, Registry: e.host + "/acme", Name: "stripe", Edit: &block.Edit{Set: map[string]any{"service.lifecycle.deprecated": nil}}}
	if _, err := k.PlanChange(ctx, c); refusalOf(t, err).Code != refusal.ArgumentInvalid {
		t.Fatal("a golden path took a path its kind does not list:", err)
	}
	// the contract's own dependencies are what it can drop: a name it does not declare is refused by the lifecycle draft
	c.Edit.Set = map[string]any{"dependencies.billing": nil}
	if _, err := k.PlanChange(ctx, c); err == nil || !strings.Contains(err.Error(), "declares no dependency named billing") {
		t.Fatal(err)
	}
	p.Change, p.Change.Edit = c, c.Edit
	if _, err := (goldenPathPlanner{e.svc}).Publish(ctx, p, block.Approval{}); refusalOf(t, err).Code != refusal.ArgumentInvalid {
		t.Fatal(err)
	}
}

// TestKernelContractEdit: the next version of a published offering or
// golden path sets its summary or owner (Edit), planned from the newest
// version its repository holds and published from its folder; any other
// path is refused before any read.
func TestKernelContractEdit(t *testing.T) {
	e := newDeclareEnv(t)
	e.withOwnerPolicy(t)
	ctx, k := kernelCtx(t.Context(), claimBase(e)), e.svc.BlockKernel()
	e.login(personToken("admin@acme.com"))
	p, _ := k.PlanChange(ctx, claimChange(e))
	if _, err := k.Publish(ctx, p, block.Approval{}); err != nil {
		t.Fatal(err)
	}
	// the published postgresql offering keeps its producers: only its contract changes
	ie := newImportEnv(t)
	dir := t.TempDir()
	for _, f := range []string{"pacto.yaml", "schema.json"} {
		data, _ := os.ReadFile(filepath.Join(conformanceDir, "conformance", "pg", f))
		_ = os.WriteFile(filepath.Join(dir, f), data, 0o600)
	}
	_ = os.WriteFile(filepath.Join(dir, block.ProducersFile), observedProducer("postgresql", "acme/cnpg"), 0o600)
	ie.pushDir(t, ie.host+"/acme/postgresql", "16.1.0", dir, ie.vendor)
	offering := block.Change{Kind: block.KindOffering, Registry: ie.host + "/acme", Name: "postgresql", Edit: &block.Edit{Set: map[string]any{"service.summary": "Card payments", "service.owner.team": "team-billing"}}}
	p = ie.plan(t, ie.ctx(t), offering)
	if len(p.Files) < 2 || !strings.Contains(string(p.Declarations), "summary: Card payments") {
		t.Fatalf("offering: %v\n%s", slices.Collect(maps.Keys(p.Files)), p.Declarations)
	}
	// its publish is the next version, never refused as a lifecycle change
	// that asks for an --action (unified audit R12-34)
	p.Kind, p.Change = offering.Kind, offering
	if r, err := ie.svc.BlockKernel().Publish(ie.ctx(t), p, block.Approval{}); err != nil || r.Version != "16.2.0" {
		t.Fatalf("offering publish: %+v %v", r, err)
	}
	for _, kind := range []block.Kind{block.KindGoldenPath} {
		c := block.Change{Kind: kind, Registry: e.host + "/acme", Name: "stripe", Edit: &block.Edit{Set: map[string]any{"service.summary": "Card payments", "service.owner.team": "team-billing"}}}
		p, err := k.PlanChange(ctx, c)
		if err != nil || !strings.Contains(string(p.Declarations), "summary: Card payments") || !strings.Contains(string(p.Declarations), "team: team-billing") || p.IntentDigest == "" {
			t.Fatalf("%s: %s %v", kind, p.Declarations, err)
		}
		// a summary and owner edit publishes the next version (unified audit R12-34)
		if r, err := k.Publish(ctx, p, block.Approval{}); err != nil || r.Version == "" {
			t.Fatalf("%s: %+v %v", kind, r, err)
		}
		c.Edit.Set = map[string]any{"service.lifecycle.deprecated": "2026-12-03"}
		if _, err := k.PlanChange(ctx, c); refusalOf(t, err).Code != refusal.ArgumentInvalid {
			t.Fatalf("%s: %v", kind, err)
		}
	}
}

// TestKernelAcceptEdit: an accept edit plans the acceptance record through
// the accept engine and publishes it bound to the intent: an agent's
// approval writes an acceptance draft.
func TestKernelAcceptEdit(t *testing.T) {
	e := newAcceptEnv(t, false)
	ctx, k := WithBlockCaller(t.Context(), BlockCaller{Accept: e.proposedOpts()}), e.svc.BlockKernel()
	c := block.Change{Kind: block.KindService, Name: e.repo, Edit: &block.Edit{Accept: []block.AcceptRange{{}, {Field: "dependencies[ledger].compatibility", Range: "^2.4.0"}, {Field: "dependencies[billing].compatibility"}}}}
	p, err := k.PlanChange(ctx, c)
	if err != nil || p.Name != e.key("reports") || !strings.Contains(string(p.Declarations), `"value":"^2.4.0"`) || p.IntentDigest == "" {
		t.Fatalf("%+v %v", p, err)
	}
	r, err := k.Publish(ctx, p, block.Approval{Agent: true, OnBehalfOf: "ana"})
	if err != nil || r.Repo != e.repo || r.Version != "pacto-accept-draft-1" {
		t.Fatalf("%+v %v", r, err)
	}
	c.Name = e.host + "/acme/none"
	if _, err := k.PlanChange(ctx, c); err == nil {
		t.Fatal("an unpublished service planned")
	}
	p.IntentDigest = "sha256:00"
	if _, err := k.Publish(ctx, p, block.Approval{Agent: true, OnBehalfOf: "dana"}); refusalOf(t, err).Code != refusal.PlanStale {
		t.Fatal(err)
	}
	// The engine holds the same line when the planner is called past the kernel.
	if _, err := (servicePlanner{e.svc}).Publish(ctx, p, block.Approval{Agent: true, OnBehalfOf: "dana"}); refusalOf(t, err).Code != refusal.PlanStale {
		t.Fatal(err)
	}
}

// TestKernelRefusesUnregisteredStarts: each planner names the starts it
// registers; any other start, or none, is ArgumentInvalid.
func TestKernelRefusesUnregisteredStarts(t *testing.T) {
	k := NewService(nil, nil).BlockKernel()
	for _, c := range []block.Change{
		{Kind: block.KindService, Registry: "reg.io/acme", Start: &block.Start{Catalog: &block.Ref{}}},
		{Kind: block.KindService, Registry: "reg.io/acme", Start: &block.Start{Import: &block.Ref{}}},
		{Kind: block.KindOffering, Start: &block.Start{GoldenPath: &block.Ref{Repo: "r", Digest: "sha256:a"}}},
		{Kind: block.KindGoldenPath},
		{Kind: block.KindGoldenPath, Start: &block.Start{GoldenPath: &block.Ref{Repo: "r", Digest: "sha256:a"}}, Edit: &block.Edit{Values: map[string]any{"pg": 5}}},
		{Kind: block.KindGoldenPath, Start: &block.Start{GoldenPath: &block.Ref{Repo: "r", Digest: "sha256:a"}}, Edit: &block.Edit{Environments: map[string]map[string]any{"prod": {"pg": "x"}}}},
	} {
		_, err := k.PlanChange(t.Context(), c)
		if r, ok := refusal.As(err); !ok || r.Code != refusal.ArgumentInvalid {
			t.Errorf("%+v: %v", c, err)
		}
	}
	// A registered start the engine refuses: the engine's refusal stands.
	_, err := k.PlanChange(t.Context(), block.Change{Kind: block.KindGoldenPath, Start: &block.Start{GoldenPath: &block.Ref{Repo: "r", Digest: "sha256:a"}}})
	if r, ok := refusal.As(err); !ok || r.Code != refusal.NoRegistry {
		t.Fatal(err)
	}
	wrapped, err := k.PlanChange(t.Context(), objectsWrapChange(3))
	if err != nil {
		t.Fatal(err)
	}
	_, err = k.Publish(t.Context(), wrapped, block.Approval{})
	if r, ok := refusal.As(err); !ok || r.Code != refusal.NoRegistry {
		t.Fatal(err)
	}
}

// wrapChange wraps the shop/web Helm release exposing its replicas (1 to
// 5) and its database password, sensitive.
func wrapChange(replicas any) block.Change {
	return block.Change{Kind: block.KindOffering, Start: &block.Start{Wrap: &block.WrapSource{Kind: "helm", Name: "web", Namespace: "shop", Chart: "web", ChartVersion: "1.2.3",
		Values: map[string]any{"replicaCount": replicas, "auth": map[string]any{"password": "hunter2"}, "image": map[string]any{"tag": "1.2"},
			"database": map[string]any{"url": "postgres://app:s3cret@db:5432/app"}},
		Choices: []block.WrapChoice{{Path: "replicaCount", Tier: "tunable", Minimum: ptr(1.0), Maximum: ptr(5.0)}, {Path: "auth.password", Sensitive: true}}}}}
}

// objectsWrapChange wraps the shop/web Deployment exposing its replicas
// (1 to 5), owned by team platform (a first version names its owner).
func objectsWrapChange(replicas any) block.Change {
	return block.Change{Kind: block.KindOffering, Owner: "platform", Start: &block.Start{Wrap: &block.WrapSource{Kind: "objects", Name: "web", Namespace: "shop",
		Objects: []map[string]any{{"apiVersion": "apps/v1", "kind": "Deployment", "metadata": map[string]any{"name": "web"}, "spec": map[string]any{"replicas": replicas}}},
		Choices: []block.WrapChoice{{Path: "deployment-web.spec.replicas", Tier: "tunable", Minimum: ptr(1.0), Maximum: ptr(5.0)}}}}}
}

// TestWrapStartPassesT1ToT4: a wrapped draft whose chosen values hold
// today's values inside their bounds plans with no refusal and an intent
// over every file, its producers file listing the kinds it composes; a
// value outside its chosen bounds is refused with its parameter code, and
// so is a draft wrapgen cannot start. A wrapped Helm release's chart is
// named by repository, so what it creates cannot be inventoried: its draft
// is refused with ProducerResourceNotAllowed and still shows its files.
func TestWrapStartPassesT1ToT4(t *testing.T) {
	k := NewService(nil, nil).BlockKernel()
	p, err := k.PlanChange(t.Context(), objectsWrapChange(2))
	if err != nil || p.Name != "web" || len(p.Refusals) != 0 || !strings.Contains(string(p.Declarations), "offering: web") || len(p.Files) < 3 || !strings.HasPrefix(p.IntentDigest, "sha256:") ||
		!strings.Contains(string(p.Files[block.ProducersFile]), "kind: Deployment") {
		t.Fatalf("%s %v %v", p.Declarations, p.Refusals, err)
	}
	p, err = k.PlanChange(t.Context(), objectsWrapChange(9))
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ParameterOutOfRange || p.IntentDigest != "" { // a refused plan carries no intent (cold test r13 B2)
		t.Fatalf("%v %v", p.Refusals, err)
	}
	// A helm wrap's Release only observes, so its chart is not inventoried.
	p, err = k.PlanChange(t.Context(), wrapChange(2))
	if err != nil || len(p.Refusals) != 0 || len(p.Files) < 3 {
		t.Fatalf("%v %v", p.Refusals, err)
	}
	c := wrapChange(2)
	c.Start.Wrap.Kind = "kustomize"
	if _, err := k.PlanChange(t.Context(), c); err == nil {
		t.Fatal("an unknown source kind planned")
	}
}

// TestWrapNeverCopiesSecretValues: no file of a wrapped draft holds a
// running secret, chosen sensitive or a credential in a URL.
func TestWrapNeverCopiesSecretValues(t *testing.T) {
	p, _ := NewService(nil, nil).BlockKernel().PlanChange(t.Context(), wrapChange(2))
	if len(p.Files) == 0 {
		t.Fatal("no files drafted")
	}
	for name, data := range p.Files {
		for _, secret := range []string{"hunter2", "s3cret"} {
			if strings.Contains(string(data), secret) {
				t.Errorf("%s holds %s", name, secret)
			}
		}
	}
}

// TestBlockRegistryResolve: a published bundle reads as its block: an
// offering with its parameters, a golden path with its configuration refs.
func TestBlockRegistryResolve(t *testing.T) {
	e := newCreateEnv(t, nil)
	k := e.svc.BlockKernel()
	b, _, err := k.Get(t.Context(), block.Ref{Repo: e.host + "/acme/postgresql", Version: "17.0.0", Digest: e.pg})
	if err != nil || b.Kind != block.KindOffering || b.Name != "postgresql" || b.Params["additionalProperties"] != false || len(b.Files) != 2 {
		t.Fatalf("%+v %v", b, err)
	}
	path := block.ParseRef(e.path)
	if b, _, err := k.Get(t.Context(), path); err != nil || b.Kind != block.KindGoldenPath || len(b.Requires) != 1 || b.Requires[0].Name != "database" {
		t.Fatalf("%+v %v", b, err)
	}
}

// TestBlockTestThroughTheRealRegistry: pacto block test on the real
// kernel, which verifies no signature yet, keeps check 1 not run and the
// report incomplete, never failed; a block pinned by digest alone is judged
// by the version it declares; an offering that names no producer, or only
// an observed one, leaves what its parameters set unknown, so check 2 is not
// run with that reason; an offering whose schema is a ref leaves the
// parameter checks not run.
func TestBlockTestThroughTheRealRegistry(t *testing.T) {
	e := newCreateEnv(t, nil)
	k := e.svc.BlockKernel()
	rep := k.Test(t.Context(), block.Ref{Repo: e.host + "/acme/postgresql", Digest: e.pg}, block.TestOptions{})
	if rep.Verdict != block.VerdictIncomplete || rep.Checks[1].Verdict != block.VerdictNotRun || rep.Checks[1].Refusals[0].Code != refusal.OfferingWithoutProducer {
		t.Fatalf("no producer: %+v", rep)
	}
	pg := e.publishBundle(t, e.host+"/acme/pg-observed", "17.0.0", map[string]string{
		"pacto.yaml": "pactoVersion: \"2.5\"\nservice:\n  name: postgresql\n  version: 17.0.0\n  offering: postgresql\n" +
			"configurations:\n  - name: provisioning\n    schema: configuration/provisioning.schema.json\n    required: true\n",
		"configuration/provisioning.schema.json": pgSchema,
		block.ProducersFile:                      "observed: {name: postgresql, detection: \"k8s:db/postgresql\"}\n",
	}, nil)
	rep = k.Test(t.Context(), block.Ref{Repo: e.host + "/acme/pg-observed", Digest: pg}, block.TestOptions{})
	if rep.Verdict != block.VerdictIncomplete || rep.Checks[0].Verdict != block.VerdictNotRun || rep.Checks[0].Refusals[0].Code != refusal.BlockSignatureUnverified ||
		rep.Checks[1].Verdict != block.VerdictNotRun || rep.Checks[1].Refusals[0].Code != refusal.OfferingSchemaOpen {
		t.Fatalf("%+v", rep)
	}
	d := e.publishBundle(t, e.host+"/acme/refd", "1.0.0", map[string]string{
		"pacto.yaml": "pactoVersion: \"2.5\"\nservice: {name: refd, version: 1.0.0, offering: refd}\nconfigurations:\n  - {name: p, ref: \"oci://reg.io/acme/base:1.0.0\"}\n"}, nil)
	rep = k.Test(t.Context(), block.Ref{Repo: e.host + "/acme/refd", Version: "1.0.0", Digest: d}, block.TestOptions{})
	for _, c := range rep.Checks[1:5] {
		if c.Verdict != block.VerdictNotRun {
			t.Errorf("ref schema: check %d %s", c.Check, c.Verdict)
		}
	}
}

// TestBlockRegistryResolveServices: a service reads with its interfaces as
// outputs; an unreadable offering schema reads as open, two configurations
// leave its parameters unread, and a bundle the store cannot read is the
// store's error.
func TestBlockRegistryResolveServices(t *testing.T) {
	e := newCreateEnv(t, nil)
	k := e.svc.BlockKernel()
	d := e.publishBundle(t, e.host+"/acme/web", "1.0.0", map[string]string{
		"pacto.yaml":   "pactoVersion: \"2.5\"\nservice: {name: web, version: 1.0.0}\ninterfaces:\n  - {name: api, type: http, ref: openapi.yaml}\n",
		"openapi.yaml": "openapi: 3.0.0\ninfo: {title: web, version: 1.0.0}\npaths: {}\n"}, nil)
	if b, _, err := k.Get(t.Context(), block.Ref{Repo: e.host + "/acme/web", Version: "1.0.0", Digest: d}); err != nil || b.Kind != block.KindService || b.Produces[0].Name != "api" {
		t.Fatalf("%+v %v", b, err)
	}
	d = e.publishBundle(t, e.host+"/acme/broken", "1.0.0", map[string]string{
		"pacto.yaml":  "pactoVersion: \"2.5\"\nservice: {name: broken, version: 1.0.0, offering: broken}\nconfigurations:\n  - {name: p, schema: schema.json, required: true}\n",
		"schema.json": "[1]"}, nil)
	if b, _, err := k.Get(t.Context(), block.Ref{Repo: e.host + "/acme/broken", Version: "1.0.0", Digest: d}); err != nil || b.Params == nil || len(b.Params) != 0 {
		t.Fatalf("%+v %v", b, err)
	}
	d = e.publishBundle(t, e.host+"/acme/two", "1.0.0", map[string]string{
		"pacto.yaml": "pactoVersion: \"2.5\"\nservice: {name: two, version: 1.0.0, offering: two}\nconfigurations:\n  - {name: a, ref: \"oci://reg.io/acme/a:1.0.0\"}\n  - {name: b, ref: \"oci://reg.io/acme/b:1.0.0\"}\n"}, nil)
	if b, _, err := k.Get(t.Context(), block.Ref{Repo: e.host + "/acme/two", Version: "1.0.0", Digest: d}); err != nil || !strings.Contains(b.ParamsUnread, "2 configurations") {
		t.Fatalf("two configurations: %+v %v", b, err)
	}
	if _, _, err := k.Get(t.Context(), block.Ref{Repo: e.host + "/acme/gone", Digest: e.pg}); err == nil {
		t.Fatal("a missing bundle read")
	}
}

// TestBlockRegistryHead: Head is the digest of a repository's newest
// version, "" for a repository the registry does not hold or one with no
// version tag; a listing that fails, or a listed tag it does not serve, is
// an error. A published
// producers file reads as producer requirements.
func TestBlockRegistryHead(t *testing.T) {
	e := newCreateEnv(t, nil)
	d := e.publishBundle(t, e.host+"/acme/web", "1.0.0", map[string]string{
		"pacto.yaml":     "pactoVersion: \"2.5\"\nservice: {name: web, version: 1.0.0, offering: web}\n",
		"producers.yaml": "observed: {name: aws, detection: k8s:crossplane-system/aws}\n"}, nil)
	g := blockRegistry{e.svc}
	if got, err := g.Head(t.Context(), e.host+"/acme/web"); err != nil || got != d {
		t.Fatalf("%q %v", got, err)
	}
	if got, err := g.Head(t.Context(), e.host+"/acme/none"); err != nil || got != "" {
		t.Fatalf("%q %v", got, err)
	}
	b, err := g.Resolve(t.Context(), block.Ref{Repo: e.host + "/acme/web", Digest: d})
	if err != nil || len(b.Requires) != 1 || b.Requires[0].Kind != block.RequirementProducer || b.Requires[0].Observed != "k8s:crossplane-system/aws" {
		t.Fatalf("%+v %v", b.Requires, err)
	}
	with := func(reg publish.Registry) context.Context {
		return WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Store: reg}})
	}
	real := e.svc.store(DeclareRequest{})
	if got, err := g.Head(with(untagged{real}), e.host+"/acme/web"); err != nil || got != "" {
		t.Fatalf("untagged: %q %v", got, err)
	}
	// A tag listed whose manifest the registry does not serve is a read that
	// failed, never a repository with no version.
	if _, err := g.Head(with(&faultyRegistry{Registry: real, vanish: "1.0.0"}), e.host+"/acme/web"); err == nil {
		t.Fatal("a vanished tag read as no version")
	}
	if _, err := g.Head(with(&faultyRegistry{Registry: real, tags: errors.New("timeout")}), e.host+"/acme/web"); err == nil {
		t.Fatal("a failed listing read as no repository")
	}
	if _, err := g.Head(with(&faultyRegistry{Registry: real, head: errors.New("timeout")}), e.host+"/acme/web"); err == nil {
		t.Fatal("a failed head read as no version")
	}
}

// TestBlockRegistryResolveThroughCaller: a caller whose declare engine
// names its registry reads the block through it, and a digest the
// registry answers missing wraps block.ErrNotFound.
func TestBlockRegistryResolveThroughCaller(t *testing.T) {
	e := newCreateEnv(t, nil)
	d := e.publishBundle(t, e.host+"/acme/web", "1.0.0", map[string]string{
		"pacto.yaml": "pactoVersion: \"2.5\"\nservice: {name: web, version: 1.0.0, offering: web}\n"}, nil)
	g, real := blockRegistry{e.svc}, e.svc.store(DeclareRequest{})
	with := WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Store: real}})
	if b, err := g.Resolve(with, block.Ref{Repo: e.host + "/acme/web", Digest: d}); err != nil || b.Name != "web" {
		t.Fatalf("through the caller's registry: %+v %v", b, err)
	}
	// A digest the registry answers missing wraps block.ErrNotFound, so a
	// producer there is missing, never unreadable.
	if _, err := g.Resolve(t.Context(), block.Ref{Repo: e.host + "/acme/web", Digest: "sha256:" + strings.Repeat("0", 64)}); !errors.Is(err, block.ErrNotFound) {
		t.Fatalf("missing digest: %v", err)
	}
}

// TestBlockRegistryPrevious: Previous is the newest version below the one
// asked for, pinned by digest, none below the first; a failed listing or
// head is the store's error.
func TestBlockRegistryPrevious(t *testing.T) {
	e := newCreateEnv(t, nil)
	files := func(v string) map[string]string {
		return map[string]string{"pacto.yaml": "pactoVersion: \"2.5\"\nservice: {name: web, version: " + v + ", offering: web}\n"}
	}
	d1 := e.publishBundle(t, e.host+"/acme/web", "1.0.0", files("1.0.0"), nil)
	e.publishBundle(t, e.host+"/acme/web", "1.1.0", files("1.1.0"), nil)
	g, repo := blockRegistry{e.svc}, e.host+"/acme/web"
	if got, err := g.Previous(t.Context(), block.Ref{Repo: repo, Version: "1.1.0"}); err != nil || got != (block.Ref{Repo: repo, Version: "1.0.0", Digest: d1}) {
		t.Fatalf("%+v %v", got, err)
	}
	if got, err := g.Previous(t.Context(), block.Ref{Repo: repo, Version: "1.0.0"}); err != nil || got.Digest != "" {
		t.Fatalf("first: %+v %v", got, err)
	}
	with := func(reg publish.Registry) context.Context {
		return WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Store: reg}})
	}
	real := e.svc.store(DeclareRequest{})
	for _, reg := range []publish.Registry{&faultyRegistry{Registry: real, tags: errors.New("timeout")}, &faultyRegistry{Registry: real, head: errors.New("timeout")}} {
		if _, err := g.Previous(with(reg), block.Ref{Repo: repo, Version: "1.1.0"}); err == nil {
			t.Fatal("a failed read answered no version before")
		}
	}
	if got, err := g.Previous(with(&faultyRegistry{Registry: real, vanish: "1.0.0"}), block.Ref{Repo: repo, Version: "1.1.0"}); err != nil || got.Digest != "" {
		t.Fatalf("vanished: %+v %v", got, err)
	}
}

// untagged is a registry whose repositories hold no version tag.
type untagged struct{ publish.Registry }

func (untagged) Tags(context.Context, string) ([]string, error) { return []string{"latest"}, nil }

// TestBlockRegistryList: the organization index lists the newest version
// of each service, paged and filtered by kind; an index that is not there,
// or a listed bundle that cannot be read, makes the page partial, never
// empty and whole.
func TestBlockRegistryList(t *testing.T) {
	e := newIdxEnv(t)
	e.push(t, "billing", "1.0.0", interfaceYAML, "")
	e.push(t, "ledger", "1.0.0", interfaceYAML, "")
	k := e.svc.BlockKernel()
	q := block.ListQuery{Registry: e.ir.host + "/acme/x", Kind: block.KindService, Limit: 1}
	page, err := k.List(t.Context(), q)
	if err != nil || len(page.Blocks) != 1 || page.Next != "1" || page.Partial != "" {
		t.Fatalf("%+v %v", page.Next, err)
	}
	first := page.Blocks[0].Name
	q.Cursor = page.Next
	if page, _ := k.List(t.Context(), q); len(page.Blocks) != 1 || page.Next != "" || first+page.Blocks[0].Name != "billingledger" && first+page.Blocks[0].Name != "ledgerbilling" {
		t.Fatalf("%s then %+v", first, page.Next)
	}
	if page, _ := k.List(t.Context(), block.ListQuery{Registry: e.ir.host + "/acme/x", Kind: block.KindOffering}); len(page.Blocks) != 0 || page.Partial != "" {
		t.Fatalf("%+v", page)
	}
	// A kind filter fills its page from later entries: an empty page is the
	// last, with no cursor (cold test r11 C27).
	if page, _ := k.List(t.Context(), block.ListQuery{Registry: e.ir.host + "/acme/x", Kind: block.KindOffering, Limit: 1}); len(page.Blocks) != 0 || page.Next != "" {
		t.Fatalf("filled: %+v", page)
	}
	testBlockRegistryListScanCap(t, e, k)
	testBlockRegistryListFailures(t, e, k)
}

// TestBlockRegistryListUnderPrefix: the registry as the CLI takes it, the
// prefix the services were pushed under, reads the index those pushes wrote.
func TestBlockRegistryListUnderPrefix(t *testing.T) {
	e := newIdxEnv(t)
	e.push(t, "billing", "1.0.0", interfaceYAML, "")
	e.push(t, "ledger", "1.0.0", interfaceYAML, "")
	page, err := e.svc.BlockKernel().List(t.Context(), block.ListQuery{Registry: e.ir.host + "/acme", Kind: block.KindService})
	if err != nil || len(page.Blocks) != 2 || page.Partial != "" {
		t.Fatalf("%+v %v", page, err)
	}
}

// TestBlockRegistryListEnvironmentOfferings: listing kind
// environment-offering lists the offerings that produce a cluster, the
// test the validator applies to add_environments[].offering, leaves out
// every other offering and says how a service uses one.
func TestBlockRegistryListEnvironmentOfferings(t *testing.T) {
	e := newIdxEnv(t)
	e.pushAt(t, "acme/vcluster", "pactoVersion: \"2.6\"\nservice: {name: vcluster, version: 2.0.0, offering: vcluster, owner: {team: platform}}\n"+
		"capabilities:\n  - {type: extension, ref: pacto.trianalab.io/cluster}\n", "")
	e.push(t, "billing", "1.0.0", interfaceYAML, "")
	e.pushAt(t, "acme/postgresql", "pactoVersion: \"2.6\"\nservice: {name: postgresql, version: 16.1.0, offering: postgresql, owner: {team: platform}}\n", "")
	page, err := e.svc.BlockKernel().List(t.Context(), block.ListQuery{Registry: e.ir.host + "/acme", Kind: block.KindEnvironmentOffering})
	if err != nil || len(page.Blocks) != 1 || page.Blocks[0].Name != "vcluster" || page.Partial != "" {
		t.Fatalf("%+v %v", page, err)
	}
	if len(page.Limitations) != 1 || !strings.Contains(page.Limitations[0], "add_environments[].offering") {
		t.Fatalf("no word on how a service uses one: %q", page.Limitations)
	}
}

// TestBlockRegistryListFilters: a consumable listing keeps the offerings
// the caller may consume in its fleet, partial when that fleet was read in
// part; the index holds no draft or inferred block, so those listings are
// partial and empty, never whole.
// testBlockRegistryListScanCap: a page stops reading at maxListScan
// entries and says so.
func testBlockRegistryListScanCap(t *testing.T, e *idxEnv, k *block.Kernel) {
	t.Helper()
	n := maxListScan
	maxListScan = 1
	page, _ := k.List(t.Context(), block.ListQuery{Registry: e.ir.host + "/acme/x", Kind: block.KindOffering})
	maxListScan = n
	if len(page.Blocks) != 0 || page.Next != "1" || !strings.Contains(page.Partial, "read 1 index entries and none is listed yet") {
		t.Fatalf("scan cap: %+v", page)
	}
	// a cancelled command stops reading, and the name filter runs before a
	// block is read (unified audit U51)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if page, _ := k.List(ctx, block.ListQuery{Registry: e.ir.host + "/acme/x"}); len(page.Blocks) != 0 || page.Next != "0" || !strings.Contains(page.Partial, "cancelled") {
		t.Fatalf("cancelled: %+v", page)
	}
	if page, _ := k.List(t.Context(), block.ListQuery{Registry: e.ir.host + "/acme/x", Q: "ledg"}); len(page.Blocks) != 1 || page.Blocks[0].Name != "ledger" {
		t.Fatalf("named: %+v", page)
	}
}

// testBlockRegistryIndexMissing: an absent index is refused with how to
// fill the registry (cold test r12 B6).
func testBlockRegistryIndexMissing(t *testing.T, e *idxEnv, k *block.Kernel) {
	t.Helper()
	_, err := k.List(t.Context(), block.ListQuery{Registry: e.ir.host + "/other/x"})
	if r, _ := refusal.As(err); r == nil || r.Code != refusal.IndexMissing || !strings.Contains(r.CLI, "pacto block starter --registry "+e.ir.host+"/other/x --sign-key") ||
		!strings.Contains(r.CLI, "ask the platform team") || !strings.Contains(r.Message, positioning.StartPage) || !strings.Contains(r.MCP, "pacto_block_list") {
		t.Fatalf("absent index: %+v", r)
	}
}

// testConsumableNames: the offerings a caller may consume are named from
// the fleet, and a fleet read in part says so.
func testConsumableNames(t *testing.T, e *idxEnv) {
	t.Helper()
	b, digest := consumablePG()
	rev := fleet.RawRevision{Bundle: b, Domain: "ghcr.io/acme", RequestedRef: "oci://ghcr.io/acme/postgresql:16.1.0", Digest: digest,
		Provenance: &fleet.BundleProvenance{Source: "oci", Signature: fleet.BundleSignature{Status: fleet.SignatureVerified, Source: "rule", Signer: "https://github.com/acme/pg/.github/workflows/publish.yml@refs/heads/main"}}}
	snap, err := fleet.Build(t.Context(), fleet.BuildOptions{}, fleet.NewMemorySource("oci", "oci", &fleet.Collection{Revisions: []fleet.RawRevision{rev}}))
	if err != nil {
		t.Fatal(err)
	}
	names, partial, err := blockRegistry{e.svc}.consumable(WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Fleet: snap}}), "")
	if err != nil || !names["postgresql"] || partial != "" {
		t.Fatalf("%v %q %v", names, partial, err)
	}
	snap.Completeness = fleet.CompletenessPartial
	if _, partial, _ := (blockRegistry{e.svc}).consumable(WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Fleet: snap}}), ""); !strings.Contains(partial, "read in part") {
		t.Fatal(partial)
	}
}

func TestBlockRegistryListFilters(t *testing.T) {
	e := newIdxEnv(t)
	e.push(t, "billing", "1.0.0", interfaceYAML, "")
	k, repo := e.svc.BlockKernel(), e.ir.host+"/acme/x"
	snap, err := fleet.Build(t.Context(), fleet.BuildOptions{}, fleet.NewMemorySource("oci", "oci", &fleet.Collection{}))
	if err != nil {
		t.Fatal(err)
	}
	ctx := WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Fleet: snap}})
	// nothing consumable: the page says why and how to go on, and holds no cursor (cold test r11 C27)
	if page, err := k.List(ctx, block.ListQuery{Registry: repo, Consumable: true, Limit: 1}); err != nil || len(page.Blocks) != 0 || page.Next != "" ||
		!strings.Contains(strings.Join(page.Limitations, " "), "names no offering you may consume") {
		t.Fatalf("%+v %v", page, err)
	}
	if got := noneConsumable("r", 2); !strings.Contains(got, "the 2 offerings you may consume are not published under r") {
		t.Fatal(got)
	}
	testConsumableNames(t, e)
	for _, s := range []block.State{block.StateDraft, block.StateInferred} {
		if page, err := k.List(t.Context(), block.ListQuery{Registry: repo, State: s}); err != nil || !strings.Contains(page.Partial, "published blocks only") {
			t.Fatalf("%s: %+v %v", s, page, err)
		}
	}
	if _, err := k.List(t.Context(), block.ListQuery{Registry: "reg.io/a@b", Consumable: true}); err == nil {
		t.Fatal("an unreadable fleet listed consumable offerings")
	}
	if _, _, err := (blockRegistry{e.svc}).consumable(t.Context(), ""); err != nil {
		t.Fatal(err)
	}
}

// testBlockRegistryListFailures: a bad cursor is refused, an unreadable
// bundle makes the page partial, and an absent index is IndexMissing.
func testBlockRegistryListFailures(t *testing.T, e *idxEnv, k *block.Kernel) {
	t.Helper()
	// A cursor that is no position in the index is refused at cursor.
	for _, c := range []string{"-1", "x", "3"} {
		if _, err := k.List(t.Context(), block.ListQuery{Registry: e.ir.host + "/acme/x", Cursor: c}); refusalOf(t, err).Code != refusal.ArgumentInvalid || refusalOf(t, err).Path != "cursor" {
			t.Fatalf("cursor %q: %v", c, err)
		}
	}
	// A caller with a view reads a service outside its view only to learn
	// its kind: hidden and counted, never listed.
	seen := map[string]bool{e.ir.host + "/acme/elsewhere": true}
	page, err := k.List(t.Context(), block.ListQuery{Registry: e.ir.host + "/acme", Visible: seen})
	if err != nil || len(page.Blocks) != 0 || page.Hidden != 2 || page.Partial != "" {
		t.Fatalf("hidden services: %+v %v", page, err)
	}
	var pulls []string
	e.svc.BundleStore = &testutil.MockBundleStore{PullFn: func(_ context.Context, ref string) (*contract.Bundle, error) {
		pulls = append(pulls, ref)
		return nil, errors.New("registry down")
	}}
	if page, _ := k.List(t.Context(), block.ListQuery{Registry: e.ir.host + "/acme/x"}); len(page.Blocks) != 0 ||
		!strings.Contains(page.Partial, "registry down") {
		t.Fatalf("%+v", page)
	}
	pulls = nil
	testBlockRegistryListUnreadHidden(t, e, k, seen, &pulls)
	testBlockRegistryIndexMissing(t, e, k)
}

// testBlockRegistryListUnreadHidden: a caller with a view never makes the
// host pull a bundle outside the registry it lists (an index entry may name
// any host, sec-c SEC-C-071), and one it cannot read is hidden with a partial
// that names none. pulls collects what the host pulled.
func testBlockRegistryListUnreadHidden(t *testing.T, e *idxEnv, k *block.Kernel, seen map[string]bool, pulls *[]string) {
	t.Helper()
	page, err := k.List(t.Context(), block.ListQuery{Registry: e.ir.host + "/acme", Visible: seen})
	if err != nil || len(page.Blocks) != 0 || page.Hidden != 2 ||
		!strings.Contains(page.Partial, "unknown") || strings.Contains(page.Partial, e.ir.host) {
		t.Fatalf("unread hidden entries: %+v %v", page, err)
	}
	for _, ref := range *pulls {
		if !strings.Contains(ref, e.ir.host+"/acme/") {
			t.Fatalf("pulled outside the registry listed: %s", ref)
		}
	}
}

// TestKernelDeclareEntryPoints: the workload and external starts' plan and
// run go through the kernel: the declare plan comes back whole, an agent's
// run writes a draft, a reviewed intent that moved is refused, and a plan
// with nothing new writes nothing.
func TestKernelDeclareEntryPoints(t *testing.T) {
	e := newDeclareEnv(t)
	e.withOwnerPolicy(t)
	if p, err := e.svc.KernelPlanDeclare(t.Context(), e.req()); err != nil || p.Service != "invoices" || p.IntentDigest == "" {
		t.Fatalf("%+v %v", p, err)
	}
	req := e.claimReq("team-platform")
	p, err := e.svc.KernelPlanDeclare(t.Context(), req)
	if err != nil || p.Service != "stripe" {
		t.Fatalf("%+v %v", p, err)
	}
	agent := req
	agent.Agent, agent.OnBehalfOf = true, "ana"
	if res, err := e.svc.KernelDeclare(t.Context(), agent); err != nil || !res.Draft || res.Tag != "draft-1" {
		t.Fatalf("%+v %v", res, err)
	}
	moved := req
	moved.IntentDigest = "sha256:00"
	testKernelDeclareRuns(t, e, req, moved)
}

// TestDeclareDigestIsOneAcrossSurfaces: a claim naming a repository that
// already holds a version plans one intent digest whether pacto claim
// (KernelPlanDeclare) or pacto_declare and the dashboard (PlanDeclare)
// planned it, and the command either hands out runs without PlanStale.
func TestDeclareDigestIsOneAcrossSurfaces(t *testing.T) {
	e := newDeclareEnv(t)
	e.withOwnerPolicy(t)
	e.claimed(t)
	e.svc.BundleStore = oci.NewClient(anonymous, oci.WithInsecureRegistries(e.host))
	req := e.claimReq("billing")
	req.Name = "stripe"
	raw, _, err := e.svc.PlanDeclare(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	kp, err := e.svc.KernelPlanDeclare(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	if kp.IntentDigest != raw.IntentDigest || raw.IntentDigest == "" {
		t.Fatalf("kernel %q, legacy %q: %v", kp.IntentDigest, raw.IntentDigest, err)
	}
	req.IntentDigest = raw.IntentDigest
	// The engine's own failure at the write stands.
	reg := e.svc.sys.publishRegistry
	e.svc.sys.publishRegistry = func() publish.Registry { return writeFails{e.reg} }
	if _, err := e.svc.KernelDeclare(t.Context(), req); err == nil {
		t.Fatal("a refused write published")
	}
	e.svc.sys.publishRegistry = reg
	if _, err := e.svc.KernelDeclare(t.Context(), req); err != nil {
		t.Fatal(err)
	}
}

// testKernelDeclareRuns: a moved intent is refused, a person's login
// publishes, the same run again writes nothing and a refused plan answers
// with the result it planned.
func testKernelDeclareRuns(t *testing.T, e *declareEnv, req, moved DeclareRequest) {
	t.Helper()
	if _, err := e.svc.KernelDeclare(t.Context(), moved); refusalOf(t, err).Code != refusal.PlanStale {
		t.Fatal(err)
	}
	e.login(personToken("admin@acme.com"))
	if res, err := e.svc.KernelDeclare(t.Context(), req); err != nil || res.Tag != firstDeclaration || !res.Signed {
		t.Fatalf("%+v %v", res, err)
	}
	if res, err := e.svc.KernelDeclare(t.Context(), req); err != nil || res.Plan.Unchanged == "" || res.Executed {
		t.Fatalf("unchanged: %+v %v", res, err)
	}
	gone := e.req()
	gone.Service = "nope"
	if res, err := e.svc.KernelDeclare(t.Context(), gone); refusalOf(t, err).Code != refusal.WorkloadNotFound || res == nil {
		t.Fatalf("%+v %v", res, err)
	}
	noReg := req
	noReg.Registry = ""
	if res, err := e.svc.KernelDeclare(t.Context(), noReg); refusalOf(t, err).Code != refusal.NoRegistry || res.Plan.Service != "" {
		t.Fatalf("%+v %v", res, err)
	}
}

// TestKernelAcceptEntryPoints: the accept plan and run go through the
// kernel's accept edit, fields and an intent the caller reviewed included.
func TestKernelAcceptEntryPoints(t *testing.T) {
	e := newAcceptEnv(t, false)
	opts := e.proposedOpts()
	opts.Fields = []string{"dependencies[ledger].compatibility=^2.4.0"}
	p, err := e.svc.KernelPlanAccept(t.Context(), opts)
	if err != nil || p.Service != e.key("reports") || p.IntentDigest == "" {
		t.Fatalf("%+v %v", p, err)
	}
	opts.Agent, opts.OnBehalfOf = true, "ana"
	if res, err := e.svc.KernelAccept(t.Context(), opts); err != nil || res.Draft != e.repo+":pacto-accept-draft-1" {
		t.Fatalf("%+v %v", res, err)
	}
	opts.Intent = "sha256:00"
	if _, err := e.svc.KernelAccept(t.Context(), opts); refusalOf(t, err).Code != refusal.PlanStale {
		t.Fatal(err)
	}
	opts.Intent, opts.Ref = "", e.host+"/acme/none"
	if res, err := e.svc.KernelAccept(t.Context(), opts); err == nil || res == nil {
		t.Fatalf("%+v %v", res, err)
	}
}

// TestBlockRegistryResolveExternalSetup: an external dependency with no
// contract reads as an external requirement, with the setup provider its
// identity names and the setup-<name> readiness claim that checks it; one
// with no such claim reads with none, which check 6 refuses.
func TestBlockRegistryResolveExternalSetup(t *testing.T) {
	e := newCreateEnv(t, nil)
	k := e.svc.BlockKernel()
	d := e.publishBundle(t, e.host+"/acme/dns", "1.0.0", map[string]string{
		"pacto.yaml": "pactoVersion: \"2.5\"\nservice: {name: dns, version: 1.0.0}\ndependencies:\n" +
			"  - {name: zone, external: true, required: true, version: any, identity: aws/route53/zone}\n" +
			"  - {name: stripe, external: true, required: false, version: \"2025-01\"}\n" +
			"readiness:\n  expires: \"2027-01-01\"\n  claims:\n  - {id: setup-zone, type: document, status: not-done, evidence: docs/setup/aws.md, weight: 10}\n",
		"docs/setup/aws.md":          "aws steps\n",
		"docs/setup/agent-prompt.md": "prompt\n"}, nil)
	b, idx, err := k.Get(t.Context(), block.Ref{Repo: e.host + "/acme/dns", Version: "1.0.0", Digest: d})
	if err != nil || len(b.Requires) != 2 || len(idx.Providers) != 1 || idx.Providers[0] != "aws" {
		t.Fatalf("%+v %+v %v", b.Requires, idx, err)
	}
	if got := b.Requires[0]; !reflect.DeepEqual(got, block.Requirement{Kind: block.RequirementExternal, Name: "zone", Readiness: "setup-zone", Provider: "aws"}) {
		t.Fatalf("%+v", got)
	}
	if got := b.Requires[1]; got.Readiness != "" || got.Provider != block.SetupGeneric {
		t.Fatalf("%+v", got)
	}
	if doc, err := block.Setup(b, "aws"); err != nil || doc.Steps != "aws steps\n" || len(doc.Readiness) != 1 || doc.Readiness[0] != "setup-zone" {
		t.Fatalf("%+v %v", doc, err)
	}
}

// TestRequiresOfExternalWithoutReadiness: an external dependency of a
// contract with no readiness section reads with no setup claim.
func TestRequiresOfExternalWithoutReadiness(t *testing.T) {
	c := &contract.Contract{Dependencies: []contract.Dependency{{Name: "stripe", External: true}}}
	got := requiresOf(c)
	if len(got) != 1 || got[0].Readiness != "" || got[0].Provider != block.SetupGeneric {
		t.Fatalf("%+v", got)
	}
}

// TestServiceScratchStart: a scratch start with only a name and an owner
// drafts the contract that names them at the first version,
// reading no folder, and a
// name or owner outside the pattern is refused.
func TestServiceScratchStart(t *testing.T) {
	k := NewService(nil, nil).BlockKernel()
	plan := func(name, owner string) (block.Plan, error) {
		return k.PlanChange(t.Context(), block.Change{Kind: block.KindService, Name: name, Owner: owner, Start: &block.Start{Scratch: &block.Scratch{}}})
	}
	p, err := plan("payments", "team-payments")
	if err != nil || p.Name != "payments" || !strings.HasPrefix(p.IntentDigest, "sha256:") ||
		string(p.Declarations) != "pactoVersion: \""+contract.Current()+"\"\nservice: {name: payments, version: 1.0.0, owner: {team: team-payments}}\n" {
		t.Fatalf("%s %s %v", p.Declarations, p.IntentDigest, err)
	}
	if _, err := contract.Parse(strings.NewReader(string(p.Declarations))); err != nil {
		t.Fatalf("the blank draft does not parse: %v", err)
	}
	if p, err := plan("payments", ""); err != nil || !strings.HasSuffix(string(p.Declarations), "service: {name: payments, version: 1.0.0}\n") {
		t.Fatalf("%s %v", p.Declarations, err)
	}
	for _, c := range [][2]string{{"", "team-payments"}, {"payments", "Team Payments"}} {
		if _, err := plan(c[0], c[1]); err == nil {
			t.Errorf("%v planned", c)
		}
	}
}

// TestServiceScratchStartFromFolder: a scratch start with a folder plans it
// as pacto init does, at the first version, and writes nothing; a file is
// refused, and a publish with no registry names the flag it needs.
func TestServiceScratchStartFromFolder(t *testing.T) {
	k := NewService(nil, nil).BlockKernel()
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/Dockerfile", []byte("FROM scratch\nEXPOSE 8080\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := block.Change{Kind: block.KindService, Name: "payments", Owner: "team-payments", Start: &block.Start{Scratch: &block.Scratch{Dir: dir}}}
	p, err := k.PlanChange(t.Context(), c)
	if err != nil || !strings.Contains(string(p.Declarations), "name: payments") || !strings.Contains(string(p.Declarations), "version: 1.0.0") || p.Files["pacto.yaml"] == nil {
		t.Fatalf("%v %v", p.Files, err)
	}
	if _, err := os.Stat(dir + "/pacto.yaml"); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("planning a folder wrote its pacto.yaml")
	}
	_, err = k.Publish(t.Context(), p, block.Approval{})
	if r, ok := refusal.As(err); !ok || r.Code != refusal.NoRegistry {
		t.Fatal(err)
	}
	c.Start.Scratch.Dir = dir + "/Dockerfile"
	if _, err := k.PlanChange(t.Context(), c); err == nil {
		t.Fatal("a file planned as a folder")
	}
	// R7-33: a folder that is not there is refused, never scaffolded silently
	c.Start.Scratch.Dir = dir + "/missing"
	if _, err := k.PlanChange(t.Context(), c); refusalOf(t, err).Code != refusal.ArgumentInvalid || !strings.Contains(refusalOf(t, err).Message, "No folder") {
		t.Fatalf("a missing folder: %v", err)
	}
	// a folder init cannot read (an organization catalog that is not pinned) is refused on the folder's path
	bad := NewService(nil, nil)
	bad.ExternalCatalogRef = "not a ref"
	c.Start.Scratch.Dir = dir
	if _, err := bad.BlockKernel().PlanChange(t.Context(), c); refusalOf(t, err).Code != refusal.ArgumentInvalid || refusalOf(t, err).Path != "start.scratch.dir" {
		t.Fatalf("an unreadable init: %v", err)
	}
}

// TestBlockRegistryListRefusesWhatItCannotRead: a listing with no registry
// is NoRegistry, and one whose registry does not answer is
// RegistryUnreadable, never an empty page (cold test 5, C21).
func TestBlockRegistryListRefusesWhatItCannotRead(t *testing.T) {
	k := NewService(nil, nil).BlockKernel()
	if _, err := k.List(t.Context(), block.ListQuery{Kind: block.KindProducer}); refusalOf(t, err).Code != refusal.NoRegistry || refusalOf(t, err).Path != "registry" {
		t.Fatalf("no registry: %v", err)
	}
	// the next command keeps the caller's filters and the one registry placeholder (unified audit U20)
	if _, err := k.List(t.Context(), block.ListQuery{Kind: block.KindProducer, Q: "aws"}); refusalOf(t, err).CLI != "pacto block list --registry '<host/path>' --kind producer --q aws" {
		t.Fatalf("no registry: %+v", refusalOf(t, err))
	}
	// a kind the starter catalog carries lists the catalog this binary embeds, said as read offline (cold test W8),
	// never an empty page, and its blocks read by their pinned reference with their price
	page, err := k.List(t.Context(), block.ListQuery{Kind: block.KindOffering, Q: "model"})
	if err != nil || len(page.Blocks) != 1 || !slices.Contains(page.Limitations, starterOfflineNote) {
		t.Fatalf("offline listing %+v %v", page, err)
	}
	b, _, err := k.Get(t.Context(), page.Blocks[0].Ref)
	if err != nil {
		t.Fatal(err)
	}
	if c := k.Summary(t.Context(), b).Cost[block.AnyEnvironment]; c.Said != "billed per use, no free tier" {
		t.Errorf("the embedded model offering costs %+v", c)
	}
	if _, err := k.List(t.Context(), block.ListQuery{Registry: "127.0.0.1:1/acme"}); refusalOf(t, err).Code != refusal.RegistryUnreadable {
		t.Fatalf("an unreachable registry: %v", err)
	}
}

// TestStartNamesWhatItReads (R15-forms, the builder): a start that adopts a
// workload or claims an external system names it, so the plan refuses an
// empty workload or identity as a missing parameter at that start's field,
// whitespace included: the builder shows the kernel's refusal at the field.
func TestStartNamesWhatItReads(t *testing.T) {
	e := newDeclareEnv(t)
	k := e.svc.BlockKernel()
	for _, w := range []string{"", "  "} {
		_, err := k.PlanChange(kernelCtx(t.Context(), claimBase(e)), block.Change{Kind: block.KindService, Name: "shop", Registry: e.host + "/acme", Start: &block.Start{Workload: &w}})
		if r := refusalOf(t, err); r.Code != refusal.ParameterRequired || r.Path != "start.workload" {
			t.Fatalf("workload %q: %+v", w, r)
		}
	}
	c := claimChange(e)
	c.Start.External.Identity = " "
	_, err := k.PlanChange(kernelCtx(t.Context(), claimBase(e)), c)
	if r := refusalOf(t, err); r.Code != refusal.ParameterRequired || r.Path != "start.external.identity" {
		t.Fatalf("identity: %+v", r)
	}
}
