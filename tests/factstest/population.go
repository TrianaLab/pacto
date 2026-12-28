package factstest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/words"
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
//   - one population is one key by its rows, whatever the keys are named
//     (samePopulation): no object key answers, object for object, what a view
//     key answers in the scope that names the object (owner.stages of a team
//     is delivery.stages in the team's scope), and no object a key narrows
//     by selects what another key counts (services with object problems| is
//     services.problem);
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
			t.Errorf("%s %+v page at %d: total %d more %v over %s", k, s, off, p.Total, p.More, words.Count(len(f.Rows), "row", "rows"))
			return
		}
	}
	if !slices.Equal(got, f.Rows) {
		t.Errorf("%s %+v: its pages are not its rows", k, s)
	}
}

// samePopulation fails two keys that answer one population: their rows are
// equal on every subject both answer, over at least two subjects with
// different, non-empty rows (so neither a single subject nor an empty fixture
// passes for one population). It compares by rows and unit, never by name:
//   - an object key read for object o against every view key of its unit in
//     the scope whose team, domain, environment or cluster is o;
//   - a key that takes any object, read with each sampled object in each view
//     scope, against every other key of its unit in that same scope.
func samePopulation(t *testing.T, in facts.Input, sc Scopes) {
	t.Helper()
	memo := map[string]*facts.Fact{}
	rows := func(k string, s facts.Scope) ([]string, bool) {
		id := k + fmt.Sprint(s)
		f, ok := memo[id]
		if !ok {
			if got, err := facts.Compute(in, k, s); err == nil && got.Known {
				f = &got
			}
			memo[id] = f
		}
		if f == nil {
			return nil, false
		}
		return slices.Sorted(slices.Values(f.Rows)), true
	}
	// one pairing: a's and b's rows on each subject, a and b one population when they agree on all of them
	same := func(pairs [][2]func() ([]string, bool)) bool {
		distinct := map[string]bool{}
		for _, p := range pairs {
			ra, oka := p[0]()
			rb, okb := p[1]()
			if !oka || !okb {
				continue
			}
			if !slices.Equal(ra, rb) {
				return false
			}
			if len(ra) > 0 {
				distinct[strings.Join(ra, "\x00")] = true
			}
		}
		return len(distinct) >= 2
	}
	keys := facts.Keys()
	defOf := func(k string) facts.Def { d, _ := facts.Lookup(k); return d }
	fields := map[string]func(string) facts.Scope{
		"team":    func(o string) facts.Scope { return facts.Scope{Team: o} },
		"domain":  func(o string) facts.Scope { return facts.Scope{Domain: o} },
		"env":     func(o string) facts.Scope { return facts.Scope{Env: o} },
		"cluster": func(o string) facts.Scope { return facts.Scope{Cluster: o} },
	}
	inView := map[string]bool{}
	for _, s := range sc.View {
		inView[fmt.Sprint(s)] = true
	}
	for _, k := range keys {
		d := defOf(k)
		if !slices.Contains(d.Scopes, "object") || len(sc.Objects[k]) == 0 {
			continue
		}
		for _, v := range keys {
			dv := defOf(v)
			if v == k || dv.Unit != d.Unit || slices.Contains(dv.Scopes, "object") && !dv.AnyObject {
				continue
			}
			for _, field := range slices.Sorted(maps.Keys(fields)) {
				if !slices.Contains(dv.Scopes, field) {
					continue
				}
				var pairs [][2]func() ([]string, bool)
				for _, o := range sc.Objects[k] {
					if s := fields[field](o); inView[fmt.Sprint(s)] {
						pairs = append(pairs, [2]func() ([]string, bool){func() ([]string, bool) { return rows(k, facts.Scope{Object: o}) }, func() ([]string, bool) { return rows(v, s) }})
					}
				}
				if same(pairs) {
					t.Errorf("one population, two keys: %s of an object is %s in the scope of that %s, row for row; read %s in that scope", k, v, field, v)
				}
			}
		}
	}
	for _, k := range keys {
		d := defOf(k)
		if !d.AnyObject {
			continue
		}
		for _, o := range sc.Objects[k] {
			for _, v := range keys {
				dv := defOf(v)
				if v == k || dv.Unit != d.Unit || slices.Contains(dv.Scopes, "object") && !dv.AnyObject {
					continue
				}
				var pairs [][2]func() ([]string, bool)
				for _, s := range sc.View {
					if s.Window != "" || s.Service != "" || !takes(d, s) || !takes(dv, s) {
						continue
					}
					with := s
					with.Object = o
					pairs = append(pairs, [2]func() ([]string, bool){func() ([]string, bool) { return rows(k, with) }, func() ([]string, bool) { return rows(v, s) }})
				}
				if same(pairs) {
					t.Errorf("one population, two keys: %s with object %q is %s, row for row; read %s", k, o, v, v)
				}
			}
		}
	}
}
