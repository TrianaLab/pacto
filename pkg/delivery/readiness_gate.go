package delivery

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/readiness"
)

// GateReadiness holds a promote into a production Stage, and refuses a raise
// of a production Stage to an automatic level, whose contract does not
// declare a passing readiness.
const GateReadiness = "pacto.readiness"

// The stable codes of a pacto.readiness verdict, in its citation ("code" and,
// for an Unknown, "status"). 512-S7's catalog folds these.
const (
	// CodeReadinessUnknown: the readiness cannot be read, so it never passes.
	CodeReadinessUnknown = "READINESS_UNKNOWN"
	// CodeReadinessBelowMinimum: the declared readiness is below minScore or
	// expired.
	CodeReadinessBelowMinimum = "READINESS_BELOW_MINIMUM"
	// CodeGateUnverified is the plan status of a gate that could not be
	// verified.
	CodeGateUnverified = "GATE_UNVERIFIED"
)

// maxReadinessIDs bounds the claim ids a readiness verdict names.
const maxReadinessIDs = 16

// ReadinessVerdict judges the readiness c declares at now. A readiness that
// cannot be read (no contract, none declared, only deferred claims or no
// clock) is Unknown and never passes; one below minScore or expired fails,
// naming the claims that are missing or expired. The claims are declared
// attestations Pacto does not check, so every verdict cites
// provenance=declared.
func ReadinessVerdict(c *contract.Contract, now time.Time) Verdict {
	unknown := func(why string) Verdict {
		return Verdict{Gate: GateReadiness, Phase: "pre", Result: Unknown, Message: why,
			Citation: map[string]string{"code": CodeReadinessUnknown, "status": CodeGateUnverified, "provenance": "declared"}}
	}
	switch {
	case c == nil:
		return unknown("the contract cannot be read, so its readiness is unknown")
	case c.Readiness == nil || len(c.Readiness.Claims) == 0:
		return unknown("the contract declares no readiness")
	case now.IsZero():
		return unknown("Pacto has no clock to judge the readiness expiry by")
	}
	r := readiness.Evaluate(c.Readiness, now)
	if r.DoneCount+r.PartialCount+r.NotDoneCount == 0 {
		return unknown("the contract declares only deferred readiness claims")
	}
	score, minScore := strconv.Itoa(r.Score), strconv.Itoa(r.MinScore)
	v := Verdict{Gate: GateReadiness, Phase: "pre", Result: Pass,
		Citation: map[string]string{"score": score, "minScore": minScore, "provenance": "declared"},
		Message:  "declared readiness " + score + " meets minScore " + minScore + " (claims are declared, Pacto does not check their evidence)"}
	if r.Passing {
		return v
	}
	v.Result, v.Citation["code"] = Fail, CodeReadinessBelowMinimum
	key, ids := "missing", claimIDs(r, func(c readiness.CheckResult) bool { return c.Status != contract.StatusDone })
	v.Message = "readiness " + score + " is below minScore " + minScore
	if r.Expired {
		key, ids = "expired", claimIDs(r, func(readiness.CheckResult) bool { return true })
		v.Message = "readiness expired on " + cmp.Or(r.Expires, "an unreadable date")
	}
	v.Citation[key] = strings.Join(ids, ",")
	v.Message += " (" + key + ": " + strings.Join(ids, ", ") + ")"
	return v
}

// claimIDs are the ids of the claims that are not deferred and match keep,
// sorted and capped at maxReadinessIDs.
func claimIDs(r *readiness.Result, keep func(readiness.CheckResult) bool) []string {
	var ids []string
	for _, c := range r.Checks {
		if !c.Excluded && keep(c) {
			ids = append(ids, c.ID)
		}
	}
	slices.Sort(ids)
	return ids[:min(len(ids), maxReadinessIDs)]
}

// productionStage says whether the planned Stage is production: its
// environment is (ProductionEnvironment over in.ProductionEnvironments, so a
// zero policy still gates production and prod), or it has an upstream and no
// listed Stage takes candidates from it, so it ends its service's chain. A
// single Stage with no upstream is not production by the chain rule, and
// neither is a temporary one (the incoming contract says so) nor one named
// development or staging (or a dash-separated part of
// its name is): in a ladder that spans clusters its downstream may sit in
// another cluster, so ending the local chain says nothing. unknown says why
// Pacto cannot tell: the policy or the Stages could not be read.
// ponytail: the chain rule needs the Stage itself in in.Stages; a caller that
// lists no Stages gets only the name rule. Only the canonical development and
// staging names are exempt; other pre-production names that end a local chain
// still read as production.
func productionStage(in PlanInput) (production bool, unknown string) {
	if ProductionEnvironment(in.Stage.Environment, in.ProductionEnvironments) {
		return true, ""
	}
	c := in.Stage.Candidates
	hasUpstream := c.UpstreamStage != nil || c.UpstreamRecords != nil
	switch {
	case in.ProductionUnknown != "":
		return false, in.ProductionUnknown
	case !hasUpstream || preProductionEnvironment(in.Stage.Environment) || temporaryEnvironment(in):
		return false, ""
	case in.StagesErr != nil:
		return false, "the Stages cannot be listed: " + in.StagesErr.Error()
	}
	i := slices.IndexFunc(in.Stages, func(s StageObject) bool {
		return s.Metadata.Name == in.Spec.Stage && s.Spec.Service.Name == in.Stage.Service.Name && s.Spec.Environment == in.Stage.Environment
	})
	if i < 0 {
		return false, ""
	}
	self := in.Stages[i].Metadata
	return !slices.ContainsFunc(in.Stages, func(s StageObject) bool {
		u := s.Spec.Candidates.UpstreamStage
		return u != nil && u.Name == self.Name && cmp.Or(u.Namespace, s.Metadata.Namespace) == self.Namespace
	}), ""
}

// temporaryEnvironment says whether the incoming contract declares the
// planned Stage's environment temporary: one never ends a ladder.
func temporaryEnvironment(in PlanInput) bool {
	return in.To.Bundle != nil && in.To.Bundle.Contract != nil && environment(in.To, in.Stage.Environment).Lifetime == contract.EnvironmentTemporary
}

// preProductionEnvironment says whether name, or a dash-separated part of
// it, canonicalizes to development or staging.
func preProductionEnvironment(name string) bool {
	return slices.ContainsFunc(append(strings.Split(name, "-"), name), func(n string) bool {
		c := canonicalEnvironment(n)
		return c == "development" || c == "staging"
	})
}

// readinessVerdictFor is the pacto.readiness verdict of c on the planned Stage,
// and false when the Stage is not production. Where Pacto cannot tell whether
// it is, a readiness that does not pass is Unknown, never Fail or absent.
func readinessVerdictFor(in PlanInput, c *contract.Contract) (Verdict, bool) {
	prod, unknown := productionStage(in)
	if !prod && unknown == "" {
		return Verdict{}, false
	}
	v := ReadinessVerdict(c, in.Now)
	if !prod && v.Result != Pass {
		v.Result, v.Message = Unknown, "Pacto cannot tell whether "+in.Stage.Environment+" is production: "+unknown
		v.Citation = map[string]string{"code": CodeReadinessUnknown, "status": CodeGateUnverified, "provenance": "declared"}
	}
	return v, true
}

// readinessGate plans pacto.readiness on a promote into a production Stage,
// over the incoming contract. ok is false when it failed: the plan is
// rejected and nobody is asked. unread says what Pacto cannot tell, for a
// person to accept.
func readinessGate(in PlanInput, p *Plan) (ok bool, unread string) {
	var c *contract.Contract
	if in.To.Bundle != nil {
		c = in.To.Bundle.Contract
	}
	v, gated := readinessVerdictFor(in, c)
	if !gated {
		return true, ""
	}
	p.Verdicts = append(p.Verdicts, v)
	switch v.Result {
	case Fail:
		return false, ""
	case Unknown:
		return true, v.Message
	}
	return true, ""
}

// raiseReadinessRefusal is why raising a production Stage to an automatic
// level is refused because the running contract's readiness does not pass,
// or "". The readiness verdict is planned beside the autonomy one.
func raiseReadinessRefusal(in PlanInput, to Level, p *Plan) string {
	if !to.Automatic() {
		return ""
	}
	var c *contract.Contract
	if in.From.Bundle != nil {
		c = in.From.Bundle.Contract
	}
	v, gated := readinessVerdictFor(in, c)
	if !gated || v.Result == Pass {
		return ""
	}
	p.Verdicts = append(p.Verdicts, v)
	return "raising " + in.Spec.Stage + " to " + string(to) + " needs a passing readiness: " + v.Message
}
