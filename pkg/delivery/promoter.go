package delivery

import (
	"slices"
	"strings"
)

// The promoter's transitions on an Operation and its Stage, free of any
// cluster API. An in-process promoter (the browser demo) advances state only
// through these, from the events it consumes: a publish the registry watch
// reads, a person's decision and a provider's report (the applier's, a
// check's). It never writes a phase, a pointer, a verdict or an outcome
// itself, so the state every surface reads is derived by this code.

// Publish is the registry watch reading digest for a Stage that takes its
// candidates from the registry: the Stage lists it, newest last. A digest it
// listed already keeps its place: reading it again publishes nothing new.
func Publish(s *StageStatus, digest string) {
	if !slices.Contains(s.Published, digest) {
		s.Published = AddDigest(s.Published, digest, MaxPublished)
	}
}

// Admit records p, the plan the promoter judged o by at admission, at at, and
// moves o to the phase the plan predicts: Held asks a person p.Question,
// Waits stays Pending citing what it waits for, Proceeds stays Pending for
// Begin. A Rejected plan is returned for the caller to Conclude Rejected,
// with Reason set to its conflicts.
func Admit(o *OperationObject, p Plan, at string) Prediction {
	o.Status.Plan, o.Status.Verdicts, o.Status.Times.Admitted = &p, p.Verdicts, at
	switch p.Predicted {
	case PredictRejected:
		o.Status.Reason = strings.Join(p.Conflicts, "; ")
	case PredictHeld:
		o.Status.Phase, o.Status.Question, o.Status.Times.Held = PhaseHeld, p.Question, at
	case PredictWaits:
		o.Status.Phase, o.Status.Reason = PhasePending, strings.Join(p.Conflicts, "; ")
	default:
		o.Status.Phase = PhasePending
	}
	return p.Predicted
}

// Replan is the promoter planning a held o again once what it waited for
// moved: the fresh plan and its question replace the old.
func Replan(o *OperationObject, p Plan) {
	o.Status.Plan, o.Status.Question = &p, p.Question
}

// Begin is the promoter's first move on an admitted or approved o: it runs.
func Begin(o *OperationObject, at string) {
	o.Status.Phase, o.Status.Question, o.Status.Times.Started = PhaseRunning, "", at
}

// ApplyInPlace is the adapter reporting o done where it moves no pointer (a
// day-2 operation, a freeze, a level change, a provision, a source switch).
func ApplyInPlace(o *OperationObject) {
	o.Status.Applied, o.Status.Times.Applied = true, o.Status.Times.Started
}

// ApplyPointer is the applier reporting that s now runs what o promotes, at
// at: the pointer moves, o verifies next, and a person's or agent's choice
// holds automation off the Stage (SetsAutoHold).
func ApplyPointer(o *OperationObject, s *StageStatus, at string) {
	o.Status.Pointer = PointerChange{Before: s.Pointer, After: o.Spec.Params.To}
	o.Status.Applied, o.Status.Phase, o.Status.Times.Applied = true, PhaseVerifying, at
	s.Pointer, s.LastOp = o.Spec.Params.To, o.Metadata.UID
	if SetsAutoHold(o.Spec, o.Status.ActorClass, *s) {
		s.AutoHold = true
	}
}

// Settle reads the checks after release, verdicts, on o at at and returns
// their worst: on Unknown o holds for a person to accept the unknown (the
// version stays) or reject it; the caller concludes a Pass or a Fail.
func Settle(o *OperationObject, verdicts []Verdict, at string) Result {
	o.Status.Verdicts = append(o.Status.Verdicts, verdicts...)
	worst := Worst(verdicts)
	if worst == Unknown {
		var msgs []string
		for _, x := range verdicts {
			if x.Result == Unknown {
				msgs = append(msgs, x.Gate+": "+x.Message)
			}
		}
		msg := strings.Join(msgs, "; ")
		o.Status.Phase, o.Status.Reason, o.Status.Message, o.Status.Times.Held = PhaseHeld, "VerifyUnknown", msg, at
		o.Status.Question = "The verify gates could not confirm " + o.Spec.Params.To + " in time: " + msg +
			". Accept the unknown (the version stays), or reject it (it is rolled back)?"
	}
	return worst
}

// Conclude ends o on its Stage st as c says, finished at finished: st's next
// stream seq, the concluded entry, the Stage's memories (ApplyEffects, which
// stamps a verification at c.At) and, for a level change, the pointer it
// adopted. o.Status.Reason is the conclusion's.
func Conclude(o *OperationObject, st *StageObject, c Conclusion, finished string) {
	st.Status.Stream.Seq++
	o.Status.Phase, o.Status.Outcome, o.Status.Verification = PhaseConcluded, c.Outcome, c.Verification
	o.Status.Seq, o.Status.StageUID, o.Status.Times.Finished, o.Status.Policy = st.Status.Stream.Seq, st.Metadata.UID, finished, &st.Spec
	o.Status.Question = ""
	done := Concluded{UID: o.Metadata.UID, Seq: o.Status.Seq, Outcome: c.Outcome, Verification: c.Verification, Reason: o.Status.Reason,
		Type: o.Spec.Type, Person: len(o.Status.Approvals) > 0 || o.Status.ActorClass == ClassHuman,
		ClearedBreaking: ClearedBreaking(o.Status.Plan)}
	if cause := o.Spec.Cause; cause != nil && o.Status.ActorClass == ClassController {
		done.Cause = cause.Operation // only the promoter's own cause excuses what follows
	}
	st.Status.Stream.Concluded = append(st.Status.Stream.Concluded, done)
	st.Status.Stream.Concluded = st.Status.Stream.Concluded[max(0, len(st.Status.Stream.Concluded)-MaxConcluded):]
	before := st.Status.Pointer
	c.Reason = o.Status.Reason
	ApplyEffects(&st.Status, o.Metadata.Name, o.Metadata.UID, o.Spec, o.Status, c)
	if o.Spec.Facet == FacetLevel { // leaving observe adopts the pointer; the record shows it
		o.Status.Pointer = PointerChange{}
		if st.Status.Pointer != before {
			o.Status.Pointer = PointerChange{Before: before, After: st.Status.Pointer}
		}
	}
}

// TakeApproval records rec, a person's decision on the held o, as the promoter
// consumes the Approval: the caller then acts on it (Begin, Conclude).
func TakeApproval(o *OperationObject, rec ApprovalRecord) {
	o.Status.Approvals = append(o.Status.Approvals, rec)
}

// AsShadow is st as the shadow plan reads it while the Stage observes: fully
// automatic and running from, the version GitOps' source reported before.
func AsShadow(st StageObject, from string) StageObject {
	st.Status.Level, st.Status.Pointer = LevelAutonomous, from
	return st
}

// Observe is the stage reconciler recording digest, the version GitOps
// applied while the Stage observes, as seen since: a version it already
// observes keeps the time it was first seen.
func Observe(s *StageStatus, digest, since string) {
	if s.ObservedRevision == nil || s.ObservedRevision.Digest != digest {
		s.ObservedRevision = &ObservedRevision{Digest: digest, Since: since}
	}
}

// VerifyObserved is the stage reconciler's verdict on digest, a version GitOps
// applied while the Stage observes, once its checks passed: it verified here,
// and a published one is offered downstream.
func VerifyObserved(s *StageStatus, digest string) {
	s.Verified = AddDigest(s.Verified, digest, MaxVerified)
	if slices.Contains(s.Published, digest) {
		s.Offered = AddDigest(s.Offered, digest, MaxOffered)
	}
}
