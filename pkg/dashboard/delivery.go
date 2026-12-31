package dashboard

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// DeliveryAPI is Pacto delivery as one caller sees it. A live host binds it to
// the caller's own cluster identity (the signed-in person's token, or the
// kubeconfig in local mode), so every read and every action is the caller's
// and the apiserver decides what they may do. This package never reaches a
// cluster itself.
type DeliveryAPI interface {
	WhoAmI(ctx context.Context) (delivery.Caller, error)
	// Stages and Operations list one namespace, or all of them for "".
	// Operations may leave out those that concluded Succeeded: no view reads
	// them, and on a cluster that has run delivery a while they are nearly
	// all of them. A host may share what they return with other requests,
	// so a view reads it and never changes it.
	Stages(ctx context.Context, namespace string) ([]delivery.StageObject, error)
	Operations(ctx context.Context, namespace string) ([]delivery.OperationObject, error)
	Get(ctx context.Context, namespace, name string) (*delivery.OperationObject, error)
	Stage(ctx context.Context, namespace, name string) (*delivery.StageObject, error)
	Explain(ctx context.Context, namespace, name string) (*delivery.Explanation, error)
	// History reads a Stage's history. listed, when not nil, is the Stage as
	// the caller just read it, so the host need not read it again.
	History(ctx context.Context, namespace, stage string, listed *delivery.StageObject) (*delivery.History, error)
	Plan(ctx context.Context, req delivery.Request) (delivery.PlanAnswer, error)
	Propose(ctx context.Context, req delivery.Request) (*delivery.OperationObject, delivery.PlanAnswer, error)
	Approve(ctx context.Context, namespace, name string, decision delivery.Decision, note string) (string, error)
	Cancel(ctx context.Context, namespace, name string) error
	// Describe reads what a Stage's artifact digest carries: its contract and
	// version. A digest never changes, so a host may cache the answer.
	Describe(ctx context.Context, stage *delivery.StageObject, digest string) delivery.Revision
	// Blame says who put digest (by default the one running) in place on a
	// Stage; Undo plans how to undo an operation and proposes nothing. stage
	// finds an operation that is gone from the cluster in the records.
	Blame(ctx context.Context, namespace, stage, digest string) (*delivery.Blame, error)
	Undo(ctx context.Context, namespace, name, stage string) (*delivery.Undo, error)
	// Record reads one record of a Stage's stream by its id.
	Record(ctx context.Context, namespace, stage, id string) (*delivery.RecordView, error)
	// PublishRefusals are the publishes and promotes Pacto refused for
	// services with Stages in namespace ("" for all). Nil with no error means this host keeps no
	// record of refused publishes or promotes.
	PublishRefusals(ctx context.Context, namespace string) (*PublishRefusals, error)
	// Trust is which publishers the services of stages accept: the
	// installation's rule or signed policy and, per service, its pins, the
	// signers waiting for a person in ops and its newest verdicts. stages
	// and ops are what the caller listed, so nothing else is named.
	Trust(ctx context.Context, stages []delivery.StageObject, ops []delivery.OperationObject) (*delivery.TrustView, error)
	// Can asks the apiserver whether the caller may verb resource of the
	// delivery API group in namespace.
	Can(ctx context.Context, verb, resource, namespace string) (bool, error)
	// WorkloadAccess asks the apiserver whether the caller may update the
	// workload w in namespace, the default approver rule: only someone who
	// may decides its held changes. A review that cannot be asked is
	// unverified, never allowed.
	WorkloadAccess(ctx context.Context, namespace string, w delivery.WorkloadRef) delivery.WorkloadAccess
	// StageNamespaces are the namespaces the caller may list Stages in,
	// whether or not anything else runs there. Nil with no error means this
	// host cannot enumerate namespaces.
	StageNamespaces(ctx context.Context) ([]string, error)
	// Environments reads what the promoter publishes about the installation
	// ladder: the view every authenticated user may read, nil when the
	// promoter publishes none, and the per-service placement rows, which
	// readable says whether the caller may read.
	Environments(ctx context.Context) (view *delivery.EnvironmentsView, rows []delivery.PlacementRow, readable bool, err error)
	// Members are the member plans of service on a hub, with no target, one
	// per environment placed on a member (envs are the service's own, in
	// promotion order), as the caller may see them; nil on a host with no
	// members. What could not be read is in each plan's notes.
	Members(ctx context.Context, service string, envs []string) []delivery.MemberPlan
	// Heartbeat reads the promoter's heartbeat Lease (delivery.HeartbeatLease):
	// when it last renewed and for how many seconds. No Lease is nil, nil and
	// no error; a Lease the caller cannot read is the error, which every row
	// shows as paused (PromoterUnknown), never running.
	Heartbeat(ctx context.Context) (renew *time.Time, durationSeconds *int32, err error)
}

// DeliveryError is a delivery answer that says no: the HTTP status and the
// refusal (a catalog code the UI acts on, such as FreshLoginRequired, which
// sends the browser to a fresh login, and the reason, verbatim when the
// apiserver gave it).
type DeliveryError struct {
	Status int `json:"status"`
	refusal.Refusal
	// Detail is Message, kept for clients that read it.
	Detail string `json:"detail" doc:"Kept for compatibility; read message"`
	// Plan is the fresh plan of a PlanStale refusal.
	Plan *delivery.PlanAnswer `json:"plan,omitempty"`
	// Differs is, on PlanStale, the bound field that alone explains the
	// difference; empty when something else moved.
	Differs string `json:"differs,omitempty" doc:"On PlanStale: the field that alone explains the difference (reason, on-behalf-of person, both or cause); empty when something else moved"`
	// Refusals is, on a refused block plan, every refusal the plan holds.
	Refusals []refusal.Refusal `json:"refusals,omitempty" doc:"On a refused block plan: every refusal the plan holds, this one first, as pacto block plan and pacto_block_plan answer them"`
	// BlockPlan is, on a refused block plan, the plan beside its refusals
	// (the draft's declarations and files, the intent digest, the grade),
	// as pacto block plan and pacto_block_plan answer it.
	*BlockPlan
}

func (e *DeliveryError) Error() string { return string(e.Code) + ": " + e.Detail }

// Unwrap is the refusal itself, so refusal.As finds its path and next steps.
func (e *DeliveryError) Unwrap() error { return &e.Refusal }

// GetStatus is the HTTP status huma answers with.
func (e *DeliveryError) GetStatus() int { return e.Status }

// RequestPath is the path of a refusal about the whole request.
const RequestPath = "request"

// Refuse is the refusal of the whole request with code.
func Refuse(status int, code refusal.Code, detail string) *DeliveryError {
	return RefuseAt(status, code, RequestPath, detail)
}

// RefuseAt is the refusal with code about the input at path: a Stage
// (namespace/stage), a cluster or a request field.
func RefuseAt(status int, code refusal.Code, path, detail string) *DeliveryError {
	return FromRefusal(status, refusal.New(code, path, detail))
}

// FromRefusal is r as a delivery answer with status.
func FromRefusal(status int, r *refusal.Refusal) *DeliveryError {
	return &DeliveryError{Status: status, Refusal: *r, Detail: r.Message}
}

// servedErrors is the API's error answer to a restricted caller (a viewer
// of a shared dashboard, or an open host's anonymous caller): a refusal
// says a registry or cluster call's failure in fixed words
// (refusal.Refusal.Served), and a server error (5xx) keeps its message and
// drops the errors behind it, so no caller learns what answered at an
// address the server dialed with its own credentials (sec-c p12 F4). Any
// other answer reads every gate verdict's cause in fixed words
// (refusal.HideCauses): the promoter persists it in Stage and Operation
// status (sec-c p12 fixI). The person running a local dashboard reads the
// cause, as on the CLI.
func (s *Server) servedErrors(ctx huma.Context, status string, v any) (any, error) {
	if !s.remoteCaller(ctx.Context()) {
		return v, nil
	}
	switch e := v.(type) {
	case *DeliveryError:
		out := *e
		out.Refusal = e.Served()
		out.Detail, out.Refusals = out.Message, servedAll(e.Refusals)
		return refusal.HideCauses(&out), nil // a PlanStale carries the fresh plan's verdicts
	case *huma.ErrorModel:
		if e.Status >= http.StatusInternalServerError {
			out := *e
			out.Errors = nil
			return &out, nil
		}
		return v, nil
	}
	// ponytail: one extra JSON encoding of a remote caller's answer; walk
	// the typed answer if it ever shows in a profile.
	return refusal.HideCauses(v), nil
}

// remoteCaller reports whether the caller is anyone but the person running a
// local dashboard: a signed-in viewer of a shared dashboard is remote too, so
// a call's error reaches them in fixed words only (sec-c p12 fixE). A server
// with no identity layer (mode none: the in-browser demo, an embedder without
// Auth) answers the person in front of it, unless the request comes from a
// remote caller such as an HTTP MCP session (refusal.Remote, sec-c p12 fixF).
func (s *Server) remoteCaller(ctx context.Context) bool {
	switch s.authSummary(ctx).Mode {
	case "local", "none":
		return refusal.IsRemote(ctx)
	}
	return true
}

func (s *Server) deliveryInstalled(ctx context.Context) (bool, error) {
	if s.opts.DeliveryInstalled == nil {
		return true, nil
	}
	return s.opts.DeliveryInstalled(ctx)
}

// deliveryNotInstalled is whether err is the cluster serving no Delivery
// (DeliveryNotInstalled): every read that has a meaning without Delivery
// asks it, never a code of its own.
func deliveryNotInstalled(err error) bool {
	var de *DeliveryError
	return errors.As(err, &de) && de.Code == "DeliveryNotInstalled"
}

// deliveryFor is the caller's delivery API, or the refusal that says why
// there is none.
func (s *Server) deliveryFor(ctx context.Context) (DeliveryAPI, error) {
	switch installed, err := s.deliveryInstalled(ctx); {
	case err != nil:
		r := refusal.New(refusal.ClusterUnreachable, RequestPath, "cannot reach the cluster to tell whether it serves delivery: "+err.Error())
		if s.remoteCaller(ctx) {
			*r = r.Served() // it also reads as a reason in fleet answers
		}
		return nil, FromRefusal(http.StatusServiceUnavailable, r)
	case !installed:
		return nil, FromRefusal(http.StatusNotFound, refusal.DeliveryAbsent(RequestPath))
	}
	api, err := s.opts.Delivery(requestFrom(ctx))
	if err == nil && refusal.IsRemote(ctx) {
		api = servedCaller{api}
	}
	return api, err
}

// servedCaller is a restricted caller's delivery API: the published
// policy's read error and an access review's failure read in fixed words
// (refusal.Cause), on every route that answers who the caller is or what
// they may update.
type servedCaller struct{ DeliveryAPI }

// deliveryAs is api's optional interface T (LadderConfirmer, ClusterApprover,
// Day2FactsReader), read through a restricted caller's servedCaller, which
// would hide it.
func deliveryAs[T any](api DeliveryAPI) (T, bool) {
	if c, ok := api.(servedCaller); ok {
		api = c.DeliveryAPI
	}
	t, ok := api.(T)
	return t, ok
}

func (a servedCaller) WhoAmI(ctx context.Context) (delivery.Caller, error) {
	c, err := a.DeliveryAPI.WhoAmI(ctx)
	if c.PolicyErr != "" {
		c.PolicyErr = refusal.Cause(ctx, errors.New(c.PolicyErr))
	}
	return c, err
}

func (a servedCaller) WorkloadAccess(ctx context.Context, namespace string, w delivery.WorkloadRef) delivery.WorkloadAccess {
	got := a.DeliveryAPI.WorkloadAccess(ctx, namespace, w)
	if got.Unverified != "" {
		got.Unverified = refusal.Cause(ctx, errors.New(got.Unverified))
	}
	return got
}

// ── caller ─────────────────────────────────────────────────────────────

type callerOutput struct {
	Body struct {
		delivery.Caller
		// RequireOwnerTeam is the published policy's rule for a question
		// that names no team: nobody may answer it, only break-glass
		// overrides.
		RequireOwnerTeam bool `json:"requireOwnerTeam" doc:"A question that names no team has nobody who may answer it; only break-glass can override"`
		// TeamNarrowing is the published policy's switch, forwarded for the
		// copy: off, whoever may update the Stage's workload answers.
		TeamNarrowing bool `json:"teamNarrowing" doc:"Owner teams narrow who may answer; off, whoever may update the Stage's workload answers. Only the defaults while policyError is set"`
		// PolicyError says the published policy could not be read, so
		// requireOwnerTeam and teamNarrowing are the defaults, not the
		// promoter's.
		PolicyError string `json:"policyError,omitempty" doc:"Why the published delivery identity policy could not be read; while set, class, requireOwnerTeam and teamNarrowing are the defaults and may not be the promoter's, and no decision is offered"`
	}
}

// deliveryCaller is the caller as delivery classifies them: the person the
// session names, their actor class and the published policy's team rule.
func (s *Server) deliveryCaller(ctx context.Context, _ *struct{}) (*callerOutput, error) {
	api, err := s.deliveryFor(ctx)
	if err != nil {
		return nil, err
	}
	c, err := api.WhoAmI(ctx)
	if err != nil {
		return nil, err
	}
	out := &callerOutput{}
	out.Body.Caller, out.Body.RequireOwnerTeam, out.Body.TeamNarrowing, out.Body.PolicyError = c, c.Policy.RequireOwnerTeam, c.Policy.TeamNarrowing, c.PolicyErr
	return out, nil
}

// ── registration ───────────────────────────────────────────────────────

func (s *Server) registerDeliveryOperations(api huma.API) {
	if s.opts.Delivery == nil {
		return
	}
	reg := func(op huma.Operation) huma.Operation {
		op.Tags = []string{"Delivery"}
		op.Errors = []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusConflict}
		return op
	}
	s.registerSteps(api)
	huma.Register(api, reg(huma.Operation{OperationID: "delivery-caller", Method: http.MethodGet, Path: "/api/delivery/caller",
		Summary: "Who delivery says I am",
		Description: "The caller as the API server names them, their actor class (human, agent, emergency access, read as \"break-glass\", or controller) and how it was decided, " +
			"when they last logged in, whether a question that names no team has nobody who may answer it and whether owner teams narrow who may answer."}), s.deliveryCaller)
	huma.Register(api, reg(huma.Operation{OperationID: "delivery-inbox", Method: http.MethodGet, Path: "/api/delivery/inbox",
		Summary: "What waits on me",
		Description: "Held operations whose decision by the caller the promoter would count: the caller may update the Stage's workload and, when owner teams narrow who may answer, " +
			"is in a team the question names (emergency access also gets those that name no team), with the decision asked and the affected services; " +
			"a change whose update rights could not be checked marks the answer partial. Also the frozen Stages of the caller's services " +
			"(every frozen Stage they can read when owner teams do not narrow) and the Errored operations on them."}), s.deliveryInbox)
	huma.Register(api, reg(huma.Operation{OperationID: "delivery-breakglass", Method: http.MethodGet, Path: "/api/delivery/breakglass",
		Summary: "Open break-glass grants",
		Description: "The break-glass elevations on Stages the caller can read that are held for a person or approved and still inside their window, " +
			"newest first, each with who asked, the role and namespace it elevates in and, when active, when it revokes itself. pacto delivery inbox lists the held ones."}), s.deliveryBreakGlass)
	huma.Register(api, reg(huma.Operation{OperationID: "delivery-inflight", Method: http.MethodGet, Path: "/api/delivery/inflight",
		Summary: "What moves now",
		Description: "Across every Stage the caller can read: how many changes are moving, held at a gate for a person and waiting on the caller, " +
			"how many Stages stopped promoting, and a few of the newest moves and held changes, each held one saying whether the caller's decision would count. " +
			"A change on a Stage the caller cannot read is counted, never named."}), s.deliveryInflight)
	huma.Register(api, reg(huma.Operation{OperationID: "delivery-environments", Method: http.MethodGet, Path: "/api/delivery/environments",
		Summary: "Every Stage",
		Description: "Service by environment: the digest and version each Stage runs and whether it is verified, failed, frozen, held or on auto-hold. " +
			"With service it also says, per Stage, which actions the caller may take and why, including freeze and undo, and, on a hub, which members a promote is placed on and what each did with the newest request."}), s.deliveryEnvironments)
	huma.Register(api, reg(huma.Operation{OperationID: "delivery-autonomy", Method: http.MethodGet, Path: "/api/delivery/autonomy",
		Summary: "The path to autonomy",
		Description: "How many of the services Pacto has seen have a contract, how many promotions in each Stage's window no person asked for " +
			"or approved, each Stage's level with the next level Pacto proposes and its newest would-have decision, and the blockers with a fix " +
			"to copy. It only reads: a level moves through a proposed and approved operation."}), s.deliveryAutonomy)
	huma.Register(api, reg(huma.Operation{OperationID: "delivery-published", Method: http.MethodGet, Path: "/api/delivery/published",
		Summary:     "Published versions",
		Description: "Per service the caller can see Stages of: the versions its Stages know, whether Flux or the registry watch verified their signature and which Stages run or verified each."}), s.deliveryPublished)
	huma.Register(api, reg(huma.Operation{OperationID: "delivery-trust", Method: http.MethodGet, Path: "/api/delivery/trust",
		Summary: "Which publishers each service accepts",
		Description: "Per service with a Stage that watches the registry and the caller can see: the installation's publisher rule or signed policy, " +
			"the identities a person pinned, the CI signers waiting for a person to confirm them and the newest verdicts, each saying which source decided. " +
			"Pins or a policy that could not be read mark the answer partial."}), s.deliveryTrust)
	huma.Register(api, reg(huma.Operation{OperationID: "delivery-history", Method: http.MethodGet, Path: "/api/delivery/history",
		Summary: "What happened",
		Description: "What happened on each Stage: read from its signed records when the recorder runs (source records), plus the operations not " +
			"recorded yet, otherwise from the operations still in the cluster (source status, always partial). Each history carries its own " +
			"completeness, problems and what could not be read. With at, it also says which revision each Stage on the page ran at that " +
			"time, from its signed records: known, partial or unknown, and partial as a whole when a namespace was not read or other " +
			"pages remain."}), s.deliveryHistory)
	huma.Register(api, reg(huma.Operation{OperationID: "delivery-blame", Method: http.MethodGet, Path: "/api/delivery/blame",
		Summary: "Who put this version here",
		Description: "The newest change that moved a Stage to a digest (by default the one it runs): who asked, for whom, who approved and what " +
			"every check said, read from its signed record when there is one. No change with a partial completeness means unknown, never nobody."}), s.deliveryBlame)
	huma.Register(api, reg(huma.Operation{OperationID: "delivery-undo", Method: http.MethodGet, Path: "/api/delivery/undo",
		Summary: "How to undo a change",
		Description: "A plan nobody has proposed: a rollback bound to the change when the Stage still runs it, a promote back to the version it " +
			"replaced when something changed since, or nothing. It never acts; propose the plan to carry it out."}), s.deliveryUndo)
	huma.Register(api, reg(huma.Operation{OperationID: "delivery-record", Method: http.MethodGet, Path: "/api/delivery/record",
		Summary: "One signed record",
		Description: "One record of a Stage's stream by id: the change it records, who asked and approved, every verdict with its citation " +
			"and how to run it again, and whether its signature was checked."}), s.deliveryRecord)
	huma.Register(api, reg(huma.Operation{OperationID: "delivery-lifecycle", Method: http.MethodGet, Path: "/api/delivery/lifecycle",
		Summary: "One version's way through delivery",
		Description: "For one artifact of a service, by digest, version or contract: whether pacto publish published it, and on each of the " +
			"service's Stages you can see when it arrived, was verified, re-checked, rolled back or left, with each change's record or status line. A version or contract no artifact names is " +
			"404 LifecycleNotFound only when the search read every artifact the Stages know on a complete listing; a search that left any " +
			"unread is 400 LifecycleUnresolved and names what it did not read."}), s.deliveryLifecycle)
	huma.Register(api, reg(huma.Operation{OperationID: "delivery-refusals", Method: http.MethodGet, Path: "/api/delivery/refusals",
		Summary: "Publishes, promotes and provisions Pacto refused",
		Description: "Recent publishes and promotes Pacto refused, newest first, with the check that refused each, the version bump a refused publish needs " +
			"and the namespace, Stage, digest and operation record of a refused promote (check manifests: the manifest inspector refused what the version applies). provision lists the provisions their gates refused, each with every code and next, the command that unblocks it. On a hub, the requests its members refused or whose promote their gates rejected (check member, with the member in cluster). recorded false means this cluster keeps no record of refused publishes or promotes, so an empty list there is unknown."}), s.deliveryRefusals)
	huma.Register(api, reg(huma.Operation{OperationID: "delivery-operation", Method: http.MethodGet, Path: "/api/delivery/operations/{namespace}/{name}",
		Summary:     "One change",
		Description: "The explained operation (summary, verdicts with how to re-run each), the operation itself (plan, approvals, times) and the actions the caller may take."}), s.deliveryOperation)
	huma.Register(api, reg(huma.Operation{OperationID: "delivery-progress", Method: http.MethodGet, Path: "/api/delivery/progress",
		Summary: "Why a Stage can or cannot move",
		Description: "Whether the Stage can move to its newest candidate and, when not, every reason with what clears it: its Ready condition, " +
			"the candidate, a freeze or auto-hold, changes waiting for a person, its level and the promote planned for you and not proposed. " +
			"It never proposes anything."}), s.deliveryProgress)
	huma.Register(api, reg(huma.Operation{OperationID: "delivery-plan", Method: http.MethodPost, Path: "/api/delivery/plan",
		Summary: "Plan a change", Description: "What the promoter would do: verdicts, whether a person must decide, who and the question, and, in next, what proposing it leads to for you. " +
			"With service, environment and a sha256 to instead of a Stage, on a hub: members, the placement over its members, where it came from, each member's state and the command a person runs to sign the requests."}), s.deliveryPlan)
	huma.Register(api, reg(huma.Operation{OperationID: "delivery-propose", Method: http.MethodPost, Path: "/api/delivery/operations",
		DefaultStatus: http.StatusCreated, Summary: "Propose a change",
		Description: "Promote, roll back (with undoes), freeze or unfreeze, as the caller. Pass the plan's intent digest: anything that moved since fails with PlanStale and the fresh plan. Override stays in the CLI, for break-glass."}), s.deliveryPropose)
	huma.Register(api, reg(huma.Operation{OperationID: "delivery-decide", Method: http.MethodPost, Path: "/api/delivery/operations/{namespace}/{name}/decision",
		DefaultStatus: http.StatusCreated, Summary: "Decide on a held change",
		Description: "Approve, reject or accept an unknown, as the signed-in person; where the Stage publishes a login freshness, with a login that recent. Only the teams the question names may decide. Never served in local mode or to agents."}), s.deliveryDecide)
	huma.Register(api, reg(huma.Operation{OperationID: "delivery-cancel", Method: http.MethodDelete, Path: "/api/delivery/operations/{namespace}/{name}",
		Summary: "Cancel a change", Description: "Cancel an operation that has not moved the pointer yet."}), s.deliveryCancel)
	s.registerLadderConfirm(api, reg)
	s.registerDay2Facts(api, reg)
	s.registerDeliveryLogs(api, reg)
}
