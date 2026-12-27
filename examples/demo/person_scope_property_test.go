package main

import (
	"context"
	"errors"
	"maps"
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
			for _, name := range names { // each persona's view-only twin: the same person, on no team
				twin := story.Persona{Name: name + "~view-only", User: personas[name].User, Groups: viewer.Groups}
				personas[twin.Name] = twin
				t.Cleanup(func() { delete(personas, twin.Name) })
			}
			read := func(name string) facts.Input {
				if err := w.delivery.SetPersona(name, false); err != nil {
					t.Fatal(err)
				}
				return facts.Input{Q: q, Live: srv.FactsLive(context.Background(), q)}
			}
			asked := 0
			for _, name := range names {
				in, twin := read(name), read(name+"~view-only")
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
							var want []string
							for _, x := range a {
								if facts.MayOfObject(*in.Live.Caller, x.Owner, x.Verb).Allowed {
									want = append(want, x.Row)
								}
							}
							asked += len(a)
							if !slices.Equal(f.Rows, want) && len(f.Rows)+len(want) > 0 {
								t.Errorf("%s reads %s (%+v) %q, the rows MayOf lets them act on are %q", name, key, s, f.Rows, want)
							}
							// an act that is its author's (withdraw: a preview they asked for) is theirs whatever their teams
							g, _ := compute(t, twin, key, s)
							for _, x := range a {
								if x.Verb == "withdraw" && slices.Contains(f.Rows, x.Row) != slices.Contains(g.Rows, x.Row) {
									t.Errorf("%s reads %s row %q (%+v) %t, on no team %t: an author's own act never hangs on a team", name, key, x.Row, s, slices.Contains(f.Rows, x.Row), slices.Contains(g.Rows, x.Row))
								}
							}
						}
						if g, _ := compute(t, twin, key, s); !asks(in, key, s) && len(g.Rows) < len(f.Rows) {
							t.Errorf("%s reads %d rows of %s (%+v), %d once on no team: its rows ask no act, yet it decides who reads them", name, len(f.Rows), key, s, len(g.Rows))
						}
					}
				}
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
			if asked == 0 {
				t.Fatal("no row asks an act over the demo: the property held over nothing")
			}
		})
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
				// one team in every spelling (RC38): the scope the client builds from a label (team:<label>) and the
				// fleet's own owner key read the same services and the same To do, the ladder and previews (callersTeams)
				// included, so carol's commerce is the fleet's team:commerce-team
				in := facts.Input{Q: w.fold.cur.Load(), Live: srv.FactsLive(context.Background(), w.fold.cur.Load())}
				for _, tm := range me.Teams {
					if _, ok := contract.TeamOfKey(tm.OwnerKey); !ok {
						continue
					}
					for _, key := range []string{"services", "todo.view", "todo.review"} {
						a, err := facts.Compute(in, key, facts.Scope{Team: contract.Owner{Team: tm.Label}.KeyString()})
						b, err2 := facts.Compute(in, key, facts.Scope{Team: tm.OwnerKey})
						if err != nil || err2 != nil || !slices.Equal(a.Rows, b.Rows) {
							t.Errorf("%s: %s over team %s reads %q, over %s %q (%v %v)", name, key, tm.Label, a.Rows, tm.OwnerKey, b.Rows, err, err2)
						}
					}
				}
			}
		})
	}
}
