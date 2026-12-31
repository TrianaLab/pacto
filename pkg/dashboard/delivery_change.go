package dashboard

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/auditlog"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// ── one change: its view and the actions offered on it ─────────────────

type operationInput struct {
	Namespace string `path:"namespace"`
	Name      string `path:"name"`
	Cluster   string `query:"cluster" doc:"The cluster of the operation, as a multi-cluster answer names it; empty for the dashboard's own. A change in another cluster is only read: cancelling it is refused with RemoteClusterReadOnly"`
}

type operationOutput struct {
	Body struct {
		Explanation *delivery.Explanation     `json:"explanation"`
		Operation   *delivery.OperationObject `json:"operation"`
		Actions     []string                  `json:"actions" doc:"What the caller may ask for: approve, reject, accept-unknown, cancel, rollback"`
		// DecisionRefusal says why a held change offers the caller no decision.
		DecisionRefusal string `json:"decisionRefusal,omitempty" doc:"On a held change that offers the caller no decision, why: the code the promoter would refuse it with (CannotUpdateWorkload, ApproverUnverified, NotYourTeam, OwnChange and so on), FreshLoginRequired when the cluster reports no login time, NoApprovalRights when the caller may not create Approvals, PolicyUnknown when the published identity policy could not be read, or DecisionsNotServed when this session may not decide; absent when a decision is offered or the change is not held"`
		Level           string `json:"level,omitempty" doc:"The Stage's level now: observe, advise, auto-nonbreaking or autonomous"`
		// DecisionFreshness is how old a login may be to decide on this
		// change, in seconds; zero or absent when the Stage asks no fresh login.
		DecisionFreshness int                     `json:"decisionFreshness,omitempty" doc:"How old a login may be to decide, in seconds (delivery.DecisionFreshnessFor the Stage's status.authFreshness); absent when any signed-in session decides"`
		UndoneBy          *delivery.HistoryEntry  `json:"undoneBy,omitempty" doc:"The rollback that undid this change, read from its Stage's history"`
		Upstream          *delivery.Upstream      `json:"upstream,omitempty" doc:"Where the Stage's candidates come from, from its spec; absent when the Stage could not be read"`
		Environment       string                  `json:"environment,omitempty" doc:"The environment the Stage delivers to (its spec.environment); absent when the Stage could not be read"`
		Hold              *StepHold               `json:"hold,omitempty" doc:"On a held change, what holds its step apart from its gates (paused or frozen); while it holds, no decision is offered"`
		Warnings          []DecisionWarning       `json:"warnings,omitempty" maxItems:"8" doc:"What a person reads first on this change, whatever its gates say (decisionWarnings): an advisory on the open vulnerabilities of the version it moves to, or that Pacto cannot tell them. No gate reads it"`
		SignAs            string                  `json:"signAs,omitempty" doc:"While a decision is offered, who it is signed as and how (signedAs): the recorder signs it into the registry, else an Approval in the cluster; absent otherwise"`
		Accepts           []delivery.UnknownCheck `json:"accepts,omitempty" maxItems:"64" doc:"While a decision is offered, every Unknown an approve or accept-unknown must name, by gate and check (decisionAccepts: the plan's floor unknowns, then the one a warning asks): exactly what the decide body's accepts sends and the signed record names. The step gates that serve accept stand for some of them; the confirm step lists the rest as their own rows"`
		Base              *ChangeBase             `json:"base,omitempty" doc:"What a promote is compared with (changeBase): the version it replaces as its plan names it, else the one Pacto reads running in its environment, else the last one the Audit log records promoted there; absent when it moves no version or Pacto knows none"`
		Labels
	}
}

func (s *Server) deliveryOperation(ctx context.Context, in *operationInput) (*operationOutput, error) {
	if err := s.inScope(in.Namespace); err != nil {
		return nil, err
	}
	api, err := s.deliveryAt(ctx, in.Cluster)
	if err != nil {
		return nil, err
	}
	e, err := api.Explain(ctx, in.Namespace, in.Name)
	if err != nil {
		return nil, err
	}
	op, err := api.Get(ctx, in.Namespace, in.Name)
	if err != nil {
		return nil, err
	}
	caller, err := api.WhoAmI(ctx)
	if err != nil {
		return nil, err
	}
	out := &operationOutput{}
	out.Body.Explanation, out.Body.Operation = e, op
	published := ""
	var listed []delivery.StageObject
	stage, err := api.Stage(ctx, in.Namespace, op.Spec.Stage)
	if err == nil {
		listed = append([]delivery.StageObject{*stage}, delivery.RampStages(ctx, op.Spec, api.Stage)...)
		out.Body.Level, published = ladderOf(*stage).Level, stage.Status.AuthFreshness
		out.Body.Upstream, out.Body.Environment = upstreamOf(ctx, api, stage, s.opts.DeliveryNamespace), stage.Spec.Environment
	} else {
		stage = nil
	}
	out.Body.DecisionFreshness = int(delivery.DecisionFreshnessFor(published).Seconds())
	out.Body.Actions, out.Body.DecisionRefusal = s.actions(ctx, api, op, e.Stage, caller, published, delivery.AccessMemo(listed, api.WorkloadAccess))
	if op.Status.Phase == delivery.PhaseHeld { // lane ax R10-03: a paused or frozen step offers no decision (delivery_step.go)
		out.Body.Hold = operationHold(ctx, api, stage)
		out.Body.Actions, out.Body.DecisionRefusal = heldActions(out.Body.Actions, out.Body.DecisionRefusal, out.Body.Hold)
	}
	if st := op.Status; st.Phase == delivery.PhaseConcluded && st.Pointer.After != "" {
		// ponytail: one history read per concluded change shown; the live
		// host's record stream read is what it costs.
		if h, err := api.History(ctx, in.Namespace, op.Spec.Stage, stage); err == nil {
			out.Body.UndoneBy = undoneBy(h.Entries, in.Name, st.Pointer.After, st.Times.Finished)
		}
	}
	out.Body.Labels = s.stageLabels(ctx, api, in.Namespace, op.Spec.Stage, op.Spec.Params.From, op.Spec.Params.To,
		op.Status.Pointer.Before, op.Status.Pointer.After, e.Stage.Pointer)
	people := []string{op.Spec.Actor.User}
	if op.Spec.OnBehalfOf != nil {
		people = append(people, op.Spec.OnBehalfOf.User)
	}
	for _, a := range op.Status.Approvals {
		people = append(people, a.By)
	}
	out.Body.People = s.named(people...)
	out.Body.Warnings = s.operationWarnings(ctx, op, out.Body.Labels)
	if slices.ContainsFunc(out.Body.Actions, offersDecision) {
		out.Body.SignAs = signedAs(cmp.Or(s.named(caller.User)[caller.User], caller.User), op)
		out.Body.Accepts = decisionAccepts(op, out.Body.Warnings)
	}
	out.Body.Base = s.changeBase(ctx, op, out.Body.Labels, out.Body.Environment)
	return out, nil
}

// operationWarnings are the warnings a decision on op serves (decisionWarnings), with labels naming its versions.
func (s *Server) operationWarnings(ctx context.Context, op *delivery.OperationObject, labels Labels) []DecisionWarning {
	to := op.Spec.Params.To
	if to == "" {
		return nil
	}
	gated := op.Status.Plan != nil && slices.ContainsFunc(op.Status.Plan.Verdicts, func(v delivery.Verdict) bool { return delivery.GateTypeOf(v) == delivery.StepGateVuln })
	return decisionWarnings(cmp.Or(labels.Versions[to], "this version"), s.revisionOf(ctx, labels.Revisions[to]), gated)
}

// decisionAccepts are the unknowns an approve or accept-unknown on op must name, the ONE list the operation serves, the
// confirm step ticks, the decision write checks and the signed record names: every unknown the plan's floor asks a
// person to accept (delivery.AcceptsFor), then the one each warning asks (an unread vulnerability state no gate judges).
func decisionAccepts(op *delivery.OperationObject, ws []DecisionWarning) []delivery.UnknownCheck {
	out := slices.Clone(delivery.AcceptsFor(op.Status, delivery.Approve))
	for _, u := range warningAccepts(ws) {
		if !slices.Contains(out, u) {
			out = append(out, u)
		}
	}
	return out
}

// ChangeBase is what a promote is compared with (changeBase).
type ChangeBase struct {
	Version string     `json:"version" doc:"The version the change is compared with"`
	Source  string     `json:"source" enum:"plan,running,recorded" doc:"Where Pacto read it: plan (the version the plan replaces), running (a target or the Stage there runs it, as service.versionStates reads it: what the service's Changes page says runs there) or recorded (the last promotion into the environment the Audit log records, before this change was asked)"`
	At      *time.Time `json:"at,omitempty" doc:"With recorded, when that promotion was recorded"`
	// Comparable is whether the catalog holds a contract of both versions, so the Changes page can compare them.
	Comparable bool   `json:"comparable" doc:"The contract catalog holds both versions, so the service's Changes page compares them; false names the one it lacks in missing"`
	Missing    string `json:"missing,omitempty" doc:"Without comparable, the version the catalog holds no contract of"`
}

// changeBase is the ONE rule of what a promote op is compared with, the version What changes, Running now and the
// compare link all read (W9 cold approver): the version its plan replaces; else, with nothing the plan replaces, the
// version Pacto reads running in env other than the one it moves to (service.versionStates, the fact the service's
// Changes page reads, so the decision never says nothing runs where that page says a version runs); else the last
// promotion into env the Audit log records before op was asked (never this change's own). Nil for an operation that
// moves no version or when Pacto knows none.
func (s *Server) changeBase(ctx context.Context, op *delivery.OperationObject, labels Labels, env string) *ChangeBase {
	to := op.Spec.Params.To
	toVersion := ""
	if p := op.Status.Plan; p != nil {
		to, toVersion = cmp.Or(p.To, to), p.ToVersion
	}
	toVersion = cmp.Or(labels.Versions[to], toVersion)
	if to == "" || toVersion == "" || !strings.HasSuffix(op.Spec.Type, "/promote") {
		return nil
	}
	svc := s.stageService(ctx, op)
	published, running := s.versionsIn(ctx, svc, env)
	var base *ChangeBase
	if p := op.Status.Plan; p != nil && p.From != "" && labels.Versions[p.From] != "" && labels.Versions[p.From] != toVersion {
		base = &ChangeBase{Version: labels.Versions[p.From], Source: "plan"}
	} else if i := slices.IndexFunc(running, func(v string) bool { return v != toVersion }); i >= 0 {
		base = &ChangeBase{Version: running[i], Source: "running"}
	} else if r := s.lastPromoted(ctx, svc, env, toVersion, op.Metadata.CreationTimestamp); r != nil {
		base = &ChangeBase{Version: r.Version, Source: "recorded", At: &r.At}
	}
	if base == nil {
		return nil
	}
	switch {
	case !published[base.Version]:
		base.Missing = base.Version
	case !published[toVersion]:
		base.Missing = toVersion
	default:
		base.Comparable = true
	}
	return base
}

// stageService is the service op's Stage delivers, as its spec names it; the Stage's name when it cannot be read.
func (s *Server) stageService(ctx context.Context, op *delivery.OperationObject) string {
	if st, err := s.deliveryFor(ctx); err == nil {
		if stage, err := st.Stage(ctx, op.Metadata.Namespace, op.Spec.Stage); err == nil {
			return cmp.Or(stage.Spec.Service.Name, op.Spec.Stage)
		}
	}
	return op.Spec.Stage
}

// versionsIn are the versions of svc the catalog holds a contract of, and the ones that run in env, newest first, as
// service.versionStates reads them (version, state, environments per row): the one read the service's Changes page
// says "running in" from.
func (s *Server) versionsIn(ctx context.Context, svc, env string) (map[string]bool, []string) {
	published := map[string]bool{}
	q, err := s.fleetQueryIf(ctx)
	if err != nil || q == nil {
		return published, nil
	}
	f, err := facts.Compute(facts.Input{Q: q, Live: s.factsLive(ctx, q)}, "service.versionStates", facts.Scope{Object: svc})
	if err != nil || !f.Known {
		return published, nil
	}
	var running []string
	for _, row := range f.Rows {
		parts := strings.Split(row, "\t")
		if len(parts) < 3 {
			continue
		}
		if parts[1] != "unpublished" {
			published[parts[0]] = true
		}
		if env != "" && slices.Contains(strings.Split(parts[2], ","), env) {
			running = append(running, parts[0])
		}
	}
	return published, running
}

// recordedPromotion is the last promotion the Audit log records for a Stage's service into its environment.
type recordedPromotion struct {
	Version string
	At      time.Time
}

// lastPromoted is the last promotion of svc into env the Audit log records before asked (an RFC 3339 time; any time
// when empty) that names a version other than not; nil when the Audit log is not read or records none.
func (s *Server) lastPromoted(ctx context.Context, svc, env, not, asked string) *recordedPromotion {
	if env == "" || s.opts.Audit == nil {
		return nil
	}
	events, _, err := s.opts.Audit.Collect(auditlog.Filter{Objects: []string{svc}, Environments: []string{env}, Actions: []string{"promoted", "promote"}}, nil)
	if err != nil {
		return nil
	}
	s.auditFromFleet(ctx, events)
	before, _ := time.Parse(time.RFC3339, asked)
	var last *recordedPromotion
	for _, e := range events {
		if e.Version != "" && e.Version != not && (before.IsZero() || e.Time.Before(before)) && (last == nil || e.Time.After(last.At)) {
			last = &recordedPromotion{Version: e.Version, At: e.Time}
		}
	}
	return last
}

// revisionOf is the fleet revision key names, as the caller's snapshot holds it; nil when it holds none.
func (s *Server) revisionOf(ctx context.Context, key string) *fleet.ContractRevision {
	q := s.publishedQuery(ctx)
	if q == nil || key == "" {
		return nil
	}
	return q.SnapshotForSerialization().Revisions[fleet.RevisionKey(key)]
}

// offersDecision is whether act is a decision a person signs (approve or accept-unknown).
func offersDecision(act string) bool {
	return act == string(delivery.Approve) || act == string(delivery.AcceptUnknown)
}

// signedByRecorder is how a decision on op is signed, the one rule the decision write's Signing and the operation's
// SignAs read: the recorder wrote the operation's intent record, so it is running for it and signs the decision too (an
// anchor alone could be left over from a recorder since turned off); else the Approval in the cluster is the record.
func signedByRecorder(op *delivery.OperationObject) bool { return op.Status.IntentRecord != nil }

// signedAs is who a decision on op is signed as, and how, in words.
func signedAs(who string, op *delivery.OperationObject) string {
	if signedByRecorder(op) {
		return who + ", signed by the recorder into the registry"
	}
	return who + ", recorded as a decision in the cluster"
}

// undoneBy is the rollback that undid the change name, which moved its Stage
// to after: the first change after it (entries are oldest first) that moved
// the Stage off after. One that did not move it, failed or still running,
// undid nothing. That is the undo only if it is a rollback; anything else
// means the Stage moved on, and a later rollback from after undid that, not
// this.
// ponytail: matched by version, order and time, because history lines do not
// name what a rollback undoes; read params.undoes if they ever do.
func undoneBy(entries []delivery.HistoryEntry, name, after, finished string) *delivery.HistoryEntry {
	i := slices.IndexFunc(entries, func(e delivery.HistoryEntry) bool { return e.Operation == name })
	for _, e := range entries[i+1:] {
		if e.Operation == "" || e.From != after || e.Pointer == nil || e.Pointer.After == "" || finished != "" && e.Finished != "" && e.Finished < finished {
			continue
		}
		if e.Type == delivery.TypeRollback {
			return &e
		}
		return nil
	}
	return nil
}

// actions are what the UI offers on an operation. They only hide what the
// caller cannot do, as the promoter's rules and the caller's own RBAC say;
// the apiserver and the promoter still decide. access is asked only for a
// held change, and refusal says why a held change offers no decision.
func (s *Server) actions(ctx context.Context, api DeliveryAPI, op *delivery.OperationObject, stage delivery.StageNow, caller delivery.Caller, published string,
	access delivery.StageAccess) (acts []string, refusal string) {
	acts = []string{}
	may := func(verb, resource string) bool { return mayIn(ctx, api, verb, resource)(op.Metadata.Namespace) }
	if op.Status.Phase == delivery.PhaseHeld {
		d := inboxItem(*op).Decision
		if refusal = s.decisionRefusal(ctx, op, caller, d, published, access, may); refusal == "" {
			acts = append(acts, string(d), string(delivery.Reject))
		}
	}
	if cancellable(op, caller) && may("delete", "operations") {
		acts = append(acts, "cancel")
	}
	if rollbackable(op, stage, caller) && may("create", "operations") {
		acts = append(acts, "rollback")
	}
	return acts, refusal
}

// decisionRefusal is why caller is offered no decision d on the held op, as
// a code, or "" when it is offered: the session may not decide, the promoter
// would not count it, the cluster reports no login time where one is needed,
// or the caller may not create Approvals.
func (s *Server) decisionRefusal(ctx context.Context, op *delivery.OperationObject, caller delivery.Caller, d delivery.Decision, published string,
	access delivery.StageAccess, may func(verb, resource string) bool) string {
	switch {
	case !s.decisionsServed(ctx):
		return "DecisionsNotServed"
	case caller.PolicyErr != "":
		// The defaults may not be the promoter's rules: offer nothing.
		return "PolicyUnknown"
	}
	if code := answerRefusal(op, caller, d, func() delivery.WorkloadAccess {
		return delivery.OperationAccess(ctx, access, op.Metadata.Namespace, op.Spec)
	}, nowOf(ctx)); code != "" {
		return code
	}
	if !freshOK(caller, published) {
		return "FreshLoginRequired"
	}
	if !may("create", "approvals") {
		return "NoApprovalRights"
	}
	return ""
}

// cancellable: op has not concluded or applied, and caller may cancel it.
// Admission lets an agent cancel only what it proposed itself.
func cancellable(op *delivery.OperationObject, caller delivery.Caller) bool {
	st := op.Status
	return st.Phase != delivery.PhaseConcluded && !st.Applied && (caller.Class != delivery.ClassAgent || op.Spec.Actor.User == caller.User)
}

// rollbackable: op applied the version the Stage runs now, and caller's
// class may raise a rollback.
func rollbackable(op *delivery.OperationObject, stage delivery.StageNow, caller delivery.Caller) bool {
	st := op.Status
	return st.Phase == delivery.PhaseConcluded && st.Applied && st.Pointer.After != "" && st.Pointer.After == stage.Pointer &&
		delivery.MayRaise(delivery.TypeRollback, caller.Class, false)
}

// mayIn asks the apiserver, once per namespace, whether the caller may verb
// resource there. A review that fails says no: nothing is offered that the
// caller may not do. Not safe for concurrent use.
func mayIn(ctx context.Context, api DeliveryAPI, verb, resource string) func(ns string) bool {
	answers := map[string]bool{}
	return func(ns string) bool {
		ok, asked := answers[ns]
		if !asked {
			can, err := api.Can(ctx, verb, resource, ns)
			ok = err == nil && can
			answers[ns] = ok
		}
		return ok
	}
}

// freshOK: how old caller's login is can count (deciding asks for a fresh
// one). Where the Stage publishes a login freshness, a cluster that reports
// no login time (userInfo.extra[delivery.pacto.trianalab.io/auth-time])
// counts nobody's, so it offers nothing.
func freshOK(caller delivery.Caller, published string) bool {
	return caller.AuthTime != "" || delivery.PublishedFreshness(published) == 0
}

// answerRefusal is why the promoter would not count caller's decision on op,
// naming every unknown it asks to accept (delivery.AcceptsFor), as a code,
// apart from how old their login is; "" when it would. access
// asks whether caller may update the workload of op's Stage, only when every
// other check passes.
func answerRefusal(op *delivery.OperationObject, caller delivery.Caller, decision delivery.Decision, access func() delivery.WorkloadAccess, now time.Time) string {
	// Freshness zero: how old the login is does not count here.
	code, _, _ := delivery.ApprovalRefusalAsking(op.Spec, op.Status, op.Metadata.UID, approvalOf(op, caller, decision, delivery.AcceptsFor(op.Status, decision)), now, caller.Policy, 0, access)
	return string(code)
}

// decisionsServed: a decision is offered only to a session decisionSession
// lets decide, so the offer and the check share one rule.
func (s *Server) decisionsServed(ctx context.Context) bool {
	return s.decisionSession(ctx, "") == nil
}
