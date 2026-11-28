//go:build !race

package mcp

import (
	"context"
	"os"
	"slices"
	"testing"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// TestAgentBudget: every MCP fleet read answers within its row of the
// budget table, its size on the encoded result and its time as the median
// of 5 after one warm-up, the snapshot build excluded: at 3000 services
// always, at 10000 with PACTO_SCALE_FULL=1. It runs through make
// test-fleet-budgets, never under the race detector.
func TestAgentBudget(t *testing.T) {
	sizes := []int{3000}
	if os.Getenv("PACTO_SCALE_FULL") == "1" {
		sizes = append(sizes, 10000)
	}
	for _, n := range sizes {
		q := genQuery(t, n)
		session := catalogSession(t, mustNew("test", Authoring{}, Modes{Fleet: &FleetMode{Src: staticFleet(q)}}))
		for _, c := range budgetCalls(t, q) {
			row := budgetRow(t, "mcp", c.tool)
			var size int
			took := medianOf(func() {
				res, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: c.tool, Arguments: c.args})
				if err != nil || res.IsError {
					t.Fatalf("%s %v: %v %s", c.tool, c.args, err, contentText(res))
				}
				size = answerBytes(res)
			})
			t.Logf("n=%d %s %v: %v, %d bytes", n, c.tool, c.args, took.Round(time.Millisecond), size)
			bytes := row.Bytes
			if c.args["detail"] == detailFull {
				bytes = fleet.Budgets().Defaults.FullAnswerBytes
			}
			if limit := row.ms(n); took > limit || size > bytes {
				t.Errorf("n=%d %s %v: %v and %d bytes, budget %v and %d", n, c.tool, c.args, took, size, limit, bytes)
			}
		}
	}
}

// budgetCall is one representative read: a tool and its arguments.
type budgetCall struct {
	tool string
	args map[string]any
}

// budgetCalls are the representative reads over q: each fleet read, its
// widest list and its largest entity.
func budgetCalls(t *testing.T, q *fleet.Query) []budgetCall {
	t.Helper()
	first := func(kind fleet.EntityKind) string {
		l, err := q.Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{kind}, Limit: 1})
		if err != nil || len(l.Entities) == 0 {
			t.Fatalf("no %s in the generated fleet: %v", kind, err)
		}
		return l.Entities[0].Key
	}
	svc, owner, domain := first(fleet.KindService), first(fleet.KindOwner), first(fleet.KindDomain)
	m, err := q.Map(fleet.MapQuery{})
	if err != nil {
		t.Fatal(err)
	}
	return []budgetCall{
		{"pacto_fleet_search", map[string]any{}},
		{"pacto_fleet_search", map[string]any{"page_size": 500, "detail": "full"}},
		{"pacto_fleet_get", map[string]any{"service": svc}},
		{"pacto_fleet_graph", map[string]any{"service": svc}},
		{"pacto_fleet_status", map[string]any{}},
		{"pacto_fleet_explain", map[string]any{"subject": svc}},
		{"pacto_fleet_explain", map[string]any{"subject": svc, "detail": "full"}},
		{"pacto_fleet_explain", map[string]any{"subject": owner, "kind": "owner"}},
		{"pacto_fleet_explain", map[string]any{"subject": domain, "kind": "domain", "list": "services", "page_size": 500, "detail": "full"}},
		{"pacto_fleet_entities", map[string]any{}},
		{"pacto_fleet_entities", map[string]any{"kind": "service", "page_size": 500, "detail": "full"}},
		{"pacto_fleet_entity", map[string]any{"kind": "service", "key": svc}},
		{"pacto_fleet_entity", map[string]any{"kind": "owner", "key": owner}},
		{"pacto_fleet_entity", map[string]any{"kind": "domain", "key": domain}},
		{"pacto_fleet_attention", map[string]any{}},
		{"pacto_fleet_neighborhood", map[string]any{"service": svc}},
		{"pacto_fleet_map", map[string]any{}},
		{"pacto_fleet_map", map[string]any{"group": m.Groups[0].Key}},
		{"pacto_fleet_overview", map[string]any{}},
	}
}

// budgetRow is the row of read on surface, failing the test without one.
func budgetRow(t *testing.T, surface, read string) budgetLine {
	t.Helper()
	for _, b := range fleet.Budgets().Reads {
		if b.Surface == surface && b.Read == read {
			return budgetLine(b)
		}
	}
	t.Fatalf("budgets.json has no %s row for %s", surface, read)
	return budgetLine{}
}

// budgetLine is a budget row with its time at a fleet size.
type budgetLine fleet.Budget

func (b budgetLine) ms(n int) time.Duration {
	if n > 3000 {
		return time.Duration(b.MS10000) * time.Millisecond
	}
	return time.Duration(b.MS3000) * time.Millisecond
}

// medianOf runs f once to warm up, then 5 times, and returns the median.
func medianOf(f func()) time.Duration {
	f()
	times := make([]time.Duration, 5)
	for i := range times {
		start := time.Now()
		f()
		times[i] = time.Since(start)
	}
	slices.Sort(times)
	return times[2]
}
