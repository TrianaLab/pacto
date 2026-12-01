package block

import (
	"context"
	"errors"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// renderReport tests b with render as the golden renderer.
func renderReport(t *testing.T, b Block, render RenderFunc) Report {
	t.Helper()
	trusted := func(context.Context) Facts { return Facts{Trust: &Trust{Signers: []string{"ci@acme"}}} }
	return NewKernel(Options{Registry: (&fakeRegistry{}).add(b), Facts: trusted, Render: render, Renderer: fakeRenderer(goodRender), Applier: fakeApplier{}}).
		Test(t.Context(), b.Ref, TestOptions{})
}

// TestRenderNotRunIsPartial: with no golden renderer, or one that could not
// run, check 9 is not run and the report incomplete, never passed.
func TestRenderNotRunIsPartial(t *testing.T) {
	for _, render := range []RenderFunc{nil, func(context.Context, Block, map[string]any) (string, error) {
		return "", errors.New("the crossplane CLI is not on PATH")
	}} {
		rep := renderReport(t, suiteBlock(t), render)
		if c := rep.Checks[8]; c.Verdict != VerdictNotRun || c.Why == "" || rep.Verdict != VerdictIncomplete {
			t.Fatalf("%s %+v", rep.Verdict, c)
		}
	}
}

// TestRenderDiffFails: a render unlike the golden fails check 9 with
// RenderDiffers; a renderer's refusal fails it with its own code; a match
// passes, and the renderer is handed the block's defaults.
func TestRenderDiffFails(t *testing.T) {
	var got map[string]any
	match := func(_ context.Context, _ Block, fixtures map[string]any) (string, error) {
		got = fixtures
		return "", nil
	}
	rep := renderReport(t, suiteBlock(t), match)
	if c := rep.Checks[8]; c.Verdict != VerdictPassed || got["class"] != "small" || rep.Verdict != VerdictPassed {
		t.Fatalf("%s %+v %v", rep.Verdict, c, got)
	}
	for code, render := range map[refusal.Code]RenderFunc{
		refusal.RenderDiffers: func(context.Context, Block, map[string]any) (string, error) {
			return "composition-small line 3: golden \"a\", render \"b\"", nil
		},
		refusal.ContractInvalid: func(context.Context, Block, map[string]any) (string, error) {
			return "", refusal.New(refusal.ContractInvalid, "render", "the composition does not parse")
		},
	} {
		rep := renderReport(t, suiteBlock(t), render)
		if c := rep.Checks[8]; c.Verdict != VerdictFailed || c.Refusals[0].Code != code || rep.Verdict != VerdictFailed {
			t.Errorf("%s: %s %+v", code, rep.Verdict, c)
		}
	}
}

// TestRenderPassForNoneAdapter: a kind no adapter renders skips check 9 as
// n/a, which leaves the verdict to the other checks.
func TestRenderPassForNoneAdapter(t *testing.T) {
	b := suiteBlock(t)
	b.Kind = KindGoldenPath
	called := false
	rep := renderReport(t, b, func(context.Context, Block, map[string]any) (string, error) { called = true; return "differs", nil })
	if c := rep.Checks[8]; c.Verdict != VerdictNotApplicable || called {
		t.Fatalf("%+v", c)
	}
}
