package delivery

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// TestPromoterTransitions walks one promote through the in-process
// promoter's transitions: admitted as its plan predicts, run, applied,
// settled on its checks and concluded, with the Stage's memories following.
func TestPromoterTransitions(t *testing.T) {
	to := "sha256:" + strings.Repeat("b", 64)
	st := &StageObject{Metadata: ObjectMeta{Name: "shop", Namespace: "test", UID: "stage-1"}}
	st.Status.Pointer = "sha256:" + strings.Repeat("a", 64)
	Publish(&st.Status, to)
	Publish(&st.Status, to)
	if !slices.Equal(st.Status.Published, []string{to}) {
		t.Fatalf("published %v, want %s once", st.Status.Published, to)
	}
	o := &OperationObject{Metadata: ObjectMeta{UID: "op-1", Name: "shop-promote-1"}, Spec: OperationSpec{Type: TypePromote, Facet: FacetPointer, Params: Params{To: to}}}
	pass := Verdict{Gate: GatePublished, Result: Pass}
	if got := Admit(o, Plan{Predicted: PredictHeld, Question: "Approve?", Verdicts: []Verdict{pass}}, "t0"); got != PredictHeld ||
		o.Status.Phase != PhaseHeld || o.Status.Question != "Approve?" || o.Status.Times.Held != "t0" {
		t.Fatalf("a held plan: %s %+v", got, o.Status)
	}
	TakeApproval(o, ApprovalRecord{By: "alice", Decision: Approve})
	Begin(o, "t1")
	if o.Status.Phase != PhaseRunning || o.Status.Question != "" {
		t.Fatalf("begun: %+v", o.Status)
	}
	ApplyPointer(o, &st.Status, "t2")
	if !appliedTo(st, o, to) {
		t.Fatalf("applied: stage %+v op %+v", st.Status, o.Status)
	}
	if r := Settle(o, []Verdict{{Gate: "health", Result: Pass}}, "t3"); r != Pass {
		t.Fatalf("settled %s", r)
	}
	at := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	Conclude(o, st, Conclusion{Outcome: Succeeded, Verification: Verified, At: at}, "t4")
	if !concludedTo(st, o, to) {
		t.Fatalf("concluded: stage %+v op %+v", st.Status, o.Status)
	}
}

// appliedTo: the Stage points at to, applied by o, which now verifies.
func appliedTo(st *StageObject, o *OperationObject, to string) bool {
	return st.Status.Pointer == to && st.Status.LastOp == "op-1" && o.Status.Phase == PhaseVerifying && o.Status.Applied && o.Status.Pointer.After == to
}

// concludedTo: o concluded at t4 by a person, to verified and offered.
func concludedTo(st *StageObject, o *OperationObject, to string) bool {
	return o.Status.Phase == PhaseConcluded && o.Status.Seq == 1 && o.Status.Times.Finished == "t4" && st.Status.Stream.Concluded[0].Person &&
		slices.Contains(st.Status.Verified, to) && slices.Contains(st.Status.Offered, to) && st.Status.VerifiedAt == "2026-12-25T10:00:00Z"
}

// TestPromoterSettleUnknownHolds: a verify window that ends Unknown holds the
// operation for a person, naming each unknown check.
func TestPromoterSettleUnknownHolds(t *testing.T) {
	o := &OperationObject{Spec: OperationSpec{Params: Params{To: "sha256:x"}}}
	if r := Settle(o, []Verdict{{Gate: "health", Result: Unknown, Message: "no data"}}, "t"); r != Unknown ||
		o.Status.Phase != PhaseHeld || o.Status.Reason != "VerifyUnknown" || !strings.Contains(o.Status.Question, "health: no data") {
		t.Fatalf("%s %+v", r, o.Status)
	}
	w := &OperationObject{}
	if Admit(w, Plan{Predicted: PredictWaits, Conflicts: []string{"WavePending: wave 2 waits"}}, "t") != PredictWaits ||
		w.Status.Phase != PhasePending || w.Status.Reason != "WavePending: wave 2 waits" {
		t.Fatalf("a plan that waits: %+v", w.Status)
	}
}

// TestPromoterObserveAndShadow: a version GitOps applied while observing is
// offered downstream only once published, and the shadow plan reads the
// Stage as fully automatic on what ran before.
func TestPromoterObserveAndShadow(t *testing.T) {
	var s StageStatus
	VerifyObserved(&s, "sha256:x")
	if len(s.Offered) != 0 || !slices.Equal(s.Verified, []string{"sha256:x"}) {
		t.Fatalf("an unpublished observed version: %+v", s)
	}
	Publish(&s, "sha256:y")
	VerifyObserved(&s, "sha256:y")
	if !slices.Equal(s.Offered, []string{"sha256:y"}) {
		t.Fatalf("a published observed version: %+v", s)
	}
	Observe(&s, "sha256:x", "t1")
	Observe(&s, "sha256:x", "t2")
	if s.ObservedRevision.Digest != "sha256:x" || s.ObservedRevision.Since != "t1" {
		t.Fatalf("a version already observed keeps its time: %+v", s.ObservedRevision)
	}
	if Observe(&s, "sha256:y", "t3"); s.ObservedRevision.Digest != "sha256:y" || s.ObservedRevision.Since != "t3" {
		t.Fatalf("a new version: %+v", s.ObservedRevision)
	}
	sh := AsShadow(StageObject{Status: StageStatus{Level: LevelObserve}}, "sha256:x")
	if sh.Status.Level != LevelAutonomous || sh.Status.Pointer != "sha256:x" {
		t.Fatalf("shadow %+v", sh.Status)
	}
}

// TestPromoterEdges: a refused plan names its conflicts, a proceeding one
// waits pending, a replan asks the fresh question, a person's promote of a
// verified digest holds automation off, a level change records the pointer
// it adopted and only the promoter's own cause excuses what follows.
func TestPromoterEdges(t *testing.T) {
	o := &OperationObject{}
	if Admit(o, Plan{Predicted: PredictRejected, Conflicts: []string{"a", "b"}}, "t") != PredictRejected || o.Status.Reason != "a; b" {
		t.Fatalf("refused: %+v", o.Status)
	}
	if Admit(o, Plan{Predicted: PredictProceeds}, "t"); o.Status.Phase != PhasePending {
		t.Fatalf("proceeds: %+v", o.Status)
	}
	Replan(o, Plan{Question: "again?"})
	o.Status.Times.Started = "t1"
	ApplyInPlace(o)
	if o.Status.Question != "again?" || !o.Status.Applied || o.Status.Times.Applied != "t1" {
		t.Fatalf("replanned and applied in place: %+v", o.Status)
	}
	dg := "sha256:" + strings.Repeat("c", 64)
	p := &OperationObject{Spec: OperationSpec{Type: TypePromote, Params: Params{To: dg}}}
	p.Status.ActorClass = ClassHuman
	s := StageStatus{Verified: []string{dg}}
	if ApplyPointer(p, &s, "t"); !s.AutoHold {
		t.Fatalf("a person's promote of a verified digest: %+v", s)
	}
	st := &StageObject{Status: StageStatus{Level: LevelObserve, ObservedRevision: &ObservedRevision{Digest: dg}}}
	lv := &OperationObject{Metadata: ObjectMeta{UID: "op-2"}, Spec: OperationSpec{Type: TypeAutonomy, Facet: FacetLevel, Params: Params{From: string(LevelObserve), To: string(LevelAdvise)},
		Cause: &Cause{Operation: "op-1"}}}
	lv.Status.ActorClass = ClassController
	Conclude(lv, st, Conclusion{Outcome: Succeeded}, "t")
	if lv.Status.Pointer.After != dg || st.Status.Stream.Concluded[0].Cause != "op-1" {
		t.Fatalf("a level change: op %+v stage %+v", lv.Status, st.Status)
	}
}
