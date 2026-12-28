package cli

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// heldPlanner holds every plan for a person, as the golden-path planner
// holds a path whose signature no template key verified.
type heldPlanner struct{}

func (heldPlanner) Plan(context.Context, block.Change) (block.Plan, error) {
	r := refusal.New(refusal.BlockSignatureUnverified, "r/p@sha256:p", "the golden path r/p has no verified signature; it is held for a person")
	return block.Plan{NeedsPerson: []refusal.Code{r.Code}, Refusals: []refusal.Refusal{*r}}, r
}

func (heldPlanner) Publish(context.Context, block.Plan, block.Approval) (block.Ref, error) {
	return block.Ref{}, nil
}

// TestBlockPlanHeldForAPerson: a held golden-path create prints the code
// that needs a person, no intent digest and exits 1, as text and as JSON.
func TestBlockPlanHeldForAPerson(t *testing.T) {
	noKube(t)
	d := defaultDeps()
	d.blockKernel = func(*app.Service) *block.Kernel {
		return block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindGoldenPath: heldPlanner{}}})
	}
	args := []string{"block", "plan", "golden-path/invoices", "--start", "golden-path:r/p:1@sha256:p", "--registry", "r/acme"}
	out, _, err := runRoot(t, d, nil, args...)
	// a refused plan prints only its refusal (unified audit R13-33, RC80)
	if !isCode(err, refusal.BlockSignatureUnverified) || strings.Contains(out, "needs a person") || strings.Contains(out, "intent:") {
		t.Fatalf("%v\n%s", err, out)
	}
	out, _, err = runRoot(t, d, nil, append(args, "-o", "json")...)
	var v app.BlockPlanDoc
	if jerr := json.Unmarshal([]byte(out), &v); jerr != nil || err == nil || len(v.NeedsPerson) != 0 || len(v.Refusals) != 1 || v.Refusals[0].Code != refusal.BlockSignatureUnverified || v.IntentDigest != "" {
		t.Fatalf("%v %v %+v\n%s", err, jerr, v, out)
	}
}
