package cli

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// newFleetFactsCommand prints the figures the dashboard shows, by key and
// scope, from the one function per key (pkg/facts) that GET /api/facts and
// pacto_fleet_facts answer too.
func newFleetFactsCommand(svc *app.Service, v *viper.Viper) *cobra.Command {
	return factsCommand(func(cmd *cobra.Command) (*fleet.Query, error) { return buildQuery(cmd, svc) }, v)
}

// FleetFactsOver runs `pacto fleet facts args...` over q and answers its JSON
// output: the property check (pkg/facts/factstest) runs the CLI twin on the
// demo fleet, which only examples/demo builds.
func FleetFactsOver(q *fleet.Query, args ...string) ([]byte, error) {
	v := viper.New()
	v.Set(outputFormatKey, "json")
	cmd := factsCommand(func(*cobra.Command) (*fleet.Query, error) { return q, nil }, v)
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs(args)
	cmd.SilenceUsage, cmd.SilenceErrors = true, true
	err := cmd.Execute()
	return out.Bytes(), err
}

func factsCommand(query func(*cobra.Command) (*fleet.Query, error), v *viper.Viper) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "facts",
		Short: "Print the fleet's figures by key and scope, as the dashboard shows them",
		Long: "Prints each named figure (a fact): how many rows it counts, what one row is and the scope, window and " +
			"environment it was taken over, from the same function the dashboard and pacto_fleet_facts read. With no " +
			"--key it prints the fleet summary. --rows lists the rows each counts. Keys: " + strings.Join(facts.Keys(), ", ") + ". " +
			"A metric reads run records; with none read it prints unknown, never 0.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			q, err := query(cmd)
			if err != nil {
				return err
			}
			keys, _ := cmd.Flags().GetStringSlice("key")
			if len(keys) == 0 {
				keys = facts.Summary
			}
			var s facts.Scope
			s.Team, _ = cmd.Flags().GetString("team")
			s.Domain, _ = cmd.Flags().GetString("domain")
			s.Env, _ = cmd.Flags().GetString("env")
			s.Cluster, _ = cmd.Flags().GetString("cluster")
			s.Object, _ = cmd.Flags().GetString("object")
			s.Window, _ = cmd.Flags().GetString("window")
			rows, _ := cmd.Flags().GetInt("rows")
			out, err := facts.Many(facts.Input{Q: q}, keys, s, rows)
			if err != nil {
				return err
			}
			ans := facts.Answer{Facts: out}
			text := func() error {
				w := cmd.OutOrStdout()
				for _, f := range ans.Facts {
					n := fmt.Sprint(f.Total)
					if !f.Known {
						n = "unknown"
					}
					_, _ = fmt.Fprintf(w, "%-24s %8s %s\n", f.Key, n, f.Unit)
					for _, r := range f.Rows {
						_, _ = fmt.Fprintf(w, "  %s\n", r)
					}
					if f.More {
						_, _ = fmt.Fprintf(w, "  ... %d more\n", f.Total-len(f.Rows))
					}
				}
				return nil
			}
			return formatResult(cmd, v.GetString(outputFormatKey), ans, text, text)
		},
	}
	cmd.Flags().StringSlice("key", nil, "a fact key, repeatable (default: the fleet summary)")
	cmd.Flags().String("team", "", "only the services of this owner key (team:<name>)")
	cmd.Flags().String("domain", "", "only the services of this business domain")
	cmd.Flags().String("env", "", "only what runs, or counts, in this environment")
	cmd.Flags().String("cluster", "", "only the services observed running on this cluster")
	cmd.Flags().String("object", "", "the one entity an object fact is about (team.services, domain.services, cluster.services)")
	cmd.Flags().String("window", "", "a metric's window: 7d, 30d or 90d (default 30d)")
	cmd.Flags().Int("rows", 0, "rows each fact lists, -1 for every row")
	return cmd
}
