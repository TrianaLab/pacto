package block

import (
	"context"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// RenderFunc renders block b's fixture values with the adapter of its kind
// and answers how the render differs from the golden render committed
// beside the block, "" when it does not. An error that is a refusal fails
// check 9; any other leaves it not run (a renderer that could not run, or
// no golden to compare with).
type RenderFunc func(ctx context.Context, b Block, fixtures map[string]any) (diff string, err error)

// goldenCheck (9): the block's adapter renders its fixtures exactly as the
// committed golden says. A kind no adapter renders has nothing to compare
// (n/a); with no renderer the check is not run, so the report is
// incomplete, never passed.
// ponytail: the fixtures are the block's defaults; add a fixtures file
// when one set of values stops covering a block's render.
func goldenCheck(ctx context.Context, k *Kernel, b Block) (string, string, []refusal.Refusal) {
	switch {
	case specOf(b.Kind).Adapter == "none":
		return VerdictNotApplicable, "no adapter renders a " + string(b.Kind) + " block", nil
	case k.o.Render == nil:
		return VerdictNotRun, "no renderer is configured to render the fixtures against the committed golden", nil
	}
	diff, err := k.o.Render(ctx, b, defaultValues(b))
	if verdict, why, refs := portErr(err, "rendering the fixtures of "+b.Ref.String()); verdict != "" {
		return verdict, why, refs
	}
	if diff != "" {
		at := b.Ref.String()
		return "", "", []refusal.Refusal{*refusal.New(refusal.RenderDiffers, at, "The block "+at+" renders its fixtures unlike its committed golden: "+diff)}
	}
	return "", "", nil
}
