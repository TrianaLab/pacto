package dashboard

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// ── actions ────────────────────────────────────────────────────────────

type planInput struct {
	Cluster string `query:"cluster" doc:"The cluster to act in; empty for the dashboard's own, the only one it acts in: another is refused with RemoteClusterReadOnly"`
	Body    delivery.Request
}

type planOutput struct {
	Body delivery.PlanAnswer
}

func (s *Server) deliveryPlan(ctx context.Context, in *planInput) (*planOutput, error) {
	if err := s.inScope(in.Body.Namespace); err != nil {
		return nil, err
	}
	api, err := s.deliveryFor(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.refuseRemote(ctx, in.Cluster, "pacto delivery plan --stage "+in.Body.Stage+" -n "+in.Body.Namespace); err != nil {
		return nil, err
	}
	p, err := api.Plan(ctx, in.Body)
	if err != nil {
		return nil, err
	}
	return &planOutput{Body: p}, nil
}

type proposeOutput struct {
	Body struct {
		Operation *delivery.OperationObject `json:"operation"`
		Plan      delivery.PlanAnswer       `json:"plan"`
	}
}

func (s *Server) deliveryPropose(ctx context.Context, in *planInput) (*proposeOutput, error) {
	if in.Body.Type == delivery.TypeOverride {
		return nil, Refuse(http.StatusBadRequest, refusal.OverrideFromCLI, "an override is break-glass: raise it with `pacto delivery propose --type override`")
	}
	if err := s.inScope(in.Body.Namespace); err != nil {
		return nil, err
	}
	api, err := s.deliveryFor(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.refuseRemote(ctx, in.Cluster, "pacto delivery propose --stage "+in.Body.Stage+" -n "+in.Body.Namespace); err != nil {
		return nil, err
	}
	op, p, err := api.Propose(ctx, in.Body)
	if err != nil {
		return nil, err
	}
	out := &proposeOutput{}
	out.Body.Operation, out.Body.Plan = op, p
	return out, nil
}

type decideInput struct {
	Namespace string `path:"namespace"`
	Name      string `path:"name"`
	Cluster   string `query:"cluster" doc:"The cluster of the operation; empty for the dashboard's own, the only one it acts in: another is refused with RemoteClusterReadOnly"`
	Body      struct {
		Decision delivery.Decision       `json:"decision" enum:"approve,reject,accept-unknown"`
		Note     string                  `json:"note,omitempty"`
		Accepts  []delivery.UnknownCheck `json:"accepts,omitempty" maxItems:"64" doc:"Each Unknown the decision accepts, by gate and check: an approve or accept-unknown names exactly the unknowns the change asks a person to accept (the step gates the operation's evaluation serves with accept), a reject names none; anything else is refused (UnknownsNotAccepted, NotAnUnknown)"`
	}
}

type decideOutput struct {
	Body struct {
		Approval string `json:"approval" doc:"The Approval created; the promoter consumes it"`
		Signing  string `json:"signing,omitempty" enum:"recorder" doc:"recorder when the recorder wrote the operation's intent record, so it signs the decision into the registry on the person's behalf; empty otherwise"`
	}
}

// decisionSession refuses a decision this dashboard's sign-in cannot carry:
// a local or sign-in-free dashboard or no session. cli is the command that
// decides instead. A token session decides like any session: mayDecide
// refuses ServiceAccounts as agents, and a sign-in link session never gets
// here because its delivery API refuses it first.
func (s *Server) decisionSession(ctx context.Context, cli string) error {
	a := s.authSummary(ctx)
	switch a.Mode {
	case "none", "local":
		return Refuse(http.StatusForbidden, refusal.ApproveFromCLI,
			"a local dashboard never decides: any process on this machine could do it as you. Run: "+cli)
	case "open":
		return Refuse(http.StatusForbidden, refusal.LoginNotConfigured, "this dashboard has no sign-in, so it serves no decisions")
	}
	if !a.State.SignedIn { // defence in depth: the sign-in gate turns a signed-out request away first
		return Refuse(http.StatusUnauthorized, refusal.LoginRequired, "sign in to decide")
	}
	return nil
}

// deliveryDecide is the decision flow, the same for an identity provider and
// a person's token session: local mode never decides; on a Stage
// that publishes a login freshness a decision needs an auth-time under
// DecisionFreshnessFor it; and
// the decision must be one the promoter counts (delivery.ApprovalRefusal):
// never the asker's, never an agent's, only from the teams the question
// names. The promoter checks it all again.
func (s *Server) deliveryDecide(ctx context.Context, in *decideInput) (*decideOutput, error) {
	if err := s.decideRequestRefusal(ctx, in); err != nil {
		return nil, err
	}
	api, err := s.deliveryFor(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.refuseRemote(ctx, in.Cluster, approveCommand(in.Namespace, in.Name)); err != nil {
		return nil, err
	}
	caller, err := api.WhoAmI(ctx)
	if err != nil {
		return nil, err
	}
	op, err := api.Get(ctx, in.Namespace, in.Name)
	if err != nil {
		return nil, err
	}
	// The promoter's login freshness, as the Stage publishes it. A Stage the
	// caller cannot read leaves it unknown, so the decision is refused rather
	// than recorded and then not counted.
	stage, err := api.Stage(ctx, in.Namespace, op.Spec.Stage)
	if err != nil {
		return nil, err
	}
	published := stage.Status.AuthFreshness
	if err := s.mayDecide(caller, published, s.authSummary(ctx).State.Method == "token"); err != nil {
		return nil, err
	}
	// The promoter's own rule: the dashboard records only a decision it counts.
	approval := approvalOf(op, caller, in.Body.Decision, in.Body.Accepts)
	memo := delivery.AccessMemo(append([]delivery.StageObject{*stage}, delivery.RampStages(ctx, op.Spec, api.Stage)...), api.WorkloadAccess)
	access := delivery.OperationAccess(ctx, memo, in.Namespace, op.Spec)
	code, why := delivery.ApprovalRefusal(op.Spec, op.Status, op.Metadata.UID, approval, s.now(), caller.Policy, delivery.PublishedFreshness(published), access)
	// the change's own author is told so before any hold: no unfreeze ever lets them decide it (four eyes)
	if code == refusal.OwnChange {
		return nil, Refuse(http.StatusForbidden, code, why)
	}
	// the one hold rule every read offers Approve by (StepHold.blocks): a paused or frozen step records no approval
	if h := operationHold(ctx, api, stage); h.blocks(in.Body.Decision) {
		return nil, Refuse(http.StatusConflict, h.decisionRefusalOf(), "the Stage "+stage.Metadata.Name+" is "+h.Kind+whySaid(h.Why))
	}
	if code != "" {
		status := http.StatusForbidden
		if code == refusal.FreshLoginRequired {
			status = http.StatusUnauthorized
		}
		return nil, Refuse(status, code, why)
	}
	// the unknowns a warning asks (an unread vulnerability state no gate judges) are the dashboard's to ask: the promoter
	// cannot read them, so this write refuses a decision that leaves one out, as the promoter refuses one that leaves
	// out a floor unknown (the one list: decisionAccepts)
	if in.Body.Decision != delivery.Reject {
		ws := s.operationWarnings(ctx, op, s.stageLabels(ctx, api, in.Namespace, op.Spec.Stage, op.Spec.Params.To))
		var missing []string
		for _, u := range warningAccepts(ws) {
			if !slices.Contains(in.Body.Accepts, u) {
				missing = append(missing, u.String())
			}
		}
		if len(missing) > 0 {
			return nil, Refuse(http.StatusForbidden, refusal.UnknownsNotAccepted, "it does not name the unknowns it accepts: "+strings.Join(missing, ", ")+"; name each one (--accept-unknown)")
		}
	}
	name, err := api.Approve(ctx, in.Namespace, in.Name, in.Body.Decision, in.Body.Note, in.Body.Accepts)
	if err != nil {
		return nil, err
	}
	out := &decideOutput{}
	out.Body.Approval = name
	if signedByRecorder(op) {
		out.Body.Signing = "recorder"
	}
	return out, nil
}

// decideRequestRefusal refuses a decision before the cluster is read: a
// session that cannot decide, a note the decision needs and lacks, or a
// namespace outside the dashboard's scope.
func (s *Server) decideRequestRefusal(ctx context.Context, in *decideInput) error {
	cli := fmt.Sprintf("pacto delivery approve -n %s %s --decision %s", in.Namespace, in.Name, in.Body.Decision)
	for _, u := range in.Body.Accepts {
		cli += " --accept-unknown " + u.String()
	}
	if err := s.decisionSession(ctx, cli); err != nil {
		return err
	}
	if r := delivery.DecisionNoteRefusal(in.Body.Decision, in.Body.Note); r != nil {
		return Refuse(http.StatusBadRequest, r.Code, r.Message)
	}
	return s.inScope(in.Namespace)
}

// approvalOf is the Approval caller would create for decision on op, accepting accepts.
func approvalOf(op *delivery.OperationObject, caller delivery.Caller, decision delivery.Decision, accepts []delivery.UnknownCheck) delivery.ApprovalSpec {
	return delivery.ApprovalSpec{Operation: op.Metadata.Name, OperationUID: op.Metadata.UID, IntentDigest: op.Spec.IntentDigest,
		Decision: decision, By: caller.User, Groups: caller.Groups, AuthTime: caller.AuthTime, Accepts: accepts}
}

// mayDecide refuses a caller the apiserver names an agent. On a Stage that
// publishes a login freshness it also refuses a login that is unknown or
// older than two thirds of that freshness (delivery.DecisionFreshnessFor), so
// the promoter still counts it. An unknown login time of a pasted token is
// the token's (static, EKS and kubeconfig tokens carry none), never proof
// the cluster maps none.
func (s *Server) mayDecide(caller delivery.Caller, published string, token bool) error {
	at, ok := delivery.ParseAuthTime(caller.AuthTime)
	window := delivery.DecisionFreshnessFor(published)
	switch {
	case !caller.Policy.IsHuman(caller.Identity):
		return Refuse(http.StatusForbidden, refusal.AgentsMayNotApprove, "agents cannot approve: the apiserver says "+caller.User+" is an agent")
	case window == 0:
		return nil
	case caller.AuthTime == "" && token:
		return Refuse(http.StatusForbidden, refusal.AuthTimeUnavailable,
			"this token does not say when you signed in, so it cannot approve on a Stage that asks for a recent sign-in: sign in with your identity provider")
	case caller.AuthTime == "":
		return Refuse(http.StatusForbidden, refusal.AuthTimeUnavailable,
			"this cluster does not map auth_time to userInfo.extra[delivery.pacto.trianalab.io/auth-time]; nobody can approve here")
	case !ok || s.now().Sub(at) > window:
		return Refuse(http.StatusUnauthorized, refusal.FreshLoginRequired, fmt.Sprintf("your login is older than %s: sign in again", window))
	}
	return nil
}

type cancelOutput struct {
	Body struct {
		Cancelled string `json:"cancelled"`
	}
}

func (s *Server) deliveryCancel(ctx context.Context, in *operationInput) (*cancelOutput, error) {
	if err := s.inScope(in.Namespace); err != nil {
		return nil, err
	}
	api, err := s.deliveryFor(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.refuseRemote(ctx, in.Cluster, "pacto delivery cancel "+in.Name+" -n "+in.Namespace); err != nil {
		return nil, err
	}
	if err := api.Cancel(ctx, in.Namespace, in.Name); err != nil {
		return nil, err
	}
	out := &cancelOutput{}
	out.Body.Cancelled = delivery.StageKey(delivery.ObjectMeta{Namespace: in.Namespace}, in.Name)
	return out, nil
}
