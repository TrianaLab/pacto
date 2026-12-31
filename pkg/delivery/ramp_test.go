package delivery

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
)

// rampStage is a Pacto-created guarded Stage of payments in env, upstream of
// nothing unless up is set, with n verified promotes, recording.
func rampStage(env, up string, n int) StageObject {
	s := StageObject{Metadata: ObjectMeta{Name: "payments-" + env, Namespace: "payments-" + env, UID: "uid-" + env, Labels: map[string]string{ManagedLabel: ManagedBy}},
		Spec:   StageSpec{Service: ServiceRef{Name: "payments"}, Environment: env, StartLevel: LevelAutonomous, Approval: ApprovalPolicy{Always: true}},
		Status: StageStatus{Level: LevelAutonomous, Pointer: "sha256:" + strings.Repeat(env[:1], 64), Conditions: []Condition{recordStoreReady()}}}
	if up != "" {
		s.Spec.Candidates.UpstreamStage = &StageRef{Name: "payments-" + up, Namespace: "payments-" + up}
	}
	for i := range n {
		s.Status.Stream.Concluded = append(s.Status.Stream.Concluded, promoted(fmt.Sprint(env, i), Succeeded, Verified, false))
	}
	return s
}

// rampStages is staging then production, each with 10 verified promotes.
func rampStages() []StageObject {
	return []StageObject{rampStage("production", "staging", 10), rampStage("staging", "", 10)}
}

// ownedByUID is the promoter's private state: the UIDs it recorded.
func ownedByUID(uids ...string) func(StageObject) bool {
	return func(s StageObject) bool { return slices.Contains(uids, s.Metadata.UID) }
}

var allOwned = ownedByUID("uid-staging", "uid-production")

func TestProposeRampEarned(t *testing.T) {
	running := bundle("payments", "2.4.2").Contract
	got := ProposeRamp(ServiceRef{Name: "payments"}, rampStages(), allOwned, nil, running, now)
	if len(got.Blockers) != 0 || got.Anchor != (StageRef{Name: "payments-staging", Namespace: "payments-staging"}) ||
		!slices.Equal(got.Stages, []string{"payments-staging/payments-staging"}) || got.Promotions != 10 {
		t.Fatalf("staging alone is lifted from the anchor: %+v", got)
	}
	if q := RampQuestion("payments", got); q != "Raise payments to automatic staging and approval-gated production (10 verified staging promotions, 0 rollbacks)?" {
		t.Fatalf("question %q", q)
	}
	// A three-rung ladder lifts dev and staging, sorted, and asks in ladder order.
	three := append(rampStages(), rampStage("dev", "", 10))
	three[1].Spec.Candidates.UpstreamStage = &StageRef{Name: "payments-dev", Namespace: "payments-dev"}
	got = ProposeRamp(ServiceRef{Name: "payments"}, three, ownedByUID("uid-dev", "uid-staging", "uid-production"), nil, running, now)
	if len(got.Blockers) != 0 || got.Anchor.Name != "payments-dev" || !slices.Equal(got.Stages, []string{"payments-dev/payments-dev", "payments-staging/payments-staging"}) ||
		!strings.Contains(RampQuestion("payments", got), "automatic dev, staging and approval-gated") {
		t.Fatalf("dev and staging are lifted: %+v", got)
	}
}

func TestProposeRampBlockers(t *testing.T) {
	failing := bundle("payments", "2.4.4").Contract
	failing.Readiness = failingReadiness()
	type input struct {
		stages  []StageObject
		owned   func(StageObject) bool
		running *contract.Contract
	}
	cases := []struct {
		name string
		edit func(*input)
		want string
	}{
		{"a Stage owned rejects", func(in *input) { in.owned = ownedByUID("uid-staging") }, BlockerHandWritten},
		{"a Stage that only carries the label", func(in *input) { in.stages[1].Metadata.UID = "uid-copied" }, BlockerHandWritten},
		{"no ownership known", func(in *input) { in.owned = nil }, BlockerHandWritten},
		{"observe", func(in *input) { in.stages[1].Status.Level = LevelObserve }, BlockerNotGuarded},
		{"production lifted already", func(in *input) { in.stages[0].Spec.Approval.Always = false }, BlockerNotGuarded},
		{"frozen", func(in *input) { in.stages[1].Status.Frozen, in.stages[1].Status.FrozenReason = true, "incident" }, BlockerIncident},
		{"a rollback in the window", func(in *input) {
			in.stages[1].Status.Stream.Concluded = append(in.stages[1].Status.Stream.Concluded, Concluded{UID: "rb", Type: TypeRollback, Outcome: Succeeded})
		}, BlockerIncident},
		{"a person's rollback in the window, with verified promotes after it", func(in *input) {
			c := &in.stages[1].Status.Stream
			c.Concluded = append(c.Concluded[:1], append([]Concluded{{UID: "rb", Type: TypeRollback, Outcome: Succeeded, Person: true}}, c.Concluded[1:]...)...)
		}, BlockerIncident},
		{"a person's freeze on production", func(in *input) {
			in.stages[0].Status.Stream.Concluded = append(in.stages[0].Status.Stream.Concluded, Concluded{UID: "fz", Type: TypeFreeze, Outcome: Succeeded, Person: true})
		}, BlockerIncident},
		{"too few promotes", func(in *input) { in.stages[1].Status.Stream.Concluded = in.stages[1].Status.Stream.Concluded[:3] }, BlockerNeedsVerified},
		{"no record store", func(in *input) { in.stages[0].Status.Conditions = nil }, BlockerNoRecordStore},
		{"readiness Unknown", func(in *input) { in.running = nil }, BlockerReadiness},
		{"readiness Fail", func(in *input) { in.running = failing }, BlockerReadiness},
		{"nothing left to lift", func(in *input) { in.stages[1].Spec.Approval.Always = false }, BlockerNothingToLift},
	}
	for _, c := range cases {
		in := input{stages: rampStages(), owned: allOwned, running: bundle("payments", "2.4.2").Contract}
		c.edit(&in)
		got := ProposeRamp(ServiceRef{Name: "payments"}, in.stages, in.owned, nil, in.running, now)
		if !slices.ContainsFunc(got.Blockers, func(b Blocker) bool { return b.Kind == c.want }) || got.Stages != nil || got.Promotions != 0 {
			t.Fatalf("%s: want a %s blocker and nothing lifted, got %+v", c.name, c.want, got)
		}
	}
	// A person's rollback before the last level change is outside the window.
	before := rampStages()
	before[1].Status.Stream.Concluded = append([]Concluded{{UID: "rb", Type: TypeRollback, Outcome: Succeeded, Person: true}, {UID: "lv", Type: TypeAutonomy, Outcome: Succeeded}}, before[1].Status.Stream.Concluded...)
	if got := ProposeRamp(ServiceRef{Name: "payments"}, before, allOwned, nil, bundle("payments", "2.4.2").Contract, now); len(got.Blockers) != 0 {
		t.Fatalf("a rollback before the level changed does not block: %+v", got.Blockers)
	}
	// MaxBlockers bounds the list.
	var many []StageObject
	for i := range MaxBlockers {
		many = append(many, rampStage(fmt.Sprint("e", i), "", 0))
	}
	if got := ProposeRamp(ServiceRef{Name: "payments"}, many, nil, nil, nil, now); len(got.Blockers) != MaxBlockers {
		t.Fatalf("blockers are capped at %d: %d", MaxBlockers, len(got.Blockers))
	}
}

// rampPlanInput is the promoter planning a ramp of payments on its anchor.
func rampPlanInput(stages []StageObject) PlanInput {
	prod := stages[0]
	return PlanInput{
		Spec: OperationSpec{Type: TypeAutonomyRamp, Stage: "payments-staging", Facet: FacetRamp,
			Params: Params{Stages: []string{"payments-staging/payments-staging"}}, Actor: Actor{User: "system:serviceaccount:pacto:pacto-delivery"}},
		Stage: stages[1].Spec, Status: stages[1].Status, Class: ClassController, Stages: stages, Owned: allOwned,
		From: rev(prod.Status.Pointer, c1, bundle("payments", "2.4.2")), Now: now, RequireOwnerTeam: true,
	}
}

func TestRampGateOnlyController(t *testing.T) {
	in := rampPlanInput(rampStages())
	in.Class = ClassHuman
	var p Plan
	rampGate(context.Background(), in, &p)
	if v := verdict(t, p, GateAutonomy); v.Result != Fail || v.Message != "only the promoter raises a service-wide raise" || p.Floor.Human {
		t.Fatalf("a person never raises a ramp: %+v", p)
	}
}

func TestRampGateStagesMustMatch(t *testing.T) {
	fails := func(name string, in PlanInput, want string) {
		t.Helper()
		p := PlanFor(context.Background(), in)
		if v := verdict(t, p, GateAutonomy); p.Predicted != PredictRejected || v.Result != Fail || !strings.Contains(v.Message, want) || p.Question != "" {
			t.Fatalf("%s: want a refusal naming %q, got %+v", name, want, p)
		}
	}
	in := rampPlanInput(rampStages())
	in.Spec.Params.Stages = []string{"payments-staging/payments-staging", "payments-production/payments-production"}
	fails("widened to production", in, "not the ones the operation names")
	in = rampPlanInput(rampStages())
	in.Spec.Params.Stages = nil
	fails("narrowed", in, "not the ones the operation names")
	in = rampPlanInput(rampStages())
	in.Spec.Stage = "payments-production"
	fails("raised off the anchor", in, "first Stage of payments, payments-staging, not payments-production")
	in = rampPlanInput(rampStages())
	in.StagesErr = errors.New("forbidden")
	fails("Stages unreadable", in, "the Stages cannot be listed: forbidden")
	in = rampPlanInput(rampStages())
	in.ProductionUnknown = "the delivery policy is unreadable"
	fails("policy unreadable", in, "cannot tell which Stages are production")
	in = rampPlanInput(rampStages())
	in.From.Digest = dC
	fails("readiness of another version", in, "not the contract running on the production Stage of payments")
	in = rampPlanInput(rampStages())
	in.Stages[1].Status.Stream.Concluded = append(in.Stages[1].Status.Stream.Concluded, Concluded{UID: "rb", Type: TypeRollback, Outcome: Succeeded})
	fails("a rollback after the raise", in, "has not earned a service-wide raise (a ")
	in = rampPlanInput(rampStages())
	in.ProductionEnvironments = []string{"staging"}
	fails("staging became production", in, "below production still asks a person for every promote")
}

func TestRampGatePassRoutesToServiceTeam(t *testing.T) {
	p := PlanFor(context.Background(), rampPlanInput(rampStages()))
	v := verdict(t, p, GateAutonomy)
	if p.Predicted != PredictHeld || v.Result != Pass || !p.Floor.Human || p.Floor.Decision != Approve ||
		!slices.Equal(p.Floor.Owners, []string{"team-payments"}) ||
		p.Question != "Raise payments to automatic staging and approval-gated production (10 verified staging promotions, 0 rollbacks)? Asked of: team-payments" {
		t.Fatalf("a person of the service team approves the ramp: %+v", p)
	}
	if v.Citation["stages"] != "payments-staging/payments-staging" {
		t.Fatalf("the verdict cites the Stages: %+v", v)
	}
}

// TestRampGatePassesAgainAfterTheApply: the promoter lifts the listed
// Stages before it writes the conclusion, so a recheck that runs again on
// Stages it already lifted still passes, rather than finding nothing to lift
// and rejecting a raise that already took effect.
func TestRampGatePassesAgainAfterTheApply(t *testing.T) {
	stages := rampStages()
	stages[1].Spec.Approval.Always = false
	in := rampPlanInput(stages)
	in.Stage = stages[1].Spec
	if v := verdict(t, PlanFor(context.Background(), in), GateAutonomy); v.Result != Pass {
		t.Fatalf("an already lifted listed Stage passes again: %+v", v)
	}
	if stages[1].Spec.Approval.Always {
		t.Fatal("the input Stages are not edited")
	}
}

// TestRampGateReadsTheStageThePolicyNames: AssemblePlanInput reads no policy,
// so it describes the chain end (dr); the policy names live production, and
// the gate reads live's running contract through Candidates instead of
// refusing the raise.
func TestRampGateReadsTheStageThePolicyNames(t *testing.T) {
	stages := []StageObject{rampStage("dr", "live", 10), rampStage("staging", "", 10), rampStage("live", "staging", 10)}
	in := rampPlanInput(stages)
	in.Owned, in.ProductionEnvironments = ownedByUID("uid-dr", "uid-staging", "uid-live"), []string{"live"}
	live := stages[2].Status.Pointer
	in.Candidates = func(_ context.Context, s StageObject, digest string) Revision {
		r := rev(digest, c1, bundle("payments", "2.4.2"))
		r.Bundle.Contract.Readiness = passingReadiness()
		if s.Metadata.Name != "payments-live" || digest != live {
			r.Bundle = nil
		}
		return r
	}
	in.From = rev(stages[0].Status.Pointer, c1, bundle("payments", "2.4.2"))
	p := PlanFor(context.Background(), in)
	if v := verdict(t, p, GateAutonomy); v.Result != Pass {
		t.Fatalf("the policy's production Stage is the one read: %+v", p)
	}
}

func TestRampQuestion(t *testing.T) {
	if got := RampQuestion("payments", RampProposal{}); got != "Raise payments to automatic  and approval-gated production (0 verified promotions, 0 rollbacks)?" {
		t.Fatalf("empty proposal question %q", got)
	}
}

// TestRampIsNotRefusedLevelMoved: a ramp's empty from never meets the
// LevelMoved refusal, which only the level facet has.
func TestRampIsNotRefusedLevelMoved(t *testing.T) {
	p := PlanFor(context.Background(), rampPlanInput(rampStages()))
	if len(p.Conflicts) != 0 || !slices.ContainsFunc(p.Verdicts, func(v Verdict) bool { return v.Gate == GateAutonomy }) {
		t.Fatalf("the ramp reaches rampGate: %+v", p)
	}
}

func TestRampMayRaiseOnlyController(t *testing.T) {
	for _, class := range []ActorClass{ClassAgent, ClassHuman, ClassBreakGlass} {
		in := rampPlanInput(rampStages())
		in.Class = class
		p := PlanFor(context.Background(), in)
		if p.Predicted != PredictRejected || len(p.Conflicts) != 1 || !strings.HasPrefix(p.Conflicts[0], "NotPermitted: ") {
			t.Fatalf("%s may not raise a ramp: %+v", class, p)
		}
	}
	if !MayRaise(TypeAutonomyRamp, ClassController, false) || MayRaise(TypeAutonomyRamp, ClassController, true) {
		t.Fatal("only the promoter, never witnessed")
	}
	if ty, _ := TypeByID(TypeAutonomyRamp); ty.Facet != FacetRamp || !slices.Equal(ty.PreGates, []string{GateAutonomy}) {
		t.Fatalf("type %+v", ty)
	}
}

func TestAssemblePlanInputRamp(t *testing.T) {
	stages := rampStages()
	src := &rampSources{echoSources{fakeSources{stages: stages}}}
	spec := rampPlanInput(stages).Spec
	in, err := AssemblePlanInput(context.Background(), src, spec, stages[1], ClassController, now, false)
	if err != nil || len(in.Stages) != 2 || in.From.Digest != stages[0].Status.Pointer || in.From.Err != "described" || in.Candidates == nil {
		t.Fatalf("a ramp reads every Stage and production's running revision: %+v %v", in, err)
	}
	// No production Stage running anything reads no revision.
	stages[0].Status.Pointer = ""
	if in, _ := AssemblePlanInput(context.Background(), &rampSources{echoSources{fakeSources{stages: stages}}}, spec, stages[1], ClassController, now, false); in.From.Digest != "" {
		t.Fatalf("nothing runs in production: %+v", in.From)
	}
}

type rampSources struct{ echoSources }

func (rampSources) Describe(_ context.Context, _ StageObject, digest string) Revision {
	return Revision{Digest: digest, Err: "described"}
}

// TestRampRecordRoundTrips: a ramp record carries params.stages through
// signing and opening.
func TestRampRecordRoundTrips(t *testing.T) {
	in := recordInput()
	in.Operation.Spec = OperationSpec{Type: TypeAutonomyRamp, Stage: "payments-prod", Facet: FacetRamp,
		Params: Params{Stages: []string{"billing/payments-staging"}}, Actor: Actor{User: "system:serviceaccount:pacto:pacto-delivery"}}
	in.Operation.Status.Verification, in.Operation.Status.Pointer = "", PointerChange{}
	b, id, err := SignRecord(t.Context(), plainSigner{}, NewOperationRecord(in))
	if err != nil {
		t.Fatal(err)
	}
	got, gotID, err := OpenRecord(b, accept)
	if err != nil || gotID != id || !slices.Equal(got.Predicate.Intent.Params.Stages, []string{"billing/payments-staging"}) ||
		got.Predicate.Type.ID != TypeAutonomyRamp || got.Predicate.Outcome.Level != (LevelChange{}) {
		t.Fatalf("ramp record %+v %v", got.Predicate, err)
	}
}

// TestRecordsAroundRampStillVerify: the anchor stream's other records carry
// no stages, so they sign and open byte for byte as before the ramp.
func TestRecordsAroundRampStillVerify(t *testing.T) {
	before := recordInput()
	after := recordInput()
	after.Chain.Seq = 44
	for _, in := range []RecordInput{before, after} {
		b, id, err := SignRecord(t.Context(), plainSigner{}, NewOperationRecord(in))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "stages") {
			t.Fatal("a record without a ramp names no stages")
		}
		if _, gotID, err := OpenRecord(b, accept); err != nil || gotID != id {
			t.Fatalf("record around the ramp: %v", err)
		}
	}
}

// TestRampProductionStage: a lone Stage is not production, an upstream
// outside the service's Stages ends the walk, and a development Stage that
// ends the local chain is not production.
func TestRampProductionStage(t *testing.T) {
	svc := ServiceRef{Name: "payments"}
	if got := RampProductionStage(svc, []StageObject{rampStage("staging", "", 1)}, nil); got != nil {
		t.Fatalf("a lone staging Stage is not production: %+v", got)
	}
	stages := append(rampStages(), rampStage("qa", "elsewhere", 1))
	stages[2].Spec.Service = ServiceRef{Name: "payments", Domain: "other"}
	stages = append(stages, rampStage("dev", "elsewhere", 1))
	if got := ladderOrder(svc, stages); len(got) != 3 || got[0].Metadata.Name != "payments-dev" || got[2].Metadata.Name != "payments-production" {
		t.Fatalf("ladder %+v", got)
	}
	// dev follows an unknown upstream and nothing follows it, but a
	// development Stage never ends a chain as production.
	if got := RampProductionStage(svc, stages, nil); got == nil || got.Metadata.Name != "payments-production" {
		t.Fatalf("production, not dev: %+v", got)
	}
}
