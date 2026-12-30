package dashboard

import (
	"context"
	"slices"
	"time"

	"github.com/trianalab/pacto/v5/pkg/delivery"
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
		DecisionFreshness int                    `json:"decisionFreshness,omitempty" doc:"How old a login may be to decide, in seconds (delivery.DecisionFreshnessFor the Stage's status.authFreshness); absent when any signed-in session decides"`
		UndoneBy          *delivery.HistoryEntry `json:"undoneBy,omitempty" doc:"The rollback that undid this change, read from its Stage's history"`
		Upstream          *delivery.Upstream     `json:"upstream,omitempty" doc:"Where the Stage's candidates come from, from its spec; absent when the Stage could not be read"`
		Environment       string                 `json:"environment,omitempty" doc:"The environment the Stage delivers to (its spec.environment); absent when the Stage could not be read"`
		Hold              *StepHold              `json:"hold,omitempty" doc:"On a held change, what holds its step apart from its gates (paused or frozen); while it holds, no decision is offered"`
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
	return out, nil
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
