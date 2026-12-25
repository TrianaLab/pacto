package dashboard

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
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
	Window  string `query:"window" enum:"7d,30d,90d,month" doc:"A metric's window (default 30d); month is the calendar month to date, from its first day in UTC"`
	Rows    int    `query:"rows" minimum:"-1" default:"100" doc:"Rows each fact lists, -1 for every row; total always counts them all"`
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
		if fin.Records, err = s.factRecords(ctx, q, sc); err != nil {
			return nil, err
		}
	}
	out, err := facts.Many(fin, keys, sc, in.Rows)
	if fe := new(facts.Error); err != nil && errors.As(err, &fe) {
		return nil, huma.Error422UnprocessableEntity(fe.Msg)
	}
	if err != nil {
		return nil, err
	}
	return &bodyOf[facts.Answer]{Body: facts.Answer{Facts: out}}, nil
}

// factRecords are the run records the caller may count, with the backup runs
// of the services in scope joined (fact metric.backups counts what each data
// box's Backups section lists, R9-02).
// ponytail: the backup join reads each service's data boxes; a fleet-wide
// metric.backups at 10k services pays one Backups read per box.
func (s *Server) factRecords(ctx context.Context, q *fleet.Query, sc facts.Scope) (*facts.Records, error) {
	var aud *fleet.Audience
	if sc.Team != "" {
		aud = &fleet.Audience{OwnerKeys: strings.Split(sc.Team, ",")}
	}
	// ponytail: a filter of fixed kinds the fleet never refuses: no error to answer
	svcs, _ := q.EntityKeys(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindService}, Audience: aud, BusinessDomain: sc.Domain, Cluster: sc.Cluster, Template: fleet.TemplateExclude})
	if sc.Service != "" {
		svcs = slices.DeleteFunc(svcs, func(k string) bool {
			sv := q.SnapshotForSerialization().Services[fleet.ServiceKey(k)]
			return sv == nil || sv.Name != sc.Service
		})
	}
	var names []string
	snap := q.SnapshotForSerialization()
	for _, k := range svcs {
		if sv := snap.Services[fleet.ServiceKey(k)]; sv != nil {
			names = append(names, sv.Name)
		}
	}
	if len(names) == 0 {
		names = []string{""} // no service in scope: no record counts
	}
	r, err := s.readStats(ctx, "30d", statsScopeInput{Services: names, Configuration: sc.Configuration})
	if err != nil {
		return nil, err
	}
	return &facts.Records{Set: r.set, Scope: r.scope, Now: r.now, Configuration: sc.Configuration}, nil
}
