package main

import (
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// routeViews is the dashboard's hash router (src/lib/router.ts and the views
// App.svelte renders for it), by route: the first one or two path segments of
// a #/ URL, and every view a URL under it can render. An unknown second
// segment falls back to its first (#/fleet/x renders the overview, as the
// router does). generate fails on a view no route names and on a route a
// spec opens that this table lacks, so neither can be missed.
var routeViews = map[string][]string{
	"fleet":                 {"FleetOverview"},
	"fleet/attention":       {"FleetOverview"},
	"fleet/graph":           {"GraphView"},
	"fleet/changes":         {"ChangeAnalysisView"},
	"fleet/impact":          {"ChangeAnalysisView"},
	"fleet/services":        {"FleetOverview", "RepositoryLensView", "FleetEntityView"},
	"fleet/revisions":       {"FleetEntityListView", "FleetEntityView"},
	"fleet/targets":         {"FleetEntityListView", "FleetEntityView"},
	"fleet/externals":       {"FleetOverview", "FleetEntityView"},
	"fleet/owners":          {"FleetOverview", "FleetEntityView"},
	"fleet/sources":         {"FleetSourcesView", "FleetEntityView"},
	"fleet/domains":         {"FleetOverview", "FleetEntityView"},
	"fleet/offerings":       {"FleetOfferingsView", "FleetEntityView"},
	"fleet/golden-paths":    {"FleetGoldenPathsView"},
	"fleet/environments":    {"FleetEntityView"},
	"fleet/repositories":    {"FleetEntityView"},
	"fleet/feed":            {"FeedView"},
	"fleet/people":          {"PersonView"},
	"fleet/clusters":        {"ClusterView"},
	"delivery":              {"DeliveryInboxView"},
	"delivery/inbox":        {"DeliveryInboxView"},
	"delivery/environments": {"DeliveryEnvironmentsView"},
	"delivery/autonomy":     {"DeliveryAutonomyView"},
	"delivery/changes":      {"DeliveryChangeView"},
	"delivery/history":      {"DeliveryHistoryView"},
	"delivery/publish":      {"DeliveryPublishView"},
	"delivery/stages":       {"StageView"},
	// The offline `pacto doc` export's routes, and their redirects on a
	// Fleet host.
	"services":     {"ServiceListView", "ServiceDetailView", "DiffView", "LegacyEntityRedirect"},
	"diff":         {"DiffView"},
	"graph":        {"GraphPageView"},
	"readiness":    {"ReadinessView"},
	"owners":       {"OwnersView", "OwnerDetailView", "LegacyEntityRedirect"},
	"metrics":      {"FleetMetricsView"},
	"metrics/runs": {"RunsView"},
	"audit":        {"AuditView"},
	"build":        {"BuildView"},
	"glossary":     {"GlossaryView"},
	"me":           {"MyWorkView"},
	"settings":     {"SettingsView"},
	"impact":       {"ChangeAnalysisView"},
	"repositories": {"FleetEntityView"},
	// No such route: the router says so.
	"traces": {"NotFoundView"},
	// Pages only the port (next.html) serves: index.html says they are not
	// found, and a port source (src/app, src/kit) is on no view, so it runs
	// every shard.
	"sources":         {"NotFoundView"},
	"vulnerabilities": {"NotFoundView"},
}

// hashRe finds the #/ routes a spec opens, by their first two segments.
var hashRe = regexp.MustCompile(`#/([a-z][a-z0-9-]*)(?:/([a-z][a-z0-9-]*))?`)

// routeKey is the table's route for a URL's first segments, "" when the
// table has none.
func routeKey(first, second string) string {
	if _, ok := routeViews[first+"/"+second]; ok && second != "" {
		return first + "/" + second
	}
	if _, ok := routeViews[first]; ok {
		return first
	}
	return ""
}

// specRoutes maps every route to the browser specs that open it; a spec that
// names none, or walks the layout gate's ROUTES, is in AnyRoute.
func specRoutes(root string) (map[string]routeSpecs, []string, error) {
	e2e := filepath.Join(root, frontend, "e2e")
	specs, err := filepath.Glob(filepath.Join(e2e, "*.spec.ts"))
	if err != nil {
		return nil, nil, err
	}
	views, err := filepath.Glob(filepath.Join(root, frontend, viewsDir, "*.svelte"))
	if err != nil {
		return nil, nil, err
	}
	named := map[string]bool{}
	routes := map[string]routeSpecs{}
	for r, vs := range routeViews {
		routes[r] = routeSpecs{Views: vs, Specs: []string{}}
		for _, v := range vs {
			named[v] = true
		}
	}
	for _, v := range views {
		if name := strings.TrimSuffix(filepath.Base(v), ".svelte"); !named[name] {
			return nil, nil, fmt.Errorf("%s%s.svelte is on no route of tests/ciselect/routes.go (routeViews)", viewsDir, name)
		}
		delete(named, strings.TrimSuffix(filepath.Base(v), ".svelte"))
	}
	if len(named) > 0 {
		return nil, nil, fmt.Errorf("tests/ciselect/routes.go names views src/views lacks: %v", slices.Sorted(maps.Keys(named)))
	}
	anyRoute := []string{}
	for _, f := range specs {
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, nil, err
		}
		spec := path.Join("e2e", filepath.Base(f))
		mm := hashRe.FindAllStringSubmatch(string(b), -1)
		if len(mm) == 0 || regexp.MustCompile(`\bROUTES\b`).Match(b) {
			anyRoute = append(anyRoute, spec)
			continue
		}
		for _, m := range mm {
			r := routeKey(m[1], m[2])
			if r == "" {
				return nil, nil, fmt.Errorf("%s opens %s, a route tests/ciselect/routes.go (routeViews) lacks", spec, m[0])
			}
			if !slices.Contains(routes[r].Specs, spec) {
				routes[r] = routeSpecs{Views: routes[r].Views, Specs: append(routes[r].Specs, spec)}
			}
		}
	}
	return routes, anyRoute, nil
}
