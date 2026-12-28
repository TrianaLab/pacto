package mcp

import (
	"context"
	"slices"
	"strings"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// fleetFactsTool answers the figures the dashboard shows, by key and scope,
// from the one function per key (pkg/facts) GET /api/facts and pacto fleet
// facts read.
func fleetFactsTool() *mcpsdk.Tool {
	return &mcpsdk.Tool{
		Name: "pacto_fleet_facts",
		Description: "Dashboard figures by key and scope: total, rows, unit, scope and asOf. No keys: the fleet " +
			"summary; an unknown key's refusal lists them. known false is unknown, never 0. Read-only.",
		InputSchema: inputSchema(map[string]property{
			"keys":          {Type: "array", Items: "string", Description: "Fact keys"},
			"team":          {Type: "string", Description: "Owner key"},
			"domain":        {Type: "string", Description: "Business domain"},
			"env":           {Type: "string", Description: "Environment"},
			"cluster":       {Type: "string", Description: "Cluster"},
			"object":        {Type: "string", Description: "Object"},
			"window":        {Type: "string", Enum: []string{"7d", "30d", "90d"}, Description: "Window"},
			"service":       {Type: "string", Description: "Service"},
			"configuration": {Type: "string", Description: "A service's data box"},
			"rows":          {Type: "integer", Description: "Rows, -1 all"},
		}, nil),
	}
}

type fleetFactsArgs struct {
	Keys          []string `json:"keys"`
	Team          string   `json:"team"`
	Domain        string   `json:"domain"`
	Env           string   `json:"env"`
	Cluster       string   `json:"cluster"`
	Object        string   `json:"object"`
	Window        string   `json:"window"`
	Service       string   `json:"service"`
	Configuration string   `json:"configuration"`
	Rows          int      `json:"rows"`
}

func fleetFactsHandler(q *fleet.Query, records func(context.Context, *fleet.Query) (*facts.Records, error), live func(context.Context, *fleet.Query) *facts.Live) mcpsdk.ToolHandlerFor[fleetFactsArgs, any] {
	return func(ctx context.Context, _ *mcpsdk.CallToolRequest, a fleetFactsArgs) (*mcpsdk.CallToolResult, any, error) {
		keys := a.Keys
		if len(keys) == 0 {
			keys = facts.Summary
		}
		in := facts.Input{Q: q}
		// a live fact reads the caller's delivery, drafts, blocks and Audit log as the dashboard reads them; none read answers unknown
		if live != nil && slices.ContainsFunc(keys, facts.ReadsLive) {
			in.Live = live(ctx, q)
		}
		// a metric counts the run records, read as the dashboard reads them; none read answers unknown
		if records != nil && slices.ContainsFunc(keys, func(k string) bool { return strings.HasPrefix(k, "metric.") }) {
			r, err := records(ctx, q)
			if err != nil {
				return nil, nil, err
			}
			in.Records = r
		}
		out, err := facts.Many(in, keys, facts.Scope{Team: a.Team, Domain: a.Domain, Env: a.Env, Cluster: a.Cluster, Object: a.Object, Window: a.Window, Service: a.Service, Configuration: a.Configuration}, 0, a.Rows)
		// every error facts.Many answers is the request's (a *facts.Error: an unknown key, a scope the key does not take or a
		// filter the fleet refuses), so it is a refused argument
		if err != nil {
			return nil, nil, refusal.New(refusal.ArgumentInvalid, "keys", err.Error())
		}
		r, err := jsonResult(facts.Answer{Facts: out})
		return r, nil, err
	}
}
