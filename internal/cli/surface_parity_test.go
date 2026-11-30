package cli

import (
	"context"
	"encoding/json"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v4/internal/app"
	pactomcp "github.com/trianalab/pacto/v4/internal/mcp"
	"github.com/trianalab/pacto/v4/pkg/auditlog"
	"github.com/trianalab/pacto/v4/pkg/dashboard"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/fleet"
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
	whyNamespace        = "every delivery command takes the namespace from the delivery group's -n (delivery --namespace)"
	whyDashboardPage    = "paging and narrowing of a dashboard table; the CLI and MCP answer the whole list"
	whyNoEdit           = "the CLI has no edit command: people edit pacto.yaml and run pacto validate"
	whyNoCreateFlag     = "pacto init reads it from the service folder (Dockerfile, manifests, workload labels) instead of a flag"
	whyStatusRoute      = "GET /api/fleet/status answers the whole summary with no filters; the dashboard narrows it in the page"
	whySearchRoute      = "GET /api/fleet/services takes text, owner, scope, source, status and template only; the dashboard's Services page narrows with /api/fleet/entities"
	whyNoApprove        = "MCP has no approve tool: people answer an operation, an agent never does"
	whyNoLadder         = "a person signs the installation ladder keyless from a terminal; MCP has no ladder tool and the dashboard hands off this command"
	whyCreateOnly       = "the dashboard writes and checks no contract files, and an MCP server over HTTP serves only pacto_schema of the contract tools"
	whyImpactRefs       = "over HTTP and on a shared dashboard, both resolve only refs of revisions in the caller's view, pinned to their digest"
	whyKeyedImpact      = "the dashboard's impact page compares two revisions of its published snapshot by key; the CLI and MCP name refs (GET /api/fleet/impact)"
	whyAtServerStart    = "the MCP server and the dashboard take it once at startup (pacto mcp and pacto dashboard flags)"
	whyRecordRef        = "a registry reference reads with the local machine's registry credentials, so only the CLI and the local MCP server take one; " +
		"the remote MCP server and the dashboard read records through a Stage the caller can see"
	whyStatsPage    = "the Metrics page answers every service and environment at once and reads the stats repository pacto dashboard --stats-registry names"
	whyStatsRecords = "the records behind one number of the Metrics page; pacto stats and pacto_stats answer totals"
	whyMapPage      = "the dashboard asks a group's page on its own route; the CLI and MCP take the same --group-by with --group"
	whyReaderScope  = "the identity is the signed-in browser session; agents pass owner_key and the CLI --owner-key"
	whyHistoryPage  = "the version history on the dashboard's entity page reads a long history in windows; the CLI (pacto fleet entity revision) and MCP (pacto_fleet_entity) read one revision at a time"
	whyCompareRoute = "the dashboard's entity page compares two revisions it holds and names the revision behind each change; the CLI compares two contracts with pacto diff, which MCP has no tool for"
	whyTeamRoute    = "team composition joins the owner policy and signed records the caller may read; agents read them with pacto_delivery_trust and pacto_delivery_history"
	whyMigrateLocal = "a repository-wide rewrite of pacto.yaml files is a local CLI step; pacto_edit raises the version of the contract it edits and the dashboard writes no contract files"
)

// surfaceRows maps every CLI flag, MCP argument and dashboard parameter of
// the fleet, delivery, impact and contract surfaces to its concept. A story
// that adds one adds its row here in the same commit.
var surfaceRows = slices.Concat(fleetRows(), fleetDetailRows(), impactRows(), deliveryRows(), deliveryWriteRows(), deliveryViewRows(), authoringRows(), statsRows(), auditRows(), publishRows(), evidenceRows(), ciRows(), declareRows(), claimRows(), offeringRows(), acceptRows(), clusterRows(), createServiceRows(), blockRows())

func fleetRows() []surfaceRow {
	return slices.Concat(
		alike("fleet entities", "pacto_fleet_entities", "GET /api/fleet/entities", "", "business-domain", "consumes", "created-from", "environment", "cluster",
			"has-non-compliant", "limit", "offering", "offset", "owner", "owner-key", "ownership", "phase", "sort", "source-kind", "status", "template",
			"declaration", "group", "capability", "domain", "readiness", "scope", "service", "source", "source-health", "failed", "lifecycle", "gap", "class", "outside-contract", "needs-someone", "linked"),
		[]surfaceRow{
			{"fleet entities --kind", "pacto_fleet_entities.kind", "GET /api/fleet/entities?kinds", "the route takes several kinds, the CLI and MCP one"},
			{"fleet offerings --consumable", "pacto_fleet_entities.consumable", "GET /api/fleet/entities?consumable", ""},
			{"fleet entities [text]", "pacto_fleet_entities.text", "GET /api/fleet/entities?text", ""},
		},
		alike("fleet attention", "pacto_fleet_attention", "GET /api/fleet/attention", "", "business-domain", "category", "limit", "offset", "owner", "owner-key", "service", "severity",
			"key", "kind", "source", "stale-only", "status"),
		[]surfaceRow{
			{"fleet neighborhood <service>", "pacto_fleet_neighborhood.service", "GET /api/fleet/neighborhood?key", ""},
			{"", "", "GET /api/fleet/neighborhood?kind", "the CLI and MCP focus a service; the dashboard's graph also focuses a revision or an owner"},
			{"", "", "GET /api/fleet/neighborhood?perspective", "the dashboard's graph switches perspective; the CLI and MCP walk the service perspective"},
		},
		alike("fleet neighborhood", "pacto_fleet_neighborhood", "GET /api/fleet/neighborhood", "", "depth", "direction", "max-edges", "max-nodes", "views"),
		alike("fleet map", "pacto_fleet_map", "GET /api/fleet/map", "", "group-by"),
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
		alike("fleet status", "pacto_fleet_status", "", whyStatusRoute, "golden-path-deployed", "invalid", "lifecycle", "limit", "missing-readiness", "needs-attention",
			"non-compliant", "stale", "undeclared", "unknown", "unowned", "unresolved-deps", "unsatisfied-ranges"),
		alike("fleet status", "", "", "a coverage run record is a statistic a scheduled CLI job writes; MCP and the dashboard record nothing",
			"stats-file", "stats-registry"),
		[]surfaceRow{
			{"fleet status", "pacto_fleet_status", "GET /api/fleet/status", ""},
			{"fleet overview", "pacto_fleet_overview", "GET /api/fleet/overview", ""},
			{"fleet providers", "", "GET /api/fleet/providers", "MCP answers it as pacto_fleet_status.providers (no new tool, map X4)"},
			{"fleet snapshot", "", "GET /api/fleet/snapshot", "MCP serves the snapshot only through the fleet tools' answers"},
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
			{"fleet graph <service>", "pacto_fleet_graph.service", "GET /api/fleet/services/{name}/graph?name",
				"the CLI and MCP also root at external:<identity>; the dashboard focuses an external in its neighborhood graph"},
			{"fleet graph --max-depth", "pacto_fleet_graph.max_depth", "GET /api/fleet/services/{name}/graph?maxDepth", ""},
			{"", "", "GET /api/fleet/services/{name}/graph?maxNodes", "the dashboard bounds the graph it draws; the CLI and MCP answer the whole tree"},
			{"fleet explain <subject>", "pacto_fleet_explain.subject", "", "the dashboard explains a subject, an external:<identity> included, on its entity pages"},
			{"", "pacto_fleet_revision_document.key", "GET /api/fleet/revisions/document?key", "the CLI reads a bundle's documents with pacto doc on the bundle itself"},
			{"", "pacto_fleet_revision_document.path", "GET /api/fleet/revisions/document?path", "the CLI reads a bundle's documents with pacto doc on the bundle itself"},
		},
		alike("fleet versions", "pacto_fleet_versions", "GET /api/fleet/versions", "", "provider", "range"),
		alike("", "", "GET /api/fleet/history", whyHistoryPage, "service", "from", "to", "breaking", "signer", "since", "until", "last-visit", "jump", "cursor"),
		alike("", "", "GET /api/fleet/compare", whyCompareRoute, "service", "a", "b"),
		alike("", "", "GET /api/fleet/team", whyTeamRoute, "owner"),
		alike("", "", "GET /api/fleet/people/{id}", whyTeamRoute, "id", "cursor", "page-size"),
		alike("fleet graph", "pacto_fleet_graph", "GET /api/fleet/services/{name}/graph", "", "direction", "revision", "target", "transitive"),
	)
}

func impactRows() []surfaceRow {
	return slices.Concat(
		[]surfaceRow{
			{"impact <old>", "pacto_impact.old_ref", "GET /api/fleet/impact?old", whyImpactRefs},
			{"impact <new>", "pacto_impact.new_ref", "GET /api/fleet/impact?new", whyImpactRefs},
			{"impact --include-observed", "pacto_impact.include_observed", "GET /api/fleet/impact?includeObserved", ""},
			{"", "", "POST /api/fleet/impact body.includeObserved", whyKeyedImpact},
			{"impact --running", "pacto_impact.running", "", "the dashboard compares two revisions the reader picks; its service page shows which revision runs where"},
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
		body("", "", "POST /api/fleet/impact", "the dashboard refuses an answer for a snapshot it no longer publishes; the CLI and MCP build their own", "snapshot-id"),
	)
}

func deliveryRows() []surfaceRow {
	return slices.Concat(
		[]surfaceRow{
			{"delivery --namespace", "", "", "each delivery tool and route takes namespace as an argument; its row follows the tool"},
			{"delivery --delivery-namespace", "", "", whyAtServerStart},
			{"delivery --trust", "", "", whyAtServerStart},
			{"delivery --detected", "", "", whyAtServerStart + "; plans read the hub's approved members from the detection the server reads"},
			{"delivery status --why", "pacto_delivery_status.why", "GET /api/delivery/progress", "the dashboard's Stage page plans the candidates of its Stage"},
			{"", "", "GET /api/delivery/progress?stage", "pacto delivery status --why and pacto_delivery_status with why plan every Stage of a service"},
			{"", "", "GET /api/delivery/progress?namespace", "pacto delivery status --why and pacto_delivery_status with why plan every Stage of a service"},
			{"", "pacto_delivery_status.namespace", "", whyNamespace + "; the dashboard's Stage page names it"},
			{"delivery history --correlation-id", "pacto_delivery_history.correlation_id", "GET /api/delivery/history?correlationID", ""},
			{"delivery history --all", "", "", "pacto_delivery_history and the history route walk every Stage when stage is empty"},
			{"", "pacto_delivery_history.namespace", "GET /api/delivery/history?namespace", whyNamespace},
			{"", "pacto_delivery_blame.namespace", "GET /api/delivery/blame?namespace", whyNamespace},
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
		alike("", "", "GET /api/delivery/history", whyDashboardPage, "limit", "offset", "q", "timed"),
		alike("delivery blame", "pacto_delivery_blame", "GET /api/delivery/blame", "", "digest", "stage"),
		alike("delivery candidates", "pacto_delivery_candidates", "", "the dashboard lists candidates in its propose panel through plan", "stage"),
		alike("delivery record get", "pacto_delivery_record_get", "GET /api/delivery/record", "", "stage"),
		alike("delivery record verify", "pacto_delivery_record_verify", "", "the dashboard verifies a record on its record page (GET /api/delivery/record)", "stage"),
		alike("delivery undo", "pacto_delivery_undo_plan", "GET /api/delivery/undo", "", "stage"),
		alike("delivery lifecycle", "pacto_delivery_lifecycle", "GET /api/delivery/lifecycle", "", "contract", "digest", "domain", "service", "version"),
	)
}

func deliveryWriteRows() []surfaceRow {
	const plan, propose = "POST /api/delivery/plan", "POST /api/delivery/operations"
	return slices.Concat(
		body("delivery plan", "pacto_delivery_operation_plan", plan, "", "from", "on-behalf-of", "reason", "stage", "to", "type", "undoes"),
		body("delivery propose", "pacto_delivery_operation_propose", propose, "", "from", "intent-digest", "name", "on-behalf-of", "reason", "stage", "to", "type", "undoes"),
		[]surfaceRow{
			{"delivery plan --correlation-id", "pacto_delivery_operation_plan.correlation_id", plan + " body.correlationID", ""},
			{"delivery propose --correlation-id", "pacto_delivery_operation_propose.correlation_id", propose + " body.correlationID", ""},
			{"delivery plan --cause-verdict", "pacto_delivery_operation_plan.cause_verdict", plan + " body.cause", ""},
			{"delivery propose --cause-verdict", "pacto_delivery_operation_propose.cause_verdict", propose + " body.cause", ""},
			{"delivery plan --record", "", plan + " body.record", "acknowledge operations take a record id, which agents never propose"},
			{"delivery propose --record", "", propose + " body.record", "acknowledge operations take a record id, which agents never propose"},
			{"", "pacto_delivery_operation_plan.namespace", plan + " body.namespace", whyNamespace},
			{"", "pacto_delivery_operation_propose.namespace", propose + " body.namespace", whyNamespace},
			{"", "", plan + " body.intentDigest", "the plan body is the request propose sends; intentDigest and name matter only on propose"},
			{"", "", plan + " body.name", "the plan body is the request propose sends; intentDigest and name matter only on propose"},
			{"delivery cancel <operation>", "pacto_delivery_cancel.name", "DELETE /api/delivery/operations/{namespace}/{name}?name", ""},
			{"", "pacto_delivery_cancel.namespace", "DELETE /api/delivery/operations/{namespace}/{name}?namespace", whyNamespace},
			{"delivery approve <operation>", "", "POST /api/delivery/operations/{namespace}/{name}/decision?name", whyNoApprove},
			{"", "", "POST /api/delivery/operations/{namespace}/{name}/decision?namespace", whyNamespace + "; " + whyNoApprove},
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
		[]surfaceRow{{"delivery ladder confirm", "", "", whyNoLadder}},
		alike("delivery ladder confirm", "", "", whyNoLadder, "proposal", "drop", "issuer", "create-namespaces"),
	)
}

// deliveryViewRows are the dashboard's delivery views: the command's flags,
// the tool's arguments and the route's parameters carry one name.
func deliveryViewRows() []surfaceRow {
	view := func(route string, names ...string) []surfaceRow {
		return alike("delivery "+route, "pacto_delivery_"+route, "GET /api/delivery/"+route, "", names...)
	}
	return slices.Concat(
		view("inbox", "domain", "environment", "errored", "except", "frozen", "held", "limit", "q", "service"),
		view("environments", "domain", "environment", "except", "limit", "offset", "q", "service", "state", "tier"),
		view("autonomy", "blockers", "domain", "level", "limit", "offset", "q", "service"),
		view("published", "domain", "limit", "offset", "q", "service", "signed"),
		view("trust", "domain", "limit", "offset", "q", "service"),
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
	const read = "the dashboard names the cluster of a Stage it read from another cluster; the CLI reads the cluster its kubeconfig context names"
	const write = "the dashboard acts only in its own cluster and refuses another with RemoteClusterReadOnly; the CLI acts in the cluster its kubeconfig context names"
	var out []surfaceRow
	for _, r := range []struct{ tool, route string }{{"pacto_delivery_history", "history"}, {"pacto_delivery_blame", "blame"}, {"pacto_delivery_undo_plan", "undo"},
		{"pacto_delivery_record_get", "record"}, {"pacto_delivery_get", "operations/{namespace}/{name}"}} {
		out = append(out, surfaceRow{"", r.tool + ".cluster", "GET /api/delivery/" + r.route + "?cluster", read})
	}
	out = append(out, surfaceRow{"", "pacto_delivery_explain.cluster", "", read + "; the dashboard's operation page explains it"},
		surfaceRow{"", "", "GET /api/delivery/progress?cluster", read})
	for _, r := range []string{"POST /api/delivery/plan", "POST /api/delivery/operations", "POST /api/delivery/operations/{namespace}/{name}/decision",
		"DELETE /api/delivery/operations/{namespace}/{name}"} {
		out = append(out, surfaceRow{"", "", r + "?cluster", write})
	}
	return out
}

func authoringRows() []surfaceRow {
	return slices.Concat(
		alike("init", "pacto_create", "", whyCreateOnly, "call-window", "cluster", "continue", "delivery", "describe-only", "domain", "from", "insecure-registry", "max-items", "name",
			"no-transparency-log", "owner", "registry", "registry-secret", "run-plugins", "set", "values"),
		[]surfaceRow{
			{"init [dir...]", "pacto_create.path", "", whyCreateOnly},
			{"init --env", "", "", "deprecated, ignored: Pacto creates environments from the installation ladder"},
			{"init --fleet", "pacto_create.fleet_roots", "", whyCreateOnly},
			{"init --namespace", "pacto_create.namespaces", "", whyCreateOnly},
			{"init --plan", "pacto_create.dry_run", "", whyCreateOnly},
			{"init --out", "", "", "with --cluster the CLI writes one folder per workload; pacto_create writes at path"},
			{"init --trust", "", "", "pacto_create verifies a golden path with the trust config the server was started with"},
			{"init --external-catalog", "", "", "pacto_create classifies with the external catalog the server was started with, never one a caller names"},
			{"init", "pacto_create.pactify", "", "pacto init always reads the service folder; pacto_create does so with pactify"},
			{"", "pacto_create.paths", "", "the CLI takes several folders as arguments (init [dir...])"},
			{"validate [dir | oci://ref]", "pacto_check.path", "", whyCreateOnly},
			{"migrate [dir...]", "", "", whyMigrateLocal},
			{"migrate --to", "", "", whyMigrateLocal},
			{"migrate --dry-run", "", "", whyMigrateLocal},
			{"explain --environments", "pacto_check.environments", "", "pacto explain compares environments; pacto_check adds the comparison to its validation"},
			{"", "pacto_schema", "", "the CLI has no schema command; the JSON Schema is published with the docs"},
			{"", "pacto_capabilities", "GET /api/capabilities", "the CLI is the local user with every command; MCP and the dashboard report what they serve"},
		},
		alike("", "pacto_create", "", whyNoCreateFlag, "config-properties", "data-loss-impact", "data-shared-across-instances", "data-survives-restart",
			"dependencies", "description", "interfaces", "metadata", "stores-data", "version", "workload"),
		alike("validate", "", "", "checks of pacto validate that pacto_check runs through its suggestions; the dashboard validates nothing", "closure", "readiness", "set", "values"),
		alike("explain", "", "", "overrides the CLI applies to a local contract before explaining it; pacto_check reads the contract as it is", "set", "values"),
		alike("", "pacto_edit", "", whyNoEdit, "add-config-properties", "add-configuration-refs", "add-dependencies", "add-environments", "add-interfaces",
			"add-policy-refs", "data-loss-impact", "data-shared-across-instances", "data-survives-restart", "domain", "dry-run", "lifecycle", "name",
			"offering", "owner", "path", "remove-configuration-refs", "remove-dependencies", "remove-environments", "remove-interfaces", "remove-metadata",
			"set-environment-values", "set-metadata", "stores-data", "summary", "template", "version", "workload"),
	)
}

func statsRows() []surfaceRow {
	return slices.Concat(
		[]surfaceRow{
			{"stats --since", "pacto_stats.since", "GET /api/stats?since", "the Metrics page narrows its window with a brushed range and never widens it"},
			{"stats --until", "pacto_stats.until", "GET /api/stats?until", "the Metrics page narrows its window with a brushed range and never widens it"},
			{"", "", "GET /api/stats?window", "the Metrics page picks a 7d, 30d or 90d window that ends now; pacto stats and pacto_stats take since and until"},
			{"", "", "GET /api/stats?scope", whyReaderScope},
			{"", "", "GET /api/stats?teams", whyReaderScope},
			{"", "", "GET /api/stats/records?scope", whyReaderScope},
			{"", "", "GET /api/stats/records?teams", whyReaderScope},
			{"stats --kind", "pacto_stats.kinds", "", whyStatsPage + "; the CLI repeats --kind, MCP takes comma-separated kinds"},
			{"stats --registry", "pacto_stats.registry", "", whyStatsPage + "; pacto_stats honours it over stdio only"},
		},
		alike("stats", "pacto_stats", "", whyStatsPage, "by", "service"),
		alike("", "", "GET /api/stats", whyDashboardPage, "services-offset", "services-limit"),
		alike("", "", "GET /api/stats/records", whyStatsRecords, "window", "metric", "environment", "offset", "limit", "since", "until"),
	)
}

// auditRows map the Audit log: pacto fleet audit, pacto_fleet_audit and
// #/audit read one auditlog.Reader.
func auditRows() []surfaceRow {
	const whyExport = "the dashboard downloads exactly the filters of the page; the CLI writes them with --format, and the MCP tool reads one cursor at a time"
	filters := []string{"registry", "repository", "kind", "action", "actor", "object", "verdict", "since", "until", "match"}
	return slices.Concat(
		alike("fleet audit", "pacto_fleet_audit", "GET /api/audit", "", append(filters, "limit", "cursor")...),
		alike("", "", "GET /api/audit/export", whyExport, filters...),
		[]surfaceRow{
			{"fleet audit --format", "", "GET /api/audit/export?format", whyExport},
			{"fleet audit verify <file>", "", "", "a person re-checks an export file from a terminal; Verify again on #/audit re-reads one event (POST /api/audit/verify)"},
		},
		body("", "", "POST /api/audit/verify", "Verify again on #/audit re-reads one event; pacto fleet audit verify re-reads a whole export", "registry", "repository", "digest", "verdict"),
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
		alike("ci", "", "", whyCI, "registry", "explain", "policy"),
		alike("ci", "", "", "publishing runs in CI on the merged commit, signed as the CI identity; MCP never publishes and the dashboard publishes nothing", "publish", "image", "sign-key", "no-transparency-log"),
		alike("ci", "", "", "a run record is a CI statistic the CLI writes; MCP and the dashboard record no runs", "stats-context", "stats-file", "stats-registry"),
	)
}

// declareRows map pacto declare and pacto_declare, the agent write
// contract's first tool: the agent's dry_run and intent_digest are the
// person's --yes and --intent.
func declareRows() []surfaceRow {
	const why = "the dashboard Declare panel names the inferred service by its fleet key and reads its workload from the snapshot; " +
		"a golden path a catalog holds is named template:<namespace>/<name> on every surface"
	const whyLocal = "a person's local signing: MCP callers are agents and never sign a declared record"
	const plan, accept = "POST /api/fleet/declare", "POST /api/fleet/declare/accept"
	const prWhy = "D7: --pr runs only where your Git token is"
	return slices.Concat(
		[]surfaceRow{
			{"declare <service>", "pacto_declare.service", plan + " body.serviceKey", why},
			{"", "", accept + " body.serviceKey", why},
			{"declare --accept", "pacto_declare.accept", plan + " body.accept", ""},
			{"", "", accept + " body.accept", "the accept route carries out the plan with the ranges it accepted"},
			{"declare --intent", "pacto_declare.intent_digest", accept + " body.intentDigest", ""},
			{"", "", plan + " body.intentDigest", "back from the dashboard's signing login, the plan the login was started for"},
			{"declare --from-draft", "", plan + " body.fromDraft", "MCP callers are agents and never accept a draft; the dashboard names the draft by tag and the digest it showed"},
			{"", "", accept + " body.fromDraft", "MCP callers are agents and never accept a draft"},
			{"declare --yes", "pacto_declare.dry_run", accept + " body.mode", "dry_run false writes a draft, --yes publishes after a person's login; the dashboard signs (mode sign) or saves a draft (mode draft)"},
			{"declare --dir", "pacto_declare.dir", "", "the dashboard declares a workload the fleet sees, never a folder; over MCP dir is stdio only"},
			{"", "pacto_declare.on_behalf_of", "", "an MCP caller is an agent and names the person it acts for (over HTTP the caller the server reviewed); the CLI and the dashboard run as that person"},
			{"declare --delivery-trust", "", "", "stdio pacto_declare and the dashboard read the server's own --delivery-trust"},
			{"declare --draft", "pacto_declare.draft", "", "the dashboard Declare panel writes drafts through POST /api/fleet/declare/accept mode draft; over HTTP MCP every write is a draft, written only when the server has --registry"},
		},
		alike("declare", "pacto_declare", "", "the dashboard reads the workload's namespace from the snapshot, declares into its own --registry and reads the cluster as the person",
			"namespace", "registry", "max-items", "call-window"),
		[]surfaceRow{
			{"declare --pr", "pacto_declare.pr", "", prWhy},
			{"declare --repository", "pacto_declare.repository", "", prWhy},
			{"declare --folder", "pacto_declare.folder", "", prWhy},
			{"declare --repo-map", "pacto_declare.repo_map", "", prWhy + "; over MCP repo_map is stdio only"},
			{"declare --git-host", "", "", prWhy + "; a stdio agent gets GitHostUnknown with the CLI line"},
		},
		alike("declare", "", "", whyLocal, "sign-key", "oidc-issuer-url", "oidc-client-id", "device", "fulcio-url", "timestamp-url",
			"rekor-url", "trusted-root"),
	)
}

// claimRows map pacto claim, pacto declare for an external system. MCP
// pacto_declare and the dashboard Declare routes claim through the same
// subject, external:<identity>.
func claimRows() []surfaceRow {
	const why = "pacto_declare and the dashboard Declare routes claim with service external:<identity> (pacto_declare.service, body.serviceKey)"
	const whyLocal = "a person's local signing: MCP callers are agents and never sign a declared record"
	const plan, accept = "POST /api/fleet/declare", "POST /api/fleet/declare/accept"
	return slices.Concat(
		[]surfaceRow{
			{"claim <identity>", "", "", why},
			{"claim --owner", "pacto_declare.owner", plan + " body.owner", ""},
			{"", "", accept + " body.owner", "the accept route carries out the plan with the owner it named"},
			{"claim --name", "pacto_declare.name", plan + " body.name", ""},
			{"claim --offering", "pacto_declare.offering", plan + " body.offering", ""},
			{"", "", accept + " body.offering", "the accept route carries out the plan with the offering it named"},
			{"", "", accept + " body.name", "the accept route carries out the plan with the name it named"},
		},
		alike("claim", "", "", why, "registry", "yes", "intent", "draft", "from-draft", "delivery-trust"),
		alike("claim", "", "", whyLocal, "sign-key", "oidc-issuer-url", "oidc-client-id", "device", "fulcio-url", "timestamp-url",
			"rekor-url", "trusted-root"),
	)
}

// offeringRows map pacto fleet offerings and the acceptance of an inferred
// offering: pacto block plan offering/<name> --start inferred:<ref> is
// pacto_declare with service offering:<name> (pacto_declare.service, the
// declare <service> row).
func offeringRows() []surfaceRow {
	const why = "pacto_fleet_entities and GET /api/fleet/entities list the inferred offerings with kind offering and declaration inferred (the fleet entities --declaration row)"
	const whyPage = "pacto_fleet_entities and GET /api/fleet/entities page the same list (the fleet entities --limit and --offset rows)"
	const whyDash = "the dashboard accepts an inferred offering with the Accept action of its contributed service page, which sends the declare routes its version and ref"
	return []surfaceRow{
		{"fleet offerings --inferred", "", "", why},
		{"fleet offerings --limit", "", "", whyPage},
		{"fleet offerings --offset", "", "", whyPage},
		{"block plan --version", "pacto_declare.version", "", whyDash},
		{"block plan --start", "pacto_declare.from", "", whyDash + "; the CLI names the contribution as --start inferred:<ref>"},
		{"block plan --owner", "", "", "pacto_declare.owner and the declare routes' body.owner, the claim --owner row, also name an offering's owner"},
		{"block plan --detected", "", "", "stdio pacto_declare verifies with the server's own --detected; over HTTP the server's --detected is read with the caller's own cluster credentials"},
		{"block plan --contribution-trust", "", "", "a third-party producer's grant is a file on the person's machine; pacto_declare and the dashboard verify with their detection and name this flag in the CLI a refusal prints"},
		{"block plan --backstage-url", "", "", "the dashboard and HTTP MCP read the catalog the installation configured; stdio pacto_declare reads the server's own --backstage-url"},
		{"", "", "POST /api/fleet/declare body.offeringAcceptance", "the dashboard's offering input holds the version, owner and registry declare --version, --owner and --registry name; the server takes --from from the viewer's fleet and --detected from its own"},
		{"", "", "POST /api/fleet/declare/accept body.offeringAcceptance", "the accept route carries out the plan with the offering input it named"},
	}
}

// blockRows map the pacto block family. The pacto_block_* tools and the
// /api/block routes land with 510-S10; until then each row says so.
func blockRows() []surfaceRow {
	const why = "covered by 510-S10: pacto_block_* and /api/block/* land there"
	const whyLocal = "a person's local signing: MCP callers are agents and never sign a published block"
	return slices.Concat(
		[]surfaceRow{
			{"block list", "", "", why},
			{"block get <oci://repo:version@digest>", "", "", why},
			{"block check [dir", "", "", why + "; pacto_check checks the same document"},
			{"block plan <kind>[/<name>]", "", "", why},
			{"block publish [<kind>[/<name>]]", "", "", why},
			{"block test <oci://repo:version@digest>", "", "", why},
		},
		alike("block list", "", "", why, "registry", "kind", "cursor", "limit", "output"),
		alike("block get", "", "", why, "output"),
		alike("block test", "", "", why, "output"),
		alike("block check", "", "", why, "readiness", "closure", "set", "values"),
		alike("block plan", "", "", why, "values", "values-json", "environment-values", "output", "registry", "namespace", "dir", "offering", "from-draft"),
		alike("block publish", "", "", why, "start", "values", "values-json", "environment-values", "output", "registry", "namespace", "dir", "version",
			"owner", "offering", "detected", "contribution-trust", "backstage-url", "from-draft", "plan", "intent", "draft", "on-behalf-of", "delivery-trust"),
		alike("block publish", "", "", whyLocal, "sign-key", "oidc-issuer-url", "oidc-client-id", "device", "fulcio-url", "timestamp-url",
			"rekor-url", "trusted-root"),
	)
}

// acceptRows map pacto accept and pacto_accept, the agent write contract's
// second tool: the agent's dry_run and intent_digest are the person's
// --dry-run and --intent, and an agent's write is a draft a person accepts
// with --draft.
func acceptRows() []surfaceRow {
	const why = "the dashboard accepts only all proposed ranges, by the service's fleet key: POST /api/fleet/accept plans and POST /api/fleet/accept/execute signs or saves a draft"
	const whyLocal = "a person's local signing: MCP callers are agents and never sign an acceptance"
	const plan, exec = "POST /api/fleet/accept", "POST /api/fleet/accept/execute"
	const svcWhy = "the dashboard names the service by its fleet key and reads its bundle repository from the revision; over MCP a folder is stdio only"
	return slices.Concat(
		[]surfaceRow{
			{"accept <service-ref-or-dir>", "pacto_accept.service", plan + " body.serviceKey", svcWhy},
			{"", "", exec + " body.serviceKey", svcWhy},
			{"accept [field", "", "", "the positional fields are --field without the flag"},
			{"accept --field", "pacto_accept.fields", "", why},
			{"accept --intent", "pacto_accept.intent_digest", exec + " body.intentDigest", "the plan's answer carries the intent digest in the command"},
			{"accept --dry-run", "pacto_accept.dry_run", exec + " body.mode", "dry_run defaults to true and false writes a draft, the CLI signs unless --dry-run; the dashboard signs (mode sign) or saves a draft (mode draft)"},
			{"", "pacto_accept.on_behalf_of", "", "an MCP caller is an agent and names the person it acts for; the CLI and the dashboard run as that person"},
			{"accept --draft", "", plan + " body.fromDraft", "MCP callers are agents and never accept a draft; the dashboard names the draft by tag and plans it before it is signed"},
			{"", "", exec + " body.fromDraft", "MCP callers are agents and never accept a draft"},
		},
		alike("accept", "pacto_accept", "", why, "proposed", "break", "from"),
		alike("accept", "", "", whyLocal, "sign-key", "oidc-issuer-url", "oidc-client-id", "device", "fulcio-url", "timestamp-url",
			"rekor-url", "trusted-root"),
	)
}

// createServiceRows map creating a service from a golden path: the
// dashboard's Create service routes and pacto_create_service. The pacto init
// flags a person creates locally with are pacto_create's rows (authoringRows).
func createServiceRows() []surfaceRow {
	const why = "a person creates locally with pacto init <name> --from <ref> and publishes with pacto publish; the server-side create exists for the dashboard and agents"
	const whyAccept = "the accept route carries out the plan with the inputs it planned"
	const whyCluster = "MCP reviews the caller in the cluster it signed them in against; the dashboard names the cluster of the namespace"
	const whyDraft = "MCP callers are agents and never accept a draft; a person signs a created draft in the dashboard"
	const plan, accept = "POST /api/fleet/services", "POST /api/fleet/services/accept"
	inputs := []string{"path", "name", "owner", "namespace", "repository", "revision", "offerings"}
	return slices.Concat(
		body("", "pacto_create_service", plan, why, inputs...),
		body("", "", accept, whyAccept, inputs...),
		[]surfaceRow{
			{"", "pacto_create_service.intent_digest", accept + " body.intentDigest", why},
			{"", "pacto_create_service.dry_run", accept + " body.mode", why + "; dry_run false writes a draft, the dashboard signs (mode sign) or saves a draft (mode draft)"},
			{"", "", plan + " body.intentDigest", "back from the dashboard's signing login, the plan the login was started for"},
			{"", "pacto_create_service.on_behalf_of", "", "over HTTP the caller the server reviewed; the dashboard runs as that person"},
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
		[]surfaceRow{{CLI: "cluster list", MCP: "pacto_cluster_list", HTTP: "GET /api/fleet/clusters"}},
		alike("cluster list", "", "", "pacto_cluster_list and the dashboard read the hub they run in, from the registry its operator advertises; "+
			"the CLI names the hub, its registry and where its approver signers are published", "context", "registry", "detected", "delivery-namespace"),
		[]surfaceRow{{CLI: "cluster install", HTTP: "GET /api/fleet/clusters/install", Reason: whyInstall}},
		alike("cluster install", "", "GET /api/fleet/clusters/install", whyInstall, "from"),
		alike("cluster install", "", "", "the dashboard hands out the install for the hub it runs in, from its operator's detection; "+
			"the CLI names the hub, its registry and chart and pushes", "context", "registry", "detected", "delivery-namespace", "chart", "chart-version",
			"push", "digest", "insecure-registry"),
		alike("cluster install", "", "", "the dashboard never sets hub.url: a crafted link could point every new member at another hub", "hub-url"),
	)
}

// whyInstall is why pacto cluster install has no MCP tool.
const whyInstall = "a person installs members; an agent reads candidates with pacto_cluster_list"

// excludedFromSurfaces are the commands no other surface mirrors, each with
// the reason. Every other command has rows in surfaceRows, so a new command
// forces a choice: map it, or add it here with a reason.
var excludedFromSurfaces = map[string]string{
	"agent":                    "a long-running host daemon that reports what runs on its node; the other surfaces read what it reports",
	"delivery targets publish": "signs with a local key and pushes a target snapshot, a pipeline step the other surfaces never take",
	"cluster approve":          "a person's signed decision; agents never approve (#452)",
	"cluster remove":           "a person's signed decision; agents never approve (#452)",
	"cluster map-groups":       "a person's signed decision; agents never approve (#452)",
	"ci init":                  "writes a CI file into the local repository; an agent runs pacto ci init --dry-run and commits the result itself",
	"dashboard":                "starts the dashboard server, which is itself the surface the routes belong to",
	"diff":                     "compares two contracts in a pipeline without the fleet; MCP and the dashboard compare revisions with their consumers (pacto_impact, GET /api/fleet/impact)",
	"doc":                      "renders a contract's documentation to a file or a local site, a build step with no fleet to read",
	"evidence keygen":          "creates key material, which belongs at a shell prompt",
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
	"tui":                      "starts the terminal UI, a surface of its own over the same fleet",
	"update":                   "replaces the running binary",
	"version":                  "reports the running binary's own version",
}

// excludedRoutes are the dashboard operations no CLI command or MCP tool
// mirrors, each with the reason.
const whyOfflineRoute = "answered only by the offline static export pacto doc --format html builds for one bundle; a live dashboard serves /api/fleet/*, which the rows map"

var excludedRoutes = map[string]string{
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
	"GET /api/fleet/feed":                         "the 24-hour change feed the dashboard keeps in memory for its own pages; the CLI (pacto delivery history) and MCP (pacto_delivery_history) read the promotions and approvals it merges",
	"GET /api/delivery/inflight":                  "Home's Now strip, a count over what the CLI (pacto delivery environments, pacto delivery inbox) and MCP (pacto_delivery_environments, pacto_delivery_inbox) list in full",
	"GET /api/session":                            "the sign-in state and CSRF token of the dashboard's own pages; the CLI and MCP authenticate on every call",
	"GET /api/sources":                            "the dashboard's Data sources page; the CLI and MCP report each source's status in every fleet answer",
	"POST /api/refresh":                           "rebuilds the dashboard's long-lived snapshot; the CLI and MCP build a fresh snapshot on every call",
}

// ownFlags are the flags of c the mapping covers: its non-inherited flags
// except help and the fleet source flags every fleet command shares.
func ownFlags(c *cobra.Command) []string {
	shared := pflag.NewFlagSet("shared", pflag.ContinueOnError)
	addFleetSourceFlags(shared)
	var out []string
	c.NonInheritedFlags().VisitAll(func(f *pflag.Flag) {
		if sf := shared.Lookup(f.Name); f.Name != "help" && (sf == nil || sf.Usage != f.Usage) {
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

// mcpNames are "<tool>.<argument>", or the tool's name when it takes none,
// for every tool of a composed fleet and delivery server that may write, with
// every contract tool, and of an HTTP server with a registry.
func mcpNames(t *testing.T) map[string]bool {
	t.Helper()
	q := fleet.NewQuery(&fleet.FleetSnapshot{})
	svc := app.NewService(nil, nil)
	server, err := pactomcp.New("v", mcpAuthoring(newMCPCommand(svc, "v", defaultDeps()), svc), pactomcp.Modes{
		Fleet: &pactomcp.FleetMode{Src: func(context.Context) (*fleet.Query, error) { return q, nil }, Opts: pactomcp.FleetOptions{Impact: signedInImpact(t, defaultDeps()),
			Stats:    mcpStatsProvider(newMCPCommand(svc, "v", defaultDeps()), svc, true, nil),
			Audit:    &auditlog.Reader{},
			Clusters: func(context.Context) (delivery.ClusterJoinList, error) { return delivery.ClusterJoinList{}, nil }}},
		Delivery: &pactomcp.DeliveryMode{Writes: true, Reads: func(context.Context, string, url.Values) (json.RawMessage, error) { return nil, nil }, Refs: &app.Delivery{}},
	})
	expect(t, err == nil, "server: %v", err)
	res, err := sessionOn(t, server).ListTools(context.Background(), nil)
	expect(t, err == nil, "tools: %v", err)
	// pacto_create_service registers over HTTP only, with a registry.
	remote, err := pactomcp.New("v", pactomcp.Authoring{Remote: true, CreateService: remoteCreator{}}, pactomcp.Modes{})
	expect(t, err == nil, "remote server: %v", err)
	more, err := sessionOn(t, remote).ListTools(context.Background(), nil)
	expect(t, err == nil, "remote tools: %v", err)
	out := map[string]bool{}
	for _, tool := range slices.Concat(res.Tools, more.Tools) {
		props, _ := tool.InputSchema.(map[string]any)["properties"].(map[string]any)
		if len(props) == 0 {
			out[tool.Name] = true
		}
		for p := range props {
			out[tool.Name+"."+p] = true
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

// unexposedFields are the filter fields no surface takes as a parameter,
// each with why.
var unexposedFields = map[string]string{
	"MapQuery.EnvironmentOrder": "the dashboard orders environments by the Stages the signed-in person may read; the CLI and MCP list them by name and say so",
	"MapQuery.OrderWhy":         "why the environments read by name, which the dashboard reads from the Stages and the CLI and MCP leave to the default",
	"MapFocusQuery.PerColumn":   "a focus column shows 9 services at most on every surface (decision D6); only the Go API asks fewer",
	"EntityFilter.Audience":     "the dashboard resolves it from viewScope and teams (whyReaderScope); the CLI and MCP narrow with owner-key",
	"AttentionFilter.Audience":  "the dashboard resolves it from scope and teams (whyReaderScope); the CLI and MCP narrow with owner-key",
	"MapQuery.Audience":         "the dashboard resolves it from scope and teams (whyReaderScope); the CLI and MCP draw the fleet",
	"MapNodesQuery.Audience":    "the dashboard resolves it from scope and teams (whyReaderScope); the CLI and MCP page the fleet's map",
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
}

// TestFleetToolsDocListsSurfaceRows: the "One question, three surfaces" table
// in docs/fleet-tools.md names every MCP tool and dashboard route a row of
// surfaceRows names, so the hand-written table follows the harness.
func TestFleetToolsDocListsSurfaceRows(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "docs", "fleet-tools.md"))
	expect(t, err == nil, "read: %v", err)
	_, table, ok := strings.Cut(string(raw), "## One question, three surfaces")
	expect(t, ok, "docs/fleet-tools.md has no One question, three surfaces section")
	table, _, _ = strings.Cut(table, "\n## ")
	for _, r := range surfaceRows {
		tool, _, _ := strings.Cut(r.MCP, ".")
		route, _, _ := strings.Cut(r.HTTP, "?")
		route, _, _ = strings.Cut(route, " body.")
		for _, name := range []string{tool, route} {
			if name != "" && !strings.Contains(table, "`"+name+"`") {
				t.Errorf("the surfaces table in docs/fleet-tools.md does not name `%s`", name)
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
// fails the test, so the table is deny-by-default too.
var jsonRuns = map[string][]string{
	"fleet audit":             {"--oci", "oci://127.0.0.1:1/acme/x"},
	"fleet audit verify":      {"/nonexistent/audit.ndjson"},
	"accept":                  {"--dry-run", "does-not-exist"},
	"block check":             {"does-not-exist"},
	"block get":               {"oci://127.0.0.1:1/acme/x:1.0.0"},
	"block list":              {},
	"block plan":              {"service", "--start", "external:stripe"},
	"block publish":           {"service", "--start", "external:stripe"},
	"block test":              {"oci://127.0.0.1:1/acme/x:1.0.0"},
	"ci":                      {"."},
	"cluster list":            {"--registry", "127.0.0.1:1/acme/pacto-targets"},
	"cluster install":         {"--from", "argocd", "--registry", "127.0.0.1:1/acme/pacto-targets"},
	"claim":                   {"stripe", "--owner", "team-platform"},
	"declare":                 {"invoices", "--dir", "/nonexistent"},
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
	"delivery trust":          {},
	"delivery types":          {},
	"delivery undo":           {"-n", "prod", "op"},
	"evidence usage":          {"--contract", "does-not-exist"},
	"explain":                 {"does-not-exist"},
	"fleet attention":         {},
	"fleet entities":          {},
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
	"fleet versions":          {"payments"},
	"impact":                  {"does-not-exist", "does-not-exist-either"},
	"init":                    {"--plan", "."},
	"migrate":                 {"--dry-run", "does-not-exist"},
	"publish":                 {"does-not-exist"},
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
	for path, cmd := range commandTree(root) {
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
