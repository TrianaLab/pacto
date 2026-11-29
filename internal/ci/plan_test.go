package ci

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/refusal"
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
			Behind:     &Behind{Path: secret, Command: secret, URL: secret},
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
	if n := strings.Count(string(out), "https://h.example/x (redacted)"); n != 16 {
		t.Fatalf("redacted %d strings, want 16: %s", n, out)
	}
}
