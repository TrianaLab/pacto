package stats

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/runrecord"
)

// MetricNames is the closed list of numbers Behind can list the records of:
//   - breaking: one record per change a diff or impact run classified BREAKING
//   - protected: the newest gate record of each blocked change, the same
//     records as blocked; each carries the consumers it held back, where an
//     impact run judged them
//   - clear, blocked, unverified: the newest gate record of each change with
//     that verdict
//   - held, failed, rolledBack, verificationFailed: the operation records
//     counted in that rate's numerator
//   - changeFailures: the records the change failure rate counts, failed
//     promotes and succeeded rollbacks, so its drill lists exactly them
//   - promotions: the promote operations, the rate's denominator and the
//     Promotions figure
//   - leadTime: the first verified promotions that joined a publish record,
//     with those publish records
//   - coverage: the coverage records in the window
//   - backups: the backup operations, whatever their outcome: a data store's
//     own figure (unified audit R7-03), of which Backups.Count succeeded
var MetricNames = []string{"breaking", "protected", "changes", "clear", "blocked", "unverified", "held", "failed", "rolledBack", "verificationFailed", "changeFailures", "promotions", "leadTime", "coverage", "backups"}

// operationMetrics is, per operation metric, the one test of whether an operation counts: Behind lists the operations
// it keeps and environmentMetrics counts them without copying them (R16-12, RC23: a copy per metric, environment, group
// and bucket was 1.4 GB of one x1000 Metrics read).
var operationMetrics = map[string]func(runrecord.Record) bool{
	"held":               isHeld,
	"failed":             isFailed,
	"rolledBack":         isRolledBack,
	"verificationFailed": isVerificationFailed,
	"promotions":         func(r runrecord.Record) bool { return r.Type == opPromote },
	"backups":            func(r runrecord.Record) bool { return r.Type == opBackup },
}

// behindMetrics lists, per metric, the entries behind it among the window's
// entries; history is every visible record lead times join against.
var behindMetrics = map[string]func(entries, history []*Entry) []*Entry{
	"breaking":           breakingRecords,
	"protected":          gateRecords(runrecord.VerdictBlocked),
	"changes":            gateRecords(runrecord.VerdictClear, runrecord.VerdictBlocked, runrecord.VerdictUnverified),
	"clear":              gateRecords(runrecord.VerdictClear),
	"blocked":            gateRecords(runrecord.VerdictBlocked),
	"unverified":         gateRecords(runrecord.VerdictUnverified),
	"held":               operationRecords(operationMetrics["held"]),
	"failed":             operationRecords(operationMetrics["failed"]),
	"rolledBack":         operationRecords(operationMetrics["rolledBack"]),
	"verificationFailed": operationRecords(operationMetrics["verificationFailed"]),
	"changeFailures":     func(entries, _ []*Entry) []*Entry { return changeFailureRecords(operations(entries)) },
	"promotions":         operationRecords(operationMetrics["promotions"]),
	"leadTime":           leadTimeRecords,
	"coverage":           coverageRecords,
	"backups":            operationRecords(operationMetrics["backups"]),
}

// Behind is the visible records behind one metric in q's window, by the same
// visibility, dedupe and definitions as Aggregate, newest first. A non-empty
// environment keeps the records that count under it, as the environment
// group does; coverage is fleet-wide and ignores it. It does no I/O.
func Behind(set RecordSet, q Query, sc Scope, now time.Time, metric, environment string) ([]runrecord.Record, error) {
	return Prepare(set, sc, now).Behind(q, metric, environment)
}

// Behind is [Behind] over p's set, scope and instant: it shares p's
// visibility pass with p's Aggregate, so a records read that also states its
// metadata reads the set once (round 6 stress leg).
func (p *Prepared) Behind(q Query, metric, environment string) ([]runrecord.Record, error) {
	pick, ok := behindMetrics[metric]
	if !ok {
		return nil, fmt.Errorf("unknown metric %q: use one of %s", metric, strings.Join(MetricNames, ", "))
	}
	sel := p.visible(q.Service).in(q)
	entries := sel.inWindow
	if metric != "coverage" {
		entries = inEnvironment(entries, environment)
	}
	var out []runrecord.Record
	seen := map[string]bool{}
	for _, e := range pick(entries, sel.history) {
		if !seen[e.Record.ID] {
			seen[e.Record.ID] = true
			out = append(out, e.Record)
		}
	}
	slices.SortFunc(out, func(a, b runrecord.Record) int {
		return cmp.Or(b.RecordedAt.Compare(a.RecordedAt), strings.Compare(a.ID, b.ID))
	})
	return out, nil
}

// inEnvironment is the entries that count under environment ("" every one):
// EnvironmentUnknown keeps those that name none, any other name those that
// name it.
func inEnvironment(entries []*Entry, environment string) []*Entry {
	if environment == "" {
		return entries
	}
	return slices.DeleteFunc(slices.Clone(entries), func(e *Entry) bool {
		env, _, ok := environmentOf(e.Record)
		if !ok {
			return environment != EnvironmentUnknown
		}
		return env != environment
	})
}

// breakingRecords is the newest BREAKING record of each change.
func breakingRecords(entries, _ []*Entry) []*Entry {
	var out []*Entry
	for _, recs := range changesOf(entries) {
		var best *Entry
		for i := range recs {
			if recs[i].Record.Classification == classificationBreaking && (best == nil || newer(recs[i], best)) {
				best = recs[i]
			}
		}
		if best != nil {
			out = append(out, best)
		}
	}
	return out
}

// gateRecords is the newest gate record of each change whose verdict is one
// of verdicts.
func gateRecords(verdicts ...string) func(entries, _ []*Entry) []*Entry {
	return func(entries, _ []*Entry) []*Entry {
		var out []*Entry
		for _, recs := range changesOf(entries) {
			if g := newestGate(recs); g != nil && slices.Contains(verdicts, g.Record.Gate.Verdict) {
				out = append(out, g)
			}
		}
		return out
	}
}

// operations is the operation entries that count under an environment, as
// environmentMetrics counts them.
func operations(entries []*Entry) []*Entry {
	var out []*Entry
	for _, e := range entries {
		if _, _, ok := environmentOf(e.Record); ok && e.Record.Kind == runrecord.KindOperation {
			out = append(out, e)
		}
	}
	return out
}

// operationRecords is the operations a rate's numerator counts.
func operationRecords(counts func(runrecord.Record) bool) func(entries, _ []*Entry) []*Entry {
	return func(entries, _ []*Entry) []*Entry {
		return slices.DeleteFunc(operations(entries), func(e *Entry) bool { return !counts(e.Record) })
	}
}

// changeFailureRecords is each failed change once (unified audit R7-03): a
// failed promote, and a succeeded rollback unless it undoes a failed
// promote of the same Stage among ops (its from is that promote's to), so a
// promote that failed and the rollback that undid it count as one change
// failure. The change failure rate and its drill both read it.
func changeFailureRecords(ops []*Entry) []*Entry {
	stage := func(r runrecord.Record) string {
		if r.Stage == nil {
			return ""
		}
		return r.Stage.Namespace + "/" + r.Stage.Name
	}
	undone := map[string]bool{}
	for _, e := range ops {
		if isFailed(e.Record) && e.Record.To != "" {
			undone[stage(e.Record)+"@"+e.Record.To] = true
		}
	}
	return slices.DeleteFunc(slices.Clone(ops), func(e *Entry) bool {
		r := e.Record
		return !isFailed(r) && (!isRolledBack(r) || (r.From != "" && undone[stage(r)+"@"+r.From]))
	})
}

// leadTimeRecords is each joined first promotion and its publish record.
func leadTimeRecords(entries, history []*Entry) []*Entry {
	var out []*Entry
	for _, j := range joinPromotes(operations(entries), indexHistory(history)) {
		if j.pub != nil {
			out = append(out, j.op, j.pub)
		}
	}
	return out
}

func coverageRecords(entries, _ []*Entry) []*Entry {
	_, coverage := splitKind(entries, runrecord.KindCoverage)
	return coverage
}

// LeadSeconds is the lead time, in seconds, of each first promotion behind
// leadTime in q's window (and environment, when set), by its record ID: the
// one join leadTimeRecords lists and the lead-time figure counts, so a drill
// row shows its own duration and its header the figure of its own rows
// (unified audit R7-03, RC13).
func (p *Prepared) LeadSeconds(q Query, environment string) map[string]int64 {
	v := p.visible(q.Service)
	entries := inEnvironment(v.in(q).inWindow, environment)
	out := map[string]int64{}
	for _, j := range joinPromotes(operations(entries), v.index()) {
		if j.pub != nil {
			out[j.op.Record.ID] = j.lead
		}
	}
	return out
}

// LeadTimeOf is the nearest-rank p50 and p90 of leads in seconds, with
// unjoined promotions said beside them; unknown when leads is empty.
func LeadTimeOf(leads []int64, unjoined int) LeadTime {
	return leadTimeOf(leadSample{leads: slices.Clone(leads), unjoined: unjoined})
}
