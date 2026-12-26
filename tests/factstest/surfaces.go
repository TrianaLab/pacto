package factstest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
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
		for k, x := range map[string]string{"team": s.Team, "domain": s.Domain, "env": s.Env, "cluster": s.Cluster, "object": s.Object, "window": s.Window, "service": s.Service} {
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

// CLI is `pacto fleet facts -o json` over q, its metrics over rec (the
// stats repository --registry reads) and its live facts over live (the
// dashboard's readers, dashboard.Server.FactsLive); nil reads none.
func CLI(q *fleet.Query, rec *facts.Records, live *facts.Live) Surface {
	return Surface{Name: "cli", Records: rec != nil, Answer: func(keys []string, s facts.Scope) (facts.Answer, error) {
		args := []string{"--rows", "-1"}
		for _, k := range keys {
			args = append(args, "--key", k)
		}
		for k, x := range map[string]string{"team": s.Team, "domain": s.Domain, "env": s.Env, "cluster": s.Cluster, "object": s.Object, "window": s.Window, "service": s.Service} {
			if x != "" {
				args = append(args, "--"+k, x)
			}
		}
		var a facts.Answer
		out, err := cli.FleetFactsOver(q, rec, live, args...)
		if err != nil {
			return a, err
		}
		return a, json.Unmarshal(out, &a)
	}}
}

// MCP is the pacto_fleet_facts tool of an MCP server over q, in memory, its
// metrics over rec and its live facts over live (nil reads none).
func MCP(t testing.TB, q *fleet.Query, rec *facts.Records, live *facts.Live) Surface {
	t.Helper()
	ctx := context.Background()
	var opts pactomcp.FleetOptions
	if rec != nil {
		opts.Records = func(context.Context, *fleet.Query) (*facts.Records, error) { return rec, nil }
	}
	if live != nil {
		opts.Live = func(context.Context, *fleet.Query) *facts.Live { return live }
	}
	server, err := pactomcp.New("test", pactomcp.Authoring{}, pactomcp.Modes{Fleet: &pactomcp.FleetMode{Src: func(context.Context) (*fleet.Query, error) { return q, nil }, Opts: opts}})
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
	return Surface{Name: "mcp", Records: rec != nil, Answer: func(all []string, s facts.Scope) (facts.Answer, error) {
		// an MCP answer is capped at 8 KB: a few keys per call, as an agent asks
		var out facts.Answer
		for keys := range slices.Chunk(all, 8) {
			a, err := mcpCall(ctx, session, keys, s)
			if err != nil {
				return out, err
			}
			out.Facts = append(out.Facts, a.Facts...)
		}
		return out, nil
	}}
}

func mcpCall(ctx context.Context, session *mcpsdk.ClientSession, keys []string, s facts.Scope) (facts.Answer, error) {
	{
		var a facts.Answer
		args := map[string]any{"keys": keys, "rows": 0} // an MCP answer is capped at 8 KB: the totals, never every row at scale
		for k, x := range map[string]string{"team": s.Team, "domain": s.Domain, "env": s.Env, "cluster": s.Cluster, "object": s.Object, "window": s.Window, "service": s.Service} {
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
	}
}
