package delivery

import (
	"context"
	"encoding/json"
	"strings"
)

// Approval and intent records: in-toto statements on a Stage's record
// stream beside its operation records. An approval record is one decision on
// one operation; an intent record is what an admitted operation asks, so a
// reader with no cluster credentials sees it before it concludes.
const (
	PredicateApproval = "delivery.pacto.trianalab.io/approval/v1"
	PredicateIntent   = "delivery.pacto.trianalab.io/operation-intent/v1"
)

// Who signed an approval record, and how the person it names was verified.
const (
	// SignerPerson: the person's own client signed it keyless.
	SignerPerson = "person"
	// SignerRecorder: the recorder signed it on the person's behalf.
	SignerRecorder = "recorder"
	// VerifiedByAdmission: the admission policy bound the person to the
	// Approval the recorder signed for.
	VerifiedByAdmission = "admission"
)

// ApprovalSigner is who signed an approval record.
type ApprovalSigner struct {
	// Kind is person or recorder.
	Kind string `json:"kind"`
	// OnBehalfOf is the person a recorder-signed record speaks for.
	// +optional
	OnBehalfOf *ApprovalBehalf `json:"onBehalfOf,omitempty"`
}

// ApprovalBehalf is the person a recorder signed for, and who verified them.
type ApprovalBehalf struct {
	User     string `json:"user"`
	Verified string `json:"verified"`
}

// ApprovalStatement is an in-toto Statement v1 carrying an approval record.
type ApprovalStatement = PredicateStatement[ApprovalPredicate]

// ApprovalPredicate is delivery.pacto.trianalab.io/approval/v1.
type ApprovalPredicate struct {
	Operation     ApprovedOperation `json:"operation"`
	Decision      Decision          `json:"decision"`
	Note          string            `json:"note,omitempty"`
	CorrelationID string            `json:"correlationID,omitempty"`
	Signer        ApprovalSigner    `json:"signer"`
	Time          string            `json:"time"`
	// Accepted names each Unknown the decision accepted, by step gate and
	// check (ApprovalSpec.Accepts): what the person signed for.
	Accepted []UnknownCheck `json:"accepted,omitempty"`
	// ApprovedPast names each failure the decision approved past, by step
	// gate and check (ApprovedPastFor over the operation it answers): what
	// the person signed past.
	ApprovedPast []UnknownCheck `json:"approvedPast,omitempty"`
	// Version is the digest of the version the operation moves to, when it
	// names one: the version the person signed for.
	Version string `json:"version,omitempty"`
	// Gates are the gates as the promoter judged them when the person
	// signed (the plan's verdicts), by step gate, check and result: what
	// the person read before deciding.
	Gates []SignedGate `json:"gates,omitempty"`
}

// SignedGate is one gate an approval record names as the promoter judged it when the person signed.
type SignedGate struct {
	Gate   string `json:"gate,omitempty"`
	Check  string `json:"check"`
	Result Result `json:"result"`
}

// String is g as an index annotation and an Audit log row name it: gate/check=Result (check=Result for a check no step
// gate files).
func (g SignedGate) String() string {
	return UnknownCheck{Gate: g.Gate, Check: g.Check}.String() + "=" + string(g.Result)
}

// SignedGatesOf are the gates of st's plan as an approval record names them, in the plan's order; nil with no plan.
func SignedGatesOf(st OperationStatus) []SignedGate {
	if st.Plan == nil {
		return nil
	}
	out := make([]SignedGate, 0, len(st.Plan.Verdicts))
	for _, v := range st.Plan.Verdicts {
		out = append(out, SignedGate{Gate: GateTypeOf(v), Check: v.Gate, Result: v.Result})
	}
	return out
}

// SignedGatesAnnotation is gs as their index annotation (io.pacto.gates): a JSON array of each one's String; "" for none.
func SignedGatesAnnotation(gs []SignedGate) string {
	if len(gs) == 0 {
		return ""
	}
	names := make([]string, len(gs))
	for i, g := range gs {
		names[i] = g.String()
	}
	b, _ := json.Marshal(names) // a []string always marshals
	return string(b)
}

// ApprovedOperation is the operation an approval record answers.
type ApprovedOperation struct {
	Name         string      `json:"name"`
	UID          string      `json:"uid"`
	IntentDigest string      `json:"intentDigest"`
	Stage        RecordStage `json:"stage"`
}

// IntentStatement is an in-toto Statement v1 carrying an intent record.
type IntentStatement = PredicateStatement[IntentPredicate]

// IntentPredicate is delivery.pacto.trianalab.io/operation-intent/v1.
type IntentPredicate struct {
	Intent  RecordIntent `json:"intent"`
	Actor   RecordActor  `json:"actor"`
	Guarded bool         `json:"guarded,omitempty"`
	// Approvals is where a client pushes a keyless approval of this
	// operation: <approvals repository>@<anchor digest>.
	Approvals string `json:"approvals,omitempty"`
	Time      string `json:"time"`
}

// NewApprovalRecord builds the record of approval a on op, on the stream
// anchored at anchorDigest. at is when it was decided (RFC 3339): the
// Approval's creation, so building it twice gives the same payload. A note
// that looks like a secret is withheld, as an intent's params are.
func NewApprovalRecord(stage RecordStage, anchorDigest string, op OperationObject, a ApprovalSpec, signer ApprovalSigner, at string) ApprovalStatement {
	s := ApprovalStatement{Type: StatementType, Subject: subjects(anchorDigest, ""), PredicateType: PredicateApproval,
		Predicate: ApprovalPredicate{
			Operation: ApprovedOperation{Name: op.Metadata.Name, UID: op.Metadata.UID, IntentDigest: a.IntentDigest, Stage: stage},
			Decision:  a.Decision, Note: a.Note, CorrelationID: op.Spec.CorrelationID, Signer: signer, Time: at, Accepted: a.Accepts,
			ApprovedPast: ApprovedPastFor(op.Status, a.Decision), Gates: SignedGatesOf(op.Status),
		}}
	if _, err := ParseDigest(op.Spec.Params.To); err == nil {
		s.Predicate.Version = op.Spec.Params.To
	}
	if b, _ := json.Marshal(s); looksSecret(b) != nil {
		s.Predicate.Note = NoteWithheld
	}
	return s
}

// NoteWithheld replaces an approval's note that looks like a secret: anyone
// who may pull the records repository reads the record.
const NoteWithheld = "note withheld: it looks like a secret"

// NewIntentRecord builds the intent record of the admitted operation op.
// approvals is the Stage's approvals reference; at is when op was admitted.
// An intent whose params or reason look like a secret is recorded without
// them, as an unrecordable operation record is.
func NewIntentRecord(stage RecordStage, anchorDigest, approvals string, op OperationObject, at string) IntentStatement {
	spec, st := op.Spec, op.Status
	params := spec.Params
	in := RecordIntent{UID: op.Metadata.UID, Name: op.Metadata.Name, Digest: spec.IntentDigest, Stage: stage,
		Params: &params, Reason: spec.Reason, CorrelationID: spec.CorrelationID, Cause: spec.Cause, Witnessed: spec.Witnessed}
	actor := RecordActor{Class: st.ActorClass, ClassifiedBy: st.ActorClassifiedBy, User: spec.Actor.User}
	if spec.OnBehalfOf != nil {
		actor.OnBehalfOf = &OnBehalfOf{User: spec.OnBehalfOf.User, Asserted: true}
	}
	to := ""
	if _, err := ParseDigest(spec.Params.To); err == nil {
		to = spec.Params.To
	}
	s := IntentStatement{Type: StatementType, Subject: subjects(anchorDigest, to), PredicateType: PredicateIntent,
		Predicate: IntentPredicate{Intent: in, Actor: actor, Guarded: st.Guarded, Approvals: approvals, Time: at}}
	if b, _ := json.Marshal(s); looksSecret(b) != nil {
		s.Predicate.Intent.Params, s.Predicate.Intent.Reason, s.Predicate.Intent.Cause = nil, "", nil
	}
	return s
}

// subjects are an approval or intent record's subjects: the stream anchor
// and, when it is a digest, the version the operation moves to.
func subjects(anchor, to string) []Subject {
	var out []Subject
	for _, x := range []struct{ name, digest string }{{"anchor", anchor}, {"to", to}} {
		if algo, hex, ok := strings.Cut(x.digest, ":"); ok {
			out = append(out, Subject{Name: x.name, Digest: map[string]string{algo: hex}})
		}
	}
	return out
}

// SignApproval signs an approval record and returns its bundle and id.
func SignApproval(ctx context.Context, s Signer, st ApprovalStatement) (bundle []byte, id string, err error) {
	return signStatement(ctx, s, st)
}

// SignIntent signs an intent record and returns its bundle and id.
func SignIntent(ctx context.Context, s Signer, st IntentStatement) (bundle []byte, id string, err error) {
	return signStatement(ctx, s, st)
}

// OpenApproval checks bundle carries one signed approval record, has verify
// check its signature, and returns the statement and its id. Every approval
// record a person signed becomes a decision only through it.
func OpenApproval(bundle []byte, verify func([]byte) error) (ApprovalStatement, string, error) {
	return openVerified(bundle, PredicateApproval, bundleVerifier[ApprovalPredicate](bundle, verify))
}

// OpenIntent checks bundle carries one signed intent record, has verify
// check its signature as a record of the intent's Stage stream (seq 0: an
// intent holds no seq), and returns the statement and its id.
func OpenIntent(bundle []byte, verify Verifier) (IntentStatement, string, error) {
	return openVerified(bundle, PredicateIntent, func(st IntentStatement) error {
		return verify(st.Predicate.Intent.Stage.Stream(), 0, bundle)
	})
}

// Stream is the id of the record stream of Stage s: cluster/namespace/name.
func (s RecordStage) Stream() string {
	return s.Cluster + "/" + s.Namespace + "/" + s.Name
}
