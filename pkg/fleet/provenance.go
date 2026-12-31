package fleet

import (
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// Signature statuses of a revision's bundle digest. Only a signature that was
// read and failed verification is unverified; anything Pacto could not read or
// check is unknown, never unsigned.
const (
	SignatureVerified   = "verified"
	SignatureUnverified = "unverified"
	SignatureUnsigned   = "unsigned"
	SignatureUnknown    = "unknown"
	// SignatureNotChecked is a golden path list entry whose newest revision no
	// source that read it checks signatures, the bucket SignatureTally counts as
	// NotChecked.
	SignatureNotChecked = "not-checked"
)

// SignatureSourceOperator is the source of a signature only this
// installation's operator made: it signs the inferred contracts it publishes,
// so the status is unverified and it never makes a publisher.
const SignatureSourceOperator = "operator"

// BundleSignature is the outcome of checking the Sigstore bundles attached to a
// revision's bundle digest.
type BundleSignature struct {
	Status string `json:"status" enum:"verified,unverified,unsigned,unknown"`
	// Source is what judged the signer: an installation rule, a person's pin,
	// the signed policy, a rule inferred from where the artifact lives (never
	// verified), the Pacto release signer, nothing, or this installation's
	// operator, which signs only inferred contracts (never verified).
	Source string `json:"source,omitempty" enum:"rule,pin,policy,inferred,release,none,operator"`
	// Signer and Issuer are who signed, read from the verified certificate.
	Signer string `json:"signer,omitempty"`
	Issuer string `json:"issuer,omitempty"`
	// SignerRepository, SignerRef and SignerCommit are the source repository,
	// ref and commit an accepted, verified CI certificate was issued for;
	// empty otherwise.
	SignerRepository string `json:"signerRepository,omitempty" doc:"The source repository an accepted, verified CI signer's certificate attests"`
	SignerRef        string `json:"signerRef,omitempty" doc:"The ref an accepted, verified CI signer's certificate attests"`
	SignerCommit     string `json:"signerCommit,omitempty" doc:"The commit an accepted, verified CI signer's certificate was issued for"`
	// SignerRepositoryID and SignerRepositoryOwnerID are the immutable ids
	// of that source repository and of its owner the certificate attests
	// (SourceRepositoryIdentifier, SourceRepositoryOwnerIdentifier): a CI
	// publish's team scope rests on them, never on a name a member may
	// choose. Not served.
	SignerRepositoryID      string `json:"-"`
	SignerRepositoryOwnerID string `json:"-"`
	// SignerWorkflow and SignerTrigger are the workflow that signed (the
	// certificate's Build Signer URI: GitHub's job_workflow_ref, a
	// reusable workflow's own when one signed) and the event that ran it
	// (Build Trigger: push, workflow_dispatch, pull_request_target): a CI
	// publish's team scope binds both. Not served.
	SignerWorkflow string `json:"-"`
	SignerTrigger  string `json:"-"`
	// ExpectedSigner and ExpectedIssuer are the rule or pin the signature was
	// judged against when Status is unverified.
	ExpectedSigner string `json:"expectedSigner,omitempty"`
	ExpectedIssuer string `json:"expectedIssuer,omitempty"`
	// Bundles is how many Sigstore bundle referrers are attached to the digest.
	Bundles int    `json:"bundles"`
	Reason  string `json:"reason,omitempty"`
	// Invalid says a signature is attached and none verifies: the status reads
	// unknown, and the Audit log tells it apart as invalid. Not served.
	Invalid bool `json:"-"`
}

// OCIReferrer is one artifact the registry lists as a referrer of the digest.
type OCIReferrer struct {
	ArtifactType string `json:"artifactType"`
	Digest       string `json:"digest"`
	// Created is the org.opencontainers.image.created annotation; usually absent.
	Created *time.Time `json:"created,omitempty"`
}

// ReferrersPreview is a bounded preview of a digest's referrers.
type ReferrersPreview struct {
	Total     int           `json:"total"`
	Count     int           `json:"count"`
	Truncated bool          `json:"truncated"`
	Items     []OCIReferrer `json:"items"`
}

// BundleProvenance is what a registry source found attached to a revision's
// bundle digest. Nil on a revision means no source that read it checks signatures.
type BundleProvenance struct {
	Signature BundleSignature  `json:"signature"`
	Referrers ReferrersPreview `json:"referrers"`
	// ReferrersUnavailable is why the referrers could not be listed, or "".
	ReferrersUnavailable string    `json:"referrersUnavailable,omitempty"`
	Source               string    `json:"source"`
	CheckedAt            time.Time `json:"checkedAt"`
	// Signers is every keyless identity whose signature of the digest
	// verified, whoever it names, sorted, at most MaxProvenanceSigners, a
	// declaration's signer always kept (boundSigners): read
	// in the same check as Signature, which judges them against a publisher
	// rule. A declaration's signer is matched against it.
	Signers []VerifiedSigner `json:"signers,omitempty" doc:"Every keyless identity whose signature of the digest verified, at most 5, sorted, a declaration's signer always kept"`
	// OwnerRight is the owner rule's verdict on the owner this revision sets
	// over its service's effective owner: present on a declaration and on a
	// bundle signed by anyone but an accepted CI identity that changes the
	// owner, nil when no check ran.
	OwnerRight *OwnerRightCheck `json:"ownerRight,omitempty" doc:"The owner rule's verdict on the owner this revision sets; absent when no check ran"`
	// Import is the newest accepted import record attached to the digest:
	// the bundle is a building block this installation imported from
	// another one. Nil when none is attached or it could not be read.
	Import *BlockImport `json:"import,omitempty" doc:"The newest accepted import record attached to the digest; absent when the bundle was not imported or the record could not be read"`
	// Conformance is what the source read of the conformance proofs
	// attached to an adapter's digest, judged under the caller's trust;
	// nil when it read none (any bundle that is no adapter).
	Conformance *adapterkit.Proofs `json:"conformance,omitempty"`
	// Acceptances are the signed acceptance records attached to the digest,
	// as the registry source read and judged them; nil when no source read
	// them, so nil is unknown, never none.
	Acceptances *RevisionAcceptances `json:"acceptances,omitempty" doc:"The signed acceptance records attached to this revision's bundle, judged; absent when no source read them"`
}

// RevisionAcceptances are the acceptance records attached to one bundle:
// the ranges and the breaks its service's owner accepted. Unavailable says
// why they could not all be read, so the lists may be short.
type RevisionAcceptances struct {
	Ranges      []RevisionAcceptance `json:"ranges" doc:"Records accepting proposed dependency fields"`
	Breaks      []RevisionAcceptance `json:"breaks" doc:"Records accepting a break a provider announced"`
	Unavailable string               `json:"unavailable,omitempty" doc:"Why the records could not all be read; the lists may be incomplete"`
	// HiddenBreaks counts the breaks of providers hidden from this view.
	HiddenBreaks int `json:"hiddenBreaks" doc:"Accepted breaks of providers hidden by your permissions"`
}

// RevisionAcceptance is one judged acceptance record. State is how it was
// judged: only counted accepts.
type RevisionAcceptance struct {
	Record   string     `json:"record" doc:"Where the record is: <repository>@sha256:<hex>"`
	State    string     `json:"state" enum:"counted,routed,proposal,expired,ignored" doc:"How the record was judged; only counted accepts"`
	Reason   string     `json:"reason,omitempty" doc:"Why the record does not count, or the route to the owner who may accept"`
	Signer   string     `json:"signer,omitempty" doc:"Who signed the record: the certificate's subject"`
	SignedAt *time.Time `json:"signedAt,omitempty" doc:"When a timestamp authority or the transparency log saw the record signed"`
	// Fields are the accepted dependency fields of a ranges record.
	Fields []string `json:"fields,omitempty" doc:"The dependency fields a ranges record accepts"`
	// Provider and Version name the break of a break record.
	Provider ServiceKey `json:"provider,omitempty" doc:"The provider whose break a break record accepts"`
	Version  string     `json:"version,omitempty" doc:"The provider version the accepted break ships in"`
}

func cloneAcceptances(a *RevisionAcceptances) *RevisionAcceptances {
	if a == nil {
		return nil
	}
	c := *a
	c.Ranges, c.Breaks = cloneAcceptanceList(a.Ranges), cloneAcceptanceList(a.Breaks)
	return &c
}

func cloneAcceptanceList(in []RevisionAcceptance) []RevisionAcceptance {
	out := slices.Clone(in)
	for i := range out {
		out[i].SignedAt, out[i].Fields = copyTime(out[i].SignedAt), slices.Clone(out[i].Fields)
	}
	return out
}

// BlockImport is where an imported building block came from and the two
// suite verdicts its import record names: the publisher's, shown and never
// used, and the one this installation reached when it imported the block.
type BlockImport struct {
	// Catalog is the catalog the block was imported from, empty when it
	// was imported by its ref; Source is the publisher's repository and the
	// digest the copy keeps.
	Catalog          string    `json:"catalog,omitempty" doc:"The catalog the block was imported from; empty when it was imported by its ref"`
	Source           string    `json:"source" doc:"The publisher's repository and the digest the copy keeps"`
	PublisherVerdict string    `json:"publisherVerdict" enum:"passed,failed,incomplete,none,unknown" doc:"The publisher's signed suite verdict, shown beside the local one and never used for it"`
	LocalVerdict     string    `json:"localVerdict" enum:"passed,failed,incomplete,unknown" doc:"The suite verdict this installation reached when it imported the block"`
	AsOf             time.Time `json:"asOf" doc:"When the import was accepted, with the local verdict it names"`
}

// From is where b came from: its catalog, else its source ref.
func (b *BlockImport) From() string {
	if b.Catalog != "" {
		return b.Catalog
	}
	return b.Source
}

// OwnerRightCheck is the owner rule's verdict on a published revision's
// owner change, the fleet's copy of delivery.OwnerRight.
type OwnerRightCheck struct {
	Allowed bool         `json:"allowed"`
	Code    refusal.Code `json:"code,omitempty" enum:"OWNER_SIGNER_NOT_PERSON,OWNER_SIGNER_NOT_ALLOWED,OWNER_POLICY_UNVERIFIED,OWNER_SIGNER_UNVERIFIED" doc:"Why the signer may not set the owner; empty when allowed"`
	Message string       `json:"message,omitempty"`
}

// MaxProvenanceSigners bounds BundleProvenance.Signers.
const MaxProvenanceSigners = 5

// VerifiedSigner is one keyless identity whose signature verified, and its
// signer class (human, agent or ci).
type VerifiedSigner struct {
	Subject string `json:"subject"`
	Issuer  string `json:"issuer"`
	Class   string `json:"class" enum:"human,agent,ci"`
}

// SignatureTally buckets the in-use revisions of a service by signature status.
// NotChecked counts revisions no source that read them checks signatures.
type SignatureTally struct {
	Verified   int `json:"verified"`
	Unverified int `json:"unverified"`
	Unsigned   int `json:"unsigned"`
	Unknown    int `json:"unknown"`
	NotChecked int `json:"notChecked"`
}

// add buckets one revision's provenance. An unrecognised status counts as
// unknown so it is never read as a positive answer.
func (t *SignatureTally) add(p *BundleProvenance) {
	if p == nil {
		t.NotChecked++
		return
	}
	switch p.Signature.Status {
	case SignatureVerified:
		t.Verified++
	case SignatureUnverified:
		t.Unverified++
	case SignatureUnsigned:
		t.Unsigned++
	default:
		t.Unknown++
	}
}

// RevisionSignature is one in-use revision's check, without its referrer list
// (the revision page has it), so the service list stays bounded.
type RevisionSignature struct {
	Revision  EntityRef        `json:"revision"`
	Checked   bool             `json:"checked"`
	Signature *BundleSignature `json:"signature,omitempty"`
	// Referrers is Referrers.Total of the revision's provenance, a count that
	// means nothing when ReferrersUnavailable says why they could not be listed.
	Referrers            int        `json:"referrers"`
	ReferrersUnavailable string     `json:"referrersUnavailable,omitempty"`
	Source               string     `json:"source,omitempty"`
	CheckedAt            *time.Time `json:"checkedAt,omitempty"`
}

// RevisionSignaturesPreview is a bounded preview of per-revision signatures.
type RevisionSignaturesPreview struct {
	Total     int                 `json:"total"`
	Count     int                 `json:"count"`
	Truncated bool                `json:"truncated"`
	Items     []RevisionSignature `json:"items"`
}

// NewReferrersPreview sorts referrers by digest, bounds them at
// MaxDetailPreview and caps registry strings.
func NewReferrersPreview(items []OCIReferrer) ReferrersPreview {
	sorted := append([]OCIReferrer{}, items...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Digest < sorted[j].Digest })
	src, total, trunc := boundSlice(sorted, MaxDetailPreview)
	for i := range src {
		src[i] = OCIReferrer{
			ArtifactType: capLen(src[i].ArtifactType, maxRuntimeValueLen),
			Digest:       capLen(src[i].Digest, maxRuntimeValueLen),
			Created:      copyTime(src[i].Created),
		}
	}
	return ReferrersPreview{Total: total, Count: len(src), Truncated: trunc, Items: src}
}

// cloneProvenance deep-copies p so the snapshot never aliases source memory.
func cloneProvenance(p *BundleProvenance) *BundleProvenance {
	if p == nil {
		return nil
	}
	c := *p
	c.Signers = slices.Clone(p.Signers)
	c.Acceptances = cloneAcceptances(p.Acceptances)
	if p.OwnerRight != nil {
		o := *p.OwnerRight
		c.OwnerRight = &o
	}
	c.Referrers.Items = make([]OCIReferrer, len(p.Referrers.Items))
	for i, r := range p.Referrers.Items {
		r.Created = copyTime(r.Created)
		c.Referrers.Items[i] = r
	}
	return &c
}

// mergeProvenance folds a second contribution's provenance into existing. A
// source that checked wins over one that did not; two that both checked keep
// the one whose Source sorts first, so the snapshot is order-independent. A
// revision any registry source contributed is registry-backed.
func mergeProvenance(existing, add *ContractRevision) {
	existing.registryBacked = existing.registryBacked || add.registryBacked
	if add.Provenance == nil {
		return
	}
	if existing.Provenance == nil || add.Provenance.Source < existing.Provenance.Source {
		existing.Provenance = cloneProvenance(add.Provenance)
	}
}

// revisionSignatures lists the signature check of each revision, newest first.
// revs may be clones: Provenance is exported and survives them.
func revisionSignatures(revs []*ContractRevision) RevisionSignaturesPreview {
	ordered := append([]*ContractRevision{}, revs...)
	sort.Slice(ordered, func(i, j int) bool { return LessRevisionChrono(ordered[j], ordered[i]) })
	src, total, trunc := boundSlice(ordered, MaxDetailPreview)
	items := make([]RevisionSignature, len(src))
	for i, r := range src {
		items[i] = RevisionSignature{Revision: revisionEntityRef(r)}
		if p := r.Provenance; p != nil {
			sig := p.Signature
			checked := p.CheckedAt
			items[i].Checked, items[i].Signature, items[i].Referrers, items[i].Source, items[i].CheckedAt = true, &sig, p.Referrers.Total, p.Source, &checked
			items[i].ReferrersUnavailable = p.ReferrersUnavailable
		}
	}
	return RevisionSignaturesPreview{Total: total, Count: len(items), Truncated: trunc, Items: items}
}

// PublisherSignatureInvalid is the publisher label of a signature Pacto
// checked and could not verify, with no signer read.
const PublisherSignatureInvalid = "signature invalid"

// publisherNotChecked is the publisher label when no signer was read.
const publisherNotChecked = "not checked"

// githubSignerPrefix starts the keyless identity a GitHub Actions workflow
// signs with: https://github.com/<owner>/<repo>/.github/workflows/...
const githubSignerPrefix = "https://github.com/"

// StarterCatalog is the name of the catalog pack Pacto's release publishes
// (ghcr.io/trianalab/pacto/starter-catalog), and PublisherStarterCatalog
// the publisher a revision copied from it reads as.
const (
	StarterCatalog          = "starter-catalog"
	PublisherStarterCatalog = "Pacto starter catalog"
)

// revisionPublisher is rev's publisher label: PublisherStarterCatalog for a
// copy of the starter catalog, else its signer's [PublisherLabel].
// ponytail: the copy's import record is shown, never judged (fleetImport); a
// planted record renames the publisher shown and accepts nothing.
func revisionPublisher(rev *ContractRevision, sig BundleSignature) string {
	if p := rev.Provenance; p != nil && p.Import != nil && p.Import.Catalog == StarterCatalog {
		return PublisherStarterCatalog
	}
	return PublisherLabel(sig)
}

// PublisherLabel is who signed, in one short label: the lowercased GitHub
// owner of a workflow identity, an email or any other identity as it is,
// key:<first 12 hex> for a public key a verified signature names, unsigned,
// signature invalid for a signature checked that names no signer it
// verifies, or not checked when no signer was read. A key hint no signature
// verified is the bundle's own unverified claim, which anyone can write, so
// it reads "claims key:<first 12 hex>, not verified" on every surface. It
// names the signer whatever the status: whether an installation accepts it
// is the signature's status, never the label, and no rule, pin, policy or
// gate matches a label.
func PublisherLabel(sig BundleSignature) string {
	s := sig.Signer
	switch {
	case sig.Status == SignatureUnsigned:
		return SignatureUnsigned
	case s == "" && sig.Status == SignatureUnverified:
		return PublisherSignatureInvalid
	case s == "":
		return publisherNotChecked
	case strings.HasPrefix(s, githubSignerPrefix):
		owner, _, _ := strings.Cut(strings.TrimPrefix(s, githubSignerPrefix), "/")
		return strings.ToLower(owner)
	case isKeyHint(s) && sig.Status != SignatureVerified:
		return "claims key:" + s[:12] + ", not verified"
	case isKeyHint(s):
		return "key:" + s[:12]
	}
	return s
}

// isKeyHint reports whether s is a public key's hint: the 64 hex digits of
// its SHA-256 fingerprint (signing.Hint).
func isKeyHint(s string) bool {
	return len(s) == 64 && strings.Trim(s, "0123456789abcdef") == ""
}
