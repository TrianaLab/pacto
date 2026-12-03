package delivery

import (
	"cmp"
	"fmt"
	"strings"
)

// NowOf is the Stage as it stands, as every answer about it shows it.
func NowOf(s *StageObject) StageNow {
	st := s.Status
	return StageNow{Name: s.Metadata.Name, Pointer: st.Pointer, Frozen: st.Frozen, FrozenReason: st.FrozenReason, AutoHold: st.AutoHold,
		Verified: st.Verified, FailedDigests: st.FailedDigests, LastCheck: st.LastCheck, UnplannedChange: st.UnplannedChange}.withService(s.Spec, "stage")
}

// withService names the service and environment spec delivers, from where.
// A spec with no service leaves n as it is.
func (n StageNow) withService(spec StageSpec, from string) StageNow {
	if spec.Service.Name != "" {
		svc := spec.Service
		n.Service, n.Environment, n.ServiceFrom = &svc, spec.Environment, from
	}
	return n
}

// ExplainOperation explains op in plain terms against its Stage; a nil stage
// is one that is gone, and the operation is still explained.
func ExplainOperation(op *OperationObject, stage *StageObject) *Explanation {
	e := &Explanation{Operation: op.Metadata.Namespace + "/" + op.Metadata.Name, Spec: op.Spec}
	s := op.Status
	e.Status.Phase, e.Status.Outcome, e.Status.Verification = s.Phase, s.Outcome, s.Verification
	e.Status.Reason, e.Status.Message, e.Status.Question, e.Status.ActorClass, e.Status.Seq = s.Reason, s.Message, s.Question, s.ActorClass, s.Seq
	e.Status.ActorClassifiedBy = s.ActorClassifiedBy
	for _, v := range s.Verdicts {
		e.Verdicts = append(e.Verdicts, ExplainedVerdict{Verdict: v, Rerun: RerunHint(v)})
	}
	if s.Plan != nil {
		e.Order, e.Objects = s.Plan.Order, s.Plan.Objects
	}
	e.Stage = StageNow{Name: op.Spec.Stage}
	if stage != nil {
		e.Stage = NowOf(stage)
	}
	e.Summary = Summarize(op)
	return e
}

// Summarize says in one line what op asked and where it is.
func Summarize(op *OperationObject) string {
	s := op.Status
	what := fmt.Sprintf("%s on Stage %s, %s -> %s", op.Spec.Type, op.Spec.Stage, orNone(op.Spec.Params.From), orNone(op.Spec.Params.To))
	switch s.Phase {
	case PhaseConcluded:
		parts := []string{what + " concluded " + strings.TrimSuffix(string(s.Outcome)+"/"+string(s.Verification), "/")}
		if handedOffNote(op) != "" {
			parts[0] += " (" + handedOff + ")"
		}
		for _, p := range []string{s.Reason, s.Message} {
			if p != "" {
				parts = append(parts, p)
			}
		}
		return strings.Join(parts, ": ")
	case PhaseHeld:
		return strings.TrimSpace(what + " waits for a person: " + s.Question + " " + DeadlineNote(op))
	case "":
		return what + " is not admitted yet"
	}
	return fmt.Sprintf("%s is %s: %s", what, s.Phase, cmp.Or(s.Message, "in progress"))
}

func orNone(s string) string { return cmp.Or(s, "(none)") }

// RerunHint says how anyone can run a verdict's citation again, or "" when
// there is nothing to run.
func RerunHint(v Verdict) string {
	c := v.Citation
	switch {
	case v.Gate == GateDiff || v.Gate == GateImpact:
		return "pacto delivery plan computes it again from the same contracts and cluster"
	case c["query"] != "" && c["provider"] != "":
		return "POST query, errorQuery and latencyQuery (when present) to /api/v1/query of the " + c["provider"] +
			" provider, following next with after, and count the rows; the window bounds are absolute"
	case v.Gate == GateContract || v.Gate == GateRuntime || c["provider"] == GateContract || c["provider"] == GateRuntime:
		return "read contractStatus, findings and evaluatedRevision of the Pactos named here; the promoter re-runs it when the verdict is cited as a cause"
	case c["block"] != "":
		return "read the gate block " + c["block"] + "; pacto delivery plan judges it again from the same block, contracts and clock"
	case c["provider"] != "":
		return "POST {\"input\": input, \"params\": params} to the " + c["provider"] + " provider"
	}
	return ""
}
