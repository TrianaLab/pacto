package dashboard

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"

	"github.com/danielgtaylor/huma/v2"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/runrecord/stats"
)

// factsPage bounds every page a live fact reads below each route's own
// largest (a test makes it 1, so every read pages).
var factsPage = 1000

// factAudit and factEnvironments are the Audit log and Stages reads a live
// fact makes (a test pages or fails them).
var (
	factAudit        = (*Server).getAudit
	factEnvironments = (*Server).deliveryEnvironments
	// factHistory and factStepsRead are the Stage history and step evaluation reads a live fact makes (a test fails them).
	factHistory   = (*Server).deliveryHistory
	factStepsRead = (*Server).deliverySteps
)

// factsLive is what GET /api/facts reads beyond the snapshot, for the
// caller: each reader runs the same function the dashboard's own route
// answers, once per request (sync.OnceValues), so a figure and the page it
// opens are one answer. A reader this dashboard has no source for stays nil:
// its facts answer unknown.
func (s *Server) factsLive(ctx context.Context, q *fleet.Query) *facts.Live {
	l := &facts.Live{}
	l.Caller = s.factCaller(ctx)
	if me, _ := s.whoIsLooking(ctx, q); me != nil {
		for _, t := range me.Teams {
			l.Mine = append(l.Mine, t.OwnerKey)
		}
	}
	// one data box's backups view, read by the route its page reads (GET /api/fleet/backups)
	l.Box = func(service, configuration, environment string) (*fleet.BackupsView, error) {
		return s.fleetBackups(ctx, q, &fleetBackupsInput{Service: service, Configuration: configuration, Environment: environment})
	}
	if s.opts.Delivery != nil {
		read := sync.OnceValues(func() (deliveryFacts, error) { return s.factDelivery(ctx) })
		l.Stages = func() ([]facts.Stage, error) { d, err := read(); return d.stages, err }
		l.Decisions = func() ([]facts.Decision, error) { d, err := read(); return d.decisions, err }
		l.Moving = func() ([]facts.Decision, error) { d, err := read(); return d.moving, err }
		l.Offers = func(service string) ([]facts.Stage, error) { return s.factStages(ctx, service) }
		// the one evaluation per step and candidate (GET /api/delivery/steps), and the ladders the environments read draws
		l.Steps = func(service string) ([]facts.StepEval, error) { return s.factSteps(ctx, service) }
		l.Ladders = sync.OnceValues(func() ([]facts.LadderStep, error) { return s.factLadders(ctx) })
		// one Stage's changes, read by the route the Stage page reads (GET /api/delivery/history)
		l.History = func(namespace, stage, cluster string) ([]facts.Change, error) {
			out, err := factHistory(s, ctx, &historyInput{Namespace: namespace, Stage: stage, Cluster: cluster})
			if err != nil {
				return nil, err
			}
			var cs []facts.Change
			for _, h := range out.Body.Histories {
				for _, e := range h.Entries {
					cs = append(cs, facts.Change{Operation: e.Operation, Type: e.Type, Refused: historyRefused(e)})
				}
			}
			return cs, nil
		}
		// the backup runs each data page's Backups section lists, read as the caller (backupsFor): metric.backups
		// counts them as GET /api/stats does
		l.Backups = func(services []string, configuration string, have []stats.Entry) ([]stats.Entry, error) {
			return s.backupsFor(ctx, q, configuration)(services, have), nil
		}
	}
	if s.opts.Drafts != nil {
		l.Drafts = sync.OnceValues(func() ([]facts.Draft, error) { return s.factDrafts(ctx) })
	}
	// a dashboard that serves no delivery holds no decision, and one with no drafts store holds no draft: a To do counts
	// none of either (known, never unknown), as the page's own Decide and Review read them; the delivery facts themselves
	// (Stages, their states) stay unknown, since Pacto reads no delivery here
	if s.opts.Delivery == nil {
		l.Decisions = func() ([]facts.Decision, error) { return nil, nil }
	}
	if s.opts.Drafts == nil {
		l.Drafts = func() ([]facts.Draft, error) { return nil, nil }
	}
	if s.opts.Audit != nil {
		l.Referrers = func(digest string) ([]string, error) { return s.factReferrers(ctx, digest) }
		l.Registries = func() (map[string]string, error) {
			page, err := factAudit(s, ctx, &auditInput{Limit: 1})
			if err != nil {
				return nil, err
			}
			out := map[string]string{}
			for _, r := range page.Body.Registries {
				out[r.Registry] = r.State
			}
			return out, nil
		}
	}
	if s.opts.Fleet != nil {
		l.Members = func(owner string) ([]string, error) { return s.factMembers(ctx, owner) }
	}
	if s.opts.ClusterJoins != nil {
		l.Clusters = sync.OnceValues(func() ([]facts.Cluster, error) { return s.factClusters(ctx) })
	}
	if s.opts.Blocks != nil {
		l.Blocks = func(kind string) ([]facts.Block, error) { return s.factBlocks(ctx, kind) }
		l.Touched = sync.OnceValues(func() ([]facts.Touched, error) { return s.factTouched(ctx) })
	}
	return l
}

// FactsLive is the facts.Live GET /api/facts reads, for a caller outside
// an HTTP request: `pacto fleet facts` and pacto_fleet_facts read these very
// readers over an in-process dashboard, so every live figure is one answer on
// every surface. ctx carries the caller as this dashboard's Delivery option
// reads it.
func (s *Server) FactsLive(ctx context.Context, q *fleet.Query) *facts.Live {
	if requestFrom(ctx) == nil {
		// an in-process read of GET /api/facts, never sent anywhere: only its context is read
		r := (&http.Request{Method: http.MethodGet, URL: &url.URL{Path: "/api/facts"}, Header: http.Header{}}).WithContext(ctx)
		ctx = context.WithValue(ctx, requestKey{}, r)
	}
	return s.factsLive(ctx, q)
}

// factCaller is who reads as GET /api/session answers them: the identity mode, whether they are an agent (a service
// account or the pacto:agents group, as the drafts store reads an author) and their teams (each group that names no role,
// no team- prefix); nil while nobody is signed in on a shared dashboard.
func (s *Server) factCaller(ctx context.Context) *facts.Caller {
	a := s.authSummary(ctx)
	st := a.State
	if a.Mode == "shared" && !st.SignedIn {
		return nil
	}
	c := &facts.Caller{Mode: a.Mode, Agent: strings.HasPrefix(st.User, "system:serviceaccount:") || slices.Contains(st.Groups, "pacto:agents")}
	for _, g := range st.Groups {
		if !strings.Contains(g, ":") && !strings.HasPrefix(g, "pacto-") {
			if t := strings.TrimPrefix(g, "team-"); !slices.Contains(c.Teams, t) {
				c.Teams = append(c.Teams, t)
			}
		}
	}
	return c
}

// factSteps is one service's steps as GET /api/delivery/steps evaluates them.
func (s *Server) factSteps(ctx context.Context, service string) ([]facts.StepEval, error) {
	out, err := factStepsRead(s, ctx, &stepsInput{Service: service})
	if err != nil {
		return nil, err
	}
	steps := make([]facts.StepEval, len(out.Body.Steps))
	for i, st := range out.Body.Steps {
		steps[i] = facts.StepEval{Namespace: st.Namespace, Stage: st.Stage, Cluster: st.Cluster, Environment: st.Environment}
		for _, g := range st.Gates {
			steps[i].Gates = append(steps[i].Gates, facts.StepGate{Type: g.Type, Name: g.Name, Result: g.Result, Platform: g.Platform, After: g.After, In: g.In})
		}
	}
	return steps, nil
}

// factLadders is every ladder step GET /api/delivery/environments draws, with the gates its Stages run.
func (s *Server) factLadders(ctx context.Context) ([]facts.LadderStep, error) {
	in := &environmentsInput{}
	in.Limit = 1
	page, err := factEnvironments(s, ctx, in)
	if err != nil {
		return nil, err
	}
	var out []facts.LadderStep
	for _, l := range page.Body.Ladders {
		for _, seg := range l.Segments {
			ls := facts.LadderStep{Ladder: l.Name, From: seg.From, To: seg.To}
			for _, g := range seg.Gates {
				ls.Gates = append(ls.Gates, facts.LadderGate{Type: g.Type, Block: g.Block, Platform: g.Platform, State: g.State})
			}
			out = append(out, ls)
		}
	}
	return out, nil
}

// factStages is one service's Stages as GET /api/delivery/environments
// answers its rows: the version each runs and the actions the caller may ask
// for there.
func (s *Server) factStages(ctx context.Context, service string) ([]facts.Stage, error) {
	var out []facts.Stage
	in := &environmentsInput{Service: service}
	in.Limit = min(200, factsPage) // the most one page holds
	for {
		page, err := factEnvironments(s, ctx, in)
		if err != nil {
			return nil, err
		}
		for _, r := range page.Body.Environments {
			st := facts.Stage{Service: r.Service, Environment: r.Environment, Namespace: r.Namespace, Name: r.Stage, State: r.State, Held: r.Held, Gates: r.GateKinds, Version: r.Version, Verified: r.Verified,
				Cluster: r.Cluster, Candidate: r.Candidate, Pointer: r.Pointer, Tier: envTier(r.Environment), FrozenReason: r.FrozenReason, Level: r.Level}
			if r.Paused != nil {
				st.PauseMessage = r.Paused.Message
			}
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

// deliveryFacts are the caller's Stages and the decisions waiting on them,
// from one pass over the delivery lists.
type deliveryFacts struct {
	stages    []facts.Stage
	decisions []facts.Decision
	// moving is every version change not concluded yet, as the environments answer's moving list holds them.
	moving []facts.Decision
}

// factDelivery is every Stage the caller may read, Pacto's own left out,
// each row as GET /api/delivery/environments words it (environmentRowOf: its
// one state, held count and gates), and every operation held for a person on
// one of them, as GET /api/delivery/inflight lists its decisions; one read of
// the delivery lists answers both. The versions a Stage runs are read per
// service (factStages), where a figure needs them.
func (s *Server) factDelivery(ctx context.Context) (deliveryFacts, error) {
	api, err := s.deliveryFor(ctx)
	if err != nil {
		return deliveryFacts{}, err
	}
	caller, err := api.WhoAmI(ctx)
	if err != nil {
		return deliveryFacts{}, err
	}
	stages, ops, l, _, err := s.listsAll(ctx, api, true)
	if err != nil {
		return deliveryFacts{}, err
	}
	held := map[string]int{}
	for _, o := range ops {
		if o.Status.Phase == delivery.PhaseHeld {
			held[delivery.StageKey(o.Metadata, o.Spec.Stage)]++
		}
	}
	_, stages = s.selfApart(&environmentsInput{}, stages)
	paused := pausesOf(ctx, api, &l, stages)
	var out deliveryFacts
	for _, st := range stages {
		r := environmentRowOf(st, held, paused, caller, nil, false)
		out.stages = append(out.stages, facts.Stage{Service: r.Service, Environment: r.Environment, Namespace: r.Namespace, Name: r.Stage, State: r.State, Held: r.Held, Gates: r.GateKinds,
			Cluster: r.Cluster, Candidate: r.Candidate, Pointer: r.Pointer, Tier: envTier(r.Environment)})
	}
	byStage := delivery.StagesByName(stages)
	for _, m := range allMovingChanges(ops, byStage, nil, nil) {
		out.moving = append(out.moving, facts.Decision{Namespace: m.Namespace, Name: m.Name, Service: m.Service, Environment: m.Environment, Type: m.Type})
	}
	for _, o := range ops {
		st := byStage[delivery.StageKey(o.Metadata, o.Spec.Stage)]
		if o.Status.Phase != delivery.PhaseHeld || st == nil || o.Metadata.Cluster != "" { // another cluster's change is read-only here
			continue
		}
		d := facts.Decision{Namespace: o.Metadata.Namespace, Name: o.Metadata.Name, Service: st.Spec.Service.Name, Environment: st.Spec.Environment, Type: string(o.Spec.Type)}
		if p := o.Status.Plan; p != nil {
			d.Version = p.ToVersion
		}
		out.decisions = append(out.decisions, d)
	}
	return out, nil
}

// factDrafts is every pending draft the caller sees, as GET
// /api/block/drafts pages them, each with whether the caller may publish it.
func (s *Server) factDrafts(ctx context.Context) ([]facts.Draft, error) {
	var out []facts.Draft
	in := &blockDraftsInput{PageSize: min(500, factsPage)}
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
	in := &auditInput{Limit: min(1000, factsPage)}
	in.Match = digest
	var rows []string
	for {
		page, err := factAudit(s, ctx, in)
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
	in := &blockListInput{Kind: kind, PageSize: min(50, factsPage)}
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

// factTouched is every object Pacto touches, read by the same function as
// GET /api/block/list?touched=true, every page.
func (s *Server) factTouched(ctx context.Context) ([]facts.Touched, error) {
	var out []facts.Touched
	in := &blockListInput{Touched: true, PageSize: min(500, factsPage)}
	for {
		page, err := s.blockList(ctx, s.opts.Blocks, in)
		if err != nil {
			return nil, err
		}
		for _, o := range page.Body.Objects {
			out = append(out, facts.Touched{Relation: string(o.Relation), Cluster: o.Cluster, Kind: o.GVK.Kind, Namespace: o.Namespace, Name: o.Name})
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

// factMembers is the people on the team owner as GET /api/fleet/team lists
// them; a team no contract or owner-policy rule names has none.
func (s *Server) factMembers(ctx context.Context, owner string) ([]string, error) {
	out, err := s.fleetTeam(ctx, &fleetTeamInput{Owner: owner})
	if err != nil {
		var se huma.StatusError
		if errors.As(err, &se) && se.GetStatus() == http.StatusNotFound {
			return []string{}, nil
		}
		return nil, err
	}
	rows := make([]string, 0, len(out.Body.Members))
	for _, m := range out.Body.Members {
		rows = append(rows, m.Identity)
	}
	return rows, nil
}

// factClusters is the clusters of GET /api/fleet/clusters, each once: the
// hub, each member not removed (pending when it waits for approval) and each
// candidate no member is, by its UID match or its name.
func (s *Server) factClusters(ctx context.Context) ([]facts.Cluster, error) {
	l, err := s.opts.ClusterJoins(ctx)
	if err != nil {
		return nil, err
	}
	return clusterFacts(l), nil
}

// clusterFacts is l's clusters, each once.
func clusterFacts(l delivery.ClusterJoinList) []facts.Cluster {
	hub := cmp.Or(l.Hub.Name, "hub")
	out := []facts.Cluster{{Name: hub, Kind: "hub"}}
	members := map[string]bool{}
	for _, c := range l.Clusters {
		if c.State == delivery.JoinRemoved {
			continue
		}
		name := cmp.Or(c.Name, c.UID)
		members[name] = true
		out = append(out, facts.Cluster{Name: name, Kind: "member", Pending: c.State == delivery.JoinPending})
	}
	seen := map[string]bool{}
	for _, c := range l.Candidates {
		name := cmp.Or(c.DisplayName, c.Name)
		if c.Match != "unmatched" || members[name] || members[c.Name] || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, facts.Cluster{Name: name, Kind: "found"})
	}
	return out
}
