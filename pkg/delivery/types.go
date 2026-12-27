package delivery

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/digest"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// Operation type ids: the four Tier 0 types, freeze, autonomy, acknowledge,
// trust, the service-wide autonomy ramp, provision, restore, delete-data, adopt
// and release.
const (
	TypePromote  = "delivery.pacto.trianalab.io/promote"
	TypeRollback = "delivery.pacto.trianalab.io/rollback"
	TypeOverride = "delivery.pacto.trianalab.io/override"
	TypeUnfreeze = "delivery.pacto.trianalab.io/unfreeze"
	TypeFreeze   = "delivery.pacto.trianalab.io/freeze"
	TypeAutonomy = "delivery.pacto.trianalab.io/autonomy"
	// TypeAcknowledge accepts one unrecordable stand-in in the upstream
	// stream a Stage follows, so the Stage offers versions again.
	TypeAcknowledge = "delivery.pacto.trianalab.io/acknowledge"
	// TypeTrust asks a person to confirm a CI identity no publisher rule,
	// pin or policy covers; once it succeeds the recorder pins it.
	TypeTrust = "delivery.pacto.trianalab.io/trust"
	// TypeAutonomyRamp is the promoter's one service-wide raise: once every
	// Stage of a service earned it, a person approves lifting
	// approval.always on its non-production Pacto-created Stages.
	TypeAutonomyRamp = "delivery.pacto.trianalab.io/autonomy-ramp"
	// TypeProvision asks the provider's adapter for the resources the
	// revision running in the Stage's environment asks for through its
	// accepted offerings: create, update, replace or delete. It moves no
	// pointer.
	TypeProvision = "delivery.pacto.trianalab.io/provision"
	// TypeRestore asks the adapter of the offering that keeps a
	// configuration's backup (backup, postgresql) to restore it, at a
	// snapshot or a point in time, into the namespace the backup came from
	// or a new one a person names. It moves no pointer.
	TypeRestore = "delivery.pacto.trianalab.io/restore"
	// TypeBackup asks the adapter of the offering that keeps a
	// configuration's backup to take one now, beside its schedule. It
	// replaces no data and moves no pointer.
	TypeBackup = "delivery.pacto.trianalab.io/backup"
	// TypeDeleteData asks the Crossplane adapter to delete the objects a
	// retire of one configuration kept (deletionPolicy Orphan), exactly as
	// the adapter's signed report of that retire lists them. Only a person
	// approves it. It moves no pointer.
	TypeDeleteData = "delivery.pacto.trianalab.io/delete-data"
	// TypeAdopt switches a declared applier's source from Git to the signed
	// OCI bundle of the version it runs. Only the promoter raises it, and
	// always for a person to approve.
	TypeAdopt = "delivery.pacto.trianalab.io/adopt"
	// TypeRelease is adopt's inverse: it switches the applier back to the
	// source the adopt recorded, once the declaration is removed.
	TypeRelease = "delivery.pacto.trianalab.io/release"
	// Day-2 operations: they change what runs now, never what is declared.
	// TypeRestart rolls the Stage's workload out again.
	TypeRestart = "delivery.pacto.trianalab.io/restart"
	// TypeScaleOverride sets a temporary replica count, reverted at expiresAt.
	TypeScaleOverride = "delivery.pacto.trianalab.io/scale-override"
	// TypeRotateSecret hands a rotation to the secrets-store offering.
	TypeRotateSecret = "delivery.pacto.trianalab.io/rotate-secret"
	// TypePause stops delivery on a Stage until a TypeResume.
	TypePause  = "delivery.pacto.trianalab.io/pause"
	TypeResume = "delivery.pacto.trianalab.io/resume"
	// TypeBreakGlass is the only way to elevate: a time-boxed token for a
	// fixed role in the Stage's namespace, approved by another person.
	TypeBreakGlass = "delivery.pacto.trianalab.io/break-glass"
	// TypeUnplannedChange records a change without a plan: a live edit of
	// the Stage's workload no operation or promotion made. Only the
	// promoter raises it, witnessed; it never blocks anything.
	TypeUnplannedChange = "delivery.pacto.trianalab.io/unplanned-change"
)

// Gate ids.
const (
	GateDiff     = "pacto.diff"
	GateImpact   = "pacto.impact"
	GateContract = "pacto.contract"
	// GatePublished admits a promote only of a version `pacto publish`
	// published: signed (Flux or the registry watch verified it on the
	// candidate source) and carrying its contract.
	GatePublished = "pacto.published"
	// GateSuites holds a promote of a version that does not ship a suite
	// one of the Stage's checks runs.
	GateSuites = "pacto.suites"
	// GateEnvironment holds a promote of a version whose contract declares
	// environments but does not back the Stage's: no environment of its
	// name, or values that fail their configuration schemas.
	GateEnvironment = "pacto.environment"
	// GateApplier refuses a promote while the Stage's applier is not the
	// manager that owns the workloads it delivers (status.applier): Pacto
	// never writes a pointer another manager may overwrite.
	GateApplier = "pacto.applier"
	// GateAutonomy judges a change of level.
	GateAutonomy = "pacto.autonomy"
	// GateProvisionTarget admits a provision only of the revision running
	// in the Stage's environment: provisioning follows the running revision.
	GateProvisionTarget = "pacto.provisionTarget"
	// GateOffering admits a provision only through an offering that is
	// pinned by digest, accepted, inside the dependency's range and able to
	// meet what the dependency requires.
	GateOffering = "pacto.offering"
	// GateParameters refuses values outside an offering's closed parameters.
	GateParameters = "pacto.parameters"
	// GateDestructive asks a person for every delete, replace or shrink of a
	// stateful offering; it never passes one.
	GateDestructive = "pacto.destructive"
	// GateVulnerabilities refuses or holds a promote by the vulnerabilities
	// in the signed evidence attached to its images (Gates.Vulnerabilities).
	GateVulnerabilities = "pacto.vulnerabilities"
	// GateWaves moves a promote through waves of the Stages that deliver
	// the service to the same environment (Gates.Waves): a Stage waits until
	// every Stage of the waves before its own verified the version, and a
	// failure there holds it for a person.
	GateWaves = "pacto.waves"
	// GateErrorBudget holds a promote for a person while less of the
	// service's error budget remains than the Stage asks
	// (Gates.ErrorBudget), and while it is unknown.
	GateErrorBudget = "pacto.errorbudget"
	// GateRestore admits a restore only of the running revision's
	// configuration, through an offering that offers the restore asked,
	// into the namespace the backup came from or a new one a person names.
	GateRestore = "pacto.restore"
	// GateBackup admits a backup only of the running revision's
	// configuration, through an offering that keeps a backup.
	GateBackup = "pacto.backup"
	// GateDeleteData admits a delete-data only of the objects the newest
	// signed report of the configuration says its retire kept.
	GateDeleteData = "pacto.deleteData"
)

// OperationType is a type descriptor: what an operation of this type changes,
// what checks it, when a person is needed and how it is undone. Agents discover
// types; they never register them. The types are compiled-in
// values and a switch on Facet executes them.
type OperationType struct {
	ID          string       `json:"id"`
	Version     string       `json:"version"`
	Description string       `json:"description"`
	Facet       string       `json:"facet"`
	Params      []string     `json:"params"`
	Raisers     []ActorClass `json:"raisers"`
	// RequiresWitnessed is the class that may raise this type only as a
	// witnessed operation (the promoter recording an edit it did not make).
	RequiresWitnessed ActorClass `json:"requiresWitnessed,omitempty"`
	PreGates          []string   `json:"preGates"`
	VerifyGates       []string   `json:"verifyGates"`
	ApprovalFloor     string     `json:"approvalFloor"`
	Inverse           string     `json:"inverse,omitempty"`
	Cancellable       string     `json:"cancellable"`
	ApprovalDeadline  string     `json:"approvalDeadline"`
	ExecutionDeadline string     `json:"executionDeadline"`
}

// Digest is the sha256 of the descriptor's encoding/json bytes. Records cite it.
func (t OperationType) Digest() string {
	b, _ := json.Marshal(t)
	return digest.Of(b)
}

// Deadlines returns the type's approval and execution deadlines, with the
// Stage's overrides applied when they parse.
func (t OperationType) Deadlines(stage Deadlines) (approval, execution time.Duration) {
	approval = durationOr(stage.Approval, t.ApprovalDeadline)
	execution = durationOr(stage.Execution, t.ExecutionDeadline)
	return approval, execution
}

// durationOr parses v, falling back to def (which always parses).
func durationOr(v, def string) time.Duration {
	if d, err := time.ParseDuration(v); err == nil && d > 0 {
		return d
	}
	d, _ := time.ParseDuration(def)
	return d
}

const (
	defaultApprovalDeadline  = "24h"
	defaultExecutionDeadline = "15m"
	// DefaultVerifyWindow applies when a Stage does not set one.
	DefaultVerifyWindow = "5m"
	// DefaultRecheck is how often a shipped version is checked again.
	DefaultRecheck = "1m"
)

// sourcePreGates and sourceFloorText are what adopt and release share: the
// switch is judged like the promote of the version it delivers, readiness
// included, and always waits for a person.
var sourcePreGates = []string{GatePublished, GateApplier, GateManifests, GateImpact, GateEnvironment, GateReadiness}

const sourceFloorText = "always one person: the switch changes what applies; agents and the promoter never count, whatever the Stage's level; into a production Stage, a readiness below minScore or expired (pacto.readiness) is rejected, and one Pacto cannot read asks a person to accept the unknown"

var tier0 = []OperationType{
	{
		ID: TypePromote, Version: "1.0.0", Facet: FacetPointer,
		Description:       "Move the Stage pointer to a new digest. The only way to ship a version.",
		Params:            []string{"from", "to"},
		Raisers:           []ActorClass{ClassAgent, ClassHuman, ClassController},
		PreGates:          []string{GatePublished, GateApplier, GateManifests, GateReadiness, GateDiff, GateImpact, GateSuites, GateEnvironment},
		VerifyGates:       []string{GateContract},
		ApprovalFloor:     "pkg/impact: no person when no consumer is incompatible or unknown, the analysis is complete and the version to roll back to is verified; an incompatible consumer, or one whose required guarantee the version does not meet, asks its owners; a version whose contract declares environments but none for the Stage's spec.environment, or values there that fail their schemas, asks the service's team; anything Pacto cannot see, a suite a Stage check runs that the version does not ship or environment values Pacto cannot check, asks a person to accept the unknown; with spec.records.required, an agent or promoter promote asks a person while the Stage's records are not being written; a workload another manager owns, or whose manager Pacto cannot tell (pacto.applier), refuses the promote, and nobody can accept it; a version the manifest inspector refuses (pacto.manifests) is rejected and nobody can accept it; one whose objects it cannot read asks a person to accept the unknown; into a production Stage, a readiness below minScore or expired (pacto.readiness) is rejected and nobody can accept it; one Pacto cannot read asks a person to accept the unknown",
		Inverse:           TypeRollback,
		Cancellable:       "until the pointer moves",
		ApprovalDeadline:  defaultApprovalDeadline,
		ExecutionDeadline: defaultExecutionDeadline,
	},
	{
		ID: TypeRollback, Version: "1.0.0", Facet: FacetPointer,
		Description:       "Undo one specific operation: move the pointer back to that operation's before digest.",
		Params:            []string{"from", "to", "undoes"},
		Raisers:           []ActorClass{ClassAgent, ClassHuman, ClassController},
		PreGates:          []string{},
		VerifyGates:       []string{GateContract},
		ApprovalFloor:     "none, unless a person or agent raised it and a consumer does not accept the version it returns to: then that consumer's team approves; only a person or break-glass may undo a rollback or an override, which for anyone else is a promote; an agent rollback on a frozen Stage needs a Fail verdict as its cause; with spec.records.required, an agent or promoter rollback asks a person while the Stage's records are not being written",
		Inverse:           TypePromote,
		Cancellable:       "until the pointer moves",
		ApprovalDeadline:  defaultApprovalDeadline,
		ExecutionDeadline: defaultExecutionDeadline,
	},
	{
		ID: TypeOverride, Version: "1.0.0", Facet: FacetPointer,
		Description:       "Break glass: move the pointer at once, with no gates, and freeze the Stage until a person unfreezes it.",
		Params:            []string{"from", "to"},
		Raisers:           []ActorClass{ClassBreakGlass},
		RequiresWitnessed: ClassController,
		PreGates:          []string{},
		VerifyGates:       []string{},
		ApprovalFloor:     "none",
		Inverse:           TypeUnfreeze,
		Cancellable:       "never",
		ApprovalDeadline:  defaultApprovalDeadline,
		ExecutionDeadline: defaultExecutionDeadline,
	},
	{
		ID: TypeUnfreeze, Version: "1.0.0", Facet: FacetFreeze,
		Description:       "Clear a freeze or an auto-hold so automation may move the Stage again.",
		Params:            []string{},
		Raisers:           []ActorClass{ClassHuman, ClassBreakGlass},
		PreGates:          []string{},
		VerifyGates:       []string{},
		ApprovalFloor:     "none",
		Cancellable:       "until it applies",
		ApprovalDeadline:  defaultApprovalDeadline,
		ExecutionDeadline: defaultExecutionDeadline,
	},
	{
		ID: TypeFreeze, Version: "1.0.0", Facet: FacetFreeze,
		Description:       "Freeze the Stage on the version it runs, so automation stops moving it until a person unfreezes it. The promoter raises one when a check after release fails and it cannot roll back, so the record names the failed version. For a recurring hold by day and hour in a timezone, plan a window policy, a block of kind policy (pacto_block_plan).",
		Params:            []string{"from"},
		Raisers:           []ActorClass{ClassHuman, ClassBreakGlass, ClassController},
		PreGates:          []string{},
		VerifyGates:       []string{},
		ApprovalFloor:     "none",
		Inverse:           TypeUnfreeze,
		Cancellable:       "until it applies",
		ApprovalDeadline:  defaultApprovalDeadline,
		ExecutionDeadline: defaultExecutionDeadline,
	},
	{
		ID: TypeAutonomy, Version: "1.0.0", Facet: FacetLevel,
		Description:       "Move the Stage one level up or down the autonomy ladder: observe, advise, auto-nonbreaking, autonomous.",
		Params:            []string{"from", "to"},
		Raisers:           []ActorClass{ClassHuman, ClassAgent, ClassBreakGlass, ClassController},
		PreGates:          []string{GateAutonomy},
		VerifyGates:       []string{},
		ApprovalFloor:     "raise one level: a person other than the raiser, from the team of the running service; lower: none. The promoter only steps down one level from an automatic level, and an agent never lowers to observe; raising a production Stage to an automatic level needs a passing readiness",
		Inverse:           TypeAutonomy,
		Cancellable:       "until it applies",
		ApprovalDeadline:  defaultApprovalDeadline,
		ExecutionDeadline: defaultExecutionDeadline,
	},
	{
		ID: TypeAutonomyRamp, Version: "1.0.0", Facet: FacetRamp,
		Description:       "Raised by the promoter only: lifts approval.always on the non-production Stages Pacto created for one service.",
		Params:            []string{"stages"},
		Raisers:           []ActorClass{ClassController},
		PreGates:          []string{GateAutonomy},
		VerifyGates:       []string{},
		ApprovalFloor:     "always a person from the team of the service running on the anchor, who passes the workload SAR on every listed Stage; production keeps approval.always",
		Cancellable:       "until it applies",
		ApprovalDeadline:  defaultApprovalDeadline,
		ExecutionDeadline: defaultExecutionDeadline,
	},
	{
		ID: TypeAcknowledge, Version: "1.0.0", Facet: FacetUpstream,
		Description:       "Acknowledge one unrecordable stand-in in the upstream stream this Stage follows, after a person checked what the operation did upstream, so the Stage offers versions again. It needs a reason, and the record keeps who acknowledged which stand-in.",
		Params:            []string{"record"},
		Raisers:           []ActorClass{ClassHuman, ClassBreakGlass},
		PreGates:          []string{},
		VerifyGates:       []string{},
		ApprovalFloor:     "none; only a person of the team of the service running on the Stage, or break-glass",
		Cancellable:       "until it applies",
		ApprovalDeadline:  defaultApprovalDeadline,
		ExecutionDeadline: defaultExecutionDeadline,
	},
	{
		ID: TypeTrust, Version: "1.0.0", Facet: FacetTrust,
		Description:       "Confirm that a CI identity no publisher rule, pin or policy covers may publish the Stage's service. The promoter raises it from the registry watch; once a person approves, the recorder writes a signed pin the watch reads, and a later different signer asks again.",
		Params:            []string{"to", "publisher"},
		Raisers:           []ActorClass{ClassController},
		PreGates:          []string{},
		VerifyGates:       []string{},
		ApprovalFloor:     "always a person who may update the workload of the service's first Stage (and, when owner teams narrow who may answer, in the team of the service running there); an agent never decides",
		Cancellable:       "until approved",
		ApprovalDeadline:  defaultApprovalDeadline,
		ExecutionDeadline: defaultExecutionDeadline,
	},
	{
		ID: TypeProvision, Version: "1.0.0", Facet: FacetProvision,
		Description:       "Hand the provider's adapter the resource changes the revision running in the Stage's environment asks for through its accepted offerings: create, update, replace or delete. It moves no pointer, and Succeeded means the signed intent was recorded for the adapter.",
		Params:            []string{"from", "to", "planDigest"},
		Raisers:           []ActorClass{ClassController, ClassHuman, ClassAgent},
		PreGates:          []string{GateProvisionTarget, GateOffering, GateParameters, GateImpact, GateDestructive},
		VerifyGates:       []string{},
		ApprovalFloor:     "a person decides any gate Pacto cannot answer, every delete, replace or shrink of a stateful offering, every change in production or in an environment Pacto cannot tell is not production, and every change on a Stage whose level is not automatic; no autonomy level lifts the first three. A refused offering, out-of-range parameters or a revision that is not the running one is rejected and nobody can accept it",
		Cancellable:       "until approved",
		ApprovalDeadline:  defaultApprovalDeadline,
		ExecutionDeadline: defaultExecutionDeadline,
	},
	{
		ID: TypeRestore, Version: "1.0.0", Facet: FacetRestore,
		Description:       "Hand the adapter of the offering that keeps a configuration's backup a restore, at a snapshot or a point in time, into the namespace the backup came from or a new namespace a person names. It moves no pointer, and Succeeded means the signed intent was recorded for the adapter. Undo it by restoring an earlier backup: pacto_delivery_undo_plan says so.",
		Params:            []string{"to", "restore", "planDigest"},
		Raisers:           []ActorClass{ClassHuman, ClassAgent, ClassController},
		PreGates:          []string{GateRestore, GateDestructive},
		VerifyGates:       []string{},
		ApprovalFloor:     "a person decides every restore that replaces data (DestructiveNeedsPerson: the plan lists every object in the target namespace it replaces) and any restore whose target Pacto cannot read; no autonomy level lifts either. A restore into another existing namespace, of a revision that is not the running one or asking a restore the offering does not offer is rejected and nobody can accept it",
		Cancellable:       "until approved",
		ApprovalDeadline:  defaultApprovalDeadline,
		ExecutionDeadline: defaultExecutionDeadline,
	},
	{
		ID: TypeBackup, Version: "1.0.0", Facet: FacetRestore,
		Description:       "Hand the adapter of the offering that keeps a configuration's backup a backup to take now, beside its schedule. It replaces no data and moves no pointer, and Succeeded means the signed intent was recorded for the adapter. There is nothing to undo: the backup expires with the offering's retention.",
		Params:            []string{"to", "restore", "planDigest"},
		Raisers:           []ActorClass{ClassHuman, ClassAgent, ClassController},
		PreGates:          []string{GateBackup},
		VerifyGates:       []string{},
		ApprovalFloor:     "none of its own: a backup replaces no data, so the Stage's policy decides who may run it; a person decides when Pacto cannot tell the revision running or the configuration's offering. A backup of a revision that is not the running one, or of a configuration whose offering keeps no backup, is rejected and nobody can accept it",
		Cancellable:       "until approved",
		ApprovalDeadline:  defaultApprovalDeadline,
		ExecutionDeadline: defaultExecutionDeadline,
	},
	{
		ID: TypeDeleteData, Version: "1.0.0", Facet: FacetRestore,
		Description:       "Hand the Crossplane adapter the delete of the objects a retire of one configuration kept on purpose (deletionPolicy Orphan): the volume, its workload, its Secrets and claims, exactly as the adapter's signed report of that retire lists them. It moves no pointer, and Succeeded means the signed intent was recorded for the adapter. It cannot be undone.",
		Params:            []string{"deleteData", "planDigest"},
		Raisers:           []ActorClass{ClassHuman, ClassAgent},
		PreGates:          []string{GateDeleteData, GateDestructive},
		VerifyGates:       []string{},
		ApprovalFloor:     "always a person (DestructiveNeedsPerson: the plan lists every object it deletes); an agent may propose it, never approve it, and no autonomy level lifts it. A configuration whose newest signed report kept nothing, or that is not retired, is rejected and nobody can accept it",
		Cancellable:       "until approved",
		ApprovalDeadline:  defaultApprovalDeadline,
		ExecutionDeadline: defaultExecutionDeadline,
	},
	{
		ID: TypeAdopt, Version: "1.0.0", Facet: FacetSource,
		Description:       "Raised by the promoter only, for an application declared pacto.trianalab.io/delivery: oci: switch its applier's source from Git to the signed OCI bundle of the version it runs. The applier keeps applying, and the version does not change.",
		Params:            []string{"from", "to"},
		Raisers:           []ActorClass{ClassController},
		PreGates:          sourcePreGates,
		VerifyGates:       []string{},
		ApprovalFloor:     sourceFloorText,
		Inverse:           TypeRelease,
		Cancellable:       "until the source moves",
		ApprovalDeadline:  defaultApprovalDeadline,
		ExecutionDeadline: defaultExecutionDeadline,
	},
	{
		ID: TypeRelease, Version: "1.0.0", Facet: FacetSource,
		Description:       "Raised by the promoter only, once the pacto.trianalab.io/delivery declaration is removed: switch the applier back to the source the adopt recorded.",
		Params:            []string{"from", "to"},
		Raisers:           []ActorClass{ClassController},
		PreGates:          sourcePreGates,
		VerifyGates:       []string{},
		ApprovalFloor:     sourceFloorText,
		Inverse:           TypeAdopt,
		Cancellable:       "until the source moves",
		ApprovalDeadline:  defaultApprovalDeadline,
		ExecutionDeadline: defaultExecutionDeadline,
	},
}

// day2Floor is the floor every day-2 type shares: agents prepare, people
// approve.
const day2Floor = "an agent only prepares it: a person other than the agent and the person it acts for approves; a person or break-glass runs it at once"

var day2 = []OperationType{
	{
		ID: TypeRestart, Version: "1.0.0", Facet: FacetWorkload,
		Description:       "Roll the Stage's workload out again. What is declared does not change, so it is no drift. A retried restart with the same idempotency key is a no-op.",
		Params:            []string{},
		Raisers:           []ActorClass{ClassHuman, ClassAgent, ClassBreakGlass},
		PreGates:          []string{},
		VerifyGates:       []string{},
		ApprovalFloor:     day2Floor,
		Cancellable:       "until approved",
		ApprovalDeadline:  defaultApprovalDeadline,
		ExecutionDeadline: defaultExecutionDeadline,
	},
	{
		ID: TypeScaleOverride, Version: "1.0.0", Facet: FacetWorkload,
		Description:       "Set a temporary replica count on the Stage's workload, reverted automatically at expiresAt. It needs a reason; a permanent change is a contract or values change. Refused (ApplierConflict) while the applier owns spec.replicas and would revert it.",
		Params:            []string{"replicas", "expiresAt"},
		Raisers:           []ActorClass{ClassHuman, ClassAgent, ClassBreakGlass},
		PreGates:          []string{},
		VerifyGates:       []string{},
		ApprovalFloor:     day2Floor,
		Cancellable:       "until approved",
		ApprovalDeadline:  defaultApprovalDeadline,
		ExecutionDeadline: defaultExecutionDeadline,
	},
	{
		ID: TypeRotateSecret, Version: "1.0.0", Facet: FacetSecret,
		Description:       "Hand the rotation of one key of a secrets-store offering claim (every key of the claim with no key, every secrets-store claim of the service with no claim) to the offering's adapter. No value is ever written into the operation or its record; consumers restart through restart.",
		Params:            []string{"claim", "key"},
		Raisers:           []ActorClass{ClassHuman, ClassAgent, ClassBreakGlass},
		PreGates:          []string{},
		VerifyGates:       []string{},
		ApprovalFloor:     day2Floor,
		Cancellable:       "until approved",
		ApprovalDeadline:  defaultApprovalDeadline,
		ExecutionDeadline: defaultExecutionDeadline,
	},
	{
		ID: TypePause, Version: "1.0.0", Facet: FacetPause,
		Description:       "Stop delivery on the Stage: every promote, rollback, provision, adopt and release is refused until a resume. Break-glass override still works.",
		Params:            []string{},
		Raisers:           []ActorClass{ClassHuman, ClassAgent, ClassBreakGlass},
		PreGates:          []string{},
		VerifyGates:       []string{},
		ApprovalFloor:     day2Floor,
		Inverse:           TypeResume,
		Cancellable:       "until it applies",
		ApprovalDeadline:  defaultApprovalDeadline,
		ExecutionDeadline: defaultExecutionDeadline,
	},
	{
		ID: TypeResume, Version: "1.0.0", Facet: FacetPause,
		Description:       "Resume delivery on a paused Stage.",
		Params:            []string{},
		Raisers:           []ActorClass{ClassHuman, ClassBreakGlass},
		PreGates:          []string{},
		VerifyGates:       []string{},
		ApprovalFloor:     "none; only a person or break-glass",
		Inverse:           TypePause,
		Cancellable:       "until it applies",
		ApprovalDeadline:  defaultApprovalDeadline,
		ExecutionDeadline: defaultExecutionDeadline,
	},
	{
		ID: TypeBreakGlass, Version: "1.0.0", Facet: FacetAccess,
		Description:       "The only way to elevate; never edit RBAC directly. Asks for a token of the chart's break-glass ServiceAccount for one fixed role in the Stage's namespace, valid for minutes (at most the installation's window), with a reason. The token expires on its own, with no operator; the operator holds no bind or escalate.",
		Params:            []string{"namespace", "role", "minutes"},
		Raisers:           []ActorClass{ClassHuman},
		PreGates:          []string{},
		VerifyGates:       []string{},
		ApprovalFloor:     "always a person other than the requester and the person an agent acts for",
		Cancellable:       "until approved",
		ApprovalDeadline:  defaultApprovalDeadline,
		ExecutionDeadline: defaultExecutionDeadline,
	},
	{
		ID: TypeUnplannedChange, Version: "1.0.0", Facet: FacetWorkload,
		Description:       "Raised by the promoter only, witnessed: records a change without a plan, a live edit of the Stage's workload (kubectl edit, scale, rollout restart) that no operation or promotion made. It changes nothing and blocks nothing; the record is the Audit log entry and status.unplannedChange the finding.",
		Params:            []string{},
		Raisers:           []ActorClass{},
		RequiresWitnessed: ClassController,
		PreGates:          []string{},
		VerifyGates:       []string{},
		ApprovalFloor:     "none: it records what already happened",
		Cancellable:       "never",
		ApprovalDeadline:  defaultApprovalDeadline,
		ExecutionDeadline: defaultExecutionDeadline,
	},
}

// AdmitAcknowledge says why an acknowledge cannot be admitted on a Stage, or
// "": the Stage must follow records from another cluster, the record must be
// a record id and a person must say why. Who may raise it is MayRaise and,
// for a person, the team rule the promoter applies at admission.
func AdmitAcknowledge(spec OperationSpec, stage StageSpec) string {
	switch {
	case spec.Type != TypeAcknowledge:
		return ""
	case stage.Candidates.UpstreamRecords == nil:
		return "NoUpstreamRecords: " + spec.Stage + " does not follow the records of a Stage in another cluster, so it has no stand-in to acknowledge"
	case !validRecordID(spec.Params.Record):
		return "InvalidRecord: record must be the sha256 id of the upstream stand-in, not " + strconv.Quote(spec.Params.Record)
	case strings.TrimSpace(spec.Reason) == "":
		return "ReasonRequired: say what you checked upstream, for the record"
	}
	return ""
}

func validRecordID(id string) bool {
	_, err := ParseDigest(id)
	return err == nil
}

// Types returns the operation types.
func Types() []OperationType { return slices.Concat(tier0, day2) }

// TypeByID returns the operation type with the given id.
func TypeByID(id string) (OperationType, bool) {
	for _, t := range slices.Concat(tier0, day2) {
		if t.ID == id {
			return t, true
		}
	}
	return OperationType{}, false
}

// MayRaise reports whether class may raise an operation of type id. witnessed
// is the operation's witnessed flag: a controller-class override is legal only
// as a witnessed one, and only the controller may set the flag at all.
func MayRaise(id string, class ActorClass, witnessed bool) bool {
	t, ok := TypeByID(id)
	if !ok {
		return false
	}
	if witnessed {
		return class == ClassController && t.RequiresWitnessed == ClassController
	}
	return slices.Contains(t.Raisers, class)
}

// Identity is what the apiserver says about a user, and the groups that make it
// an agent, a controller or break-glass.
type Identity struct {
	User   string   `json:"user"`
	Groups []string `json:"groups,omitempty"`
}

// ClassPolicy names the identities the promoter treats specially. The
// chart's delivery section publishes it as JSON in the PolicyConfigMap, which the
// promoter runs with and every client reads, so they cannot drift.
type ClassPolicy struct {
	// ControllerUser is the promoter's own service account username.
	ControllerUser string `json:"-"`
	// AgentGroups mark agents running under a person-like identity.
	AgentGroups []string `json:"agentGroups,omitempty"`
	// BreakGlassGroups may override and edit the pointer directly.
	BreakGlassGroups []string `json:"breakGlassGroups,omitempty"`
	// TeamGroupPrefix maps a contract owner team to an identity-provider group
	// when TeamNarrowing is on: a member of group TeamGroupPrefix+team belongs
	// to the team. Empty, the group named exactly like the team counts.
	TeamGroupPrefix string `json:"teamGroupPrefix,omitempty"`
	// TeamNarrowing makes owner teams narrow who may answer a question. Off,
	// owner teams only route it. The chart sets it when
	// delivery.identities.teamGroupPrefix is set, even to "".
	TeamNarrowing bool `json:"teamNarrowing,omitempty"`
	// RequireOwnerTeam leaves a question that names no team to nobody: only
	// break-glass can then override. Off, any person may answer it.
	RequireOwnerTeam bool `json:"requireOwnerTeam"`
	// HumanGroups is a deprecated override: when set, anyone in none of them
	// is an agent. Empty, people and agents are told apart by how they sign
	// in (ClassifyBy).
	HumanGroups []string `json:"humanGroups,omitempty"`
	// GateProviders names the type of each gate provider the chart
	// configures (delivery.gates.providers), never its URL or signers, so a
	// client's plan reads which checks run on an eval provider as the
	// promoter's does.
	GateProviders map[string]string `json:"gateProviders,omitempty"`
	// Signers are the issuers whose keyless certificates may sign an
	// approval. Empty, keyless approvals never count.
	Signers []PersonSigner `json:"signers,omitempty"`
	// ManifestInspector runs pacto.manifests on every promote: the chart
	// turns it on wherever delivery is enabled; every client reads it from
	// the published policy.
	ManifestInspector bool `json:"manifestInspector,omitempty"`
	// RefuseRawInfra refuses a version whose deploy artifact carries raw
	// infrastructure (Crossplane claims, composites, definitions,
	// compositions and managed resources): the chart sets it under profile
	// platform, where infrastructure reaches a cluster only as a dependency on an
	// offering. Elsewhere such objects ask a person.
	RefuseRawInfra bool `json:"refuseRawInfra,omitempty"`
	// ProductionEnvironments are the environments the installation calls
	// production: the chart publishes production and the last rung of
	// delivery.environments.ladder. ProductionEnvironment reads them, so the
	// promoter, every client and the provisioning floor agree.
	ProductionEnvironments []string `json:"productionEnvironments,omitempty"`
	// BreakGlassMinutes is the longest break-glass elevation
	// (delivery.breakGlass.windowMinutes); zero means break-glass is off.
	BreakGlassMinutes int32 `json:"breakGlassMinutes,omitempty"`
	// EnvironmentUnattendedTargets are the ProviderConfig names an
	// environment may be created on with no person
	// (platform.environments.unattendedTargets); empty means only targets with
	// no ProviderConfig.
	EnvironmentUnattendedTargets []string `json:"environmentUnattendedTargets,omitempty"`
	// EnvironmentMaxUnattendedPerOwner is how many environments one owner
	// may hold with no person (platform.environments.maxUnattendedPerOwner); 0
	// sets no cap.
	EnvironmentMaxUnattendedPerOwner int `json:"environmentMaxUnattendedPerOwner,omitempty"`
	// Vulnerabilities are the installation's vulnerability settings (the
	// chart's vulnerabilities), the limits pacto.vulnerabilities applies on
	// every Stage that opts in.
	Vulnerabilities VulnerabilityDefaults `json:"vulnerabilities,omitzero"`
}

// VulnerabilityDefaults are the installation's vulnerability settings: the
// lowest severity that refuses a promote and how old a scan may be, as a Go
// duration such as 168h. A Stage's gates.vulnerabilities may only tighten
// them. Empty, vuln.SeverityCritical and vuln.DefaultMaxScanAge apply and a
// Stage sets its own.
type VulnerabilityDefaults struct {
	SeverityThreshold string `json:"severityThreshold,omitempty"`
	ScanMaxAge        string `json:"scanMaxAge,omitempty"`
}

// EnvironmentFloor is the floor options of environments the policy p
// publishes, with the open environments counted per owner.
func (p ClassPolicy) EnvironmentFloor(open map[string]int) FloorOptions {
	return FloorOptions{UnattendedTargets: p.EnvironmentUnattendedTargets, MaxUnattendedPerOwner: p.EnvironmentMaxUnattendedPerOwner, OpenUnattended: open}
}

// PersonSigner is one issuer whose keyless certificates may sign an
// approval, and how a client signs with it.
type PersonSigner struct {
	// Issuer is the OIDC issuer URL the certificate names.
	Issuer string `json:"issuer"`
	// ClientID is the OIDC client a person's client logs in with.
	ClientID string `json:"clientID,omitempty"`
	// UsernamePrefix is put before the certificate's email to name the
	// Kubernetes user the approval is checked as.
	UsernamePrefix string `json:"usernamePrefix,omitempty"`
	// Subjects is the regular expression an approver's whole email must
	// match (it is anchored at both ends); required, since an issuer vouches
	// for addresses that are no approver.
	Subjects string `json:"subjects"`
	// FulcioURL and TimestampURL are where a client gets its certificate
	// and its signed timestamp.
	FulcioURL    string `json:"fulcioURL,omitempty"`
	TimestampURL string `json:"timestampURL,omitempty"`
	// TrustedRoot is the Sigstore trusted_root.json the certificate chains to.
	TrustedRoot string `json:"trustedRoot,omitempty"`
}

// SignerFor is the configured signer of issuer.
func (p ClassPolicy) SignerFor(issuer string) (PersonSigner, bool) {
	i := slices.IndexFunc(p.Signers, func(s PersonSigner) bool { return s.Issuer == issuer })
	if i < 0 {
		return PersonSigner{}, false
	}
	return p.Signers[i], true
}

// ApproverIdentity is who a keyless approval from issuer's certificate
// naming san speaks for: usernamePrefix+san with no groups, since a
// certificate names none. A URI SAN (a CI workflow), a SAN outside the
// signer's subjects or in a machine domain, or an identity ClassifyBy calls
// no person is ClassBySignerURI, an agent; any other is ClassByUser. An
// issuer with no configured signer is an error.
func ApproverIdentity(issuer, san string, p ClassPolicy) (Identity, ClassSource, error) {
	s, ok := p.SignerFor(issuer)
	switch {
	case !ok:
		return Identity{}, "", fmt.Errorf("no approver signer is configured for the issuer %s", issuer)
	case san == "":
		return Identity{}, "", errors.New("the certificate names no subject")
	case s.Subjects == "":
		return Identity{}, "", fmt.Errorf("the signer for %s has no subjects, so it vouches for nobody", issuer)
	}
	// Anchored: an unanchored @acme\.com would also take eve@acme.com.evil.io.
	re, err := regexp.Compile("^(?:" + s.Subjects + ")$")
	if err != nil {
		return Identity{}, "", fmt.Errorf("the subjects of the signer for %s: %w", issuer, err)
	}
	id := Identity{User: s.UsernamePrefix + san}
	lower := strings.ToLower(san)
	machine := strings.HasSuffix(lower, "gserviceaccount.com") || strings.Contains(lower, ".svc.id.goog")
	if class, _ := p.ClassifyBy(id); strings.Contains(san, "://") || machine || !re.MatchString(san) || class != ClassHuman {
		return id, ClassBySignerURI, nil
	}
	return id, ClassByUser, nil
}

// KeylessRefusal is the guard every keyless approval path asks before
// ApprovalRefusalAsking: a signer ApproverIdentity calls an agent never
// approves. IsHuman alone would call a URI SAN a person.
func KeylessRefusal(id Identity, source ClassSource) (code refusal.Code, why string) {
	if source == ClassBySignerURI {
		return refusal.AgentsMayNotApprove, "agents cannot approve: " + id.User + " is " + sourcePhrase(source)
	}
	return "", ""
}

// PlanGates is GateProviders as PlanInput.Gates: planning only asks a
// provider's type, so each eval provider is an Eval that is never run.
func (p ClassPolicy) PlanGates() map[string]Gate {
	gates := map[string]Gate{}
	for name, typ := range p.GateProviders {
		if typ == ProviderEval {
			gates[name] = Eval{}
		}
	}
	return gates
}

// PolicyConfigMap is the ConfigMap, in delivery.namespace, that
// holds the ClassPolicy as JSON under PolicyKey. Every authenticated user may
// read it.
const (
	PolicyConfigMap = "pacto-delivery-identities"
	PolicyKey       = "policy.json"
	// PolicyNamespace is the default delivery.namespace.
	PolicyNamespace = "pacto-delivery"
)

// DefaultClassPolicy is the chart's default delivery.identities: what a client assumes
// when the policy is not published.
func DefaultClassPolicy() ClassPolicy {
	return ClassPolicy{AgentGroups: []string{"pacto:agents"}, BreakGlassGroups: []string{"pacto:break-glass"}}
}

// ParseClassPolicy reads a published ClassPolicy. A policy that carries
// teamGroupPrefix and no teamNarrowing was published by a chart from before
// narrowing was opt-in, whose promoter always narrows, so narrowing is on:
// the chart now writes teamGroupPrefix only together with teamNarrowing.
func ParseClassPolicy(b []byte) (ClassPolicy, error) {
	var p ClassPolicy
	if err := json.Unmarshal(b, &p); err != nil {
		return ClassPolicy{}, fmt.Errorf("the delivery identity policy: %w", err)
	}
	var keys struct {
		Prefix    *string `json:"teamGroupPrefix"`
		Narrowing *bool   `json:"teamNarrowing"`
	}
	_ = json.Unmarshal(b, &keys) // the same bytes parsed above
	if keys.Prefix != nil && keys.Narrowing == nil {
		p.TeamNarrowing = true
	}
	return p, nil
}

// Caller is who the apiserver says is calling (a SelfSubjectReview), the class
// that makes them and when they last logged in interactively.
type Caller struct {
	Identity
	Class       ActorClass  `json:"class"`
	ClassSource ClassSource `json:"classSource,omitempty" doc:"How the class was decided: controller, break-glass-group, service-account, agent-group, outside-human-groups, system-user or user"`
	AuthTime    string      `json:"authTime,omitempty"`
	// Policy is the published ClassPolicy the caller was classified with,
	// for the teams and person checks a client makes before it offers.
	Policy ClassPolicy `json:"-"`
	// PolicyErr says why the published policy could not be read, so Policy
	// is the defaults and Class may be wrong: offers are then unavailable.
	PolicyErr string `json:"-"`
}

// InTeams reports whether groups name one of the teams: the group T, or with
// a TeamGroupPrefix only that prefix plus T. A Kubernetes system: group is
// never a team, as every user carries one. No teams means the question names
// nobody: any person may answer it, or nobody with RequireOwnerTeam. With
// TeamNarrowing off any groups answer a named team. It is the one decision
// that reads TeamNarrowing, so every caller agrees; Narrows only says it.
func (p ClassPolicy) InTeams(groups, teams []string) bool {
	if len(teams) == 0 {
		return !p.RequireOwnerTeam
	}
	if !p.TeamNarrowing {
		return true
	}
	for _, t := range teams {
		if slices.ContainsFunc(groups, func(g string) bool { return contract.GroupNamesTeam(g, p.TeamGroupPrefix, t) }) {
			return true
		}
	}
	return false
}

// Narrows reports whether owner teams narrow who may answer, for copy that
// says so. It decides nothing: who may answer is InTeams.
func (p ClassPolicy) Narrows() bool { return p.TeamNarrowing }

// ClassSource says how ClassifyBy decided an identity's class.
type ClassSource string

const (
	// ClassByController: the promoter's own service account.
	ClassByController ClassSource = "controller"
	// ClassByBreakGlassGroup: a member of a break-glass group.
	ClassByBreakGlassGroup ClassSource = "break-glass-group"
	// ClassByServiceAccount: a Kubernetes service account, always an agent.
	ClassByServiceAccount ClassSource = "service-account"
	// ClassByAgentGroup: a member of an agent group, automation that signs in
	// through OIDC.
	ClassByAgentGroup ClassSource = "agent-group"
	// ClassByOutsideHumanGroups: outside the deprecated HumanGroups override.
	ClassByOutsideHumanGroups ClassSource = "outside-human-groups"
	// ClassBySystemUser: a system: user that is no service account (a
	// control-plane component, a node or system:anonymous) or an
	// unauthenticated request. None of them is a person.
	ClassBySystemUser ClassSource = "system-user"
	// ClassByUser: any other authenticated identity, a person.
	ClassByUser ClassSource = "user"
	// ClassBySignerURI: a keyless signer whose certificate names a workload
	// or an address outside the approvers' subjects (ApproverIdentity).
	ClassBySignerURI ClassSource = "signer-uri"
)

// Classify derives the actor class (ClassifyBy without its source).
func (p ClassPolicy) Classify(id Identity) ActorClass {
	c, _ := p.ClassifyBy(id)
	return c
}

// ClassifyBy derives the actor class from how id signed in, and says how.
// Service accounts other than the promoter are agents: an agent must run
// under its own identity, and a person never logs in as a service account.
// So are system: users and unauthenticated requests. Every other
// authenticated identity is a person unless an agent group or the
// deprecated HumanGroups override says otherwise.
func (p ClassPolicy) ClassifyBy(id Identity) (ActorClass, ClassSource) {
	switch {
	case id.User == p.ControllerUser:
		return ClassController, ClassByController
	case intersects(id.Groups, p.BreakGlassGroups):
		return ClassBreakGlass, ClassByBreakGlassGroup
	case isServiceAccount(id.User):
		return ClassAgent, ClassByServiceAccount
	case intersects(id.Groups, p.AgentGroups):
		return ClassAgent, ClassByAgentGroup
	case p.unenrolled(id):
		return ClassAgent, ClassByOutsideHumanGroups
	case isSystemUser(id):
		return ClassAgent, ClassBySystemUser
	default:
		return ClassHuman, ClassByUser
	}
}

// IsHuman reports whether id may approve: not a service account or a system
// user, in no agent or controller group and, when HumanGroups is set, in one
// of them. A break-glass member who is otherwise a person counts.
func (p ClassPolicy) IsHuman(id Identity) bool {
	return id.User != p.ControllerUser && !isServiceAccount(id.User) && !intersects(id.Groups, p.AgentGroups) && !p.unenrolled(id) && !isSystemUser(id)
}

// isSystemUser: a system: username (a service account included) or the
// group every unauthenticated request carries.
func isSystemUser(id Identity) bool {
	return strings.HasPrefix(id.User, "system:") || slices.Contains(id.Groups, "system:unauthenticated")
}

// unenrolled: a human allowlist is set and id is in none of it.
func (p ClassPolicy) unenrolled(id Identity) bool {
	return len(p.HumanGroups) > 0 && !intersects(id.Groups, p.HumanGroups)
}

func isServiceAccount(user string) bool { return strings.HasPrefix(user, "system:serviceaccount:") }

func intersects(a, b []string) bool {
	for _, x := range a {
		if slices.Contains(b, x) {
			return true
		}
	}
	return false
}

// PublishersKey is the key of the PolicyConfigMap that holds the
// installation's publisher trust config (PublisherConfig) as JSON, so every
// client derives the rule the promoter judges with.
const PublishersKey = "publishers.json"

// PublisherConfig is the chart's delivery.publishers as it publishes them:
// the registry the default rule derives from, the signed policy and its
// signers, the repository pins are read from and the one-key trust config
// that verifies them. TrustedRoot only says whether a private Sigstore root
// is mounted into the promoter.
type PublisherConfig struct {
	Registry          string `json:"registry"`
	DefaultBranch     string `json:"defaultBranch"`
	Policy            string `json:"policy"`
	PolicySigners     string `json:"policySigners"`
	StreamsRepository string `json:"streamsRepository"`
	PinSigner         string `json:"pinSigner"`
	TrustedRoot       bool   `json:"trustedRoot"`
	// InferredSigner is the key the installation's operator signs inferred
	// contracts with, read from what the operator advertises
	// (InferredSignerFromAdvertisement), never from publishers.json: the key
	// is created at runtime. nil when no advertisement was read.
	InferredSigner *TrustedKey `json:"-"`
}

// ParsePublishers reads a published PublisherConfig.
func ParsePublishers(b []byte) (PublisherConfig, error) {
	var c PublisherConfig
	if err := json.Unmarshal(b, &c); err != nil {
		return PublisherConfig{}, fmt.Errorf("the publisher trust config: %w", err)
	}
	return c, nil
}

// Rule is the installation's default publisher rule (DeriveRule), or why
// there is none.
func (c PublisherConfig) Rule() (PublisherRule, string) {
	if c.Registry == "" {
		return PublisherRule{}, "no publisher registry is configured (delivery.publishers.registry), so the first signer of each service is confirmed by a person"
	}
	return DeriveRule(c.Registry, c.DefaultBranch)
}
