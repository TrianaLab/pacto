package cli

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/vuln"
)

func newFleetAffectedCommand(svc *app.Service, v *viper.Viper, d deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "affected <query>",
		Short: "List the revisions a vulnerability or a package range affects",
		Long: "Lists every revision that carries what <query> names, a vulnerability (a CVE or GHSA id, matched against signed scans) " +
			"or a package range (name@range or a pkg: purl, matched against signed SBOMs), with where each runs, its owner " +
			"and the services that depend on it. A revision a VEX statement clears reads notAffected; one with no SBOM, " +
			"no scan, a stale scan or unsigned evidence reads unknown with its reason, never clear. Affected first, " +
			"running first, then severity. Each revision names what the vulnerability gate of each Stage of its service " +
			"says of it, read with your cluster credentials.",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: noCompletions,
		RunE: func(cmd *cobra.Command, args []string) error {
			q, err := buildQuery(cmd, svc)
			if err != nil {
				return err
			}
			aq := fleet.AffectedQuery{Query: args[0]}
			aq.Status, _ = cmd.Flags().GetStringSlice("status")
			aq.Running, _ = cmd.Flags().GetBool("running")
			aq.MaxScanAge, _ = cmd.Flags().GetDuration("max-scan-age")
			if aq.MaxScanAge == 0 {
				detected, _ := cmd.Flags().GetString("detected")
				aq.MaxScanAge = fleet.InstallationScanMaxAge(cmd.Context(), svc.InstallationConfig(detected))
			}
			p, offset, limit, err := cliPage(cmd, q, aq, 0, fleet.Budgets().Defaults.PageSize)
			if err != nil {
				return err
			}
			aq.Offset, aq.Limit = offset, limit
			res, err := q.Affected(aq)
			if err != nil {
				return err
			}
			clusterAffectedGates(cmd, d).Judge(&res)
			if v.GetString(outputFormatKey) == "json" {
				return printJSON(cmd, p.answer(res, offset+len(res.Items), res.NextOffset != nil))
			}
			printAffected(cmd.OutOrStdout(), res)
			return nil
		},
	}
	cmd.Flags().StringSlice("status", nil, "only items with these statuses: affected, underInvestigation, unknown, notAffected, notFound")
	cmd.Flags().Bool("running", false, "only revisions a target runs")
	cmd.Flags().Duration("max-scan-age", 0, fmt.Sprintf("how old a scan may be before it reads scanTooOld (0 = the installation's vulnerabilities.scanMaxAge read from --detected, else %s)", vuln.DurationText(vuln.DefaultMaxScanAge)))
	addPageFlags(cmd)
	return cmd
}

// printAffected writes the summary line, then one row per item. It never
// prints a clear headline: unknown rows are counted and listed.
func printAffected(w io.Writer, res fleet.AffectedAnswer) {
	_, _ = fmt.Fprintln(w, affectedSummaryLine(res))
	if res.GatesUnread != "" {
		_, _ = fmt.Fprintln(w, res.GatesUnread)
	}
	if len(res.Items) == 0 {
		return
	}
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "SERVICE\tVERSION\tSTATUS\tGATES\tRUNS IN\tOWNER\tCONSUMERS")
	for _, it := range res.Items {
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%d\n", it.Service, orDash(it.Revision.Version), affectedStatusText(it), affectedGatesText(it), affectedRunsIn(it), orDash(it.Owner), it.Consumers.Total)
	}
	_ = tw.Flush()
	if len(res.Items) < res.Total {
		_, _ = fmt.Fprintf(w, "%d of %d shown; --output-format json gives the nextCursor\n", len(res.Items), res.Total)
	}
}

// affectedSummaryLine is "2 affected · 1 unknown (noSbom: 1) · ... · as of
// <time> · complete": the counts that are not zero, unknown always.
func affectedSummaryLine(res fleet.AffectedAnswer) string {
	s := res.Summary
	var parts []string
	add := func(n int, text string) {
		if n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, text))
		}
	}
	add(s.Affected, "affected")
	add(s.UnderInvestigation, "under investigation")
	unknown := fmt.Sprintf("%d unknown", s.Unknown)
	if s.Unknown > 0 {
		var reasons []string
		for _, r := range slices.Sorted(maps.Keys(s.UnknownByReason)) {
			reasons = append(reasons, fmt.Sprintf("%s: %d", r, s.UnknownByReason[r]))
		}
		unknown += " (" + strings.Join(reasons, ", ") + ")"
	}
	parts = append(parts, unknown)
	add(s.NotAffected, "not affected by VEX")
	add(s.NotFound, "with no match in their evidence")
	parts = append(parts, "as of "+res.AsOf.UTC().Format(time.RFC3339), string(res.Completeness))
	return strings.Join(parts, " · ")
}

// affectedStatusText is an item's status with what qualifies it: the
// reason it reads unknown, the severity, the fix or the exception covering it.
func affectedStatusText(it fleet.AffectedItem) string {
	switch {
	case it.Reason != "":
		return it.Status + " (" + it.Reason + ")"
	case it.Status == vuln.StatusNotFound && !it.LastScan.IsZero():
		return "no match in the scan of " + it.LastScan.UTC().Format(time.RFC3339)
	}
	out := it.Status
	if it.Severity != "" {
		out += " " + string(it.Severity)
	}
	if it.FixedIn != "" {
		out += ", fixed in " + it.FixedIn
	}
	if it.CoveredBy != "" {
		out += ", covered by " + it.CoveredBy
	}
	return out
}

// affectedRunsIn names where an item runs, the first target and how many more.
func affectedRunsIn(it fleet.AffectedItem) string {
	if len(it.RunsIn) == 0 {
		return "-"
	}
	if it.RunsInTotal > 1 {
		return fmt.Sprintf("%s +%d", it.RunsIn[0].Target, it.RunsInTotal-1)
	}
	return string(it.RunsIn[0].Target)
}

// affectedGatesText is what each vulnerability gate says of an item, "into
// production: Fail (VulnerabilityBlocksPromotion)", "-" when none.
func affectedGatesText(it fleet.AffectedItem) string {
	var out []string
	for _, g := range it.Gates {
		x := "into " + g.Environment + ": " + g.Result
		if g.Code != "" {
			x += " (" + g.Code + ")"
		}
		out = append(out, x)
	}
	return orDash(strings.Join(out, ", "))
}
