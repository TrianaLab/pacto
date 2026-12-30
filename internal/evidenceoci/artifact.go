package evidenceoci

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/opencontainers/go-digest"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/evidenceenvelope"
	"github.com/trianalab/pacto/v5/pkg/evidenceingest"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/ociindex"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/strictjson"
	"github.com/trianalab/pacto/v5/pkg/words"
)

const (
	// ArtifactType is the OCI artifactType every Pacto evidence record carries. It
	// is what distinguishes Pacto's referrers from every other artifact attached to
	// the same contract revision (signatures, SBOMs, attestations).
	ArtifactType = "application/vnd.pacto.evidence.record.v1+json"

	// PayloadMediaType is the single payload layer's media type. It matches
	// [ArtifactType] so the layer is self-describing when fetched on its own.
	PayloadMediaType = ArtifactType

	// RecordSchemaVersion is the payload schema. It is checked before the record is
	// read, so a future version is a recognised incompatibility rather than a field
	// silently missing.
	RecordSchemaVersion = "pacto.dev/evidence-record/v1"

	// acceptedClusterAnnotation is the manifest annotation naming the cluster
	// whose server accepted the record. It sits outside the strictly decoded
	// payload, so a reader that predates it ignores it.
	acceptedClusterAnnotation = "dev.pacto.evidence.accepted-cluster"
	// ActionAccepted is the io.pacto.action of an accepted evidence record.
	ActionAccepted = "evidenceAccepted"

	// maxPayloadBytes bounds one evidence payload: the signed envelope cap plus room
	// for the findings the server evaluated from it. A larger blob is malformed, and
	// is rejected from the manifest descriptor before any byte is fetched.
	maxPayloadBytes = 8 << 20

	// manifestSchemaVersion is the only OCI image-manifest schema version Pacto
	// writes and the only one it reads, shared with the writer.
	manifestSchemaVersion = ocireferrer.ManifestSchemaVersion
)

// ErrInvalidArtifact reports an evidence artifact that is not exactly one
// schema-valid Pacto record bound to the expected contract subject. On the read
// path it makes the containing subject partial; on the write path it fails closed.
var ErrInvalidArtifact = errors.New("evidence oci: invalid evidence artifact")

// canonicalConfigJSON is the serialized canonical OCI empty-JSON descriptor. It
// is taken from image-spec rather than spelled out, so the writer and the reader
// cannot drift apart, and it is compared whole: one comparison covers every
// field, including the inline data and any field a future image-spec adds.
var canonicalConfigJSON = descriptorJSON(ocispec.DescriptorEmptyJSON)

// descriptorJSON renders a descriptor for comparison and for error messages. Go
// marshals struct fields in declaration order and map keys in sorted order, so
// two descriptors are equal exactly when these bytes are.
func descriptorJSON(d ocispec.Descriptor) []byte {
	out, _ := json.Marshal(d) // strings, ints and byte slices; marshalling cannot fail
	return out
}

// Artifact is one publishable evidence record: the payload blob, the empty
// config blob every OCI image manifest requires, and the manifest binding them
// to the contract subject. Every field is a deterministic function of the record
// and the subject, so republishing an accepted record yields the same digest
// instead of a second copy.
type Artifact = ocireferrer.Artifact

// payloadDoc is the wire shape of the payload layer.
type payloadDoc struct {
	SchemaVersion string                `json:"schemaVersion"`
	Record        evidenceingest.Record `json:"record"`
}

// BuildArtifact renders an accepted record as an OCI 1.1 referrer of subj.
// subjectDesc is the descriptor the registry resolved for the contract revision;
// it must address subj's digest, because that descriptor is the only thing that
// decides what the evidence is evidence OF.
func BuildArtifact(rec evidenceingest.Record, subj Subject, subjectDesc ocispec.Descriptor, owners ociindex.Owners) (Artifact, error) {
	if err := validateRecord(rec, subj); err != nil {
		return Artifact{}, err
	}
	if subjectDesc.Digest.String() != subj.Digest {
		return Artifact{}, fmt.Errorf("%w: subject descriptor %s is not the configured revision %s",
			ErrInvalidArtifact, subjectDesc.Digest, subj.Digest)
	}
	payload, _ := json.Marshal(payloadDoc{SchemaVersion: RecordSchemaVersion, Record: rec}) // plain structs; marshalling cannot fail
	if len(payload) > maxPayloadBytes {
		return Artifact{}, fmt.Errorf("%w: payload is %s, over the %d byte limit",
			ErrInvalidArtifact, words.Count(len(payload), "byte", "bytes"), maxPayloadBytes)
	}

	// The registry index's shared keys (pkg/ociindex), so the audit log lists
	// an accepted record, usage and cost figures included, like any other
	// and the index folds it past its window by its time. Each is a value of
	// rec, so the digest stays a function of the record, and the owner the
	// subject's contract declares for its service, a function of the
	// immutable subject.
	annotations := ociindex.Record(owners, map[string]string{
		ociindex.AnnAction:        ActionAccepted,
		ociindex.AnnActor:         rec.Envelope.Producer.ID,
		ociindex.AnnObject:        rec.Service,
		ociindex.AnnCreated:       rec.AcceptedAt.UTC().Format(time.RFC3339),
		acceptedClusterAnnotation: rec.Cluster,
	})
	return ocireferrer.Build(ArtifactType, PayloadMediaType, payload, &subjectDesc, annotations), nil
}

// acceptedCluster reads the accepting cluster from a validated manifest, ""
// when it carries none or one that cannot name a cluster.
func acceptedCluster(manifest []byte) string {
	var m ocispec.Manifest
	_ = json.Unmarshal(manifest, &m) // ValidateManifest already decoded it strictly
	if id := m.Annotations[acceptedClusterAnnotation]; fleet.ValidClusterID(id) {
		return id
	}
	return ""
}

// ValidateManifest checks a fetched manifest is a well-formed Pacto evidence
// artifact for subj and returns the descriptor of its payload layer. It runs
// before the payload is fetched, so a malformed artifact is rejected without
// trusting the blob it points at.
//
// subjectDesc is the descriptor the registry already resolved for the contract
// revision — the same one the referrers listing was made against. It is passed in
// rather than resolved again here: the read path holds it already, and a second
// resolve would both cost a round trip and open a window in which the manifest is
// checked against a different answer than the one the scan is enumerating.
func ValidateManifest(data []byte, subj Subject, subjectDesc ocispec.Descriptor) (ocispec.Descriptor, error) {
	var m ocispec.Manifest
	if err := strictjson.Unmarshal(data, &m); err != nil {
		return ocispec.Descriptor{}, fmt.Errorf("%w: manifest: %w", ErrInvalidArtifact, err)
	}
	switch {
	// A manifest that does not declare OCI schema version 2 is a different
	// document (or none at all): its absence decodes to zero, so one comparison
	// covers both a Docker v1 manifest and a manifest with no version field.
	case m.SchemaVersion != manifestSchemaVersion:
		return ocispec.Descriptor{}, fmt.Errorf("%w: manifest schema version %d, want %d",
			ErrInvalidArtifact, m.SchemaVersion, manifestSchemaVersion)
	case m.MediaType != ocispec.MediaTypeImageManifest:
		return ocispec.Descriptor{}, fmt.Errorf("%w: manifest media type %q, want %q",
			ErrInvalidArtifact, m.MediaType, ocispec.MediaTypeImageManifest)
	// The config must be the canonical OCI empty JSON descriptor, whole: not three
	// of its fields, but every one of them, including the inline copy of its own
	// two bytes. Three matching fields still admit a descriptor that contradicts
	// itself — canonical media type, digest and size over other `data` — and admit
	// optional fields nothing here interprets, which would let a manifest assert
	// something Pacto neither reads nor means.
	case !bytes.Equal(descriptorJSON(m.Config), canonicalConfigJSON):
		return ocispec.Descriptor{}, fmt.Errorf("%w: config %s is not the canonical empty-JSON descriptor %s",
			ErrInvalidArtifact, descriptorJSON(m.Config), canonicalConfigJSON)
	case m.ArtifactType != ArtifactType:
		return ocispec.Descriptor{}, fmt.Errorf("%w: artifact type %q, want %q",
			ErrInvalidArtifact, m.ArtifactType, ArtifactType)
	case len(m.Layers) != 1:
		return ocispec.Descriptor{}, fmt.Errorf("%w: %s, want exactly 1", ErrInvalidArtifact, words.Count(len(m.Layers), "layer", "layers"))
	case m.Layers[0].MediaType != PayloadMediaType:
		return ocispec.Descriptor{}, fmt.Errorf("%w: layer media type %q, want %q",
			ErrInvalidArtifact, m.Layers[0].MediaType, PayloadMediaType)
	case m.Layers[0].Size < 0 || m.Layers[0].Size > maxPayloadBytes:
		return ocispec.Descriptor{}, fmt.Errorf("%w: layer is %s, outside the 0..%d byte range",
			ErrInvalidArtifact, words.Count(m.Layers[0].Size, "byte", "bytes"), maxPayloadBytes)
	case m.Subject == nil:
		return ocispec.Descriptor{}, fmt.Errorf("%w: manifest has no subject", ErrInvalidArtifact)
	}
	if err := validateSubjectBinding(*m.Subject, subj, subjectDesc); err != nil {
		return ocispec.Descriptor{}, err
	}
	return m.Layers[0], nil
}

// validateSubjectBinding checks what the artifact says it is evidence OF: the
// contract revision the operator configured, and the descriptor the registry
// actually resolved for it.
//
// Both comparisons are kept. The configured digest is the authorization question
// — is this revision one this store may hold evidence for at all — and it is
// answered against Subject, not against a descriptor a caller supplied. The
// resolved descriptor is the identity question: a manifest that keeps the right
// digest but restates the media type or the size contradicts the very descriptor
// this scan is enumerating against, so it is not describing the revision it
// claims to. Annotations and the other optional fields are deliberately NOT
// compared: OCI permits them on a subject, nothing here reads them, and requiring
// equality would reject harmless metadata another tool legitimately adds.
func validateSubjectBinding(sub ocispec.Descriptor, subj Subject, resolved ocispec.Descriptor) error {
	switch {
	case sub.Digest.String() != subj.Digest:
		return fmt.Errorf("%w: subject %s is not the configured revision %s",
			ErrInvalidArtifact, sub.Digest, subj.Digest)
	case sub.MediaType != resolved.MediaType || sub.Digest != resolved.Digest || sub.Size != resolved.Size:
		return fmt.Errorf("%w: subject %s %s (%s) is not the resolved revision %s %s (%s)",
			ErrInvalidArtifact, sub.MediaType, sub.Digest, words.Count(sub.Size, "byte", "bytes"),
			resolved.MediaType, resolved.Digest, words.Count(resolved.Size, "byte", "bytes"))
	case !inlineDataAgrees(sub):
		return fmt.Errorf("%w: subject carries %s of inline data that are not the %s of %s",
			ErrInvalidArtifact, words.Count(len(sub.Data), "byte", "bytes"), words.Count(sub.Size, "byte", "bytes"), sub.Digest)
	}
	return nil
}

// DecodePayload strictly decodes one evidence payload and checks the record it
// carries is bound to subj. Unknown fields, trailing JSON, an unknown schema
// version, an oversized blob, a missing identity and any disagreement with the
// immutable contract ref are all malformed.
func DecodePayload(data []byte, subj Subject) (evidenceingest.Record, error) {
	if len(data) > maxPayloadBytes {
		return evidenceingest.Record{}, fmt.Errorf("%w: payload is %s, over the %d byte limit",
			ErrInvalidArtifact, words.Count(len(data), "byte", "bytes"), maxPayloadBytes)
	}
	var doc payloadDoc
	if err := strictjson.Unmarshal(data, &doc); err != nil {
		return evidenceingest.Record{}, fmt.Errorf("%w: payload: %w", ErrInvalidArtifact, err)
	}
	if doc.SchemaVersion != RecordSchemaVersion {
		return evidenceingest.Record{}, fmt.Errorf("%w: payload schema %q, want %q",
			ErrInvalidArtifact, doc.SchemaVersion, RecordSchemaVersion)
	}
	if err := validateRecord(doc.Record, subj); err != nil {
		return evidenceingest.Record{}, err
	}
	return doc.Record, nil
}

// validateRecord enforces what the STORE adds to an accepted record: a service
// and an acceptance instant, and three spellings of the contract revision — the
// signed ContractRef and the resolved domain and digest — that all agree with the
// OCI subject the record is attached to. Everything the envelope itself must
// satisfy is left to [validateEnvelope], which reuses the ingestion boundary's own
// validators rather than restating them here.
func validateRecord(rec evidenceingest.Record, subj Subject) error {
	switch {
	case rec.Service == "":
		return fmt.Errorf("%w: record has no service", ErrInvalidArtifact)
	case rec.AcceptedAt.IsZero():
		return fmt.Errorf("%w: record has no acceptance instant", ErrInvalidArtifact)
	case rec.Envelope.EvidenceSet.ContractRef != subj.Ref():
		return fmt.Errorf("%w: contract ref %q is not the subject %q",
			ErrInvalidArtifact, rec.Envelope.EvidenceSet.ContractRef, subj.Ref())
	case rec.Digest != subj.Digest:
		return fmt.Errorf("%w: record digest %q is not the subject digest %q",
			ErrInvalidArtifact, rec.Digest, subj.Digest)
	case rec.Domain != subj.Domain():
		return fmt.Errorf("%w: record domain %q is not the subject domain %q",
			ErrInvalidArtifact, rec.Domain, subj.Domain())
	}
	return validateEnvelope(rec.Envelope)
}

// validateEnvelope re-runs the canonical envelope rules on a stored record. The
// version, kind, identity and bounds an envelope must satisfy belong to the
// ingestion boundary, and a registry read must not have a second, weaker copy of
// them: the embedded envelope is serialized deterministically and handed to the
// same [evidenceenvelope.Decode] the producer's own bytes went through.
//
// Signatures are deliberately NOT reverified. They are verified once, at
// ingestion, and write authorization on the contract repository is the trust
// boundary for what the registry holds; reverifying on every read would put the
// trust store on the read path and would retroactively invalidate every record
// signed by a since-rotated key. What a record may claim is still judged on
// read: the store keeps only the records the trust store admits now
// (Store.WithAdmit, evidenceingest.Admitted), so a writer to one repository
// cannot stand in for a producer scoped to another (sec-c p12 F25).
func validateEnvelope(env evidenceenvelope.Envelope) error {
	// The evidence set first. Once it is structurally valid every observation
	// marshals, which is what makes the encoding below unable to fail.
	if errs := evidence.ValidateEvidenceSet(env.EvidenceSet); len(errs) > 0 {
		return fmt.Errorf("%w: evidence set: %w", ErrInvalidArtifact, errors.Join(errs...))
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	// No HTML escaping: expanding one '<' into six bytes would push an envelope
	// that is legitimately just under MaxEnvelopeBytes over the limit.
	enc.SetEscapeHTML(false)
	_ = enc.Encode(env) // the evidence set is valid, so every observation marshals
	if _, err := evidenceenvelope.Decode(bytes.TrimRight(buf.Bytes(), "\n")); err != nil {
		return fmt.Errorf("%w: envelope: %w", ErrInvalidArtifact, err)
	}
	return nil
}

// inlineDataAgrees reports whether a descriptor's optional inline copy of its own
// content is in fact the content it addresses. image-spec 1.1.1 requires a
// consumer that accepts `data` to verify it against the digest and size, so a
// descriptor carrying other bytes is contradicting itself and is rejected —
// whether or not this reader is the one that would have gone on to read them.
// A descriptor with no inline data promises nothing and agrees vacuously.
//
// The digest is recomputed with sha256 because that is the only algorithm a Pacto
// subject may use; anything else has already been refused by [ParseSubject].
func inlineDataAgrees(d ocispec.Descriptor) bool {
	if d.Data == nil {
		return true
	}
	return int64(len(d.Data)) == d.Size && digest.FromBytes(d.Data) == d.Digest
}
