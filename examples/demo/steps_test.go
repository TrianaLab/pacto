package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// The path to production evaluated once per step and candidate (unified
// audit RC10), over the demo fixture: every assertion here reads the real
// handlers (/api/delivery/steps, /inbox, /operations/…/decision) on the
// story the dashboard serves, never a synthetic count.

func steps(t *testing.T, h http.Handler, query string) []dashboard.StepEvaluation {
	t.Helper()
	var out struct {
		Steps []dashboard.StepEvaluation `json:"steps"`
	}
	if code := call(t, h, http.MethodGet, "/api/delivery/steps?"+query, "", &out); code != http.StatusOK {
		t.Fatalf("steps?%s: %d", query, code)
	}
	return out.Steps
}

func stepIn(t *testing.T, h http.Handler, svc, env string) dashboard.StepEvaluation {
	t.Helper()
	for _, s := range steps(t, h, "service="+svc) {
		if s.Environment == env {
			return s
		}
	}
	t.Fatalf("no step of %s into %s", svc, env)
	return dashboard.StepEvaluation{}
}

func gate(s dashboard.StepEvaluation, typ string) *dashboard.StepGateResult {
	i := slices.IndexFunc(s.Gates, func(g dashboard.StepGateResult) bool { return g.Type == typ })
	if i < 0 {
		return nil
	}
	return &s.Gates[i]
}

// TestStepsPausedAndFrozenOfferNoApprove: pay-agent's paused prod-us and
// checkout's frozen prod-us each hold a change a person would otherwise
// decide; neither step offers Approve, each names its hold, the decide
// endpoint refuses the approval and the inbox (Home's To decide) leaves it
// out (R10-03, R11-03, R9-03).
func TestStepsPausedAndFrozenOfferNoApprove(t *testing.T) {
	d, h := demoServer(t)
	if err := d.SetPersona("alice", true); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ svc, env, kind, code string }{
		{"pay-agent", "prod-us", "paused", string(refusal.StagePaused)},
		{"checkout", "prod-us", "frozen", string(refusal.StageFrozen)},
	} {
		s := stepIn(t, h, c.svc, c.env)
		if s.Hold == nil || s.Hold.Kind != c.kind || s.State != c.kind || s.Approve || s.Refusal != c.code || s.Operation == "" || s.Recorded {
			t.Fatalf("%s/%s: %+v", c.svc, c.env, s)
		}
		if p := gate(s, "person"); p == nil || p.Result != dashboard.StepWaiting {
			t.Fatalf("%s/%s: the person gate still says what it waits for: %+v", c.svc, c.env, s.Gates)
		}
		for _, it := range inbox(t, h) {
			if it.Name == s.Operation {
				t.Fatalf("%s/%s: the inbox offers a held step's change: %+v", c.svc, c.env, it)
			}
		}
		if code := call(t, h, http.MethodPost, "/api/delivery/operations/"+s.Namespace+"/"+s.Operation+"/decision", `{"decision":"approve"}`, nil); code != http.StatusConflict {
			t.Fatalf("%s/%s: decide answered %d, want 409", c.svc, c.env, code)
		}
	}
}

// TestStepsApproveIsTheInbox: for every person and every held change, the
// step offers Approve exactly when the inbox (Home's To decide, Delivery's
// needs-you) lists the change: one rule, never two.
func TestStepsApproveIsTheInbox(t *testing.T) {
	d, h := demoServer(t)
	for _, who := range []string{"alice", "carol"} {
		if err := d.SetPersona(who, true); err != nil {
			t.Fatal(err)
		}
		listed := map[string]bool{}
		for _, it := range inbox(t, h) {
			listed[it.Namespace+"/"+it.Name] = true
		}
		offered := 0
		for _, svc := range []string{"carrier-gateway", "checkout", "pay-agent", "shipping-rates", "orders", "payments"} {
			for _, s := range steps(t, h, "service="+svc) {
				if s.Operation == "" || s.Recorded {
					continue
				}
				if s.Approve != listed[s.Namespace+"/"+s.Operation] {
					t.Fatalf("%s: %s/%s approve=%v but the inbox lists it=%v (%s)", who, svc, s.Environment, s.Approve, listed[s.Namespace+"/"+s.Operation], s.Refusal)
				}
				if s.Approve {
					offered++
				}
			}
		}
		if offered == 0 {
			t.Fatalf("%s: no step offers Approve; the fixture has carrier-gateway 3.2.0 waiting", who)
		}
	}
}

// TestStepsOneEvaluationPerChange: the step a decision page reads (by its
// change) is the step the Stage page reads (by its service): same gates, same
// results, same counts, same state.
func TestStepsOneEvaluationPerChange(t *testing.T) {
	d, h := demoServer(t)
	_ = d.SetPersona("alice", true)
	for _, c := range [][2]string{{"carrier-gateway", "prod"}, {"pay-agent", "prod-eu"}, {"pay-agent", "prod-us"}, {"checkout", "prod-us"}} {
		byService := stepIn(t, h, c[0], c[1])
		got := steps(t, h, "namespace="+byService.Namespace+"&operation="+byService.Operation)
		if len(got) != 1 {
			t.Fatalf("%v: by change: %+v", c, got)
		}
		byChange := got[0]
		if byChange.State != byService.State || byChange.Counts != byService.Counts || byChange.Approve != byService.Approve || !reflect.DeepEqual(byChange.Gates, byService.Gates) {
			t.Fatalf("%v: the decision's step differs from the Stage's:\n%+v\n%+v", c, byChange, byService)
		}
	}
}

// TestStepsRecordedApprovalReadsPassed: once a person approves, the person
// gate reads approved by them, on the open change and on its record after it
// lands; never "not run" (R11-03: "Approval not run yet" beside Carol's
// recorded approval).
func TestStepsRecordedApprovalReadsPassed(t *testing.T) {
	d, h := demoServer(t)
	_ = d.SetPersona("alice", true)
	s := stepIn(t, h, "carrier-gateway", "prod")
	if !s.Approve || s.State != "waiting" || gate(s, "person").Result != dashboard.StepWaiting {
		t.Fatalf("before: %+v", s)
	}
	if code := call(t, h, http.MethodPost, "/api/delivery/operations/"+s.Namespace+"/"+s.Operation+"/decision", `{"decision":"approve"}`, nil); code != http.StatusCreated {
		t.Fatalf("approve: %d", code)
	}
	after := steps(t, h, "namespace="+s.Namespace+"&operation="+s.Operation)[0]
	p := gate(after, "person")
	if p == nil || p.Result != dashboard.StepPass || p.By != "alice@example.com" || after.Approve {
		t.Fatalf("after: the approval is recorded: %+v", after)
	}
	if !slices.ContainsFunc(after.Approvals, func(a dashboard.StepApproval) bool {
		return a.Decision == delivery.Approve && a.By == "alice@example.com"
	}) {
		t.Fatalf("after: approvals %+v", after.Approvals)
	}
	for _, g := range stepIn(t, h, "carrier-gateway", "prod").Gates {
		if g.Type == "person" && g.Result != dashboard.StepPass {
			t.Fatalf("the Stage page reads the same record: %+v", g)
		}
	}
}

// TestStepsEveryDemoStep: every step of every service in the demo answers,
// its counts add up to its gates and its state is one the enum names; a
// step with no change judged never reads a gate as passed.
func TestStepsEveryDemoStep(t *testing.T) {
	_, h := demoServer(t)
	var envs struct {
		Environments []dashboard.EnvironmentRow `json:"environments"`
	}
	call(t, h, http.MethodGet, "/api/delivery/environments?limit=100", "", &envs)
	seen := map[string]bool{}
	n := 0
	for _, r := range envs.Environments {
		if seen[r.Service] {
			continue
		}
		seen[r.Service] = true
		for _, s := range steps(t, h, "service="+r.Service) {
			n++
			c := s.Counts
			if c.Total != len(s.Gates) || c.Pass+c.Fail+c.Unknown+c.Waiting+c.Accepted+c.NotRun != c.Total {
				t.Fatalf("%s/%s: counts %+v over %d gates", s.Service, s.Environment, c, len(s.Gates))
			}
			if !slices.Contains([]string{"paused", "failed", "frozen", "autohold", "waiting", "failing", "unknown", "moving", "verifying", "clear", "idle"}, s.State) || s.Next == "" {
				t.Fatalf("%s/%s: state %q next %q", s.Service, s.Environment, s.State, s.Next)
			}
			if s.Operation == "" && s.Candidate == "" && c.Pass+c.Accepted > 0 {
				t.Fatalf("%s/%s: nothing judged, yet a gate passed: %+v", s.Service, s.Environment, s.Gates)
			}
		}
	}
	if n < 20 {
		t.Fatalf("only %d steps read", n)
	}
}

// boardRead is the environments board as the demo serves it.
type boardRead struct {
	Environments []dashboard.EnvironmentRow `json:"environments"`
	Ladders      []dashboard.DeliveryLadder `json:"ladders"`
	GateHolds    []dashboard.GateHold       `json:"gateHolds"`
}

func readBoard(t *testing.T, h http.Handler) boardRead {
	t.Helper()
	var b boardRead
	call(t, h, http.MethodGet, "/api/delivery/environments?limit=100", "", &b)
	return b
}

// everyStep is each step of every service on the board, read from the steps route.
func everyStep(t *testing.T, h http.Handler, b boardRead) []dashboard.StepEvaluation {
	t.Helper()
	var out []dashboard.StepEvaluation
	seen := map[string]bool{}
	for _, r := range b.Environments {
		if !seen[r.Service] {
			seen[r.Service] = true
			out = append(out, steps(t, h, "service="+r.Service)...)
		}
	}
	return out
}

// chip is the state the board's ladder chip on from > to says for typ, "" when no chip.
func (b boardRead) chip(from, to, typ string) string {
	for _, l := range b.Ladders {
		for _, seg := range l.Segments {
			if seg.From != from || seg.To != to {
				continue
			}
			if i := slices.IndexFunc(seg.Gates, func(g dashboard.SegmentGate) bool { return g.Type == typ }); i >= 0 {
				return seg.Gates[i].State
			}
		}
	}
	return ""
}

// open is whether s judges a change on its way along a ladder step.
func open(s dashboard.StepEvaluation) bool { return s.Operation != "" && !s.Recorded && s.From != "" }

// TestStepsAgreeWithTheBoard: the step evaluation and the board are one
// evaluation (RC10). Every step's condition is the state the board counts its
// Stage in, a held condition (paused, failed, frozen, auto-hold, waiting) is
// the state the step leads with, and every gate a step judges failing or
// waiting for a person reads holding on the board's ladder chip for that step,
// one it judges unknown reads unknown or holding: never clear.
func TestStepsAgreeWithTheBoard(t *testing.T) {
	_, h := demoServer(t)
	b := readBoard(t, h)
	board := map[string]string{}
	for _, r := range b.Environments {
		board[r.Cluster+"/"+r.Namespace+"/"+r.Stage] = r.State
	}
	held, judged := 0, 0
	for _, s := range everyStep(t, h, b) {
		want, ok := board[s.Cluster+"/"+s.Namespace+"/"+s.Stage]
		if !ok {
			continue
		}
		if s.Condition != want {
			t.Fatalf("%s/%s: the step's condition %q, the board's state %q", s.Service, s.Environment, s.Condition, want)
		}
		if slices.Contains([]string{"paused", "failed", "frozen", "autohold", "waiting"}, want) {
			held++
			if s.State != want {
				t.Fatalf("%s/%s: the board counts it %s, the step says %s: %s", s.Service, s.Environment, want, s.State, s.Next)
			}
		}
		if open(s) {
			judged += chipsAgree(t, b, s)
		}
	}
	if held == 0 || judged == 0 {
		t.Fatalf("the demo has no held Stage (%d) or judged gate (%d) to compare", held, judged)
	}
}

// chipsAgree fails a gate s judges failing, waiting or unknown that the
// board's chip reads clear (or not holding); it answers how many it compared.
func chipsAgree(t *testing.T, b boardRead, s dashboard.StepEvaluation) int {
	t.Helper()
	n := 0
	for _, g := range s.Gates {
		c := b.chip(s.From, s.Environment, g.Type)
		if c == "" {
			continue
		}
		n++
		if (g.Result == dashboard.StepFail || g.Result == dashboard.StepWaiting) && c != dashboard.GateHolding || g.Result == dashboard.StepUnknown && c == dashboard.GateClear {
			t.Fatalf("%s/%s: the step judges %s %s, the board's chip reads %s", s.Service, s.Environment, g.Type, g.Result, c)
		}
	}
	return n
}

// TestGateHoldsCountTheSteps: what a gate holds on a step (SegmentGate.Holds)
// is the number of that step's open changes whose step evaluation fails the
// gate or waits on it, and what it holds over every step (gateHolds) is their
// sum, each step once: the figure the gate dialog and Build say (R9-03, R10-03:
// "holds 14" beside "holds 27").
func TestGateHoldsCountTheSteps(t *testing.T) {
	_, h := demoServer(t)
	b := readBoard(t, h)
	holds := map[string]int{}
	for _, s := range everyStep(t, h, b) {
		for _, g := range s.Gates {
			if open(s) && (g.Result == dashboard.StepFail || g.Result == dashboard.StepWaiting) {
				holds[s.From+">"+s.Environment+"|"+g.Type]++
			}
		}
	}
	total, seen := map[string]int{}, map[string]bool{}
	for _, l := range b.Ladders {
		for _, seg := range l.Segments {
			for _, g := range seg.Gates {
				if want := holds[seg.From+">"+seg.To+"|"+g.Type]; g.Holds != want {
					t.Fatalf("%s>%s %s holds %d, its steps' evaluations hold %d", seg.From, seg.To, g.Type, g.Holds, want)
				}
				total[g.Type] += map[bool]int{false: g.Holds}[seen[seg.From+">"+seg.To]]
			}
			seen[seg.From+">"+seg.To] = true
		}
	}
	any := 0
	for _, gh := range b.GateHolds {
		if gh.Holds != total[gh.Type] {
			t.Fatalf("gateHolds says %s holds %d, its steps sum to %d", gh.Type, gh.Holds, total[gh.Type])
		}
		any += gh.Holds
	}
	if any == 0 {
		t.Fatal("no gate holds anything in the demo: nothing compared")
	}
}

// uiFixture is where TestStepsUIFixture writes the answers the frontend's
// cross-surface test renders the Stage page, the decision page and Home from.
const uiFixture = "../../pkg/dashboard/frontend/src/app/data/testdata/demo-steps.json"

// fixtureServices are the services whose steps the frontend test draws: a
// change waiting for a person, a paused step, a frozen step and a gate holding
// a candidate.
var fixtureServices = []string{"carrier-gateway", "pay-agent", "checkout", "orders"}

// TestStepsUIFixture is the frontend's fixture, read from the real handlers
// as alice: each service's steps and Stages, each open change's operation
// read and its step, the inbox and the changes in flight. With
// PACTO_UPDATE_GOLDEN=1 it writes the file; otherwise it fails when the
// committed file's evaluation (state, Approve, counts, each gate's result)
// differs from what the handlers answer now, so the frontend never renders a
// stale or invented answer.
func TestStepsUIFixture(t *testing.T) {
	// the facts route answers over a fleet: the Stage evaluation reads only the delivery the demo wires, so an empty one serves
	empty, err := fleet.Build(context.Background(), fleet.BuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	d, h := demoServerWith(t, func(o *dashboard.Options) {
		o.Fleet = func(context.Context) (*fleet.Query, error) { return fleet.NewQuery(empty), nil }
	})
	if err := d.SetPersona("alice", true); err != nil {
		t.Fatal(err)
	}
	get := func(path string) json.RawMessage {
		var out json.RawMessage
		if code := call(t, h, http.MethodGet, path, "", &out); code != http.StatusOK {
			t.Fatalf("%s: %d", path, code)
		}
		return out
	}
	fx := map[string]any{"persona": "alice", "inbox": get("/api/delivery/inbox"), "inflight": get("/api/delivery/inflight"),
		// the Delivery board's reads: the board, every held step (its held chips) and every blocked one
		"board": get("/api/delivery/environments"), "held": get("/api/delivery/steps?held=true"), "blocked": get("/api/delivery/steps?blocked=true")}
	services, ops, byOp := map[string]any{}, map[string]any{}, map[string]any{}
	for _, svc := range fixtureServices {
		// the Stage page's served evaluation of each environment (pkg/facts step.evaluation and stage.targets)
		stage := map[string]any{}
		for _, s := range steps(t, h, "service="+svc) {
			// and the step's served gate figures (pkg/facts step.*: its checks, their results and its tone)
			stage[s.Environment] = get("/api/facts?keys=step.evaluation,stage.targets,step.checks,step.checksPlatform,step.checksServices,step.checksFailing,step.checksWaiting,step.checksUnknown,step.checksNotRun,step.checksNotHere,step.checksAccepted,step.checksPassing,step.tone&object=" + url.QueryEscape(svc+"/"+s.Environment))
		}
		services[svc] = map[string]any{"steps": get("/api/delivery/steps?service=" + svc), "environments": get("/api/delivery/environments?service=" + svc), "stage": stage}
		for _, s := range steps(t, h, "service="+svc) {
			if s.Operation != "" && !s.Recorded {
				k := s.Namespace + "/" + s.Operation
				ops[k], byOp[k] = get("/api/delivery/operations/"+k), get("/api/delivery/steps?namespace="+s.Namespace+"&operation="+s.Operation)
			}
		}
	}
	fx["services"], fx["operations"], fx["byOp"] = services, ops, byOp
	// the served gates of every ladder step the board draws (pkg/facts ladder.checks over <ladder>/<from>><to>): the one list
	// the live map's markers, a node's ports, the ladder and environment panels and a gate's dialog read (round 3, item 15),
	// and Delivery Now's served Waiting and Moving now (delivery.waiting, delivery.moving)
	ladderGates := ladderGatesOf(t, fx["board"].(json.RawMessage), get)
	if len(ladderGates) == 0 {
		t.Fatal("the demo board draws no ladder step: nothing for the map to agree on")
	}
	fx["ladderGates"], fx["now"] = ladderGates, get("/api/facts?keys=delivery.waiting,delivery.moving,ladders")
	b, committed, ok := committedFixture(t, uiFixture, fx, "TestStepsUIFixture")
	if !ok {
		return
	}
	if got, want := evaluationOf(t, b), evaluationOf(t, committed); got != want {
		t.Fatalf("%s is stale: run PACTO_UPDATE_GOLDEN=1 go test -run TestStepsUIFixture ./examples/demo\nnow:\n%s\ncommitted:\n%s", uiFixture, got, want)
	}
}

// committedFixture marshals fx and, with PACTO_UPDATE_GOLDEN=1, writes it to path and answers ok false; otherwise it
// answers what it marshalled beside the committed file, for the caller to compare the part that does not move.
func committedFixture(t *testing.T, path string, fx any, test string) (b, committed []byte, ok bool) {
	t.Helper()
	b, err := json.MarshalIndent(fx, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("PACTO_UPDATE_GOLDEN") == "1" {
		if err := os.WriteFile(path, append(b, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
		return nil, nil, false
	}
	committed, err = os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v: run PACTO_UPDATE_GOLDEN=1 go test -run %s ./examples/demo", err, test)
	}
	return steady(b), steady(committed), true
}

// clockMoved is a digest, which moves with the demo's clock alone (a published bundle carries ends stamped from demoNow,
// so its digest changes every day) and is never read for what it says; a caller that compares a date reads it as one.
var clockMoved = regexp.MustCompile(`sha256(:|%3A)[0-9a-f]{64}`)

// steady is a fixture with what moves with the clock folded, so a committed fixture is compared only on the part that
// does not move: the one rule every committedFixture caller compares through (own-publish went stale a day after its
// regeneration, on the revision key's digest).
func steady(b []byte) []byte {
	return clockMoved.ReplaceAll(b, []byte("sha256:*"))
}

// ladderGatesOf is the served gates of every ladder step the board draws.
func ladderGatesOf(t *testing.T, board json.RawMessage, get func(string) json.RawMessage) map[string]any {
	t.Helper()
	var bd struct {
		Ladders []struct {
			Name     string                      `json:"name"`
			Segments []struct{ From, To string } `json:"segments"`
		} `json:"ladders"`
	}
	if err := json.Unmarshal(board, &bd); err != nil {
		t.Fatal(err)
	}
	out := map[string]any{}
	for _, l := range bd.Ladders {
		for _, seg := range l.Segments {
			o := l.Name + "/" + seg.From + ">" + seg.To
			out[o] = get("/api/facts?keys=ladder.checks&object=" + url.QueryEscape(o))
		}
	}
	return out
}

// evaluationOf is the part of a fixture that does not move with the clock:
// every step's state, Approve, refusal, counts and gate results.
func evaluationOf(t *testing.T, b []byte) string {
	t.Helper()
	var fx struct {
		Services map[string]struct {
			Steps struct {
				Steps []dashboard.StepEvaluation `json:"steps"`
			} `json:"steps"`
		} `json:"services"`
	}
	if err := json.Unmarshal(b, &fx); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	for _, svc := range fixtureServices {
		for _, s := range fx.Services[svc].Steps.Steps {
			fmt.Fprintf(&out, "%s/%s %s approve=%v %s %+v", svc, s.Environment, s.State, s.Approve, s.Refusal, s.Counts)
			for _, g := range s.Gates {
				fmt.Fprintf(&out, " %s:%s", g.Type, g.Result)
			}
			out.WriteString("\n")
		}
	}
	return out.String()
}

// TestSteadyFoldsOnlyTheClock holds the one comparison rule of committed fixtures: two fixtures a day apart (the digest of
// a bundle stamped from the clock) compare equal, and a fixture whose version or date differs does not.
func TestSteadyFoldsOnlyTheClock(t *testing.T) {
	a := []byte(`{"key":"svc%40sha256%3A5131d557ed805d96607e3ac31f87afc1f4434a8082ba97113285958922fb4817","digest":"sha256:5131d557ed805d96607e3ac31f87afc1f4434a8082ba97113285958922fb4817","version":"1.8.1","expires":"2027-12-30"}`)
	b := []byte(`{"key":"svc%40sha256%3Aaa7400bdb1e5810fa0c51bb58c140bb78d4146d66630ddc2b6d1bc66e8843a00","digest":"sha256:aa7400bdb1e5810fa0c51bb58c140bb78d4146d66630ddc2b6d1bc66e8843a00","version":"1.8.1","expires":"2027-12-30"}`)
	if !bytes.Equal(steady(a), steady(b)) {
		t.Fatalf("a day apart, the fixtures differ:\n%s\n%s", steady(a), steady(b))
	}
	for old, moved := range map[string]string{"1.8.1": "1.8.2", "2027-12-30": "2027-12-31"} {
		if c := bytes.Replace(b, []byte(old), []byte(moved), 1); bytes.Equal(steady(a), steady(c)) {
			t.Fatalf("steady folded %s", old)
		}
	}
}
