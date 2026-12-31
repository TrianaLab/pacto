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
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/trianalab/pacto/v5/pkg/block"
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
	// factInbox and factDrafts are the inbox and drafts reads the waiting changes make (a test pages or fails them).
	factInbox  = (*Server).deliveryInbox
	factDrafts = (*Server).blockDrafts
	// factAutonomy is the autonomy read agents.autonomy makes, one service at a time (a test fails it).
	factAutonomy = (*Server).deliveryAutonomy
)

// factsLive is what GET /api/facts reads beyond the snapshot, for the
// caller: each reader runs the same function the dashboard's own route
// answers, once per request (sync.OnceValues), so a figure and the page it
// opens are one answer. A reader this dashboard has no source for stays nil:
// its facts answer unknown.
func (s *Server) factsLive(ctx context.Context, q *fleet.Query) *facts.Live {
	ctx = withListsMemo(ctx) // one listing of the delivery lists for every reader below
	l := &facts.Live{}
	me := s.personSelf(ctx, q)
	l.Caller = me.caller
	// one data box's backups view, read by the route its page reads (GET /api/fleet/backups)
	l.Box = func(service, configuration, environment string) (*fleet.BackupsView, error) {
		return s.fleetBackups(ctx, q, &fleetBackupsInput{Service: service, Configuration: configuration, Environment: environment})
	}
	// the ladders, with or without Delivery: a dashboard that serves none still has the published platform map's
	l.Ladders = sync.OnceValues(func() ([]facts.Ladder, error) { return s.factLadders(ctx) })
	if s.opts.Delivery != nil {
		s.liveDelivery(ctx, q, l)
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
		l.Referrers = memoBy(func(digest string) ([]string, error) { return s.factReferrers(ctx, digest) })
		l.Registries = func() (map[string]string, error) {
			// the registries' states as the page lists them, read without tallying the log (auditlog.Reader.Registries):
			// how far the log can be trusted is no caller's, so it reads no view and fails on none
			out := map[string]string{}
			for _, r := range s.opts.Audit.Registries() {
				out[r.Registry] = r.State
			}
			return out, nil
		}
		// one read per filters: the page's heading and each legend group of the same filters share it
		type answer struct {
			events []facts.AuditEvent
			known  bool
		}
		events := memoBy(func(filters string) (answer, error) {
			e, k, err := s.auditEvents(ctx, filters)
			return answer{e, k}, err
		})
		l.AuditEvents = func(filters string) ([]facts.AuditEvent, bool, error) {
			a, err := events(filters)
			return a.events, a.known, err
		}
	}
	if s.opts.Impact != nil {
		l.Portability = s.factPortability(ctx, q)
	}
	if s.opts.Fleet != nil {
		l.Members = memoBy(func(owner string) ([]string, error) { return s.factMembers(ctx, owner) })
	}
	if s.opts.ClusterJoins != nil {
		l.Clusters = sync.OnceValues(func() ([]facts.Cluster, error) { return s.factClusters(ctx) })
	}
	if s.opts.Blocks != nil {
		l.Blocks = memoBy(func(kind string) ([]facts.Block, error) { return s.factBlocks(ctx, kind, "") })
		l.BlocksNamed = func(kind, q string) ([]facts.Block, error) { return s.factBlocks(ctx, kind, q) }
		l.Touched = sync.OnceValues(func() ([]facts.Touched, error) { return s.factTouched(ctx) })
	}
	return l
}

// memoBy is f answered once per argument: one request's facts read each
// live source once, however many keys ask it.
func memoBy[K comparable, V any](f func(K) (V, error)) func(K) (V, error) {
	var mu sync.Mutex
	m := map[K]func() (V, error){}
	return func(k K) (V, error) {
		mu.Lock()
		once, ok := m[k]
		if !ok {
			once = sync.OnceValues(func() (V, error) { return f(k) })
			m[k] = once
		}
		mu.Unlock()
		return once()
	}
}

// liveDelivery fills the delivery readers of l, for a dashboard that serves delivery (factsLive).
func (s *Server) liveDelivery(ctx context.Context, q *fleet.Query, l *facts.Live) {
	ctx = withStepsRead(ctx) // every step this answer evaluates reads the Stages and changes once (stepsRead)
	read := sync.OnceValues(func() (deliveryFacts, error) { return s.factDelivery(ctx) })
	l.Stages = func() ([]facts.Stage, error) { d, err := read(); return d.stages, err }
	l.Decisions = func() ([]facts.Decision, error) { d, err := read(); return d.decisions, err }
	l.Moving = func() ([]facts.Decision, error) { d, err := read(); return d.moving, err }
	l.Waiting = sync.OnceValues(func() ([]facts.Stopped, error) {
		d, err := read()
		if err != nil {
			return nil, err
		}
		return s.factWaiting(ctx, d.stages)
	})
	l.VerifiedToday = memoBy(func(env string) ([]string, error) { return s.factVerifiedToday(ctx, env) })
	l.Approvals = func() ([]facts.Approval, error) { d, err := read(); return d.approvals, err }
	l.Offers = memoBy(func(service string) ([]facts.Stage, error) { return s.factStages(ctx, service) })
	l.Autonomy = memoBy(func(service string) ([]facts.StageLevel, error) { return s.factAutonomyOf(ctx, service) })
	l.Steps = s.factSteps(ctx)
	l.Blocked = sync.OnceValues(func() ([]facts.Step, error) { return factStepsOf(s, ctx, &stepsInput{Blocked: true}) })
	// the ladder proposal the caller may confirm, read as GET /api/delivery/inbox reads it (inboxLadder)
	l.Ladder = sync.OnceValues(func() (string, error) { return s.factLadder(ctx) })
	// one Stage's changes, read by the route the Stage page reads (GET /api/delivery/history)
	history := memoBy(func(k [3]string) ([]facts.Change, error) { return s.factStageChanges(ctx, k[0], k[1], k[2]) })
	l.History = func(namespace, stage, cluster string) ([]facts.Change, error) {
		return history([3]string{namespace, stage, cluster})
	}
	// the backup runs each data page's Backups section lists, read as the caller (backupsFor): metric.backups
	// counts them as GET /api/stats does
	l.Backups = func(services []string, configuration string, have []stats.Entry) ([]stats.Entry, error) {
		return s.backupsFor(ctx, q, configuration)(services, have), nil
	}
}

// factLadder is the digest of the installation ladder proposal the caller may confirm: the inbox's ladder when a person
// the apiserver lets approve it reads it in full and it proposes a rung ("" otherwise), as the To do's Review lists it.
func (s *Server) factLadder(ctx context.Context) (string, error) {
	api, err := s.deliveryFor(ctx)
	if err != nil {
		return "", err
	}
	caller, err := api.WhoAmI(ctx)
	if err != nil {
		return "", err
	}
	// the confirmation is the ladder owner's decision (kindOwners: team platform): listed only for a person the one rule
	// lets decide it, so a row never offers what its Confirm then refuses
	who := s.factCaller(ctx)
	if who == nil || !facts.MayOf(*who, kindOwners()[string(block.KindLadder)], "decide").Allowed {
		return "", nil
	}
	if l := inboxLadder(ctx, api, caller, &Listing{}); l != nil && l.CanConfirm && len(l.Proposal) > 0 && l.Unread == "" {
		return l.ProposalDigest, nil
	}
	return "", nil
}

// factStageChanges is one Stage's changes, read by the route the Stage page reads (GET /api/delivery/history).
func (s *Server) factStageChanges(ctx context.Context, namespace, stage, cluster string) ([]facts.Change, error) {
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
	return s.factsLive(s.withClock(ctx), q)
}

// factCaller is who reads, the caller of the one person.self record (personSelf, RC38): the identity mode, whether
// they are an agent and their teams, as /api/me names them; nil while nobody is signed in on a shared dashboard.
func (s *Server) factCaller(ctx context.Context) *facts.Caller {
	q, _ := s.fleetQueryIf(ctx)
	return s.personSelf(ctx, q).caller
}

// agentCaller says whether st is an agent as delivery classifies one: by the published identity policy when delivery
// is served (its agentGroups, the classification admission and AdmitPrincipal use), else by the chart's default
// policy; a service account and the pacto:agents group are agents either way. Nobody named is no agent.
func (s *Server) agentCaller(ctx context.Context, st AuthState) bool {
	if st.User == "" {
		return false
	}
	p := delivery.DefaultClassPolicy()
	if s.opts.Delivery != nil {
		if api, err := s.deliveryFor(ctx); err == nil {
			if c, err := api.WhoAmI(ctx); err == nil {
				p.AgentGroups, p.HumanGroups = append(c.Policy.AgentGroups, p.AgentGroups...), c.Policy.HumanGroups
			}
		}
	}
	return p.Classify(delivery.Identity{User: st.User, Groups: st.Groups}) == delivery.ClassAgent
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
				Cluster: r.Cluster, Candidate: r.Candidate, CandidateVersion: r.CandidateVersion, Pointer: r.Pointer, Tier: envTier(r.Environment), Level: r.Level}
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
	// approvals is every decision a person recorded on a change (the operation's approvals the promoter consumed).
	approvals []facts.Approval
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
	stages, ops, l, f, err := s.listsAll(ctx, api, true)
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
		// State is the condition the step evaluation leads with (stageState, as serviceSteps sets ev.Condition)
		out.stages = append(out.stages, facts.Stage{Service: r.Service, Environment: r.Environment, Namespace: r.Namespace, Name: r.Stage, State: stageState(st, held, paused), Held: r.Held, Gates: r.GateKinds,
			Verified: r.Verified, Cluster: r.Cluster, Candidate: r.Candidate, CandidateVersion: r.CandidateVersion, Pointer: r.Pointer, Tier: envTier(r.Environment)})
	}
	byStage := delivery.StagesByName(stages)
	// the changes asked of the caller are the inbox's own (GET /api/delivery/inbox held: inboxQueues, then decidable),
	// one answer rule for a person, a role and a team, never a team match of its own
	mine, _, _ := inboxQueues(ctx, ops, "", nil, caller, f.access(stages))
	mine = decidable(ctx, api, &l, mine, byStage)
	asks := map[string]bool{}
	for _, it := range mine {
		asks[it.Namespace+"/"+it.Name] = true
	}
	for _, m := range allMovingChanges(ops, byStage, nil, nil) {
		out.moving = append(out.moving, facts.Decision{Namespace: m.Namespace, Name: m.Name, Service: m.Service, Environment: m.Environment, Type: m.Type, State: m.State})
	}
	for _, o := range ops {
		out.addOperation(o, byStage[delivery.StageKey(o.Metadata, o.Spec.Stage)], asks)
	}
	return out, nil
}

// addOperation adds the approvals of operation o on Stage st (nil when the
// caller reads no such Stage) and, when o is held for a person on this
// cluster, its decision; asks holds the changes asked of the caller.
func (out *deliveryFacts) addOperation(o delivery.OperationObject, st *delivery.StageObject, asks map[string]bool) {
	if st != nil {
		for _, a := range o.Status.Approvals {
			out.approvals = append(out.approvals, facts.Approval{Service: st.Spec.Service.Name, Environment: st.Spec.Environment,
				Version: planVersion(o.Status.Plan), Digest: o.Spec.Params.To, By: a.By, Decision: string(a.Decision)})
		}
	}
	if o.Status.Phase != delivery.PhaseHeld || st == nil || o.Metadata.Cluster != "" { // another cluster's change is read-only here
		return
	}
	d := facts.Decision{Namespace: o.Metadata.Namespace, Name: o.Metadata.Name, Service: st.Spec.Service.Name, Environment: st.Spec.Environment, Type: string(o.Spec.Type),
		AsksCaller: asks[o.Metadata.Namespace+"/"+o.Metadata.Name]}
	if p := o.Status.Plan; p != nil {
		d.Version, d.Asked = p.ToVersion, p.Floor.Owners // the teams the inbox asks (inboxItem), never the service's owner alone
	}
	out.decisions = append(out.decisions, d)
}

// factStepsOf is the steps GET /api/delivery/steps answers for in (deliverySteps), as facts read them.
func factStepsOf(s *Server, ctx context.Context, in *stepsInput) ([]facts.Step, error) {
	out, err := factStepsRead(s, ctx, in)
	if err != nil {
		return nil, err
	}
	steps := make([]facts.Step, len(out.Body.Steps))
	for i, ev := range out.Body.Steps {
		steps[i] = factStep(ev)
	}
	return steps, nil
}

// factSteps reads one service's path to production as GET
// /api/delivery/steps answers it (deliverySteps, the one evaluation per step
// and candidate), once per service per request.
func (s *Server) factSteps(ctx context.Context) func(string) ([]facts.Step, error) {
	var mu sync.Mutex
	done := map[string]func() ([]facts.Step, error){}
	return func(service string) ([]facts.Step, error) {
		mu.Lock()
		read, ok := done[service]
		if !ok {
			read = sync.OnceValues(func() ([]facts.Step, error) { return factStepsOf(s, ctx, &stepsInput{Service: service}) })
			done[service] = read
		}
		mu.Unlock()
		return read()
	}
}

// factStep is one evaluated step as pkg/facts reads it.
func factStep(ev StepEvaluation) facts.Step {
	st := facts.Step{Service: ev.Service, Environment: ev.Environment, Namespace: ev.Namespace, Name: ev.Stage, Candidate: ev.Candidate, Running: ev.Running,
		Operation: ev.Operation, Recorded: ev.Recorded, State: ev.State, Next: ev.Next, Condition: ev.Condition, Frozen: ev.Frozen, Paused: ev.Paused, Held: ev.Held,
		Verified: ev.Verified, Approve: ev.Approve, Consumers: ev.Consumers}
	for _, a := range ev.Approvals {
		st.Approvals = append(st.Approvals, a.By+":"+string(a.Decision))
	}
	if ev.Hold != nil {
		st.HoldWhy = ev.Hold.Why
	}
	for _, g := range ev.Gates {
		st.Gates = append(st.Gates, facts.StepGate{Type: g.Type, Name: g.Name, Block: g.Block, Rule: g.Rule, Result: g.Result, Reason: g.Reason, Remedy: g.Remedy,
			By: g.By, At: g.At, Measured: g.Measured, Threshold: g.Threshold, Platform: g.Platform, After: g.After, In: g.In, Blocking: g.Blocking})
	}
	return st
}

// factLadders is the ladders GET /api/delivery/environments answers, each
// step with its gates (the platform map's marked), as pkg/facts reads them.
func (s *Server) factLadders(ctx context.Context) ([]facts.Ladder, error) {
	in := &environmentsInput{}
	in.Limit = 1 // the ladders are taken over every Stage, whatever the page
	var ls []DeliveryLadder
	if s.opts.Delivery != nil {
		switch page, err := factEnvironments(s, ctx, in); {
		case deliveryNotInstalled(err): // no Delivery: the published platform map's ladders are the installation's
		case err != nil:
			return nil, err
		default:
			ls = page.Body.Ladders
		}
	}
	ls = append(ls, s.mapOnlyLadders(ctx, ls)...)
	out := make([]facts.Ladder, len(ls))
	for i, l := range ls {
		out[i] = facts.Ladder{ID: l.ID, Name: l.Name}
		for _, seg := range l.Segments {
			step := facts.LadderStep{From: seg.From, To: seg.To}
			for _, g := range seg.Gates {
				step.Gates = append(step.Gates, facts.LadderGate{Type: g.Type, Block: g.Block, State: g.State, Rule: g.Rule, Platform: g.Platform, Stages: g.Stages, Holds: g.Holds, Threshold: g.Threshold})
			}
			out[i].Steps = append(out[i].Steps, step)
		}
	}
	return out, nil
}

// mapOnlyLadders are the ladders the published platform map declares that
// no ladder of read follows yet (no Stage, or no Delivery at all), each
// step holding the gate blocks the map names on it (withMapGates): the
// installed ladder is one fact, so its chip, its steps and their gates
// read the same gates the map's document names (cold test W8: the starter
// ladder's gates read unknown, none and "Already on this step" at once).
func (s *Server) mapOnlyLadders(ctx context.Context, read []DeliveryLadder) []DeliveryLadder {
	m, _, ok := s.mapGates(ctx)
	if !ok || m == nil {
		return nil
	}
	var out []DeliveryLadder
	for _, ml := range m.Ladders {
		if len(ml.Path) < 2 || slices.ContainsFunc(read, func(l DeliveryLadder) bool { return slices.Equal(l.Stations, ml.Path) }) {
			continue
		}
		l := DeliveryLadder{ID: strings.Join(ml.Path, ">"), Name: ml.Name, Stations: ml.Path, Provenance: "declared", Source: "the platform map"}
		for i := 1; i < len(ml.Path); i++ {
			l.Segments = append(l.Segments, LadderSegment{From: ml.Path[i-1], To: ml.Path[i]})
		}
		out = append(out, l)
	}
	s.namedGates(ctx, out)
	markPlatform(out, out)
	groupGates(out)
	return out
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
			out = append(out, facts.Draft{ID: d.ID, Kind: d.Kind, Name: d.Name, Origin: d.Origin, Author: d.Author, Publishable: d.NotPublishable == ""})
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

// factBlocks is the published blocks of kind (whose name holds q, when not
// empty) the caller may see, as GET /api/block/list pages them.
func (s *Server) factBlocks(ctx context.Context, kind, q string) ([]facts.Block, error) {
	var out []facts.Block
	in := &blockListInput{Kind: kind, Q: q, PageSize: min(50, factsPage)}
	for {
		page, err := s.blockList(ctx, s.opts.Blocks, in)
		if err != nil {
			return nil, err
		}
		for _, b := range page.Body.Blocks {
			out = append(out, facts.Block{Name: b.Name, Ref: b.Ref, Values: b.Values})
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

// factWaiting is every change stopped on its way, as Delivery Now's Waiting lists it, read by the routes that page
// reads (GET /api/delivery/inbox, GET /api/delivery/steps?held=true and ?blocked=true, GET /api/block/drafts): the
// caller's failed changes whose Stage stays frozen, each Stage a pause, failure, freeze or auto-hold holds (one a failed
// change already stands for left out), each production candidate a plan refuses now (one failing gate at least), what
// the caller asked for that somebody else decides, and the caller's drafts waiting for someone else's review. Each row
// is keyed as the list draws it (delivery.waiting).
func (s *Server) factWaiting(ctx context.Context, stages []facts.Stage) ([]facts.Stopped, error) {
	out, taken, err := s.factWaitingInbox(ctx, stages)
	if err != nil {
		return nil, err
	}
	for _, q := range []*stepsInput{{Held: true}, {Blocked: true}} {
		st, err := factStepsRead(s, ctx, q)
		if err != nil {
			return nil, err
		}
		out = append(out, waitingSteps(q, st.Body.Steps, taken)...)
	}
	drafts, err := s.factWaitingDrafts(ctx)
	if err != nil {
		return nil, err
	}
	return append(out, drafts...), nil
}

// factWaitingInbox is the inbox part of factWaiting: what the caller asked for that somebody else decides (first page
// only) and the caller's failed changes, every page of them, with the <namespace>/<stage> each failed change stands for.
func (s *Server) factWaitingInbox(ctx context.Context, stages []facts.Stage) ([]facts.Stopped, map[string]bool, error) {
	envOf := map[string]string{} // stages place an inbox item in its environment
	for _, st := range stages {
		envOf[st.Cluster+"/"+st.Namespace+"/"+st.Name] = st.Environment
	}
	item := func(it InboxItem) facts.Stopped {
		return facts.Stopped{Key: it.Namespace + "/" + it.Name, Service: cmp.Or(it.Service, it.Stage), Environment: envOf[it.Cluster+"/"+it.Namespace+"/"+it.Stage]}
	}
	var out []facts.Stopped
	in := &inboxInput{Limit: min(200, factsPage)}
	taken := map[string]bool{}
	for {
		page, err := factInbox(s, ctx, in)
		if err != nil {
			return nil, nil, err
		}
		if in.Errored == 0 {
			for _, a := range page.Body.Asked {
				out = append(out, item(a))
			}
		}
		for _, e := range page.Body.Errored {
			if e.ReadOnly {
				continue
			}
			out = append(out, item(e))
			taken[e.Namespace+"/"+e.Stage] = true
		}
		if page.Body.ErroredPage.NextOffset == nil {
			return out, taken, nil
		}
		in.Errored = *page.Body.ErroredPage.NextOffset
	}
}

// waitingSteps is the steps part of factWaiting for one read (?held=true or ?blocked=true): each Stage a pause,
// failure, freeze or auto-hold holds (one a failed change already stands for, in taken, left out), or each production
// candidate a plan refuses now.
func waitingSteps(q *stepsInput, steps []StepEvaluation, taken map[string]bool) []facts.Stopped {
	var out []facts.Stopped
	for _, ev := range steps {
		at := ev.Namespace + "/" + ev.Stage
		switch {
		case q.Held && ev.Held && !taken[at]:
			out = append(out, facts.Stopped{Key: ev.Condition + ":" + at, Service: ev.Service, Environment: ev.Environment})
		case q.Blocked && slices.ContainsFunc(ev.Gates, func(g StepGateResult) bool { return g.Result == "fail" }):
			out = append(out, facts.Stopped{Key: "blocked:" + at, Service: ev.Service, Environment: ev.Environment})
		}
	}
	return out
}

// factWaitingDrafts is the drafts part of factWaiting: the caller's drafts waiting for someone else's review, every
// page of them (none for an anonymous caller or a dashboard with no drafts store).
func (s *Server) factWaitingDrafts(ctx context.Context) ([]facts.Stopped, error) {
	me := s.authState(ctx).User
	if me == "" || s.opts.Drafts == nil {
		return nil, nil
	}
	var out []facts.Stopped
	in := &blockDraftsInput{PageSize: min(500, factsPage)}
	for {
		page, err := factDrafts(s, ctx, s.opts.Drafts, in)
		if err != nil {
			return nil, err
		}
		for _, d := range page.Body.Drafts {
			if d.NotPublishable != "" && d.Author == me {
				out = append(out, facts.Stopped{Key: "draft:" + d.ID})
			}
		}
		if page.Body.NextCursor == "" {
			return out, nil
		}
		in.Cursor = page.Body.NextCursor
	}
}

// factVerifiedToday is the changes History lists as verified into env since midnight UTC (GET
// /api/delivery/history?changes=true&timed=true&environment=&since=): a change that succeeded and whose verification
// verified, as <namespace>/<operation>, every page of them.
func (s *Server) factVerifiedToday(ctx context.Context, env string) ([]string, error) {
	now := s.now().UTC() // the fact's window: since midnight UTC
	in := &historyInput{Environment: env, Changes: true, Timed: true, Since: time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).Format(time.RFC3339)}
	in.Limit = min(200, factsPage)
	var rows []string
	for {
		page, err := factHistory(s, ctx, in)
		if err != nil {
			return nil, err
		}
		for _, h := range page.Body.Histories {
			for _, e := range h.Entries {
				if e.Outcome == delivery.Succeeded && e.Verification == delivery.Verified {
					rows = append(rows, h.Namespace+"/"+e.Operation)
				}
			}
		}
		if page.Body.Page.NextOffset == nil {
			return rows, nil
		}
		in.Offset = *page.Body.Page.NextOffset
	}
}

// factPortability is one contract change's portability (object: <service key>|<from revision key>|<to revision key>),
// read by the route the changes page reads (POST /api/fleet/impact): the producers.yaml path of each rebind, and each
// consumer line as <consumer> <configuration> <code>.
func (s *Server) factPortability(ctx context.Context, q *fleet.Query) func(string) ([]string, []string, error) {
	type rows struct{ rebinds, lines []string }
	read := memoBy(func(object string) (rows, error) {
		parts := strings.Split(object, "|")
		if len(parts) != 3 {
			return rows{}, &facts.Error{Msg: "impact.rebinds and impact.portLines take object <service key>|<from revision key>|<to revision key>"}
		}
		p, err := s.fleetImpactPost(ctx, q, &fleetImpactPostInput{Body: impactRequest{ServiceKey: parts[0], FromRevisionKey: parts[1], ToRevisionKey: parts[2]}})
		if err != nil {
			return rows{}, err
		}
		var out rows
		if port := p.Portability; port != nil {
			for _, r := range port.Rebinds {
				out.rebinds = append(out.rebinds, r.At)
			}
			for _, l := range port.Lines {
				out.lines = append(out.lines, l.Consumer+" "+l.Configuration+" "+l.Code)
			}
		}
		return out, nil
	})
	return func(object string) ([]string, []string, error) {
		r, err := read(object)
		return r.rebinds, r.lines, err
	}
}

// factAutonomyOf is one service's Stages with their autonomy level, as GET /api/delivery/autonomy?service= lists them
// (agents.autonomy: Settings > Agents lists every agent's levels).
func (s *Server) factAutonomyOf(ctx context.Context, service string) ([]facts.StageLevel, error) {
	out, err := factAutonomy(s, ctx, &autonomyInput{PageQuery: PageQuery{Limit: 200}, Service: service})
	if err != nil {
		return nil, err
	}
	rows := make([]facts.StageLevel, 0, len(out.Body.Stages))
	for _, st := range out.Body.Stages {
		rows = append(rows, facts.StageLevel{Environment: st.Environment, Level: st.Level})
	}
	return rows, nil
}
