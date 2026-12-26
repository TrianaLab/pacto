package facts

import (
	"cmp"
	"fmt"
	"net/url"
	"slices"
	"strings"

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
	// Mine is the caller's owner keys (team:<name>): the person scope of todo.own.*.
	Mine []string
	// History is one Stage's changes as GET /api/delivery/history lists them (namespace, Stage name and its cluster, ""
	// this dashboard's own): stage.promotions counts them.
	History func(namespace, stage, cluster string) ([]Change, error)
	// Box is one data box's backups view in one environment ("" the one it runs in), as GET /api/fleet/backups answers it:
	// its runs, newest first, and the operations asked on it and not done (databox.* count them).
	Box func(service, configuration, environment string) (*fleet.BackupsView, error)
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
}

// Draft is one pending draft.
type Draft struct {
	ID, Kind, Name, Author string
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
		"owner.stages":    {Unit: "Stage", Scopes: obj, rows: live(ownerStages)},
		// a Stage's State is the step evaluation's Condition (delivery.StageState, the one state the step into it leads
		// with), so a Stage paused, frozen or waiting here is the step's paused, frozen or waiting: never re-derived from
		// its held count or its freeze flag
		"stages.paused":  {Unit: "Stage", Scopes: team, rows: live(stagesWhere(condition("paused")))},
		"stages.frozen":  {Unit: "Stage", Scopes: team, rows: live(stagesWhere(condition("frozen")))},
		"stages.waiting": {Unit: "Stage", Scopes: team, rows: live(stagesWhere(condition("waiting")))},
		"settings.gated": {Unit: "environment", Scopes: nil, rows: live(gatedEnvironments)},
		"step.held":      {Unit: "decision", Scopes: obj, rows: live(stepHeld)},
		// RC02: what the caller may do on one Stage (object: <service>/<environment>), and what is refused and why
		"person.actions": {Unit: "action", Scopes: obj, rows: live(offers(true))},
		"person.refused": {Unit: "action", Scopes: obj, rows: live(offers(false))},
		// RC46: the pending drafts the caller sees, and those they may publish
		// object, when named, keeps one object's drafts (<kind>/<name>), the kinds it lists (offering,golden-path) or
		// every kind but those (!service,settings: Build's, with every nameless draft): Offerings' and Build's
		// "Waiting for review", Settings' pending changes, the bar, the drawer and the palette read these
		"drafts.pending": {Unit: "draft", Scopes: obj, AnyObject: true, rows: live(drafts(false))},
		"drafts.review":  {Unit: "draft", Scopes: obj, AnyObject: true, rows: live(drafts(true))},
		// the To do (RC12): Decide, Fix and Review, over a team's scope (todo.*) or the caller's own teams (todo.own.*)
		"todo.decide":     {Unit: "decision", Scopes: todoScopes, rows: live(todoDecide)},
		"todo.fix":        {Unit: "problem", Scopes: todoScopes, rows: count(todoFix)},
		"todo.review":     {Unit: "review", Scopes: todoScopes, rows: live(todoReview)},
		"todo.view":       {Unit: "to-do", Scopes: todoScopes, rows: live(todoAll)},
		"todo.own.decide": {Unit: "decision", Scopes: nil, rows: live(own(todoDecide))},
		"todo.own.fix":    {Unit: "problem", Scopes: nil, rows: live(own(func(in Input, s Scope) ([]string, bool, error) { r, err := todoFix(in.Q, s); return r, true, err }))},
		"todo.own.review": {Unit: "review", Scopes: nil, rows: live(own(todoReview))},
		"todo.own":        {Unit: "to-do", Scopes: nil, rows: live(own(todoAll))},
		// the registry and blocks
		"registry.referrers": {Unit: "referrer", Scopes: obj, rows: live(referrers)},
		// the registries the Audit log reads, and those it read in full (its "Reading N of M")
		"audit.registries":     {Unit: "registry", Many: "registries", Scopes: nil, rows: live(registries(false))},
		"audit.registriesRead": {Unit: "registry", Many: "registries", Scopes: nil, rows: live(registries(true))},
		"agent.identities":     {Unit: "identity", Many: "identities", Scopes: obj, rows: live(agentIdentities)},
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
	for _, k := range []string{"status.perEnv", "ladders", "platform.environments", "platform.gates", "step.gates", "environment.offerings", "service.environments", "delivery.stages", "delivery.moving", "owner.stages", "stages.paused", "stages.frozen", "stages.waiting", "settings.gated", "step.held",
		"person.actions", "person.refused", "drafts.pending", "drafts.review", "todo.decide", "todo.review", "todo.view",
		"todo.own.decide", "todo.own.fix", "todo.own.review", "todo.own", "registry.referrers", "registry.held", "agent.identities", "audit.registries", "audit.registriesRead", "touched.byRelation",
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
func inStages(f func(in Input, in2 func(service, env string) bool) ([]string, bool, error)) func(Input, Scope) ([]string, bool, error) {
	return func(in Input, s Scope) ([]string, bool, error) {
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
	return inStages(func(in Input, in2 func(service, env string) bool) ([]string, bool, error) {
		all, known, err := stagesOf(in)
		if !known {
			return nil, false, err
		}
		var rows []string
		for _, st := range all {
			if in2(st.Service, st.Environment) && keep(st) {
				rows = append(rows, stageRow(st))
			}
		}
		slices.Sort(rows)
		return rows, true, nil
	})
}

// condition keeps the Stages in one state of the step evaluation's Condition.
func condition(state string) func(Stage) bool {
	return func(st Stage) bool { return st.State == state }
}

// ownerStages is the Stages of the services one team owns (object: its owner
// key, team:<name>).
func ownerStages(in Input, s Scope) ([]string, bool, error) {
	return stagesWhere(func(Stage) bool { return true })(in, Scope{Team: s.Object})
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

// stepHeld is the decisions waiting on one service's step into one
// environment (object: <service>/<environment>): the approvals a ladder
// step, its decision page and Delivery count alike.
func stepHeld(in Input, s Scope) ([]string, bool, error) {
	svc, env, ok := strings.Cut(s.Object, "/")
	if !ok {
		return nil, false, &Error{"step.held names one step as <service>/<environment>"}
	}
	all, known, err := decisionsOf(in)
	if !known {
		return nil, false, err
	}
	var rows []string
	for _, d := range all {
		if d.Service == svc && d.Environment == env {
			rows = append(rows, decisionRow(d))
		}
	}
	return rows, true, nil
}

// offers is the actions the caller may (or may not) ask for on one Stage,
// object <service>/<environment>: "promote" or "freeze: <why not>".
func offers(available bool) func(Input, Scope) ([]string, bool, error) {
	return func(in Input, s Scope) ([]string, bool, error) {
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
		var rows []string
		for _, st := range stages {
			if st.Environment != env {
				continue
			}
			for _, o := range st.Offers {
				switch {
				case o.Available && available:
					rows = append(rows, o.Action)
				case !o.Available && !available:
					rows = append(rows, o.Action+": "+o.Reason)
				}
			}
		}
		return rows, true, nil
	}
}

func drafts(publishable bool) func(Input, Scope) ([]string, bool, error) {
	return func(in Input, s Scope) ([]string, bool, error) {
		if in.Live == nil || in.Live.Drafts == nil {
			return nil, false, nil
		}
		all, err := in.Live.Drafts()
		if err != nil {
			return nil, false, err
		}
		var rows []string
		for _, d := range all {
			if (!publishable || d.Publishable) && draftIn(d, s.Object) {
				rows = append(rows, d.ID+" "+d.Kind+" "+d.Name)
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

// draftIn reports whether d is in the drafts object names: "" every draft,
// "<kind>/<name>" one object's, "a,b" the kinds listed, "!a,b" every kind
// but those, a nameless draft of any kind included (it has no page of its own).
func draftIn(d Draft, object string) bool {
	if object == "" {
		return true
	}
	if kind, name, one := strings.Cut(object, "/"); one {
		return d.Kind == kind && d.Name == name
	}
	if but, ok := strings.CutPrefix(object, "!"); ok {
		return d.Name == "" || !slices.Contains(strings.Split(but, ","), d.Kind)
	}
	return slices.Contains(strings.Split(object, ","), d.Kind)
}

// todoDecide is the decisions waiting for a person on the services in scope,
// a promotion an newer version of the same service replaces left out (it is
// listed, marked replaced, and counts nothing).
func todoDecide(in Input, s Scope) ([]string, bool, error) {
	all, known, err := decisionsOf(in)
	if !known {
		return nil, false, err
	}
	if viewOnlyCaller(in) {
		return nil, true, nil
	}
	names, err := stageServices(in.Q, s)
	if err != nil {
		return nil, false, err
	}
	newest := newestPromotions(all)
	paused := stageCandidates(in, newest)
	var rows []string
	for _, d := range all {
		if (names != nil && !names[d.Service]) || (s.Env != "" && d.Environment != s.Env) {
			continue
		}
		if promo(d) && newer(newest[d.Service], d.Version) || paused[d.Service+"/"+d.Environment] {
			continue
		}
		rows = append(rows, decisionRow(d))
	}
	return rows, true, nil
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

// fixDim is the drill dimension of an attention category: two findings of
// one dimension of one service are one Fix.
var fixDim = map[string]string{
	"non-compliant": "runtime", "invalid": "contract", "health": "health", "out-of-range": "deps", "undeclared": "deps", "unresolved": "deps",
	"readiness": "readiness", "knowledge": "knowledge", "unowned": "owner", "cluster": "cluster", "lifecycle": "lifecycle",
	"golden-path": "template", "provisioning": "provisioning", "cross-environment": "environments", "vulnerability": "security",
}

// todoFix is the Problems on the services in scope, one per service and
// dimension: an attention item that is no suggestion (info) and no
// evidence gap (stale, unknown: Can't tell, never a Problem).
func todoFix(q *fleet.Query, s Scope) ([]string, error) {
	items, err := findings(q, s)
	if err != nil {
		return nil, err
	}
	var rows []string
	seen := map[string]bool{}
	snap := q.SnapshotForSerialization()
	for _, it := range items {
		if it.Severity == "info" || it.Category == "stale" || it.Category == "unknown" {
			continue
		}
		// each row is the drill key the dashboard opens the Fix by: the service by its name, an entity by its escaped key
		name := it.Service
		if sv := snap.Services[fleet.ServiceKey(it.Service)]; sv != nil {
			name = sv.Name
		}
		pk := "checks:" + name + ":" + cmp.Or(fixDim[it.Category], it.Category)
		switch {
		case it.Service == "" && it.Entity.Kind != "" && it.Entity.Kind != fleet.KindService && it.Entity.Kind != fleet.KindTarget && it.Entity.Kind != fleet.KindRevision:
			pk = "ent:" + string(it.Entity.Kind) + ":" + strings.ReplaceAll(url.QueryEscape(it.Entity.Key), "+", "%20")
		case it.Category == "out-of-range":
			pk = "range:" + name
		}
		if !seen[pk] {
			seen[pk] = true
			rows = append(rows, pk)
		}
	}
	return rows, nil
}

// todoReview is the drafts the caller may publish, the installation ladder
// proposal the caller may confirm and, when a repository in scope has a
// contract and no CI run, the one CI step to add.
func todoReview(in Input, s Scope) ([]string, bool, error) {
	rows, known, err := drafts(true)(in, s)
	if !known {
		return nil, false, err
	}
	if viewOnlyCaller(in) {
		return nil, true, nil
	}
	if s.Service != "" { // one service's slice: the CI step is its repository's, on its own page
		return rows, true, nil
	}
	// the installation ladder proposal the caller may confirm is their own to-do (Confirm the new environment): listed
	// over everything or over the caller's own teams, never a team's slice of somebody else
	own := s.Object == "" && callersTeams(in.Live.Mine, s.Team)
	if in.Live.Ladder != nil && own {
		d, err := in.Live.Ladder()
		if err != nil {
			return nil, false, err
		}
		if d != "" {
			rows = append(rows, "ladder:"+d)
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
	if len(noCI) > 0 {
		rows = append(rows, "review:ci")
	}
	return rows, true, nil
}

// previewSoon is how long before its end a preview asks its requester to publish or discard it (seconds).
const previewSoon = 3600

// previewRows is each preview who asked for asks of them as of the snapshot, one row per preview environment:
// "preview:<environment> <ready> <seconds left> <service> <environment it previews from>" (a ready preview asks them to try
// it, then publish or discard it; one ending within the hour reminds them it ends). A preview neither ready nor ending
// soon asks nothing yet, and one whose state Pacto cannot read lists nothing.
func previewRows(q *fleet.Query, who string) []string {
	asOf := q.ProductMeta().AsOf
	seen := map[string]bool{}
	var rows []string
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
		rows = append(rows, fmt.Sprintf("preview:%s %t %d %s %s", e.Name, st.Ready, st.TTLLeft, e.Service, cmp.Or(st.From, e.From)))
	}
	return rows
}

// callersTeams reports whether team (owner keys, comma-separated; "" everything) names only the caller's own teams.
func callersTeams(mine []string, team string) bool {
	if team == "" {
		return true
	}
	for _, t := range strings.Split(team, ",") {
		if !slices.Contains(mine, strings.TrimSpace(t)) {
			return false
		}
	}
	return true
}

// todoAll is the sum of the parts: Decide, Fix and Review.
func todoAll(in Input, s Scope) ([]string, bool, error) {
	d, dk, err := todoDecide(in, s)
	if err != nil {
		return nil, false, err
	}
	f, err := todoFix(in.Q, s)
	if err != nil {
		return nil, false, err
	}
	r, rk, err := todoReview(in, s)
	if err != nil {
		return nil, false, err
	}
	return slices.Concat(d, f, r), dk && rk, nil
}

// viewOnlyCaller (R14-03, RC02): the caller changes nothing anywhere (MayOf's view-only rule: a person on no team on a
// shared dashboard), so no decision and no review waits for them, on any scope: their To do is the Fix their owners
// fix, the same rule the Home headline words ("You have view-only access, so nothing waits for you").
func viewOnlyCaller(in Input) bool {
	c := in.Live.Caller
	return c != nil && c.Mode == "shared" && !c.Agent && len(c.Teams) == 0 && len(in.Live.Mine) == 0
}

// own is f over the caller's own teams; unknown when the caller is not known. R14-03 (RC02): a known caller on no
// team (a view-only person) has nothing waiting for them: known and empty, never unknown and never a team's To do.
func own(f func(Input, Scope) ([]string, bool, error)) func(Input, Scope) ([]string, bool, error) {
	return func(in Input, _ Scope) ([]string, bool, error) {
		if in.Live == nil {
			return nil, false, nil
		}
		if len(in.Live.Mine) == 0 {
			return nil, in.Live.Caller != nil && in.Live.Caller.User != "", nil
		}
		return f(in, Scope{Team: strings.Join(in.Live.Mine, ",")})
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
// alone, so a surface with no Live reader answers it unknown.
func ReadsLive(key string) bool { return liveKeys[key] }

// registries is the registries the Audit log reads (read: only those every repository of which it read), by name.
func registries(read bool) func(Input, Scope) ([]string, bool, error) {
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
			if !read || state == "read" {
				rows = append(rows, name)
			}
		}
		slices.Sort(rows)
		return rows, true, nil
	}
}
