package app

import (
	"cmp"
	"slices"
	"time"

	"github.com/trianalab/pacto/v4/internal/ci"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/diff"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/impact"
	"github.com/trianalab/pacto/v4/pkg/readiness"
	"github.com/trianalab/pacto/v4/pkg/vuln"
)

// rowDetail fills a row's detail from its impact answer: who the change
// affects, what changed, readiness before and after over the baseline oldB
// and the planned newB at now, and the changed service's compliance as snap
// read it. A renderer and an agent read these from the plan alone.
func rowDetail(r *ci.Row, res *impact.Result, oldB, newB *contract.Bundle, snap *fleet.FleetSnapshot, now time.Time) {
	r.Consumers, r.ConsumersTotal = rowConsumers(res.Consumers, snap)
	r.Changes = rowChanges(res)
	r.Readiness = readinessDelta(bundleReadiness(oldB), bundleReadiness(newB), now)
	key := fleet.NewServiceKeyDomain(contract.OCIDomain(r.Repository), res.Service)
	r.Compliance, r.Vulnerabilities = rowCompliance(snap, key), rowVulnerabilities(snap, key, r.BaselineDigest)
}

// rowVulnerabilities is the vulnerability verdict snap reads for the
// published revision of key at digest, the change's baseline: nil when no
// snapshot was read; unknown with notPublished when the snapshot holds no
// such revision, notRead when no evidence was read for it and vuln's reason
// when it is unknown; affected with its open vulnerabilities; else
// notAffected as of its last scan. Unknown is never read as notAffected.
func rowVulnerabilities(snap *fleet.FleetSnapshot, key fleet.ServiceKey, digest string) *ci.Vulnerabilities {
	if snap == nil {
		return nil
	}
	var rev *fleet.ContractRevision
	if s := snap.Services[key]; s != nil && digest != "" {
		for _, k := range s.Revisions {
			if r := snap.Revisions[k]; r != nil && r.Digest == digest {
				rev = r
			}
		}
	}
	if rev == nil {
		return &ci.Vulnerabilities{Status: ci.VulnUnknown, Reason: ci.VulnNotPublished}
	}
	v := &ci.Vulnerabilities{Status: ci.VulnUnknown, Reason: ci.VulnNotRead, Revision: rev.Version}
	sec := rev.Security
	if sec == nil {
		return v
	}
	v.LastScan = sec.LastScan
	open := sec.Open.Critical + sec.Open.High + sec.Open.Medium + sec.Open.Low + sec.Open.Unknown
	switch {
	case open > 0:
		v.Status, v.Reason, v.Open = ci.VulnAffected, "", open
	case sec.Status == vuln.SecurityScanned:
		v.Status, v.Reason = ci.VulnNotAffected, ""
	default:
		v.Reason = sec.Reason
	}
	return v
}

// rowConsumers maps the affected consumers, one per service (the strongest
// confidence, the worst verdict and every environment of its rows: impact
// names a consumer once per domain it sees it under), breaking first then
// unknown then compatible (stable within each), bounded to ci.MaxConsumers,
// and their total. Two rows are one service when they share name and
// domain, or when one sits in the default domain (a placeholder an inferred
// or observed-only row carries) and exactly one other names a real domain;
// one name under two real domains is two services.
func rowConsumers(cs []impact.AffectedConsumer, snap *fleet.FleetSnapshot) ([]ci.Consumer, int) {
	if len(cs) == 0 {
		return nil, 0
	}
	var out []ci.Consumer
	// Real domains first, so a default-domain row meets every real row of its name.
	for _, placeholder := range []bool{false, true} {
		for _, c := range cs {
			if (c.Domain == "") != placeholder {
				continue
			}
			next := ci.Consumer{Service: c.Service, Domain: c.Domain, Owner: c.Owner, OwnerKey: c.OwnerKey, Environments: environments(c.Targets, snap),
				Confidence: string(c.Confidence), Verdict: consumerVerdict(c), Required: c.Required}
			if i := sameConsumer(out, next); i >= 0 {
				out[i] = mergeConsumer(out[i], next)
			} else {
				out = append(out, next)
			}
		}
	}
	slices.SortStableFunc(out, func(a, b ci.Consumer) int { return verdictRank[a.Verdict] - verdictRank[b.Verdict] })
	return out[:min(len(out), ci.MaxConsumers)], len(out)
}

// sameConsumer is the index in out of the row c is the same service as:
// the row with its name and domain or, for c in the default domain, the one
// row of its name under a real domain; -1 when none matches or the default
// domain could be either of two real ones.
func sameConsumer(out []ci.Consumer, c ci.Consumer) int {
	match, n := -1, 0
	for i, o := range out {
		switch {
		case o.Service != c.Service:
		case o.Domain == c.Domain:
			return i
		case c.Domain == "":
			match, n = i, n+1
		}
	}
	if n == 1 {
		return match
	}
	return -1
}

// verdictRank orders the verdicts worst first.
var verdictRank = map[string]int{ci.VerdictBreaks: 0, ci.VerdictUnknown: 1, ci.VerdictCompatible: 2}

// confidenceRank orders the confidences strongest last; unknown and any
// other value rank lowest.
var confidenceRank = map[string]int{
	string(impact.ConfidenceInferred): 1, string(impact.ConfidenceDeclared): 2, string(impact.ConfidenceContractual): 3,
	string(impact.ConfidenceObserved): 4, string(impact.ConfidenceCorroborated): 5,
}

// mergeConsumer is two rows of one consumer as one: the strongest
// confidence, the worst verdict, every environment, required when either
// is and the first domain and owner either names.
func mergeConsumer(a, b ci.Consumer) ci.Consumer {
	if confidenceRank[b.Confidence] > confidenceRank[a.Confidence] {
		a.Confidence = b.Confidence
	}
	if verdictRank[b.Verdict] < verdictRank[a.Verdict] {
		a.Verdict = b.Verdict
	}
	a.Environments = slices.Compact(slices.Sorted(slices.Values(append(a.Environments, b.Environments...))))
	a.Required = a.Required || b.Required
	a.Domain = cmp.Or(a.Domain, b.Domain)
	if a.Owner == "" && a.OwnerKey == "" {
		a.Owner, a.OwnerKey = b.Owner, b.OwnerKey
	}
	return a
}

// consumerVerdict is breaks when the consumer requires a guarantee the new
// revision does not meet, its range rejects the new version or an event
// breaks it; compatible when its range accepts the new version; else
// unknown.
func consumerVerdict(c impact.AffectedConsumer) string {
	switch {
	case len(c.Unmet) > 0, c.CompatibilityVerdict == impact.CompatibilityIncompatible, c.Effect == "breaks":
		return ci.VerdictBreaks
	case c.CompatibilityVerdict == impact.CompatibilityCompatible:
		return ci.VerdictCompatible
	default:
		return ci.VerdictUnknown
	}
}

// environments are the sorted, distinct environments the targets run in,
// as snap names them; a target with no environment adds none.
func environments(targets []string, snap *fleet.FleetSnapshot) []string {
	var out []string
	for _, t := range targets {
		if tr := snapTarget(snap, t); tr != nil && tr.Environment != "" {
			out = append(out, tr.Environment)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// snapTarget is the target t of snap, nil when snap is nil or lacks it.
func snapTarget(snap *fleet.FleetSnapshot, t string) *fleet.TargetRecord {
	if snap == nil {
		return nil
	}
	return snap.Targets[fleet.TargetKey(t)]
}

// rowChanges groups the answer's three change sets; nil when all are empty.
func rowChanges(res *impact.Result) *ci.Changes {
	if len(res.BreakingChanges)+len(res.NonBreakingChanges)+len(res.PotentiallyBreakingChanges) == 0 {
		return nil
	}
	c := &ci.Changes{}
	c.Breaking, c.BreakingTotal = changeGroup(res.BreakingChanges)
	c.Compatible, c.CompatibleTotal = changeGroup(res.NonBreakingChanges)
	c.Unknown, c.UnknownTotal = changeGroup(res.PotentiallyBreakingChanges)
	return c
}

// changeGroup maps one change set, bounded to ci.MaxChanges, and its total.
func changeGroup(cs []diff.Change) ([]ci.Change, int) {
	var out []ci.Change
	for _, c := range cs[:min(len(cs), ci.MaxChanges)] {
		out = append(out, ci.Change{Path: c.Path, Type: c.Type.String(), Reason: c.Reason})
	}
	return out, len(cs)
}

// bundleReadiness is b's declared readiness, nil when b is nil or declares
// none.
func bundleReadiness(b *contract.Bundle) *contract.Readiness {
	if b == nil || b.Contract == nil {
		return nil
	}
	return b.Contract.Readiness
}

// readinessDelta is the readiness score of oldR and newR at now, the
// minimum score newR asks for (oldR's when newR declares none) and every
// check whose status changed, in newR's order then oldR's; nil when
// neither declares readiness.
func readinessDelta(oldR, newR *contract.Readiness, now time.Time) *ci.ReadinessDelta {
	before, after := readiness.Evaluate(oldR, now), readiness.Evaluate(newR, now)
	if before == nil && after == nil {
		return nil
	}
	d := &ci.ReadinessDelta{Before: readinessScore(before), After: readinessScore(after)}
	if d.Min = readinessMin(after); d.Min == nil {
		d.Min = readinessMin(before)
	}
	was, is := claimStatuses(oldR), claimStatuses(newR)
	for _, id := range claimIDs(newR, oldR) {
		if was[id] != is[id] {
			d.Checks = append(d.Checks, ci.ReadinessCheck{Name: id, Before: was[id], After: is[id]})
		}
	}
	return d
}

// readinessScore is r's score, nil when r is.
func readinessScore(r *readiness.Result) *int {
	if r == nil {
		return nil
	}
	return &r.Score
}

// readinessMin is r's minimum score, nil when r is.
func readinessMin(r *readiness.Result) *int {
	if r == nil {
		return nil
	}
	return &r.MinScore
}

// claimStatuses is each claim's status by id; empty for a nil r.
func claimStatuses(r *contract.Readiness) map[string]string {
	m := map[string]string{}
	if r != nil {
		for _, c := range r.Claims {
			m[c.ID] = c.Status
		}
	}
	return m
}

// claimIDs are the claim ids of each readiness in turn, each once.
func claimIDs(rs ...*contract.Readiness) []string {
	var ids []string
	for _, r := range rs {
		if r == nil {
			continue
		}
		for _, c := range r.Claims {
			if !slices.Contains(ids, c.ID) {
				ids = append(ids, c.ID)
			}
		}
	}
	return ids
}

// rowCompliance is the compliance snap reads for the service key: "" when
// no snapshot was read, unknown when it holds no record of the service,
// notRunning when its record lists no target, compliant, noncompliant,
// invalid or warning when the snapshot says so, and unknown otherwise (not
// evaluated, a reference or no status): unknown is never read as compliant.
func rowCompliance(snap *fleet.FleetSnapshot, key fleet.ServiceKey) string {
	if snap == nil {
		return ""
	}
	s := snap.Services[key]
	switch {
	case s == nil:
		return ci.ComplianceUnknown
	case len(s.Targets) == 0:
		return ci.ComplianceNotRunning
	}
	switch s.Status {
	case fleet.StatusCompliant:
		return ci.ComplianceCompliant
	case fleet.StatusNonCompliant:
		return ci.ComplianceNonCompliant
	case fleet.StatusInvalid:
		return ci.ComplianceInvalid
	case fleet.StatusWarning:
		return ci.ComplianceWarning
	default:
		return ci.ComplianceUnknown
	}
}
