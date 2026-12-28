package cli

import (
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/fleetsrc"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// openCostTokenEnv holds the OpenCost reader token: never a flag, so it
// stays out of argv.
const openCostTokenEnv = "PACTO_OPENCOST_TOKEN"

// openCostFlag is the repeatable --opencost flag, each value checked as it
// is parsed.
type openCostFlag struct {
	raw   []string
	specs []fleetsrc.OpenCostSpec
}

func (f *openCostFlag) String() string { return "[" + strings.Join(f.raw, " ") + "]" }
func (f *openCostFlag) Type() string   { return "stringArray" }
func (f *openCostFlag) Set(v string) error {
	s, err := parseOpenCost([]string{v})
	if err == nil {
		f.raw, f.specs = append(f.raw, v), append(f.specs, s...)
	}
	return err
}
func (f *openCostFlag) GetSlice() []string    { return f.raw }
func (f *openCostFlag) Append(v string) error { return f.Set(v) }
func (f *openCostFlag) Replace(vs []string) error {
	f.raw, f.specs = nil, nil
	for _, v := range vs {
		if err := f.Set(v); err != nil {
			return err
		}
	}
	return nil
}

// openCostSpecs are the --opencost sources cmd was given, with the token.
func openCostSpecs(cmd *cobra.Command) []fleetsrc.OpenCostSpec {
	fl := cmd.Flags().Lookup("opencost")
	if fl == nil {
		return nil
	}
	return withOpenCostToken(fl.Value.(*openCostFlag).specs)
}

// withOpenCostToken is a copy of specs, each with the reader token.
func withOpenCostToken(specs []fleetsrc.OpenCostSpec) []fleetsrc.OpenCostSpec {
	out := slices.Clone(specs)
	for i := range out {
		out[i].Token = os.Getenv(openCostTokenEnv)
	}
	return out
}

// parseOpenCost reads the --opencost values: name=<name>,url=<url> with an
// optional currency=<ISO 4217 code>, each URL checked like every source URL.
func parseOpenCost(values []string) ([]fleetsrc.OpenCostSpec, error) {
	var out []fleetsrc.OpenCostSpec
	for _, v := range values {
		var s fleetsrc.OpenCostSpec
		for kv := range strings.SplitSeq(v, ",") {
			k, val, _ := strings.Cut(kv, "=")
			switch k {
			case "name":
				s.Name = val
			case "url":
				s.URL = val
			case "currency":
				s.Currency = val
			default:
				return nil, fmt.Errorf("--opencost %q: %q is no key; use name=<name>,url=<url>[,currency=<code>]", v, k)
			}
		}
		if s.Name == "" {
			return nil, fmt.Errorf("--opencost %q: name the source with name=<name>", v)
		}
		if err := fleetsrc.CheckSourceURL("opencost", s.URL); err != nil {
			return nil, err
		}
		if s.Currency != "" && !fleet.ValidCurrency(s.Currency) {
			return nil, fmt.Errorf("--opencost %q: currency %q is no ISO 4217 code such as EUR", v, s.Currency)
		}
		out = append(out, s)
	}
	return out, nil
}

func newFleetCostCommand(svc *app.Service, v *viper.Viper) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "cost",
		Short: "Show actual spend by service, owner, offering or environment",
		Long: "Shows the actual spend the cost sources (--opencost) read over their window, attributed through the " +
			"pacto.trianalab.io service, block and environment labels, most expensive first. Each figure keeps the " +
			"currency its source declares: amounts in two currencies are shown apart and never added or converted. " +
			"Spend whose label names no service is unattributed, idle capacity is shown apart, and cloud-managed cost " +
			"reads unknown without a billing export. A cost source that was not read is named, so a missing figure " +
			"is unknown, never zero. Read-only.",
		Args:              cobra.NoArgs,
		ValidArgsFunction: noCompletions,
		RunE: func(cmd *cobra.Command, _ []string) error {
			q, err := buildQuery(cmd, svc)
			if err != nil {
				return err
			}
			by, _ := cmd.Flags().GetString("by")
			window, _ := cmd.Flags().GetString("window")
			owners, _ := cmd.Flags().GetStringSlice("owner")
			key := fleet.CostQuery{By: by, Window: window, Owners: owners}
			p, offset, limit, err := cliPage(cmd, q, key, 0, 0)
			if err != nil {
				return err
			}
			res, err := q.Cost(fleet.CostQuery{By: by, Window: window, Owners: owners, Offset: offset, Limit: limit})
			if err != nil {
				return err
			}
			if format := v.GetString(outputFormatKey); format != "json" {
				return printFleetCost(cmd, res, format)
			}
			return printJSON(cmd, p.answer(res, offset+len(res.Items), res.Truncated))
		},
	}
	cmd.Flags().String("by", fleet.CostByService, "group by "+strings.Join(fleet.CostDimensions, ", "))
	cmd.Flags().String("window", fleet.CostWindows[0], "the window the spend was read over: "+strings.Join(fleet.CostWindows, ", "))
	cmd.Flags().StringSlice("owner", nil, "only the spend of services these teams own (repeat or comma-separate)")
	addPageFlags(cmd)
	_ = cmd.RegisterFlagCompletionFunc("by", staticCompletions(fleet.CostDimensions...))
	_ = cmd.RegisterFlagCompletionFunc("window", staticCompletions(fleet.CostWindows...))
	return cmd
}

func printFleetCost(cmd *cobra.Command, res *fleet.CostResult, format string) error {
	return formatResult(cmd, format, res, func() error {
		w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
		if len(res.Sources) == 0 {
			_, _ = fmt.Fprintln(w, "No cost source: add one with --opencost name=<name>,url=<url>")
		}
		for _, s := range res.Sources {
			_, _ = fmt.Fprintf(w, "source %s\t%s\t%s\t%s\n", s.ID, s.Status, strings.Join(s.Currencies, " "), s.Window)
		}
		_, _ = fmt.Fprintf(w, "%s\tAMOUNT\n", strings.ToUpper(res.By))
		for _, r := range res.Items {
			_, _ = fmt.Fprintf(w, "%s\t%s\n", r.Key, costAmounts(r.Amounts))
		}
		if len(res.Unattributed) > 0 {
			_, _ = fmt.Fprintf(w, "unattributed\t%s\n", costAmounts(res.Unattributed))
		}
		if len(res.Idle) > 0 {
			_, _ = fmt.Fprintf(w, "idle\t%s\n", costAmounts(res.Idle))
		}
		_, _ = fmt.Fprintf(w, "managed\t%s\n", res.Managed)
		if res.Truncated {
			_, _ = fmt.Fprintf(w, "... %d of %s shown\n", len(res.Items), words.Count(res.Total, "row", "rows"))
		}
		if res.Completeness == fleet.CompletenessPartial {
			_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "warning: a cost source was not read: its spend is unknown")
		}
		return w.Flush()
	}, nil)
}

// costAmounts is each amount with its currency code, never a symbol.
func costAmounts(as []fleet.CostAmount) string {
	parts := make([]string, len(as))
	for i, a := range as {
		parts[i] = strconv.FormatFloat(a.Amount, 'f', 2, 64) + " " + a.Currency
	}
	return strings.Join(parts, ", ")
}
