package main

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/facts"
)

// TestPersonScopedRowsAreAllowed (RC02, property): every row of every person-scoped fact (facts.PersonKeys: the caller's
// own To do, the drafts they may publish, the actions they may take on each Stage) is a row the one rule (MayOf) lets that
// person act on, for every persona of the demo (view-only Val, agents and every team's people), over the demo fleet and
// its scale fixture. A view-only person is never handed a row that invites an act they cannot take.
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
			rows := 0
			for name := range personas {
				if err := w.delivery.SetPersona(name, false); err != nil {
					t.Fatal(err)
				}
				in := facts.Input{Q: q, Live: srv.FactsLive(context.Background(), q)}
				for _, key := range facts.PersonKeys() {
					for _, s := range personScopes(t, in, key) {
						f, err := facts.Compute(in, key, s)
						if err != nil {
							t.Fatalf("%s %s %+v: %v", name, key, s, err)
						}
						for _, row := range f.Rows {
							rows++
							if m, ok := facts.RowMay(in, key, s, row); !ok || !m.Allowed {
								t.Errorf("%s is handed %s row %q (%+v), which MayOf refuses them: %+v", name, key, row, s, m)
							}
						}
					}
				}
			}
			if rows == 0 {
				t.Fatal("no person-scoped row over the demo: the property held over nothing")
			}
		})
	}
}

// personScopes are the scopes key is read over: one per Stage for a key that names one (person.actions), else none.
func personScopes(t *testing.T, in facts.Input, key string) []facts.Scope {
	t.Helper()
	if key != "person.actions" {
		return []facts.Scope{{}}
	}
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
}

// TestOneIdentityOverTheDemo (RC38, property): for every persona over the demo fleet and its scale fixture, the teams
// GET /api/me names (whoIsLooking) are the teams the session serves the client (self.teams, the caller every permission
// is decided for), each in contract.TeamName's one form.
func TestOneIdentityOverTheDemo(t *testing.T) {
	for _, fx := range []struct {
		name string
		sc   demoScale
	}{{"demo", nil}, {"scale", demoScale{"services": 120, "ladders": 4, "envs": 6}}} {
		t.Run(fx.name, func(t *testing.T) {
			was := scale
			t.Cleanup(func() { scale = was })
			scale = fx.sc
			_, h, w := reachDemoWith(t, func(o *dashboard.Options, w *storyWorld) { w.delivery.wire(o) })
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
					if strings.HasPrefix(tm.OwnerKey, "team:") && !slices.Contains(looking, tm.Label) {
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
			}
		})
	}
}
