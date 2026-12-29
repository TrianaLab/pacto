package cli

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
	apierrors "k8s.io/apimachinery/pkg/api/errors"

	"github.com/trianalab/pacto/v5/internal/app"
	pactomcp "github.com/trianalab/pacto/v5/internal/mcp"
	"github.com/trianalab/pacto/v5/pkg/backstage"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/runrecord/stats"
	"github.com/trianalab/pacto/v5/pkg/validation"
	"github.com/trianalab/pacto/v5/pkg/words"
)

func newFleetEntitiesCommand(svc *app.Service, v *viper.Viper) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "entities [text]",
		Short: "List services, owners, business domains, platform offerings or any other entity kind",
		Long: "Lists services, owners, business domains and platform offerings one page at a time, or the one --kind you name. " +
			"A filter that applies to one kind only (--readiness, --scope, --source-kind, --source-health) lists that kind when --kind is empty. " +
			"Use --kind owner to learn the owner keys (team:NAME, dri:NAME) that --owner-key takes.",
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: noCompletions,
		RunE: func(cmd *cobra.Command, args []string) error {
			if k, _ := cmd.Flags().GetString("kind"); k != "" && !slices.Contains(fleet.EntityKinds(), k) {
				return fmt.Errorf("--kind %q: want one of %s", k, strings.Join(fleet.EntityKinds(), ", "))
			}
			q, err := buildQuery(cmd, svc)
			if err != nil {
				return err
			}
			f := entityFilterFromCmd(cmd, templateText(cmd, optionalArg(args)))
			if q, err = withRepositoryRuns(cmd, svc, q, f.Kinds); err != nil {
				return err
			}
			format := v.GetString(outputFormatKey)
			key := f
			key.Limit, key.Offset = 0, 0
			p, offset, limit, err := cliPage(cmd, q, key, f.Offset, f.Limit)
			if err != nil {
				return err
			}
			f.Offset, f.Limit = offset, limit
			res, err := q.Entities(f)
			if err != nil {
				return err
			}
			if format == "json" {
				return printJSON(cmd, p.answer(res, f.Offset+res.Count, res.NextOffset != nil))
			}
			return printFleetEntities(cmd, res, format)
		},
	}
	f := cmd.Flags()
	f.String("kind", "", "entity kind ("+strings.Join(fleet.EntityKinds(), ", ")+"; empty lists services, owners, domains and offerings)")
	f.String("class", "", "with --kind external, external systems of this class ("+strings.Join(fleet.ExternalClasses(), ", ")+")")
	f.Bool("outside-contract", false, "external systems with a managed resource no offering produced (lists kind external)")
	f.Bool("needs-someone", false, "declared services that need a person: non-compliant, invalid, no owner or disputed owners (lists kind service)")
	f.Bool("linked", false, "services with a workload the operator linked to their contract with no Pacto (lists kind service)")
	f.String("owner", "", "free-text owner search over team, DRI and contacts")
	f.String("owner-key", "", "exact owner key, such as team:platform or dri:alice")
	f.String("business-domain", "", "exact business domain, "+fleet.NoBusinessDomain+" for none or "+fleet.UnknownBusinessDomain+" for unknown")
	f.String("offering", "", "services that provide this platform offering, and the offering itself")
	f.String("consumes", "", "services that depend on or reference a provider of this platform offering")
	f.String("serves", "", "services whose newest revision has a configuration whose interface serves this name to the services that use it")
	f.String("phase", "", "with --consumes: only the consumers with a provisioning status of that offering in this phase")
	f.String("environment", "", "with --kind target, targets in this environment (the delivery.pacto.trianalab.io/environment label); with --consumes and --phase, only the consumers whose status in that phase is in this environment")
	f.String("cluster", "", "entities in this cluster, by its UID as meta.clusters lists it: targets, services with a target or an inferred workload there and revisions a target there runs; other kinds ignore it")
	f.String("ownership", "", "how ownership is declared on a service (consistent, conflicting, unowned, unknown or unidentified; conflicting means owners disagree: targets run different owners, or one version declares two; unknown is a service whose contract Pacto cannot read, unidentified every service with no single canonical owner)")
	f.String("gap", "", "services whose contracts leave this out (no-summary, no-domain, no-interface-docs, no-readiness, not-deployed, unverified-capability: an extension capability no evaluator or trusted producer checks), or unknown for those Pacto cannot judge")
	f.String("status", "", "canonical compliance status")
	addTemplateFlag(f)
	addDeclarationFlag(cmd)
	// Only entities answers carry the inferred golden paths, so only its help names them.
	f.Lookup("template").Usage = "golden paths only (with the inferred ones a catalog holds listed apart), or exclude to leave them out"
	f.Lookup("declaration").Usage += "; with --template, inferred lists the golden paths a catalog holds and declared leaves them out; with --kind repository, declared keeps the repositories a verified CI certificate attests"
	f.String("group", "", "inferred services the cluster groups under this key (rule/namespace/name: workload.group.key in pacto fleet entity --output-format json)")
	f.String("created-from", "", "services created from this golden path, by key; "+fleet.NoOrigin+" for no declared origin or "+fleet.UnresolvedOrigin+" for an origin that resolves to no golden path")
	f.String("sort", "", "order: name, health (least healthy first; owners and domains by non-compliant, failing, unknown, stale and gap services), services (owners with the most services first), nonCompliant (owners and domains with the most non-compliant services first), rate (owners and domains with the highest share of non-compliant services first), created (golden paths that created the most services first), failed (offerings with the most consumers with a failed provisioning request first), consumers (offerings with the most declared consumers first) or gaps (owners and domains with the most services that leave knowledge out first)")
	f.Bool("has-non-compliant", false, "owners and domains with at least one non-compliant service only")
	f.String("lifecycle", "", "offerings whose worst provider lifecycle (each provider's newest revision a target runs, else its newest readable one), or services whose newest revision, is deprecated or sunset")
	f.Bool("failed", false, "with --kind offering, offerings with at least one failed provisioning request")
	f.String("source-kind", "", "sources of this exact kind only (oci, kubernetes, evidence-http, ...)")
	f.String("capability", "", "services whose revisions declare this capability key, such as health or acme.io/cost")
	f.String("domain", "", "exact registry path, the domain part of a service key")
	f.String("service", "", "this service and its revisions and targets, by service key")
	f.String("source", "", "entities read from this fleet source, by source key")
	f.String("scope", "", "targets in this scope, such as a namespace")
	f.String("readiness", "", "revisions by declared readiness (passing, below-threshold, expired, not-declared)")
	f.String("source-health", "", "sources by health (available, partial, stale or unavailable, or incomplete for any of the last three)")
	f.Int("limit", 0, fmt.Sprintf("maximum results (0 = %d, capped at %d)", fleet.DefaultEntityLimit, fleet.MaxEntityLimit))
	f.Int("offset", 0, "result offset for paging")
	f.String("repository", "", "a repository URL or key: that repository and the services and revisions it publishes or that name it")
	addRepositoryFlags(cmd)
	addTaxonomyFlags(cmd)
	addStatsReadRegistryFlag(f)
	addPageFlags(cmd)
	_ = cmd.RegisterFlagCompletionFunc("kind", staticCompletions(fleet.EntityKinds()...))
	_ = cmd.RegisterFlagCompletionFunc("class", staticCompletions(fleet.ExternalClasses()...))
	_ = cmd.RegisterFlagCompletionFunc("readiness", staticCompletions("passing", "below-threshold", "expired", "not-declared"))
	_ = cmd.RegisterFlagCompletionFunc("source-health", staticCompletions("available", "partial", "stale", "unavailable", "incomplete"))
	_ = cmd.RegisterFlagCompletionFunc("ownership", staticCompletions(fleet.OwnershipConsistent, fleet.OwnershipConflicting, fleet.OwnershipUnowned, fleet.OwnershipUnknown, fleet.OwnershipUnidentified))
	_ = cmd.RegisterFlagCompletionFunc("gap", staticCompletions(fleet.GapFilterValues()...))
	_ = cmd.RegisterFlagCompletionFunc("status", staticCompletions(fleet.CanonicalStatuses()...))
	_ = cmd.RegisterFlagCompletionFunc("phase", staticCompletions(fleet.PhaseBuckets()...))
	_ = cmd.RegisterFlagCompletionFunc("lifecycle", staticCompletions(fleet.LifecycleDeprecated, fleet.LifecycleSunset))
	_ = cmd.RegisterFlagCompletionFunc("sort", staticCompletions(fleet.SortName, fleet.SortHealth, fleet.SortServices, fleet.SortNonCompliant, fleet.SortRate, fleet.SortCreated, fleet.SortFailed, fleet.SortConsumers, fleet.SortGaps))
	return cmd
}

func newFleetNeighborhoodCommand(svc *app.Service, v *viper.Viper) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "neighborhood <service>",
		Short: "Show the services around one service, with their owners",
		Long: "Shows who a service depends on and who depends on it, to the requested depth, each with its owner " +
			"and status, then the edges between them: each says whether a contract declares it, telemetry observed it " +
			"or both, and how the two compare. A runtime call one of whose ends no contract describes is listed as inferred, " +
			"with the sources that saw it, and never satisfies a dependency. The service is a name, or its key when the name is used in more than one domain.",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: noCompletions,
		RunE: func(cmd *cobra.Command, args []string) error {
			q, err := buildQuery(cmd, svc)
			if err != nil {
				return err
			}
			f := cmd.Flags()
			dir, _ := f.GetString("direction")
			views, _ := f.GetString("views")
			depth, _ := f.GetInt("depth")
			maxNodes, _ := f.GetInt("max-nodes")
			maxEdges, _ := f.GetInt("max-edges")
			nb, err := q.Neighborhood(fleet.NeighborhoodQuery{
				Kind: fleet.KindService, Key: args[0], Direction: fleet.Direction(dir),
				Depth: depth, Views: fleet.ParseViews(views), MaxNodes: maxNodes, MaxEdges: maxEdges,
			})
			if err != nil {
				return err
			}
			return printFleetNeighborhood(cmd, nb, v.GetString(outputFormatKey))
		},
	}
	f := cmd.Flags()
	f.String("direction", string(fleet.DirectionBoth), "which side to walk (dependencies, dependents, both)")
	f.Int("depth", 0, fmt.Sprintf("how many hops to walk (0 = %d, at most %d)", fleet.DefaultNeighborhoodDepth, fleet.MaxNeighborhoodDepth))
	f.String("views", "expected,observed", "comma-separated knowledge views (expected, observed, differences)")
	f.Int("max-nodes", 0, fmt.Sprintf("maximum services (0 = %d, at most %d)", fleet.DefaultMaxNodes, fleet.MaxNeighborhoodNodes))
	f.Int("max-edges", 0, fmt.Sprintf("maximum edges (0 = %d, at most %d)", fleet.DefaultMaxEdges, fleet.MaxNeighborhoodEdges))
	_ = cmd.RegisterFlagCompletionFunc("direction", staticCompletions(string(fleet.DirectionDependencies), string(fleet.DirectionDependents), string(fleet.DirectionBoth)))
	return cmd
}

func entityFilterFromCmd(cmd *cobra.Command, text string) fleet.EntityFilter {
	get := func(name string) string { s, _ := cmd.Flags().GetString(name); return s }
	limit, _ := cmd.Flags().GetInt("limit")
	offset, _ := cmd.Flags().GetInt("offset")
	nc, _ := cmd.Flags().GetBool("has-non-compliant")
	failed, _ := cmd.Flags().GetBool("failed")
	outside, _ := cmd.Flags().GetBool("outside-contract")
	needs, _ := cmd.Flags().GetBool("needs-someone")
	linked, _ := cmd.Flags().GetBool("linked")
	f := fleet.EntityFilter{
		Text: text, Owner: get("owner"), OwnerKey: get("owner-key"), BusinessDomain: get("business-domain"),
		Offering: get("offering"), Consumes: get("consumes"), Serves: get("serves"), Phase: get("phase"), Environment: get("environment"), Cluster: get("cluster"), Ownership: get("ownership"), Gap: get("gap"), Status: get("status"), Sort: get("sort"),
		Template: get("template"), Declaration: get("declaration"), Group: get("group"), CreatedFrom: get("created-from"),
		HasNonCompliant: nc, SourceKind: get("source-kind"), Lifecycle: get("lifecycle"), Failed: failed, Limit: limit, Offset: offset,
		Capability: get("capability"), Domain: get("domain"), Service: get("service"), Source: get("source"),
		Scope: get("scope"), Readiness: get("readiness"), SourceHealth: get("source-health"), Class: get("class"), OutsideContract: outside, NeedsSomeone: needs, Linked: linked,
	}
	repositoryFilterFromCmd(cmd, &f)
	taxonomyFilterFromCmd(cmd, &f)
	f.Kinds = fleet.ListKinds(get("kind"), f)
	return f
}

// addTaxonomyFlags adds --category and --family, the interface taxonomy
// filters (MQ7) the entity and offering lists share, and --origin, where an
// offering comes from (Offerings' Source filter).
func addTaxonomyFlags(cmd *cobra.Command) {
	f := cmd.Flags()
	f.String("category", "", "interfaces, adapters and implementing offerings of this interface category; the table: "+fleet.TaxonomyText())
	f.String("family", "", "interfaces, adapters and implementing offerings of this interface family, from the same table")
	f.String("origin", "", "offerings imported from the Pacto starter catalog ("+fleet.OriginStarter+") or the platform's own ("+fleet.OriginOwn+")")
	_ = cmd.RegisterFlagCompletionFunc("category", staticCompletions(slices.Sorted(maps.Keys(validation.InterfaceTaxonomy()))...))
}

// taxonomyFilterFromCmd sets f's category and family from cmd's flags.
func taxonomyFilterFromCmd(cmd *cobra.Command, f *fleet.EntityFilter) {
	f.Category, _ = cmd.Flags().GetString("category")
	f.Family, _ = cmd.Flags().GetString("family")
	f.Origin, _ = cmd.Flags().GetString("origin")
}

// addRepositoryFlags adds the filters that keep repositories only.
func addRepositoryFlags(cmd *cobra.Command) {
	f := cmd.Flags()
	f.String("caller", "", "repositories whose CI caller is this ("+strings.Join(fleet.RepositoryCallers(), ", ")+"; none is a checked absence, unknown when Pacto cannot tell; lists kind repository)")
	f.String("plan", "", "repositories whose last CI plan is in this state ("+strings.Join(fleet.RepositoryPlans(), ", ")+"; unknown when no run records were read for it; lists kind repository)")
	f.Bool("no-ci", false, "repositories a declared service names as its source with no verified CI publish: the adoption gaps (lists kind repository)")
	_ = cmd.RegisterFlagCompletionFunc("caller", staticCompletions(fleet.RepositoryCallers()...))
	_ = cmd.RegisterFlagCompletionFunc("plan", staticCompletions(fleet.RepositoryPlans()...))
}

// repositoryFilterFromCmd sets f's repository filters from cmd's flags; a
// command without a flag leaves its filter empty.
func repositoryFilterFromCmd(cmd *cobra.Command, f *fleet.EntityFilter) {
	f.Repository, _ = cmd.Flags().GetString("repository")
	f.Caller, _ = cmd.Flags().GetString("caller")
	f.Plan, _ = cmd.Flags().GetString("plan")
	f.NoCI, _ = cmd.Flags().GetBool("no-ci")
}

// addStatsReadRegistryFlag adds --stats-read-registry, the stats repository
// a repository listing reads CI run records from.
func addStatsReadRegistryFlag(f *pflag.FlagSet) {
	f.String("stats-read-registry", "", "with --kind repository, the stats repository each repository's last CI plan is read from (unsigned statistics; default $PACTO_STATS_REGISTRY); it reads and never records. With none every plan is unknown")
}

// withRepositoryRuns is q with the CI run records of --stats-read-registry
// joined, when kinds lists repositories; q itself otherwise. The CLI has no
// restricted view, so every record a service of the fleet carries is read.
func withRepositoryRuns(cmd *cobra.Command, svc *app.Service, q *fleet.Query, kinds []fleet.EntityKind) (*fleet.Query, error) {
	if !slices.Contains(kinds, fleet.KindRepository) {
		return q, nil
	}
	runs, err := svc.RepositoryRuns(cmd.Context(), flagOrEnv(cmd, "stats-read-registry", "PACTO_STATS_REGISTRY"), stats.Scope{Place: stats.FleetPlacement(q, nil)})
	if err != nil {
		return nil, err
	}
	return q.WithCIRuns(runs), nil
}

// templateText is text, the search text a command was given, unless it is
// the value of a bare --template written with a space (--template exclude):
// pflag reads the bare form's default and leaves the word as the text, so
// the CLI answered none where pacto_fleet_entities {template: only}
// answered every golden path (unified audit W24). The word then sets
// --template and the text is empty.
func templateText(cmd *cobra.Command, text string) string {
	f := cmd.Flags().Lookup("template")
	if f == nil || !f.Changed || f.Value.String() != fleet.TemplateOnly || text != fleet.TemplateOnly && text != fleet.TemplateExclude {
		return text
	}
	_ = f.Value.Set(text) // both words are values the flag takes
	return ""
}

// addTemplateFlag adds --template: bare it keeps only golden paths, and
// --template=exclude leaves them out.
func addTemplateFlag(f *pflag.FlagSet) {
	f.String("template", "", "golden paths only, or exclude to leave them out")
	f.Lookup("template").NoOptDefVal = fleet.TemplateOnly
}

// addDeclarationFlag adds --declaration: inferred keeps only the services
// Pacto infers from workloads, and declared leaves them out.
func addDeclarationFlag(cmd *cobra.Command) {
	cmd.Flags().String("declaration", "", "inferred keeps only the services Pacto infers from workloads no contract describes; declared leaves them out")
	_ = cmd.RegisterFlagCompletionFunc("declaration", staticCompletions(fleet.DeclarationDeclared, fleet.DeclarationInferred))
}

func newFleetEntityCommand(svc *app.Service, v *viper.Viper, d deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "entity <kind> <key>",
		Short: "Inspect one service, revision, target, owner, source, business domain, offering, external system, repository or environment",
		Long: "Inspect one entity. For a service, --reached also reads, with your cluster credentials, when each change's " +
			"revision first reached each Stage you may read, from delivery history. A --local fleet keys revisions by " +
			"content, so their changes match no delivery record.",
		Args: cobra.ExactArgs(2),
		// The kind is a closed vocabulary; the key lives in a snapshot too
		// expensive to build at the prompt.
		ValidArgsFunction: func(_ *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
			if len(args) == 0 {
				return fleet.EntityKinds(), cobra.ShellCompDirectiveNoFileComp
			}
			return nil, cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			reached, _ := cmd.Flags().GetBool("reached")
			if reached {
				// A trust config that cannot be read is the caller's error,
				// never a missing cluster.
				if _, err := app.DeliveryTrust(trustPath(cmd)); err != nil {
					return err
				}
			}
			q, err := buildQuery(cmd, svc)
			if err != nil {
				return err
			}
			res, err := q.EntityDetail(fleet.EntityKind(args[0]), args[1])
			if err != nil {
				return err
			}
			if reached && res.Service != nil {
				attachReached(cmd, d)(cmd.Context(), q, fleet.ServiceKey(res.Entity.Key), &res.Service.Changes)
			}
			return printFleetEntity(cmd, res, v.GetString(outputFormatKey))
		},
	}
	cmd.Flags().Bool("reached", false, "read when each change reached a Stage from signed delivery records, with your cluster credentials")
	cmd.Flags().String("trust", "", "with --reached: the trust config delivery records are verified with (default $"+app.TrustEnv+")")
	return cmd
}

// attachReached attaches to a service's changes when each reached its
// Stages, read with the ambient cluster credentials; with no cluster to read
// from, or a trust config it cannot read, it says which and reads nothing.
func attachReached(cmd *cobra.Command, d deps) pactomcp.ReachedReader {
	return func(ctx context.Context, q *fleet.Query, service fleet.ServiceKey, h *fleet.ChangeHistoryPreview) {
		dyn, err := d.newDynamic()
		if err != nil {
			q.AttachReached(h, nil, fleet.TimesNotRead, "no cluster to read delivery from: "+err.Error(), nil)
			return
		}
		c, _, err := deliveryClientFor(cmd, d, dyn)
		if err != nil {
			q.AttachReached(h, nil, fleet.TimesNotRead, "the delivery trust config could not be read: "+err.Error(), nil)
			return
		}
		a := c.Reached(ctx, service)
		q.AttachReached(h, a.ByContract, a.Times, a.Reason, a.Unreadable)
	}
}

// clusterAffectedGates reads, over the kubeconfig's cluster as this user,
// what the vulnerability gates judge pacto fleet affected's revisions by,
// with the dashboard's own reader (mcpAffectedGates, R15-fields), as pacto
// mcp --delivery reads them; delivery.GatesUnread with no cluster to read.
func clusterAffectedGates(cmd *cobra.Command, d deps) delivery.AffectedGates {
	if _, err := d.newDynamic(); err != nil {
		return delivery.AffectedGates{Unread: delivery.GatesUnread}
	}
	c, _, err := deliveryClient(cmd, d)
	if err != nil {
		return delivery.AffectedGates{Unread: delivery.GatesUnread}
	}
	cluster, _ := d.clusterConfig()
	id := baseDashboardIdentity(cluster, d, c.Trust, c.PolicyNamespace)
	return mcpAffectedGates(id, nil, deliveryNarrowing(flagNamespaces(cmd)))(c, "")(cmd.Context())
}

// stageErrorBudgets reads, with the ambient cluster credentials, the error
// budget the promoter last read on each Stage of a service; with no cluster
// to read from it says so, and a list the cluster refuses is hidden.
func stageErrorBudgets(d deps) pactomcp.ErrorBudgetReader {
	return func(ctx context.Context, service fleet.ServiceKey) fleet.ServiceErrorBudgets {
		out := fleet.ServiceErrorBudgets{Items: []fleet.StageErrorBudget{}}
		dyn, err := d.newDynamic()
		if err != nil {
			out.Read, out.Reason = fleet.BudgetsNotRead, "no cluster to read delivery from: "+err.Error()
			return out
		}
		stages, err := (&app.Delivery{Dynamic: dyn, ServedVersions: servedVersions(d)}).Stages(ctx, "")
		switch {
		case apierrors.IsForbidden(err):
			out.Read, out.Reason = fleet.BudgetsHidden, err.Error()
		case err != nil:
			out.Read, out.Reason = fleet.BudgetsNotRead, "delivery could not be read: "+err.Error()
		default:
			domain, name := fleet.ParseServiceKey(service)
			out.Read, out.Items = fleet.BudgetsRead, delivery.StageBudgets(stages, name, domain)
		}
		return out
	}
}

func newFleetVersionsCommand(svc *app.Service, v *viper.Viper) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "versions <offering>",
		Short: "List the versions of each provider of a platform offering",
		Long: "Lists each provider's versions of a platform offering, newest first, with whether a target runs " +
			"each one and the service lifecycle it declares. With --range, each version shows whether it " +
			"satisfies the range and each provider names its latest compatible version. The list comes from " +
			"the contract revisions the snapshot holds; the registry may publish others.",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: noCompletions,
		RunE: func(cmd *cobra.Command, args []string) error {
			q, err := buildQuery(cmd, svc)
			if err != nil {
				return err
			}
			provider, _ := cmd.Flags().GetString("provider")
			rng, _ := cmd.Flags().GetString("range")
			res, err := q.OfferingVersions(args[0], provider, rng)
			if err != nil {
				return err
			}
			return printFleetVersions(cmd, res, v.GetString(outputFormatKey))
		},
	}
	cmd.Flags().String("provider", "", "only this provider: its key, or a name only one domain uses")
	cmd.Flags().String("range", "", "semver range to check each version against, such as ^16.0.0")
	return cmd
}

func newFleetAttentionCommand(svc *app.Service, v *viper.Viper) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "attention",
		Short: "List what needs attention, most severe first",
		Long: "Lists what needs attention, most severe first, each item with its reason and next step. " +
			"--category undeclared lists runtime calls no contract declares and callers with no contract. " +
			"--category lifecycle lists services that use a deprecated or past-sunset provider, or whose range refuses its successor. " +
			"--category unowned lists services and external systems with no owner; an external system ranks by how many services use it.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			q, err := buildQuery(cmd, svc)
			if err != nil {
				return err
			}
			f := attentionFilterFromCmd(cmd)
			key := f
			key.Limit, key.Offset = 0, 0
			p, offset, limit, err := cliPage(cmd, q, key, f.Offset, f.Limit)
			if err != nil {
				return err
			}
			f.Offset, f.Limit = offset, limit
			res, err := q.Attention(f)
			if err != nil {
				return err
			}
			if format := v.GetString(outputFormatKey); format != "json" {
				return printFleetAttention(cmd, res, format)
			}
			fleet.KeepServedTools(res.Items, fleet.NoTools) // the CLI serves no MCP tool
			return printJSON(cmd, p.answer(res, offset+res.Count, res.NextOffset != nil))
		},
	}
	f := cmd.Flags()
	f.String("category", "", "attention category")
	f.String("severity", "", "attention severity (error, warning, info)")
	f.String("owner", "", "free-text owner search over team, DRI and contacts")
	f.String("owner-key", "", "exact owner key, such as team:platform or dri:alice")
	f.String("business-domain", "", "exact business domain, "+fleet.NoBusinessDomain+" for none or "+fleet.UnknownBusinessDomain+" for unknown")
	f.String("service", "", "items of this service: its key, or a name only one domain uses")
	f.String("kind", "", "items about entities of this kind ("+strings.Join(fleet.EntityKinds(), ", ")+")")
	f.String("key", "", "items about the entity with this exact key")
	f.String("source", "", "items a fleet source reported, by source key")
	f.String("status", "", "items about entities with this canonical compliance status")
	f.Bool("stale-only", false, "only the items about stale evidence")
	f.Int("limit", 0, fmt.Sprintf("maximum results (0 = %d, capped at %d)", fleet.DefaultAttentionLimit, fleet.MaxAttentionLimit))
	f.Int("offset", 0, "result offset for paging")
	addPageFlags(cmd)
	_ = cmd.RegisterFlagCompletionFunc("category", staticCompletions(fleet.AttentionCategoriesList()...))
	_ = cmd.RegisterFlagCompletionFunc("severity", staticCompletions("error", "warning", "info"))
	_ = cmd.RegisterFlagCompletionFunc("kind", staticCompletions(fleet.EntityKinds()...))
	_ = cmd.RegisterFlagCompletionFunc("status", staticCompletions(fleet.CanonicalStatuses()...))
	return cmd
}

func attentionFilterFromCmd(cmd *cobra.Command) fleet.AttentionFilter {
	get := func(name string) string { s, _ := cmd.Flags().GetString(name); return s }
	limit, _ := cmd.Flags().GetInt("limit")
	offset, _ := cmd.Flags().GetInt("offset")
	stale, _ := cmd.Flags().GetBool("stale-only")
	return fleet.AttentionFilter{
		Category: get("category"), Severity: get("severity"), Owner: get("owner"), OwnerKey: get("owner-key"),
		BusinessDomain: get("business-domain"), Service: get("service"), Limit: limit, Offset: offset,
		Kind: get("kind"), Key: get("key"), Source: get("source"), Status: get("status"), StaleOnly: stale,
	}
}

// entityGroupLabel is the group of an inferred list row in words, empty when
// the row carries none.
func entityGroupLabel(g *fleet.InferredGroup) string {
	if g == nil {
		return ""
	}
	return g.Label
}

func printFleetEntities(cmd *cobra.Command, res *fleet.EntityList, format string) error {
	return formatResult(cmd, format, res, func() error {
		w := cmd.OutOrStdout()
		_, _ = fmt.Fprintf(w, "%d of %d entit(ies):\n", res.Count, res.Total)
		for _, e := range res.Entities {
			_, _ = fmt.Fprintf(w, "  %-11s %-28s %-32s %s\n", entityRowKind(e), e.Label, e.Key, orDash(e.Status))
			printDeclaredTemplateLink(w, e, res.InferredTemplates)
			switch {
			case e.Declaration == fleet.DeclarationInferred:
				_, _ = fmt.Fprintf(w, "              namespace %s  kind %s  image %s  group %s\n", e.Scope, e.Secondary, orDash(e.Image), orDash(entityGroupLabel(e.Group)))
			case e.Kind == fleet.KindOffering:
				_, _ = fmt.Fprintf(w, "              %s\n", offeringRowFacts(e))
			case e.Kind == fleet.KindOwner || e.Kind == fleet.KindDomain:
				_, _ = fmt.Fprintf(w, "              services %d  not compliant %d  failing health %d  unknown %d  stale %d  with gaps %d\n",
					e.Services, e.NonCompliant, e.FailingHealth, e.Unknown, e.Stale, e.WithGaps)
			}
		}
		printInferredTemplates(cmd, res.InferredTemplates)
		if res.Aggregate.Knowledge.Services > 0 {
			printOverviewKnowledge(w, res.Aggregate.Knowledge)
		}
		printOfferingPhases(w, &res.Aggregate)
		printNonCompliantRanking(w, &res.Aggregate)
		printOriginRanking(w, &res.Aggregate.Origins)
		warnProductPartial(cmd, res.Meta)
		noteScopedPhase(cmd, res.Meta)
		return nil
	}, nil)
}

// printDeclaredTemplateLink prints, under a golden path row, the link of the
// catalog template holding its name.
func printDeclaredTemplateLink(w io.Writer, e fleet.EntityRef, l *fleet.InferredTemplateList) {
	if !e.Template || l == nil {
		return
	}
	for _, d := range l.Declared {
		if d.DeclaredAs == e.Key && d.URL != "" {
			_, _ = fmt.Fprintf(w, "    open: %s\n", d.URL)
			return
		}
	}
}

// printInferredTemplates prints the inferred golden paths block of a
// golden-path answer: nothing when no source lists templates, each item with
// where it was read, its link and the command that accepts it, then the
// block's limitations. A partial block also warns on stderr.
func printInferredTemplates(cmd *cobra.Command, l *fleet.InferredTemplateList) {
	if l == nil {
		return
	}
	w := cmd.OutOrStdout()
	asOf := "unknown"
	if l.AsOf != nil {
		asOf = l.AsOf.Format(time.RFC3339)
	}
	if len(l.Items) == 0 {
		_, _ = fmt.Fprintf(w, "Inferred golden paths: none (%s, asOf %s)\n", l.Completeness, asOf)
	} else {
		_, _ = fmt.Fprintf(w, "Inferred golden paths (%s, asOf %s):\n", l.Completeness, asOf)
	}
	catalogURL, _ := cmd.Flags().GetString("backstage-url")
	for _, it := range l.Items {
		printInferredTemplate(w, it, catalogURL)
	}
	for _, lim := range l.Limitations {
		_, _ = fmt.Fprintf(w, "  note: %s\n", lim.Message)
	}
	if l.Completeness != fleet.CompletenessComplete {
		ew := cmd.ErrOrStderr()
		_, _ = fmt.Fprintf(ew, "warning: inferred golden paths may be incomplete (as of %s)\n", asOf)
		for _, lim := range l.Limitations {
			_, _ = fmt.Fprintf(ew, "  - [%s] %s\n", lim.Code, lim.Message)
		}
	}
}

// printInferredTemplate prints one inferred golden path: an accept command
// only for a template a configured catalog read whose name no service holds.
func printInferredTemplate(w io.Writer, it fleet.InferredTemplate, catalogURL string) {
	_, _ = fmt.Fprintf(w, "  %s  inferred from %s  %s\n", it.Name, it.From, it.Entity)
	if it.URL != "" {
		_, _ = fmt.Fprintf(w, "    open: %s\n", it.URL)
	} else {
		_, _ = fmt.Fprintln(w, "    open it in your Backstage")
	}
	switch {
	case it.NameTaken:
		_, _ = fmt.Fprintln(w, "    the name is held by another service: no accept")
	case !it.Acceptable:
		_, _ = fmt.Fprintln(w, "    set --backstage-url to accept templates from this catalog")
	default:
		ref := strings.TrimPrefix(it.Entity, backstage.TemplateEntityPrefix)
		_, name, _ := strings.Cut(ref, "/")
		_, _ = fmt.Fprintf(w, "    accept: %s\n", app.DeclareRequest{TemplateSubject: fleet.TemplateSubjectPrefix + ref, Service: name, BackstageURL: cmp.Or(catalogURL, "<url>")}.Command(""))
	}
}

// entityRowKind is the kind column of an entity row: golden path and
// inferred services read apart from declared ones.
func entityRowKind(e fleet.EntityRef) string {
	switch {
	case e.Template:
		return "golden path"
	case e.Declaration == fleet.DeclarationInferred:
		return fleet.DeclarationInferred
	}
	return string(e.Kind)
}

// offeringRowFacts is the facts line under an offering row. A target count
// the viewer cannot know reads unknown, never 0.
func offeringRowFacts(e fleet.EntityRef) string {
	consumers := strconv.Itoa(e.Consumers)
	if n := e.HiddenConsumers; n != nil && *n > 0 {
		consumers += fmt.Sprintf(" (+%d you may not see)", *n)
	}
	targets := strconv.Itoa(e.Targets)
	if e.TargetsUnknown {
		targets = "unknown"
	}
	s := fmt.Sprintf("owners %s  lifecycle %s  availability %s (%s)  consumers %s  failed consumers %d  observed targets %s",
		orDash(e.Owner), orDash(e.Lifecycle), orDash(string(e.Availability)), orDash(e.AvailabilityProvenance), consumers, e.FailedRequests, targets)
	if n := e.HiddenProviders; n != nil && *n > 0 {
		s += fmt.Sprintf("  +%s you may not see", words.Count(*n, "provider", "providers"))
	}
	return s
}

// printOfferingPhases renders the provisioning requests of the matched
// offerings by phase and the offerings with the most consumers with a failed one.
func printOfferingPhases(w io.Writer, a *fleet.EntityAggregate) {
	if a.OfferingPhases == (fleet.PhaseTally{}) {
		return
	}
	_, _ = fmt.Fprintf(w, "Requests by phase: %s\n", phaseText(a.OfferingPhases))
	if len(a.FailedByOffering) == 0 {
		return
	}
	parts := make([]string, 0, len(a.FailedByOffering)+1)
	for _, o := range a.FailedByOffering {
		parts = append(parts, fmt.Sprintf("%s %d", o.Type, o.Services))
	}
	if a.FailedOfferingsBeyond > 0 {
		parts = append(parts, fmt.Sprintf("and %d more offerings", a.FailedOfferingsBeyond))
	}
	_, _ = fmt.Fprintf(w, "Most consumers with a failed request: %s\n", strings.Join(parts, ", "))
}

// phaseText renders a phase tally, every phase in pipeline order.
func phaseText(p fleet.PhaseTally) string {
	return fmt.Sprintf("%d requested, %d provisioning, %d ready%s, %d failed, %d deleting, %d not reported",
		p.Requested, p.Provisioning, p.Ready, p.UnsignedNote(), p.Failed, p.Deleting, p.Unknown)
}

// printNonCompliantRanking renders who owns the matched non-compliant services and
// which domains hold them, the rows and counts summing to every one of them.
func printNonCompliantRanking(w io.Writer, a *fleet.EntityAggregate) {
	total := a.ServiceCompliance.NonCompliant
	if total == 0 {
		return
	}
	parts := make([]string, 0, len(a.NonCompliantByOwner)+2)
	for _, o := range a.NonCompliantByOwner {
		parts = append(parts, fmt.Sprintf("%s %d of %d", o.Key, o.NonCompliant, o.Services))
	}
	parts = appendCount(parts, a.NonCompliantBeyondRanking, "with other owners")
	parts = appendCount(parts, a.NonCompliantUnidentified, "with no identified owner")
	_, _ = fmt.Fprintf(w, "Non-compliant services by owner (%d): %s\n", total, strings.Join(parts, ", "))
	parts = parts[:0]
	for _, d := range a.NonCompliantByDomain {
		parts = append(parts, fmt.Sprintf("%s %d", d.Domain, d.NonCompliant))
	}
	parts = appendCount(parts, a.NonCompliantDomainsBeyond, "in other domains")
	parts = appendCount(parts, a.NonCompliantNoDomain, "with no domain")
	parts = appendCount(parts, a.NonCompliantDomainUnknown, "whose domain is unknown")
	_, _ = fmt.Fprintf(w, "Non-compliant services by domain (%d): %s\n", total, strings.Join(parts, ", "))
}

// printOriginRanking renders which golden paths created the matched services,
// the rows and counts summing to every one of them; hidden services are counted
// apart and never named.
func printOriginRanking(w io.Writer, o *fleet.OriginTally) {
	if len(o.ByPath) == 0 && o.Unresolved.Services == 0 && o.Hidden == 0 {
		return
	}
	parts := make([]string, 0, len(o.ByPath)+3)
	for _, p := range o.ByPath {
		parts = append(parts, fmt.Sprintf("%s %d (%d non-compliant)", p.Key, p.Services, p.NonCompliant))
	}
	parts = appendCount(parts, o.Beyond.Services, "from other golden paths")
	parts = appendCount(parts, o.Unresolved.Services, "from an origin that resolves to no golden path")
	parts = appendCount(parts, o.None.Services, "with no declared origin")
	_, _ = fmt.Fprintf(w, "Services by golden path: %s\n", strings.Join(parts, ", "))
	if o.Hidden > 0 {
		_, _ = fmt.Fprintf(w, "Plus %d created from a golden path and hidden by your permissions\n", o.Hidden)
	}
}

// appendCount adds "N words" when N is not zero.
func appendCount(parts []string, n int, phrase string) []string {
	if n == 0 {
		return parts
	}
	return append(parts, fmt.Sprintf("%d %s", n, phrase))
}

func printFleetEntity(cmd *cobra.Command, res *fleet.EntityDetail, format string) error {
	res.KeepServedTools(fleet.NoTools) // the CLI serves no MCP tool
	return formatResult(cmd, format, res, func() error {
		w := cmd.OutOrStdout()
		_, _ = fmt.Fprintf(w, "Kind: %s\nKey: %s\nLabel: %s\nStatus: %s\n", res.Entity.Kind, res.Entity.Key, res.Entity.Label, orDash(res.Status))
		if res.Offering != nil {
			printOfferingText(w, res.Offering)
		}
		if res.Service != nil && res.Service.Workload != nil {
			for _, l := range res.Service.InferredLines(res.Meta.AsOf) {
				_, _ = fmt.Fprintln(w, l)
			}
		} else if res.Service != nil {
			printResources(w, res.Service)
			printTemplateText(w, res.Entity.Summary, res.Service.Template)
			printOriginText(w, res.Service.Origin, res.Service.Creation)
			printDependents(w, res.Service)
			printPlacement(w, res.Entity.Label, res.Service.Placement, res.Meta.Completeness)
			printChanges(w, res.Service.Changes)
		}
		if res.Revision != nil {
			printRevisionPlace(w, res.Revision)
		}
		if res.External != nil {
			printExternal(w, res.External.External, res.External.FoldedInto, res.External.ExternalEvidence)
		}
		_, _ = fmt.Fprintln(w, "Run with --output-format json for the full detail")
		warnProductPartial(cmd, res.Meta)
		return nil
	}, nil)
}

func printFleetVersions(cmd *cobra.Command, res *fleet.OfferingVersionsResult, format string) error {
	return formatResult(cmd, format, res, func() error {
		w := cmd.OutOrStdout()
		note := ""
		for _, p := range res.Providers {
			_, _ = fmt.Fprint(w, p.Provider.Label)
			if p.Versions.Range != "" {
				_, _ = fmt.Fprintf(w, ": latest compatible %s", latestCompatible(p.Versions))
			}
			_, _ = fmt.Fprintln(w)
			for _, it := range p.Versions.Items {
				_, _ = fmt.Fprintf(w, "  %s%s\n", orDash(it.Version), versionNotes(it))
			}
			if p.Versions.Truncated {
				_, _ = fmt.Fprintf(w, "  %d more\n", p.Versions.Total-p.Versions.Count)
			}
			printVersionsSuccessor(w, p.Versions)
			note = p.Versions.Note
		}
		if res.Truncated {
			_, _ = fmt.Fprintf(w, "%d of %s shown\n", len(res.Providers), words.Count(res.Total, "provider", "providers"))
		}
		_, _ = fmt.Fprintln(w, note)
		warnProductPartial(cmd, res.Meta)
		return nil
	}, nil)
}

// printVersionsSuccessor renders the successor a provider declares and, with
// a range, whether the range accepts it.
func printVersionsSuccessor(w io.Writer, v fleet.ProviderVersionsPreview) {
	if v.Successor == nil {
		return
	}
	_, _ = fmt.Fprintf(w, "  successor: %s\n", v.Successor.Text())
	if v.SuccessorRange != "" {
		_, _ = fmt.Fprintf(w, "  Successor %s: %s for %s\n", successorName(v.Successor), v.SuccessorRange, v.Range)
	}
}

// successorName is the revision a successor resolves to, else its reference.
func successorName(s *fleet.SuccessorInfo) string {
	if s.Revision != nil {
		return s.Revision.Label
	}
	return s.Ref
}

// latestCompatible is the version of v's latest compatible revision, "none"
// when no version satisfies the range.
func latestCompatible(v fleet.ProviderVersionsPreview) string {
	if v.LatestCompatible == nil {
		return "none"
	}
	for _, it := range v.Items {
		if it.Revision.Key == v.LatestCompatible.Key {
			return orDash(it.Version)
		}
	}
	return v.LatestCompatible.Label
}

// versionNotes is the bracketed suffix of one version line: whether a target
// runs it, its lifecycle and its range status.
func versionNotes(v fleet.ProviderVersion) string {
	var notes []string
	if v.InUse != nil && *v.InUse {
		notes = append(notes, "in use")
	}
	if l := lifecycleText(v.Lifecycle); l != "" {
		notes = append(notes, l)
	}
	if v.RangeStatus != "" {
		notes = append(notes, rangeStatusText(v.RangeStatus, v.RangeReason))
	}
	if len(notes) == 0 {
		return ""
	}
	return " [" + strings.Join(notes, ", ") + "]"
}

// rangeStatusText is a range status followed by the reason code that explains an
// unknown one, such as INFERRED_PROVIDER.
func rangeStatusText(status, reason string) string {
	if reason != "" {
		return status + ": " + reason
	}
	return status
}

// lifecycleText renders a service lifecycle, empty when there is none.
func lifecycleText(l *contract.InterfaceLifecycle) string {
	if l == nil {
		return ""
	}
	var parts []string
	if l.Deprecated != "" {
		parts = append(parts, "deprecated since "+l.Deprecated)
	}
	if l.Sunset != "" {
		parts = append(parts, "sunset "+l.Sunset)
	}
	if l.Successor != "" {
		parts = append(parts, "successor "+l.Successor)
	}
	return strings.Join(parts, ", ")
}

// printOfferingText renders an offering's availability, its providers, its
// consumers, the callers seen without a declaration, its adapters and
// resources and how many of each the caller's permissions hide.
func printOfferingText(w io.Writer, o *fleet.OfferingDetailData) {
	printOfferingAvailability(w, o)
	_, _ = fmt.Fprintln(w, "Providers:")
	for _, p := range o.Providers.Items {
		printOfferingProvider(w, p)
	}
	printOfferingUses(w, "Consumers:", o.Consumers)
	if o.HiddenConsumers > 0 {
		_, _ = fmt.Fprintf(w, "Consumers you may not see: %d\n", o.HiddenConsumers)
	}
	printObservedConsumers(w, o)
	printOfferingAdapters(w, o)
	for _, l := range o.Resources.Lines() {
		_, _ = fmt.Fprintln(w, l)
	}
}

// printOfferingAdapters renders who reports on the offering's requests
// (observed) and how many declared uses may name one of its providers but
// did not resolve (inferred).
func printOfferingAdapters(w io.Writer, o *fleet.OfferingDetailData) {
	_, _ = fmt.Fprintln(w, "Adapters (observed):")
	for _, l := range o.Adapters.Lines(o.HiddenConsumers) {
		_, _ = fmt.Fprintln(w, "  "+l)
	}
	if u := o.UnresolvedUses; u.Count > 0 {
		_, _ = fmt.Fprintf(w, "Unresolved uses (inferred): %d may name a provider of this offering (%s)\n", u.Count, u.Reason)
	}
}

// printOfferingAvailability renders the offering roll-up, then one line per
// environment, then the providers the caller's permissions hide.
func printOfferingAvailability(w io.Writer, o *fleet.OfferingDetailData) {
	_, _ = fmt.Fprintf(w, "Availability: %s\n", orDash(string(o.Availability.State)))
	for _, l := range o.Availability.Lines() {
		_, _ = fmt.Fprintln(w, "  "+l)
	}
	if o.HiddenProviders > 0 {
		_, _ = fmt.Fprintf(w, "Providers you may not see: %d\n", o.HiddenProviders)
	}
}

// printOfferingProvider renders one provider: owner, current revision,
// lifecycle, availability, successor, versions and how to consume it.
func printOfferingProvider(w io.Writer, p fleet.OfferingProvider) {
	_, _ = fmt.Fprintf(w, "  %s (%s)\n", p.Service.Label, p.OfferingProvenance)
	if p.Ownership != nil && p.Ownership.Owner != "" {
		_, _ = fmt.Fprintf(w, "    owner: %s\n", p.Ownership.Owner)
	}
	if p.CurrentRevision != nil {
		_, _ = fmt.Fprintf(w, "    current: %s\n", p.CurrentRevision.Label)
	}
	if p.Signature != nil {
		_, _ = fmt.Fprintf(w, "    publisher: %s (signature %s)\n", p.Publisher, p.Signature.Status)
	}
	if l := lifecycleText(p.Lifecycle); l != "" {
		_, _ = fmt.Fprintf(w, "    lifecycle: %s\n", l)
	}
	if p.Availability.State != "" {
		_, _ = fmt.Fprintf(w, "    availability: %s\n", p.Availability.State)
		for _, l := range p.Availability.Lines() {
			_, _ = fmt.Fprintln(w, "      "+l)
		}
	}
	if p.Successor != nil {
		_, _ = fmt.Fprintf(w, "    successor: %s\n", p.Successor.Text())
	}
	if p.LatestSupported != nil {
		_, _ = fmt.Fprintf(w, "    latest supported: %s\n", p.LatestSupported.Label)
	}
	versions := make([]string, 0, len(p.Versions.Items))
	for _, v := range p.Versions.Items {
		versions = append(versions, orDash(v.Version)+versionNotes(v))
	}
	_, _ = fmt.Fprintf(w, "    versions: %s\n", orDash(strings.Join(versions, "; ")))
	if p.Consume != nil {
		_, _ = fmt.Fprintf(w, "    To consume %s:\n", p.Service.Label)
		for line := range strings.Lines(p.Consume.YAML) {
			_, _ = fmt.Fprint(w, "      "+line)
		}
	}
}

// printObservedConsumers renders the callers seen calling a provider without
// declaring a use, and how many the caller's permissions hide.
func printObservedConsumers(w io.Writer, o *fleet.OfferingDetailData) {
	if l := o.ObservedConsumers.Line(); l != "" {
		_, _ = fmt.Fprintln(w, l)
	}
	if o.HiddenObservedConsumers > 0 {
		_, _ = fmt.Fprintf(w, "Observed callers you may not see: %d\n", o.HiddenObservedConsumers)
	}
}

// printTemplateText renders a golden path: what it is for, its signature,
// the plugins it names, what it requires, the services created from it and
// how to create one.
func printTemplateText(w io.Writer, summary string, t *fleet.TemplateDetail) {
	if t == nil {
		return
	}
	_, _ = fmt.Fprintf(w, "Golden path: %s\n", orDash(summary))
	if t.Signature == nil {
		_, _ = fmt.Fprintln(w, "Signature: not checked: no source that read it checks signatures")
	} else {
		_, _ = fmt.Fprintf(w, "Signature: %s%s\n  %s\n", t.Signature.Status, signatureReason(*t.Signature), t.SignatureNote)
	}
	if len(t.Plugins) > 0 {
		_, _ = fmt.Fprintln(w, "Plugins:")
		for _, p := range t.Plugins {
			_, _ = fmt.Fprintf(w, "  %s: %s\n", p.Name, orDash(p.Description))
		}
	}
	printOfferingUses(w, "Requirements:", t.Requirements)
	if t.UnresolvedRequirements.Total > 0 {
		_, _ = fmt.Fprintln(w, "Unresolved requirements:")
		for _, u := range t.UnresolvedRequirements.Items {
			_, _ = fmt.Fprintf(w, "  %s: %s\n", u.Ref, orDash(u.Reason))
		}
	}
	if t.HiddenRequirements > 0 {
		_, _ = fmt.Fprintf(w, "Hidden requirements: %d on services you may not see\n", t.HiddenRequirements)
	}
	printCreatedServices(w, t)
	if t.Instantiate != nil {
		_, _ = fmt.Fprintf(w, "Create a service: %s\n", t.Instantiate.CLI)
	} else {
		_, _ = fmt.Fprintf(w, "Create a service: %s\n", t.InstantiateReason)
	}
}

// printCreatedServices lists the services created from a golden path and
// how many came from each revision.
func printCreatedServices(w io.Writer, t *fleet.TemplateDetail) {
	if t.CreatedServices.Total == 0 && t.HiddenCreatedServices == 0 {
		return
	}
	_, _ = fmt.Fprintln(w, "Created services:")
	for _, c := range t.CreatedServices.Items {
		_, _ = fmt.Fprintf(w, "  %s\n", c.Label)
	}
	if t.CreatedServices.Truncated {
		_, _ = fmt.Fprintf(w, "  %d more\n", t.CreatedServices.Total-t.CreatedServices.Count)
	}
	if t.HiddenCreatedServices > 0 {
		_, _ = fmt.Fprintf(w, "  %d created services you may not see\n", t.HiddenCreatedServices)
	}
	var on []string
	for _, u := range t.ByRevision {
		on = append(on, fmt.Sprintf("%d on %s", u.Services, u.Version))
	}
	if len(on) > 0 {
		_, _ = fmt.Fprintf(w, "  by revision: %s\n", strings.Join(on, ", "))
	}

}

// signatureReason is what follows a signature status: the signer when it
// verified, else the reason when the check gives one.
func signatureReason(s fleet.BundleSignature) string {
	if s.Status == fleet.SignatureVerified {
		return ", signed by " + s.Signer
	}
	if s.Reason == "" {
		return ""
	}
	return ": " + s.Reason
}

// printOriginText renders a service's declared origin, what it resolves to
// and its creation checklist.
func printOriginText(w io.Writer, o *fleet.OriginDetail, steps []fleet.CreationStep) {
	if o == nil {
		return
	}
	_, _ = fmt.Fprintf(w, "Created from: %s (%s), %s\n", o.Ref, o.Digest, o.Provenance)
	if o.GoldenPath != nil {
		label := o.GoldenPath.Label
		if o.Revision != nil {
			label = o.Revision.Label
		}
		_, _ = fmt.Fprintf(w, "  golden path: %s\n", label)
		if b := o.Behind; b != nil {
			_, _ = fmt.Fprintf(w, "  behind its golden path: on %s, newest %s (info); plan the upgrade: %s\n", b.Version, b.Newest, b.Upgrade)
		}
	} else {
		_, _ = fmt.Fprintf(w, "  golden path: %s\n", orDash(o.Reason))
	}
	printCreationSteps(w, "Creation:", steps)
}

// printOfferingUses renders offering uses with their range, the provider's
// lifecycle and one provisioning line per environment.
func printOfferingUses(w io.Writer, title string, uses fleet.OfferingUsesPreview) {
	if uses.Total == 0 {
		return
	}
	_, _ = fmt.Fprintln(w, title)
	for _, u := range uses.Items {
		_, _ = fmt.Fprintf(w, "  %s -> %s (%s) via %s%s\n", u.Consumer.Label, u.Provider.Label, u.Offering, u.Via, useNotes(u))
		for _, st := range u.Provisioning {
			where := strings.TrimSpace(st.Environment + " " + st.Entry)
			if where != "" {
				where = " " + where
			}
			_, _ = fmt.Fprintf(w, "    provisioning%s: %s\n", where, provisioningText(st))
		}
	}
	printUsesTallies(w, uses)
}

// printUsesTallies renders what the bounded preview left out and the tallies
// over every use.
func printUsesTallies(w io.Writer, uses fleet.OfferingUsesPreview) {
	if uses.Truncated {
		_, _ = fmt.Fprintf(w, "  %d more\n", uses.Total-uses.Count)
	}
	r := uses.Range
	_, _ = fmt.Fprintf(w, "  range of all %d: %d satisfied, %d unsatisfied, %d unknown, %d not checked\n", uses.Total, r.Satisfied, r.Unsatisfied, r.Unknown, r.None)
	if p := uses.Phases; p != (fleet.PhaseTally{}) {
		_, _ = fmt.Fprintf(w, "  provisioning requests: %s\n", phaseText(p))
		_, _ = fmt.Fprintf(w, "  consumers by phase: %s\n", phaseText(uses.PhaseConsumers))
	}
}

// printResources renders the resources a service consumes, one per use: the
// provider and its owner and availability, what the service requested
// (declared), what each environment reports (observed, with the adapter,
// signature and time) and what Pacto knows about consumption. Uses whose
// provider the caller may not see are counted, never named.
func printResources(w io.Writer, d *fleet.ServiceDetailData) {
	uses := d.ConsumedOfferings
	if uses.Total == 0 && d.HiddenProviders == 0 {
		return
	}
	_, _ = fmt.Fprintln(w, "Resources:")
	for _, u := range uses.Items {
		printResource(w, u)
	}
	if uses.Total > 0 {
		printUsesTallies(w, uses)
	}
	if d.HiddenProviders > 0 {
		_, _ = fmt.Fprintf(w, "  at least %s from providers you may not see\n", words.Count(d.HiddenProviders, "resource", "resources"))
	}
	_, _ = fmt.Fprintln(w, "  "+fleet.ResourceActionsNote)
}

// printResource renders one use row of the Resources block.
func printResource(w io.Writer, u fleet.OfferingUse) {
	offering := "no offering"
	if u.Offering != "" {
		offering = "offering " + u.Offering
	}
	_, _ = fmt.Fprintf(w, "  %s (%s) via %s%s\n", u.Provider.Label, offering, u.Via, useNotes(u))
	for _, l := range u.ResourceLines() {
		_, _ = fmt.Fprintln(w, "    "+l)
	}
}

// useNotes is the range, provider lifecycle and successor range of a use, as
// the offering pages print them.
func useNotes(u fleet.OfferingUse) string {
	var s string
	if u.RangeStatus != "" {
		s += ", range " + rangeStatusText(u.RangeStatus, u.RangeReason)
	}
	if l := lifecycleText(u.ProviderLifecycle); l != "" {
		s += ", provider " + l
	}
	if u.SuccessorRange != "" {
		s += ", successor range " + u.SuccessorRange
	}
	if u.SupportedRange != "" {
		s += ", latest supported range " + u.SupportedRange
	}
	return s
}

// printRevisionPlace renders where a revision stands in its service, its
// declared pactoVersion with this Pacto's view of it, how many
// of the service's targets run it and which sources report about it.
func printRevisionPlace(w io.Writer, r *fleet.RevisionDetailData) {
	current := ""
	if r.Current {
		current = ", current"
	}
	_, _ = fmt.Fprintf(w, "Position: %d of %s, newest first%s\n", r.Position, words.Count(r.Revisions, "revision", "revisions"), current)
	if v := r.PactoVersionText(); v != "" {
		_, _ = fmt.Fprintf(w, "Pacto version: %s\n", v)
	}
	_, _ = fmt.Fprintf(w, "Targets: %d of the service's %d run this revision (%d exact, %d inferred)\n",
		r.ExactTargets.Total+r.InferredTargets.Total, r.ServiceTargets, r.ExactTargets.Total, r.InferredTargets.Total)
	c := r.EvidenceSourceCounts
	_, _ = fmt.Fprintf(w, "Evidence sources: %d (%d available, %d partial, %d stale, %d unavailable)\n", c.Total, c.Available, c.Partial, c.Stale, c.Unavailable)
}

// printDependents renders how many services depend on this one, by status,
// and how many the caller's permissions hide.
func printDependents(w io.Writer, d *fleet.ServiceDetailData) {
	if d.Dependents.Total == 0 && d.HiddenDependents == 0 {
		return
	}
	t := d.DependentsStatus
	_, _ = fmt.Fprintf(w, "Dependents: %d (%d compliant, %d non-compliant, %d unknown, %d other)\n",
		d.Dependents.Total, t.Compliant, t.NonCompliant, t.Unknown, t.Total()-t.Compliant-t.NonCompliant-t.Unknown)
	if d.HiddenDependents > 0 {
		_, _ = fmt.Fprintf(w, "%s you may not see\n", words.Count(d.HiddenDependents, "dependent", "dependents"))
	}
}

// printPlacement prints a service's environments, declared and observed, or
// nothing when it has none, then where its Stages are listed: the fleet holds
// no Stages. A partial answer says the targets are only those Pacto can see.
func printPlacement(w io.Writer, service string, p fleet.PlacementPreview, c fleet.Completeness) {
	if p.Total == 0 {
		return
	}
	_, _ = fmt.Fprintln(w, fleet.PlacementHeading(c)+":")
	for _, l := range p.Lines() {
		_, _ = fmt.Fprintln(w, l)
	}
	_, _ = fmt.Fprintln(w, fleet.StagesHint(service))
}

// changesFooter says where a change comes from and when it has a time.
const changesFooter = "Declared, read from contract revisions; a time is read from delivery history with --reached, and each says how it is known."

// printChanges prints every declared change across a service's revisions, or
// nothing when there is nothing to say.
func printChanges(w io.Writer, h fleet.ChangeHistoryPreview) {
	if h.Total == 0 && h.Gaps == 0 {
		return
	}
	_, _ = fmt.Fprintln(w, h.Heading()+":")
	for _, l := range h.Lines() {
		_, _ = fmt.Fprintln(w, l)
	}
	_, _ = fmt.Fprintln(w, changesFooter)
}

// provisioningText renders one provisioning status: its phase, (unsigned) for
// a report from an unsigned file, why (for Unknown, or in the provider's
// words) and when the provider says the resource expires.
func provisioningText(st fleet.ProvisioningStatus) string {
	s := st.Phase
	if st.Source != "" && !st.Verified {
		s += " (unsigned)"
	}
	if st.Reason != "" {
		s += ": " + st.Reason
	}
	if st.ExpiresAt != nil {
		s += ", expires " + st.ExpiresAt.UTC().Format(time.RFC3339)
	}
	if st.Suggestion != "" {
		s += "; " + st.Suggestion
	}
	return s
}

func printFleetAttention(cmd *cobra.Command, res *fleet.AttentionList, format string) error {
	fleet.KeepServedTools(res.Items, fleet.NoTools) // the CLI serves no MCP tool
	return formatResult(cmd, format, res, func() error {
		w := cmd.OutOrStdout()
		_, _ = fmt.Fprintf(w, "%d of %d attention item(s):\n", res.Count, res.Total)
		for _, it := range res.Items {
			action := ""
			if a := it.NextAction; a != nil {
				action = fmt.Sprintf(" (action: %s: %s)", a.Verb, a.CLI)
			}
			if it.Caller != nil {
				action += " (inferred service " + it.Caller.Key + ")"
			}
			if it.FixRange != "" { // R15-fields: the range the dashboard's Fix writes, semver.Widen
				action += " (fix range: " + it.FixRange + ")"
			}
			_, _ = fmt.Fprintf(w, "  [%s] %s %s: %s (next: %s)%s\n", it.Severity, it.Category, it.Label, it.Summary, orDash(it.NextStep), action)
		}
		warnProductPartial(cmd, res.Meta)
		return nil
	}, nil)
}

func printFleetNeighborhood(cmd *cobra.Command, nb *fleet.Neighborhood, format string) error {
	return formatResult(cmd, format, nb, func() error {
		w := cmd.OutOrStdout()
		for _, n := range nb.Nodes {
			_, _ = fmt.Fprintf(w, "  %s  depth=%d  owner=%s  status=%s\n", n.Ref.Label, n.Depth, orDash(n.Owner), orDash(n.Status))
		}
		for _, e := range nb.Edges {
			_, _ = fmt.Fprintf(w, "  %s -> %s  %s  %s\n", e.From.Label, e.To.Label, e.Provenance, orDash(e.Difference))
		}
		if nb.Truncated {
			_, _ = fmt.Fprintf(w, "truncated: %d of %s shown; raise --max-nodes to see more\n", len(nb.Nodes), words.Count(nb.TotalNodes, "service", "services"))
		}
		if nb.TruncatedEdges {
			_, _ = fmt.Fprintln(w, "truncated: some edges are not shown; raise --max-edges to see more")
		}
		warnProductPartial(cmd, nb.Meta)
		return nil
	}, nil)
}

// noteScopedPhase prints, on a complete answer (a partial one already lists
// every limitation), that a phase list scoped to one environment omits the
// consumers whose current revision does not declare it.
func noteScopedPhase(cmd *cobra.Command, m fleet.ProductMeta) {
	if m.Completeness != fleet.CompletenessComplete {
		return
	}
	for _, l := range m.Limitations {
		if l.Code == fleet.LimitationProvisioningEnvironmentScoped {
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "note: [%s] %s\n", l.Code, l.Message)
		}
	}
}

// warnProductPartial is warnPartial for a product answer's meta.
func warnProductPartial(cmd *cobra.Command, m fleet.ProductMeta) {
	warnPartial(cmd, fleet.Meta{Completeness: m.Completeness, AsOf: m.AsOf, Limitations: m.Limitations})
}
