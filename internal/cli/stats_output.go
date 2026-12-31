package cli

import (
	"fmt"
	"io"
	"math"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/runrecord"
	"github.com/trianalab/pacto/v5/pkg/runrecord/stats"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// printStats prints a stats answer as JSON or text. Text says every
// limitation on stderr, so a partial answer never reads as complete.
func printStats(cmd *cobra.Command, st *stats.Stats, format string) error {
	return formatResult(cmd, format, st, func() error {
		w := cmd.OutOrStdout()
		_, _ = fmt.Fprintln(w, statsHeader(st))
		if st.Totals == nil {
			// No records is a sentence, never a table of zeros.
			for _, l := range st.Limitations {
				switch l.Code {
				case stats.LimitationNoRecords, stats.LimitationRepositoryMissing, stats.LimitationOnlyCoverage:
					_, _ = fmt.Fprintln(w, l.Message)
				}
			}
		} else {
			printStatsGroups(w, st)
			printByActor(w, st.Totals.ByActor)
			printStatsEnvironments(w, st.Totals.Environments)
		}
		if st.Coverage != nil {
			_, _ = fmt.Fprintln(w, coverageText(st.Coverage))
		}
		printFeedback(w, st.Feedback)
		warnPartial(cmd, fleet.Meta{AsOf: st.AsOf, Completeness: st.Completeness, Limitations: st.Limitations})
		return nil
	}, nil)
}

func statsHeader(st *stats.Stats) string {
	h := fmt.Sprintf("asOf %s  window %s to %s  records %d read, %d skipped (%s)  %s",
		st.AsOf.Format(time.RFC3339), st.Window.Since.Format(time.RFC3339), st.Window.Until.Format(time.RFC3339),
		st.RecordsRead, st.Skipped.Total(), st.Completeness, st.Provenance)
	if a := st.Attribution; a != nil {
		h += fmt.Sprintf("; %s %s as of %s", st.By, a.Provenance, a.AsOf.Format(time.RFC3339))
	}
	return h
}

// printStatsGroups prints one row per group, or one row of totals when the
// answer has no groups.
func printStatsGroups(w io.Writer, st *stats.Stats) {
	by, rows := "TOTAL", []stats.Group{{Label: "all", Metrics: *st.Totals}}
	if st.By != "" {
		by, rows = strings.ToUpper(st.By), st.Groups
	}
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintf(tw, "%s\tBREAKING CAUGHT\tCONSUMERS PROTECTED\tCLEAR\tBLOCKED\tUNVERIFIED\n", by)
	for _, g := range rows {
		m := g.Metrics
		_, _ = fmt.Fprintf(tw, "%s\t%d (%s)\t%d (%d unknown)\t%d\t%d\t%d\n", g.Label,
			m.BreakingCaught.Distinct, words.Count(m.BreakingCaught.Runs, "run", "runs"), m.ConsumersProtected.Count, m.ConsumersProtected.Unknown,
			m.Gates.Clear, m.Gates.Blocked, m.Gates.Unverified)
	}
	_ = tw.Flush()
}

// printByActor prints the runs by who acted; unknown is said apart, never
// folded into human.
func printByActor(w io.Writer, b *stats.ByActor) {
	if b != nil {
		_, _ = fmt.Fprintf(w, "runs by actor: human %d, agent %d, controller %d, emergency access %d, unknown %d\n", b.Human, b.Agent, b.Controller, b.BreakGlass, b.Unknown)
	}
}

// printFeedback prints the agents' pacto_feedback reports, apart from every
// run, one line per tool or prompt.
func printFeedback(w io.Writer, f *stats.Feedback) {
	if f == nil {
		return
	}
	_, _ = fmt.Fprintf(w, "agent feedback: %s\n", words.Count(f.Reports, "report", "reports"))
	for _, t := range f.Tools {
		_, _ = fmt.Fprintf(w, "  %s: failed %d, confusing %d, slow %d, other %d\n", t.Tool, t.Failed, t.Confusing, t.Slow, t.Other)
	}
}

// printStatsEnvironments prints the delivery numbers per environment. The
// order is alphabetical and says so: names imply no promotion order.
func printStatsEnvironments(w io.Writer, envs []stats.EnvironmentMetrics) {
	if len(envs) == 0 {
		return
	}
	_, _ = fmt.Fprintln(w, "\nEnvironments (alphabetical)")
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "ENVIRONMENT\tOPERATIONS\tHELD\tFAILED\tROLLED BACK\tVERIFICATION FAILED\tLEAD TIME p50\tp90")
	for _, e := range envs {
		_, _ = fmt.Fprintf(tw, "%s\t%d\t%s\t%s\t%s\t%s\t%s\t%s\n", e.Environment, e.Operations,
			ratioText(e.Held), ratioText(e.Failed), ratioText(e.RolledBack), ratioText(e.VerificationFailed),
			leadText(e.LeadTime, e.LeadTime.P50Seconds), leadText(e.LeadTime, e.LeadTime.P90Seconds))
	}
	_ = tw.Flush()
}

// coverageText is the coverage line. A snapshot with no knowledge tally says
// unknown, never 0, and unknown services never count as observed.
func coverageText(c *runrecord.Coverage) string {
	known, unknown := "unknown described, unknown observed", ""
	if k := c.Knowledge; k != nil {
		known = fmt.Sprintf("%d described, %d observed", k.Described, k.Services-k.Unknown-k.NotDeployed)
		unknown = fmt.Sprintf(", %d unknown", k.Unknown)
	}
	return fmt.Sprintf("\ncoverage %s, %s%s as of %s (%s)", words.Count(c.Services, "service", "services"), known, unknown,
		c.SnapshotAsOf.Format(time.RFC3339), c.Completeness)
}

func ratioText(r stats.Ratio) string {
	if r.Unknown || r.Of == 0 {
		return "unknown"
	}
	return fmt.Sprintf("%d/%d (%d%%)", r.Count, r.Of, int(math.Round(float64(r.Count)*100/float64(r.Of))))
}

func leadText(lt stats.LeadTime, seconds *int64) string {
	if lt.Unknown || seconds == nil {
		return fmt.Sprintf("unknown (%d unjoined)", lt.Unjoined)
	}
	return (time.Duration(*seconds) * time.Second).String()
}
