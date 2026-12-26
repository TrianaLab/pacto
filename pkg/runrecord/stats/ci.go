package stats

import (
	"slices"
	"time"

	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/runrecord"
)

// CIRunsOf is the impact and publish runs of set as sc lets the caller see
// them, per service, newest first and at most fleet.MaxCIRunsPerService,
// for the fleet to join to repositories. A record dated past now plus
// MaxClockSkew is dropped and counted as malformed; a skipped or cut read, a
// missing repository or a dropped record makes the answer partial.
func CIRunsOf(set RecordSet, sc Scope, now time.Time) *fleet.CIRuns {
	visible, skipped, _, _, _ := visibleEntries(set.Entries, set.Skipped, "", sc)
	current, future := notFuture(visible, now)
	skipped.Malformed += future
	out := &fleet.CIRuns{Runs: map[string][]fleet.CIRun{}, Completeness: fleet.CompletenessComplete}
	for _, e := range dedupe(current) {
		r := e.Record
		if r.Kind != runrecord.KindImpact && r.Kind != runrecord.KindPublish {
			continue
		}
		runURL, _ := runrecord.CleanRunURL(r.CIRunURL) // an unsigned record's link is served only by the rule pacto ci writes it by
		out.Runs[r.Service] = append(out.Runs[r.Service], fleet.CIRun{
			Kind: r.Kind, Service: r.Service, Repository: r.Repository, Ref: r.Ref, State: runState(r),
			At: r.RecordedAt, RunURL: runURL, BundleDigest: r.BundleDigest,
		})
	}
	for name, runs := range out.Runs {
		slices.SortStableFunc(runs, func(a, b fleet.CIRun) int { return b.At.Compare(a.At) })
		out.Runs[name] = runs[:min(len(runs), fleet.MaxCIRunsPerService)]
	}
	for _, l := range []*fleet.Limitation{
		skippedLimitation(skipped, future),
		truncatedLimitation(set.Truncated, truncatedService(set.TruncatedAnchor, current), set.UnreadAnchors, sc.Restricted),
		limitationIf(set.RepositoryMissing, LimitationRepositoryMissing, "the stats repository was not found, so no CI run record was read"),
	} {
		if l != nil {
			out.Limitations = append(out.Limitations, *l)
		}
	}
	if len(out.Limitations) > 0 {
		out.Completeness = fleet.CompletenessPartial
	}
	return out
}

// runState is the plan state a run reached: an impact run's gate verdict (a
// refused gate or none read as blocked and unverified), blocked for a
// refused publish and nothing for a publish that only dates a revision.
func runState(r runrecord.Record) string {
	verdict := ""
	if r.Gate != nil {
		verdict = r.Gate.Verdict
	}
	switch {
	case verdict == runrecord.VerdictRefused, verdict == runrecord.VerdictBlocked, r.Kind == runrecord.KindPublish && r.Outcome == runrecord.OutcomeRefused:
		return fleet.PlanBlocked
	case r.Kind == runrecord.KindPublish:
		return ""
	case verdict == runrecord.VerdictClear:
		return fleet.PlanClear
	default:
		return fleet.PlanUnverified
	}
}
