package facts_test

import (
	"context"
	"net/url"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/internal/fleetgen"
	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestStageEvaluation: the one record of a service in an environment is the
// server's: a frozen target sets its tone and names itself, the versions it
// runs and the decisions waiting are taken over every Stage there, and an
// environment no Stage delivers is found=false and unknown (never ok).
func TestStageEvaluation(t *testing.T) {
	now := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return now }},
		fleet.NewMemorySource("g", fleet.SourceKindKubernetes, fleetgen.Collection(4, 1, now)))
	if err != nil {
		t.Fatal(err)
	}
	live := &facts.Live{Offers: func(string) ([]facts.Stage, error) {
		return []facts.Stage{
			{Service: "pay", Environment: "prod", Namespace: "a", Name: "pay-prod", State: "verified", Version: "1.2.0", Verified: true, Held: 1},
			{Service: "pay", Environment: "prod", Namespace: "b", Name: "pay-prod", State: "frozen", FrozenReason: "incident 42", Version: "1.1.0", Held: 2},
			{Service: "pay", Environment: "dev", Namespace: "a", Name: "pay-dev", State: "verified", Version: "1.3.0", Verified: true},
		}, nil
	}}
	in := facts.Input{Q: fleet.NewQuery(snap), Live: live}
	f, err := facts.Compute(in, "stage.evaluation", facts.Scope{Object: "pay/prod"})
	if err != nil || !f.Known || f.Total != 1 {
		t.Fatalf("stage.evaluation = %+v, %v", f, err)
	}
	v, _ := url.ParseQuery(f.Rows[0])
	want := map[string]string{"found": "true", "tone": "warn", "bad": "b/pay-prod", "frozen": "true", "frozenReason": "incident 42", "running": "1.2.0, 1.1.0", "held": "3"}
	for k, w := range want {
		if v.Get(k) != w {
			t.Errorf("%s = %q, want %q", k, v.Get(k), w)
		}
	}
	tg, _ := facts.Compute(in, "stage.targets", facts.Scope{Object: "pay/prod"})
	if tg.Total != 2 {
		t.Errorf("stage.targets = %v", tg.Rows)
	}
	none, _ := facts.Compute(in, "stage.evaluation", facts.Scope{Object: "pay/staging"})
	if v, _ := url.ParseQuery(none.Rows[0]); v.Get("found") != "false" || v.Get("tone") != "unknown" {
		t.Errorf("no Stage = %v", none.Rows)
	}
	if u, _ := facts.Compute(facts.Input{Q: in.Q}, "stage.evaluation", facts.Scope{Object: "pay/prod"}); u.Known {
		t.Error("with no delivery read the evaluation is unknown")
	}
	if _, err := facts.Compute(in, "stage.evaluation", facts.Scope{Object: "pay"}); err == nil {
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
			{Service: "s", Environment: "e", Namespace: "a", Name: "p", State: "paused", PauseMessage: "promoter not seen"},
			{Service: "s", Environment: "e", Namespace: "b", Name: "f", State: "failed"},
			{Service: "s", Environment: "e", Namespace: "c", Name: "u", State: "unknown"},
			{Service: "s", Environment: "e", Namespace: "d", Name: "v", State: "unverified"},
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
	ev, _ := facts.Compute(in, "stage.evaluation", facts.Scope{Object: "s/e"})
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
