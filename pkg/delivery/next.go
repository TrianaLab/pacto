package delivery

import (
	"cmp"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// PlanAnswer is a plan as the CLI and the MCP tools return it: the plan and,
// in plain words, what proposing it leads to for whoever asked.
type PlanAnswer struct {
	Plan
	// Next says what happens once the operation is proposed and what to do.
	Next []string `json:"next,omitempty"`
	// Members is the plan over a hub's members, only for a member request.
	Members *MemberPlan `json:"members,omitempty"`
	// Refusals is, on a refused plan, each conflict and failed verdict as a
	// refusal with its catalog code and the parameter it is about: the one
	// reading every surface shows (R15-fields).
	Refusals []refusal.Refusal `json:"refusals,omitempty"`
}

// MarshalJSON writes a member request's answer as its members alone: the
// Stage plan fields are empty there, and an empty intent digest is no plan
// to propose.
func (a PlanAnswer) MarshalJSON() ([]byte, error) {
	if a.Members != nil {
		return json.Marshal(struct {
			Members *MemberPlan `json:"members"`
		}{a.Members})
	}
	type plain PlanAnswer // no MarshalJSON: the default encoding
	return json.Marshal(plain(a))
}

// AnswerPlan is p with what it means for a caller of class on stage.
func AnswerPlan(p Plan, class ActorClass, stage StageSpec) PlanAnswer {
	wordCodes(p.Verdicts)
	return PlanAnswer{Plan: p, Next: PlanNext(p, class, stage), Refusals: PlanRefusals(p)}
}

// planParams are the request parameters a plan's conflict or verdict names
// first when it is about one ("replicas must be between 0 and 10").
var planParams = []string{"replicas", "expiresAt", "reason", "minutes", "role", "pointInTime", "snapshot", "onBehalfOf"}

// PlanRefusals is each conflict and failed verdict of a refused plan as a
// refusal: the code a conflict starts with ("PointerMoved: ...") or its
// verdict cites, else ArgumentInvalid when it names a parameter and
// Unplannable when it names none; its path the parameter it names first.
// A plan that is not refused has none.
func PlanRefusals(p Plan) []refusal.Refusal {
	if p.Predicted != PredictRejected {
		return nil
	}
	var out []refusal.Refusal
	for _, c := range p.Conflicts {
		out = append(out, conflictRefusal(c))
	}
	for _, v := range p.Verdicts {
		if v.Result == Fail && v.Message != "" {
			code, _, _ := strings.Cut(v.Citation["code"], ",")
			out = append(out, servedRefusal(code, v.Message))
		}
	}
	return out
}

// conflictRefusal is one conflict ("PointerMoved: ...") as its refusal:
// the code it starts with, its parameter and its words. A sentence a person
// reads (PlanNext, the Stage's progress) says the conflict by its Message,
// never the raw "Code: message" string.
func conflictRefusal(c string) refusal.Refusal {
	if code, message, ok := strings.Cut(c, ": "); ok && !strings.Contains(code, " ") {
		return servedRefusal(code, message)
	}
	return servedRefusal("", c)
}

// servedRefusal is one conflict or failed verdict, message, as a refusal:
// code when the catalog holds it as a refusal, else ArgumentInvalid when it
// names a parameter first and Unplannable when it names none. A form shows
// it at the field the parameter names (maintainer decision 2), so the
// words after a leading "reason: " are the sentence refusal.New says.
func servedRefusal(code, message string) refusal.Refusal {
	param := strings.FieldsFunc(message, func(r rune) bool { return r == ' ' || r == ',' || r == ':' })
	path := ""
	if len(param) > 0 && slices.Contains(planParams, param[0]) {
		path = param[0]
	}
	c, ok := refusal.Parse(code)
	if e, _ := refusal.Lookup(c); !ok || e.Family == refusal.FamilyInfo {
		c = refusal.Unplannable
		if path != "" {
			c = refusal.ArgumentInvalid
		}
	}
	if path != "" {
		message = strings.TrimPrefix(message, path+": ")
	}
	return *refusal.New(c, path, message)
}

// wordCodes sets on every verdict that cites codes the refusal catalog's
// plain sentence for each (citation.meaning): the catalog is the one place
// a code is worded, and every surface (CLI, MCP, dashboard) answers a plan
// through AnswerPlan, so each shows the same words beside the verdict's own
// fix (citation.next) and none keeps a second map.
func wordCodes(vs []Verdict) {
	for i, v := range vs {
		var words []string
		for c := range strings.SplitSeq(v.Citation["code"], ",") {
			if code, ok := refusal.Parse(c); ok {
				e, _ := refusal.Lookup(code)
				words = append(words, e.Meaning)
			}
		}
		if len(words) > 0 {
			vs[i].Citation["meaning"] = strings.Join(words, "; ")
		}
	}
}

// PlanNext says in plain words what proposing p leads to: who must decide,
// that an agent cannot, and what happens when nobody does in time.
func PlanNext(p Plan, class ActorClass, stage StageSpec) []string {
	switch p.Predicted {
	case PredictRejected:
		next := []string{"Proposing this is refused and nothing changes: do what the failing verdict or the conflict says, then plan again."}
		if len(p.Conflicts) > 0 {
			next = append(next, "The conflict: "+conflictRefusal(p.Conflicts[0]).Message)
		}
		// each failing verdict with its fix, so every surface names the refusal from the plan alone
		for _, v := range p.Verdicts {
			if v.Result != Fail {
				continue
			}
			line := "The failing verdict: " + cmp.Or(v.Message, v.Gate)
			if fix := v.Citation["next"]; fix != "" {
				line += ". To fix: " + fix
			}
			next = append(next, line)
		}
		return next
	case PredictProceeds:
		return []string{"Nobody else needs to approve it: once you send it, Pacto makes this change."}
	case PredictWaits:
		return []string{"Nobody needs to approve it, but once proposed it waits until the conflict clears."}
	}
	var next []string
	if who := whoDecides(p, stage); who != "" {
		next = append(next, who)
	}
	next = append(next, "Neither whoever proposes it nor the person it is on behalf of may decide it.")
	// An unknown or a needed approval is a person's decision, and only a
	// proposal asks it: the plan alone asks nobody.
	if class == ClassAgent {
		next = append(next, "You are an agent, so you cannot answer the question and there is no approve tool: "+
			"propose it with this intent digest, and the operation is Held until a person decides. Nobody is asked until it is proposed.")
	} else {
		next = append(next, "Propose it, and the operation is Held until a person decides. Nobody is asked until it is proposed.")
	}
	if slices.ContainsFunc(p.Conflicts, func(c string) bool { return strings.HasPrefix(c, "StageFrozen:") }) {
		next = append(next, "The Stage is frozen: even once approved, the promote waits until a person unfreezes it.")
	}
	t, _ := TypeByID(p.Type)
	approval, _ := t.Deadlines(stage.Deadlines)
	return append(next, "If nobody decides within "+duration(approval)+" of the proposal (the approval deadline), "+
		"the operation concludes Expired and nothing changes on the Stage. Propose again to ask again.")
}

// whoDecides names the teams whose approval counts, and says whether the
// Stage's own rule asks anyone else. "" when no team is named: the question
// then says who may answer.
func whoDecides(p Plan, stage StageSpec) string {
	if len(p.Floor.Owners) == 0 {
		return ""
	}
	verb := "approve"
	if p.Floor.Decision == AcceptUnknown {
		verb = "accept the unknown"
	}
	who := "One person in each of these teams must " + verb + ": " + strings.Join(p.Floor.Owners, ", ") +
		". Only their decisions count, and no other team needs to sign."
	if stage.Approval.Always && p.Type == TypePromote {
		who += " That also meets this Stage's rule that a person approves every promote: the team that owns " + stage.Service.Name +
			" signs only if it is listed."
	}
	return who
}

// OperationAnswer is an operation as the CLI and the MCP tools return it:
// the operation and, while it is held, what happens at its deadline.
type OperationAnswer struct {
	*OperationObject
	// Next says what happens if nobody decides by the approval deadline, or
	// after a provision was handed off.
	Next string `json:"next,omitempty"`
}

// AnswerOperation is op with what happens next.
func AnswerOperation(op *OperationObject) OperationAnswer {
	return OperationAnswer{OperationObject: op, Next: cmp.Or(DeadlineNote(op), handedOffNote(op))}
}

// handedOff is what every surface says of a provision that concluded
// Succeeded: its intent was recorded, which says nothing yet of the resource.
const handedOff = "handed off, not yet reported"

// handedOffNote says what a succeeded provision means, or "" for any other
// operation.
func handedOffNote(op *OperationObject) string {
	if op.Spec.Type != TypeProvision || op.Status.Outcome != Succeeded {
		return ""
	}
	return handedOff + ": the provider's adapter acts on the recorded intent and reports what it did; " +
		"Resources show that report. Succeeded means the intent was recorded, not that the resource exists."
}

// DeadlineNote says what happens when a held operation's approval deadline
// passes, or "" when it is not held.
func DeadlineNote(op *OperationObject) string {
	s := op.Status
	if s.Phase != PhaseHeld || s.Times.ApprovalDeadline == "" {
		return ""
	}
	if s.Applied {
		return "If nobody accepts or rejects the unknown by " + s.Times.ApprovalDeadline +
			" (the approval deadline), the operation concludes Errored and the Stage freezes on the version it runs."
	}
	return "If nobody decides by " + s.Times.ApprovalDeadline + " (the approval deadline), the operation concludes " +
		"Expired and nothing changes on the Stage. Propose again to ask again."
}

// duration writes d the way a person would: 24h, 1h30m, 15m.
func duration(d time.Duration) string {
	s := d.String()
	if strings.HasSuffix(s, "m0s") {
		s = strings.TrimSuffix(s, "0s")
	}
	if strings.HasSuffix(s, "h0m") {
		s = strings.TrimSuffix(s, "0m")
	}
	return s
}

// IntentDiffers names what makes spec's intent digest differ from want when
// leaving it out gives want: a propose that passes a reason or an
// on-behalf-of person, a cause or a source switch the plan did not have. "" when that does not
// explain it.
func IntentDiffers(spec OperationSpec, stage StageSpec, want string) string {
	noReason, noBehalf, neither, noCause, noSource := spec, spec, spec, spec, spec
	noReason.Reason, noBehalf.OnBehalfOf, noCause.Cause, noSource.Source = "", nil, nil, nil
	neither.Reason, neither.OnBehalfOf = "", nil
	switch {
	case spec.Reason != "" && IntentDigest(noReason, stage) == want:
		return "reason"
	case spec.OnBehalfOf != nil && IntentDigest(noBehalf, stage) == want:
		return "on-behalf-of person"
	case spec.Reason != "" && spec.OnBehalfOf != nil && IntentDigest(neither, stage) == want:
		return "reason and on-behalf-of person"
	case spec.Cause != nil && IntentDigest(noCause, stage) == want:
		return "cause"
	case spec.Source != nil && IntentDigest(noSource, stage) == want:
		return "source switch"
	}
	return ""
}
