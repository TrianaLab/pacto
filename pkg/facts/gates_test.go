package facts_test

import (
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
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
			{Type: "person", Platform: true}, {Type: "readiness"}, {Type: "verify"}, {Type: "soak", Platform: true}}}}}}, nil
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
	if got := get("ladder.checks", "main/staging>prod").Rows; !slices.Equal(got, []string{"rollout", "person", "readiness"}) {
		t.Errorf("ladder.checks = %v: each gate once by name, the platform's first", got)
	}
	if p, v, a := get("ladder.checksPlatform", "main/staging>prod").Total, get("ladder.checksServices", "main/staging>prod").Total, get("ladder.checksAfter", "main/staging>prod").Total; p != 2 || v != 1 || a != 2 {
		t.Errorf("ladder platform %d services %d after %d", p, v, a)
	}
	// with no reader every step figure is unknown, never 0
	if f, _ := facts.Compute(facts.Input{Q: in.Q}, "step.checks", facts.Scope{Object: "a/prod"}); f.Known {
		t.Errorf("an unread step is unknown: %+v", f)
	}
}

// TestDrillTally: one drill's four results partition its service's open
// findings of that dimension, as the fleet's attention list holds them.
func TestDrillTally(t *testing.T) {
	in, _, _ := everyKeyFleet(t)
	items, err := in.Q.AttentionItems(fleet.AttentionFilter{})
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	snap := in.Q.SnapshotForSerialization()
	for _, it := range items[:min(60, len(items))] {
		sv := snap.Services[fleet.ServiceKey(it.Service)]
		if sv == nil {
			continue
		}
		dim := map[string]string{"stale": "evidence", "unknown": "evidence", "non-compliant": "runtime", "invalid": "contract", "out-of-range": "deps", "undeclared": "deps", "unresolved": "deps", "unowned": "owner", "golden-path": "template", "cross-environment": "environments", "vulnerability": "security"}[it.Category]
		if dim == "" {
			dim = it.Category
		}
		obj := "checks:" + sv.Name + ":" + dim
		sum := 0
		for _, k := range []string{"drill.problems", "drill.warnings", "drill.cantTell", "drill.suggestions"} {
			f, err := facts.Compute(in, k, facts.Scope{Object: obj})
			if err != nil {
				t.Fatalf("%s %s: %v", k, obj, err)
			}
			sum += f.Total
		}
		want := 0
		for _, x := range items {
			xd := map[string]string{"stale": "evidence", "unknown": "evidence", "non-compliant": "runtime", "invalid": "contract", "out-of-range": "deps", "undeclared": "deps", "unresolved": "deps", "unowned": "owner", "golden-path": "template", "cross-environment": "environments", "vulnerability": "security"}[x.Category]
			if xd == "" {
				xd = x.Category
			}
			if x.Service == it.Service && xd == dim {
				want++
			}
		}
		if sum != want {
			t.Errorf("%s: the four results hold %d findings, the attention list %d", obj, sum, want)
		}
		checked++
	}
	if checked == 0 {
		t.Fatal("no finding checked")
	}
}
