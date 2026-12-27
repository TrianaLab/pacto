package main

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/facts"
)

// decideFixture is where TestDecideFixture writes, for every demo fixture (the default fleet, its long and large scale
// fixtures, the large organization and the observed cluster), what the dashboard's attention model words its decisions
// from (the inbox's held changes and the scope's changes in flight, decisionsOf) and the served todo.decide and
// decisions.waiting rows: the client's attention.decide.fixture.test.ts lists the real rows through the real model, so the
// decision row format ('<ns>/<name> <service> <version> <environment>') and the key the model gives a decision can never
// drift apart unseen (RC02). The fixtures boot as the tab does, their timers held, so a decision never moves on the
// promoter's own clock between two runs.
const decideFixture = "../../pkg/dashboard/frontend/src/app/data/testdata/decide-demo.json"

// decideScope is one scope's decision reads; Held and Inflight are null where the fixture runs no delivery engine.
type decideScope struct {
	Team     string              `json:"team"`
	Held     json.RawMessage     `json:"held"`
	Inflight json.RawMessage     `json:"inflight"`
	Served   map[string][]string `json:"served"`
}

// TestDecideFixture reads, as alice (the person the tab signs in as), the fleet's and team payments' decision reads of
// every demo fixture. With PACTO_UPDATE_GOLDEN=1 it writes decideFixture, else it fails when the committed file is not
// what the handlers answer now.
func TestDecideFixture(t *testing.T) {
	out := map[string][]decideScope{}
	decided := 0
	for _, f := range demoFixtures() {
		b := bootFixture(t, f)
		if err := b.Delivery.SetPersona("alice", false); err != nil {
			t.Fatal(err)
		}
		// part is one field of the answer at path, null where the fixture serves no such read
		part := func(path, name string) json.RawMessage {
			var m map[string]json.RawMessage
			if call(t, b.Handler, http.MethodGet, path, "", &m) != http.StatusOK {
				return nil
			}
			return m[name]
		}
		var w facts.Answer
		getJSON(t, b.Handler, "/api/facts?"+url.Values{"keys": {"decisions.waiting"}, "rows": {"-1"}}.Encode(), &w)
		for _, team := range []string{"", "team:payments"} {
			v, flight := url.Values{"keys": {"todo.decide"}, "rows": {"-1"}}, url.Values{}
			if team != "" {
				v.Set("team", team)
				flight.Set("scope", "teams")
				flight.Set("teams", team)
			}
			var a facts.Answer
			getJSON(t, b.Handler, "/api/facts?"+v.Encode(), &a)
			if !a.Facts[0].Known || !w.Facts[0].Known {
				t.Fatalf("%s %s: todo.decide or decisions.waiting is unknown", f.name, team)
			}
			decided += len(a.Facts[0].Rows)
			out[f.name] = append(out[f.name], decideScope{Team: team, Held: part("/api/delivery/inbox", "held"),
				Inflight: part("/api/delivery/inflight?"+flight.Encode(), "decisions"),
				Served:   map[string][]string{"todo.decide": a.Facts[0].Rows, "decisions.waiting": w.Facts[0].Rows}})
		}
	}
	if decided == 0 {
		t.Fatal("no demo fixture serves a decision: the fixture would hold nothing")
	}
	b, committed, ok := committedFixture(t, decideFixture, out, "TestDecideFixture")
	if !ok {
		return
	}
	if got, want := decideFigures(t, b), decideFigures(t, committed); got != want {
		t.Fatalf("%s is stale: run PACTO_UPDATE_GOLDEN=1 go test -run TestDecideFixture ./examples/demo\nnow %s\ncommitted %s", decideFixture, got, want)
	}
}

// decideFigures is what staleness means for a decide fixture: each scope's served rows and the operation of every
// decision it reads (a decision's times move with the fleet's clock, never these).
func decideFigures(t *testing.T, b []byte) string {
	t.Helper()
	var fx map[string][]struct {
		Team           string
		Held, Inflight []struct{ Namespace, Name string }
		Served         map[string][]string
	}
	if err := json.Unmarshal(b, &fx); err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, name := range slices.Sorted(maps.Keys(fx)) {
		for _, s := range fx[name] {
			ops := []string{}
			for _, d := range append(s.Held, s.Inflight...) {
				ops = append(ops, d.Namespace+"/"+d.Name)
			}
			slices.Sort(ops)
			out = append(out, name+" "+s.Team+": "+strings.Join(ops, ",")+" | "+strings.Join(s.Served["todo.decide"], ",")+" | "+strings.Join(s.Served["decisions.waiting"], ","))
		}
	}
	return strings.Join(out, "\n")
}
