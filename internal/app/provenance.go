package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
	"github.com/sigstore/sigstore-go/pkg/root"

	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/auditlog"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer/capabilities"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/signing"
	"github.com/trianalab/pacto/v5/pkg/textcap"
)

// provenanceRegistry is the registry access a provenance check needs.
type provenanceRegistry interface {
	publish.Registry
	ReferrerDescriptors(ctx context.Context, repo, digest string) ([]v1.Descriptor, error)
}

// How long a check is remembered, and how long one registry call may take.
const (
	provenanceTTL         = 5 * time.Minute
	provenanceFailTTL     = time.Minute
	provenanceCallTimeout = 10 * time.Second
	provenanceMaxReason   = 256
)

// sourceRelease is the BundleSignature source of a check against the Pacto
// release signer.
const sourceRelease = "release"

// Copy the dashboard shows when a check could not run.
const (
	reasonBudgetSpent   = "The registry checks for this refresh ran out of time; Pacto checks again on the next refresh."
	reasonNoDigest      = "This revision has no immutable digest, so nothing attached to it can be listed."
	reasonNoBundles     = "No Sigstore signature referrer is attached to this digest. Legacy cosign .sig tags are not read."
	reasonPartial       = "The registry paginates the referrers of this digest and Pacto read only the first page, so the list is incomplete."
	reasonWriteOnceTags = "Read from write-once pacto-sig tags: this registry serves no Referrers API."
)

type provenanceEntry struct {
	p     *fleet.BundleProvenance
	until time.Time
}

// ProvenanceChecker checks the signature and lists the OCI referrers of a
// revision's bundle digest, through the verification publish uses. Who signed
// is judged against a publisher rule, never against the signer the revision's
// own contract names in publish.sign. Every outcome is remembered for a while,
// so a refresh every 30 seconds does not ask the registry every time.
type ProvenanceChecker struct {
	reg provenanceRegistry
	now func() time.Time
	// mu guards memo and the root fields only; network calls run outside it.
	mu      sync.Mutex
	memo    map[string]provenanceEntry
	root    root.TrustedMaterial
	rootErr error
	rootAt  time.Time
	trust   *installTrust
	// evidence reads vulnerability evidence under this checker's trust, and
	// sys the exceptions attached to a bundle (the zero value reads with the
	// CLI's registry credentials).
	evidence evidenceReader
	sys      sysDeps

	// TrustedRoot, when set, is the Sigstore trusted_root.json file the
	// signatures are verified with instead of public-good Sigstore's, as an
	// installation with a private Sigstore sets delivery.publishers.trustedRoot.
	TrustedRoot string
	// TrustedRootJSON, when set, is the trusted_root.json itself, as the
	// installation signer policy carries it; it wins over TrustedRoot.
	TrustedRootJSON string

	// Trust reads what the installation trusts (Delivery.InstallationTrust):
	// its publisher trust config and a reader of a service's pins. nil, or a
	// config it cannot read, judges against the rule inferred from the
	// revision's own registry, which never reads verified.
	Trust func(ctx context.Context) (Installation, error)

	// ownerPolicy reads the installation's owner policy for a bundle
	// repository, whose team rules say who belongs to an offering's owner
	// team for the signer policy (Installation.Owners): every checker reads
	// the signed target snapshots beside the repository, and a fleet read
	// sets the Service's reader (withOwnerPolicy), which reads a server's
	// mount (OwnerPolicyPath) instead. Guarded by mu.
	ownerPolicy OwnerPolicyFunc

	// Budget bounds every check of one fleet refresh: past it, what is left
	// reads unknown until the next refresh. Zero is the registry source's
	// default (20s).
	Budget time.Duration

	// acceptances reads the acceptance records attached to repo@digest, a
	// bundle of c; nil reads none. Set once under mu (withAcceptances).
	acceptances func(ctx context.Context, repo, digest string, c *contract.Contract) *fleet.RevisionAcceptances
}

// NewProvenanceChecker returns a checker over the CLI's registry credentials
// and plain-HTTP hosts, as publish uses them.
func NewProvenanceChecker() *ProvenanceChecker {
	return newProvenanceChecker(publish.NewClient(oci.NewKeychain(oci.EnvCredentialOptions()), oci.EnvInsecureRegistries()...))
}

func newProvenanceChecker(reg provenanceRegistry) *ProvenanceChecker {
	return &ProvenanceChecker{reg: cachingRegistry{reg}, now: time.Now, memo: map[string]provenanceEntry{},
		ownerPolicy: (&Service{}).fleetOwnerPolicy("")}
}

// withOwnerPolicy makes read the owner-policy reader of p: a Service's,
// which reads its OwnerPolicyPath mount when set and its trust config
// otherwise.
func (p *ProvenanceChecker) withOwnerPolicy(read OwnerPolicyFunc) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ownerPolicy = read
}

// signatureJudge decides what can be said about the signatures of
// repo@digest under the trusted root tm, starting from sig, and lists every
// identity whose signature verified (none when it read no signer).
type signatureJudge func(ctx context.Context, repo, digest string, tm root.TrustedMaterial, sig fleet.BundleSignature) (fleet.BundleSignature, []fleet.VerifiedSigner)

// deriveRule is the publisher rule inferred from where an artifact lives
// (delivery.DeriveRule); tests swap it for a registry host it knows.
var deriveRule = delivery.DeriveRule

// Check implements fleetsrc.ProvenanceFunc. It never fails: what it cannot
// read or check is unknown, with the reason. With an installation config
// (Trust) the signer is judged against the promoter's rule, verified policy
// and the service's pins; without one the rule is inferred from ref's own
// registry and organization, and an inferred accept is never verified.
func (p *ProvenanceChecker) Check(ctx context.Context, source, ref string, c *contract.Contract) *fleet.BundleProvenance {
	var service delivery.ServiceRef
	if c != nil {
		service.Name = c.Service.Name
	}
	return p.checkFor(ctx, source, ref, service, c)
}

// checkFor is Check judging ref's signers as service's, a pin of service
// counting: an evidence document attached to an image is judged as the
// service whose revision deploys the image, in that bundle's domain
// (service.Domain; empty is ref's own). Each service's outcome is
// remembered apart, so an image two services deploy reads each one's pins.
func (p *ProvenanceChecker) checkFor(ctx context.Context, source, ref string, service delivery.ServiceRef, c *contract.Contract) *fleet.BundleProvenance {
	key := ref
	if service.Domain != "" {
		key += " " + service.Domain + "/" + service.Name
	}
	return p.check(ctx, source, ref, key, c, func(ctx context.Context, repo, digest string, tm root.TrustedMaterial, sig fleet.BundleSignature) (fleet.BundleSignature, []fleet.VerifiedSigner) {
		return p.judgeSignature(ctx, repo, digest, tm, sig, service)
	})
}

// CheckSigner is Check against one fixed keyless identity and issuer, the
// Pacto release signer of the default external catalog: a match is verified
// with source release.
func (p *ProvenanceChecker) CheckSigner(ctx context.Context, source, ref, identity, issuer string) *fleet.BundleProvenance {
	return p.check(ctx, source, ref, ref, nil, func(ctx context.Context, repo, digest string, tm root.TrustedMaterial, sig fleet.BundleSignature) (fleet.BundleSignature, []fleet.VerifiedSigner) {
		return p.verifySigner(ctx, repo, digest, tm, sig, identity, issuer), nil
	})
}

// withConformance is Check that also reads, for an adapter's bundle, the
// conformance proofs proofs reads under the caller's trust, so fleet judges
// the adapter as the offering gate does.
func (p *ProvenanceChecker) withConformance(proofs func(context.Context, string) adapterkit.Proofs) func(context.Context, string, string, *contract.Contract) *fleet.BundleProvenance {
	return func(ctx context.Context, source, ref string, c *contract.Contract) *fleet.BundleProvenance {
		res := p.Check(ctx, source, ref, c)
		if c != nil && c.Service.Implements != nil && c.Service.Implements.Adapter != "" {
			got := proofs(ctx, ref)
			res.Conformance = &got
		}
		return res
	}
}

// check checks ref, a bundle of c (nil for none), with judge, remembered
// under key.
func (p *ProvenanceChecker) check(ctx context.Context, source, ref, key string, c *contract.Contract, judge signatureJudge) *fleet.BundleProvenance {
	if hit := p.recall(key); hit != nil {
		return hit
	}
	if ctx.Err() != nil {
		res := p.result(source)
		res.Signature.Reason, res.ReferrersUnavailable = reasonBudgetSpent, reasonBudgetSpent
		return res // the next refresh checks again
	}
	res := p.compute(ctx, source, ref, c, judge)
	p.remember(key, res)
	return cloneProvenance(res)
}

// AuditVerdict is the Audit log verdict of path@digest (a repository path,
// no scheme), judged as Check judges a revision.
func (p *ProvenanceChecker) AuditVerdict(ctx context.Context, path, digest string) string {
	return auditVerdictOf(p.Check(ctx, "audit", contract.OCIScheme+path+"@"+digest, nil).Signature)
}

// auditVerdictOf maps a fleet signature to an Audit log verdict: a signature
// that is attached and fails verification reads invalid, a valid one by a
// signer the installation does not trust reads untrusted, and anything the
// verifier could not judge reads unknown, never verified.
func auditVerdictOf(sig fleet.BundleSignature) string {
	if sig.Invalid {
		return auditlog.VerdictInvalid
	}
	switch sig.Status {
	case fleet.SignatureVerified:
		return auditlog.VerdictVerified
	case fleet.SignatureUnsigned:
		return auditlog.VerdictUnsigned
	case fleet.SignatureUnverified:
		return auditlog.VerdictUntrusted
	}
	return auditlog.VerdictUnknown
}

// result is an unknown outcome checked now by source.
func (p *ProvenanceChecker) result(source string) *fleet.BundleProvenance {
	return &fleet.BundleProvenance{
		Signature: fleet.BundleSignature{Status: fleet.SignatureUnknown},
		Referrers: fleet.NewReferrersPreview(nil),
		Source:    source, CheckedAt: p.now(),
	}
}

func (p *ProvenanceChecker) compute(ctx context.Context, source, ref string, c *contract.Contract, judge signatureJudge) *fleet.BundleProvenance {
	res := p.result(source)
	repo, digest, ok := strings.Cut(contract.TrimOCIScheme(ref), "@")
	if _, err := v1.NewHash(digest); !ok || err != nil {
		res.Signature.Reason, res.ReferrersUnavailable = reasonNoDigest, reasonNoDigest
		return res
	}
	refs, tagged, err := p.listReferrers(ctx, repo, digest)
	partial := errors.Is(err, publish.ErrReferrersPartial)
	if err != nil && !partial {
		why := capReason("The registry could not list what is attached to this digest: " + err.Error())
		res.Signature.Reason, res.ReferrersUnavailable = why, why
		return res
	}
	res.Referrers = fleet.NewReferrersPreview(refs)
	bundles := 0
	for _, r := range refs {
		if r.ArtifactType == delivery.BundleMediaType {
			bundles++
		}
	}
	res.Signature, res.Signers = p.signature(ctx, repo, digest, bundles, judge)
	res.Import = p.importOf(ctx, repo, refs)
	if tagged {
		// A fixed prefix: the capped reason after it keeps its own bound.
		res.Signature.Reason = reasonWriteOnceTags + " " + res.Signature.Reason
	}
	if partial {
		// A signature that verified on the first page stands; anything else may
		// change on a page Pacto did not read.
		res.Referrers.Truncated, res.ReferrersUnavailable = true, reasonPartial
		if res.Signature.Status != fleet.SignatureVerified {
			res.Signature = fleet.BundleSignature{Status: fleet.SignatureUnknown, Reason: reasonPartial}
		}
	}
	res.Acceptances = p.readAcceptances(ctx, repo, digest, c, refs, tagged || partial)
	return res
}

// readAcceptances is what the acceptances reader says of repo@digest, a
// bundle of c: read only when an acceptance is listed among refs or the
// listing cannot tell (unlisted), else none. nil without a reader or a
// contract, so it reads unknown.
func (p *ProvenanceChecker) readAcceptances(ctx context.Context, repo, digest string, c *contract.Contract, refs []fleet.OCIReferrer, unlisted bool) *fleet.RevisionAcceptances {
	p.mu.Lock()
	read := p.acceptances
	p.mu.Unlock()
	if read == nil || c == nil {
		return nil
	}
	// A registry that ignores artifactType lists an ocireferrer artifact's
	// empty JSON config: it may be an acceptance.
	if unlisted || slices.ContainsFunc(refs, func(r fleet.OCIReferrer) bool {
		return r.ArtifactType == delivery.AcceptanceArtifactType || r.ArtifactType == ocispec.MediaTypeEmptyJSON
	}) {
		return read(ctx, repo, digest, c)
	}
	return &fleet.RevisionAcceptances{Ranges: []fleet.RevisionAcceptance{}, Breaks: []fleet.RevisionAcceptance{}}
}

// withAcceptances makes p read the acceptance records attached to each
// bundle it checks with read, unless it already does.
func (p *ProvenanceChecker) withAcceptances(read func(ctx context.Context, repo, digest string, c *contract.Contract) *fleet.RevisionAcceptances) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.acceptances == nil {
		p.acceptances = read
	}
}

// importOf is the newest accepted or copied import record among refs, read within
// one registry call's time; nil when none is attached or it cannot be read.
// ponytail: an unread record shows no import; the copy's own signature
// check still speaks for the bytes.
func (p *ProvenanceChecker) importOf(ctx context.Context, repo string, refs []fleet.OCIReferrer) *fleet.BlockImport {
	var digests []string
	for _, r := range refs {
		if r.ArtifactType == blockAcceptanceType {
			digests = append(digests, r.Digest)
		}
	}
	if len(digests) == 0 {
		return nil
	}
	cctx, cancel := context.WithTimeout(ctx, provenanceCallTimeout)
	defer cancel()
	a, err := newestAcceptance(cctx, p.reg, repo, digests, importAccepted, importCopied)
	if err != nil || a.State == "" {
		return nil
	}
	return a.fleetImport()
}

// listReferrers lists every referrer of repo@digest and says whether they
// were read from write-once tags.
func (p *ProvenanceChecker) listReferrers(ctx context.Context, repo, digest string) ([]fleet.OCIReferrer, bool, error) {
	cctx, cancel := context.WithTimeout(ctx, provenanceCallTimeout)
	defer cancel()
	descs, err := p.reg.ReferrerDescriptors(cctx, repo, digest)
	if err != nil && !errors.Is(err, publish.ErrReferrersPartial) {
		return nil, false, err
	}
	// The listing probed the registry already, so this is the remembered answer.
	mode, _ := p.reg.Mode(cctx, repo, digest)
	out := make([]fleet.OCIReferrer, 0, len(descs))
	for _, d := range descs {
		r := fleet.OCIReferrer{ArtifactType: d.ArtifactType, Digest: d.Digest.String()}
		if r.ArtifactType == "" {
			r.ArtifactType = string(d.MediaType)
		}
		if t, err := time.Parse(time.RFC3339, d.Annotations["org.opencontainers.image.created"]); err == nil {
			r.Created = &t
		}
		out = append(out, r)
	}
	return out, mode == capabilities.ReferrersWriteOnceTags, err
}

// signature is what can be said about the bundles attached to repo@digest:
// unsigned with none, unknown without Sigstore's trusted root, else judge's
// answer within one registry call's time.
func (p *ProvenanceChecker) signature(ctx context.Context, repo, digest string, bundles int, judge signatureJudge) (fleet.BundleSignature, []fleet.VerifiedSigner) {
	sig := fleet.BundleSignature{Status: fleet.SignatureUnknown, Source: delivery.PublisherSourceNone, Bundles: bundles}
	if bundles == 0 {
		sig.Status, sig.Reason = fleet.SignatureUnsigned, reasonNoBundles
		return sig, nil
	}
	tm, err := p.trustedRoot()
	if err != nil {
		sig.Reason = capReason("Sigstore's trusted root could not be fetched, so the signature could not be checked: " + err.Error())
		return sig, nil
	}
	cctx, cancel := context.WithTimeout(ctx, provenanceCallTimeout)
	defer cancel()
	return judge(cctx, repo, digest, tm, sig)
}

// judgeSignature judges who signed repo@digest: against the installation's
// rule, verified policy and the service's pins when Trust reads them, else
// against the rule inferred from repo's registry and organization, whose
// accept reads unknown, never verified. A part of the installation's trust
// that could not be applied is named in the reason. The signers it read are
// returned too, from the same registry read.
func (p *ProvenanceChecker) judgeSignature(ctx context.Context, repo, digest string, tm root.TrustedMaterial, sig fleet.BundleSignature, service delivery.ServiceRef) (fleet.BundleSignature, []fleet.VerifiedSigner) {
	t := p.installation(ctx)
	notes := []string{t.note}
	if t.inferred {
		rule, why := deriveRule(repo, "main")
		t = &installTrust{source: delivery.PublisherSourceInferred, expect: rule, operator: t.operator}
		if why == "" {
			t.rules = []delivery.PublisherRule{rule}
		}
	}
	service.Domain = cmp.Or(service.Domain, contract.OCIDomain(repo))
	pins, why, cut := t.pinsOf(ctx, service)
	v, signers, facts, err := publish.CheckPublisherRead(ctx, p.reg, tm, needsTLog(tm), repo, digest, service, "", t.rules, t.source, pins, t.operator)
	invalid, keyHint := false, ""
	if len(signers) == 0 && v.Verdict == delivery.VerdictUnknown {
		v, invalid, keyHint = p.keySigned(ctx, t.operator, repo, digest, v, err)
	}
	sig = signatureOf(v, t.expect, facts, sig)
	sig.Invalid = invalid
	if keyHint != "" {
		// Named so the publisher reads as the key, still unknown: without the
		// key the signature cannot be checked, so nothing accepts it.
		sig.Signer = keyHint
		sig.Reason = capReason(fmt.Sprintf("Claims a signature by the public key %s, which this installation does not hold, so the signature was not verified.", keyHint[:12]))
	}
	switch {
	case v.Source == delivery.PublisherSourcePin:
		sig.Reason = capReason(pinReason(v, service, pins, t.rules))
	case cut && sig.Status == fleet.SignatureUnverified && sig.Source != fleet.SignatureSourceOperator:
		sig.Status = fleet.SignatureUnknown // the pin that covers it may be one not read
	}
	if t.unguarded != "" && sig.Status == fleet.SignatureVerified && sig.Source != delivery.PublisherSourceRule {
		sig.Status = fleet.SignatureUnknown // the promoter may have moved past this policy or pin
		sig.SignerRepository, sig.SignerCommit, sig.SignerRepositoryID, sig.SignerRepositoryOwnerID = "", "", "", ""
		notes = append(notes, t.unguarded)
	}
	if note := strings.Join(slices.DeleteFunc(append(notes, why), func(s string) bool { return s == "" }), "; "); note != "" {
		// Capped apart, so a long verdict never hides what was not applied.
		sig.Reason = strings.TrimSuffix(sig.Reason, ".") + ". " + capReason(upperFirst(note)+".")
	}
	return sig, delivery.VerifiedSigners(signers, t.classes)
}

// keySigned judges repo@digest when no keyless signer verified: the
// operator's key may be the only one, else a key this installation does not
// hold may have signed (keyHint names it). invalid says the signature read
// but failed to verify.
func (p *ProvenanceChecker) keySigned(ctx context.Context, k *delivery.TrustedKey, repo, digest string, v delivery.PublisherVerdict, err error) (_ delivery.PublisherVerdict, invalid bool, keyHint string) {
	id, ok := p.operatorKeySigned(ctx, k, repo, digest)
	if ok {
		return delivery.OperatorRefusal(id), false, ""
	}
	return v, errors.Is(err, publish.ErrSignatureInvalid), publish.KeyHint(ctx, p.reg, repo, digest)
}

// operatorKeySigned reports whether the installation operator's key k
// signed repo@digest, naming it by its key hint. A keyless operator signer is
// read with the other signers (delivery.JudgeSigners), so only a key is
// checked here.
func (p *ProvenanceChecker) operatorKeySigned(ctx context.Context, k *delivery.TrustedKey, repo, digest string) (delivery.PublisherIdentity, bool) {
	if k == nil {
		return delivery.PublisherIdentity{}, false
	}
	pol, err := signing.PolicyOf(*k)
	if err != nil || pol.Key == nil {
		return delivery.PublisherIdentity{}, false
	}
	if publish.VerifyDigest(ctx, p.reg, publish.PolicyVerifier(pol), repo, digest) != nil {
		return delivery.PublisherIdentity{}, false
	}
	return delivery.PublisherIdentity{Subject: signing.Hint(pol.Key)}, true
}

// installTrust is what a signature is judged against: rules from source,
// the rule a signer no rule covers is shown against (expect) and a reader of
// a service's pins. note names a part of the installation's trust that was
// not applied; inferred means no installation config was read.
type installTrust struct {
	rules []delivery.PublisherRule
	// classes are the verified policy's signer class rules, nil without one.
	classes []delivery.SignerClassRule
	source  string
	expect  delivery.PublisherRule
	pins    PinsFunc
	note    string
	// unguarded says why the promoter's high-water marks were not read, so
	// a policy or pin accept reads unknown.
	unguarded string
	// operator is the installation operator's signer, which never makes a
	// publisher; nil when no advertisement was read.
	operator *delivery.TrustedKey
	inferred bool
	failed   bool
	until    time.Time
	// declare is the installation signer policy declarations are judged
	// with before an owner policy is read, nil when no installation trust
	// was read; in is the installation it was made from.
	declare *fleet.DeclarationSignerPolicy
	in      Installation
}

// DeclarationSigners is the installation signer policy a declared
// revision of the bundle repository repo is judged with, read with the
// installation's trust (remembered with it) and, unless that trust carries
// one, the owner policy read for repo; nil when no Trust reader is set.
func (p *ProvenanceChecker) DeclarationSigners(ctx context.Context, repo string) *fleet.DeclarationSignerPolicy {
	t := p.installation(ctx)
	p.mu.Lock()
	read := p.ownerPolicy
	p.mu.Unlock()
	if t.declare == nil || t.declare.Unread != "" || read == nil || t.in.Owners != nil {
		return t.declare
	}
	in := t.in
	in.Owners, in.OwnersFrom = read(ctx, contract.TrimOCIScheme(repo))
	return in.Declarers()
}

// installation is what the installation trusts, read with Trust and
// remembered for provenanceTTL, or for provenanceFailTTL when a part of it
// could not be read.
func (p *ProvenanceChecker) installation(ctx context.Context) *installTrust {
	if p.Trust == nil {
		return &installTrust{inferred: true}
	}
	p.mu.Lock()
	t := p.trust
	p.mu.Unlock()
	if t != nil && p.now().Before(t.until) {
		return t
	}
	t = p.readInstallation(ctx)
	t.until = p.now().Add(ttlFor(!t.failed))
	p.mu.Lock()
	p.trust = t
	p.mu.Unlock()
	return t
}

// readInstallation reads the installation's trust as the promoter judges
// with it: a configured policy's rules when its tag's digest verifies with
// the policy signers, nothing but pins when it does not, else the rule
// derived from the configured registry.
func (p *ProvenanceChecker) readInstallation(ctx context.Context) *installTrust {
	in, err := p.Trust(ctx)
	if errors.Is(err, ErrNoInstallationTrust) {
		return &installTrust{inferred: true, operator: in.Config.InferredSigner}
	}
	if err != nil {
		return &installTrust{inferred: true, failed: true, operator: in.Config.InferredSigner,
			note:    "the installation's publisher trust config could not be read (" + err.Error() + "), so the rule was inferred from where the revision lives",
			declare: &fleet.DeclarationSignerPolicy{Unread: err.Error()}}
	}
	cfg := in.Config
	t := &installTrust{pins: in.Pins, source: delivery.PublisherSourceRule, unguarded: in.Unguarded, failed: in.Unguarded != "", operator: cfg.InferredSigner,
		declare: in.Declarers(), in: in}
	if cfg.Policy != "" {
		pol, err := verifiedPolicy(ctx, p.reg, cfg, "")
		if in.PolicyDigest != "" && (err != nil || rfcTime(in.PolicyAt).After(rfcTime(pol.At))) {
			// The promoter keeps the newest policy it verified: a tag moved
			// back, or one that no longer verifies, never replaces it.
			if kept, kerr := verifiedPolicy(ctx, p.reg, cfg, in.PolicyDigest); kerr == nil {
				pol, err = kept, nil
			}
		}
		if err != nil {
			t.failed, t.note = true, "the delivery policy "+cfg.Policy+" could not be verified ("+err.Error()+"), so only pinned signers are accepted"
			return t
		}
		t.rules, t.classes, t.source = pol.Publishers, pol.Signers, delivery.PublisherSourcePolicy
		return t
	}
	rule, why := cfg.Rule()
	if why != "" {
		t.note = why
		return t
	}
	t.rules, t.expect = []delivery.PublisherRule{rule}, rule
	return t
}

// policyReader reads a delivery policy from a registry.
type policyReader interface {
	Head(ctx context.Context, ref string) (*publish.Remote, error)
	Layer(ctx context.Context, repo, digest string) ([]byte, map[string]string, error)
}

// verifiedPolicy reads the delivery policy cfg names, or its digest when one
// is given, from reg and verifies it with cfg's policy signers.
func verifiedPolicy(ctx context.Context, reg policyReader, cfg delivery.PublisherConfig, digest string) (delivery.PublisherPolicy, error) {
	verify, err := delivery.PolicyVerifier([]byte(cfg.PolicySigners), signing.OpenKey)
	if err != nil {
		return delivery.PublisherPolicy{}, err
	}
	ref, err := name.ParseReference(cfg.Policy)
	if err != nil {
		return delivery.PublisherPolicy{}, err
	}
	if digest == "" {
		h, err := reg.Head(ctx, cfg.Policy)
		if err == nil && h == nil {
			err = errors.New("it does not exist")
		}
		if err != nil {
			return delivery.PublisherPolicy{}, err
		}
		digest = h.Digest
	}
	bundle, _, err := reg.Layer(ctx, ref.Context().String(), digest)
	if err != nil {
		return delivery.PublisherPolicy{}, err
	}
	return delivery.OpenPolicy(bundle, verify)
}

// verifiedPlacement is the signed placement policy at the tag placement of
// the repository cfg's delivery policy lives in, verified with cfg's policy
// signers, and its digest. No delivery policy, or none at the tag, is nil
// with no error; one that cannot be read or verified is an error.
func verifiedPlacement(ctx context.Context, reg policyReader, cfg delivery.PublisherConfig) (*delivery.PlacementPolicy, string, error) {
	if cfg.Policy == "" {
		return nil, "", nil
	}
	verify, err := delivery.PolicyVerifier([]byte(cfg.PolicySigners), signing.OpenKey)
	if err != nil {
		return nil, "", err
	}
	ref, err := name.ParseReference(cfg.Policy)
	if err != nil {
		return nil, "", err
	}
	repo := ref.Context().String()
	h, err := reg.Head(ctx, repo+":"+delivery.PlacementPolicyTag)
	if err != nil || h == nil {
		return nil, "", err
	}
	bundle, _, err := reg.Layer(ctx, repo, h.Digest)
	if err != nil {
		return nil, "", err
	}
	pol, err := delivery.OpenPlacementPolicy(bundle, verify)
	if err != nil {
		return nil, "", err
	}
	return &pol, h.Digest, nil
}

// pinsOf is the pins of service, and of the same-named service of a Stage
// that names no domain, with what of them could not be read (cut says only
// part of a listing was read, so a signer no pin read covers is unknown).
func (t *installTrust) pinsOf(ctx context.Context, service delivery.ServiceRef) (out []delivery.IdentityPin, why string, cut bool) {
	if t.pins == nil {
		return nil, "", false
	}
	services := []delivery.ServiceRef{service}
	if service.Domain != "" {
		services = append(services, delivery.ServiceRef{Name: service.Name})
	}
	var notes []string
	for _, s := range services {
		pins, cutNote, dropped, err := t.pins(ctx, s)
		if err != nil {
			return nil, "the pins of " + service.Name + " could not be read (" + err.Error() + "), so no pinned signer is accepted", false
		}
		if cutNote != "" {
			notes, cut = append(notes, cutNote+", so a signer no pin read covers is unknown"), true
		}
		if dropped != "" {
			notes = append(notes, dropped)
		}
		for _, pin := range pins {
			pin.Service = service // an unscoped Stage's pin covers every same-named service
			out = append(out, pin)
		}
	}
	return out, strings.Join(notes, "; "), cut
}

// pinReason is why a signer a pin accepted is verified, naming no person:
// who confirmed it is shown only to those who may list the service's Stages
// (the delivery trust view).
// The pin is found the way the verdict found it, so a reusable workflow's pin
// taken at another commit still names its namespace.
func pinReason(v delivery.PublisherVerdict, service delivery.ServiceRef, pins []delivery.IdentityPin, rules []delivery.PublisherRule) string {
	ns := "unknown"
	if p := delivery.PinFor(service, *v.Identity, pins, rules); p != nil {
		ns = p.Namespace
	}
	return fmt.Sprintf("Signed by %s (%s), an identity a person pinned for %s in namespace %s.", v.Identity.Subject, v.Identity.Issuer, service.Name, ns)
}

// signatureOf maps a publisher verdict onto the fleet's signature statuses:
// only a rule, pin or policy accept is verified; an inferred accept is
// unknown; a signer no rule covers is unverified.
func signatureOf(v delivery.PublisherVerdict, rule delivery.PublisherRule, facts signing.SourceFacts, base fleet.BundleSignature) fleet.BundleSignature {
	sig := signing.BundleSignatureFor(v, facts)
	sig.Bundles = base.Bundles
	switch v.Verdict {
	case delivery.VerdictAccepted:
		if v.Source == delivery.PublisherSourceInferred {
			sig.Reason = capReason(fmt.Sprintf("Signed by %s, a CI workflow the rule %s covers; no installation rule was read, so it is not verified.", sig.Signer, rule.Name))
			return sig
		}
	case delivery.VerdictNewSigner, delivery.VerdictRefused:
		sig.ExpectedSigner, sig.ExpectedIssuer = rule.Subject, rule.Issuer
	case delivery.VerdictUnsigned:
		v.Reason = noSignatureReason(sig.Bundles)
	}
	sig.Reason = capReason(upperFirst(v.Reason))
	return sig
}

// noSignatureReason is why bundles attached bundles hold no signature.
func noSignatureReason(bundles int) string {
	return fmt.Sprintf("%d Sigstore bundles are attached; none of them is a signature.", bundles)
}

// upperFirst starts s with a capital letter, as the dashboard's reasons do.
func upperFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// verifySigner verifies the bundles against one fixed keyless identity and
// issuer, under public-good Sigstore.
func (p *ProvenanceChecker) verifySigner(ctx context.Context, repo, digest string, tm root.TrustedMaterial, sig fleet.BundleSignature, identity, issuer string) fleet.BundleSignature {
	err := publish.VerifyDigest(ctx, p.reg, publish.PolicyVerifier(signing.Policy{Identity: identity, Issuer: issuer, Root: tm, Tlog: needsTLog(tm)}), repo, digest)
	switch {
	case err == nil:
		sig.Status, sig.Source, sig.Signer, sig.Issuer = fleet.SignatureVerified, sourceRelease, identity, issuer
		sig.Reason = capReason(fmt.Sprintf("Signed by %s (issuer %s), the Pacto release signer.", identity, issuer))
	case errors.Is(err, publish.ErrNoSignature):
		sig.Status, sig.Reason = fleet.SignatureUnsigned, noSignatureReason(sig.Bundles)
	case errors.Is(err, publish.ErrSignatureInvalid):
		// Who signed it is not known: the fixed identity is only what was expected.
		sig.Status, sig.ExpectedSigner, sig.ExpectedIssuer = fleet.SignatureUnverified, identity, issuer
		sig.Reason = capReason(fmt.Sprintf("A signature is attached but it does not verify against %s (issuer %s): %v", identity, issuer, err))
	default:
		sig.Reason = capReason("The signature could not be checked: " + err.Error())
	}
	return sig
}

// trustedRoot is the TrustedRoot file's root, else public-good Sigstore's,
// remembered for provenanceTTL, or a failure to fetch it for provenanceFailTTL.
func (p *ProvenanceChecker) trustedRoot() (root.TrustedMaterial, error) {
	p.mu.Lock()
	tm, err, at := p.root, p.rootErr, p.rootAt
	p.mu.Unlock()
	if !at.IsZero() && p.now().Before(at.Add(ttlFor(err == nil))) {
		return tm, err
	}
	switch {
	case p.TrustedRootJSON != "":
		tm, err = root.NewTrustedRootFromJSON([]byte(p.TrustedRootJSON))
	case p.TrustedRoot != "":
		tm, err = declareRoot(p.TrustedRoot)
	default:
		tm, err = publicGoodRoot(signing.PublicTUF)
	}
	p.mu.Lock()
	p.root, p.rootErr, p.rootAt = tm, err, p.now()
	p.mu.Unlock()
	return tm, err
}

// recall returns a clone of the remembered check of ref, or nil.
func (p *ProvenanceChecker) recall(ref string) *fleet.BundleProvenance {
	p.mu.Lock()
	defer p.mu.Unlock()
	e, ok := p.memo[ref]
	if !ok || !p.now().Before(e.until) {
		return nil
	}
	return cloneProvenance(e.p)
}

// remember keeps res for ref and drops expired checks, so the memo holds
// at most the refs checked within the last provenanceTTL.
func (p *ProvenanceChecker) remember(ref string, res *fleet.BundleProvenance) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	for k, e := range p.memo {
		if !now.Before(e.until) {
			delete(p.memo, k)
		}
	}
	p.memo[ref] = provenanceEntry{p: cloneProvenance(res), until: now.Add(ttlFor(res.Signature.Status != fleet.SignatureUnknown))}
}

func ttlFor(ok bool) time.Duration {
	if ok {
		return provenanceTTL
	}
	return provenanceFailTTL
}

// cloneProvenance copies p, its referrer list and their times.
func cloneProvenance(p *fleet.BundleProvenance) *fleet.BundleProvenance {
	c := *p
	c.Signers = slices.Clone(p.Signers)
	c.Referrers = fleet.NewReferrersPreview(p.Referrers.Items)
	c.Referrers.Total, c.Referrers.Truncated = p.Referrers.Total, p.Referrers.Truncated
	return &c
}

// capReason bounds copy that embeds a registry or verifier error.
func capReason(s string) string {
	return textcap.Runes(s, provenanceMaxReason, "…")
}

// needsTLog says whether a signature must carry a transparency log entry:
// with a Rekor configured and a root that names a log, as public-good
// Sigstore's does. A private root that names none (signed through a
// timestamp authority only) could never verify otherwise; the promoter
// applies the same rule.
func needsTLog(tm root.TrustedMaterial) bool {
	return rekorURL != "" && len(tm.RekorLogs()) > 0
}
