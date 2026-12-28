package delivery

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// DeclaredGate is one gate block the platform map's ladder step lists for
// the Stage a promote goes into: its block name, Ref the repo@digest of the
// signed declaration it was read from, its Values, and Unread why it could
// not be read. Judged is the verdict a built-in judge the caller runs gave
// it (pacto.runtime on the upstream Stage, for a runtime gate); nil leaves
// that gate Unknown.
type DeclaredGate struct {
	Name, Ref string
	Values    map[string]any
	Unread    string
	Judged    *Verdict
}

// conflictWindowClosed prefixes the conflict a closed change window adds:
// the promote waits until the window opens.
const conflictWindowClosed = "ChangeWindowClosed: "

// declaredGates plans each gate block in.DeclaredGates names as a verdict
// cited by the block: readiness, impact and runtime through the built-in
// judges, approval as a hold the listed approvers answer (never the
// requester), window against in.Now, vulnerability as pacto.vulnerabilities does,
// progressive through the waves (WavePending waits,
// WaveFailed asks a person to approve), and policy and external Unknown
// until their evaluators exist. An Unknown asks a person to accept
// it, so an unknown gate never passes on its own; a closed window waits. A
// promote another gate already failed plans none: it is refused anyway.
func declaredGates(ctx context.Context, in PlanInput, p *Plan) {
	if slices.ContainsFunc(p.Verdicts, Verdict.Refuses) {
		return
	}
	for _, g := range in.DeclaredGates {
		v := declaredVerdict(ctx, in, p, g)
		v.Gate, v.Phase = g.Name, "pre"
		if v.Citation == nil {
			v.Citation = map[string]string{}
		}
		v.Citation["block"], v.Citation["type"] = g.Ref, gateType(g)
		if gateType(g) == "approval" {
			// The approvers count whatever TeamNarrowing says (mayAnswer).
			v.Citation["approvers"] = strings.Join(stringList(g.Values["approvers"]), "\n")
		}
		p.Verdicts = append(p.Verdicts, v)
		switch {
		case v.Citation["code"] == string(refusal.ErrorBudgetLow):
			holdFor(p, Approve, "the gate "+g.Name+": "+v.Message, "The gate "+g.Name+": "+v.Message+". Approve "+RevisionWord(p)+"?")
		case v.Result != Unknown:
		case v.Citation["window"] == "closed":
			p.Conflicts = append(p.Conflicts, conflictWindowClosed+g.Name+": "+v.Message)
		case v.Citation["code"] == string(refusal.WavePending):
			p.Conflicts = append(p.Conflicts, conflictWavePending+g.Name+": "+v.Message)
		case v.Citation["code"] == string(refusal.WaveFailed):
			holdFor(p, Approve, "the gate "+g.Name+": "+v.Message, "The gate "+g.Name+": "+v.Message+". Approve the next wave of "+short(p.To)+"?")
		case gateType(g) == "approval":
			holdFor(p, Approve, "the gate "+g.Name+" "+v.Message, "The gate "+g.Name+" "+v.Message+". Approve "+RevisionWord(p)+"?")
			for _, a := range stringList(g.Values["approvers"]) {
				if !slices.Contains(p.Floor.Owners, a) {
					p.Floor.Owners = append(p.Floor.Owners, a)
				}
			}
		default:
			holdFor(p, AcceptUnknown, "the gate "+g.Name+" is unknown: "+v.Message, "The gate "+g.Name+" is unknown: "+v.Message+". Accept the unknown?")
		}
	}
}

// gateTypeVulnerability is the type of a gate block pacto.vulnerabilities
// judges.
const gateTypeVulnerability = "vulnerability"

// gateType is the type g declares, "" when it was not read.
func gateType(g DeclaredGate) string {
	t, _ := g.Values["type"].(string)
	return t
}

// declaredVerdict judges g; the caller names and cites it.
func declaredVerdict(ctx context.Context, in PlanInput, p *Plan, g DeclaredGate) Verdict {
	unknown := func(why string) Verdict { return Verdict{Result: Unknown, Message: why} }
	if g.Unread != "" {
		return unknown(g.Unread)
	}
	switch gateType(g) {
	case "readiness":
		return readinessAtLeast(in, g)
	case "impact":
		i := slices.IndexFunc(p.Verdicts, func(v Verdict) bool { return v.Gate == GateImpact })
		if i < 0 {
			return unknown("pacto.impact did not run, so the impact is unknown")
		}
		v := p.Verdicts[i]
		return Verdict{Result: v.Result, Message: "pacto.impact: " + v.Message, Citation: map[string]string{"impact": v.Citation["impact"], "classification": v.Citation["classification"]}}
	case "runtime":
		if g.Judged == nil {
			return unknown("pacto.runtime could not judge the version on the upstream Stage")
		}
		return Verdict{Result: g.Judged.Result, Message: "pacto.runtime on the upstream Stage: " + g.Judged.Message, Citation: g.Judged.Citation}
	case "approval":
		approvers := stringList(g.Values["approvers"])
		count := max(number(g.Values["count"]), 1)
		if count > len(approvers) {
			// ponytail: the promoter counts one approval per listed approver.
			return Verdict{Result: Fail, Message: fmt.Sprintf("asks for %s from %s, which the promoter cannot count: list %s", words.Count(count, "approval", "approvals"), words.Count(len(approvers), "approver", "approvers"), words.Count(count, "approver", "approvers"))}
		}
		return unknown("holds until " + strings.Join(approvers, ", ") + " approve, never the requester")
	case "window":
		return windowVerdict(g.Values, in.Now)
	case "progressive":
		return progressiveVerdict(ctx, in, p, g)
	case gateTypeVulnerability:
		return vulnerabilityVerdict(ctx, in, VulnerabilityGateOf(g.Values))
	}
	return unknown("Pacto has no evaluator for a " + gateType(g) + " gate yet, so it is unknown")
}

// VulnerabilityGateOf is the pacto.vulnerabilities tuning a vulnerabilities
// gate block declares: the same fields as a Stage's gates.vulnerabilities,
// judged by the same evaluator, so the gate reads the same on the map step
// and on one Stage.
func VulnerabilityGateOf(values map[string]any) VulnerabilityGate {
	sev, _ := values["minSeverity"].(string)
	age, _ := values["maxScanAge"].(string)
	return VulnerabilityGate{MinSeverity: sev, MaxScanAge: age}
}

// progressiveVerdict judges a progressive gate's waves as pacto.waves does,
// putting them on the plan unless pacto.waves did. Once its waves pass, a
// gate that declares a budget judges the error budget read from its
// budgetSource as pacto.errorbudget does, putting it on the plan unless
// pacto.errorbudget did.
func progressiveVerdict(ctx context.Context, in PlanInput, p *Plan, g DeclaredGate) Verdict {
	v, w := wavesVerdict(in, wavesGateOf(g.Values))
	if p.Waves == nil {
		p.Waves = w
	}
	if _, budget := g.Values["budget"]; !budget || v.Result != Pass {
		return v
	}
	source, _ := g.Values["budgetSource"].(string)
	bv, b := budgetVerdict(ctx, in, number(g.Values["budget"]), source)
	if p.ErrorBudget == nil {
		p.ErrorBudget = b
	}
	maps.Copy(bv.Citation, v.Citation)
	bv.Message = v.Message + "; " + bv.Message
	return bv
}

// readinessAtLeast judges the incoming contract's declared readiness score
// against the gate's minScore.
func readinessAtLeast(in PlanInput, g DeclaredGate) Verdict {
	var v Verdict
	if in.To.Bundle != nil {
		v = ReadinessVerdict(in.To.Bundle.Contract, in.Now)
	} else {
		v = ReadinessVerdict(nil, in.Now)
	}
	score, err := strconv.Atoi(v.Citation["score"])
	least := number(g.Values["minScore"])
	if err != nil {
		return Verdict{Result: Unknown, Message: "pacto.readiness: " + v.Message}
	}
	out := Verdict{Result: Pass, Message: fmt.Sprintf("declared readiness %d meets the gate's minScore %d", score, least),
		Citation: map[string]string{"score": v.Citation["score"], "minScore": strconv.Itoa(least), "provenance": "declared"}}
	if score < least {
		out.Result, out.Message = Fail, fmt.Sprintf("declared readiness %d is below the gate's minScore %d", score, least)
	}
	return out
}

// windowVerdict is Pass when now falls inside the window's days and hours
// in its time zone and outside every freeze, else Unknown cited
// window=closed so the promote waits; a zone or clock Pacto cannot read is
// plain Unknown.
func windowVerdict(values map[string]any, now time.Time) Verdict {
	tz, _ := values["timezone"].(string)
	loc, err := ianaZone(tz)
	switch {
	case now.IsZero():
		return Verdict{Result: Unknown, Message: "Pacto has no clock to judge the change window by"}
	case err != nil:
		return Verdict{Result: Unknown, Message: "the time zone " + tz + " cannot be read: " + err.Error()}
	}
	closed := func(why string) Verdict {
		return Verdict{Result: Unknown, Message: why + ": the change waits until the window opens", Citation: map[string]string{"window": "closed"}}
	}
	freezes, _ := values["freezes"].([]any)
	for _, f := range freezes {
		m, _ := f.(map[string]any)
		from, to := instant(m["from"]), instant(m["to"])
		if !now.Before(from) && now.Before(to) {
			why := "a freeze runs until " + to.Format(time.RFC3339)
			if r, _ := m["reason"].(string); r != "" {
				why += " (" + r + ")"
			}
			return closed(why)
		}
	}
	local := now.In(loc)
	day := strings.ToLower(local.Weekday().String()[:3])
	if days := stringList(values["days"]); len(days) > 0 && !slices.Contains(days, day) {
		return closed("the window is closed on " + day + " in " + tz)
	}
	if hours, _ := values["hours"].(string); hours != "" {
		start, end, _ := strings.Cut(hours, "-")
		at := local.Format("15:04")
		open := start <= at && at < end
		if end <= start { // overnight
			open = at >= start || at < end
		}
		if !open {
			return closed("the window opens " + hours + " in " + tz + ", and it is " + at)
		}
	}
	return Verdict{Result: Pass, Message: "inside the change window (" + tz + ")"}
}

// ianaZone is the IANA time zone tz names: "" and "Local", which
// LoadLocation reads as UTC or the promoter's own zone, are refused.
func ianaZone(tz string) (*time.Location, error) {
	if tz == "" || tz == "Local" {
		return nil, errors.New("a change window names an IANA time zone such as Europe/Madrid")
	}
	return time.LoadLocation(tz)
}

// stringList is v as a list of strings, nil when it is not one.
func stringList(v any) []string {
	var out []string
	l, _ := v.([]any) // decoded values: YAML and JSON lists are []any
	for _, x := range l {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// number is v as an int: YAML decodes integers as int, JSON as float64.
func number(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case float64:
		return int(n)
	}
	return 0
}

// instant is v as a time: YAML may decode a timestamp as time.Time, JSON
// leaves it an RFC 3339 string; zero when it is neither.
func instant(v any) time.Time {
	if t, ok := v.(time.Time); ok {
		return t
	}
	s, _ := v.(string)
	t, _ := time.Parse(time.RFC3339, s)
	return t
}
