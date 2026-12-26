package cli

import (
	"bytes"
	"fmt"
	"slices"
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
func newFleetFactsCommand(svc *app.Service, v *viper.Viper, d deps) *cobra.Command {
	cmd := factsCommand(func(cmd *cobra.Command) (*fleet.Query, error) { return buildQuery(cmd, svc) }, registryRecords(svc), clusterFactsLive(d), v)
	cmd.Flags().String("registry", "", "the stats repository whose run records the metric.* facts count (default $PACTO_STATS_REGISTRY); none read answers them unknown")
	return cmd
}

// FleetFactsOver runs `pacto fleet facts args...` over q, its metrics over
// rec and its live facts over live (nil reads none), and answers its JSON
// output: the property check (tests/factstest) runs the CLI twin on the demo
// fleet, which only examples/demo builds, with the live readers the demo
// dashboard's GET /api/facts runs (dashboard.Server.FactsLive).
func FleetFactsOver(q *fleet.Query, rec *facts.Records, live *facts.Live, args ...string) ([]byte, error) {
	v := viper.New()
	v.Set(outputFormatKey, "json")
	var records func(*cobra.Command, *fleet.Query) (*facts.Records, error)
	if rec != nil {
		records = func(*cobra.Command, *fleet.Query) (*facts.Records, error) { return rec, nil }
	}
	var lives func(*cobra.Command, *fleet.Query) (*facts.Live, error)
	if live != nil {
		lives = func(*cobra.Command, *fleet.Query) (*facts.Live, error) { return live, nil }
	}
	cmd := factsCommand(func(*cobra.Command) (*fleet.Query, error) { return q, nil }, records, lives, v)
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs(args)
	cmd.SilenceUsage, cmd.SilenceErrors = true, true
	err := cmd.Execute()
	return out.Bytes(), err
}

// factsCommand is the command over query; records reads the run records a
// metric fact counts and live what a live fact counts (each nil reads none:
// those facts answer unknown).
func factsCommand(query func(*cobra.Command) (*fleet.Query, error), records func(*cobra.Command, *fleet.Query) (*facts.Records, error),
	live func(*cobra.Command, *fleet.Query) (*facts.Live, error), v *viper.Viper) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "facts",
		Short: "Print the fleet's figures by key and scope, as the dashboard shows them",
		Long: "Prints each named figure (a fact): how many rows it counts, what one row is and the scope, window and " +
			"environment it was taken over, from the same function the dashboard and pacto_fleet_facts read. With no " +
			"--key it prints the fleet summary. --rows lists the rows each counts. Keys: " + strings.Join(facts.Keys(), ", ") + ". " +
			"A metric reads run records; with none read it prints unknown, never 0. A live fact (Stages, decisions, drafts, To do) reads the " +
			"kubeconfig's cluster as pacto mcp --delivery does; with no cluster to read it prints unknown.",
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
			s.Service, _ = cmd.Flags().GetString("service")
			s.Configuration, _ = cmd.Flags().GetString("configuration")
			rows, _ := cmd.Flags().GetInt("rows")
			in := facts.Input{Q: q}
			if records != nil && slices.ContainsFunc(keys, func(k string) bool { return strings.HasPrefix(k, "metric.") }) {
				if in.Records, err = records(cmd, q); err != nil {
					return err
				}
			}
			if live != nil && slices.ContainsFunc(keys, facts.ReadsLive) {
				if in.Live, err = live(cmd, q); err != nil {
					return err
				}
			}
			out, err := facts.Many(in, keys, s, 0, rows)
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
	cmd.Flags().String("object", "", "the one entity an object fact is about (service.callers, domain.calls), or a search of a services list (services, services.problem, services.inferred: part of a name)")
	cmd.Flags().String("service", "", "one service's slice of a To do (todo.*)")
	cmd.Flags().String("configuration", "", "with --service: one data box of it, a metric over that box's own runs")
	cmd.Flags().String("window", "", "a metric's window: 7d, 30d or 90d (default 30d)")
	cmd.Flags().Int("rows", 0, "rows each fact lists, -1 for every row")
	return cmd
}

// registryRecords reads the run records the metric.* facts count from the
// stats repository --registry (else $PACTO_STATS_REGISTRY) names; none named
// reads none, so the metrics answer unknown.
func registryRecords(svc *app.Service) func(*cobra.Command, *fleet.Query) (*facts.Records, error) {
	return func(cmd *cobra.Command, q *fleet.Query) (*facts.Records, error) {
		repo := flagOrEnv(cmd, "registry", "PACTO_STATS_REGISTRY")
		if repo == "" {
			return nil, nil
		}
		set, err := svc.ReadRunRecords(cmd.Context(), repo, nil)
		if err != nil {
			return nil, err
		}
		return facts.RecordsOver(q, set, statsNow()), nil
	}
}

// clusterFactsLive reads the live facts (facts.ReadsLive) over the
// kubeconfig's cluster with the readers the dashboard's GET /api/facts runs
// (mcpFactsLive), as pacto mcp --delivery reads them for this user. No cluster
// to read (no kubeconfig) reads none, so they answer unknown.
func clusterFactsLive(d deps) func(*cobra.Command, *fleet.Query) (*facts.Live, error) {
	return func(cmd *cobra.Command, q *fleet.Query) (*facts.Live, error) {
		if _, err := d.newDynamic(); err != nil {
			return nil, nil
		}
		c, _, err := deliveryClient(cmd, d)
		if err != nil {
			return nil, err
		}
		cluster, _ := d.clusterConfig()
		id := baseDashboardIdentity(cluster, d, c.Trust, c.PolicyNamespace)
		return mcpFactsLive(id, nil, deliveryNarrowing(flagNamespaces(cmd)), false, nil)(c, "")(cmd.Context(), q), nil
	}
}
