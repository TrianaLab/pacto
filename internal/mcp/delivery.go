package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// DeliveryAPI is what the delivery tools call. The command layer adapts
// app.Delivery to it, so this package never reaches a cluster or a registry.
type DeliveryAPI interface {
	Plan(ctx context.Context, req delivery.Request) (delivery.PlanAnswer, error)
	Propose(ctx context.Context, req delivery.Request) (*delivery.OperationObject, delivery.PlanAnswer, error)
	Candidates(ctx context.Context, namespace, stage string) (*delivery.CandidateVersions, error)
	Get(ctx context.Context, namespace, name string) (*delivery.OperationObject, error)
	Cancel(ctx context.Context, namespace, name string) error
	Explain(ctx context.Context, namespace, name string) (*delivery.Explanation, error)
	// HistoryWithRevisions and BlameWithRevision carry the derived revision
	// key of each digest they name.
	HistoryWithRevisions(ctx context.Context, namespace, stage string) (*delivery.HistoryAnswer, error)
	BlameWithRevision(ctx context.Context, namespace, stage, digest string) (*delivery.BlameAnswer, error)
	Undo(ctx context.Context, namespace, name, stage string) (*delivery.Undo, error)
	VerifyRecords(ctx context.Context, namespace, stage string) (*delivery.StreamVerification, error)
	Record(ctx context.Context, namespace, stage, id string) (*delivery.RecordView, error)
	Lifecycle(ctx context.Context, q delivery.LifecycleQuery) (*delivery.Lifecycle, error)
	// HistoryAll and VerifyAll walk every Stage in namespace, or in every
	// namespace the caller can list for "".
	// HistoryAll keeps only the Stages of service of when it names one.
	HistoryAll(ctx context.Context, namespace string, of delivery.ServiceRef) (*delivery.HistoriesAnswer, error)
	// HistoryAt says which artifact each Stage ran at t: Stage stage, else
	// every Stage the walk reads, of service of when it names one.
	HistoryAt(ctx context.Context, namespace string, of delivery.ServiceRef, stage string, t time.Time) (*delivery.AtAnswer, error)
	VerifyAll(ctx context.Context, namespace string) (*delivery.StreamVerifications, error)
	// Status says where each Stage of one service stands, as the caller can
	// see it, in promotion order.
	Status(ctx context.Context, q delivery.StatusQuery) (*delivery.ServiceStatus, error)
}

// noApprove is in every delivery tool description, so an agent never goes
// looking for a way around it.
const noApprove = " There is no approve tool: when a person must decide, the plan names who, and they approve themselves."

// checkedPass explains an evidence gate's Pass, which the dashboard and the
// CLI label Checked (delivery.VerdictLabel): Verdict.Result stays Pass.
const checkedPass = " A pacto.diff, pacto.impact or pacto.environment verdict passes once it ran; read its message (for example " +
	"breaks payments) and the plan's floor to learn whether it holds the change. The dashboard and the CLI show it as Checked."

const provisionNote = " With type delivery.pacto.trianalab.io/provision it plans the resources the revision running on the Stage asks of " +
	"its offerings: provision lists every create, update, replace and delete (deletes and destructive changes first), judged by five gates, " +
	"pacto.provisionTarget, pacto.offering, pacto.parameters, pacto.impact and pacto.destructive; a destructive change always waits for a person. " +
	"to and from default to the running contract revision and the one the last provision handed off. A provision that concludes Succeeded " +
	"was handed off, not yet reported: its intent was recorded, which does not mean the resource exists."

const deliveryInstructions = "Pacto delivery decides which version each environment (a Stage) runs. Use " +
	"pacto_delivery_status to see where each Stage of a service stands and what you may ask for there, " +
	"pacto_delivery_operation_types to learn what you may propose, among them the day-2 types restart, scale-override, rotate-secret, pause and resume (with a type, what it checks), " +
	"pacto_delivery_candidates to list the versions a Stage may take with their digests, " +
	"pacto_delivery_operation_plan to see what the promoter will do (verdicts, whether a person is needed, " +
	"the one question they are asked and, in next, what proposing it leads to), then propose with the plan's intent digest " +
	"and the same reason and on_behalf_of, and follow it with pacto_delivery_get. A promote's to takes a version (3.0.0), a tag " +
	"or a digest; a version or tag must name exactly one version pacto publish published that the Stage may take. pacto_delivery_explain shows every verdict with the citation behind it and how to run it " +
	"again, and pacto_delivery_history what happened on a Stage, read from its signed records when the recorder runs. " +
	"pacto_delivery_blame says who put a version in place, pacto_delivery_undo_plan returns the plan that would undo an operation " +
	"(it proposes nothing), pacto_delivery_record_get reads one record by the id a history line names and " +
	"pacto_delivery_record_verify checks every record's signature and the chain. pacto_delivery_lifecycle follows one version of a " +
	"service through every Stage: whether it was published and where it arrived, verified, was rolled back or left. Every history answer " +
	"carries asOf and completeness: when it is partial, a change missing from it may still have happened. A plan's precedent " +
	"says what the records attached to the version say happened to it on other Stages. Unknown is never Pass: an operation Pacto cannot " +
	"judge waits for a person. A verdict you cite as a cause is run again by the promoter and refused if it does not hold. " +
	"When a consumer running in the environment does not accept the new version, the plan's order.moveFirst names that " +
	"consumer, its Stage there and, as candidate, a version of it its upstream Stage verified that accepts both versions: " +
	"plan and propose that promote on the consumer's Stage first, then plan this one again. Pacto never moves the other " +
	"service for you, and order.unknown says what it could not see. When an agent proposes, it names the person it acts for " +
	"in on_behalf_of, as the Kubernetes username the cluster authenticates them as, never itself, a service account, a system user or the " +
	"promoter: the name is asserted, that person may not approve " +
	"the change, and planning needs no person. Pass correlation_id on plan and propose to tie a change to a ticket or " +
	"incident; the rollback, freeze or step-down the promoter raises after it inherits the id, and it never changes the " +
	"intent digest. On a hub, plan a promote over its members with service and environment instead of a Stage; only a person signs the requests, " +
	"so hand them the plan's next command." + checkedPass + manifestsNote + noApprove

// manifestsNote says where an agent reads what a promote applies.
const manifestsNote = " When the installation turns the manifest inspector on, a promote plan's pacto.manifests verdict " +
	"citation lists the objects the version applies (objects), what the inspector refused (refused) or could not read (unread) " +
	"and the refusal code (code: RawInfraInArtifact when profile platform refuses raw infrastructure; declare a dependency on an offering instead). " +
	"The pacto.manifests citation names the values file the applier selects (valuesFile, valuesDigest)." + readinessNote

// readinessNote says how an agent reads the readiness gate of a production
// promote.
const readinessNote = " A promote into a production Stage plans pacto.readiness over the contract's declared readiness: " +
	"READINESS_BELOW_MINIMUM (a Fail naming the missing or expired claims) rejects it and nobody can accept it, and READINESS_UNKNOWN " +
	"(status GATE_UNVERIFIED, no readable readiness) asks a person to accept the unknown; declare readiness in the contract or renew readiness.expires." +
	vulnerabilityNote

// vulnerabilityNote says how an agent reads the vulnerability gate of a
// Stage that opts into it.
const vulnerabilityNote = " A Stage with gates.vulnerabilities plans pacto.vulnerabilities over the signed evidence attached to the version's images; " +
	"its citation code says why: VulnerabilityBlocksPromotion (a Fail naming the ids) rejects it until a fixed version, a VEX statement or an owner's exception covers them, " +
	"and VulnerabilityUnknown, ScanTooOld or EvidenceUnsigned (no readable, fresh or trusted evidence) " +
	"asks a person to accept the unknown; run pacto ci scan on the bundle to refresh the evidence. " +
	"Its citation names the minSeverity and maxScanAge it applied: the installation's vulnerabilities settings, or a Stage value only where stricter." +
	wavesNote

// wavesNote says how an agent reads the waves gate of a Stage that opts
// into it.
const wavesNote = " A Stage with gates.waves plans pacto.waves, and plan.waves lists every wave of the service's Stages in the environment and the current one: " +
	"WavePending waits until the earlier waves verified the version and their wait passed, WaveFailed (the version failed on an earlier Stage) asks a person to approve the next wave, " +
	"and WavesUnknown asks a person to accept the unknown; a verdict noted WAVES_MISMATCH names the Stages that declare other waves." + budgetNote

// budgetNote says how an agent reads the error budget gate.
const budgetNote = " gates.errorBudget plans pacto.errorbudget (plan.errorBudget): ErrorBudgetLow asks a person to approve, ErrorBudgetUnknown to accept the unknown."

// typeRow is one line of the operation type listing: the full descriptor
// (gates, floor, deadlines) comes only with a type named.
type typeRow struct {
	ID      string                `json:"id"`
	Facet   string                `json:"facet"`
	Raisers []delivery.ActorClass `json:"raisers"`
	Summary string                `json:"summary"`
}

// typeRows lists every operation type as a compact row, its summary the
// first sentence of its description.
func typeRows() []typeRow {
	types := delivery.Types()
	rows := make([]typeRow, len(types))
	for i, t := range types {
		first, _, _ := strings.Cut(t.Description, ". ")
		rows[i] = typeRow{ID: t.ID, Facet: t.Facet, Raisers: t.Raisers, Summary: strings.TrimSuffix(first, ".") + "."}
	}
	return rows
}

// registerDelivery adds the delivery tools. writes registers propose and
// cancel; the command layer passes true only when the caller is not a human
// identity, so a person's credentials in an agent's hands propose nothing
// through this server.
// refs, when set, adds a ref argument to the record tools. outcomes, when
// set, follows each proposed operation to its outcome.
func registerDelivery(server *mcpsdk.Server, api DeliveryAPI, writes bool, refs RecordReader, reads DeliveryReads, outcomes *deliveryWatch) {
	addTool(server, &mcpsdk.Tool{
		Name:        "pacto_delivery_operation_types",
		Annotations: readOnly(true),
		Description: "List the operation types you may propose, among them the day-2 types restart, scale-override, rotate-secret, pause and resume, " +
			"as one compact row each (id, facet, who may raise it and one line), or with type set " +
			"describe that one: what it checks, when a person is needed, how it is undone and its digest. Read-only." + noApprove,
		InputSchema: inputSchema(map[string]property{"type": {Type: "string", Description: "Type id to describe, e.g. delivery.pacto.trianalab.io/promote; empty lists them all"}}, nil),
	}, func(_ context.Context, _ *mcpsdk.CallToolRequest, a struct {
		Type string `json:"type"`
	}) (*mcpsdk.CallToolResult, any, error) {
		if a.Type == "" {
			r, err := jsonResult(typeRows())
			return r, nil, err
		}
		t, ok := delivery.TypeByID(a.Type)
		if !ok {
			return nil, nil, refusal.New(refusal.UnknownType, "type", fmt.Sprintf("unknown operation type %q; see `pacto delivery types`", a.Type))
		}
		r, err := jsonResult(struct {
			delivery.OperationType
			Digest string `json:"digest"`
		}{t, t.Digest()})
		return r, nil, err
	})
	addTool(server, &mcpsdk.Tool{
		Name:        "pacto_delivery_operation_plan",
		Annotations: readOnly(true),
		Description: "Plan an operation without doing it: the intent digest, the running version, the predicted " +
			"verdicts of every gate, whether a person must decide, the one question they would be asked and, when a consumer " +
			"running there does not accept the new version, the order: which consumer must move first and the verified " +
			"version of it to promote. next says in plain words what proposing it leads to: which teams must sign, that an " +
			"agent cannot answer and the operation is then Held, and what happens at the approval deadline. A Rejected plan " +
			"asks nobody anything; its failing verdict says what to do first. With service, environment and a sha256 to instead of a Stage, on a hub, " +
			"members answers the placement over its members (which members, from a signed placement rule (policy), confirmed by a person's signed request " +
			"(advertised) or only the environments they take requests for (unconfirmed)), each member's state, asOf and completeness, and next, the command a person runs to sign the requests. " +
			"Day-2 types (restart, scale-override, rotate-secret, pause, resume) change what runs now and never what is declared; " +
			"break-glass is the only way to elevate; never edit RBAC directly. " +
			"Read-only." + checkedPass + manifestsNote + provisionNote + noApprove,
		InputSchema: requestSchema(),
	}, func(ctx context.Context, _ *mcpsdk.CallToolRequest, a requestArgs) (*mcpsdk.CallToolResult, any, error) {
		req, err := a.request()
		if err != nil {
			return nil, nil, err
		}
		p, err := api.Plan(ctx, req)
		return resultOrError(p, err)
	})
	addTool(server, &mcpsdk.Tool{
		Name:        "pacto_delivery_get",
		Annotations: readOnly(true),
		Description: "Read an operation: phase, outcome, verdicts and the question a person is asked while it is held. While it " +
			"is held, next says what happens if nobody decides by the approval deadline; on a provision that concluded Succeeded, next says it was " +
			"handed off, not yet reported: the intent was recorded, not that the resource exists. An operation of this cluster read before it " +
			"concludes is followed: a subscriber to pacto://changes/delivery is told when it does." + clusterDoc + " Read-only." + checkedPass + noApprove,
		InputSchema: clusterNameSchema(),
	}, deliveryGetHandler(api, reads, outcomes))
	addTool(server, &mcpsdk.Tool{
		Name:        "pacto_delivery_candidates",
		Annotations: readOnly(true),
		Description: "List the versions a Stage may be promoted to, newest first: every version its candidate source offers " +
			"that pacto publish published, with its digest, the version its contract declares and the digest the Stage runs " +
			"now. Pass one of them as to when you plan; note says why the list is empty. Read-only." + noApprove,
		InputSchema: stageSchema(),
	}, func(ctx context.Context, _ *mcpsdk.CallToolRequest, a stageArgs) (*mcpsdk.CallToolResult, any, error) {
		c, err := api.Candidates(ctx, a.Namespace, a.Stage)
		return resultOrError(c, err)
	})
	addTool(server, &mcpsdk.Tool{
		Name:        "pacto_delivery_explain",
		Annotations: readOnly(true),
		Description: "Explain an operation: what was asked, where it is, every gate verdict with its citation (for a health " +
			"check, the exact query with absolute time bounds) and how to run that citation again, plus the Stage as it is now, " +
			"its last re-check and what must move first when the plan found one." + clusterDoc + " Read-only." + checkedPass + noApprove,
		InputSchema: clusterNameSchema(),
	}, func(ctx context.Context, _ *mcpsdk.CallToolRequest, a clusterNameArgs) (*mcpsdk.CallToolResult, any, error) {
		return resultOrError(explanationIn(ctx, api, reads, a))
	})
	registerHistoryReads(server, api, reads)
	registerDeliveryLogs(server, api)
	addTool(server, &mcpsdk.Tool{
		Name:        "pacto_delivery_record_verify",
		Annotations: readOnly(true),
		Description: "Verify every signed record of a Stage's stream against the trust config this server was started with and " +
			"check the chain from seq 1 to the head the Stage names: ok, the records, problems and what did not verify, plus the " +
			"eval runners' own signatures on the verdicts each record keeps (who ran each exam, checked against the runner keys of the trust config), and the " +
			"cosign command that checks one record without Pacto. Leave stage empty to verify every Stage's stream in the " +
			"namespace (or, with no namespace, every Stage you can list); a Stage with no records does not verify." + refDoc(refs) + " Read-only." + noApprove,
		InputSchema: withRef(auditSchema(), refs),
	}, func(ctx context.Context, _ *mcpsdk.CallToolRequest, a struct {
		stageArgs
		Ref string `json:"ref"`
	}) (*mcpsdk.CallToolResult, any, error) {
		if a.Ref != "" {
			return recordAtTool(ctx, refs, a.Ref, a.Namespace != "" || a.Stage != "")
		}
		if a.Stage == "" {
			return resultOrError(api.VerifyAll(ctx, a.Namespace))
		}
		v, err := api.VerifyRecords(ctx, a.Namespace, a.Stage)
		return resultOrError(v, err)
	})
	addTool(server, &mcpsdk.Tool{
		Name:        "pacto_delivery_record_get",
		Annotations: readOnly(true),
		Description: "Read one signed record of a Stage's stream by its id (a history line's record): the change, who asked and " +
			"approved with how each was classified and what let each approver decide, every verdict with its citation and how to run it again, and whether its signature was checked against " +
			"the trust config." + refDoc(refs) + clusterDoc + " Read-only." + noApprove,
		InputSchema: withRef(inputSchema(map[string]property{
			"namespace": {Type: "string", Description: "Namespace of the Stage"},
			"stage":     {Type: "string", Description: "Stage name"},
			"record":    {Type: "string", Description: "The record id (sha256:...) as a history line names it, or its first 19 characters when only one record starts with them"},
			"cluster":   clusterProperty,
		}, []string{"namespace", "stage", "record"}), refs),
	}, func(ctx context.Context, _ *mcpsdk.CallToolRequest, a recordGetArgs) (*mcpsdk.CallToolResult, any, error) {
		if a.Ref != "" {
			return recordAtTool(ctx, refs, a.Ref, a != recordGetArgs{Ref: a.Ref})
		}
		if a.Namespace == "" || a.Stage == "" || a.Record == "" {
			return nil, nil, refusal.New(refusal.ArgumentInvalid, "ref", "pass namespace, stage and record, or ref")
		}
		return resultOrError(recordIn(ctx, api, reads, a))
	})
	addTool(server, &mcpsdk.Tool{
		Name:        "pacto_delivery_lifecycle",
		Annotations: readOnly(true),
		Description: "Follow one version of a service through delivery, by artifact digest, contract version or contract digest: " +
			"whether pacto publish published it (Flux or the registry watch verified its signature) and, on each Stage you can see, when it arrived, was " +
			"verified, re-checked, rolled back or left, each from its signed record or the Operation's unsigned status. asOf and " +
			"completeness say how much was read. Read-only." + noApprove,
		InputSchema: inputSchema(map[string]property{
			"service":   {Type: "string", Description: "The service the version belongs to"},
			"domain":    {Type: "string", Description: "Its registry domain; with none, its Stages in every domain match"},
			"namespace": {Type: "string", Description: "Only the Stages in this namespace; empty reads every namespace you can list"},
			"digest":    {Type: "string", Description: "The artifact digest Stages point at (one of digest, version or contract)"},
			"version":   {Type: "string", Description: "The version its contract declares (one of digest, version or contract)"},
			"contract":  {Type: "string", Description: "Its contract: a manifest digest or a digest-pinned reference (one of digest, version or contract)"},
		}, []string{"service"}),
	}, func(ctx context.Context, _ *mcpsdk.CallToolRequest, a struct {
		Service   string `json:"service"`
		Domain    string `json:"domain"`
		Namespace string `json:"namespace"`
		Digest    string `json:"digest"`
		Version   string `json:"version"`
		Contract  string `json:"contract"`
	}) (*mcpsdk.CallToolResult, any, error) {
		l, err := api.Lifecycle(ctx, delivery.LifecycleQuery{Namespace: a.Namespace, Service: a.Service, Domain: a.Domain,
			Digest: a.Digest, Version: a.Version, Contract: a.Contract})
		return resultOrError(l, err)
	})
	registerDeliveryStatus(server, api, writes)
	if writes {
		registerDeliveryWrites(server, api, outcomes)
	}
}

// deliveryWritesInstructions name the write tools where the caller's identity
// registers them, so an agent finds the propose step without a catalog.
const deliveryWritesInstructions = "For your identity this server serves pacto_delivery_operation_propose, which proposes a plan by its intent digest, " +
	"and pacto_delivery_cancel, which withdraws a proposal that has not run. Neither approves: a plan whose floor needs a person is Held until one decides."

// noProposeNote ends a status answer on a server that registered no write
// tools, so its offers are not read as something this server can do.
const noProposeNote = "; this MCP server registers no propose tool for your identity; a person proposes from the CLI or the dashboard"

// deliveryGetHandler answers pacto_delivery_get. An operation the agent
// reads while it runs, one the promoter raised among them, is one it
// follows: its outcome comes as it would for one it proposed, read with
// this server's own credential.
func deliveryGetHandler(api DeliveryAPI, reads DeliveryReads, outcomes *deliveryWatch) mcpsdk.ToolHandlerFor[clusterNameArgs, any] {
	return func(ctx context.Context, _ *mcpsdk.CallToolRequest, a clusterNameArgs) (*mcpsdk.CallToolResult, any, error) {
		op, err := operationIn(ctx, api, reads, a)
		if err != nil {
			return nil, nil, err
		}
		if outcomes != nil && a.Cluster == "" && op != nil && op.Status.Phase != delivery.PhaseConcluded {
			outcomes.track(ctx, op, "")
		}
		return resultOrError(delivery.AnswerOperation(op), nil)
	}
}

func registerDeliveryStatus(server *mcpsdk.Server, api DeliveryAPI, writes bool) {
	addTool(server, &mcpsdk.Tool{
		Name:        "pacto_delivery_status",
		Annotations: readOnly(true),
		Description: "Where each Stage of one service you may read stands: the version and contract each runs, whether it is " +
			"verified and still watched after release (the newest re-check with its verdicts and citations), its Ready condition with " +
			"what fixes it, the manager that applies each Stage's workloads (applier, observed, with evidence and asOf), " +
			"which must read Adopted or Unmanaged for a promote, its candidate, frozen or auto-hold, changes waiting for a person, its level, and offers: each action " +
			"(promote, unfreeze, freeze, undo) with whether you may ask for it and why. With why it also plans the promote of each " +
			"candidate, not proposed, and says what holds it back. The answer carries asOf and completeness: a partial answer means " +
			"Stages you cannot list may exist. Rows are in promotion order, from each Stage's spec.candidates, and each names its " +
			"upstream; cycles are named in note. Each row's state is the one the dashboard board counts it in, or unknown when the " +
			"Stage's operations could not be read. A Stage reads paused first when the promoter is down or degraded, with paused naming why " +
			"and asOf: PromoterNotSeen (its heartbeat Lease is stale, or missing because the promoter is down, predates the heartbeat or " +
			"runs in another namespace than the one read), PromoterUnknown (the heartbeat cannot be read or is in the future), " +
			"RegistryUnreachable or WatchFailed (the promoter runs but cannot see the registry or a watch, so it may act on stale state). " +
			"Its other fields may be stale, and a heartbeat that cannot be read is never running. Read-only." + checkedPass + noApprove,
		InputSchema: inputSchema(map[string]property{
			"service":   {Type: "string", Description: "The service whose Stages to show"},
			"domain":    {Type: "string", Description: "Its registry domain; with none, its Stages in every domain match"},
			"namespace": {Type: "string", Description: "Only the Stages in this namespace; empty reads every namespace you can list"},
			"why":       {Type: "boolean", Description: "Also plan the promote of each Stage's candidate (proposing nothing) and say what holds it back"},
		}, []string{"service"}),
	}, func(ctx context.Context, _ *mcpsdk.CallToolRequest, a struct {
		Service   string `json:"service"`
		Domain    string `json:"domain"`
		Namespace string `json:"namespace"`
		Why       bool   `json:"why"`
	}) (*mcpsdk.CallToolResult, any, error) {
		s, err := api.Status(ctx, delivery.StatusQuery{Namespace: a.Namespace, Service: a.Service, Domain: a.Domain, Why: a.Why})
		if err == nil && !writes {
			s.Note += noProposeNote
		}
		return resultOrError(s, err)
	})
}

func registerDeliveryWrites(server *mcpsdk.Server, api DeliveryAPI, outcomes *deliveryWatch) {
	addTool(server, &mcpsdk.Tool{
		Name:        "pacto_delivery_operation_propose",
		Annotations: writes(false, false, true),
		Description: "Propose an operation on a Stage (a member request is refused with MemberRequestNeedsPerson and the command a person runs). Pass the intent_digest from your plan with the same to, reason and on_behalf_of: " +
			"the digest binds them and the Stage's state, so if one differs or anything moved since, it fails with PlanStale, " +
			"says which parameter differs when it can tell, and returns the fresh plan instead of proposing something you did " +
			"not review. Follow the pacto_promote prompt." + provisionNote + noApprove,
		InputSchema: requestSchema("intent_digest", "name"),
	}, func(ctx context.Context, _ *mcpsdk.CallToolRequest, a requestArgs) (*mcpsdk.CallToolResult, any, error) {
		req, err := a.request()
		if err == nil && req.MemberMode() {
			err = needsPerson(ctx, api, req)
		}
		if err != nil {
			return nil, nil, err
		}
		op, plan, err := api.Propose(ctx, req)
		if err != nil && plan.IntentDigest != "" {
			// PlanStale (or a refused create) after planning: hand back the fresh plan.
			r, ok := asRefusal(err)
			if !ok {
				r = failed("pacto_delivery_operation_propose", refusal.Cause(ctx, err))
			}
			return refusedWith(r, "plan", plan, struct {
				Error string              `json:"error"`
				Plan  delivery.PlanAnswer `json:"plan"`
			}{refusal.Cause(ctx, err), plan})
		}
		if err != nil {
			return nil, nil, err
		}
		if outcomes != nil && op != nil {
			outcomes.track(ctx, op, a.CorrelationID)
		}
		return resultOrError(struct {
			Operation *delivery.OperationObject `json:"operation"`
			Plan      delivery.PlanAnswer       `json:"plan"`
			// Outcome says where the agent learns how the operation ends.
			Outcome string `json:"outcome,omitempty"`
		}{op, plan, outcomes.outcomePath(op, a.CorrelationID)}, nil)
	})
	addTool(server, &mcpsdk.Tool{
		Name:        "pacto_delivery_cancel",
		Annotations: writes(false, false, true),
		Description: "Cancel an operation that has not moved the pointer yet. Once it has, cancel is refused: propose a rollback. " +
			"See the pacto_investigate prompt." + noApprove,
		InputSchema: nameSchema(),
	}, func(ctx context.Context, _ *mcpsdk.CallToolRequest, a nameArgs) (*mcpsdk.CallToolResult, any, error) {
		err := api.Cancel(ctx, a.Namespace, a.Name)
		return resultOrError(map[string]string{"cancelRequested": a.Namespace + "/" + a.Name}, err)
	})
}

func resultOrError(v any, err error) (*mcpsdk.CallToolResult, any, error) {
	if err != nil {
		return nil, nil, err
	}
	r, err := jsonResult(v)
	return r, nil, err
}

type requestArgs struct {
	Namespace string `json:"namespace"`
	Stage     string `json:"stage"`
	// Service, Environment and Members name a member request: no Stage.
	Service     string   `json:"service"`
	Environment string   `json:"environment"`
	Members     []string `json:"members"`
	Type        string   `json:"type"`
	To          string   `json:"to"`
	From        string   `json:"from"`
	Undoes      string   `json:"undoes"`
	Reason      string   `json:"reason"`
	OnBehalfOf  string   `json:"on_behalf_of"`
	// CorrelationID ties the change to an incident or another change.
	CorrelationID string `json:"correlation_id"`
	IntentDigest  string `json:"intent_digest"`
	Name          string `json:"name"`
	// CauseVerdict is a verdict the caller cites as its cause, as JSON.
	CauseVerdict string `json:"cause_verdict"`
	// The restore of a delivery.pacto.trianalab.io/restore; a backup
	// names only its configuration.
	RestoreConfiguration   string `json:"restore_configuration"`
	RestoreSnapshot        string `json:"restore_snapshot"`
	RestorePointInTime     string `json:"restore_point_in_time"`
	RestoreTargetNamespace string `json:"restore_target_namespace"`
	// The configuration of a delivery.pacto.trianalab.io/delete-data.
	DeleteDataConfiguration string `json:"delete_data_configuration"`
	// The day-2 parameters (AdmitDay2 checks each type's closed set).
	Replicas       *int32 `json:"replicas"`
	ExpiresAt      string `json:"expires_at"`
	Claim          string `json:"claim"`
	Key            string `json:"key"`
	Role           string `json:"role"`
	Minutes        int32  `json:"minutes"`
	IdempotencyKey string `json:"idempotency_key"`
}

// errStageOrMembers refuses a request that names a Stage and members, or
// neither.
var errStageOrMembers = errors.New(string(refusal.StageOrMembers) + ": name namespace and stage for a Stage in this cluster, " +
	"or service and environment (and optionally members) to plan over a hub's members, not both")

// errNoNamespace refuses a Stage named without its namespace.
var errNoNamespace = errors.New(string(refusal.StageOrMembers) + ": name the namespace of the Stage with namespace")

// day2Params are a day-2 operation's parameters, or nil when none is set.
func (a requestArgs) day2Params() *delivery.Params {
	if a.Replicas == nil && a.ExpiresAt == "" && a.Claim == "" && a.Key == "" && a.Role == "" && a.Minutes == 0 {
		return nil
	}
	return &delivery.Params{Replicas: a.Replicas, ExpiresAt: a.ExpiresAt, Claim: a.Claim, Key: a.Key, Role: a.Role, Minutes: a.Minutes}
}

// qualifiedType is t with a short name (provision) read as its full id,
// as pacto delivery plan --type reads it.
func qualifiedType(t string) string {
	if t == "" || strings.Contains(t, "/") {
		return t
	}
	return "delivery.pacto.trianalab.io/" + t
}

func (a requestArgs) request() (delivery.Request, error) {
	req := delivery.Request{Namespace: a.Namespace, Stage: a.Stage, Service: a.Service, Environment: a.Environment, Members: a.Members,
		Type: qualifiedType(a.Type), To: a.To, From: a.From, Undoes: a.Undoes,
		Reason: a.Reason, CorrelationID: a.CorrelationID, OnBehalfOf: a.OnBehalfOf, IntentDigest: a.IntentDigest, Name: a.Name,
		IdempotencyKey: a.IdempotencyKey, Params: a.day2Params()}
	if (a.Stage == "") != req.MemberMode() || a.Stage != "" && (a.Service != "" || a.Environment != "" || len(a.Members) > 0) {
		return req, errStageOrMembers
	}
	if a.Stage != "" && a.Namespace == "" {
		return req, errNoNamespace
	}
	if a.RestoreConfiguration != "" || a.RestoreSnapshot != "" || a.RestorePointInTime != "" || a.RestoreTargetNamespace != "" {
		req.Restore = &delivery.RestoreParams{Configuration: a.RestoreConfiguration, Snapshot: a.RestoreSnapshot,
			PointInTime: a.RestorePointInTime, TargetNamespace: a.RestoreTargetNamespace}
	}
	if a.DeleteDataConfiguration != "" {
		req.DeleteData = &delivery.DeleteDataParams{Configuration: a.DeleteDataConfiguration}
	}
	if a.CauseVerdict != "" {
		var v delivery.Verdict
		if err := json.Unmarshal([]byte(a.CauseVerdict), &v); err != nil {
			return req, refusal.New(refusal.ArgumentInvalid, "cause_verdict", "cause_verdict is not a verdict: "+err.Error())
		}
		req.Cause = &delivery.Cause{Verdict: &v}
	}
	return req, nil
}

// needsPerson refuses req, a member request, with the command a person runs:
// the plan's own when it offers one (the hub's registry in it), else the
// command with the registry to fill in. A plan that fails is its refusal.
func needsPerson(ctx context.Context, api DeliveryAPI, req delivery.Request) error {
	const why = "a member request is signed by a person, never by an agent"
	p, err := api.Plan(ctx, req)
	switch {
	case err != nil:
		return err
	case p.Members != nil && p.Members.Next != "":
		return &delivery.HubRefusalError{Code: refusal.MemberRequestNeedsPerson, Why: why, Next: "a person runs: " + p.Members.Next}
	}
	return delivery.HubRefusal(refusal.MemberRequestNeedsPerson, why, req, "")
}

// requestSchema is the plan input, plus the extra propose-only fields.
func requestSchema(extra ...string) map[string]any {
	props := map[string]property{
		"namespace": {Type: "string", Description: "Namespace of the Stage"},
		"stage":     {Type: "string", Description: "Stage name; give either namespace and stage, or service and environment"},
		"service":   {Type: "string", Description: "Member mode, on a hub: the service to promote on its members, with environment and no stage"},
		"environment": {Type: "string", Description: "Member mode: the environment to promote the service in; the answer's members says which members it is " +
			"placed on, where that placement came from (policy, advertised or unconfirmed) and what each member did with the newest request"},
		"members": {Type: "array", Items: "string", Description: "Member mode: the member uids to plan for; empty is every placed member"},
		"type":    {Type: "string", Description: "Operation type, its id or short name such as provision (default delivery.pacto.trianalab.io/promote); delivery.pacto.trianalab.io/provision plans the resources the running revision asks of its offerings; delivery.pacto.trianalab.io/restore brings back a configuration's backup (restore_* fields); delivery.pacto.trianalab.io/backup takes one now (restore_configuration); delete-data deletes what a retire kept (delete_data_configuration)"},
		"to": {Type: "string", Description: "The version to move to: a version (3.0.0), a tag or an artifact digest (sha256:...). " +
			"A version or tag must name exactly one version pacto publish published that this Stage may take, or it is refused; " +
			"pacto_delivery_candidates lists them. For an autonomy operation, the level; for a provision, a contract reference (<repository>@sha256:<digest>, defaults to the revision running on the Stage)"},
		"from":         {Type: "string", Description: "Digest the Stage runs now (defaults to its pointer); for a provision, the contract reference the last provision handed off (its default)"},
		"undoes":       {Type: "string", Description: "For a rollback: the name of the operation it undoes"},
		"reason":       {Type: "string", Description: "Why, for the record"},
		"on_behalf_of": {Type: "string", Description: "The person an agent acts for, as the Kubernetes username the cluster authenticates them as (what kubectl auth whoami prints for them, any OIDC prefix included); asserted, not verified; required when an agent proposes, never a service account or other system user, and that person may not approve the change"},
		"correlation_id": {Type: "string", Description: "An id that ties this change to an incident or another change, such as a ticket " +
			"(at most 128 printable ASCII characters). Not part of the intent digest; pacto_delivery_history filters by it"},
		"cause_verdict": {Type: "string", Description: "A verdict you cite as the cause, as JSON (a verdict from pacto_delivery_explain); " +
			"the promoter runs it again and refuses a cause that does not hold"},
		"restore_configuration": {Type: "string", Description: "For a restore or a backup: the configuration whose offering keeps the backup (backup or postgresql)"},
		"restore_snapshot":      {Type: "string", Description: "For a restore: the backup or snapshot to restore; with neither it nor restore_point_in_time, the newest"},
		"restore_point_in_time": {Type: "string", Description: "For a restore: the moment to restore to (RFC 3339), for an offering that keeps a continuous log"},
		"restore_target_namespace": {Type: "string", Description: "For a restore: where to restore; empty is the namespace the backup came from. " +
			"Only a person names a new namespace; an existing other namespace is refused (RestoreNotAllowed). A restore that replaces objects lists them and asks a person (DestructiveNeedsPerson)"},
		"delete_data_configuration": {Type: "string", Description: "For delete-data: the retired configuration whose kept objects to delete; only a person approves it"},
		"replicas":                  {Type: "integer", Description: "scale-override: the temporary replica count (0 to 1000)"},
		"expires_at":                {Type: "string", Description: "scale-override: when it is reverted (RFC 3339, at most 7 days ahead)"},
		"claim":                     {Type: "string", Description: "rotate-secret: the secrets-store offering claim; omit to rotate every secrets-store claim of the service"},
		"key":                       {Type: "string", Description: "rotate-secret: the key of the claim to rotate, never a value; omit to rotate every key of the claim"},
		// No enum: the core refuses a role outside the set with ParameterOutOfRange,
		// as the CLI and the dashboard answer it; a schema enum would refuse it
		// first with ArgumentInvalid, a second code for one mistake.
		"role": {Type: "string", Description: "break-glass: the fixed role to elevate to in the Stage's namespace, " +
			strings.Join(delivery.BreakGlassRoles, " or ")},
		"minutes":         {Type: "integer", Description: "break-glass: how long the elevation lasts, in minutes: at least 10 (the shortest token the apiserver issues) and at most the installation's window"},
		"idempotency_key": {Type: "string", Description: "day-2 types: a retry with the same key on the same Stage does nothing"},
	}
	for _, e := range extra {
		switch e {
		case "intent_digest":
			props[e] = property{Type: "string", Description: "The intent digest from your plan"}
		case "name":
			props[e] = property{Type: "string", Description: "Operation name (generated when empty)"}
		}
	}
	return inputSchema(props, nil)
}

type stageArgs struct {
	Namespace string `json:"namespace"`
	Stage     string `json:"stage"`
	Digest    string `json:"digest"`
}

// stageSchema is a Stage input, with digest and cluster for blame.
func stageSchema(extra ...string) map[string]any {
	props := map[string]property{
		"namespace": {Type: "string", Description: "Namespace of the Stage"},
		"stage":     {Type: "string", Description: "Stage name"},
	}
	if len(extra) > 0 {
		props["digest"] = property{Type: "string", Description: "The version (sha256:...) to blame; defaults to the one the Stage runs"}
		props["cluster"] = clusterProperty
	}
	return inputSchema(props, []string{"namespace", "stage"})
}

type historyArgs struct {
	Namespace     string `json:"namespace"`
	Stage         string `json:"stage"`
	Since         string `json:"since"`
	Until         string `json:"until"`
	Service       string `json:"service"`
	Domain        string `json:"domain"`
	Cause         string `json:"cause"`
	CorrelationID string `json:"correlation_id"`
	At            string `json:"at"`
	Cluster       string `json:"cluster"`
}

// historySchema is the audit schema plus a time window and, for a walk, a
// service.
func historySchema() map[string]any {
	return inputSchema(map[string]property{
		"namespace": {Type: "string", Description: "Namespace of the Stage; empty with no stage walks every namespace you can list"},
		"stage":     {Type: "string", Description: "Stage name; empty walks every Stage"},
		"since":     {Type: "string", Description: "RFC 3339 time, or a duration before now such as 2h; only changes at or after it"},
		"until":     {Type: "string", Description: "RFC 3339 time, or a duration before now such as 30m; only changes at or before it"},
		"cause": {Type: "string", Description: "Only changes whose cause (reason, operation or cited verdict) names this text, ignoring case; " +
			"it narrows the timeline too"},
		"correlation_id": {Type: "string", Description: "Only changes with exactly this correlation id; it narrows the timeline too"},
		"service":        {Type: "string", Description: "Without a stage: only the Stages of this service"},
		"domain":         {Type: "string", Description: "With service: its registry domain; with none, its Stages in every domain match"},
		"at": {Type: "string", Description: "Past RFC 3339 time, or a duration before now such as 2h: answer which revision each Stage ran at " +
			"that time instead of listing changes; it takes no since, until, cause or correlation_id"},
		"cluster": clusterProperty,
	}, nil)
}

// registerHistoryReads adds the history, blame and undo plan tools, which
// read another cluster through the dashboard's route when cluster is set.
func registerHistoryReads(server *mcpsdk.Server, api DeliveryAPI, reads DeliveryReads) {
	addTool(server, &mcpsdk.Tool{
		Name:        "pacto_delivery_history",
		Annotations: readOnly(true),
		Description: "List what happened on a Stage. With the recorder installed it is read from the Stage's signed records in the " +
			"registry (source records), plus the operations not recorded yet; otherwise from the operations still in the cluster " +
			"(source status, always partial). The answer says asOf, completeness, problems (missing seqs, forks, hidden changes) " +
			"and what was unreadable: when completeness is partial, a change missing from it may still have happened. Leave stage " +
			"empty to walk every Stage in the namespace (or, with no namespace, every Stage you can list) for a fleet audit; that " +
			"answer is complete only when every Stage was read and every history is complete. Pass since and until (an RFC 3339 " +
			"time or a duration before now such as 2h) to list the changes around a time, such as the hour before a problem " +
			"started; a change running across that time, or whose time is unknown, is always listed. Pass cause (text in the " +
			"cause's reason, operation or cited verdict, ignoring case) or correlation_id (exact) to keep only the changes tied " +
			"to an incident; both narrow the timeline too. A line with no record carries a cause read from the Operation, " +
			"unsigned. A line from a record carries impact, the pacto.impact verdict that record holds: it is signed only when " +
			"the history is verified, and a line read from an Operation's status has none. revisions maps each artifact digest " +
			"named to its fleet revision key, derived from the contract's digest and name and not checked against a fleet; an " +
			"artifact that could not be read, or whose contract names another service than the Stage, has none. Pass at (the " +
			"same forms as since) to ask which revision each Stage ran at that time instead: each Stage says state known (a " +
			"signed record names it and nothing after it is missing or unsigned), partial (a record names it, but a later move may " +
			"be missing, is not signed or the signatures were not checked) or unknown (no record before that time, or the Stage " +
			"could not be read), with the version, owner, business domain and derived revision key its contract declares; the " +
			"answer is complete only when every Stage is known and every namespace was read." + clusterDoc + " Read-only." + noApprove,
		InputSchema: historySchema(),
	}, func(ctx context.Context, _ *mcpsdk.CallToolRequest, a historyArgs) (*mcpsdk.CallToolResult, any, error) {
		if a.Cluster != "" {
			return clusterHistory(ctx, reads, a)
		}
		return historyTool(ctx, api, a)
	})
	addTool(server, &mcpsdk.Tool{
		Name:        "pacto_delivery_blame",
		Annotations: readOnly(true),
		Description: "Say who put a version in place on a Stage (by default the one it runs): the newest change that moved the " +
			"Stage to it, who asked and how they were classified, on whose behalf (asserted), why, who approved with what let them decide " +
			"and what every gate said, from the records. " +
			"No change with completeness partial means unknown, never nobody. revision is the digest's fleet revision key, derived " +
			"from the contract's digest and name and not checked against a fleet; it is empty when the artifact could not be read " +
			"or names another service than the Stage." + clusterDoc + " Read-only." + noApprove,
		InputSchema: stageSchema("digest"),
	}, func(ctx context.Context, _ *mcpsdk.CallToolRequest, a struct {
		stageArgs
		Cluster string `json:"cluster"`
	}) (*mcpsdk.CallToolResult, any, error) {
		if a.Cluster != "" {
			var b struct {
				delivery.Blame
				Revisions map[string]string `json:"revisions"`
			}
			err := clusterRead(ctx, reads, "blame", url.Values{"namespace": {a.Namespace}, "stage": {a.Stage}, "digest": {a.Digest}, "cluster": {a.Cluster}}, &b)
			return resultOrError(delivery.BlameAnswer{Blame: &b.Blame, Revision: b.Revisions[b.Digest]}, err)
		}
		b, err := api.BlameWithRevision(ctx, a.Namespace, a.Stage, a.Digest)
		return resultOrError(b, err)
	})
	addTool(server, &mcpsdk.Tool{
		Name:        "pacto_delivery_undo_plan",
		Annotations: readOnly(true),
		Description: "Plan how to undo an operation and propose nothing: a rollback bound to it when it is the change the Stage " +
			"runs now, a promote back to the version it replaced when something changed since (every gate runs), or nothing " +
			"when it moved nothing. To act, review the plan and propose it yourself with its intent digest." + clusterDoc + " Read-only." + noApprove,
		InputSchema: inputSchema(map[string]property{
			"namespace": {Type: "string", Description: "Namespace of the operation"},
			"name":      {Type: "string", Description: "Operation name"},
			"stage":     {Type: "string", Description: "Its Stage, needed only when the Operation was deleted and must be found in the records"},
			"cluster":   clusterProperty,
		}, []string{"namespace", "name"}),
	}, func(ctx context.Context, _ *mcpsdk.CallToolRequest, a struct {
		Namespace string `json:"namespace"`
		Name      string `json:"name"`
		Stage     string `json:"stage"`
		Cluster   string `json:"cluster"`
	}) (*mcpsdk.CallToolResult, any, error) {
		if a.Cluster != "" {
			var u delivery.Undo
			return resultOrError(&u, clusterRead(ctx, reads, "undo", url.Values{"namespace": {a.Namespace}, "name": {a.Name}, "stage": {a.Stage}, "cluster": {a.Cluster}}, &u))
		}
		u, err := api.Undo(ctx, a.Namespace, a.Name, a.Stage)
		return resultOrError(u, err)
	})
}

// clusterDoc says how a read tool reads another cluster.
const clusterDoc = " Pass cluster (a cluster id as pacto_delivery_inbox or pacto_delivery_environments names it) to read a Stage or change " +
	"of another cluster this server reads: it is answered through the dashboard's route, reviewed for you in that cluster, and only read. " +
	"A history walk (no stage) reads this server's own cluster only."

// clusterProperty is the cluster argument of the read tools that take one.
var clusterProperty = property{Type: "string", Description: "The cluster id of the Stage or change, as a multi-cluster answer names it; empty for this server's own cluster"}

// clusterRead reads another cluster through the dashboard's route, in
// process, with the caller's own identity, into out: the tool answers in the
// shape it answers its own cluster in.
func clusterRead(ctx context.Context, reads DeliveryReads, route string, q url.Values, out any) error {
	if reads == nil {
		return refusal.New(refusal.ArgumentInvalid, "cluster", "this server reads no other cluster")
	}
	body, err := reads(ctx, route, q)
	if err != nil {
		return err
	}
	return json.Unmarshal(body, out)
}

// clusterNameArgs name an operation, in another cluster when Cluster is set.
type clusterNameArgs struct {
	nameArgs
	Cluster string `json:"cluster"`
}

func clusterNameSchema() map[string]any {
	return inputSchema(map[string]property{
		"namespace": {Type: "string", Description: "Namespace of the operation"},
		"name":      {Type: "string", Description: "Operation name"},
		"cluster":   clusterProperty,
	}, []string{"namespace", "name"})
}

// operationRoute is the route of a's operation.
func operationRoute(a clusterNameArgs) string {
	return "operations/" + url.PathEscape(a.Namespace) + "/" + url.PathEscape(a.Name)
}

// explanationIn explains a's operation, in its cluster.
func explanationIn(ctx context.Context, api DeliveryAPI, reads DeliveryReads, a clusterNameArgs) (*delivery.Explanation, error) {
	if a.Cluster == "" {
		return api.Explain(ctx, a.Namespace, a.Name)
	}
	var b struct {
		Explanation *delivery.Explanation `json:"explanation"`
	}
	return b.Explanation, clusterRead(ctx, reads, operationRoute(a), url.Values{"cluster": {a.Cluster}}, &b)
}

type recordGetArgs struct {
	Namespace string `json:"namespace"`
	Stage     string `json:"stage"`
	Record    string `json:"record"`
	Ref       string `json:"ref"`
	Cluster   string `json:"cluster"`
}

// recordIn reads a's record, in its Stage's cluster.
func recordIn(ctx context.Context, api DeliveryAPI, reads DeliveryReads, a recordGetArgs) (*delivery.RecordView, error) {
	if a.Cluster == "" {
		return api.Record(ctx, a.Namespace, a.Stage, a.Record)
	}
	var r delivery.RecordView
	return &r, clusterRead(ctx, reads, "record", url.Values{"namespace": {a.Namespace}, "stage": {a.Stage}, "id": {a.Record}, "cluster": {a.Cluster}}, &r)
}

// operationIn reads a's operation, in its cluster.
func operationIn(ctx context.Context, api DeliveryAPI, reads DeliveryReads, a clusterNameArgs) (*delivery.OperationObject, error) {
	if a.Cluster == "" {
		return api.Get(ctx, a.Namespace, a.Name)
	}
	var b struct {
		Operation *delivery.OperationObject `json:"operation"`
	}
	return b.Operation, clusterRead(ctx, reads, operationRoute(a), url.Values{"cluster": {a.Cluster}}, &b)
}

// clusterHistory answers pacto_delivery_history for one Stage of another
// cluster, in the shape a Stage of this one answers in. ponytail: one page
// of the route's largest (200 changes); entriesPage says when there are more.
func clusterHistory(ctx context.Context, reads DeliveryReads, a historyArgs) (*mcpsdk.CallToolResult, any, error) {
	if a.Namespace == "" || a.Stage == "" || a.Service != "" || a.Domain != "" {
		return nil, nil, refusal.New(refusal.ArgumentInvalid, "cluster", "cluster reads one Stage: pass namespace and stage, and no service or domain")
	}
	q := url.Values{"namespace": {a.Namespace}, "stage": {a.Stage}, "cluster": {a.Cluster}, "limit": {"200"}}
	for k, v := range map[string]string{"since": a.Since, "until": a.Until, "cause": a.Cause, "correlationID": a.CorrelationID, "at": a.At} {
		if v != "" {
			q.Set(k, v)
		}
	}
	var b struct {
		Histories []struct {
			delivery.History
			EntriesPage json.RawMessage `json:"entriesPage"`
		} `json:"histories"`
		At        *delivery.AtAnswer `json:"at"`
		Revisions map[string]string  `json:"revisions"`
	}
	if err := clusterRead(ctx, reads, "history", q, &b); err != nil {
		return nil, nil, err
	}
	if a.At != "" {
		return resultOrError(b.At, nil)
	}
	h := b.Histories[0]
	return resultOrError(struct {
		delivery.HistoryAnswer
		EntriesPage json.RawMessage `json:"entriesPage"`
	}{delivery.HistoryAnswer{History: &h.History, Revisions: b.Revisions}, h.EntriesPage}, nil)
}

// historyTool answers pacto_delivery_history: one Stage's history, or a walk
// of every Stage, with only the changes in the window a asks for.
func historyTool(ctx context.Context, api DeliveryAPI, a historyArgs) (*mcpsdk.CallToolResult, any, error) {
	now := time.Now()
	if a.At != "" {
		return historyAtTool(ctx, api, a, now)
	}
	since, err := when("since", a.Since, now)
	if err != nil {
		return nil, nil, err
	}
	until, err := when("until", a.Until, now)
	if err == nil {
		err = delivery.CheckWindow(since, until)
	}
	if err == nil && a.Domain != "" && a.Service == "" {
		err = errors.New("domain needs service")
	}
	if err != nil {
		return nil, nil, argumentInvalid("pacto_delivery_history", err)
	}
	f := delivery.EntryFilter{Cause: a.Cause, CorrelationID: a.CorrelationID}
	if a.Stage == "" {
		hs, err := api.HistoryAll(ctx, a.Namespace, delivery.ServiceRef{Name: a.Service, Domain: a.Domain})
		if err != nil {
			return nil, nil, err
		}
		start, end := delivery.TimelineWindow(since, until, now)
		var all []delivery.HistoryEntry
		for i := range hs.Histories {
			hs.Histories[i].History = delivery.FilterEntries(delivery.WindowEntries(hs.Histories[i].History, since, until), f)
			all = append(all, hs.Histories[i].Entries...)
		}
		hs.Timeline = new(delivery.Timeline(all, start, end))
		return resultOrError(hs, nil)
	}
	if a.Service != "" || a.Domain != "" {
		return nil, nil, refusal.New(refusal.ArgumentInvalid, "service", "service filters the walk; leave stage empty")
	}
	h, err := api.HistoryWithRevisions(ctx, a.Namespace, a.Stage)
	if err == nil {
		*h.History = delivery.FilterEntries(delivery.WindowEntries(*h.History, since, until), f)
		start, end := delivery.TimelineWindow(since, until, now)
		h.Timeline = new(delivery.Timeline(h.Entries, start, end))
	}
	return resultOrError(h, err)
}

// historyAtTool answers pacto_delivery_history with at: which artifact each
// Stage ran at that time, from its signed records. The change filters narrow
// a list of changes, which this answer does not hold, so they are refused.
func historyAtTool(ctx context.Context, api DeliveryAPI, a historyArgs, now time.Time) (*mcpsdk.CallToolResult, any, error) {
	if a.Since != "" || a.Until != "" || a.Cause != "" || a.CorrelationID != "" {
		return nil, nil, refusal.New(refusal.ArgumentInvalid, "at", "at says what each Stage ran at one time; it takes no since, until, cause or correlation_id")
	}
	t, err := delivery.ParseAt(a.At, now)
	switch {
	case err != nil:
		err = fmt.Errorf("at %w", err)
	case a.Domain != "" && a.Service == "":
		err = errors.New("domain needs service")
	case a.Stage != "" && a.Service != "":
		err = errors.New("service filters the walk; leave stage empty")
	}
	if err != nil {
		return nil, nil, argumentInvalid("pacto_delivery_history", err)
	}
	return resultOrError(api.HistoryAt(ctx, a.Namespace, delivery.ServiceRef{Name: a.Service, Domain: a.Domain}, a.Stage, t))
}

// when reads the tool argument name: an RFC 3339 time or a duration before
// now; empty is none.
func when(name, v string, now time.Time) (time.Time, error) {
	t, err := delivery.ParseWhen(v, now)
	if err != nil {
		return t, refusal.New(refusal.ArgumentInvalid, name, name+" "+err.Error())
	}
	return t, nil
}

// auditSchema is one Stage, or with stage empty every Stage in the
// namespace, or with both empty every Stage the caller can list.
func auditSchema() map[string]any {
	return inputSchema(map[string]property{
		"namespace": {Type: "string", Description: "Namespace of the Stage; empty with no stage walks every namespace you can list"},
		"stage":     {Type: "string", Description: "Stage name; empty walks every Stage"},
	}, nil)
}

type nameArgs struct {
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
}

func nameSchema() map[string]any {
	return inputSchema(map[string]property{
		"namespace": {Type: "string", Description: "Namespace of the operation"},
		"name":      {Type: "string", Description: "Operation name"},
	}, []string{"namespace", "name"})
}

// refDoc is what the record tools say about ref where it is served.
func refDoc(refs RecordReader) string {
	if refs == nil {
		return ""
	}
	return " With ref, a registry reference (<repository>:<tag> or <repository>@<digest>; local server only), it reads " +
		"that one record instead, approvals and intents included, with this machine's registry credentials and no cluster: " +
		"verified says whether its signature was checked, and for an approval counted says whether the operation record " +
		"lists it (counted, not counted or unknown). A verified approval record is not a counted approval."
}

// withRef adds the optional ref argument to a record tool's schema where it
// is served, and then nothing else is required: the handler checks which
// form was passed. The remote server's schema has no ref, so a reference a
// caller names is refused before any registry is reached.
func withRef(schema map[string]any, refs RecordReader) map[string]any {
	if refs == nil {
		return schema
	}
	schema["properties"].(map[string]any)["ref"] = map[string]any{"type": []string{"string", "null"},
		"description": "A record's registry reference, <repository>:<tag> or <repository>@<digest>, instead of namespace, stage and record"}
	delete(schema, "required")
	return schema
}

// recordAtTool reads the record at ref; with another form passed too it
// refuses rather than guess which was meant.
func recordAtTool(ctx context.Context, refs RecordReader, ref string, other bool) (*mcpsdk.CallToolResult, any, error) {
	if other {
		return nil, nil, refusal.New(refusal.ArgumentInvalid, "ref", "pass ref, or namespace, stage and record, not both")
	}
	return resultOrError(refs.RecordAt(ctx, ref))
}
