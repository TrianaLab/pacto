package cli

import (
	"context"
	"encoding/json"
	draftstore "github.com/trianalab/pacto/v5/pkg/blockdraft/registry"
	"io"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/internal/app"
	pactomcp "github.com/trianalab/pacto/v5/internal/mcp"
	"github.com/trianalab/pacto/v5/pkg/auditlog"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/tasks"
)

// surfaceRow names one concept on the CLI (a command's flag, argument or the
// command itself), MCP (a tool's argument or the tool) and the dashboard API
// (an operation's query, path or body parameter, or the operation). An empty
// cell needs a Reason a reviewer can check; a Reason on a full row is a note.
type surfaceRow struct {
	CLI, MCP, HTTP, Reason string
}

// alike are the rows of parameters a command, a tool and a route spell alike:
// kebab-case on the command, snake_case on the tool and camelCase on the
// route. names are kebab-case; a blank surface takes reason.
func alike(cli, tool, route, reason string, names ...string) []surfaceRow {
	var out []surfaceRow
	for _, n := range names {
		r := surfaceRow{Reason: reason}
		if cli != "" {
			r.CLI = cli + " --" + n
		}
		if tool != "" {
			r.MCP = tool + "." + strings.ReplaceAll(n, "-", "_")
		}
		if route != "" {
			r.HTTP = route + "?" + camel(n)
		}
		out = append(out, r)
	}
	return out
}

// body is alike for the body properties of a POST, PUT or DELETE route.
func body(cli, tool, route, reason string, names ...string) []surfaceRow {
	out := alike(cli, tool, "", reason, names...)
	for i, n := range names {
		out[i].HTTP = route + " body." + camel(n)
	}
	return out
}

func camel(kebab string) string {
	parts := strings.Split(kebab, "-")
	for i := 1; i < len(parts); i++ {
		parts[i] = strings.ToUpper(parts[i][:1]) + parts[i][1:]
	}
	return strings.Join(parts, "")
}

const (
	whyMemberModePerson = "only a person signs a member request, through the CLI: the MCP propose tool refuses it with MemberRequestNeedsPerson and the command, and the dashboard hands off that command"
	whyMemberSigning    = "the CLI reads the hub's members from the registry and signs member requests keyless with the person's fresh login; the dashboard hands off that command"
	whyLogsCLI          = "a person at a terminal reads a pod's logs with kubectl logs, which the dashboard prints beside each temporary environment; the dashboard and an agent read them as the caller"
	whyNamespace        = "every delivery command takes the namespace from the delivery group's -n (delivery --namespace)"
	whyRestoreObject    = "the dashboard body carries a restore as one object, body.restore, which the --configuration row names"
	whyDeleteData       = "the CLI names a delete-data's configuration with --configuration, the flag of the restore_configuration row"
	whyDashboardPage    = "browser only: paging and narrowing of a dashboard table; the CLI and MCP answer the whole list"
	whyNoEdit           = "the CLI has no edit command: people edit pacto.yaml and run pacto validate"
	whyNoCreateFlag     = "pacto init reads it from the service folder (Dockerfile, manifests, workload labels) instead of a flag"
	whyStatusRoute      = "GET /api/fleet/status answers the whole summary with no filters; the dashboard narrows it in the page"
	whySearchRoute      = "GET /api/fleet/services takes text, owner, scope, source, status and template only; the dashboard's Services page narrows with /api/fleet/entities"
	whyNoApprove        = "person only: MCP has no approve tool: people answer an operation, an agent never does"
	whyDay2Facts        = "covered by pacto_delivery_operation_plan: the replicas, pod quota and snapshots the day-2 dialog shows before a person plans; an agent plans the operation and reads its verdicts"
	whyHistoryShowing   = "covered by pacto_delivery_history: an agent names the service and stage, where Delivery's Showing filter narrows the changes to the Stages of who is looking, an agent names the service"
	whyNoLadder         = "person only: a person signs the installation ladder, keyless from a terminal or as themselves on a dashboard that signs for a person; MCP has no ladder tool"
	whyCreateOnly       = "the dashboard writes and checks no contract files, and an MCP server over HTTP serves only pacto_schema of the contract tools"
	whyImpactRefs       = "over HTTP and on a shared dashboard, both resolve only refs of revisions in the caller's view, pinned to their digest"
	whyKeyedImpact      = "covered by pacto_impact: the dashboard's impact page compares two revisions of its published snapshot by key; the CLI and MCP name refs (GET /api/fleet/impact)"
	whyBackupsRead      = "covered by pacto_fleet_get: an agent names the service and the data box's configuration with backups; the CLI plans back up now and restore with pacto delivery plan --type backup or --type restore"
	whyAtServerStart    = "the MCP server and the dashboard take it once at startup (pacto mcp and pacto dashboard flags)"
	whyRecordRef        = "a registry reference reads with the local machine's registry credentials, so only the CLI and the local MCP server take one; " +
		"the remote MCP server and the dashboard read records through a Stage the caller can see"
	whyStatsPage    = "the Metrics page answers every service and environment at once and reads the stats repository pacto dashboard --stats-registry names"
	whyStatsRecords = "covered by pacto_stats: metric lists the records behind one number of the Metrics page; pacto stats answers totals"
	whyMapPage      = "covered by pacto_fleet_map: the dashboard asks a group's page on its own route; the CLI and MCP take the same --group-by with --group"
	whyCursorPage   = "the dashboard reads by offset inside one loaded snapshot"
	whyDetail       = "an agent's answer has a byte cap that detail full raises; the CLI prints and the dashboard reads the whole answer"
	whyLiveCursor   = "the dashboard reads a delivery view by offset; delivery reads Stages live, so the CLI and MCP cursor pins nothing"
	whyReaderScope  = "covered by pacto_fleet_entities: the identity is the signed-in browser session; agents pass owner_key and the CLI --owner-key"
	whyHistoryPage  = "covered by pacto_fleet_entity: the version history on the dashboard's entity page reads a long history in windows; the CLI (pacto fleet entity revision) and MCP (pacto_fleet_entity) read one revision at a time"
	whyCompareRoute = "browser only: the dashboard's entity page compares two revisions it holds and names the revision behind each change; the CLI compares two contracts with pacto diff, which MCP has no tool for"
	whyTeamRoute    = "covered by pacto_delivery_trust: team composition joins the owner policy and signed records the caller may read; agents read them with pacto_delivery_trust and pacto_delivery_history"
	whyCIInitLocal  = "a file in the local repository: the dashboard writes no repository file"
	whyMigrateLocal = "a repository-wide rewrite of pacto.yaml files is a local CLI step; pacto_edit raises the version of the contract it edits and the dashboard writes no contract files"
)

// surfaceRows maps every CLI flag, MCP argument and dashboard parameter of
// the fleet, delivery, impact and contract surfaces to its concept. A story
// that adds one adds its row here in the same commit.
var surfaceRows = slices.Concat(fleetRows(), fleetDetailRows(), impactRows(), deliveryRows(), deliveryWriteRows(), deliveryViewRows(), authoringRows(), statsRows(), auditRows(), publishRows(), evidenceRows(), ciRows(), declareRows(), claimRows(), offeringRows(), acceptRows(), clusterRows(), createServiceRows(), blockRows(), environmentRows(), exportRows(), detailRows())

// detailRows map the detail argument of every MCP read budgeted answers:
// it raises the agent's answer cap, which the other surfaces do not have.
func detailRows() []surfaceRow {
	var out []surfaceRow
	for _, tool := range []string{"pacto_fleet_search", "pacto_fleet_get", "pacto_fleet_graph", "pacto_fleet_status", "pacto_fleet_facts",
		"pacto_fleet_entities", "pacto_fleet_entity", "pacto_fleet_attention", "pacto_fleet_neighborhood", "pacto_fleet_map", "pacto_fleet_versions", "pacto_fleet_affected", "pacto_fleet_cost",
		"pacto_fleet_overview", "pacto_fleet_revision_document", "pacto_delivery_caller", "pacto_delivery_inbox", "pacto_delivery_environments",
		"pacto_delivery_autonomy", "pacto_delivery_published", "pacto_delivery_refusals", "pacto_delivery_steps", "pacto_delivery_trust", "pacto_block_plan",
		"pacto_schema"} {
		out = append(out, surfaceRow{MCP: tool + ".detail", Reason: whyDetail})
	}
	return out
}

func fleetRows() []surfaceRow {
	return slices.Concat(
		alike("fleet entities", "pacto_fleet_entities", "GET /api/fleet/entities", "", "business-domain", "consumes", "serves", "created-from", "environment", "cluster",
			"has-non-compliant", "limit", "offering", "offset", "owner", "owner-key", "ownership", "phase", "sort", "source-kind", "status", "template",
			"declaration", "group", "capability", "domain", "readiness", "scope", "service", "source", "source-health", "failed", "lifecycle", "gap", "class", "outside-contract", "needs-someone", "linked",
			"repository", "caller", "plan", "no-ci", "category", "family", "origin"),
		[]surfaceRow{
			{"fleet repositories", "", "", "alias of pacto fleet entities --kind repository; agents and the dashboard use pacto_fleet_entities and GET /api/fleet/entities with kind repository; " +
				"README badges are served at GET /badge/<service>/<metric>.svg outside the OpenAPI document"},
		},
		alike("fleet repositories", "", "", "pacto fleet repositories is pacto fleet entities --kind repository; MCP and the dashboard take the same filter on pacto_fleet_entities and GET /api/fleet/entities",
			"text", "owner", "owner-key", "caller", "plan", "no-ci", "limit", "offset", "cursor", "page-size", "stats-read-registry"),
		[]surfaceRow{
			{"fleet entities --stats-read-registry", "", "", "the stats repository is a process setting: pacto mcp --stats-read-registry and pacto dashboard --stats-registry read the same run records for every repository answer"},
			{"fleet entities --kind", "pacto_fleet_entities.kind", "GET /api/fleet/entities?kinds", "the route takes several kinds, the CLI and MCP one"},
			{"fleet offerings --consumable", "pacto_fleet_entities.consumable", "GET /api/fleet/entities?consumable", ""},
			{"fleet offerings --category", "", "", "pacto fleet offerings is pacto fleet entities --kind offering; MCP and the dashboard take the same category on pacto_fleet_entities and GET /api/fleet/entities"},
			{"fleet offerings --origin", "", "", "pacto fleet offerings is pacto fleet entities --kind offering; MCP and the dashboard take the same origin on pacto_fleet_entities and GET /api/fleet/entities"},
			{"fleet offerings --family", "", "", "pacto fleet offerings is pacto fleet entities --kind offering; MCP and the dashboard take the same family on pacto_fleet_entities and GET /api/fleet/entities"},
			{"", "pacto_fleet_get.offering", "", "an agent's one-call offering read; the CLI and the dashboard read the same detail with pacto fleet entity offering <name> and GET /api/fleet/entities/offering"},
			{"fleet entities [text]", "pacto_fleet_entities.text", "GET /api/fleet/entities?text", ""},
			{"", "", "GET /api/fleet/entities?name", "browser only: the dashboard resolves the name an address carries to its entity; the CLI and MCP search with text and read the entity by the key it answers"},
		},
		alike("fleet attention", "pacto_fleet_attention", "GET /api/fleet/attention", "", "business-domain", "category", "limit", "offset", "owner", "owner-key", "service", "severity",
			"key", "kind", "source", "stale-only", "status"),
		[]surfaceRow{
			{"fleet neighborhood <service>", "pacto_fleet_neighborhood.service", "GET /api/fleet/neighborhood?key", ""},
			{"", "", "GET /api/fleet/neighborhood?kind", "covered by pacto_fleet_neighborhood: the CLI and MCP focus a service; the dashboard's graph also focuses a revision or an owner"},
			{"", "", "GET /api/fleet/neighborhood?perspective", "browser only: the dashboard's graph switches perspective; the CLI and MCP walk the service perspective"},
		},
		alike("fleet neighborhood", "pacto_fleet_neighborhood", "GET /api/fleet/neighborhood", "", "depth", "direction", "max-edges", "max-nodes", "views"),
		alike("fleet map", "pacto_fleet_map", "GET /api/fleet/map", "", "group-by"),
		alike("fleet", "", "", "pacto fleet --registry names the organization index the snapshot reads, as pacto mcp --registry does at server start; the dashboard reads its installation's", "registry"),
		[]surfaceRow{
			{"fleet map --group", "pacto_fleet_map.group", "GET /api/fleet/map/nodes?group", ""},
			{"fleet map --offset", "pacto_fleet_map.offset", "GET /api/fleet/map/nodes?offset", ""},
			{"fleet map --limit", "pacto_fleet_map.limit", "GET /api/fleet/map/nodes?limit", ""},
			{"", "", "GET /api/fleet/map/nodes?groupBy", whyMapPage},
			{"", "", "GET /api/fleet/map?scope", whyReaderScope},
			{"", "", "GET /api/fleet/map?teams", whyReaderScope},
			{"", "", "GET /api/fleet/map/nodes?scope", whyReaderScope},
			{"", "", "GET /api/fleet/map/nodes?teams", whyReaderScope},
			{"", "", "GET /api/fleet/attention?scope", whyReaderScope},
			{"", "", "GET /api/fleet/attention?teams", whyReaderScope},
			{"", "", "GET /api/fleet/entities?viewScope", whyReaderScope},
			{"", "", "GET /api/fleet/entities?teams", whyReaderScope},
			{"fleet map --environment", "pacto_fleet_map.environment", "GET /api/fleet/map/nodes?environment", ""},
			{"fleet map --focus", "pacto_fleet_map.focus", "GET /api/fleet/map/focus?service", ""},
			{"fleet map --hops", "pacto_fleet_map.hops", "GET /api/fleet/map/focus?hops", ""},
		},
		alike("fleet search", "pacto_fleet_search", "GET /api/fleet/services", "", "declaration", "limit", "offset", "owner", "scope", "source", "status", "template"),
		[]surfaceRow{{"fleet search [text]", "pacto_fleet_search.text", "GET /api/fleet/services?text",
			"the CLI and MCP also list the external systems the text names; the dashboard finds them through GET /api/fleet/entities?kinds=external&text"}},
		alike("fleet search", "pacto_fleet_search", "", whySearchRoute, "business-domain", "compliance", "has-capability", "has-dependency", "not-ready", "offering", "ready", "workload"),
		[]surfaceRow{{"fleet search --label", "pacto_fleet_search.label", "", whySearchRoute}},
		alike("fleet search", "pacto_fleet_search", "", whyCursorPage, "cursor", "page-size"),
		alike("fleet entities", "pacto_fleet_entities", "", whyCursorPage, "cursor", "page-size"),
		alike("fleet status", "pacto_fleet_status", "", whyCursorPage, "cursor", "page-size"),
		alike("fleet attention", "pacto_fleet_attention", "", whyCursorPage, "cursor", "page-size"),
		alike("fleet map", "pacto_fleet_map", "", whyCursorPage, "cursor", "page-size"),
		[]surfaceRow{
			{"fleet offerings --cursor", "", "", "pacto fleet offerings is pacto fleet entities --kind offering; MCP reads pacto_fleet_entities by the same cursor"},
			{"fleet offerings --page-size", "", "", "pacto fleet offerings is pacto fleet entities --kind offering; MCP reads pacto_fleet_entities by the same page_size"},
		},
		alike("fleet status", "pacto_fleet_status", "", whyStatusRoute, "golden-path-deployed", "invalid", "lifecycle", "limit", "missing-readiness", "needs-attention",
			"non-compliant", "stale", "undeclared", "unknown", "unowned", "unresolved-deps", "unsatisfied-ranges"),
		alike("fleet status", "", "", "a coverage run record is a statistic a scheduled CLI job writes; MCP and the dashboard record nothing",
			"stats-file", "stats-registry"),
		// the served figures (pkg/facts): one function per key behind all three
		alike("fleet facts", "pacto_fleet_facts", "GET /api/facts", "", "cluster", "configuration", "domain", "env", "object", "rows", "service", "team", "window"),
		[]surfaceRow{
			{"fleet facts", "pacto_fleet_facts", "GET /api/facts", ""},
			{"fleet facts --key", "pacto_fleet_facts.keys", "GET /api/facts?keys", "the CLI repeats --key; MCP and the route take the list"},
			{"", "", "GET /api/facts?offset", "covered by pacto_fleet_facts: the dashboard reads the list under a figure by offset, a slice of that figure's rows at a time (kit/FactList); the CLI and MCP list every row with rows -1"},
			{"fleet facts --registry", "", "", "the stats repository the metric facts count: MCP and the dashboard read the one they were started with"},
			{"fleet status", "pacto_fleet_status", "GET /api/fleet/status", ""},
			{"fleet overview", "pacto_fleet_overview", "GET /api/fleet/overview", ""},
			{"fleet providers", "", "GET /api/fleet/providers", "covered by pacto_fleet_status: MCP answers it as pacto_fleet_status.providers (no new tool, map X4)"},
			{"", "pacto_fleet_status.installation", "GET /api/fleet/installations?installation",
				"pacto fleet status --discover lists every child under installations; one child's services, grouped by domain, page through MCP and the dashboard"},
			{"fleet search --installation", "pacto_fleet_search.installation", "GET /api/fleet/installations?text",
				"one child's services by text: the dashboard asks the child installations route with text"},
			{"fleet get --installation", "pacto_fleet_get.installation", "GET /api/fleet/installations?service",
				"one child service by name: the dashboard asks the child installations route with service"},
			{"fleet graph --installation", "pacto_fleet_graph.installation", "",
				"a parent holds a child service's status only, which GET /api/fleet/installations?service answers; the child answers its own edges"},
			{"fleet explain --installation", "pacto_fleet_explain.installation", "",
				"a parent holds a child service's status only, which GET /api/fleet/installations?service answers; the child answers its own reasons"},
			{"", "", "GET /api/fleet/installations?limit", "covered by pacto_fleet_status: the dashboard reads one child's services by offset, MCP with page_size"},
			{"", "", "GET /api/fleet/installations?offset", "covered by pacto_fleet_status: the dashboard reads one child's services by offset, MCP with the cursor"},
			{"fleet snapshot", "", "GET /api/fleet/snapshot", "covered by pacto_fleet_search: MCP serves the snapshot only through the fleet tools' answers"},
			{"fleet reconcile --traces", "", "", "reconcile compares one local trace file with the local contracts; it reads no fleet source"},
		},
	)
}

func fleetDetailRows() []surfaceRow {
	return slices.Concat(
		[]surfaceRow{
			{"fleet entity <kind>", "pacto_fleet_entity.kind", "GET /api/fleet/entities/{kind}?kind", ""},
			{"fleet entity <key>", "pacto_fleet_entity.key", "GET /api/fleet/entities/{kind}?key", ""},
			{"fleet entity --reached", "pacto_fleet_entity.reached", "GET /api/fleet/entities/{kind}?reached", ""},
			{"fleet entity --trust", "", "", whyAtServerStart},
			{"fleet versions <offering>", "pacto_fleet_versions.offering", "GET /api/fleet/versions?offering", ""},
			{"fleet get [service]", "pacto_fleet_get.service", "GET /api/fleet/service?key",
				"the CLI and MCP also take external:<identity>; the dashboard opens an external on its entity page (GET /api/fleet/entities/{kind}?key)"},
			{"fleet get --target", "pacto_fleet_get.target", "GET /api/fleet/target?key", ""},
			{"fleet get --error-budget", "pacto_fleet_get.errorBudget", "GET /api/fleet/service?errorBudget", ""},
			{"", "pacto_fleet_get.backups", "GET /api/fleet/backups?configuration", whyBackupsRead},
			{"", "", "GET /api/fleet/backups?service", whyBackupsRead},
			{"", "", "GET /api/fleet/backups?environment", "browser only: the data box page reads the runs of the environment it shows; pacto_fleet_get reads those of the environment the service runs in"},
			{"fleet get --environment", "pacto_fleet_get.environment", "GET /api/block/preview/state?environment", ""},
			{"fleet graph <service>", "pacto_fleet_graph.service", "GET /api/fleet/services/{name}/graph?name",
				"the CLI and MCP also root at external:<identity>; the dashboard focuses an external in its neighborhood graph"},
			{"fleet graph --max-depth", "pacto_fleet_graph.max_depth", "GET /api/fleet/services/{name}/graph?maxDepth", ""},
			{"", "", "GET /api/fleet/services/{name}/graph?maxNodes", "browser only: the dashboard bounds the graph it draws; the CLI and MCP answer the whole tree"},
			{"fleet explain <subject>", "pacto_fleet_explain.subject", "GET /api/fleet/related?key",
				"the route answers the related part for a canonical key with kind; the CLI and MCP also resolve a name, a target or external:<identity>, and the dashboard explains the reasons on its entity pages"},
			{"", "pacto_fleet_revision_document.key", "GET /api/fleet/revisions/document?key", "the CLI reads a bundle's documents with pacto doc on the bundle itself"},
			{"", "pacto_fleet_revision_document.path", "GET /api/fleet/revisions/document?path", "the CLI reads a bundle's documents with pacto doc on the bundle itself"},
		},
		alike("fleet versions", "pacto_fleet_versions", "GET /api/fleet/versions", "", "provider", "range"),
		[]surfaceRow{{"fleet affected <query>", "pacto_fleet_affected.query", "GET /api/fleet/affected?query", ""}},
		alike("fleet affected", "pacto_fleet_affected", "GET /api/fleet/affected", "", "status", "running", "max-scan-age", "cursor", "page-size"),
		alike("", "", "GET /api/fleet/history", whyHistoryPage, "service", "from", "to", "breaking", "signer", "since", "until", "last-visit", "jump", "cursor"),
		alike("", "", "GET /api/fleet/compare", whyCompareRoute, "service", "a", "b"),
		alike("", "", "GET /api/fleet/team", whyTeamRoute, "owner"),
		alike("", "", "GET /api/fleet/people/{id}", whyTeamRoute, "id", "cursor", "page-size"),
		alike("fleet cost", "pacto_fleet_cost", "GET /api/fleet/cost", "", "by", "owner", "window"),
		[]surfaceRow{
			{"fleet cost --page-size", "pacto_fleet_cost.page_size", "GET /api/fleet/cost?limit", ""},
			{"fleet cost --cursor", "pacto_fleet_cost.cursor", "GET /api/fleet/cost?offset", "the dashboard reads by offset, the CLI and MCP by a cursor"},
		},
		// The dashboard view each matches is the linked selection of #600's context bar.
		alike("fleet explain", "pacto_fleet_explain", "GET /api/fleet/related", "", "kind", "list", "detail", "cursor", "page-size"),
		changeTopicRows(),
		agentFlowRows(),
		feedbackRows(),
		alike("fleet graph", "pacto_fleet_graph", "GET /api/fleet/services/{name}/graph", "", "direction", "revision", "target", "transitive"),
	)
}

// changeTopicRows are the change topics a live MCP server serves: a person
// sees the same changes as the dashboard refreshes, and the CLI reads them
// again.
func changeTopicRows() []surfaceRow {
	why := "the dashboard refreshes its views on its own interval; the CLI reads the fleet again"
	var out []surfaceRow
	for _, uri := range []string{"pacto://changes/fleet", "pacto://changes/attention", "pacto://changes/delivery", "pacto://changes/clusters", "pacto://changes/{topic}{?since}"} {
		out = append(out, surfaceRow{"", "resource " + uri, "", why})
	}
	return out
}

// agentFlowRows are the prompts, flow resources and agent context every
// server serves: a person follows the same flow on the dashboard view named.
func agentFlowRows() []surfaceRow {
	return []surfaceRow{
		{"", "prompt pacto_add_to_service", "", "a person follows the same flow on the offerings view and the declare panel"},
		{"", "prompt pacto_promote", "", "a person follows the same flow on the delivery environments board"},
		{"", "prompt pacto_offer_block", "", "a person offers a block on the dashboard's catalog door"},
		{"", "prompt pacto_compose_stack", "", "a person composes offerings in the dashboard's service builder"},
		{"", "prompt pacto_set_up_path", "", "a person sets the path to production up on the dashboard's platform door"},
		{"ci init [dir]", "pacto_ci_init.path", "", whyCIInitLocal},
		{"ci init --dry-run", "pacto_ci_init.dry_run", "", whyCIInitLocal},
		{"ci init --platform", "pacto_ci_init.platform", "", whyCIInitLocal},
		{"ci init --force", "", "", "an agent never replaces a person's CI caller: only a person passes --force"},
		{"", "prompt pacto_investigate", "", "a person follows the same flow from the attention list to the service page"},
		{"fleet attention", "resource pacto://flows/attention", "GET /api/fleet/attention", "the attention list up to the answer cap, where pacto_investigate starts"},
		{"delivery environments", "resource pacto://flows/stages", "GET /api/delivery/environments", "the Stages up to the answer cap, where pacto_promote starts"},
		{"fleet entities", "resource pacto://flows/offerings", "GET /api/fleet/entities", "the consumable offerings up to the answer cap, where pacto_add_to_service starts"},
		{"skills --for", "resource pacto://agent-context", "", "the docs site hosts the same text as llms.txt; the resource serves the variant for its own server"},
		{"skills --fleet", "", "", "pacto://agent-context serves the context of the modes its own server runs"},
		{"skills --delivery", "", "", "pacto://agent-context serves the context of the modes its own server runs"},
		{"fleet status --agent-prompt", "prompt pacto_fix_problem", "GET /api/agent-prompt?name", "the shared agent prompts: one per attention item the command reports"},
		{"fleet explain --agent-prompt", "prompt pacto_fix_all_in_scope", "", "the shared agent prompts: every problem of a service, owner or domain, else one per coded reason"},
		{"mcp config", "", "GET /api/connect", "person only: a person adds it to the agent's client before the agent connects, so MCP serves no twin"},
		{"mcp config --scope", "", "GET /api/connect?scope", "person only: the scope the person picks for the agent's client"},
		{"mcp config --url", "", "", "the route answers for the origin the request reached"},
		{"mcp config --registry", "", "", "a stdio connection names the registry its server reads; the dashboard's /mcp reads its own"},
		{"validate --agent-prompt", "", "", "covered by prompt pacto_fix_problem: one per error and warning, with the run's next step"},
		{"block check --agent-prompt", "", "", "covered by prompt pacto_fix_problem: block check runs validate"},
		{"delivery refusals --agent-prompt", "", "", "covered by prompt pacto_fix_problem: one per coded refusal and refused provision code, with the view's next step"},
		{"", "prompt pacto_prepare_decision", "", "a code only a person clears: pacto_fix_problem and the route give the same text for it"},
		{"", "", "GET /api/agent-prompt?code", "covered by prompt pacto_fix_problem: its code argument"},
		{"", "", "GET /api/agent-prompt?subject", "covered by prompt pacto_fix_problem: its subject argument"},
		{"", "", "GET /api/agent-prompt?field", "covered by prompt pacto_fix_problem: its field argument"},
		{"", "", "GET /api/agent-prompt?message", "covered by prompt pacto_fix_problem: its message argument"},
		{"", "", "GET /api/agent-prompt?next", "covered by prompt pacto_fix_problem: its next argument"},
		{"", "", "GET /api/agent-prompt?asOf", "covered by prompt pacto_fix_problem: its as_of argument"},
		{"", "", "GET /api/agent-prompt?completeness", "covered by prompt pacto_fix_problem: its completeness argument"},
		{"", "", "GET /api/agent-prompt?scope", "covered by prompt pacto_fix_all_in_scope: its scope argument"},
		{"", "", "GET /api/agent-prompt?key", "covered by prompt pacto_fix_all_in_scope: its key argument"},
	}
}

// feedbackRows are pacto_feedback's arguments: an agent's report on a tool
// or prompt; a person has no twin.
func feedbackRows() []surfaceRow {
	return alike("", "pacto_feedback", "", "person only: a person reports through the issue tracker; the Metrics page counts agent reports",
		"tool", "outcome", "code", "message", "correlation_id")
}

func impactRows() []surfaceRow {
	return slices.Concat(
		[]surfaceRow{
			{"impact <old>", "pacto_impact.old_ref", "GET /api/fleet/impact?old", whyImpactRefs},
			{"impact <new>", "pacto_impact.new_ref", "GET /api/fleet/impact?new", whyImpactRefs},
			{"impact --include-observed", "pacto_impact.include_observed", "GET /api/fleet/impact?includeObserved", ""},
			{"", "", "POST /api/fleet/impact body.includeObserved", whyKeyedImpact},
			{"", "", "POST /api/fleet/impact body.toRef", "covered by pacto_impact: new_ref names the new revision by its reference, as the CLI's impact <new> does; body.toRef is the dashboard naming a proposed one no fleet source names yet"},
			{"impact --running", "pacto_impact.running", "", "the dashboard compares two revisions the reader picks; its service page shows which revision runs where"},
			{"impact --gate-of", "", "", "the Argo CD plugin's render-time gate check: it reads the signed adoptions statement beside the target snapshot, which only a render needs"},
			{"impact --traces", "pacto_impact.traces", "", "the dashboard reads the trace sources it was started with"},
			{"impact --unavailable", "pacto_impact.event", "POST /api/fleet/impact body.event", "each CLI event flag names the event and its service at once"},
			{"impact --removed", "", "", "pacto_impact.event and the dashboard's body.event take removed as a value"},
			{"impact --regressed", "", "", "pacto_impact.event and the dashboard's body.event take regressed as a value"},
			{"", "pacto_impact.service", "POST /api/fleet/impact body.serviceKey", "the CLI takes the service as the event flag's value"},
			{"", "pacto_impact.revision", "POST /api/fleet/impact body.revision", "the CLI takes the revision after @ in --regressed"},
			{"", "pacto_impact.offering", "POST /api/fleet/impact body.offeringKey", "the CLI takes the offering as offering:<name> in --unavailable or --removed"},
			{"impact --changed", "", "", "pacto_impact.event and the dashboard's body.event take changed as a value"},
			{"", "pacto_impact.external", "POST /api/fleet/impact body.externalKey", "the CLI takes the external system as external:<identity> in --changed or --unavailable"},
			{"impact --policy", "pacto_impact.policy", "", "the dashboard answers with the default policy, warn"},
		},
		alike("impact", "", "", "a run record is a CI statistic the CLI writes; MCP and the dashboard record no runs",
			"stats-context", "stats-file", "stats-registry"),
		alike("impact", "", "", "overrides the CLI applies to local contracts before comparing; MCP and the dashboard compare published revisions as they are",
			"new-set", "new-values", "old-set", "old-values"),
		body("", "", "POST /api/fleet/impact", whyKeyedImpact, "from-revision-key", "to-revision-key"),
		body("", "", "POST /api/fleet/impact", whyDashboardPage, "limit", "offset", "outcome"),
		body("", "", "POST /api/fleet/impact", "browser only: the dashboard refuses an answer for a snapshot it no longer publishes; the CLI and MCP build their own", "snapshot-id"),
	)
}

func deliveryRows() []surfaceRow {
	return slices.Concat(
		[]surfaceRow{
			{"delivery --namespace", "", "", "each delivery tool and route takes namespace as an argument; its row follows the tool"},
			{"delivery --delivery-namespace", "", "", whyAtServerStart},
			{"delivery --trust", "", "", whyAtServerStart},
			{"delivery --trusted-root", "", "", whyAtServerStart},
			{"delivery --detected", "", "", whyAtServerStart + "; plans read the hub's approved members from the detection the server reads"},
			{"delivery --evidence-url", "", "", whyAtServerStart + "; plans read the provisioning reports of the Evidence Server the server reads"},
			{"delivery status --registry", "", "", whyAtServerStart + "; the server reads the applier overlaps " +
				"from the data sources of the registry it starts with: pacto mcp --discover or --detected, " +
				"the dashboard's --registry"},
			{"delivery status --why", "pacto_delivery_status.why", "GET /api/delivery/progress", "the dashboard's Stage page plans the candidates of its Stage"},
			{"", "", "GET /api/delivery/progress?stage", "covered by pacto_delivery_status: pacto delivery status --why and pacto_delivery_status with why plan every Stage of a service"},
			{"", "", "GET /api/delivery/progress?namespace", "covered by pacto_delivery_status: pacto delivery status --why and pacto_delivery_status with why plan every Stage of a service"},
			{"", "pacto_delivery_status.namespace", "", whyNamespace + "; the dashboard's Stage page names it"},
			{"delivery history --correlation-id", "pacto_delivery_history.correlation_id", "GET /api/delivery/history?correlationID", ""},
			{"delivery history --all", "", "", "pacto_delivery_history and the history route walk every Stage when stage is empty"},
			{"", "pacto_delivery_history.namespace", "GET /api/delivery/history?namespace", whyNamespace},
			{"", "pacto_delivery_blame.namespace", "GET /api/delivery/blame?namespace", whyNamespace},
			{"", "pacto_delivery_logs.namespace", "GET /api/delivery/logs?namespace", whyLogsCLI},
			{"", "pacto_delivery_logs.service", "GET /api/delivery/logs?service", whyLogsCLI},
			{"", "pacto_delivery_logs.tail", "GET /api/delivery/logs?tail", whyLogsCLI},
			{"", "pacto_delivery_candidates.namespace", "", whyNamespace + "; the dashboard lists candidates in its propose panel through plan"},
			{"delivery record get <id-or-ref>", "pacto_delivery_record_get.record", "GET /api/delivery/record?id", ""},
			{"", "pacto_delivery_record_get.ref", "", whyRecordRef},
			{"delivery record verify <ref>", "pacto_delivery_record_verify.ref", "", whyRecordRef},
			{"delivery record get --signers", "", "", whyAtServerStart + "; the local MCP server reads the published identity policy"},
			{"delivery record verify --signers", "", "", whyAtServerStart + "; the local MCP server reads the published identity policy"},
			{"", "pacto_delivery_record_get.namespace", "GET /api/delivery/record?namespace", whyNamespace},
			{"delivery record verify --all", "", "", "pacto_delivery_record_verify walks every Stage when stage is empty"},
			{"", "pacto_delivery_record_verify.namespace", "", whyNamespace + "; the dashboard verifies a record on its record page"},
			{"delivery get <operation>", "pacto_delivery_get.name", "GET /api/delivery/operations/{namespace}/{name}?name", ""},
			{"", "pacto_delivery_get.namespace", "GET /api/delivery/operations/{namespace}/{name}?namespace", whyNamespace},
			{"delivery explain <operation>", "pacto_delivery_explain.name", "", "the dashboard's operation page explains it"},
			{"", "pacto_delivery_explain.namespace", "", whyNamespace + "; the dashboard's operation page explains it"},
			{"delivery undo <operation>", "pacto_delivery_undo_plan.name", "GET /api/delivery/undo?name", ""},
			{"", "pacto_delivery_undo_plan.namespace", "GET /api/delivery/undo?namespace", whyNamespace},
			{"", "pacto_delivery_lifecycle.namespace", "", whyNamespace + "; the dashboard's lifecycle route reads every namespace the caller can list"},
			{"delivery describe <type>", "pacto_delivery_operation_types.type", "", "the dashboard's propose panel lists the types it offers"},
		},
		alike("delivery status", "pacto_delivery_status", "", "the dashboard shows a service's Stages on the environments board (GET /api/delivery/environments?service)", "domain", "service"),
		alike("delivery history", "pacto_delivery_history", "GET /api/delivery/history", "", "at", "cause", "domain", "service", "since", "stage", "until"),
		alike("", "", "GET /api/delivery/history", whyDashboardPage, "changes", "environment", "limit", "offset", "q", "timed"),
		alike("delivery blame", "pacto_delivery_blame", "GET /api/delivery/blame", "", "digest", "stage"),
		alike("delivery candidates", "pacto_delivery_candidates", "", "the dashboard lists candidates in its propose panel through plan", "stage"),
		alike("delivery record get", "pacto_delivery_record_get", "GET /api/delivery/record", "", "stage"),
		alike("delivery record verify", "pacto_delivery_record_verify", "", "the dashboard verifies a record on its record page (GET /api/delivery/record)", "stage"),
		alike("delivery undo", "pacto_delivery_undo_plan", "GET /api/delivery/undo", "", "stage"),
		alike("delivery lifecycle", "pacto_delivery_lifecycle", "GET /api/delivery/lifecycle", "", "contract", "digest", "domain", "service", "version"),
	)
}

// whyDay2Params says where a day-2 parameter is on the dashboard surface.
const whyDay2Params = "the dashboard sends the day-2 parameters together in body.params, the row of --replicas"

func deliveryWriteRows() []surfaceRow {
	const plan, propose = "POST /api/delivery/plan", "POST /api/delivery/operations"
	const whySandbox = "person only: a sandbox is started by pacto block test --sandbox --stage or pacto_block_test with sandbox on a stdio server, which propose it through this request"
	return slices.Concat(
		body("delivery plan", "pacto_delivery_operation_plan", plan, "", "from", "on-behalf-of", "reason", "stage", "to", "type", "undoes"),
		body("delivery propose", "pacto_delivery_operation_propose", propose, "", "from", "intent-digest", "name", "on-behalf-of", "reason", "stage", "to", "type", "undoes"),
		[]surfaceRow{
			{"delivery plan --replicas", "pacto_delivery_operation_plan.replicas", plan + " body.params", ""},
			{"delivery plan --idempotency-key", "pacto_delivery_operation_plan.idempotency_key", plan + " body.idempotencyKey", ""},
			{"delivery plan --expires-at", "pacto_delivery_operation_plan.expires_at", "", whyDay2Params},
			{"delivery plan --claim", "pacto_delivery_operation_plan.claim", "", whyDay2Params},
			{"delivery plan --key", "pacto_delivery_operation_plan.key", "", whyDay2Params},
			{"delivery plan --role", "pacto_delivery_operation_plan.role", "", whyDay2Params},
			{"delivery plan --minutes", "pacto_delivery_operation_plan.minutes", "", whyDay2Params},
			{"delivery propose --replicas", "pacto_delivery_operation_propose.replicas", propose + " body.params", ""},
			{"delivery propose --idempotency-key", "pacto_delivery_operation_propose.idempotency_key", propose + " body.idempotencyKey", ""},
			{"delivery propose --expires-at", "pacto_delivery_operation_propose.expires_at", "", whyDay2Params},
			{"delivery propose --claim", "pacto_delivery_operation_propose.claim", "", whyDay2Params},
			{"delivery propose --key", "pacto_delivery_operation_propose.key", "", whyDay2Params},
			{"delivery propose --role", "pacto_delivery_operation_propose.role", "", whyDay2Params},
			{"delivery propose --minutes", "pacto_delivery_operation_propose.minutes", "", whyDay2Params},
			{"delivery plan --correlation-id", "pacto_delivery_operation_plan.correlation_id", plan + " body.correlationID", ""},
			{"delivery propose --correlation-id", "pacto_delivery_operation_propose.correlation_id", propose + " body.correlationID", ""},
			{"delivery plan --cause-verdict", "pacto_delivery_operation_plan.cause_verdict", plan + " body.cause", ""},
			{"delivery propose --cause-verdict", "pacto_delivery_operation_propose.cause_verdict", propose + " body.cause", ""},
			{"delivery plan --restore-configuration", "pacto_delivery_operation_plan.restore_configuration", plan + " body.restore", ""},
			{"delivery propose --restore-configuration", "pacto_delivery_operation_propose.restore_configuration", propose + " body.restore", ""},
			{"delivery plan --restore-snapshot", "pacto_delivery_operation_plan.restore_snapshot", "", whyRestoreObject},
			{"delivery propose --restore-snapshot", "pacto_delivery_operation_propose.restore_snapshot", "", whyRestoreObject},
			{"delivery plan --restore-point-in-time", "pacto_delivery_operation_plan.restore_point_in_time", "", whyRestoreObject},
			{"delivery propose --restore-point-in-time", "pacto_delivery_operation_propose.restore_point_in_time", "", whyRestoreObject},
			{"delivery plan --restore-target-namespace", "pacto_delivery_operation_plan.restore_target_namespace", "", whyRestoreObject},
			{"delivery propose --restore-target-namespace", "pacto_delivery_operation_propose.restore_target_namespace", "", whyRestoreObject},
			{"delivery plan --delete-data-configuration", "pacto_delivery_operation_plan.delete_data_configuration", plan + " body.deleteData", whyDeleteData},
			{"delivery propose --delete-data-configuration", "pacto_delivery_operation_propose.delete_data_configuration", propose + " body.deleteData", whyDeleteData},
			{"delivery plan --record", "", plan + " body.record", "person only: acknowledge operations take a record id, which agents never propose"},
			{"delivery propose --record", "", propose + " body.record", "person only: acknowledge operations take a record id, which agents never propose"},
			{"", "pacto_delivery_operation_plan.namespace", plan + " body.namespace", whyNamespace},
			{"", "pacto_delivery_operation_propose.namespace", propose + " body.namespace", whyNamespace},
			{"", "", plan + " body.sandbox", whySandbox},
			{"", "", propose + " body.sandbox", whySandbox},
			{"", "", plan + " body.intentDigest", "covered by pacto_delivery_operation_propose: the plan body is the request propose sends; intentDigest and name matter only on propose"},
			{"", "", plan + " body.name", "covered by pacto_delivery_operation_propose: the plan body is the request propose sends; intentDigest and name matter only on propose"},
			{"delivery cancel <operation>", "pacto_delivery_cancel.name", "DELETE /api/delivery/operations/{namespace}/{name}?name", ""},
			{"", "pacto_delivery_cancel.namespace", "DELETE /api/delivery/operations/{namespace}/{name}?namespace", whyNamespace},
			{"delivery approve <operation>", "", "POST /api/delivery/operations/{namespace}/{name}/decision?name", whyNoApprove},
			{"", "", "POST /api/delivery/operations/{namespace}/{name}/decision?namespace", whyNoApprove + "; " + whyNamespace},
		},
		body("delivery approve", "", "POST /api/delivery/operations/{namespace}/{name}/decision", whyNoApprove, "decision", "note"),
		alike("delivery approve", "", "", "the CLI signs in to the identity provider itself to answer as a person; the dashboard signs people in",
			"oidc-ca-file", "oidc-client-id", "oidc-extra-scopes", "oidc-issuer-url", "oidc-redirect-port"),
		alike("delivery approve", "", "", "the CLI signs the person's decision keyless itself; the dashboard records it through the recorder, which signs on the person's behalf",
			"fulcio-url", "keyless", "timestamp-url"),
		alike("delivery approve", "", "", "only the CLI approves from an intent record, signed keyless with the person's fresh login and no kubeconfig; MCP reads approval records and never writes one",
			"intent", "signers"),
		body("delivery plan", "pacto_delivery_operation_plan", plan, "", "service", "environment"),
		body("delivery propose", "pacto_delivery_operation_propose", propose, whyMemberModePerson, "service", "environment"),
		[]surfaceRow{
			{"delivery plan --member", "pacto_delivery_operation_plan.members", plan + " body.members", ""},
			{"delivery propose --member", "pacto_delivery_operation_propose.members", propose + " body.members", whyMemberModePerson},
		},
		alike("delivery plan", "", "", whyMemberSigning, "registry"),
		alike("delivery propose", "", "", whyMemberSigning, "registry", "confirm", "issuer", "fulcio-url", "timestamp-url"),
		alike("delivery approve", "", "", "only the CLI approves from an intent record; with --registry it verifies a member's intent under the recorder key the member advertises",
			"registry"),
		[]surfaceRow{{"delivery ladder confirm", "", "POST /api/delivery/ladder/confirmation", whyNoLadder},
			{"delivery ladder confirm --proposal", "", "POST /api/delivery/ladder/confirmation body.proposalDigest", whyNoLadder}},
		alike("delivery ladder confirm", "", "", whyNoLadder, "drop", "issuer", "create-namespaces"),
		[]surfaceRow{{"", "", "GET /api/delivery/history?scope", whyHistoryShowing}, {"", "", "GET /api/delivery/history?teams", whyHistoryShowing}},
		[]surfaceRow{{"", "", "GET /api/delivery/breakglass", "covered by pacto_delivery_inbox: Settings' Open grants; the inbox lists the break-glass operations held for a person"}},
		[]surfaceRow{{"", "", "GET /api/delivery/day2-facts", whyDay2Facts}, {"", "", "GET /api/delivery/day2-facts?namespace", whyDay2Facts}, {"", "", "GET /api/delivery/day2-facts?stage", whyDay2Facts}},
	)
}

// deliveryViewRows are the dashboard's delivery views: the command's flags,
// the tool's arguments and the route's parameters carry one name.
func deliveryViewRows() []surfaceRow {
	view := func(route string, names ...string) []surfaceRow {
		return alike("delivery "+route, "pacto_delivery_"+route, "GET /api/delivery/"+route, "", names...)
	}
	return slices.Concat(
		view("inbox", "domain", "environment", "errored", "except", "frozen", "held", "limit", "q", "service", "scope", "teams"),
		view("environments", "domain", "environment", "except", "limit", "offset", "q", "service", "state", "tier", "scope", "teams"),
		view("autonomy", "blockers", "domain", "level", "limit", "offset", "q", "service", "scope", "teams"),
		view("published", "domain", "limit", "offset", "q", "service", "signed", "scope", "teams"),
		view("trust", "domain", "limit", "offset", "q", "service"),
		view("steps", "blocked", "environment", "held", "namespace", "operation", "service"),
		alike("delivery environments", "pacto_delivery_environments", "", whyLiveCursor, "cursor", "page-size"),
		alike("delivery autonomy", "pacto_delivery_autonomy", "", whyLiveCursor, "cursor", "page-size"),
		alike("delivery published", "pacto_delivery_published", "", whyLiveCursor, "cursor", "page-size"),
		alike("delivery trust", "pacto_delivery_trust", "", whyLiveCursor, "cursor", "page-size"),
		[]surfaceRow{
			{"delivery refusals", "pacto_delivery_refusals", "GET /api/delivery/refusals", ""},
			{"delivery refusals --registry", "", "", "the dashboard and the MCP server read the members of the hub they run on; the CLI names the registry its members publish to"},
			{"delivery environments --registry", "", "", "the dashboard and the MCP server read the members of the hub they run on; the CLI names the registry its members publish to"},
			{"delivery caller", "pacto_delivery_caller", "GET /api/delivery/caller", ""},
			{"delivery types", "pacto_delivery_operation_types", "", "the dashboard's propose panel lists the types it offers"},
		},
		deliveryClusterRows(),
	)
}

// deliveryClusterRows are the routes that name a Stage or change of another
// cluster the dashboard reads; the CLI reads one cluster at a time through
// its kubeconfig context.
func deliveryClusterRows() []surfaceRow {
	const read = "covered by pacto_delivery_status: the dashboard names the cluster of a Stage it read from another cluster; the CLI reads the cluster its kubeconfig context names"
	const write = "the dashboard acts only in its own cluster and refuses another with RemoteClusterReadOnly; the CLI acts in the cluster its kubeconfig context names"
	var out []surfaceRow
	for _, r := range []struct{ tool, route string }{{"pacto_delivery_history", "history"}, {"pacto_delivery_blame", "blame"}, {"pacto_delivery_undo_plan", "undo"},
		{"pacto_delivery_record_get", "record"}, {"pacto_delivery_get", "operations/{namespace}/{name}"}} {
		out = append(out, surfaceRow{"", r.tool + ".cluster", "GET /api/delivery/" + r.route + "?cluster", read})
	}
	out = append(out, surfaceRow{"", "pacto_delivery_explain.cluster", "", read + "; the dashboard's operation page explains it"},
		surfaceRow{"", "", "GET /api/delivery/progress?cluster", read})
	for _, r := range []struct{ route, agent string }{{"POST /api/delivery/plan", "covered by pacto_delivery_operation_plan: "},
		{"POST /api/delivery/operations", "covered by pacto_delivery_operation_propose: "},
		{"POST /api/delivery/operations/{namespace}/{name}/decision", "person only: "},
		{"DELETE /api/delivery/operations/{namespace}/{name}", "covered by pacto_delivery_cancel: "}} {
		out = append(out, surfaceRow{"", "", r.route + "?cluster", r.agent + write})
	}
	return out
}

func authoringRows() []surfaceRow {
	return slices.Concat(
		alike("init", "", "", whyCreateOnly, "call-window", "cluster", "continue", "delivery", "describe-only", "domain", "from", "insecure-registry", "max-items", "name",
			"no-transparency-log", "owner", "registry", "registry-secret", "run-plugins", "set", "values", "variables", "language", "without"),
		[]surfaceRow{{"init --confirm-sensitive", "", "", "a person confirms the sensitive files a golden path writes; an agent never does, so pacto_block_plan holds them for a person (TemplateFileSensitive)"}},
		[]surfaceRow{
			{"init [dir...]", "", "", whyCreateOnly},
			{"init --env", "", "", "deprecated, ignored: Pacto creates environments from the installation ladder"},
			{"init --fleet", "", "", whyCreateOnly},
			{"init --namespace", "", "", whyCreateOnly},
			{"init --plan", "", "", whyCreateOnly},
			{"init --out", "", "", "with --cluster the CLI writes one folder per workload; pacto_block_plan writes nothing and returns the files"},
			{"init --trust", "", "", "pacto_block_plan verifies a golden path with the trust config the server was started with"},
			{"init --external-catalog", "", "", "pacto_block_plan classifies with the external catalog the server was started with, never one a caller names"},
			{"init", "", "", "pacto init always reads the service folder; pacto_block_plan does so with start scratch and a dir"},
			{"validate [dir | oci://ref]", "pacto_check.path", "", whyCreateOnly},
			{"migrate [dir...]", "", "", whyMigrateLocal},
			{"migrate --to", "", "", whyMigrateLocal},
			{"migrate --dry-run", "", "", whyMigrateLocal},
			{"explain --environments", "pacto_check.environments", "", "pacto explain compares environments; pacto_check adds the comparison to its validation"},
			{"", "pacto_schema", "", "the CLI has no schema command; the JSON Schema is published with the docs"},
			{"", "pacto_schema.path", "", "the CLI has no schema command; the JSON Schema is published with the docs, whole"},
			{"", "pacto_capabilities", "GET /api/capabilities", "the CLI is the local user with every command; MCP and the dashboard report what they serve"},
			{"", "", "GET /api/agent-tools", "covered by pacto_capabilities: the dashboard reads which tools this version registers, an agent reads them from tools/list and pacto_capabilities"},
			{"", "", "GET /api/door", "covered by pacto_capabilities: its door, on a server that reaches no installation, and pacto bootstrap with no target give the same door.Answers"},
			{"", "", "GET /api/door?where", "covered by pacto_capabilities: it takes no input and answers every Where; pacto bootstrap --where picks one"},
			{"", "", "GET /api/door?budget", "covered by pacto_capabilities: it takes no input and answers a fresh installation's 0 USD budget; pacto bootstrap --budget sets another"},
		},
		alike("validate", "", "", "checks of pacto validate that pacto_check runs through its suggestions; the dashboard validates nothing", "closure", "readiness", "set", "values"),
		alike("validate", "", "", whyProfile, "profile"),
		alike("explain", "", "", "overrides the CLI applies to a local contract before explaining it; pacto_check reads the contract as it is", "set", "values"),
		alike("", "pacto_edit", "", whyNoEdit, "add-config-properties", "add-configuration-refs", "add-dependencies", "add-environments", "add-interfaces",
			"add-policy-refs", "data-loss-impact", "data-shared-across-instances", "data-survives-restart", "domain", "dry-run", "lifecycle", "name",
			"offering", "owner", "path", "remove-config-properties", "remove-configuration-refs", "remove-dependencies", "remove-environments", "remove-interfaces", "remove-metadata", "remove-policy-refs",
			"set-bindings", "set-environment-expires", "set-environment-values", "set-metadata", "set-publish", "stores-data", "summary", "template", "version", "workload"),
	)
}

func statsRows() []surfaceRow {
	return slices.Concat(
		[]surfaceRow{
			{"stats --since", "pacto_stats.since", "GET /api/stats?since", "the Metrics page narrows its window with a brushed range and never widens it"},
			{"stats --until", "pacto_stats.until", "GET /api/stats?until", "the Metrics page narrows its window with a brushed range and never widens it"},
			{"", "", "GET /api/stats?window", "covered by pacto_stats: the Metrics page picks a 7d, 30d or 90d window that ends now; pacto stats and pacto_stats take since and until"},
			{"", "", "GET /api/stats?scope", whyReaderScope},
			{"", "", "GET /api/stats?teams", whyReaderScope},
			{"", "", "GET /api/stats?service", "covered by pacto_stats: service narrows Metrics to one service, counting its records, as pacto stats --service lists them"},
			{"", "", "GET /api/stats/records?scope", whyReaderScope},
			{"", "", "GET /api/stats/records?teams", whyReaderScope},
			{"", "", "GET /api/stats/records?services", "covered by pacto_stats: service reads one service's records, and services narrows the records to a group of services, as the Metrics strip of a team, domain or cluster reads its own"},
			{"", "", "GET /api/stats/records?domain", "covered by pacto_stats: service reads one service's records, and domain narrows the records to the services of one business domain, as a domain page's Metrics drill counts the services its metric facts count"},
			{"", "", "GET /api/stats/records?cluster", "covered by pacto_stats: service reads one service's records, and cluster narrows the records to the services observed running on one cluster, as a cluster page's Metrics drill counts the services its metric facts count"},
			{"", "", "GET /api/stats/records?environments", "covered by pacto_stats: environment reads one environment's records, and environments narrows them to a lead-time group's environments, as the Metrics lead-time drill counts the very promotions its figure pools"},
			{"", "", "GET /api/stats/records?group", "covered by pacto_stats: environment reads one environment's records, and group resolves a lead-time group's environments on the server, so the Metrics tiles, their drills and a page's Metrics section count over one environment set"},
			{"", "", "GET /api/stats/records?configuration", "covered by pacto_stats: service reads one service's records, and configuration narrows the backups to one data box's own runs, as its data box page counts them"},
			{"stats --kind", "pacto_stats.kinds", "", whyStatsPage + "; the CLI repeats --kind, MCP takes comma-separated kinds"},
			{"stats --registry", "pacto_stats.registry", "", whyStatsPage + "; pacto_stats honours it over stdio only"},
		},
		alike("stats", "pacto_stats", "", whyStatsPage, "by"),
		[]surfaceRow{{"stats --service", "pacto_stats.service", "GET /api/stats/records?service", "the Metrics page counts every service; a service page lists its own recent runs"}},
		alike("", "", "GET /api/stats", whyDashboardPage, "services-offset", "services-limit"),
		[]surfaceRow{
			{"", "pacto_stats.metric", "GET /api/stats/records?metric", whyStatsRecords},
			{"", "pacto_stats.environment", "GET /api/stats/records?environment", whyStatsRecords},
			{"", "pacto_stats.cursor", "", whyStatsRecords + "; " + whyCursorPage},
			{"", "pacto_stats.page_size", "", whyStatsRecords + "; " + whyCursorPage},
		},
		alike("", "", "GET /api/stats/records", whyStatsRecords+"; since sets the window, and cursor with page_size reads further", "window", "offset", "limit", "since", "until"),
	)
}

// auditRows map the Audit log: pacto fleet audit, pacto_fleet_audit and
// #/audit read one auditlog.Reader.
func auditRows() []surfaceRow {
	const whyExport = "browser only: the dashboard downloads exactly the filters of the page; the CLI writes them with --format, and the MCP tool reads one cursor at a time"
	filters := []string{"registry", "repository", "kind", "action", "actor", "object", "verdict", "since", "until", "match"}
	return slices.Concat(
		alike("fleet audit", "pacto_fleet_audit", "GET /api/audit", "", append(filters, "limit", "cursor")...),
		[]surfaceRow{{"", "pacto_fleet_audit.page_size", "", "covered by pacto_fleet_audit: agents read it by cursor and page_size; the CLI and dashboard take limit"},
			{"fleet audit --env", "pacto_fleet_audit.env", "GET /api/audit?environment", "the events about an environment: the dashboard's short env, the API's spelled-out parameter"},
			{"fleet audit --did", "pacto_fleet_audit.did", "GET /api/audit?did", ""},
			{"", "", "GET /api/audit?scope", whyReaderScope},
			{"", "", "GET /api/audit?teams", whyReaderScope}},
		alike("", "", "GET /api/audit/export", whyExport, append(filters, "environment")...),
		[]surfaceRow{
			{"fleet audit --format", "", "GET /api/audit/export?format", whyExport},
			{"", "", "GET /api/audit/export?did", whyExport},
			{"", "", "GET /api/audit/export?scope", whyReaderScope},
			{"", "", "GET /api/audit/export?teams", whyReaderScope},
			{"fleet audit verify <file>", "", "", "a person re-checks an export file from a terminal; Verify again on #/audit re-reads one event (POST /api/audit/verify)"},
		},
		body("", "", "POST /api/audit/verify", "person only: Verify again on #/audit re-reads one event; pacto fleet audit verify re-reads a whole export", "registry", "repository", "digest", "verdict"),
	)
}

// publishRows map pacto publish. Its stdio twins, pacto_publish and
// pacto_publish_plan, are outside the composed server the harness reads, and
// --propose is the promote pacto_delivery_operation_propose and
// POST /api/delivery/operations make, with the same on-behalf-of and correlation id.
func publishRows() []surfaceRow {
	const why = "pacto_publish and pacto_publish_plan take path, revision, image, registry, sign_key and no_transparency_log on pacto mcp --publish over stdio; the dashboard publishes nothing"
	const whyPropose = "publish proposes the promote itself; MCP and the dashboard propose it as a separate step (pacto_delivery_operation_propose, POST /api/delivery/operations)"
	return slices.Concat(
		alike("publish", "", "", why, "path", "plan", "revision", "image", "registry", "sign-key", "no-transparency-log"),
		alike("publish", "", "", whyPropose, "propose", "on-behalf-of", "correlation-id", "propose-timeout"),
		alike("publish", "", "", "overrides the CLI applies to the local contract before publishing; pacto_publish publishes the contract as it is", "set", "values"),
		alike("publish", "", "", "pacto_publish writes to the derived index; an agent cannot redirect it", "index"),
		alike("publish", "", "", "a run record is a CI statistic the CLI writes; MCP and the dashboard record no runs", "stats-context", "stats-file", "stats-registry"),
	)
}

// evidenceRows map pacto evidence usage: a provider adapter's scripted step
// that writes the usage EvidenceSet the service page's consumedOfferings
// consumption reads back on every surface.
func evidenceRows() []surfaceRow {
	return alike("evidence usage", "", "", "an adapter writes usage evidence with the CLI and signs it; MCP and the dashboard read it back as consumedOfferings consumption and write none",
		"collector", "configuration", "contract", "cost", "dependency", "environment", "external-ref", "metric", "observed-at", "outcome", "provider", "subject")
}

// ciRows map pacto ci, the CI entry point. Its shared fleet source flags are
// the ones every fleet command takes, so only its own flags are named.
func ciRows() []surfaceRow {
	const whyCI = "pacto ci is the CI entry point over a repository and a registry baseline; MCP has no repository-wide plan, pacto_impact answers one revision pair without ci's consumer-source and inferred rules, and the dashboard publishes nothing"
	return slices.Concat(
		alike("ci", "", "", whyCI, "registry", "explain", "policy", "fail-on"),
		alike("ci", "", "", "publishing runs in CI on the merged commit, signed as the CI identity; MCP never publishes and the dashboard publishes nothing", "publish", "image", "sign-key", "no-transparency-log", "environment", "wait"),
		alike("ci", "", "", "a run record is a CI statistic the CLI writes; MCP and the dashboard record no runs", "stats-context", "stats-file", "stats-registry"),
	)
}

// declareRows map the dashboard Declare routes and the workload start of
// pacto block plan and publish: pacto_block_plan with start workload, the
// person's --intent and the agent's intent_digest naming the same plan.
func declareRows() []surfaceRow {
	const why = "covered by pacto_block_plan: the dashboard Declare panel names the inferred service by its fleet key and reads its workload from the snapshot; " +
		"the CLI and MCP name it in the workload start"
	const plan, accept = "POST /api/fleet/declare", "POST /api/fleet/declare/accept"
	const prWhy = "D7: --pr runs only where your Git token is"
	const whyWorkload = "the dashboard reads the workload from the snapshot and the cluster as the person; MCP reads it with the server's own limits"
	const whyAccept = "covered by pacto_block_plan: with a workload start the CLI names the dependencies whose proposed range is accepted"
	pr := []string{"pr", "repository", "folder", "repo-map", "git-host"}
	return slices.Concat(
		[]surfaceRow{
			{"", "", plan + " body.serviceKey", why},
			{"", "", accept + " body.serviceKey", why},
			{"block plan --accept", "", plan + " body.accept", whyAccept},
			{"block publish --accept", "", accept + " body.accept", whyAccept},
			{"", "", accept + " body.intentDigest", "covered by pacto_block_publish: the accept route carries out the plan it showed"},
			{"", "", plan + " body.intentDigest", "browser only: back from the dashboard's signing login, the plan the login was started for"},
			{"", "", plan + " body.fromDraft", "person only: MCP callers are agents and never accept a draft; the dashboard names the draft by tag and the digest it showed"},
			{"", "", accept + " body.fromDraft", "person only: MCP callers are agents and never accept a draft"},
			{"", "", plan + " body.supersedes", "person only: the draft a person's re-declare replaces, so the plan's after names who accepts it; MCP callers are agents and never accept a draft"},
			{"", "", accept + " body.mode", "covered by pacto_block_publish: an MCP caller writes a draft, the CLI publishes after a person's login unless --draft; the dashboard signs (mode sign) or saves a draft (mode draft)"},
		},
		alike("block plan", "", "", whyWorkload, "max-items", "call-window"),
		alike("block publish", "", "", whyWorkload, "max-items", "call-window"),
		alike("block plan", "", "", prWhy, pr...),
		alike("block publish", "", "", prWhy, pr...),
	)
}

// claimRows map the dashboard Declare routes' claim of an external system,
// the external start of pacto block plan and pacto_block_plan.
func claimRows() []surfaceRow {
	const why = "covered by pacto_block_plan: the same plan over MCP, with start external"
	const plan, accept = "POST /api/fleet/declare", "POST /api/fleet/declare/accept"
	return slices.Concat(
		body("", "", plan, why, "owner", "name", "offering"),
		body("", "", accept, "covered by pacto_block_plan: the accept route carries out the plan with the inputs it named", "owner", "name", "offering"),
	)
}

// offeringRows map pacto fleet offerings and the acceptance of an inferred
// offering: pacto block plan offering/<name> --start inferred:<ref> is
// pacto_block_plan with kind offering and start inferred (the
// block plan <kind>[/<name>] row).
func offeringRows() []surfaceRow {
	const why = "pacto_fleet_entities and GET /api/fleet/entities list the inferred offerings with kind offering and declaration inferred (the fleet entities --declaration row)"
	const whyPage = "pacto_fleet_entities and GET /api/fleet/entities page the same list (the fleet entities --limit and --offset rows)"
	const whyDash = "the dashboard accepts an inferred offering with the Accept action of its contributed service page, which sends the declare routes its version and ref"
	return []surfaceRow{
		{"fleet offerings --inferred", "", "", why},
		{"fleet offerings --limit", "", "", whyPage},
		{"fleet offerings --offset", "", "", whyPage},
		{"block plan --version", "", "", whyDash},
		{"block plan --start", "", "", whyDash + "; the CLI names the contribution as --start inferred:<ref>"},
		{"block plan --owner", "", "", "pacto_block_plan and the declare routes' body.owner also name an offering's owner"},
		{"block plan --detected", "", "", "stdio pacto_block_plan verifies with the server's own --detected; over HTTP the server's --detected is read with the caller's own cluster credentials"},
		{"block plan --contribution-trust", "", "", "a third-party producer's grant is a file on the person's machine; pacto_block_plan and the dashboard verify with their detection and name this flag in the CLI a refusal prints"},
		{"block plan --backstage-url", "", "", "the dashboard and HTTP MCP read the catalog the installation configured; stdio pacto_block_plan reads the server's own --backstage-url"},
		{"", "", "POST /api/fleet/declare body.offeringAcceptance", "covered by pacto_block_plan: the dashboard's offering input holds the version, owner and registry block plan --version, --owner and --registry name; the server takes --from from the viewer's fleet and --detected from its own"},
		{"", "", "POST /api/fleet/declare/accept body.offeringAcceptance", "covered by pacto_block_plan: the accept route carries out the plan with the offering input it named"},
	}
}

// draftRows map the pending agent drafts: pacto block drafts and publish
// --pending, pacto_block_drafts and pacto_block_withdraw, and the
// /api/block/drafts routes.
func draftRows(whyOutput, whyKey string) []surfaceRow {
	const list, withdraw, pub = "GET /api/block/drafts", "POST /api/block/drafts/withdraw", "POST /api/block/drafts/publish"
	const whyWhere = "the CLI names the registry the drafts are stored under; an HTTP server and the dashboard store them under their own"
	const whyAll = "the CLI lists every pending draft at once, each whole with -o json; MCP and the dashboard answer the summaries a page at a time"
	const whyPerson = "person only: a person publishes a draft with their own signature; MCP callers are agents, so nothing over MCP publishes one"
	const whyWithdraw = "over MCP only the draft's author withdraws it; on the CLI and the dashboard a person withdraws any draft in their view"
	return []surfaceRow{
		{"block drafts", "pacto_block_drafts", list, ""},
		{"block drafts --registry", "", "", whyWhere},
		{"block drafts --output", "", "", whyOutput},
		{"block drafts --withdraw", "pacto_block_withdraw.id", withdraw + " body.id", whyWithdraw},
		{"", "pacto_block_drafts.id", "", whyAll},
		{"", "pacto_block_drafts.cursor", list + "?cursor", whyAll},
		{"", "pacto_block_drafts.page_size", list + "?pageSize", whyAll},
		{"block publish --pending", "", pub + " body.id", whyPerson},
		{"", "", pub + " body.serviceKey", whyKey},
		{"", "", "POST /api/block/drafts/plan body.id", "person only: the dashboard plans a pending draft again for the person, with the ticket of their signing login, " +
			"before the publish; pacto block publish --pending plans it again inside the publish, and nothing over MCP publishes one"},
	}
}

// whyProfile is why --profile has no MCP or HTTP twin.
const whyProfile = "pacto_check reports an unpinned offering reference as OfferingRefNotPinned, a warning that says the profile was not read; the provision gate holds it under every profile"

// whyOrphan is why --orphan has no MCP or HTTP twin.
const whyOrphan = "confirming that a lowered profile leaves managed objects unmanaged is a person's act on the CLI; pacto_block_plan and the dashboard plan the lowering, and its BlockInUse refusal lists the objects to hand over first"

// blockRows map the pacto block family, the pacto_block_* tools and the
// /api/block routes: one kernel call each.
func blockRows() []surfaceRow {
	const why = "MCP plans and publishes over stdio and over an authenticated /mcp with 510-S10 P13b; the dashboard plans and publishes as the person, a shared one only from a subject in their view"
	const whyKey = "covered by pacto_block_plan: a shared dashboard plans and publishes only from a subject the viewer's view shows, named as POST /api/fleet/declare names it; the CLI and MCP name the subject in the start"
	const whyDraftBase = "browser only: a dashboard draft names the published version it was made on, and its plan notes DraftMoved when a newer one was published since; the CLI and pacto_block_plan plan the newest published version they read, with no draft kept apart"
	const whyValuesYAML = "browser only: the dashboard's Code view sends the text a person edited, which the server reads as YAML; the CLI reads YAML files itself (--values) and pacto_block_plan takes values as a typed object"
	const whyPub = "covered by pacto_block_publish: publish takes the change it planned again with the reviewed intent; MCP keeps its plans by intent digest, the CLI reads them from --plan"
	const plan, pub = "POST /api/block/plan", "POST /api/block/publish"
	const pubSet = "POST /api/block/publish/set"
	const whySet = "covered by pacto_block_publish: an ordered publish of several reviewed changes: the route takes them with their intent digests, MCP names the plans it keeps by intent_digests and the CLI repeats --plan"
	const pv = "POST /api/block/preview"
	const whyPreview = "covered by pacto_block_publish: with preview, MCP runs the plans intent_digests names, its preview object carrying offering (a name or an oci:// ref), compatibility, values and ttl_minutes; the CLI spells them --offering, --compatibility, --values and --ttl, the dashboard body.offering and body.ttlMinutes"
	const whyInterface = "the CLI spells start.scratch.interfaces and start.external.interfaces --interface <name>:<port>/<protocol>: pacto_block_plan and the dashboard set them in start"
	const whyLocal = "a person's local signing: MCP callers are agents and never sign a published block"
	const whyCLIPage = "the CLI moves on with the index's own position; MCP and the dashboard carry it in an opaque cursor"
	const whyOutput = "the CLI prints text or JSON; MCP and the dashboard answer JSON"
	const whyDetail = "the CLI prints the summary and the input schema together; MCP and the dashboard answer one view per call"
	const whyScopes = "browser only: Connect offers a source's scopes as lists and the plan answers which another applier holds and the first free one; the CLI and MCP name one scope, which the plan refuses with ApplierOverlap"
	const whyHostSuggestion = "covered by pacto_block_plan: the builder's certificate form suggests a host the server picks (pkg/prereq CertHost); the plan refuses a host outside the allowed domains (HostNotAllowed) and answers the name inside the cluster as the HostNeedsDnsRecord prerequisite's use"
	const whyGatewayFit = "browser only: the builder's Add list offers a shared gateway the server says fits; pacto_block_plan refuses a route through one whose certificates do not cover its address (GatewayCertMissing)"
	const whyFieldCheck = "browser only: the dashboard says a field rule's refusal as the value is typed; the CLI and MCP apply the same rule (pkg/validation) where the value is written, so no command checks one value alone"
	const whyCheckDoc = "pacto block check checks a block's document as pacto validate does; pacto_block_check and POST /api/block/check check a consumer's values against a published block"
	const list, get = "GET /api/block/list", "GET /api/block/get"
	const whySchema = "the CLI explains a block's fields with --detail schema, paged; pacto_block_get.detail answers one view per call"
	const whyLive = "an adapter's live leg provisions with the caller's own kube credentials: the CLI and a stdio MCP server run it; the dashboard takes live only to answer LiveTestNeedsLocalCredentials"
	const whyTestPlan = "pacto block test names the draft by the plan's own arguments or --plan; pacto_block_test names it by the intent digest of the plan it keeps, and POST /api/block/test by the change and its intent digest"
	const whySandboxHere = "the dashboard starts no sandbox: pacto block test --sandbox and a stdio pacto_block_test propose it with your own cluster credentials"
	const whyEdit = "the CLI spells edit's paths --set <path>=<value> and its reset --reset <key>"
	return slices.Concat(
		[]surfaceRow{
			{"block list", "pacto_block_list", list, ""},
			{"block get <oci://repo:version@digest | kind/name>", "pacto_block_get.ref", get + "?ref", "a kind/name is looked up in the registry's index by the CLI and MCP; the dashboard takes a pinned ref"},
			{"block get --registry", "pacto_block_get.registry", "", "the dashboard reads its own installation's registry"},
			{"block check [dir", "pacto_block_check.ref", "POST /api/block/check body.ref", whyCheckDoc},
			{"block plan <kind>[/<name>]", "pacto_block_plan.kind", plan + " body.kind", why},
			{"", "pacto_block_plan.name", plan + " body.name", why},
			{"block publish [<kind>[/<name>]]", "", pub + " body.kind", whyPub},
			{"block test <oci://repo:version@digest>", "pacto_block_test.ref", "POST /api/block/test body.ref", ""},
			{"block list --cursor", "pacto_block_list.cursor", list + "?cursor", whyCLIPage},
			{"block list --limit", "pacto_block_list.page_size", list + "?pageSize", "the CLI spells the page size --limit"},
			{"block get --path", "pacto_block_get.path", get + "?path", ""},
			{"block get --cursor", "pacto_block_get.cursor", get + "?cursor", whyCLIPage},
			{"block get --cluster", "pacto_block_get.cluster", get + "?cluster", ""},
			{"block get --limit", "pacto_block_get.page_size", get + "?limit", "MCP spells the page size page_size"},
			{"block get --detail", "pacto_block_get.detail", get + "?detail", whyDetail},
			{"block plan --set", "pacto_block_plan.edit", plan + " body.edit", whyEdit},
			{"block plan --reset", "", "", whyEdit},
			{"block plan --implements", "", "", "the CLI spells edit.implements --implements <ref>: pacto_block_plan and the dashboard set it in edit"},
			{"block plan --attach", "", "", "the CLI spells edit.attach --attach <attachable>=<target>: pacto_block_plan and the dashboard set it in edit"},
			{"", "", "GET /api/block/attachments", "covered by pacto_block_plan: edit.attach applies the same rule and its refusal names the targets that take the attachable; the canvas reads every pair at once to highlight the targets while dragging"},
			{"", "", "GET /api/block/connection", "covered by pacto_delivery_operation_plan: each provision change carries its connection, the Secret and the name the workload reads each key as; the canvas reads it before a plan exists"},
			{"", "", "GET /api/block/connection?offering", "covered by pacto_delivery_operation_plan: each provision change carries its connection, the Secret and the name the workload reads each key as; the canvas reads it before a plan exists"},
			{"", "", "GET /api/block/connection?environment", "covered by pacto_delivery_operation_plan: each provision change carries its connection, the Secret and the name the workload reads each key as; the canvas reads it before a plan exists"},
			{"", "", "GET /api/block/connection?service", "covered by pacto_delivery_operation_plan: each provision change names the Secret its claim gets; the canvas names it before a plan exists"},
			{"", "", "GET /api/block/connection?configuration", "covered by pacto_delivery_operation_plan: each provision change names the Secret its claim gets; the canvas names it before a plan exists"},
			{"", "", "GET /api/block/connection?certificates", "covered by pacto_block_plan: the WorkloadNeedsTls prerequisite of a certificate on a block names the same variables and mount (pkg/prereq TLSOf); the canvas reads them before a plan exists"},
			{"block publish --attach", "", "", whyPub},
			{"block publish --implements", "", "", whyPub},
			{"block test --implements", "", "", whyTestPlan},
			{"block publish --set", "", pub + " body.edit", whyPub},
			{"block publish --reset", "", "", whyPub},
			{"block test --set", "", "", whyTestPlan},
			{"block test --reset", "", "", whyTestPlan},
			{"block test --intent", "pacto_block_test.intent_digest", "POST /api/block/test body.intentDigest", whyTestPlan},
			{"", "", "POST /api/block/test body.change", "covered by pacto_block_test: MCP keeps the plans it made, so intent_digest alone names the draft"},
			{"block test --sandbox", "pacto_block_test.sandbox", "", whySandboxHere},
			{"block test --stage", "pacto_block_test.stage", "", whySandboxHere},
			{"block test --class", "pacto_block_test.class", "", whySandboxHere},
			{"block test --live", "pacto_block_test.live", "POST /api/block/test body.live", whyLive},
			{"block test --binding", "pacto_block_test.binding", "", whyLive},
			{"", "pacto_block_test.values", "", whyLive + "; the CLI reads them from --values <file>"},
			{"", "pacto_block_test.namespace", "", whyLive + "; the CLI takes --namespace"},
			{"block list --source", "pacto_block_list.source", list + "?source", ""},
			{"", "pacto_block_get.provider", get + "?provider", whyDetail},
			{"block check --values", "pacto_block_check.values", "POST /api/block/check body.values", whyCheckDoc},
			{"", "pacto_block_check.environments", "POST /api/block/check body.environments", whyCheckDoc},
			// R15-forms: the field rules (pkg/validation CheckField) a form says as a value is typed; the CLI and MCP apply
			// the same rules where the value is written (pacto block plan, pacto delivery propose and approve, their tools)
			{"", "", "POST /api/field-check body.rule", whyFieldCheck},
			{"", "", "POST /api/field-check body.what", whyFieldCheck},
			{"", "", "POST /api/field-check body.value", whyFieldCheck},
			{"", "", "POST /api/field-check body.path", whyFieldCheck},
			{"", "", "POST /api/field-check body.held", whyFieldCheck},
			{"", "", "POST /api/field-check body.new", whyFieldCheck},
			// R15-fields: the semver order, the prerequisites of a published revision and the fit of a shared gateway, each
			// the server's rule (pkg/semver, pkg/prereq) every surface reads
			{"", "", "POST /api/versions/order body.versions", "browser only: a page orders the versions it shows by the server's semver order; the CLI and MCP serve every version list in that order already"},
			{"", "pacto_fleet_get.prerequisites", "GET /api/fleet/prerequisites?service", "the newest revision's prerequisites of a service, as pacto_block_plan answers a draft's"},
			{"", "", "GET /api/fleet/prerequisites?revision", "browser only: the approve dialog and the decision page read the revision a delivery moves to; pacto_fleet_get reads the newest"},
			{"", "", "GET /api/fleet/prerequisites?environments", "browser only: a page names where the revision runs or will run; pacto_fleet_get reads where its targets run"},
			{"", "", "GET /api/fleet/prerequisites?delivered", "browser only: the service page words what fails now; pacto_fleet_get words the same findings"},
			{"", "", "GET /api/fleet/gateway-fit?service", whyGatewayFit},
			{"", "", "GET /api/fleet/gateway-fit?gateway", whyGatewayFit},
			{"", "", "GET /api/fleet/gateway-fit?environments", whyGatewayFit},
			{"", "", "GET /api/block/host-suggestion?target", whyHostSuggestion},
			{"", "", "GET /api/block/host-suggestion?service", whyHostSuggestion},
			{"", "", "GET /api/block/host-suggestion?onService", whyHostSuggestion},
			{"", "", "GET /api/block/host-suggestion?issuer", whyHostSuggestion},
			{"", "", "GET /api/block/host-suggestion?domains", whyHostSuggestion},
			{"", "", "GET /api/block/host-suggestion?issuers", whyHostSuggestion},
			{"", "", "GET /api/block/host-suggestion?inCluster", whyHostSuggestion},
			{"block plan --values", "pacto_block_plan.values", plan + " body.values", why},
			{"block plan --values-json", "", "", "the values as one JSON object on the command line: MCP takes values as a typed object"},
			{"block plan --environment-values", "pacto_block_plan.environments", plan + " body.environments", why},
			{"block plan --registry", "pacto_block_plan.registry", plan + " body.registry", why},
			{"block publish --intent", "pacto_block_publish.intent_digest", pub + " body.intentDigest", why},
			{"block publish --on-behalf-of", "pacto_block_publish.on_behalf_of", "", why},
			{"", "", plan + " body.serviceKey", whyKey},
			{"", "", pub + " body.serviceKey", whyKey},
			// R15-fields: the text an edited Code view holds, which the server reads; no client parses it
			{"", "", plan + " body.valuesYaml", whyValuesYAML},
			{"", "", pub + " body.valuesYaml", whyValuesYAML},
			// R15-fields: the published version a dashboard draft was made on; its plan notes DraftMoved against a newer one
			{"", "", plan + " body.base", whyDraftBase},
			{"", "", pub + " body.base", whyDraftBase},
			// R15-forms: the scopes Connect offers an applier source, which its plan answers held and free
			{"", "", plan + " body.scopes", whyScopes},
			{"", "", pub + " body.scopes", whyScopes},
			{"block publish --change-set", "pacto_block_publish.change_set", pub + " body.changeSet", ""},
			{"", "", pubSet + " body.changeSet", whySet},
			{"block publish --resume-from", "pacto_block_publish.resume_from", pubSet + " body.resumeFrom", ""},
			{"", "pacto_block_publish.intent_digests", pubSet + " body.changes", whySet},
			{"block preview --plan", "pacto_block_publish.preview", pv + " body.changes", whyPreview},
			{"block preview --offering", "", pv + " body.offering", whyPreview},
			{"block preview --compatibility", "", "", whyPreview},
			{"block preview --values", "", "", whyPreview},
			{"block preview --ttl", "", pv + " body.ttlMinutes", whyPreview},
			{"block preview --change-set", "", pv + " body.changeSet", whyPreview},
			{"block preview --discard", "pacto_block_publish.discard_preview", pv + "/discard body.refs", ""},
			{"", "", pv + "/discard body.changeSet", whySet},
			// R15-fields: a page that kept no refs names the environment and the server reads the revisions that run it
			{"", "", pv + "/discard body.environment", "covered by pacto_block_publish: a page that kept no refs names the temporary environment, and the route discards the revisions the fleet reads running it; MCP and the CLI name the refs their preview answered (discard_preview, --discard)"},
			{"block preview --extend", "pacto_block_publish.extend_preview", pv + "/extend body.refs", ""},
			{"", "pacto_block_publish.extend_minutes", pv + "/extend body.minutes", "the CLI's --ttl gives an extend its new lifetime"},
			{"", "", pv + "/extend body.changeSet", whySet},
			{"block preview --registry", "", "", "the CLI names the registry it reads the offering's fleet from; MCP and the dashboard read the caller's view"},
			{"block preview --on-behalf-of", "", "", "a --draft preview names the person it is written for, as MCP's on_behalf_of does for every publish (pacto_block_publish.on_behalf_of has its row)"},
			{"block preview --pending", "", "", "person only: a person starts a pending preview draft an agent wrote, signed as them; MCP callers are agents, and the dashboard starts a preview from its own plan"},
			{"block preview --output", "", "", whyOutput},
			{"block preview --trust-file", "", "", whyTrustFile},
			{"block plan --interface", "", "", whyInterface},
			{"block publish --interface", "", "", whyInterface},
			{"block test --interface", "", "", whyInterface},
		},
		alike("block list", "pacto_block_list", list, "", "registry", "kind"),
		alike("block list", "", "", whyOutput, "output"),
		alike("block get", "", "", whyOutput, "output"),
		alike("block test", "", "", whyOutput, "output"),
		alike("block check", "", "", whyCheckDoc, "readiness", "closure", "set"),
		body("", "pacto_block_plan", plan, why+"; the CLI --version and --owner rows sit with the offering acceptance", "version", "owner"),
		body("block plan", "pacto_block_plan", plan, "", "action", "block"),
		body("", "pacto_block_plan", plan, why, "start", "accept"),
		body("block plan", "pacto_block_plan", plan, "", "overlay"),
		alike("", "pacto_block_plan", "", "an MCP caller is an agent and names the person it acts for; the dashboard runs as that person", "on-behalf-of"),
		body("", "", pub, whyPub, "name", "action", "registry", "version", "owner", "start", "block", "values", "environments", "accept", "overlay"),
		alike("block plan", "", "", why, "output", "namespace", "dir", "offering", "from-draft", "delivery-trust"),
		alike("block plan", "", "", whyLocal, "sign-key", "oidc-issuer-url", "oidc-client-id", "device", "fulcio-url", "timestamp-url",
			"rekor-url", "trusted-root"),
		alike("block publish", "", "", why, "action", "block", "start", "values", "values-json", "environment-values", "output", "registry", "namespace", "dir", "version",
			"owner", "offering", "detected", "contribution-trust", "backstage-url", "from-draft", "plan", "draft", "delivery-trust"),
		alike("block test", "", "", "a person checks a cloud policy they exported from a producer's identity: Pacto never holds a cloud credential to read it",
			"attached-policy", "cluster"),
		alike("block publish", "", "", whyLocal, "sign-key", "oidc-issuer-url", "oidc-client-id", "device", "fulcio-url", "timestamp-url",
			"rekor-url", "trusted-root"),
		alike("block preview", "", "", whyLocal, "sign-key", "oidc-issuer-url", "oidc-client-id", "device", "fulcio-url", "timestamp-url",
			"rekor-url", "trusted-root", "delivery-trust"),
		alike("block preview", "", "", "every MCP caller is an agent, so pacto_block_publish's preview always writes drafts; the CLI asks with --draft", "draft"),
		alike("block plan", "", "", whyRunTrust, "trust-publisher", "trust-issuer", "trust-key"),
		alike("block plan", "", "", whyRequirePQ, "require-post-quantum"),
		alike("block publish", "", "", whyRequirePQ, "require-post-quantum"),
		alike("block test", "", "", whyTestPlan, "require-post-quantum"),
		alike("block plan", "", "", whyAcceptUnsigned, "accept-unsigned"),
		alike("block publish", "", "", whyAcceptUnsigned, "accept-unsigned"),
		alike("block test", "", "", whyTestPlan, "accept-unsigned"),
		alike("block list", "", "", "a Sigstore trusted root on the person's machine that the catalogs' keyless signatures verify under: MCP and the dashboard verify under the root their installation names", "trusted-root"),
		alike("block get", "", "", "pacto_block_get.provider and GET /api/block/get?provider answer the same setup steps", "setup"),
		alike("block list", "pacto_block_list", "GET /api/block/list", "", "touched", "relation", "q", "environment", "installation"),
		alike("block plan", "", "", whySchema+"; on the block the start pins", "explain"),
		alike("block check", "", "", whyProfile, "profile"),
		alike("block list", "", "", "the CLI filters the listing by state; MCP and the dashboard list published blocks by kind", "state"),
		alike("block list", "pacto_block_list", "", "the dashboard's offerings view lists what a person may consume", "consumable"),
		alike("block test", "", "", whyTestPlan, "accept", "action", "backstage-url", "block", "break", "call-window", "contribution-trust", "delivery-trust", "detected", "device", "dir", "environment-values", "folder", "from", "from-draft", "fulcio-url", "git-host", "max-items", "namespace", "offering", "oidc-client-id", "oidc-issuer-url", "owner", "plan", "pr", "proposed", "registry", "rekor-url", "repo-map", "repository", "sign-key", "start", "timestamp-url", "trusted-root", "values", "values-json", "version", "overlay", "trust-publisher", "trust-issuer", "trust-key"),
		alike("block publish", "", "", why, "overlay"),
		alike("block publish", "", "", whyRunTrust, "trust-publisher", "trust-issuer", "trust-key"),
		alike("block list", "", "", whyTrustFile, "trust-file"),
		alike("block plan", "", "", whyTrustFile, "trust-file"),
		alike("block publish", "", "", whyTrustFile, "trust-file"),
		alike("block test", "", "", whyTrustFile, "trust-file"),
		alike("block test", "", "", whyLocal+": --attach signs the report with the person's key", "attach"),
		alike("block plan", "", "", why+"; pacto_block_plan.start.upgrade_origin with no ref", "upgrade-origin"),
		draftRows(whyOutput, whyKey),
		body("", "", "POST /api/block/drafts/ask", "covered by pacto_block_plan: an agent's plan is kept as a pending draft; a person on the dashboard asks with the same change body as POST /api/block/plan",
			"kind", "name", "action", "registry", "version", "owner", "start", "block", "values", "environments", "accept", "accept-vulnerability", "edit", "overlay", "language", "variables", "without", "service-key", "origin", "scopes", "values-yaml", "base"),
		body("", "", "POST /api/block/drafts/ask/plan", "covered by pacto_block_plan: the dashboard previews an ask on top of the open draft with the same change body as POST /api/block/plan, and writes nothing",
			"kind", "name", "action", "registry", "version", "owner", "start", "block", "values", "environments", "accept", "accept-vulnerability", "edit", "overlay", "language", "variables", "without", "service-key", "origin", "scopes", "values-yaml", "base"),
		[]surfaceRow{{"block plan --without", "pacto_block_plan.without", plan + " body.without", why},
			{"block publish --without", "", pub + " body.without", whyPub}},
		[]surfaceRow{{"block plan --language", "pacto_block_plan.language", plan + " body.language", why},
			{"block plan --variables", "pacto_block_plan.variables", plan + " body.variables", why + "; the CLI reads the variables from a YAML or JSON file"},
			{"block publish --variables", "", pub + " body.variables", whyPub}},
		[]surfaceRow{{"block publish --language", "", pub + " body.language", whyPub}},
		alike("block test", "", "", why+"; a test checks a block, it creates no service", "language", "variables", "without"),
		alike("block publish", "", "", why+"; pacto_block_publish writes an upgrade's working tree only from the CLI", "upgrade-origin"),
		alike("block test", "", "", why+"; an upgrade writes a working tree, never a block to test", "upgrade-origin"),
		alike("block plan", "", "", "pacto_block_plan and POST /api/block/plan name an adoption's kind and step in body.values {kind, namespace, step}", "kind", "step"),
		alike("block publish", "", "", "the CLI plans the adoption step again before it publishes; pacto_block_publish and POST /api/block/publish take the plan by intent digest, whose kind and step pacto_block_plan already named in body.values", "kind", "step"),
		alike("block plan", "", "", "a local file a person commits: MCP and the dashboard answer the patch as the plan's declarations", "out", "force"),
		// --out saves the plan a command prints as a local file: MCP and the
		// dashboard answer the plan itself
		alike("ci", "", "", planOutWhy, "out"),
		alike("delivery plan", "", "", planOutWhy, "out"),
		alike("delivery undo", "", "", planOutWhy, "out"),
		alike("publish", "", "", planOutWhy, "out"),
		alike("", "", "GET /api/delivery/adoptions", "covered by pacto_block_plan: {kind: adoption} answers one declared object by name with the same step, Stage, open Operation, refusal and revert; the paged list of them is the dashboard's Adoption block", "namespace", "offset", "limit"),
		alike("block plan", "", "", whyOrphan, "orphan"),
		alike("block publish", "", "", whyOrphan, "orphan"),
		alike("block test", "", "", whyOrphan, "orphan"),
		[]surfaceRow{{"", "pacto_block_plan.origin", plan + " body.origin", "the canvas names itself as a change's origin, so an environment it adds denies by default; the CLI draws no canvas"},
			{"", "", pub + " body.origin", whyPub}},
		[]surfaceRow{{"block plan --accept-vulnerability", "pacto_block_plan.accept_vulnerability", plan + " body.acceptVulnerability", whyException},
			{"block publish --accept-vulnerability", "", pub + " body.acceptVulnerability", whyPub}},
		alike("block plan", "", "", whyException, "until", "reason", "withdraw-vulnerability"),
		[]surfaceRow{{"", "pacto_block_plan.intent_digest", "", whyDetail + "; intent_digest answers again the plan the cap cut"}},
		alike("block publish", "", "", whyException, "until", "reason", "withdraw-vulnerability"),
		alike("block test", "", "", whyTestPlan, "accept-vulnerability", "until", "reason", "withdraw-vulnerability"),
	)
}

// whyException is why a vulnerability exception reads as three CLI flags.
const whyException = "the CLI spells the exception as --accept-vulnerability, --until and --reason, and its withdrawal as --withdraw-vulnerability and --reason; MCP and the dashboard take one object {id, until, reason, withdraw}"

// environmentRows map an environment built from an offering: planned and
// published as a block of kind environment-offering, read as a fleet
// entity of kind environment, declared with pacto_edit add_environments.
func environmentRows() []surfaceRow {
	const why = "an environment a service's newest accepted revision declares on an offering that produces a cluster, planned as one Stage-less provision operation; " +
		"values that differ from the declaration are a what-if with no intent digest"
	return []surfaceRow{
		{"block plan environment-offering/<name>", "pacto_block_plan", "POST /api/block/plan", why},
		{"block publish environment-offering/<name>", "pacto_block_publish", "POST /api/block/publish", why},
		{"fleet entity <kind>", "pacto_fleet_entity", "GET /api/fleet/entities/{kind}",
			"kind environment: pacto fleet entity environment <name> and pacto fleet explain environment/<name> answer its declarations, offering, provisioning, join, readiness and services"},
		{"", "pacto_edit", "", whyNoEdit + "; add_environments with offering declares an environment built from an offering and bumps the contract to 2.6"},
	}
}

// whyRunTrust: trusting a publisher for one run is a person's CLI choice;
// MCP and the dashboard judge publishers by the installation's own list
// (TestImportTrustFlagsNotOnMCP).
const whyRunTrust = "a person trusts a publisher for one run from the CLI only: MCP and the dashboard judge with the publishers their installation lists, and an agent never names whom to trust"

// whyRequirePQ: a person narrows a run to post-quantum signatures from the
// CLI; the other surfaces follow the installation's rule.
const whyRequirePQ = "a person narrows one run to ML-DSA signatures from the CLI: MCP and the dashboard judge with the installation's blocks.requirePostQuantum, which a narrower run never loosens"

// whyAcceptUnsigned: accepting an unsigned producer package's digest is a
// person's CLI choice, recorded as their signed acceptance.
const whyAcceptUnsigned = "a person accepts an unsigned producer package's digest once from the CLI and the publish records it as their signed acceptance: an agent never accepts what nobody signed"

// whyTrustFile: a trust list read from the person's machine is a CLI-only,
// offline input; MCP and the dashboard judge with the installation's own.
const whyTrustFile = "a trust list on the person's machine, for use without a cluster: MCP and the dashboard judge with the list their installation advertises, and an agent never names whom to trust"

// acceptRows map the dashboard accept routes and the accept edit of pacto
// block plan and publish (no start): pacto_block_plan.accept, an empty
// field accepting every proposed range.
func acceptRows() []surfaceRow {
	const why = "covered by pacto_block_plan: the dashboard accepts only all proposed ranges, by the service's fleet key: POST /api/fleet/accept plans and POST /api/fleet/accept/execute signs or saves a draft"
	const plan, exec = "POST /api/fleet/accept", "POST /api/fleet/accept/execute"
	const svcWhy = "covered by pacto_block_plan: the name is the service; the dashboard names the service by its fleet key and reads its bundle repository from the revision; over MCP a folder is stdio only"
	return slices.Concat(
		[]surfaceRow{
			{"", "", plan + " body.serviceKey", svcWhy},
			{"", "", exec + " body.serviceKey", svcWhy},
			{"", "", exec + " body.intentDigest", "covered by pacto_block_publish: the plan's answer carries the intent digest in the command"},
			{"", "", exec + " body.mode", "covered by pacto_block_publish: an MCP caller writes a draft; the dashboard signs (mode sign) or saves a draft (mode draft)"},
			{"", "", plan + " body.fromDraft", "person only: MCP callers are agents and never accept a draft; the dashboard names the draft by tag and plans it before it is signed"},
			{"", "", exec + " body.fromDraft", "person only: MCP callers are agents and never accept a draft"},
		},
		alike("block plan", "", "", why, "proposed", "break", "from"),
		alike("block publish", "", "", why, "proposed", "break", "from"),
	)
}

// createServiceRows map creating a service from a golden path: the
// dashboard's Create service routes and pacto_block_plan. The pacto init
// flags a person creates locally with are the init rows (authoringRows).
func createServiceRows() []surfaceRow {
	const why = "an agent plans the same service with kind golden-path and start golden_path; a person creates locally with pacto init <name> --from <ref> and publishes with pacto publish"
	const whyAccept = "covered by pacto_block_plan: the accept route carries out the plan with the inputs it planned"
	const whyCluster = "covered by pacto_block_plan: MCP reviews the caller in the cluster it signed them in against; the dashboard names the cluster of the namespace"
	const whyDraft = "person only: MCP callers are agents and never accept a draft; a person signs a created draft in the dashboard"
	const plan, accept = "POST /api/fleet/services", "POST /api/fleet/services/accept"
	inputs := []string{"path", "name", "owner", "namespace", "repository", "revision", "language", "offerings", "variables", "without"}
	return slices.Concat(
		body("", "", plan, "covered by pacto_block_plan: "+why, inputs...),
		body("", "", accept, whyAccept, inputs...),
		[]surfaceRow{
			{"", "", accept + " body.intentDigest", "covered by pacto_block_plan: " + why},
			{"", "", accept + " body.mode", "covered by pacto_block_plan: " + why + "; dry_run false writes a draft, the dashboard signs (mode sign) or saves a draft (mode draft)"},
			{"", "", plan + " body.intentDigest", "browser only: back from the dashboard's signing login, the plan the login was started for"},
			{"", "", plan + " body.cluster", whyCluster},
			{"", "", accept + " body.cluster", whyCluster},
			{"", "", plan + " body.fromDraft", whyDraft},
			{"", "", accept + " body.fromDraft", whyDraft},
		},
	)
}

// clusterRows map pacto cluster list.
func clusterRows() []surfaceRow {
	return slices.Concat(
		[]surfaceRow{{CLI: "cluster list", MCP: "pacto_fleet_clusters", HTTP: "GET /api/fleet/clusters"}},
		alike("cluster list", "", "", "pacto_fleet_clusters and the dashboard read the hub they run in, from the registry its operator advertises; "+
			"the CLI names the hub, its registry and where its approver signers are published", "context", "registry", "detected", "delivery-namespace"),
		[]surfaceRow{{CLI: "cluster install", HTTP: "GET /api/fleet/clusters/install", Reason: whyInstall}},
		alike("cluster install", "", "GET /api/fleet/clusters/install", whyInstall, "from"),
		alike("cluster install", "", "", "the dashboard hands out the install for the hub it runs in, from its operator's detection; "+
			"the CLI names the hub, its registry and chart and pushes", "context", "registry", "detected", "delivery-namespace", "chart", "chart-version",
			"chart-digest", "push", "digest", "insecure-registry"),
		alike("cluster install", "", "", "the dashboard never sets hub.url: a crafted link could point every new member at another hub", "hub-url"),
	)
}

// exportRows map pacto export helm.
func exportRows() []surfaceRow {
	const why = "the dashboard has no export route; it hands off the command"
	return slices.Concat(
		[]surfaceRow{{CLI: "export helm", MCP: "pacto_export", Reason: why}},
		alike("export helm", "pacto_export", "", why, "context", "cluster", "allow-partial", "name", "version", "pacto-namespace"),
		alike("export helm", "", "", "pacto_export reads the members the server's own member list names (--fleet with a hub detection)",
			"registry", "detected", "delivery-namespace"),
		[]surfaceRow{{MCP: "pacto_export.format", Reason: "the CLI names the format with its subcommand"}},
		alike("export helm", "", "", "pacto_export writes no file and pushes nothing: a person writes, pushes and signs the chart", "output", "push", "sign-key", "issuer"),
	)
}

// whyInstall is why pacto cluster install has no MCP tool.
const whyInstall = "person only: a person installs members; an agent reads candidates with pacto_fleet_clusters"

// excludedFromSurfaces are the commands no other surface mirrors, each with
// the reason. Every other command has rows in surfaceRows, so a new command
// forces a choice: map it, or add it here with a reason.
var excludedFromSurfaces = map[string]string{
	"bootstrap":                "runs a signed recipe's commands on this machine, which only a person confirms at a terminal; an agent writes the plan with --plan and hands it over",
	"block starter":            "the operator's own install-time Job, signed with the installation key; people and agents copy a catalog with pacto block plan --start catalog, which every surface maps",
	"agent":                    "a long-running host daemon that reports what runs on its node; the other surfaces read what it reports",
	"delivery targets publish": "signs with a local key and pushes a target snapshot, a pipeline step the other surfaces never take",
	"cluster approve":          "a person's signed decision; agents never approve (#452)",
	"cluster remove":           "a person's signed decision; agents never approve (#452)",
	"cluster map-groups":       "a person's signed decision; agents never approve (#452)",
	"ci scan":                  "a scheduled pipeline step that runs scanners on PATH and signs what it attaches with the CI identity; agents read the result through the fleet",
	"ci comment":               "renders a pacto ci plan JSON as the pull request comment inside a CI run; an agent reads the same plan JSON pacto ci --output-format json writes",
	"dashboard":                "starts the dashboard server, which is itself the surface the routes belong to",
	"sandbox":                  "serves a local registry holding the starter catalog on this machine until it stops, a person's trial run; the other surfaces plan against the registry it serves",
	"diff":                     "compares two contracts in a pipeline without the fleet; MCP and the dashboard compare revisions with their consumers (pacto_impact, GET /api/fleet/impact)",
	"doc":                      "renders a contract's documentation to a file or a local site, a build step with no fleet to read",
	"evidence keygen":          "creates key material, which belongs at a shell prompt",
	"key generate":             "creates key material, which belongs at a shell prompt",
	"evidence provisioned":     "an adapter's scripted step that writes provisioning evidence to sign",
	"evidence send":            "signs with a local key and sends evidence, which belongs at a shell prompt",
	"evidence serve":           "starts the long-running Evidence Server",
	"evidence sign":            "signs with a local key, which belongs at a shell prompt",
	"evidence verify":          "verifies a signed evidence file on disk",
	"fleet publish-inferred":   "writes signed inferred contracts as the installation's publisher; agents and HTTP servers never publish",
	"export backstage":         "writes a catalog file for a repository; the dashboard serves the same entities at GET /api/backstage/entities outside the OpenAPI document",
	"generate":                 "runs a code generation plugin over a local contract, a build step",
	"graph":                    "resolves the dependency tree of a bundle path or ref outside any fleet; the fleet's tree is pacto fleet graph, which pacto_fleet_graph and GET /api/fleet/services/{name}/graph mirror",
	"lock":                     "writes pacto.lock next to a local contract, a build step",
	"login":                    "stores registry credentials on this machine",
	"logout":                   "removes registry credentials from this machine",
	"mcp":                      "starts the MCP server, which is itself the surface the tools belong to",
	"otel observe":             "a long-running collector of OpenTelemetry traces",
	"pack":                     "builds a bundle archive from a local folder, a build step",
	"pull":                     "downloads a bundle to a local folder",
	"push":                     "writes a bundle to a registry, a pipeline step the other surfaces never take",
	"run":                      "wraps a local process and lives as long as it does",
	"stats publish":            "writes unsigned run records to a registry, a pipeline step the other surfaces never take",
	"update":                   "replaces the running binary",
	"version":                  "reports the running binary's own version",
}

// excludedRoutes are the dashboard operations no CLI command or MCP tool
// mirrors, each with the reason.
const whyOfflineRoute = "browser only: answered only by the offline static export pacto doc --format html builds for one bundle; a live dashboard serves /api/fleet/*, which the rows map"

var excludedRoutes = map[string]string{
	"POST /api/fleet/clusters/{uid}/approval": "person only: the dashboard signs a member's join as the person its login names, as pacto cluster approve does; agents never approve (#452)",
	"GET /api/diff":                               whyOfflineRoute,
	"GET /api/graph":                              whyOfflineRoute,
	"GET /api/services":                           whyOfflineRoute,
	"GET /api/services/{name}":                    whyOfflineRoute,
	"GET /api/services/{name}/dependents":         whyOfflineRoute,
	"GET /api/services/{name}/refs":               whyOfflineRoute,
	"GET /api/services/{name}/sources":            whyOfflineRoute,
	"GET /api/services/{name}/versions":           whyOfflineRoute,
	"GET /api/services/{name}/versions/{version}": whyOfflineRoute,
	"GET /api/me":                                 whyReaderScope,
	"GET /api/fleet/feed":                         "covered by pacto_delivery_history: the 24-hour change feed the dashboard keeps in memory for its own pages; the CLI (pacto delivery history) and MCP (pacto_delivery_history) read the promotions and approvals it merges",
	"GET /api/delivery/inflight":                  "covered by pacto_delivery_environments: Home's Now strip, a count over what the CLI (pacto delivery environments, pacto delivery inbox) and MCP (pacto_delivery_environments, pacto_delivery_inbox) list in full",
	"GET /api/fleet/federation":                   "covered by pacto_fleet_status: what a parent installation reads from this one with its fleet-read token, answered to agents as the parent's installations",
	"GET /api/field-rules":                        "browser only: the bounds a form states as native hints (a name's shape, a reason's length, an exception's last day) and the label a source schema gives each field; the CLI and MCP get every verdict from the same rules in the plan",
	"GET /api/refusal-words":                      "covered by pacto_block_plan: every refusal a plan answers names its code, and the pacto://refusals resource serves the same cause and step a person reads; the CLI prints each refusal's own message and next step",
	"GET /api/session":                            "browser only: the sign-in state and CSRF token of the dashboard's own pages; the CLI and MCP authenticate on every call",
	"GET /api/sources":                            "covered by pacto_fleet_status: the dashboard's Data sources page; the CLI and MCP report each source's status in every fleet answer",
	"GET /api/live/stream":                        "browser only: tells the dashboard in a browser when the published snapshot changed so it rereads; the CLI and MCP build a fresh snapshot, with its asOf, on every call",
	"POST /api/refresh":                           "browser only: rebuilds the dashboard's long-lived snapshot; the CLI and MCP build a fresh snapshot on every call",
}

// ownFlags are the flags of c the mapping covers: its non-inherited flags
// except help and the fleet source flags every fleet command shares.
func ownFlags(c *cobra.Command) []string {
	shared := pflag.NewFlagSet("shared", pflag.ContinueOnError)
	addFleetSourceFlags(shared)
	var out []string
	c.NonInheritedFlags().VisitAll(func(f *pflag.Flag) {
		// a hidden flag is an alias of a listed one (R8-33: --configuration of --restore-configuration), as a deprecated
		// MCP alias is skipped below
		// a flag a merged command folded in is that command's parameter,
		// mapped under its old path (tasks.Merges)
		if len(f.Annotations[mergedFlagAnnotation]) > 0 {
			return
		}
		if sf := shared.Lookup(f.Name); f.Name != "help" && (!f.Hidden || !strings.HasPrefix(f.Usage, "an alias of ")) && (sf == nil || sf.Usage != f.Usage) {
			out = append(out, f.Name)
		}
	})
	return out
}

// commandTree is every runnable command path of the tree (a command with no
// subcommand) plus every parent with flags of its own, such as delivery.
func commandTree(root *cobra.Command) map[string]*cobra.Command {
	out := map[string]*cobra.Command{}
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		if c != root && (!c.HasSubCommands() || len(ownFlags(c)) > 0) {
			out[strings.TrimPrefix(c.CommandPath(), "pacto ")] = c
		}
		for _, k := range c.Commands() {
			if k.Name() != "help" {
				walk(k)
			}
		}
	}
	walk(root)
	return out
}

// rowCommand is the command path a CLI cell names: the words before its
// first flag or argument.
func rowCommand(cell string) string {
	if i := strings.IndexAny(cell, "-<["); i > 0 {
		return strings.TrimSpace(cell[:i])
	}
	return cell
}

// rowOperation is the dashboard operation an HTTP cell names.
func rowOperation(cell string) string {
	op, _, _ := strings.Cut(cell, "?")
	op, _, _ = strings.Cut(op, " body.")
	return op
}

// mappedBy is the set of what rows name, keyed by f.
func mappedBy(rows []surfaceRow, f func(surfaceRow) string) map[string]bool {
	out := map[string]bool{}
	for _, r := range rows {
		if k := f(r); k != "" {
			out[k] = true
		}
	}
	return out
}

// surfaces is what the three surfaces expose at HEAD.
type surfaces struct {
	cli, mcp, http map[string]bool
	commands       map[string]string // command path -> Use
}

func collectSurfaces(t *testing.T) surfaces {
	t.Helper()
	s := surfaces{cli: map[string]bool{}, commands: map[string]string{}}
	root := newRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"}, defaultDeps())
	for path, cmd := range commandTree(root) {
		if _, ok := excludedFromSurfaces[path]; ok {
			continue
		}
		s.commands[path] = cmd.Use
		for _, f := range ownFlags(cmd) {
			s.cli[path+" --"+f] = true
		}
	}
	s.mcp, s.http = mcpNames(t), httpNames(t)
	return s
}

// surfaceMCPServer is a composed fleet, delivery and block server that may
// write, with every contract tool.
func surfaceMCPServer(t *testing.T) *mcpsdk.Server {
	t.Helper()
	q := fleet.NewQuery(&fleet.FleetSnapshot{})
	svc := app.NewService(nil, nil)
	blocks := mcpBlocks(newMCPCommand(svc, "v", defaultDeps()), svc, defaultDeps(), nil)
	// The drafts tools an HTTP server that stores drafts serves; opening the
	// store dials nothing.
	blocks.Pending, _ = draftstore.Open("reg.invalid/acme", nil, nil)
	server, err := pactomcp.New("v", mcpAuthoring(newMCPCommand(svc, "v", defaultDeps()), svc), pactomcp.Modes{
		Fleet: &pactomcp.FleetMode{Live: true, Src: func(context.Context) (*fleet.Query, error) { return q, nil }, Opts: pactomcp.FleetOptions{Impact: signedInImpact(t, defaultDeps()),
			Stats:    mcpStatsProvider(newMCPCommand(svc, "v", defaultDeps()), svc, true, nil),
			Audit:    &auditlog.Reader{},
			Clusters: func(context.Context) (delivery.ClusterJoinList, error) { return delivery.ClusterJoinList{}, nil },
			Export:   mcpExport(svc, defaultDeps(), "stdio", nil)}},
		Delivery: &pactomcp.DeliveryMode{Writes: true, Reads: func(context.Context, string, url.Values) (json.RawMessage, error) { return nil, nil }, Refs: &app.Delivery{}},
		Blocks:   blocks,
	})
	expect(t, err == nil, "server: %v", err)
	return server
}

// mcpNames are "<tool>.<argument>", or the tool's name when it takes none,
// for every tool of a composed fleet, delivery and block server that may
// write, with every contract tool.
func mcpNames(t *testing.T) map[string]bool {
	t.Helper()
	server := surfaceMCPServer(t)
	res, err := sessionOn(t, server).ListTools(context.Background(), nil)
	expect(t, err == nil, "tools: %v", err)
	out := map[string]bool{}
	// The change topics register on a live server only.
	resources, err := sessionOn(t, server).ListResources(context.Background(), nil)
	expect(t, err == nil, "resources: %v", err)
	for _, r := range resources.Resources {
		if strings.HasPrefix(r.URI, "pacto://changes/") || strings.HasPrefix(r.URI, "pacto://flows/") || r.URI == "pacto://agent-context" {
			out["resource "+r.URI] = true
		}
	}
	templates, err := sessionOn(t, server).ListResourceTemplates(context.Background(), nil)
	expect(t, err == nil, "templates: %v", err)
	for _, r := range templates.ResourceTemplates {
		out["resource "+r.URITemplate] = true
	}
	prompts, err := sessionOn(t, server).ListPrompts(context.Background(), nil)
	expect(t, err == nil, "prompts: %v", err)
	for _, p := range prompts.Prompts {
		out["prompt "+p.Name] = true
	}
	for _, tool := range res.Tools {
		if strings.HasPrefix(tool.Description, "Deprecated alias of ") || pactomcp.IsStub(tool) {
			continue // the tool it aliases has the rows; a stub is another server's tool
		}
		// a tool another folded into lists, by tool, the arguments each
		// answers: a merged tool's arguments are mapped under its old name
		// for the one release it lives (tasks.Merges), as a merged command's
		// flags are (ownFlags)
		var byTool map[string][]string
		raw, _ := json.Marshal(tool.Meta["pacto/merged"]) // internal/mcp mergedKey
		_ = json.Unmarshal(raw, &byTool)
		if byTool == nil {
			props, _ := tool.InputSchema.(map[string]any)["properties"].(map[string]any)
			byTool = map[string][]string{tool.Name: slices.Collect(maps.Keys(props))}
		}
		for name, props := range byTool {
			if len(props) == 0 {
				out[name] = true
			}
			for _, p := range props {
				out[name+"."+p] = true
			}
		}
	}
	return out
}

// openAPIOp is the part of a dashboard operation the mapping reads.
type openAPIOp struct {
	Parameters []struct {
		Name string `json:"name"`
		In   string `json:"in"`
	} `json:"parameters"`
	RequestBody struct {
		Content map[string]struct {
			Schema struct {
				Ref string `json:"$ref"`
			} `json:"schema"`
		} `json:"content"`
	} `json:"requestBody"`
}

// httpNames are "<METHOD> <path>?<param>" for every query and path parameter
// and "<METHOD> <path> body.<property>" for every request-body property of
// every dashboard operation under /api/ that excludedRoutes does not name, or
// the operation when it takes none.
func httpNames(t *testing.T) map[string]bool {
	t.Helper()
	doc := openAPIDoc(t)
	out := map[string]bool{}
	for path, ops := range doc.Paths {
		for method, op := range ops {
			at := strings.ToUpper(method) + " " + path
			if _, ok := excludedRoutes[at]; ok || !strings.HasPrefix(path, "/api/") {
				continue
			}
			names := []string{}
			for _, p := range op.Parameters {
				if p.In == "query" || p.In == "path" {
					names = append(names, at+"?"+p.Name)
				}
			}
			for _, c := range op.RequestBody.Content {
				for prop := range doc.Components.Schemas[strings.TrimPrefix(c.Schema.Ref, "#/components/schemas/")].Properties {
					if prop != "$schema" {
						names = append(names, at+" body."+prop)
					}
				}
			}
			if len(names) == 0 {
				names = []string{at}
			}
			for _, n := range names {
				out[n] = true
			}
		}
	}
	return out
}

// openAPIDocument is the part of the dashboard's OpenAPI document the mapping reads.
type openAPIDocument struct {
	Paths      map[string]map[string]openAPIOp `json:"paths"`
	Components struct {
		Schemas map[string]struct {
			Properties map[string]any `json:"properties"`
		} `json:"schemas"`
	} `json:"components"`
}

func openAPIDoc(t *testing.T) openAPIDocument {
	t.Helper()
	raw, err := dashboard.ExportOpenAPI()
	expect(t, err == nil, "openapi: %v", err)
	var doc openAPIDocument
	expect(t, json.Unmarshal(raw, &doc) == nil, "openapi json")
	return doc
}

// apiOperations are "<METHOD> <path>" for every dashboard operation under /api/.
func apiOperations(t *testing.T) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	for path, ops := range openAPIDoc(t).Paths {
		for method := range ops {
			if strings.HasPrefix(path, "/api/") {
				out[strings.ToUpper(method)+" "+path] = true
			}
		}
	}
	return out
}

// unclassified lists every name of all that rows do not name and excluded
// does not list, sorted.
func unclassified(all map[string]bool, mapped map[string]bool, excluded map[string]string) []string {
	var out []string
	for n := range all {
		if _, ok := excluded[n]; !ok && !mapped[n] {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out
}

// TestEveryCommandIsEitherMappedOrExcluded: every command of the tree has rows
// in surfaceRows or a reason in excludedFromSurfaces, so a new command is
// mirrored on MCP and the dashboard or excluded on the record.
func TestEveryCommandIsEitherMappedOrExcluded(t *testing.T) {
	root := newRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"}, defaultDeps())
	all := map[string]bool{}
	for path := range commandTree(root) {
		all[path] = true
	}
	mapped := mappedBy(surfaceRows, func(r surfaceRow) string { return rowCommand(r.CLI) })
	for _, path := range unclassified(all, mapped, excludedFromSurfaces) {
		t.Errorf("pacto %s is in no row of surfaceRows and not in excludedFromSurfaces", path)
	}
	// The check itself: a new command is a named failure.
	all["throwaway"] = true
	expect(t, slices.Contains(unclassified(all, mapped, excludedFromSurfaces), "throwaway"), "a new command goes unnoticed")
}

// TestEveryRouteIsEitherMappedOrExcluded: every /api/ operation of the
// dashboard has rows in surfaceRows or a reason in excludedRoutes.
func TestEveryRouteIsEitherMappedOrExcluded(t *testing.T) {
	all := apiOperations(t)
	mapped := mappedBy(surfaceRows, func(r surfaceRow) string { return rowOperation(r.HTTP) })
	for _, op := range unclassified(all, mapped, excludedRoutes) {
		t.Errorf("%s is in no row of surfaceRows and not in excludedRoutes", op)
	}
	all["GET /api/throwaway"] = true
	expect(t, slices.Contains(unclassified(all, mapped, excludedRoutes), "GET /api/throwaway"), "a new route goes unnoticed")
}

// TestNoStaleSurfaceExclusion: an exclusion names a command or route that
// exists, has a reason and has no rows, since a row would make it a false claim.
func TestNoStaleSurfaceExclusion(t *testing.T) {
	root := newRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"}, defaultDeps())
	commands := commandTree(root)
	cmdRows := mappedBy(surfaceRows, func(r surfaceRow) string { return rowCommand(r.CLI) })
	for path, reason := range excludedFromSurfaces {
		_, ok := commands[path]
		expect(t, ok, "excludedFromSurfaces names %q, which is no command", path)
		expect(t, !cmdRows[path], "excludedFromSurfaces names %q, which has rows", path)
		expect(t, reason != "", "the exclusion of %q has no reason", path)
	}
	ops := apiOperations(t)
	opRows := mappedBy(surfaceRows, func(r surfaceRow) string { return rowOperation(r.HTTP) })
	for op, reason := range excludedRoutes {
		expect(t, ops[op], "excludedRoutes names %q, which is no operation", op)
		expect(t, !opRows[op], "excludedRoutes names %q, which has rows", op)
		expect(t, reason != "", "the exclusion of %q has no reason", op)
	}
}

// exists says whether a row's cell names something the surface has: a
// collected name, or for a CLI cell a command or one of its arguments, for an
// MCP cell a tool and for an HTTP cell an operation.
func (s surfaces) exists(kind, cell string) bool {
	switch kind {
	case "CLI":
		if s.cli[cell] {
			return true
		}
		if path, ok := blockKindCell(cell); ok {
			return strings.Contains(s.commands[path], "<kind>[/<name>]")
		}
		path, arg, _ := strings.Cut(cell, " <")
		if arg != "" {
			return strings.Contains(s.commands[path], "<"+arg)
		}
		path, arg, _ = strings.Cut(cell, " [")
		if arg != "" {
			return strings.Contains(s.commands[path], "["+arg)
		}
		_, ok := s.commands[cell]
		return ok
	case "MCP":
		return s.mcp[cell] || hasPrefixKey(s.mcp, cell+".")
	default:
		return s.http[cell] || hasPrefixKey(s.http, cell+"?") || hasPrefixKey(s.http, cell+" body.")
	}
}

// blockKindCell splits a CLI cell that names one registered block kind,
// such as "block plan environment-offering/<name>", into its command path.
func blockKindCell(cell string) (path string, ok bool) {
	i := strings.LastIndex(cell, " ")
	kind, name, found := strings.Cut(cell[i+1:], "/")
	if i < 0 || !found || name != "<name>" {
		return "", false
	}
	return cell[:i], slices.ContainsFunc(block.Kinds(), func(s block.KindSpec) bool { return string(s.Kind) == kind })
}

func hasPrefixKey(m map[string]bool, prefix string) bool {
	for k := range m {
		if strings.HasPrefix(k, prefix) {
			return true
		}
	}
	return false
}

// mappingProblems lists, by surface, every collected name no row or more than
// one row maps, every cell that names nothing and every empty cell without a
// reason.
func mappingProblems(s surfaces, rows []surfaceRow) []string {
	seen := map[string]int{}
	var problems []string
	for _, r := range rows {
		for kind, cell := range map[string]string{"CLI": r.CLI, "MCP": r.MCP, "HTTP": r.HTTP} {
			switch {
			case cell == "" && r.Reason == "":
				problems = append(problems, kind+": the row "+r.CLI+"|"+r.MCP+"|"+r.HTTP+" has an empty cell and no reason")
			case cell != "" && !s.exists(kind, cell):
				problems = append(problems, kind+": "+cell+" names nothing at HEAD")
			case cell != "":
				seen[kind+" "+cell]++
			}
		}
	}
	for kind, names := range map[string]map[string]bool{"CLI": s.cli, "MCP": s.mcp, "HTTP": s.http} {
		for n := range names {
			switch seen[kind+" "+n] {
			case 0:
				problems = append(problems, kind+": "+n+" is in no row")
			case 1:
			default:
				problems = append(problems, kind+": "+n+" is in more than one row")
			}
		}
	}
	slices.Sort(problems)
	return problems
}

// filterSurfaces name, for each fleet filter, the surfaces whose rows reach
// its fields.
var filterSurfaces = []struct {
	filter  any
	markers []string
}{
	{fleet.EntityFilter{}, []string{"fleet entities", "pacto_fleet_entities.", "/api/fleet/entities?"}},
	{fleet.AttentionFilter{}, []string{"fleet attention", "pacto_fleet_attention.", "/api/fleet/attention?"}},
	{fleet.NeighborhoodQuery{}, []string{"fleet neighborhood", "pacto_fleet_neighborhood.", "/api/fleet/neighborhood?"}},
	{fleet.MapQuery{}, []string{"fleet map", "pacto_fleet_map.", "/api/fleet/map?"}},
	{fleet.MapNodesQuery{}, []string{"fleet map", "pacto_fleet_map.", "/api/fleet/map/nodes?"}},
	{fleet.MapFocusQuery{}, []string{"fleet map", "pacto_fleet_map.", "/api/fleet/map/focus?"}},
}

// planOutWhy is why --out, which saves a plan to a local file, has no MCP
// or dashboard twin.
const planOutWhy = "a local file: MCP and the dashboard answer the plan itself"

// unexposedFields are the filter fields no surface takes as a parameter,
// each with why.
var unexposedFields = map[string]string{
	"MapQuery.EnvironmentOrder":  "the dashboard orders environments by the Stages the signed-in person may read; the CLI and MCP list them by name and say so",
	"MapQuery.OrderWhy":          "why the environments read by name, which the dashboard reads from the Stages and the CLI and MCP leave to the default",
	"MapFocusQuery.PerColumn":    "a focus column shows 9 services at most on every surface (decision D6); only the Go API asks fewer",
	"EntityFilter.Installations": "each host reads its own installation (--detected on the CLI, the detection the dashboard and MCP server were started with); no caller names one",
	"EntityFilter.Audience":      "the dashboard resolves it from viewScope and teams (whyReaderScope); the CLI and MCP narrow with owner-key",
	"AttentionFilter.Audience":   "the dashboard resolves it from scope and teams (whyReaderScope); the CLI and MCP narrow with owner-key",
	"MapQuery.Audience":          "the dashboard resolves it from scope and teams (whyReaderScope); the CLI and MCP draw the fleet",
	"MapNodesQuery.Audience":     "the dashboard resolves it from scope and teams (whyReaderScope); the CLI and MCP read the fleet's map a page at a time",
}

// unreachableFields lists every filter field no row of its surfaces names.
func unreachableFields(rows []surfaceRow) []string {
	var out []string
	for _, f := range filterSurfaces {
		reached := map[string]bool{}
		for _, r := range rows {
			for _, cell := range []string{r.CLI, r.MCP, r.HTTP} {
				if slices.ContainsFunc(f.markers, func(m string) bool { return strings.Contains(cell, m) }) {
					reached[paramKey(cell)] = true
				}
			}
		}
		typ := reflect.TypeOf(f.filter)
		for i := range typ.NumField() {
			name := strings.ToLower(typ.Field(i).Name)
			_, why := unexposedFields[typ.Name()+"."+typ.Field(i).Name]
			if !why && !reached[name] && !reached[strings.TrimSuffix(name, "s")] {
				out = append(out, typ.Name()+"."+typ.Field(i).Name)
			}
		}
	}
	return out
}

// paramKey is a cell's parameter, lower-case without separators.
func paramKey(cell string) string {
	i := strings.LastIndexAny(cell, "?.<[-")
	p := strings.Trim(cell[i+1:], "<>[]. -")
	if strings.Contains(cell, " --") {
		p = cell[strings.Index(cell, " --")+3:]
	}
	return strings.NewReplacer("-", "", "_", "").Replace(strings.ToLower(p))
}

// TestSurfaceParameterMapping: every CLI flag, MCP argument and dashboard
// parameter of the fleet, delivery, impact and contract surfaces is in
// exactly one row of surfaceRows, every row names what exists and every fleet
// filter field is reachable from a row.
func TestSurfaceParameterMapping(t *testing.T) {
	s := collectSurfaces(t)
	for _, p := range mappingProblems(s, surfaceRows) {
		t.Error(p)
	}
	for _, f := range unreachableFields(surfaceRows) {
		t.Errorf("%s is reachable from no row", f)
	}
	// The check itself: one row less is a named failure.
	dropped := slices.DeleteFunc(slices.Clone(surfaceRows), func(r surfaceRow) bool { return r.MCP == "pacto_fleet_entities.owner_key" })
	expect(t, slices.Contains(mappingProblems(s, dropped), "MCP: pacto_fleet_entities.owner_key is in no row"), "a dropped row goes unnoticed")
	expect(t, s.exists("CLI", "block plan environment-offering/<name>") && !s.exists("CLI", "block plan nope/<name>") && !s.exists("CLI", "fleet get environment-offering/<name>"),
		"a cell that names a block kind is checked against the registered kinds and the command's <kind>")
}

// agentPathRe is how a dashboard capability with no MCP cell says why: a
// step only a person takes, one that exists only in a browser, or the tool
// that answers it for an agent.
var agentPathRe = regexp.MustCompile(`^(person only: |browser only: |covered by (pacto_[a-z_]+|prompt [a-z_]+): )`)

// agentPathProblems lists every dashboard capability (a row with an HTTP cell
// and no MCP cell, or an excluded route) whose reason is not one of
// agentPathRe's, or whose covering tool is not registered.
func agentPathProblems(rows []surfaceRow, excluded map[string]string, tools map[string]bool) []string {
	var problems []string
	check := func(what, reason string) {
		m := agentPathRe.FindStringSubmatch(reason)
		switch {
		case m == nil:
			problems = append(problems, what+": no agent path and no person only, browser only or covered by reason: "+reason)
		case m[2] != "" && !tools[m[2]] && !hasPrefixKey(tools, m[2]+"."):
			problems = append(problems, what+": covered by "+m[2]+", which no server registers")
		}
	}
	for _, r := range rows {
		if r.HTTP != "" && r.MCP == "" {
			check(r.HTTP, r.Reason)
		}
	}
	for op, reason := range excluded {
		check(op, reason)
	}
	slices.Sort(problems)
	return problems
}

// TestEveryDashboardCapabilityHasAnAgentPath: what a person does in the
// dashboard an agent does over MCP, or the row says why not: a step only a
// person takes, one only a browser has, or the tool that covers it.
func TestEveryDashboardCapabilityHasAnAgentPath(t *testing.T) {
	tools := mcpNames(t)
	for _, p := range agentPathProblems(surfaceRows, excludedRoutes, tools) {
		t.Error(p)
	}
	bad := []surfaceRow{{HTTP: "GET /api/x", Reason: "the dashboard only"}, {HTTP: "GET /api/y", Reason: "covered by pacto_nothing: x"},
		{HTTP: "GET /api/z", MCP: "pacto_fleet_get", Reason: "anything"}}
	expect(t, len(agentPathProblems(bad, map[string]string{"GET /api/w": "browser only: x"}, tools)) == 2, "a capability with no agent path goes unnoticed")
}

// TestFleetToolsDocListsSurfaceRows: the "One question, three surfaces" table
// in docs/mcp-reference.md names every MCP tool and dashboard route a row of
// surfaceRows names, so the hand-written table follows the harness.
func TestFleetToolsDocListsSurfaceRows(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "docs", "mcp-reference.md"))
	expect(t, err == nil, "read: %v", err)
	_, table, ok := strings.Cut(string(raw), "## One question, three surfaces")
	expect(t, ok, "docs/mcp-reference.md has no One question, three surfaces section")
	table, _, _ = strings.Cut(table, "\n## ")
	for _, r := range surfaceRows {
		tool, _, _ := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(r.MCP, "resource "), "prompt "), ".")
		route, _, _ := strings.Cut(r.HTTP, "?")
		route, _, _ = strings.Cut(route, " body.")
		for _, name := range []string{tool, route} {
			if m := mergedTool(name); m != "" {
				name = m // a merged tool is named by its new call, such as `pacto_fleet_get {entity: true}`
			}
			if name != "" && !strings.Contains(table, "`"+name+"`") && (!strings.HasPrefix(name, "pacto_") || !strings.Contains(table, "`"+name+" {")) {
				t.Errorf("the surfaces table in docs/mcp-reference.md does not name `%s`", name)
			}
		}
	}
}

// TestUsageErrorsEmitOneJSONDocument: a failure cobra reports before RunE
// (a wrong argument count, an unknown flag before --output-format) still
// answers one exit document under --output-format json.
func TestUsageErrorsEmitOneJSONDocument(t *testing.T) {
	statsOff(t)
	ciEnvOff(t)
	for _, args := range [][]string{
		{"ci", "a", "b", "--output-format", "json"},
		{"ci", "--registy", "x", "--output-format", "json"},
		{"ci", "--registy", "x", "--output-format=json"},
	} {
		out, _, err := runRoot(t, defaultDeps(), nil, args...)
		exit, _ := decode(t, out)["exit"].(map[string]any)
		if err == nil || exit["code"] != 1.0 || exit["reason"] != err.Error() {
			t.Errorf("%v: err %v, stdout %q", args, err, out)
		}
	}
	t.Setenv("PACTO_OUTPUT_FORMAT", "json")
	if out, _, _ := runRoot(t, defaultDeps(), nil, "ci", "a", "b"); decode(t, out)["exit"] == nil {
		t.Errorf("PACTO_OUTPUT_FORMAT=json: stdout %q", out)
	}
	t.Setenv("PACTO_OUTPUT_FORMAT", "")
	if out, _, err := runRoot(t, defaultDeps(), nil, "ci", "a", "b"); err == nil || out != "" {
		t.Errorf("text: err %v, stdout %q", err, out)
	}
}

// jsonRuns are the arguments TestEverySurfaceCommandEmitsOneJSONDocument runs
// each mapped command with, offline: most of them fail (no cluster, no
// registry), which is the case under test. A mapped command without an entry
// fails the test, so the table is deny-by-default too, and an entry naming no
// command fails it as well.
var jsonRuns = map[string][]string{
	"fleet audit":             {"--oci", "oci://127.0.0.1:1/acme/x"},
	"fleet audit verify":      {"/nonexistent/audit.ndjson"},
	"block check":             {"does-not-exist"},
	"block get":               {"oci://127.0.0.1:1/acme/x:1.0.0"},
	"block list":              {},
	"block drafts":            {"--registry", "127.0.0.1:1/acme"},
	"fleet cost":              {},
	"block plan":              {"service", "--start", "external:stripe"},
	"block publish":           {"service", "--start", "external:stripe"},
	"block preview":           {"--discard", "oci://127.0.0.1:1/acme/x:1.0.0"},
	"block test":              {"oci://127.0.0.1:1/acme/x:1.0.0"},
	"ci":                      {"."},
	"ci init":                 {"--dry-run", "--platform", "github", "/nonexistent/repository"},
	"cluster list":            {"--registry", "127.0.0.1:1/acme/pacto-targets"},
	"export helm":             {"--push", "oci://127.0.0.1:1/acme/charts"},
	"cluster install":         {"--from", "argocd", "--registry", "127.0.0.1:1/acme/pacto-targets"},
	"delivery approve":        {"-n", "prod", "held"},
	"delivery autonomy":       {},
	"delivery blame":          {"--stage", "prod"},
	"delivery caller":         {},
	"delivery cancel":         {"-n", "prod", "op"},
	"delivery candidates":     {"--stage", "prod"},
	"delivery describe":       {"promote"},
	"delivery environments":   {},
	"delivery explain":        {"-n", "prod", "op"},
	"delivery get":            {"-n", "prod", "op"},
	"delivery history":        {"--stage", "prod"},
	"delivery inbox":          {},
	"delivery ladder confirm": {"--proposal", "sha256:00"},
	"delivery lifecycle":      {"--service", "payments"},
	"delivery plan":           {"--stage", "prod", "--type", "promote", "--to", "1.0.0"},
	"delivery propose":        {"--stage", "prod", "--type", "promote", "--to", "1.0.0"},
	"delivery published":      {},
	"delivery record get":     {"--stage", "prod", "rec"},
	"delivery record verify":  {"--stage", "prod"},
	"delivery refusals":       {},
	"delivery status":         {"--service", "payments"},
	"delivery steps":          {"--service", "payments"},
	"delivery trust":          {},
	"delivery types":          {},
	"delivery undo":           {"-n", "prod", "op"},
	"evidence usage":          {"--contract", "does-not-exist"},
	"explain":                 {"does-not-exist"},
	"fleet attention":         {},
	"fleet entities":          {},
	"fleet repositories":      {},
	"fleet entity":            {"service", "payments"},
	"fleet explain":           {"payments"},
	"fleet get":               {"payments"},
	"fleet graph":             {"payments"},
	"fleet map":               {},
	"fleet neighborhood":      {"payments"},
	"fleet offerings":         {"--inferred"},
	"fleet overview":          {},
	"fleet providers":         {},
	"fleet reconcile":         {"--traces", "does-not-exist.json"},
	"fleet search":            {},
	"fleet snapshot":          {},
	"fleet status":            {},
	"fleet facts":             {},
	"fleet versions":          {"payments"},
	"fleet affected":          {"CVE-2026-0001"},
	"impact":                  {"does-not-exist", "does-not-exist-either"},
	"init":                    {"--plan", "."},
	"migrate":                 {"--dry-run", "does-not-exist"},
	"publish":                 {"does-not-exist"},
	"skills":                  {},
	"mcp config":              {},
	"stats":                   {"--registry", "127.0.0.1:1/acme/pacto-stats"},
	"validate":                {"does-not-exist"},
}

// TestEverySurfaceCommandEmitsOneJSONDocument: every mapped command answers
// --output-format json with exactly one JSON document whatever its exit, and a
// failed one carries its exit code and reason, so an agent never parses prose.
func TestEverySurfaceCommandEmitsOneJSONDocument(t *testing.T) {
	statsOff(t)
	ciEnvOff(t)
	t.Setenv("KUBECONFIG", filepath.Join(t.TempDir(), "none"))
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Chdir(t.TempDir())
	kube := noKube(t)
	t.Cleanup(func() {
		if *kube != 0 {
			t.Errorf("the runs built %d kubeconfig clients", *kube)
		}
	})
	root := newRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"}, defaultDeps())
	tree := commandTree(root)
	for path := range jsonRuns {
		if _, ok := tree[path]; !ok {
			t.Errorf("jsonRuns names pacto %s, which is no command", path)
		}
	}
	for path, cmd := range tree {
		if _, excluded := excludedFromSurfaces[path]; excluded || !cmd.Runnable() {
			continue
		}
		args, ok := jsonRuns[path]
		if !ok {
			t.Errorf("pacto %s is mapped but has no jsonRuns entry", path)
			continue
		}
		t.Run(path, func(t *testing.T) {
			out, stderr, err := runRoot(t, defaultDeps(), nil, slices.Concat(strings.Fields(path), args, []string{"--output-format", "json"})...)
			dec := json.NewDecoder(strings.NewReader(out))
			var doc any
			if derr := dec.Decode(&doc); derr != nil {
				t.Fatalf("stdout is no JSON document (%v): %q (err %v, stderr %q)", derr, out, err, stderr)
			}
			if derr := dec.Decode(&doc); derr != io.EOF {
				t.Fatalf("stdout holds more than one JSON document: %q", out)
			}
			if obj, _ := doc.(map[string]any); err != nil && obj["exit"] == nil {
				t.Errorf("failed (%v) but the document carries no exit: %q", err, out)
			}
		})
	}
}

// viewEntry is the part of an entry of the dashboard's view inventory
// (pkg/dashboard/frontend/views.yaml) the surface checks read.
type viewEntry struct {
	ID       string   `yaml:"id"`
	Decision string   `yaml:"decision"`
	Aka      []string `yaml:"aka"`
	CLI      string   `yaml:"cli"`
	MCP      string   `yaml:"mcp"`
}

func viewEntries(t *testing.T) []viewEntry {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "pkg", "dashboard", "frontend", "views.yaml"))
	expect(t, err == nil, "views.yaml: %v", err)
	var doc struct {
		Entries []viewEntry `yaml:"entries"`
	}
	expect(t, yaml.Unmarshal(raw, &doc) == nil, "views.yaml is not YAML")
	expect(t, len(doc.Entries) > 0, "views.yaml lists no entry")
	return doc.Entries
}

// pageRef finds "<word> page", "<word> panel" or "<word> board" in a reason;
// notAPage are the words before one that name no particular page.
var (
	pageRef  = regexp.MustCompile(`([A-Za-z']+) (page|panel|board)s?\b`)
	notAPage = map[string]bool{"the": true, "its": true, "own": true, "a": true, "group's": true, "entities": true}
)

// pagesNamed are the dashboard pages a reason names, as "<word> <page|panel|board>".
func pagesNamed(reason string) []string {
	var out []string
	for _, m := range pageRef.FindAllStringSubmatch(reason, -1) {
		if w := strings.ToLower(m[1]); !notAPage[w] {
			out = append(out, w+" "+m[2])
		}
	}
	return out
}

// surfaceReasons is every reason the parity mapping gives.
func surfaceReasons() []string {
	var out []string
	for _, r := range surfaceRows {
		out = append(out, r.Reason)
	}
	for _, m := range []map[string]string{excludedRoutes, excludedFromSurfaces} {
		for _, reason := range m {
			out = append(out, reason)
		}
	}
	return out
}

// TestSurfaceReasonsNameExistingPages: a reason that sends a reader to a
// dashboard page names one the view inventory keeps, so moving or removing a
// page in the dashboard redesign cannot leave a reason pointing nowhere.
func TestSurfaceReasonsNameExistingPages(t *testing.T) {
	pages := map[string]bool{}
	for _, e := range viewEntries(t) {
		for _, a := range e.Aka {
			pages[strings.ToLower(a)] = pages[strings.ToLower(a)] || e.Decision != "remove"
		}
	}
	for _, reason := range surfaceReasons() {
		for _, p := range pagesNamed(reason) {
			expect(t, pages[p], "%q names the dashboard's %s, which views.yaml does not keep (add it to an entry's aka)", reason, p)
		}
	}
	// The check itself: a reason citing a page that is gone is a named failure.
	gone := pagesNamed("the dashboard's vanished page explains it")
	expect(t, len(gone) == 1 && !pages[gone[0]], "a reason citing a missing page goes unnoticed: %v", gone)
	expect(t, len(pagesNamed("it narrows the list in the page and its own pages")) == 0, "a generic page is read as a named one")
}

// TestViewsNameExistingSurfaces: every CLI command and MCP tool the view
// inventory names as a view's equivalent exists, so the agent parity it
// records is real.
func TestViewsNameExistingSurfaces(t *testing.T) {
	root := newRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"}, defaultDeps())
	commands := commandTree(root)
	s := surfaces{mcp: mcpNames(t)}
	for _, e := range viewEntries(t) {
		if e.CLI != "" {
			_, ok := commands[rowCommand(e.CLI)]
			expect(t, ok, "%s names pacto %s, which is no command", e.ID, e.CLI)
		}
		if e.MCP != "" {
			expect(t, s.exists("MCP", e.MCP), "%s names %s, which is no MCP tool", e.ID, e.MCP)
		}
	}
}

// mergedTool is the new tool a tasks.Merges old tool folded into, "" for
// any other name.
func mergedTool(name string) string {
	for _, m := range tasks.Merges {
		if m.MCPOld != "" && m.MCPOld == name {
			return m.MCPNew
		}
	}
	return ""
}
