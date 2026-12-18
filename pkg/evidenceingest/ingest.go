// Package evidenceingest accepts signed external [evidenceenvelope.Envelope]s,
// verifies them, evaluates the carried EvidenceSet against the resolved contract
// revision, commits the result to a durable store, and exposes it as a
// [fleet.Source]. It is the platform side of outbound-only evidence reporting: a
// remote or disconnected environment produces and signs an EvidenceSet and
// reports it here; the operational graph then shows that environment as a target
// with real findings, freshness and provenance — and shows it going stale when
// reporting stops, never deleting it.
//
// The package is transport-light: the accept pipeline is pure over interfaces (a
// trust store, a contract resolver and a commit-based [Store]) and unit-testable
// with fakes; a thin net/http handler wraps it for the ingestion host. Replay
// protection lives inside [Store.Commit] — atomic with the durable write — so a
// failed commit never leaves a phantom reservation. The package stays
// infrastructure-free: it knows nothing about where records are durable, and the
// host wires that in (in production, the contract registry itself, as OCI 1.1
// referrers of the contract revision each report is about).
//
// Reads are epistemically honest rather than convenient: [Store.List] returns
// the records it could read TOGETHER with how complete that read was, so an
// unreadable durable store surfaces as partial or unavailable and never as an
// authoritative empty operational graph.
package evidenceingest

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/evidenceenvelope"
	"github.com/trianalab/pacto/v5/pkg/finding"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/logging"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// ErrReplay is returned when an envelope was already accepted (by id) or is out
// of sequence for its producer.
var ErrReplay = errors.New("evidence ingest: duplicate or out-of-sequence envelope")

// ErrInvalidEvidence is returned when the carried EvidenceSet is invalid.
var ErrInvalidEvidence = errors.New("evidence ingest: evidence set is invalid")

// ErrContractRefPolicy is returned when an externally-reported contract reference
// violates the ingestion policy: a remote producer must reference an IMMUTABLE
// oci:// digest, and (when its trust entry lists allowed repos) one within that
// allowlist. This stops a remote producer from making the ingestion host read an
// arbitrary local path, pin evaluation to a mutable tag, or reference an
// unapproved registry.
var ErrContractRefPolicy = errors.New("evidence ingest: contract reference violates ingestion policy")

// ErrProviderNotAllowed is returned when a key scoped to provider repositories
// (its trust entry's ProviderRepos) reports provisioning or usage about a use whose
// declared ref names no repository under that scope, so one team's adapter can
// never mark another team's resource Ready. A ref that is not oci:// and a
// dependency with no ref name no provider repository and are rejected too.
var ErrProviderNotAllowed = errors.New("evidence ingest: the key may not report provisioning or usage for this provider")

// providerScopedKinds are the observation kinds a trust entry's ProviderRepos
// scope applies to: every provider-reported kind.
var providerScopedKinds = []evidence.ObservationKind{evidence.ResourceProvisioned, evidence.ResourceUsage}

// ProviderScopedKinds returns a copy of the observation kinds a trust entry's
// ProviderRepos scope applies to, so trust configuration can refuse a scope
// that grants none of them.
func ProviderScopedKinds() []evidence.ObservationKind { return slices.Clone(providerScopedKinds) }

// Category sentinels wrap the raw, potentially-sensitive errors from decoding,
// contract resolution and the durable store, so the HTTP layer can return a
// STABLE code + a generic sanitized message while the detailed error is logged
// server-side only. errors.Is still sees the underlying sentinel, so specific
// classifications (auth, replay) are matched before these broad wrappers.
var (
	ErrMalformedEnvelope  = errors.New("evidence ingest: malformed envelope")
	ErrContractResolution = errors.New("evidence ingest: contract resolution failed")
	ErrStoreWrite         = errors.New("evidence ingest: durable store write failed")
)

// ErrRegistryUnavailable and ErrRegistryIncomplete are why a write failed
// CLOSED. Replay protection is reconstructed from the durable store on every
// commit, so a store that cannot be read completely cannot answer "has this
// already been accepted?" — and a write that proceeded anyway would be a
// silently-unprotected one. Unavailable is "nobody could look"; incomplete is
// "something that should be evidence could not be read".
var (
	ErrRegistryUnavailable = errors.New("evidence ingest: the evidence store could not be read")
	ErrRegistryIncomplete  = errors.New("evidence ingest: the evidence store could not be read completely")
)

// CheckContractRef reports whether a producer may send evidence about ref: an immutable oci:// reference
// with a complete sha256 digest (ErrContractRefPolicy otherwise). A host's repository allowlist is checked
// on top at ingest.
func CheckContractRef(ref string) error { return validateContractRef(ref, nil) }

// CanonicalContractRef is the form a producer signs a contract reference in:
// an oci://<repo>:<tag>@<digest> reference, as Flux stamps a published
// artifact's contract, becomes oci://<repo>@<digest>, the only form the
// evidence store accepts. The digest is authoritative and the tag is dropped:
// a producer holds no resolver to check the two agree. Any other ref is
// returned unchanged, for [CheckContractRef] to judge.
func CanonicalContractRef(ref string) string {
	body, ok := strings.CutPrefix(ref, contract.OCIScheme)
	if !ok {
		return ref
	}
	rest, digest := contract.SplitOCIDigest(body)
	if digest == "" {
		return ref
	}
	repo, _, _ := contract.SplitOCITag(rest)
	return contract.OCIScheme + repo + "@" + digest
}

// underInferred reports whether ref lies below a pacto-inferred repository,
// where [contract.InferredRef] looks: an external's inferred contract, a
// producer's contribution or anything else below its grant. None is ever a
// compliance subject.
func underInferred(ref string) bool {
	repo := contract.OCIRepository(ref)
	segs := strings.Split(repo, "/")
	return len(segs) >= 3 && slices.Contains(segs[2:len(segs)-1], contract.InferredRepository)
}

// validateContractRef enforces the externally-reported contract-ref policy: an
// immutable oci:// digest reference (a full, well-formed sha256 digest — not
// merely a string that contains "@sha256:"), optionally within an allowlisted
// repository matched on path-segment boundaries so "ghcr.io/acme" never
// authorizes "ghcr.io/acme-attacker".
func validateContractRef(ref string, allowedRepos []string) error {
	if !strings.HasPrefix(ref, contract.OCIScheme) {
		return ErrContractRefPolicy // no local paths, no bare refs
	}
	body := contract.TrimOCIScheme(ref)
	repo, digest, ok := strings.Cut(body, "@")
	if !ok || !ValidSHA256Digest(digest) {
		return ErrContractRefPolicy // require a complete immutable digest, not a mutable tag
	}
	if repo == "" {
		return ErrContractRefPolicy
	}
	if len(allowedRepos) == 0 || repoUnder(repo, allowedRepos) {
		return nil
	}
	return ErrContractRefPolicy
}

// repoUnder reports whether repo is one of prefixes or sits under one of them
// on a path-segment boundary, so "ghcr.io/acme" never matches
// "ghcr.io/acme-attacker".
func repoUnder(repo string, prefixes []string) bool {
	return slices.ContainsFunc(prefixes, func(p string) bool {
		return repo == p || strings.HasPrefix(repo, p+"/")
	})
}

// providerRepo returns the repository a declared ref names, with scheme, tag and
// digest dropped. It is false for a ref that is not oci:// (a local path) or
// that names no repository, so a scoped key never matches either.
func providerRepo(ref string) (string, bool) {
	if !strings.HasPrefix(ref, contract.OCIScheme) {
		return "", false
	}
	repo := contract.OCIRepository(ref)
	return repo, repo != ""
}

func digestOf(ref string) string {
	_, digest := contract.SplitOCIDigest(ref)
	return digest
}

// ValidSHA256Digest reports whether d is a complete "sha256:<64 lowercase hex>"
// digest — the full immutable shape, so a truncated or malformed digest is
// rejected rather than accepted because it merely contains the "@sha256:" marker.
// Only sha256 is accepted: the contract digest is the identity every other Pacto
// surface compares against, so a second algorithm would create a second spelling
// of the same revision. The OCI evidence store applies the same rule.
func ValidSHA256Digest(d string) bool {
	const prefix = "sha256:"
	hex, ok := strings.CutPrefix(d, prefix)
	if !ok || len(hex) != 64 {
		return false
	}
	for i := 0; i < len(hex); i++ {
		c := hex[i]
		isDigit := c >= '0' && c <= '9'
		isHexLetter := c >= 'a' && c <= 'f'
		if !isDigit && !isHexLetter {
			return false
		}
	}
	return true
}

// Record is one accepted envelope and the evaluation it produced. The RESOLVED
// identity (Service/Domain/Digest) is captured at accept time from the resolved
// contract and its immutable ContractRef — NOT inferred from the envelope's
// Subject. Subject is the operational-target identity; the logical service, its
// domain and the revision digest come from what the ContractRef actually resolved
// to, so an externally-ingested target links to the correct domain-qualified
// service and revision even when two services share a name across OCI domains.
type Record struct {
	Envelope   evidenceenvelope.Envelope `json:"envelope"`
	Compliance string                    `json:"compliance"`
	Findings   []finding.Finding         `json:"findings,omitempty"`
	Coverage   validation.Coverage       `json:"coverage"`
	AcceptedAt time.Time                 `json:"acceptedAt"`
	// Resolved logical identity (from the contract the ContractRef resolved to).
	Service string `json:"service"`
	Domain  string `json:"domain,omitempty"`
	Digest  string `json:"digest,omitempty"`
	// Cluster is the id of the cluster whose server accepted the record, empty
	// when unknown. It lives beside the payload (an OCI manifest annotation),
	// never in it, so a server that predates it still reads the record.
	Cluster string `json:"-"`
}

// Store durably persists accepted records. Commit is the acceptance authority:
// it performs the immutable write and replay protection atomically, so a failed
// commit never reserves an id or sequence (no phantom acceptance). List returns
// the latest record per target for the fleet projection.
type Store interface {
	// AuthorizeSubject reports whether the store will accept evidence about this
	// contract reference at all. It is checked BEFORE the ref is resolved, so an
	// authenticated producer cannot make the host fetch a revision the operator
	// never configured. A rejection wraps [ErrContractRefPolicy].
	AuthorizeSubject(ref string) error
	// Commit atomically persists rec and enforces replay protection. It returns
	// [ErrReplay] when the envelope id was already committed or the producer
	// sequence is not strictly newer than its highest committed sequence, and
	// wraps [ErrRegistryUnavailable] or [ErrRegistryIncomplete] when the accepted
	// history could not be reconstructed well enough to answer that question.
	Commit(ctx context.Context, rec Record) error
	// List returns the latest record per target, in deterministic order, together
	// with how complete the read was. It does not fail: a store that could not be
	// read reports unavailable health, because an error rendered as an empty list
	// would claim an environment has no evidence when the truth is nobody looked.
	List(ctx context.Context) ListResult
}

// ListResult is what a store could read and what that read is worth.
type ListResult struct {
	Records []Record
	Health  SourceHealth
}

// ContractResolver resolves an immutable contract ref to its contract, so the
// carried evidence can be evaluated against declared intent.
type ContractResolver interface {
	Resolve(ctx context.Context, ref string) (contract.Contract, error)
}

// Acceptor is the pure accept pipeline.
type Acceptor struct {
	trust    evidenceenvelope.TrustStore
	resolver ContractResolver
	store    Store
	now      func() time.Time
}

// NewAcceptor wires the accept pipeline. now defaults to time.Now.
func NewAcceptor(trust evidenceenvelope.TrustStore, resolver ContractResolver, store Store, now func() time.Time) *Acceptor {
	if now == nil {
		now = time.Now
	}
	return &Acceptor{trust: trust, resolver: resolver, store: store, now: now}
}

// Accept decodes, verifies, evaluates and commits an envelope, returning the
// resulting record. Replay protection is enforced inside store.Commit (atomic
// with the durable write), so it is the last step and never leaves a phantom
// reservation on failure. Every error is safe to surface (no secrets).
func (a *Acceptor) Accept(ctx context.Context, data []byte) (Record, error) {
	env, err := a.verified(data)
	if err != nil {
		return Record{}, err
	}
	return a.accept(ctx, env)
}

// verified decodes data and checks its signature against the trust store,
// with no I/O: an unsigned body never reaches the registry.
func (a *Acceptor) verified(data []byte) (evidenceenvelope.Envelope, error) {
	env, err := evidenceenvelope.Decode(data)
	if err != nil {
		return env, fmt.Errorf("%w: %w", ErrMalformedEnvelope, err)
	}
	return env, evidenceenvelope.Verify(env, a.trust, a.now())
}

// accept is Accept for an envelope verified already.
func (a *Acceptor) accept(ctx context.Context, env evidenceenvelope.Envelope) (Record, error) {
	if errs := evidence.ValidateEvidenceSet(env.EvidenceSet); len(errs) > 0 {
		// The detail is for the server log (the handler logs err and answers
		// with classifyAcceptError's generic message), so a producer can be told
		// which observation was wrong by whoever runs the server.
		return Record{}, fmt.Errorf("%w: %w", ErrInvalidEvidence, errors.Join(errs...))
	}
	// Enforce the contract-ref policy BEFORE resolving: a remote producer must not
	// be able to drive the host to read a local path or a mutable/unapproved ref.
	// The producer was authenticated by Verify, so its trust entry (with any repo
	// allowlist) is present.
	entry, _ := a.trust.Entry(env.Producer.KeyID)
	if underInferred(env.EvidenceSet.ContractRef) {
		// A producer's grant is also a contract-repo prefix, so this rule, not
		// configuration, keeps a contribution (or any repository below the
		// grant) from ever reading Compliant.
		return Record{}, fmt.Errorf("%w: a contribution is an inferred record, never a compliance subject", ErrContractRefPolicy)
	}
	if err := validateContractRef(env.EvidenceSet.ContractRef, entry.ContractRepos); err != nil {
		return Record{}, err
	}
	// Trust says which refs this producer MAY report on; the store says which the
	// operator actually configured. Both must agree, and the narrower one is
	// checked before any fetch so an approved producer cannot steer the host at an
	// unconfigured revision.
	if err := a.store.AuthorizeSubject(env.EvidenceSet.ContractRef); err != nil {
		return Record{}, err
	}
	c, err := a.resolver.Resolve(ctx, env.EvidenceSet.ContractRef)
	if err != nil {
		return Record{}, fmt.Errorf("%w: %w", ErrContractResolution, err)
	}
	rec := Record{
		Envelope:   env,
		AcceptedAt: a.now(),
		// The logical service is what the ContractRef resolved to, never the
		// envelope Subject; the domain and digest come from the immutable ref.
		Service: c.Service.Name,
		// contract.OCIDomain is the rule the fleet sources key a contract's
		// domain by, so evidence lands on the same service identity.
		Domain: contract.OCIDomain(env.EvidenceSet.ContractRef),
		Digest: digestOf(env.EvidenceSet.ContractRef),
	}
	if err := evaluateRecord(&rec, c, entry); err != nil {
		return Record{}, fmt.Errorf("%w: %w", ErrInvalidEvidence, err)
	}
	if err := a.store.Commit(ctx, rec); err != nil {
		// Replay is a defined, safe-to-surface outcome; any other commit failure is
		// an internal store error whose detail must not reach the client.
		if errors.Is(err, ErrReplay) {
			return Record{}, err
		}
		return Record{}, fmt.Errorf("%w: %w", ErrStoreWrite, err)
	}
	return rec, nil
}

// evaluateRecord fills rec's verdict by the class of its evidence set. A
// provisioning or usage report claims nothing about the consumer's compliance:
// it is checked against what the consumer declared and stored as is. An
// extension report is a producer's verdict on the extension capabilities it
// names, judged with the authenticated producer as the source so a set cannot
// name another producer in its finding; the stored envelope stays untouched.
// Anything else is a runtime report. Mixed sets never get here: a key granted
// extension refs may send nothing else (evidenceenvelope.TrustEntry), so Verify
// refused them. An error is invalid evidence.
func evaluateRecord(rec *Record, c contract.Contract, entry evidenceenvelope.TrustEntry) error {
	set := rec.Envelope.EvidenceSet
	var findings []finding.Finding
	var coverage validation.Coverage
	switch {
	case isResourceReport(set):
		return checkProvisioning(c, set, rec.AcceptedAt, entry.ProviderRepos)
	case isExtensionReport(set):
		if err := checkExtensionReport(c, set, rec.AcceptedAt); err != nil {
			return err
		}
		findings, coverage = validation.EvaluateExtensions(c, withSource(set, rec.Envelope.Producer.ID))
	default:
		findings, coverage = validation.Evaluate(c, set)
	}
	// The compliance ladder has ONE producer. Ingestion and the operator rank
	// their verdicts against each other, so a second copy here is a copy that
	// drifts: this one already ranked an unknown finding under complete coverage
	// as Compliant where the producer ranks it Unknown. Runtime findings are all
	// ingestion has to give -- the record it accepted was already validated, so
	// it holds no structural findings -- which is a difference in what this
	// caller holds, not in the rule. See [validation.DeriveStatus].
	rec.Compliance = validation.DeriveStatus(findings, coverage)
	rec.Findings, rec.Coverage = findings, coverage
	return nil
}

// withSource returns a copy of set whose Source is source.
func withSource(set evidence.EvidenceSet, source string) evidence.EvidenceSet {
	set.Source = source
	return set
}

// isExtensionReport reports whether set is an extension report: non-empty and
// every observation is a CapabilityObserved about an extension capability. A
// record that mixed one with runtime kinds before extension grants existed
// stays a runtime report.
func isExtensionReport(set evidence.EvidenceSet) bool {
	return len(set.Observations) > 0 && !slices.ContainsFunc(set.Observations, func(o evidence.Observation) bool {
		return o.Kind != evidence.CapabilityObserved || !evidence.ExtensionSubject(o.Subject)
	})
}

// checkExtensionReport binds an extension report to the contract it is about:
// its subject sits under the contract repository and holds an "extension"
// segment, as in <repository>/<environment>/extension/<name>, so the store's
// latest record per producer and subject never lets it replace a runtime or
// usage record; it is not dated beyond the allowed clock skew past acceptedAt;
// and every observation names an extension capability c declares.
// ValidateEvidenceSet already refused a ref named twice.
func checkExtensionReport(c contract.Contract, set evidence.EvidenceSet, acceptedAt time.Time) error {
	if !extensionSubject(set) {
		repo, _, _ := strings.Cut(contract.TrimOCIScheme(set.ContractRef), "@")
		return fmt.Errorf("extension subject %q must sit under the contract repository with an /extension/ segment, such as %s<environment>/extension/<name>", set.Subject.Name, repo+"/")
	}
	if set.ObservedAt.After(acceptedAt.Add(fleet.MaxProvisioningClockSkew)) {
		return fmt.Errorf("extension report is dated %s, more than %s after it was accepted", set.ObservedAt.Format(time.RFC3339), fleet.MaxProvisioningClockSkew)
	}
	for i, o := range set.Observations {
		if !slices.ContainsFunc(c.Capabilities, func(cap contract.Capability) bool {
			return cap.Type == contract.CapabilityExtension && cap.Ref == o.Subject.Name
		}) {
			return fmt.Errorf("observation[%d]: the contract declares no extension capability %q", i, o.Subject.Name)
		}
	}
	return nil
}

// extensionSubject reports whether set's subject sits under its contract
// repository with an "extension" segment.
func extensionSubject(set evidence.EvidenceSet) bool {
	repo, _, _ := strings.Cut(contract.TrimOCIScheme(set.ContractRef), "@")
	rest, under := strings.CutPrefix(set.Subject.Name, repo+"/")
	return under && hasInnerSegment(rest, "extension")
}

// extensionGranted re-applies the accept-time binding of an extension report
// to a stored record: its subject passes the extension subject rule and the
// signing key's current trust entry grants every ref it reports. A record
// stored before extension grants existed, or after its grant was revoked,
// never reads as a verdict.
func (a *Acceptor) extensionGranted(rec Record) bool {
	set := rec.Envelope.EvidenceSet
	if a.trust == nil || !extensionSubject(set) {
		return false
	}
	entry, ok := a.trust.Entry(rec.Envelope.Producer.KeyID)
	return ok && !slices.ContainsFunc(set.Observations, func(o evidence.Observation) bool {
		return !slices.Contains(entry.ExtensionRefs, o.Subject.Name)
	})
}

// isResourceReport reports whether set carries provider-reported observations
// (provisioning or usage).
func isResourceReport(set evidence.EvidenceSet) bool {
	return slices.ContainsFunc(set.Observations, func(o evidence.Observation) bool { return o.Kind.ProviderReported() })
}

// isUsageReport reports whether set is a usage report. Accept admits only
// single-kind provider-reported sets, so any usage observation makes it one.
func isUsageReport(set evidence.EvidenceSet) bool {
	return slices.ContainsFunc(set.Observations, func(o evidence.Observation) bool { return o.Kind == evidence.ResourceUsage })
}

// checkProvisioning binds a provisioning or usage report to the consumer
// contract it is about: the set carries only one provider-reported kind, its
// subject sits under the consumer's repository path (so trust-entry subject
// globs scope which consumers a key may report for) and, for usage, holds a
// "usage" segment, it is not dated beyond the allowed clock skew past
// acceptedAt, and every observation names a configuration reference or a
// dependency the consumer declares, in an environment it declares. When scope
// is non-empty, the declared ref of each use must also name a provider
// repository under it.
func checkProvisioning(c contract.Contract, set evidence.EvidenceSet, acceptedAt time.Time, scope []string) error {
	if err := CheckReportSubject(set); err != nil {
		return err
	}
	if set.ObservedAt.After(acceptedAt.Add(fleet.MaxProvisioningClockSkew)) {
		return fmt.Errorf("provisioning report is dated %s, more than %s after it was accepted", set.ObservedAt.Format(time.RFC3339), fleet.MaxProvisioningClockSkew)
	}
	kind := set.Observations[slices.IndexFunc(set.Observations, func(o evidence.Observation) bool { return o.Kind.ProviderReported() })].Kind
	for i, o := range set.Observations {
		if o.Kind != kind {
			return fmt.Errorf("observation[%d]: an evidence set carries only one provider-reported kind (%s), got %s", i, kind, o.Kind)
		}
		if err := checkProvisionedObservation(c, o, scope); err != nil {
			return fmt.Errorf("observation[%d]: %w", i, err)
		}
	}
	return nil
}

// CheckReportSubject checks the subject of a provisioning or usage report: it
// sits under the consumer contract's repository path and holds a "usage"
// segment exactly when it is a usage report. The store keeps the latest record
// per producer and subject, so the two kinds never share a subject and a usage
// report never replaces the resource's provisioning record, whatever subject
// either names.
func CheckReportSubject(set evidence.EvidenceSet) error {
	repo, _, _ := strings.Cut(contract.TrimOCIScheme(set.ContractRef), "@")
	if !strings.HasPrefix(set.Subject.Name, repo+"/") {
		return fmt.Errorf("subject %q must start with the contract repository %q", set.Subject.Name, repo+"/")
	}
	usage, segment := isUsageReport(set), hasInnerSegment(strings.TrimPrefix(set.Subject.Name, repo+"/"), "usage")
	if usage && !segment {
		return fmt.Errorf("usage subject %q must hold a /usage/ segment under the contract repository, such as %s<environment>/usage/<kind>/<name>", set.Subject.Name, repo+"/")
	}
	if !usage && segment {
		return fmt.Errorf("provisioning subject %q must not hold a /usage/ segment, which usage reports use", set.Subject.Name)
	}
	return nil
}

// hasInnerSegment reports whether rest (a subject below the contract
// repository) holds seg as an inner segment after the first, as in
// <environment>/usage/<kind>/<name> or <environment>/extension/<name>. A
// default provisioning subject, <environment>/<kind>/<name>, can never hold
// "usage" there, so the two never share a subject.
func hasInnerSegment(rest, seg string) bool {
	segs := strings.Split(rest, "/")
	return len(segs) > 2 && slices.Contains(segs[1:len(segs)-1], seg)
}

// checkProvisionedObservation checks one provisioning or usage observation
// against the consumer's declared uses, environments and the key's provider scope.
func checkProvisionedObservation(c contract.Contract, o evidence.Observation, scope []string) error {
	env := o.ProvisionedEnvironment()
	if o.Kind == evidence.ResourceUsage {
		env = o.UsageEnvironment()
	}
	ref, ok := declaredUseRef(c, o.Subject, env)
	if !ok {
		return fmt.Errorf("the contract declares no configuration reference or dependency %s %q", o.Subject.Kind, o.Subject.Name)
	}
	if _, inferred := contract.InferredRef(ref); inferred && slices.Contains(providerScopedKinds, o.Kind) {
		return fmt.Errorf("%w: %s %q refers to %s: an inferred contract never anchors provisioning or usage evidence; claim the external first",
			ErrProviderNotAllowed, o.Subject.Kind, o.Subject.Name, ref)
	}
	if len(scope) > 0 && slices.Contains(providerScopedKinds, o.Kind) {
		if repo, ok := providerRepo(ref); !ok || !repoUnder(repo, scope) {
			return fmt.Errorf("%w: %s %q refers to %s, outside %v", ErrProviderNotAllowed, o.Subject.Kind, o.Subject.Name, cmp.Or(repo, "no provider repository"), scope)
		}
	}
	// A contract that declares no environments takes the ones its Stages
	// run in, so a report about any of them stands; one that declares some
	// is held to them, as the provision planner holds a provision.
	if env != "" && len(c.Environments) > 0 && !slices.ContainsFunc(c.Environments, func(e contract.Environment) bool { return e.Name == env }) {
		return fmt.Errorf("the contract declares no environment %q", env)
	}
	return nil
}

// declaredUseRef returns the ref through which c asks for a resource named by
// subject in env: environment env declared on an offering (the use
// fleet.EnvironmentUse), a configuration that takes its schema by ref, or
// any declared dependency (whose ref may be empty). ok is false when c
// declares no such use.
func declaredUseRef(c contract.Contract, subject evidence.SubjectRef, env string) (ref string, ok bool) {
	if subject.Kind == "configuration" && subject.Name == fleet.EnvironmentUse {
		if i := slices.IndexFunc(c.Environments, func(e contract.Environment) bool { return e.Name == env && e.Offering != nil }); i >= 0 {
			return c.Environments[i].Offering.Ref, true
		}
	}
	if subject.Kind == "configuration" {
		i := slices.IndexFunc(c.Configurations, func(cfg contract.Configuration) bool {
			return cfg.Name == subject.Name && cfg.Ref != ""
		})
		if i < 0 {
			return "", false
		}
		return c.Configurations[i].Ref, true
	}
	i := slices.IndexFunc(c.Dependencies, func(d contract.Dependency) bool { return d.Name == subject.Name })
	if i < 0 {
		return "", false
	}
	return c.Dependencies[i].Ref, true
}

// List returns the latest committed record per target, for the read-only source
// projection exposed over HTTP, with the health of the read that produced it.
func (a *Acceptor) List(ctx context.Context) ListResult {
	return a.store.List(ctx)
}

// TargetKey identifies the operational target a record reports on: the producer
// environment plus the subject service, in the contract repository it reports
// on, so a record attached in one repository never stands for another's target
// (sec-c p12 F25). Exported so a store can fold records into the
// latest-per-target projection under the same key.
func TargetKey(rec Record) string {
	env := rec.Envelope
	repo, _, _ := strings.Cut(contract.TrimOCIScheme(env.EvidenceSet.ContractRef), "@")
	return string(fleet.NewTargetKey(env.Producer.ID, "external", env.EvidenceSet.Subject.Name)) + "\x00" + repo
}

// Admitted says a record read back from the registry could be accepted
// under trust now: its key is trusted, names its producer and may report
// on its contract repository, and it is no contribution. A store reads
// records signed once at ingestion without verifying them again, so a
// writer to one repository under a subject prefix could otherwise plant a
// trusted producer's record for another repository's target, or poison the
// producer's sequence everywhere (sec-c p12 F25). A record of a key the
// trust store no longer lists is not read.
func Admitted(trust evidenceenvelope.TrustStore, rec Record) bool {
	env := rec.Envelope
	entry, ok := trust.Entry(env.Producer.KeyID)
	return ok && (entry.ProducerID == "" || entry.ProducerID == env.Producer.ID) &&
		!underInferred(env.EvidenceSet.ContractRef) && validateContractRef(env.EvidenceSet.ContractRef, entry.ContractRepos) == nil
}

// maxSourceTargets bounds the number of targets GET /targets returns so a large
// store cannot produce an unbounded response.
const maxSourceTargets = 1000

// Handler mounts the ingestion HTTP API on a mux: POST accepts an envelope, and
// GET endpoints report health, readiness, the trusted producer ids and the
// latest accepted targets. TLS termination is the host's responsibility;
// signature verification here is mandatory.
type Handler struct {
	acceptor  *Acceptor
	producers []string
	// ready reports whether the backing store can be reached, within the deadline
	// of the context it is given. When nil the host is treated as always ready
	// (e.g. an in-memory store).
	ready func(context.Context) bool
	// maxTargets and maxFindings bound GET /targets; NewHandler sets
	// maxSourceTargets and maxFindingsPerTarget.
	maxTargets, maxFindings int
	// cluster is the cluster this server runs in, echoed on GET /targets.
	cluster *ClusterDTO
	// adapters are the producers the trust config allows to report a
	// provider-scoped kind, listed on GET /producers.
	adapters []ProducerAdapter
	// contributors are the producers the trust config grants a contribution
	// repository, listed on GET /producers with their public keys.
	contributors []ProducerContributor
}

// ProducerAdapter is a producer the trust config allows to report
// provisioning or usage (ResourceProvisioned or ResourceUsage): a reporting
// adapter. Producer is the producer id its key is bound to, or "key <id>" for
// an unbound key.
type ProducerAdapter struct {
	Producer string   `json:"producer"`
	Kinds    []string `json:"kinds"`
}

// ProducersResponse is the body of GET /producers. Adapters is additive: an
// older server sends producers alone.
type ProducersResponse struct {
	Producers    []string              `json:"producers"`
	Adapters     []ProducerAdapter     `json:"adapters,omitempty"`
	Contributors []ProducerContributor `json:"contributors,omitempty"`
}

// ProducerContributor is a producer the trust config grants its contribution
// repository (an allowedContractRepos entry of exactly
// <registry path>/pacto-inferred/<producerId>), with the public keys a reader
// verifies its signed records against. The keys are public: whoever reads the
// targets already trusts this endpoint.
type ProducerContributor struct {
	Producer   string           `json:"producer"`
	Repository string           `json:"repository"`
	Keys       []ContributorKey `json:"keys"`
}

// ContributorKey is one key of a contributor: its key id and the base64
// public key its .pub file holds (evidenceenvelope.PublicKeyBytes: an Ed25519
// key's 32 bytes or an ML-DSA key's PKIX DER).
type ContributorKey struct {
	KeyID     string `json:"keyId"`
	PublicKey string `json:"publicKey"`
}

// ContributorsOf are the producers of ts granted a contribution repository,
// sorted by producer then repository, each with its keys sorted by key id. A
// key bound to no producer contributes nothing.
func ContributorsOf(ts evidenceenvelope.MapTrustStore) []ProducerContributor {
	byRepo := map[[2]string][]ContributorKey{}
	for id, e := range ts {
		for _, prefix := range e.ContractRepos {
			// The loader already refused every malformed grant, so an error
			// here is a store built in code and grants nothing.
			if repo, ok, _ := contract.ContributionGrant(prefix, e.ProducerID); ok {
				k := [2]string{e.ProducerID, repo}
				byRepo[k] = append(byRepo[k], ContributorKey{KeyID: id, PublicKey: base64.StdEncoding.EncodeToString(evidenceenvelope.PublicKeyBytes(e.PublicKey))})
			}
		}
	}
	out := make([]ProducerContributor, 0, len(byRepo))
	for k, keys := range byRepo {
		slices.SortFunc(keys, func(a, b ContributorKey) int { return cmp.Compare(a.KeyID, b.KeyID) })
		out = append(out, ProducerContributor{Producer: k[0], Repository: k[1], Keys: keys})
	}
	slices.SortFunc(out, func(a, b ProducerContributor) int {
		return cmp.Or(cmp.Compare(a.Producer, b.Producer), cmp.Compare(a.Repository, b.Repository))
	})
	return out
}

// WithContributors sets the contributors GET /producers lists.
func (h *Handler) WithContributors(contributors []ProducerContributor) *Handler {
	h.contributors = contributors
	return h
}

// ReportingAdapters are the producers of ts allowed to report a
// provider-scoped kind, sorted by producer, each with its kinds.
func ReportingAdapters(ts evidenceenvelope.MapTrustStore) []ProducerAdapter {
	kinds := map[string][]string{}
	for id, e := range ts {
		for _, k := range providerScopedKinds {
			if e.KindAllowed(k) {
				p := cmp.Or(e.ProducerID, "key "+id)
				kinds[p] = append(kinds[p], string(k))
			}
		}
	}
	out := make([]ProducerAdapter, 0, len(kinds))
	for p, ks := range kinds {
		slices.Sort(ks)
		out = append(out, ProducerAdapter{Producer: p, Kinds: slices.Compact(ks)})
	}
	slices.SortFunc(out, func(a, b ProducerAdapter) int { return cmp.Compare(a.Producer, b.Producer) })
	return out
}

// WithAdapters sets the reporting adapters GET /producers lists.
func (h *Handler) WithAdapters(adapters []ProducerAdapter) *Handler {
	h.adapters = adapters
	return h
}

// WithCluster sets the cluster this server runs in, echoed on GET /targets.
func (h *Handler) WithCluster(c *ClusterDTO) *Handler {
	h.cluster = c
	return h
}

// NewHandler returns an HTTP handler for the accept pipeline. producers is the
// list of trusted producer ids to advertise; ready (optional) gates the /ready
// probe and is handed the requesting caller's context, so a probe of a remote
// store dies with the request that asked for it. Store health is not a separate
// hook: it comes back from the same read that produced the targets, so the DTO
// can never describe a read it did not perform.
func NewHandler(acceptor *Acceptor, producers []string, ready func(context.Context) bool) *Handler {
	sorted := append([]string(nil), producers...)
	sort.Strings(sorted)
	return &Handler{acceptor: acceptor, producers: sorted, ready: ready, maxTargets: maxSourceTargets,
		maxFindings: maxFindingsPerTarget}
}

// EnvelopesPath is the ingestion endpoint a producer POSTs a signed envelope to.
// TargetsPath is the read-only projection a consumer GETs. Both are exported so
// a client targets them against a base host URL instead of respelling them.
const (
	EnvelopesPath = "/api/evidence/v1/envelopes"
	TargetsPath   = "/api/evidence/v1/targets"
	ProducersPath = "/api/evidence/v1/producers"
	// ReportsPath serves the signed envelopes of the provisioning and usage
	// reports, so a reader in another cluster verifies each itself.
	ReportsPath = "/api/evidence/v1/reports"
)

// Routes registers the ingestion endpoints on mux under /api/evidence/v1.
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("POST "+EnvelopesPath, h.handleEnvelope)
	mux.HandleFunc("GET /api/evidence/v1/health", h.handleHealth)
	mux.HandleFunc("GET /api/evidence/v1/ready", h.handleReady)
	mux.HandleFunc("GET "+ProducersPath, h.handleProducers)
	mux.HandleFunc("GET "+TargetsPath, h.handleTargets)
	mux.HandleFunc("GET "+ReportsPath, h.handleReports)
}

func (h *Handler) handleEnvelope(w http.ResponseWriter, r *http.Request) {
	data, err := io.ReadAll(io.LimitReader(r.Body, evidenceenvelope.MaxEnvelopeBytes+1))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_envelope", "the request body could not be read")
		return
	}
	// The signature is checked first, with no I/O, so an unsigned body never
	// makes the server read the registry (sec-c p12 F26). Then ingestion
	// waits for the durable store: a write cannot be replay-protected against
	// a history nobody can read.
	env, err := h.acceptor.verified(data)
	var rec Record
	switch {
	case err != nil:
	case h.ready != nil && !h.ready(r.Context()):
		writeErr(w, http.StatusServiceUnavailable, "store_not_ready", "the evidence store is not ready")
		return
	default:
		rec, err = h.acceptor.accept(r.Context(), env)
	}
	if err != nil {
		status, code, msg := classifyAcceptError(err)
		// The DETAILED error is logged server-side only; the client gets a stable
		// code and a generic, secret-free message.
		logging.LoggerFromContext(r.Context()).Warn("evidence accept rejected",
			"code", code, "status", status, "error", err.Error())
		writeErr(w, status, code, msg)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{
		"id": rec.Envelope.ID, "compliance": rec.Compliance,
		"findings": len(rec.Findings), "acceptedAt": rec.AcceptedAt,
	})
}

// handleHealth is the always-200 liveness probe (the process is up).
func (h *Handler) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// handleReady is the readiness probe: 503 until the backing store is reachable,
// so callers do not route writes at a host that cannot enforce replay
// protection. Readiness is a liveness-independent signal — a registry outage
// must take the host out of rotation, never restart the process. The probe runs
// on THIS request's context: a store that accepts the connection and then never
// answers has to be abandoned, not waited on.
func (h *Handler) handleReady(w http.ResponseWriter, r *http.Request) {
	if h.ready != nil && !h.ready(r.Context()) {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "not ready"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

func (h *Handler) handleProducers(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, ProducersResponse{Producers: h.producers, Adapters: h.adapters, Contributors: h.contributors})
}

// TargetsSchemaVersion identifies the read-only evidence-source DTO wire model.
// v2 replaced the bucket-recovery health block with the registry-read one below;
// the version IS the compatibility contract, so a consumer that does not know it
// must refuse the body rather than misread it.
const TargetsSchemaVersion = "pacto.dev/evidence-source/v2"

// TargetsSchemaVersionProvisioning is v2 plus the provisioning list. The server
// writes it only when the response carries provisioning records, so a reader
// that knows only v2 keeps working against a server with none.
const TargetsSchemaVersionProvisioning = "pacto.dev/evidence-source/v3"

// TargetsSchemaVersionUsage is v3 plus the usage list. The server writes it
// only when the response carries usage records, so a v3 reader keeps working
// against a server with none, and refuses a body it would misread.
const TargetsSchemaVersionUsage = "pacto.dev/evidence-source/v4"

// TargetsSchemaVersionCluster is v4 plus the server cluster and each target's
// accepting cluster. The server writes it only when the response names a
// cluster, so a v4 reader keeps working against a server with none, and refuses
// a body it would misread.
const TargetsSchemaVersionCluster = "pacto.dev/evidence-source/v5"

// TargetsSchemaVersionExtensions is v5 plus the extensions list. The server
// writes it only when the response carries an extension report, so a v5 reader
// keeps working against a server with none, and refuses a body it would
// misread.
const TargetsSchemaVersionExtensions = "pacto.dev/evidence-source/v6"

// maxFindingsPerTarget bounds the findings projected per target so one pathological
// target cannot blow the response body even under the target-count bound.
const maxFindingsPerTarget = 500

// Health states of a durable-store read, in increasing order of doubt.
const (
	// HealthReady means every configured subject was read completely: an empty
	// target list under this status is authoritative.
	HealthReady = "ready"
	// HealthPartial means some evidence exists that could not be read. Records
	// that WERE read are still returned; absence is no longer authoritative.
	HealthPartial = "partial"
	// HealthUnavailable means nothing could be read at all.
	HealthUnavailable = "unavailable"
)

// SourceHealth is the store-health block carried by the /targets DTO, so a
// consumer can tell "there is no evidence" from "the evidence could not be read".
type SourceHealth struct {
	Status string `json:"status"`
	// Subjects counts the read units: exact subjects, ledger subjects and one
	// per subject-prefix ledger listing.
	Subjects int `json:"subjects"`
	// FailedSubjects is how many of them could not be read at all. An
	// unreadable ledger is one unit standing for an unknown number of subjects.
	FailedSubjects int `json:"failedSubjects"`
	// InvalidArtifacts counts artifacts published as Pacto evidence that could
	// not be read as a valid record.
	InvalidArtifacts int `json:"invalidArtifacts"`
}

// Reason is a sanitized, human-readable summary of why a read is not ready. It
// names counts only — never a registry host, repository or credential — and
// never the total: under a subject prefix that grows with every revision that
// received evidence, hidden services included, and a restricted view keeps
// this text. A failed ledger also hides how many subjects it holds, so a
// ratio would overstate coverage.
func (h SourceHealth) Reason() string {
	switch {
	case h.FailedSubjects > 0 && h.InvalidArtifacts > 0:
		return fmt.Sprintf("%d evidence subject(s) or ledger(s) unreadable, %d invalid evidence artifact(s)",
			h.FailedSubjects, h.InvalidArtifacts)
	case h.FailedSubjects > 0:
		return fmt.Sprintf("%d evidence subject(s) or ledger(s) unreadable", h.FailedSubjects)
	case h.InvalidArtifacts > 0:
		return fmt.Sprintf("%d invalid evidence artifact(s)", h.InvalidArtifacts)
	default:
		return fmt.Sprintf("evidence store health %q", h.Status)
	}
}

// TargetDTO is a faithful, bounded projection of one accepted target — enough to
// reconstruct a fleet target with findings, contract linkage, freshness and
// provenance, not a lossy summary.
type TargetDTO struct {
	// Subject is the operational-target identity (the envelope subject). Service/
	// Domain/Digest are the RESOLVED logical identity — from the contract the
	// ContractRef resolved to — so a consumer links the target to the correct
	// domain-qualified service and revision, never inferring Service from Subject.
	Subject       string              `json:"subject"`
	Service       string              `json:"service"`
	Domain        string              `json:"domain,omitempty"`
	Digest        string              `json:"digest,omitempty"`
	Producer      string              `json:"producer"`
	ProducerKeyID string              `json:"producerKeyId,omitempty"`
	Compliance    string              `json:"compliance"`
	Coverage      validation.Coverage `json:"coverage"`
	Findings      []finding.Finding   `json:"findings,omitempty"`
	ContractRef   string              `json:"contractRef,omitempty"`
	EvidenceAt    time.Time           `json:"evidenceAt"`
	AcceptedAt    time.Time           `json:"acceptedAt"`
	// Cluster is the id of the cluster whose server accepted the record.
	Cluster string `json:"cluster,omitempty"`
}

// ClusterDTO is the cluster an Evidence Server runs in, as its operator set it.
type ClusterDTO struct {
	ID         string `json:"id"`
	Name       string `json:"name,omitempty"`
	NameSource string `json:"nameSource,omitempty"`
}

// ProvisioningDTO is one provider-reported provisioning observation: the state
// of the resource a consumer's configuration reference or dependency (Kind,
// Name) asked for. Service/Domain/Digest/ContractRef name the CONSUMER revision.
// It is never a target: a provisioning report adds no environment to the fleet.
type ProvisioningDTO struct {
	Subject     string `json:"subject"`
	Service     string `json:"service"`
	Domain      string `json:"domain,omitempty"`
	Digest      string `json:"digest,omitempty"`
	ContractRef string `json:"contractRef"`
	Producer    string `json:"producer"`
	// ProducerKeyID is the trusted key that signed the report, so a reader can
	// tell which key certified a phase when several share one producer.
	ProducerKeyID string    `json:"producerKeyId,omitempty"`
	Kind          string    `json:"kind"`
	Name          string    `json:"name"`
	Environment   string    `json:"environment,omitempty"`
	Provider      string    `json:"provider,omitempty"`
	ExternalRef   string    `json:"externalRef,omitempty"`
	Phase         string    `json:"phase,omitempty"`
	Outcome       string    `json:"outcome"`
	EvidenceAt    time.Time `json:"evidenceAt"`
	AcceptedAt    time.Time `json:"acceptedAt"`
	// UsageNotReported and Mismatches are the report's own statements (see
	// evidence.ProvisionedObservation).
	UsageNotReported bool       `json:"usageNotReported,omitempty"`
	Mismatches       []string   `json:"mismatches,omitempty"`
	Wrap             string     `json:"wrap,omitempty"`
	ExpiresAt        *time.Time `json:"expiresAt,omitempty"`
	Reason           string     `json:"reason,omitempty"`
	ConnectionSecret string     `json:"connectionSecret,omitempty"`
	// Cluster is the identity of the cluster an environment offering
	// produced (see evidence.ProducedCluster).
	Cluster *evidence.ProducedCluster `json:"cluster,omitempty"`
	// Composed is what the resource composed (see
	// evidence.ProvisionedObservation).
	Composed []string `json:"composed,omitempty"`
	// Objects are the native objects the resource composed (see
	// evidence.ProvisionedObject).
	Objects []evidence.ProvisionedObject `json:"objects,omitempty"`
	// Status are the report's status values (see
	// evidence.ProvisionedObservation).
	Status map[string]string `json:"status,omitempty"`
}

// UsageDTO is one provider-reported usage observation: what the resource a
// consumer's configuration reference or dependency (Kind, Name) asked for uses
// and costs. Service/Domain/Digest/ContractRef name the CONSUMER revision. It
// is never a target and claims nothing about the consumer's compliance.
type UsageDTO struct {
	Subject       string                 `json:"subject"`
	Service       string                 `json:"service"`
	Domain        string                 `json:"domain,omitempty"`
	Digest        string                 `json:"digest,omitempty"`
	ContractRef   string                 `json:"contractRef"`
	Producer      string                 `json:"producer"`
	ProducerKeyID string                 `json:"producerKeyId,omitempty"`
	Kind          string                 `json:"kind"`
	Name          string                 `json:"name"`
	Environment   string                 `json:"environment,omitempty"`
	Provider      string                 `json:"provider,omitempty"`
	ExternalRef   string                 `json:"externalRef,omitempty"`
	Metrics       []evidence.UsageMetric `json:"metrics,omitempty"`
	Cost          *evidence.UsageCost    `json:"cost,omitempty"`
	Outcome       string                 `json:"outcome"`
	EvidenceAt    time.Time              `json:"evidenceAt"`
	AcceptedAt    time.Time              `json:"acceptedAt"`
}

// ExtensionDTO is one producer's report on an extension capability Ref that
// the consumer revision (Service, Domain, Digest, ContractRef) declares. It is
// never a target: an extension report is a verdict on one assertion of the
// contract and adds no environment to the fleet. Present and Details are set
// only for an Observed outcome; Details is the producer's own bounded account,
// never interpreted.
type ExtensionDTO struct {
	Subject       string          `json:"subject"`
	Service       string          `json:"service"`
	Domain        string          `json:"domain,omitempty"`
	Digest        string          `json:"digest,omitempty"`
	ContractRef   string          `json:"contractRef"`
	Producer      string          `json:"producer"`
	ProducerKeyID string          `json:"producerKeyId,omitempty"`
	Ref           string          `json:"ref"`
	Outcome       string          `json:"outcome"`
	Present       *bool           `json:"present,omitempty"`
	Details       json.RawMessage `json:"details,omitempty"`
	EvidenceAt    time.Time       `json:"evidenceAt"`
	AcceptedAt    time.Time       `json:"acceptedAt"`
	// Cluster is the id of the cluster whose server accepted the record.
	Cluster string `json:"cluster,omitempty"`
}

// TargetsResponse is the versioned read-only evidence-source contribution.
type TargetsResponse struct {
	SchemaVersion string            `json:"schemaVersion"`
	GeneratedAt   time.Time         `json:"generatedAt"`
	Health        SourceHealth      `json:"health"`
	Truncated     bool              `json:"truncated"`
	Targets       []TargetDTO       `json:"targets"`
	Provisioning  []ProvisioningDTO `json:"provisioning,omitempty"`
	Usage         []UsageDTO        `json:"usage,omitempty"`
	Extensions    []ExtensionDTO    `json:"extensions,omitempty"`
	Cluster       *ClusterDTO       `json:"cluster,omitempty"`
}

// handleTargets serves the versioned, bounded, read-only evidence-source DTO. It
// carries full (bounded) findings, contract linkage and store health, so a
// consumer builds a faithful target and can tell a degraded store from a healthy
// one; truncation is signaled explicitly rather than silently dropping targets.
func (h *Handler) handleTargets(w http.ResponseWriter, r *http.Request) {
	res := h.acceptor.List(r.Context())
	if res.Health.Status == HealthUnavailable {
		// No subject could be read. Serving 200 with an empty list here is the one
		// failure mode this DTO exists to prevent: the consumer would record every
		// external environment as gone rather than as unobserved.
		writeErr(w, http.StatusServiceUnavailable, "registry_unavailable", "the evidence store could not be read")
		return
	}
	out := TargetsResponse{
		SchemaVersion: TargetsSchemaVersion,
		GeneratedAt:   time.Now().UTC(),
		Health:        res.Health,
		Targets:       []TargetDTO{},
		Cluster:       h.cluster,
	}
	clustered := h.cluster != nil
	// Targets and provider-reported observations share one budget, so provider
	// reports cannot grow the response past the bound targets alone respect.
	budget := h.maxTargets
	for _, rec := range res.Records {
		// Only a record whose every observation is an extension one, under an
		// extension subject, from a key granted each ref is an extension
		// report. A record a runtime key stored before extension grants existed
		// (mixed, or under a runtime subject) stays a target; one under an
		// extension subject whose grant is gone is dropped.
		if es := rec.Envelope.EvidenceSet; isExtensionReport(es) {
			if h.acceptor.extensionGranted(rec) {
				budget = appendExtensionReports(&out, rec, budget)
				continue
			}
			if extensionSubject(es) {
				continue
			}
		}
		if isResourceReport(rec.Envelope.EvidenceSet) {
			budget = appendResourceReports(&out, rec, budget)
			continue
		}
		if budget == 0 {
			out.Truncated = true
			continue
		}
		out.Targets = append(out.Targets, h.targetDTO(rec, &out.Truncated))
		clustered = clustered || rec.Cluster != ""
		budget--
	}
	switch {
	case len(out.Extensions) > 0:
		out.SchemaVersion = TargetsSchemaVersionExtensions
	case clustered:
		out.SchemaVersion = TargetsSchemaVersionCluster
	case len(out.Usage) > 0:
		out.SchemaVersion = TargetsSchemaVersionUsage
	case len(out.Provisioning) > 0:
		out.SchemaVersion = TargetsSchemaVersionProvisioning
	}
	writeJSON(w, http.StatusOK, out)
}

// ReportsResponse is the body of GET ReportsPath: the signed envelopes of
// the latest provisioning and usage reports, as their producers signed them.
// Nothing in it is the server's word: a reader accepts each envelope under
// its own trust ([VerifiedProvisionedReader]).
type ReportsResponse struct {
	Health    SourceHealth                `json:"health"`
	Truncated bool                        `json:"truncated"`
	Envelopes []evidenceenvelope.Envelope `json:"envelopes"`
}

// handleReports serves the signed envelopes of the resource reports, bounded
// like GET TargetsPath.
func (h *Handler) handleReports(w http.ResponseWriter, r *http.Request) {
	res := h.acceptor.List(r.Context())
	if res.Health.Status == HealthUnavailable {
		writeErr(w, http.StatusServiceUnavailable, "registry_unavailable", "the evidence store could not be read")
		return
	}
	out := ReportsResponse{Health: res.Health, Envelopes: []evidenceenvelope.Envelope{}}
	for _, rec := range res.Records {
		if !isResourceReport(rec.Envelope.EvidenceSet) {
			continue
		}
		if len(out.Envelopes) == h.maxTargets {
			out.Truncated = true
			break
		}
		out.Envelopes = append(out.Envelopes, rec.Envelope)
	}
	writeJSON(w, http.StatusOK, out)
}

// targetDTO projects one accepted runtime record, bounding its findings.
func (h *Handler) targetDTO(rec Record, truncated *bool) TargetDTO {
	es := rec.Envelope.EvidenceSet
	findings := rec.Findings
	if len(findings) > h.maxFindings {
		findings, *truncated = findings[:h.maxFindings], true
	}
	return TargetDTO{
		Subject:       es.Subject.Name,
		Service:       rec.Service,
		Domain:        rec.Domain,
		Digest:        rec.Digest,
		Producer:      rec.Envelope.Producer.ID,
		ProducerKeyID: rec.Envelope.Producer.KeyID,
		Compliance:    rec.Compliance,
		Coverage:      rec.Coverage,
		Findings:      findings,
		ContractRef:   es.ContractRef,
		EvidenceAt:    es.ObservedAt,
		AcceptedAt:    rec.AcceptedAt,
		Cluster:       rec.Cluster,
	}
}

// appendResourceReports projects one provisioning or usage record, one DTO per
// observation, within budget, and returns the budget left.
func appendResourceReports(out *TargetsResponse, rec Record, budget int) int {
	es := rec.Envelope.EvidenceSet
	for _, o := range es.Observations {
		if budget == 0 {
			out.Truncated = true
			return 0
		}
		budget--
		if o.Kind == evidence.ResourceUsage {
			out.Usage = append(out.Usage, usageDTO(rec, o))
			continue
		}
		// The payload was validated at accept; a non-Observed outcome has none.
		p, _ := o.GetProvisionedObservation()
		out.Provisioning = append(out.Provisioning, ProvisioningDTO{
			Subject: es.Subject.Name, Service: rec.Service, Domain: rec.Domain, Digest: rec.Digest,
			ContractRef: es.ContractRef, Producer: rec.Envelope.Producer.ID, ProducerKeyID: rec.Envelope.Producer.KeyID,
			Kind: o.Subject.Kind, Name: o.Subject.Name, Environment: o.ProvisionedEnvironment(),
			Provider: p.Provider, ExternalRef: p.ExternalRef, Phase: string(p.Phase), Outcome: string(o.Outcome),
			EvidenceAt: es.ObservedAt, AcceptedAt: rec.AcceptedAt, UsageNotReported: p.UsageNotReported, Mismatches: p.Mismatches, Wrap: p.Wrap,
			ConnectionSecret: p.ConnectionSecret,
			ExpiresAt:        p.ExpiresAt, Reason: p.Reason, Cluster: p.Cluster, Composed: p.Composed, Objects: p.Objects, Status: p.Status,
		})
	}
	return budget
}

// appendExtensionReports projects one extension record, one DTO per
// observation, within budget, and returns the budget left.
func appendExtensionReports(out *TargetsResponse, rec Record, budget int) int {
	es := rec.Envelope.EvidenceSet
	for _, o := range es.Observations {
		if budget == 0 {
			out.Truncated = true
			return 0
		}
		budget--
		dto := ExtensionDTO{
			Subject: es.Subject.Name, Service: rec.Service, Domain: rec.Domain, Digest: rec.Digest,
			ContractRef: es.ContractRef, Producer: rec.Envelope.Producer.ID, ProducerKeyID: rec.Envelope.Producer.KeyID,
			Ref: o.Subject.Name, Outcome: string(o.Outcome), EvidenceAt: es.ObservedAt, AcceptedAt: rec.AcceptedAt, Cluster: rec.Cluster,
		}
		// The payload was validated at accept; a non-Observed outcome has none.
		if p, err := o.GetCapabilityObservation(); err == nil {
			dto.Present, dto.Details = &p.Present, p.Details
		}
		out.Extensions = append(out.Extensions, dto)
	}
	return budget
}

// usageDTO projects one usage observation of rec.
func usageDTO(rec Record, o evidence.Observation) UsageDTO {
	es := rec.Envelope.EvidenceSet
	// The payload was validated at accept; a non-Observed outcome has none.
	p, _ := o.GetUsageObservation()
	return UsageDTO{
		Subject: es.Subject.Name, Service: rec.Service, Domain: rec.Domain, Digest: rec.Digest,
		ContractRef: es.ContractRef, Producer: rec.Envelope.Producer.ID, ProducerKeyID: rec.Envelope.Producer.KeyID,
		Kind: o.Subject.Kind, Name: o.Subject.Name, Environment: o.UsageEnvironment(),
		Provider: p.Provider, ExternalRef: p.ExternalRef, Metrics: p.Metrics, Cost: p.Cost, Outcome: string(o.Outcome),
		EvidenceAt: es.ObservedAt, AcceptedAt: rec.AcceptedAt,
	}
}

// classifyAcceptError maps an accept error to (HTTP status, stable code, generic
// sanitized message). Specific sentinels are checked before the broad category
// wrappers (ErrMalformedEnvelope/ErrContractResolution/ErrStoreWrite) so an
// auth or replay error inside a wrapped decode/commit is still classified
// precisely. The message NEVER contains the underlying error text.
func classifyAcceptError(err error) (int, string, string) {
	switch {
	case errors.Is(err, ErrReplay):
		return http.StatusConflict, "replay", "the report was already accepted or is out of sequence"
	case errors.Is(err, evidenceenvelope.ErrExpired), errors.Is(err, evidenceenvelope.ErrNotYetValid),
		errors.Is(err, evidenceenvelope.ErrBadSignature), errors.Is(err, evidenceenvelope.ErrUnknownKey),
		errors.Is(err, evidenceenvelope.ErrUnsignedEnvelope), errors.Is(err, evidenceenvelope.ErrBadAlgorithm),
		errors.Is(err, evidenceenvelope.ErrProducerMismatch), errors.Is(err, evidenceenvelope.ErrSubjectNotAllowed),
		errors.Is(err, evidenceenvelope.ErrKindNotAllowed), errors.Is(err, evidenceenvelope.ErrExtensionNotAllowed):
		return http.StatusUnauthorized, "unauthorized_producer", "the envelope could not be authenticated or is not authorized for this producer or subject"
	case errors.Is(err, ErrContractRefPolicy):
		return http.StatusUnprocessableEntity, "contract_ref_rejected", "the contract reference is not an approved immutable digest reference"
	// Before ErrInvalidEvidence, which wraps it.
	case errors.Is(err, ErrProviderNotAllowed):
		return http.StatusForbidden, "provider_not_allowed", "the producer's key may not report provisioning or usage for this provider"
	case errors.Is(err, ErrInvalidEvidence):
		return http.StatusUnprocessableEntity, "invalid_evidence", "the evidence set is invalid"
	case errors.Is(err, ErrMalformedEnvelope):
		return http.StatusBadRequest, "invalid_envelope", "the envelope could not be decoded"
	case errors.Is(err, ErrContractResolution):
		return http.StatusBadGateway, "contract_resolution_failed", "the referenced contract could not be resolved"
	// Both are checked before ErrStoreWrite, which wraps them: a write that failed
	// because replay protection could not be reconstructed is a retryable
	// environment problem, not a rejection of this report.
	case errors.Is(err, ErrRegistryUnavailable):
		return http.StatusServiceUnavailable, "registry_unavailable", "the evidence store could not be read"
	case errors.Is(err, ErrRegistryIncomplete):
		return http.StatusServiceUnavailable, "registry_incomplete", "the evidence store could not be read completely"
	case errors.Is(err, ErrStoreWrite):
		return http.StatusServiceUnavailable, "store_degraded", "the evidence store could not durably commit the record"
	default:
		return http.StatusInternalServerError, "internal_error", "the request could not be processed"
	}
}

// writeErr writes a stable, sanitized error response: {code, message}.
func writeErr(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]string{"code": code, "message": message})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
