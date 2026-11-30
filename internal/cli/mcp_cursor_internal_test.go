package cli

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v4/internal/fleetgen"
	pactomcp "github.com/trianalab/pacto/v4/internal/mcp"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

func genFleet(t *testing.T, n int) *fleet.Query {
	t.Helper()
	now := time.Date(2026, 11, 20, 9, 40, 0, 0, time.UTC)
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return now }},
		fleet.NewMemorySource("fleetgen", fleet.SourceKindKubernetes, fleetgen.Collection(n, 1, now)))
	if err != nil {
		t.Fatal(err)
	}
	return fleet.NewQuery(snap)
}

// TestCursorSurvivesPerRequestServer: a remote /mcp builds a server per
// request; a cursor from one request answers on the next, after a refresh,
// from the snapshot it pins.
func TestCursorSurvivesPerRequestServer(t *testing.T) {
	var mu sync.Mutex
	cur := genFleet(t, 120)
	src := func(context.Context) (*fleet.Query, error) { mu.Lock(); defer mu.Unlock(); return cur, nil }
	rm := remoteMCP{version: "v", modes: pactomcp.Modes{Transport: "http", Fleet: &pactomcp.FleetMode{Src: src}}}
	rm = rm.withAgentState()
	if again := rm.withAgentState(); again.modes.State != rm.modes.State {
		t.Fatal("a state already set is kept")
	}
	build := rm.perCallerBuild()
	call := func(args map[string]any) (total int, next string) {
		t.Helper()
		res, err := sessionOn(t, build(context.Background())).CallTool(context.Background(), &mcpsdk.CallToolParams{Name: "pacto_fleet_entities", Arguments: args})
		if err != nil || res.IsError {
			t.Fatalf("call: %v %v", err, res.Content)
		}
		var p struct {
			Total      int    `json:"total"`
			NextCursor string `json:"nextCursor"`
		}
		_ = json.Unmarshal([]byte(res.Content[0].(*mcpsdk.TextContent).Text), &p)
		return p.Total, p.NextCursor
	}
	_, next := call(map[string]any{"kind": "service", "page_size": 50})
	mu.Lock()
	cur = genFleet(t, 130)
	mu.Unlock()
	if total, _ := call(map[string]any{"kind": "service", "page_size": 50, "cursor": next}); total != 120 {
		t.Errorf("page 2 on the next request read %d services, want the pinned 120", total)
	}
}
