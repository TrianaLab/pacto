package cli

import (
	"context"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/trianalab/pacto/v5/internal/app"
	pactomcp "github.com/trianalab/pacto/v5/internal/mcp"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/diff"
	"github.com/trianalab/pacto/v5/pkg/refusal"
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
	if err := printBlockPlan(cmd, viper.New(), "text", p, &app.BlockSeen{}, refusal.Next{}, nil); err != nil ||
		!strings.Contains(buf.String(), "grade: BREAKING\n  because interfaces.api: removed\n") {
		t.Fatal(err, buf.String())
	}
	buf.Reset()
	r := block.Ref{Repo: "/drafts/pay", Version: "checkout-draft"}
	if err := printBlockPublished(cmd, viper.New(), "text", r, &app.BlockSeen{}, pendingKept{}, nil); err != nil ||
		!strings.Contains(buf.String(), "wrote a draft into /drafts/pay; the checkout is unchanged") || !strings.Contains(buf.String(), "pacto block publish --plan") {
		t.Fatal(err, buf.String())
	}
}

// TestBlockPrintsDrafts (cold test r14): a publish written under a draft
// tag says nothing is published and who publishes it, and a preview whose
// steps were drafted says its environment starts once a person publishes
// them.
func TestBlockPrintsDrafts(t *testing.T) {
	var buf strings.Builder
	cmd := &cobra.Command{}
	cmd.SetOut(&buf)
	r := block.Ref{Repo: "reg.example/acme/pay", Version: "draft-3"}
	if err := printBlockPublished(cmd, viper.New(), "text", r, &app.BlockSeen{}, pendingKept{}, nil); err != nil ||
		!strings.Contains(buf.String(), "wrote the draft oci://reg.example/acme/pay:draft-3; nothing is published") {
		t.Fatal(err, buf.String())
	}
	buf.Reset()
	pv := block.Preview{ID: "p1", Environment: "preview-p1", Steps: []block.PublishStep{{Status: block.StepDrafted, Kind: block.KindService, Name: "pay", Ref: "oci://reg.example/acme/pay:draft-3"}}}
	if err := printPreview(cmd, viper.New(), "text", pv, pendingKept{}); err != nil ||
		!strings.Contains(buf.String(), "drafted only: the environment preview-p1 does not exist yet and no address answers; it starts once a person publishes these drafts") || strings.Contains(buf.String(), "until") || strings.Contains(buf.String(), "read it with") {
		t.Fatal(err, buf.String())
	}
	buf.Reset()
	pv.Steps[0].Status, pv.Steps[0].Ref, pv.Expires = block.StepPublished, "oci://reg.example/acme/pay:1.0.0-preview.p1", "2026-12-21T14:00:00Z"
	if err := printPreview(cmd, viper.New(), "text", pv, pendingKept{}); err != nil || !strings.Contains(buf.String(), "environment preview-p1 until 2026-12-21T14:00:00Z") {
		t.Fatal(err, buf.String())
	}
}

// TestBlockPrintsEditImpact: an edit of a published service prints who it
// affects, or why that is unknown and the command that answers it (unified
// audit V21).
func TestBlockPrintsEditImpact(t *testing.T) {
	known := &pactomcp.EditImpact{Classification: "BREAKING", OldVersion: "1.0.0", NewVersion: "2.0.0", Affected: 2, Completeness: "complete",
		Gate: "blocked", GateReason: "consumers break", Limitations: []string{"one source unread"}}
	for name, tc := range map[string]struct {
		rev  pactomcp.RevisionEdit
		want string
	}{
		"known":   {pactomcp.RevisionEdit{Impact: known}, "impact: BREAKING 1.0.0 -> 2.0.0: 2 consumers affected (complete answer); gate blocked: consumers break\n  limitation one source unread\n"},
		"unknown": {pactomcp.RevisionEdit{ImpactUnknown: "no fleet"}, "impact unknown: no fleet\n"},
		"unknown with next": {pactomcp.RevisionEdit{ImpactUnknown: "no fleet", ImpactNext: &pactomcp.ImpactNext{CLI: "pacto block list"}},
			"impact unknown: no fleet\n  run: pacto block list\n"},
		"none": {pactomcp.RevisionEdit{}, ""},
	} {
		var buf strings.Builder
		cmd := &cobra.Command{}
		cmd.SetOut(&buf)
		p := block.Plan{Kind: block.KindService, Name: "pay", Detail: tc.rev}
		if err := printBlockPlan(cmd, viper.New(), "text", p, &app.BlockSeen{}, refusal.Next{}, nil); err != nil || !strings.Contains(buf.String(), tc.want) ||
			(tc.want == "" && strings.Contains(buf.String(), "impact")) {
			t.Errorf("%s: %v %q", name, err, buf.String())
		}
	}
}

// TestRegistryFleetUnread: an index that does not read leaves the edit's
// impact unknown (nil), as does any change that is no published service's.
func TestRegistryFleetUnread(t *testing.T) {
	svc := &app.Service{BundleStore: &e2eStore{}}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if snap := registryFleet(ctx, svc, block.Change{Kind: block.KindService}, "reg.example/acme"); snap != nil {
		t.Fatalf("a fleet that did not read: %+v", snap)
	}
	if snap := registryFleet(t.Context(), svc, block.Change{Kind: block.KindOffering}, "reg.example/acme"); snap != nil {
		t.Fatalf("an offering: %+v", snap)
	}
}

// TestRefusedPlanPrintsNoHalfHeader (unified audit R12-34): a plan refused
// before it drafted anything prints nothing before its refusal, even when
// the engine had begun its plan (a golden path's create named the service).
func TestRefusedPlanPrintsNoHalfHeader(t *testing.T) {
	var buf strings.Builder
	cmd := &cobra.Command{}
	cmd.SetOut(&buf)
	refused := refusal.New(refusal.ParameterRequired, "variables.team", "team is required")
	seen := &app.BlockSeen{DeclarePlan: &app.DeclarePlan{Service: "pay", Version: "0.1.0"}}
	if err := printBlockPlan(cmd, viper.New(), "text", block.Plan{Kind: block.KindGoldenPath}, seen, refusal.Next{}, refused); err != refused || buf.Len() != 0 {
		t.Fatalf("%v %q", err, buf.String())
	}
	// held for a person, the plan still prints what it holds, never the
	// engine's half header (plan: oci://: ..., state: , intent: )
	if err := printBlockPlan(cmd, viper.New(), "text", block.Plan{Kind: block.KindGoldenPath, NeedsPerson: []refusal.Code{refusal.BlockSignatureUnverified}}, seen, refusal.Next{}, refused); err != refused ||
		strings.Contains(buf.String(), "plan: oci://") || strings.Contains(buf.String(), "state: ,") {
		t.Fatalf("%v %q", err, buf.String())
	}
}
