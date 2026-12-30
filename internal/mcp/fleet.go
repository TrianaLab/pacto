package mcp

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/auditlog"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/dashboard/productview"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/tasks"
	"github.com/trianalab/pacto/v5/pkg/validation"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// fleetInstructions describe the read-only fleet query tools and how they differ
// from the authoring and generated-service tool families.
const fleetInstructions = "Pacto also exposes READ-ONLY fleet tools over the operational graph: " +
	"pacto_fleet_search, pacto_fleet_get, pacto_fleet_map, pacto_fleet_attention and " +
	"pacto_fleet_explain, plus pacto_impact, a read-only tool that projects a " +
	"semantic contract diff (old→new revision) onto the graph to answer which consumers a " +
	"change really affects. It reports the semantic classification, breaking changes, affected " +
	"consumers with confidence and compatibility, active targets and owners to review. " +
	"Distinguish the three tool families: authoring tools " +
	"(the contract-file and building-block tools pacto_capabilities lists) create and check contracts; generated service " +
	"tools (derived from a bundle's OpenAPI interfaces) invoke LIVE service operations; " +
	"fleet tools read the operational system and its state. Fleet tools only " +
	"OBSERVE: they never modify contracts, deploy, invoke services or grant " +
	"authorization. A dependency marked 'resolved' only names a provider that exists; read its " +
	"'rangeStatus' before saying the dependency is met; rangeStatus unknown with 'rangeReason' INFERRED_PROVIDER means the " +
	"provider is an inferred contract (under pacto-inferred, or signed only by this installation's operator), which Pacto never " +
	"checks a range against, so the dependency is unverified. Every fleet answer includes " +
	"'asOf' and 'completeness'. Treat a 'partial' or stale answer as incomplete " +
	"knowledge: when source coverage is incomplete, a missing result means unknown. " +
	"'meta.clusters' gives each cluster's status and, for a signed-in caller, whether it could be reviewed; a hidden cluster is unknown, never empty. " +
	"An external system (a vendor, managed service or legacy host no Pacto contract describes) is kind external, " +
	"keyed by its canonical identity; a dependency that joins one has toExternal set and resolved false. " +
	"A service's 'offering' names the offering it provides to other teams " +
	"(service.offering) and 'summary' says what it is for; search with 'offering' to find " +
	"every provider of one. Offerings are read from contracts and are unrelated to a " +
	"contract's capabilities, which are assertions a service makes about itself. " +
	"pacto_fleet_versions lists an offering's provider versions and which satisfy a range. " +
	"pacto_fleet_affected lists the revisions a vulnerability or a package range affects, where each runs, its owner and its consumers; an unknown revision is never safe. " +
	"pacto_fleet_revision_document reads one document a revision lists in docs, or its pacto.yaml; its contract, configuration and " +
	"policy content are on pacto_fleet_get {entity: true, kind: revision}. " +
	"An offering use's provisioning status is observed evidence from a provider adapter; Unknown " +
	"means no current report, never a failure or success. " +
	"Every fleet answer carries 'meta' (pacto_impact carries the same fields at the top level): " +
	"cite asOf, snapshotId and sources, and list limitations when you answer. Each edge carries " +
	"'provenance' (declared, observed, declared+observed or inferred: an external use read from a workload's configuration or pod spec, " +
	"an external use the inferred record of the consumer's newest revision names (external source kind repository; its inferredSources carry " +
	"the revision and a kind such as helmValues, compose, kustomize, sdk, terraform or crossplane; an sdk or terraform match is possible only, " +
	"since a library or a provisioned resource proves no call, and a crossplane match is possible unless the workload reads its connection Secret), " +
	"or a service dependency a revision's pacto.inferred.yaml names (inferredSources kind inferredRecord); none ever clears a gate) and a declared edge carries " +
	"'reconciliation'; each graph node says how it was reached. Say which kind each fact is: " +
	"declared in a contract, observed at runtime or inferred. Pacto uses 'inferred' in five " +
	"places: a transitive consumer in pacto_impact, a target linked to a revision by tag or " +
	"version match, an external use read from configuration or a revision's inferred record (relationship and external source provenance), " +
	"a service dependency only a revision's inferred record names (a direct consumer in pacto_impact, compatibility unknown) " +
	"and a detected provider row in pacto_fleet_attention {by_category: true} providers. pacto_fleet_entities " +
	"with template=only lists golden paths, the starting points of a block plan with start golden_path (pacto_block_plan, from pacto mcp --transport stdio); a " +
	"golden path is never a consumer, so it is absent from impact and offering consumers. " +
	"A service marked declaration: inferred is a workload no contract Pacto read describes (with workload.declarationUnverified, a contract Pacto could not read may describe it): " +
	"it never satisfies a dependency or clears a gate, and pacto_fleet_map {traverse: true} and pacto_impact answer about it partial with SERVICE_INFERRED; " +
	"workload.group says how the cluster groups it and from what. Use " +
	"pacto_fleet_entities to list owners, business domains and offerings, pacto_fleet_get {entity: true} " +
	"for one of them and pacto_fleet_attention for what needs attention, most severe first. " +
	"An attention item's nextAction names the operation, the CLI command and, when this server registers it, the tool that fixes it; " +
	"Pacto infers it from the item's code, and it grants nothing. " +
	"pacto_fleet_get {depth} lists the services around one service with their owners, for the " +
	"consumers a problem affects. Observed edges from a service-map source come from its sampled " +
	"service map: an edge it did not see may still exist. For when a problem started and which " +
	"signals degrade, ask the service-map source's own MCP tools (list_alerts, query_metric, service_map, correlate, " +
	"get_trace and render_rca) with the service names Pacto reports, and cite them; ask query_metric about a " +
	"resource's utilization and cost too, unless a resource carries reported consumption. A service-map read " +
	"with no spans is unknown, never healthy. " + overviewInstructions

// overviewInstructions explain pacto_fleet_attention {summary: true} and the words its answer
// uses for health and knowledge.
const overviewInstructions = "Use pacto_fleet_attention {summary: true} first for organization-wide questions. Its summary.operationalHealth " +
	"partitions operational targets: available (healthy), unavailable (failing: its own health check reports it is not " +
	"healthy, finding HEALTH_FAILING), unknown (Pacto cannot tell), notObserved (the revision declares no health " +
	"capability, which is not missing evidence; see summary.evidence.withoutEvidence for that) and degraded (always 0 " +
	"today); neither failing nor unknown changes compliance. summary.ownership is consistent (one declared owner), " +
	"conflicting, unowned (none declared) or unknown (no contract read). summary.knowledge partitions services into " +
	"described (nothing left out), withGaps and unknown, and knowledge.gaps counts what the contracts leave out " +
	"(noSummary, noDomain, noInterfaceDocs, noReadiness, notDeployed, unverifiedCapability). Unknown is never a pass: " +
	"report it as unknown."

// FleetQuerySource returns the query the fleet tools answer from: the current
// snapshot. It is asked once per call, so a long session follows a refreshing
// snapshot while each answer comes from exactly one.
type FleetQuerySource func(ctx context.Context) (*fleet.Query, error)

// FleetOptions configures the fleet tools beyond their query source.
type FleetOptions struct {
	// Impact registers pacto_impact; nil omits it, so a caller that cannot
	// resolve revisions degrades cleanly.
	Impact impactProvider
	// View, when set, narrows every fleet tool, impact included, to the calling
	// agent's view of the snapshot.
	View FleetView
	// DashboardURL, when set, is the base URL of a Pacto dashboard: fleet answers
	// then carry an href to each entity's page there.
	DashboardURL string
	// Reached, when set, reads as this process's own user when each change of
	// service svc reached its Stages and attaches it to h (q.AttachReached).
	// nil: the server reads no delivery for its callers.
	Reached ReachedReader
	// ErrorBudgets, when set, reads as this process's own user each Stage's
	// error budget for pacto_fleet_get's errorBudget; nil reads none.
	ErrorBudgets ErrorBudgetReader
	// AffectedGates, when set, reads as the caller what the vulnerability
	// gates judge pacto_fleet_affected's revisions by; New sets it from a
	// delivery mode whose API lists Stages. nil reads none, so the answer
	// says delivery.GatesUnread.
	AffectedGates AffectedGatesReader
	// Backups, when set, reads as this process's own user the backups of a
	// namespace for pacto_fleet_get's backups; nil reads none.
	Backups fleet.BackupReader
	// Stats registers pacto_stats; nil omits it.
	Stats StatsProvider
	// Audit registers pacto_fleet_audit over the Audit log; nil omits it.
	Audit *auditlog.Reader
	// Clusters registers pacto_fleet_clusters and counts the pending member
	// clusters in pacto_capabilities; nil omits both.
	Clusters ClustersProvider
	// Export registers pacto_export; nil omits it.
	Export ExportProvider
	// InstallationConfig reads what the operator was configured with, for
	// pacto_capabilities' installation; nil reads none.
	InstallationConfig func(context.Context) (*fleet.InstallationDeclared, fleet.SourceState)
	// Runs reads the CI run records a repository listing joins, for the
	// caller's view; nil reads none, so every last plan is unknown.
	Runs RunsReader
	// Records reads the run records pacto_fleet_facts counts its metric.*
	// facts over, for the caller's view, as the dashboard's GET /api/facts
	// does; nil reads none, so every metric answers unknown.
	Records func(ctx context.Context, q *fleet.Query) (*facts.Records, error)
	// Live reads what pacto_fleet_facts' live facts (facts.ReadsLive) count
	// beyond the snapshot, for the caller: the delivery Stages and decisions,
	// the drafts, the blocks and the Audit log, by the readers the
	// dashboard's GET /api/facts runs (dashboard.Server.FactsLive); nil reads
	// none, so every live fact answers unknown.
	Live func(ctx context.Context, q *fleet.Query) *facts.Live
	// Stages finds the one Stage that delivers service in environment, for
	// the exact operation call of an attention item a provision fixes; nil
	// (no delivery served) finds none, so such an item names no tool.
	Stages StageFinder
}

// StageFinder finds the one Stage that delivers service in environment as
// the caller sees it; ok is false when there is none or more than one.
type StageFinder func(ctx context.Context, service, environment string) (namespace, stage string, ok bool)

// deliveryStages is the StageFinder over api's service status: the one
// Stage of the caller's own cluster in the environment.
func deliveryStages(api DeliveryAPI) StageFinder {
	return func(ctx context.Context, service, environment string) (string, string, bool) {
		st, err := api.Status(ctx, delivery.StatusQuery{Service: service})
		if err != nil {
			return "", "", false
		}
		var found *delivery.StageRow
		for i := range st.Stages {
			if r := &st.Stages[i]; r.Environment == environment && r.Cluster == "" {
				if found != nil {
					return "", "", false // two Stages: no exact call
				}
				found = r
			}
		}
		if found == nil {
			return "", "", false
		}
		return found.Namespace, found.Stage, true
	}
}

// RunsReader reads the CI run records the caller may see: full is the
// unrestricted query, view the caller's view of it (nil for an
// unrestricted caller).
type RunsReader func(ctx context.Context, full, view *fleet.Query) (*fleet.CIRuns, error)

// ReachedReader attaches to h when each change of service svc reached its
// Stages, read as the caller.
type ReachedReader func(ctx context.Context, q *fleet.Query, svc fleet.ServiceKey, h *fleet.ChangeHistoryPreview)

// AffectedGatesReader reads, as the caller, the Stages and the policy's
// vulnerability settings the vulnerability gates judge a revision by.
type AffectedGatesReader func(ctx context.Context) delivery.AffectedGates

// ErrorBudgetReader reads, as the caller, the error budget the delivery
// promoter last read on each Stage of service svc.
type ErrorBudgetReader func(ctx context.Context, svc fleet.ServiceKey) fleet.ServiceErrorBudgets

// httpNotRead is why a server with no ReachedReader leaves times unread.
const httpNotRead = "this server answers over HTTP and reads no delivery for its callers; run pacto mcp over stdio beside the agent"

// FleetView narrows q to what the verified caller may see (caller is nil over
// stdio). An error is answered as the tool's error, never as a smaller answer.
type FleetView func(ctx context.Context, caller *auth.TokenInfo, q *fleet.Query) (*fleet.Query, error)

// viewed is handler h over the current query from src, narrowed by view when
// one is set. An argument with a cursor reads the snapshot the cursor pins.
func viewed[A any](src FleetQuerySource, view FleetView, h func(*fleet.Query) mcpsdk.ToolHandlerFor[A, any]) mcpsdk.ToolHandlerFor[A, any] {
	return func(ctx context.Context, req *mcpsdk.CallToolRequest, a A) (*mcpsdk.CallToolResult, any, error) {
		if p, ok := any(a).(interface{ cursorPin() (string, error) }); ok {
			pin, err := p.cursorPin()
			if err != nil {
				return nil, nil, err
			}
			ctx = withPin(ctx, pin)
		}
		full, q, err := viewPair(ctx, req, src, view)
		if err != nil {
			return nil, nil, err
		}
		if n := noteFrom(ctx); n != nil {
			n.snapshotID = q.SnapshotID()
		}
		if q != full {
			ctx = context.WithValue(ctx, fullKey{}, full)
		}
		res, out, err := h(q)(ctx, req, a)
		if err == nil && res != nil && !res.IsError && full.SnapshotForSerialization().Completeness == fleet.CompletenessEmpty {
			res.Content = append(res.Content, &mcpsdk.TextContent{Text: EmptyFleetHint})
		}
		return res, out, err
	}
}

// EmptyFleetHint is what every fleet answer adds when no source of this
// server read any record (cold test 9, C27): the answer is empty because
// nothing was read, and the flags that read something.
const EmptyFleetHint = "The fleet is empty: no source of this server read a contract or a running target, so this answer knows nothing yet. " +
	"Ask the person to restart pacto mcp --fleet with a source: --local <folder with pacto.yaml files>, --oci <registry>/<repository> " +
	"or --k8s (the cluster your kubeconfig reaches); pacto fleet takes the same flags."

// fullKey carries, in a viewed call's context, the unrestricted query the
// caller's view narrows.
type fullKey struct{}

// fullAndView are the unrestricted query and the caller's view of it (nil
// when the caller sees everything) of a call that answers from q.
func fullAndView(ctx context.Context, q *fleet.Query) (full, view *fleet.Query) {
	if full, ok := ctx.Value(fullKey{}).(*fleet.Query); ok {
		return full, q
	}
	return q, nil
}

// viewQuery is the current query from src, narrowed by view when one is set.
func viewQuery(ctx context.Context, req *mcpsdk.CallToolRequest, src FleetQuerySource, view FleetView) (*fleet.Query, error) {
	_, q, err := viewPair(ctx, req, src, view)
	return q, err
}

// viewPair is the current query from src and its narrowing by view when one
// is set, else that query twice.
func viewPair(ctx context.Context, req *mcpsdk.CallToolRequest, src FleetQuerySource, view FleetView) (full, q *fleet.Query, err error) {
	full, err = src(ctx)
	if err != nil || view == nil {
		return full, full, err
	}
	var caller *auth.TokenInfo
	if req != nil && req.Extra != nil {
		caller = req.Extra.TokenInfo
	}
	q, err = view(ctx, caller, full)
	return full, q, err
}

// addFleetTool registers one fleet tool: answered from the current (viewed)
// query, with a dashboard URL linked to the dashboard, and within the
// budget table's cap (budgeted), shrunk as spec says when one is passed.
func addFleetTool[A any](server *mcpsdk.Server, tool *mcpsdk.Tool, src FleetQuerySource, opts FleetOptions, h func(*fleet.Query) mcpsdk.ToolHandlerFor[A, any], spec ...budgetSpec[A]) {
	tool.Annotations = readOnly(true)
	withDetail(tool)
	addTool(server, tool, budgeted(tool.Name, linkHrefs(tool.Name, hrefPrefix(opts), viewed(src, opts.View, h)), append(spec, budgetSpec[A]{})[0]))
}

// entitiesSpec pages pacto_fleet_entities; pacto_fleet_get {entity: true} answers one
// of its rows whole, but a consumable row's providers, which it does not
// carry: for those the rest is the same list with detail full.
func entitiesSpec() budgetSpec[fleetEntitiesArgs] {
	spec := pagedSpec[fleetEntitiesArgs]()
	spec.detail = func(item map[string]any) *restCall {
		if _, consumable := item["consumable"]; consumable {
			return nil
		}
		return &restCall{Tool: "pacto_fleet_get", Arguments: map[string]any{"entity": true, "kind": item["kind"], "key": item["key"], "detail": detailFull}}
	}
	return spec
}

// hrefPrefix is the dashboard base every href is prefixed with, empty without
// a dashboard URL.
func hrefPrefix(opts FleetOptions) string {
	if opts.DashboardURL == "" {
		return ""
	}
	return strings.TrimRight(opts.DashboardURL, "/") + "/#"
}

// registerFleetTools adds the read-only fleet query tools, plus the
// read-only pacto_impact tool when an impact provider is supplied.
// served reports whether this server registers a tool: a next action names
// only a tool it does.
func registerFleetTools(server *mcpsdk.Server, src FleetQuerySource, opts FleetOptions, served func(string) bool) {
	link := opts.DashboardURL != ""
	addFleetTool(server, fleetSearchTool(), src, opts, fleetSearchHandler, pagedSpec[fleetSearchArgs]())
	addFleetTool(server, fleetGetTool(), src, opts, func(q *fleet.Query) mcpsdk.ToolHandlerFor[fleetGetArgs, any] {
		return fleetGetHandler(q, opts.ErrorBudgets, opts.Backups)
	})
	addFleetTool(server, fleetGraphTool(), src, opts, fleetGraphHandler)
	addFleetTool(server, fleetStatusTool(), src, opts, fleetStatusHandler, pagedSpec[fleetStatusArgs]())
	addFleetTool(server, fleetFactsTool(), src, opts, func(q *fleet.Query) mcpsdk.ToolHandlerFor[fleetFactsArgs, any] {
		return fleetFactsHandler(q, opts.Records, opts.Live)
	})
	addFleetTool(server, fleetExplainTool(), src, opts, func(q *fleet.Query) mcpsdk.ToolHandlerFor[fleetExplainArgs, any] {
		return fleetExplainHandler(q, served)
	})
	addFleetTool(server, fleetEntitiesTool(), src, opts, func(q *fleet.Query) mcpsdk.ToolHandlerFor[fleetEntitiesArgs, any] {
		return fleetEntitiesHandler(q, link, opts.InstallationConfig, opts.Runs)
	}, entitiesSpec())
	addFleetTool(server, fleetEntityTool(), src, opts, func(q *fleet.Query) mcpsdk.ToolHandlerFor[fleetEntityArgs, any] {
		return fleetEntityHandler(q, link, opts.Reached, served)
	})
	addFleetTool(server, fleetAttentionTool(), src, opts, func(q *fleet.Query) mcpsdk.ToolHandlerFor[fleetAttentionArgs, any] {
		return fleetAttentionHandler(q, link, served, opts.Stages)
	}, pagedSpec[fleetAttentionArgs]())
	addFleetTool(server, fleetNeighborhoodTool(), src, opts, func(q *fleet.Query) mcpsdk.ToolHandlerFor[fleetNeighborhoodArgs, any] {
		return fleetNeighborhoodHandler(q, link)
	})
	addFleetTool(server, fleetMapTool(), src, opts, func(q *fleet.Query) mcpsdk.ToolHandlerFor[fleetMapArgs, any] {
		return fleetMapHandler(q, link)
	}, pagedSpec[fleetMapArgs]())
	addFleetTool(server, fleetVersionsTool(), src, opts, fleetVersionsHandler)
	addFleetTool(server, fleetAffectedTool(), src, opts, func(q *fleet.Query) mcpsdk.ToolHandlerFor[fleetAffectedArgs, any] {
		return fleetAffectedHandler(q, opts.InstallationConfig, opts.AffectedGates)
	}, pagedSpec[fleetAffectedArgs]())
	addFleetTool(server, fleetCostTool(), src, opts, fleetCostHandler, pagedSpec[fleetCostArgs]())
	addFleetTool(server, fleetOverviewTool(), src, opts, func(q *fleet.Query) mcpsdk.ToolHandlerFor[struct{}, any] {
		return fleetOverviewHandler(q, link, served)
	})
	addFleetTool(server, fleetRevisionDocumentTool(), src, opts, func(q *fleet.Query) mcpsdk.ToolHandlerFor[fleetRevisionDocumentArgs, any] {
		return fleetRevisionDocumentHandler(q, link)
	})
	registerImpactTool(server, src, opts)
	if opts.Stats != nil {
		addTool(server, statsTool(), statsHandler(src, opts.View, opts.Stats))
	}
	if opts.Audit != nil {
		addTool(server, fleetAuditTool(), fleetAuditHandler(src, opts.View, opts.Audit))
	}
	if opts.Clusters != nil {
		tool, h := clusterListTool(), clusterListHandler(opts.Clusters)
		addTool(server, tool, h)
		addAlias(server, "pacto_cluster_list", tool, h)
	}
	if opts.Export != nil {
		addTool(server, exportTool(), exportHandler(opts.Export))
	}
}

// registerImpactTool adds pacto_impact over src when opts carries an impact
// provider: impact analyses over the snapshot the other tools answer from
// (the caller's view of it when there is one), so one session's answers
// agree.
func registerImpactTool(server *mcpsdk.Server, src FleetQuerySource, opts FleetOptions) {
	if opts.Impact != nil {
		addTool(server, impactTool(), linkHrefs("pacto_impact", hrefPrefix(opts), viewed(src, opts.View, func(vq *fleet.Query) mcpsdk.ToolHandlerFor[impactArgs, any] {
			return impactHandler(opts.Impact, vq.SnapshotForSerialization())
		})))
	}
}

func fleetSearchTool() *mcpsdk.Tool {
	return &mcpsdk.Tool{
		Name: "pacto_fleet_search",
		Description: "Search logical services in the operational graph. Read-only. " +
			"Returns a bounded, deterministically ordered list with an asOf time and completeness. " +
			"Each service's 'owner' is the structured owner (team, dri, contacts), as in pacto_fleet_get. " +
			"A search on text alone (no other filter, offset 0) also lists, in 'externals', up to 20 external systems whose identity, label or alias holds the text, " +
			"with 'externalsTotal'; any other filter or a later page lists none. " +
			"Services are ordered by key; page with cursor and page_size: pass nextCursor, with the same arguments, for the next page.",
		InputSchema: inputSchema(withPageProps(map[string]property{
			"text":            {Type: "string", Description: "Substring over service name, summary, owner and pre-release (pr-482 finds 0.3.1-pr.482)"},
			"owner":           {Type: "string", Description: "Filter by owner team, DRI or contact"},
			"business_domain": {Type: "string", Description: "Filter by business domain (service.domain), " + fleet.NoBusinessDomain + " for services that declare none, or " + fleet.UnknownBusinessDomain + " for services whose domain Pacto cannot tell"},
			"offering":        {Type: "string", Description: "Filter by the offering a service provides (service.offering), such as postgresql or shared-config"},
			// Read from the fleet's own table, never a hand-kept copy: the copy had
			// gone stale and omitted Warning and Reference, so an agent that trusted
			// the enum could not ask for two reachable statuses at all, and its
			// per-status sweep quietly excluded those services from every answer.
			"status":         {Type: "string", Description: "Aggregate status", Enum: fleet.CanonicalStatuses()},
			"compliance":     {Type: "string", Description: "Filter to services with a target of this compliance"},
			"source":         {Type: "string", Description: "Filter by observing source id"},
			"scope":          {Type: "string", Description: "Correlate to a target with this scope"},
			"workload":       {Type: "string", Description: "Workload type", Enum: []string{"service", "job", "scheduled"}},
			"has_capability": {Type: "boolean", Description: "Only services that declare a capability assertion (health, metrics or an extension) about themselves"},
			"has_dependency": {Type: "boolean", Description: "Only services declaring a dependency"},
			"ready":          {Type: "boolean", Description: "Only operationally ready services"},
			"not_ready":      {Type: "boolean", Description: "Only services not operationally ready"},
			"template":       {Type: "string", Description: "only: keep only golden paths (services whose contract declares service.template and that run nowhere); exclude: leave them out. Empty lists every service, golden paths marked 'template'", Enum: []string{fleet.TemplateOnly, fleet.TemplateExclude}},
			"declaration":    {Type: "string", Description: "inferred: only services Pacto infers from workloads no contract describes; declared: leave them out. Empty lists every service, inferred ones marked 'declaration: inferred'", Enum: []string{fleet.DeclarationDeclared, fleet.DeclarationInferred}},
			"label":          {Type: "array", Items: "string", Description: "Target labels as key=value; every pair must match one target of the service"},
			"limit":          {Type: "integer", Description: deprecatedPaging + "Maximum results (bounded)"},
			"offset":         {Type: "integer", Description: deprecatedPaging + "Number of results to skip, for paging"},
			"installation":   {Type: "string", Description: installationArgNote + " text matches a child service's name or domain; the other filters do not apply"},
		}), nil),
	}
}

// fleetSearchArgs mirrors pacto_fleet_search's declared schema. The field names
// are the wire names, so a mistyped argument is rejected against the schema
// before it reaches the query instead of decoding to a zero that reads as
// "filter not requested".
type fleetSearchArgs struct {
	fleet.SearchFilter
	Label        []string `json:"label"`
	Installation string   `json:"installation"`
	pageArgs
}

func fleetSearchHandler(q *fleet.Query) mcpsdk.ToolHandlerFor[fleetSearchArgs, any] {
	return func(ctx context.Context, _ *mcpsdk.CallToolRequest, a fleetSearchArgs) (*mcpsdk.CallToolResult, any, error) {
		labels, err := fleet.ParseLabels(a.Label)
		if err != nil {
			return nil, nil, argumentInvalid("label", err)
		}
		pg, err := a.resolve(ctx, a, a.Offset, a.Limit)
		if err != nil {
			return nil, nil, err
		}
		a.Offset, a.Limit = pg.offset, pg.limit
		if a.Installation != "" {
			child, err := installationAnswer(q.Installations, fleet.InstallationQuery{Installation: a.Installation, Text: a.Text, Offset: a.Offset, Limit: a.Limit})
			if err != nil {
				return nil, nil, err
			}
			r, err := jsonResult(withNextCursor(child, pg, a.Offset+cmp.Or(a.Limit, fleet.DefaultSearchLimit), child.More))
			return r, nil, err
		}
		f := a.SearchFilter
		f.Labels = labels
		res, err := q.Search(f)
		if err != nil {
			return nil, nil, err
		}
		next := a.Offset + res.Count
		r, err := jsonResult(withNextCursor(res, pg, next, next < res.Total))
		if err == nil && res.Total == 0 && q.ReadsOnlyFolders() {
			r = withKey(r, "next", noRegistryNext)
		}
		return r, nil, err
	}
}

// fleetProvenanceNote says what a service's replacements and field
// provenance carry, in pacto_fleet_get, pacto_fleet_explain and
// pacto_fleet_get {entity: true} alike.
const fleetProvenanceNote = "Each 'replaces' entry carries 'link' (pacto-target, or inferred-from when a person's signed " +
	"declaration named the inferred service), 'by' (who signed that declaration), 'revision' and 'workload' (what the inferred " +
	"service showed, inferred; absent when Pacto read no workload for it here); 'replacesHidden' counts replacements whose " +
	"workload you may not see. 'fields' is present only for a service whose current revision carries a declaration or that " +
	"replaced an inferred service through one; its absence says nothing about provenance. It says where each field of the " +
	"current revision comes from: provenance declared, accepted (with 'by'), attested or inferred, with " +
	"'source', 'asOf' and 'completeness'. A 'proposed' range is never declared and never clears a gate."

func fleetGetTool() *mcpsdk.Tool {
	return &mcpsdk.Tool{
		Name: "pacto_fleet_get",
		Description: "Inspect a logical service (owner, revisions, targets, dependencies, dependents, tools, skills) " +
			"or an operational target (compliance, findings, coverage, freshness). A dependency's 'resolved' " +
			"only says the provider exists in the fleet; its 'rangeStatus' (satisfied, unsatisfied, unknown) " +
			"says whether the provider version satisfies the declared range, and 'rangeReason' INFERRED_PROVIDER says it is unknown because " +
			"the provider is an inferred contract. 'owner' has the same shape " +
			"(team, dri, contacts) here and in pacto_fleet_search. A service's 'ownerProvenance' says where its owner " +
			"comes from: declared (a revision), declared-via-target (the contract a target runs), attested (read from the " +
			"repository at the commit a verified CI identity signed; 'ownerSource' names the file and line, commit and signer; " +
			"routes reviews, never clears a gate) or inferred; " +
			"an inferred owner never fills 'owner'. 'inferredOwner' and 'inferredBusinessDomain' are hints a source outside " +
			"every contract reports (such as a platform catalog), each with 'source', 'where' and 'asOf'; they are never an owner or a domain. " +
			"Each revision's 'provenance' says whether its " +
			"bundle signature was checked against a publisher rule, pin or policy (verified, unverified, " +
			"unsigned, unknown) and lists its OCI referrers, when a registry source checked them; absent means " +
			"no source checked. Give service as external:<identity> for an external system: its sources (each with " +
			"its provenance), consumers, the catalog entry that classified it, 'hiddenConsumers' you may not see " +
			"and 'provider', the inferred contract Pacto published for it, which is never a service. " +
			"'replaces' lists the inferred services this service replaced when a Pacto target took over their workload or a " +
			"person's accepted declaration named them ('link'); " +
			"asked for by such an old key, the answer is the declared service with 'replacedFrom'. " +
			"'consumers': its first " + words.Count(maxConsumers, "user", "users") + ". " +
			"A contributed service is inferred: a producer's record, never a contract; its 'contribution' names the producer, " +
			"the record read, its 'asOf' and whether it is 'stale', and it never clears a gate. A target's 'reportedBy' names the " +
			"producer that reported it through an Evidence Server. " + fleetProvenanceNote + " Read-only.",
		InputSchema: inputSchema(map[string]property{
			"service":      {Type: "string", Description: "Logical service name, or external:<identity> for an external system"},
			"target":       {Type: "string", Description: "Operational target key or name (use instead of service)"},
			"offering":     {Type: "string", Description: "Offering slug (use instead of service): its detail, and for an offering that implements a canonical interface the interface, the adapters bound per environment and class with their conformance, joined resources and consumer portability under entity.implementation"},
			"installation": {Type: "string", Description: installationArgNote + " service is the child service's name or domain/name"},
			"errorBudget":  {Type: "boolean", Description: "For a service: also read, as this process's user, the error budget the delivery promoter last read on each of its Stages ('errorBudgets': each with remaining percent, source and asOf, or unknown with why; 'read' says how completely)"},
			"backups": {Type: "string", Description: "With service, a configuration that claims PostgreSQL, a bucket or a volume: instead, its backups: the attached policy (null for none), what its offering restores, " +
				"runs that succeeded or failed and the range a restore reaches; 'unread' says why runs are missing. Back up or restore with pacto_delivery_operation_plan"},
			"prerequisites": {Type: "boolean", Description: "With service: instead, what its newest revision needs that Pacto does not make"},

			"environment": {Type: "string", Description: "A preview's environment, preview-<id> (use instead of service): its owner, expires and ttlLeft, each box's state (ready, provisioning, failed or unknown, a route's url) and each connection's ok (null when unknown)"},
		}, nil),
	}
}

type fleetGetArgs struct {
	Service      string `json:"service"`
	Target       string `json:"target"`
	Offering     string `json:"offering"`
	Installation string `json:"installation"`
	ErrorBudget  bool   `json:"errorBudget,omitempty"`
	Backups      string `json:"backups,omitempty"`
	Prereqs      bool   `json:"prerequisites,omitempty"`
	Environment  string `json:"environment,omitempty"`
}

func fleetGetHandler(q *fleet.Query, budgets ErrorBudgetReader, backups fleet.BackupReader) mcpsdk.ToolHandlerFor[fleetGetArgs, any] {
	return func(ctx context.Context, _ *mcpsdk.CallToolRequest, a fleetGetArgs) (*mcpsdk.CallToolResult, any, error) {
		res, err := fleetGetAnswer(ctx, q, a, budgets, backups)
		if err != nil {
			// a refusal is no NotFoundError, so folderNotFound passes it through
			return nil, nil, folderNotFound(q, err)
		}
		r, err := jsonResult(res)
		return r, nil, err
	}
}

// serviceAnswer is a service as pacto_fleet_get answers it: its view and
// the first maxConsumers services that send to it through a use, with
// their total when it lists fewer.
type serviceAnswer struct {
	*fleet.ServiceView
	Consumers      []fleet.UseConsumer `json:"consumers,omitempty"`
	ConsumersTotal int                 `json:"consumersTotal,omitempty"`
}

// maxConsumers is how many consumers pacto_fleet_get lists within its
// budget; pacto_block_get detail consumers pages every use.
const maxConsumers = 2

// withConsumers is v with the first maxConsumers of cs.
func withConsumers(v *fleet.ServiceView, cs []fleet.UseConsumer) serviceAnswer {
	if len(cs) > maxConsumers {
		return serviceAnswer{ServiceView: v, Consumers: cs[:maxConsumers], ConsumersTotal: len(cs)}
	}
	return serviceAnswer{ServiceView: v, Consumers: cs}
}

// fleetGetAnswer is what pacto_fleet_get answers for a: the one entity its
// first set argument names, or the refusal of arguments that name none.
func fleetGetAnswer(ctx context.Context, q *fleet.Query, a fleetGetArgs, budgets ErrorBudgetReader, backups fleet.BackupReader) (any, error) {
	switch {
	case a.Installation != "" && a.Service == "":
		return nil, refusal.New(refusal.ArgumentInvalid, "service", "name the child service to get with installation")
	case a.Installation != "":
		return installationAnswer(q.Installations, fleet.InstallationQuery{Installation: a.Installation, Service: a.Service})
	case a.Target != "":
		return q.GetTarget(a.Target)
	case a.Offering != "":
		return q.EntityDetail(fleet.KindOffering, a.Offering)
	case a.Environment != "":
		return q.PreviewState(a.Environment, time.Now())
	case a.Backups != "" && a.Service == "":
		return nil, refusal.New(refusal.ArgumentInvalid, "service", "name the service whose configuration backups names")
	case a.Backups != "":
		return q.Backups(ctx, fleet.BackupsQuery{Service: a.Service, Configuration: a.Backups}, backups, time.Now())
	case a.Prereqs && a.Service == "":
		return nil, refusal.New(refusal.ArgumentInvalid, "service", "name the service whose prerequisites to read")
	case a.Prereqs:
		return q.Prerequisites(fleet.PrerequisitesQuery{Service: a.Service})
	case strings.HasPrefix(a.Service, fleet.ExternalSubjectPrefix):
		return q.GetExternal(a.Service)
	case a.Service != "":
		return serviceOf(ctx, q, a, budgets)
	}
	// Exactly one of the two is required, which no schema keyword the
	// declared map can carry expresses, so the handler still checks it.
	return nil, refusal.New(refusal.ArgumentInvalid, "service", "provide 'service', 'target' or 'offering'")
}

// serviceOf is the service a names, with its error budgets when asked and
// the services that send to it, marked local when read from a checkout.
func serviceOf(ctx context.Context, q *fleet.Query, a fleetGetArgs, budgets ErrorBudgetReader) (any, error) {
	v, err := serviceWithBudgets(ctx, q, a, budgets)
	if err != nil {
		return nil, err
	}
	return withCheckout(withConsumers(v, q.UseConsumers(a.Service))), nil
}

// folderNotFound names the restart a server that reads only folders needs
// when what was asked is not in its fleet; any other error stays as it is.
func folderNotFound(q *fleet.Query, err error) error {
	if nf := new(fleet.NotFoundError); errors.As(err, &nf) && q.ReadsOnlyFolders() {
		return refusal.New(refusal.NotFound, nf.Kind, nf.Error()+": "+noRegistryNext).WithCLI(tasks.RestartCommand("<registry>")).WithMCP("")
	}
	return err
}

// noRegistryNext is the next step of a fleet answer that found nothing on a
// server that reads only folders (cold test r14 C19): a service published
// to a registry is not in this fleet until the server reads that registry.
var noRegistryNext = "this server reads only local folders, so a service published to a registry is not in its fleet: " +
	tasks.AskRestart + tasks.RestartCommand("<registry>") + " (" + tasks.RestartAsNote + ")"

// localService is a service view read from a checkout: the folder and how
// pacto_block_plan names it, since no registry holds it by name (cold test
// r13 M19).
type localService struct {
	serviceAnswer
	Checkout string `json:"checkout"`
	PlanAs   string `json:"planAs"`
	Local    string `json:"local"`
}

// withCheckout is v marked local when a revision of it was read from a
// folder (a file:// ref), else v.
func withCheckout(v serviceAnswer) any {
	dir, ok := "", false
	for _, r := range v.Revisions {
		if d, local := strings.CutPrefix(r.RequestedRef, "file://"); local && !ok {
			dir, ok = d, true
		}
	}
	if !ok {
		return v
	}
	if !block.NamesCheckout(dir) {
		dir = "./" + dir
	}
	return localService{serviceAnswer: v, Checkout: dir, PlanAs: "service/" + dir,
		Local: "read from the checkout " + dir + ", not a registry: pacto_block_plan names it by its folder, " + dir + ", until it is published"}
}

// serviceWithBudgets is the service a names, with its Stages' error budgets
// when a asks for them: read with budgets, or not read over HTTP.
func serviceWithBudgets(ctx context.Context, q *fleet.Query, a fleetGetArgs, budgets ErrorBudgetReader) (*fleet.ServiceView, error) {
	v, err := q.GetService(a.Service)
	switch {
	case err != nil || !a.ErrorBudget:
	case budgets == nil:
		v.ErrorBudgets = &fleet.ServiceErrorBudgets{Read: fleet.BudgetsNotRead, Reason: httpNotRead, Items: []fleet.StageErrorBudget{}}
	default:
		b := budgets(ctx, v.Service.Key)
		v.ErrorBudgets = &b
	}
	return v, err
}

// installationArgNote says what the installation argument of the fleet
// tools reads (A5): one child installation, answered installation > domain >
// service with its asOf and completeness; an unread child answers its error
// and partial, never an empty list.
const installationArgNote = "One child installation this one reads (pacto_fleet_attention {by_category: true} lists them): the answer is that child's services by domain, with its asOf and completeness; an unread child answers its error and partial, never an empty list;"

// installationAnswer reads one child installation through read
// (Installations or InstallationDetail); a lookup that names no child is
// ArgumentInvalid.
func installationAnswer(read func(fleet.InstallationQuery) (*fleet.InstallationsResult, error), iq fleet.InstallationQuery) (*fleet.InstallationsResult, error) {
	res, err := read(iq)
	if invalid := new(fleet.InvalidQueryError); errors.As(err, &invalid) {
		return nil, refusal.New(refusal.ArgumentInvalid, "installation", err.Error())
	}
	return res, err
}

func fleetGraphTool() *mcpsdk.Tool {
	return &mcpsdk.Tool{
		Name: "pacto_fleet_graph",
		Description: "Traverse fleet dependencies or dependents from a service. Cycle-safe. " +
			"Reports reached nodes with depth, path and 'provenance' (how the edge that reached the node is known: " +
			"declared, observed or declared+observed, or inferred for an external system's consumer known only from its configuration, " +
			"a service dependency only a revision's inferred record names or a runtime call one of whose ends no contract describes), cycles, unresolved dependencies and 'truncated'. " +
			"An inferred edge (provenance inferred, with 'observedSources') is a call sources saw where no contract describes one end: it never satisfies a dependency, never feeds an impact verdict and never clears a gate. " +
			"A service asked for by the key of an inferred service it replaced answers as that service with 'replacedFrom' (from, to, the Pacto target and when). " +
			"Edges to external systems are drawn whether declared, observed or inferred. " +
			"Each edge carries 'provenance' and, for a declared edge, 'reconciliation'. " +
			"A declared edge appears once per contract revision that declares it ('fromRevision'). " +
			"Rooted at a revision or target, a dependencies traversal takes its first step over that revision's declared edges only; deeper steps are service-level and include observed edges. " +
			"Rooted at external:<identity>, it walks the external system's consumers with direction dependents; an external system has no dependencies Pacto knows. Read-only.",
		InputSchema: inputSchema(map[string]property{
			"service":    {Type: "string", Description: "Root logical service name (aggregates across its revisions), or external:<identity>"},
			"revision":   {Type: "string", Description: "Root a specific contract revision key (exact, not latest)"},
			"target":     {Type: "string", Description: "Root the revision linked to this operational target key or name"},
			"direction":  {Type: "string", Description: "Traversal direction (default dependencies, dependents for an external: root)", Enum: []string{"dependencies", "dependents"}},
			"transitive": {Type: "boolean", Description: "Traverse transitively"},
			"max_depth":  {Type: "integer", Description: "Maximum transitive depth (0 = unlimited)"},
			"installation": {Type: "string", Description: installationArgNote + " service is the child service's name or domain/name; the answer is partial (" +
				fleet.LimitationInstallationSummary + "): the child answers its own edges"},
		}, nil),
	}
}

type fleetGraphArgs struct {
	Service      string `json:"service"`
	Revision     string `json:"revision"`
	Target       string `json:"target"`
	Direction    string `json:"direction"`
	Transitive   bool   `json:"transitive"`
	MaxDepth     int    `json:"max_depth"`
	Installation string `json:"installation"`
}

func fleetGraphHandler(q *fleet.Query) mcpsdk.ToolHandlerFor[fleetGraphArgs, any] {
	return func(_ context.Context, _ *mcpsdk.CallToolRequest, a fleetGraphArgs) (*mcpsdk.CallToolResult, any, error) {
		if a.Installation != "" {
			res, err := installationAnswer(q.InstallationDetail, fleet.InstallationQuery{Installation: a.Installation, Service: a.Service})
			if err != nil {
				return nil, nil, err
			}
			r, err := jsonResult(res)
			return r, nil, err
		}
		// Unset stays unset: dependencies for a service, dependents for an
		// external: root, as on the CLI and the dashboard.
		var dir fleet.Direction
		switch a.Direction {
		case "":
		case "dependents":
			dir = fleet.DirectionDependents
		default:
			dir = fleet.DirectionDependencies
		}
		res, err := q.Graph(fleet.GraphQuery{
			Service:    a.Service,
			Revision:   fleet.RevisionKey(a.Revision),
			Target:     a.Target,
			Direction:  dir,
			Transitive: a.Transitive, MaxDepth: a.MaxDepth,
			IncludeObserved: true,
		})
		if err != nil {
			return nil, nil, err
		}
		r, err := jsonResult(res)
		return r, nil, err
	}
}

func fleetStatusTool() *mcpsdk.Tool {
	return &mcpsdk.Tool{
		Name: "pacto_fleet_status",
		Description: "Report services and targets needing attention: non-compliant, unknown, invalid, " +
			"stale evidence, missing readiness, unresolved dependencies and dependencies whose provider " +
			"version is outside the declared range (DEPENDENCY_RANGE_UNSATISFIED), services that use a deprecated or past-sunset provider " +
			"(DEPENDENCY_SERVICE_DEPRECATED, DEPENDENCY_SERVICE_SUNSET, SUCCESSOR_OUT_OF_RANGE), services and external systems with no owner (UNOWNED_EXTERNAL; pacto_fleet_attention ranks it by how many services use it), " +
			"undeclared runtime dependencies, running services that declare service.template (GOLDEN_PATH_DEPLOYED) and " +
			"resources that failed to provision, report stale, expire or are not ready with a reason, and databases that keep no backup (category provisioning: PROVISIONING_FAILED, PROVISIONING_STALE, PROVISIONING_EXPIRING, PROVISIONING_NOT_READY, NoBackup; " +
			"needs_attention includes them). 'total' and 'truncated' say whether the limit cut the list. With no category " +
			"selected, including empty input, it reports every category. The answer's 'providers' lists what Pacto detected in each " +
			"source (evidence, usedFor, status, limitations). providers includes what the operator detected (registry, cloud, " +
			"sign-in, exposure, metrics, nodes, a Pull Secret proposal, a Crossplane row naming the running version or none found and, " +
			"under profile platform, Evidence, Recorder, Provisioner and Namespace guard rows saying whether the Evidence Server, the delivery recorder, " +
			"the provider adapter and the namespace guard are on and why; " +
			"providers is the one MCP surface for these rows) with provenance inferred and asOf, and an Installation " +
			"row with provenance declared naming the profile, the registry, the target snapshot, index and inferred repositories and the push " +
			"prefixes; a detected proposal is never turned on, except that under profile platform the operator itself starts the Evidence Server " +
			"while its Evidence row reads on, a Pull Secret is never used until a person sets registryPullSecret, and no " +
			"provider row clears a gate. The OCI source adds one observed 'registry:<host>' row per registry it read " +
			"contracts from, with no provenance: Pacto probed it itself, usedFor and details give the mode it uses there and asOf " +
			"when it probed; it is separate from the operator's inferred registry row. 'contractCompleteness' is how completely " +
			"the contracts describe their services: the mean percentComplete over the judged services, how many were judged, how " +
			"many could not be judged (unknown, never complete), how many declare every section and the most missing sections. " +
			"Items are ordered most severe first, then by code, name, kind and reason; page with cursor and page_size: pass nextCursor, with the same arguments, for the next page. Providers page with the items, page_size rows at the same cursor, so a fleet with many data source instances lists every one. 'installations' lists each child installation this one reads (installation > domain > service), with its asOf and completeness and its own children; an unread child is listed with its error and makes the answer partial, never an empty list; pass installation to page one child's services by domain with the same cursor. Read-only.",
		InputSchema: inputSchema(withPageProps(map[string]property{
			"needs_attention":      {Type: "boolean", Description: "Report every attention category"},
			"non_compliant":        {Type: "boolean", Description: "Non-compliant targets"},
			"unknown":              {Type: "boolean", Description: "Targets with unknown compliance"},
			"invalid":              {Type: "boolean", Description: "Structurally invalid contracts"},
			"stale":                {Type: "boolean", Description: "Targets with stale evidence"},
			"missing_readiness":    {Type: "boolean", Description: "Revisions without a readiness assessment"},
			"unresolved_deps":      {Type: "boolean", Description: "Unresolved declared dependencies"},
			"unsatisfied_ranges":   {Type: "boolean", Description: "Dependencies whose provider version is outside the declared range"},
			"lifecycle":            {Type: "boolean", Description: "Services that use a deprecated or past-sunset provider, or whose range refuses its successor"},
			"unowned":              {Type: "boolean", Description: "Services and external systems with no owner"},
			"undeclared":           {Type: "boolean", Description: "Runtime calls no contract declares and callers with no contract"},
			"golden_path_deployed": {Type: "boolean", Description: "Running services that declare service.template (GOLDEN_PATH_DEPLOYED)"},
			"installation":         {Type: "string", Description: "One child installation: its services by domain, paged with the cursor"},
			"limit":                {Type: "integer", Description: deprecatedPaging + "Maximum results (bounded)"},
		}), nil),
	}
}

type fleetStatusArgs struct {
	fleet.StatusQuery
	// Installation is one child installation whose services by domain the
	// answer pages.
	Installation string `json:"installation"`
	pageArgs
}

func fleetStatusHandler(q *fleet.Query) mcpsdk.ToolHandlerFor[fleetStatusArgs, any] {
	return func(ctx context.Context, _ *mcpsdk.CallToolRequest, a fleetStatusArgs) (*mcpsdk.CallToolResult, any, error) {
		pg, err := a.resolve(ctx, a, 0, a.Limit)
		if err != nil {
			return nil, nil, err
		}
		limit := cmp.Or(pg.limit, fleet.DefaultStatusLimit)
		if a.Installation != "" {
			// A child's services page at the budget's page size.
			limit = cmp.Or(pg.limit, fleet.Budgets().Defaults.PageSize)
		}
		sq := a.StatusQuery
		sq.Offset, sq.ProvidersLimit, sq.Limit = pg.offset, limit, pg.limit
		res := q.Status(sq)
		// An agent gets no ready-to-paste hint: a person reviews it on the CLI
		// or the dashboard. Providers is a copy, so the snapshot keeps it.
		for i := range res.Providers {
			res.Providers[i].Hint = ""
		}
		more := res.Truncated || res.ProvidersTruncated
		if a.Installation != "" {
			child, err := q.Installations(fleet.InstallationQuery{Installation: a.Installation, Offset: pg.offset, Limit: limit})
			if err != nil {
				return nil, nil, refusal.New(refusal.ArgumentInvalid, "installation", err.Error())
			}
			res.Installations, more = child.Items, more || child.More
		}
		// The items, the provider rows and one child's services page at one
		// offset: the cursor continues while any has more.
		r, err := jsonResult(withNextCursor(res, pg, pg.offset+limit, more))
		return r, nil, err
	}
}

func fleetExplainTool() *mcpsdk.Tool {
	return &mcpsdk.Tool{
		Name: "pacto_fleet_explain",
		Description: "Explain the deterministic reasons for a service or target state (findings, missing " +
			"evidence, staleness, unresolved dependencies). Returns structured reasons, not prose. For external:<identity> " +
			"it lists one reason per declaring source, the catalog match or the name-only fallback and the cap; its status is " +
			"always unknown. For a service it adds one REPLACES_INFERRED reason per inferred service it replaced. " + fleetProvenanceNote + " " +
			"'related' is the subject with everything related to it: owner, domain and the lists " + strings.Join(fleet.RelatedLists(fleet.KindService), ", ") +
			" of a service (an owner, a domain or an offering lists its services, an offering and an external system their users, a target its service and environment, " +
			"a repository its services, owners and adoption gaps, its reasons saying what calls Pacto in its CI and why, an environment its services and attention), " +
			"each item with its provenance, each list with total, hidden (counted, never named), completeness and, when it continues, nextOffset; " +
			"a list over a partial snapshot says a missing relation is unknown. Each attention item and pending change carries drill.in (the revision, change or evidence source that raised it) " +
			"and drill.out (the direct consumers it reaches, counted, and, when this server serves it, the pacto_impact call that expands it). " +
			"A summary leaves out related.meta (meta carries the same asOf and completeness), each drill.out's consumers (related.lists.consumers lists them; detail full lists up to 5 with their range verdicts in each drill), " +
			"a drill.in revision that is the item's own entity, a drill.in change's revision when it is the drill's own, and each reference's secondary, parentService and businessDomain. " +
			"A summary carries 5 items per list (3 or 1 when 5 do not fit its cap); detail full carries a page of page_size items per list; list pages that one list alone, in kind then key order (attention: severity first): pass nextCursor, with the same arguments, for the next page. " +
			"Use it first for one entity: it returns the entity with its owner, consumers, dependencies, offerings, environments, pending changes, evidence sources and attention, " +
			"each problem with drill in (origin) and drill out (the pacto_impact call). " +
			"For a service, 'readiness' says why a production promotion would be refused: its code (READINESS_BELOW_MINIMUM refuses the promote, READINESS_UNKNOWN holds it for a person; absent when readiness passes), " +
			"the production environments it blocks, the missing or expired claims with their evidence and the fix that clears it (detail full adds every claim). " +
			"For kind environment, 'environment' carries its declarations (declared, each with the publisher who asks for it), the offering and its targets, provisioning and the produced cluster (observed), " +
			"join, and 'ready' for deliveries into it: a reason READINESS_UNKNOWN or READINESS_BELOW_MINIMUM says why they are held; unknown never passes. " +
			"An environment is planned and published with pacto_block_plan and pacto_block_publish (kind environment-offering). Use pacto_fleet_entities to list many entities instead. Read-only.",
		InputSchema: inputSchema(withPageProps(map[string]property{
			"subject": {Type: "string", Description: "Service name, operational target key/name, external:<identity> or environment/<name>; with kind, the entity's key"},
			"kind":    {Type: "string", Description: "Resolve subject as this kind; absent resolves a service, then a target, or external:<identity>", Enum: explainKinds()},
			"list":    {Type: "string", Description: "Page this one related list alone, with cursor and page_size", Enum: relatedListNames()},
			"installation": {Type: "string", Description: installationArgNote + " subject is the child service's name or domain/name; the answer is partial (" +
				fleet.LimitationInstallationSummary + "): the child answers its own reasons"},
		}), []string{"subject"}),
	}
}

// explainKinds are the kinds pacto_fleet_explain resolves.
func explainKinds() []string {
	return []string{string(fleet.KindService), string(fleet.KindTarget), string(fleet.KindOwner), string(fleet.KindDomain), string(fleet.KindOffering), string(fleet.KindExternal), string(fleet.KindRepository), string(fleet.KindEnvironment)}
}

// relatedListNames are every related list name, sorted.
func relatedListNames() []string {
	var out []string
	for _, k := range explainKinds() {
		out = append(out, fleet.RelatedLists(fleet.EntityKind(k))...)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

type fleetExplainArgs struct {
	Subject      string `json:"subject"`
	Kind         string `json:"kind"`
	List         string `json:"list"`
	Detail       string `json:"detail"`
	Installation string `json:"installation"`
	pageArgs
}

// explainSummaryItems are the items per related list a summary tries, most
// first, until its answer fits the answer cap; each list still says its
// total and where it continues.
var explainSummaryItems = []int{fleet.RelatedSummaryItems, 3, 1}

// fleetExplainHandler answers the subject with its related entities. A
// cursor pages the one list named by list; each drill out names the
// pacto_impact call only when served registers it.
func fleetExplainHandler(q *fleet.Query, served func(string) bool) mcpsdk.ToolHandlerFor[fleetExplainArgs, any] {
	return func(ctx context.Context, _ *mcpsdk.CallToolRequest, a fleetExplainArgs) (*mcpsdk.CallToolResult, any, error) {
		pg, err := a.resolve(ctx, a, 0, 0)
		if err != nil {
			return nil, nil, err
		}
		if a.Installation != "" {
			res, err := installationAnswer(q.InstallationDetail, fleet.InstallationQuery{Installation: a.Installation, Service: a.Subject})
			if err != nil {
				return nil, nil, err
			}
			r, err := jsonResult(res)
			return r, nil, err
		}
		full := a.Detail == detailFull
		tries := explainSummaryItems
		if full || a.List != "" {
			tries = tries[:1]
		}
		var r *mcpsdk.CallToolResult
		for _, n := range tries {
			rq := &fleet.RelatedQuery{List: a.List, Offset: pg.offset, Limit: pg.limit, Full: full}
			if n < fleet.RelatedSummaryItems {
				rq.Full, rq.Limit = true, n
			}
			res, err := q.ExplainWith(a.Subject, fleet.EntityKind(a.Kind), rq)
			if err != nil {
				return nil, nil, err
			}
			ExplainReadinessCode(res)
			next := res.Related.Lists[a.List].NextOffset
			if r, err = jsonResult(withNextCursor(explainAnswer(res, served, full), pg, next, a.List != "" && next > 0)); err != nil || answerBytes(r) <= fleet.Budgets().Defaults.AnswerBytes {
				return r, nil, err
			}
		}
		return r, nil, nil
	}
}

// impactNotServed is what a drill out says on a server with no pacto_impact.
const impactNotServed = "this server serves no pacto_impact; run pacto impact with these revisions, or connect pacto mcp with an impact source"

// explainAnswer is res as a JSON object whose every drill out with a from
// and a to names the pacto_impact call that expands it when served
// registers it, else says how to get the impact. A summary (full false)
// leaves out what the answer already carries: related.meta (meta holds the
// same asOf and completeness), each drill out's consumers (the head of
// related.lists.consumers), what renderDrill and leanRef leave out.
func explainAnswer(res *fleet.ExplainResult, served func(string) bool, full bool) map[string]any {
	var m map[string]any
	raw, _ := json.Marshal(res) //nolint:errchkjson // an explain answer always encodes
	_ = json.Unmarshal(raw, &m)
	related, _ := m["related"].(map[string]any)
	if !full {
		delete(related, "meta")
		if r, ok := m["readiness"].(map[string]any); ok {
			delete(r, "checks")
		}
	}
	lists, _ := related["lists"].(map[string]any)
	for _, l := range lists {
		items, _ := l.(map[string]any)["items"].([]any)
		for _, it := range items {
			item := it.(map[string]any)
			entity, _ := item["entity"].(map[string]any)
			if drill, ok := item["drill"].(map[string]any); ok {
				renderDrill(drill, entity, served, full)
			}
			if !full {
				leanRef(entity)
			}
		}
	}
	return m
}

// leanRef leaves out of a summary's entity reference what its item and the
// subject already say: the secondary label, the parent service and the
// business domain.
func leanRef(ref map[string]any) {
	for _, k := range []string{"secondary", "parentService", "businessDomain"} {
		delete(ref, k)
	}
}

// renderDrill names drill's impact call (explainAnswer) and, in a summary,
// leaves out what the rest of the answer carries: the consumers, the origin
// revision when it is the item's own entity and a change's revision when it
// is the origin's.
func renderDrill(drill, entity map[string]any, served func(string) bool, full bool) {
	out, _ := drill["out"].(map[string]any)
	if !full {
		delete(out, "consumers")
		in, _ := drill["in"].(map[string]any)
		rev, _ := in["revision"].(map[string]any)
		if change, ok := in["change"].(map[string]any); ok && rev != nil {
			if cr, _ := change["revision"].(map[string]any); cr["key"] == rev["key"] {
				delete(change, "revision")
			}
		}
		if rev != nil && rev["key"] == entity["key"] {
			delete(in, "revision")
		}
		leanRef(rev)
	}
	from, to := out["from"], out["to"]
	switch {
	case from == nil || to == nil:
	case served != nil && served("pacto_impact"):
		out["call"] = map[string]any{"tool": "pacto_impact", "arguments": map[string]any{"old_ref": from, "new_ref": to}}
	default:
		out["impact"] = impactNotServed
	}
}

func fleetEntitiesTool() *mcpsdk.Tool {
	return &mcpsdk.Tool{
		Name: "pacto_fleet_entities",
		Description: "List services, owners, business domains or offerings, or the one kind named, with paging ('total', " +
			"'truncated', 'nextOffset') and an aggregate over everything matched. Use kind=owner to learn the " +
			"exact owner keys (team:NAME, dri:NAME) that 'owner_key' takes, ownership=unowned for services with " +
			"no declared owner (ownership=unknown: no contract Pacto could read, so it cannot tell), gap for services whose contracts " +
			"leave something out (gap=unknown: Pacto cannot judge; aggregate.knowledge partitions the matched services) and sort=health for the least healthy first. template=only lists golden paths: " +
			"starting points pacto_block_plan takes as start golden_path; sort=created orders them by the services created from them. created_from lists the services created from one " +
			"((none): no declared origin; (unresolved): an origin that resolves to no golden path), and over services aggregate.origins " +
			"ranks golden paths by the services created from them and counts the rest, hidden services in a count of their own. Over services, the aggregate ranks owners " +
			"and business domains by non-compliant services (nonCompliantByOwner, nonCompliantByDomain) and counts " +
			"the rest, so the rows and counts sum to serviceCompliance.nonCompliant. Owner and domain rows carry nonCompliant " +
			"(an owner's: the services it owns outright, 'owned'); has_non_compliant keeps the ones with at least one and " +
			"sort=rate orders them by their share. source_kind keeps the sources of one kind; meta.sourceCounts.availableByKind " +
			"counts the available ones per kind. A filter of one kind (readiness, scope, source_kind, source_health) lists that kind when kind is empty. " +
			"Offering rows carry owner, lifecycle, availability with availabilityProvenance " +
			"(observed, inferred or unknown), consumers, hiddenConsumers, failedRequests and targetsUnknown; aggregate.offeringPhases " +
			"tallies their requests by phase. lifecycle keeps offerings or services that are deprecated or sunset, and failed keeps " +
			"offerings with a failed provisioning request. kind=external lists the external systems contracts name (vendors, " +
			"managed services, legacy hosts), each keyed by its canonical identity; class keeps one class. consumable=true lists the " +
			"offerings you may consume, each row's consumable naming per provider the version, digest, publisher, parameters, " +
			"guarantees and a snippet to add to a contract; acceptance covers the listed digest; pin the contract's ref to it. " +
			"kind=repository lists the source repositories that publish contracts or that a pacto.inferred.yaml names, each with repositoryFacts: its CI caller, its last CI plan " +
			"(from unsigned run records; unknown without them, never clear), its services, owners and provenance (attested by a verified CI certificate, else inferred); " +
			"caller, plan and no_ci filter them, no_ci keeping the adoption gaps, and summary leads with their count. " +
			"kind=interface and kind=adapter list canonical interfaces and their adapters, never consumable, each row's canonical naming its version, an adapter's interface, key and target and the offerings that use it; " +
			"category and family keep the interfaces, adapters and implementing offerings so classified. An offering that implements an interface carries implementation: the interface, the adapters bound per environment and class with their conformance, " +
			"the platform's joined resources and each consumer configuration's portability with reasons. " +
			"Rows are ordered by sort (default: kind, then key); page with cursor and page_size: pass nextCursor, with the same arguments, for the next page. Read-only.",
		InputSchema: inputSchema(withPageProps(map[string]property{
			"text":              {Type: "string", Description: "Substring over name, key and owner"},
			"kind":              {Type: "string", Description: "Entity kind (empty lists services, owners, domains and offerings)", Enum: fleet.EntityKinds()},
			"owner":             {Type: "string", Description: "Free-text owner search over team, DRI and contacts"},
			"owner_key":         {Type: "string", Description: "Exact owner key, such as team:platform or dri:alice"},
			"business_domain":   {Type: "string", Description: "Exact business domain, " + fleet.NoBusinessDomain + " for none or " + fleet.UnknownBusinessDomain + " for unknown"},
			"offering":          {Type: "string", Description: "Services that provide this offering, and the offering itself"},
			"consumes":          {Type: "string", Description: "Services that depend on or reference a provider of this offering"},
			"serves":            {Type: "string", Description: "Serving this name"},
			"phase":             {Type: "string", Description: "With consumes: only the consumers with a provisioning status of that offering in this phase", Enum: fleet.PhaseBuckets()},
			"environment":       {Type: "string", Description: "With kind=target, the targets in this environment; otherwise it needs consumes and phase: only the consumers whose provisioning status in that phase is in this environment. A name no visible revision declares and no visible target reports is said so in the limitations"},
			"cluster":           {Type: "string", Description: "Cluster UID as meta.clusters lists it: targets in that cluster, services with a target or an inferred workload there and revisions a target there runs. Other kinds ignore it, so with no kind it lists those three. An id no cluster has answers an empty list with a CLUSTER_FILTER_UNKNOWN limitation"},
			"ownership":         {Type: "string", Description: "How ownership is declared on a service; conflicting means owners disagree: targets run different owners, or one version declares two (an older version's owner is a handover, not a conflict); unknown is a service with no owner claim whose contract Pacto cannot read, unidentified every service with no single canonical owner", Enum: []string{fleet.OwnershipConsistent, fleet.OwnershipConflicting, fleet.OwnershipUnowned, fleet.OwnershipUnknown, fleet.OwnershipUnidentified}},
			"gap":               {Type: "string", Description: "Services whose contracts leave this out (not-deployed: run nowhere while every source reporting targets is complete; unverified-capability: an extension capability no evaluator or trusted producer checks), or unknown for those whose knowledge Pacto cannot judge", Enum: fleet.GapFilterValues()},
			"status":            {Type: "string", Description: "Canonical compliance status", Enum: fleet.CanonicalStatuses()},
			"template":          {Type: "string", Description: "only: keep only golden paths and, with no kind, list services only; the answer's inferredTemplates lists golden paths a catalog holds, inferred, never offered for creation until a person accepts one (pacto_block_plan with kind golden-path and start inferred <namespace>/<name>); exclude: leave golden paths and their revisions out", Enum: []string{fleet.TemplateOnly, fleet.TemplateExclude}},
			"declaration":       {Type: "string", Description: "inferred: keep only the services Pacto infers from workloads no contract describes and, with no kind, list services only; with kind offering, list only the inferred offerings producers contribute, as service rows with their producer, source object, classes and asOf, never consumable; declared: leave them out. Empty lists every service, inferred ones marked; with template only, inferred lists the golden paths a catalog holds (inferredTemplates) and declared leaves them out, and with kind repository declared keeps the repositories a verified CI certificate attests and inferred the ones only a pacto.inferred.yaml names", Enum: []string{fleet.DeclarationDeclared, fleet.DeclarationInferred}},
			"group":             {Type: "string", Description: "Keep the inferred services the cluster groups under this key (workload.group.key on an inferred service)"},
			"created_from":      {Type: "string", Description: "Services created from this golden path, by service key; " + fleet.NoOrigin + " for no declared origin or " + fleet.UnresolvedOrigin + " for an origin that resolves to no golden path"},
			"sort":              {Type: "string", Description: "Order: by name, least healthy first, owners with the most services first, owners and domains with the most non-compliant services first or with the highest share of them first, golden paths that created the most services first, offerings with the most consumers with a failed provisioning request or the most declared consumers first, or owners and domains with the most services that leave knowledge out first", Enum: []string{fleet.SortName, fleet.SortHealth, fleet.SortServices, fleet.SortNonCompliant, fleet.SortRate, fleet.SortCreated, fleet.SortFailed, fleet.SortConsumers, fleet.SortGaps}},
			"has_non_compliant": {Type: "boolean", Description: "Owners and domains with at least one non-compliant service only"},
			"source_kind":       {Type: "string", Description: "Sources of this exact kind only (oci, kubernetes, evidence-http, ...)"},
			"capability":        {Type: "string", Description: "Services whose revisions declare this capability key, such as health or acme.io/cost"},
			"domain":            {Type: "string", Description: "Exact registry path, the domain part of a service key"},
			"service":           {Type: "string", Description: "This service and its revisions and targets, by service key"},
			"source":            {Type: "string", Description: "Entities read from this fleet source, by source key"},
			"scope":             {Type: "string", Description: "Targets in this scope, such as a namespace"},
			"readiness":         {Type: "string", Description: "Revisions by declared readiness", Enum: []string{"passing", "below-threshold", "expired", "not-declared"}},
			"source_health":     {Type: "string", Description: "Sources by health (incomplete: partial, stale or unavailable)", Enum: []string{"available", "partial", "stale", "unavailable", "incomplete"}},
			"lifecycle":         {Type: "string", Description: "Offerings whose worst provider lifecycle (each provider's newest revision a target runs, else its newest readable one), or services whose newest revision, is this", Enum: []string{fleet.LifecycleDeprecated, fleet.LifecycleSunset}},
			"failed":            {Type: "boolean", Description: "With kind offering: offerings with at least one failed provisioning request"},
			"consumable":        {Type: "boolean", Description: "Only the offerings you may consume (implies kind=offering): accepted, closed parameter schema, visible to you. Each row's consumable lists providers with version, digest, publisher, classes, parameters (tier contract: set once; tunable: may differ per environment; bounds; a field closed against an installation list carries allowedList, allowed with the values each installation allows and allowedUnknown when a list is not read), guarantees and a snippet to add to a contract. A partial answer means a missing offering is unknown"},
			"class":             {Type: "string", Description: "External systems of this class (lists kind external when kind is empty)", Enum: fleet.ExternalClasses()},
			"outside_contract":  {Type: "boolean", Description: "External systems with a managed resource no offering produced (lists kind external when kind is empty)"},
			"needs_someone":     {Type: "boolean", Description: "Declared services that need a person: non-compliant, an invalid contract, no owner or disputed owners (lists kind service when kind is empty)"},
			"linked":            {Type: "boolean", Description: "Services with a workload the operator linked to their published contract with no Pacto (lists kind service when kind is empty)"},
			"repository":        {Type: "string", Description: "A repository URL or key: that repository and the services and revisions it publishes or that name it"},
			"caller":            {Type: "string", Description: "Repositories whose CI caller is this; none is a checked absence, unknown when Pacto cannot tell (lists kind repository when kind is empty)", Enum: fleet.RepositoryCallers()},
			"plan":              {Type: "string", Description: "Repositories whose last CI plan is in this state; unknown when no run records were read for it, never clear (lists kind repository when kind is empty)", Enum: fleet.RepositoryPlans()},
			"no_ci":             {Type: "boolean", Description: "Repositories a declared service names as its source with no verified CI publish: the adoption gaps (lists kind repository when kind is empty)"},
			"category":          {Type: "string", Description: "Interfaces, adapters and implementing offerings of this interface category (lists those three kinds when kind is empty)", Enum: taxonomyCategories()},
			"family":            {Type: "string", Description: "Interfaces, adapters and implementing offerings of this interface family: " + fleet.TaxonomyText()},
			"origin":            {Type: "string", Description: "Offering source", Enum: []string{fleet.OriginStarter, fleet.OriginOwn}},
			"limit":             {Type: "integer", Description: deprecatedPaging + "Maximum results (bounded)"},
			"offset":            {Type: "integer", Description: deprecatedPaging + "Number of results to skip, for paging"},
		}), nil),
	}
}

type fleetEntitiesArgs struct {
	Text            string `json:"text"`
	Kind            string `json:"kind"`
	Owner           string `json:"owner"`
	OwnerKey        string `json:"owner_key"`
	BusinessDomain  string `json:"business_domain"`
	Offering        string `json:"offering"`
	Consumes        string `json:"consumes"`
	Serves          string `json:"serves"`
	Phase           string `json:"phase"`
	Environment     string `json:"environment"`
	Cluster         string `json:"cluster"`
	Ownership       string `json:"ownership"`
	Gap             string `json:"gap"`
	Status          string `json:"status"`
	Template        string `json:"template"`
	Declaration     string `json:"declaration"`
	Group           string `json:"group"`
	CreatedFrom     string `json:"created_from"`
	Sort            string `json:"sort"`
	HasNonCompliant bool   `json:"has_non_compliant"`
	SourceKind      string `json:"source_kind"`
	Capability      string `json:"capability"`
	Domain          string `json:"domain"`
	Service         string `json:"service"`
	Source          string `json:"source"`
	Scope           string `json:"scope"`
	Readiness       string `json:"readiness"`
	SourceHealth    string `json:"source_health"`
	Lifecycle       string `json:"lifecycle"`
	Failed          bool   `json:"failed"`
	Consumable      bool   `json:"consumable"`
	Class           string `json:"class"`
	OutsideContract bool   `json:"outside_contract"`
	NeedsSomeone    bool   `json:"needs_someone"`
	Linked          bool   `json:"linked"`
	Repository      string `json:"repository"`
	Caller          string `json:"caller"`
	Plan            string `json:"plan"`
	NoCI            bool   `json:"no_ci"`
	Category        string `json:"category"`
	Family          string `json:"family"`
	Origin          string `json:"origin"`
	Limit           int    `json:"limit"`
	Offset          int    `json:"offset"`
	pageArgs
}

// taxonomyCategories is the interface categories of the contract schema's
// closed table, sorted.
func taxonomyCategories() []string { return slices.Sorted(maps.Keys(validation.InterfaceTaxonomy())) }

// fleetEntitiesHandler lists entities on q; a consumable list reads the
// allowed values of the installation installation reads, and a repository
// list the CI run records runs reads for the caller.
func fleetEntitiesHandler(q *fleet.Query, link bool, installation func(context.Context) (*fleet.InstallationDeclared, fleet.SourceState), runs RunsReader) mcpsdk.ToolHandlerFor[fleetEntitiesArgs, any] {
	return func(ctx context.Context, _ *mcpsdk.CallToolRequest, a fleetEntitiesArgs) (*mcpsdk.CallToolResult, any, error) {
		if a.Environment != "" && a.Phase == "" && a.Kind != string(fleet.KindTarget) {
			// ponytail: kind=target is the one listing where environment stands alone.
			return nil, nil, &fleet.InvalidQueryError{Field: "environment", Value: a.Environment,
				Reason: "needs consumes and phase: it narrows the consumers of an offering in one phase to one environment"}
		}
		pg, err := a.resolve(ctx, a, a.Offset, a.Limit)
		if err != nil {
			return nil, nil, err
		}
		a.Offset, a.Limit = pg.offset, pg.limit
		f := fleet.EntityFilter{
			Text: a.Text, Owner: a.Owner, OwnerKey: a.OwnerKey, BusinessDomain: a.BusinessDomain,
			Offering: a.Offering, Consumes: a.Consumes, Serves: a.Serves, Phase: a.Phase, Environment: a.Environment, Cluster: a.Cluster, Ownership: a.Ownership, Gap: a.Gap, Status: a.Status, Sort: a.Sort, Limit: a.Limit, Offset: a.Offset,
			Template: a.Template, Declaration: a.Declaration, Group: a.Group, CreatedFrom: a.CreatedFrom,
			HasNonCompliant: a.HasNonCompliant, SourceKind: a.SourceKind, Lifecycle: a.Lifecycle, Failed: a.Failed,
			Capability: a.Capability, Domain: a.Domain, Service: a.Service, Source: a.Source,
			Scope: a.Scope, Readiness: a.Readiness, SourceHealth: a.SourceHealth, Class: a.Class, OutsideContract: a.OutsideContract, NeedsSomeone: a.NeedsSomeone, Linked: a.Linked, Consumable: a.Consumable,
			Repository: a.Repository, Caller: a.Caller, Plan: a.Plan, NoCI: a.NoCI, Category: a.Category, Family: a.Family, Origin: a.Origin,
		}
		if a.Consumable {
			f.Installations = fleet.DeclaredInstallations(ctx, installation)
		}
		if a.Consumable && a.Kind == "" {
			a.Kind = string(fleet.KindOffering) // ListKinds stays as is; validateConsumable refuses any other kind
		}
		f.Kinds = fleet.ListKinds(a.Kind, f)
		lq := q
		if slices.Contains(f.Kinds, fleet.KindRepository) && runs != nil {
			full, view := fullAndView(ctx, q)
			r, err := runs(ctx, full, view)
			if err != nil {
				return nil, nil, err
			}
			lq = q.WithCIRuns(r)
		}
		res, err := lq.Entities(f)
		if err != nil {
			return nil, nil, err
		}
		var v any = res
		if link {
			v = productview.ToEntityList(res)
		}
		r, err := jsonResult(withNextCursor(v, pg, nextOf(res.NextOffset), res.NextOffset != nil))
		if err == nil {
			r = listExtras(r, q, f.Kinds, f.Consumable, res)
		}
		return r, nil, err
	}
}

// listExtras adds a list's summary line (repositories) and, on a server that
// reads only folders and found nothing, the restart that reads a registry.
func listExtras(r *mcpsdk.CallToolResult, q *fleet.Query, kinds []fleet.EntityKind, consumable bool, res *fleet.EntityList) *mcpsdk.CallToolResult {
	if slices.Contains(kinds, fleet.KindRepository) {
		r = withKey(r, "summary", repositorySummary(q, res))
	}
	switch {
	case res.Total == 0 && q.ReadsOnlyFolders():
		r = withKey(r, "next", noRegistryNext)
	case res.Total == 0 && consumable:
		r = withKey(r, "next", fleet.NoneConsumableNextMCP)
	}
	return r
}

// repositorySummary is a repository list's summary line, the adoption
// gaps first: how many repositories in view have no CI connected is the fact
// todo.repositories (pkg/facts), the figure the dashboard's To do and pacto
// fleet facts say, never a count of its own.
func repositorySummary(q *fleet.Query, res *fleet.EntityList) string {
	out := fmt.Sprintf("this list matched %d", res.Total)
	if f, err := facts.Compute(facts.Input{Q: q}, "todo.repositories", facts.Scope{}); err == nil {
		out = fmt.Sprintf("no CI connected: %d of the repositories in view (fact todo.repositories), each named by a declared service as its source with no verified CI publish; %s", f.Total, out)
	}
	if f, err := facts.Compute(facts.Input{Q: q}, "services.noRepository", facts.Scope{}); err == nil && f.Total > 0 {
		out += fmt.Sprintf("; %d declared services have no known repository (fact services.noRepository), so whether they have CI is unknown", f.Total)
	}
	return out
}

func fleetEntityTool() *mcpsdk.Tool {
	return &mcpsdk.Tool{
		Name: "pacto_fleet_entity",
		Description: "Inspect one entity's full detail: a service, revision, target, owner, source, business domain, " +
			"offering, external system (its sources, consumers and catalog match) or environment (its declarations, offering, provisioning, produced cluster, join and readiness for deliveries). A domain or owner answer summarizes its services; an offering answer lists " +
			"providers and consumers. Each offering use carries 'provisioning': observed evidence a provider " +
			"adapter reports per environment, Unknown until a provider reports. A status with 'verified' false " +
			"comes from an unsigned target-state file. An offering answer carries 'adapters': the adapter slug, producer " +
			"and signature of every current report on its requests, or of the newest report where none is current (observed; " +
			"its 'phases' count a request Unknown unless its own current report says the phase the badge shows; the slug is free text the adapter picks and may " +
			"be empty; the provider is the service that declares the offering), with 'conflicting' requests whose adapters " +
			"disagree and 'unattributed' requests nobody reported on, and 'unresolvedUses' (inferred), declared references " +
			"that may name a provider but did not resolve, each consumer counted once per reference type and repository, " +
			"hidden consumers and providers included; when it " +
			"is above 0 the answer is partial. 'phases.readyUnsigned' counts Ready statuses that are not signed; " +
			"'phaseConsumers.readyUnsigned' counts consumers whose every Ready status is unsigned; only a signed Ready is " +
			"positive. A golden path's service answer carries 'template': the " +
			"plugins its service.template names, its requirements, the services created from it and the " +
			"pacto_block_plan call that creates a service from it. A service created from one carries 'origin', its service.origin as declared, " +
			"and 'creation', a checklist derived from what sources show: each step is unknown until a source " +
			"shows otherwise. Tallies cover every visible item, never the preview: an " +
			"offering's consumers carry 'range', 'phases' (requests) and 'phaseConsumers' (distinct consumers, as the phase filter lists them) and name up to 3 'failed' consumers; a service carries " +
			"'dependentsStatus'; a revision carries its 'position' of 'revisions' (newest first), 'current', " +
			"'serviceTargets' and 'evidenceSources' with 'evidenceSourceCounts'. A service carries 'placement': each " +
			"environment declared by its current revision, observed on its targets or both, with 'declaration' (lifetime, " +
			"expires and an inferred 'expired'), 'owner' with provenance declared, inferred or unknown, 'provisioning' with " +
			"'provisioningTracked', 'targetsComplete' and the 'differences' between the environments' values; and " +
			"'changes', every declared change across the versions held (owner, domain, offering, dependency, lifecycle, " +
			"environment, plus finding changes from validation), in version order, each with 'provenance', 'source', " +
			"'revision' and 'previous'; 'gaps' and 'completeness'. A change has a time only from delivery history, never " +
			"from when Pacto read it: with reached=true each change carries 'reached', when its revision first reached each Stage " +
			"(a 'record' with 'verified' true is signed; 'fromStatus' is not signed), and 'times' says how they were read " +
			"(not-read, read, partial or hidden, with 'timesReason'). Only a server over stdio reads delivery, as its own user. An offering carries 'availability' and each provider its own: per " +
			"environment a 'state' (available, degraded, unavailable or unknown) derived from observed targets and consumer reports, never " +
			"from compliance, with 'provenance', 'reason' and 'partial' when the viewer may not see every consumer or provider; " +
			"'hiddenProviders' counts the providers you may not see. 'observedConsumers' lists callers seen at runtime with no declaration. " +
			"Each provider names its 'successor' (unknown when it resolves to no revision) and 'latestSupported', and each use its " +
			"'successorRange'. A service's uses are the resources it consumes: each carries 'providerOwner', " +
			"'providerAvailability', 'requested' (the values the service declares, provenance declared, on the " +
			"configuration_reference row only, with the 'consumerRevision' that declares them) and 'consumption' per environment " +
			"('entry' names the consumer entry when a use has more than one): 'reported' carries 'figures' (metrics " +
			"and a cost exactly as one signed, fresh provider report about 'revision', the newest consumer revision that uses the " +
			"resource, gave them, with producer and asOf); 'unknown' carries a 'reason' and, when a report exists but is unsigned, " +
			"stale or about another revision, its raw numbers in 'reported', never to be quoted as current usage; when current " +
			"reports disagree, 'conflict' names the producers and no figures are given; " +
			"'not-reported' means no provider reports usage or cost to Pacto. Pacto never sums or converts a cost. A resource's provisioning phase is its lifecycle, never the service's health. " +
			"The service's 'hiddenProviders' says at least that many resources come from providers you may not see. " +
			"A service carries 'replaces' and 'replacesTotal', the inferred services it replaced when a Pacto target took over " +
			"their workload or a person's accepted declaration named them ('link'), newest first; asked for by such an old key, the answer is the declared service with 'replacedFrom'. " +
			fleetProvenanceNote + " " + fleet.ResourceActionsNote + " Hidden services are only counted, in the hidden fields. Read-only.",
		InputSchema: inputSchema(map[string]property{
			"kind": {Type: "string", Description: "Entity kind", Enum: fleet.EntityKinds()},
			"key":  {Type: "string", Description: "Entity key, as pacto_fleet_entities or pacto_fleet_search reports it"},
			"reached": {Type: "boolean", Description: "For a service: also read when each change reached a Stage, from delivery records " +
				"with the server's own cluster credentials (stdio only)"},
		}, []string{"kind", "key"}),
	}
}

type fleetEntityArgs struct {
	Kind    string `json:"kind"`
	Key     string `json:"key"`
	Reached bool   `json:"reached,omitempty"`
}

func fleetEntityHandler(q *fleet.Query, link bool, reached ReachedReader, served func(string) bool) mcpsdk.ToolHandlerFor[fleetEntityArgs, any] {
	return func(ctx context.Context, _ *mcpsdk.CallToolRequest, a fleetEntityArgs) (*mcpsdk.CallToolResult, any, error) {
		res, err := q.EntityDetail(fleet.EntityKind(a.Kind), a.Key)
		if err == nil {
			res.KeepServedTools(served)
		}
		switch {
		case err != nil || !a.Reached || res.Service == nil:
		case reached == nil:
			q.AttachReached(&res.Service.Changes, nil, fleet.TimesNotRead, httpNotRead, nil)
		default:
			reached(ctx, q, fleet.ServiceKey(res.Entity.Key), &res.Service.Changes)
		}
		return productResult(link, productview.ToEntityDetail)(res, err)
	}
}

func fleetRevisionDocumentTool() *mcpsdk.Tool {
	return &mcpsdk.Tool{
		Name: "pacto_fleet_revision_document",
		Description: "Read one document a revision lists in its docs, or its pacto.yaml, exactly as published in that revision's bundle: its path, " +
			"title, size and text. Only pacto.yaml or a path the revision's own docs list is served; a revision you cannot see is not found. " +
			"A revision's contract, configuration and policy content are on pacto_fleet_get {entity: true, kind: revision}. Read-only.",
		InputSchema: inputSchema(map[string]property{
			"key":  {Type: "string", Description: "Canonical revision key the document belongs to"},
			"path": {Type: "string", Description: "pacto.yaml, or an in-bundle document path exactly as published in the revision's docs list"},
		}, []string{"key", "path"}),
	}
}

type fleetRevisionDocumentArgs struct {
	Key  string `json:"key"`
	Path string `json:"path"`
}

func fleetRevisionDocumentHandler(q *fleet.Query, link bool) mcpsdk.ToolHandlerFor[fleetRevisionDocumentArgs, any] {
	return func(_ context.Context, _ *mcpsdk.CallToolRequest, a fleetRevisionDocumentArgs) (*mcpsdk.CallToolResult, any, error) {
		return productResult(link, productview.ToRevisionDocument)(q.RevisionDocument(a.Key, a.Path))
	}
}

func fleetVersionsTool() *mcpsdk.Tool {
	return &mcpsdk.Tool{
		Name: "pacto_fleet_versions",
		Description: "List the versions of each provider of an offering, newest first, with whether a " +
			"target runs each one and the service lifecycle it declares. With 'range', each version carries " +
			"'rangeStatus' and each provider its 'latestCompatible' version; a version only this installation's operator signed is " +
			"unknown with 'rangeReason' INFERRED_PROVIDER and is never latestCompatible. The list comes from the contract " +
			"revisions the snapshot holds; the registry may publish others. Each provider names the 'successor' its newest " +
			"revision declares (unknown when it resolves to no revision); with 'range', the one the newest revision in the " +
			"range declares, and 'successorRange'. Read-only.",
		InputSchema: inputSchema(map[string]property{
			"offering": {Type: "string", Description: "Offering slug, such as postgresql"},
			"provider": {Type: "string", Description: "Only this provider: its key, or a name only one domain uses"},
			"range":    {Type: "string", Description: "Semver range to check each version against, such as ^16.0.0"},
		}, []string{"offering"}),
	}
}

type fleetVersionsArgs struct {
	Offering string `json:"offering"`
	Provider string `json:"provider"`
	Range    string `json:"range"`
}

func fleetVersionsHandler(q *fleet.Query) mcpsdk.ToolHandlerFor[fleetVersionsArgs, any] {
	return func(_ context.Context, _ *mcpsdk.CallToolRequest, a fleetVersionsArgs) (*mcpsdk.CallToolResult, any, error) {
		res, err := q.OfferingVersions(a.Offering, a.Provider, a.Range)
		if err != nil {
			return nil, nil, err
		}
		r, err := jsonResult(res)
		return r, nil, err
	}
}

func fleetAttentionTool() *mcpsdk.Tool {
	return &mcpsdk.Tool{
		Name: "pacto_fleet_attention",
		Description: "List what needs attention, most severe first, each item with 'severity', 'category', " +
			"'reason' and 'nextStep', paged ('total', 'truncated', 'nextOffset'), with 'severities' and " +
			"'categories' tallied over every match. category=undeclared lists runtime calls no contract " +
			"declares and callers with no contract. category=provisioning lists resources a provider reports " +
			"Failed (PROVISIONING_FAILED), whose last report about the current revision is stale (PROVISIONING_STALE) or that the provider says " +
			"expires within 14 days, a warning, or expired, an error (PROVISIONING_EXPIRING), and resources a current report says are Requested or Provisioning with the provider's reason, such as a composition's Composed False reason (PROVISIONING_NOT_READY, naming it). " +
			"Items are ordered by severity, category, rank, label, kind, key, code and reason; page with cursor and page_size: pass nextCursor, with the same arguments, for the next page. Read-only.",
		InputSchema: inputSchema(withPageProps(map[string]property{
			"category":        {Type: "string", Description: "Attention category", Enum: fleet.AttentionCategoriesList()},
			"severity":        {Type: "string", Description: "Attention severity", Enum: []string{"error", "warning", "info"}},
			"owner":           {Type: "string", Description: "Free-text owner search over team, DRI and contacts"},
			"owner_key":       {Type: "string", Description: "Exact owner key, such as team:platform or dri:alice"},
			"business_domain": {Type: "string", Description: "Exact business domain, " + fleet.NoBusinessDomain + " for none or " + fleet.UnknownBusinessDomain + " for unknown"},
			"service":         {Type: "string", Description: "Items of this service: its key, or a name only one domain uses"},
			"kind":            {Type: "string", Description: "Items about entities of this kind", Enum: fleet.EntityKinds()},
			"key":             {Type: "string", Description: "Items about the entity with this exact key"},
			"source":          {Type: "string", Description: "Items a fleet source reported, by source key"},
			"status":          {Type: "string", Description: "Items about entities with this canonical compliance status", Enum: fleet.CanonicalStatuses()},
			"stale_only":      {Type: "boolean", Description: "Only the items about stale evidence"},
			"limit":           {Type: "integer", Description: deprecatedPaging + "Maximum results (bounded)"},
			"offset":          {Type: "integer", Description: deprecatedPaging + "Number of results to skip, for paging"},
		}), nil),
	}
}

type fleetAttentionArgs struct {
	Category       string `json:"category"`
	Severity       string `json:"severity"`
	Owner          string `json:"owner"`
	OwnerKey       string `json:"owner_key"`
	BusinessDomain string `json:"business_domain"`
	Service        string `json:"service"`
	Kind           string `json:"kind"`
	Key            string `json:"key"`
	Source         string `json:"source"`
	Status         string `json:"status"`
	StaleOnly      bool   `json:"stale_only"`
	Limit          int    `json:"limit"`
	Offset         int    `json:"offset"`
	pageArgs
}

func fleetAttentionHandler(q *fleet.Query, link bool, served func(string) bool, stages StageFinder) mcpsdk.ToolHandlerFor[fleetAttentionArgs, any] {
	return func(ctx context.Context, _ *mcpsdk.CallToolRequest, a fleetAttentionArgs) (*mcpsdk.CallToolResult, any, error) {
		pg, err := a.resolve(ctx, a, a.Offset, a.Limit)
		if err != nil {
			return nil, nil, err
		}
		res, err := q.Attention(fleet.AttentionFilter{
			Category: a.Category, Severity: a.Severity, Owner: a.Owner, OwnerKey: a.OwnerKey,
			BusinessDomain: a.BusinessDomain, Service: a.Service, Limit: pg.limit, Offset: pg.offset,
			Kind: a.Kind, Key: a.Key, Source: a.Source, Status: a.Status, StaleOnly: a.StaleOnly,
		})
		if err != nil {
			return nil, nil, err
		}
		fleet.ResolveStages(ctx, res.Items, stages)
		fleet.KeepServedTools(res.Items, served)
		var v any = res
		if link {
			v = productview.ToAttentionList(res)
		}
		r, err := jsonResult(withNextCursor(v, pg, nextOf(res.NextOffset), res.NextOffset != nil))
		return r, nil, err
	}
}

func fleetNeighborhoodTool() *mcpsdk.Tool {
	return &mcpsdk.Tool{
		Name: "pacto_fleet_neighborhood",
		Description: "Show the services around one service: who it depends on and who depends on it, to the " +
			"requested depth, each with its owner and status. Edges say whether they are declared, observed or " +
			"both; views defaults to expected,observed. An external use inferred from configuration and neither declared " +
			"nor observed appears only with views=differences, with provenance inferred. A runtime call one of whose ends no contract " +
			"describes appears in the default views with provenance inferred and the sources that saw it; it never satisfies a " +
			"dependency. hiddenDependents counts the services, or callers with no " +
			"contract, that your permissions hide; pacto_fleet_attention with category=undeclared and service lists " +
			"the callers with no contract. Use it " +
			"to find the affected services and the teams that own them. Read-only.",
		InputSchema: inputSchema(map[string]property{
			"service":   {Type: "string", Description: "Service name, or its key when the name is used in more than one domain"},
			"direction": {Type: "string", Description: "Which side to walk (default both)", Enum: []string{"dependencies", "dependents", "both"}},
			"depth":     {Type: "integer", Description: fmt.Sprintf("How many hops to walk (0 = %d, at most %d)", fleet.DefaultNeighborhoodDepth, fleet.MaxNeighborhoodDepth)},
			"views":     {Type: "string", Description: "Comma-separated knowledge views: expected, observed, differences (empty = expected,observed)"},
			"max_nodes": {Type: "integer", Description: fmt.Sprintf("Maximum services (0 = %d, at most %d)", fleet.DefaultMaxNodes, fleet.MaxNeighborhoodNodes)},
			"max_edges": {Type: "integer", Description: fmt.Sprintf("Maximum edges (0 = %d, at most %d)", fleet.DefaultMaxEdges, fleet.MaxNeighborhoodEdges)},
		}, []string{"service"}),
	}
}

type fleetNeighborhoodArgs struct {
	Service   string `json:"service"`
	Direction string `json:"direction"`
	Depth     int    `json:"depth"`
	Views     string `json:"views"`
	MaxNodes  int    `json:"max_nodes"`
	MaxEdges  int    `json:"max_edges"`
}

func fleetNeighborhoodHandler(q *fleet.Query, link bool) mcpsdk.ToolHandlerFor[fleetNeighborhoodArgs, any] {
	return func(_ context.Context, _ *mcpsdk.CallToolRequest, a fleetNeighborhoodArgs) (*mcpsdk.CallToolResult, any, error) {
		return productResult(link, productview.ToNeighborhood)(q.Neighborhood(fleet.NeighborhoodQuery{
			Kind: fleet.KindService, Key: a.Service, Direction: fleet.Direction(a.Direction),
			Depth: a.Depth, Views: fleet.ParseViews(a.Views), MaxNodes: a.MaxNodes, MaxEdges: a.MaxEdges,
		}))
	}
}

func fleetMapTool() *mcpsdk.Tool {
	return &mcpsdk.Tool{
		Name: "pacto_fleet_map",
		Description: "Show the whole fleet as groups by business domain, owner team, environment or cluster: each group's services, " +
			"its declared and observed match (match.percent over what Pacto can observe, match.coverage apart; absent when " +
			"Pacto observes nothing, never 100), its mean contract completeness and its attention, plus the fleet's match and " +
			"knowledge.contractCompleteness. With group, one page of that group's services; with focus, one service's callers " +
			"and callees, one or two hops out, at most 9 a column, worst first, each call with its interface, range, " +
			"provenance and problem. Environments read by name here (limitation ENVIRONMENT_ORDER_UNKNOWN); the dashboard " +
			"orders them by Stages. With group, the services are in the group's layout order; page with cursor and page_size " +
			"(default 50): pass nextCursor, with the same arguments, for the next page. Read-only.",
		InputSchema: inputSchema(withPageProps(map[string]property{
			"group_by":    {Type: "string", Description: "Grouping (default domain)", Enum: []string{fleet.MapGroupByDomain, fleet.MapGroupByTeam, fleet.MapGroupByEnvironment, fleet.MapGroupByCluster}},
			"environment": {Type: "string", Description: "Environment the services are read in: with group, each says whether it runs there and its version"},
			"group":       {Type: "string", Description: "List this group's services, by the key the map names"},
			"offset":      {Type: "integer", Description: deprecatedPaging + "With group, the first service of the page"},
			"limit":       {Type: "integer", Description: fmt.Sprintf(deprecatedPaging+"With group, services a page (0 = %d, at most %d)", fleet.Budgets().Defaults.PageSize, fleet.MaxMapNodes)},
			"focus":       {Type: "string", Description: "List this service's callers and callees: a name, or its key when the name is used in more than one domain"},
			"hops":        {Type: "integer", Description: "With focus, hops out on each side (0 = 1, at most 2)"},
		}), nil),
	}
}

type fleetMapArgs struct {
	GroupBy     string `json:"group_by"`
	Environment string `json:"environment"`
	Group       string `json:"group"`
	Offset      int    `json:"offset"`
	Limit       int    `json:"limit"`
	Focus       string `json:"focus"`
	Hops        int    `json:"hops"`
	pageArgs
}

// pages reports whether a asks for a page of a group.
func (a fleetMapArgs) pages() bool {
	return a.Offset != 0 || a.Limit != 0 || a.Cursor != "" || a.PageSize != 0
}

// check refuses an argument the question it asks does not read.
func (a fleetMapArgs) check() error {
	switch {
	case a.Focus != "" && (a.Group != "" || a.GroupBy != "" || a.Environment != ""):
		return errors.New("focus reads every environment and no grouping: drop group, group_by and environment")
	case a.Focus == "" && a.Hops != 0:
		return errors.New("hops needs focus")
	case a.Group == "" && a.pages():
		return errors.New("offset, limit, cursor and page_size need group")
	case a.Group == "" && a.Environment != "":
		return errors.New("environment needs group: the groups read every environment")
	case a.Environment != "" && a.GroupBy == fleet.MapGroupByEnvironment:
		return errors.New("environment reads nothing with group_by environment: each target is already in its environment")
	}
	return nil
}

func fleetMapHandler(q *fleet.Query, link bool) mcpsdk.ToolHandlerFor[fleetMapArgs, any] {
	return func(ctx context.Context, _ *mcpsdk.CallToolRequest, a fleetMapArgs) (*mcpsdk.CallToolResult, any, error) {
		if err := a.check(); err != nil {
			return nil, nil, argumentInvalid("pacto_fleet_map", err)
		}
		switch {
		case a.Focus != "":
			return productResult(link, productview.ToMapFocus)(q.MapFocus(fleet.MapFocusQuery{Service: a.Focus, Hops: a.Hops}))
		case a.Group != "":
			return mapNodesPage(ctx, q, a)
		}
		return productResult(link, same[fleet.FleetMap])(q.Map(fleet.MapQuery{GroupBy: a.GroupBy}))
	}
}

// mapNodesPage is one page of a group's services: 50 a page unless limit or
// page_size asks for another size.
func mapNodesPage(ctx context.Context, q *fleet.Query, a fleetMapArgs) (*mcpsdk.CallToolResult, any, error) {
	pg, err := a.resolve(ctx, a, a.Offset, a.Limit)
	if err != nil {
		return nil, nil, err
	}
	res, err := q.MapNodes(fleet.MapNodesQuery{GroupBy: a.GroupBy, Group: a.Group, Environment: a.Environment, Offset: pg.offset, Limit: cmp.Or(pg.limit, fleet.Budgets().Defaults.PageSize)})
	if err != nil {
		return nil, nil, err
	}
	r, err := jsonResult(withNextCursor(res, pg, res.Offset+len(res.Nodes), res.Truncated))
	return r, nil, err
}

// nextOf is the offset a list continues at, 0 on its last page.
func nextOf(next *int) int {
	if next == nil {
		return 0
	}
	return *next
}

// same is the transport of an answer that carries no entity reference.
func same[T any](v *T) *T { return v }

func fleetOverviewTool() *mcpsdk.Tool {
	return &mcpsdk.Tool{
		Name: "pacto_fleet_overview",
		Description: "Summarize the organization in one call: target compliance (with how many compliant targets rest on " +
			"stale evidence), summary.operationalHealth (available = healthy, unavailable = failing, unknown, notObserved = " +
			"the revision declares no health capability, degraded = always 0 today), summary.knowledge (described, withGaps, " +
			"unknown and knowledge.gaps per kind), summary.ownership (consistent, conflicting, unowned, unknown), evaluation " +
			"coverage, evidence freshness, per-domain and per-scope tallies, facts, entry points and firstRisks (undeclaredCalls, " +
			"outOfRange and unowned: a count with up to three items, each a kind, key and code that pacto_fleet_get {entity: true} reads, or unknown with the reason, never 0). unavailable means the " +
			"target's own health check reports it is not healthy (HEALTH_FAILING); unknown means Pacto cannot tell. Read-only.",
		InputSchema: inputSchema(map[string]property{}, nil),
	}
}

func fleetOverviewHandler(q *fleet.Query, link bool, served func(string) bool) mcpsdk.ToolHandlerFor[struct{}, any] {
	return func(context.Context, *mcpsdk.CallToolRequest, struct{}) (*mcpsdk.CallToolResult, any, error) {
		ov := q.Overview()
		fleet.KeepServedTools(ov.Attention.Items, served)
		// the services, inferred services and outside systems are counted by pkg/facts alone, served beside the overview
		sum := facts.SummaryOf(q)
		var v any = struct {
			*fleet.Overview
			Facts []facts.Fact `json:"facts"`
		}{ov, sum}
		if link {
			out := productview.ToOverview(ov)
			out.Facts = sum
			v = out
		}
		r, err := jsonResult(v)
		return r, nil, err
	}
}

// productResult answers a product query's result, or its error as the tool's
// error. With link set it answers the dashboard's transport type instead, whose
// references carry hrefs.
func productResult[T, P any](link bool, to func(*T) P) func(*T, error) (*mcpsdk.CallToolResult, any, error) {
	return func(res *T, err error) (*mcpsdk.CallToolResult, any, error) {
		if err != nil {
			return nil, nil, err
		}
		var v any = res
		if link {
			v = to(res)
		}
		r, err := jsonResult(v)
		return r, nil, err
	}
}
