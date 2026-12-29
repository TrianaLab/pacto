package main

import (
	"context"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/tests/factstest"
)

// TestRelatedFactsAgree is rule 7 (unified audit round 17, "related facts agree") on the server: every relation the
// facts registry declares (facts.Relations: a sum and its parts, a share and its whole, a problem and the To do that asks
// it or the owners who fix it, the version a service runs and the status that names it) holds over the demo fleet and its
// scale fixture, for every persona of the Switch person menu and each one's view-only twin, on every scope its pages read
// it over: the fleet, each team, domain, environment and cluster, each service's slice, each service, each advisory and
// the Audit log under each team. The behavioural detector's rule 7 holds every rendered page to the same list.
func TestRelatedFactsAgree(t *testing.T) {
	for _, fx := range []struct {
		name string
		sc   demoScale
	}{{"demo", nil}, {"scale", demoScale{"services": 120, "ladders": 4, "envs": 6}}} {
		t.Run(fx.name, func(t *testing.T) {
			was := scale
			t.Cleanup(func() { scale = was })
			scale = fx.sc
			now := demoNow()
			set, err := demoStats(now, nil)
			if err != nil {
				t.Fatal(err)
			}
			read, err := set(context.Background(), nil)
			if err != nil {
				t.Fatal(err)
			}
			srv, _, w := reachDemoWith(t, func(o *dashboard.Options, w *storyWorld) {
				w.delivery.wire(o)
				o.Stats, o.Now = set, func() time.Time { return now }
			})
			q := w.fold.cur.Load()
			names := slices.Sorted(maps.Keys(personas))
			addViewOnlyTwins(t, names)
			held := map[string]int{}
			for _, name := range names {
				for _, twin := range []string{name, name + "~view-only"} {
					if err := w.delivery.SetPersona(twin, false); err != nil {
						t.Fatal(err)
					}
					in := facts.Input{Q: q, Live: srv.FactsLive(context.Background(), q), Records: facts.RecordsOver(q, read, now)}
					holdRelations(t, in, twin, held)
				}
			}
			for _, r := range facts.Relations() {
				// a flow relation computes no figure and an unmoved one compares two moments (TestPreviewNeverMovesLiveFacts
				// holds it across a preview it starts): every other one is judged over some scope here
				if held[r.ID] == 0 && !r.IsFlow() && r.Kind != facts.RelUnmoved {
					t.Errorf("%s held over no scope of the %s fixture: the property held over nothing", r.ID, fx.name)
				}
			}
		})
	}
}

// holdRelations holds every relation that computes a figure over each of its
// scopes in, as persona twin reads it, reporting each broken one and
// counting in held the scopes it judged.
func holdRelations(t *testing.T, in facts.Input, twin string, held map[string]int) {
	t.Helper()
	for _, r := range facts.Relations() {
		if r.IsFlow() {
			continue // a flow relation computes no figure: its Guard holds it (TestRelationsAreEnforced)
		}
		for _, s := range relationScopes(t, in, r) {
			bad, judged, err := r.Hold(in, s)
			if err != nil {
				t.Fatalf("%s as %s: %v", r.ID, twin, err)
			}
			if judged { // a scope where r does not apply (unknown, refused, out of scope) checked nothing
				held[r.ID]++
			}
			for _, b := range bad {
				t.Errorf("as %s: %s", twin, b)
			}
		}
	}
}

// relationScopes are the scopes r holds over in the demo: its pages' scopes (factstest.ScopesOf), each team's and the
// narrative's services' slices for a view relation, the caller's own and every Stage for a person relation, the windows a metric reads, every service for a service relation, every
// advisory for an advisory one, every environment for an environment one and the Audit log under each team for an audit
// one.
func relationScopes(t *testing.T, in facts.Input, r facts.Relation) []facts.Scope {
	t.Helper()
	sc := factstest.ScopesOf(t, in.Q, 8)
	switch r.On {
	case "person":
		return personScopes(t, in, r)
	case "service":
		return serviceScopes(in)
	case "advisory":
		return advisoryScopes(t, in)
	case "service-slice":
		var out []facts.Scope
		for _, n := range narrative {
			out = append(out, facts.Scope{Service: n})
		}
		return out
	case "environment":
		return environmentScopes(sc.View)
	case "audit":
		return auditScopes(sc.View)
	}
	return viewScopes(sc.View, r)
}

// serviceScopes is every non-template service of the demo, once each, by name.
func serviceScopes(in facts.Input) []facts.Scope {
	var out []facts.Scope
	for _, sv := range in.Q.SnapshotForSerialization().Services {
		if !sv.Template && sv.Name != "" {
			out = append(out, facts.Scope{Object: sv.Name})
		}
	}
	slices.SortFunc(out, func(a, b facts.Scope) int { return strings.Compare(a.Object, b.Object) })
	return slices.CompactFunc(out, func(a, b facts.Scope) bool { return a.Object == b.Object })
}

// advisoryScopes is every advisory security.advisories lists.
func advisoryScopes(t *testing.T, in facts.Input) []facts.Scope {
	t.Helper()
	f, err := facts.Compute(in, "security.advisories", facts.Scope{})
	if err != nil {
		t.Fatal(err)
	}
	var out []facts.Scope
	for _, row := range f.Rows {
		v, err := url.ParseQuery(row) // each row is the advisory as a query string, its id at id
		if err != nil || v.Get("id") == "" {
			t.Fatalf("security.advisories row %q names no id", row)
		}
		out = append(out, facts.Scope{Object: v.Get("id")})
	}
	return out
}

// personScopes is the caller's own scope, and every Stage (<service>/<environment>) when r's key reads one Stage (the
// actions the caller may take on it and those refused).
func personScopes(t *testing.T, in facts.Input, r facts.Relation) []facts.Scope {
	t.Helper()
	out := []facts.Scope{{}}
	if d, _ := facts.Lookup(r.Key); !slices.Contains(d.Scopes, "object") || d.AnyObject {
		return out
	}
	f, err := facts.Compute(in, "delivery.stages", facts.Scope{})
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range f.Rows { // "<service> <environment> (<namespace>/<name>)"
		svc, rest, _ := strings.Cut(row, " ")
		env, _, _ := strings.Cut(rest, " ")
		out = append(out, facts.Scope{Object: svc + "/" + env})
	}
	return out
}

// environmentScopes is every environment a page scope of view names.
func environmentScopes(view []facts.Scope) []facts.Scope {
	var out []facts.Scope
	for _, s := range view {
		if s.Env != "" {
			out = append(out, facts.Scope{Object: s.Env})
		}
	}
	return out
}

// auditScopes is the whole Audit log and the Audit log under each team a page scope of view names.
func auditScopes(view []facts.Scope) []facts.Scope {
	out := []facts.Scope{{}}
	for _, s := range view {
		if s.Team != "" {
			out = append(out, facts.Scope{Object: url.Values{"scope": {"teams"}, "teams": {s.Team}}.Encode()})
		}
	}
	return out
}

// viewScopes is a view relation's scopes: the page scopes of view and the narrative's services' slices, each over every
// window when r's key reads one.
func viewScopes(view []facts.Scope, r facts.Relation) []facts.Scope {
	out := slices.Clone(view)
	for _, n := range narrative {
		out = append(out, facts.Scope{Service: n})
	}
	if d, _ := facts.Lookup(r.Key); slices.Contains(d.Scopes, "window") {
		var ws []facts.Scope
		for _, s := range out {
			for _, w := range []string{"7d", "30d", "90d"} {
				s.Window = w
				ws = append(ws, s)
			}
		}
		return ws
	}
	return out
}

// TestRelationsGolden keeps the relations the detector's rule 7 reads the registry's: PACTO_UPDATE_FACTS=1 writes it.
func TestRelationsGolden(t *testing.T) {
	golden(t, factsRelationsPath, facts.Relations())
	for _, r := range facts.Relations() {
		if r.IsFlow() {
			if r.Key != "" || len(r.Parts) > 0 || r.Says == "" {
				t.Errorf("flow relation %+v names a figure or no words", r)
			}
			continue
		}
		for _, k := range append([]string{r.Key}, r.Parts...) {
			if _, ok := facts.Lookup(k); !ok {
				t.Errorf("%s names %s, which no fact answers", r.ID, k)
			}
		}
		// an addressed relation of a person-scoped key no fleet figure counts holds on the page alone (rule 7); a partition
		// reads its one key over every domain
		if r.ID == "" || r.Says == "" || (fmt.Sprint(r.Parts) == "[]" && r.Kind != facts.RelAddressed && r.Kind != facts.RelPartition) {
			t.Errorf("relation %+v names no id, words or parts", r)
		}
	}
}

// factsRelationsPath is every relation pkg/facts declares, as the client and the behavioural detector read them.
const factsRelationsPath = "../../pkg/dashboard/frontend/src/app/data/testdata/facts-relations.json"
