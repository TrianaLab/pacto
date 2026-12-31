package delivery

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

func TestPlanNext(t *testing.T) {
	stage := StageSpec{Service: ServiceRef{Name: "payments"}, Approval: ApprovalPolicy{Always: true}, Deadlines: Deadlines{Approval: "90m"}}
	for p, want := range map[Prediction]string{
		PredictRejected: "Proposing this is refused and nothing changes",
		PredictProceeds: "Nobody else needs to approve it: once you send it, Pacto makes this change",
		PredictWaits:    "it waits until the conflict clears",
	} {
		if got := PlanNext(Plan{Predicted: p}, ClassAgent, stage); len(got) != 1 || !strings.Contains(got[0], want) {
			t.Fatalf("%s: %v", p, got)
		}
	}
	// a refused plan names each failing verdict with its fix, and only the failing ones
	refused := PlanNext(Plan{Predicted: PredictRejected, Verdicts: []Verdict{{Gate: "pacto.readiness", Result: Fail, Message: "readiness 50 below 80", Citation: map[string]string{"next": "declare its probes"}},
		{Gate: "pacto.impact", Result: Pass, Message: "breaks nobody"}}}, ClassHuman, stage)
	if len(refused) != 2 || refused[1] != "The failing verdict: readiness 50 below 80. To fix: declare its probes" {
		t.Fatalf("refused: %v", refused)
	}
	held := Plan{Type: TypePromote, Predicted: PredictHeld, Floor: Floor{Human: true, Decision: Approve, Owners: []string{"orders"}}}
	got := strings.Join(PlanNext(held, ClassAgent, stage), "\n")
	for _, want := range []string{
		"One person in each of these teams must approve: orders. Only their decisions count, and no other team needs to sign.",
		"That also meets this Stage's rule that a person approves every promote: the team that owns payments signs only if it is listed.",
		"Neither whoever proposes it nor the person it is on behalf of may decide it.",
		"You are an agent, so you cannot answer the question and there is no approve tool: propose it with this intent digest, and the operation is Held until a person decides. Nobody is asked until it is proposed.",
		"If nobody decides within 1h30m of the proposal (the approval deadline), the operation concludes Expired and nothing changes on the Stage.",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("held for an agent: want %q in\n%s", want, got)
		}
	}
	held.Floor = Floor{Human: true, Decision: AcceptUnknown}
	got = strings.Join(PlanNext(held, ClassHuman, StageSpec{}), "\n")
	if strings.Contains(got, "teams must") || strings.Contains(got, "You are an agent") ||
		!strings.Contains(got, "Propose it, and the operation is Held until a person decides. Nobody is asked until it is proposed.") || !strings.Contains(got, "within 24h of") {
		t.Fatalf("held for a person, no team named: %s", got)
	}
	held.Floor.Owners = []string{"payments"}
	if got := whoDecides(held, StageSpec{}); !strings.HasPrefix(got, "One person in each of these teams must accept the unknown: payments.") {
		t.Fatalf("accept the unknown: %s", got)
	}
}

func TestAnswerPlan(t *testing.T) {
	a := AnswerPlan(Plan{IntentDigest: "sha256:i", Predicted: PredictProceeds}, ClassHuman, StageSpec{})
	if a.IntentDigest != "sha256:i" || len(a.Next) != 1 {
		t.Fatalf("%+v", a)
	}
}

func TestDeadlineNote(t *testing.T) {
	op := &OperationObject{}
	if AnswerOperation(op).Next != "" {
		t.Fatal("nothing waits on a deadline before a hold")
	}
	op.Status.Phase, op.Status.Times.ApprovalDeadline = PhaseHeld, "2026-10-30T09:00:00Z"
	if got := AnswerOperation(op).Next; got != "If nobody decides by 2026-10-30T09:00:00Z (the approval deadline), the operation concludes "+
		"Expired and nothing changes on the Stage. Propose again to ask again." {
		t.Fatal(got)
	}
	op.Status.Applied = true
	if got := DeadlineNote(op); !strings.Contains(got, "concludes Errored and the Stage freezes on the version it runs") {
		t.Fatal(got)
	}
	op.Status.Applied, op.Status.Question = false, "Approve?"
	if got := Summarize(op); !strings.HasSuffix(got, "waits for a person: Approve? If nobody decides by 2026-10-30T09:00:00Z (the approval deadline), "+
		"the operation concludes Expired and nothing changes on the Stage. Propose again to ask again.") {
		t.Fatal(got)
	}
}

func TestDuration(t *testing.T) {
	for d, want := range map[time.Duration]string{24 * time.Hour: "24h", 90 * time.Minute: "1h30m", 15 * time.Minute: "15m", 30 * time.Second: "30s"} {
		if got := duration(d); got != want {
			t.Fatalf("%s: %s", d, got)
		}
	}
}

func TestIntentDiffers(t *testing.T) {
	stage := StageSpec{Service: ServiceRef{Name: "payments"}}
	planned := OperationSpec{Type: TypePromote, Stage: "payments", Params: Params{To: "sha256:b"}}
	want := IntentDigest(planned, stage)
	withReason, withBehalf, withBoth := planned, planned, planned
	withReason.Reason = "ship"
	withBehalf.OnBehalfOf = &Principal{User: "alice"}
	withBoth.Reason, withBoth.OnBehalfOf = "ship", &Principal{User: "alice"}
	for spec, differs := range map[*OperationSpec]string{&withReason: "reason", &withBehalf: "on-behalf-of person", &withBoth: "reason and on-behalf-of person", &planned: ""} {
		if got := IntentDiffers(*spec, stage, want); got != differs {
			t.Fatalf("%+v: %q, want %q", spec, got, differs)
		}
	}
	if got := IntentDiffers(withReason, stage, "sha256:other"); got != "" {
		t.Fatalf("a difference it cannot name: %q", got)
	}
}

func TestPlanNextHeldOnFrozenStage(t *testing.T) {
	held := Plan{Type: TypePromote, Predicted: PredictHeld, Floor: Floor{Human: true, Decision: Approve}}
	const frozen = "The Stage is frozen: even once approved, the promote waits until a person unfreezes it."
	if got := strings.Join(PlanNext(held, ClassHuman, StageSpec{}), "\n"); strings.Contains(got, frozen) {
		t.Fatalf("not frozen: %s", got)
	}
	held.Conflicts = []string{"StageFrozen: Errored"}
	got := PlanNext(held, ClassHuman, StageSpec{})
	if i := slices.Index(got, frozen); i < 0 || i != len(got)-2 || !strings.Contains(got[len(got)-1], "approval deadline") {
		t.Fatalf("frozen: the freeze line comes before the deadline line: %v", got)
	}
}

func TestIntentDiffersNamesCause(t *testing.T) {
	stage := StageSpec{Service: ServiceRef{Name: "payments"}}
	planned := OperationSpec{Type: TypeRollback, Stage: "payments", Params: Params{To: "sha256:a"}}
	want := IntentDigest(planned, stage)
	cited := planned
	cited.Cause = &Cause{Verdict: &Verdict{Gate: "smoke", Phase: "verify", Result: "Fail"}}
	if got := IntentDiffers(cited, stage, want); got != "cause" {
		t.Fatalf("got %q, want cause", got)
	}
	both := cited
	both.Reason = "smoke failed"
	if got := IntentDiffers(both, stage, IntentDigest(cited, stage)); got != "reason" {
		t.Fatalf("the reason keeps precedence: %q", got)
	}
}

// TestPlanAnswerMemberJSON: a member request's answer is its members alone,
// with no empty intent digest an agent could propose; a Stage plan keeps
// every field.
func TestPlanAnswerMemberJSON(t *testing.T) {
	b, err := json.Marshal(PlanAnswer{Members: &MemberPlan{Environment: "prod"}})
	if err != nil || strings.Contains(string(b), "intentDigest") || !strings.HasPrefix(string(b), `{"members":{`) {
		t.Fatalf("%s %v", b, err)
	}
	if b, _ := json.Marshal(PlanAnswer{Plan: Plan{IntentDigest: "sha256:i"}}); !strings.Contains(string(b), `"intentDigest":"sha256:i"`) || strings.Contains(string(b), "members") {
		t.Fatalf("%s", b)
	}
}

// TestAnswerPlanWordsTheCitedCodes: every code a plan verdict cites reaches
// each surface with the refusal catalog's plain sentence, the one place a
// code is worded; a verdict that cites no code gains none.
func TestAnswerPlanWordsTheCitedCodes(t *testing.T) {
	p := Plan{Verdicts: []Verdict{{Gate: GateBackup, Result: Fail, Citation: map[string]string{"code": "BackupNotAllowed,PlanStale", "next": "deliver it first"}}, {Gate: GateDiff, Result: Pass}}}
	a := AnswerPlan(p, ClassHuman, StageSpec{})
	b, _ := refusal.Lookup(refusal.BackupNotAllowed)
	s, _ := refusal.Lookup(refusal.PlanStale)
	if got := a.Verdicts[0].Citation; got["meaning"] != b.Meaning+"; "+s.Meaning || got["next"] != "deliver it first" {
		t.Fatalf("citation %v", got)
	}
	if a.Verdicts[1].Citation != nil {
		t.Fatalf("a verdict that cites no code gains none: %v", a.Verdicts[1])
	}
}

// TestPlanRefusals (R15-fields): a refused plan's conflicts and failed
// verdicts are served as refusals with a catalog code and the parameter each
// names, so no surface makes a code of its own; a plan not refused has none.
func TestPlanRefusalsServed(t *testing.T) {
	if PlanRefusals(Plan{Predicted: PredictProceeds, Conflicts: []string{"PointerMoved: x"}}) != nil {
		t.Fatal("a plan that is not refused has no refusals")
	}
	p := Plan{Predicted: PredictRejected,
		Conflicts: []string{"PointerMoved: from is \"a\" but the Stage runs \"b\"", "replicas must be between 0 and 10, not 15", "DraftMoved: an info code", "ChangeWindowClosed: weekend",
			"Pacto cannot tell the revision running in prod yet: reading"},
		Verdicts: []Verdict{{Result: Fail, Message: "reason: say why", Citation: map[string]string{"code": "GateFailed,ScanTooOld"}}, {Result: Fail, Message: "the scan failed"},
			{Result: Pass, Message: "fine"}, {Result: Fail}}}
	var got []string
	for _, r := range PlanRefusals(p) {
		got = append(got, string(r.Code)+"@"+r.Path+"|"+r.Message)
	}
	want := []string{"PointerMoved@|From is \"a\" but the Stage runs \"b\".", "ArgumentInvalid@replicas|Replicas must be between 0 and 10, not 15.", "Unplannable@|An info code.",
		"Unplannable@|Weekend.", "Unplannable@|Pacto cannot tell the revision running in prod yet: reading.", "GateFailed@reason|Say why.", "Unplannable@|The scan failed."}
	if !slices.Equal(got, want) {
		t.Fatalf("%q", got)
	}
	if a := AnswerPlan(p, ClassHuman, StageSpec{}); len(a.Refusals) != len(want) {
		t.Fatalf("%+v", a.Refusals)
	}
}

// A sentence a person reads never carries a conflict's raw code: PlanNext and
// the Stage's progress say a "Code: message" conflict by its refusal's words
// (conflictRefusal), whichever code the catalog holds or does not hold.
func TestConflictSentencesCarryNoCode(t *testing.T) {
	rawCode := regexp.MustCompile(`\b[A-Z][a-z0-9]+(?:[A-Z][a-z0-9]+)+:`)
	codes := []string{"ChangeWindowClosed", "NotACatalogCode"}
	for _, e := range refusal.Catalog() {
		codes = append(codes, string(e.Code))
	}
	for _, c := range codes {
		p := Plan{Predicted: PredictRejected, Conflicts: []string{c + ": reason: give one"}}
		for _, line := range PlanNext(p, ClassHuman, StageSpec{}) {
			if rawCode.MatchString(line) {
				t.Fatalf("%s: PlanNext says the raw code: %q", c, line)
			}
		}
		if got := conflictRefusal(p.Conflicts[0]).Message; got != "Give one." {
			t.Fatalf("%s: %q", c, got)
		}
	}
}
