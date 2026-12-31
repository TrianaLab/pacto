package dashboard

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"golang.org/x/sync/errgroup"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/logging"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/semver"
)

// ── reads ──────────────────────────────────────────────────────────────

// Listing is how complete a list of delivery objects is: a namespace the
// caller may not list is left out and named.
type Listing struct {
	delivery.Listing

	// everywhere is set when every namespace was listed at once; else listed
	// names the namespaces read in full. scope is the dashboard's namespace.
	everywhere bool
	listed     []string
	scope      string
	// whole is, per remote cluster read, whether every namespace was.
	whole map[string]bool
	// seen is, per remote cluster read, when Pacto last heard from its
	// promoter.
	seen map[string]remoteSeen
}

// remoteSeen is when a remote cluster's promoter was last heard from: its
// heartbeat Lease when the remote reads one (renew, held for duration), else
// when its objects were recorded (asOf, a member's records), else never.
type remoteSeen struct {
	renew, asOf *time.Time
	duration    *int32
	// denied: the person may not read that cluster's heartbeat.
	denied bool
}

// read says whether the listing read namespace ns in full, so a Stage of ns
// it does not hold does not exist.
func (l Listing) read(ns string) bool { return l.everywhere || slices.Contains(l.listed, ns) }

// readIn is read for the namespaces of cluster ("" the dashboard's own).
func (l Listing) readIn(cluster string) func(ns string) bool {
	if cluster == "" {
		return l.read
	}
	return func(string) bool { return l.whole[cluster] }
}

func forbidden(err error) bool {
	var de *DeliveryError
	return errors.As(err, &de) && de.Status == http.StatusForbidden
}

// lists reads every Stage the caller can see, and with ops every Operation:
// in the dashboard's namespace when it has one; else cluster-wide when
// allowed; else in each namespace the caller may list Stages in; else, when
// the host cannot tell those, partially, per namespace of the fleet snapshot.
// A namespace that refuses is dropped and named.
// ponytail: a list per request with the caller's token, polled by the UI;
// add a per-session informer if list load shows on the apiserver.
func (s *Server) lists(ctx context.Context, api DeliveryAPI, withOps bool) ([]delivery.StageObject, []delivery.OperationObject, Listing, error) {
	l := Listing{Listing: delivery.Listing{AsOf: s.now().UTC().Format(time.RFC3339), Completeness: "complete"}, scope: s.opts.DeliveryNamespace}
	namespaces := []string{s.opts.DeliveryNamespace}
	if namespaces[0] == "" {
		// Both at once: for a new person each waits on a permission check.
		var stages []delivery.StageObject
		var ops []delivery.OperationObject
		var serr, oerr error
		var g errgroup.Group
		g.Go(func() error { stages, serr = api.Stages(ctx, ""); return nil })
		g.Go(func() error { ops, oerr = operations(ctx, api, "", withOps); return nil })
		_ = g.Wait()
		err := serr
		if err == nil {
			err = oerr
		}
		if err == nil {
			l.everywhere = true
			return stages, ops, l, nil
		}
		if !forbidden(err) {
			return nil, nil, l, err
		}
		switch nss, err := api.StageNamespaces(ctx); {
		case err != nil:
			return nil, nil, l, err
		case nss != nil:
			return listEach(ctx, api, nss, l, withOps)
		}
		// The namespaces asked are a guess (where the fleet's workloads run,
		// not necessarily where Stages live), so the answer is never
		// complete: "*" says namespaces outside the guess were not read.
		l.Completeness, l.Unreadable, namespaces = "partial", []string{"*"}, s.namespaces(ctx)
	}
	return listEach(ctx, api, namespaces, l, withOps)
}

// operations lists a namespace's Operations, or nothing when they are not
// wanted: a list that never reads them never pays for them.
func operations(ctx context.Context, api DeliveryAPI, ns string, want bool) ([]delivery.OperationObject, error) {
	if !want {
		return nil, nil
	}
	return api.Operations(ctx, ns)
}

// listEach lists each namespace, delivery.DescribeParallel at once (one after
// another, a person who reads forty namespaces waited on eighty round trips
// in a row), dropping (and naming) one that refuses.
func listEach(ctx context.Context, api DeliveryAPI, namespaces []string, l Listing, withOps bool) ([]delivery.StageObject, []delivery.OperationObject, Listing, error) {
	sts, oss, errs := make([][]delivery.StageObject, len(namespaces)), make([][]delivery.OperationObject, len(namespaces)), make([]error, len(namespaces))
	var g errgroup.Group
	g.SetLimit(delivery.DescribeParallel)
	for i, ns := range namespaces {
		g.Go(func() error {
			if sts[i], errs[i] = api.Stages(ctx, ns); errs[i] == nil {
				oss[i], errs[i] = operations(ctx, api, ns, withOps)
			}
			return nil
		})
	}
	_ = g.Wait()
	var stages []delivery.StageObject
	var ops []delivery.OperationObject
	for i, ns := range namespaces {
		switch err := errs[i]; {
		case forbidden(err):
			l.Completeness, l.Unreadable = "partial", append(l.Unreadable, ns)
		case err != nil:
			return nil, nil, l, err
		default:
			stages, ops, l.listed = append(stages, sts[i]...), append(ops, oss[i]...), append(l.listed, ns)
		}
	}
	return stages, ops, l, nil
}

// inScope refuses a namespace outside the dashboard's own, as if it were
// not there.
func (s *Server) inScope(ns string) error {
	if s.opts.DeliveryNamespace != "" && ns != s.opts.DeliveryNamespace {
		return Refuse(http.StatusNotFound, refusal.OutOfScope, "this dashboard shows only namespace "+s.opts.DeliveryNamespace)
	}
	return nil
}

// namespaces are the scopes of the fleet snapshot's targets; nil when there
// is no snapshot to ask.
func (s *Server) namespaces(ctx context.Context) []string {
	q := s.publishedQuery(ctx)
	if q == nil {
		return nil
	}
	out := []string{}
	for _, t := range q.SnapshotForSerialization().Targets {
		if t.Scope != "" && !slices.Contains(out, t.Scope) {
			out = append(out, t.Scope)
		}
	}
	slices.Sort(out)
	return out
}

// serviceOwners maps a service name to its declared owner, from the fleet
// snapshot.
func (s *Server) serviceOwners(ctx context.Context) map[string]string {
	out := map[string]string{}
	if q := s.publishedQuery(ctx); q != nil {
		for _, svc := range q.SnapshotForSerialization().Services {
			if o := svc.Owner.DisplayString(); o != "" {
				out[svc.Name] = o
			}
		}
	}
	return out
}

// InboxItem is one operation waiting on someone.
type InboxItem struct {
	Cluster   string `json:"cluster,omitempty" doc:"The cluster the operation was read from, when the answer reads several; empty for the dashboard's own cluster"`
	ReadOnly  bool   `json:"readOnly,omitempty" doc:"The operation is in another cluster: this dashboard only reads it"`
	Next      string `json:"next,omitempty" doc:"With readOnly: the command that acts on the operation in its own cluster"`
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	Stage     string `json:"stage"`
	Service   string `json:"service,omitempty" doc:"The service the Stage delivers, when the caller can read the Stage"`
	Type      string `json:"type"`
	From      string `json:"from,omitempty"`
	To        string `json:"to,omitempty"`
	// FromVersion and ToVersion are the versions the digests carry, when
	// their artifacts could be read.
	FromVersion string                      `json:"fromVersion,omitempty"`
	ToVersion   string                      `json:"toVersion,omitempty"`
	Phase       delivery.Phase              `json:"phase"`
	Outcome     delivery.Outcome            `json:"outcome,omitempty"`
	Reason      string                      `json:"reason,omitempty"`
	Question    string                      `json:"question,omitempty"`
	Decision    delivery.Decision           `json:"decision,omitempty" doc:"The decision asked for: approve, or accept-unknown"`
	Owners      []string                    `json:"owners,omitempty" doc:"The teams that may answer; empty means no team is declared: nobody may answer when identities.requireOwnerTeam is true (the default), else any person"`
	Consumers   []string                    `json:"consumers" nullable:"true" doc:"Who the change reaches: the consumers its impact floor names (the services that made a person necessary) joined with the services the fleet sees calling the service, each once, as the step evaluation serves them; null when Pacto could not read who calls it"`
	Order       *delivery.Order             `json:"order,omitempty" doc:"What must move first: the consumers whose declared range does not accept the new version, their Stages and any verified version upstream that can go first"`
	Publisher   *delivery.PublisherIdentity `json:"publisher,omitempty" doc:"For a trust operation: the CI signer a person is asked to confirm"`
	// Stages and HiddenStages are a service-wide raise's Stages, split by
	// what the caller can read.
	Stages       []string `json:"stages,omitempty" doc:"For a service-wide autonomy raise: the namespace/name of each Stage it lifts that the caller can read"`
	HiddenStages int      `json:"hiddenStages" doc:"For a service-wide autonomy raise: how many Stages it lifts that the caller cannot read"`
	// Actor and Since order a person's list (cold test 13 C8): their own
	// changes first, then the newest.
	Actor string `json:"actor,omitempty" doc:"Who proposed the operation, as the apiserver named them"`
	Since string `json:"since,omitempty" doc:"When the operation started waiting: held, else admitted, else created (RFC 3339)"`
	// Hold is what holds the step apart from its gates (stepHold): while it
	// holds, the change offers no decision anywhere.
	Hold *StepHold `json:"hold,omitempty" doc:"What holds the step into the Stage apart from its gates: paused or frozen. While it holds, no surface offers Approve"`
}

func inboxItem(o delivery.OperationObject) InboxItem {
	it := InboxItem{Cluster: o.Metadata.Cluster, Namespace: o.Metadata.Namespace, Name: o.Metadata.Name, Stage: o.Spec.Stage, Type: o.Spec.Type,
		From: o.Spec.Params.From, To: o.Spec.Params.To, Phase: o.Status.Phase, Outcome: o.Status.Outcome, Reason: o.Status.Reason,
		Question: o.Status.Question, Publisher: o.Spec.Params.Publisher, Stages: o.Spec.Params.Stages,
		Actor: o.Spec.Actor.User, Since: cmp.Or(o.Status.Times.Held, o.Status.Times.Admitted, o.Metadata.CreationTimestamp)}
	if p := o.Status.Plan; p != nil {
		it.Decision, it.Owners, it.Consumers = p.Floor.Decision, p.Floor.Owners, p.Floor.Consumers
		if !o.Status.Applied { // once it shipped, what had to move first is history
			it.Order = p.Order
		}
	}
	if it.Phase == delivery.PhaseHeld && (it.Decision == "" || o.Status.Applied) {
		it.Decision = delivery.AcceptUnknown // held after it shipped: the verify gates stayed Unknown
	}
	return it
}

// inboxPage is how many items of each inbox section one page holds.
const inboxPage = 25

type inboxInput struct {
	Held    int    `query:"held" minimum:"0" doc:"Where the page of held changes starts"`
	Frozen  int    `query:"frozen" minimum:"0" doc:"Where the page of frozen Stages starts"`
	Errored int    `query:"errored" minimum:"0" doc:"Where the page of Errored changes starts"`
	Limit   int    `query:"limit" minimum:"0" maximum:"200" doc:"How many of each section per page; 0 means 25"`
	Q       string `query:"q" doc:"Keep only what names this text (namespace, Stage, service or change), ignoring case"`
	// Environment narrows the three lists, never byEnvironment: the figure
	// that links to it stays whole.
	Environment string `query:"environment" doc:"Keep only what waits to enter this environment: items on Stages whose spec.environment is this"`
	// Except is the figure's folded station: every environment but the ones
	// it draws, so its counts open a list of exactly what they count.
	Except []string `query:"except,explode" doc:"Leave out what waits to enter these environments (repeat the parameter); an empty value names held changes on Stages the caller cannot read. Like environment, it never narrows byEnvironment"`
	// Service and Domain narrow everything, byEnvironment included.
	Service string `query:"service" doc:"Keep only the Stages of the service with exactly this name and the changes on them; it narrows byEnvironment too, and a change on a Stage the caller cannot read is left out"`
	Domain  string `query:"domain" doc:"With service: the service's registry domain, empty for the default. A Stage that names another domain is left out; one that names none matches any"`
	ShowingInput
}

type inboxOutput struct {
	Body struct {
		Listing
		Showing
		Held        []InboxItem      `json:"held" doc:"Held operations whose decision by the caller the promoter would count: the caller is a person who may update the Stage's workload and, when owner teams narrow who may answer, is in a team the question names; for break-glass also those that name no team. A change whose update rights could not be checked is left out and marks the answer partial"`
		HeldPage    Page             `json:"heldPage"`
		Asked       []InboxItem      `json:"asked" doc:"Held operations the caller asked for, which somebody else decides (who asked never decides it, OwnChange): what the caller waits for"`
		HeldShared  int              `json:"heldShared" doc:"How many held changes, over every page, more than one team may answer"`
		Frozen      []EnvironmentRow `json:"frozen" doc:"Frozen Stages of the caller's services; when owner teams do not narrow who may answer, every frozen Stage the caller can read"`
		FrozenPage  Page             `json:"frozenPage"`
		Errored     []InboxItem      `json:"errored" doc:"Errored operations of the caller's services whose Stage is still frozen"`
		ErroredPage Page             `json:"erroredPage"`
		// ByEnvironment is over every page and before environment, so paging
		// or narrowing the lists never changes it.
		ByEnvironment []InboxEnvironment `json:"byEnvironment" doc:"What waits to enter each environment, over every page after q, service and domain (environment and except do not narrow it), in the promotion order the Stages declare (candidates.upstreamStage), then by name; only environments where something waits"`
		Ladder        *InboxLadder       `json:"ladder,omitempty" doc:"The installation ladder proposal waiting for a person to confirm it; absent when there is none. No query narrows it"`
	}
}

// byEnvironment narrows the three lists to environment and away from except.
func (in *inboxInput) byEnvironment(held, errored []InboxItem, frozen []delivery.StageObject, byStage map[string]*delivery.StageObject) ([]InboxItem, []InboxItem, []delivery.StageObject) {
	if in.Environment != "" {
		held, errored = inEnvironment(held, byStage, in.Environment), inEnvironment(errored, byStage, in.Environment)
		frozen = slices.DeleteFunc(frozen, func(st delivery.StageObject) bool { return st.Spec.Environment != in.Environment })
	}
	if len(in.Except) > 0 {
		held, errored = outsideEnvironments(held, byStage, in.Except), outsideEnvironments(errored, byStage, in.Except)
		frozen = slices.DeleteFunc(frozen, func(st delivery.StageObject) bool { return slices.Contains(in.Except, st.Spec.Environment) })
	}
	return held, errored, frozen
}

func (s *Server) deliveryInbox(ctx context.Context, in *inboxInput) (*inboxOutput, error) {
	api, err := s.deliveryFor(ctx)
	if err != nil {
		return nil, err
	}
	caller, err := api.WhoAmI(ctx)
	if err != nil {
		return nil, err
	}
	stages, ops, l, f, err := s.listsAll(ctx, api, true)
	if err != nil {
		return nil, err
	}
	stages, ops = ofService(stages, ops, in.Service, in.Domain)
	stages, ops, sh, err := s.showing(ctx, in.ShowingInput, stages, ops)
	if err != nil {
		return nil, err
	}
	owners := s.serviceOwners(ctx)
	// A service whose owner the snapshot does not know is shown: an inbox
	// that hides what it cannot attribute hides work.
	mine := func(service string) bool {
		o, known := owners[service]
		return !known || caller.Policy.InTeams(caller.Groups, []string{o})
	}
	// frozen holds the caller's Stages that are frozen now. Concluded
	// operations are never deleted, so an Errored one waits on someone only
	// while the pause it caused lasts; after that it is history.
	frozen, frozenStages := frozenOf(stages, mine, in.Q)
	byStage := delivery.StagesByName(stages)
	access := f.access(stages)
	held, errored, unchecked := inboxQueues(ctx, ops, in.Q, frozen, caller, access)
	held = decidable(ctx, api, &l, held, byStage)
	f.readOnlyItems(held)
	f.readOnlyItems(errored)
	out := &inboxOutput{}
	b := &out.Body
	b.Asked = askedOf(ops, caller.User, in.Q)
	b.Listing, b.Showing = uncheckedPartial(l, caller, unchecked), sh
	b.Ladder = s.ladderFor(ctx, api, caller, &b.Listing)
	b.ByEnvironment = inboxByEnvironment(stages, held, errored, frozenStages)
	held, errored, frozenStages = in.byEnvironment(held, errored, frozenStages, byStage)
	// Only the page is described and drawn: an artifact read per held item
	// and per frozen Stage is the expensive part.
	b.Held, b.HeldPage = pageOf(held, in.Held, in.Limit, inboxPage)
	for _, it := range held {
		if len(it.Owners) > 1 {
			b.HeldShared++
		}
	}
	var page []delivery.StageObject
	page, b.FrozenPage = pageOf(frozenStages, in.Frozen, in.Limit, inboxPage)
	// Every artifact the page names is read in one go.
	var on []digestsOn
	for _, it := range b.Held {
		if st := byStage[it.key()]; st != nil { // nil: the caller cannot see the Stage
			on = append(on, digestsOn{st, []string{it.From, it.To}})
		}
	}
	for i := range page {
		on = append(on, digestsOn{&page[i], []string{page[i].Status.Pointer, page[i].Status.Candidate}})
	}
	read := describedAll(ctx, f, nil, on...)
	for i, it := range b.Held {
		if st := byStage[it.key()]; st != nil {
			b.Held[i].Service, b.Held[i].FromVersion, b.Held[i].ToVersion = st.Spec.Service.Name, read[it.From].Version, read[it.To].Version
		}
	}
	visibleStages(b.Held, byStage)
	b.Frozen = []EnvironmentRow{}
	paused := pausesOf(ctx, api, &b.Listing, page)
	for _, st := range page {
		b.Frozen = append(b.Frozen, environmentRowOf(st, nil, paused, caller, read, false))
	}
	narrowRows(ctx, api, b.Frozen, caller.Class, access(""))
	b.Errored, b.ErroredPage = pageOf(errored, in.Errored, in.Limit, inboxPage)
	visibleStages(b.Errored, byStage)
	s.itemConsumers(ctx, byStage, b.Held, b.Asked, b.Errored)
	return out, nil
}

// askedOf lists what user asked for that waits on somebody else: the held
// operations user proposed that match q.
func askedOf(ops []delivery.OperationObject, user, q string) []InboxItem {
	out := []InboxItem{}
	for _, o := range ops {
		if it := inboxItem(o); it.Phase == delivery.PhaseHeld && delivery.AskedBy(o.Spec, user) && matches(q, it.Namespace, it.Stage, it.Name) {
			out = append(out, it)
		}
	}
	return out
}

// visibleStages keeps, on each of a service-wide raise's items, only the
// Stages (namespace/name) the caller listed in byStage and counts the others
// in HiddenStages: a Stage the caller cannot read is counted, never named.
func visibleStages(items []InboxItem, byStage map[string]*delivery.StageObject) {
	for i, it := range items {
		var seen []string
		for _, k := range it.Stages {
			if byStage[k] != nil {
				seen = append(seen, k)
			}
		}
		items[i].Stages, items[i].HiddenStages = seen, len(it.Stages)-len(seen)
	}
}

// ofService keeps the Stages of service and domain and the operations on
// them; everything when service is empty. An operation on a Stage the caller
// cannot read is left out: Pacto cannot tell whose it is.
func ofService(stages []delivery.StageObject, ops []delivery.OperationObject, service, domain string) ([]delivery.StageObject, []delivery.OperationObject) {
	if service == "" {
		return stages, ops
	}
	stages = filter(stages, func(st delivery.StageObject) bool { return delivery.OfService(st, service, domain) })
	byStage := delivery.StagesByName(stages)
	return stages, filter(ops, func(o delivery.OperationObject) bool {
		return byStage[delivery.StageKey(o.Metadata, o.Spec.Stage)] != nil
	})
}

// ShowingInput is the Showing filter of Delivery's Now page, as Home and
// Metrics take it: the Stages of the services of the person looking, of
// their teams or of the teams the reader chose.
type ShowingInput struct {
	Scope string `query:"scope" enum:"me,teams,fleet" doc:"Keep only the Stages of the services of the person looking (me), of their teams (teams) or every Stage (fleet, the default), and the changes on them. A scope that cannot be resolved answers every Stage with a SCOPE_UNRESOLVED limitation; scope says what the answer covers"`
	Teams string `query:"teams" doc:"With scope=teams: comma-separated canonical owner keys the reader chose, used instead of the teams derived from who is signed in; never reported as membership"`
}

// Showing is what a delivery read's Showing filter covered.
type Showing struct {
	Scope       *fleet.ViewScope   `json:"scope,omitempty" doc:"The scope the answer covers; absent when none was asked"`
	Limitations []fleet.Limitation `json:"limitations,omitempty" doc:"Why the answer covers more than the scope asked: SCOPE_UNRESOLVED when who is looking, their teams or the services' owners could not be told"`
}

// showing narrows stages to those of the services the Showing filter keeps,
// and ops to the changes on them. A change on a Stage the caller cannot read
// stays: whose it is is unknown, and hiding it would hide work. Pacto's own
// Stages are the installation's, never a team's, so they stay too.
func (s *Server) showing(ctx context.Context, in ShowingInput, stages []delivery.StageObject, ops []delivery.OperationObject) ([]delivery.StageObject, []delivery.OperationObject, Showing, error) {
	if in.Scope == "" {
		return stages, ops, Showing{}, nil
	}
	q := s.publishedQuery(ctx)
	if q == nil {
		return stages, ops, Showing{Scope: scopeEcho(fleet.ScopeFleet), Limitations: []fleet.Limitation{{Code: fleet.LimitationScopeUnresolved,
			Message: "This dashboard has no fleet snapshot, so whose each service is could not be told and this answer covers every Stage"}}}, nil
	}
	aud, vs, lim, err := s.scopeOf(ctx, q, in.Scope, in.Teams)
	sh := Showing{Scope: vs}
	if lim != nil {
		sh.Limitations = []fleet.Limitation{*lim}
	}
	if err != nil || aud == nil {
		return stages, ops, sh, err
	}
	keep, names := q.AudienceHas(aud), map[string]bool{}
	for k, sv := range q.SnapshotForSerialization().Services {
		names[sv.Name] = names[sv.Name] || keep(k)
	}
	all := delivery.StagesByName(stages)
	self := s.opts.SelfNamespace
	stages = filter(stages, func(st delivery.StageObject) bool {
		return names[st.Spec.Service.Name] || self != "" && st.Metadata.Cluster == "" && st.Metadata.Namespace == self
	})
	kept := delivery.StagesByName(stages)
	return stages, filter(ops, func(o delivery.OperationObject) bool {
		k := delivery.StageKey(o.Metadata, o.Spec.Stage)
		return kept[k] != nil || all[k] == nil
	}), sh, nil
}

// frozenOf returns the caller's frozen Stages by namespace/name, and those
// of them matching q.
func frozenOf(stages []delivery.StageObject, mine func(string) bool, q string) (map[string]bool, []delivery.StageObject) {
	frozen := map[string]bool{}
	var frozenStages []delivery.StageObject
	for _, st := range stages {
		if st.Status.Frozen && mine(st.Spec.Service.Name) {
			frozen[delivery.StageKey(st.Metadata, st.Metadata.Name)] = true
			if matches(q, st.Metadata.Namespace, st.Metadata.Name, st.Spec.Service.Name) {
				frozenStages = append(frozenStages, st)
			}
		}
	}
	return frozen, frozenStages
}

// uncheckedPartial is l marked partial when a held change was left out
// because the caller's update rights could not be checked (unchecked), or
// was judged on the default policy because the published one was unread:
// either may wait on the caller.
func uncheckedPartial(l Listing, caller delivery.Caller, unchecked []string) Listing {
	if caller.PolicyErr != "" {
		unchecked = append(unchecked, "delivery identity policy: "+caller.PolicyErr)
	}
	if len(unchecked) > 0 {
		l.Completeness = "partial"
		l.Unreadable = append(slices.Clone(l.Unreadable), unchecked...)
	}
	return l
}

// inboxQueues splits the operations matching q into those held on the caller
// and those errored on a Stage that is still frozen. access answers whether
// the caller may update the workload of a Stage. unchecked names, once per
// Stage, the held changes left out because that could not be answered.
func inboxQueues(ctx context.Context, ops []delivery.OperationObject, q string, frozen map[string]bool, caller delivery.Caller,
	access func(cluster string) delivery.StageAccess) (held, errored []InboxItem, unchecked []string) {
	held, errored = []InboxItem{}, []InboxItem{}
	for _, o := range ops {
		it := inboxItem(o)
		if !matches(q, it.Namespace, it.Stage, it.Name, strings.Join(it.Consumers, " ")) {
			continue
		}
		switch {
		case it.Phase == delivery.PhaseHeld:
			waits, why := waitsOn(ctx, &o, it, caller, access(it.Cluster))
			// Who may decide in another cluster is answered there: its held
			// change shows read-only, with the command that acts there.
			if waits || it.Cluster != "" && why != "" {
				held = append(held, it)
			} else if note := it.key() + ": could not check update rights (" + why + ")"; why != "" && !slices.Contains(unchecked, note) {
				unchecked = append(unchecked, note)
			}
		case it.Outcome == delivery.Errored && frozen[it.key()]:
			errored = append(errored, it)
		}
	}
	return held, errored, unchecked
}

// key is the Stage key of it's Stage (delivery.StageKey).
func (it InboxItem) key() string {
	return delivery.StageKey(delivery.ObjectMeta{Cluster: it.Cluster, Namespace: it.Namespace}, it.Stage)
}

// waitsOn: held op it waits on caller, whose decision the promoter would
// count. A question that names no team is also break-glass's: under
// requireOwnerTeam nobody else can resolve it, unless they asked for it. An
// agent never decides, so its access is never asked, and the access is asked
// only when every other check passes. unverified is why the caller's update
// rights could not be checked when that alone kept the change out.
func waitsOn(ctx context.Context, op *delivery.OperationObject, it InboxItem, caller delivery.Caller, access delivery.StageAccess) (waits bool, unverified string) {
	if len(it.Owners) == 0 && caller.Class == delivery.ClassBreakGlass && !delivery.AskedBy(op.Spec, caller.User) {
		return true, ""
	}
	if !caller.Policy.IsHuman(caller.Identity) {
		return false, ""
	}
	var asked delivery.WorkloadAccess
	code := answerRefusal(op, caller, it.Decision, func() delivery.WorkloadAccess {
		asked = delivery.OperationAccess(ctx, access, it.Namespace, op.Spec)
		return asked
	}, nowOf(ctx))
	if code == "ApproverUnverified" {
		return false, asked.Unverified
	}
	return code == "", ""
}

// EnvironmentRow is one Stage: one service in one environment, as the
// shared row (delivery.StageRow) plus what only the board shows.
type EnvironmentRow struct {
	delivery.StageRow
	// Shadow is set on an observe Stage only: newest first.
	Shadow   []ShadowDecision `json:"shadow,omitempty" doc:"On an observe Stage: what Pacto would have done with each candidate and what GitOps did, newest first. Advisory, not signed"`
	Revision string           `json:"revision,omitempty" doc:"The fleet revision whose contract the running artifact names, when this dashboard's fleet holds it"`
	// HeldOperation lets a waiting badge open the one held change.
	HeldOperation string `json:"heldOperation,omitempty" doc:"The name of the Operation waiting for a person, when exactly one is"`
	// Source and Placement are set only where the promoter publishes the
	// installation ladder.
	Source string `json:"source,omitempty" enum:"declared,ladder,inferred-confirmed,stage-block,hand-written" doc:"Where the environment comes from: the contract's environments[] (declared), a rung of the installation ladder the chart declares (ladder), an inferred rung a person confirmed (inferred-confirmed), a Stage block's Stage (stage-block), or a Stage a person wrote that no block adopted (hand-written); empty where the promoter publishes no installation ladder"`
	// GateKinds is the gate kinds the Stage declares (GET /api/facts: settings.gated).
	GateKinds []string       `json:"-"`
	Placement *PlacementView `json:"placement,omitempty" doc:"Where the service runs in this environment and why; absent where the promoter publishes no installation ladder. On a Stage labelled managed-by=pacto it is read from the Stage's annotations, which anyone who may edit the Stage can write: a claim, for display only"`
}

// PlacementView is where a service runs in one environment and why. On a
// Stage labelled managed-by=pacto it is read from its annotations, for
// display only: anyone who may edit the Stage may write them, so they are
// claims, and a value outside the known ones reads unknown. On a Stage a
// person wrote it is that Stage's namespace.
type PlacementView struct {
	Namespace   string `json:"namespace,omitempty"`
	Provenance  string `json:"provenance" enum:"declared,observed,inferred,default,unknown" doc:"declared: a signed placement rule or a Stage a person wrote; observed: an adopted applier already runs the service there; inferred: evidence of where it runs; default: the namespace named after the environment; unknown: Pacto cannot tell, so it creates nothing"`
	Source      string `json:"source,omitempty" doc:"What the placement was found from: hand-written, policy, pacto, inferred-from, gitops-source or environment-name"`
	Evidence    string `json:"evidence,omitempty" doc:"The evidence, in words"`
	ConfirmedBy string `json:"confirmedBy,omitempty" doc:"The person whose approval of the first promote confirmed the placement"`
}

func placementView(p *delivery.Placement, confirmedBy string) *PlacementView {
	if p == nil {
		return nil
	}
	return &PlacementView{Namespace: p.Namespace, Provenance: p.Provenance, Source: p.Source, Evidence: p.Evidence, ConfirmedBy: confirmedBy}
}

// UnplacedRow is an environment of a service Pacto delivers that has no
// Stage: where it would run, when Pacto could tell, and why it has none.
type UnplacedRow struct {
	Service     string         `json:"service"`
	Domain      string         `json:"domain,omitempty"`
	Environment string         `json:"environment,omitempty" doc:"Empty when the reason holds for every environment of the service"`
	Source      string         `json:"source,omitempty" enum:"declared,ladder,inferred-confirmed" doc:"Where the environment comes from, as on a board row"`
	Placement   *PlacementView `json:"placement,omitempty"`
	Reason      string         `json:"reason" doc:"Why the environment has no Stage"`
}

// installation is what the promoter publishes about the installation ladder
// as the caller reads it: the view (nil when it publishes none) and the
// placement rows, which readable says whether the caller may read.
type installation struct {
	view     *delivery.EnvironmentsView
	rows     []delivery.PlacementRow
	readable bool
}

// installationOf reads it; a read that fails marks l partial and leaves
// every row as it was: Pacto cannot tell where an environment comes from. A
// view the promoter itself marked partial marks l partial with its reason,
// and says when the rows are an earlier pass's (the promoter is idle).
func installationOf(ctx context.Context, api DeliveryAPI, l *Listing) installation {
	v, rows, readable, err := api.Environments(ctx)
	if err != nil {
		l.Completeness, l.Unreadable = "partial", append(l.Unreadable, "the installation ladder: "+refusal.Cause(ctx, err))
		return installation{}
	}
	if v != nil && v.Completeness == fleet.CompletenessPartial {
		why := "the installation ladder: " + v.CompletenessReason
		if v.Idle != "" {
			why += "; the environments not placed are from an earlier pass as of " + v.AsOf + " (" + v.Idle + ")"
		}
		l.Completeness, l.Unreadable = "partial", append(l.Unreadable, why)
	}
	return installation{v, rows, readable}
}

// mark sets row's environment source and placement from its Stage.
func (in installation) mark(row *EnvironmentRow, st delivery.StageObject) {
	if in.view == nil {
		return
	}
	source, p, by, _ := delivery.StagePlacement(st.Metadata)
	row.Source, row.Placement = source, placementView(&p, by)
}

// promotionOwnedBy is the products the promoter's view says own promotion,
// none without a view.
func (in installation) promotionOwnedBy() []string {
	if in.view == nil {
		return nil
	}
	return in.view.PromotionOwnedBy
}

// ladderSeed is the platform map the promoter's view seeds, none without a view.
func (in installation) ladderSeed() map[string]any {
	if in.view == nil {
		return nil
	}
	return in.view.Seed
}

// unplaced is the environments with no Stage that q narrows to, as far as
// the caller may read them, and how many it hides: every one across the
// installation, whatever q, when the caller may not read the placement rows
// (the view counts them, naming none), else those in a namespace the listing
// did not read in full; one with no namespace only when it read every
// namespace.
func (in installation) unplaced(q *environmentsInput, l Listing) ([]UnplacedRow, int) {
	switch {
	case in.view == nil:
		return nil, 0
	case !in.readable:
		return nil, in.view.UnplacedCount
	}
	var out []UnplacedRow
	hidden := 0
	for _, r := range in.rows {
		if r.Stage != "" || !q.keepsUnplaced(r) {
			continue
		}
		var ns string
		if r.Placement != nil {
			ns = r.Placement.Namespace
		}
		if !l.read(ns) {
			hidden++
			continue
		}
		reason := r.Reason
		if p := r.Placement; reason == "" && p != nil {
			reason = cmp.Or(p.Refused, p.Evidence) // an unknown placement says why in its evidence
		}
		out = append(out, UnplacedRow{Service: r.Service, Domain: r.Domain, Environment: r.Environment, Source: r.Source,
			Placement: placementView(r.Placement, ""), Reason: reason})
	}
	return out, hidden
}

// keepsUnplaced is q, service, domain, environment, except and tier on an
// unplaced row; a state keeps none, since a row with no Stage has none.
func (in *environmentsInput) keepsUnplaced(r delivery.PlacementRow) bool {
	return matches(in.Q, r.Service) && delivery.OfService(delivery.StageObject{Spec: delivery.StageSpec{Service: delivery.ServiceRef{Name: r.Service, Domain: r.Domain}}}, in.Service, in.Domain) &&
		(in.Environment == "" || r.Environment == in.Environment) && !slices.Contains(in.Except, r.Environment) &&
		(in.Tier == "" || envTier(r.Environment) == in.Tier) && in.State == ""
}

// InboxLadder is the installation ladder proposal waiting for a person: the
// chart's chain, the rungs confirmed before, the proposed ones and the
// command that confirms exactly this proposal.
type InboxLadder struct {
	Declared       []delivery.LadderRung `json:"declared"`
	Confirmed      []delivery.LadderRung `json:"confirmed"`
	Proposal       []delivery.LadderRung `json:"proposal" doc:"The inferred rungs Pacto proposes, each a leaf fed from the registry"`
	ProposalDigest string                `json:"proposalDigest"`
	CanConfirm     bool                  `json:"canConfirm" doc:"The caller is a person the apiserver allows to approve environmentladders.delivery.pacto.trianalab.io (groups included), on the team that owns the installation ladder, and the promoter read the ladder records in full. The promoter counts only a grant to the user itself, and pacto delivery ladder confirm refuses a grant through a group alone"`
	Command        string                `json:"command" doc:"The command that signs a confirmation of exactly this proposal as the person who runs it"`
	AsOf           string                `json:"asOf" doc:"When the promoter published this proposal"`
	Completeness   fleet.Completeness    `json:"completeness" enum:"complete,partial" doc:"partial when the promoter read something the proposal is built from in part"`
	Unread         string                `json:"unread,omitempty" doc:"Why the ladder records were read in part: nothing can be confirmed until they are read"`
}

// inboxLadder is the open installation ladder proposal; nil when the
// promoter publishes none.
func inboxLadder(ctx context.Context, api DeliveryAPI, caller delivery.Caller, l *Listing) *InboxLadder {
	v := installationOf(ctx, api, l).view
	if v == nil || v.ProposalDigest == "" {
		return nil
	}
	out := &InboxLadder{Declared: append([]delivery.LadderRung{}, v.Declared...), Confirmed: append([]delivery.LadderRung{}, v.Confirmed...), Proposal: v.Proposal,
		ProposalDigest: v.ProposalDigest, Command: "pacto delivery ladder confirm --proposal " + v.ProposalDigest,
		AsOf: v.AsOf, Completeness: v.Completeness, Unread: v.LadderUnread}
	if caller.Class == delivery.ClassHuman && v.LadderUnread == "" {
		ok, err := api.Can(ctx, "approve", "environmentladders", "")
		out.CanConfirm = err == nil && ok
	}
	return out
}

// environmentRowOf is one Stage as the board shows it; held counts the held
// operations by namespace/Stage and read says what each digest carries. The
// level and shadow come from ladderOf, so tests can supply a ladder.
func environmentRowOf(st delivery.StageObject, held map[string]int, paused map[string]*delivery.Paused, caller delivery.Caller, read map[string]delivery.Described, withService bool) EnvironmentRow {
	key := delivery.StageKey(st.Metadata, st.Metadata.Name)
	row := EnvironmentRow{StageRow: delivery.RowOf(st, delivery.RowInput{Held: held[key], Paused: paused[key],
		Caller: caller, Read: read, WithService: withService})}
	row.GateKinds = gateKinds(st.Spec.Gates)
	if row.Cluster != "" { // this dashboard only reads another cluster
		row.Actions, row.Offers = []string{}, nil
	}
	if lad := ladderOf(st); lad.Level != "" {
		row.Level = lad.Level
		if lad.Level == "observe" {
			row.Shadow = lad.Shadow
		}
	}
	return row
}

// pausesOf reads the promoter heartbeat once and says, by delivery.StageKey,
// which of stages the promoter is down or degraded for (delivery.RowPaused, the rule
// the CLI and MCP share). A heartbeat that cannot be read is named in l and
// marks every Stage of this cluster paused, never running. A Stage of another
// cluster is judged by when its own promoter was last heard from, never by
// this cluster's heartbeat (delivery.RemotePaused): a member's records by
// when they were recorded, held for this cluster's heartbeat threshold.
func pausesOf(ctx context.Context, api DeliveryAPI, l *Listing, stages []delivery.StageObject) map[string]*delivery.Paused {
	renew, duration, err := api.Heartbeat(ctx)
	if msg := "the promoter heartbeat (lease " + delivery.HeartbeatLease + "): "; err != nil && !slices.ContainsFunc(l.Unreadable, func(u string) bool { return strings.HasPrefix(u, msg) }) {
		l.Unreadable = append(l.Unreadable, msg+refusal.Cause(ctx, err))
		l.Completeness = "partial"
	}
	names := map[string]string{}
	for _, c := range l.Clusters {
		names[c.ID] = cmp.Or(c.Name, c.ID)
	}
	now, out := nowOf(ctx), map[string]*delivery.Paused{}
	for _, st := range stages {
		p := delivery.RowPaused(renew, duration, now, st.Status, err)
		if c := st.Metadata.Cluster; c != "" {
			seen := l.seen[c]
			if seen.renew == nil && seen.asOf != nil && err == nil {
				seen.renew, seen.duration = seen.asOf, duration
			}
			p = delivery.RemotePaused(st.Status, cmp.Or(names[c], c), seen.renew, seen.duration, now)
			if seen.denied {
				p = &delivery.Paused{Reason: delivery.PausedPromoterUnknown, Message: "you can't see " + cmp.Or(names[c], c) + "'s promoter status"}
			}
		}
		if p != nil {
			out[delivery.StageKey(st.Metadata, st.Metadata.Name)] = p
		}
	}
	return out
}

// environmentsPage is how many services one page of the board holds.
const environmentsPage = 25

type environmentsInput struct {
	PageQuery
	Environment string   `query:"environment" doc:"Keep only the services with a Stage in this environment, and only those Stages"`
	Tier        string   `query:"tier" enum:"dev,test,prod" doc:"Keep only the services with a Stage in an environment whose name says this tier (inferred from the name, never an order), and only those Stages"`
	State       string   `query:"state" enum:"paused,failed,frozen,autohold,waiting,unverified,empty,verified" doc:"Keep only the services with a Stage in this state (the one counts.byEnvironment counts it in), and only those Stages"`
	Service     string   `query:"service" doc:"Keep only the Stages of the service with exactly this name; with service, each row also offers freeze and undo"`
	Domain      string   `query:"domain" doc:"With service: the service's registry domain, empty for the default. A Stage that names another domain is left out; one that names none matches any"`
	Except      []string `query:"except,explode" doc:"Leave out the Stages in these environments (repeat the parameter), and the services left with none: the figure's folded station lists every environment but the ones it draws"`
	ShowingInput
}

// envTiers are name prefixes and the tier a name like it is inferred to be.
// A tier is a label inferred from the name, never a promotion order: the
// order comes from the Stages' declared upstreams (SPEC 21).
var envTiers = []struct{ prefix, tier string }{
	{"dev", "dev"}, {"sandbox", "dev"}, {"test", "test"}, {"qa", "test"}, {"stag", "test"},
	{"perf", "test"}, {"uat", "test"}, {"preprod", "test"},
}

// envTier is the tier an environment's name says; "" when no prefix matches,
// so it is never guessed. prod is the one production predicate's
// (delivery.ProductionEnvironment, R15-fields), so the tier and the fleet
// affected answer's production flag never disagree.
func envTier(env string) string {
	if delivery.ProductionEnvironment(env, nil) {
		return "prod"
	}
	for _, o := range envTiers {
		if strings.HasPrefix(strings.ToLower(env), o.prefix) {
			return o.tier
		}
	}
	return ""
}

type environmentsOutput struct {
	Body struct {
		Listing
		Showing
		Environments []EnvironmentRow `json:"environments" doc:"The Stages of the services on this page"`
		// Page counts services, not Stages: a page is whole rows of the board.
		Page Page `json:"page" doc:"Which services this page holds; offset and limit count services"`
		// EnvironmentNames are the same on every page, so paging never moves
		// the environment filter or the count. The board shares no column by
		// them: each row follows its own service's path (SPEC 21 r3).
		EnvironmentNames []string `json:"environmentNames" doc:"Every environment of the services that match q, over every page, in the promotion order the Stages declare (candidates.upstreamStage), then by name"`
		// EnvironmentTiers names the tier of each environment whose name says it.
		EnvironmentTiers map[string]string `json:"environmentTiers" doc:"dev, test or prod for each environment whose name says which, inferred from the name only; an environment it cannot tell is left out"`
		// Counts are over every page, so the page's summary is never one page's.
		Counts StageCounts `json:"counts" doc:"Failed, frozen and waiting Stages over every page, after q, environment, tier and state; byEnvironment before environment, tier and state"`
		// Promotion is the service's own path, only with service.
		Promotion *PromotionGraph `json:"promotion,omitempty" doc:"With service: that service's promotion graph, from its Stages' declared upstreams"`
		// Unplaced is over every page: one collapsed list under the board.
		Unplaced       []UnplacedRow `json:"unplaced,omitempty" doc:"The environments of services Pacto delivers that have no Stage, over every page, after q, service, domain, environment, except and tier (state keeps none); absent when there is none or the promoter publishes no installation ladder"`
		UnplacedHidden int           `json:"unplacedHidden" doc:"How many such environments are hidden from the caller: those in a namespace they cannot list or, with unplacedUnreadable, every environment not placed across the installation"`
		// UnplacedUnreadable marks the hidden count installation-wide.
		UnplacedUnreadable bool `json:"unplacedUnreadable,omitempty" doc:"The caller may not read the placement rows: unplacedHidden then counts every environment not placed across the installation, which no filter narrows, since the count names no service"`
		// PromotionOwnedBy is the installation's, from the promoter's view.
		PromotionOwnedBy []string `json:"promotionOwnedBy,omitempty" doc:"The products whose promoter Pacto found in the cluster (unknown when it could not check); Pacto then only gates and creates no Stage. Absent when none or the promoter publishes no installation ladder"`
		// LadderSeed is the installation's, from the promoter's view.
		LadderSeed map[string]any `json:"ladderSeed,omitempty" doc:"While no platform map is published: the platform map the installation settings' ladder seeds (one ladder, default), the first declaration a person signs and publishes with pacto block plan ladder --values. Absent once a map is published"`
		// Members are read only with service, on a hub with members.
		// Ladders and Moving are the live metro map's (#600 P37d), over every page.
		GateBlocksRead bool                         `json:"gateBlocksRead" doc:"True when the published platform map and its gate blocks were read, so each gate's block names the gate block the map lists; false leaves every block unknown, so a plan of the map cannot keep them"`
		GateHolds      []GateHold                   `json:"gateHolds" doc:"What each gate type holds now over every step of ladders, a step counted once: the figure the gate dialog and Build say"`
		Ladders        []DeliveryLadder             `json:"ladders" doc:"The ladders the services that match q, service and domain follow, over every page: the installation ladder first, then the chains their Stages' upstream links declare, most services first; each step with its gates"`
		Moving         []MovingChange               `json:"moving" doc:"The version changes that have not concluded on those services' Stages, over every page: held ones first, then by environment and service, at most 200"`
		Temporary      []fleet.TemporaryEnvironment `json:"temporary" doc:"The environments the running revisions of the services that match q and service declare temporary (pactoVersion 2.4), soonest to expire first; they sit beside the ladders"`
		Pacto          *PactoSelf                   `json:"pacto,omitempty" doc:"Without service: Pacto's own services, the Stages in the namespace Pacto itself runs in on this cluster, which the board, the counts and the ladders leave out; absent when this host does not know that namespace or no Stage you can read is there"`
		Members        []delivery.MemberPlan        `json:"members,omitempty" doc:"With service, on a hub with approved members: per environment of the service (its Stages' in promotion order, then those a member takes requests for), the members a promote there is placed on, where that placement came from and the newest request a person signed for each member with what the member answered; only environments placed on a member. Absent on a hub with no members"`
	}
}

// PactoSelf is Pacto's own services as the Stages that deliver them show
// them: observed, as of the answer's asOf and with its completeness.
type PactoSelf struct {
	Namespace string           `json:"namespace" doc:"The namespace Pacto itself runs in"`
	Hub       string           `json:"hub,omitempty" doc:"This cluster's name when it is a hub at least one member cluster joined (an approved clusterjoin); absent otherwise or when the members could not be read"`
	Stages    []EnvironmentRow `json:"stages" nullable:"false" doc:"Each Stage there, by service"`
}

// StageCounts is how many Stages are in each state that needs a person.
type StageCounts struct {
	Paused  int `json:"paused" doc:"Stages paused (the promoter is down or degraded, so what they show may be stale); a paused Stage is counted in no other state"`
	Failed  int `json:"failed" doc:"Stages whose running digest failed, and not paused"`
	Frozen  int `json:"frozen" doc:"Stages frozen, and neither paused nor failed"`
	Waiting int `json:"waiting" doc:"Stages with a change waiting for a person, and in no state above (one state per Stage, as counts.byEnvironment counts it)"`
	// ByEnvironment is the fleet figure's tally (B2): environment and tier
	// pick from it, so they never narrow it.
	ByEnvironment []EnvironmentCount `json:"byEnvironment" doc:"Every environment of the services that match q and service, over every page, with its Stages counted by state; in the promotion order the Stages declare, then by name"`
}

// keeps is the environment, tier and state filters. They narrow the rows,
// not the columns a person picks from: a service with no Stage there is left
// out.
func (in *environmentsInput) keeps(st delivery.StageObject, held map[string]int, paused map[string]*delivery.Paused) bool {
	return (in.Environment == "" || st.Spec.Environment == in.Environment) && !slices.Contains(in.Except, st.Spec.Environment) &&
		(in.Tier == "" || envTier(st.Spec.Environment) == in.Tier) &&
		(in.State == "" || stageState(st, held, paused) == in.State)
}

func (s *Server) deliveryEnvironments(ctx context.Context, in *environmentsInput) (*environmentsOutput, error) {
	api, err := s.deliveryFor(ctx)
	if err != nil {
		return nil, err
	}
	caller, err := api.WhoAmI(ctx)
	if err != nil {
		return nil, err
	}
	stages, ops, l, f, err := s.listsAll(ctx, api, true)
	if err != nil {
		return nil, err
	}
	all := stages
	stages, ops, sh, err := s.showing(ctx, in.ShowingInput, stages, ops)
	if err != nil {
		return nil, err
	}
	inst := installationOf(ctx, api, &l)
	held, heldName := heldByStage(ops), map[string]string{}
	for _, o := range ops {
		if o.Status.Phase == delivery.PhaseHeld {
			heldName[delivery.StageKey(o.Metadata, o.Spec.Stage)] = o.Metadata.Name
		}
	}
	byStage := delivery.StagesByName(stages)
	self, stages := s.selfApart(in, stages)
	out := &environmentsOutput{}
	out.Body.Listing, out.Body.Showing, out.Body.Environments = l, sh, []EnvironmentRow{}
	out.Body.EnvironmentNames, out.Body.EnvironmentTiers = environmentsListed(stages)
	paused := pausesOf(ctx, api, &out.Body.Listing, append(slices.Clip(stages), self...))
	out.Body.Pacto = pactoSelf(ctx, f, s.opts.SelfNamespace, s.hubName, self, held, paused, caller)
	byEnv := countByEnvironment(stages, held, paused)
	out.Body.Ladders, out.Body.Moving = liveMap(ctx, f, stages, ops, inst.view)
	out.Body.GateBlocksRead = s.namedGates(ctx, out.Body.Ladders)
	s.markSteps(out.Body.Ladders, all, len(stages)+len(self) < len(all), inst.view)
	groupGates(out.Body.Ladders)
	out.Body.GateHolds = gateHolds(out.Body.Ladders)
	out.Body.Temporary = s.temporaryEnvironments(ctx, in, &out.Body.Listing)
	if in.Service != "" {
		out.Body.Promotion = promotionGraph(stages, byStage, l)
		out.Body.Promotion.Last = lastPromotion(out.Body.Promotion, ops)
	}
	stages = filter(stages, func(st delivery.StageObject) bool { return in.keeps(st, held, paused) })
	var services []string
	services, out.Body.Counts = countStages(stages, held, paused)
	out.Body.Counts.ByEnvironment = byEnv
	var page []string
	page, out.Body.Page = pageOf(slices.Compact(services), in.Offset, in.Limit, environmentsPage)
	var shown []delivery.StageObject
	for _, st := range stages {
		if slices.Contains(page, st.Spec.Service.Name) {
			shown = append(shown, st)
		}
	}
	var on []digestsOn
	for i := range shown {
		on = append(on, digestsOn{&shown[i], []string{shown[i].Status.Pointer, shown[i].Status.Candidate}})
	}
	read := describedAll(ctx, f, nil, on...)
	for _, st := range shown {
		row := environmentRowOf(st, held, paused, caller, read, in.Service != "")
		row.Upstream = delivery.UpstreamListed(&st, byStage, l.readIn(st.Metadata.Cluster), l.scope)
		if row.Held == 1 {
			row.HeldOperation = heldName[delivery.StageKey(st.Metadata, st.Metadata.Name)]
		}
		inst.mark(&row, st)
		out.Body.Environments = append(out.Body.Environments, row)
	}
	out.Body.Unplaced, out.Body.UnplacedHidden = inst.unplaced(in, l)
	out.Body.UnplacedUnreadable = out.Body.UnplacedHidden > 0 && !inst.readable
	out.Body.PromotionOwnedBy = inst.promotionOwnedBy()
	out.Body.LadderSeed = inst.ladderSeed()
	if in.Service != "" {
		undoOffers(ctx, api, shown, out.Body.Environments, caller)
		out.Body.Members = api.Members(ctx, in.Service, out.Body.EnvironmentNames)
	}
	narrowRows(ctx, api, out.Body.Environments, caller.Class, f.access(shown)(""))
	s.revisionLinks(ctx, out.Body.Environments)
	slices.SortFunc(out.Body.Environments, func(a, b EnvironmentRow) int {
		return cmp.Or(cmp.Compare(a.Service, b.Service), cmp.Compare(a.Environment, b.Environment), cmp.Compare(a.Namespace, b.Namespace),
			cmp.Compare(a.Cluster, b.Cluster))
	})
	return out, nil
}

// markSteps counts the checks of each step of ladders over every Stage the
// caller may read (all, but Pacto's own): ladders' own Stages when the read
// was not narrowed to a team or a service (markPlatform).
func (s *Server) markSteps(ladders []DeliveryLadder, all []delivery.StageObject, narrowed bool, v *delivery.EnvironmentsView) {
	wide := ladders
	if narrowed {
		_, rest := s.selfApart(&environmentsInput{}, all)
		wide, _ = deliveryLadders(rest, nil, v, nil)
	}
	markPlatform(ladders, wide)
}

// selfApart splits stages into Pacto's own (those in the namespace Pacto
// itself runs in, on this cluster; none when the read asks for one service)
// and the others that q, service and domain keep.
func (s *Server) selfApart(in *environmentsInput, stages []delivery.StageObject) (self, rest []delivery.StageObject) {
	ns := s.opts.SelfNamespace
	for _, st := range stages {
		switch {
		case ns != "" && in.Service == "" && st.Metadata.Cluster == "" && st.Metadata.Namespace == ns:
			self = append(self, st)
		case matches(in.Q, st.Spec.Service.Name) && delivery.OfService(st, in.Service, in.Domain):
			rest = append(rest, st)
		}
	}
	return self, rest
}

// pactoSelf is the board rows of Pacto's own Stages, by service; nil when
// there is none.
func pactoSelf(ctx context.Context, f fanned, ns string, hub func(context.Context) string, stages []delivery.StageObject, held map[string]int, paused map[string]*delivery.Paused, caller delivery.Caller) *PactoSelf {
	if len(stages) == 0 {
		return nil
	}
	var on []digestsOn
	for i := range stages {
		on = append(on, digestsOn{&stages[i], []string{stages[i].Status.Pointer}})
	}
	read := describedAll(ctx, f, nil, on...)
	out := &PactoSelf{Namespace: ns, Hub: hub(ctx)}
	for _, st := range stages {
		out.Stages = append(out.Stages, environmentRowOf(st, held, paused, caller, read, false))
	}
	narrowRows(ctx, f, out.Stages, caller.Class, f.access(stages)(""))
	slices.SortFunc(out.Stages, func(a, b EnvironmentRow) int { return cmp.Compare(a.Service, b.Service) })
	return out
}

// hubName is this cluster's name when at least one member cluster joined it,
// read only when there is a Pacto itself to name it on.
func (s *Server) hubName(ctx context.Context) string {
	if s.opts.ClusterJoins == nil {
		return ""
	}
	l, err := s.opts.ClusterJoins(ctx)
	if err != nil || !slices.ContainsFunc(l.Clusters, func(c delivery.ClusterJoinState) bool { return c.State == delivery.JoinApproved }) {
		return ""
	}
	return l.Hub.Name
}

// countStages is the sorted services of stages and how many of the stages
// are paused, failed, frozen or waiting for a person, each in its one
// stageState, the way counts.byEnvironment counts it: a frozen Stage with a
// held change counts frozen, never waiting too.
func countStages(stages []delivery.StageObject, held map[string]int, paused map[string]*delivery.Paused) ([]string, StageCounts) {
	services, c := []string{}, StageCounts{}
	for _, st := range stages {
		services = append(services, st.Spec.Service.Name)
		switch stageState(st, held, paused) {
		case "paused":
			c.Paused++
		case "failed":
			c.Failed++
		case "frozen":
			c.Frozen++
		case "waiting":
			c.Waiting++
		}
	}
	slices.Sort(services)
	return services, c
}

// environmentsListed is every environment of stages, in the promotion order
// the Stages declare, and the tier each environment's name says.
func environmentsListed(stages []delivery.StageObject) ([]string, map[string]string) {
	tiers := map[string]string{}
	for _, st := range stages {
		if tier := envTier(st.Spec.Environment); tier != "" {
			tiers[st.Spec.Environment] = tier
		}
	}
	envs, _, _, _ := delivery.PromotionOrder(stages)
	return envs, tiers
}

// PublishedVersion is one digest a service's Stages know about.
type PublishedVersion struct {
	Digest  string `json:"digest"`
	Version string `json:"version,omitempty"`
	// Repository with version and digest is the artifact's pull reference.
	Repository string `json:"repository,omitempty" doc:"The repository the artifact was read from (no scheme, no tag): the one the Stage's applier fetches versions from; empty when it could not be told"`
	Contract   string `json:"contract,omitempty" doc:"The digest-pinned contract the artifact names (delivery.pacto.trianalab.io/contract)"`
	Revision   string `json:"revision,omitempty" doc:"The fleet revision key of that contract, for this service and domain; empty when none or several match or the viewer cannot see it"`
	// SourceRevision is read with the version, from the same artifact.
	SourceRevision string `json:"sourceRevision,omitempty" doc:"The source revision pacto publish stamped on the artifact (org.opencontainers.image.revision). An annotation, not signed"`
	// Signature follows delivery.SignatureEvidence, the rule the lifecycle
	// answer uses too.
	Signature string              `json:"signature" enum:"signed,unsigned,unknown"`
	Stages    []PublishedOnStages `json:"stages"`
}

// PublishedOnStages is where one version stands on one Stage.
type PublishedOnStages struct {
	Namespace   string `json:"namespace"`
	Stage       string `json:"stage"`
	Environment string `json:"environment"`
	Running     bool   `json:"running"`
	Verified    bool   `json:"verified"`
	Failed      bool   `json:"failed"`
}

// PublishedService is the versions of one service.
type PublishedService struct {
	Service  string             `json:"service"`
	Domain   string             `json:"domain,omitempty" doc:"The registry domain its Stages name; empty when they name none. A service whose Stages name two domains is listed once per domain"`
	Versions []PublishedVersion `json:"versions"`
	// Publisher is read from the Stage that watches the registry: only the
	// watch writes status.publisher.
	Publisher *delivery.PublisherStatus `json:"publisher,omitempty" doc:"What the service's registry watch (candidates.registry) judges against and its newest verdicts; absent when no Stage of the service watches the registry"`
	// PreReleases are the service's pre-release contract revisions the
	// fleet holds: no Stage's registry watch offers one, so versions never
	// lists them.
	PreReleases []fleet.PreRelease `json:"preReleases,omitempty" doc:"The service's pre-release contract revisions the fleet holds (such as 0.3.1-pr.482), each with its tag in ref, newest first, at most 5: no Stage's registry watch offers a pre-release, so versions never lists them"`
}

// publishedKey is one PublishedService: a service name and the domain its
// Stages name.
type publishedKey struct{ Service, Domain string }

func comparePublished(a, b publishedKey) int {
	return cmp.Or(cmp.Compare(a.Service, b.Service), cmp.Compare(a.Domain, b.Domain))
}

// publishedPage is how many services one page of published versions holds.
const publishedPage = 10

type publishedInput struct {
	PageQuery
	Service string `query:"service" doc:"Keep only the versions of the service with exactly this name; it narrows counts too"`
	Domain  string `query:"domain" doc:"With service: the service's registry domain, empty for the default. A Stage that names another domain is left out; one that names none matches any"`
	Signed  string `query:"signed" enum:"yes,no,unknown" doc:"yes: keep only the services whose every version is signed; no: keep only the services with an unsigned version, and only those versions; unknown: keep only the services with no unsigned version and a version whose signature Pacto cannot tell, and only those versions"`
	// The Showing filter of Delivery's Now page, so Published keeps the
	// teams the reader chose there.
	ShowingInput
}

type publishedOutput struct {
	Body struct {
		Listing
		Services []PublishedService `json:"services"`
		Page     Page               `json:"page" doc:"Which services this page holds; offset and limit count services"`
		Counts   PublishedCounts    `json:"counts" doc:"Over every page after q, service and domain, before signed"`
		Showing
	}
}

// PublishedCounts is how many of the versions the Stages know are signed.
type PublishedCounts struct {
	Services         int      `json:"services" doc:"Services with a version the Stages know; unsignedServices, unknownServices and the rest partition them"`
	Versions         int      `json:"versions" doc:"Distinct digests per service the Stages know"`
	Signed           int      `json:"signed"`
	Unsigned         int      `json:"unsigned" doc:"Versions an entry Stage holds that no publisher check accepted (Flux or the registry watch): who built them cannot be traced"`
	Unknown          int      `json:"unknown" doc:"Versions whose signature Pacto cannot tell from the Stages the caller lists"`
	UnsignedServices int      `json:"unsignedServices" doc:"Services with at least one unsigned version"`
	UnknownServices  int      `json:"unknownServices" doc:"Services with no unsigned version and at least one version whose signature Pacto cannot tell"`
	FirstUnsigned    []string `json:"firstUnsigned" doc:"Up to 4 of the services with an unsigned version, by name"`
	Running          int      `json:"running" doc:"Services with a version (any, not only the newest) that a Stage runs, as Delivery's map draws them"`
	Tone             string   `json:"tone" enum:"ok,warn,unknown" doc:"The signed-bundle station's tone: warn when a version is unsigned, else unknown when a signature cannot be told, else ok"`
}

// deliveryPublished reads the versions from what the Stages remember:
// ponytail: digests the caller's Stages know (published, offered, verified,
// failed, running), not every bundle tag in the registry; list registry tags
// when someone needs versions no Stage has seen.
func (s *Server) deliveryPublished(ctx context.Context, in *publishedInput) (*publishedOutput, error) {
	api, err := s.deliveryFor(ctx)
	if err != nil {
		return nil, err
	}
	stages, _, l, err := s.lists(ctx, api, false)
	if err != nil {
		return nil, err
	}
	out := &publishedOutput{}
	if stages, _, out.Body.Showing, err = s.showing(ctx, in.ShowingInput, stages, nil); err != nil {
		return nil, err
	}
	if self := s.opts.SelfNamespace; self != "" && in.Scope != "" && in.Scope != fleet.ScopeFleet { // a team's versions only: Pacto's own Stages stay on Now's fold
		stages = filter(stages, func(st delivery.StageObject) bool { return st.Metadata.Cluster != "" || st.Metadata.Namespace != self })
	}
	// First where each digest stands, which costs nothing; then only the
	// page's artifacts are read.
	byService, readFrom := publishedDigests(stages, in.Q, in.Service, in.Domain)
	out.Body.Counts = countPublished(byService)
	keepSigned(byService, in.Signed)
	names := slices.SortedFunc(maps.Keys(byService), comparePublished)
	out.Body.Listing, out.Body.Services = l, []PublishedService{}
	names, out.Body.Page = pageOf(names, in.Offset, in.Limit, publishedPage)
	var page []*PublishedVersion
	for _, svc := range names {
		for _, v := range byService[svc] {
			page = append(page, v)
		}
	}
	revs := describeAll(ctx, api, len(page), func(i int) (*delivery.StageObject, string) { return readFrom[page[i]], page[i].Digest })
	for i, v := range page {
		v.Contract, v.Version, v.SourceRevision, v.Repository = revs[i].ContractRef, version(ctx, revs[i]), revs[i].SourceRevision, revs[i].Repository
	}
	match, fq := s.revisionMatcher(ctx), s.publishedQuery(ctx)
	for _, svc := range names {
		out.Body.Services = append(out.Body.Services, publishedService(svc, byService[svc], stages, match, fq))
	}
	return out, nil
}

// keepSigned keeps, asked for one of the figure's three lanes (signed yes,
// no or unknown), the services in that lane and only the versions that put
// them there; an empty signed keeps everything.
func keepSigned(byService map[publishedKey]map[string]*PublishedVersion, signed string) {
	if signed == "" {
		return
	}
	keep := map[string]string{"yes": delivery.SignatureSigned, "no": delivery.SignatureUnsigned, "unknown": delivery.SignatureUnknown}[signed]
	for svc, vs := range byService {
		if signatureLane(vs) != keep {
			clear(vs)
		}
		maps.DeleteFunc(vs, func(_ string, v *PublishedVersion) bool { return v.Signature != keep })
		if len(vs) == 0 {
			delete(byService, svc)
		}
	}
}

// publishedService is svc's versions vs, newest first, each linked to its
// fleet revision by match, with its publisher and the pre-release
// revisions fq holds (none with no fleet).
func publishedService(svc publishedKey, vs map[string]*PublishedVersion, stages []delivery.StageObject,
	match func(service, domain, ref string) string, fq *fleet.Query) PublishedService {
	ps := PublishedService{Service: svc.Service, Domain: svc.Domain, Versions: []PublishedVersion{}, Publisher: publisherOf(stages, svc)}
	if fq != nil {
		ps.PreReleases = fq.PreReleases(svc.Service, svc.Domain)
	}
	for _, v := range vs {
		if match != nil {
			v.Revision = match(svc.Service, svc.Domain, v.Contract)
		}
		ps.Versions = append(ps.Versions, *v)
	}
	slices.SortFunc(ps.Versions, newestVersionFirst)
	return ps
}

// publisherOf is what the first Stage of svc that watches the registry
// judged, nil when none does.
func publisherOf(stages []delivery.StageObject, svc publishedKey) *delivery.PublisherStatus {
	for _, st := range stages {
		if st.Spec.Candidates.Registry != nil && st.Status.Publisher != nil && st.Spec.Service == (delivery.ServiceRef{Name: svc.Service, Domain: svc.Domain}) {
			return st.Status.Publisher
		}
	}
	return nil
}

// signatureLane is the figure's lane of a service with versions vs: unsigned
// when one version is, else unknown when one version's signature cannot be
// told, else signed.
func signatureLane(vs map[string]*PublishedVersion) string {
	lane := delivery.SignatureSigned
	for _, v := range vs {
		if v.Signature == delivery.SignatureUnsigned {
			return delivery.SignatureUnsigned
		}
		if v.Signature == delivery.SignatureUnknown {
			lane = delivery.SignatureUnknown
		}
	}
	return lane
}

func runsOnAStage(v *PublishedVersion) bool {
	return slices.ContainsFunc(v.Stages, func(o PublishedOnStages) bool { return o.Running })
}

// countPublished counts the versions of byService by their signature.
func countPublished(byService map[publishedKey]map[string]*PublishedVersion) PublishedCounts {
	c := PublishedCounts{FirstUnsigned: []string{}}
	for _, svc := range slices.SortedFunc(maps.Keys(byService), comparePublished) {
		vs := byService[svc]
		if len(vs) == 0 {
			continue
		}
		c.Services++
		if slices.ContainsFunc(slices.Collect(maps.Values(vs)), runsOnAStage) {
			c.Running++
		}
		for _, v := range vs {
			c.Versions++
			switch v.Signature {
			case delivery.SignatureUnsigned:
				c.Unsigned++
			case delivery.SignatureUnknown:
				c.Unknown++
			}
		}
		switch signatureLane(vs) {
		case delivery.SignatureUnsigned:
			c.UnsignedServices++
			if len(c.FirstUnsigned) < 4 {
				c.FirstUnsigned = append(c.FirstUnsigned, svc.Service)
			}
		case delivery.SignatureUnknown:
			c.UnknownServices++
		}
	}
	c.Signed = c.Versions - c.Unsigned - c.Unknown
	c.Tone = "ok"
	if c.Unsigned > 0 {
		c.Tone = "warn"
	} else if c.Unknown > 0 {
		c.Tone = "unknown"
	}
	return c
}

// publishedDigests groups every digest the Stages of services matching q,
// service and domain remember by service and the domain its Stages name,
// with the Stage to read each one's artifact from.
func publishedDigests(stages []delivery.StageObject, q, service, domain string) (byService map[publishedKey]map[string]*PublishedVersion, readFrom map[*PublishedVersion]*delivery.StageObject) {
	byService = map[publishedKey]map[string]*PublishedVersion{}
	readFrom = map[*PublishedVersion]*delivery.StageObject{}
	evidence := map[*PublishedVersion]*delivery.SignatureEvidence{}
	for i := range stages {
		st := &stages[i]
		ss := st.Status
		svc := publishedKey{st.Spec.Service.Name, st.Spec.Service.Domain}
		if !matches(q, svc.Service) || !delivery.OfService(*st, service, domain) {
			continue
		}
		if byService[svc] == nil {
			byService[svc] = map[string]*PublishedVersion{}
		}
		for _, d := range delivery.KnownDigests(*st) {
			v := byService[svc][d]
			if v == nil {
				v = &PublishedVersion{Digest: d, Stages: []PublishedOnStages{}}
				byService[svc][d], readFrom[v], evidence[v] = v, st, &delivery.SignatureEvidence{}
			}
			evidence[v].Add(*st, d)
			on := PublishedOnStages{Namespace: st.Metadata.Namespace, Stage: st.Metadata.Name, Environment: st.Spec.Environment,
				Running: ss.Pointer == d, Verified: slices.Contains(ss.Verified, d), Failed: slices.Contains(ss.FailedDigests, d)}
			if !slices.Contains(v.Stages, on) {
				v.Stages = append(v.Stages, on)
			}
		}
	}
	for v, e := range evidence {
		v.Signature = e.Signature()
	}
	return byService, readFrom
}

// trustPage is how many services one page of the trust view holds.
const trustPage = 25

type trustInput struct {
	PageQuery
	Service string `query:"service" doc:"Keep only the service with exactly this name"`
	Domain  string `query:"domain" doc:"With service: the service's registry domain, empty for the default. A Stage that names another domain is left out; one that names none matches any"`
}

type trustOutput struct {
	Body struct {
		delivery.TrustView
		Page Page `json:"page" doc:"Which services this page holds; offset and limit count services"`
	}
}

// deliveryTrust pages the services whose Stages the caller listed and that
// watch the registry, then reads only the page's trust: a service the
// caller lists no Stage of is never named, nor are its pins.
func (s *Server) deliveryTrust(ctx context.Context, in *trustInput) (*trustOutput, error) {
	api, err := s.deliveryFor(ctx)
	if err != nil {
		return nil, err
	}
	stages, ops, l, err := s.lists(ctx, api, true)
	if err != nil {
		return nil, err
	}
	stages = filter(stages, func(st delivery.StageObject) bool {
		return matches(in.Q, st.Spec.Service.Name) && delivery.OfService(st, in.Service, in.Domain)
	})
	out := &trustOutput{}
	services, page := pageOf(delivery.TrustServices(stages), in.Offset, in.Limit, trustPage)
	stages = filter(stages, func(st delivery.StageObject) bool { return slices.Contains(services, st.Spec.Service) })
	view, err := api.Trust(ctx, stages, ops)
	if err != nil {
		return nil, err
	}
	out.Body.TrustView, out.Body.Page = *view, page
	if l.Completeness != "complete" {
		out.Body.Completeness, out.Body.Unreadable = l.Completeness, append(l.Unreadable, view.Unreadable...)
	}
	return out, nil
}

type historyInput struct {
	Namespace     string `query:"namespace" doc:"Namespace of one Stage (with stage); empty lists every Stage the caller can see"`
	Stage         string `query:"stage" doc:"One Stage's name"`
	Cluster       string `query:"cluster" doc:"With namespace and stage: the cluster of the Stage, as the answer's cluster names it; empty for the dashboard's own"`
	Service       string `query:"service" doc:"Without a stage: keep only the Stages of the service with exactly this name"`
	Domain        string `query:"domain" doc:"With service: the service's registry domain, empty for the default. A Stage that names another domain is left out; one that names none matches any"`
	Environment   string `query:"environment" doc:"Without a stage: keep only the Stages in the environment with exactly this name, so the page, its total and its counts follow the filter"`
	Since         string `query:"since" doc:"RFC 3339 time, or a duration before now such as 2h: keep only changes that ran at or after it. A change with no time, or still in flight, is kept"`
	Until         string `query:"until" doc:"RFC 3339 time, or a duration before now such as 30m: keep only changes that started at or before it. A change with no time is kept"`
	Timed         bool   `query:"timed" doc:"With since or until: keep only the changes whose own time (finished, else applied, else since when waiting) is at or after since and before until, as a timeline column counts them. A change with no time, or one that only overlaps the window, is left out"`
	Cause         string `query:"cause" doc:"Keep only changes whose cause (reason, operation or cited verdict) names this text, ignoring case. A line with no record carries an unsigned cause. It narrows the timeline too"`
	CorrelationID string `query:"correlationID" doc:"Keep only changes with exactly this correlation id. It narrows the timeline too"`
	At            string `query:"at" doc:"RFC 3339 time, or a duration before now such as 2h: also say which revision each Stage on this page ran at that time, from its signed records (see at in the answer); the histories keep only changes at or before it. It takes no since, until, timed, cause, correlationID or changes"`
	Changes       bool   `query:"changes" doc:"Without a stage: page the changes of every Stage that matches, newest first (finished, else applied, else since), instead of the Stages. page then counts changes, histories holds only the Stages with a change on this page, each with those changes, and entriesPage says how many of the Stage's changes this page holds out of its total"`
	// Without a stage: the Showing filter of Delivery's Now page, so History
	// keeps the teams the reader chose there.
	ShowingInput
	// With a Stage, the page is of its changes; without, of Stages, each
	// with its newest changes.
	PageQuery
}

// Pages of a history: Stages per page across every Stage, the newest change
// each of them shows there (a one-line summary that links to the rest), and
// changes per page of one Stage.
const (
	historyStagesPage  = 25
	historyRecent      = 1
	historyEntriesPage = 50
)

// StageHistory is one Stage's history and the namespace the Stage lives in,
// which the history itself does not carry. Its entries are newest first, and
// only a page of them.
type StageHistory struct {
	Cluster   string `json:"cluster,omitempty" doc:"The cluster the Stage was read from, when the answer reads several or names one; empty for the dashboard's own cluster"`
	Namespace string `json:"namespace"`
	delivery.History
	EntriesPage Page `json:"entriesPage" doc:"Which of the Stage's changes entries holds, newest first"`
	// The summary of every Stage shows how many problems a history has, not
	// what they are: the lists stay on the Stage's own page.
	ProblemCount    int `json:"problemCount,omitempty" doc:"How many problems the records show. Without a stage, problems and unreadable are left out and only these counts are sent"`
	UnreadableCount int `json:"unreadableCount,omitempty" doc:"How many things could not be read or verified"`
	// UndoOffers are keyed by the change's operation name.
	UndoOffers map[string]delivery.Offer `json:"undoOffers,omitempty" doc:"For each change on this page that moved the Stage, by its operation name, whether the caller may undo it and why. Offers only describe: GET /api/delivery/undo decides between a rollback and a promote back"`
}

type historyOutput struct {
	Body struct {
		Listing
		Histories []StageHistory `json:"histories"`
		Page      Page           `json:"page" doc:"Which Stages this page holds. With a stage, offset, limit and q page its changes instead (see entriesPage)"`
		// Counts are over every page; without a stage only.
		Counts *HistoryCounts `json:"counts,omitempty" doc:"Without a stage: Stages that wait for a person and frozen Stages, over every page"`
		// Timeline is over every page; without a stage only (one Stage's is on
		// its history).
		Timeline *delivery.HistoryTimeline `json:"timeline,omitempty" doc:"Without a stage: the changes still in the cluster on every Stage that matches, by time and kind, over since..until or the last day. Signed records are read per Stage, so a missing record shows only on one Stage's timeline. It counts the changes left after cause and correlationID"`
		At       *delivery.AtAnswer        `json:"at,omitempty" doc:"With at: which revision each Stage on this page ran at that time. Each revision is one this dashboard's fleet holds, never a guess"`
		// Repositories with versions give each digest's pull reference.
		Repositories map[string]string `json:"repositories,omitempty" doc:"The repository (no scheme, no tag) each artifact digest named here was read from, when it could be told"`
		Labels
		Showing
	}
}

// HistoryCounts is how many Stages, over every page, need a person. Record
// problems are left out: counting them reads every Stage's records.
type HistoryCounts struct {
	Waiting int `json:"waiting" doc:"Stages with a change waiting for a person, and neither failed nor frozen (one state per Stage, as the board counts it)"`
	Frozen  int `json:"frozen" doc:"Stages frozen, and not failed"`
	// With changes, how every change that matches ended, over every page.
	Verified   int `json:"verified,omitempty" doc:"With changes: changes that succeeded and were verified, over every page"`
	Unverified int `json:"unverified,omitempty" doc:"With changes: changes that succeeded and were not verified"`
	Refused    int `json:"refused,omitempty" doc:"With changes: changes that failed, errored or were rejected"`
	Ended      int `json:"ended,omitempty" doc:"With changes: changes that ended without a result: cancelled, expired, superseded or witnessed"`
	Unfinished int `json:"unfinished,omitempty" doc:"With changes: changes with no outcome yet"`
}

// count adds e to exactly one outcome bucket, as the History page buckets an
// outcome (historyBucket in the dashboard's delivery data), so the buckets add
// up to every change.
func (c *HistoryCounts) count(e delivery.HistoryEntry) {
	if historyRefused(e) {
		c.Refused++
		return
	}
	switch e.Outcome {
	case delivery.Succeeded:
		if e.Verification == delivery.Verified {
			c.Verified++
		} else {
			c.Unverified++
		}
	case "":
		c.Unfinished++
	default:
		c.Ended++
	}
}

// historyRefused reports whether a change was refused (failed, rejected or
// errored): the History page's refused bucket and the Stage's stage.promotionsRefused.
func historyRefused(e delivery.HistoryEntry) bool {
	return e.Outcome == delivery.Failed || e.Outcome == delivery.Rejected || e.Outcome == delivery.Errored
}

// Labels say in words what the identifiers in an answer stand for.
type Labels struct {
	Versions map[string]string `json:"versions,omitempty" doc:"The version each digest named here carries, when its artifact could be read"`
	// Revisions link a version to its revision page.
	Revisions map[string]string `json:"revisions,omitempty" doc:"The fleet revision key each artifact digest named here belongs to, when this dashboard's fleet holds it"`
	People    map[string]string `json:"people,omitempty" doc:"The names of the people named here who signed in to this dashboard, by username"`
}

func (s *Server) deliveryHistory(ctx context.Context, in *historyInput) (*historyOutput, error) {
	since, until, err := queryWindow(in.Since, in.Until, s.now())
	if err != nil {
		return nil, err
	}
	at, err := historyAtQuery(in, s.now())
	if err != nil {
		return nil, err
	}
	if !at.IsZero() {
		until = at
	}
	keep := delivery.EntryFilter{Cause: in.Cause, CorrelationID: in.CorrelationID}
	out := &historyOutput{}
	out.Body.Listing = Listing{Listing: delivery.Listing{AsOf: s.now().UTC().Format(time.RFC3339), Completeness: "complete"}}
	one := in.Namespace != "" && in.Stage != ""
	// describe: the Stages were read, so their artifacts can be asked for
	// versions. A Stage that cannot be read still has a history to ask for.
	targets, describe, api, err := s.historyTargets(ctx, in, out, since, until, keep)
	if err != nil {
		return nil, err
	}
	out.Body.Histories = []StageHistory{}
	out.Body.Versions = map[string]string{}
	var actors []string
	var on []digestsOn
	var ats []delivery.StageAt
	hs, errs := historiesOf(ctx, api, targets, describe)
	shs, err := stageHistories(in, targets, hs, errs, since, until, keep, one, s.now())
	if err != nil {
		return nil, err
	}
	if in.Changes && !one {
		targets, shs, hs, out.Body.Page = pageChanges(targets, shs, hs, out.Body.Counts, in.Offset, in.Limit)
	}
	for i, t := range targets {
		sh, h := shs[i], hs[i]
		digests := []string{h.Stage.Pointer}
		if !at.IsZero() {
			ats = append(ats, delivery.StateAt(t, *h, at))
			digests = append(digests, ats[len(ats)-1].Digest)
		}
		for _, e := range sh.Entries {
			digests, actors = append(digests, e.From, e.To), append(actors, e.Actor)
		}
		if describe {
			on = append(on, digestsOn{&targets[i], digests})
		}
		out.Body.Histories = append(out.Body.Histories, sh)
	}
	historyUndoOffers(ctx, api, targets, out.Body.Histories, describe)
	read := describedAll(ctx, api, nil, on...)
	versionsIn(out.Body.Versions, read)
	out.Body.Repositories = repositoriesIn(read)
	out.Body.Revisions = s.revisionLabels(ctx, read, on...)
	out.Body.People = s.named(actors...)
	if !at.IsZero() {
		out.Body.At = s.atAnswer(ctx, at, ats, read, out.Body.Listing, out.Body.Page)
	}
	return out, nil
}

// stageHistories is the history of each target, read into hs (errs[i] when it
// could not be), kept to since..until and the change filters, newest first:
// a page of one Stage's changes, every change when in pages by change, else
// the newest change. hs[i] becomes the kept history.
func stageHistories(in *historyInput, targets []delivery.StageObject, hs []*delivery.History, errs []error, since, until time.Time,
	keep delivery.EntryFilter, one bool, now time.Time) ([]StageHistory, error) {
	shs := make([]StageHistory, len(targets))
	for i := range targets {
		if errs[i] != nil {
			return nil, errs[i]
		}
		window := delivery.WindowEntries
		if in.Timed {
			window = delivery.SliceEntries
		}
		h := new(delivery.FilterEntries(window(*hs[i], since, until), keep))
		sh := StageHistory{Cluster: targets[i].Metadata.Cluster, Namespace: targets[i].Metadata.Namespace, History: *h, ProblemCount: len(h.Problems), UnreadableCount: len(h.Unreadable)}
		entries := slices.Clone(h.Entries)
		slices.Reverse(entries) // newest first: what a reader looks for is the latest change
		switch {
		case one:
			start, end := delivery.TimelineWindow(since, until, now)
			sh.Timeline = new(delivery.Timeline(entries, start, end))
			entries = filter(entries, func(e delivery.HistoryEntry) bool {
				return matches(in.Q, e.Operation, e.Type, e.Actor, string(e.Outcome), string(e.Phase), string(e.Verification), e.Reason,
					e.CorrelationID, causeReason(e.Cause))
			})
			sh.Entries, sh.EntriesPage = pageOf(entries, in.Offset, in.Limit, historyEntriesPage)
		case in.Changes:
			sh.Entries, sh.Problems, sh.Unreadable = entries, nil, nil
		default:
			sh.Entries, sh.EntriesPage = pageOf(entries, 0, historyRecent, historyRecent)
			sh.Problems, sh.Unreadable = nil, nil
		}
		shs[i], hs[i] = sh, h
	}
	return shs, nil
}

// historyAtQuery reads the at query parameter as --at reads its value
// (delivery.ParseAt). It refuses the change filters with it: they would
// drop the moves the answer reads.
func historyAtQuery(in *historyInput, now time.Time) (time.Time, error) {
	if in.At == "" {
		return time.Time{}, nil
	}
	if in.Since != "" || in.Until != "" || in.Timed || in.Cause != "" || in.CorrelationID != "" || in.Changes {
		return time.Time{}, huma.Error400BadRequest("at says what each Stage ran at one time; it takes no since, until, timed, cause or correlationID")
	}
	t, err := delivery.ParseAt(in.At, now)
	if err != nil {
		return t, huma.Error400BadRequest("at " + err.Error())
	}
	return t, nil
}

// atAnswer is what each Stage of a page ran at t: described from read, each
// revision the one this dashboard's fleet holds (revisionMatcher, never the
// derived key), and complete only when the listing read every namespace and
// no other page of Stages remains.
func (s *Server) atAnswer(ctx context.Context, t time.Time, ats []delivery.StageAt, read map[string]delivery.Described, l Listing, p Page) *delivery.AtAnswer {
	a := &delivery.AtAnswer{At: t.UTC().Format(time.RFC3339), AsOf: l.AsOf, Stages: ats}
	a.Describe(read)
	match := s.revisionMatcher(ctx)
	for i, st := range a.Stages {
		a.Stages[i].Revision = ""
		if match != nil && st.Digest != "" {
			a.Stages[i].Revision = match(st.Service, st.Domain, read[st.Digest].Contract)
		}
	}
	a.Complete(l.Completeness == "complete" && len(l.Unreadable) == 0, p.Offset > 0 || p.NextOffset != nil, l.Unreadable)
	return a
}

// historyTargets are the Stages a history page reads: the one named, else a
// page of every Stage the caller can list that in keeps, with the listing,
// page, counts and timeline set on out, and the API that reads them (the
// named Stage's cluster, or every cluster listed). describe says the Stages
// were read from the apiserver; a named Stage that cannot be read is still
// asked for its history.
func (s *Server) historyTargets(ctx context.Context, in *historyInput, out *historyOutput, since, until time.Time,
	keep delivery.EntryFilter) ([]delivery.StageObject, bool, DeliveryAPI, error) {
	if in.Namespace != "" && in.Stage != "" {
		if err := s.inScope(in.Namespace); err != nil {
			return nil, false, nil, err
		}
		api, err := s.deliveryAt(ctx, in.Cluster)
		if err != nil {
			return nil, false, nil, err
		}
		if home, _ := s.remotes(ctx); in.Cluster == home.ID {
			in.Cluster = ""
		}
		out.Body.Page = Page{Total: 1, Limit: 1}
		out.Body.Clusters = s.namedCluster(ctx, in.Cluster)
		st, err := api.Stage(ctx, in.Namespace, in.Stage)
		if err != nil {
			st = &delivery.StageObject{Metadata: delivery.ObjectMeta{Namespace: in.Namespace, Name: in.Stage}}
		}
		t := *st
		t.Metadata.Cluster = in.Cluster
		return []delivery.StageObject{t}, err == nil, api, nil
	}
	if in.Cluster != "" {
		return nil, false, nil, Refuse(http.StatusBadRequest, refusal.ClusterNeedsStage, "cluster reads one Stage: give namespace and stage with it")
	}
	api, err := s.deliveryFor(ctx)
	if err != nil {
		return nil, false, nil, err
	}
	stages, ops, l, f, err := s.listsAll(ctx, api, true)
	if err != nil {
		return nil, false, nil, err
	}
	if stages, ops, out.Body.Showing, err = s.showing(ctx, in.ShowingInput, stages, ops); err != nil {
		return nil, false, nil, err
	}
	stages = filter(stages, func(st delivery.StageObject) bool {
		return matches(in.Q, delivery.StageKey(st.Metadata, st.Metadata.Name), st.Spec.Service.Name, st.Spec.Environment) &&
			delivery.OfService(st, in.Service, in.Domain) && (in.Environment == "" || st.Spec.Environment == in.Environment)
	})
	out.Body.Counts = historyCounts(stages, ops)
	out.Body.Timeline = clusterTimeline(stages, ops, since, until, keep, s.now())
	slices.SortFunc(stages, func(a, b delivery.StageObject) int {
		return cmp.Or(cmp.Compare(a.Metadata.Namespace, b.Metadata.Namespace), cmp.Compare(a.Metadata.Name, b.Metadata.Name),
			cmp.Compare(a.Metadata.Cluster, b.Metadata.Cluster))
	})
	out.Body.Listing = l
	// Only the page's histories are read: each one reads and verifies a
	// whole record stream.
	if in.Changes {
		return stages, true, f, nil // ponytail: paging by change reads every Stage's records; cache histories if a fleet makes that slow
	}
	var targets []delivery.StageObject
	targets, out.Body.Page = pageOf(stages, in.Offset, in.Limit, historyStagesPage)
	return targets, true, f, nil
}

// pageChanges pages the changes of every history in shs, newest first (an
// untimed change last), and keeps only the Stages with a change on the page,
// each with its changes there, and counts how every change ended. targets
// and hs stay aligned with shs.
func pageChanges(targets []delivery.StageObject, shs []StageHistory, hs []*delivery.History, counts *HistoryCounts, offset, limit int) (
	[]delivery.StageObject, []StageHistory, []*delivery.History, Page) {
	type change struct {
		i    int
		e    delivery.HistoryEntry
		when time.Time
	}
	var all []change
	for i, sh := range shs {
		for _, e := range sh.Entries {
			when, _ := time.Parse(time.RFC3339, cmp.Or(e.Finished, e.Applied, e.Since))
			all = append(all, change{i, e, when})
			counts.count(e)
		}
	}
	slices.SortStableFunc(all, func(a, b change) int { return b.when.Compare(a.when) })
	onPage, p := pageOf(all, offset, limit, historyStagesPage)
	var ts []delivery.StageObject
	var ss []StageHistory
	var hh []*delivery.History
	at := map[int]int{}
	for _, c := range onPage {
		j, ok := at[c.i]
		if !ok {
			j, at[c.i] = len(ss), len(ss)
			s := shs[c.i]
			s.EntriesPage, s.Entries = Page{Total: len(s.Entries)}, nil
			ts, ss, hh = append(ts, targets[c.i]), append(ss, s), append(hh, hs[c.i])
		}
		ss[j].Entries = append(ss[j].Entries, c.e)
		ss[j].EntriesPage.Limit++
	}
	return ts, ss, hh, p
}

// causeReason is the reason of c, empty when there is none.
func causeReason(c *delivery.Cause) string {
	if c == nil {
		return ""
	}
	return c.Reason
}

// historyUndoOffers says, for each change on each history's page that moved
// its Stage, whether the caller may undo it (UndoOffer), then narrows the
// offers with one RBAC review per namespace that has one available. It reads
// no history: hs[i] is the page of targets[i]. read false means the Stage
// could not be read, so there is no status to judge an undo against.
func historyUndoOffers(ctx context.Context, api DeliveryAPI, targets []delivery.StageObject, hs []StageHistory, read bool) {
	if !read {
		for i := range hs {
			hs[i].Note += "; undo offers need the Stage, which could not be read"
		}
		return
	}
	caller, err := api.WhoAmI(ctx)
	if err != nil {
		for i := range hs {
			hs[i].Note += "; undo offers need who you are, which could not be read: " + refusal.Cause(ctx, err)
		}
		return
	}
	rows := make([]*delivery.StageRow, len(hs))
	for i := range hs {
		rows[i] = &delivery.StageRow{Namespace: hs[i].Namespace}
		if hs[i].Cluster != "" {
			continue // this dashboard only reads another cluster
		}
		for _, e := range hs[i].Entries {
			if e.Operation != "" && e.Pointer != nil && e.Pointer.After != "" {
				rows[i].Offers = append(rows[i].Offers, delivery.UndoOffer(targets[i], e, caller))
			}
		}
	}
	delivery.NarrowOffers(ctx, rows, delivery.CreateOperations(api.Can))
	for i, r := range rows {
		for _, o := range r.Offers {
			if hs[i].UndoOffers == nil {
				hs[i].UndoOffers = map[string]delivery.Offer{}
			}
			hs[i].UndoOffers[o.Operation] = o
		}
	}
}

// queryWindow reads the since and until query parameters and refuses a window
// that ends before it starts.
func queryWindow(sinceQ, untilQ string, now time.Time) (since, until time.Time, err error) {
	if since, err = queryTime("since", sinceQ, now); err != nil {
		return since, until, err
	}
	if until, err = queryTime("until", untilQ, now); err != nil {
		return since, until, err
	}
	if err = delivery.CheckWindow(since, until); err != nil {
		err = RefuseAt(http.StatusBadRequest, refusal.ArgumentInvalid, "until", err.Error())
	}
	return since, until, err
}

// queryTime reads an optional time query parameter as pacto delivery
// history and pacto_delivery_history read it: an RFC 3339 time or a
// duration before now; anything else is ArgumentInvalid at name.
func queryTime(name, v string, now time.Time) (time.Time, error) {
	t, err := delivery.ParseWhen(v, now)
	if err != nil {
		return t, RefuseAt(http.StatusBadRequest, refusal.ArgumentInvalid, name, "The argument "+name+" "+err.Error())
	}
	return t, nil
}

// historyCounts counts the Stages that wait for a person and the frozen ones.
func historyCounts(stages []delivery.StageObject, ops []delivery.OperationObject) *HistoryCounts {
	held := heldByStage(ops)
	c := &HistoryCounts{}
	for _, st := range stages {
		switch stageState(st, held, nil) {
		case "waiting":
			c.Waiting++
		case "frozen":
			c.Frozen++
		}
	}
	return c
}

// clusterTimeline counts the Operations still in the cluster on stages that
// keep keeps, by time and kind (B7): reading every Stage's signed records for
// a fleet figure would read every record stream on every poll.
func clusterTimeline(stages []delivery.StageObject, ops []delivery.OperationObject, since, until time.Time, keep delivery.EntryFilter, now time.Time) *delivery.HistoryTimeline {
	byStage := delivery.StagesByName(stages)
	var entries []delivery.HistoryEntry
	for _, o := range ops {
		if e := delivery.StatusEntry(o); byStage[delivery.StageKey(o.Metadata, o.Spec.Stage)] != nil && keep.Keeps(e) {
			entries = append(entries, e)
		}
	}
	start, end := delivery.TimelineWindow(since, until, now)
	return new(delivery.Timeline(entries, start, end))
}

// historiesOf reads the history of each target, delivery.DescribeParallel at once: on
// a cluster each one lists the Stage's changes and reads a record stream, so a
// page of 25 read one after another was 50 round trips in a row. read says the
// targets came from the apiserver, so the host is handed them instead of
// getting each Stage again.
func historiesOf(ctx context.Context, api DeliveryAPI, targets []delivery.StageObject, read bool) ([]*delivery.History, []error) {
	hs, errs := make([]*delivery.History, len(targets)), make([]error, len(targets))
	var g errgroup.Group
	g.SetLimit(delivery.DescribeParallel)
	for i, t := range targets {
		g.Go(func() error {
			var listed *delivery.StageObject
			if read {
				listed = &t
			}
			hs[i], errs[i] = api.History(ctx, t.Metadata.Namespace, t.Metadata.Name, listed)
			return nil
		})
	}
	_ = g.Wait()
	return hs, errs
}

// versionsIn adds to into (a new map when nil) every version read names.
func versionsIn(into map[string]string, read map[string]delivery.Described) map[string]string {
	if into == nil {
		into = map[string]string{}
	}
	for d, r := range read {
		if r.Version != "" {
			into[d] = r.Version
		}
	}
	return into
}

// repositoriesIn is the repository each digest of read was read from, nil
// when none is known.
func repositoriesIn(read map[string]delivery.Described) map[string]string {
	var out map[string]string
	for d, r := range read {
		if r.Repository != "" {
			if out == nil {
				out = map[string]string{}
			}
			out[d] = r.Repository
		}
	}
	return out
}

// digestsOn are digests to read from one Stage's artifacts.
type digestsOn struct {
	stage   *delivery.StageObject
	digests []string
}

// describedAll adds to into (a new map when nil) what the digests of many
// Stages carry, all read at once: a page that asked Stage by Stage read two
// artifacts at a time. A digest keeps its entry when its version is empty,
// so a contract named by an artifact whose bundle failed still counts.
func describedAll(ctx context.Context, api DeliveryAPI, into map[string]delivery.Described, on ...digestsOn) map[string]delivery.Described {
	if into == nil {
		into = map[string]delivery.Described{}
	}
	var ask []string
	from := map[string]*delivery.StageObject{}
	for _, o := range on {
		for _, d := range o.digests {
			// An autonomy change's from and to are level names, not digests
			// (an OCI digest is always algorithm:hex): no artifact to read.
			if _, known := into[d]; !known && strings.Contains(d, ":") && !slices.Contains(ask, d) {
				ask, from[d] = append(ask, d), o.stage
			}
		}
	}
	revs := describeAll(ctx, api, len(ask), func(i int) (*delivery.StageObject, string) { return from[ask[i]], ask[i] })
	for i, d := range ask {
		into[d] = delivery.DescribedOf(revs[i], version(ctx, revs[i]))
	}
	return into
}

// describeAll describes n digests at once (delivery.DescribeAll); at(i)
// names the Stage to read the i-th from and its digest. out[i] answers at(i).
func describeAll(ctx context.Context, api DeliveryAPI, n int, at func(int) (*delivery.StageObject, string)) []delivery.Revision {
	return delivery.DescribeAll(ctx, n, at, api.Describe)
}

// version is the version a revision's contract declares; "" when it has
// none, with the reason logged when its artifact could not be read. An
// artifact that names no contract is not a failure and logs nothing.
func version(ctx context.Context, r delivery.Revision) string {
	if r.Bundle == nil {
		if r.Err != "" && !r.NoContract {
			logging.LoggerFromContext(ctx).Warn("reading the version of a digest", "digest", r.Digest, "error", r.Err)
		}
		return ""
	}
	return r.Bundle.Contract.Service.Version
}

// stageLabels names the version and the fleet revision of the digests of a
// change on a Stage read by name; nothing, with the reason logged, when the
// Stage cannot be read.
// ponytail: a digest that cannot be read is asked again each time it is
// named; the host caches only what it read.
func (s *Server) stageLabels(ctx context.Context, api DeliveryAPI, namespace, stage string, digests ...string) Labels {
	st, err := api.Stage(ctx, namespace, stage)
	if err != nil {
		logging.LoggerFromContext(ctx).Warn("reading a Stage to name versions", "namespace", namespace, "stage", stage, "error", err)
		return Labels{}
	}
	on := digestsOn{st, digests}
	read := describedAll(ctx, api, nil, on)
	return Labels{Versions: versionsIn(nil, read), Revisions: s.revisionLabels(ctx, read, on)}
}

// revisionMatcher finds the fleet revision whose contract digest is a
// digest-pinned contract reference's, of the service named (and of the
// domain, when one is named): "" when none or several match, never a guess.
// It reads only the snapshot as the viewer sees it, so a hidden revision is
// never named; nil when there is no snapshot.
func (s *Server) revisionMatcher(ctx context.Context) func(service, domain, ref string) string {
	q := s.publishedQuery(ctx)
	if q == nil {
		return nil
	}
	byDigest := map[string][]*fleet.ContractRevision{}
	for _, r := range q.SnapshotForSerialization().Revisions {
		if r.Digest != "" {
			byDigest[r.Digest] = append(byDigest[r.Digest], r)
		}
	}
	return func(service, domain, ref string) string {
		var key fleet.RevisionKey
		for _, r := range byDigest[delivery.ContractDigest(ref)] {
			if r.Service == service && (domain == "" || r.Domain == domain) {
				if key != "" {
					return "" // several revisions: never a guess
				}
				key = r.Key
			}
		}
		return string(key)
	}
}

// revisionLinks sets each row's revision: the fleet revision its running
// artifact's contract belongs to.
func (s *Server) revisionLinks(ctx context.Context, rows []EnvironmentRow) {
	if match := s.revisionMatcher(ctx); match != nil {
		for i := range rows {
			rows[i].Revision = match(rows[i].Service, rows[i].Domain, rows[i].ContractRef)
		}
	}
}

// revisionLabels maps each digest named on a Stage to the fleet revision its
// contract belongs to, by the rule of revisionLinks.
func (s *Server) revisionLabels(ctx context.Context, read map[string]delivery.Described, on ...digestsOn) map[string]string {
	match := s.revisionMatcher(ctx)
	if match == nil {
		return nil
	}
	out := map[string]string{}
	for _, o := range on {
		for _, d := range o.digests {
			if k := match(o.stage.Spec.Service.Name, o.stage.Spec.Service.Domain, read[d].Contract); k != "" {
				out[d] = k
			}
		}
	}
	return out
}

// undoOffers adds to each row the offer to undo the change its Stage runs,
// one history read per row, delivery.DescribeParallel at once. rows[i] is shown[i].
// A row of another cluster offers nothing: this dashboard only reads it.
func undoOffers(ctx context.Context, api DeliveryAPI, shown []delivery.StageObject, rows []EnvironmentRow, caller delivery.Caller) {
	offers := make([]*delivery.Offer, len(rows))
	var g errgroup.Group
	g.SetLimit(delivery.DescribeParallel)
	for i := range rows {
		if rows[i].Cluster != "" {
			continue
		}
		g.Go(func() error {
			b, err := api.Blame(ctx, rows[i].Namespace, rows[i].Stage, "")
			offers[i] = delivery.UndoOfferFor(shown[i], b, refusal.CauseErr(ctx, err), caller)
			return nil
		})
	}
	_ = g.Wait()
	for i, o := range offers {
		if o != nil {
			rows[i].Offers = append(rows[i].Offers, *o)
		}
	}
}

// narrowRows makes unavailable what the caller's RBAC refuses (NarrowOffers)
// and an unfreeze a person of class may not make for want of update rights
// on the workload (NarrowUnfreeze).
func narrowRows(ctx context.Context, api DeliveryAPI, rows []EnvironmentRow, class delivery.ActorClass, access delivery.StageAccess) {
	ptrs := make([]*delivery.StageRow, len(rows))
	for i := range rows {
		ptrs[i] = &rows[i].StageRow
	}
	delivery.NarrowOffers(ctx, ptrs, delivery.CreateOperations(api.Can))
	delivery.NarrowUnfreeze(ctx, ptrs, class, access)
}

// maxPeople bounds the names a dashboard remembers.
// ponytail: the names of the people who signed in to this process, forgotten
// when full or on restart; ask the identity provider's directory if teams
// need the names of people who never opened the dashboard.
const maxPeople = 1024

// remember keeps the name of a person who signed in.
func (s *Server) remember(user, name string) {
	if user == "" || name == "" {
		return
	}
	s.peopleMu.Lock()
	defer s.peopleMu.Unlock()
	if s.people == nil || len(s.people) >= maxPeople {
		s.people = map[string]string{}
	}
	s.people[user] = name
}

// named are the names this dashboard knows of users.
func (s *Server) named(users ...string) map[string]string {
	s.peopleMu.Lock()
	defer s.peopleMu.Unlock()
	out := map[string]string{}
	for _, u := range users {
		if n, ok := s.people[u]; ok {
			out[u] = n
		}
	}
	return out
}

// newestVersionFirst orders a service's published versions newest first by pkg/semver, every version that does not
// parse after the ones that do (D2: non-semver sorts after semver), then by text, then by digest.
func newestVersionFirst(a, b PublishedVersion) int {
	return cmp.Or(cmp.Compare(unparsed(a.Version), unparsed(b.Version)), semver.Compare(b.Version, a.Version), cmp.Compare(b.Version, a.Version), cmp.Compare(a.Digest, b.Digest))
}

// unparsed is 1 for a version pkg/semver cannot read, else 0.
func unparsed(v string) int {
	if _, err := semver.Parse(v, semver.Lenient); err != nil {
		return 1
	}
	return 0
}
