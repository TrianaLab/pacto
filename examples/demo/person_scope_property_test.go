package main

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/facts"
)

// TestPersonScopedRowsAreAllowed (RC02, property): every fact whose rows ask an act of their reader (Def.Act: the To do,
// the drafts they may publish, the Stages waiting for them, the actions they may take on a Stage), over every key the
// registry answers, lists only rows the one rule lets that person act on, for every persona of the demo (view-only Val,
// agents and every team's people), on every scope a page reads it over (the fleet, each persona's team, each Stage),
// over the demo fleet and its scale fixture. Each row's act is decoded here by its shape (rowAct), independently of the
// key's own Act, and asked of MayOfObject on the owner ObjectOwner reads: the two must agree, row by row, for every
// persona read in turn over one snapshot (so an answer one person's read leaves behind is never another's). A view-only
// person is never handed a row that invites an act they cannot take.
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
			rows, asks := 0, 0
			for name := range personas {
				if err := w.delivery.SetPersona(name, false); err != nil {
					t.Fatal(err)
				}
				in := facts.Input{Q: q, Live: srv.FactsLive(context.Background(), q)}
				for _, key := range facts.Keys() {
					d, _ := facts.Lookup(key)
					if d.Act == nil {
						continue
					}
					asks++
					for _, s := range readScopes(t, in, d) {
						f, err := facts.Compute(in, key, s)
						var asked *facts.Error
						if errors.As(err, &asked) { // a fact that needs a scope this read does not name (one env, one object)
							continue
						}
						if err != nil {
							t.Fatalf("%s %s %+v: %v", name, key, s, err)
						}
						for _, row := range f.Rows {
							rows++
							ref, verb, ok := rowAct(d.Unit, s, row)
							if !ok {
								if strings.HasPrefix(row, "preview:") { // a preview the reader asked for is their own
									continue
								}
								t.Errorf("%s: %s row %q asks no act this test can read", name, key, row)
								continue
							}
							if m := facts.MayOfObject(*in.Live.Caller, facts.ObjectOwner(q, in.Live.Caller, ref), verb); !m.Allowed {
								t.Errorf("%s is handed %s row %q (%+v), which MayOf refuses them (%s on %s): %+v", name, key, row, s, verb, ref, m)
							}
						}
					}
				}
			}
			if rows == 0 || asks == 0 {
				t.Fatal("no row asks an act over the demo: the property held over nothing")
			}
		})
	}
}

// rowAct is the act a row of a fact whose unit is unit asks, by its shape: a decision (<ns>/<name> <service> <version>
// <environment>) decides its Stage, a Stage row (<service> <environment> (<ns>/<name>)) decides the change waiting there,
// a Fix edits its service (checks:<service>:<dim>, range:<service>) or entity (ent:<kind>:<key>), a draft (<id> <kind>
// <name>) publishes its block, the installation ladder (ladder:<digest>) is decided, the CI step (review:ci) edits the
// reader's own repositories, and an action on one Stage (object <service>/<environment>) operates it. ok is false for a
// row that asks nothing (a preview the reader asked for is their own) or a fact whose rows are no acts.
func rowAct(unit string, s facts.Scope, row string) (ref, verb string, ok bool) {
	f := strings.Fields(row)
	switch {
	case unit == "action" && !strings.Contains(row, ": "):
		return "stage:" + s.Object, "operate", s.Object != ""
	case unit == "Stage" && len(f) == 3 && strings.HasPrefix(f[2], "("):
		return "stage:" + f[0] + "/" + f[1], "decide", true
	case strings.HasPrefix(row, "checks:"), strings.HasPrefix(row, "range:"):
		return "service:" + strings.SplitN(row, ":", 3)[1], "edit", true
	case strings.HasPrefix(row, "ent:"):
		kind, key, _ := strings.Cut(strings.TrimPrefix(row, "ent:"), ":")
		k, _ := url.QueryUnescape(key)
		return kind + ":" + k, "edit", true
	case strings.HasPrefix(row, "ladder:"):
		return "ladder:installation", "decide", true
	case row == "review:ci":
		return "mine", "edit", true
	case strings.HasPrefix(row, "preview:"):
		return "", "", false
	case unit == "decision" && len(f) == 4 && strings.Contains(f[0], "/"):
		return "stage:" + f[1] + "/" + f[3], "decide", true
	case (unit == "draft" || unit == "review" || unit == "to-do") && len(f) >= 2 && !strings.Contains(f[0], "/"):
		return f[1] + ":" + strings.Join(f[2:], " "), "publish", true
	case unit == "to-do" && len(f) == 4 && strings.Contains(f[0], "/"):
		return "stage:" + f[1] + "/" + f[3], "decide", true
	}
	return "", "", false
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
				out = append(out, facts.Scope{Team: "team:" + contract.TeamName(g)})
			}
		}
		return out
	}
	return []facts.Scope{{}}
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
