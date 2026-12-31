package dashboard

import (
	"encoding/json"
	"net/url"
	"os"
	"slices"
	"testing"
)

// httpBudget is one dashboard read's row, in the shape of 510-S10's budget
// table (surface http): the operation, its answer bound in bytes and its
// fastest time (of 7) at 3000 and 10000 generated services, in ms. path builds the
// request a page sends over the fleet the test generates.
type httpBudget struct {
	read            string
	bytes           int
	ms3000, ms10000 int
	path            func(k scaleKeys) string
}

// scaleKeys are the entities of a generated fleet the page reads name.
type scaleKeys struct {
	service, revision, oldRevision, target, owner, offering, deep, dri, group string
	ns, stage, op, opNS                                                       string
	// repo: a repository the fleet names; services: the owner's services, as the team page's Metrics strip names them
	repo, services string
}

// ponytail: the rows live here until 510-S10's pkg/fleet/budgets.json lands
// on this branch; then they move there as surface http rows, unchanged.
var httpBudgets = []httpBudget{
	{"capabilities", 20_000, 50, 50, func(scaleKeys) string { return "/api/capabilities" }},
	{"session", 20_000, 50, 50, func(scaleKeys) string { return "/api/session" }},
	{"me", 50_000, 300, 900, func(scaleKeys) string { return "/api/me" }},
	{"fleet-overview", 250_000, 300, 900, func(scaleKeys) string { return "/api/fleet/overview" }},
	{"fleet-status", 250_000, 300, 900, func(scaleKeys) string { return "/api/fleet/status" }},
	// the served figures (pkg/facts): Home's summary, a team page's and the Metrics tiles', each memoized per snapshot
	{"get-facts", 20_000, 300, 900, func(scaleKeys) string { return "/api/facts?rows=0" }},
	{"get-facts", 50_000, 300, 900, func(k scaleKeys) string {
		return "/api/facts?keys=services.error,services.warning,findings.open,security.carriers&rows=12&team=" + url.QueryEscape(k.owner)
	}},
	{"get-facts", 50_000, 300, 900, func(scaleKeys) string {
		return "/api/facts?keys=metric.promotions,metric.leadTime,metric.changeFailures,metric.backups,metric.held&rows=0&window=30d"
	}},
	{"fleet-entities", 250_000, 300, 900, func(scaleKeys) string { return "/api/fleet/entities?kinds=service&limit=50" }},
	// The name lookup (lib/entityResolve.ts NAME_LOOKUP_LIMIT) the delivery pages send.
	{"fleet-entities", 1_000_000, 300, 900, func(scaleKeys) string { return "/api/fleet/entities?kinds=service&limit=500" }},
	{"fleet-search", 250_000, 300, 900, func(scaleKeys) string { return "/api/fleet/services?limit=50" }},
	{"fleet-attention", 250_000, 300, 900, func(scaleKeys) string { return "/api/fleet/attention?limit=50" }},
	{"fleet-map", 250_000, 1000, 1000, func(scaleKeys) string { return "/api/fleet/map" }},
	// My work's map: the fleet map scoped to the person looking.
	{"fleet-map", 250_000, 1000, 1000, func(scaleKeys) string { return "/api/fleet/map?scope=me" }},
	{"fleet-map-nodes", 300_000, 200, 200, func(k scaleKeys) string { return "/api/fleet/map/nodes?group=" + url.QueryEscape(k.group) }},
	{"fleet-map-focus", 60_000, 100, 100, func(k scaleKeys) string { return "/api/fleet/map/focus?hops=2&service=" + url.QueryEscape(k.service) }},
	{"fleet-entity-detail", 250_000, 300, 900, func(k scaleKeys) string { return "/api/fleet/entities/service?key=" + url.QueryEscape(k.service) }},
	// The owner page's read: its attention walks every service's owner claims.
	{"fleet-entity-detail", 250_000, 300, 900, func(k scaleKeys) string { return "/api/fleet/entities/owner?key=" + url.QueryEscape(k.owner) }},
	{"fleet-service-detail", 250_000, 300, 900, func(k scaleKeys) string { return "/api/fleet/service?key=" + url.QueryEscape(k.service) }},
	{"fleet-target-detail", 250_000, 300, 900, func(k scaleKeys) string { return "/api/fleet/target?key=" + url.QueryEscape(k.target) }},
	{"fleet-revision-document", 250_000, 300, 900, func(k scaleKeys) string {
		return "/api/fleet/revisions/document?path=pacto.yaml&key=" + url.QueryEscape(k.revision)
	}},
	{"fleet-neighborhood", 250_000, 300, 900, func(k scaleKeys) string {
		return "/api/fleet/neighborhood?kind=service&key=" + url.QueryEscape(k.service)
	}},
	{"fleet-graph", 250_000, 300, 900, func(k scaleKeys) string { return "/api/fleet/services/" + url.PathEscape(k.service) + "/graph" }},
	{"fleet-versions", 250_000, 300, 900, func(k scaleKeys) string { return "/api/fleet/versions?offering=" + url.QueryEscape(k.offering) }},
	{"fleet-providers", 250_000, 300, 900, func(scaleKeys) string { return "/api/fleet/providers" }},
	{"fleet-feed", 250_000, 300, 900, func(scaleKeys) string { return "/api/fleet/feed" }},
	{"fleet-history", 250_000, 300, 900, func(k scaleKeys) string { return "/api/fleet/history?service=" + url.QueryEscape(k.deep) }},
	{"fleet-compare", 250_000, 300, 900, func(k scaleKeys) string {
		return "/api/fleet/compare?a=first&b=latest&service=" + url.QueryEscape(k.deep)
	}},
	{"fleet-team", 250_000, 300, 900, func(k scaleKeys) string { return "/api/fleet/team?owner=" + url.QueryEscape(k.owner) }},
	{"fleet-person", 250_000, 300, 900, func(k scaleKeys) string { return "/api/fleet/people/" + url.PathEscape(k.dri) }},
	{"get-sources", 250_000, 300, 900, func(scaleKeys) string { return "/api/sources" }},
	{"get-stats", 250_000, 300, 900, func(scaleKeys) string { return "/api/stats" }},
	// The Overview's read.
	{"get-stats", 250_000, 300, 900, func(scaleKeys) string { return "/api/stats?window=90d" }},
	{"get-audit", 250_000, 300, 900, func(scaleKeys) string { return "/api/audit?limit=100" }},
	{"get-audit", 250_000, 300, 900, func(k scaleKeys) string {
		return "/api/audit?action=approved,promoted&object=" + url.QueryEscape(k.service)
	}},
	{"export-audit", 4_000_000, 1000, 3000, func(scaleKeys) string { return "/api/audit/export?action=promoted" }},
	// The vulnerability page's read: one page of the revisions an advisory affects.
	{"fleet-affected", 250_000, 300, 900, func(scaleKeys) string { return "/api/fleet/affected?query=CVE-2026-0001&pageSize=50" }},
	{"get-stats-records", 250_000, 300, 900, func(scaleKeys) string { return "/api/stats/records?metric=clear" }},
	// The entity pages' reads the x100 stress leg drew past its budget (round 6): a repository's page, a team's
	// repositories and Metrics strip, a service's error budget and its run records strip.
	{"fleet-entities", 250_000, 300, 900, func(k scaleKeys) string {
		return "/api/fleet/entities?kinds=repository&limit=50&name=" + url.QueryEscape(k.repo)
	}},
	{"fleet-entity-detail", 250_000, 300, 900, func(k scaleKeys) string { return "/api/fleet/entities/repository?key=" + url.QueryEscape(k.repo) }},
	{"fleet-entities", 250_000, 300, 900, func(k scaleKeys) string {
		return "/api/fleet/entities?kinds=repository&limit=30&ownerKey=" + url.QueryEscape(k.owner)
	}},
	{"fleet-service-detail", 250_000, 300, 900, func(k scaleKeys) string {
		return "/api/fleet/service?errorBudget=true&key=" + url.QueryEscape(k.service)
	}},
	{"get-stats-records", 250_000, 300, 900, func(k scaleKeys) string {
		return "/api/stats/records?window=90d&metric=changes&services=" + url.QueryEscape(k.services)
	}},
	{"get-stats-records", 250_000, 300, 900, func(k scaleKeys) string {
		return "/api/stats/records?metric=unverified&limit=5&service=" + url.QueryEscape(k.service)
	}},
	// Delivery reads, behind the large fake world of scale_test.go.
	{"delivery-caller", 20_000, 50, 50, func(scaleKeys) string { return "/api/delivery/caller" }},
	{"delivery-inbox", 250_000, 300, 900, func(scaleKeys) string { return "/api/delivery/inbox" }},
	{"delivery-inflight", 20_000, 300, 900, func(scaleKeys) string { return "/api/delivery/inflight" }},
	{"delivery-breakglass", 20_000, 300, 900, func(scaleKeys) string { return "/api/delivery/breakglass" }},
	{"delivery-environments", 250_000, 300, 900, func(scaleKeys) string { return "/api/delivery/environments" }},
	{"delivery-autonomy", 250_000, 300, 900, func(scaleKeys) string { return "/api/delivery/autonomy" }},
	{"delivery-published", 250_000, 300, 900, func(scaleKeys) string { return "/api/delivery/published" }},
	{"delivery-trust", 250_000, 300, 900, func(scaleKeys) string { return "/api/delivery/trust" }},
	{"delivery-history", 250_000, 300, 900, func(scaleKeys) string { return "/api/delivery/history" }},
	{"delivery-refusals", 250_000, 300, 900, func(scaleKeys) string { return "/api/delivery/refusals" }},
	{"delivery-lifecycle", 250_000, 300, 900, func(k scaleKeys) string {
		return "/api/delivery/lifecycle?version=1.0.0&service=" + url.QueryEscape(k.stage)
	}},
	{"delivery-steps", 250_000, 300, 900, func(k scaleKeys) string { return "/api/delivery/steps?service=" + url.QueryEscape(k.stage) }},
	{"delivery-steps", 250_000, 300, 900, func(k scaleKeys) string { return "/api/delivery/steps?namespace=" + k.opNS + "&operation=" + k.op }},
	// the fleet-wide step reads: Home's waits, pacto delivery steps --blocked and pacto_delivery_steps blocked (blocked), and
	// the Delivery board's held chips (held)
	{"delivery-steps", 1_000_000, 300, 900, func(scaleKeys) string { return "/api/delivery/steps?blocked=true" }},
	{"delivery-steps", 1_000_000, 300, 900, func(scaleKeys) string { return "/api/delivery/steps?held=true" }},
	{"delivery-progress", 250_000, 300, 900, func(k scaleKeys) string { return "/api/delivery/progress?namespace=" + k.ns + "&stage=" + k.stage }},
	{"delivery-blame", 250_000, 300, 900, func(k scaleKeys) string { return "/api/delivery/blame?namespace=" + k.ns + "&stage=" + k.stage }},
	{"delivery-undo", 250_000, 300, 900, func(k scaleKeys) string { return "/api/delivery/undo?namespace=" + k.opNS + "&name=" + k.op }},
	{"delivery-operation", 250_000, 300, 900, func(k scaleKeys) string { return "/api/delivery/operations/" + k.opNS + "/" + k.op }},
}

// notPageReads are the GET operations no fleet page reads, each with why.
var notPageReads = map[string]string{
	"health":              "liveness probe",
	"live-stream":         "the event stream that says when to reread: it carries no fleet volume, each page read it triggers has its own row",
	"fleet-federation":    "what a parent installation reads from this one with its fleet-read token: this installation's own summary by domain, no page read",
	"fleet-installations": "the child installations a parent reads: sized by installations, never by services",
	// ponytail: the scale fixture has no OpenCost source, so the cost read answers unknown there; a budget row arrives with a cost fixture.
	"fleet-cost":                 "the OpenCost read (508-S9 cost): one page of services by cost, unknown on the scale fixture, which has no cost source",
	"metrics":                    "Prometheus scrape",
	"fleet-snapshot":             "the whole snapshot as a download, sized by the fleet by design",
	"get-fleet-clusters-install": "an install manifest for one cluster, no fleet volume",
	"fleet-impact":               "forwards to the impact provider of the host (internal/cli), which resolves bundles; its budget is the pacto_impact row",
	"get-fleet-clusters":         "the member clusters of a hub, read from its registry: sized by clusters, never by services",
	"delivery-record":            "one signed record by id, no fleet volume",
	"get-diff":                   "legacy doc-export host (pacto doc --format html), served from bundles",
	"get-global-graph":           "legacy doc-export host (pacto doc --format html), served from bundles",
	"list-services":              "legacy doc-export host (pacto doc --format html), served from bundles",
	"get-service":                "legacy doc-export host (pacto doc --format html), served from bundles",
	"get-service-dependents":     "legacy doc-export host (pacto doc --format html), served from bundles",
	"get-service-refs":           "legacy doc-export host (pacto doc --format html), served from bundles",
	"get-service-sources":        "legacy doc-export host (pacto doc --format html), served from bundles",
	"get-service-versions":       "legacy doc-export host (pacto doc --format html), served from bundles",
	"get-service-version":        "legacy doc-export host (pacto doc --format html), served from bundles",
	"block-list":                 "the building blocks of the configured catalogs, sized by the catalog, never by services",
	"block-get":                  "one building block by reference, no fleet volume",
	"block-attachments":          "the attachments the catalog in view allows, sized by its offerings, never by services",
	"block-connection":           "what one offering's claim gives the workload: its producers file's keys, never sized by services",
	"block-preview-state":        "one preview's boxes and connections: the services it runs and the offerings they consume, never the whole fleet",
	"fleet-related":              "its time and byte budget is TestFleetRelatedBudget, over the same fleet sizes",
	"agent-prompt":               "one copy-ready prompt for one problem or scope, no fleet volume",
	"agent-tools":                "the fixed list of MCP tool names this version registers, no fleet volume",
	"door":                       "the ways in from nothing, read from one recipe block, no fleet volume",
	"connect":                    "how an agent connects to this dashboard's MCP endpoint, no fleet volume",
	"delivery-adoptions":         "the GitOps objects that declare a step, read from the cluster: sized by declared objects, never by services",
	"delivery-day2-facts":        "one Stage's workload, pod quota and backups (at most 20), no fleet volume",
	"delivery-logs":              "the newest lines of at most 10 pods of one service, no fleet volume",
	"fleet-backups":              "one data box of one service's newest revision: its policy and at most 20 runs, no fleet volume",
	"refusal-words":              "the refusal catalog's fixed words, never sized by the fleet",
	"field-rules":                "constant bounds and source-field labels, never sized by the fleet",
	"block-host-suggestion":      "one host from the request's own values, never sized by the fleet",
	"fleet-gateway-fit":          "one gateway's newest revision against one service's addresses, never sized by services",
	"fleet-prerequisites":        "one revision of one service: its configurations and the gateways its routes name, never sized by services",
	"block-drafts":               "one cursor page of the pending agent drafts in the drafts repository, sized by drafts, never by services",
}

// TestEveryDashboardReadHasABudgetRow: every GET operation of the dashboard
// API has a budget row or a reason it is no page read, and no row names an
// operation that is gone.
func TestEveryDashboardReadHasABudgetRow(t *testing.T) {
	var doc struct {
		Paths map[string]map[string]struct {
			OperationID string `json:"operationId"`
		} `json:"paths"`
	}
	b, err := os.ReadFile("frontend/src/lib/generated/openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	var gets []string
	for _, ops := range doc.Paths {
		if op, ok := ops["get"]; ok {
			gets = append(gets, op.OperationID)
		}
	}
	rows := map[string]bool{}
	for _, r := range httpBudgets {
		rows[r.read] = true
		if !slices.Contains(gets, r.read) {
			t.Errorf("budget row %s names no GET operation", r.read)
		}
	}
	for _, id := range gets {
		if !rows[id] && notPageReads[id] == "" {
			t.Errorf("GET %s has no budget row and no reason it is no page read", id)
		}
	}
}
