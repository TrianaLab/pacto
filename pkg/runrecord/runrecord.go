// Package runrecord defines the v1 run record. Run records are unsigned
// statistics about Pacto runs. Nothing that decides ever reads them.
//
// Experimental: not covered by semantic versioning.
package runrecord

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/trianalab/pacto/v5/pkg/digest"
	"github.com/trianalab/pacto/v5/pkg/strictjson"
	"github.com/trianalab/pacto/v5/pkg/words"
)

const (
	// Version is the schema identifier every v1 record carries.
	Version = "pacto.trianalab.io/run-record/v1"
	// ArtifactType is the artifact type of a record referrer.
	ArtifactType = "application/vnd.pacto.run.v1"
	// LayerType is the media type of the layer holding the encoded record.
	LayerType = ArtifactType + "+json"
	// AnchorType is the artifact type of a service's stats anchor.
	AnchorType = "application/vnd.pacto.stats.v1"
	// AnchorLayerType is the media type of the anchor's layer.
	AnchorLayerType = AnchorType + "+json"
	// AnchorTagPrefix starts every anchor tag, keeping Pacto's anchors apart
	// from other tools' tags in a shared repository.
	AnchorTagPrefix = "pacto-stats-"
	// AnnRecordedAt is an unsigned ordering hint on a record referrer.
	AnnRecordedAt = "dev.pacto.recorded-at"
	// MaxRecordBytes bounds an encoded record.
	MaxRecordBytes = 64 << 10
)

// Kinds of run.
const (
	KindDiff    = "diff"
	KindImpact  = "impact"
	KindPublish = "publish"
	// KindOperation is a delivery operation the promoter concluded.
	KindOperation = "operation"
)

// Outcomes of a run.
const (
	OutcomePassed     = "passed"
	OutcomeFailed     = "failed"
	OutcomeUnverified = "unverified"
	OutcomePublished  = "published"
	OutcomeUnchanged  = "unchanged"
	OutcomeRefused    = "refused"
)

// Gate verdicts.
const (
	VerdictClear      = "clear"
	VerdictBlocked    = "blocked"
	VerdictUnverified = "unverified"
	VerdictRefused    = "refused"
)

// The legal values validate accepts, each listed once so a later kind is
// added in one place.
var (
	kinds         = []string{KindDiff, KindImpact, KindPublish, KindOperation, KindCoverage, KindFeedback}
	outcomes      = []string{OutcomePassed, OutcomeFailed, OutcomeUnverified, OutcomePublished, OutcomeUnchanged, OutcomeRefused}
	verdicts      = []string{VerdictClear, VerdictBlocked, VerdictUnverified, VerdictRefused}
	completeness  = []string{"complete", "partial", "empty"}
	errIncomplete = errors.New("consumers, completeness and asOf must be set together")
)

// Gate is the gate a run reached.
type Gate struct {
	// Verdict is clear, blocked, unverified or refused.
	Verdict string `json:"verdict"`
	// Reason is a stable code for why, when the run has one.
	Reason string `json:"reason,omitempty"`
}

// Consumers counts an impact run's consumers. The first four are a disjoint
// partition: every consumer is in exactly one of them. Every count comes from
// declared ranges and guarantees: none of them is observed runtime behaviour.
type Consumers struct {
	// Incompatible consumers declare a range or a required guarantee that
	// rejects the new version, whether they run anywhere or not.
	Incompatible int `json:"incompatible"`
	// Unknown consumers could not be classified from the evidence.
	Unknown int `json:"unknown"`
	// Compatible consumers declare a range that accepts the new version; a
	// BREAKING change can still break them.
	Compatible int `json:"compatible"`
	// Unclassified consumers carry no recognised verdict.
	Unclassified int `json:"unclassified"`
	// Blocking counts the consumers that hold the gate.
	Blocking int `json:"blocking"`
}

// Record is one run record.
type Record struct {
	// Version is always [Version].
	Version string `json:"version"`
	// ID is the distinct-change key, see [ID].
	ID string `json:"id"`
	// Kind is diff, impact, publish, operation or coverage.
	Kind string `json:"kind"`
	// Service is the contract's service.name.
	Service string `json:"service"`
	// OldRevision is the old bundle digest (diff, impact) or the published
	// baseline version (publish), when there is one. A bundle digest is of
	// the content compared, after any value overrides, so an overridden
	// bundle's digest names no published bundle.
	OldRevision string `json:"oldRevision,omitempty"`
	// NewRevision is the new bundle digest (diff, impact) or the version
	// being published (publish).
	NewRevision string `json:"newRevision,omitempty"`
	// BundleDigest is the published bundle's digest (publish only, when the
	// run did not fail).
	BundleDigest string `json:"bundleDigest,omitempty"`
	// DeployDigest is the published deploy artifact's digest (publish only).
	DeployDigest string `json:"deployDigest,omitempty"`
	// Images are the images the published bundle deploys, as
	// <repository>@<digest> (publish only).
	Images []string `json:"images,omitempty"`
	// Classification is the change classification, when the run computed one.
	Classification string `json:"classification,omitempty"`
	// Gate is the gate the run reached (impact, refused publish).
	Gate *Gate `json:"gate,omitempty"`
	// Consumers counts the consumers of the change (impact only).
	Consumers *Consumers `json:"consumers,omitempty"`
	// Completeness is complete, partial or empty: how complete the snapshot
	// behind Consumers was (impact only).
	Completeness string `json:"completeness,omitempty"`
	// AsOf is the snapshot's time in UTC (impact only).
	AsOf *time.Time `json:"asOf,omitempty"`
	// Outcome is what the run ended with. A coverage record has none.
	Outcome string `json:"outcome,omitempty"`
	// PactoVersion is the Pacto release that wrote the record, distinct from
	// a contract's pactoVersion.
	PactoVersion string `json:"pactoVersion"`
	// RecordedAt is when the record was written, UTC, second precision.
	RecordedAt time.Time `json:"recordedAt"`
	// Repository is the CI repository, only when asked for.
	Repository string `json:"repository,omitempty"`
	// Ref is the CI ref the run checked, only when asked for.
	Ref string `json:"ref,omitempty"`
	// CIRunURL is the CI run's URL, only when asked for.
	CIRunURL string `json:"ciRunUrl,omitempty"`
	// Environment is the CI environment name, only when asked for, or the
	// environment an operation's Stage delivers to.
	Environment string `json:"environment,omitempty"`

	// The fields below are present only on operation records, but
	// actorClass, which every kind may carry.

	// Type is the last path segment of the operation type, such as promote.
	Type string `json:"type,omitempty"`
	// Verification qualifies the outcome, when the promoter set one.
	Verification string `json:"verification,omitempty"`
	// Reason is the outcome's machine code, when it is a plain code.
	Reason string `json:"reason,omitempty"`
	// ActorClass is the class of who acted, never a name: on an operation
	// record who raised it, on any other the run's marker (agent when
	// PACTO_AGENT was set). Empty is unknown, never a person.
	ActorClass string `json:"actorClass,omitempty"`
	// Delegated is true when the operation named a person it acted for
	// (onBehalfOf with a user). The person is never recorded.
	Delegated bool `json:"delegated,omitempty"`
	// HeldFor runs from the operation's last hold until it applied or, when it
	// never applied, concluded, as a Go duration, when it was held. It
	// includes waits after the answer: the Stage lock, a freeze and the apply.
	HeldFor string `json:"heldFor,omitempty"`
	// ServiceDomain is the domain of the Stage's service, when it has one.
	ServiceDomain string `json:"serviceDomain,omitempty"`
	// Stage is the Stage the operation ran on.
	Stage *StageRef `json:"stage,omitempty"`
	// To is the digest a pointer operation moved to, when it names one.
	To string `json:"to,omitempty"`
	// From is the digest a pointer operation moved from, when it names one.
	From string `json:"from,omitempty"`
	// Contract is the contract digest a gate cited, when one did.
	Contract string `json:"contract,omitempty"`
	// Gates are the gate results, in the order the promoter wrote them.
	Gates []GateResult `json:"gates,omitempty"`
	// StartedAt is when the operation was admitted, RFC 3339, when it was.
	StartedAt string `json:"startedAt,omitempty"`
	// FinishedAt is when the operation concluded, RFC 3339.
	FinishedAt string `json:"finishedAt,omitempty"`

	// Coverage is the body of a coverage record, and only of one.
	Coverage *Coverage `json:"coverage,omitempty"`

	// The fields below are present only on feedback records.

	// MessageBytes is the length of the message an agent reported.
	MessageBytes int `json:"messageBytes,omitempty"`
	// MessageDigest is a keyed digest of that message: it tells two reports
	// apart and never lets a reader confirm a guessed message.
	MessageDigest string `json:"messageDigest,omitempty"`
	// Message is the message with secrets scrubbed, only when the recorder
	// was asked to keep it. It is untrusted input for any reader.
	Message string `json:"message,omitempty"`
}

// StageRef names the Stage an operation ran on.
type StageRef struct {
	// Namespace is the Stage's namespace.
	Namespace string `json:"namespace"`
	// Name is the Stage's name.
	Name string `json:"name"`
	// Cluster is the id of the cluster the Stage is on: its kube-system
	// namespace UID.
	Cluster string `json:"cluster"`
}

// GateResult is one gate's result on an operation, without its message or
// citation.
type GateResult struct {
	// Gate is the gate id.
	Gate string `json:"gate"`
	// Phase is pre or verify.
	Phase string `json:"phase"`
	// Result is Pass, Fail or Unknown.
	Result string `json:"result"`
}

// ID is the distinct-change key of a run:
// "sha256:" + hex(sha256(kind|service|oldRevision|newRevision)).
func ID(kind, service, oldRevision, newRevision string) string {
	return digest.Of([]byte(kind + "|" + service + "|" + oldRevision + "|" + newRevision))
}

// AnchorTag is the tag that keeps service's anchor from being collected.
func AnchorTag(service string) string {
	return AnchorTagPrefix + hexSum(service)
}

func hexSum(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// Encode validates r and renders it as JSON.
func Encode(r Record) ([]byte, error) {
	if err := validate(r); err != nil {
		return nil, err
	}
	data, err := json.Marshal(r)
	if err == nil && len(data) > MaxRecordBytes {
		return nil, fmt.Errorf("run record is larger than %s", words.Count(MaxRecordBytes, "byte", "bytes"))
	}
	return data, err
}

// Parse strictly decodes one record of at most [MaxRecordBytes] and checks its
// structure. It never recomputes the id or judges cross-field meaning.
func Parse(data []byte) (Record, error) {
	if len(data) > MaxRecordBytes {
		return Record{}, fmt.Errorf("run record is larger than %s", words.Count(MaxRecordBytes, "byte", "bytes"))
	}
	var r Record
	if err := strictjson.Unmarshal(data, &r); err != nil {
		return Record{}, err
	}
	return r, validate(r)
}

func validate(r Record) error {
	checks := []func(Record) error{validateIdentity, validateEnums, validateCounts, validateNoOperationFields, validateNoFeedbackFields}
	switch r.Kind {
	case KindOperation:
		checks = []func(Record) error{validateIdentity, validateOperationEnums, validateStage, validateOperationValues, validateNoCIFields, validateNoFeedbackFields}
	case KindCoverage:
		checks = []func(Record) error{validateIdentity, validateCoverage, validateNoCIFields, validateNoOperationFields, validateNoFeedbackFields}
	case KindFeedback:
		checks = []func(Record) error{validateIdentity, validateFeedback, validateNoCIFields}
	}
	for _, check := range checks {
		if err := check(r); err != nil {
			return fmt.Errorf("invalid run record: %w", err)
		}
	}
	return nil
}

func validateIdentity(r Record) error {
	switch {
	case r.Version != Version:
		return fmt.Errorf("version %q is not %s", r.Version, Version)
	case r.Kind != KindOperation && !digest.Valid(r.ID):
		return fmt.Errorf("id %q is not sha256:<64 hex>", r.ID)
	case r.Service == "":
		return errors.New("service is empty")
	case r.RecordedAt.IsZero():
		return errors.New("recordedAt is missing")
	case r.Kind != KindCoverage && r.Service == CoverageService:
		return fmt.Errorf("service %s is reserved for coverage records", CoverageService)
	case r.Kind != KindCoverage && r.Coverage != nil:
		return fmt.Errorf("a %s record carries no coverage", r.Kind)
	case r.ActorClass != "" && !slices.Contains(actorClasses, r.ActorClass):
		return fmt.Errorf("unknown actorClass %q", r.ActorClass)
	}
	return nil
}

func validateEnums(r Record) error {
	switch {
	case !slices.Contains(kinds, r.Kind):
		return fmt.Errorf("unknown kind %q", r.Kind)
	case !slices.Contains(outcomes, r.Outcome):
		return fmt.Errorf("unknown outcome %q", r.Outcome)
	case r.Gate != nil && !slices.Contains(verdicts, r.Gate.Verdict):
		return fmt.Errorf("unknown gate verdict %q", r.Gate.Verdict)
	case r.Completeness != "" && !slices.Contains(completeness, r.Completeness):
		return fmt.Errorf("unknown completeness %q", r.Completeness)
	}
	return nil
}

func validateCounts(r Record) error {
	set := []bool{r.Consumers != nil, r.Completeness != "", r.AsOf != nil}
	if slices.Contains(set, !set[0]) {
		return errIncomplete
	}
	if c := r.Consumers; c != nil && min(c.Incompatible, c.Unknown, c.Compatible, c.Unclassified, c.Blocking) < 0 {
		return errors.New("a consumer count is negative")
	}
	return nil
}
