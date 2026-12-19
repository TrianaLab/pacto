package ci

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

func TestPlanSettleUnreadableFolder(t *testing.T) {
	p := &Plan{Rows: []Row{{Impact: Impact{Gate: "clear"}}}, Unreadable: 2}
	p.Settle("repo")
	if p.Gate != "unverified" || p.Exit != 2 || p.Reason != "unverified: 2 folders could not be read" {
		t.Fatalf("got %s %d %q", p.Gate, p.Exit, p.Reason)
	}
	// A blocked row still decides.
	p = &Plan{Rows: []Row{{Impact: Impact{Gate: "blocked"}}}, Unreadable: 1}
	if p.Settle("repo"); p.Exit != 1 {
		t.Fatalf("exit %d", p.Exit)
	}
}

func TestPlanSettleRedacts(t *testing.T) {
	const secret = "https://u:tok@h.example/x?token=s"
	p := &Plan{Notes: []string{secret}, Rows: []Row{{
		Impact: Impact{Gate: "unverified", Text: "unverified (baseline unreadable: GET " + secret + ")"},
		Reason: secret, Notes: []string{secret}, Errors: []string{secret},
	}}}
	p.Settle("repo")
	r := p.Rows[0]
	for _, s := range []string{p.Notes[0], r.Impact.Text, r.Reason, r.Notes[0], r.Errors[0]} {
		if strings.Contains(s, "tok") || !strings.Contains(s, "https://h.example/x (redacted)") {
			t.Errorf("not redacted: %q", s)
		}
	}
}

func TestPlanSettle(t *testing.T) {
	row := func(gate string) Row { return Row{Impact: Impact{Gate: gate}} }
	for _, tc := range []struct {
		name   string
		rows   []Row
		gate   string
		exit   int
		reason string
	}{
		{"no rows", nil, "unverified", 2, "unverified: no pacto.yaml under repo"},
		{"clear", []Row{row("clear")}, "clear", 0, ""},
		{"unverified beats clear", []Row{row("clear"), row("unverified")}, "unverified", 2, "unverified: 1 of 2 services"},
		{"blocked beats unverified", []Row{row("unverified"), row("blocked"), row("unverified")}, "blocked", 1, "blocked: 1 of 3 services"},
	} {
		p := &Plan{Rows: tc.rows}
		p.Settle("repo")
		if p.Gate != tc.gate || p.Exit != tc.exit || p.Reason != tc.reason {
			t.Errorf("%s: got %s %d %q", tc.name, p.Gate, p.Exit, p.Reason)
		}
		for _, r := range p.Rows {
			if r.Impact.Sources == nil {
				t.Errorf("%s: a row's sources are null, want []", tc.name)
			}
		}
	}
}

func TestPlanRedactsNewFields(t *testing.T) {
	const secret = "https://u:tok@h.example/x?token=s"
	p := &Plan{Rows: []Row{{
		Impact:      Impact{Gate: "clear"},
		Consumers:   []Consumer{{Service: secret, Owner: secret, OwnerKey: secret, Environments: []string{secret}}},
		Changes:     &Changes{Breaking: []Change{{Path: secret, Reason: secret}}, Compatible: []Change{{Reason: secret}}, Unknown: []Change{{Reason: secret}}},
		Readiness:   &ReadinessDelta{Checks: []ReadinessCheck{{Name: secret}}},
		Refusals:    []refusal.Refusal{{Subject: secret, Path: secret, Message: secret, Closest: secret, CLI: secret, MCP: secret}},
		Suggestions: []Suggestion{{File: secret, Message: secret, Replace: secret}},
	}}}
	p.Settle("repo")
	out, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "tok") {
		t.Fatalf("not redacted: %s", out)
	}
	if n := strings.Count(string(out), "https://h.example/x (redacted)"); n != 18 {
		t.Fatalf("redacted %d strings, want 18: %s", n, out)
	}
}

// TestPlanRedactsSourceShapedFields: the index line, the refusal, the
// consumer and snapshot source names and the impact sources are source or
// error text, so the choke point redacts them too, whatever redacted them
// upstream (sec-c SEC-C-065). The environment a workflow passes (which can
// carry a branch name) and why a run was held are redacted too (P11b).
func TestPlanRedactsSourceShapedFields(t *testing.T) {
	const secret = "https://u:tok@h.example/x?token=s"
	p := &Plan{Index: secret, Refused: secret, ConsumerSources: []string{secret}, Environment: secret, Held: secret,
		Snapshot: SnapshotInfo{Sources: []SourceLine{{Name: secret, Status: "available"}}},
		Rows:     []Row{{Impact: Impact{Gate: "clear", Sources: []string{secret}, Blocking: []string{secret}}}}}
	p.SettlePublish("repo")
	out, _ := json.Marshal(p)
	body := RenderComment(p, CommentOptions{}).Body
	if strings.Contains(string(out)+body, "tok") {
		t.Fatalf("not redacted:\n%s\n%s", out, body)
	}
	if n := strings.Count(string(out), "https://h.example/x (redacted)"); n < 9 {
		t.Fatalf("redacted %d strings, want 9: %s", n, out)
	}
}

// TestRefusedRunWithNoRowRenders: a pull request pipeline refused before
// any row (no pacto.yaml under the root) still renders its comment, naming
// the refusal (sec-c SEC-C-066).
func TestRefusedRunWithNoRowRenders(t *testing.T) {
	p := &Plan{Refused: "a pull request pipeline never publishes"}
	p.SettlePublish("repo")
	if c := RenderComment(p, CommentOptions{}); !strings.Contains(c.Body, "Refused: `a pull request pipeline never publishes`") {
		t.Fatalf("comment = %s", c.Body)
	}
}

func TestPlanDetailOmittedWhenEmpty(t *testing.T) {
	out, err := json.Marshal(Row{})
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"consumers", "changes", "readiness", "compliance", "refusals", "suggestions"} {
		if strings.Contains(string(out), `"`+k) {
			t.Errorf("empty row carries %s: %s", k, out)
		}
	}
}

// TestPlanRedactsP6Fields: promotions, the behind line, the unread ladder
// reason and every text of a golden path change are redacted.
func TestPlanRedactsP6Fields(t *testing.T) {
	const secret = "https://u:tok@h.example/x?token=s"
	p := &Plan{PromotionsUnknown: secret,
		Rows: []Row{{
			Impact:     Impact{Gate: "clear"},
			Promotions: []Promotion{{Environment: secret, Gates: []Gate{{Name: GateReadiness, Detail: secret}}}},
			Behind:     &Behind{GoldenPath: secret, Upgrade: secret},
		}},
		GoldenPaths: []GoldenPathChange{{Name: secret, Usage: []Usage{{Names: []string{secret}}}, Files: []UpgradeFile{{Path: secret, ConflictNames: []string{secret}}},
			Variables: &Changes{Breaking: []Change{{Path: secret}}}, Sensitive: []refusal.Refusal{{Message: secret}},
			OfferingsAdded: []string{secret}, OfferingsRemoved: []string{secret}, NewServiceFiles: []FileNote{{Path: secret, Note: secret}}}},
	}
	p.Settle("repo")
	out, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "tok") {
		t.Fatalf("not redacted: %s", out)
	}
	if n := strings.Count(string(out), "https://h.example/x (redacted)"); n != 15 {
		t.Fatalf("redacted %d strings, want 15: %s", n, out)
	}
}

// A blocked row in a test folder names the .pactoignore line that leaves the
// folder out; any other blocked row does not.
func TestSettleNamesIgnoreLineForTestFolders(t *testing.T) {
	p := &Plan{Rows: []Row{
		{Service: "a", Dir: "pkg/x/testdata/svc", Impact: Impact{Gate: "blocked"}},
		{Service: "b", Dir: "e2e/scenarios/one", Impact: Impact{Gate: "blocked"}},
		{Service: "c", Dir: "tests", Impact: Impact{Gate: "blocked"}},
		{Service: "d", Dir: "svc", Impact: Impact{Gate: "blocked"}},
		{Service: "e", Dir: "tests/ok", Impact: Impact{Gate: "clear"}},
	}}
	p.Settle(".")
	for i, want := range []string{"pkg/x/testdata/", "e2e/scenarios/", "tests/", "", ""} {
		got := strings.Join(p.Rows[i].Notes, "\n")
		if want == "" && strings.Contains(got, ".pactoignore") || want != "" && !strings.Contains(got, "add "+want+" to .pactoignore") {
			t.Errorf("row %s notes %q, want %q", p.Rows[i].Service, got, want)
		}
	}
}
