package main

import (
	"context"
	"strings"
	"testing"
	"time"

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
