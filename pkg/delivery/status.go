package delivery

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"sync"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// Listing is how complete a list of delivery objects is: what could not be
// listed is left out and named.
type Listing struct {
	AsOf         string   `json:"asOf"`
	Completeness string   `json:"completeness" enum:"complete,partial"`
	Unreadable   []string `json:"unreadable,omitempty" doc:"What could not be listed, each naming its namespace and why, or * when the namespaces could not be known"`
	// Clusters and HiddenClusters are set only when the answer reads more
	// than one cluster.
	Clusters       []ClusterListing `json:"clusters,omitempty" doc:"How completely each cluster was read, when the answer reads more than one; absent for one cluster"`
	HiddenClusters int              `json:"hiddenClusters,omitempty" doc:"How many clusters the reader may not see, or that have no live channel: counted, never named"`
}

// ClusterListing is how completely one cluster of a multi-cluster answer was
// read. A namespace the reader may not list is counted in Hidden, never
// named.
type ClusterListing struct {
	ID           string   `json:"id" doc:"The cluster's kube-system namespace UID"`
	Name         string   `json:"name,omitempty" doc:"The cluster's display name"`
	Completeness string   `json:"completeness" enum:"complete,partial"`
	AsOf         string   `json:"asOf,omitempty" doc:"When the cluster's objects were read or recorded"`
	Unreadable   []string `json:"unreadable,omitempty" doc:"What could not be read in namespaces the reader may list, each with why"`
	Hidden       int      `json:"hidden,omitempty" doc:"How many namespaces the reader may not list there: counted, never named"`
	Why          string   `json:"why,omitempty" doc:"Why nothing of the cluster was read, when nothing was"`
}

// StatusQuery asks where each Stage of one service stands: in Namespace, or
// in every namespace the caller can list for "". Why also plans the promote
// of each candidate (Progress).
type StatusQuery struct {
	Namespace, Service, Domain string
	Why                        bool
}

// ServiceStatus is every Stage of one service the caller can see, in
// promotion order, from each Stage's spec.candidates.
type ServiceStatus struct {
	Listing
	Service string     `json:"service"`
	Domain  string     `json:"domain,omitempty"`
	Note    string     `json:"note"`
	Stages  []StageRow `json:"stages"`
}

// StageRow is one Stage: one service in one environment, as every surface
// shows it (the dashboard, pacto delivery status and MCP).
type StageRow struct {
	Cluster          string   `json:"cluster,omitempty" doc:"The cluster the Stage was read from, when the answer reads several; empty for the reader's own cluster"`
	Namespace        string   `json:"namespace"`
	Stage            string   `json:"stage"`
	Service          string   `json:"service"`
	Domain           string   `json:"domain,omitempty" doc:"The registry domain the Stage names for its service; empty when it names none"`
	Environment      string   `json:"environment"`
	Pointer          string   `json:"pointer,omitempty" doc:"The digest the environment runs"`
	Version          string   `json:"version,omitempty" doc:"The version its contract declares, when the artifact could be read"`
	Verified         bool     `json:"verified" doc:"The running digest passed its verify gates here"`
	Failed           bool     `json:"failed" doc:"The running digest failed here"`
	Frozen           bool     `json:"frozen"`
	FrozenReason     string   `json:"frozenReason,omitempty"`
	AutoHold         bool     `json:"autoHold"`
	Held             int      `json:"held" doc:"Operations on this Stage waiting for a person"`
	Candidate        string   `json:"candidate,omitempty" doc:"The newest eligible candidate"`
	CandidateVersion string   `json:"candidateVersion,omitempty" doc:"The version the candidate's contract declares, when the artifact could be read"`
	Ready            string   `json:"ready,omitempty" doc:"The Ready condition: True, or False with the reason the Stage cannot promote"`
	ReadyMessage     string   `json:"readyMessage,omitempty" doc:"Why the Stage cannot promote, in words, when Ready is not True"`
	Actions          []string `json:"actions" doc:"What the caller's class may ask for here: promote, unfreeze"`
	Level            string   `json:"level,omitempty" doc:"observe, advise, auto-nonbreaking or autonomous; empty when the Stage does not report one"`
	Takes            string   `json:"takes" enum:"own,nonbreaking,person,gitops" doc:"How the Stage takes a newly published version (delivery.Takes): own, the promoter moves every change whose gates pass; nonbreaking, only a change that breaks no consumer, a person approves any other; person, a person approves each one; gitops, GitOps delivers and Pacto only plans"`

	State       string        `json:"state" enum:"paused,failed,frozen,autohold,waiting,empty,unverified,verified,unknown" doc:"The one state the Stage is counted in, as the board's state filter and counts.byEnvironment count it. paused comes first: the promoter is down or degraded, so every other field may be stale. unknown appears only on status rows whose operations could not be read; the board never emits it"`
	Holding     bool          `json:"holding" doc:"The state holds what comes next into the Stage (paused, failed, frozen, on auto-hold or waiting for a person): drawn as needing attention"`
	Tone        string        `json:"tone" enum:"ok,attention,unknown" doc:"How the Stage is drawn (StateTone): unknown when its state is unknown, attention when its state holds what comes next, else ok"`
	Paused      *Paused       `json:"paused,omitempty" doc:"Why the promoter is down or degraded for the Stage and as of when: its heartbeat is stale, missing or unreadable, or it reported DeliveryPaused (it runs but cannot see the registry or a watch, so it may act on stale state). A pause is a report: no write path reads it"`
	ContractRef string        `json:"contractRef,omitempty" doc:"The digest-pinned contract the running artifact names (delivery.pacto.trianalab.io/contract), when its artifact could be read"`
	ReadyFix    string        `json:"readyFix,omitempty" doc:"What to change so the Stage can promote, when Ready is False with a known reason"`
	Watched     *Watch        `json:"watched,omitempty" doc:"Whether the newest re-check of the running version passed: the Watched condition when lastCheck is about the running digest and the operation that shipped it, else Unknown with reason NotRechecked"`
	LastCheck   *CheckSummary `json:"lastCheck,omitempty" doc:"The newest re-check of the running version after it shipped (status.lastCheck)"`
	HeldUnknown bool          `json:"heldUnknown,omitempty" doc:"The Stage's operations could not be read, so held is not known"`
	Offers      []Offer       `json:"offers" doc:"Each action with whether the caller may ask for it here and why. Freeze and undo are offered only when the request names a service. Offers only describe: proposing goes through this surface's propose path, when it has one, with the caller's own identity, and admission decides"`
	Upstream    *Upstream     `json:"upstream,omitempty" doc:"Where the Stage's candidates come from, as its spec declares; on board rows and status rows"`
	Progress    *Progress     `json:"progress,omitempty" doc:"Why the Stage can or cannot move to its newest candidate; set by pacto delivery status --why and pacto_delivery_status why"`

	SourceRevision string `json:"sourceRevision,omitempty" doc:"The source revision pacto publish stamped on the running artifact (org.opencontainers.image.revision). An annotation, not signed"`

	Applier *ApplierStatus `json:"applier,omitempty" doc:"Who manages the workloads the Stage delivers, as the promoter observed it against spec.applyRef (status.applier); absent when the promoter has not reported it"`
	// ApplierOverlap is each pair of applier sources the installation reads
	// that both claim the Stage's namespace.
	ApplierOverlap []refusal.Refusal `json:"applierOverlap,omitempty" doc:"Each pair of applier data sources (Flux, Argo CD) that both claim the Stage's namespace: two writers race on what it runs"`

	UnplannedChange *UnplannedChange `json:"unplannedChange,omitempty" doc:"The newest change without a plan: a live edit of the Stage's workload no operation or promotion made (status.unplannedChange). A finding: it blocks nothing, and its record is in the Audit log"`

	ErrorBudget *ErrorBudget `json:"errorBudget,omitempty" doc:"The error budget the promoter last read (status.errorBudget)"`

	RunStatus RunStatus `json:"runStatus" doc:"The running version's resolved status here: delivered and observed, each from its own fact, and the one sentence every surface says"`
}

// The parts of a resolved status: a fact Pacto read as so (ok), read as not
// so (problem), or did not read (unknown, never "no").
const (
	StatusOK      = "ok"
	StatusProblem = "problem"
	StatusUnknown = "unknown"
)

// RunStatus is a Stage's running version's resolved status in its
// environment (unified audit RC06): delivered is the Stage's own pointer (the
// promoter applied it), observed is its verify gates passing on that digest (a
// target reports it). Neither is inferred from the other, and only the
// promoter's and the providers' reports advance them, never a write a surface
// sends. Said is the one sentence every surface (dashboard, CLI, MCP) says.
type RunStatus struct {
	Delivered string `json:"delivered" enum:"ok,problem,unknown"`
	Observed  string `json:"observed" enum:"ok,problem,unknown"`
	Said      string `json:"said"`
}

// runStatusOf is row's resolved status.
func runStatusOf(row StageRow) RunStatus {
	s := RunStatus{Delivered: StatusUnknown, Observed: StatusUnknown}
	switch {
	case row.Pointer == "":
		s.Delivered = StatusProblem
	case row.Version != "":
		s.Delivered = StatusOK
		if row.Verified {
			s.Observed = StatusOK
		}
	}
	what := cmp.Or(row.Version, "a version Pacto cannot name")
	switch {
	case s.Observed == StatusOK:
		s.Said = what + " runs in " + row.Environment
	case s.Delivered == StatusOK:
		s.Said = what + " is delivered to " + row.Environment + ", and no target reports it yet"
	case s.Delivered == StatusProblem:
		s.Said = "nothing is delivered to " + row.Environment + " yet"
	default:
		s.Said = "whether " + what + " is delivered to " + row.Environment + " is unknown"
	}
	return s
}

// Watch is the Watched condition as a row shows it.
type Watch struct {
	Status  string `json:"status" enum:"True,False,Unknown"`
	Reason  string `json:"reason,omitempty" doc:"Rechecked, RecheckFailed or RecheckUnknown from the Watched condition, or NotRechecked when the running version has not been re-checked since it shipped"`
	Message string `json:"message,omitempty"`
	Since   string `json:"since,omitempty" doc:"When the condition last changed (RFC 3339)"`
}

// CheckSummary is the newest re-check of a Stage's running version.
type CheckSummary struct {
	Digest   string    `json:"digest"`
	At       string    `json:"at" doc:"When the gates ran (RFC 3339)"`
	Result   Result    `json:"result" enum:"Pass,Fail,Unknown" doc:"The worst verdict"`
	Current  bool      `json:"current" doc:"The check is about the digest the Stage runs now and the operation that shipped it"`
	Verdicts []Verdict `json:"verdicts"`
}

// Offer is one action a caller may or may not ask for on a Stage, and why.
type Offer struct {
	Action    string `json:"action" enum:"promote,unfreeze,freeze,undo"`
	Available bool   `json:"available"`
	Reason    string `json:"reason" doc:"Why it is offered, or why not"`
	To        string `json:"to,omitempty" doc:"promote: the candidate digest; undo: the digest it goes back to"`
	Operation string `json:"operation,omitempty" doc:"undo: the operation it undoes; open GET /api/delivery/undo or pacto delivery undo for the plan, which says rollback, promote back or nothing"`
}

// Described is what an artifact digest carries: its contract's version and
// owner team, the contract it names, the source revision pacto publish
// stamped on it (an annotation, not signed), and Err when it could not be
// read. Service, BusinessDomain and OwnerKey are the contract's service.name,
// service.domain and owner key; all three are empty when it was not read.
type Described struct {
	Version, Team, Contract, Source, Err, Service, BusinessDomain, OwnerKey string
	// Repository is the repository the artifact was read from.
	Repository string
	// NoContract: the artifact was read and names no digest-pinned contract.
	NoContract bool
}

// DescribedOf is what r carries, with version the version to show for it.
func DescribedOf(r Revision, version string) Described {
	d := Described{Version: version, Contract: r.ContractRef, Source: r.SourceRevision, Err: r.Err, NoContract: r.NoContract, Repository: r.Repository}
	if r.Bundle != nil && r.Bundle.Contract != nil {
		s := r.Bundle.Contract.Service
		d.Service, d.BusinessDomain, d.Team, d.OwnerKey = s.Name, s.Domain, s.Owner.DisplayString(), s.Owner.KeyString()
	}
	return d
}

// RowInput is what RowOf reads beside the Stage: its held operations (or
// that they could not be read), the caller, what each digest carries, and
// whether the request names a service (freeze is offered only then).
type RowInput struct {
	Held        int
	HeldUnknown bool
	// Paused is why the promoter is down or degraded for the Stage
	// (RowPaused), nil while it runs normally.
	Paused      *Paused
	Caller      Caller
	Read        map[string]Described
	WithService bool
}

// Paused is why the promoter is down or degraded for a Stage: Reason is one of the
// Paused* reasons, AsOf when the reader last saw the promoter or when the
// condition changed (RFC 3339; empty when it was never seen).
type Paused struct {
	Reason  string `json:"reason" enum:"RegistryUnreachable,WatchFailed,PromoterNotSeen,PromoterUnknown"`
	Message string `json:"message"`
	AsOf    string `json:"asOf,omitempty" doc:"When the promoter last renewed its heartbeat, or when it reported the pause (RFC 3339)"`
}

// RowOf is one Stage as every surface shows it. It only describes: nothing
// it offers is asked for here.
func RowOf(st StageObject, in RowInput) StageRow {
	ss := st.Status
	row := StageRow{Cluster: st.Metadata.Cluster, Namespace: st.Metadata.Namespace, Stage: st.Metadata.Name, Service: st.Spec.Service.Name, Domain: st.Spec.Service.Domain,
		Environment: st.Spec.Environment, Pointer: ss.Pointer, Verified: slices.Contains(ss.Verified, ss.Pointer),
		Failed: slices.Contains(ss.FailedDigests, ss.Pointer), Frozen: ss.Frozen, FrozenReason: ss.FrozenReason, AutoHold: ss.AutoHold,
		Held: in.Held, HeldUnknown: in.HeldUnknown, Candidate: ss.Candidate, Level: string(ss.Level), Takes: Takes(st.Spec, ss), Actions: []string{},
		State: StageState(st, in.Held, in.HeldUnknown, in.Paused != nil), Paused: in.Paused, Applier: ss.Applier, UnplannedChange: ss.UnplannedChange,
		ErrorBudget: ss.ErrorBudget}
	row.Holding, row.Tone = StateHolds(row.State), StateTone(row.State)
	if ss.Pointer != "" {
		run := in.Read[ss.Pointer]
		row.Version, row.ContractRef, row.SourceRevision = run.Version, run.Contract, run.Source
	}
	if ss.Candidate != "" {
		row.CandidateVersion = in.Read[ss.Candidate].Version
	}
	if c := readyOf(ss); c != nil {
		row.Ready = strings.TrimSuffix(c.Status+": "+c.Reason, ": ")
		if c.Status != "True" {
			row.ReadyMessage = c.Message
		}
		if c.Status == "False" {
			row.ReadyFix = ReadyFix(c.Reason)
		}
	}
	row.RunStatus = runStatusOf(row)
	row.LastCheck = checkOf(ss)
	row.Watched = watchOf(ss, row.LastCheck)
	row.Offers = offersOf(st, in, &row)
	for _, o := range row.Offers {
		if o.Available && (o.Action == "promote" || o.Action == "unfreeze") {
			row.Actions = append(row.Actions, o.Action)
		}
	}
	return row
}

// checkOf is the Stage's newest re-check, nil when there is none.
func checkOf(ss StageStatus) *CheckSummary {
	lc := ss.LastCheck
	if lc == nil {
		return nil
	}
	return &CheckSummary{Digest: lc.Digest, At: lc.At, Result: Worst(lc.Verdicts), Verdicts: append([]Verdict{}, lc.Verdicts...),
		Current: lc.Digest == ss.Pointer && lc.Operation == ss.LastOp}
}

// watchOf reads the Watched condition only while lastCheck is about the
// running version: the promoter writes both on a re-check and never resets
// them on a promote, so after one the condition still speaks of the previous
// digest.
func watchOf(ss StageStatus, lc *CheckSummary) *Watch {
	if ss.Pointer == "" {
		return nil
	}
	if i := slices.IndexFunc(ss.Conditions, func(c Condition) bool { return c.Type == ConditionWatched }); i >= 0 && lc != nil && lc.Current {
		c := ss.Conditions[i]
		return &Watch{Status: c.Status, Reason: c.Reason, Message: c.Message, Since: c.LastTransitionTime}
	}
	return &Watch{Status: "Unknown", Reason: "NotRechecked", Message: "the running version has not been re-checked since it shipped"}
}

// offersOf is promote, then unfreeze while frozen or on auto-hold, then with
// a service freeze while a version runs unfrozen. With the identity policy
// unread every offer is unavailable: the caller's class may be wrong.
func offersOf(st StageObject, in RowInput, row *StageRow) []Offer {
	ss := st.Status
	offers := []Offer{promoteOffer(st, in.Caller.Class, row)}
	if ss.Frozen || ss.AutoHold {
		offers = append(offers, unfreezeOffer(in.Caller, in.Read[ss.Pointer]))
	}
	if in.WithService && !ss.Frozen && ss.Pointer != "" {
		offers = append(offers, freezeOffer(in.Caller.Class, ss.Pointer, row.Version))
	}
	if in.Caller.PolicyErr != "" {
		for i := range offers {
			offers[i].Available, offers[i].Reason = false, policyReason(in.Caller.PolicyErr)
		}
	}
	return offers
}

// policyReason is why nothing is offered while the identity policy is unread.
func policyReason(err string) string {
	return "Pacto could not read the delivery identity policy (" + err + "), so it cannot tell what you may ask for; admission decides when you propose"
}

func promoteOffer(st StageObject, class ActorClass, row *StageRow) Offer {
	ss := st.Status
	o := Offer{Action: "promote", To: ss.Candidate}
	ready := readyOf(ss)
	notReady := ready != nil && ready.Status == "False"
	if o.Reason = promoteRefusal(st, class, row, ready, notReady); o.Reason != "" {
		return o
	}
	o.Available, o.Reason = true, "promotes "+cmp.Or(row.CandidateVersion, short(ss.Candidate))
	if ss.Frozen {
		o.Reason += "; the Stage is frozen, so the promote waits until a person unfreezes it"
	}
	if notReady {
		o.Reason += "; the Stage is not ready (" + ready.Reason + ")"
		if row.ReadyFix == "" && ready.Message != "" {
			o.Reason += ": " + ready.Message
		}
	}
	return o
}

// promoteRefusal is why no promote is offered; "" when one is.
func promoteRefusal(st StageObject, class ActorClass, row *StageRow, ready *Condition, notReady bool) string {
	ss := st.Status
	switch {
	case CurrentLevel(st.Spec, ss) == LevelObserve:
		return "the Stage observes: GitOps owns the applyRef; propose an autonomy change to advise first"
	case StatusStale(st) && ss.Candidate != ss.Pointer:
		return "the promoter has not read the Stage's current spec yet, so its candidate may be out of date"
	// The row's ReadyFix sits beside the offer on every surface, so a reason
	// names the Ready reason and never repeats its fix.
	case notReady && ready.Reason == ReadyReasonUnguarded:
		return "the promoter admits no operation until the delivery admission policies are installed"
	case ss.Candidate == "" && row.ReadyFix != "":
		return "no eligible candidate while the Stage is not ready (" + ready.Reason + ")"
	case ss.Candidate == "":
		return "no eligible candidate: the candidate source offers nothing newer that has not failed here"
	case ss.Candidate == ss.Pointer:
		return "the Stage runs its newest candidate"
	case !MayRaise(TypePromote, class, false):
		return ClassPhrase(class) + " may not raise a promote"
	}
	return ""
}

// unfreezeOffer mirrors the promoter's team rule for an unfreeze
// (unfreezeRefusal); NarrowUnfreeze adds its update rights, so no surface
// offers one it would refuse.
func unfreezeOffer(caller Caller, running Described) Offer {
	o := Offer{Action: "unfreeze"}
	switch {
	case !MayRaise(TypeUnfreeze, caller.Class, false):
		o.Reason = ClassPhrase(caller.Class) + " may not raise an unfreeze"
	case mayUnfreeze(caller, running.Team):
		o.Available, o.Reason = true, "unfreezes the Stage"
	case running.Team != "":
		o.Reason = "only a person of team " + running.Team + " may unfreeze it; that team or break-glass can"
	default:
		why := ""
		if running.Err != "" {
			why = " (" + running.Err + ")"
		}
		o.Reason = "the running contract declares no team or cannot be read" + why + ", and only an owner team may unfreeze it; break-glass can"
	}
	return o
}

func freezeOffer(class ActorClass, pointer, version string) Offer {
	if !MayRaise(TypeFreeze, class, false) {
		return Offer{Action: "freeze", Reason: ClassPhrase(class) + " may not raise a freeze"}
	}
	return Offer{Action: "freeze", Available: true, Reason: "freezes the Stage on " + cmp.Or(version, short(pointer))}
}

// mayUnfreeze is the promoter's team rule for an unfreeze (the update
// rights it also needs are NarrowUnfreeze's): a person
// unfreezes only a Stage whose running contract names their team
// (Policy.InTeams); with no team named or readable, anyone, or nobody with
// RequireOwnerTeam. Every other class the type lets raise one may.
func mayUnfreeze(caller Caller, team string) bool {
	if caller.Class != ClassHuman {
		return true
	}
	var teams []string
	if team != "" {
		teams = []string{team}
	}
	return caller.Policy.InTeams(caller.Groups, teams)
}

// ClassPhrase names a class in a sentence, with its article ("an agent").
func ClassPhrase(c ActorClass) string {
	switch c {
	case ClassHuman:
		return "a person"
	case ClassAgent:
		return "an agent"
	case ClassBreakGlass:
		return "a break-glass caller"
	case ClassController:
		return "a controller"
	}
	return "a " + string(c) + " caller"
}

// StageState is the one state st is counted in: paused first, because every
// other field may be stale while the promoter is down or degraded, then failed,
// frozen, autohold, then unknown when its operations could not be read, then
// waiting (held operations), empty, unverified or verified.
// StateHolds says whether a Stage in state holds what comes next into it
// (paused, failed, frozen, on auto-hold or waiting for a person): the one rule
// the board row's holding, a step's held and every drawing read.
// StateTone is how a Stage in state is drawn: unknown when Pacto could not
// read its state, attention when the state holds what comes next, else ok.
// Every drawing of a Stage, an environment and a station reads it.
func StateTone(state string) string {
	switch {
	case state == "unknown":
		return "unknown"
	case StateHolds(state):
		return "attention"
	}
	return "ok"
}

func StateHolds(state string) bool {
	switch state {
	case "paused", "failed", "frozen", "autohold", "waiting":
		return true
	}
	return false
}

func StageState(st StageObject, held int, heldUnknown, paused bool) string {
	ss := st.Status
	switch {
	case paused:
		return "paused"
	case slices.Contains(ss.FailedDigests, ss.Pointer):
		return "failed"
	case ss.Frozen:
		return "frozen"
	case ss.AutoHold:
		return "autohold"
	case heldUnknown:
		return "unknown"
	case held > 0:
		return "waiting"
	case ss.Pointer == "":
		return "empty"
	case !slices.Contains(ss.Verified, ss.Pointer):
		return "unverified"
	}
	return "verified"
}

// StageStateWord is a state of StageState as a person reads it, the words
// the dashboard's ENV_STATES use.
func StageStateWord(state string) string {
	switch state {
	case "paused":
		return "paused: the promoter is down or degraded, so this may be stale"
	case "autohold":
		return "on auto-hold"
	case "waiting":
		return "waiting for a person"
	case "empty":
		return "running nothing yet"
	case "unverified":
		return "not verified"
	case "unknown":
		return "not known: its operations could not be read"
	}
	return state
}

// StagesByName indexes Stages by namespace/name.
func StagesByName(stages []StageObject) map[string]*StageObject {
	out := map[string]*StageObject{}
	for i := range stages {
		out[StageKey(stages[i].Metadata, stages[i].Metadata.Name)] = &stages[i]
	}
	return out
}

// DescribeParallel is how many reads run at once (DescribeAll, NarrowOffers
// and the dashboard's listings and history reads): a read goes to a registry
// or the apiserver, so a page of fifty one after another took fifty round
// trips.
const DescribeParallel = 8

// DescribeAll describes n digests, DescribeParallel at once; at(i) names the
// Stage to read the i-th from and its digest. out[i] answers at(i).
func DescribeAll(ctx context.Context, n int, at func(int) (*StageObject, string), describe func(context.Context, *StageObject, string) Revision) []Revision {
	out := make([]Revision, n)
	sem := make(chan struct{}, DescribeParallel)
	var wg sync.WaitGroup
	for i := range n {
		sem <- struct{}{}
		wg.Go(func() {
			defer func() { <-sem }()
			st, d := at(i)
			out[i] = describe(ctx, st, d)
		})
	}
	wg.Wait()
	return out
}

// UndoOffer is whether caller may undo the change e on the Stage st. It
// mirrors UndoOf and applies the rollback-only admission rules only to the
// change the Stage runs. It never says rollback: GET /api/delivery/undo or
// pacto delivery undo decides between a rollback and a promote back.
func UndoOffer(st StageObject, e HistoryEntry, caller Caller) Offer {
	status := st.Status
	o := Offer{Action: "undo", Operation: e.Operation}
	if e.Pointer != nil {
		o.To = e.Pointer.Before
	}
	switch {
	case caller.PolicyErr != "":
		o.Reason = policyReason(caller.PolicyErr)
	case e.Pointer == nil || e.Pointer.After == "":
		o.Reason = "it moved nothing, so there is nothing to undo"
	case status.Pointer == e.Pointer.After && (e.OperationUID == "" || status.LastOp == e.OperationUID):
		o.Available, o.Reason = undoRunning(status, e, caller.Class)
	default:
		o.Available, o.Reason = undoMovedOn(st, e.Pointer.Before, caller.Class)
	}
	return o
}

// undoRunning is the undo of the change the Stage runs, a rollback while its
// Operation is in the cluster. The offer cannot see whether it is, so the two
// rollback-only refusals say what happens when it is gone and stay refusals.
func undoRunning(status StageStatus, e HistoryEntry, class ActorClass) (bool, string) {
	before := e.Pointer.Before
	const gone = "; if its Operation is gone from the cluster, undo is a promote back: open undo for the plan"
	switch {
	case !MayRaise(TypeRollback, class, false):
		return false, ClassPhrase(class) + " may not raise a rollback; break-glass moves the pointer with an override: pacto delivery propose --type override" + gone
	case !mayUndo(e.Type, class):
		return false, "only a person or break-glass undoes a rollback or an override; propose a promote to " + short(before) + " instead" + gone
	case before == "":
		return false, undoFirstVersion
	case slices.Contains(status.FailedDigests, before):
		return false, undoFailed
	}
	why := "undoes " + e.Operation + ": back to " + short(before)
	if status.Frozen && class == ClassAgent {
		why += "; an agent rollback on a frozen Stage needs a Fail verdict as its cause"
	}
	return true, why
}

// undoMovedOn is the undo of a change the Stage no longer runs: a promote
// back to the version it replaced, through every gate.
func undoMovedOn(st StageObject, before string, class ActorClass) (bool, string) {
	status := st.Status
	switch {
	case before == "":
		return false, undoFirstVersion
	case status.Pointer == before:
		return false, "the Stage already runs " + short(before) + ", the version it replaced"
	case slices.Contains(status.FailedDigests, before):
		return false, undoFailed
	case CurrentLevel(st.Spec, status) == LevelObserve:
		return false, "the Stage observes: GitOps owns the applyRef, so going back is a promote it refuses; propose an autonomy change to advise first"
	case !MayRaise(TypePromote, class, false):
		return false, ClassPhrase(class) + " may not raise the promote back"
	}
	return true, "the Stage changed since; going back to " + short(before) + " is a promote, and every gate runs"
}

const (
	undoFirstVersion = "it brought the Stage its first version; there is no earlier version to go back to"
	undoFailed       = "the version it replaced failed here, and Pacto never goes back to a failed version"
)

// UndoOfferFor is the undo offer of the change the Stage st runs, from its blame
// (b, or err when its history could not be read, as the caller may read it:
// refusal.CauseErr); nil when there is no blame to read.
func UndoOfferFor(st StageObject, b *Blame, err error, caller Caller) *Offer {
	o := &Offer{Action: "undo"}
	switch {
	case err != nil:
		o.Reason = "could not read its history: " + err.Error()
	case b == nil:
		return nil
	case st.Status.Pointer == "":
		o.Reason = "the Stage runs nothing yet"
	case b.Change == nil:
		o.Reason = b.Note
	default:
		*o = UndoOffer(st, *b.Change, caller)
	}
	return o
}

// CanCreate answers whether the caller may create Operations in a namespace.
type CanCreate func(ctx context.Context, ns string) (bool, error)

// CreateOperations is the review NarrowOffers asks: can(ctx, "create",
// "operations", ns), over an access check that takes a verb and a resource.
func CreateOperations(can func(ctx context.Context, verb, resource, ns string) (bool, error)) CanCreate {
	return func(ctx context.Context, ns string) (bool, error) { return can(ctx, "create", "operations", ns) }
}

// NarrowUnfreeze makes an available unfreeze offer unavailable for a person
// who may not update the Stage's workload, or when nobody could ask: the
// promoter refuses a person's unfreeze then (unfreezeRefusal). Every other
// class is untouched.
func NarrowUnfreeze(ctx context.Context, rows []*StageRow, class ActorClass, access StageAccess) {
	if class != ClassHuman {
		return
	}
	for _, r := range rows {
		i := slices.IndexFunc(r.Offers, func(o Offer) bool { return o.Action == "unfreeze" && o.Available })
		if i < 0 {
			continue
		}
		if why := unfreezeAccessWhy(access(ctx, r.Namespace, r.Stage)); why != "" {
			r.Offers[i].Available, r.Offers[i].Reason = false, why
			r.Actions = slices.DeleteFunc(r.Actions, func(a string) bool { return a == "unfreeze" })
		}
	}
}

// unfreezeAccessWhy is why a person may not unfreeze for want of update
// rights, or "".
func unfreezeAccessWhy(a WorkloadAccess) string {
	switch {
	case a.Unverified != "":
		return "Pacto could not check whether you may " + a.Phrase() + " (" + a.Unverified + "), and only someone who may unfreezes it"
	case !a.Allowed:
		return "you cannot " + a.Phrase() + ", and only someone who may unfreezes it; break-glass can"
	}
	return ""
}

// NarrowOffers asks, once per namespace with something available and
// DescribeParallel at once, whether the caller's RBAC lets them create an
// Operation there. Where it does not, or the review fails, every available
// offer becomes unavailable with the reason and actions is emptied: a review
// that fails never means yes.
func NarrowOffers(ctx context.Context, rows []*StageRow, can CanCreate) {
	offers := func(r *StageRow) bool {
		return slices.ContainsFunc(r.Offers, func(o Offer) bool { return o.Available })
	}
	var asked []string
	for _, r := range rows {
		if offers(r) && !slices.Contains(asked, r.Namespace) {
			asked = append(asked, r.Namespace)
		}
	}
	refused := make([]string, len(asked))
	sem := make(chan struct{}, DescribeParallel)
	var wg sync.WaitGroup
	for i, ns := range asked {
		sem <- struct{}{}
		wg.Go(func() {
			defer func() { <-sem }()
			switch ok, err := can(ctx, ns); {
			case err != nil:
				refused[i] = "Pacto could not ask the apiserver whether you may create Operations in " + ns + " (" + refusal.Cause(ctx, err) + "), so nothing is offered"
			case !ok:
				refused[i] = "your Kubernetes RBAC does not let you create Operations in " + ns
			}
		})
	}
	wg.Wait()
	for _, r := range rows {
		i := slices.Index(asked, r.Namespace)
		if i < 0 || refused[i] == "" {
			continue
		}
		r.Actions = []string{}
		for j := range r.Offers {
			if r.Offers[j].Available {
				r.Offers[j].Available, r.Offers[j].Reason = false, refused[i]
			}
		}
	}
}
