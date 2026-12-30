// Package delivery is the pure core of Pacto delivery: the operation model, the
// Tier 0 operation types, the intent digest and plan(), the one function the
// promoter, the CLI and the MCP tools all call to decide whether a change may
// move, whether a person must agree and who.
//
// Stable: the wire types the delivery CRDs embed (Stage, Operation and
// Approval specs and statuses) are covered by semantic versioning from core
// 4.7.
//
// The decision path (plan, the verdict mappings and the intent digest) holds no
// Kubernetes, registry or clock dependency: what it reads arrives in PlanInput
// and through the Registry interface. The package also holds the gate
// providers that call out over HTTP (http, mira and eval, in gate.go, mira.go
// and eval.go); they run only where the promoter is configured with them, and
// CheckTimeout bounds each check. The wire types below are embedded verbatim
// by the delivery CRDs (delivery.pacto.trianalab.io/v1 and the deprecated
// v1alpha1 in integrations/kubernetes), so a client decoding a Stage or an
// Operation reads exactly the struct the controller wrote, and the intent
// digest a client computes is byte-for-byte the one the controller recomputes.
package delivery

import "encoding/json"

// Facets an operation may change. Nothing else may reconcile a facet.
const (
	FacetPointer = "pointer"
	FacetFreeze  = "freeze"
	// FacetLevel is the Stage's autonomy level (status.level).
	FacetLevel = "level"
	// FacetUpstream is what the Stage accepts from the upstream stream it
	// follows (status.upstreamAcknowledged).
	FacetUpstream = "upstream"
	// FacetTrust is who may publish the Stage's service: a trust operation
	// asks a person to confirm a new signer, and the recorder pins it.
	FacetTrust = "trust"
	// FacetRamp is a service-wide autonomy raise: spec.approval.always on
	// the non-production Stages Pacto created for one service. It leaves
	// every level as it is.
	FacetRamp = "ramp"
	// FacetProvision is the resources the running revision asks a provider
	// for (TypeProvision).
	FacetProvision = "provision"
	// FacetRestore is a configuration's data: what a restore brings back
	// from a backup (TypeRestore), what a backup takes now (TypeBackup) and
	// what a delete-data removes once a retire kept it (TypeDeleteData). One
	// lock serializes them.
	FacetRestore = "restore"
	// FacetSource is where an adopted applier reads what it applies: an
	// adopt switches it from a Git source to the signed OCI bundle and a
	// release switches it back (TypeAdopt, TypeRelease).
	FacetSource = "source"
	// FacetWorkload is the live state of the Stage's workload a day-2
	// operation touches without changing what is declared: a restart, a
	// temporary replica override (TypeRestart, TypeScaleOverride).
	FacetWorkload = "workload"
	// FacetSecret is a rotation handed to the secrets-store offering's
	// adapter (TypeRotateSecret). No value is ever part of it.
	FacetSecret = "secret"
	// FacetPause is whether delivery moves the Stage at all
	// (status.pausedReason; TypePause, TypeResume).
	FacetPause = "pause"
	// FacetAccess is a time-boxed elevation in the Stage's namespace
	// (TypeBreakGlass): the only way to elevate.
	FacetAccess = "access"
)

// Result is a gate verdict.
type Result string

const (
	Pass    Result = "Pass"
	Fail    Result = "Fail"
	Unknown Result = "Unknown"
)

// Phase is where an operation is in its lifecycle.
type Phase string

const (
	PhasePending   Phase = "Pending"
	PhaseHeld      Phase = "Held"
	PhaseRunning   Phase = "Running"
	PhaseVerifying Phase = "Verifying"
	PhaseConcluded Phase = "Concluded"
)

// Outcome is how a concluded operation ended.
type Outcome string

const (
	Succeeded  Outcome = "Succeeded"
	Failed     Outcome = "Failed"
	Errored    Outcome = "Errored"
	Cancelled  Outcome = "Cancelled"
	Rejected   Outcome = "Rejected"
	Expired    Outcome = "Expired"
	Superseded Outcome = "Superseded"
	Witnessed  Outcome = "Witnessed"
)

// Verification qualifies a Succeeded outcome.
type Verification string

const (
	Verified        Verification = "Verified"
	AcceptedUnknown Verification = "AcceptedUnknown"
	Unverified      Verification = "Unverified"
)

// Decision is what a human approval says.
type Decision string

const (
	Approve       Decision = "approve"
	Reject        Decision = "reject"
	AcceptUnknown Decision = "accept-unknown"
)

// Decisions is every decision a person answers an operation with: the
// lifecycle refuses any other (NotADecision).
var Decisions = []Decision{Approve, AcceptUnknown, Reject}

// ActorClass is who raised an operation, as the promoter classifies the
// apiserver identity. It is derived, never asserted by the client.
type ActorClass string

const (
	ClassController ActorClass = "controller"
	ClassAgent      ActorClass = "agent"
	ClassHuman      ActorClass = "human"
	ClassBreakGlass ActorClass = "break-glass"
	// ClassCI is a CI workload that signed a record keyless; only
	// ClassifySigner gives it.
	ClassCI ActorClass = "ci"
)

// ServiceRef is the Pacto ServiceID a Stage delivers: the domain-qualified
// service name its contracts declare.
type ServiceRef struct {
	// Domain is the registry and organisation scope (empty for the default).
	// +optional
	Domain string `json:"domain,omitempty"`
	// Name is the contract's service.name.
	Name string `json:"name"`
}

// LocalRef names an object in the Stage's own namespace.
type LocalRef struct {
	Name string `json:"name"`
}

// Applier kinds a Stage's ApplyRef may name.
const (
	ApplierFlux   = "OCIRepository"
	ApplierArgoCD = "Application"
	// ApplierHelmRelease is a Flux HelmRelease whose spec.chartRef names an
	// OCIRepository in the Stage namespace.
	ApplierHelmRelease = "HelmRelease"
)

// ApplyRef names the Stage's applier object, in the Stage's namespace.
type ApplyRef struct {
	// Kind is OCIRepository (Flux, the default), Application (Argo CD, with
	// an OCI source and automated sync) or HelmRelease (Flux: the promoter
	// writes the chart digest on the OCIRepository its spec.chartRef names).
	// +optional
	// +kubebuilder:validation:Enum=OCIRepository;Application;HelmRelease
	Kind string `json:"kind,omitempty"`
	Name string `json:"name"`
}

// Candidates says where new versions come from. At most one of registry,
// ociRepositoryRef, upstreamStage and upstreamRecords is set, so the version
// offered and the version judged come from the same source; a Stage that sets
// none is not Ready and never promotes.
// +kubebuilder:validation:XValidation:rule="(has(self.registry) ? 1 : 0) + (has(self.ociRepositoryRef) ? 1 : 0) + (has(self.upstreamStage) ? 1 : 0) + (has(self.upstreamRecords) ? 1 : 0) <= 1",message="set at most one of candidates.registry, candidates.ociRepositoryRef, candidates.upstreamStage and candidates.upstreamRecords"
type Candidates struct {
	// Registry is the promoter's own registry watch: a new version tag is
	// a candidate once its Sigstore signature comes from a publisher the
	// promoter's publisher rule accepts (delivery.publishers).
	// +optional
	Registry *RegistryCandidates `json:"registry,omitempty"`
	// OCIRepositoryRef is a Flux OCIRepository the promoter only reads: the
	// candidate is the @sha256: part of its status.artifact.revision.
	// +optional
	OCIRepositoryRef *LocalRef `json:"ociRepositoryRef,omitempty"`
	// UpstreamStage offers that Stage's verified digests minus its failed ones.
	// +optional
	UpstreamStage *StageRef `json:"upstreamStage,omitempty"`
	// UpstreamRecords offers what a Stage in another cluster verified, read
	// from its signed records: the promoter must trust the key that signs
	// that stream (promoter.upstreamTrust), or it offers nothing.
	// +optional
	UpstreamRecords *RemoteStage `json:"upstreamRecords,omitempty"`
}

// RegistryCandidates is the repository the promoter watches for new versions.
type RegistryCandidates struct {
	// Repository (host/path) is the repository watched; empty watches the
	// repository the Stage's applier takes versions from.
	// +optional
	Repository string `json:"repository,omitempty"`
}

// RemoteStage is a Stage in another cluster, known only by its signed records.
type RemoteStage struct {
	// Repository (host/path) is the upstream recorder's streams repository.
	Repository string `json:"repository"`
	// Stream is the upstream Stage's stream id, <clusterID>/<namespace>/<name>:
	// its status.stream.id.
	Stream string `json:"stream"`
}

// StageRef names a Stage, in the referring Stage's namespace unless Namespace
// says otherwise (environments usually live in namespaces of their own).
type StageRef struct {
	Name string `json:"name"`
	// +optional
	Namespace string `json:"namespace,omitempty"`
}

// VerifyGates configures what runs after a version is applied.
type VerifyGates struct {
	// Window is how long the verify gates may stay Unknown before the
	// operation is held for a human (a Go duration, default 5m). Re-checks
	// after release judge the same length of time.
	// +optional
	Window string `json:"window,omitempty"`
	// Checks are this Stage's own verify gates, run beside the Pacto contract
	// check: a health provider set in delivery.gates.providers, or the built-in
	// pacto.runtime claim gate.
	// +optional
	// +kubebuilder:validation:MaxItems=16
	Checks []GateCheck `json:"checks,omitempty"`
	// Recheck is how often the verify gates run again on the version the
	// Stage runs once it shipped (a Go duration, default 1m). A confirmed Fail
	// rolls it back; Unknown never does.
	// +optional
	Recheck string `json:"recheck,omitempty"`
}

// GateCheck is one verify gate a Stage runs.
type GateCheck struct {
	// Name is the gate id its verdicts carry, unique on the Stage.
	// +kubebuilder:validation:MinLength=1
	Name string `json:"name"`
	// Provider is a gate provider set in delivery.gates.providers, or
	// pacto.runtime. A Stage cannot name a URL: providers are operator
	// configuration.
	// +kubebuilder:validation:MinLength=1
	Provider string `json:"provider"`
	// Params are the provider's settings (thresholds, filters).
	// +optional
	Params map[string]string `json:"params,omitempty"`
	// Suite names a check the version's contract ships (its checks[].name)
	// for an eval provider to run; without it the provider runs the only check
	// the version ships. A version whose contract ships no check of that name,
	// or with no suite ships none or more than one, is held for a person
	// before it ships.
	// +optional
	// +kubebuilder:validation:MinLength=1
	Suite string `json:"suite,omitempty"`
	// SuiteDigest pins the suite's bytes ("sha256:" and 64 hex digits). A
	// version whose suite has another digest changed its own exam: it is held
	// for a person before it ships, and an eval check of it is Unknown.
	// +optional
	// +kubebuilder:validation:Pattern=`^sha256:[a-f0-9]{64}$`
	SuiteDigest string `json:"suiteDigest,omitempty"`
	// RequireObservedModel makes an eval check Unknown unless its runner
	// says which model answered (observedModel) and the contract declares
	// an external dependency with a version to compare it with. A model the
	// runner names that no such version matches fails the check either way.
	// +optional
	RequireObservedModel bool `json:"requireObservedModel,omitempty"`
}

// Gates configures the Stage's gates. The pre-gates are fixed by the operation
// type; the Pacto contract check always verifies, beside the Stage's checks.
type Gates struct {
	// +optional
	Impact ImpactGate `json:"impact,omitzero"`
	// +optional
	Verify VerifyGates `json:"verify,omitzero"`
	// Vulnerabilities opts the Stage into pacto.vulnerabilities. Absent, the
	// gate is off.
	// +optional
	Vulnerabilities *VulnerabilityGate `json:"vulnerabilities,omitempty"`
	// Waves opts the Stage into pacto.waves. Absent, the gate is off.
	// +optional
	Waves *WavesGate `json:"waves,omitempty"`
	// ErrorBudget opts the Stage into pacto.errorbudget. Absent, the gate
	// is off.
	// +optional
	ErrorBudget *ErrorBudgetGate `json:"errorBudget,omitempty"`
}

// ErrorBudgetGate tunes pacto.errorbudget: a promote holds for a person
// while less than Min percent of the service's error budget remains in the
// Stage's environment, and while the budget is unknown.
type ErrorBudgetGate struct {
	// Min is the percent of the error budget that must remain.
	// +kubebuilder:validation:Minimum=0
	// +kubebuilder:validation:Maximum=100
	Min int `json:"min"`
	// Source names the provider of delivery.gates.providers to read. Empty
	// reads the configured SLO source (prometheus, grafana or openslo),
	// else a mira provider that sets an objective.
	// +optional
	// +kubebuilder:validation:MaxLength=253
	Source string `json:"source,omitempty"`
}

// WavesGate tunes pacto.waves. The targets are the Stages that deliver the
// service to the Stage's environment that the planner lists (the promoter:
// its cluster, every namespace), ordered by cluster, namespace and name;
// they split into waves. A Stage of a later wave waits until every Stage of the waves before
// it verified the version and Wait passed; a version that failed on one of
// them holds the promote for a person.
type WavesGate struct {
	// Waves is how many waves the targets split into.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=20
	Waves int `json:"waves"`
	// Sizes are how many targets the waves up to each one cover, for every
	// wave but the last, which covers them all: a count such as "1" or a
	// percentage such as "25%". Empty splits the targets evenly.
	// +optional
	// +kubebuilder:validation:MaxItems=19
	// +kubebuilder:validation:items:Pattern=`^([1-9][0-9]{0,3}|[1-9][0-9]?%)$`
	Sizes []string `json:"sizes,omitempty"`
	// Wait is how long a wave waits after the waves before it verified, as
	// a Go duration (default none).
	// +optional
	// +kubebuilder:validation:Pattern=`^([0-9]+(\.[0-9]+)?(ns|us|ms|s|m|h))+$`
	Wait string `json:"wait,omitempty"`
}

// VulnerabilityGate tunes pacto.vulnerabilities: a promote carrying a
// vulnerability at or above the threshold in the signed scans of its images
// is refused unless a VEX statement or a person's exception covers it, and a
// revision whose images have no signed SBOM or fresh scan waits for a person.
// Both fields override the installation's settings (VulnerabilityDefaults)
// and may only tighten them: a looser value is ignored.
type VulnerabilityGate struct {
	// MinSeverity is the lowest severity that refuses a promote (default
	// the installation's vulnerabilities.severityThreshold). A finding of
	// unknown severity meets every threshold.
	// +optional
	// +kubebuilder:validation:Enum=critical;high;medium;low
	MinSeverity string `json:"minSeverity,omitempty"`
	// MaxScanAge is how old a scan may be, as a Go duration such as 72h
	// (default the installation's vulnerabilities.scanMaxAge).
	// +optional
	// +kubebuilder:validation:Pattern=`^([0-9]+(\.[0-9]+)?(ns|us|ms|s|m|h))+$`
	MaxScanAge string `json:"maxScanAge,omitempty"`
}

// ImpactGate tunes pacto.impact.
type ImpactGate struct {
	// DeclaredConsumersOnly says every consumer of the service has a
	// contract Pacto can see, so a breaking change no Pacto depends on ships
	// without a person. Off by default: a service with no contract can still call it, so
	// a breaking change with no consumer in sight waits for a person to accept
	// the unknown.
	// +optional
	DeclaredConsumersOnly bool `json:"declaredConsumersOnly,omitempty"`
}

// ponytail: one switch, not the design's CEL predicate; add CEL when a team
// needs a floor that depends on the change.

// ApprovalPolicy can only raise the approval floor, never lower it.
type ApprovalPolicy struct {
	// Always holds every promote for a human, whatever the contracts say.
	// +optional
	Always bool `json:"always,omitempty"`
}

// Deadlines override the operation type's defaults (Go durations).
type Deadlines struct {
	// +optional
	Approval string `json:"approval,omitempty"`
	// +optional
	Execution string `json:"execution,omitempty"`
}

// RecordsPolicy says whether automation may move the Stage while its records
// cannot be written.
type RecordsPolicy struct {
	// Required holds every promote or rollback an agent or the promoter
	// raises for a person to approve while the recorder is not writing this
	// Stage's records (RecordStoreReady is not True) or more than five of
	// its operations wait for a record (MaxRecordsPending).
	// +optional
	Required bool `json:"required,omitempty"`
}

// StageSpec is one service in one environment.
type StageSpec struct {
	Service ServiceRef `json:"service"`
	// Environment is the environment the Stage delivers to, such as prod.
	// A promote matches it against the environments the version's contract
	// declares (environments[].name): a contract that declares environments
	// must declare this one, with values that satisfy its configuration
	// schemas, or the promote waits for a person (pacto.environment). It
	// also places the Pactos and Stages a change's consumers run on, and
	// selects the values the applier may apply: values-<environment>.yaml or
	// overlays/<environment>. It is fixed at creation.
	Environment string `json:"environment"`
	// ApplyRef is the object the promoter points at a version: a Flux
	// OCIRepository (it sets spec.ref.digest) or an Argo CD Application (it
	// sets spec.source.targetRevision). Nothing else is ever written on it.
	ApplyRef ApplyRef `json:"applyRef"`
	// +optional
	Candidates Candidates `json:"candidates,omitzero"`
	// StartLevel is where a new Stage begins. It is read once, when
	// status.level is empty; after that only an autonomy operation moves the
	// level. Creating a Stage is an admin action, so any level is accepted, and
	// a Stage whose status is lost seeds back to this level. Only observe and
	// advise keep Pacto from shipping without a person.
	// +optional
	// +kubebuilder:validation:Enum=observe;advise;auto-nonbreaking;autonomous
	// +kubebuilder:default=observe
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="startLevel is fixed at creation; propose delivery.pacto.trianalab.io/autonomy to change the level"
	StartLevel Level `json:"startLevel,omitempty"`
	// +optional
	Autonomy AutonomyPolicy `json:"autonomy,omitzero"`
	// +optional
	Gates Gates `json:"gates,omitzero"`
	// +optional
	Approval ApprovalPolicy `json:"approval,omitzero"`
	// +optional
	Deadlines Deadlines `json:"deadlines,omitzero"`
	// +optional
	Records RecordsPolicy `json:"records,omitzero"`
	// Workload is the workload the service runs as, in the Stage's namespace:
	// the one object pacto.contract and pacto.runtime may judge. The Pacto
	// resource ships inside every version and names its own target, so
	// without this a version could point its own check at a decoy. Empty is
	// the Deployment named spec.service.name.
	// +optional
	Workload *WorkloadRef `json:"workload,omitempty"`
}

// WorkloadRef names a workload in the Stage's namespace.
type WorkloadRef struct {
	// Kind is the workload kind, such as Deployment or StatefulSet.
	// +kubebuilder:validation:MinLength=1
	Kind string `json:"kind"`
	// +kubebuilder:validation:MinLength=1
	Name string `json:"name"`
}

// WorkloadOf is the workload the Stage's checks must have judged: spec.workload,
// or the Deployment named spec.service.name.
func (s StageSpec) WorkloadOf() WorkloadRef {
	if s.Workload != nil {
		return *s.Workload
	}
	return WorkloadRef{Kind: "Deployment", Name: s.Service.Name}
}

// AutonomyPolicy tunes when Pacto proposes the next level.
type AutonomyPolicy struct {
	// ProposeAfter is how many qualifying promotions earn a proposal.
	// +optional
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=20
	// +kubebuilder:default=10
	ProposeAfter int `json:"proposeAfter,omitempty"`
}

// StageCluster names the cluster a Stage's promoter runs in.
type StageCluster struct {
	// ID is the kube-system namespace uid.
	// +optional
	ID string `json:"id,omitempty"`
}

// Stream numbers a Stage's concluded operations.
type Stream struct {
	// ID is <clusterID>/<namespace>/<name>; the cluster id is the kube-system
	// namespace uid.
	// +optional
	ID string `json:"id,omitempty"`
	// +optional
	Seq int64 `json:"seq,omitempty"`
	// RecordedSeq is the newest local seq the recorder wrote or adopted a
	// record for. Only the recorder writes it.
	// +optional
	RecordedSeq int64 `json:"recordedSeq,omitempty"`
	// Head is the digest of the newest record in the stream. Only the
	// recorder writes it.
	// +optional
	Head string `json:"head,omitempty"`
	// Anchor is where the stream's records are listed:
	// <repository>@<anchor digest>. Only the recorder writes it.
	// +optional
	Anchor string `json:"anchor,omitempty"`
	// RegistryMode is how the recorder writes this stream's records: native
	// OCI referrers, or one write-once tag per record in the streams
	// repository when the registry serves no Referrers API. Only the
	// recorder writes it.
	// +optional
	// +kubebuilder:validation:Enum=native;write-once-tags
	RegistryMode string `json:"registryMode,omitempty"`
	// Approvals is where a person's client pushes a signed approval for
	// this Stage: <approvals repository>@<anchor digest>. Only the
	// recorder writes it, once.
	// +optional
	Approvals string `json:"approvals,omitempty"`
	// Concluded are the newest operations given a seq, each with how it
	// concluded, written in the compare-and-swap that took the seq. An
	// operation whose own status write then failed concludes again from
	// here: the same seq and outcome, never a second seq.
	// +optional
	Concluded []Concluded `json:"concluded,omitempty"`
}

// RecordMark names one record of a stream.
type RecordMark struct {
	// Stream is the stream id.
	Stream string `json:"stream"`
	Seq    int64  `json:"seq"`
	// Record is the record's id, the digest of its signed payload.
	Record string `json:"record"`
}

// Concluded is one operation's seq and conclusion, as the Stage holds it.
type Concluded struct {
	UID string `json:"uid"`
	Seq int64  `json:"seq"`
	// +optional
	Outcome Outcome `json:"outcome,omitempty"`
	// +optional
	Verification Verification `json:"verification,omitempty"`
	// Reason is "Code: message".
	// +optional
	Reason string `json:"reason,omitempty"`
	// Type is the operation type.
	// +optional
	Type string `json:"type,omitempty"`
	// Person is true when the operation carried an approval or a person
	// raised it.
	// +optional
	Person bool `json:"person,omitempty"`
	// ClearedBreaking is a promote of a change that is not NON_BREAKING whose
	// impact verdict passed: every consumer accepts it.
	// +optional
	ClearedBreaking bool `json:"clearedBreaking,omitempty"`
	// Cause is the uid of the operation whose failure made the promoter
	// raise this one: an automatic rollback, freeze or step-down.
	// +optional
	Cause string `json:"cause,omitempty"`
}

// ObservedRevision is the digest GitOps' source reports while a Stage
// observes, and since when Pacto saw it (RFC 3339). It says what the source
// fetched, not that it rolled out.
type ObservedRevision struct {
	Digest string `json:"digest"`
	Since  string `json:"since"`
}

// Shadow is what Pacto would have decided for a candidate on a fully
// automatic Stage while this one observes, and what then happened. It is
// advisory status, never a record.
type Shadow struct {
	Candidate string `json:"candidate"`
	// +optional
	From      string     `json:"from,omitempty"`
	Predicted Prediction `json:"predicted"`
	// Decision is the floor's decision: approve or accept-unknown.
	// +optional
	Decision Decision `json:"decision,omitempty"`
	// +optional
	// +kubebuilder:validation:MaxItems=16
	Owners []string `json:"owners,omitempty"`
	// +optional
	Question     string `json:"question,omitempty"`
	IntentDigest string `json:"intentDigest"`
	// +optional
	ImpactDigest string `json:"impactDigest,omitempty"`
	// PlannedAt is when Pacto planned it (RFC 3339).
	PlannedAt string `json:"plannedAt"`
	// ObservedAt is when GitOps' source reported this candidate (RFC 3339):
	// not proof of rollout.
	// +optional
	ObservedAt string `json:"observedAt,omitempty"`
	// Verification is the shadow verify on the observed digest.
	// +optional
	Verification Verification `json:"verification,omitempty"`
}

// Proposal is the next level Pacto proposes for a Stage, or why not yet.
type Proposal struct {
	// Level is empty while nothing is proposed.
	// +optional
	Level Level `json:"level,omitempty"`
	// Evidence names the digests or operation uids that earned it.
	// +optional
	// +kubebuilder:validation:MaxItems=20
	Evidence []string `json:"evidence,omitempty"`
	// +optional
	// +kubebuilder:validation:MaxItems=32
	Blockers []Blocker `json:"blockers,omitempty"`
}

// Blocker is one reason the next level is not proposed.
type Blocker struct {
	// Kind is missing-contract, undeclared-range, unlabelled-apply-ref,
	// no-observed-digest, no-record-store, needs-verified,
	// needs-cleared-breaking, incident or partial-graph.
	Kind string `json:"kind"`
	// Subject is the service, consumer or caller identity.
	// +optional
	Subject string `json:"subject,omitempty"`
	Message string `json:"message"`
}

// StageStatus is written by the promoter's operation and stage reconcilers and
// by the recorder (Stream.Head, Stream.Anchor, Stream.RegistryMode and
// RecordStoreReady), each through a compare-and-swap on the Stage's
// resourceVersion.
type StageStatus struct {
	// Pointer is the digest the Stage moved the environment to. It is set
	// when an operation holding the pointer lock starts to apply, before
	// Flux or Argo CD runs it: Applied on that operation says when they did.
	// +optional
	Pointer string `json:"pointer,omitempty"`
	// LastOp is the uid of the operation that last moved the pointer.
	// +optional
	LastOp string `json:"lastOp,omitempty"`
	// Locks maps a facet to the uid of the operation holding it.
	// +optional
	Locks map[string]string `json:"locks,omitempty"`
	// Verified holds the newest verified digests, oldest first (cap 10).
	// +optional
	Verified []string `json:"verified,omitempty"`
	// VerifiedAt is when the newest digest of Verified verified here (RFC
	// 3339): pacto.waves waits by it.
	// +optional
	VerifiedAt string `json:"verifiedAt,omitempty"`
	// ErrorBudget is the service's error budget in the Stage's environment
	// as the promoter last read it, every recheck interval.
	// +optional
	ErrorBudget *ErrorBudget `json:"errorBudget,omitempty"`
	// FailedDigests are the last 50 versions that failed here; none of them is
	// promoted again. An older failure drops out.
	// +optional
	FailedDigests []string `json:"failedDigests,omitempty"`
	// +optional
	Frozen bool `json:"frozen,omitempty"`
	// +optional
	FrozenReason string `json:"frozenReason,omitempty"`
	// AutoHold stops auto-promotion after a person or agent rolled back or
	// promoted back to a version the Stage already verified.
	// +optional
	AutoHold bool `json:"autoHold,omitempty"`
	// PausedReason says a pause operation stopped delivery on the Stage, and why:
	// every pointer, source and provision change is refused until a resume.
	// +optional
	PausedReason string `json:"pausedReason,omitempty"`
	// ScaleOverride is the temporary replica count a scale-override set and
	// when the promoter reverts it. It is durable: a restarted promoter
	// still reverts it at ExpiresAt.
	// +optional
	ScaleOverride *ScaleOverride `json:"scaleOverride,omitempty"`
	// UnplannedChange is the newest change without a plan the promoter
	// witnessed on the Stage's workload: a finding, never a block. Its
	// unplanned-change operation's record is the Audit log entry.
	// +optional
	UnplannedChange *UnplannedChange `json:"unplannedChange,omitempty"`
	// RolledBack holds the uids of the failed operations the promoter raised
	// its one automatic rollback for, oldest first (cap 50). A failure listed
	// here never gets a second one.
	// +optional
	RolledBack []string `json:"rolledBack,omitempty"`
	// +optional
	Stream Stream `json:"stream,omitzero"`
	// Cluster is the cluster the promoter runs in, as it names it in every
	// change it plans. A caller bound in one namespace may not read
	// kube-system, so a client plans on this id to match the promoter's plan
	// digest. Written by the promoter only.
	// +optional
	Cluster StageCluster `json:"cluster,omitzero"`
	// Published holds the candidate digests whose signature was verified,
	// oldest first (cap 50): by Flux on the candidate OCIRepository
	// (spec.verify naming the publisher's identity), or by the promoter's
	// registry watch against its publisher rule (candidates.registry). Only
	// these are promoted from either source.
	// +optional
	Published []string `json:"published,omitempty"`
	// Publisher is what the registry watch (candidates.registry) judged:
	// the rule it judged against and its newest verdicts. Written by the
	// promoter only.
	// +optional
	Publisher *PublisherStatus `json:"publisher,omitempty"`
	// Offered holds the digests a promote carried through pacto.published
	// with a pass (not an accepted unknown) and that then verified here,
	// oldest first (cap 50). Only these are offered to a downstream Stage.
	// +optional
	Offered []string `json:"offered,omitempty"`
	// Conditions holds Ready. It is False, naming what is missing, when the
	// Stage cannot promote: its applier cannot be read, lacks the apply-ref
	// label or (on Argo CD) has no single OCI source or no automated sync; its
	// candidate OCIRepository does not exist or sets no spec.verify naming the
	// publisher; its watched registry cannot be listed or the promoter has no
	// publisher check; the records of its upstream in another cluster are not
	// trusted or cannot be read; or it names no candidate source at all. The
	// recorder adds RecordStoreReady: False when the registry cannot be
	// reached or holds a stream it refuses to fork; a registry without the
	// Referrers API never sets it, its records are written as write-once
	// tags.
	// +optional
	// +listType=map
	// +listMapKey=type
	Conditions []Condition `json:"conditions,omitempty"`
	// Applier is who manages the workloads the Stage delivers, against
	// spec.applyRef. Written by the promoter's stage reconciler; observed.
	// since is when this result was first seen, asOf the last observation.
	// +optional
	Applier *ApplierStatus `json:"applier,omitempty"`
	// UpstreamSeen is the newest record this Stage read from the upstream
	// stream it follows (candidates.upstreamRecords). A later read that ends
	// before it, or holds another record at its seq, offers nothing, so
	// records removed from the upstream's tail never go unseen.
	// +optional
	UpstreamSeen RecordMark `json:"upstreamSeen,omitzero"`
	// UpstreamAcknowledged holds the ids of the unrecordable stand-ins in the
	// upstream stream that a person on this Stage checked and acknowledged,
	// oldest first (cap 50). They no longer stop the Stage offering.
	// +optional
	UpstreamAcknowledged []string `json:"upstreamAcknowledged,omitempty"`
	// Candidate is the newest eligible candidate the stage reconciler saw.
	// +optional
	Candidate string `json:"candidate,omitempty"`
	// LastCheck is the newest re-check of the running version after it shipped.
	// +optional
	LastCheck *Recheck `json:"lastCheck,omitempty"`
	// AuthFreshness is how old a login the promoter accepts on an approval
	// (a Go duration). Clients ask for a fresh login with a margin under it
	// (DecisionFreshnessFor). Empty: no login is too old, and a person
	// decides with the session they have.
	// +optional
	AuthFreshness string `json:"authFreshness,omitempty"`
	// ObservedGeneration is the Stage generation the stage reconciler last
	// judged Ready from.
	// +optional
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`
	// Level is the Stage's autonomy level. The stage reconciler seeds it from
	// spec.startLevel; after that only an autonomy operation writes it.
	// +optional
	Level Level `json:"level,omitempty"`
	// ObservedRevision is what GitOps' source reports while the Stage observes.
	// +optional
	ObservedRevision *ObservedRevision `json:"observedRevision,omitempty"`
	// Shadow holds the newest would-have decisions while the Stage observes,
	// newest first.
	// +optional
	// +kubebuilder:validation:MaxItems=20
	Shadow []Shadow `json:"shadow,omitempty"`
	// Proposal is the next level Pacto proposes, or why not yet.
	// +optional
	Proposal *Proposal `json:"proposal,omitempty"`
}

// Condition is a Kubernetes status condition, so `kubectl wait
// --for=condition=Ready`, kstatus and Argo CD read it. Write it with
// SetCondition.
type Condition struct {
	Type string `json:"type"`
	// +kubebuilder:validation:Enum=True;False;Unknown
	Status string `json:"status"`
	// +optional
	Reason string `json:"reason,omitempty"`
	// +optional
	Message string `json:"message,omitempty"`
	// LastTransitionTime is when Status last changed (RFC 3339).
	// +optional
	LastTransitionTime string `json:"lastTransitionTime,omitempty"`
	// ObservedGeneration is the Stage generation the condition was set from.
	// +optional
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`
}

// Recheck is one run of the verify gates on a version that already shipped.
type Recheck struct {
	// Operation is the uid of the operation that shipped the version.
	Operation string `json:"operation"`
	Digest    string `json:"digest"`
	// At is when the gates ran (RFC 3339).
	At       string    `json:"at"`
	Verdicts []Verdict `json:"verdicts,omitempty"`
}

// Params are the operation parameters. On the pointer facet From and To are
// OCI manifest digests; on the level facet they are level names; on the
// provision facet they are full consumer contract references
// (<repo>@sha256:<digest>), the revision provisioned before and the one
// running now, never deploy-artifact digests.
type Params struct {
	// +optional
	From string `json:"from,omitempty"`
	// +optional
	To string `json:"to,omitempty"`
	// Undoes is the uid of the operation a rollback undoes.
	// +optional
	Undoes string `json:"undoes,omitempty"`
	// Record is the id of the upstream stand-in an acknowledge accepts.
	// +optional
	Record string `json:"record,omitempty"`
	// Publisher is the signer a trust operation asks a person to confirm.
	// +optional
	Publisher *PublisherIdentity `json:"publisher,omitempty"`
	// Stages are, on an autonomy ramp, the namespace/name of every Stage
	// whose approval.always it lifts, sorted. Records that carry it need
	// core release C to read.
	// +optional
	// +kubebuilder:validation:MaxItems=16
	Stages []string `json:"stages,omitempty"`
	// PlanDigest is the ProvisionPlanDigest of the resource changes a
	// provision operation was raised for, so its intent digest, and every
	// approval, covers them.
	// +optional
	PlanDigest string `json:"planDigest,omitempty"`
	// Replicas is the replica count a scale-override sets until ExpiresAt.
	// +optional
	// +kubebuilder:validation:Minimum=0
	// +kubebuilder:validation:Maximum=1000
	Replicas *int32 `json:"replicas,omitempty"`
	// ExpiresAt is when a scale-override is reverted (RFC 3339).
	// +optional
	ExpiresAt string `json:"expiresAt,omitempty"`
	// Claim is the secrets-store offering claim a rotate-secret rotates.
	// +optional
	Claim string `json:"claim,omitempty"`
	// Key is the key of Claim a rotate-secret rotates. Never a value.
	// +optional
	Key string `json:"key,omitempty"`
	// Namespace is where a break-glass elevates: the Stage's own.
	// +optional
	Namespace string `json:"namespace,omitempty"`
	// Role is the fixed role a break-glass elevates to (BreakGlassRoles).
	// +optional
	Role string `json:"role,omitempty"`
	// Minutes is how long a break-glass elevation lasts.
	// +optional
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=1440
	Minutes int32 `json:"minutes,omitempty"`
	// Sandbox, on a provision, asks for a sandbox instance of an offering
	// instead of what the running revision asks for: From and To stay
	// empty.
	// +optional
	Sandbox *SandboxParams `json:"sandbox,omitempty"`
	// Restore is what a restore operation brings back and where; on a
	// backup, only the configuration it backs up.
	// +optional
	Restore *RestoreParams `json:"restore,omitempty"`
	// DeleteData is what a delete-data operation deletes.
	// +optional
	DeleteData *DeleteDataParams `json:"deleteData,omitempty"`
}

// DeleteDataParams names what a delete-data deletes: what a retire of one
// configuration kept on purpose (deletionPolicy Orphan).
type DeleteDataParams struct {
	// Configuration is the retired consumer configuration whose kept
	// objects are deleted.
	// +kubebuilder:validation:MaxLength=63
	Configuration string `json:"configuration" doc:"The retired consumer configuration whose kept objects the operation deletes"`
}

// RestoreParams is what a restore brings back: the backup of one
// configuration's offering, at a snapshot or a point in time (neither is
// the newest backup), into the namespace the backup came from (empty) or a
// new namespace a person names.
type RestoreParams struct {
	// Configuration is the consumer configuration whose offering keeps the
	// backup (backup or postgresql); empty is the one configuration of the
	// running revision whose offering keeps a backup.
	// +optional
	// +kubebuilder:validation:MaxLength=63
	Configuration string `json:"configuration,omitempty" doc:"The consumer configuration whose offering keeps the backup; empty is the one configuration whose offering keeps a backup"`
	// Snapshot names the backup to restore.
	// +optional
	// +kubebuilder:validation:MaxLength=253
	Snapshot string `json:"snapshot,omitempty" doc:"The backup or snapshot to restore; with neither snapshot nor pointInTime, the newest"`
	// PointInTime is the moment to restore to (RFC 3339).
	// +optional
	PointInTime string `json:"pointInTime,omitempty" format:"date-time" doc:"The moment to restore to (RFC 3339), for an offering that keeps a continuous log"`
	// TargetNamespace is where the data is restored: empty is the namespace
	// the backup came from.
	// +optional
	// +kubebuilder:validation:MaxLength=63
	TargetNamespace string `json:"targetNamespace,omitempty" doc:"Where the data is restored: empty is the namespace the backup came from, or a new namespace a person names"`
}

// Actor is the apiserver identity that created the operation.
type Actor struct {
	User string `json:"user"`
	// +optional
	Groups []string `json:"groups,omitempty"`
}

// Principal is a person an agent says it acts for. It is asserted, never
// verified.
type Principal struct {
	User string `json:"user"`
}

// Verdict is one gate's answer plus a citation that can be re-run.
type Verdict struct {
	Gate string `json:"gate"`
	// +kubebuilder:validation:Enum=pre;verify
	Phase string `json:"phase"`
	// +kubebuilder:validation:Enum=Pass;Fail;Unknown
	Result Result `json:"result"`
	// +optional
	Citation map[string]string `json:"citation,omitempty"`
	// +optional
	Message string `json:"message,omitempty"`
	// Cause is the error of the registry, network or cluster call the
	// verdict could not complete, kept apart from Message: the person
	// running Pacto reads it, and a remote caller of the dashboard or an
	// HTTP MCP server reads fixed words in its place.
	// +optional
	Cause string `json:"cause,omitempty"`
}

// Cause is why an operation was raised. A person or an agent sets one field;
// a verdict they cite is re-run when the operation is admitted. An automatic
// rollback names the failed operation and, when a gate failed it, the verdict.
type Cause struct {
	// Operation is the uid of the operation that caused this one.
	// +optional
	Operation string `json:"operation,omitempty"`
	// +optional
	Verdict *Verdict `json:"verdict,omitempty"`
	// +optional
	Reason string `json:"reason,omitempty"`
}

// SourceRef is one source an applier may read what it applies from: a Git
// repository or an OCI artifact. It is signed into records, so it never
// carries a credential.
type SourceRef struct {
	// +kubebuilder:validation:Enum=git;oci
	Kind string `json:"kind"`
	// +kubebuilder:validation:MaxLength=512
	URL string `json:"url"`
	// Revision is a Git branch, tag or commit, or an OCI digest.
	// +optional
	// +kubebuilder:validation:MaxLength=512
	Revision string `json:"revision,omitempty"`
	// +optional
	// +kubebuilder:validation:MaxLength=512
	Path string `json:"path,omitempty"`
	// Chart is the chart a Helm source renders, when it is one.
	// +optional
	// +kubebuilder:validation:MaxLength=512
	Chart string `json:"chart,omitempty"`
}

// SourceSwitch is the source an adopt or release moves an applier from and
// to.
type SourceSwitch struct {
	From SourceRef `json:"from"`
	To   SourceRef `json:"to"`
}

// OperationSpec is the intent. It is frozen at admission.
// +kubebuilder:validation:XValidation:rule="has(self.stage) && size(self.stage) > 0 ? !has(self.environment) : (self.type == 'delivery.pacto.trianalab.io/provision' && has(self.environment))",message="set exactly one of stage and environment; an operation with environment and no Stage is of type delivery.pacto.trianalab.io/provision"
type OperationSpec struct {
	// +kubebuilder:validation:Enum=delivery.pacto.trianalab.io/promote;delivery.pacto.trianalab.io/rollback;delivery.pacto.trianalab.io/override;delivery.pacto.trianalab.io/unfreeze;delivery.pacto.trianalab.io/freeze;delivery.pacto.trianalab.io/autonomy;delivery.pacto.trianalab.io/acknowledge;delivery.pacto.trianalab.io/trust;delivery.pacto.trianalab.io/autonomy-ramp;delivery.pacto.trianalab.io/provision;delivery.pacto.trianalab.io/restore;delivery.pacto.trianalab.io/backup;delivery.pacto.trianalab.io/delete-data;delivery.pacto.trianalab.io/adopt;delivery.pacto.trianalab.io/release;delivery.pacto.trianalab.io/restart;delivery.pacto.trianalab.io/scale-override;delivery.pacto.trianalab.io/rotate-secret;delivery.pacto.trianalab.io/pause;delivery.pacto.trianalab.io/resume;delivery.pacto.trianalab.io/break-glass;delivery.pacto.trianalab.io/unplanned-change
	Type string `json:"type"`
	// Stage is the name of a Stage in the operation's namespace; empty on
	// an operation that provisions an environment, which has no Stage
	// before its cluster exists.
	// +optional
	Stage string `json:"stage,omitempty"`
	// Environment is the environment a Stage-less provision operation
	// creates, updates or deletes, built from the offering it declares.
	// +optional
	Environment string `json:"environment,omitempty"`
	// +kubebuilder:validation:Enum=pointer;freeze;level;upstream;trust;ramp;provision;restore;source;workload;secret;pause;access
	Facet string `json:"facet"`
	// +optional
	Params Params `json:"params,omitzero"`
	// IntentDigest is what plan() returned; the promoter recomputes it.
	// +optional
	IntentDigest string `json:"intentDigest,omitempty"`
	// +optional
	Reason string `json:"reason,omitempty"`
	// +optional
	CorrelationID string `json:"correlationID,omitempty"`
	// IdempotencyKey makes a retried day-2 operation a no-op: a second
	// operation of the same type on the same Stage with the same key
	// concludes Succeeded without acting. It is not part of the intent.
	// +optional
	// +kubebuilder:validation:MaxLength=128
	IdempotencyKey string `json:"idempotencyKey,omitempty"`
	Actor          Actor  `json:"actor"`
	// +optional
	OnBehalfOf *Principal `json:"onBehalfOf,omitempty"`
	// RequestedBy is who caused an environment operation the promoter
	// raised: the verified publisher of the revision that declares the
	// environment, with its actor kind. Only the promoter may set it.
	// +optional
	RequestedBy *PublisherIdentity `json:"requestedBy,omitempty"`
	// +optional
	Cause *Cause `json:"cause,omitempty"`
	// Source is the source switch an adopt or release asks for, bound by
	// the intent digest so an approval covers exactly this switch.
	// +optional
	Source *SourceSwitch `json:"source,omitempty"`
	// Witnessed marks an override or an unplanned-change the promoter raised
	// for an edit it saw but did not make. Only the promoter may set it.
	// +optional
	Witnessed bool `json:"witnessed,omitempty"`
}

// Floor is the approval floor plan() computed: whether a human must decide,
// which decision is asked for and whose.
type Floor struct {
	// +optional
	Human bool `json:"human,omitempty"`
	// +optional
	Decision Decision `json:"decision,omitempty"`
	// Owners are the teams the question is routed to and the only ones whose
	// members may answer it: the owners of the consumers that made the floor,
	// or else the team of the Stage's own service. Empty means no team is
	// declared: nobody may answer when identities.requireOwnerTeam is true
	// (the default), else any person.
	// +optional
	Owners []string `json:"owners,omitempty"`
	// Consumers are the services that made the floor.
	// +optional
	Consumers []string `json:"consumers,omitempty"`
	// Unknowns are the Unknown verdicts the person accepts by deciding, each
	// by step gate and check: written only by askUnknown, so a floor that asks
	// to accept an unknown names every one.
	// +optional
	Unknowns []UnknownCheck `json:"unknowns,omitempty"`
}

// Prediction is what plan() expects the promoter to do.
type Prediction string

const (
	PredictProceeds Prediction = "Proceeds"
	PredictHeld     Prediction = "Held"
	PredictRejected Prediction = "Rejected"
	PredictWaits    Prediction = "Waits"
)

// Plan is plan()'s answer. It binds to the intent digest.
type Plan struct {
	IntentDigest string `json:"intentDigest"`
	Type         string `json:"type"`
	// +optional
	From string `json:"from,omitempty"`
	// +optional
	To string `json:"to,omitempty"`
	// ToVersion is the contract service.version of To, when it could be read.
	// +optional
	ToVersion string `json:"toVersion,omitempty"`
	// +optional
	Verdicts []Verdict `json:"verdicts,omitempty"`
	// +optional
	Floor Floor `json:"floor,omitzero"`
	// Question is the one question a human would be asked.
	// +optional
	Question string `json:"question,omitempty"`
	// +optional
	Conflicts []string   `json:"conflicts,omitempty"`
	Predicted Prediction `json:"predicted"`
	// ImpactDigest is the sha256 of the pkg/impact answer the floor came from.
	// +optional
	ImpactDigest string `json:"impactDigest,omitempty"`
	// Order says what must move first when a consumer running in this
	// environment does not accept the new version. Pacto only says it: it
	// never moves another service itself.
	// +optional
	Order *Order `json:"order,omitempty"`
	// Precedent is what happened the last times this version was the target
	// of a recorded operation, on any Stage that attaches records to this
	// version; a Stage whose registry serves no Referrers API reads only its
	// own stream. Clients fill it from records;
	// the promoter leaves it empty.
	// +optional
	Precedent *Precedent `json:"precedent,omitempty"`
	// Provision is the resource changes the running revision asks for in
	// this environment; on a promote, a preview of what provisioning will
	// plan after it ships.
	// +optional
	Provision *ProvisionPlan `json:"provision,omitempty"`
	// Objects is what a promote or a rollback applies differently from
	// what runs now: added, removed and changed objects, and what Pacto
	// could not compare.
	// +optional
	Objects *ObjectsDiff `json:"objects,omitempty"`
	// Source is the source switch an adopt or a release asks for, as its
	// spec binds it.
	// +optional
	Source *SourceSwitch `json:"source,omitempty"`
	// Waves are the waves pacto.waves moves the version through and the
	// one this Stage is in.
	// +optional
	Waves *WavePlan `json:"waves,omitempty"`
	// ErrorBudget is the error budget pacto.errorbudget or a progressive
	// gate block judged.
	// +optional
	ErrorBudget *ErrorBudget `json:"errorBudget,omitempty"`
}

// WavePlan is the waves of a promote: every wave with its Stages and the
// one the Stage planned is in (Current, from 1).
type WavePlan struct {
	Current int    `json:"current"`
	Waves   []Wave `json:"waves"`
}

// Wave is one wave: its number (from 1), state and Stages.
type Wave struct {
	Number int `json:"number"`
	// State is verified when every Stage of the wave verified the version,
	// failed when it failed on one of them, else pending.
	// +kubebuilder:validation:Enum=verified;failed;pending
	State  string       `json:"state" enum:"verified,failed,pending"`
	Stages []WaveTarget `json:"stages"`
}

// WaveTarget is one Stage of a wave: its key (StageKey) and what it did
// with the version.
type WaveTarget struct {
	Stage string `json:"stage"`
	// +kubebuilder:validation:Enum=verified;failed;pending
	State string `json:"state" enum:"verified,failed,pending"`
}

// Precedent is what the records attached to a version say happened to it.
// With completeness partial, no entry for a Stage proves nothing.
type Precedent struct {
	Completeness string `json:"completeness"`
	// +optional
	Note string `json:"note,omitempty"`
	// +optional
	Entries []PrecedentEntry `json:"entries,omitempty"`
}

// PrecedentEntry is one recorded operation that moved, or tried to move, a
// Stage to the version.
type PrecedentEntry struct {
	Stream  string  `json:"stream"`
	Seq     int64   `json:"seq"`
	Type    string  `json:"type"`
	Outcome Outcome `json:"outcome"`
	// +optional
	Verification Verification `json:"verification,omitempty"`
	// +optional
	Reason string `json:"reason,omitempty"`
	// +optional
	Finished string `json:"finished,omitempty"`
	Record   string `json:"record"`
}

// Order is what must move before a blocked promote can ship with no person
// approving a break. Compatibility is judged per consumer from the version
// range it declares, not from which fields or endpoints it uses.
type Order struct {
	// MoveFirst names every consumer running in this environment whose
	// declared range does not accept the new version.
	MoveFirst []MoveFirst `json:"moveFirst"`
	// Unknown says why the list may be incomplete: a partial graph, a range
	// Pacto cannot read or a consumer it cannot place. Empty means Pacto saw
	// every consumer running here.
	// +optional
	Unknown []string `json:"unknown,omitempty"`
}

// MoveFirst is one consumer that must move before the provider can.
type MoveFirst struct {
	// Service is the consumer.
	Service string `json:"service"`
	// +optional
	Domain string `json:"domain,omitempty"`
	// Version is the consumer version running here that does not accept the
	// new provider version.
	// +optional
	Version string `json:"version,omitempty"`
	// Accepts is the range that version declares on the provider.
	// +optional
	Accepts string `json:"accepts,omitempty"`
	// Stage is the consumer's Stage in this environment, the one to promote.
	// +optional
	Stage *StageRef `json:"stage,omitempty"`
	// Candidate is the newest version of the consumer its upstream Stage
	// offered and verified that is newer than the one running here, accepts
	// both the provider version running here and the new one, accepts what
	// its other dependencies run here and is accepted by the range every
	// Pacto here declares on it, so it can move first without breaking a
	// range Pacto can see. Absent when there is none or Pacto cannot tell.
	// +optional
	Candidate *Candidate `json:"candidate,omitempty"`
	// Unknown says why Pacto cannot tell whether such a version exists.
	// +optional
	Unknown string `json:"unknown,omitempty"`
	// Message says all of the above in plain words.
	Message string `json:"message"`
}

// Candidate is a verified consumer version that can move first.
type Candidate struct {
	Digest  string `json:"digest"`
	Version string `json:"version,omitempty"`
	// Accepts is the range it declares on the provider; empty when it no
	// longer depends on it.
	// +optional
	Accepts string `json:"accepts,omitempty"`
	// VerifiedOn is the upstream Stage that verified it.
	VerifiedOn StageRef `json:"verifiedOn"`
}

// ApprovalRecord is an approval the promoter consumed.
type ApprovalRecord struct {
	Name     string   `json:"name"`
	By       string   `json:"by"`
	Decision Decision `json:"decision"`
	// +optional
	Note string `json:"note,omitempty"`
	// +optional
	AuthTime string `json:"authTime,omitempty"`
	// ClassifiedBy is how the approver was classified as a person.
	// +optional
	ClassifiedBy ClassSource `json:"classifiedBy,omitempty"`
	// Access is what let the approver decide, such as
	// "update deployments/checkout in payments".
	// +optional
	Access string `json:"access,omitempty"`
	// AccessSource is who answered Access: subject-access-review or
	// self-subject-access-review.
	// +optional
	AccessSource string `json:"accessSource,omitempty"`
	// AccessAt is when Access was answered (RFC 3339).
	// +optional
	AccessAt string `json:"accessAt,omitempty"`
	// Record is the id of the approval's signed record: the sha256 of its
	// signed payload.
	// +optional
	Record string `json:"record,omitempty"`
	// Signer is who signed that record.
	// +optional
	Signer *ApprovalSigner `json:"signer,omitempty"`
	// Accepted names each Unknown the decision accepted (ApprovalSpec.Accepts).
	// +optional
	Accepted []UnknownCheck `json:"accepted,omitempty"`
	// ApprovedPast names each failure the decision approved past
	// (ApprovedPastFor), as its signed record names it.
	// +optional
	ApprovedPast []UnknownCheck `json:"approvedPast,omitempty"`
}

// PointerChange is the pointer before and after an operation.
type PointerChange struct {
	// +optional
	Before string `json:"before,omitempty"`
	// +optional
	After string `json:"after,omitempty"`
}

// Times are RFC 3339 timestamps.
type Times struct {
	// +optional
	Admitted string `json:"admitted,omitempty"`
	// +optional
	Started string `json:"started,omitempty"`
	// +optional
	Applied string `json:"applied,omitempty"`
	// +optional
	Finished string `json:"finished,omitempty"`
	// Held is when the operation was last held for a person. An approval
	// created before it answered an earlier question and does not count.
	// +optional
	Held string `json:"held,omitempty"`
	// +optional
	ApprovalDeadline string `json:"approvalDeadline,omitempty"`
	// +optional
	ExecutionDeadline string `json:"executionDeadline,omitempty"`
	// +optional
	VerifyDeadline string `json:"verifyDeadline,omitempty"`
	// ProvisionDeadline is how long an applied promote waits for the
	// resources its revision asks for before it verifies (ProvisionWait);
	// set while it waits.
	// +optional
	ProvisionDeadline string `json:"provisionDeadline,omitempty"`
	// VerifyStarted is when the verify window started: when the version
	// was applied, or once the resources its revision asks for read Ready.
	// +optional
	VerifyStarted string `json:"verifyStarted,omitempty"`
}

// OperationStatus is written only by the promoter.
type OperationStatus struct {
	// +optional
	Phase Phase `json:"phase,omitempty"`
	// Guarded says the promoter found its admission policies guarding the
	// cluster when it admitted this operation. The promoter admits nothing
	// otherwise, so it is always true. A record from an earlier promoter or
	// another cluster may lack it, and its actor and approvers are then only
	// what their writers claimed.
	// +optional
	Guarded bool `json:"guarded,omitempty"`
	// +optional
	Outcome Outcome `json:"outcome,omitempty"`
	// +optional
	Verification Verification `json:"verification,omitempty"`
	// Reason is the machine reason for the outcome or the hold (PlanStale,
	// PointerMoved, NoStage, ...).
	// +optional
	Reason string `json:"reason,omitempty"`
	// +optional
	Message string `json:"message,omitempty"`
	// Question is what a human is asked while the operation is Held.
	// +optional
	Question string `json:"question,omitempty"`
	// +optional
	ActorClass ActorClass `json:"actorClass,omitempty"`
	// ActorClassifiedBy is how the actor's class was decided.
	// +optional
	ActorClassifiedBy ClassSource `json:"actorClassifiedBy,omitempty"`
	// +optional
	Plan *Plan `json:"plan,omitempty"`
	// +optional
	Verdicts []Verdict `json:"verdicts,omitempty"`
	// +optional
	Approvals []ApprovalRecord `json:"approvals,omitempty"`
	// ApprovedTeams are the teams the question is asked of (plan.floor.owners)
	// that an approval counted for since the operation was last held. A change
	// asked of several teams goes ahead only once every one of them answered.
	// +optional
	ApprovedTeams []string `json:"approvedTeams,omitempty"`
	// +optional
	Pointer PointerChange `json:"pointer,omitzero"`
	// Applied is true once the pointer moved for this operation.
	// +optional
	Applied bool `json:"applied,omitempty"`
	// +optional
	Times Times `json:"times,omitzero"`
	// +optional
	Seq int64 `json:"seq,omitempty"`
	// Policy is the Stage spec the operation concluded under, taken when it
	// concluded, so its record says what governed it however late it is
	// written.
	// +optional
	Policy *StageSpec `json:"policy,omitempty"`
	// StageUID is the uid of the Stage that gave the operation its seq. A
	// Stage deleted and recreated with the same name starts its seqs over,
	// and an operation left over from the old one is not part of the new one.
	// +optional
	StageUID string `json:"stageUID,omitempty"`
	// Record is the signed record of this operation, once the recorder wrote
	// it. Only the recorder writes it.
	// +optional
	Record *RecordRef `json:"record,omitempty"`
	// IntentRecord is the signed record of this operation's intent, written
	// once the promoter admitted it. Only the recorder writes it.
	// +optional
	IntentRecord *ApprovalRecordRef `json:"intentRecord,omitempty"`
	// Environment is the declaration an environment operation was last
	// planned from: what its intent hands off once it succeeds. Only the
	// promoter writes it.
	// +optional
	Environment *EnvironmentApplied `json:"environment,omitempty"`
}

// RecordRef names an operation's record.
type RecordRef struct {
	// Digest is the record id: the sha256 of its signed payload.
	Digest string `json:"digest"`
	// Seq is the record's place in the stream.
	Seq int64 `json:"seq"`
	// Kind is operation, or unrecordable when a pre-sign check refused it.
	Kind string `json:"kind"`
	// Refused names the check and why, for an unrecordable record.
	// +optional
	Refused string `json:"refused,omitempty"`
}

// ApprovalSpec is a human decision bound to one operation uid and intent digest.
type ApprovalSpec struct {
	// Operation is the operation's name, for people. Matching uses the uid.
	Operation    string `json:"operation"`
	OperationUID string `json:"operationUID"`
	IntentDigest string `json:"intentDigest"`
	// +kubebuilder:validation:Enum=approve;reject;accept-unknown
	Decision Decision `json:"decision"`
	// +optional
	Note string `json:"note,omitempty"`
	// By must equal the apiserver username of whoever created the Approval.
	By string `json:"by"`
	// AuthTime is the login time the apiserver reported for that user
	// (userInfo.extra["delivery.pacto.trianalab.io/auth-time"], RFC 3339 or Unix seconds).
	// +optional
	AuthTime string `json:"authTime,omitempty"`
	// Groups must equal the groups of whoever created the Approval. The
	// promoter accepts it only when one of them names a team the question
	// was routed to.
	// +optional
	Groups []string `json:"groups,omitempty"`
	// Record names the keyless approval record this Approval is a view of.
	// Only the recorder sets it.
	// +optional
	Record string `json:"record,omitempty"`
	// SignedAt is the verified signing time of that record (RFC 3339).
	// Only the recorder sets it.
	// +optional
	SignedAt string `json:"signedAt,omitempty"`
	// Accepts names each Unknown this decision accepts, by step gate and
	// check: an approve or accept-unknown names exactly the unknowns the
	// operation's floor asks a person to accept (AcceptsRefusal), a reject
	// names none.
	// +optional
	// +kubebuilder:validation:MaxItems=64
	Accepts []UnknownCheck `json:"accepts,omitempty"`
}

// ApprovalStatus is written only by the recorder.
type ApprovalStatus struct {
	// Record is the approval's signed record, once the recorder wrote it.
	// +optional
	Record *ApprovalRecordRef `json:"record,omitempty"`
}

// ApprovalRecordRef names an approval or intent record in a registry.
type ApprovalRecordRef struct {
	// Digest is the record id: the sha256 of its signed payload.
	Digest string `json:"digest"`
	// Ref is where it is: <repository>@<manifest digest>.
	Ref string `json:"ref"`
	// Approvals is, for an intent record, the approvals repository anchor it
	// names (empty: it names none, so no keyless decision answers it).
	Approvals string `json:"approvals,omitempty"`
}

// deepCopyJSON copies in into out through JSON. Every wire type here is plain
// JSON data, so the round trip is exact, and it keeps the CRDs that embed these
// types free of hand-maintained field-by-field copies.
// ponytail: JSON round trip per copy; generate field copies if a profile ever
// shows it.
func deepCopyJSON[T any](in, out *T) {
	b, _ := json.Marshal(in)
	var fresh T
	_ = json.Unmarshal(b, &fresh)
	*out = fresh
}

// DeepCopyInto copies the receiver into out.
func (in *StageSpec) DeepCopyInto(out *StageSpec) { deepCopyJSON(in, out) }

// DeepCopyInto copies the receiver into out.
func (in *StageStatus) DeepCopyInto(out *StageStatus) { deepCopyJSON(in, out) }

// DeepCopyInto copies the receiver into out.
func (in *OperationSpec) DeepCopyInto(out *OperationSpec) { deepCopyJSON(in, out) }

// DeepCopyInto copies the receiver into out.
func (in *OperationStatus) DeepCopyInto(out *OperationStatus) { deepCopyJSON(in, out) }

// DeepCopyInto copies the receiver into out.
func (in *ApprovalSpec) DeepCopyInto(out *ApprovalSpec) { deepCopyJSON(in, out) }

// DeepCopyInto copies the receiver into out.
func (in *ApprovalStatus) DeepCopyInto(out *ApprovalStatus) { deepCopyJSON(in, out) }

// UnplannedChange is a live edit of the Stage's workload no operation or
// promotion made.
type UnplannedChange struct {
	// Manager is the field manager that wrote it (kubectl-edit, kubectl-scale...).
	Manager string `json:"manager"`
	// Workload is "Kind name".
	Workload string `json:"workload"`
	// At is when it was written (RFC 3339).
	At string `json:"at"`
	// Operation is the unplanned-change operation that recorded it.
	Operation string `json:"operation"`
	// Unknown is why Pacto cannot tell whether the write was a change
	// without a plan, so a person decides (delivery.SameSecondUnknown); empty
	// when it is one.
	// +optional
	Unknown string `json:"unknown,omitempty"`
	// Reported is every field manager whose write in At's second was
	// reported, Manager among them, so each distinct hand write is reported
	// once. Only the newest second is kept.
	// +optional
	Reported []string `json:"reported,omitempty"`
}

// ScaleOverride is a temporary replica count on the Stage's workload.
type ScaleOverride struct {
	// Operation is the uid of the scale-override that set it.
	Operation string `json:"operation"`
	// Workload is "Kind name".
	Workload string `json:"workload"`
	Replicas int32  `json:"replicas"`
	// Previous is the replica count it reverts to; nil leaves it unset.
	// +optional
	Previous *int32 `json:"previous,omitempty"`
	// ExpiresAt is when it is reverted (RFC 3339).
	ExpiresAt string `json:"expiresAt"`
}
