package delivery

import "github.com/trianalab/pacto/v5/pkg/refusal"

// ObjectMeta is the part of Kubernetes object metadata delivery clients read.
type ObjectMeta struct {
	Name              string            `json:"name"`
	Namespace         string            `json:"namespace,omitempty"`
	UID               string            `json:"uid,omitempty"`
	Generation        int64             `json:"generation,omitempty"`
	CreationTimestamp string            `json:"creationTimestamp,omitempty"`
	Labels            map[string]string `json:"labels,omitempty"`
	Annotations       map[string]string `json:"annotations,omitempty"`
	Finalizers        []string          `json:"finalizers,omitempty"`
	// Cluster is set only by a reader that merges several clusters.
	Cluster string `json:"cluster,omitempty" doc:"The cluster this object was read from, when the answer reads several; empty for the dashboard's own cluster"`
}

// StageKey names the Stage name in the namespace and cluster of meta:
// namespace/name for the reader's own cluster (meta.Cluster empty), so two
// Stages of the same name in two clusters never share a key.
func StageKey(meta ObjectMeta, name string) string {
	if meta.Cluster == "" {
		return meta.Namespace + "/" + name
	}
	return meta.Cluster + "/" + meta.Namespace + "/" + name
}

// StageObject is a Stage as a client reads it.
type StageObject struct {
	Metadata ObjectMeta  `json:"metadata"`
	Spec     StageSpec   `json:"spec"`
	Status   StageStatus `json:"status"`
}

// OperationObject is an Operation as a client reads it.
type OperationObject struct {
	Metadata ObjectMeta      `json:"metadata"`
	Spec     OperationSpec   `json:"spec"`
	Status   OperationStatus `json:"status"`
}

// Request is what a person or an agent asks for: the input of plan and
// propose. A pointer move names To (promote, override) or Undoes (rollback:
// the name of the operation it undoes).
type Request struct {
	Namespace string `json:"namespace"`
	// Stage is the Stage to change. A request with no Stage that names
	// Service and Environment is a member request (MemberMode): planned over
	// the members of a hub, proposed as one signed request per member.
	Stage string `json:"stage,omitempty"`
	// Service and Environment name what a member request promotes.
	Service     string `json:"service,omitempty" doc:"member mode: the service to promote on the members"`
	Environment string `json:"environment,omitempty" doc:"member mode: the environment to promote it in"`
	// Members are the member uids a member request goes to; empty is every
	// placed member.
	Members []string `json:"members,omitempty" doc:"member mode: the member uids to request on; empty is every placed member"`
	// Type is a Tier 0 type id; empty means delivery.pacto.trianalab.io/promote.
	Type string `json:"type,omitempty"`
	To   string `json:"to,omitempty"`
	// From defaults to the Stage's current pointer.
	From   string `json:"from,omitempty"`
	Undoes string `json:"undoes,omitempty"`
	// Record is the id of the upstream stand-in an acknowledge accepts.
	Record string `json:"record,omitempty"`
	// Restore is what a restore brings back and where.
	Restore *RestoreParams `json:"restore,omitempty"`
	// DeleteData is what a delete-data deletes: what a retire kept.
	DeleteData *DeleteDataParams `json:"deleteData,omitempty"`
	Reason     string            `json:"reason,omitempty"`
	// CorrelationID ties the change to an incident or another change (a
	// ticket id). It is kept with the change and its record and is not part
	// of the intent digest, so setting it never stales a plan.
	CorrelationID string `json:"correlationID,omitempty"`
	OnBehalfOf    string `json:"onBehalfOf,omitempty"`
	// Cause is why, when it is a verdict the caller cites: the promoter runs
	// it again at admission and refuses a cause that does not hold.
	Cause *Cause `json:"cause,omitempty"`
	// IntentDigest, when set on propose, must still match: anything that moved
	// since the plan fails with PlanStale and a fresh plan.
	IntentDigest string `json:"intentDigest,omitempty"`
	// Name of the Operation to create; empty generates one.
	Name string `json:"name,omitempty"`
	// Sandbox, with Type delivery.pacto.trianalab.io/provision, asks for a
	// sandbox instance of an offering on the Stage, deleted once it expires.
	Sandbox *SandboxParams `json:"sandbox,omitempty" doc:"provision: a sandbox instance of an offering, deleted once it expires"`
	// Params are a day-2 operation's parameters (replicas, expiresAt,
	// claim, key, namespace, role, minutes), each type's closed set
	// (AdmitDay2). Other types take their parameters from the fields above.
	Params *Params `json:"params,omitempty" doc:"day-2 types only: replicas and expiresAt (scale-override), claim and key (rotate-secret), namespace, role and minutes (break-glass)"`
	// IdempotencyKey makes a retried day-2 operation a no-op.
	IdempotencyKey string `json:"idempotencyKey,omitempty" doc:"day-2 types only: a retry with the same key on the same Stage does nothing"`
}

// MemberMode reports whether r is a member request: no Stage, and a
// service and environment.
func (r Request) MemberMode() bool {
	return r.Stage == "" && r.Service != "" && r.Environment != ""
}

// Explanation is a live operation in plain terms: what was asked, where it
// is, every verdict with its citation and how to run that citation again, and
// the Stage as it stands now.
type Explanation struct {
	Operation string        `json:"operation"`
	Summary   string        `json:"summary"`
	Spec      OperationSpec `json:"spec"`
	Status    struct {
		Phase        Phase        `json:"phase"`
		Outcome      Outcome      `json:"outcome,omitempty"`
		Verification Verification `json:"verification,omitempty"`
		Reason       string       `json:"reason,omitempty"`
		Message      string       `json:"message,omitempty"`
		Question     string       `json:"question,omitempty"`
		ActorClass   ActorClass   `json:"actorClass,omitempty"`
		// ActorClassifiedBy is how the actor's class was decided.
		ActorClassifiedBy ClassSource `json:"actorClassifiedBy,omitempty"`
		Seq               int64       `json:"seq,omitempty"`
	} `json:"status"`
	Verdicts []ExplainedVerdict `json:"verdicts"`
	// Order is what must move first, from the plan the promoter admitted.
	Order *Order `json:"order,omitempty"`
	// Objects is what the operation applies differently, from the plan the
	// promoter admitted.
	Objects *ObjectsDiff `json:"objects,omitempty"`
	Stage   StageNow     `json:"stage"`
}

// ExplainedVerdict is a verdict and how to run its citation again.
type ExplainedVerdict struct {
	Verdict
	Rerun string `json:"rerun"`
}

// StageNow is the Stage an operation acts on, as it stands.
type StageNow struct {
	Name          string   `json:"name"`
	Pointer       string   `json:"pointer,omitempty"`
	Frozen        bool     `json:"frozen,omitempty"`
	FrozenReason  string   `json:"frozenReason,omitempty"`
	AutoHold      bool     `json:"autoHold,omitempty"`
	Verified      []string `json:"verified,omitempty"`
	FailedDigests []string `json:"failedDigests,omitempty"`
	LastCheck     *Recheck `json:"lastCheck,omitempty"`
	// UnplannedChange is the newest change without a plan: a finding.
	UnplannedChange *UnplannedChange `json:"unplannedChange,omitempty"`
	// Service and Environment are what the Stage delivers and where.
	// ServiceFrom says where they were read: stage from the Stage itself,
	// record from the policy the newest record signed, when the Stage could
	// not be read.
	Service     *ServiceRef `json:"service,omitempty"`
	Environment string      `json:"environment,omitempty"`
	ServiceFrom string      `json:"serviceFrom,omitempty" enum:"stage,record"`
}

// HistoryEntry is one operation on a Stage.
type HistoryEntry struct {
	Seq          int64      `json:"seq,omitempty"`
	Operation    string     `json:"operation"`
	OperationUID string     `json:"operationUID,omitempty" doc:"The Operation's uid, when known"`
	Type         string     `json:"type"`
	From         string     `json:"from,omitempty"`
	To           string     `json:"to,omitempty"`
	Actor        string     `json:"actor"`
	ActorClass   ActorClass `json:"actorClass,omitempty"`
	// ActorClassifiedBy is how the actor's class was decided; empty when the
	// record or status does not say (an earlier promoter).
	ActorClassifiedBy ClassSource  `json:"actorClassifiedBy,omitempty"`
	Phase             Phase        `json:"phase,omitempty"`
	Outcome           Outcome      `json:"outcome,omitempty"`
	Verification      Verification `json:"verification,omitempty"`
	Reason            string       `json:"reason,omitempty"`
	Finished          string       `json:"finished,omitempty"`
	// Applied is when the change reached the Stage: from a record, the start
	// of the window its first verify gate judged; from an Operation's status,
	// the time the promoter applied it. Empty when neither says.
	Applied string `json:"applied,omitempty"`
	// Cause and CorrelationID are why the change was raised and the id that
	// ties it to an incident or another change, as its intent said. On a
	// line with no record they are read from the Operation and unsigned.
	Cause         *Cause `json:"cause,omitempty"`
	CorrelationID string `json:"correlationID,omitempty"`
	// Since is when a change still in flight was last held for a person, or
	// else when it was asked for: what a reader looks at while it waits.
	Since string `json:"since,omitempty"`
	// Kind is the record's kind (operation, unrecordable or gap); Record is
	// its id. Both are empty for a line read from an Operation's status.
	Kind   string `json:"kind,omitempty"`
	Record string `json:"record,omitempty"`
	// UnverifiedRecord is the record a line read from an Operation's status
	// names, when that record could not be read or verified: the recorder
	// wrote it, but nothing vouches for it.
	UnverifiedRecord string `json:"unverifiedRecord,omitempty"`
	// Pointer is the move this operation made, when it moved the Stage.
	Pointer *PointerChange `json:"pointer,omitempty"`
	// Impact is the pacto.impact verdict the record carries for the change.
	Impact *Verdict `json:"impact,omitempty" doc:"The pacto.impact verdict the record carries for the change; empty on a line read from an Operation's status. It is signed only when the history is verified"`
	// Approvals are the people's decisions the operation consumed. It is
	// always sent, null when there were none, so a reader can tell "no
	// person decided" from "not said".
	Approvals []RecordApproval `json:"approvals"`
}

// History sources.
const (
	SourceRecords = "records"
	SourceStatus  = "status"
)

// History is what happened on a Stage. With records it is read from the
// signed records in the registry, plus the operations not recorded yet; with
// no records it is read from the Operation objects still in the cluster, and
// is partial. A missing line is never proof that nothing happened unless
// completeness is complete.
type History struct {
	Stage        StageNow `json:"stage"`
	AsOf         string   `json:"asOf"`
	Completeness string   `json:"completeness"`
	Note         string   `json:"note"`
	// Source is records or status.
	Source string `json:"source"`
	// Verified says the records' signatures were checked against a trust
	// config. Records read with none are listed, but nothing vouches for them.
	Verified bool `json:"verified,omitempty"`
	// Head is the newest record's id.
	Head string `json:"head,omitempty"`
	// Problems are gaps, forks and hidden changes the records show.
	Problems []string `json:"problems,omitempty"`
	// Unreadable names what could not be read or verified, and why.
	Unreadable []string       `json:"unreadable,omitempty"`
	Entries    []HistoryEntry `json:"entries"`
	// Timeline counts the entries by time and kind (B7), when the reader
	// asked for one.
	Timeline *HistoryTimeline `json:"timeline,omitempty"`
}

// StageHistory is one Stage's history and the namespace the Stage lives in,
// which the history itself does not carry.
type StageHistory struct {
	Namespace string `json:"namespace"`
	History
}

// Histories is the history of every Stage a walk read: a fleet audit. It is
// complete only when every Stage was read and every history is complete.
type Histories struct {
	AsOf         string `json:"asOf"`
	Completeness string `json:"completeness"`
	Note         string `json:"note"`
	// Unreadable names the Stages the walk could not read, and why.
	Unreadable []string       `json:"unreadable,omitempty"`
	Histories  []StageHistory `json:"histories"`
	// Timeline counts every walked Stage's entries by time and kind (B7).
	Timeline *HistoryTimeline `json:"timeline,omitempty"`
}

// StreamVerifications is `record verify --all`'s answer: every Stage's stream
// a walk read, verified against one trust config. OK only when every Stage
// was read and every stream verified.
type StreamVerifications struct {
	AsOf         string `json:"asOf"`
	Completeness string `json:"completeness"`
	Trust        string `json:"trust"`
	OK           bool   `json:"ok"`
	// Unreadable names the Stages the walk could not verify, and why.
	Unreadable []string             `json:"unreadable,omitempty"`
	Streams    []StreamVerification `json:"streams"`
}

// Blame says who put a version in place on a Stage: the change that moved the
// Stage to it most recently, who asked, on whose behalf, who approved and
// what every gate said. An empty Change with a partial completeness means
// unknown, never nobody.
type Blame struct {
	Stage        StageNow         `json:"stage"`
	Digest       string           `json:"digest"`
	AsOf         string           `json:"asOf"`
	Completeness string           `json:"completeness"`
	Source       string           `json:"source"`
	Note         string           `json:"note"`
	Change       *HistoryEntry    `json:"change,omitempty"`
	OnBehalfOf   string           `json:"onBehalfOf,omitempty"`
	IntentReason string           `json:"intentReason,omitempty"`
	Approvals    []RecordApproval `json:"approvals,omitempty"`
	Verdicts     []Verdict        `json:"verdicts,omitempty"`
	// Unsigned names the parts of the answer read from an Operation's
	// status, which no signed record vouches for: the change, approvals,
	// verdicts, intentReason and onBehalfOf. Empty means the answer is read
	// from a signed record.
	Unsigned   []string `json:"unsigned,omitempty"`
	Unreadable []string `json:"unreadable,omitempty"`
}

// Undo is how to undo one operation, as a plan nobody has proposed: a
// rollback when it is the change the Stage runs now, a promote back to the
// version it replaced when something changed since, or nothing when it moved
// nothing. Pacto never proposes it.
type Undo struct {
	Operation string `json:"operation"`
	// Kind is rollback, promote or none.
	Kind string `json:"kind"`
	// Code is NothingToUndo when Kind is none: the catalog's code beside
	// Note, which says why (R15-fields).
	Code    refusal.Code `json:"code,omitempty"`
	Note    string       `json:"note"`
	Plan    *PlanAnswer  `json:"plan,omitempty"`
	Command string       `json:"command,omitempty"`
}

// RecordCheck is one record a verification read.
type RecordCheck struct {
	Seq       int64  `json:"seq"`
	Record    string `json:"record"`
	Manifest  string `json:"manifest"`
	Kind      string `json:"kind"`
	Operation string `json:"operation,omitempty"`
	// Guarded says admission checked the record's actor and approvers.
	Guarded bool `json:"guarded,omitempty"`
	// Runners are the eval runners' own signatures on the verdicts the
	// record keeps: who ran each exam, checked apart from the recorder.
	Runners []RunnerCheck `json:"runners,omitempty"`
}

// RunnerCheck is one eval verdict's signed answer checked against the trust
// config's runner keys: Runner is who signed it as the trust config names
// them, Cited the runner the promoter named. A Problem fails the stream.
type RunnerCheck struct {
	Gate    string `json:"gate"`
	Runner  string `json:"runner,omitempty"`
	Cited   string `json:"cited,omitempty"`
	OK      bool   `json:"ok"`
	Problem string `json:"problem,omitempty"`
}

// StreamVerification is `record verify`'s answer: every record of a Stage's
// stream verified against the trust config and the chain checked from seq 1
// to the head the Stage names.
type StreamVerification struct {
	Stage      string        `json:"stage"`
	Stream     string        `json:"stream"`
	Anchor     string        `json:"anchor"`
	AsOf       string        `json:"asOf"`
	OK         bool          `json:"ok"`
	Head       string        `json:"head,omitempty"`
	Trust      string        `json:"trust"`
	Records    []RecordCheck `json:"records"`
	Problems   []string      `json:"problems,omitempty"`
	Unreadable []string      `json:"unreadable,omitempty"`
	// Cosign is how to check one record with standard tools, without Pacto.
	Cosign string `json:"cosign"`
}
