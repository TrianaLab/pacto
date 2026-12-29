package main

import (
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/facts"
)

// The to-do moved 18/19 with nobody acting (R13-02). Product rule: a figure and
// its rows change together, from one fact answer, and a decision leaves the list
// only when someone acts on it or the server records it resolved. The demo's
// live promoters (the organization's 9 s ticks, the 1.5 s promoter and rollout
// steps) may bring a new decision, never resolve one on their own. Every timer
// the boot schedules runs here, tick after tick, and at every tick the To do's
// figures are their rows' counts, the whole is its parts and no decision that
// waited before has left.
func TestTodoTicksKeepCountAndRows(t *testing.T) {
	const ticks = 120 // past 81, where a publish once turned a promote held after the tick judged it
	f := demoFixtures()[0]
	var queue []func()
	f.in.After = func(_ time.Duration, fn func()) { queue = append(queue, fn) }
	f.in.Dispatch = func(string) {}
	f.in.Report = func(s string) { t.Error(s) }
	epoch, tick := time.Date(2026, 11, 9, 12, 0, 0, 0, time.UTC), 0
	orgNow = func() time.Time { tick++; return epoch.Add(time.Duration(tick) * 9 * time.Second) }
	t.Cleanup(func() { scale = nil; orgNow = time.Now })
	b, err := bootDemo(f.in)
	if err != nil {
		t.Fatal(err)
	}
	// the tab signs in as alice (boot.js), never the engine's default agent: her figures are the ones a reader sees
	if err := b.Delivery.SetPersona("alice", false); err != nil {
		t.Fatal(err)
	}
	keys := []string{"todo.decide", "todo.fix", "todo.review", "todo.view"}
	read := func(team string) map[string]facts.Fact {
		var a facts.Answer
		getJSON(t, b.Handler, "/api/facts?"+url.Values{"keys": {strings.Join(keys, ",")}, "rows": {"-1"}, "team": {team}}.Encode(), &a)
		out := map[string]facts.Fact{}
		for _, x := range a.Facts {
			out[x.Key] = x
		}
		return out
	}
	var waited []string
	var first map[string]facts.Fact
	for i := 0; i <= ticks; i++ {
		if i > 0 {
			run := queue
			queue = nil
			for _, fn := range run {
				fn()
			}
		}
		got := read("")
		// R14-20 (RC34): Alice's own To do (the Home badge and Decide, team payments) never moves with nobody acting: the
		// timers bring no decision to her team, so every tick reads the figures of the first
		mine := read("team:payments")
		if i == 0 {
			first = mine
		}
		checkTodoTick(t, i, keys, first, mine, got)
		t.Logf("tick %d: %d timers, to do %d (decide %d)", i, len(queue), got["todo.view"].Total, got["todo.decide"].Total)
		now := got["todo.decide"].Rows
		for _, w := range waited {
			if !slices.Contains(now, w) {
				t.Errorf("tick %d: decision %s left the list with nobody acting on it", i, w)
			}
		}
		waited = now
	}
}

// checkTodoTick: at tick i team payments' figures are the first tick's, every
// figure counts its rows and the whole is its parts.
func checkTodoTick(t *testing.T, i int, keys []string, first, mine, got map[string]facts.Fact) {
	t.Helper()
	for _, k := range keys {
		if mine[k].Total != first[k].Total {
			t.Errorf("tick %d: team payments %s moved %d -> %d with nobody acting", i, k, first[k].Total, mine[k].Total)
		}
		if x := got[k]; x.Known && x.Total != len(x.Rows) {
			t.Errorf("tick %d: %s counts %d over %d rows", i, k, x.Total, len(x.Rows))
		}
	}
	if v, d, fx, r := got["todo.view"], got["todo.decide"], got["todo.fix"], got["todo.review"]; v.Total != d.Total+fx.Total+r.Total {
		t.Errorf("tick %d: todo.view counts %d, its parts %d + %d + %d", i, v.Total, d.Total, fx.Total, r.Total)
	}
}
