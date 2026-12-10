package cli

import (
	"bufio"
	"bytes"
	"cmp"
	"fmt"
	"io"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// newDeliveryStatusCommand says where each Stage of one service stands.
func newDeliveryStatusCommand(v *viper.Viper, d deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show where each Stage of a service stands: what it runs, its state, its candidate and what you may ask for",
		Long: "Lists every Stage of one service you can see, in promotion order from each Stage's spec.candidates: " +
			"the version it runs, its state as the dashboard counts it, its upstream, its candidate, its newest re-check, " +
			"its level and the actions you may ask for (promote, unfreeze, freeze, undo), each with why or why not. " +
			"Without -n it reads every namespace you can list; one you cannot makes the answer partial and is named. " +
			"With --why it also plans the promote of each candidate, proposes nothing and says what holds it back.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			// The flag, else $PACTO_DELIVERY_REGISTRY or the config file's delivery.registry.
			if r := v.GetString(deliveryRegistryKey); r != "" {
				_ = cmd.Flags().Set("registry", r) // a declared string flag: Set never fails
			}
			c, ns, err := deliveryClient(cmd, d)
			if err != nil {
				return err
			}
			if !cmd.Flags().Changed("namespace") {
				ns = ""
			}
			q := delivery.StatusQuery{Namespace: ns}
			q.Service, _ = cmd.Flags().GetString("service")
			q.Domain, _ = cmd.Flags().GetString("domain")
			q.Why, _ = cmd.Flags().GetBool("why")
			s, err := c.Status(cmd.Context(), q)
			if err != nil {
				return err
			}
			return formatResult(cmd, v.GetString(outputFormatKey), s, func() error {
				printStatus(cmd.OutOrStdout(), s)
				return nil
			}, nil)
		},
	}
	cmd.Flags().String("service", "", "the service whose Stages to show (required)")
	cmd.Flags().String("domain", "", "the service's registry domain; with none, its Stages in every domain match")
	cmd.Flags().Bool("why", false, "also plan the promote of each Stage's candidate (proposing nothing) and say what holds it back")
	cmd.Flags().String("registry", "", "the installation registry (<host>/<path>) whose data sources are read "+
		"for the applier overlaps each Stage row names (also PACTO_DELIVERY_REGISTRY or delivery.registry; "+
		"default: the one --detected advertises)")
	_ = v.BindPFlag(deliveryRegistryKey, cmd.Flags().Lookup("registry"))
	_ = cmd.MarkFlagRequired("service")
	return cmd
}

// deliveryRegistryKey is the config key of pacto delivery status --registry.
const deliveryRegistryKey = "delivery.registry"

func printStatus(out io.Writer, s *delivery.ServiceStatus) {
	stages := "Stages"
	if len(s.Stages) == 1 {
		stages = "Stage"
	}
	_, _ = fmt.Fprintf(out, "%s: %d %s you can see, as of %s, %s\n", s.Service, len(s.Stages), stages, s.AsOf, s.Completeness)
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(w, "STAGE\tENVIRONMENT\tUPSTREAM\tRUNS\tSTATE\tCANDIDATE\tLAST CHECK\tLEVEL\tYOU MAY")
	for _, r := range s.Stages {
		_, _ = fmt.Fprintf(w, "%s/%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n", r.Namespace, r.Stage, r.Environment, upstreamCell(r.Upstream),
			runsCell(r), stateCell(r), versionCell(r.CandidateVersion, r.Candidate), checkCell(r.LastCheck),
			cmp.Or(r.Level, "-"), offersCell(r.Offers))
	}
	_ = w.Flush()
	printApplier(out, s.Stages, time.Now())
	printBudgets(out, s.Stages)
	printOverlaps(out, s.Stages)
	printNotOffered(out, s.Stages)
	printNotReady(out, s.Stages)
	for _, r := range s.Stages {
		printProgress(out, r)
	}
	printAnswerNotes(out, nil, s.Unreadable)
	_, _ = fmt.Fprintln(out, s.Note)
}

// printBudgets says, for each Stage that carries one, the error budget
// the promoter last read for it. Nothing when no Stage carries one.
func printBudgets(out io.Writer, rows []delivery.StageRow) {
	if !slices.ContainsFunc(rows, func(r delivery.StageRow) bool { return r.ErrorBudget != nil }) {
		return
	}
	_, _ = fmt.Fprintln(out, "error budget:")
	for _, r := range rows {
		if r.ErrorBudget != nil {
			_, _ = fmt.Fprintf(out, "  %s/%s: %s\n", r.Namespace, r.Stage, budgetText(*r.ErrorBudget))
		}
	}
}

// printOverlaps says, for each Stage two applier data sources both claim,
// each such pair. Nothing when no Stage has one.
func printOverlaps(out io.Writer, rows []delivery.StageRow) {
	head := "applier overlap:\n"
	for _, r := range rows {
		for _, o := range r.ApplierOverlap {
			_, _ = fmt.Fprintf(out, "%s  %s/%s %s: %s\n", head, r.Namespace, r.Stage, o.Code, o.Message)
			head = ""
		}
	}
}

// budgetText is an error budget as a person reads it: what remains and
// from which source as of when, or unknown and why.
func budgetText(b delivery.ErrorBudget) string {
	if b.Remaining == nil {
		return "unknown as of " + b.AsOf + ": " + b.Why
	}
	return fmt.Sprintf("%d%% left, from %s (%s) as of %s", *b.Remaining, b.Source, b.SourceType, b.AsOf)
}

// versionCell is a version, else a short digest, else "-".
func versionCell(version, digest string) string {
	return cmp.Or(version, digest[:min(len(digest), 19)], "-")
}

// runsCell is what the Stage runs, with the short source revision pacto
// publish stamped on it when the artifact names one.
func runsCell(r delivery.StageRow) string {
	s := versionCell(r.Version, r.Pointer)
	if r.SourceRevision != "" {
		s += " (" + r.SourceRevision[:min(len(r.SourceRevision), 7)] + ")"
	}
	return s
}

// stateCell is the row's state in words, with how many changes wait for a
// person; it only formats the state the row carries.
func stateCell(r delivery.StageRow) string {
	s := delivery.StageStateWord(r.State)
	if p := r.Paused; p != nil {
		s = "paused " + p.Message
		if at, err := time.Parse(time.RFC3339, p.AsOf); err == nil {
			s += " (asOf " + at.Local().Format("15:04") + ")"
		}
	}
	switch {
	case r.HeldUnknown:
		s += ", ? held"
	case r.Held > 0:
		s += fmt.Sprintf(", %d held", r.Held)
	}
	return s
}

func upstreamCell(u *delivery.Upstream) string {
	if u == nil {
		return "-"
	}
	problem := ""
	if u.Problem != "" {
		problem = " (" + u.Problem + ")"
	}
	switch u.Kind {
	case "stage":
		return "stage " + u.Namespace + "/" + u.Stage + problem
	case "records":
		return "records " + u.Stream + " (" + u.Trust + ")"
	case "artifact":
		return "artifact " + u.Repository + problem
	}
	return u.Kind
}

// checkCell is the worst verdict of the newest re-check as a person reads it
// (delivery.VerdictLabel) and when it ran; stale when it is about an older
// version.
func checkCell(lc *delivery.CheckSummary) string {
	if lc == nil {
		return "-"
	}
	label := string(lc.Result)
	if i := slices.IndexFunc(lc.Verdicts, func(v delivery.Verdict) bool { return v.Result == lc.Result }); i >= 0 {
		label = delivery.VerdictLabel(lc.Verdicts[i])
	}
	s := label + " " + lc.At
	if !lc.Current {
		s += " stale"
	}
	return s
}

func offersCell(offers []delivery.Offer) string {
	var may []string
	for _, o := range offers {
		if o.Available {
			may = append(may, o.Action)
		}
	}
	return cmp.Or(strings.Join(may, ", "), "-")
}

// printApplier says which manager applies each Stage's workloads: one line
// when every Stage says the same, else one line per Stage. Nothing when no
// Stage reports one.
func printApplier(out io.Writer, rows []delivery.StageRow, now time.Time) {
	if !slices.ContainsFunc(rows, func(r delivery.StageRow) bool { return r.Applier != nil }) {
		return
	}
	if r := rows[0]; !slices.ContainsFunc(rows, func(x delivery.StageRow) bool { return applierText(x.Applier) != applierText(r.Applier) }) {
		// The oldest observation speaks for all of them.
		oldest := slices.MinFunc(rows, func(a, b delivery.StageRow) int { return strings.Compare(a.Applier.AsOf, b.Applier.AsOf) })
		_, _ = fmt.Fprintf(out, "applier: %s%s\n", applierText(r.Applier), applierAsOf(oldest.Applier, now))
		return
	}
	_, _ = fmt.Fprintln(out, "applier:")
	for _, r := range rows {
		_, _ = fmt.Fprintf(out, "  %s/%s: %s%s\n", r.Namespace, r.Stage, applierText(r.Applier), applierAsOf(r.Applier, now))
	}
}

// applierText is the manager, when the Stage does not adopt it why, and the
// values file or overlay it selects.
func applierText(a *delivery.ApplierStatus) string {
	if a == nil {
		return "not reported (the promoter predates applier detection)"
	}
	s := cmp.Or(a.Display, a.Manager, "not known")
	if a.State == delivery.ApplierConflict || a.State == delivery.ApplierUnknown {
		s += ", " + strings.ToLower(a.State) + ": " + a.Message
	}
	if a.Values != "" {
		s += ", values " + a.Values
	}
	return s
}

// applierAsOf is when the promoter last checked, and a warning when that is
// stale.
func applierAsOf(a *delivery.ApplierStatus, now time.Time) string {
	if a == nil || a.AsOf == "" {
		return ""
	}
	if a.Stale(now) {
		return " (as of " + a.AsOf + ", stale: the promoter has not checked since)"
	}
	return " (as of " + a.AsOf + ")"
}

// printNotOffered says why each action that is not offered is not.
func printNotOffered(out io.Writer, rows []delivery.StageRow) {
	head := "not offered:\n"
	for _, r := range rows {
		for _, o := range r.Offers {
			if !o.Available {
				_, _ = fmt.Fprintf(out, "%s  %s/%s %s: %s\n", head, r.Namespace, r.Stage, o.Action, o.Reason)
				head = ""
			}
		}
	}
}

// printNotReady says why each Stage that is not Ready is not, and the fix.
func printNotReady(out io.Writer, rows []delivery.StageRow) {
	head := "not ready:\n"
	for _, r := range rows {
		reason, ok := strings.CutPrefix(r.Ready, "False: ")
		if !ok {
			continue
		}
		_, _ = fmt.Fprintf(out, "%s  %s/%s %s: %s\n", head, r.Namespace, r.Stage, reason, r.ReadyMessage)
		head = ""
		if r.ReadyFix != "" {
			_, _ = fmt.Fprintf(out, "    fix: %s\n", r.ReadyFix)
		}
	}
}

// printProgress says, with --why, why the Stage can or cannot move to its
// candidate, then the plan of its promote, indented.
func printProgress(out io.Writer, r delivery.StageRow) {
	p := r.Progress
	if p == nil {
		return
	}
	state := p.State
	if p.Completeness == "partial" {
		state += " (partial: a reason may be missing)"
	}
	_, _ = fmt.Fprintf(out, "== %s/%s: %s\n  %s\n", r.Namespace, r.Stage, state, p.Summary)
	for _, x := range p.Reasons {
		_, _ = fmt.Fprintf(out, "  %s: %s\n", x.Code, x.Message)
		if x.Fix != "" {
			_, _ = fmt.Fprintf(out, "    fix: %s\n", x.Fix)
		}
	}
	_, _ = fmt.Fprintf(out, "  automatic promote: %s\n", cmp.Or(p.AutoPromote, "the promoter promotes it on its own"))
	if p.Plan != nil {
		var b bytes.Buffer
		printPlan(&b, *p.Plan)
		for sc := bufio.NewScanner(&b); sc.Scan(); {
			_, _ = fmt.Fprintf(out, "  %s\n", sc.Text())
		}
	}
}
