package block

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// fakeRenderer renders through render.
type fakeRenderer func(b Block, values map[string]any) ([]Object, error)

func (f fakeRenderer) Render(_ context.Context, b Block, values map[string]any) ([]Object, error) {
	return f(b, values)
}

// fakeApplier answers changed, or err, or refuses a dry run whose renders
// differ when refuseDiff.
type fakeApplier struct {
	changed, refuseDiff bool
	err                 error
}

func (f fakeApplier) DryRun(_ context.Context, current, next []Object) (bool, error) {
	if f.err != nil {
		return false, f.err
	}
	if f.refuseDiff && !reflect.DeepEqual(current, next) {
		return false, refusal.New(refusal.ContractInvalid, "rollback", "a field that cannot change changed")
	}
	return f.changed, nil
}

// fakeSandbox records the expiry it was asked for and answers err.
type fakeSandbox struct {
	expires *time.Time
	err     error
}

func (f fakeSandbox) Start(_ context.Context, _ Block, _ map[string]any, expires time.Time) (string, error) {
	*f.expires = expires
	return "sandbox-1", f.err
}

// labelled is the object a well-behaved adapter writes for suiteBlock.
func labelled(b Block, values map[string]any) Object {
	return Object{"apiVersion": "rds.aws.example/v1", "kind": "Instance",
		"metadata": map[string]any{"name": "db", "namespace": "team",
			"labels":      map[string]any{LabelManagedBy: ManagedBy, LabelBlock: b.Name, LabelBlockVersion: b.Version},
			"annotations": map[string]any{AnnotationDeletionPolicy: "Orphan"}},
		"spec": map[string]any{"compositionRef": map[string]any{"name": values["class"]},
			"forProvider": map[string]any{"instanceClass": values["class"], "allocatedStorage": values["storageGi"], "masterPassword": "pw"}}}
}

func goodRender(b Block, values map[string]any) ([]Object, error) {
	return []Object{labelled(b, values)}, nil
}

// testPortChecks: checks 11 to 14 run through the ports, one fixture fails
// each; a first version has nothing to roll back to (n/a).
func testPortChecks(t *testing.T, trusted func(context.Context) Facts) {
	t.Helper()
	base := []string{"passed", "passed", "passed", "passed", "passed", "passed", "passed", "passed", "not run", "passed", "passed", "passed", "n/a", "passed", "passed"}
	for _, tc := range []struct {
		check  int
		code   refusal.Code
		render fakeRenderer
		apply  fakeApplier
		prev   bool
	}{
		{0, "", goodRender, fakeApplier{}, false},
		{11, refusal.ParameterNotDeclared, func(b Block, v map[string]any) ([]Object, error) {
			o := labelled(b, v)
			o["spec"].(map[string]any)["forProvider"].(map[string]any)["allocatedStorage"] = 20
			return []Object{o}, nil
		}, fakeApplier{}, false},
		{12, refusal.ContractInvalid, goodRender, fakeApplier{changed: true}, false},
		{13, refusal.ContractInvalid, goodRender, fakeApplier{refuseDiff: true}, true},
		{14, refusal.ObjectNotLabeled, func(b Block, v map[string]any) ([]Object, error) {
			o := labelled(b, v)
			delete(o["metadata"].(map[string]any)["labels"].(map[string]any), LabelBlockVersion)
			return []Object{o}, nil
		}, fakeApplier{}, false},
		{14, refusal.ObjectNotLabeled, func(b Block, v map[string]any) ([]Object, error) {
			o := labelled(b, v)
			delete(o["metadata"].(map[string]any), "annotations")
			return []Object{o}, nil
		}, fakeApplier{}, false},
	} {
		b, reg := suiteBlock(t), &fakeRegistry{}
		want := slices.Clone(base)
		if tc.prev {
			old := suiteBlock(t)
			old.Ref, old.Version = Ref{Repo: b.Ref.Repo, Version: "0.9.0", Digest: "sha256:old"}, "0.9.0"
			reg.add(old)
			want[6], want[12] = "not run", "passed" // suiteBlock's declarations are no contract to grade

		}
		rep := NewKernel(Options{Registry: reg.add(b), Facts: trusted, Renderer: tc.render, Applier: tc.apply}).Test(t.Context(), b.Ref, TestOptions{})
		if tc.check == 0 {
			if rep.Verdict != VerdictIncomplete || !slices.Equal(verdicts(rep), want) || !strings.Contains(rep.Checks[12].Why, "first version") {
				t.Errorf("good: %s %v %+v", rep.Verdict, verdicts(rep), rep.Checks[12])
			}
			continue
		}
		want[tc.check-1] = "failed"
		if c := rep.Checks[tc.check-1]; rep.Verdict != VerdictFailed || !slices.Equal(verdicts(rep), want) || c.Refusals[0].Code != tc.code {
			t.Errorf("check %d (%s): %s %v %+v", tc.check, tc.code, rep.Verdict, verdicts(rep), c.Refusals)
		}
	}
}

// TestRenderChecksNotRunWithoutRenderer: with no renderer, or a port that
// could not answer, the checks that need it are not run with why and the
// report stays incomplete; a port's refusal fails its check.
func TestRenderChecksNotRunWithoutRenderer(t *testing.T) {
	b := suiteBlock(t)
	run := func(o Options) Report {
		o.Registry = (&fakeRegistry{}).add(b)
		return NewKernel(o).Test(t.Context(), b.Ref, TestOptions{})
	}
	rep := run(Options{})
	if rep.Verdict != VerdictIncomplete || rep.Checks[10].Why != noRenderer || rep.Checks[13].Verdict != VerdictNotRun || rep.Checks[11].Why != noRenderer {
		t.Fatalf("%+v", rep)
	}
	if rep := run(Options{Renderer: fakeRenderer(goodRender)}); rep.Checks[11].Verdict != VerdictNotRun || !strings.Contains(rep.Checks[12].Why, "no applier") {
		t.Fatalf("no applier: %+v", rep.Checks[11:13])
	}
	down := fakeRenderer(func(Block, map[string]any) ([]Object, error) { return nil, errors.New("cluster down") })
	rep = run(Options{Renderer: down, Applier: fakeApplier{}})
	for _, c := range rep.Checks[10:] {
		if c.Check != 13 && c.Check != 15 && (c.Verdict != VerdictNotRun || !strings.Contains(c.Why, "cluster down")) {
			t.Errorf("render down: %+v", c)
		}
	}
	refused := fakeRenderer(func(Block, map[string]any) ([]Object, error) {
		return nil, refusal.New(refusal.ParameterOutOfRange, "storageGi", "the producer refuses 500")
	})
	if rep := run(Options{Renderer: refused, Applier: fakeApplier{}}); rep.Verdict != VerdictFailed || rep.Checks[10].Refusals[0].Code != refusal.ParameterOutOfRange {
		t.Fatalf("render refused: %+v", rep.Checks[10])
	}
	if rep := run(Options{Renderer: fakeRenderer(goodRender), Applier: fakeApplier{err: errors.New("no dry run")}}); !strings.Contains(rep.Checks[11].Why, "no dry run") {
		t.Fatalf("dry run down: %+v", rep.Checks[11])
	}
}

// TestRollbackReadsTheVersionBefore: the version before is read from the
// registry; one that cannot be read leaves rollback not run.
func TestRollbackReadsTheVersionBefore(t *testing.T) {
	b := suiteBlock(t)
	old := suiteBlock(t)
	old.Ref, old.Version = Ref{Repo: b.Ref.Repo, Version: "0.9.0", Digest: "sha256:old"}, "0.9.0"
	ports := Options{Renderer: fakeRenderer(goodRender), Applier: fakeApplier{}}
	reg := (&fakeRegistry{prevErr: errors.New("tags down")}).add(b)
	ports.Registry = reg
	if c := NewKernel(ports).Test(t.Context(), b.Ref, TestOptions{}).Checks[12]; c.Verdict != VerdictNotRun || !strings.Contains(c.Why, "tags down") {
		t.Fatalf("previous unread: %+v", c)
	}
	// The version before is listed but cannot be resolved.
	gone := &fakeRegistry{}
	moved := old
	moved.Ref.Digest = "sha256:moved"
	gone.add(old).add(b)
	gone.blocks[old.Ref.Repo+"@"+old.Ref.Digest] = moved
	ports.Registry = gone
	if c := NewKernel(ports).Test(t.Context(), b.Ref, TestOptions{}).Checks[12]; c.Verdict != VerdictNotRun || c.Refusals[0].Code != refusal.NotFound {
		t.Fatalf("previous gone: %+v", c)
	}
	// The version before renders down.
	ports.Registry = (&fakeRegistry{}).add(old).add(b)
	ports.Renderer = fakeRenderer(func(blk Block, v map[string]any) ([]Object, error) {
		if blk.Version == "0.9.0" {
			return nil, errors.New("old producer gone")
		}
		return goodRender(blk, v)
	})
	if c := NewKernel(ports).Test(t.Context(), b.Ref, TestOptions{}).Checks[12]; c.Verdict != VerdictNotRun || !strings.Contains(c.Why, "old producer gone") {
		t.Fatalf("previous render down: %+v", c)
	}
	// A version before that rolls back and forward again passes.
	ports.Renderer = fakeRenderer(goodRender)
	if c := NewKernel(ports).Test(t.Context(), b.Ref, TestOptions{}).Checks[12]; c.Verdict != VerdictPassed {
		t.Fatalf("rollback: %+v", c)
	}
	// A draft tested with no registry cannot read the version before.
	k := NewKernel(Options{Renderer: fakeRenderer(goodRender), Applier: fakeApplier{}})
	if v, why, _ := rollbackCheck(t.Context(), k, b); v != VerdictNotRun || !strings.Contains(why, "no registry") {
		t.Fatalf("no registry: %s %s", v, why)
	}
}

// TestNoAdapterChecksAreNotApplicable: a kind no adapter applies has no
// render, re-apply or rollback (n/a), which never makes a report
// incomplete: it passes.
func TestNoAdapterChecksAreNotApplicable(t *testing.T) {
	b := Block{Ref: pinned("reg.io/acme/paths/http"), Kind: KindGoldenPath, Name: "http", Version: "1.0.0", Provenance: Provenance{Signer: "ci@acme"}}
	k := NewKernel(Options{Registry: (&fakeRegistry{}).add(b), Renderer: fakeRenderer(goodRender),
		Facts: func(context.Context) Facts { return Facts{Trust: &Trust{Signers: []string{"ci@acme"}}} }})
	rep := k.Test(t.Context(), b.Ref, TestOptions{})
	if rep.Checks[11].Verdict != VerdictNotApplicable || rep.Checks[12].Verdict != VerdictNotApplicable || rep.Checks[13].Verdict != VerdictPassed {
		t.Fatalf("%+v", rep.Checks[10:])
	}
	var notRun []int
	for _, c := range rep.Checks {
		if c.Verdict == VerdictNotRun {
			notRun = append(notRun, c.Check)
		}
	}
	if rep.Verdict != VerdictPassed || rep.Checks[8].Verdict != VerdictNotApplicable || notRun != nil {
		t.Fatalf("%s %v", rep.Verdict, notRun)
	}
}

// TestRenderScrubsSecretsAndWriteOnly: no render leaves the kernel with a
// Secret's data or a value a writeOnly parameter sets; the renderer's
// objects are not changed.
func TestRenderScrubsSecretsAndWriteOnly(t *testing.T) {
	b := suiteBlock(t)
	secret := Object{"apiVersion": "v1", "kind": "Secret", "data": map[string]any{"password": "aHVudGVyMg=="}, "stringData": map[string]any{"url": "postgres://x"}}
	list := Object{"kind": "List", "items": []any{"a", "b"}}
	objs := []Object{secret, labelled(b, map[string]any{"class": "small"}), list}
	out := scrubRender(b, objs)
	if out[0]["data"].(map[string]any)["password"] != redacted || out[0]["stringData"].(map[string]any)["url"] != redacted {
		t.Fatalf("secret: %+v", out[0])
	}
	if got, _ := valueAt(out[1], Segments("spec.forProvider.masterPassword")); got != redacted {
		t.Fatalf("writeOnly: %v", got)
	}
	if got, _ := valueAt(out[1], Segments("spec.forProvider.instanceClass")); got != "small" {
		t.Fatalf("kept: %v", got)
	}
	if secret["data"].(map[string]any)["password"] != "aHVudGVyMg==" {
		t.Fatal("the renderer's object changed")
	}
	// A Secret wrapped in a provider-kubernetes Object or a List is a Secret
	// too (sec-c S-20).
	wrapped := scrubRender(b, []Object{
		{"kind": "Object", "spec": map[string]any{"forProvider": map[string]any{"manifest": secret}}},
		{"kind": "List", "items": []any{secret}},
	})
	if got, _ := valueAt(wrapped[0], Segments("spec.forProvider.manifest.data.password")); got != redacted {
		t.Fatalf("wrapped secret: %v", got)
	}
	if got, _ := valueAt(wrapped[1], Segments("items[0].stringData.url")); got != redacted {
		t.Fatalf("listed secret: %v", got)
	}
	// An index segment is read and redacted inside a list.
	redact(out[2], []string{"items", "1"})
	if v, ok := valueAt(out[2], []string{"items", "1"}); !ok || v != redacted {
		t.Fatalf("index: %v", out[2])
	}
	for _, segs := range [][]string{nil, {"items", "9"}, {"items", "x"}, {"kind", "deeper"}} {
		if _, ok := valueAt(out[2], segs); ok {
			t.Errorf("%v found", segs)
		}
	}
}

// TestPlanRenderIsScrubbed: a plan carries its draft's render at its
// defaults, scrubbed; a render that fails refuses the plan.
func TestPlanRenderIsScrubbed(t *testing.T) {
	b := suiteBlock(t)
	off := &fakePlanner{files: b.Files, params: b.Params}
	secretRender := fakeRenderer(func(blk Block, v map[string]any) ([]Object, error) {
		return []Object{labelled(blk, v), {"kind": "Secret", "data": map[string]any{"k": "v"}}}, nil
	})
	k := NewKernel(Options{Planners: map[Kind]Planner{KindOffering: off}, Renderer: secretRender})
	p, err := k.PlanChange(t.Context(), Change{Kind: KindOffering, Name: "postgresql", Registry: "reg.io/acme", Version: "1.1.0"})
	if err != nil || len(p.Render) != 2 || p.Render[1]["data"].(map[string]any)["k"] != redacted {
		t.Fatalf("%v %+v", err, p.Render)
	}
	if got, _ := valueAt(p.Render[0], Segments("spec.forProvider.allocatedStorage")); got != float64(20) {
		t.Fatalf("defaults: %v", got)
	}
	down := fakeRenderer(func(Block, map[string]any) ([]Object, error) { return nil, errors.New("cluster down") })
	k = NewKernel(Options{Planners: map[Kind]Planner{KindOffering: off}, Renderer: down})
	if _, err := k.PlanChange(t.Context(), Change{Kind: KindOffering, Name: "postgresql"}); !isCode(err, refusal.ClusterUnreachable) {
		t.Fatalf("render down: %v", err)
	}
	refused := fakeRenderer(func(Block, map[string]any) ([]Object, error) {
		return nil, refusal.New(refusal.ParameterOutOfRange, "x", "no")
	})
	k = NewKernel(Options{Planners: map[Kind]Planner{KindOffering: off}, Renderer: refused})
	if _, err := k.PlanChange(t.Context(), Change{Kind: KindOffering, Name: "postgresql"}); !isCode(err, refusal.ParameterOutOfRange) {
		t.Fatalf("render refused: %v", err)
	}
}

// TestObjectNotLabeledAtPublish: publish renders the draft again and
// refuses an object without the block's labels; a labelled render, a
// delete and a kernel with no renderer reach the planner.
func TestObjectNotLabeledAtPublish(t *testing.T) {
	b := suiteBlock(t)
	unlabelled := fakeRenderer(func(blk Block, v map[string]any) ([]Object, error) {
		o := labelled(blk, v)
		o["metadata"].(map[string]any)["labels"] = map[string]any{LabelManagedBy: ManagedBy}
		return []Object{o}, nil
	})
	c := Change{Kind: KindOffering, Name: "postgresql", Registry: "reg.io/acme", Version: "1.1.0"}
	for _, tc := range []struct {
		render  Renderer
		planErr error
		want    refusal.Code
	}{
		{unlabelled, nil, refusal.ObjectNotLabeled},
		{fakeRenderer(goodRender), nil, ""},
		{nil, nil, ""},
		{fakeRenderer(goodRender), refusal.New(refusal.RegistryUnreadable, "x", "down"), refusal.RegistryUnreadable},
	} {
		off := &fakePlanner{files: b.Files, params: b.Params}
		k := NewKernel(Options{Planners: map[Kind]Planner{KindOffering: off}, Renderer: tc.render})
		p := Plan{Kind: KindOffering, Name: "postgresql", Change: c, IntentDigest: "sha256:intent"}
		off.err = tc.planErr
		_, err := k.Publish(t.Context(), p, Approval{})
		if tc.want == "" && (err != nil || len(off.approvals) != 1) || tc.want != "" && (!isCode(err, tc.want) || len(off.approvals) != 0) {
			t.Errorf("%s: %v %d", tc.want, err, len(off.approvals))
		}
	}
	// A render limited to the kinds the row writes checks only those.
	spec := KindSpec{Writes: []GVK{{"rds.aws.example", "v1", "Instance"}}}
	if got := written(spec, []Object{{"apiVersion": "v1", "kind": "ConfigMap"}, labelled(b, nil)}); len(got) != 1 || got[0]["kind"] != "Instance" {
		t.Fatalf("written: %+v", got)
	}
	// An object another object owns is its owner's controller's to write.
	owned := labelled(b, nil)
	owned["metadata"] = map[string]any{"name": "db-1", "ownerReferences": []any{map[string]any{"kind": "XPostgres", "name": "db"}}}
	if got := written(KindSpec{}, []Object{owned, labelled(b, nil)}); len(got) != 1 || got[0]["metadata"].(map[string]any)["name"] != "db" {
		t.Fatalf("owned: %+v", got)
	}
}

// TestNotRenderedIsNoRender: a renderer that renders nothing for a block
// leaves the plan without a render or a refusal, and the checks that
// render not run, as with no renderer.
func TestNotRenderedIsNoRender(t *testing.T) {
	b := suiteBlock(t)
	none := fakeRenderer(func(Block, map[string]any) ([]Object, error) { return nil, ErrNotRendered })
	off := &fakePlanner{files: b.Files, params: b.Params}
	k := NewKernel(Options{Planners: map[Kind]Planner{KindOffering: off}, Renderer: none})
	c := Change{Kind: KindOffering, Name: "postgresql", Registry: "reg.io/acme", Version: "1.1.0"}
	if p, err := k.PlanChange(t.Context(), c); err != nil || p.Render != nil {
		t.Fatalf("plan: %v %+v", err, p.Render)
	}
	if _, err := k.Publish(t.Context(), Plan{Kind: KindOffering, Name: "postgresql", Change: c, IntentDigest: "sha256:intent"}, Approval{}); err != nil || len(off.approvals) != 1 {
		t.Fatalf("publish: %v", err)
	}
	rep := NewKernel(Options{Registry: (&fakeRegistry{}).add(b), Renderer: none, Applier: fakeApplier{}}).Test(t.Context(), b.Ref, TestOptions{})
	if rep.Checks[10].Verdict != VerdictNotRun || rep.Checks[13].Verdict != VerdictNotRun || !strings.Contains(rep.Checks[13].Why, ErrNotRendered.Error()) {
		t.Fatalf("suite: %+v", rep.Checks[10:])
	}
}

// TestTestPlanDraft: a plan is tested on the draft it would publish, while
// it still carries the intent digest a person reviewed.
func TestTestPlanDraft(t *testing.T) {
	b := suiteBlock(t)
	off := &fakePlanner{files: b.Files, params: b.Params}
	k := NewKernel(Options{Planners: map[Kind]Planner{KindOffering: off}, Registry: &fakeRegistry{}})
	c := Change{Kind: KindOffering, Name: "postgresql", Registry: "reg.io/acme", Version: "1.1.0"}
	rep := k.TestPlan(t.Context(), Plan{Kind: KindOffering, Name: "postgresql", Change: c, IntentDigest: "sha256:intent"}, TestOptions{})
	if rep.Ref.Repo != "reg.io/acme/postgresql" || rep.Checks[1].Verdict != VerdictPassed || rep.Checks[7].Verdict != VerdictPassed || len(rep.Checks) != 15 {
		t.Fatalf("draft: %+v", rep)
	}
	for _, tc := range []struct {
		p    Plan
		err  error
		want refusal.Code
	}{
		{Plan{Kind: KindOffering, Name: "postgresql", Change: c}, nil, refusal.IntentRequired},
		{Plan{Kind: KindOffering, Name: "postgresql", Change: c, IntentDigest: "sha256:other"}, nil, refusal.PlanStale},
		{Plan{Kind: KindOffering, Name: "postgresql", Change: c, IntentDigest: "sha256:intent"}, errors.New("engine down"), refusal.ArgumentInvalid},
		{Plan{Kind: KindPolicy, Name: "p", Change: Change{Kind: KindPolicy}, IntentDigest: "sha256:intent"}, nil, refusal.ArgumentInvalid},
	} {
		off.err = tc.err
		rep := k.TestPlan(t.Context(), tc.p, TestOptions{Sandbox: true})
		if rep.Verdict != VerdictFailed || rep.Checks[0].Refusals[0].Code != tc.want || rep.Sandbox != nil {
			t.Errorf("%s: %+v", tc.want, rep)
		}
	}
	// A draft composed of a producer by digest resolves it.
	pg := pinned("reg.io/producers/pg")
	b.Files[ProducersFile] = []byte("producers:\n  staging: " + pg.String() + "\n")
	off.err, off.files = nil, b.Files
	k = NewKernel(Options{Planners: map[Kind]Planner{KindOffering: off}, Registry: (&fakeRegistry{}).add(Block{Ref: pg, Kind: KindProducer})})
	rep = k.TestPlan(t.Context(), Plan{Kind: KindOffering, Name: "postgresql", Change: c, IntentDigest: "sha256:intent"}, TestOptions{})
	if rep.Checks[7].Verdict != VerdictPassed || rep.Checks[0].Verdict == VerdictFailed {
		t.Fatalf("producer: %+v", rep.Checks)
	}
}

// TestSandboxCarriesExpires: a sandbox instance is started with the block's
// defaults and an expiry SandboxTTL from now, which the report carries.
func TestSandboxCarriesExpires(t *testing.T) {
	b := suiteBlock(t)
	var expires time.Time
	k := NewKernel(Options{Registry: (&fakeRegistry{}).add(b), Sandbox: fakeSandbox{expires: &expires}})
	before := time.Now()
	sb := k.Test(t.Context(), b.Ref, TestOptions{Sandbox: true}).Sandbox
	if sb == nil || sb.Operation != "sandbox-1" || expires.Before(before.Add(SandboxTTL)) || expires.After(time.Now().Add(SandboxTTL)) || sb.Expires != expires.Format(time.RFC3339) {
		t.Fatalf("%+v %v", sb, expires)
	}
	if rep := k.Test(t.Context(), b.Ref, TestOptions{}); rep.Sandbox != nil {
		t.Fatalf("not asked: %+v", rep.Sandbox)
	}
	for _, tc := range []struct {
		port Sandbox
		why  string
		code refusal.Code
	}{
		{nil, "no sandbox is configured", ""},
		{fakeSandbox{expires: &expires, err: errors.New("quota")}, "quota", ""},
		{fakeSandbox{expires: &expires, err: refusal.New(refusal.ProvisionTooLarge, "x", "too big")}, "", refusal.ProvisionTooLarge},
	} {
		sb := NewKernel(Options{Registry: (&fakeRegistry{}).add(b), Sandbox: tc.port}).Test(t.Context(), b.Ref, TestOptions{Sandbox: true}).Sandbox
		if sb.Operation != "" || !strings.Contains(sb.Why, tc.why) || tc.code != "" && sb.Refusals[0].Code != tc.code {
			t.Errorf("%+v", sb)
		}
	}
}

// TestSandboxByAgentNeedsPersonUnlessCostNone: an agent starts a sandbox
// only when every producer declares cost: none; a person always may.
func TestSandboxByAgentNeedsPersonUnlessCostNone(t *testing.T) {
	var expires time.Time
	for _, tc := range []struct {
		costs   []string
		agent   bool
		started bool
	}{
		{[]string{CostNone, CostNone}, true, true},
		{[]string{CostNone, ""}, true, false},
		{[]string{""}, false, true},
	} {
		b := suiteBlock(t)
		for _, c := range tc.costs {
			b.Requires = append(b.Requires, Requirement{Kind: RequirementProducer, Name: "pg", Ref: "reg.io/p@sha256:p", Cost: c})
		}
		k := NewKernel(Options{Registry: (&fakeRegistry{}).add(b), Sandbox: fakeSandbox{expires: &expires}})
		sb := k.Test(t.Context(), b.Ref, TestOptions{Sandbox: true, Approval: Approval{Agent: tc.agent}}).Sandbox
		if started := sb.Operation != ""; started != tc.started || !started && sb.Refusals[0].Code != refusal.AgentsMayNotApprove {
			t.Errorf("%+v: %+v", tc, sb)
		}
	}
}

// TestSandboxUnknownCostNeedsPerson: a block whose producers say nothing
// of cost, or that names none, may cost money: an agent is refused.
func TestSandboxUnknownCostNeedsPerson(t *testing.T) {
	var expires time.Time
	b := suiteBlock(t)
	k := NewKernel(Options{Registry: (&fakeRegistry{}).add(b), Sandbox: fakeSandbox{expires: &expires}})
	sb := k.Test(t.Context(), b.Ref, TestOptions{Sandbox: true, Approval: Approval{Agent: true}}).Sandbox
	if sb.Operation != "" || sb.Refusals[0].Code != refusal.AgentsMayNotApprove || !expires.IsZero() {
		t.Fatalf("%+v", sb)
	}
	reqs, err := ReadProducers([]byte("producers:\n  staging: reg.io/p@sha256:p\ncost: none\n"))
	if err != nil || reqs[0].Cost != CostNone {
		t.Fatalf("%v %+v", err, reqs)
	}
}

// TestSamplesAndValues: the values a render tries, once each, and the
// values a parameter path sets.
func TestSamplesAndValues(t *testing.T) {
	if got := samples(map[string]any{"enum": []any{"a", "b"}, "default": "a"}); !slices.Equal(got, []any{"a", "b"}) {
		t.Fatalf("enum: %v", got)
	}
	if got := samples(map[string]any{"minimum": 1.0, "maximum": 3.0}); !slices.Equal(got, []any{1.0, 3.0}) {
		t.Fatalf("bounds: %v", got)
	}
	if got := withValue(map[string]any{"a": map[string]any{"x": 1.0}}, "a.b.c", 2); !reflect.DeepEqual(got, map[string]any{"a": map[string]any{"x": 1.0, "b": map[string]any{"c": 2}}}) {
		t.Fatalf("nested: %v", got)
	}
	if got := withValue(nil, "a", 1); got["a"] != 1 {
		t.Fatalf("nil: %v", got)
	}
}

// TestPrivilegedFieldStaysApproved: a render that sets a field granting
// access to a value its parameter does not approve fails check 11.
func TestPrivilegedFieldStaysApproved(t *testing.T) {
	p := param{path: "role", node: map[string]any{"enum": []any{"reader"}}}
	if r := privilegedOutside(p, "spec.serviceAccountName", "admin"); r == nil || r.Code != refusal.TierNotTunable {
		t.Fatalf("%+v", r)
	}
	for _, got := range []any{"reader"} {
		if r := privilegedOutside(p, "spec.serviceAccountName", got); r != nil {
			t.Fatalf("%+v", r)
		}
	}
	if r := privilegedOutside(p, "spec.replicas", "admin"); r != nil {
		t.Fatalf("not privileged: %+v", r)
	}
}

// TestRenderCheckPrivileged: check 11 fails a render that sets a field
// granting access outside the enum its parameter approves.
func TestRenderCheckPrivileged(t *testing.T) {
	b := Block{Ref: pinned("reg.io/acme/queue"), Kind: KindOffering, Name: "queue", Version: "1.0.0",
		Params: map[string]any{"type": "object", "properties": map[string]any{
			"role": map[string]any{"type": "string", "enum": []any{"reader", "writer"}, "x-pacto-tier": "tunable"}}},
		Files: map[string][]byte{"composition.yaml": []byte("patches:\n  - {fromFieldPath: spec.role, toFieldPath: spec.forProvider.roleName}\n")}}
	admin := fakeRenderer(func(Block, map[string]any) ([]Object, error) {
		return []Object{{"spec": map[string]any{"forProvider": map[string]any{"roleName": "admin"}}}}, nil
	})
	b.Params["properties"].(map[string]any)["size"] = map[string]any{"type": "integer", "minimum": 1, "maximum": 3}
	_, _, out := renderCheck(t.Context(), NewKernel(Options{Renderer: admin}), b)
	var codes []refusal.Code
	for _, r := range out {
		codes = append(codes, r.Code)
	}
	if !slices.Equal(codes, []refusal.Code{refusal.TierNotTunable, refusal.TierNotTunable, refusal.ParameterNotDeclared}) {
		t.Fatalf("%v %+v", codes, out)
	}
	// A render that holds no bound field changes nothing either; a kind
	// with no bindings scrubs only Secrets.
	empty := fakeRenderer(func(Block, map[string]any) ([]Object, error) { return nil, nil })
	if _, _, out := renderCheck(t.Context(), NewKernel(Options{Renderer: empty}), b); len(out) != 1 || out[0].Code != refusal.ParameterNotDeclared {
		t.Fatalf("empty: %+v", out)
	}
	b.Kind = KindPolicy
	b.Params["properties"].(map[string]any)["role"].(map[string]any)["writeOnly"] = true
	if out := scrubRender(b, []Object{{"spec": map[string]any{"forProvider": map[string]any{"roleName": "x"}}}}); out[0]["spec"].(map[string]any)["forProvider"].(map[string]any)["roleName"] != "x" {
		t.Fatalf("no bindings: %+v", out)
	}
}

// TestRenderScrubsUnderWriteOnlyObject: a parameter under a writeOnly
// object is a secret too, so the field it sets is redacted.
func TestRenderScrubsUnderWriteOnlyObject(t *testing.T) {
	b := boundBlock(t, `{"creds":{"type":"object","writeOnly":true,"properties":{"token":{"type":"string"}}}}`,
		"{fromFieldPath: spec.creds.token, toFieldPath: spec.forProvider.apiToken}")
	obj := Object{"kind": "Instance", "spec": map[string]any{"forProvider": map[string]any{"apiToken": "s3cret"}}}
	if got, _ := valueAt(scrubRender(b, []Object{obj})[0], Segments("spec.forProvider.apiToken")); got != redacted {
		t.Fatalf("apiToken: %v", got)
	}
}
