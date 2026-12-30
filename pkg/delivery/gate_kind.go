package delivery

import (
	"cmp"
	"slices"
	"strings"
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

// stepGateTypes are every step gate type, the ones a gate block can draw as.
var stepGateTypes = []string{StepGateCheck, StepGateImpact, StepGateReadiness, StepGatePerson, StepGateVerify, StepGateSoak, StepGateVuln,
	StepGateBudget, StepGateWaves, StepGatePolicy, StepGateWindow, StepGateExternal, StepGateRuntime}

// GateBlockDrawnAs is the step gate type each gate block type (policy.schema.json) draws as when it is not its own
// name: the ONE record of it (facts.GateKinds.DrawnAs is this map).
var GateBlockDrawnAs = map[string]string{"approval": StepGatePerson, gateTypeVulnerability: StepGateVuln, "progressive": StepGateWaves}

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
	Gate  string `json:"gate,omitempty"`
	Check string `json:"check"`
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
