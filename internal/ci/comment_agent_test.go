package ci

import (
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/impact"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestFixPromptOnlyWhenActionNeeded: a green row carries no prompt; each
// thing an author must act on gives the row exactly one, naming it.
func TestFixPromptOnlyWhenActionNeeded(t *testing.T) {
	green := Row{Service: "s", Dir: "s", Changed: "yes", Next: "2.0.0", Impact: Impact{Gate: impact.GateClear}, Compliance: ComplianceCompliant,
		Readiness: &ReadinessDelta{After: new(80), Min: new(70)}}
	if n := len(fixItems(&Plan{}, green)); n != 0 {
		t.Fatalf("green row: %d items", n)
	}
	cases := map[string]struct {
		p    *Plan
		edit func(*Row)
		want string
	}{
		"refusal": {&Plan{}, func(r *Row) {
			r.Refusals = []refusal.Refusal{{Code: refusal.GuaranteeUnmet, Message: "m.", CLI: "pacto impact"}}
		}, "Fix GuaranteeUnmet: m. Next: pacto impact"},
		"vulnerabilityGate": {&Plan{}, func(r *Row) {
			r.Refusals = []refusal.Refusal{*refusal.New(refusal.VulnerabilityBlocksPromotion, "images", "CVE-2026-1 critical in openssl 3.0.1.").WithSubject("payments")}
		}, "Fix VulnerabilityBlocksPromotion at payments: CVE-2026-1 critical in openssl 3.0.1. Next: publish a version with the fixed package or attach a VEX statement that covers it. Over MCP: pacto_fleet_affected"},
		"vulnerabilityUnknown": {&Plan{}, func(r *Row) {
			r.Refusals = []refusal.Refusal{*refusal.New(refusal.VulnerabilityUnknown, "images", "no SBOM")}
		}, "Fix VulnerabilityUnknown: no SBOM. Next: pacto ci scan <bundle-ref>, or " + refusal.StageApprover + " accepts the unknown. Over MCP: pacto_delivery_explain. Only " + refusal.StageApprover + " clears it"},
		"readiness":       {&Plan{}, func(r *Row) { r.Readiness = &ReadinessDelta{After: new(60), Min: new(70)} }, "Raise readiness from 60 to the minimum 70."},
		"readinessUnread": {&Plan{}, func(r *Row) { r.Readiness = &ReadinessDelta{Min: new(70)} }, "Readiness is unknown against the minimum 70."},
		"compliance":      {&Plan{}, func(r *Row) { r.Compliance = ComplianceUnknown }, "Compliance reads unknown"},
		"behind":          {&Plan{}, func(r *Row) { r.Behind = &Behind{GoldenPath: "g", Version: "1.0.0", Newest: "1.1.0", Upgrade: "u"} }, "Plan the upgrade to 1.1.0 of g with pacto_block_plan (or run u)"},
		"ladder":          {&Plan{PromotionsUnknown: "why"}, func(*Row) {}, "could not read the installation ladder (why)"},
		"failed":          {&Plan{}, func(r *Row) { r.State = StateFailed }, "The run reads failed for this service: no reason given."},
	}
	for name, c := range cases {
		r := green
		c.edit(&r)
		c.p.Rows = []Row{r}
		o := commentOpts
		o.Mode = CommentAlways // an unread ladder alone keeps the one line in auto
		body := RenderComment(c.p, o).Body
		if strings.Count(body, "Fix it with an agent") != 1 || !strings.Contains(body, c.want) {
			t.Errorf("%s:\n%s", name, body)
		}
	}
}

// TestFixPromptNamesEachPersonCodesOwner (product review #706, C6): for
// every code only a person clears, the comment's fix prompt names the
// person the catalog names (refusal.Owner) and never "the owner".
func TestFixPromptNamesEachPersonCodesOwner(t *testing.T) {
	for _, e := range refusal.Catalog() {
		if !e.Person {
			continue
		}
		r := Row{Service: "s", Dir: "s", Changed: "yes", Impact: Impact{Gate: impact.GateClear}, Refusals: []refusal.Refusal{{Code: e.Code, Subject: "payments", Message: "m", CLI: e.Next, MCP: e.MCP}}}
		body := RenderComment(&Plan{Rows: []Row{r}}, commentOpts).Body
		if e.Owner == "" || !strings.Contains(body, "Only "+e.Owner+" clears it") || strings.Contains(body, "the owner of") {
			t.Errorf("%s (owner %q):\n%s", e.Code, e.Owner, body)
		}
	}
}

// TestFixPromptCLIWithoutDashboard: with no dashboard URL each item comes
// with the command that fixes it, and a step with no command gets none.
func TestFixPromptCLIWithoutDashboard(t *testing.T) {
	r := Row{Service: "s", Dir: "svc", Changed: "yes", Impact: Impact{Gate: impact.GateClear},
		Refusals: []refusal.Refusal{{Code: refusal.GuaranteeUnmet, Subject: "c", Message: "m\nn", CLI: "pacto impact a b"}},
		Behind:   &Behind{GoldenPath: "g", Version: "1.0.0", Newest: "1.1.0", Upgrade: "pacto block plan golden-path/s --upgrade-origin"}}
	body := RenderComment(&Plan{PromotionsUnknown: "why", Rows: []Row{r}}, CommentOptions{}).Body
	want := "For service s in svc:\n# Fix GuaranteeUnmet at c: m n. Next: pacto impact a b\npacto impact a b\n" +
		"# Plan the upgrade to 1.1.0 of g with pacto_block_plan (or run pacto block plan golden-path/s --upgrade-origin), apply the clean files and show me the conflicts side by side.\npacto block plan golden-path/s --upgrade-origin\n" +
		"# Pacto could not read the installation ladder (why): confirm with the platform team which environments merging promotes into.\npacto check svc\n"
	if !strings.Contains(body, want) || strings.Contains(body, "/mcp") {
		t.Fatalf("cli prompt:\n%s", body)
	}
}
