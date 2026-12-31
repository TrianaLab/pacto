package facts_test

import (
	"net/url"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/facts"
)

// TestStepFacts: a step's checks, their results and its tone project the one
// step evaluation (Live.Steps): only the gates on the way in count, a failing
// gate tones the step warn before a wait, a wait before an unknown or a gate
// not run yet, and a ladder step lists each gate once by name, the
// platform's first, with verify and soak apart.
func TestStepFacts(t *testing.T) {
	in, _, _ := everyKeyFleet(t)
	steps := map[string][]facts.Step{
		"a": {{Service: "a", Environment: "prod", Gates: []facts.StepGate{{Type: "check", Result: "pass", Platform: true, In: true}, {Type: "person", Result: "waiting", Platform: true, In: true},
			{Type: "readiness", Result: "unknown", In: true}, {Type: "verify", Result: "pass", After: true}}}},
		"b": {{Service: "b", Environment: "prod", Gates: []facts.StepGate{{Type: "vuln", Result: "fail", In: true}, {Type: "person", Result: "waiting", In: true}}}},
		"c": {{Service: "c", Environment: "prod", Gates: []facts.StepGate{{Type: "check", Result: "pass", In: true}, {Type: "impact", Result: "accepted", In: true}}}},
	}
	in.Live.Steps = func(svc string) ([]facts.Step, error) { return steps[svc], nil }
	in.Live.Ladders = func() ([]facts.Ladder, error) {
		return []facts.Ladder{{Name: "main", Steps: []facts.LadderStep{{From: "staging", To: "prod", Gates: []facts.LadderGate{{Type: "budget", Platform: false}, {Type: "waves", Platform: true},
			{Type: "person", Platform: true}, {Type: "readiness", Threshold: &facts.GateThreshold{MinScore: new(70)}}, {Type: "verify"}, {Type: "soak", Platform: true}}}}}}, nil
	}
	get := func(k, obj string) facts.Fact {
		t.Helper()
		f, err := facts.Compute(in, k, facts.Scope{Object: obj})
		if err != nil {
			t.Fatalf("%s %s: %v", k, obj, err)
		}
		return f
	}
	if f := get("step.checks", "a/prod"); f.Total != 3 {
		t.Errorf("step.checks counts the gates on the way in only: %v", f.Rows)
	}
	if p, v := get("step.checksPlatform", "a/prod").Total, get("step.checksServices", "a/prod").Total; p != 2 || v != 1 {
		t.Errorf("platform %d, services %d", p, v)
	}
	for svc, want := range map[string]string{"a": "wait", "b": "warn", "c": "ok"} {
		if f := get("step.tone", svc+"/prod"); len(f.Rows) != 1 || f.Rows[0] != want {
			t.Errorf("%s: tone %v, want %s", svc, f.Rows, want)
		}
	}
	if f := get("step.tone", "a/dev"); !f.Known || f.Total != 0 {
		t.Errorf("no step into the environment is no tone: %+v", f)
	}
	if got := ladderCheckGroups(t, get("ladder.checks", "main/staging>prod").Rows); !slices.Equal(got, []string{"waves/platform", "person/platform", "readiness/services"}) {
		t.Errorf("ladder.checks = %v: each gate once by name (waves stands for the rollout), the platform's first", got)
	}
	if p, v, a := get("ladder.checksPlatform", "main/staging>prod").Total, get("ladder.checksServices", "main/staging>prod").Total, get("ladder.checksAfter", "main/staging>prod").Total; p != 2 || v != 1 || a != 2 {
		t.Errorf("ladder platform %d services %d after %d", p, v, a)
	}
	// with no reader every step figure is unknown, never 0
	if f, _ := facts.Compute(facts.Input{Q: in.Q}, "step.checks", facts.Scope{Object: "a/prod"}); f.Known {
		t.Errorf("an unread step is unknown: %+v", f)
	}
}

// ladderCheckGroups is each ladder.checks row as type/group, holding each
// gate's threshold served as its fields (RC10), never left in the rule's words.
func ladderCheckGroups(t *testing.T, rows []string) []string {
	t.Helper()
	var got []string
	for _, r := range rows {
		v, _ := url.ParseQuery(r)
		got = append(got, v.Get("type")+"/"+v.Get("group"))
		if want := map[string]string{"readiness": `{"minScore":70}`}[v.Get("type")]; v.Get("threshold") != want {
			t.Errorf("%s threshold = %q, want %q", v.Get("type"), v.Get("threshold"), want)
		}
	}
	return got
}

// TestGateGroups: each gate of a step is drawn in one list, each gate name once, the platform's first; waves and an error
// budget are one progressive rollout; the contract check, soak and verify judge a release after it lands.
func TestGateGroups(t *testing.T) {
	g := func(typ string, platform bool) facts.LadderGate {
		return facts.LadderGate{Type: typ, Platform: platform}
	}
	got := facts.GateGroups([]facts.LadderGate{g("check", false), g("impact", false), g("readiness", true), g("vuln", false), g("person", true), g("waves", false), g("budget", false), g("soak", false), g("verify", true)})
	want := []string{"after", "services", "platform", "services", "platform", "services", "", "after", "after"}
	if !slices.Equal(got, want) {
		t.Fatalf("GateGroups = %q, want %q", got, want)
	}
	// a name both carry is the platform's
	if got := facts.GateGroups([]facts.LadderGate{g("budget", false), g("waves", true)}); !slices.Equal(got, []string{"", "platform"}) {
		t.Fatalf("platform first: %q", got)
	}
}
