package cli

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/diff"
)

// TestBlockPrintsGradeReasonsAndCheckoutDraft: a grade prints its reasons
// (cold test r13 M15), and a publish that wrote a checkout's draft says the
// checkout is unchanged and what follows (cold test r13 B2).
func TestBlockPrintsGradeReasonsAndCheckoutDraft(t *testing.T) {
	var buf strings.Builder
	cmd := &cobra.Command{}
	cmd.SetOut(&buf)
	p := block.Plan{Kind: block.KindService, Name: "pay", Diff: diff.Result{Classification: diff.Breaking,
		Changes: []diff.Change{{Path: "interfaces.api", Reason: "removed", Classification: diff.Breaking}}}}
	if err := printBlockPlan(cmd, viper.New(), "text", p, &app.BlockSeen{}, nil); err != nil ||
		!strings.Contains(buf.String(), "grade: BREAKING\n  because interfaces.api: removed\n") {
		t.Fatal(err, buf.String())
	}
	buf.Reset()
	r := block.Ref{Repo: "/drafts/pay", Version: "checkout-draft"}
	if err := printBlockPublished(cmd, viper.New(), "text", r, &app.BlockSeen{}, nil); err != nil ||
		!strings.Contains(buf.String(), "wrote a draft into /drafts/pay; the checkout is unchanged") || !strings.Contains(buf.String(), "pacto block publish --plan") {
		t.Fatal(err, buf.String())
	}
}
