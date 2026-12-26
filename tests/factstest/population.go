package factstest

import (
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/facts"
)

// viewSubjects are the things a view scope narrows a figure to: a key named
// after one of them and a population (team.services, environment.services)
// keys the population by the page that shows it, never by what it counts.
var viewSubjects = []string{"team", "domain", "cluster", "environment", "env", "owner"}

// CheckOnePopulation holds the registry to one key per population (RC12):
//   - no key is a population keyed by a surface: <subject>.<population> where
//     population is itself a key (team.services beside services: the team page
//     read one and the figure beside it the other, 31 against 32), and no
//     <population>.by<Scope> (services.byEnv) beside the population that takes
//     that scope. A team's, a domain's, a cluster's and an environment's
//     population is the one key in that scope;
//   - over every subject of the fixture (the fleet and each team, domain,
//     environment and cluster), the services a page about it lists (services in
//     its scope) are the declared and inferred services the figures beside them
//     count, row for row;
//   - the drill rows are the figure: the pages of every fact (facts.Page, the
//     dashboard's offset and rows) are its rows in order, every page carries the
//     figure's total, and More is set on every page but the last.
func CheckOnePopulation(t *testing.T, in facts.Input, sc Scopes) {
	t.Helper()
	keys := facts.Keys()
	for _, k := range keys {
		if at := strings.Index(k, "."); at > 0 && slices.Contains(viewSubjects, k[:at]) && slices.Contains(keys, k[at+1:]) {
			t.Errorf("one population, two keys: %s is %s keyed by the %s page; read %s in that scope", k, k[at+1:], k[:at], k[at+1:])
		}
		if at := strings.LastIndex(k, ".by"); at > 0 && slices.Contains(keys, k[:at]) {
			t.Errorf("one population, two keys: %s is %s keyed by a scope; read %s in that scope", k, k[:at], k[:at])
		}
	}
	for _, s := range sc.View {
		if s.Window != "" || s.Service != "" {
			continue
		}
		rows := func(k string) []string {
			f, err := facts.Compute(in, k, s)
			if err != nil {
				t.Fatalf("%s %+v: %v", k, s, err)
			}
			return f.Rows
		}
		if !same(rows("services"), union(rows("services.declared"), rows("services.inferred"))) {
			t.Errorf("%+v: the services its page lists are not the declared and inferred services its figures count", s)
		}
	}
	for _, k := range keys {
		d, _ := facts.Lookup(k)
		for _, s := range append(slices.Clone(sc.View), objectScopes(sc)...) {
			if s.Object != "" && !slices.Contains(sc.Objects[k], s.Object) || s.Object == "" && (!takes(d, s) || slices.Contains(d.Scopes, "object") && !d.AnyObject) {
				continue
			}
			if f, err := facts.Compute(in, k, s); err == nil {
				checkPages(t, k, s, f)
			}
		}
	}
}

// checkPages holds facts.Page to f: its pages, read from offset 0 a page at a
// time, are f's rows in order, and More is set on every page but the last.
func checkPages(t *testing.T, k string, s facts.Scope, f facts.Fact) {
	per := max(1, len(f.Rows)/3)
	var got []string
	for off := 0; off == 0 || off < len(f.Rows); off += per {
		p := facts.Page(f, off, per)
		got = append(got, p.Rows...)
		if p.Total != f.Total || p.More != (off+len(p.Rows) < f.Total) {
			t.Errorf("%s %+v page at %d: total %d more %v over %d rows", k, s, off, p.Total, p.More, len(f.Rows))
			return
		}
	}
	if !slices.Equal(got, f.Rows) {
		t.Errorf("%s %+v: its pages are not its rows", k, s)
	}
}
