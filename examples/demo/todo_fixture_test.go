package main

import (
	"encoding/json"
	"net/url"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/facts"
)

// todoFixture is where TestTodoFixture writes, for the demo fleet and its scale fixture, what the dashboard's attention
// model reads for a scope and the served To do of that scope: the client's attention.fixture.test.ts lists the real rows
// through the real model, so a row format and the key the model gives an item can never drift apart unseen (RC02).
const todoFixture = "../../pkg/dashboard/frontend/src/app/data/testdata/todo-demo.json"

// todoScope is one scope's reads: the attention list's items the model dresses its Fix items from, the blocked Stages'
// step evaluations it reads waiting changes from and the served todo.fix and todo.review rows (a decision waits on the promoter's own clock, so
// todo.decide is held by the delivery fixtures, not here).
type todoScope struct {
	Team      string              `json:"team"`
	Attention json.RawMessage     `json:"attention"`
	Blocked   json.RawMessage     `json:"blocked"`
	Served    map[string][]string `json:"served"`
}

// TestTodoFixture reads, as a local dashboard (whose one person may act on everything, so the server keeps every row its
// reads name), the fleet's and two teams' scopes of the demo, and the fleet's of its scale fixture. With
// PACTO_UPDATE_GOLDEN=1 it writes todoFixture, else it fails when the committed file is not what the handlers answer now.
func TestTodoFixture(t *testing.T) {
	out := map[string][]todoScope{}
	for _, fx := range []struct {
		name  string
		sc    demoScale
		teams []string
	}{{"demo", nil, []string{"", "team:payments", "team:checkout"}}, {"scale", demoScale{"services": 120, "ladders": 4, "envs": 6}, []string{""}}} {
		was := scale
		scale = fx.sc
		now := demoNow()
		_, h, w := reachDemoWith(t, func(o *dashboard.Options, w *storyWorld) {
			w.delivery.wire(o)
			o.Now = func() time.Time { return now }
			o.Auth = &dashboard.Auth{Local: true, State: o.Auth.State}
		})
		if err := w.delivery.SetPersona(story.Alice.Name, false); err != nil {
			t.Fatal(err)
		}
		// field is one field of the answer at path: the part the model reads, never the answer's time or snapshot
		field := func(path, name string) json.RawMessage {
			var m map[string]json.RawMessage
			getJSON(t, h, path, &m)
			return m[name]
		}
		for _, team := range fx.teams {
			att := url.Values{"limit": {"500"}}
			v := url.Values{"keys": {"todo.fix,todo.review"}, "rows": {"-1"}}
			if team != "" {
				att.Set("scope", "teams")
				att.Set("teams", team)
				v.Set("team", team)
			}
			var a facts.Answer
			getJSON(t, h, "/api/facts?"+v.Encode(), &a)
			served := map[string][]string{}
			for _, f := range a.Facts {
				if !f.Known {
					t.Fatalf("%s %s: %s is unknown", fx.name, team, f.Key)
				}
				served[f.Key] = append([]string{}, f.Rows...)
			}
			out[fx.name] = append(out[fx.name], todoScope{Team: team, Attention: field("/api/fleet/attention?"+att.Encode(), "items"), Blocked: field("/api/delivery/steps?blocked=true", "steps"), Served: served})
		}
		scale = was
	}
	if len(out["demo"][0].Served["todo.fix"]) == 0 {
		t.Fatal("the demo fleet serves no Fix: the fixture would hold nothing")
	}
	b, committed, ok := committedFixture(t, todoFixture, out, "TestTodoFixture")
	if !ok {
		return
	}
	if got, want := todoFigures(t, b), todoFigures(t, committed); got != want {
		t.Fatalf("%s is stale: run PACTO_UPDATE_GOLDEN=1 go test -run TestTodoFixture ./examples/demo\nnow %s\ncommitted %s", todoFixture, got, want)
	}
}

// todoFigures is what staleness means for a todo fixture: each scope's served rows and the Fix key, category and
// severity of every item it reads (the fleet's clock moves its times, never these).
func todoFigures(t *testing.T, b []byte) string {
	t.Helper()
	var fx map[string][]struct {
		Team      string
		Attention []struct{ FixKey, Category, Severity string }
		Served    map[string][]string
	}
	if err := json.Unmarshal(b, &fx); err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(fx)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}
