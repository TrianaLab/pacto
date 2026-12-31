package facts_test

import (
	"context"
	"errors"
	"net/url"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/internal/fleetgen"
	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestStageEvaluation: the one record of a service in an environment is the
// step evaluation's: a frozen step sets its tone and names its Stage, the
// versions it runs are taken over every step there, the decisions waiting are
// the step.held fact's, and an environment no Stage delivers is found=false and
// unknown (never ok). The Stage rows (Live.Offers) only list the targets: a row
// that disagrees with the step changes nothing in the record.
func TestStageEvaluation(t *testing.T) {
	now := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return now }},
		fleet.NewMemorySource("g", fleet.SourceKindKubernetes, fleetgen.Collection(4, 1, now)))
	if err != nil {
		t.Fatal(err)
	}
	live := &facts.Live{Offers: func(string) ([]facts.Stage, error) {
		return []facts.Stage{
			{Service: "pay", Environment: "prod", Namespace: "a", Name: "pay-prod", State: "paused", Version: "9.9.9", Held: 7},
			{Service: "pay", Environment: "prod", Namespace: "b", Name: "pay-prod", State: "verified", Version: "1.1.0", Verified: true},
		}, nil
	}, Steps: func(string) ([]facts.Step, error) {
		return []facts.Step{
			{Service: "pay", Environment: "prod", Namespace: "a", Name: "pay-prod", Condition: "verified", Running: "1.2.0", Verified: true},
			{Service: "pay", Environment: "prod", Namespace: "b", Name: "pay-prod", Condition: "frozen", HoldWhy: "incident 42", Running: "1.1.0", Frozen: true, Held: true},
			{Service: "pay", Environment: "dev", Namespace: "a", Name: "pay-dev", Condition: "verified", Running: "1.3.0", Verified: true},
		}, nil
	}, Decisions: func() ([]facts.Decision, error) {
		return []facts.Decision{{Namespace: "b", Name: "op-1", Service: "pay", Environment: "prod", Version: "1.3.0"},
			{Namespace: "b", Name: "op-2", Service: "pay", Environment: "prod", Version: "1.4.0"}, {Namespace: "a", Name: "op-3", Service: "pay", Environment: "dev"}}, nil
	}}
	in := facts.Input{Q: fleet.NewQuery(snap), Live: live}
	f, err := facts.Compute(in, "step.evaluation", facts.Scope{Object: "pay/prod"})
	if err != nil || !f.Known || f.Total != 1 {
		t.Fatalf("stage.evaluation = %+v, %v", f, err)
	}
	v, _ := url.ParseQuery(f.Rows[0])
	want := map[string]string{"found": "true", "tone": "warn", "bad": "b/pay-prod", "frozen": "true", "frozenReason": "incident 42", "running": "1.2.0, 1.1.0", "held": "2", "paused": ""}
	for k, w := range want {
		if v.Get(k) != w {
			t.Errorf("%s = %q, want %q", k, v.Get(k), w)
		}
	}
	tg, _ := facts.Compute(in, "stage.targets", facts.Scope{Object: "pay/prod"})
	if tg.Total != 2 {
		t.Errorf("stage.targets = %v", tg.Rows)
	}
	noDecisions := *live
	noDecisions.Decisions = nil
	if f, _ := facts.Compute(facts.Input{Q: in.Q, Live: &noDecisions}, "step.evaluation", facts.Scope{Object: "pay/prod"}); !f.Known {
		t.Error("with no decision read the record is still known")
	} else if v, _ := url.ParseQuery(f.Rows[0]); v.Has("held") {
		t.Errorf("held with no decision read = %q, want absent (unknown)", v.Get("held"))
	}
	none, _ := facts.Compute(in, "step.evaluation", facts.Scope{Object: "pay/staging"})
	if v, _ := url.ParseQuery(none.Rows[0]); v.Get("found") != "false" || v.Get("tone") != "unknown" {
		t.Errorf("no Stage = %v", none.Rows)
	}
	if u, _ := facts.Compute(facts.Input{Q: in.Q}, "step.evaluation", facts.Scope{Object: "pay/prod"}); u.Known {
		t.Error("with no delivery read the evaluation is unknown")
	}
	if _, err := facts.Compute(in, "step.evaluation", facts.Scope{Object: "pay"}); err == nil {
		t.Error("an object with no environment is refused")
	}
}

// TestClusterFacts: the Clusters page's heading and parts are one read's rows,
// served by key; with no clusters read they are unknown, never 0.
func TestClusterFacts(t *testing.T) {
	now := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	live := &facts.Live{Clusters: func() ([]facts.Cluster, error) {
		return []facts.Cluster{{Name: "hub", Kind: "hub"}, {Name: "eu", Kind: "member"}, {Name: "us", Kind: "member", Pending: true}, {Name: "lab", Kind: "found"}}, nil
	}}
	for k, want := range map[string]int{"clusters.listed": 4, "clusters.members": 2, "clusters.pending": 1, "clusters.found": 1, "clusters.joined": 2} {
		f, err := facts.Compute(facts.Input{Q: q, Live: live}, k, facts.Scope{})
		if err != nil || !f.Known || f.Total != want {
			t.Errorf("%s = %d (%v, %v), want %d", k, f.Total, f.Known, err, want)
		}
		if u, _ := facts.Compute(facts.Input{Q: q}, k, facts.Scope{}); u.Known {
			t.Errorf("%s with no clusters read is known", k)
		}
	}
}

// TestStageTargetTones: every held state reads warn with its own words, an
// unread one unknown, and a paused Stage names its promoter's message.
func TestStageTargetTones(t *testing.T) {
	now := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	snap, _ := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return now }})
	live := &facts.Live{Offers: func(string) ([]facts.Stage, error) {
		return []facts.Stage{
			{Service: "s", Environment: "e", Namespace: "a", Name: "p", State: "paused"},
			{Service: "s", Environment: "e", Namespace: "b", Name: "f", State: "failed"},
			{Service: "s", Environment: "e", Namespace: "c", Name: "u", State: "unknown"},
			{Service: "s", Environment: "e", Namespace: "d", Name: "v", State: "unverified"},
		}, nil
	}, Steps: func(string) ([]facts.Step, error) {
		return []facts.Step{
			{Service: "s", Environment: "e", Namespace: "a", Name: "p", Condition: "paused", HoldWhy: "promoter not seen", Paused: true, Held: true},
			{Service: "s", Environment: "e", Namespace: "b", Name: "f", Condition: "failed", Held: true},
		}, nil
	}}
	in := facts.Input{Q: fleet.NewQuery(snap), Live: live}
	tg, err := facts.Compute(in, "stage.targets", facts.Scope{Object: "s/e"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"warn paused", "warn its last change failed", "unknown unknown: never counted as current", "unknown "}
	for i, r := range tg.Rows {
		v, _ := url.ParseQuery(r)
		if got := v.Get("tone") + " " + v.Get("why"); got != want[i] {
			t.Errorf("row %d = %q, want %q", i, got, want[i])
		}
	}
	ev, _ := facts.Compute(in, "step.evaluation", facts.Scope{Object: "s/e"})
	if v, _ := url.ParseQuery(ev.Rows[0]); v.Get("paused") != "promoter not seen" || v.Get("bad") != "a/p" {
		t.Errorf("evaluation = %v", ev.Rows)
	}
}

// TestFactReadErrors: a clusters read that fails and a data box named with no
// service are errors, never a count.
func TestFactReadErrors(t *testing.T) {
	snap, _ := fleet.Build(context.Background(), fleet.BuildOptions{})
	q := fleet.NewQuery(snap)
	live := &facts.Live{Clusters: func() ([]facts.Cluster, error) { return nil, context.DeadlineExceeded }}
	if _, err := facts.Compute(facts.Input{Q: q, Live: live}, "clusters.listed", facts.Scope{}); err == nil {
		t.Error("a failed clusters read answers a figure")
	}
	recs := &facts.Records{Now: time.Now()}
	if _, err := facts.Compute(facts.Input{Q: q, Records: recs}, "metric.backups", facts.Scope{Configuration: "db"}); err == nil {
		t.Error("a data box with no service is not refused")
	}
	if f, err := facts.Compute(facts.Input{Q: q, Records: recs}, "metric.backups", facts.Scope{Configuration: "db", Service: "s"}); err != nil || f.Known {
		t.Errorf("records read for no box answer box db: %+v %v", f, err)
	}
}

// TestStagesByCondition: stages.paused, stages.frozen and stages.waiting count
// the Stages in that one condition of the step evaluation: a frozen Stage with
// a change held on it is frozen, never also waiting.
func TestStagesByCondition(t *testing.T) {
	snap, _ := fleet.Build(context.Background(), fleet.BuildOptions{})
	live := &facts.Live{Stages: func() ([]facts.Stage, error) {
		return []facts.Stage{
			{Service: "a", Environment: "prod", Namespace: "n", Name: "a", State: "frozen", Held: 2},
			{Service: "b", Environment: "prod", Namespace: "n", Name: "b", State: "waiting", Held: 1},
			{Service: "c", Environment: "prod", Namespace: "n", Name: "c", State: "paused", Held: 1},
			{Service: "d", Environment: "prod", Namespace: "n", Name: "d", State: "verified"},
		}, nil
	}, Caller: &facts.Caller{Mode: "local"}}
	in := facts.Input{Q: fleet.NewQuery(snap), Live: live}
	for k, want := range map[string]string{"stages.frozen": "a prod (n/a)", "stages.waiting": "b prod (n/b)", "stages.paused": "c prod (n/c)"} {
		f, err := facts.Compute(in, k, facts.Scope{})
		if err != nil || !f.Known || f.Total != 1 || f.Rows[0] != want {
			t.Errorf("%s = %+v, %v; want only %q", k, f.Rows, err, want)
		}
	}
}

// TestStageEvaluationDecisionsUnread: a decision read that fails fails the record, never a record with no held count.
func TestStageEvaluationDecisionsUnread(t *testing.T) {
	boom := errors.New("down")
	live := &facts.Live{Steps: func(string) ([]facts.Step, error) {
		return []facts.Step{{Service: "pay", Environment: "prod", Namespace: "a", Name: "pay-prod", Condition: "verified", Verified: true}}, nil
	}, Decisions: func() ([]facts.Decision, error) { return nil, boom }}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("g", fleet.SourceKindKubernetes, fleetgen.Collection(4, 1, time.Now())))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := facts.Compute(facts.Input{Q: fleet.NewQuery(snap), Live: live}, "step.evaluation", facts.Scope{Object: "pay/prod"}); !errors.Is(err, boom) {
		t.Fatalf("stage.evaluation with decisions unread = %v, want %v", err, boom)
	}
}

// TestStageEvaluationRunning: a step that names no running version serves
// what runs there from the read status.perEnv names (a Stage there applied
// it), newest first, so no page picks between two facts; with nothing read
// it serves no running at all (unknown), never an empty name.
func TestStageEvaluationRunning(t *testing.T) {
	now := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return now }},
		fleet.NewMemorySource("g", fleet.SourceKindKubernetes, fleetgen.Collection(4, 1, now)))
	if err != nil {
		t.Fatal(err)
	}
	var name string
	for _, sv := range snap.Services {
		name = sv.Name
		break
	}
	live := &facts.Live{Offers: func(string) ([]facts.Stage, error) {
		return []facts.Stage{{Service: name, Environment: "lab", Namespace: "a", Name: "p", Version: "1.1.0"},
			{Service: name, Environment: "lab", Namespace: "b", Name: "q", Version: "1.2.0"}}, nil
	}, Steps: func(string) ([]facts.Step, error) {
		return []facts.Step{{Service: name, Environment: "lab", Namespace: "a", Name: "p", Condition: "verified"},
			{Service: name, Environment: "lab-2", Namespace: "a", Name: "r", Condition: "verified"},
			{Service: "ghost", Environment: "lab", Namespace: "a", Name: "g", Condition: "verified"}}, nil
	}}
	in := facts.Input{Q: fleet.NewQuery(snap), Live: live}
	for obj, want := range map[string]string{name + "/lab": "1.2.0, 1.1.0", name + "/lab-2": "", "ghost/lab": ""} {
		f, err := facts.Compute(in, "step.evaluation", facts.Scope{Object: obj})
		if err != nil || !f.Known {
			t.Fatalf("%s = %+v, %v", obj, f, err)
		}
		v, _ := url.ParseQuery(f.Rows[0])
		if v.Get("running") != want || (want == "" && v.Has("running")) {
			t.Errorf("%s running = %q (present %v), want %q", obj, v.Get("running"), v.Has("running"), want)
		}
	}
}
