package app

import (
	"context"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/internal/ci"
	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// envPR482 publishes the vcluster environment offering to e's registry
// and is payments' temporary preview pr-482 on it.
func (e *ciPubEnv) envPR482(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"schema.json": `{"type":"object","additionalProperties":false,"properties":{"target":{"type":"string","default":"in-cluster","x-pacto-tier":"tunable"}}}`,
		"pacto.yaml": "pactoVersion: " + strconv.Quote(contract.Current()) + "\nservice:\n  name: environment-vcluster\n  version: 1.0.0\n  offering: environment-vcluster\n" +
			"  owner: {team: team-platform}\ncapabilities:\n  - {type: extension, ref: pacto.trianalab.io/cluster}\n" +
			"configurations:\n  - {name: default, schema: schema.json, required: false}\n" +
			"publish:\n  bundle: oci://" + e.host + "/acme/environment-vcluster\n  sign: {key: " + e.key + ", transparencyLog: false}\n"})
	res, err := publishService(&fakeRun{}, e.inner).Publish(t.Context(), PublishOptions{Path: dir, Revision: "r1"})
	if err != nil {
		t.Fatal(err)
	}
	e.svc.BundleStore = &testutil.MockBundleStore{PullFn: func(context.Context, string) (*contract.Bundle, error) { return loadLocalBundle(dir) }}
	return "environments:\n  - name: pr-482\n    lifetime: temporary\n    expires: \"" + farFuture + "\"\n    owner: {team: team-payments}\n" +
		"    offering: {ref: \"oci://" + e.host + "/acme/environment-vcluster:1.0.0@" + res.Digests[publish.BundleItem] + "\", compatibility: \"^1.0.0\"}\n"
}

// readyPlan is a promotion placed on member m with no member held.
func readyPlan(req delivery.Request) delivery.MemberPlan {
	return delivery.MemberPlan{Environment: req.Environment, Digest: req.To, Completeness: fleet.CompletenessComplete,
		Placement: delivery.MemberPlacementPlan{Placed: []delivery.PlacedMember{{UID: "m", Name: "pr-482"}}},
		Members:   []delivery.MemberState{{UID: "m", Name: "pr-482", State: "no request"}}, Next: "pacto delivery propose --service " + req.Service + " --confirm"}
}

// heldPlan is a promotion whose member is held: its environment is not ready.
func heldPlan(req delivery.Request) delivery.MemberPlan {
	p := readyPlan(req)
	p.Members[0].State, p.Members[0].Reason = delivery.MemberHeld, delivery.CodeReadinessUnknown+": the cluster has not joined as the member of an environment"
	return p
}

// fakeHub is a hub whose rungs are rungs and whose plans plan answers,
// recording every request it was asked to plan.
func fakeHub(rungs []string, plan func(n int, req delivery.Request) delivery.MemberPlan, asked *[]delivery.Request) func(context.Context, string) (CIHub, error) {
	return func(context.Context, string) (CIHub, error) {
		return CIHub{Rungs: rungs, Plan: func(_ context.Context, req delivery.Request) (delivery.MemberPlan, error) {
			*asked = append(*asked, req)
			return plan(len(*asked), req), nil
		}}, nil
	}
}

// ciPublishEnv runs pacto ci --publish --environment env over e's root.
func (e *ciPubEnv) ciPublishEnv(t *testing.T, env *CIEnvironment) (*ci.Plan, error) {
	t.Helper()
	return e.svc.CIPublish(t.Context(), CIPublishOptions{CI: CIOptions{Root: e.root, Registry: e.host + "/acme", Getenv: mapEnv(nil)}, Revision: "r2", Environment: env})
}

// TestCIUnknownEnvironmentCode: an environment no bundle, accepted
// revision or rung declares is refused EnvironmentNotDeclared with the
// declaring next step, and nothing reaches the registry.
func TestCIUnknownEnvironmentCode(t *testing.T) {
	t.Parallel()
	e := newCIPub(t)
	e.write(t, map[string]string{"payments/pacto.yaml": e.contract("payments", "0.9.0", e.envPR482(t), e.deployPub("payments")), "payments/render.sh": "#!/bin/sh\n"})
	var asked []delivery.Request
	_, err := e.ciPublishEnv(t, &CIEnvironment{Name: "pr-999", Hub: fakeHub([]string{"staging"}, func(int, delivery.Request) delivery.MemberPlan { return delivery.MemberPlan{} }, &asked)})
	r, ok := refusal.As(err)
	if !ok || r.Code != refusal.EnvironmentNotDeclared || r.Path != "--environment" || r.CLI != ciEnvironmentNext || !strings.Contains(r.Message, "pr-999") {
		t.Fatalf("err %v", err)
	}
	if n := e.reg.writes.Load(); n != 0 || len(asked) != 0 {
		t.Fatalf("an undeclared environment wrote %d times and planned %v", n, asked)
	}
}

// TestCIEnvironmentNeverRaisesOperation: a declared preview publishes,
// then only plans the promotion of its deploy digest over the members (a
// read with no Stage): the hub view carries no write, so no Operation and
// no request is created by the run.
func TestCIEnvironmentNeverRaisesOperation(t *testing.T) {
	t.Parallel()
	e := newCIPub(t)
	e.write(t, map[string]string{"payments/pacto.yaml": e.contract("payments", "0.9.0", e.envPR482(t), e.deployPub("payments")), "payments/render.sh": "#!/bin/sh\n"})
	var asked []delivery.Request
	p, err := e.ciPublishEnv(t, &CIEnvironment{Name: "pr-482", Hub: fakeHub(nil, func(_ int, req delivery.Request) delivery.MemberPlan { return readyPlan(req) }, &asked)})
	if err != nil {
		t.Fatal(err)
	}
	r := pubRow(t, p, "payments")
	if p.Exit != 0 || p.Environment != "pr-482" || r.State != ci.StatePublished || len(asked) != 1 {
		t.Fatalf("exit %d %q row %+v asked %v", p.Exit, p.Reason, r, asked)
	}
	if q := asked[0]; q.Stage != "" || !q.MemberMode() || q.Service != "payments" || !strings.HasPrefix(q.To, "sha256:") {
		t.Fatalf("planned %+v", q)
	}
	for i := range reflect.TypeFor[CIHub]().NumField() {
		if f := reflect.TypeFor[CIHub]().Field(i); f.Name != "Rungs" && f.Name != "Plan" {
			t.Errorf("the CI hub view grew %s: a CI run never writes to the hub", f.Name)
		}
	}
}

// TestCIWaitsForEnvironmentReadiness: a member held with
// READINESS_UNKNOWN keeps the run waiting, reporting it, until the
// environment is ready; one held past the wait exits 1 with the hold.
func TestCIWaitsForEnvironmentReadiness(t *testing.T) {
	t.Parallel()
	e := newCIPub(t)
	e.write(t, map[string]string{"payments/pacto.yaml": e.contract("payments", "0.9.0", e.envPR482(t), e.deployPub("payments")), "payments/render.sh": "#!/bin/sh\n"})
	var asked []delivery.Request
	var lines []string
	env := &CIEnvironment{Name: "pr-482", Poll: time.Millisecond, Wait: time.Minute, Waiting: func(l string) { lines = append(lines, l) },
		Hub: fakeHub(nil, func(n int, req delivery.Request) delivery.MemberPlan {
			if n < 3 {
				return heldPlan(req)
			}
			return readyPlan(req)
		}, &asked)}
	p, err := e.ciPublishEnv(t, env)
	if err != nil {
		t.Fatal(err)
	}
	r := pubRow(t, p, "payments")
	if p.Exit != 0 || len(lines) != 2 || !strings.HasPrefix(lines[0], "waiting for environment pr-482: pr-482 held (READINESS_UNKNOWN") ||
		!strings.Contains(strings.Join(r.Notes, "\n"), "environment pr-482 is ready: the promotion waits for a person, never for this run; a person confirms it with: pacto delivery propose --service payments --confirm") {
		t.Fatalf("exit %d %q lines %q notes %q", p.Exit, p.Reason, lines, r.Notes)
	}

	held := newCIPub(t)
	held.write(t, map[string]string{"payments/pacto.yaml": held.contract("payments", "0.9.0", held.envPR482(t), held.deployPub("payments")), "payments/render.sh": "#!/bin/sh\n"})
	asked = nil
	p, err = held.ciPublishEnv(t, &CIEnvironment{Name: "pr-482", Poll: time.Millisecond, Wait: 5 * time.Millisecond,
		Hub: fakeHub(nil, func(_ int, req delivery.Request) delivery.MemberPlan { return heldPlan(req) }, &asked)})
	if err != nil {
		t.Fatal(err)
	}
	if p.Exit != 1 || p.Gate != ci.StateHeld || !strings.HasPrefix(p.Reason, "held: environment pr-482 is not ready for payments: pr-482 held (READINESS_UNKNOWN") ||
		!strings.HasSuffix(p.Reason, "(waited 5ms)") {
		t.Fatalf("exit %d gate %s reason %q", p.Exit, p.Gate, p.Reason)
	}
}

// TestCIProductionEnvironmentNeedsPerson: a production rung is resolved
// from the hub's ladder and its promotion is only planned: the run names
// the command a person confirms it with and signs nothing.
func TestCIProductionEnvironmentNeedsPerson(t *testing.T) {
	t.Parallel()
	e := newCIPub(t)
	// ledger deploys nothing, so nothing of it is promoted.
	e.write(t, map[string]string{"payments/pacto.yaml": e.contract("payments", "0.9.0", "", e.deployPub("payments")), "payments/render.sh": "#!/bin/sh\n",
		"ledger/pacto.yaml": e.contract("ledger", "1.0.0", "", "")})
	var asked []delivery.Request
	p, err := e.ciPublishEnv(t, &CIEnvironment{Name: "prod", Hub: fakeHub([]string{"staging", "prod"}, func(_ int, req delivery.Request) delivery.MemberPlan { return readyPlan(req) }, &asked)})
	if err != nil {
		t.Fatal(err)
	}
	r := pubRow(t, p, "payments")
	if p.Exit != 0 || len(asked) != 1 || asked[0].Environment != "prod" || !strings.Contains(strings.Join(r.Notes, "\n"), "a person confirms it with: ") {
		t.Fatalf("exit %d asked %v notes %q", p.Exit, asked, r.Notes)
	}
}

// TestCIEnvironmentRefusedPipelineReadsNothing: a pull request pipeline
// with no environment, or one no contract of the run declares (a ladder
// rung included), publishes nothing, so it reads no environment either.
func TestCIEnvironmentRefusedPipelineReadsNothing(t *testing.T) {
	t.Parallel()
	for name, env := range map[string]string{"no environment": "", "undeclared": "pr-999", "ladder rung": "staging"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newCIPub(t)
			e.write(t, map[string]string{"payments/pacto.yaml": e.contract("payments", "0.9.0", e.envPR482(t), e.deployPub("payments")), "payments/render.sh": "#!/bin/sh\n"})
			called := false
			var ce *CIEnvironment
			if env != "" {
				ce = &CIEnvironment{Name: env, Hub: func(context.Context, string) (CIHub, error) {
					called = true
					return CIHub{Rungs: []string{"staging"}}, nil
				}}
			}
			p, err := e.svc.CIPublish(t.Context(), CIPublishOptions{CI: CIOptions{Root: e.root, Registry: e.host + "/acme", Getenv: mapEnv(prEnv)}, Revision: "r2", Environment: ce})
			if err != nil || called || p.Refused != RefusedPullRequest || p.Environment != "" || pubRow(t, p, "payments").State != ci.StateRefused {
				t.Fatalf("err %v called %v %+v", err, called, p)
			}
			if n := e.reg.writes.Load(); n != 0 {
				t.Fatalf("a refused pull request wrote %d times", n)
			}
		})
	}
}

// prEnv is a GitHub Actions pull request pipeline.
var prEnv = map[string]string{"GITHUB_ACTIONS": "true", "GITHUB_EVENT_NAME": "pull_request", "GITHUB_BASE_REF": "main"}

// TestCIPullRequestPublishesIntoDeclaredEnvironment: a pull request
// pipeline naming an environment its contract declares publishes into it.
func TestCIPullRequestPublishesIntoDeclaredEnvironment(t *testing.T) {
	t.Parallel()
	e := newCIPub(t)
	e.write(t, map[string]string{"payments/pacto.yaml": e.contract("payments", "0.9.0", e.envPR482(t), e.deployPub("payments")), "payments/render.sh": "#!/bin/sh\n"})
	var asked []delivery.Request
	p, err := e.svc.CIPublish(t.Context(), CIPublishOptions{CI: CIOptions{Root: e.root, Registry: e.host + "/acme", Getenv: mapEnv(prEnv)}, Revision: "r2",
		Environment: &CIEnvironment{Name: "pr-482", Hub: fakeHub(nil, func(_ int, req delivery.Request) delivery.MemberPlan { return readyPlan(req) }, &asked)}})
	if err != nil {
		t.Fatal(err)
	}
	if r := pubRow(t, p, "payments"); p.Refused != "" || p.Exit != 0 || p.Environment != "pr-482" || r.State != ci.StatePublished || len(asked) != 1 {
		t.Fatalf("refused %q exit %d %q row %+v asked %v", p.Refused, p.Exit, p.Reason, r, asked)
	}
}

// TestCIEnvironmentWithoutHub: with no hub the readiness is unknown, so a
// declared environment holds the run once it published; a hub that cannot
// be read, or whose plan fails, says why.
func TestCIEnvironmentWithoutHub(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		hub  func(context.Context, string) (CIHub, error)
		want string
	}{
		"no reader":   {nil, "readiness is unknown: no hub was read (no hub reader)"},
		"unreachable": {func(context.Context, string) (CIHub, error) { return CIHub{}, errors.New("no kubeconfig") }, "no hub was read (no kubeconfig)"},
		"plan fails": {func(context.Context, string) (CIHub, error) {
			return CIHub{Plan: func(context.Context, delivery.Request) (delivery.MemberPlan, error) {
				return delivery.MemberPlan{}, errors.New("NotAMember")
			}}, nil
		}, "is not ready for payments: NotAMember"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newCIPub(t)
			e.write(t, map[string]string{"payments/pacto.yaml": e.contract("payments", "0.9.0", e.envPR482(t), e.deployPub("payments")), "payments/render.sh": "#!/bin/sh\n"})
			p, err := e.ciPublishEnv(t, &CIEnvironment{Name: "pr-482", Hub: c.hub})
			if err != nil || p.Exit != 1 || !strings.Contains(p.Held, c.want) {
				t.Fatalf("err %v exit %d held %q", err, p.Exit, p.Held)
			}
		})
	}
}

// TestCIEnvironmentDeclaredInRegistry: the newest accepted revision of a
// service in the registry declares the environment; a fleet read in part
// or a registry that cannot be read is named in the refusal.
func TestCIEnvironmentDeclaredInRegistry(t *testing.T) {
	t.Parallel()
	s := NewService(nil, nil)
	env := &CIEnvironment{Name: "pr-482"}
	if err := s.declaredEnvironment(envCtx(t, envSnapshot(nil, farFuture), nil, nil), env, nil, nil, "reg.example/acme"); err != nil {
		t.Fatal(err)
	}
	partial := envSnapshot(nil, farFuture)
	partial.Revisions = nil
	partial.Completeness, partial.Limitations = fleet.CompletenessPartial, []fleet.Limitation{{Code: "SOURCE_UNAVAILABLE", Message: "reg.example unavailable"}}
	err := s.declaredEnvironment(envCtx(t, partial, nil, nil), env, nil, nil, "reg.example/acme")
	if err == nil || !strings.Contains(err.Error(), "the fleet was read in part: reg.example unavailable") || !strings.Contains(err.Error(), "no hub was read") {
		t.Fatalf("partial: %v", err)
	}
	err = s.declaredEnvironment(t.Context(), env, &CIHub{}, map[string]*contract.Bundle{"x": nil}, "not a registry ::")
	if err == nil || !strings.Contains(err.Error(), "the registry could not be read") || strings.Contains(err.Error(), "no hub was read") {
		t.Fatalf("unreadable: %v", err)
	}
	if err := s.declaredEnvironment(t.Context(), env, nil, nil, ""); err == nil || !strings.Contains(err.Error(), "in no registry") {
		t.Fatalf("no registry: %v", err)
	}
}

// TestEnvironmentHold: a member held, members read in part or no member
// placed yet each hold the promotion; none of those is ready.
func TestEnvironmentHold(t *testing.T) {
	t.Parallel()
	req := delivery.Request{Service: "payments", Environment: "pr-482", To: "sha256:d"}
	partial := readyPlan(req)
	partial.Completeness, partial.Notes = fleet.CompletenessPartial, []string{"members not read"}
	empty := readyPlan(req)
	empty.Placement.Placed = nil
	for _, c := range []struct {
		plan delivery.MemberPlan
		want string
	}{
		{readyPlan(req), ""},
		{heldPlan(req), "pr-482 held (READINESS_UNKNOWN: the cluster has not joined as the member of an environment)"},
		{partial, "READINESS_UNKNOWN: the members were read in part; members not read"},
		{empty, "READINESS_UNKNOWN: no member of environment pr-482 has joined yet"},
	} {
		if got := environmentHold(c.plan); got != c.want {
			t.Errorf("hold %q, want %q", got, c.want)
		}
	}
}

// TestWaitReadyStopsWithContext: a cancelled run stops waiting.
func TestWaitReadyStopsWithContext(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	hub := &CIHub{Plan: func(_ context.Context, req delivery.Request) (delivery.MemberPlan, error) {
		cancel()
		return heldPlan(req), nil
	}}
	_, _, err := waitReady(ctx, &CIEnvironment{Name: "pr-482", Poll: time.Hour}, hub, delivery.Request{Service: "payments", Environment: "pr-482"}, time.Now().Add(time.Hour))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err %v", err)
	}
}

// TestCIHubOf: the hub view reads the ladder's rungs and plans a
// promotion with MemberPlan over the hub's members.
func TestCIHubOf(t *testing.T) {
	t.Parallel()
	hub := NewService(nil, nil).CIHubOf(t.Context(), MemberPlanOptions{Delivery: ladderDelivery(ladderConfigMap(viewJSON(ladderView())))})
	if len(hub.Rungs) != 2 || hub.Rungs[0] != "staging" {
		t.Fatalf("rungs %v", hub.Rungs)
	}
	if _, err := hub.Plan(t.Context(), delivery.Request{Service: "payments", Environment: "pr-482", To: "1.0.0"}); err == nil {
		t.Fatal("a promotion to a tag was planned")
	}
}
