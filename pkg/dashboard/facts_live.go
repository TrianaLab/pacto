package dashboard

import (
	"context"
	"slices"
	"sync"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// factsLive is what GET /api/facts reads beyond the snapshot, for the
// caller: each reader runs the same function the dashboard's own route
// answers, once per request (sync.OnceValues), so a figure and the page it
// opens are one answer. A reader this dashboard has no source for stays nil:
// its facts answer unknown.
func (s *Server) factsLive(ctx context.Context, q *fleet.Query) *facts.Live {
	l := &facts.Live{}
	if me, _ := s.whoIsLooking(ctx, q); me != nil {
		for _, t := range me.Teams {
			l.Mine = append(l.Mine, t.OwnerKey)
		}
	}
	if s.opts.Delivery != nil {
		l.Stages = sync.OnceValues(func() ([]facts.Stage, error) { return s.factStages(ctx, "") })
		l.Decisions = sync.OnceValues(func() ([]facts.Decision, error) { return s.factDecisions(ctx) })
		l.Offers = func(service string) ([]facts.Stage, error) { return s.factStages(ctx, service) }
	}
	if s.opts.Drafts != nil {
		l.Drafts = sync.OnceValues(func() ([]facts.Draft, error) { return s.factDrafts(ctx) })
	}
	if s.opts.Audit != nil {
		l.Referrers = func(digest string) ([]string, error) { return s.factReferrers(ctx, digest) }
	}
	if s.opts.Blocks != nil {
		l.Blocks = func(kind string) ([]facts.Block, error) { return s.factBlocks(ctx, kind) }
	}
	return l
}

// factStages is every Stage the caller may read, as GET
// /api/delivery/environments answers its rows (Pacto's own left out); with
// service, that service's Stages with the actions the caller may ask for.
func (s *Server) factStages(ctx context.Context, service string) ([]facts.Stage, error) {
	var out []facts.Stage
	in := &environmentsInput{Service: service}
	in.Limit = 200 // the most one page holds
	for {
		page, err := s.deliveryEnvironments(ctx, in)
		if err != nil {
			return nil, err
		}
		for _, r := range page.Body.Environments {
			st := facts.Stage{Service: r.Service, Environment: r.Environment, Namespace: r.Namespace, Name: r.Stage, State: r.State, Held: r.Held, Gates: r.GateKinds, Version: r.Version, Verified: r.Verified}
			for _, o := range r.Offers {
				st.Offers = append(st.Offers, facts.Offer{Action: o.Action, Available: o.Available, Reason: o.Reason})
			}
			out = append(out, st)
		}
		if page.Body.Page.NextOffset == nil {
			return out, nil
		}
		in.Offset = *page.Body.Page.NextOffset
	}
}

// factDecisions is every held operation waiting for a person on a Stage
// the caller sees, as GET /api/delivery/inflight lists its decisions.
func (s *Server) factDecisions(ctx context.Context) ([]facts.Decision, error) {
	out, err := s.deliveryInflight(ctx, &inflightInput{})
	if err != nil {
		return nil, err
	}
	env := map[string]string{}
	if stages, err := s.factStages(ctx, ""); err == nil {
		for _, st := range stages {
			env[st.Namespace+"/"+st.Name] = st.Environment
		}
	}
	var rows []facts.Decision
	for _, d := range out.Body.AllDecisions {
		if d.ReadOnly {
			continue
		}
		rows = append(rows, facts.Decision{Namespace: d.Namespace, Name: d.Name, Service: d.Service, Environment: env[d.Namespace+"/"+d.Stage],
			Version: d.ToVersion, Type: string(d.Type)})
	}
	return rows, nil
}

// factDrafts is every pending draft the caller sees, as GET
// /api/block/drafts pages them, each with whether the caller may publish it.
func (s *Server) factDrafts(ctx context.Context) ([]facts.Draft, error) {
	var out []facts.Draft
	in := &blockDraftsInput{PageSize: 500}
	for {
		page, err := s.blockDrafts(ctx, s.opts.Drafts, in)
		if err != nil {
			return nil, err
		}
		for _, d := range page.Body.Drafts {
			out = append(out, facts.Draft{ID: d.ID, Kind: d.Kind, Name: d.Name, Author: d.Author, Publishable: d.NotPublishable == ""})
		}
		if page.Body.NextCursor == "" {
			return out, nil
		}
		in.Cursor = page.Body.NextCursor
	}
}

// factReferrers is the artifacts the Audit log holds that refer to digest.
func (s *Server) factReferrers(ctx context.Context, digest string) ([]string, error) {
	in := &auditInput{Limit: 1000}
	in.Match = digest
	var rows []string
	for {
		page, err := s.getAudit(ctx, in)
		if err != nil {
			return nil, err
		}
		for _, e := range page.Body.Events {
			if e.Subject == digest {
				rows = append(rows, e.Kind+" "+e.Digest)
			}
		}
		if page.Body.Next == "" {
			return rows, nil
		}
		in.Cursor = page.Body.Next
	}
}

// factBlocks is the published blocks of kind the caller may see, as GET
// /api/block/list pages them.
func (s *Server) factBlocks(ctx context.Context, kind string) ([]facts.Block, error) {
	var out []facts.Block
	in := &blockListInput{Kind: kind, PageSize: 50}
	for {
		page, err := s.blockList(ctx, s.opts.Blocks, in)
		if err != nil {
			return nil, err
		}
		for _, b := range page.Body.Blocks {
			out = append(out, facts.Block{Name: b.Name, Values: b.Values})
		}
		if page.Body.NextCursor == "" {
			return out, nil
		}
		in.Cursor = page.Body.NextCursor
	}
}

// gateKinds is the gate kinds a Stage declares, by their spec names.
func gateKinds(g delivery.Gates) []string {
	var out []string
	if g.Vulnerabilities != nil {
		out = append(out, "vulnerabilities")
	}
	if g.Waves != nil {
		out = append(out, "waves")
	}
	if g.ErrorBudget != nil {
		out = append(out, "errorBudget")
	}
	if len(g.Verify.Checks) > 0 {
		out = append(out, "verify")
	}
	return slices.Clip(out)
}
