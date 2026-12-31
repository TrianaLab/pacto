package facts_test

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v5/internal/fleetgen"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

func genQuery(t *testing.T, n int) *fleet.Query {
	t.Helper()
	now := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return now }},
		fleet.NewMemorySource("g", fleet.SourceKindKubernetes, fleetgen.Collection(n, 1, now)))
	if err != nil {
		t.Fatal(err)
	}
	return fleet.NewQuery(snap)
}

// approvedIn is the approved part of status.perEnv's row for env.
func approvedIn(t *testing.T, in facts.Input, object, env string) string {
	t.Helper()
	f, err := facts.Compute(in, "status.perEnv", facts.Scope{Object: object})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range f.Rows {
		if strings.HasPrefix(r, env+": ") {
			_, rest, _ := strings.Cut(r, " approved=")
			a, _, _ := strings.Cut(rest, " ")
			return a
		}
	}
	t.Fatalf("status.perEnv of %s has no row for %s: %v", object, env, f.Rows)
	return ""
}

// TestApprovedNeedsAnApprovalRecord (R11-04): a version a Stage delivered
// with no approval recorded reads approved Unknown, never OK; a person's
// approval of that version there reads OK, a rejection or a decision that
// waits Problem, and an approval of another version or environment counts
// nothing.
func TestApprovedNeedsAnApprovalRecord(t *testing.T) {
	q := genQuery(t, 6)
	var svc string
	for _, sv := range q.SnapshotForSerialization().Services {
		if !sv.Template && !sv.Inferred() {
			svc = sv.Name
			break
		}
	}
	const ver, env = "9.9.9", "prod-x"
	offers := func(string) ([]facts.Stage, error) {
		return []facts.Stage{{Service: svc, Environment: env, Namespace: "a", Name: svc + "-prod", Version: ver}}, nil
	}
	obj := svc + "@" + ver
	in := func(as []facts.Approval, ds []facts.Decision) facts.Input {
		return facts.Input{Q: q, Live: &facts.Live{Offers: offers,
			Approvals: func() ([]facts.Approval, error) { return as, nil }, Decisions: func() ([]facts.Decision, error) { return ds, nil }}}
	}
	if got := approvedIn(t, in(nil, nil), obj, env); got != "Unknown" {
		t.Errorf("delivered with no approval: approved=%s, want Unknown", got)
	}
	other := []facts.Approval{{Service: svc, Environment: "dev", Version: ver, By: "ana", Decision: "approve"}, {Service: svc, Environment: env, Version: "1.0.0", By: "ana", Decision: "approve"},
		{Service: svc, Environment: env, Digest: "sha256:unknown", By: "ana", Decision: "approve"}} // a digest no revision of ver carries
	if got := approvedIn(t, in(other, nil), obj, env); got != "Unknown" {
		t.Errorf("approvals of another environment or version: approved=%s, want Unknown", got)
	}
	ok := append(slices.Clone(other), facts.Approval{Service: svc, Environment: env, Version: ver, By: "ana", Decision: "approve"})
	if got := approvedIn(t, in(ok, nil), obj, env); got != "OK" {
		t.Errorf("approved by a person: approved=%s, want OK", got)
	}
	if got := approvedIn(t, in([]facts.Approval{{Service: svc, Environment: env, Version: ver, By: "bo", Decision: "reject"}}, nil), obj, env); got != "Problem" {
		t.Errorf("rejected: approved=%s, want Problem", got)
	}
	if got := approvedIn(t, in(nil, []facts.Decision{{Service: svc, Environment: env, Version: ver}}), obj, env); got != "Problem" {
		t.Errorf("a decision waits: approved=%s, want Problem", got)
	}
}

// TestTodoRepositoriesIsTheNoCIList (R11-01): todo.repositories is the
// fleet's adoption gap, the repository list's no-CI filter, over the scope;
// repositories.inScope is every repository the services in scope build from,
// and each team's no-CI repositories are of both.
func TestTodoRepositoriesIsTheNoCIList(t *testing.T) {
	q := genQuery(t, 120)
	list, err := q.Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindRepository}, NoCI: true, Limit: 10000})
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, e := range list.Entities {
		want = append(want, e.Key)
	}
	in := facts.Input{Q: q}
	f, _ := facts.Compute(in, "todo.repositories", facts.Scope{})
	all, _ := facts.Compute(in, "repositories.inScope", facts.Scope{})
	slices.Sort(want)
	got := slices.Sorted(slices.Values(f.Rows))
	if !f.Known || len(want) == 0 || !slices.Equal(got, want) || f.Total != list.Total {
		t.Fatalf("todo.repositories = %d %v, the no-CI list holds %d %v", f.Total, got, list.Total, want)
	}
	if all.Total <= f.Total {
		t.Errorf("every repository in scope %d, no CI %d: the fleet has repositories with CI", all.Total, f.Total)
	}
	owners, _ := q.Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindOwner}, Limit: 5})
	for _, o := range owners.Entities {
		team, _ := facts.Compute(in, "todo.repositories", facts.Scope{Team: o.Key})
		mine, _ := facts.Compute(in, "repositories.inScope", facts.Scope{Team: o.Key})
		for _, r := range team.Rows {
			if !slices.Contains(want, r) || !slices.Contains(mine.Rows, r) {
				t.Errorf("%s: todo.repositories names %s, outside the no-CI list or the team's repositories", o.Key, r)
			}
		}
	}
}

// TestServicesNoRepositoryIsTheLimitation (R11-17): services.noRepository is
// the declared services in scope that no repository row lists, the figure the
// repository answer's limitation names, over a generated fleet.
func TestServicesNoRepositoryIsTheLimitation(t *testing.T) {
	now := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	col := fleetgen.Collection(120, 1, now)
	dropEveryFifthRepository(col)
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return now }}, fleet.NewMemorySource("g", fleet.SourceKindKubernetes, col))
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	in := facts.Input{Q: q}
	f, err := facts.Compute(in, "services.noRepository", facts.Scope{})
	declared, _ := facts.Compute(in, "services.declared", facts.Scope{})
	if err != nil || !f.Known {
		t.Fatalf("services.noRepository: %v %+v", err, f)
	}
	repos, _ := q.Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindRepository}, Limit: 10000})
	named := namedByRepositories(t, q, repos)
	var want []string
	for _, k := range declared.Rows {
		if !named[k] {
			want = append(want, k)
		}
	}
	if got := slices.Sorted(slices.Values(f.Rows)); !slices.Equal(got, want) || len(want) == 0 || len(want) == declared.Total {
		t.Fatalf("services.noRepository = %v, the declared services no repository lists = %v", got, want)
	}
	if !strings.Contains(fmt.Sprint(repos.Meta.Limitations), strconv.Itoa(f.Total)+" declared services have no known repository") {
		t.Errorf("the repository limitation %v does not say %d", repos.Meta.Limitations, f.Total)
	}
}

// dropEveryFifthRepository: every fifth service loses what names its repository: its signature and its inferred record.
func dropEveryFifthRepository(col *fleet.Collection) {
	seen := map[string]int{}
	for i, r := range col.Revisions {
		if r.Bundle == nil || r.Bundle.Contract == nil {
			continue
		}
		name := r.Bundle.Contract.Service.Name
		if _, ok := seen[name]; !ok {
			seen[name] = len(seen)
		}
		if seen[name]%5 == 0 {
			col.Revisions[i].Provenance = nil
			if m, ok := r.Bundle.FS.(fstest.MapFS); ok {
				delete(m, contract.InferredRecordFile)
			}
		}
	}
}

// namedByRepositories is every service a repository row of repos lists.
func namedByRepositories(t *testing.T, q *fleet.Query, repos *fleet.EntityList) map[string]bool {
	t.Helper()
	named := map[string]bool{}
	for _, e := range repos.Entities {
		d, err := q.EntityDetail(fleet.KindRepository, e.Key)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range d.Entity.RepositoryFacts.Services {
			named[string(s)] = true
		}
	}
	return named
}

// TestStepEvaluationServed (R11-03, RC10): the step into a service's
// environment is served as ONE record from the one evaluation Live.Steps
// reads: step.evaluation carries the counts, tone and state of the worst
// step, each gate on the way in with its result, the approvals recorded, the
// consumers the change reaches, the freeze and the pause. A ladder step's
// gates (ladder.checks) count once per gate, the platform's first, the gates
// judged after release apart.
func TestStepEvaluationServed(t *testing.T) {
	q := genQuery(t, 4)
	steps := []facts.Step{
		{Service: "pay", Environment: "prod", Namespace: "a", Name: "pay-prod", Candidate: "1.3.0", State: "clear", Gates: []facts.StepGate{{Type: "check", Result: "pass", In: true}}},
		{Service: "pay", Environment: "prod", Namespace: "b", Name: "pay-prod", Candidate: "1.3.0", Operation: "op-1", State: "frozen", Frozen: true, Next: "Frozen: incident",
			Condition: "frozen", HoldWhy: "incident", Consumers: []string{"cart", "orders"}, Approvals: []string{"alice:approve"},
			Gates: []facts.StepGate{
				{Type: "budget", Result: "fail", Measured: "12%", Threshold: "at least 25%", Blocking: true, Platform: true, In: true},
				{Type: "person", Result: "waiting", In: true},
				{Type: "readiness", Result: "notrun", In: true},
				{Type: "verify", Result: "pass", After: true},
			}},
		{Service: "pay", Environment: "dev", Namespace: "a", Name: "pay-dev", Gates: []facts.StepGate{{Type: "check", Result: "pass", In: true}}},
	}
	ladders := []facts.Ladder{{ID: "dev>prod", Name: "main", Steps: []facts.LadderStep{{From: "dev", To: "prod", Gates: []facts.LadderGate{
		{Type: "impact", Platform: false}, {Type: "budget", Platform: true, Block: "eb"}, {Type: "waves"}, {Type: "person", Platform: true, Block: "approval"}, {Type: "verify"}, {Type: "soak", Platform: true},
	}}}}}
	in := facts.Input{Q: q, Live: &facts.Live{
		Steps:   func(string) ([]facts.Step, error) { return steps, nil },
		Ladders: func() ([]facts.Ladder, error) { return ladders, nil },
		Offers: func(string) ([]facts.Stage, error) {
			return []facts.Stage{{Service: "pay", Environment: "prod", Namespace: "b", Name: "pay-prod", State: "frozen", Version: "1.2.0"}}, nil
		},
	}}
	ev, err := facts.Compute(in, "step.evaluation", facts.Scope{Object: "pay/prod"})
	if err != nil || !ev.Known || ev.Total != 1 {
		t.Fatalf("step.evaluation = %+v, %v: one record", ev, err)
	}
	wantQuery(t, "step.evaluation", ev.Rows[0], map[string]string{"gates": "3", "platformGates": "1", "fail": "1", "waiting": "1", "notRun": "1", "pass": "0", "gatesTone": "warn",
		"step": "frozen", "operation": "op-1", "candidate": "1.3.0", "frozen": "true", "frozenReason": "incident", "consumersKnown": "true", "approval": "alice:approve"})
	v, _ := url.ParseQuery(ev.Rows[0])
	if !slices.Equal(v["gate"], []string{"budget:fail", "person:waiting", "readiness:notrun"}) || !slices.Equal(v["consumer"], []string{"cart", "orders"}) {
		t.Errorf("the record's gates %v and consumers %v", v["gate"], v["consumer"])
	}
	if dev, _ := facts.Compute(in, "step.evaluation", facts.Scope{Object: "pay/dev"}); dev.Known && strings.Contains(dev.Rows[0], "gatesTone=warn") || strings.Contains(dev.Rows[0], "consumersKnown=true") {
		t.Errorf("dev reads prod's gates or consumers: %v", dev.Rows)
	}
	checkLadderStepGates(t, in)
	if u, _ := facts.Compute(facts.Input{Q: q}, "step.evaluation", facts.Scope{Object: "pay/prod"}); u.Known {
		t.Error("with no path to production read, step.evaluation is unknown")
	}
	if _, err := facts.Compute(in, "step.evaluation", facts.Scope{Object: "pay"}); err == nil {
		t.Error("a step with no environment is refused")
	}
	checkLadderEdges(t, in)
	checkFailedStepReads(t, q, in.Live.Offers)
}

// wantQuery holds each field of the query-encoded row to its wanted value.
func wantQuery(t *testing.T, what, row string, want map[string]string) {
	t.Helper()
	v, _ := url.ParseQuery(row)
	for k, w := range want {
		if v.Get(k) != w {
			t.Errorf("%s %s = %q, want %q", what, k, v.Get(k), w)
		}
	}
}

// checkLadderStepGates: a ladder step's gates count once per gate, the platform's first, those after release apart.
func checkLadderStepGates(t *testing.T, in facts.Input) {
	t.Helper()
	sg, _ := facts.Compute(in, "ladder.checks", facts.Scope{Object: "main/dev>prod"})
	var types []string
	for _, r := range sg.Rows {
		x, _ := url.ParseQuery(r)
		types = append(types, x.Get("type")+"/"+x.Get("group"))
	}
	if !slices.Equal(types, []string{"impact/services", "budget/platform", "person/platform"}) {
		t.Errorf("ladder.checks = %v, want the services' impact check, the platform's budget (waves counted with it) and person", types)
	}
	if p, _ := facts.Compute(in, "ladder.checksPlatform", facts.Scope{Object: "main/dev>prod"}); p.Total != 2 {
		t.Errorf("ladder.checksPlatform = %v", p.Rows)
	}
	if a, _ := facts.Compute(in, "ladder.checksAfter", facts.Scope{Object: "dev>prod/dev>prod"}); a.Total != 2 {
		t.Errorf("ladder.checksAfter by ladder id = %v", a.Rows)
	}
	// the contract check is judged once the version runs (the promoter's verify phase): it counts after release
	only := *in.Live
	only.Ladders = func() ([]facts.Ladder, error) {
		return []facts.Ladder{{ID: "x", Name: "x", Steps: []facts.LadderStep{{From: "dev", To: "prod", Gates: []facts.LadderGate{{Type: "check"}}}}}}, nil
	}
	if a, _ := facts.Compute(facts.Input{Q: in.Q, Live: &only}, "ladder.checksAfter", facts.Scope{Object: "x/dev>prod"}); a.Total != 1 {
		t.Errorf("ladder.checksAfter by ladder id = %v", a.Rows)
	}
}

// checkLadderEdges: a step the ladder does not draw has no gates, an unknown ladder is unknown, a step with no > is refused.
func checkLadderEdges(t *testing.T, in facts.Input) {
	t.Helper()
	if n, _ := facts.Compute(in, "ladder.checks", facts.Scope{Object: "main/prod>dev"}); !n.Known || n.Total != 0 {
		t.Errorf("a step the ladder does not draw = %+v", n)
	}
	if n, _ := facts.Compute(in, "ladder.checksAfter", facts.Scope{Object: "nope/dev>prod"}); n.Known {
		t.Errorf("an unknown ladder = %+v", n)
	}
	if _, err := facts.Compute(in, "ladder.checksAfter", facts.Scope{Object: "main/dev"}); err == nil {
		t.Error("a ladder step with no > is refused")
	}
}

// checkFailedStepReads: a read that fails is an error, never a figure.
func checkFailedStepReads(t *testing.T, q *fleet.Query, offers func(string) ([]facts.Stage, error)) {
	t.Helper()
	down := facts.Input{Q: q, Live: &facts.Live{Offers: offers,
		Steps:   func(string) ([]facts.Step, error) { return nil, context.DeadlineExceeded },
		Ladders: func() ([]facts.Ladder, error) { return nil, context.DeadlineExceeded }}}
	for _, k := range []string{"step.evaluation"} {
		if _, err := facts.Compute(down, k, facts.Scope{Object: "pay/prod"}); err == nil {
			t.Errorf("%s over a failed steps read answered", k)
		}
	}
	if _, err := facts.Compute(down, "ladder.checksAfter", facts.Scope{Object: "main/dev>prod"}); err == nil {
		t.Error("ladder.checksAfter over a failed ladders read answered")
	}
}
