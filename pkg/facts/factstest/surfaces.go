package factstest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/internal/cli"
	pactomcp "github.com/trianalab/pacto/v5/internal/mcp"
	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// Dashboard is GET /api/facts on h, the dashboard's API handler; records:
// it reads the run records Check's input holds.
func Dashboard(h http.Handler, records bool) Surface {
	return Surface{Name: "dashboard", Records: records, Answer: func(keys []string, s facts.Scope) (facts.Answer, error) {
		v := url.Values{"keys": {strings.Join(keys, ",")}, "rows": {"-1"}}
		for k, x := range map[string]string{"team": s.Team, "domain": s.Domain, "env": s.Env, "cluster": s.Cluster, "object": s.Object, "window": s.Window} {
			if x != "" {
				v.Set(k, x)
			}
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/facts?"+v.Encode(), nil))
		var a facts.Answer
		if rec.Code != http.StatusOK {
			return a, fmt.Errorf("GET /api/facts: %d %s", rec.Code, rec.Body)
		}
		return a, json.Unmarshal(rec.Body.Bytes(), &a)
	}}
}

// CLI is `pacto fleet facts -o json` over q.
func CLI(q *fleet.Query) Surface {
	return Surface{Name: "cli", Answer: func(keys []string, s facts.Scope) (facts.Answer, error) {
		args := []string{"--rows", "-1"}
		for _, k := range keys {
			args = append(args, "--key", k)
		}
		for k, x := range map[string]string{"team": s.Team, "domain": s.Domain, "env": s.Env, "cluster": s.Cluster, "object": s.Object, "window": s.Window} {
			if x != "" {
				args = append(args, "--"+k, x)
			}
		}
		var a facts.Answer
		out, err := cli.FleetFactsOver(q, args...)
		if err != nil {
			return a, err
		}
		return a, json.Unmarshal(out, &a)
	}}
}

// MCP is the pacto_fleet_facts tool of an MCP server over q, in memory.
func MCP(t testing.TB, q *fleet.Query) Surface {
	t.Helper()
	ctx := context.Background()
	server, err := pactomcp.New("test", pactomcp.Authoring{}, pactomcp.Modes{Fleet: &pactomcp.FleetMode{Src: func(context.Context) (*fleet.Query, error) { return q, nil }}})
	if err != nil {
		t.Fatal(err)
	}
	t1, t2 := mcpsdk.NewInMemoryTransports()
	if _, err := server.Connect(ctx, t1, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "facts", Version: "1"}, nil).Connect(ctx, t2, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return Surface{Name: "mcp", Answer: func(keys []string, s facts.Scope) (facts.Answer, error) {
		var a facts.Answer
		args := map[string]any{"keys": keys, "rows": 0} // an MCP answer is capped at 8 KB: the totals, never every row at scale
		for k, x := range map[string]string{"team": s.Team, "domain": s.Domain, "env": s.Env, "cluster": s.Cluster, "object": s.Object, "window": s.Window} {
			if x != "" {
				args[k] = x
			}
		}
		res, err := session.CallTool(ctx, &mcpsdk.CallToolParams{Name: "pacto_fleet_facts", Arguments: args})
		if err != nil {
			return a, err
		}
		if res.IsError || len(res.Content) == 0 {
			return a, fmt.Errorf("pacto_fleet_facts: %+v", res.Content)
		}
		text, ok := res.Content[0].(*mcpsdk.TextContent)
		if !ok {
			return a, fmt.Errorf("pacto_fleet_facts answered %T", res.Content[0])
		}
		if err := json.Unmarshal([]byte(text.Text), &a); err != nil || len(a.Facts) == 0 {
			return a, fmt.Errorf("pacto_fleet_facts answered %.600s", text.Text)
		}
		return a, nil
	}}
}
