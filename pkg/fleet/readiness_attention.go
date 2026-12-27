package fleet

import (
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/readiness"
)

// The readiness attention codes. They are the strings the delivery
// readiness gate uses for the same facts; pkg/fleet does not import
// pkg/delivery, so it spells them here.
const (
	codeReadinessBelow   = "READINESS_BELOW_MINIMUM"
	codeReadinessExpired = "READINESS_EVIDENCE_EXPIRED"
)

// readinessAttention reports, for the owning team, each service whose
// current revision's readiness is below its minimum or whose evidence
// expired: the warnings of the readiness part of its status strip.
func (q *Query) readinessAttention() []AttentionItem {
	var out []AttentionItem
	for _, s := range q.snap.Services {
		r := q.currentRevision(s)
		if s.Template || s.Inferred() || r == nil {
			continue
		}
		p := q.revisionReadiness(r)
		if p.State != PartWarn {
			continue
		}
		it := AttentionItem{
			Entity: *p.Drill, Service: string(s.Key), Label: p.Drill.Label, NextAction: editContract(),
			Severity: severityWarning, Code: p.Code, Category: categoryReadiness, Source: r.Source, Reason: p.Reason,
			Summary:  "Readiness evidence expired",
			NextStep: "Renew the readiness evidence in the contract of " + s.Name + ", move readiness.expires forward and run pacto ci",
		}
		if p.Code == codeReadinessBelow {
			it.Score, it.MinScore = p.Score, p.MinScore
			it.Summary = "Readiness is below its minimum"
			it.NextStep = "Raise the readiness score in the contract of " + s.Name + " to its minimum and run pacto ci"
			if len(p.Checks) > 0 {
				it.Check = p.Checks[0]
				it.NextStep = "Add evidence for the " + it.Check + " check to the contract of " + s.Name + " and run pacto ci"
			}
		}
		out = append(out, it)
	}
	return out
}

// missingChecks are the ids of the counted checks that earn less than their
// full weight, in contract order.
func missingChecks(res *readiness.Result) []string {
	var out []string
	for _, c := range res.Checks {
		if !c.Excluded && c.Status != contract.StatusDone {
			out = append(out, c.ID)
		}
	}
	return out
}

// expiredReason words an expired readiness assessment: how long ago it
// expired as of asOf, or that its expiry date cannot be read.
func expiredReason(expires string, asOf time.Time) string {
	d, err := time.ParseInLocation(time.DateOnly, expires, time.UTC)
	if err != nil || d.Format(time.DateOnly) != expires {
		return "readiness evidence counts as expired: its expiry date " + expires + " is no valid date"
	}
	today := asOf.UTC().Truncate(24 * time.Hour)
	// The assessment counts through the end of its expiry day, so an expired
	// one ended at least one calendar day before asOf.
	return "readiness evidence expired " + itoaDays(max(int(today.Sub(d).Hours()/24), 1)) + " ago"
}
