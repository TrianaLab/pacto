package dashboard

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/trianalab/pacto/v5/pkg/facts"
)

// factsInput is a GET /api/facts request: the keys, their one scope and how
// many rows each fact lists.
type factsInput struct {
	Keys    string `query:"keys" maxLength:"4096" doc:"Comma-separated fact keys; empty answers the fleet summary (facts.Summary)"`
	Team    string `query:"team" doc:"Canonical owner keys (team:<name>), comma-separated: the figures over those teams' services"`
	Domain  string `query:"domain" doc:"A business domain: the figures over its services"`
	Env     string `query:"env" doc:"An environment: the figures over what runs, or counts, in it"`
	Cluster string `query:"cluster" doc:"A cluster's name: the figures over the services observed running on it"`
	Object  string `query:"object" doc:"The entity an object fact is about: a team's owner key, a domain, a cluster"`
	Service string `query:"service" doc:"A service's name: its slice of a To do (todo.*)"`
	Config  string `query:"configuration" maxLength:"253" doc:"With service: one data box of it, a metric over that box's own runs"`
	Window  string `query:"window" pattern:"^(1d|7d|30d|90d|month)(/[0-9]{1,2})?$" doc:"A metric's window (default 30d); 1d is the last 24 hours; month is the calendar month to date, from its first day in UTC; <window>/<n> is its n-th bucket, oldest first (a day of 7d, else a week), as the stats answer's buckets part it"`
	Rows    int    `query:"rows" minimum:"-1" default:"100" doc:"Rows each fact lists, -1 for every row; total always counts them all"`
	Offset  int    `query:"offset" minimum:"0" doc:"The first row each fact lists: a list under a figure pages the rows of that same answer"`
}

func (s *Server) registerFactsOperation(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get-facts",
		Method:      http.MethodGet,
		Path:        "/api/facts",
		Summary:     "Figures by key and scope",
		Description: "Answers each named fact (pkg/facts): the rows it counts, their total, its unit, the scope, window and " +
			"environment it was taken over and asOf. Every figure the dashboard shows reads one, and pacto fleet facts and " +
			"pacto_fleet_facts answer the same function, so a heading, a badge, a drill, the CLI and MCP agree. A metric with " +
			"no run records read is known false: unknown, never 0.",
		Tags: []string{"Fleet"},
	}, s.getFacts)
}

func (s *Server) getFacts(ctx context.Context, in *factsInput) (*bodyOf[facts.Answer], error) {
	q, err := s.fleetQuery(ctx)
	if err != nil {
		return nil, err
	}
	sc := facts.Scope{Team: in.Team, Domain: in.Domain, Env: in.Env, Cluster: in.Cluster, Object: in.Object, Window: in.Window, Service: in.Service, Configuration: in.Config}
	keys := slices.DeleteFunc(strings.Split(in.Keys, ","), func(k string) bool { return k == "" })
	if len(keys) == 0 {
		keys = facts.Summary
	}
	fin := facts.Input{Q: q}
	if slices.ContainsFunc(keys, facts.ReadsLive) { // the caller's reads happen only for a fact that counts them
		fin.Live = s.factsLive(ctx, q)
	}
	if slices.ContainsFunc(keys, func(k string) bool { return strings.HasPrefix(k, "metric.") }) && s.opts.Stats != nil {
		if fin.Records, err = s.factRecords(ctx); err != nil {
			return nil, err
		}
	}
	out, err := facts.Many(fin, keys, sc, in.Offset, in.Rows)
	if fe := new(facts.Error); err != nil && errors.As(err, &fe) {
		return nil, huma.Error422UnprocessableEntity(fe.Msg)
	}
	if err != nil {
		return nil, err
	}
	return &bodyOf[facts.Answer]{Body: facts.Answer{Facts: out}}, nil
}

// factRecords are the run records the caller may count, the whole fleet's:
// each metric fact narrows them to its own scope (pkg/facts), and the backup
// runs of the data boxes in that scope join there through Live.Backups, so
// one record read answers every scope and the CLI and MCP count the same.
func (s *Server) factRecords(ctx context.Context) (*facts.Records, error) {
	r, err := s.readStats(ctx, "30d", statsScopeInput{})
	if err != nil {
		return nil, err
	}
	return &facts.Records{Set: r.set, Scope: r.scope, Now: r.now}, nil
}
