package facts

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/runrecord/stats"
	"github.com/trianalab/pacto/v5/pkg/semver"
)

// Live is what a reader reads beyond the snapshot, for the caller: the
// delivery Stages and the decisions waiting on them, the pending drafts, the
// actions the caller may take on one Stage and the registry's referrers. A
// nil reader is unread: every fact over it answers known false (unknown,
// never 0). The dashboard reads each from the same function its own route
// answers (GET /api/delivery/environments, /api/delivery/inbox,
// /api/block/drafts, /api/block/list, /api/audit), so a figure and the page
// it opens are one answer (RC10 RC06 RC02 RC46).
type Live struct {
	// Stages is every Stage the caller may read, Pacto's own left out.
	Stages func() ([]Stage, error)
	// Decisions is every held operation waiting for a person the caller sees.
	Decisions func() ([]Decision, error)
	// Moving is every version change on its way (planned, applying, verifying or held), not concluded yet.
	Moving func() ([]Decision, error)
	// Waiting is every change stopped on its way, as Delivery's Waiting lists them (delivery.waiting).
	Waiting func() ([]Stopped, error)
	// VerifiedToday is the operations verified into one environment since the start of today, as History lists them
	// (environment.verifiedToday).
	VerifiedToday func(env string) ([]string, error)
	// Approvals is every decision a person recorded on a change the caller sees (an operation's approvals).
	Approvals func() ([]Approval, error)
	// Steps is one service's path to production evaluated: one record per step into each of its Stages and the
	// candidate there (GET /api/delivery/steps?service=, pkg/dashboard evaluateStep).
	Steps func(service string) ([]Step, error)
	// Blocked is every step into a production Stage whose newest candidate nothing proposed yet and whose gates fail
	// now, over every service the caller may read (GET /api/delivery/steps?blocked=true): the steps a release waits on.
	Blocked func() ([]Step, error)
	// Ladders is the ladders Stages promote along, each step with the gates a promotion passes on it (GET
	// /api/delivery/environments ladders).
	Ladders func() ([]Ladder, error)
	// Drafts is every pending draft the caller sees.
	Drafts func() ([]Draft, error)
	// Ladder is the digest of the installation ladder proposal the caller may confirm ("" when none waits, the caller may
	// not confirm it or its records were read in part), as GET /api/delivery/inbox's ladder answers it.
	Ladder func() (string, error)
	// Offers is each Stage of one service with what the caller may ask for there.
	Offers func(service string) ([]Stage, error)
	// Referrers is the artifacts that refer to one digest (signatures, SBOMs, attestations).
	Referrers func(digest string) ([]string, error)
	// Registries is each registry the Audit log reads and whether every repository of it was read ("read").
	Registries func() (map[string]string, error)
	// AuditEvents is every Audit log event the filters select (GET /api/audit's query string), as that page counts
	// them, and whether a registry they read answered (false: unknown, never none).
	AuditEvents func(filters string) ([]AuditEvent, bool, error)
	// Blocks is the published blocks of one kind, with their values.
	Blocks func(kind string) ([]Block, error)
	// BlocksNamed is the published blocks of one kind whose name holds a text (GET /api/block/list kind, q): a
	// question about one block reads its own rows, never the whole index.
	BlocksNamed func(kind, q string) ([]Block, error)
	// Touched is every object Pacto touches, with its relation and cluster (GET /api/block/list?touched=true).
	Touched func() ([]Touched, error)
	// Backups is the backup runs of the named services' data boxes (only box
	// configuration when it is not ""), as each
	// data page's Backups section lists them, as backup operation records; a
	// run one of have already records counts once. metric.backups counts
	// them beside the run records, so its figure is what those sections show.
	Backups func(services []string, configuration string, have []stats.Entry) ([]stats.Entry, error)
	// Clusters is the clusters of the hub's join list (GET /api/fleet/clusters), each once.
	Clusters func() ([]Cluster, error)
	// Members is the people on one team (an owner key), as GET /api/fleet/team lists them.
	Members func(owner string) ([]string, error)
	// History is one Stage's changes as GET /api/delivery/history lists them (namespace, Stage name and its cluster, ""
	// this dashboard's own): stage.promotions counts them.
	History func(namespace, stage, cluster string) ([]Change, error)
	// Box is one data box's backups view in one environment ("" the one it runs in), as GET /api/fleet/backups answers it:
	// its runs, newest first, and the operations asked on it and not done (databox.* count them).
	Box func(service, configuration, environment string) (*fleet.BackupsView, error)
	// Autonomy is one service's Stages with their autonomy level, as GET /api/delivery/autonomy?service= lists them.
	Autonomy func(service string) ([]StageLevel, error)
	// Caller is who reads, as the session answers them (nil: not identified yet, every permission unknown).
	Caller *Caller
	// Portability is what one contract change does to consumer portability (object: <service key>|<from revision
	// key>|<to revision key>), as POST /api/fleet/impact's portability section lists it: each rebind by the producers.yaml
	// path it rebinds, and each consumer line (impact.rebinds, impact.portLines).
	Portability func(object string) (rebinds, lines []string, err error)
}

// Change is one change in a Stage's history: its operation, its type (promote, rollback, override, ...) and whether it
// was refused (failed, rejected or errored: the History page's refused bucket).
type Change struct {
	Operation, Type string
	Refused         bool
}

// Stage is one delivery Stage as the delivery read answers it.
type Stage struct {
	Service, Environment, Namespace, Name string
	// State is the Stage's one state, the step evaluation's Condition
	// (delivery.StageState): paused, failed, frozen, autohold, waiting, empty,
	// unverified, verified or unknown (its operations unread).
	State string
	Held  int
	// Version is the version the Stage applied; Verified: its target reports it.
	Version  string
	Verified bool
	// Gates is the gate kinds the Stage declares (impact, verify, vulnerabilities, waves, errorBudget).
	Gates []string
	// Cluster is the member cluster the Stage is read from ("" this dashboard's own); Candidate the newest eligible
	// candidate's digest and Pointer the digest it runs; Tier the environment's tier (prod, staging, dev or "").
	Cluster, Candidate, Pointer, Tier string
	// CandidateVersion is the version the candidate's contract declares ("" when unread): a promotion of an older version
	// waiting anywhere is replaced by it (todo.decide), even once the newer one's own decision has left the list.
	CandidateVersion string
	// Offers is what the caller may ask for here (set by Live.Offers only).
	Offers []Offer
	// Level is its autonomy level (Live.Offers only); why it is frozen or paused is the step's (Step.HoldWhy).
	Level string
}

// Offer is one action on a Stage, whether the caller may ask for it and why.
type Offer struct {
	Action    string
	Available bool
	Reason    string
}

// Decision is one held operation waiting for a person, or (Live.Moving) one change on its way.
type Decision struct {
	Namespace, Name, Service, Environment, Version, Type string
	// State is where a moving change is (Live.Moving only): moving, verifying or waiting (held for a person).
	State string
	// Asked is the teams a held change is asked of (plan.floor.owners, as GET /api/delivery/inbox reads them):
	// the change waits on them, whoever owns its service; none: its Stage's owner is asked.
	Asked []string
	// AsksCaller: the inbox's answer rule counts the caller's decision on it (GET /api/delivery/inbox held: a person,
	// a role or a team a declared gate names, an owner team), the one rule todo.own.decide reads.
	AsksCaller bool
}

// Draft is one pending draft.
type Draft struct {
	ID, Kind, Name, Author string
	// Origin is the golden path a new service starts from: such a draft has
	// no page of its own until it publishes, so Build lists it (draftIn).
	Origin string
	// Publishable: the caller may publish it (not their own, a block they may publish).
	Publishable bool
}

// Touched is one object Pacto touches: its relation (managed, adopted,
// wrapped or observed), the cluster it lives on by id ("" unread) and its
// kind and name.
type Touched struct {
	Relation, Cluster, Kind, Namespace, Name string
}

// Block is one published block and its values.
type Block struct {
	Name   string
	Ref    string
	Values map[string]any
}

func init() {
	obj := []string{sObject}
	team := []string{sTeam, sDomain, sEnv}
	for k, d := range map[string]Def{
		// RC10: the Stages, one per service and environment, and their states
		"delivery.stages": {Unit: "Stage", Scopes: team, rows: live(stagesWhere(func(Stage) bool { return true }))},
		// a Stage's State is the step evaluation's Condition (delivery.StageState, the one state the step into it leads
		// with), so a Stage paused, frozen or waiting here is the step's paused, frozen or waiting: never re-derived from
		// its held count or its freeze flag
		"stages.paused":  {Unit: "Stage", Scopes: team, rows: live(stagesWhere(condition("paused")))},
		"stages.frozen":  {Unit: "Stage", Scopes: team, rows: live(stagesWhere(condition("frozen")))},
		"stages.waiting": {Unit: "Stage", Scopes: team, asks: stagesAsked(condition("waiting")), fleet: "delivery.stages"},
		"settings.gated": {Unit: "environment", Scopes: nil, rows: live(gatedEnvironments)},
		// RC02: what the caller may do on one Stage (object: <service>/<environment>), and what is refused and why
		"person.actions": {Unit: "action", Scopes: obj, asks: offers(true), fleet: OwnFigure},
		"person.refused": {Unit: "action", Scopes: obj, rows: asking(offers(false)), person: true, fleet: OwnFigure},
		// RC46: the pending drafts the caller sees, and those they may publish
		// object, when named, keeps one object's drafts (<kind>/<name>), the kinds it lists (offering,golden-path) or
		// every kind but those (!service,settings: Build's, with every nameless draft): Offerings' and Build's
		// "Waiting for review", Settings' pending changes, the bar, the drawer and the palette read these
		"drafts.pending": {Unit: "draft", Scopes: obj, AnyObject: true, rows: asking(drafts(false))},
		"drafts.review":  {Unit: "draft", Scopes: obj, AnyObject: true, asks: drafts(true), fleet: "drafts.pending"},
		// the To do (RC12): Decide, Fix and Review, over a team's scope (todo.*) or the caller's own teams (todo.own.*)
		// every To do row is an act its reader is asked to take (asks, RC02): each lists only what the caller may do
		"todo.decide":     {Unit: "decision", Scopes: todoScopes, asks: todoDecide, fleet: "decisions.waiting"},
		"todo.fix":        {Unit: "problem", Scopes: todoScopes, asks: todoFix, fleet: "problems.open"},
		"todo.review":     {Unit: "review", Scopes: todoScopes, asks: todoReview, fleet: OwnFigure},
		"todo.view":       {Unit: "to-do", Scopes: todoScopes, asks: todoAll, fleet: OwnFigure},
		"todo.own.decide": {Unit: "decision", Scopes: nil, asks: ownDecide, fleet: "decisions.waiting"},
		"todo.own.fix":    {Unit: "problem", Scopes: nil, asks: own(todoFix), fleet: "problems.open"},
		"todo.own.review": {Unit: "review", Scopes: nil, asks: own(todoReview), fleet: OwnFigure},
		"todo.own":        {Unit: "to-do", Scopes: nil, asks: ownAll, fleet: OwnFigure},
		// the decisions waiting for a person, whoever they wait for (an observation of the fleet, never the reader's To
		// do): a decision page reads it to say a request waits in the asked teams' To decide, and the To do which
		// waiting promotion a newer version replaces
		"decisions.waiting": {Unit: "decision", Scopes: todoScopes, rows: asking(todoDecide)},
		// the problems in scope their owners fix, whoever reads them (an observation, never the reader's To do): what a
		// view-only person reads in place of a Fix list, which asks of them nothing they may do (RC02)
		"problems.open": {Unit: "problem", Scopes: todoScopes, rows: asking(todoFix)},
		// the registry and blocks
		"registry.referrers": {Unit: "referrer", Scopes: obj, rows: live(referrers)},
		// the registries the Audit log reads, and those it read in full (its "Reading N of M")
		"audit.registries":     {Unit: "registry", Many: "registries", Scopes: nil, rows: live(registries(func(string) bool { return true }))},
		"audit.registriesRead": {Unit: "registry", Many: "registries", Scopes: nil, rows: live(registries(func(st string) bool { return st == "read" }))},
		// the registries it could not read in full: the ones whose events are unknown, each named under "Reading N of M"
		"audit.registriesUnread": {Unit: "registry", Many: "registries", Scopes: nil, rows: live(registries(func(st string) bool { return st != "read" }))},
		"agent.identities":       {Unit: "identity", Many: "identities", Scopes: obj, rows: live(agentIdentities)},
		// R13-11: the published revision the registry index holds of one service (object: its name), the one answer
		// declare, the builder's Add list and the route panel read: one row, its reference, or none
		"registry.held": {Unit: "revision", Scopes: obj, rows: live(registryHeld)},
		// what Pacto touches, by relation (object: managed, adopted, wrapped, observed, or written, every relation but
		// observed; <relation>@<cluster id> on one cluster): the touched lens's tiles and Data sources' cluster cards
		"touched.byRelation": {Unit: "object", Scopes: obj, AnyObject: true, rows: live(touched)},
		// what one contract change rebinds and the consumer lines it reaches (the changes page's Portability)
		"impact.rebinds":   {Unit: "rebind", Scopes: obj, rows: live(portability(false))},
		"impact.portLines": {Unit: "consumer line", Scopes: obj, rows: live(portability(true))},
	} {
		defs[k] = d
	}
	for _, k := range []string{"status.perEnv", "ladders", "platform.environments", "platform.gates", "environment.offerings", "service.environments", "delivery.stages", "delivery.moving", "stages.paused", "stages.frozen", "stages.waiting", "settings.gated",
		"person.actions", "person.refused", "drafts.pending", "drafts.review", "decisions.waiting", "todo.decide", "todo.review", "todo.view",
		"todo.own.decide", "todo.own.fix", "todo.own.review", "todo.own", "registry.referrers", "registry.held", "agent.identities", "audit.registries", "audit.registriesRead", "audit.registriesUnread", "touched.byRelation",
		"impact.rebinds", "impact.portLines",
		"metric.backups"} { // metric.backups joins the data boxes' backup runs (Live.Backups)
		liveKeys[k] = true
	}
}

// todoScopes are a view's scopes and one service: an entity page's slice of a To do.
var todoScopes = append(slices.Clone(viewScopes), sService)

// liveKeys read Live, which is not the snapshot's: never memoized on it.
var liveKeys = map[string]bool{}

// live adapts a lister that may be unknown.
func live(f func(in Input, s Scope) ([]string, bool, error)) func(Input, Scope) ([]string, *float64, bool, error) {
	return func(in Input, s Scope) ([]string, *float64, bool, error) {
		rows, known, err := f(in, s)
		if !known {
			rows = nil
		}
		return rows, nil, known && err == nil, err
	}
}

func stagesOf(in Input) ([]Stage, bool, error) {
	if in.Live == nil || in.Live.Stages == nil {
		return nil, false, nil
	}
	st, err := in.Live.Stages()
	return st, err == nil, err
}

// stageServices is the names of the services in s, nil for every service.
func stageServices(q *fleet.Query, s Scope) (map[string]bool, error) {
	if s.Team == "" && s.Domain == "" && s.Cluster == "" && s.Service == "" {
		return nil, nil
	}
	svcs, err := inScope(q, Scope{Team: s.Team, Domain: s.Domain, Cluster: s.Cluster, Service: s.Service}, "")
	if err != nil {
		return nil, err
	}
	names, snap := map[string]bool{}, q.SnapshotForSerialization()
	for _, k := range svcs {
		if sv := snap.Services[fleet.ServiceKey(k)]; sv != nil {
			names[sv.Name] = true
		}
	}
	return names, nil
}

func stageRow(st Stage) string {
	return st.Service + " " + st.Environment + " (" + st.Namespace + "/" + st.Name + ")"
}

// inStages is f over the services and environment of s: in2 says whether a service's Stage in an environment is in s.
// Every delivery fact a view scopes (its Stages, the changes moving and stopped) reads its population here.
func inStages[T any](f func(in Input, in2 func(service, env string) bool) ([]T, bool, error)) func(Input, Scope) ([]T, bool, error) {
	return func(in Input, s Scope) ([]T, bool, error) {
		names, err := stageServices(in.Q, s)
		if err != nil {
			return nil, false, err
		}
		return f(in, func(svc, env string) bool { return (names == nil || names[svc]) && (s.Env == "" || env == s.Env) })
	}
}

// stagesWhere is the Stages of the services in scope, in the environment
// when one is named, that keep holds: one row per Stage.
func stagesWhere(keep func(Stage) bool) func(Input, Scope) ([]string, bool, error) {
	return rowsOf(stagesAsked(keep))
}

// stagesAsked is stagesWhere's Stages, each asking its owner to decide the change waiting there.
func stagesAsked(keep func(Stage) bool) func(Input, Scope) ([]Asked, bool, error) {
	return inStages(func(in Input, in2 func(service, env string) bool) ([]Asked, bool, error) {
		all, known, err := stagesOf(in)
		if !known {
			return nil, false, err
		}
		var rows []Asked
		for _, st := range all {
			if in2(st.Service, st.Environment) && keep(st) {
				rows = append(rows, ask(in, stageRow(st), "stage:"+st.Service+"/"+st.Environment, "decide"))
			}
		}
		slices.SortFunc(rows, func(a, b Asked) int { return strings.Compare(a.Row, b.Row) })
		return rows, true, nil
	})
}

// condition keeps the Stages in one state of the step evaluation's Condition.
func condition(state string) func(Stage) bool {
	return func(st Stage) bool { return st.State == state }
}

// gatedEnvironments is every environment a Stage's vulnerability gate guards.
func gatedEnvironments(in Input, _ Scope) ([]string, bool, error) {
	all, known, err := stagesOf(in)
	if !known {
		return nil, false, err
	}
	var rows []string
	for _, st := range all {
		if slices.Contains(st.Gates, "vulnerabilities") {
			rows = append(rows, st.Environment)
		}
	}
	slices.Sort(rows)
	return slices.Compact(rows), true, nil
}

func decisionsOf(in Input) ([]Decision, bool, error) {
	if in.Live == nil || in.Live.Decisions == nil {
		return nil, false, nil
	}
	d, err := in.Live.Decisions()
	return d, err == nil, err
}

func decisionRow(d Decision) string {
	return d.Namespace + "/" + d.Name + " " + d.Service + " " + cmp.Or(d.Version, "?") + " " + d.Environment
}

// stepHeld is how many decisions wait on one service's step into one
// environment, the step.evaluation record's held field (RC10: no second key
// serves them); known false when no decision was read.
func stepHeld(in Input, svc, env string) (int, bool, error) {
	all, known, err := decisionsOf(in)
	if !known {
		return 0, false, err
	}
	n := 0
	for _, d := range all {
		if d.Service == svc && d.Environment == env {
			n++
		}
	}
	return n, true, nil
}

// offers is the actions the caller may (or may not) ask for on one Stage,
// object <service>/<environment>: "promote" or "freeze: <why not>".
func offers(available bool) func(Input, Scope) ([]Asked, bool, error) {
	return func(in Input, s Scope) ([]Asked, bool, error) {
		svc, env, ok := strings.Cut(s.Object, "/")
		if !ok {
			return nil, false, &Error{"person.actions names one Stage as <service>/<environment>"}
		}
		if in.Live == nil || in.Live.Offers == nil {
			return nil, false, nil
		}
		stages, err := in.Live.Offers(svc)
		if err != nil {
			return nil, false, err
		}
		var rows []Asked
		for _, st := range stages {
			if st.Environment != env {
				continue
			}
			for _, o := range st.Offers {
				switch { // every action on the Stage asks its owner to operate it
				case o.Available && available:
					rows = append(rows, ask(in, o.Action, "stage:"+s.Object, "operate"))
				case !o.Available && !available:
					rows = append(rows, ask(in, o.Action+": "+o.Reason, "stage:"+s.Object, "operate"))
				}
			}
		}
		return rows, true, nil
	}
}

// touched is the objects Pacto touches of the relation and cluster object
// names: "<relation>[@<cluster id>,...]" ("" names the objects whose cluster
// was not read), "written" every relation but observed, "" every one.
func touched(in Input, s Scope) ([]string, bool, error) {
	if in.Live == nil || in.Live.Touched == nil {
		return nil, false, nil
	}
	all, err := in.Live.Touched()
	if err != nil {
		return nil, false, err
	}
	rel, cluster, oneCluster := strings.Cut(s.Object, "@")
	var rows []string
	for _, t := range all {
		relOK := rel == "" || t.Relation == rel || rel == "written" && t.Relation != "observed"
		if relOK && (!oneCluster || slices.Contains(strings.Split(cluster, ","), t.Cluster)) {
			rows = append(rows, t.Relation+" "+t.Kind+" "+t.Namespace+"/"+t.Name)
		}
	}
	return rows, true, nil
}

// todoDecide is the decisions waiting for a person on the services in scope,
// a promotion an newer version of the same service replaces left out (it is
// listed, marked replaced, and counts nothing).
func todoDecide(in Input, s Scope) ([]Asked, bool, error) {
	names, err := stageServices(in.Q, s)
	if err != nil {
		return nil, false, err
	}
	return decideWhere(in, func(d Decision) bool {
		return (names == nil || names[d.Service] || askedOf(d, s.Team)) && (s.Env == "" || d.Environment == s.Env)
	})
}

// ownDecide is the caller's To decide: the decisions the inbox's answer rule
// asks of them (Decision.AsksCaller: a person, a role or a team a gate
// names, an owner team), never a match on their teams alone.
func ownDecide(in Input, _ Scope) ([]Asked, bool, error) {
	if in.Live == nil || in.Live.Caller == nil {
		return nil, false, nil
	}
	return decideWhere(in, func(d Decision) bool { return d.AsksCaller })
}

// decideWhere is the decisions keep keeps that wait for a person now: a
// promotion a newer version replaces, or one on a paused Stage, waits on
// nobody.
func decideWhere(in Input, keep func(Decision) bool) ([]Asked, bool, error) {
	all, known, err := decisionsOf(in)
	if !known {
		return nil, false, err
	}
	newest := newestPromotions(all)
	paused := stageCandidates(in, newest)
	var rows []Asked
	for _, d := range all {
		if !keep(d) || promo(d) && newer(newest[d.Service], d.Version) || paused[d.Service+"/"+d.Environment] {
			continue
		}
		rows = append(rows, decisionAsk(in, d))
	}
	return rows, true, nil
}

// askedOf says d is asked of one of team's teams (a comma-separated scope): a change asked of a team is in that
// team's scope, whoever owns its service.
func askedOf(d Decision, team string) bool {
	for _, t := range strings.Split(team, ",") {
		if t != "" && slices.ContainsFunc(d.Asked, func(a string) bool { return contract.SameTeam(a, t) }) {
			return true
		}
	}
	return false
}

// stageCandidates is the paused Stages (service/environment), and raises
// newest to each Stage's candidate. R12-04 (RC10): a decision on a paused
// Stage waits for nobody until the pause is lifted, so it is in no To
// decide (and no "it waits on their Home" sentence, which reads these
// rows). (convergence round 4, item 10) the newest version each service has
// on its way anywhere also counts a Stage's candidate (R18-39): an approval
// that signed leaves the list before the next step's decision appears.
func stageCandidates(in Input, newest map[string]string) map[string]bool {
	paused := map[string]bool{}
	stages, known, _ := stagesOf(in)
	if !known {
		return paused
	}
	for _, st := range stages {
		if st.State == "paused" {
			paused[st.Service+"/"+st.Environment] = true
		}
		if st.CandidateVersion != "" && (newest[st.Service] == "" || newer(st.CandidateVersion, newest[st.Service])) {
			newest[st.Service] = st.CandidateVersion
		}
	}
	return paused
}

func newer(a, b string) bool { return semver.Compare(a, b) > 0 }

func promo(d Decision) bool {
	return d.Type == "" || d.Type == "promote" || strings.HasSuffix(d.Type, "/promote")
}

// newestPromotions is the newest version a promotion waiting for a person moves, per service.
func newestPromotions(all []Decision) map[string]string {
	newest := map[string]string{}
	for _, d := range all {
		if promo(d) && (newest[d.Service] == "" || newer(d.Version, newest[d.Service])) {
			newest[d.Service] = d.Version
		}
	}
	return newest
}

// todoFix is the Problems on the services in scope, one per service and
// dimension: an attention item that is no suggestion (info) and no
// evidence gap (stale, unknown: Can't tell, never a Problem).
// Each asks the owner of what it names (its service, or the entity an entity's finding is on) to edit it.
func todoFix(in Input, s Scope) ([]Asked, bool, error) {
	q := in.Q
	items, err := findings(q, s)
	if err != nil {
		return nil, false, err
	}
	var rows []Asked
	seen := map[string]bool{}
	snap := q.SnapshotForSerialization()
	for _, it := range items {
		if it.Severity == "info" || it.Category == "stale" || it.Category == "unknown" {
			continue
		}
		// each row is the item's FixKey, the one key the dashboard lists and opens the Fix by; it asks the owner of its
		// service, or of the entity an entity's finding is on
		svc := cmp.Or(it.Service, it.Entity.ParentService)
		name := svc
		if sv := snap.Services[fleet.ServiceKey(svc)]; sv != nil {
			name = sv.Name
		}
		pk, ref := it.FixKey, "service:"+name
		if fleet.AboutEntity(it) {
			ref = string(it.Entity.Kind) + ":" + it.Entity.Key
		}
		if !seen[pk] {
			seen[pk] = true
			rows = append(rows, ask(in, pk, ref, "edit"))
		}
	}
	return keepsFirst(in, rows), true, nil
}

// keepsFirst puts first the Fix rows a release waits on: the check (checks:<service>:<dimension>) a failing gate reads
// on a step into a production environment that nothing proposed yet. Every page of the To do is a slice of this one
// order, so its first rows are the Fixes that stop a change on its way to prod; the rest keep their order. It reads the
// blocked steps once (Live.Blocked), never every step of every service with a problem: those evaluations made a x1000
// Audit page's To do allocate past what the tab's engine collects. A dashboard with no delivery read, or a blocked read
// that fails, orders none.
func keepsFirst(in Input, rows []Asked) []Asked {
	if in.Live == nil || in.Live.Blocked == nil || !slices.ContainsFunc(rows, func(a Asked) bool { return strings.HasPrefix(a.Row, "checks:") }) {
		return rows
	}
	sts, err := in.Live.Blocked()
	if err != nil {
		return rows // ponytail: an unread step orders nothing; the Fix itself still lists
	}
	keeps := map[string]bool{}
	for _, st := range sts {
		if st.Operation != "" || st.State != "failing" || !fleet.ProductionEnvironment(st.Environment, nil) {
			continue
		}
		for _, g := range st.Gates {
			if dim := GateKinds.Dimensions[g.Type]; dim != "" && g.Result == "fail" {
				keeps["checks:"+st.Service+":"+dim] = true
			}
		}
	}
	rank := func(a Asked) int {
		if keeps[a.Row] {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(rows, func(a, b Asked) int { return rank(a) - rank(b) })
	return rows
}

// todoReview is the drafts the caller may publish, the installation ladder
// proposal the caller may confirm and, when a repository in scope has a
// contract and no CI run, the one CI step to add.
func todoReview(in Input, s Scope) ([]Asked, bool, error) {
	rows, known, err := drafts(true)(in, s)
	if !known {
		return nil, false, err
	}
	if s.Service != "" { // one service's slice: the CI step is its repository's, on its own page
		return rows, true, nil
	}
	// the installation ladder proposal the caller may confirm is their own to-do (Confirm the new environment): listed
	// over everything or over the caller's own teams, never a team's slice of somebody else
	own := s.Object == "" && callersTeams(in.Live.Caller, s.Team)
	if in.Live.Ladder != nil && own {
		d, err := in.Live.Ladder()
		if err != nil {
			return nil, false, err
		}
		if d != "" { // the installation's ladder is decided by its owner
			rows = append(rows, ask(in, "ladder:"+d, "ladder:installation", "decide"))
		}
	}
	// each preview the caller asked for that asks something of them now (ready to try, or ending within the hour), on the
	// same terms: their own to-do, never another team's slice
	if own && in.Live.Caller != nil && in.Live.Caller.User != "" {
		rows = append(rows, previewRows(in.Q, in.Live.Caller.User)...)
	}
	// the CI step is listed when a repository in scope has no CI connected (todo.repositories)
	noCI, err := repositoriesNoCI(in.Q, Scope{Team: s.Team, Domain: s.Domain, Env: s.Env, Cluster: s.Cluster})
	if err != nil {
		return nil, false, err
	}
	if len(noCI) > 0 { // a change to the caller's own team's repositories
		rows = append(rows, ask(in, "review:ci", "mine", "edit"))
	}
	// R11-01: a service in scope Pacto found running with no contract is declared (services.inferred): one row,
	// "review:found <n>", naming the service ("review:found 1 <key> <name>") when it is the only one, so its link opens
	// that service's declare door and several open Home's found-running lens
	found, err := servicesInferred(in.Q, Scope{Team: s.Team, Domain: s.Domain, Env: s.Env, Cluster: s.Cluster})
	if err != nil {
		return nil, false, err
	}
	if row := foundRow(in.Q, found); row != "" {
		rows = append(rows, ask(in, row, "mine", "edit"))
	}
	return rows, true, nil
}

// foundRow is todo.review's row for the found-running services keys (see todoReview), "" for none.
func foundRow(q *fleet.Query, keys []string) string {
	if len(keys) == 0 {
		return ""
	}
	if len(keys) > 1 {
		return "review:found " + strconv.Itoa(len(keys))
	}
	// the key is the snapshot's own (services.inferred), so its record is there
	return "review:found 1 " + keys[0] + " " + q.SnapshotForSerialization().Services[fleet.ServiceKey(keys[0])].Name
}

// previewSoon is how long before its end a preview asks its requester to publish or discard it (seconds).
const previewSoon = 3600

// previewRows is each preview who asked for asks of them as of the snapshot, one row per preview environment:
// "preview:<environment> <ready> <seconds left> <service> <environment it previews from>" (a ready preview asks them to try
// it, then publish or discard it; one ending within the hour reminds them it ends). A preview neither ready nor ending
// soon asks nothing yet, and one whose state Pacto cannot read lists nothing.
func previewRows(q *fleet.Query, who string) []Asked {
	asOf := q.AsOf()
	seen := map[string]bool{}
	var rows []Asked
	for _, e := range q.TemporaryEnvironments(asOf) {
		if !fleet.IsPreviewEnvironment(e.Name) || seen[e.Name] {
			continue
		}
		seen[e.Name] = true
		st, err := q.PreviewState(e.Name, asOf)
		if err != nil || st.Owner != who {
			continue
		}
		soon := st.TTLLeft > 0 && st.TTLLeft < previewSoon
		if !st.Ready && !soon {
			continue
		}
		rows = append(rows, previewAsk(fmt.Sprintf("preview:%s %t %d %s %s", e.Name, st.Ready, st.TTLLeft, e.Service, cmp.Or(st.From, e.From)), st.Owner))
	}
	return rows
}

// callersTeams reports whether team (owner keys, comma-separated; "" everything) names only the caller's own teams.
func callersTeams(c *Caller, team string) bool {
	if team == "" {
		return true
	}
	for _, t := range strings.Split(team, ",") {
		if c == nil || !c.OnTeam(t) {
			return false
		}
	}
	return true
}

// todoAll is the sum of the parts: Decide, Fix and Review.
func todoAll(in Input, s Scope) ([]Asked, bool, error) {
	d, dk, err := todoDecide(in, s)
	if err != nil {
		return nil, false, err
	}
	f, _, err := todoFix(in, s)
	if err != nil {
		return nil, false, err
	}
	r, rk, err := todoReview(in, s)
	if err != nil {
		return nil, false, err
	}
	return slices.Concat(d, f, r), dk && rk, nil
}

// ownAll is the caller's To do: their Decide (the inbox's answer rule), Fix
// and Review, the parts todo.own=sum adds up.
func ownAll(in Input, s Scope) ([]Asked, bool, error) {
	d, dk, err := ownDecide(in, s)
	if err != nil {
		return nil, false, err
	}
	f, _, err := own(todoFix)(in, s)
	if err != nil {
		return nil, false, err
	}
	r, rk, err := own(todoReview)(in, s)
	if err != nil {
		return nil, false, err
	}
	return slices.Concat(d, f, r), dk && rk, nil
}

// own is f over the caller's own teams (a person-scoped lister, only ever asked for a known caller). R14-03 (RC02): a
// known caller on no team (a view-only person) has nothing waiting for them: known and empty, never a team's To do.
func own(f func(Input, Scope) ([]Asked, bool, error)) func(Input, Scope) ([]Asked, bool, error) {
	return func(in Input, _ Scope) ([]Asked, bool, error) {
		if len(in.Live.Caller.Teams) == 0 {
			return nil, in.Live.Caller.User != "", nil
		}
		return f(in, Scope{Team: strings.Join(in.Live.Caller.Teams, ",")})
	}
}

func referrers(in Input, s Scope) ([]string, bool, error) {
	if in.Live == nil || in.Live.Referrers == nil {
		return nil, false, nil
	}
	r, err := in.Live.Referrers(s.Object)
	return r, err == nil, err
}

// portability is one contract change's rebinds, or its consumer lines (lines), as its impact lists them.
func portability(lines bool) func(in Input, s Scope) ([]string, bool, error) {
	return func(in Input, s Scope) ([]string, bool, error) {
		if in.Live == nil || in.Live.Portability == nil {
			return nil, false, nil
		}
		r, l, err := in.Live.Portability(s.Object)
		if lines {
			r = l
		}
		return r, err == nil, err
	}
}

// registryHeld is the reference of the newest published revision of the
// service named s.Object the registry index lists (GET /api/block/list
// kind service, every page), none when it lists none.
func registryHeld(in Input, s Scope) ([]string, bool, error) {
	if in.Live == nil || in.Live.BlocksNamed == nil {
		return nil, false, nil
	}
	bs, err := in.Live.BlocksNamed("service", s.Object)
	if err != nil {
		return nil, false, err
	}
	for _, b := range bs {
		if b.Name == s.Object {
			return []string{b.Ref}, true, nil
		}
	}
	return nil, true, nil
}

// agentIdentities is the identities one agent-access block names.
func agentIdentities(in Input, s Scope) ([]string, bool, error) {
	if in.Live == nil || in.Live.Blocks == nil {
		return nil, false, nil
	}
	bs, err := in.Live.Blocks("agent-access")
	if err != nil {
		return nil, false, err
	}
	for _, b := range bs {
		if b.Name != s.Object {
			continue
		}
		ids, _ := b.Values["identities"].([]any)
		var rows []string
		for _, x := range ids {
			if v, ok := x.(string); ok {
				rows = append(rows, v)
			}
		}
		return rows, true, nil
	}
	return nil, true, nil
}

// ReadsLive reports whether key reads Live (the caller's delivery, drafts,
// blocks or Audit log): its answer depends on the reader, not the snapshot
// alone, so a surface with no Live reader answers it unknown. A fact whose
// rows ask an act, or registered as its reader's own (Def.PersonScoped), reads its caller (Live.Caller), so it reads Live by
// construction: no list to keep it on (todo.fix was left off one, and every
// surface that asked for it alone answered it unknown).
func ReadsLive(key string) bool { return liveKeys[key] || defs[key].PersonScoped() }

// registries is the registries the Audit log reads (read: only those every repository of which it read), by name.
func registries(keep func(state string) bool) func(Input, Scope) ([]string, bool, error) {
	return func(in Input, _ Scope) ([]string, bool, error) {
		if in.Live == nil || in.Live.Registries == nil {
			return nil, false, nil
		}
		all, err := in.Live.Registries()
		if err != nil {
			return nil, false, err
		}
		var rows []string
		for name, state := range all {
			if keep(state) {
				rows = append(rows, name)
			}
		}
		slices.Sort(rows)
		return rows, true, nil
	}
}
