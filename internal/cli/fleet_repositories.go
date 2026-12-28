package cli

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// newFleetRepositoriesCommand is pacto fleet repositories: pacto fleet
// entities --kind repository with its own table.
func newFleetRepositoriesCommand(svc *app.Service, v *viper.Viper) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "repositories",
		Short: "List the repositories that publish contracts, with their CI caller and last CI plan",
		Long: "Lists the source repositories that publish contracts (attested by a verified CI certificate) or that a pacto.inferred.yaml names (inferred), " +
			"each with what calls Pacto in its CI, its last CI plan with ref and time, and its services. The last plan comes from the unsigned run records " +
			"of --stats-read-registry; without them every plan is unknown. A repository a declared service names with no verified CI publish is an " +
			"adoption gap, listed under attention with the command that connects it. It is pacto fleet entities --kind repository.",
		Args:              cobra.NoArgs,
		ValidArgsFunction: noCompletions,
		RunE: func(cmd *cobra.Command, _ []string) error {
			q, err := buildQuery(cmd, svc)
			if err != nil {
				return err
			}
			get := func(name string) string { s, _ := cmd.Flags().GetString(name); return s }
			limit, _ := cmd.Flags().GetInt("limit")
			offset, _ := cmd.Flags().GetInt("offset")
			f := fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindRepository}, Text: get("text"), Owner: get("owner"), OwnerKey: get("owner-key")}
			repositoryFilterFromCmd(cmd, &f)
			if q, err = withRepositoryRuns(cmd, svc, q, f.Kinds); err != nil {
				return err
			}
			p, offset, limit, err := cliPage(cmd, q, f, offset, limit)
			if err != nil {
				return err
			}
			f.Offset, f.Limit = offset, limit
			res, err := q.Entities(f)
			if err != nil {
				return err
			}
			if v.GetString(outputFormatKey) == "json" {
				return printJSON(cmd, p.answer(res, f.Offset+res.Count, res.NextOffset != nil))
			}
			printRepositories(cmd.OutOrStdout(), res, repositoryGapReasons(q, res), noRepository(q))
			warnProductPartial(cmd, res.Meta)
			return nil
		},
	}
	f := cmd.Flags()
	f.String("text", "", "substring over the repository key and its services")
	f.String("owner", "", "free-text owner search over the team, DRI and contacts of its services")
	f.String("owner-key", "", "exact owner key of one of its services, such as team:platform or dri:alice")
	addRepositoryFlags(cmd)
	f.Int("limit", 0, fmt.Sprintf("maximum results (0 = %d, capped at %d)", fleet.DefaultEntityLimit, fleet.MaxEntityLimit))
	f.Int("offset", 0, "result offset for paging")
	addStatsReadRegistryFlag(f)
	f.Lookup("stats-read-registry").Usage = "the stats repository each repository's last CI plan is read from (unsigned statistics; default $PACTO_STATS_REGISTRY); it reads and never records. With none every plan is unknown"
	addPageFlags(cmd)
	return cmd
}

// repositoryGapReasons is, for each gap repository of res, the reason of
// its first adoption attention item.
func repositoryGapReasons(q *fleet.Query, res *fleet.EntityList) map[string]string {
	out := map[string]string{}
	for _, e := range res.Entities {
		if e.RepositoryFacts == nil || !e.RepositoryFacts.Gap {
			continue
		}
		l, err := q.Attention(fleet.AttentionFilter{Category: "adoption", Kind: string(fleet.KindRepository), Key: e.Key, Limit: 1})
		if err == nil && len(l.Items) > 0 {
			out[e.Key] = l.Items[0].Reason
		}
	}
	return out
}

// noRepository is the fact services.noRepository over the whole view: the
// declared services no repository names. The fact is over the whole view
// with no filter, so the fleet has nothing to refuse: it never errs.
func noRepository(q *fleet.Query) int {
	f, _ := facts.Compute(facts.Input{Q: q}, "services.noRepository", facts.Scope{})
	return f.Total
}

// printRepositories prints a repository page: one row each, the answer's
// asOf and completeness, then one attention line per gap repository with
// the command that connects its CI. An unknown value prints as -.
func printRepositories(w io.Writer, res *fleet.EntityList, gaps map[string]string, noRepo int) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "repository\tcaller\tlast plan\tref\twhen\tservices")
	var attention []string
	for _, e := range res.Entities {
		f := e.RepositoryFacts
		if f == nil {
			continue
		}
		plan, when := f.Plan.State, "-"
		if plan == fleet.PlanUnknown {
			plan = "-"
		}
		if f.Plan.At != nil {
			when = f.Plan.At.UTC().Format("2006-01-02 15:04")
		}
		services := make([]string, 0, len(f.Services))
		for _, s := range f.Services {
			services = append(services, string(s))
		}
		if more := f.ServicesTotal - len(f.Services); more > 0 {
			services = append(services, fmt.Sprintf("+%d", more))
		}
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", e.Key, f.Caller, plan, orDash(f.Plan.Ref), when, orDash(strings.Join(services, ", ")))
		if r, ok := gaps[e.Key]; ok {
			attention = append(attention, r)
		}
	}
	_ = tw.Flush()
	line := fmt.Sprintf("asOf %s  completeness %s", res.Meta.AsOf.UTC().Format("2006-01-02T15:04Z"), res.Meta.Completeness)
	if noRepo > 0 {
		line += fmt.Sprintf("  (%s with no known repository)", words.Count(noRepo, "service", "services"))
	}
	_, _ = fmt.Fprintln(w, line)
	for i, r := range attention {
		_, _ = fmt.Fprintf(w, "attention  %d: %s (next: pacto ci init)\n", i+1, r)
	}
}
