package ci

import (
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/impact"
)

// TestCommentGoldenPromotions: every rung in ladder order with its gates,
// production last with its readiness against the minimum.
func TestCommentGoldenPromotions(t *testing.T) {
	body := checkGolden(t, "promotions")
	rules := " · ? approvals · ? change window"
	if !strings.Contains(body, "### What merging triggers\n\n`dev` ✓ impact gate"+rules+" → `staging` ✓ impact gate"+rules+
		" → `production` ⏸ **needs approval** ✓ impact gate · ✓ readiness `86 ≥ 70`"+rules+"\n") ||
		!strings.Contains(body, "production-needs%20approval-"+colourApproval) {
		t.Fatalf("promotions:\n%s", body)
	}
}

// TestUnreadLadderIsUnknown: an unread ladder says why, in grey, and no
// rung reads ✓.
func TestUnreadLadderIsUnknown(t *testing.T) {
	body := checkGolden(t, "promotions-unknown")
	_, after, _ := strings.Cut(body, "### What merging triggers")
	line, _, _ := strings.Cut(strings.TrimLeft(after, "\n"), "\n")
	if !strings.HasPrefix(line, "? Pacto could not read the installation ladder: ") || strings.Contains(line, "✓") ||
		!strings.Contains(body, "production-unknown-"+colourGrey) {
		t.Fatalf("unknown ladder:\n%s", body)
	}
}

// TestNeedsApprovalVerdict: a production gate the plan cannot judge waits
// for a person, a failed one blocks and blocked outranks it; a plan that
// promotes nowhere into production, or changes nothing, has no badge.
func TestNeedsApprovalVerdict(t *testing.T) {
	yes, no := true, false
	prod := func(met ...*bool) Promotion {
		pr := Promotion{Environment: "production", Production: true}
		for _, m := range met {
			pr.Gates = append(pr.Gates, Gate{Name: GateReadiness, Met: m})
		}
		return pr
	}
	row := func(prs ...Promotion) Row { return Row{Changed: "yes", Promotions: prs} }
	for _, c := range []struct {
		rows          []Row
		value, colour string
	}{
		{[]Row{row(prod(&yes, nil))}, "needs approval", colourApproval},
		{[]Row{row(prod(&yes, &no, nil))}, "blocked", colourRed},
		{[]Row{row(prod(nil)), row(prod(&no))}, "blocked", colourRed},
		{[]Row{row(prod(&no)), row(prod(nil))}, "blocked", colourRed},
		{[]Row{row(prod(&yes))}, "gates pass", colourGreen},
		{[]Row{row(Promotion{Environment: "dev", Gates: []Gate{{Name: GateImpact}}})}, "", ""},
		{[]Row{{Changed: "no"}}, "", ""},
	} {
		if v, col := productionBadge(&Plan{}, c.rows); v != c.value || col != c.colour {
			t.Errorf("%+v: %q %q", c.rows, v, col)
		}
	}
	line := promotionsLine(&Plan{}, row(Promotion{Environment: "staging", Gates: []Gate{{Name: GateImpact, Met: &no}}}, prod(nil),
		Promotion{Environment: "x", Gates: []Gate{{Name: "custom`"}}}))
	if line != "`staging` ✕ impact gate → `production` ⏸ **needs approval** ? readiness → `x` ? `` custom` ``" {
		t.Fatalf("line %q", line)
	}
	if promotionsLine(&Plan{PromotionsUnknown: "x"}, Row{Changed: "no"}) != "" {
		t.Fatal("unchanged row")
	}
}

// TestCommentGoldenBehind: a normal comment plus exactly one behind line.
func TestCommentGoldenBehind(t *testing.T) {
	body := checkGolden(t, "behind")
	safe := checkGolden(t, "safe")
	line := "ⓘ Behind its golden path `ghcr.io/acme/golden-paths/go-http-postgres` 1.2.0 → 1.3.0 · " +
		"`pacto block plan golden-path/payments --start upgrade-origin:ghcr.io/acme/golden-paths/go-http-postgres:1.3.0 --dir services/payments` · " +
		"[Plan the upgrade](https://pacto.acme.io/#/offerings?tab=golden-paths)"
	before, rest, _ := strings.Cut(body, "\n<details>\n<summary><b>Fix it with an agent</b>")
	_, after, _ := strings.Cut(rest, "</details>\n")
	if strings.Count(body, "Behind its golden path") != 1 || strings.Replace(before+after, "\n"+line+"\n", "", 1) != safe ||
		!strings.Contains(rest, "Plan the upgrade to 1.3.0 of ghcr.io/acme/golden-paths/go-http-postgres with pacto_block_plan") {
		t.Fatalf("behind:\n%s", body)
	}
}

// TestBehindLine: the link only for an http URL, versions and command as
// the row says.
func TestBehindLine(t *testing.T) {
	quiet := &Plan{Rows: []Row{{Service: "s", Changed: "no", Impact: Impact{Gate: "clear"}, Behind: &Behind{GoldenPath: "p", Version: "1", Newest: "2", Upgrade: "c"}}}}
	if body := RenderComment(quiet, CommentOptions{Mode: CommentAuto}).Body; !strings.Contains(body, "ⓘ Behind its golden path `p` 1 → 2 · `c`\n") {
		t.Fatalf("an unchanged service behind its path is not quiet:\n%s", body)
	}
	b := Behind{GoldenPath: "p", Version: "1.0.0", Newest: "2.0.0", Upgrade: "pacto block plan"}
	if got := behindLine(CommentOptions{DashboardURL: "javascript:alert(1)"}, b); got != "ⓘ Behind its golden path `p` 1.0.0 → 2.0.0 · `pacto block plan`" {
		t.Fatalf("%q", got)
	}
}

// TestCommentGoldenGoldenPath: the golden path shape carries every heading
// of the preview.
func TestCommentGoldenGoldenPath(t *testing.T) {
	body := checkGolden(t, "golden-path")
	for _, h := range []string{"## ⚠ Golden path `go-http-postgres` 1.2.0 → 1.3.0 · 15 services created from it", "### Services created from this path",
		"### What the upgrade would do for them", "### Template variables", "### Template file safety",
		"<summary><b>Files a new service gets</b> · 5 files</summary>", "<summary><b>Plan the upgrade for one service</b></summary>",
		"pacto block plan golden-path/invoices --upgrade-origin --dir <checkout of invoices>", "variables-1%20breaking-" + colourRed, "upgrade-11%20clean%20%C2%B7%204%20conflicts-" + colourAmber,
		"template%20files-1%20sensitive-" + colourApproval} {
		if !strings.Contains(body, h) {
			t.Errorf("missing %q", h)
		}
	}
	if t.Failed() {
		t.Log(body)
	}
}

// TestGoldenPathEdges: nothing sampled, no variable change, no sensitive
// file, no dashboard, a revision with more services than names and more
// paths than one.
func TestGoldenPathEdges(t *testing.T) {
	p := &Plan{GoldenPaths: []GoldenPathChange{
		{Name: "a", To: "2.0.0", Usage: []Usage{{Revision: "1.0.0", Services: 5, Names: []string{"s1", "s2", "s3", "s4"}}}, OfferingsRemoved: []string{"queue"},
			Sampled: 2, Total: 5, Files: []UpgradeFile{{Path: "f", Clean: 2}}},
		{Name: "b", To: "1.1.0", Variables: &Changes{Unknown: []Change{{Path: "v", Type: "changed"}}}, NewServiceFiles: []FileNote{{Path: "x"}}},
		{Name: "c", To: "1.1.0", Variables: &Changes{Compatible: []Change{{Path: "v", Type: "widened"}}}},
		{Name: "d", To: "1.1.0", Variables: &Changes{}, Sampled: 3, Conflicted: 3},
	}}
	body := RenderComment(p, CommentOptions{Mode: CommentAlways}).Body
	for _, want := range []string{"## ⚠ Golden path `a` new → 2.0.0 · 5 services created from it", "5 · `s1`, `s2`, `s3` and 2 more", ", removes `queue`.",
		"over 2 of 5 services.", "upgrade-2%20clean%20%C2%B7%200%20conflicts-" + colourGreen, "- ✓ No sensitive template file changes.",
		"variables-1%20unknown-", "variables-1%20compatible-", "variables-unchanged-", "upgrade-no%20service%20behind-", "golden-path/<service> --upgrade-origin",
		"\n## ⚠ Golden path `b`", "  B[\"3 services · conflict\"]:::warn"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q in:\n%s", want, body)
		}
	}
	if strings.Contains(body, "Agent prompt") || strings.Contains(body, "Open the golden paths") || strings.Count(body, CommentMarker) != 1 {
		t.Errorf("dashboard parts without a dashboard or two markers:\n%s", body)
	}
}

// TestGoldenPathUncheckedIsUnknown: usage and an upgrade the plan could
// not read are unknown, never zero or clean; a path no service is behind
// says so.
func TestGoldenPathUncheckedIsUnknown(t *testing.T) {
	p := &Plan{GoldenPaths: []GoldenPathChange{{Name: "go-http", From: "1.0.0", To: "1.1.0", Unchecked: []string{UncheckedUsage, UncheckedUpgrade}}}}
	body := RenderComment(p, commentOpts).Body
	for _, want := range []string{"services created from it unknown", "upgrade-unknown-" + colourGrey} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(body, "0 services") || strings.Contains(body, "merge cleanly") {
		t.Errorf("unknown read as clean:\n%s", body)
	}
	p.GoldenPaths[0].Unchecked = nil
	if body := RenderComment(p, commentOpts).Body; !strings.Contains(body, "upgrade-no%20service%20behind-"+colourGrey) {
		t.Errorf("none behind:\n%s", body)
	}
}

// TestGoldenPathAndServiceInOneChange (coherence C6, Action x golden path
// comments): a pull request that revises a golden path and breaks a
// service keeps both in its one comment: the golden path's sections, then
// the verdict and section of the service it breaks, never the golden path
// alone. The golden path's own row is its section, not a second one.
func TestGoldenPathAndServiceInOneChange(t *testing.T) {
	p := &Plan{GoldenPaths: []GoldenPathChange{{Name: "go-http", From: "1.0.0", To: "1.1.0", Unchecked: []string{UncheckedUsage, UncheckedUpgrade}}},
		Rows: []Row{
			{Service: "go-http", Changed: "yes", Baseline: "1.0.0", Next: "1.1.0", Impact: Impact{Gate: impact.GateClear}},
			{Service: "checkout", Changed: "yes", Baseline: "1.0.0", Next: "2.0.0", ConsumersTotal: 1, Impact: Impact{Gate: impact.GateBlocked},
				Consumers: []Consumer{{Service: "web", Verdict: "breaks"}}},
		}}
	body := RenderComment(p, CommentOptions{Mode: CommentAuto, DashboardURL: "https://pacto.example"}).Body
	for _, want := range []string{"## ⚠ Golden path `go-http` 1.0.0 → 1.1.0", "## ✕ Breaks", "### `checkout` 1.0.0 → 2.0.0", "[Open the golden paths]", "[Open in the dashboard]"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q in:\n%s", want, body)
		}
	}
	if strings.Count(body, CommentMarker) != 1 || strings.Contains(body, "### `go-http`") {
		t.Errorf("two markers or the golden path as a service row:\n%s", body)
	}
}
