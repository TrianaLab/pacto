package delivery

import (
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// allowed is a review that lets its subject update the workload.
var allowed = WorkloadAccess{Resource: "deployments", Name: "payments", Namespace: "payments", Allowed: true, Source: AccessBySubjectReview}

// eligible is ApprovalRefusal as a yes or no and the reason.
func eligible(spec OperationSpec, st OperationStatus, uid string, a ApprovalSpec, created time.Time, p ClassPolicy, freshness time.Duration, access WorkloadAccess) (bool, string) {
	_, why := ApprovalRefusal(spec, st, uid, a, created, p, freshness, access)
	return why == "", why
}

// TestApprovalEligible: every reason the promoter passes an Approval over,
// each named, and the one it counts.
func TestApprovalEligible(t *testing.T) {
	at := time.Unix(1_000_000, 0)
	policy := ClassPolicy{ControllerUser: "system:serviceaccount:d:promoter", AgentGroups: []string{"pacto:agents"}, TeamNarrowing: true}
	spec := OperationSpec{IntentDigest: "sha256:i", Actor: Actor{User: "bot"}, OnBehalfOf: &Principal{User: "carol"}}
	held := OperationStatus{Phase: PhaseHeld, Times: Times{Held: at.Add(-time.Minute).UTC().Format(time.RFC3339)},
		Plan: &Plan{Floor: Floor{Human: true, Decision: Approve, Owners: []string{"team-checkout"}}}}
	good := ApprovalSpec{OperationUID: "u1", IntentDigest: "sha256:i", Decision: Approve, By: "alice",
		Groups: []string{"team-checkout"}, AuthTime: "999990"}
	shipped := held
	shipped.Applied = true
	unknownFloor := held
	unknownFloor.Plan = &Plan{Floor: Floor{Human: true, Decision: AcceptUnknown, Owners: []string{"team-checkout"}}}
	running := held
	running.Phase = PhaseRunning
	with := func(f func(*ApprovalSpec)) ApprovalSpec { a := good; f(&a); return a }
	for _, c := range []struct {
		name    string
		st      OperationStatus
		a       ApprovalSpec
		created time.Time
		why     string
	}{
		{"counts", held, good, at, ""},
		{"accept on an unknown floor", unknownFloor, with(func(a *ApprovalSpec) { a.Decision = AcceptUnknown }), at, ""},
		{"accept after it shipped", shipped, with(func(a *ApprovalSpec) { a.Decision = AcceptUnknown }), at, ""},
		{"not held", running, good, at, "not waiting"},
		{"another operation", held, with(func(a *ApprovalSpec) { a.OperationUID = "u2" }), at, "another operation"},
		{"an older intent", held, with(func(a *ApprovalSpec) { a.IntentDigest = "sha256:old" }), at, "older intent"},
		{"no decision", held, with(func(a *ApprovalSpec) { a.Decision = "maybe" }), at, `"maybe" is not a decision`},
		{"approve after it shipped", shipped, good, at, "already shipped"},
		{"accept where an approval is needed", held, with(func(a *ApprovalSpec) { a.Decision = AcceptUnknown }), at, "needs an approval"},
		{"the actor", held, with(func(a *ApprovalSpec) { a.By = "bot" }), at, "bot asked for this change"},
		{"whoever the actor acts for", held, with(func(a *ApprovalSpec) { a.By = "carol" }), at, "carol asked for this change"},
		{"an agent", held, with(func(a *ApprovalSpec) { a.Groups = append(a.Groups, "pacto:agents") }), at, "agents cannot approve: alice is in an agent group"},
		{"another team", held, with(func(a *ApprovalSpec) { a.Groups = []string{"team-ledger"} }), at, "not in a team this question is asked of (team-checkout)"},
		{"before the hold", held, good, at.Add(-2 * time.Minute), "before the question was last asked"},
		{"a stale login", held, with(func(a *ApprovalSpec) { a.AuthTime = "990000" }), at, "login was not within 15m0s"},
		{"no login time", held, with(func(a *ApprovalSpec) { a.AuthTime = "nope" }), at, "sign in again"},
		{"a login from the future", held, with(func(a *ApprovalSpec) { a.AuthTime = at.Add(time.Hour).Format(time.RFC3339) }), at, "sign in again"},
	} {
		ok, why := eligible(spec, c.st, "u1", c.a, c.created, policy, 15*time.Minute, allowed)
		if ok != (c.why == "") || !strings.Contains(why, c.why) || ok && why != "" {
			t.Errorf("%s: got %v %q, want %q", c.name, ok, why, c.why)
		}
	}
	if ok, _ := eligible(spec, OperationStatus{Phase: PhaseHeld}, "u1", good, at, policy, 15*time.Minute, allowed); !ok {
		t.Error("a held operation with no plan asks no team in particular")
	}
	if code, _ := ApprovalRefusal(spec, held, "u1", with(func(a *ApprovalSpec) { a.Groups = []string{"team-ledger"} }), at, policy, 15*time.Minute, allowed); code != "NotYourTeam" {
		t.Errorf("a refusal carries its code: %q", code)
	}
	// With login freshness off, no login is too old and none is needed.
	for _, auth := range []string{"990000", ""} {
		if ok, why := eligible(spec, held, "u1", with(func(a *ApprovalSpec) { a.AuthTime = auth }), at, policy, 0, allowed); !ok {
			t.Errorf("freshness off, login %q: %q", auth, why)
		}
	}
	policy.RequireOwnerTeam = true
	if ok, why := eligible(spec, OperationStatus{Phase: PhaseHeld}, "u1", good, at, policy, 15*time.Minute, allowed); ok || !strings.Contains(why, "only break-glass can override") {
		t.Errorf("with an owner team required, an ownerless question has nobody to answer it: %v %q", ok, why)
	}
}

func TestSetCondition(t *testing.T) {
	ready := Condition{Type: "Ready", Status: "True", Reason: "Ready", ObservedGeneration: 1}
	other := Condition{Type: "Other", Status: "True"}
	conds, changed := SetCondition([]Condition{other}, ready, t0)
	if !changed || len(conds) != 2 || conds[1].LastTransitionTime != "2026-10-20T10:00:00Z" {
		t.Fatalf("added: %v %+v", changed, conds)
	}
	if again, changed := SetCondition(conds, ready, t1); changed || again[1].LastTransitionTime != "2026-10-20T10:00:00Z" {
		t.Fatalf("the same condition is no change: %v %+v", changed, again)
	}
	moved := ready
	moved.Message, moved.ObservedGeneration = "now with a message", 2
	same, changed := SetCondition(conds, moved, t1)
	if !changed || same[1].LastTransitionTime != "2026-10-20T10:00:00Z" || same[1].ObservedGeneration != 2 {
		t.Fatalf("a new message keeps the transition time: %v %+v", changed, same)
	}
	flipped, changed := SetCondition(conds, Condition{Type: "Ready", Status: "False", Reason: "X"}, t1)
	if !changed || flipped[1].LastTransitionTime != "2026-10-20T10:10:00Z" || flipped[0] != other {
		t.Fatalf("a new status is a transition: %v %+v", changed, flipped)
	}
	if conds[1].Status != "True" {
		t.Fatal("SetCondition edited its input")
	}
}

func TestDecisionFreshnessFor(t *testing.T) {
	for in, want := range map[string]time.Duration{"": 0, "0s": 0, "15m0s": 10 * time.Minute, "6m": 4 * time.Minute, "nonsense": 0, "-1m": 0} {
		if got := DecisionFreshnessFor(in); got != want {
			t.Errorf("%q: %s, want %s", in, got, want)
		}
	}
	if PublishedFreshness("6m") != 6*time.Minute || PublishedFreshness("") != 0 {
		t.Error("PublishedFreshness")
	}
}

// TestApplyEffectsOffersOnlyPublishedPromotes: a promote that passed the
// published gate here and verified is offered to a downstream Stage. One a
// person accepted on an unknown published verdict is not, and nothing but a
// promote is.
func TestApplyEffectsOffersOnlyPublishedPromotes(t *testing.T) {
	published := func(typ, to string, r Result) (OperationSpec, OperationStatus) {
		return OperationSpec{Type: typ, Params: Params{From: dA, To: to}},
			OperationStatus{Verdicts: []Verdict{{Gate: GatePublished, Phase: "pre", Result: r}, {Gate: GateDiff, Phase: "pre", Result: Pass}}}
	}
	s := StageStatus{}
	verified := Conclusion{Outcome: Succeeded, Verification: Verified}
	for _, c := range []struct {
		typ, to string
		r       Result
	}{{TypePromote, dB, Pass}, {TypePromote, dC, Unknown}, {TypeOverride, dC, Pass}} {
		spec, st := published(c.typ, c.to, c.r)
		ApplyEffects(&s, "op", "uid", spec, st, verified)
	}
	if len(s.Offered) != 1 || s.Offered[0] != dB || len(s.Verified) != 2 {
		t.Fatalf("offered %v verified %v", s.Offered, s.Verified)
	}
}

// TestApplyEffects: what each conclusion leaves on the Stage.
func TestApplyEffects(t *testing.T) {
	type in struct {
		typ     string
		class   ActorClass
		applied bool
		before  string
		c       Conclusion
		s       StageStatus
	}
	for name, c := range map[string]struct {
		in   in
		want func(StageStatus) bool
	}{
		"a person's rollback holds auto": {in{typ: TypeRollback, class: ClassHuman, applied: true, c: Conclusion{Outcome: Succeeded}},
			func(s StageStatus) bool { return s.AutoHold }},
		"a person's promote releases it": {in{typ: TypePromote, class: ClassHuman, applied: true, c: Conclusion{Outcome: Succeeded}, s: StageStatus{AutoHold: true}},
			func(s StageStatus) bool { return !s.AutoHold }},
		"unfreeze": {in{typ: TypeUnfreeze, c: Conclusion{Outcome: Succeeded}, s: StageStatus{Frozen: true, FrozenReason: "x", AutoHold: true}},
			func(s StageStatus) bool { return !s.Frozen && s.FrozenReason == "" && !s.AutoHold }},
		"acknowledge": {in{typ: TypeAcknowledge, c: Conclusion{Outcome: Succeeded}, s: StageStatus{UpstreamAcknowledged: []string{"sha256:old"}}},
			func(s StageStatus) bool {
				return strings.Join(s.UpstreamAcknowledged, ",") == "sha256:old,sha256:rec" && !s.Frozen
			}},
		"freeze": {in{typ: TypeFreeze, c: Conclusion{Outcome: Succeeded}},
			func(s StageStatus) bool { return s.Frozen && s.FrozenReason == "op: frozen: because" }},
		"freeze keeps an earlier reason": {in{typ: TypeFreeze, c: Conclusion{Outcome: Succeeded}, s: StageStatus{Frozen: true, FrozenReason: "re-check"}},
			func(s StageStatus) bool { return s.FrozenReason == "re-check" }},
		"a refused automatic rollback freezes": {in{typ: TypeRollback, class: ClassController, c: Conclusion{Outcome: Rejected, Reason: "PointerMoved: x"}},
			func(s StageStatus) bool {
				return s.Frozen && s.FrozenReason == "op: the automatic rollback was refused: PointerMoved: x"
			}},
		"a failed rollback freezes": {in{typ: TypeRollback, class: ClassHuman, c: Conclusion{Outcome: Failed, Reason: "VerifyFailed: x"}, s: StageStatus{Verified: []string{dB}}},
			func(s StageStatus) bool {
				return s.Frozen && strings.Contains(s.FrozenReason, "failed: VerifyFailed") && len(s.Verified) == 0 && s.FailedDigests[0] == dB
			}},
		"a failed first version freezes": {in{typ: TypePromote, c: Conclusion{Outcome: Failed}},
			func(s StageStatus) bool {
				return s.Frozen && strings.Contains(s.FrozenReason, "nothing to roll back to")
			}},
		"a failed promote over a failed version freezes": {in{typ: TypePromote, before: dA, c: Conclusion{Outcome: Failed}, s: StageStatus{FailedDigests: []string{dA}}},
			func(s StageStatus) bool { return s.Frozen && strings.Contains(s.FrozenReason, "nothing safe") }},
		"a failed promote is rolled back once": {in{typ: TypePromote, before: dA, c: Conclusion{Outcome: Failed}},
			func(s StageStatus) bool { return !s.Frozen && len(s.RolledBack) == 1 && s.RolledBack[0] == "uid" }},
		"a conclusion that freezes": {in{typ: TypePromote, c: Conclusion{Outcome: Errored, Reason: "ExecutionDeadline: x", Freeze: true}},
			func(s StageStatus) bool { return s.FrozenReason == "op: ExecutionDeadline: x" }},
	} {
		s := c.in.s
		spec := OperationSpec{Type: c.in.typ, Reason: "because", Params: Params{From: c.in.before, To: dB, Record: "sha256:rec"}}
		st := OperationStatus{ActorClass: c.in.class, Applied: c.in.applied, Pointer: PointerChange{Before: c.in.before, After: dB}}
		ApplyEffects(&s, "op", "uid", spec, st, c.in.c)
		if !c.want(s) {
			t.Errorf("%s: %+v", name, s)
		}
	}
}

func TestTeamsWaiting(t *testing.T) {
	p := ClassPolicy{TeamGroupPrefix: "acme:", TeamNarrowing: true}
	owners := []string{"checkout", "orders"}
	plan := &Plan{Floor: Floor{Owners: owners}}
	got := AnsweredTeams(p, plan, ApprovalSpec{Groups: []string{"acme:checkout", "checkout"}}, nil)
	if strings.Join(got, ",") != "checkout" || strings.Join(TeamsWaiting(owners, got), ",") != "orders" {
		t.Fatalf("answered %v, waiting %v", got, TeamsWaiting(owners, got))
	}
	if got = AnsweredTeams(p, plan, ApprovalSpec{Groups: []string{"acme:checkout", "acme:orders"}}, got); len(TeamsWaiting(owners, got)) != 0 {
		t.Fatalf("every team answered: %v", got)
	}
}

// TestAdmitPrincipal: an agent names a person other than itself, never a
// service account or the promoter; nobody else needs a principal.
func TestAdmitPrincipal(t *testing.T) {
	policy := ClassPolicy{ControllerUser: "system:serviceaccount:d:promoter"}
	as := func(on *Principal) OperationSpec { return OperationSpec{Actor: Actor{User: "bot"}, OnBehalfOf: on} }
	for _, c := range []struct {
		name  string
		spec  OperationSpec
		class ActorClass
		want  string
	}{
		{"agent no principal", as(nil), ClassAgent, "NoPrincipal:"},
		{"agent empty user", as(&Principal{}), ClassAgent, "NoPrincipal:"},
		{"agent self", as(&Principal{User: "bot"}), ClassAgent, "SelfPrincipal:"},
		{"agent names a service account", as(&Principal{User: "system:serviceaccount:a:b"}), ClassAgent, "NotAPerson:"},
		{"agent names the controller", as(&Principal{User: policy.ControllerUser}), ClassAgent, "NotAPerson:"},
		{"agent with person", as(&Principal{User: "dana"}), ClassAgent, ""},
		{"agent blank user", as(&Principal{User: "  "}), ClassAgent, "NoPrincipal:"},
		{"agent names a placeholder", as(&Principal{User: "<ask the person>"}), ClassAgent, "NoPrincipal:"},
		{"agent names an angle placeholder", as(&Principal{User: "<their username>"}), ClassAgent, "NoPrincipal:"},
		{"agent self in another case", as(&Principal{User: " BOT"}), ClassAgent, "SelfPrincipal:"},
		{"agent names a system user", as(&Principal{User: "system:kube-scheduler"}), ClassAgent, "NotAPerson:"},
		{"agent names anonymous", as(&Principal{User: " system:anonymous"}), ClassAgent, "NotAPerson:"},
		{"agent padded service account", as(&Principal{User: " system:serviceaccount:a:b"}), ClassAgent, "NotAPerson:"},
		{"human none", as(nil), ClassHuman, ""},
		{"controller none", as(nil), ClassController, ""},
		{"break-glass none", as(nil), ClassBreakGlass, ""},
	} {
		if code, why := AdmitPrincipal(c.spec, c.class, policy); string(code) != strings.TrimSuffix(c.want, ":") || (code == "") != (why.String() == "") {
			got := string(code) + ": " + why.String()
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

// TestApproverMayRefusesAgentOpWithoutPrincipal: an agent operation admitted
// before principals were required has nobody who may approve it.
func TestApproverMayRefusesAgentOpWithoutPrincipal(t *testing.T) {
	at := time.Unix(1_000_000, 0)
	spec := OperationSpec{IntentDigest: "sha256:i", Actor: Actor{User: "bot"}}
	st := OperationStatus{Phase: PhaseHeld, ActorClass: ClassAgent}
	a := ApprovalSpec{OperationUID: "u1", IntentDigest: "sha256:i", Decision: Approve, By: "alice"}
	if code, why := ApprovalRefusal(spec, st, "u1", a, at, ClassPolicy{}, 0, allowed); code != "NoPrincipal" || !strings.Contains(why, "onBehalfOf") {
		t.Errorf("got %q %q", code, why)
	}
	st.ActorClass = ClassHuman
	if code, why := ApprovalRefusal(spec, st, "u1", a, at, ClassPolicy{}, 0, allowed); code != "" {
		t.Errorf("a person's change needs no principal: %q %q", code, why)
	}
}

// TestNamedPersonMayNotApproveUnderAnotherSpelling: the asserted name is
// text, so a change in case or padding does not let the named person decide.
func TestNamedPersonMayNotApproveUnderAnotherSpelling(t *testing.T) {
	at := time.Unix(1_000_000, 0)
	spec := OperationSpec{IntentDigest: "sha256:i", Actor: Actor{User: "bot"}, OnBehalfOf: &Principal{User: " Dana@Example.com"}}
	st := OperationStatus{Phase: PhaseHeld, ActorClass: ClassAgent}
	a := ApprovalSpec{OperationUID: "u1", IntentDigest: "sha256:i", Decision: Approve, By: "dana@example.com"}
	if code, _ := ApprovalRefusal(spec, st, "u1", a, at, ClassPolicy{}, 0, allowed); code != "OwnChange" {
		t.Errorf("got %q, want OwnChange", code)
	}
}

func TestSamePersonNeverMatchesNobody(t *testing.T) {
	if samePerson("", "") || samePerson(" ", "") || !samePerson("Dana ", "dana") {
		t.Error("an empty name matches no one; case and padding do not count")
	}
}

// TestAnsweredTeamsOneApprovalWithoutNarrowing: with narrowing off one
// approval answers every owner team.
func TestAnsweredTeamsOneApprovalWithoutNarrowing(t *testing.T) {
	owners := []string{"orders", "checkout"}
	got := AnsweredTeams(ClassPolicy{}, &Plan{Floor: Floor{Owners: owners}}, ApprovalSpec{Groups: []string{"devs"}}, nil)
	if len(got) != 2 || len(TeamsWaiting(owners, got)) != 0 {
		t.Fatalf("answered %v, waiting %v", got, TeamsWaiting(owners, got))
	}
}

// TestApprovalNarrowingStillRefusesOtherTeams: with narrowing on, a person
// outside the owner teams is refused.
func TestApprovalNarrowingStillRefusesOtherTeams(t *testing.T) {
	at := time.Unix(1_000_000, 0)
	spec := OperationSpec{IntentDigest: "sha256:i", Actor: Actor{User: "bob"}}
	held := OperationStatus{Phase: PhaseHeld, Plan: &Plan{Floor: Floor{Human: true, Decision: Approve, Owners: []string{"checkout"}}}}
	a := ApprovalSpec{OperationUID: "u1", IntentDigest: "sha256:i", Decision: Approve, By: "alice", Groups: []string{"ledger"}}
	if code, _ := ApprovalRefusal(spec, held, "u1", a, at, ClassPolicy{TeamNarrowing: true}, 0, allowed); code != "NotYourTeam" {
		t.Fatalf("narrowing on: %q", code)
	}
	if code, why := ApprovalRefusal(spec, held, "u1", a, at, ClassPolicy{}, 0, allowed); code != "" {
		t.Fatalf("narrowing off: %q %q", code, why)
	}
}

func accessCase() (OperationSpec, OperationStatus, ApprovalSpec, time.Time) {
	at := time.Unix(1_000_000, 0)
	spec := OperationSpec{IntentDigest: "sha256:i", Actor: Actor{User: "bob"}}
	held := OperationStatus{Phase: PhaseHeld, Plan: &Plan{Floor: Floor{Human: true, Decision: Approve, Owners: []string{"payments"}}}}
	a := ApprovalSpec{OperationUID: "u1", IntentDigest: "sha256:i", Decision: Approve, By: "dana@example.com"}
	return spec, held, a, at
}

// TestApprovalNeedsWorkloadAccess: an approval counts only from a person who
// may update the workload.
func TestApprovalNeedsWorkloadAccess(t *testing.T) {
	spec, held, a, at := accessCase()
	if code, why := ApprovalRefusal(spec, held, "u1", a, at, ClassPolicy{}, 0, allowed); code != "" {
		t.Fatalf("allowed: %q %q", code, why)
	}
	denied := allowed
	denied.Allowed = false
	code, why := ApprovalRefusal(spec, held, "u1", a, at, ClassPolicy{}, 0, denied)
	if code != "CannotUpdateWorkload" || !strings.HasPrefix(why, "dana@example.com cannot update deployments/payments in payments") {
		t.Fatalf("denied: %q %q", code, why)
	}
}

// TestApprovalUnverifiedNeverCounts: a review nobody could ask never says yes.
func TestApprovalUnverifiedNeverCounts(t *testing.T) {
	spec, held, a, at := accessCase()
	failed := allowed
	failed.Unverified = "the review timed out"
	code, why := ApprovalRefusal(spec, held, "u1", a, at, ClassPolicy{}, 0, failed)
	if code != "ApproverUnverified" || !strings.Contains(why, "could not ask whether dana@example.com may update deployments/payments in payments: the review timed out") {
		t.Fatalf("%q %q", code, why)
	}
}

// TestApprovalUnknownKindUnverified: a workload kind with no resource is
// unverified.
func TestApprovalUnknownKindUnverified(t *testing.T) {
	spec, held, a, at := accessCase()
	access, group := AccessFor(StageSpec{Workload: &WorkloadRef{Kind: "Rollout", Name: "payments"}}, "payments")
	if group != "" || access.Allowed {
		t.Fatalf("%q %+v", group, access)
	}
	if code, _ := ApprovalRefusal(spec, held, "u1", a, at, ClassPolicy{}, 0, access); code != "ApproverUnverified" {
		t.Fatalf("%q", code)
	}
}

// TestApprovalAgentRefusedWhateverAccess: agents never approve, whatever
// their RBAC, and the refusal names how they were classified.
func TestApprovalAgentRefusedWhateverAccess(t *testing.T) {
	spec, held, a, at := accessCase()
	for user, want := range map[string]string{
		"system:serviceaccount:ci:ci-bot":  "a service account",
		"system:kube-scheduler":            "a system user",
		"system:serviceaccount:d:promoter": "the promoter",
	} {
		a.By, a.Groups = user, []string{"pacto:break-glass"}
		p := ClassPolicy{ControllerUser: "system:serviceaccount:d:promoter", BreakGlassGroups: []string{"pacto:break-glass"}}
		code, why := ApprovalRefusal(spec, held, "u1", a, at, p, 0, allowed)
		if code != "AgentsMayNotApprove" || !strings.HasPrefix(why, "agents cannot approve: "+user+" is "+want) {
			t.Errorf("%s: %q %q", user, code, why)
		}
	}
	a.By, a.Groups = "ops@example.com", nil
	if _, why := ApprovalRefusal(spec, held, "u1", a, at, ClassPolicy{HumanGroups: []string{"staff"}}, 0, allowed); !strings.HasSuffix(why, "outside the human groups") {
		t.Errorf("unenrolled: %q", why)
	}
}

// TestApprovalOwnChangeBeforeAccess: the asker is refused for asking, so
// they never learn about their access first.
func TestApprovalOwnChangeBeforeAccess(t *testing.T) {
	spec, held, a, at := accessCase()
	a.By = "bob"
	if code, _ := ApprovalRefusal(spec, held, "u1", a, at, ClassPolicy{}, 0, WorkloadAccess{}); code != "OwnChange" {
		t.Fatalf("%q", code)
	}
}

// TestApprovalRefusalAsksOnlyWhatCouldCount: an approval refused by a check
// that needs no review costs none; one that passes them is asked once and
// judged on the answer.
func TestApprovalRefusalAsksOnlyWhatCouldCount(t *testing.T) {
	spec, held, a, at := accessCase()
	asked := 0
	ask := func() WorkloadAccess { asked++; return allowed }
	own := a
	own.By = "bob"
	other := a
	other.Groups = []string{"ledger"}
	for _, c := range []struct {
		a    ApprovalSpec
		p    ClassPolicy
		code refusal.Code
	}{{own, ClassPolicy{}, "OwnChange"}, {other, ClassPolicy{TeamNarrowing: true}, "NotYourTeam"}} {
		if code, _, access := ApprovalRefusalAsking(spec, held, "u1", c.a, at, c.p, 0, ask); code != c.code || access != (WorkloadAccess{}) {
			t.Fatalf("%q %+v", code, access)
		}
	}
	if asked != 0 {
		t.Fatalf("asked %d reviews for approvals that cannot count", asked)
	}
	if code, _, access := ApprovalRefusalAsking(spec, held, "u1", a, at, ClassPolicy{}, 0, ask); code != "" || access != allowed || asked != 1 {
		t.Fatalf("%q %+v %d", code, access, asked)
	}
	denied := allowed
	denied.Allowed = false
	if code, _, _ := ApprovalRefusalAsking(spec, held, "u1", a, at, ClassPolicy{}, 0, func() WorkloadAccess { return denied }); code != "CannotUpdateWorkload" {
		t.Fatalf("%q", code)
	}
}

// TestDecisionRefusalCodesAreCatalog: every reason the promoter passes a
// decision over answers its catalog code.
func TestDecisionRefusalCodesAreCatalog(t *testing.T) {
	spec, held, a, at := accessCase()
	with := func(f func(*OperationSpec, *OperationStatus, *ApprovalSpec, *ClassPolicy, *time.Duration, *WorkloadAccess)) (OperationSpec, OperationStatus, ApprovalSpec, ClassPolicy, time.Duration, WorkloadAccess) {
		s, st, ap, p, fresh, acc := spec, held, a, ClassPolicy{}, time.Duration(0), allowed
		plan := *held.Plan
		st.Plan = &plan
		f(&s, &st, &ap, &p, &fresh, &acc)
		return s, st, ap, p, fresh, acc
	}
	type edit = func(*OperationSpec, *OperationStatus, *ApprovalSpec, *ClassPolicy, *time.Duration, *WorkloadAccess)
	for want, f := range map[refusal.Code]edit{
		refusal.NotHeld: func(_ *OperationSpec, st *OperationStatus, _ *ApprovalSpec, _ *ClassPolicy, _ *time.Duration, _ *WorkloadAccess) {
			st.Phase = ""
		},
		refusal.OtherIntent: func(_ *OperationSpec, _ *OperationStatus, ap *ApprovalSpec, _ *ClassPolicy, _ *time.Duration, _ *WorkloadAccess) {
			ap.OperationUID = "u2"
		},
		refusal.NotADecision: func(_ *OperationSpec, _ *OperationStatus, ap *ApprovalSpec, _ *ClassPolicy, _ *time.Duration, _ *WorkloadAccess) {
			ap.Decision = "maybe"
		},
		refusal.AlreadyShipped: func(_ *OperationSpec, st *OperationStatus, _ *ApprovalSpec, _ *ClassPolicy, _ *time.Duration, _ *WorkloadAccess) {
			st.Applied = true
		},
		refusal.NeedsApproval: func(_ *OperationSpec, _ *OperationStatus, ap *ApprovalSpec, _ *ClassPolicy, _ *time.Duration, _ *WorkloadAccess) {
			ap.Decision = AcceptUnknown
		},
		refusal.NoPrincipal: func(_ *OperationSpec, st *OperationStatus, _ *ApprovalSpec, _ *ClassPolicy, _ *time.Duration, _ *WorkloadAccess) {
			st.ActorClass = ClassAgent
		},
		refusal.OwnChange: func(_ *OperationSpec, _ *OperationStatus, ap *ApprovalSpec, _ *ClassPolicy, _ *time.Duration, _ *WorkloadAccess) {
			ap.By = "bob"
		},
		refusal.AgentsMayNotApprove: func(_ *OperationSpec, _ *OperationStatus, ap *ApprovalSpec, _ *ClassPolicy, _ *time.Duration, _ *WorkloadAccess) {
			ap.By = "system:serviceaccount:a:b"
		},
		refusal.ApproverUnverified: func(_ *OperationSpec, _ *OperationStatus, _ *ApprovalSpec, _ *ClassPolicy, _ *time.Duration, acc *WorkloadAccess) {
			acc.Unverified = "no answer"
		},
		refusal.CannotUpdateWorkload: func(_ *OperationSpec, _ *OperationStatus, _ *ApprovalSpec, _ *ClassPolicy, _ *time.Duration, acc *WorkloadAccess) {
			acc.Allowed = false
		},
		refusal.NoOwnerTeam: func(_ *OperationSpec, st *OperationStatus, _ *ApprovalSpec, p *ClassPolicy, _ *time.Duration, _ *WorkloadAccess) {
			st.Plan.Floor.Owners, p.RequireOwnerTeam = nil, true
		},
		refusal.NotYourTeam: func(_ *OperationSpec, _ *OperationStatus, ap *ApprovalSpec, p *ClassPolicy, _ *time.Duration, _ *WorkloadAccess) {
			ap.Groups, p.TeamNarrowing = []string{"ledger"}, true
		},
		refusal.AskedAgain: func(_ *OperationSpec, st *OperationStatus, _ *ApprovalSpec, _ *ClassPolicy, _ *time.Duration, _ *WorkloadAccess) {
			st.Times.Held = at.Add(time.Hour).UTC().Format(time.RFC3339)
		},
		refusal.FreshLoginRequired: func(_ *OperationSpec, _ *OperationStatus, _ *ApprovalSpec, _ *ClassPolicy, fresh *time.Duration, _ *WorkloadAccess) {
			*fresh = time.Minute
		},
	} {
		s, st, ap, p, fresh, acc := with(f)
		code, why := ApprovalRefusal(s, st, "u1", ap, at, p, fresh, acc)
		if _, ok := refusal.Lookup(code); code != want || !ok || why == "" {
			t.Errorf("%s: got %q %q", want, code, why)
		}
	}
	if code, _ := KeylessRefusal(Identity{User: "https://ci.example/build"}, ClassBySignerURI); code != refusal.AgentsMayNotApprove {
		t.Errorf("a keyless signer URI: %q", code)
	}
}

// TestAdmitPrincipalCodesUnchanged: the three principal codes keep the
// strings released clients branch on.
func TestAdmitPrincipalCodesUnchanged(t *testing.T) {
	as := func(on *Principal) OperationSpec { return OperationSpec{Actor: Actor{User: "bot"}, OnBehalfOf: on} }
	for want, spec := range map[string]OperationSpec{
		"NoPrincipal":   as(nil),
		"SelfPrincipal": as(&Principal{User: "bot"}),
		"NotAPerson":    as(&Principal{User: "system:serviceaccount:a:b"}),
	} {
		if code, why := AdmitPrincipal(spec, ClassAgent, ClassPolicy{}); string(code) != want || why.String() == "" {
			t.Errorf("%s: got %q %q", want, code, why)
		}
	}
}

// TestApprovalGateRefusesAuthorAndAuthorAliases: the person who asked for a
// change never decides it, whoever they sign in as: their own name in
// another case or padding, the name an agent asserted it acts for, and the
// same person through another authenticator, whose username prefix differs
// (sec-c A2).
func TestApprovalGateRefusesAuthorAndAuthorAliases(t *testing.T) {
	at := time.Unix(1_000_000, 0)
	for _, c := range []struct {
		name, actor, onBehalfOf, by string
		class                       ActorClass
	}{
		{"author", "oidc:dana@example.com", "", "oidc:dana@example.com", ClassHuman},
		{"author in another case", "oidc:dana@example.com", "", "OIDC:Dana@Example.com ", ClassHuman},
		{"author through another client prefix", "oidc:dana@example.com", "", "corp:dana@example.com", ClassHuman},
		{"author through an unprefixed authenticator", "oidc:dana@example.com", "", "dana@example.com", ClassHuman},
		{"the person an agent acts for", "system:serviceaccount:agents:bot", "dana@example.com", "dana@example.com", ClassAgent},
		{"that person under their prefixed username", "system:serviceaccount:agents:bot", "dana@example.com", "oidc:dana@example.com", ClassAgent},
		{"that person named with a prefix, signed in without", "system:serviceaccount:agents:bot", "oidc:dana@example.com", "dana@example.com", ClassAgent},
	} {
		spec := OperationSpec{IntentDigest: "sha256:i", Actor: Actor{User: c.actor}}
		if c.onBehalfOf != "" {
			spec.OnBehalfOf = &Principal{User: c.onBehalfOf}
		}
		st := OperationStatus{Phase: PhaseHeld, ActorClass: c.class}
		a := ApprovalSpec{OperationUID: "u1", IntentDigest: "sha256:i", Decision: Approve, By: c.by}
		if code, why := ApprovalRefusal(spec, st, "u1", a, at, ClassPolicy{}, 0, allowed); code != refusal.OwnChange {
			t.Errorf("%s: got %q %q, want OwnChange", c.name, code, why)
		}
	}
	// Another person still decides, and a prefix alone names nobody.
	spec := OperationSpec{IntentDigest: "sha256:i", Actor: Actor{User: "oidc:dana@example.com"}}
	a := ApprovalSpec{OperationUID: "u1", IntentDigest: "sha256:i", Decision: Approve, By: "oidc:erin@example.com"}
	if code, why := ApprovalRefusal(spec, OperationStatus{Phase: PhaseHeld, ActorClass: ClassHuman}, "u1", a, at, ClassPolicy{}, 0, allowed); code != "" {
		t.Errorf("another person: %q %q", code, why)
	}
	if samePerson("oidc:", "corp:") {
		t.Error("two bare prefixes name nobody")
	}
}

// A freeze no person asked for names no actor in its reason.
func TestByActorNamesNobodyWhenUnasked(t *testing.T) {
	if got := byActor(OperationSpec{}); got != "" {
		t.Errorf("byActor = %q", got)
	}
	if got := byActor(OperationSpec{Actor: Actor{User: "dana"}}); got != " by dana" {
		t.Errorf("byActor = %q", got)
	}
}
