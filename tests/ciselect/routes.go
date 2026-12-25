package main

import (
	"fmt"
	"gopkg.in/yaml.v3"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// routeViews is the dashboard's hash router (src/app/router.ts AREAS), by
// route: the first segment of a #/ URL ("" is Home), or "<segment>/*/<third>"
// when a sub-page of another area's entity is its own area, and the area
// (src/app/views/<area>/) that renders it. TestRouteViewsAreTheRouter keeps it
// equal to AREAS; generate fails on an area no route names and on a route a
// spec opens that this table lacks, so neither can be missed.
var routeViews = map[string][]string{
	"":                    {"home"},
	"changes":             {"changes"},
	"services/*/changes":  {"changes"},
	"services/*/data":     {"entity"},
	"externals/*/changes": {"changes"},
	"build":               {"arrives"},
	"settings":            {"arrives"},
	"vulnerabilities":     {"arrives"},
	"repositories":        {"arrives"},
	"offerings":           {"offerings"},
	"golden-paths":        {"offerings"},
	"interfaces":          {"offerings"},
	"adapters":            {"offerings"},
	"services":            {"entity"},
	"targets":             {"entity"},
	"externals":           {"entity"},
	"teams":               {"entity"},
	"people":              {"entity"},
	"domains":             {"entity"},
	"clusters":            {"entity"},
	"metrics":             {"ops"},
	"audit":               {"ops"},
	"sources":             {"ops"},
	"delivery":            {"delivery"},
	"stages":              {"delivery"},
	// Deleted addresses and the superseded #/fleet scheme: the router's
	// REDIRECTS land each on the page that answers it now.
	"fleet":    {"home"},
	"me":       {"home"},
	"graph":    {"home"},
	"welcome":  {"home"},
	"glossary": {"home"},
	"feed":     {"ops"},
	"owners":   {"entity"},
	"connect":  {"arrives"},
	"registry": {"ops"},
	"diff":     {"entity"},
}

// hashRe finds the #/ routes a spec opens, by their first two segments.
var hashRe = regexp.MustCompile(`#/([a-z][a-z0-9-]*)(?:/[^/?'"` + "`" + `\s]+/([a-z][a-z0-9-]*))?`)

// routeKey is the table's route for a URL's first and third segments, "" when
// the table has none.
func routeKey(first, third string) string {
	if _, ok := routeViews[first+"/*/"+third]; ok && third != "" {
		return first + "/*/" + third
	}
	if _, ok := routeViews[first]; ok {
		return first
	}
	return ""
}

// hashRoute is the table's route for a whole #/ address: "" for Home.
func hashRoute(hash string) string {
	path, _, _ := strings.Cut(strings.TrimPrefix(hash, "#"), "?")
	seg := strings.Split(strings.Trim(path, "/"), "/")
	if len(seg) > 2 {
		if r := routeKey(seg[0], seg[2]); r != "" {
			return r
		}
	}
	return routeKey(seg[0], "")
}

// checkAreas fails on an area directory no route names and on a route naming
// an area that does not exist.
func checkAreas(root string) error {
	dirs, err := os.ReadDir(filepath.Join(root, frontend, viewsDir))
	if err != nil {
		return err
	}
	named := map[string]bool{}
	for _, vs := range routeViews {
		for _, v := range vs {
			named[v] = true
		}
	}
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		if !named[d.Name()] {
			return fmt.Errorf("%s%s is an area on no route of tests/ciselect/routes.go (routeViews)", viewsDir, d.Name())
		}
		delete(named, d.Name())
	}
	if len(named) > 0 {
		return fmt.Errorf("tests/ciselect/routes.go names areas %s lacks: %v", viewsDir, slices.Sorted(maps.Keys(named)))
	}
	return nil
}

// specRoutes maps every route to the browser specs that open it; a spec that
// names none is in AnyRoute.
func specRoutes(root string) (map[string]routeSpecs, []string, error) {
	e2e := filepath.Join(root, frontend, "e2e")
	specs, err := filepath.Glob(filepath.Join(e2e, "*.spec.ts"))
	if err != nil {
		return nil, nil, err
	}
	routes := map[string]routeSpecs{}
	for r, vs := range routeViews {
		routes[r] = routeSpecs{Views: vs, Specs: []string{}}
	}
	if err := checkAreas(root); err != nil {
		return nil, nil, err
	}
	anyRoute := []string{}
	for _, f := range specs {
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, nil, err
		}
		spec := path.Join("e2e", filepath.Base(f))
		mm := hashRe.FindAllStringSubmatch(string(b), -1)
		if len(mm) == 0 {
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

// journeyAreas maps each area to the use cases whose journeys walk its routes:
// a use case's routes (e2e-functional/route-map.yaml, by id, at their
// dashboard address) and the extra crawl routes it owns
// (e2e-functional/extra-routes.yaml).
func journeyAreas(root string) (map[string][]string, error) {
	type route struct {
		ID        string `yaml:"id"`
		Dashboard string `yaml:"dashboard"`
		UC        string `yaml:"uc"`
	}
	var parity, extra struct {
		Routes []route `yaml:"routes"`
	}
	var cat struct {
		UseCases []struct {
			ID     string   `yaml:"id"`
			Routes []string `yaml:"routes"`
		} `yaml:"usecases"`
	}
	for f, v := range map[string]any{"e2e-functional/route-map.yaml": &parity, "e2e-functional/extra-routes.yaml": &extra, "e2e-functional/use-cases.yaml": &cat} {
		b, err := os.ReadFile(filepath.Join(root, frontend, f))
		if err != nil {
			return nil, err
		}
		if err := yaml.Unmarshal(b, v); err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
	}
	areas := func(hash string) ([]string, error) {
		vs, ok := routeViews[hashRoute(hash)]
		if !ok {
			return nil, fmt.Errorf("%s is a route tests/ciselect/routes.go (routeViews) lacks", hash)
		}
		return vs, nil
	}
	at := map[string][]string{}
	for _, r := range parity.Routes {
		vs, err := areas(r.Dashboard)
		if err != nil {
			return nil, fmt.Errorf("parity route %s: %w", r.ID, err)
		}
		at[r.ID] = vs
	}
	out := map[string][]string{}
	add := func(area, uc string) {
		if !slices.Contains(out[area], uc) {
			out[area] = append(out[area], uc)
		}
	}
	for _, uc := range cat.UseCases {
		for _, id := range uc.Routes {
			for _, a := range at[id] {
				add(a, uc.ID)
			}
		}
	}
	for _, r := range extra.Routes {
		vs, err := areas(r.Dashboard)
		if err != nil {
			return nil, fmt.Errorf("extra route %s: %w", r.ID, err)
		}
		for _, a := range vs {
			add(a, r.UC)
		}
	}
	for a := range out {
		slices.Sort(out[a])
	}
	return out, nil
}
