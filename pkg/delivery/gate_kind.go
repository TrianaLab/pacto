package delivery

import (
	"cmp"
	"encoding/json"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// The gate types a ladder step draws, one per type per step: the step gate a
// verdict is filed under (GateTypeOf) and an accepted unknown names
// (UnknownCheck.Gate). The dashboard's step gate constants are these.
const (
	StepGateCheck     = "check"
	StepGateImpact    = "impact"
	StepGateReadiness = "readiness"
	StepGatePerson    = "person"
	StepGateVerify    = "verify"
	StepGateSoak      = "soak"
	StepGateVuln      = "vuln"
	StepGateBudget    = "budget"
	StepGateWaves     = "waves"
	StepGatePolicy    = "policy"
	StepGateWindow    = "window"
	StepGateExternal  = "external"
	StepGateRuntime   = "runtime"
)

// StepGateOrder is the order a step lists its gates in: the ONE order the dashboard's step evaluation and the Audit log's
// "Gates when signed" both read, so a signed record lists its gates as the decision page listed them.
var StepGateOrder = []string{StepGateCheck, StepGateImpact, StepGateReadiness, StepGateVuln, StepGateBudget, StepGateWaves, StepGatePerson, StepGateVerify, StepGateSoak}

// stepGateTypes are every step gate type, the ones a gate block can draw as.
var stepGateTypes = []string{StepGateCheck, StepGateImpact, StepGateReadiness, StepGatePerson, StepGateVerify, StepGateSoak, StepGateVuln,
	StepGateBudget, StepGateWaves, StepGatePolicy, StepGateWindow, StepGateExternal, StepGateRuntime}

// GateBlockDrawnAs is the step gate type each gate block type (policy.schema.json) draws as when it is not its own
// name: the ONE record of it (facts.GateKinds.DrawnAs is this map).
var GateBlockDrawnAs = map[string]string{"approval": StepGatePerson, gateTypeVulnerability: StepGateVuln, "progressive": StepGateWaves}

// StepGateGroups are the step gate types that are part of another's group (waves and an error budget are one
// progressive rollout), and StepGateNames each group's one name: the ONE record of both (facts.GateKinds.Groups and
// .Names are these maps).
var (
	StepGateGroups = map[string]string{StepGateWaves: "rollout", StepGateBudget: "rollout", "errorBudget": "rollout"}
	StepGateNames  = map[string]string{
		StepGateCheck: "Contract check", StepGateImpact: "Impact check", StepGateReadiness: "Readiness minimum", StepGatePerson: "Approval",
		StepGateVuln: "Vulnerability check", "rollout": "Progressive rollout", StepGateVerify: "Verification", StepGateSoak: "Soak time",
		StepGatePolicy: "Policy", StepGateWindow: "Change window", StepGateExternal: "External check", StepGateRuntime: "Runtime match",
	}
)

// stepGatesAfter are the step gate types judged once the version runs: verify and soak, and the type of every gate an
// operation type runs in its verify phase (OperationType.VerifyGates: the contract check is one), so a gate the promoter
// only judges after the pointer moved is never listed as one a decision on the way in rests on.
var stepGatesAfter = func() map[string]bool {
	m := map[string]bool{StepGateVerify: true, StepGateSoak: true}
	for _, t := range Types() {
		for _, g := range t.VerifyGates {
			if k := GateTypeOf(Verdict{Gate: g}); k != "" {
				m[k] = true
			}
		}
	}
	return m
}()

// StepGateAfterRelease is whether step gate type t judges a release after it lands: the ONE record the step evaluation's
// After and the facts' ladder checks read.
func StepGateAfterRelease(t string) bool { return stepGatesAfter[t] }

// StepGateLabel is step gate type (or group) t as a sentence names it, by its group's one name: "the change window gate".
func StepGateLabel(t string) string {
	g := cmp.Or(StepGateGroups[t], t)
	return "the " + strings.ToLower(cmp.Or(StepGateNames[g], g)) + " gate"
}

// GateDrawnAs is the step gate type a gate block type t draws as; any other type draws as itself.
func GateDrawnAs(t string) string { return cmp.Or(GateBlockDrawnAs[t], t) }

// GateBlockKind is the step gate type the gate block name of declared type t draws as: its type, else (a block that was
// not read says none) the kind a form made its name from (<kind>-into-<environment>), else its name. The ladder step,
// the step evaluation and the vulnerability read all type a gate block by it.
func GateBlockKind(name, t string) string {
	kind, _, _ := strings.Cut(name, "-into-")
	return GateDrawnAs(cmp.Or(t, kind))
}

// GateTypeOf is the step gate type verdict v is filed under: a built-in check by its gate, a declared gate block
// (declaredGates cites its type) by GateBlockKind, a provider the Stage names as verify; "" for the pre-gates every
// promote runs that no step draws. The step evaluation, the ladder's segment states and the accepted unknowns of a plan
// all read it, so a gate block's verdict lands under the gate it declares (D8: a step's block and the Stage's own gate
// of one type are one gate, the stricter verdict wins).
func GateTypeOf(v Verdict) string {
	switch v.Gate {
	case GateContract:
		return StepGateCheck
	case GateImpact, GateDiff:
		return StepGateImpact
	case GateReadiness:
		return StepGateReadiness
	case GateVulnerabilities:
		return StepGateVuln
	case GateErrorBudget:
		return StepGateBudget
	case GateWaves:
		return StepGateWaves
	case GateAutonomy:
		return StepGatePerson
	case GateRuntime, GateSuites:
		return StepGateVerify
	}
	if t, declared := v.Citation["type"]; declared {
		if k := GateBlockKind(v.Gate, t); slices.Contains(stepGateTypes, k) {
			return k
		}
		return StepGateVerify // a gate block of a type no step draws
	}
	if strings.HasPrefix(v.Gate, "pacto.") {
		return ""
	}
	return StepGateVerify // a provider the Stage names
}

// Kind is what a gate's evidence says of a change, the one verdict every surface draws a gate by: a promoter Result, or
// NotApplicable for a gate the step runs on other Stages that this one does not run (no promoter result).
type Kind string

const (
	KindPass          Kind = "Pass"
	KindFail          Kind = "Fail"
	KindUnknown       Kind = "Unknown"
	KindNotApplicable Kind = "NotApplicable"
)

// KindOf is the kind of a promoter result; anything but Pass or Fail is Unknown.
func KindOf(r Result) Kind {
	switch r {
	case Pass:
		return KindPass
	case Fail:
		return KindFail
	}
	return KindUnknown
}

// kindRank orders kinds worst first: Fail, Unknown, Pass, then NotApplicable, so a group with one real verdict reads it.
var kindRank = []Kind{KindFail, KindUnknown, KindPass, KindNotApplicable}

// WorseKind is the worse of a and b ("" is no kind yet).
func WorseKind(a, b Kind) Kind {
	if a == "" || slices.Index(kindRank, b) < slices.Index(kindRank, a) {
		return b
	}
	return a
}

// UnknownCheck is one Unknown a person's decision accepts: the step gate it is filed under (GateTypeOf) and the check
// that ran (the verdict's gate: pacto.vulnerabilities, or a gate block's name).
type UnknownCheck struct {
	// +optional
	// +kubebuilder:validation:MaxLength=253
	Gate string `json:"gate,omitempty"`
	// +kubebuilder:validation:MaxLength=253
	Check string `json:"check"`
}

// String is u as every surface names it and the CLI takes it (--accept-unknown): gate/check, the check alone when no
// step gate files it.
func (u UnknownCheck) String() string {
	if u.Gate == "" {
		return u.Check
	}
	return u.Gate + "/" + u.Check
}

// ParseUnknownName is the unknown String names: gate/check, or a check no step gate files.
func ParseUnknownName(v string) UnknownCheck {
	if gate, check, ok := strings.Cut(v, "/"); ok {
		return UnknownCheck{Gate: gate, Check: check}
	}
	return UnknownCheck{Check: v}
}

// AcceptsFor are the unknowns decision d on an operation in status st must name: every one its floor asks a person to
// accept, none for a reject (a reject accepts nothing).
func AcceptsFor(st OperationStatus, d Decision) []UnknownCheck {
	if st.Plan == nil || d == Reject {
		return nil
	}
	return st.Plan.Floor.Unknowns
}

// ApprovedPastFor are the failures decision d on an operation in status st approves past: every Fail of its plan a
// person may approve past (approvedPast: a known error budget below its gate's minimum, a version that failed on an
// earlier wave), by step gate and check as an accepted unknown is named; none for a reject. The signed approval
// record names them (ApprovalPredicate.ApprovedPast), so what a person approved past is never only a question's words.
func ApprovedPastFor(st OperationStatus, d Decision) []UnknownCheck {
	if st.Plan == nil || d == Reject {
		return nil
	}
	var out []UnknownCheck
	for _, v := range st.Plan.Verdicts {
		if u := (UnknownCheck{Gate: GateTypeOf(v), Check: v.Gate}); approvedPast(v) && !slices.Contains(out, u) {
			out = append(out, u)
		}
	}
	return out
}

// CheckAdvisory is the check an advisory unknown names: the open vulnerabilities of the version a change moves to, which
// Pacto could not read and no gate judges (D9). AdvisoryUnknown is the one unknown a decision accepts for it, filed under
// the vulnerability gate: the dashboard asks for it beside the floor's unknowns (its decision warnings) and the signed
// record names it, so a person who decided past an unread vulnerability state is on record as having done so. The
// promoter cannot read it, so it never requires it and never refuses it.
const CheckAdvisory = "pacto.advisory"

// AdvisoryUnknown is the unknown a decision accepts for an unread vulnerability state (CheckAdvisory).
var AdvisoryUnknown = UnknownCheck{Gate: StepGateVuln, Check: CheckAdvisory}

// UnknownSaid is u as a person reads it, the ONE wording every record row says an accepted unknown or a check signed
// past with: its gate's one label (StepGateLabel), with the check's own name only when a person gave it (a gate block, a
// provider), never a built-in pacto.* id (W9 cold approver); the advisory unknown is the open vulnerabilities, which no
// gate judges, never the vulnerability check gate a Stage may not run.
func UnknownSaid(u UnknownCheck) string {
	switch {
	case u == AdvisoryUnknown:
		return "the open vulnerabilities, which no gate judges here"
	case u.Gate == "":
		return u.Check
	case strings.HasPrefix(u.Check, "pacto."):
		return StepGateLabel(u.Gate)
	}
	return StepGateLabel(u.Gate) + " (" + u.Check + ")"
}

// AcceptsRefusal says why a does not name exactly the unknowns it accepts (AcceptsFor), each once, "" when it does: the
// ONE rule of what a decision record says it accepted. ApprovalRefusal asks it, so the promoter, the CLI, the dashboard
// and the recorder all refuse a decision that names less (UnknownsNotAccepted, naming each one left out) or more
// (NotAnUnknown: a Fail, a pass, a gate this Stage does not run or an unknown named twice is never accepted).
func AcceptsRefusal(st OperationStatus, a ApprovalSpec) (refusal.Code, string) {
	want := AcceptsFor(st, a.Decision)
	if twice := unknownsTwice(a.Accepts); len(twice) > 0 {
		return refusal.NotAnUnknown, "it accepts " + unknownsSaid(twice) + " more than once; name each unknown once"
	}
	if a.Decision == Reject && len(a.Accepts) > 0 {
		return refusal.NotAnUnknown, "it accepts " + unknownsSaid(a.Accepts) + ", but a reject accepts nothing"
	}
	// the advisory unknown is the dashboard's to ask (CheckAdvisory): accepted when named, never required here
	if extra := unknownsOutside(a.Accepts, append(slices.Clone(want), AdvisoryUnknown)); len(extra) > 0 {
		return refusal.NotAnUnknown, "it accepts " + unknownsSaid(extra) + ", which this change does not ask anyone to accept; only an Unknown is accepted"
	}
	if missing := unknownsOutside(want, a.Accepts); len(missing) > 0 {
		return refusal.UnknownsNotAccepted, "it does not name the unknowns it accepts: " + unknownsSaid(missing) + "; name each one (--accept-unknown)"
	}
	return "", ""
}

// unknownsOutside are the entries of us that set does not hold.
func unknownsOutside(us, set []UnknownCheck) []UnknownCheck {
	var out []UnknownCheck
	for _, u := range us {
		if !slices.Contains(set, u) {
			out = append(out, u)
		}
	}
	return out
}

// unknownsTwice are the entries us names more than once, each once.
func unknownsTwice(us []UnknownCheck) []UnknownCheck {
	var out []UnknownCheck
	for i, u := range us {
		if slices.Contains(us[:i], u) && !slices.Contains(out, u) {
			out = append(out, u)
		}
	}
	return out
}

// UnknownNames are us each as String names it (gate/check): the one way every surface writes an accepted unknown,
// the CLI flags, the refusals, the printed line and the record's index annotation (AcceptedAnnotation).
func UnknownNames(us []UnknownCheck) []string {
	out := make([]string, len(us))
	for i, u := range us {
		out[i] = u.String()
	}
	return out
}

// unknownsSaid is us comma-joined, each as String names it.
func unknownsSaid(us []UnknownCheck) string { return strings.Join(UnknownNames(us), ", ") }

// AcceptedAnnotation is what an approval record accepted as its index annotation (io.pacto.accepted): a JSON array of
// UnknownNames, so a check whose name holds a comma reads back whole; "" for none.
func AcceptedAnnotation(us []UnknownCheck) string {
	if len(us) == 0 {
		return ""
	}
	b, _ := json.Marshal(UnknownNames(us)) // a []string always marshals
	return string(b)
}

// Says reports whether the Approval a says what its signed record p says: the operation, the intent, the decision,
// the note and, entry for entry, the unknowns it accepted. The promoter counts a keyless Approval view only when it
// does, so a view that names less (or more) than its signed record accepted never counts.
func (p ApprovalPredicate) Says(a ApprovalSpec) bool {
	return p.Operation.UID == a.OperationUID && p.Operation.IntentDigest == a.IntentDigest && p.Decision == a.Decision &&
		p.Note == a.Note && slices.Equal(p.Accepted, a.Accepts)
}

// askUnknown is the ONE writer of an accepted unknown on a floor: it names v in f.Unknowns (once) and asks accept-unknown
// unless approve is asked already (approve is the stronger decision, never lowered). A plan holds on an Unknown through
// it (holdUnknown), and a floor a plan builds from its verdicts calls it per Unknown, so a floor that asks to accept an
// unknown always names each one.
func (f *Floor) askUnknown(v Verdict) {
	if u := (UnknownCheck{Gate: GateTypeOf(v), Check: v.Gate}); !slices.Contains(f.Unknowns, u) {
		f.Unknowns = append(f.Unknowns, u)
	}
	if f.Decision != Approve {
		f.Decision = AcceptUnknown
	}
}

// holdUnknown asks a person to accept the Unknown verdict v, adding why to a question already asked (holdFor's rule).
func holdUnknown(p *Plan, v Verdict, why, question string) {
	if p.Floor.Human {
		p.Question = why + ". " + p.Question
	} else {
		p.Floor.Human, p.Floor.Decision, p.Question = true, "", question
	}
	p.Floor.askUnknown(v)
}

// unknownsFloor is f asking a person about verdicts: accept-unknown, naming each Unknown but pacto.destructive (a
// destructive change always asks a person to approve it, which is no unknown), else approve.
func unknownsFloor(f Floor, verdicts []Verdict) Floor {
	for _, v := range verdicts {
		if v.Result == Unknown && v.Gate != GateDestructive {
			f.askUnknown(v)
		}
	}
	f.Decision = cmp.Or(f.Decision, Approve)
	return f
}
