package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/facts"
)

// TestPersonScopedRowsAreAllowed (RC02, property): over every key the registry answers, for every persona of the demo
// (view-only Val, agents and every team's people) and each one's view-only twin (the same person with no team), on every
// scope a page reads it over (the fleet, each persona's team, each Stage), over the demo fleet and its scale fixture:
//   - a key whose rows ask an act (Def.Asks: each row carries the owner of what it acts on, read off its record)
//     serves exactly the rows MayOf lets the reader do, none it refuses and none it allows left out, previews included,
//     and a row whose act is its author's (withdraw: a preview they asked for) reaches them whatever their teams;
//   - a key whose rows ask nothing serves the twin as many rows as the person: a key that drops rows when its reader
//     loses every right is deciding a permission of its own (a second copy of the view-only rule) without saying which
//     act its rows ask;
//   - the problems their owners fix (problems.open, what a view-only person reads) are every row todo.fix asks about, so
//     the Fix list a person reads and the one their owners act on are one population.
//
// Every persona is read in turn over one snapshot, so an answer one person's read leaves behind is never another's.
func TestPersonScopedRowsAreAllowed(t *testing.T) {
	for _, fx := range []struct {
		name string
		sc   demoScale
	}{{"demo", nil}, {"scale", demoScale{"services": 120, "ladders": 4, "envs": 6}}} {
		t.Run(fx.name, func(t *testing.T) {
			was := scale
			t.Cleanup(func() { scale = was })
			scale = fx.sc
			now := demoNow()
			srv, _, w := reachDemoWith(t, func(o *dashboard.Options, w *storyWorld) {
				w.delivery.wire(o)
				o.Now = func() time.Time { return now }
			})
			q := w.fold.cur.Load()
			names := slices.Sorted(maps.Keys(personas))
			addViewOnlyTwins(t, names)
			read := func(name string) facts.Input {
				if err := w.delivery.SetPersona(name, false); err != nil {
					t.Fatal(err)
				}
				return facts.Input{Q: q, Live: srv.FactsLive(context.Background(), q)}
			}
			asked := 0
			for _, name := range names {
				in, twin := read(name), read(name+"~view-only")
				asked += personRowsAgree(t, name, in, twin)
				problemsAreTodo(t, name, in, twin)
			}
			if asked == 0 {
				t.Fatal("no row asks an act over the demo: the property held over nothing")
			}
		})
	}
}

// addViewOnlyTwins adds each persona's view-only twin: the same person, on
// no team, removed again when the test ends.
func addViewOnlyTwins(t *testing.T, names []string) {
	for _, name := range names {
		twin := story.Persona{Name: name + "~view-only", User: personas[name].User, Groups: viewer.Groups}
		personas[twin.Name] = twin
		t.Cleanup(func() { delete(personas, twin.Name) })
	}
}

// personRowsAgree holds, for persona name reading in (twin: their view-only
// twin), that every key over every scope a page reads it serves the rows
// MayOf allows of an act, and the twin as many rows when its rows ask none;
// it returns how many rows asked an act.
func personRowsAgree(t *testing.T, name string, in, twin facts.Input) int {
	t.Helper()
	asked := 0
	for _, key := range facts.Keys() {
		d, _ := facts.Lookup(key)
		for _, s := range readScopes(t, in, d) {
			f, ok := compute(t, in, key, s)
			if !ok {
				continue
			}
			if a, isAct, _, err := d.Asks(in, s); isAct {
				if err != nil {
					t.Fatalf("%s %s %+v: %v", name, key, s, err)
				}
				asked += len(a)
				actRowsAgree(t, name, key, s, f, a, in, twin)
			}
			if g, _ := compute(t, twin, key, s); !asks(in, key, s) && len(g.Rows) < len(f.Rows) {
				t.Errorf("%s reads %d rows of %s (%+v), %d once on no team: its rows ask no act, yet it decides who reads them", name, len(f.Rows), key, s, len(g.Rows))
			}
		}
	}
	return asked
}

// actRowsAgree holds that f, key's rows over s whose rows ask the acts a,
// are exactly the rows MayOf lets name act on, and that an act that is its
// author's (withdraw: a preview they asked for) is theirs whatever their
// teams.
func actRowsAgree(t *testing.T, name, key string, s facts.Scope, f facts.Fact, a []facts.Asked, in, twin facts.Input) {
	t.Helper()
	var want []string
	for _, x := range a {
		if facts.MayOfObject(*in.Live.Caller, x.Owner, x.Verb).Allowed {
			want = append(want, x.Row)
		}
	}
	if !slices.Equal(f.Rows, want) && len(f.Rows)+len(want) > 0 {
		t.Errorf("%s reads %s (%+v) %q, the rows MayOf lets them act on are %q", name, key, s, f.Rows, want)
	}
	g, _ := compute(t, twin, key, s)
	for _, x := range a {
		if x.Verb == "withdraw" && slices.Contains(f.Rows, x.Row) != slices.Contains(g.Rows, x.Row) {
			t.Errorf("%s reads %s row %q (%+v) %t, on no team %t: an author's own act never hangs on a team", name, key, x.Row, s, slices.Contains(f.Rows, x.Row), slices.Contains(g.Rows, x.Row))
		}
	}
}

// problemsAreTodo holds that the problems their owners fix (problems.open,
// what name's view-only twin reads) are every row todo.fix asks about.
func problemsAreTodo(t *testing.T, name string, in, twin facts.Input) {
	t.Helper()
	for _, s := range readScopes(t, in, mustDef(t, "problems.open")) {
		open, _ := compute(t, twin, "problems.open", s)
		a, _, _, _ := mustDef(t, "todo.fix").Asks(in, s)
		rows := make([]string, 0, len(a))
		for _, x := range a {
			rows = append(rows, x.Row)
		}
		if !slices.Equal(open.Rows, rows) && len(rows)+len(open.Rows) > 0 {
			t.Errorf("%s with no team reads problems.open (%+v) %q, todo.fix asks about %q", name, s, open.Rows, rows)
		}
	}
}

// asks reports whether key's rows ask an act of their reader.
func asks(in facts.Input, key string, s facts.Scope) bool {
	d, _ := facts.Lookup(key)
	_, ok, _, _ := d.Asks(in, s)
	return ok
}

// compute is key's fact over s; ok is false for a scope the key does not take (one env, one object).
func compute(t *testing.T, in facts.Input, key string, s facts.Scope) (facts.Fact, bool) {
	t.Helper()
	f, err := facts.Compute(in, key, s)
	var asked *facts.Error
	if errors.As(err, &asked) {
		return facts.Fact{}, false
	}
	if err != nil {
		t.Fatalf("%s %+v: %v", key, s, err)
	}
	return f, true
}

func mustDef(t *testing.T, key string) facts.Def {
	t.Helper()
	d, ok := facts.Lookup(key)
	if !ok {
		t.Fatalf("no fact %s", key)
	}
	return d
}

// readScopes are the scopes a page reads a fact over: the fleet and each persona's team for a fact a view scopes, one per
// Stage for a fact that names one (object <service>/<environment>), else the one unscoped read.
func readScopes(t *testing.T, in facts.Input, d facts.Def) []facts.Scope {
	t.Helper()
	switch {
	case d.Unit == "action":
		st, err := facts.Compute(in, "delivery.stages", facts.Scope{})
		if err != nil {
			t.Fatal(err)
		}
		var out []facts.Scope
		for _, r := range st.Rows { // <service> <environment> (<namespace>/<name>)
			if f := strings.Fields(r); len(f) >= 2 {
				out = append(out, facts.Scope{Object: f[0] + "/" + f[1]})
			}
		}
		return out
	case slices.Contains(d.Scopes, "object") && !d.AnyObject:
		return nil
	case slices.Contains(d.Scopes, "team"):
		out := []facts.Scope{{}}
		for _, p := range personas {
			for _, g := range p.Groups {
				out = append(out, facts.Scope{Team: contract.Owner{Team: contract.TeamName(g)}.KeyString()})
			}
		}
		return out
	}
	return []facts.Scope{{}}
}

// TestOneIdentityOverTheDemo (RC38, property): for every persona over the demo fleet and its scale fixture, the teams
// GET /api/me names (whoIsLooking) are the teams the session serves the client (self.teams, the caller every permission
// is decided for), each in contract.TeamName's one form, and a team scope reads the same answer whether the client
// names the team by its label or the fleet by its owner key.
func TestOneIdentityOverTheDemo(t *testing.T) {
	for _, fx := range []struct {
		name string
		sc   demoScale
	}{{"demo", nil}, {"scale", demoScale{"services": 120, "ladders": 4, "envs": 6}}} {
		t.Run(fx.name, func(t *testing.T) {
			was := scale
			t.Cleanup(func() { scale = was })
			scale = fx.sc
			srv, h, w := reachDemoWith(t, func(o *dashboard.Options, w *storyWorld) { w.delivery.wire(o) })
			for name := range personas {
				if err := w.delivery.SetPersona(name, false); err != nil {
					t.Fatal(err)
				}
				me := meTeamsAgree(t, h, name)
				// one team in every spelling (RC38): the scope the client builds from a label (team:<label>) and the
				// fleet's own owner key read the same services and the same To do, the ladder and previews (callersTeams)
				// included, so carol's commerce is the fleet's team:commerce-team
				in := facts.Input{Q: w.fold.cur.Load(), Live: srv.FactsLive(context.Background(), w.fold.cur.Load())}
				teamSpellingsAgree(t, name, in, me)
			}
		})
	}
}

// meTeamsAgree holds that the teams GET /api/me names for name are the
// teams the session serves, each in its one form, and returns the answer.
func meTeamsAgree(t *testing.T, h http.Handler, name string) dashboard.MeAnswer {
	t.Helper()
	var me dashboard.MeAnswer
	var sess struct{ Self dashboard.SessionSelf }
	if call(t, h, "GET", "/api/me", "", &me) != 200 || call(t, h, "GET", "/api/session", "", &sess) != 200 {
		t.Fatalf("%s: /api/me or /api/session refused", name)
	}
	var looking []string
	for _, tm := range me.Teams {
		if _, ok := contract.TeamOfKey(tm.OwnerKey); ok && !slices.Contains(looking, tm.Label) {
			looking = append(looking, tm.Label)
		}
	}
	slices.Sort(looking)
	served := slices.Sorted(slices.Values(sess.Self.Teams))
	if !slices.Equal(looking, served) {
		t.Errorf("%s: /api/me names teams %v, the session serves %v", name, looking, served)
	}
	for _, tm := range served {
		if contract.TeamName(tm) != tm {
			t.Errorf("%s: team %q is not in its one form", name, tm)
		}
	}
	return me
}

// teamSpellingsAgree holds that each team of me read over its label's scope
// and over its owner key reads the same rows.
func teamSpellingsAgree(t *testing.T, name string, in facts.Input, me dashboard.MeAnswer) {
	t.Helper()
	for _, tm := range me.Teams {
		if _, ok := contract.TeamOfKey(tm.OwnerKey); !ok {
			continue
		}
		for _, key := range []string{"services", "todo.view", "todo.drafts"} {
			a, err := facts.Compute(in, key, facts.Scope{Team: contract.Owner{Team: tm.Label}.KeyString()})
			b, err2 := facts.Compute(in, key, facts.Scope{Team: tm.OwnerKey})
			if err != nil || err2 != nil || !slices.Equal(a.Rows, b.Rows) {
				t.Errorf("%s: %s over team %s reads %q, over %s %q (%v %v)", name, key, tm.Label, a.Rows, tm.OwnerKey, b.Rows, err, err2)
			}
		}
	}
}

// TestFleetFactsIgnoreTheViewer (R17-04, RC02, property): a fleet fact never reads the viewer. Over every key the registry
// answers, every scope a page reads it over, the demo fleet and its scale fixture, every persona (view-only Val, agents and
// every team's people) and each one's view-only twin read the same rows, unless the key is registered person-scoped
// (facts.Def.PersonScoped: its rows ask an act of their reader, or are registered as the reader's own). Alice read "3
// decisions wait at a gate" and Val "0" on one Everything view because a fleet heading drew a person-scoped key; the
// client registry's person flag is the addressed relations (facts-relations.json), and the divergence detector's rule 7 holds every
// figure of a person-scoped key to a sentence addressed to its reader.
func TestFleetFactsIgnoreTheViewer(t *testing.T) {
	for _, fx := range []struct {
		name string
		sc   demoScale
	}{{"demo", nil}, {"scale", demoScale{"services": 120, "ladders": 4, "envs": 6}}} {
		t.Run(fx.name, func(t *testing.T) {
			was := scale
			t.Cleanup(func() { scale = was })
			scale = fx.sc
			now := demoNow()
			srv, _, w := reachDemoWith(t, func(o *dashboard.Options, w *storyWorld) {
				w.delivery.wire(o)
				o.Now = func() time.Time { return now }
			})
			q := w.fold.cur.Load()
			names := slices.Sorted(maps.Keys(personas))
			addViewOnlyTwins(t, names)
			names = slices.Sorted(maps.Keys(personas))
			read := func(name string) facts.Input {
				if err := w.delivery.SetPersona(name, false); err != nil {
					t.Fatal(err)
				}
				return facts.Input{Q: q, Live: srv.FactsLive(context.Background(), q)}
			}
			first := read(names[0])
			type answer struct {
				who  string
				rows []string
			}
			seen := map[string]answer{}
			held := 0
			for _, name := range names {
				in := read(name)
				for _, key := range facts.Keys() {
					d, _ := facts.Lookup(key)
					if d.PersonScoped() {
						continue
					}
					for _, s := range readScopes(t, first, d) {
						f, ok := compute(t, in, key, s)
						if !ok {
							continue
						}
						k := fmt.Sprintf("%s %+v", key, s)
						a, was := seen[k]
						if !was {
							seen[k] = answer{name, f.Rows}
							continue
						}
						held++
						if !slices.Equal(a.rows, f.Rows) {
							t.Errorf("%s (%+v) reads %d rows for %s and %d for %s: a fleet fact never reads its viewer, or it is registered person-scoped", key, s, len(a.rows), a.who, len(f.Rows), name)
						}
					}
				}
			}
			if held == 0 {
				t.Fatal("no fleet fact was read by two personas: the property held over nothing")
			}
		})
	}
}

// TestAgentsAutonomyListsPayAgent (R17-12): Settings > Agents, the one home of how far an agent goes on its own, lists the
// demo's agent pay-agent with the level of each of its Stages (the old Delivery autonomy tab landed on a list without it).
func TestAgentsAutonomyListsPayAgent(t *testing.T) {
	srv, _, w := reachDemoWith(t, func(o *dashboard.Options, w *storyWorld) { w.delivery.wire(o) })
	q := w.fold.cur.Load()
	f, err := facts.Compute(facts.Input{Q: q, Live: srv.FactsLive(context.Background(), q)}, "agents.autonomy", facts.Scope{})
	if err != nil || !f.Known {
		t.Fatalf("agents.autonomy: %+v %v", f, err)
	}
	if !slices.ContainsFunc(f.Rows, func(r string) bool {
		p := strings.Split(r, "\t")
		return p[0] == "pay-agent" && p[1] != "" && p[2] != ""
	}) {
		t.Errorf("agents.autonomy lists no Stage level of pay-agent: %q", f.Rows)
	}
}
