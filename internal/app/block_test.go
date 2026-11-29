package app

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/internal/testutil"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/refusal"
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
	t.Run("inferred offering", func(t *testing.T) {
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
		w.login(personToken("admin@acme.com"))
		r, err := w.svc.BlockKernel().Publish(kernelCtx(t.Context(), base), p, block.Approval{})
		if err != nil || r.Repo != w.host+"/acme/offerings/xbucket" || r.Version != "1.0.0" || r.Digest == "" {
			t.Fatalf("%+v %v", r, err)
		}
	})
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

// TestKernelAcceptEdit: an accept edit plans the acceptance record through
// pacto accept's engine and publishes it bound to the intent: an agent's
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
	if _, err := k.Publish(ctx, p, block.Approval{Agent: true}); refusalOf(t, err).Code != refusal.PlanStale {
		t.Fatal(err)
	}
}

// TestKernelRefusesUnregisteredStarts: each planner names the starts it
// registers; any other start, or none, is ArgumentInvalid.
func TestKernelRefusesUnregisteredStarts(t *testing.T) {
	k := NewService(nil, nil).BlockKernel()
	for _, c := range []block.Change{
		{Kind: block.KindService, Registry: "reg.io/acme", Start: &block.Start{Catalog: &block.Ref{}}},
		{Kind: block.KindOffering, Start: &block.Start{Import: &block.Ref{}}},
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
	_, err = k.Publish(t.Context(), block.Plan{Kind: block.KindOffering, IntentDigest: "sha256:a", Change: block.Change{Start: &block.Start{Wrap: &block.WrapSource{}}}}, block.Approval{})
	if r, ok := refusal.As(err); !ok || !strings.Contains(r.Message, "pacto publish") {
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

// TestWrapStartPassesT1ToT4: a wrapped draft whose chosen values hold
// today's values inside their bounds plans with no refusal and an intent
// over every file; a value outside its chosen bounds is refused with its
// parameter code, and so is a draft wrapgen cannot start.
func TestWrapStartPassesT1ToT4(t *testing.T) {
	k := NewService(nil, nil).BlockKernel()
	p, err := k.PlanChange(t.Context(), wrapChange(2))
	if err != nil || p.Name != "web" || len(p.Refusals) != 0 || !strings.Contains(string(p.Declarations), "offering: web") || len(p.Files) < 3 || !strings.HasPrefix(p.IntentDigest, "sha256:") {
		t.Fatalf("%s %v %v", p.Declarations, p.Refusals, err)
	}
	p, err = k.PlanChange(t.Context(), wrapChange(9))
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ParameterOutOfRange || p.IntentDigest == "" {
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
	p, err := NewService(nil, nil).BlockKernel().PlanChange(t.Context(), wrapChange(2))
	if err != nil {
		t.Fatal(err)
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
// by the version it declares; an offering whose schema is a ref leaves the
// parameter checks not run.
func TestBlockTestThroughTheRealRegistry(t *testing.T) {
	e := newCreateEnv(t, nil)
	k := e.svc.BlockKernel()
	rep := k.Test(t.Context(), block.Ref{Repo: e.host + "/acme/postgresql", Digest: e.pg})
	if rep.Verdict != block.VerdictIncomplete || rep.Checks[0].Verdict != block.VerdictNotRun || rep.Checks[0].Refusals[0].Code != refusal.BlockSignatureUnverified {
		t.Fatalf("%+v", rep)
	}
	d := e.publishBundle(t, e.host+"/acme/refd", "1.0.0", map[string]string{
		"pacto.yaml": "pactoVersion: \"2.5\"\nservice: {name: refd, version: 1.0.0, offering: refd}\nconfigurations:\n  - {name: p, ref: \"oci://reg.io/acme/base:1.0.0\"}\n"}, nil)
	rep = k.Test(t.Context(), block.Ref{Repo: e.host + "/acme/refd", Version: "1.0.0", Digest: d})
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
	// A kind filter reads at most Limit entries a page, matched or not: a
	// short page with Next, never the whole index in one call.
	if page, _ := k.List(t.Context(), block.ListQuery{Registry: e.ir.host + "/acme/x", Kind: block.KindOffering, Limit: 1}); len(page.Blocks) != 0 || page.Next != "1" {
		t.Fatalf("bounded: %+v", page)
	}
	testBlockRegistryListFailures(t, e, k)
}

// testBlockRegistryListFailures: a bad cursor is refused, an unreadable
// bundle or an absent index makes the page partial.
func testBlockRegistryListFailures(t *testing.T, e *idxEnv, k *block.Kernel) {
	t.Helper()
	// A cursor that is no position in the index is refused at cursor.
	for _, c := range []string{"-1", "x", "3"} {
		if _, err := k.List(t.Context(), block.ListQuery{Registry: e.ir.host + "/acme/x", Cursor: c}); refusalOf(t, err).Code != refusal.ArgumentInvalid || refusalOf(t, err).Path != "cursor" {
			t.Fatalf("cursor %q: %v", c, err)
		}
	}
	e.svc.BundleStore = &testutil.MockBundleStore{PullFn: func(context.Context, string) (*contract.Bundle, error) { return nil, errors.New("registry down") }}
	if page, _ := k.List(t.Context(), block.ListQuery{Registry: e.ir.host + "/acme/x"}); len(page.Blocks) != 0 || !strings.Contains(page.Partial, "registry down") {
		t.Fatalf("%+v", page)
	}
	if page, _ := k.List(t.Context(), block.ListQuery{Registry: e.ir.host + "/other/x"}); page.Partial == "" {
		t.Fatalf("absent index: %+v", page)
	}
}

// TestKernelDeclareEntryPoints: pacto declare's and pacto claim's plan and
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

// TestKernelAcceptEntryPoints: pacto accept's plan and run go through the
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

// TestServiceScratchStart: a scratch start with only a name and an owner
// drafts the two-line contract that names them, reading no folder, and a
// name or owner outside the pattern is refused.
func TestServiceScratchStart(t *testing.T) {
	k := NewService(nil, nil).BlockKernel()
	plan := func(name, owner string) (block.Plan, error) {
		return k.PlanChange(t.Context(), block.Change{Kind: block.KindService, Name: name, Owner: owner, Start: &block.Start{Scratch: &block.Scratch{}}})
	}
	p, err := plan("payments", "team-payments")
	if err != nil || p.Name != "payments" || !strings.HasPrefix(p.IntentDigest, "sha256:") ||
		string(p.Declarations) != "service:\n  {name: payments, owner: {team: team-payments}}\n" {
		t.Fatalf("%s %s %v", p.Declarations, p.IntentDigest, err)
	}
	if _, err := contract.Parse(strings.NewReader(string(p.Declarations))); err != nil {
		t.Fatalf("the blank draft does not parse: %v", err)
	}
	if p, err := plan("payments", ""); err != nil || string(p.Declarations) != "service:\n  {name: payments}\n" {
		t.Fatalf("%s %v", p.Declarations, err)
	}
	for _, c := range [][2]string{{"", "team-payments"}, {"payments", "Team Payments"}} {
		if _, err := plan(c[0], c[1]); err == nil {
			t.Errorf("%v planned", c)
		}
	}
}

// TestServiceScratchStartFromFolder: a scratch start with a folder plans it
// as pacto init does and writes nothing; a file is refused, and no scratch
// draft publishes: the person writes the files and runs pacto publish.
func TestServiceScratchStartFromFolder(t *testing.T) {
	k := NewService(nil, nil).BlockKernel()
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/Dockerfile", []byte("FROM scratch\nEXPOSE 8080\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := block.Change{Kind: block.KindService, Name: "payments", Owner: "team-payments", Start: &block.Start{Scratch: &block.Scratch{Dir: dir}}}
	p, err := k.PlanChange(t.Context(), c)
	if err != nil || !strings.Contains(string(p.Declarations), "name: payments") || p.Files["pacto.yaml"] == nil {
		t.Fatalf("%v %v", p.Files, err)
	}
	if _, err := os.Stat(dir + "/pacto.yaml"); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("planning a folder wrote its pacto.yaml")
	}
	c.Start.Scratch.Dir = dir + "/Dockerfile"
	if _, err := k.PlanChange(t.Context(), c); err == nil {
		t.Fatal("a file planned as a folder")
	}
	_, err = k.Publish(t.Context(), block.Plan{Kind: block.KindService, IntentDigest: "sha256:a", Change: c}, block.Approval{})
	if r, ok := refusal.As(err); !ok || !strings.Contains(r.Message, "pacto publish") {
		t.Fatal(err)
	}
}
