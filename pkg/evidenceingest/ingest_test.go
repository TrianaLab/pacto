package evidenceingest

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/evidenceenvelope"
	"github.com/trianalab/pacto/v5/pkg/finding"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/graph"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

const keyID = "env-a-2026"

// testContractRef is a full, well-formed immutable digest ref (the shape the
// ingestion policy now requires — a truncated "@sha256:abc" is rejected).
var testContractRef = "oci://ghcr.io/acme/payments@sha256:" + strings.Repeat("a", 64)

func testKeypair() (ed25519.PublicKey, ed25519.PrivateKey) {
	seed := make([]byte, ed25519.SeedSize)
	for i := range seed {
		seed[i] = byte(i + 1)
	}
	priv := ed25519.NewKeyFromSeed(seed)
	return priv.Public().(ed25519.PublicKey), priv
}

func fixedNow() time.Time { return time.Date(2026, 7, 29, 12, 0, 0, 0, time.UTC) }

func testEvidenceSet() evidence.EvidenceSet {
	return evidence.EvidenceSet{
		Subject:     evidence.SubjectRef{Kind: "service", Name: "payments"},
		ContractRef: testContractRef,
		Source:      "remote",
		ObservedAt:  fixedNow().Add(-time.Minute),
		Observations: []evidence.Observation{
			evidence.NewWorkloadObserved(evidence.SubjectRef{Kind: "service", Name: "payments"}, "service",
				evidence.Provenance{Collector: "remote", DetectedAt: fixedNow().Add(-time.Minute)}),
		},
	}
}

func signedEnvelopeBytes(t *testing.T, priv ed25519.PrivateKey, seq uint64, id string, es evidence.EvidenceSet) []byte {
	t.Helper()
	env := evidenceenvelope.Envelope{
		ID:          id,
		Producer:    evidenceenvelope.Producer{ID: "env-a", KeyID: keyID},
		Sequence:    seq,
		IssuedAt:    fixedNow().Add(-time.Hour),
		ExpiresAt:   fixedNow().Add(time.Hour),
		EvidenceSet: es,
	}
	signed, err := evidenceenvelope.Sign(env, priv)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(signed)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

type fakeResolver struct {
	c   contract.Contract
	err error
}

func (f fakeResolver) Resolve(context.Context, string) (contract.Contract, error) {
	return f.c, f.err
}

func newTestAcceptor(t *testing.T, resolver ContractResolver, store Store) (*Acceptor, ed25519.PrivateKey) {
	t.Helper()
	pub, priv := testKeypair()
	trust := evidenceenvelope.MapTrustStore{keyID: evidenceenvelope.TrustEntry{PublicKey: pub, ProducerID: "env-a"}}
	return NewAcceptor(trust, resolver, store, fixedNow), priv
}

func TestAcceptor_HappyPath(t *testing.T) {
	store := NewMemoryStore()
	a, priv := newTestAcceptor(t, fakeResolver{c: contract.Contract{PactoVersion: "2.0", Service: contract.Service{Name: "payments"}}}, store)
	rec, err := a.Accept(context.Background(), signedEnvelopeBytes(t, priv, 1, "e1", testEvidenceSet()))
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	if rec.Envelope.ID != "e1" || rec.Compliance == "" {
		t.Errorf("unexpected record: %+v", rec)
	}
	got := a.List(context.Background())
	if len(got.Records) != 1 || got.Health.Status != HealthReady {
		t.Fatalf("store should hold 1 ready record, got %+v", got)
	}
}

// Ingestion PUBLISHES the compliance ladder, it does not re-rank. There is one
// producer, [validation.DeriveStatus], because the operator writes the same
// ranking to status.contract.status and the two are compared against each other;
// the copy that used to live here had already drifted from it.
func TestAccept_ComplianceIsTheSingleLadder(t *testing.T) {
	c := contract.Contract{
		PactoVersion: "2.0",
		Service:      contract.Service{Name: "payments"},
		// A declared interface is an always-required assertion, and the test evidence
		// carries no observation of it, so the verdict is uncertainty rather than the
		// empty-contract Compliant a happy path would report.
		Interfaces: []contract.Interface{{Name: "http", Type: contract.InterfaceTypeOpenAPI, Ref: "openapi.yaml"}},
	}
	a, priv := newTestAcceptor(t, fakeResolver{c: c}, NewMemoryStore())
	rec, err := a.Accept(context.Background(), signedEnvelopeBytes(t, priv, 1, "e1", testEvidenceSet()))
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	if want := validation.DeriveStatus(rec.Findings, rec.Coverage); rec.Compliance != want {
		t.Errorf("compliance = %q, want %q: ingestion must publish the single producer's ranking, not its own", rec.Compliance, want)
	}
	if rec.Compliance != fleet.StatusUnknown {
		t.Errorf("compliance = %q, want Unknown for a required assertion nothing observed", rec.Compliance)
	}
}

func TestAcceptor_ReplayAndSequence(t *testing.T) {
	a, priv := newTestAcceptor(t, fakeResolver{}, NewMemoryStore())
	if _, err := a.Accept(context.Background(), signedEnvelopeBytes(t, priv, 5, "e1", testEvidenceSet())); err != nil {
		t.Fatal(err)
	}
	// Same id → replay (caught atomically inside Commit).
	if _, err := a.Accept(context.Background(), signedEnvelopeBytes(t, priv, 6, "e1", testEvidenceSet())); !errors.Is(err, ErrReplay) {
		t.Errorf("duplicate id should be ErrReplay, got %v", err)
	}
	// Lower sequence, new id → out of order.
	if _, err := a.Accept(context.Background(), signedEnvelopeBytes(t, priv, 4, "e2", testEvidenceSet())); !errors.Is(err, ErrReplay) {
		t.Errorf("out-of-sequence should be ErrReplay, got %v", err)
	}
}

func TestValidateContractRef(t *testing.T) {
	dig := "@sha256:" + strings.Repeat("a", 64)
	cases := []struct {
		name    string
		ref     string
		allowed []string
		wantErr bool
	}{
		{"local path", "/tmp/bundle", nil, true},
		{"bare ref no scheme", "ghcr.io/x" + dig, nil, true},
		{"mutable tag", "oci://ghcr.io/x:1.0", nil, true},
		{"truncated digest (substring only) rejected", "oci://ghcr.io/x@sha256:abc", nil, true},
		{"digest wrong length rejected", "oci://ghcr.io/x@sha256:" + strings.Repeat("a", 63), nil, true},
		{"digest non-hex rejected", "oci://ghcr.io/x@sha256:" + strings.Repeat("g", 64), nil, true},
		{"empty repo rejected", "oci://" + dig, nil, true},
		{"full digest, no allowlist", "oci://ghcr.io/x" + dig, nil, false},
		{"full digest in allowlist", "oci://ghcr.io/acme/x" + dig, []string{"ghcr.io/acme"}, false},
		{"exact repo == allowlist entry", "oci://ghcr.io/acme" + dig, []string{"ghcr.io/acme"}, false},
		{"digest not in allowlist", "oci://other.io/x" + dig, []string{"ghcr.io/acme"}, true},
		// The boundary check: a sibling org sharing a prefix must NOT be authorized.
		{"prefix-sibling is not authorized (boundary)", "oci://ghcr.io/acme-attacker/x" + dig, []string{"ghcr.io/acme"}, true},
	}
	for _, tc := range cases {
		if err := validateContractRef(tc.ref, tc.allowed); (err != nil) != tc.wantErr {
			t.Errorf("%s: validateContractRef(%q) err=%v, wantErr=%v", tc.name, tc.ref, err, tc.wantErr)
		}
	}
}

// Ingest is the only place a REMOTE party names a contract this host will go
// and resolve, and contract resolution has a local-filesystem branch. This is
// the gate that keeps the two apart: every reference the policy accepts must
// parse as an OCI reference, so a producer can never steer the host onto the
// local branch and make it stat, read and walk a path of the producer's
// choosing. Asserted as a property over the shapes that get close, not as one
// happy-path example.
func TestValidateContractRef_AcceptedRefsCanOnlyResolveOverOCI(t *testing.T) {
	dig := "@sha256:" + strings.Repeat("a", 64)
	for _, ref := range []string{
		"",
		"/etc/passwd",
		"/etc/passwd" + dig,
		"../../../etc/passwd" + dig,
		"./bundle" + dig,
		"file:///etc/passwd" + dig,
		"ghcr.io/org/svc" + dig,        // no scheme: parses local
		"oci://ghcr.io/org/svc:latest", // mutable
		"oci://ghcr.io/org/svc" + dig,
		"oci://../../../../tmp/evil" + dig,
	} {
		if validateContractRef(ref, nil) != nil {
			continue
		}
		if !graph.ParseDependencyRef(ref).IsOCI() {
			t.Errorf("validateContractRef accepted %q, which resolves on the LOCAL filesystem branch", ref)
		}
	}

	// The traversal-shaped reference above is accepted, and that is deliberate:
	// this policy authorizes a repository, it does not spell out what a registry
	// client may do with one. Naming where the responsibility goes next is the
	// point — the reference travels to the OCI branch, and containing it inside
	// the cache directory belongs to the cache (see pkg/oci, CachedStore).
	traversal := "oci://../../../../tmp/evil" + dig
	if err := validateContractRef(traversal, nil); err != nil {
		t.Fatalf("validateContractRef(%q) = %v; this test documents that it is ACCEPTED and handed to the OCI branch", traversal, err)
	}
	if !graph.ParseDependencyRef(traversal).IsOCI() {
		t.Fatalf("%q must resolve over OCI, never the local filesystem", traversal)
	}

	// An allowlisted host closes even that: a repository outside it is refused
	// before any registry client sees the reference.
	if err := validateContractRef(traversal, []string{"ghcr.io/acme"}); !errors.Is(err, ErrContractRefPolicy) {
		t.Errorf("with an allowlist, %q = %v, want ErrContractRefPolicy", traversal, err)
	}
}

func TestClassifyAcceptError(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		{"replay", ErrReplay, http.StatusConflict, "replay"},
		{"auth", evidenceenvelope.ErrBadSignature, http.StatusUnauthorized, "unauthorized_producer"},
		{"producer mismatch", evidenceenvelope.ErrProducerMismatch, http.StatusUnauthorized, "unauthorized_producer"},
		{"kind not allowed", evidenceenvelope.ErrKindNotAllowed, http.StatusUnauthorized, "unauthorized_producer"},
		{"contract ref", ErrContractRefPolicy, http.StatusUnprocessableEntity, "contract_ref_rejected"},
		{"invalid evidence", ErrInvalidEvidence, http.StatusUnprocessableEntity, "invalid_evidence"},
		{"malformed", fmt.Errorf("%w: %w", ErrMalformedEnvelope, errors.New("bad json")), http.StatusBadRequest, "invalid_envelope"},
		{"resolution", fmt.Errorf("%w: %w", ErrContractResolution, errors.New("registry.internal:5000 down")), http.StatusBadGateway, "contract_resolution_failed"},
		{"store write", fmt.Errorf("%w: %w", ErrStoreWrite, errors.New("registry.internal:5000/secret?token=abc")), http.StatusServiceUnavailable, "store_degraded"},
		// Both are wrapped by ErrStoreWrite at the call site, and both must still
		// classify as the retryable environment problem they are.
		{"registry unavailable", fmt.Errorf("%w: %w", ErrStoreWrite, ErrRegistryUnavailable), http.StatusServiceUnavailable, "registry_unavailable"},
		{"registry incomplete", fmt.Errorf("%w: %w", ErrStoreWrite, ErrRegistryIncomplete), http.StatusServiceUnavailable, "registry_incomplete"},
		{"unknown", errors.New("surprise"), http.StatusInternalServerError, "internal_error"},
		// An auth error wrapped inside a decode wrapper still classifies as auth.
		{"auth wins over wrapper", fmt.Errorf("%w: %w", ErrMalformedEnvelope, evidenceenvelope.ErrUnsignedEnvelope), http.StatusUnauthorized, "unauthorized_producer"},
	}
	for _, tc := range cases {
		status, code, msg := classifyAcceptError(tc.err)
		if status != tc.wantStatus || code != tc.wantCode {
			t.Errorf("%s: got (%d,%q), want (%d,%q)", tc.name, status, code, tc.wantStatus, tc.wantCode)
		}
		// The generic message must NEVER echo the underlying (possibly sensitive) error text.
		if strings.Contains(msg, "token=") || strings.Contains(msg, "registry.internal") || strings.Contains(msg, "bad json") {
			t.Errorf("%s: message leaks underlying error: %q", tc.name, msg)
		}
	}
}

func TestAcceptor_ContractRefPolicy(t *testing.T) {
	a, priv := newTestAcceptor(t, fakeResolver{}, NewMemoryStore())
	es := testEvidenceSet()
	es.ContractRef = "/local/path" // not an immutable oci:// digest -> rejected before resolve
	if _, err := a.Accept(context.Background(), signedEnvelopeBytes(t, priv, 1, "e1", es)); !errors.Is(err, ErrContractRefPolicy) {
		t.Errorf("local-path contract ref must be rejected, got %v", err)
	}
}

func TestAcceptor_VerifyFailure(t *testing.T) {
	// Sign with a key not in the trust store.
	_, otherPriv := testKeypair2()
	pub, _ := testKeypair()
	a := NewAcceptor(evidenceenvelope.MapTrustStore{keyID: evidenceenvelope.TrustEntry{PublicKey: pub, ProducerID: "env-a"}}, fakeResolver{}, NewMemoryStore(), fixedNow)
	data := signedEnvelopeBytes(t, otherPriv, 1, "e1", testEvidenceSet())
	if _, err := a.Accept(context.Background(), data); !errors.Is(err, evidenceenvelope.ErrBadSignature) {
		t.Errorf("wrong key should fail verification, got %v", err)
	}
}

func TestAcceptor_InvalidEvidence(t *testing.T) {
	a, priv := newTestAcceptor(t, fakeResolver{}, NewMemoryStore())
	bad := testEvidenceSet()
	bad.Subject = evidence.SubjectRef{} // invalid: empty subject
	_, err := a.Accept(context.Background(), signedEnvelopeBytes(t, priv, 1, "e1", bad))
	if !errors.Is(err, ErrInvalidEvidence) {
		t.Errorf("invalid evidence should be ErrInvalidEvidence, got %v", err)
	}
	// The detail reaches the error the handler logs, never the response body.
	if err == nil || !strings.Contains(err.Error(), "subject kind is empty") {
		t.Errorf("want the validation detail in the error, got %v", err)
	}
	if _, _, msg := classifyAcceptError(err); strings.Contains(msg, "subject") {
		t.Errorf("response message leaks the detail: %q", msg)
	}
}

func TestAcceptor_ResolveError(t *testing.T) {
	a, priv := newTestAcceptor(t, fakeResolver{err: errors.New("not found")}, NewMemoryStore())
	if _, err := a.Accept(context.Background(), signedEnvelopeBytes(t, priv, 1, "e1", testEvidenceSet())); err == nil {
		t.Error("resolver error should propagate")
	}
}

func TestAcceptor_DecodeError(t *testing.T) {
	a, _ := newTestAcceptor(t, fakeResolver{}, NewMemoryStore())
	if _, err := a.Accept(context.Background(), []byte("{not json")); err == nil {
		t.Error("bad payload should error")
	}
}

func TestMemoryStore_Commit(t *testing.T) {
	m := NewMemoryStore()
	ctx := context.Background()
	rec := func(id string, seq uint64, producer, subject string) Record {
		return Record{Envelope: evidenceenvelope.Envelope{
			ID: id, Sequence: seq, Producer: evidenceenvelope.Producer{ID: producer},
			EvidenceSet: evidence.EvidenceSet{Subject: evidence.SubjectRef{Kind: "service", Name: subject}},
		}}
	}
	if err := m.Commit(ctx, rec("a", 1, "p", "s1")); err != nil {
		t.Fatalf("first commit: %v", err)
	}
	if err := m.Commit(ctx, rec("a", 2, "p", "s1")); !errors.Is(err, ErrReplay) {
		t.Errorf("duplicate id: got %v", err)
	}
	if err := m.Commit(ctx, rec("b", 1, "p", "s1")); !errors.Is(err, ErrReplay) {
		t.Errorf("non-increasing sequence: got %v", err)
	}
	if err := m.Commit(ctx, rec("c", 2, "p", "s2")); err != nil {
		t.Errorf("higher sequence, new id: %v", err)
	}
	if err := m.Commit(ctx, rec("d", 1, "q", "s3")); err != nil {
		t.Errorf("a different producer starts fresh: %v", err)
	}
	got := m.List(ctx)
	if len(got.Records) != 3 || got.Health.Status != HealthReady {
		t.Fatalf("list: %+v", got)
	}
	// A store with no subject set narrows nothing; the ref policy is the only gate.
	if err := m.AuthorizeSubject("anything"); err != nil {
		t.Errorf("memory store should authorize any ref, got %v", err)
	}
}

func TestHandler_HTTP(t *testing.T) {
	store := NewMemoryStore()
	a, priv := newTestAcceptor(t, fakeResolver{}, store)
	h := NewHandler(a, []string{"env-a", "env-b"}, nil)
	mux := http.NewServeMux()
	h.Routes(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	// Health + producers + readiness (nil ready → always 200).
	expectGET(t, srv.URL+"/api/evidence/v1/health", http.StatusOK)
	expectGET(t, srv.URL+"/api/evidence/v1/producers", http.StatusOK)
	expectGET(t, srv.URL+"/api/evidence/v1/ready", http.StatusOK)

	// Valid envelope → 202.
	post(t, srv.URL+"/api/evidence/v1/envelopes", signedEnvelopeBytes(t, priv, 1, "e1", testEvidenceSet()), http.StatusAccepted)
	// Replay → 409.
	post(t, srv.URL+"/api/evidence/v1/envelopes", signedEnvelopeBytes(t, priv, 1, "e1", testEvidenceSet()), http.StatusConflict)
	// Bad signature (unknown key) → 401.
	_, other := testKeypair2()
	post(t, srv.URL+"/api/evidence/v1/envelopes", signedEnvelopeBytes(t, other, 2, "e2", testEvidenceSet()), http.StatusUnauthorized)
	// Invalid evidence → 422.
	bad := testEvidenceSet()
	bad.Subject = evidence.SubjectRef{}
	post(t, srv.URL+"/api/evidence/v1/envelopes", signedEnvelopeBytes(t, priv, 3, "e3", bad), http.StatusUnprocessableEntity)
}

func TestHandler_Ready(t *testing.T) {
	a, priv := newTestAcceptor(t, fakeResolver{}, NewMemoryStore())
	ready := false
	h := NewHandler(a, nil, func(ctx context.Context) bool {
		// Both gated paths must hand the probe the LIVE request context: it is the
		// only thing that can cancel a store call when the caller gives up, and a
		// Background() shortcut here would silently unbound every probe.
		if ctx.Done() == nil || ctx.Err() != nil {
			t.Errorf("readiness context = %v (done %v), want a live request context", ctx.Err(), ctx.Done())
		}
		return ready
	})
	mux := http.NewServeMux()
	h.Routes(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	// While not ready: readiness AND ingestion are refused, but liveness (health)
	// is unaffected — the whole point of the independent probes.
	expectGET(t, srv.URL+"/api/evidence/v1/health", http.StatusOK)
	expectGET(t, srv.URL+"/api/evidence/v1/ready", http.StatusServiceUnavailable)
	post(t, srv.URL+"/api/evidence/v1/envelopes", signedEnvelopeBytes(t, priv, 1, "e1", testEvidenceSet()), http.StatusServiceUnavailable)
	// A body no trusted key signed is refused before the store is asked, so an
	// anonymous POST never makes the server read the registry (sec-c p12 F26).
	probes := 0
	h.ready = func(context.Context) bool { probes++; return ready }
	_, other := testKeypair2()
	post(t, srv.URL+"/api/evidence/v1/envelopes", signedEnvelopeBytes(t, other, 1, "e1", testEvidenceSet()), http.StatusUnauthorized)
	post(t, srv.URL+"/api/evidence/v1/envelopes", []byte("not an envelope"), http.StatusBadRequest)
	if probes != 0 {
		t.Fatalf("an unverified POST probed the store %d times", probes)
	}

	// Once ready: readiness and ingestion both succeed.
	ready = true
	expectGET(t, srv.URL+"/api/evidence/v1/ready", http.StatusOK)
	post(t, srv.URL+"/api/evidence/v1/envelopes", signedEnvelopeBytes(t, priv, 1, "e1", testEvidenceSet()), http.StatusAccepted)
}

func TestHandler_Targets(t *testing.T) {
	store := NewMemoryStore()
	a, priv := newTestAcceptor(t, fakeResolver{}, store)
	if _, err := a.Accept(context.Background(), signedEnvelopeBytes(t, priv, 1, "e1", testEvidenceSet())); err != nil {
		t.Fatal(err)
	}
	h := NewHandler(a, nil, nil)
	mux := http.NewServeMux()
	h.Routes(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	var body TargetsResponse
	getJSON(t, srv.URL+"/api/evidence/v1/targets", &body)
	if body.SchemaVersion != TargetsSchemaVersion {
		t.Errorf("schemaVersion = %q, want %q", body.SchemaVersion, TargetsSchemaVersion)
	}
	if body.Health.Status != HealthReady || body.Truncated {
		t.Errorf("default health/truncated: %+v truncated=%v", body.Health, body.Truncated)
	}
	if len(body.Targets) != 1 {
		t.Fatalf("unexpected targets: %+v", body.Targets)
	}
	got := body.Targets[0]
	// Faithful projection: identity, contract linkage, freshness and provenance
	// all cross the wire, not just a summary.
	if got.Subject != "payments" || got.Producer != "env-a" || got.ProducerKeyID != keyID {
		t.Errorf("identity/provenance lost: %+v", got)
	}
	if got.ContractRef != testContractRef {
		t.Errorf("contract linkage lost: %q", got.ContractRef)
	}
	if got.AcceptedAt.IsZero() || got.EvidenceAt.IsZero() {
		t.Errorf("freshness lost: acceptedAt=%v evidenceAt=%v", got.AcceptedAt, got.EvidenceAt)
	}

	// The count bound truncates the list AND says so.
	h.maxTargets = 0
	getJSON(t, srv.URL+"/api/evidence/v1/targets", &body)
	if len(body.Targets) != 0 || !body.Truncated {
		t.Errorf("count bound should truncate+signal, got %d truncated=%v", len(body.Targets), body.Truncated)
	}
}

func TestHandler_TargetsFindingsCapAndHealth(t *testing.T) {
	store := NewMemoryStore()
	rec := Record{
		Envelope: evidenceenvelope.Envelope{
			ID:       "e1",
			Producer: evidenceenvelope.Producer{ID: "env-a", KeyID: keyID},
			Sequence: 1,
			EvidenceSet: evidence.EvidenceSet{
				Subject:     evidence.SubjectRef{Kind: "service", Name: "payments"},
				ContractRef: testContractRef,
			},
		},
		Compliance: "compliant",
		Findings:   []finding.Finding{{}, {}, {}},
		AcceptedAt: fixedNow(),
	}
	if err := store.Commit(context.Background(), rec); err != nil {
		t.Fatal(err)
	}
	// The health block comes back from the SAME read that produced the targets, so
	// the DTO can never describe a read it did not perform.
	partial := healthStore{
		recs:   store.List(context.Background()).Records,
		health: SourceHealth{Status: HealthPartial, Subjects: 3, FailedSubjects: 1, InvalidArtifacts: 2},
	}
	h := NewHandler(NewAcceptor(nil, fakeResolver{}, partial, fixedNow), nil, nil)

	h.maxFindings = 1

	mux := http.NewServeMux()
	h.Routes(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	var body TargetsResponse
	getJSON(t, srv.URL+"/api/evidence/v1/targets", &body)
	if body.Health != (SourceHealth{Status: HealthPartial, Subjects: 3, FailedSubjects: 1, InvalidArtifacts: 2}) {
		t.Errorf("store health not surfaced: %+v", body.Health)
	}
	if !body.Truncated {
		t.Errorf("findings cap should mark truncated")
	}
	if n := len(body.Targets[0].Findings); n != 1 {
		t.Errorf("findings cap = %d, want 1", n)
	}
}

// TestHandler_TargetsUnavailable is the DTO's reason to exist: a store nobody
// could read must NOT be served as 200 with an empty target list, or every
// external environment silently reads as gone rather than as unobserved.
func TestHandler_TargetsUnavailable(t *testing.T) {
	store := healthStore{health: SourceHealth{Status: HealthUnavailable, Subjects: 2, FailedSubjects: 2}}
	h := NewHandler(NewAcceptor(nil, fakeResolver{}, store, fixedNow), nil, nil)
	req := httptest.NewRequest(http.MethodGet, "/api/evidence/v1/targets", nil)
	w := httptest.NewRecorder()
	h.handleTargets(w, req)
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("unreadable store should be 503, got %d", w.Code)
	}
	var body map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["code"] != "registry_unavailable" {
		t.Errorf("code = %q, want registry_unavailable", body["code"])
	}
}

// --- small helpers ---

func testKeypair2() (ed25519.PublicKey, ed25519.PrivateKey) {
	seed := make([]byte, ed25519.SeedSize)
	for i := range seed {
		seed[i] = byte(i + 100)
	}
	priv := ed25519.NewKeyFromSeed(seed)
	return priv.Public().(ed25519.PublicKey), priv
}

func expectGET(t *testing.T, url string, want int) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close() //nolint:errcheck
	if resp.StatusCode != want {
		t.Fatalf("GET %s: got %d want %d", url, resp.StatusCode, want)
	}
}

func getJSON(t *testing.T, url string, v any) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		t.Fatalf("decode %s: %v", url, err)
	}
}

func post(t *testing.T, url string, body []byte, want int) {
	t.Helper()
	resp, err := http.Post(url, "application/json", strings.NewReader(string(body)))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close() //nolint:errcheck
	if resp.StatusCode != want {
		t.Fatalf("POST %s: got %d want %d", url, resp.StatusCode, want)
	}
}

type brokenReader struct{}

func (brokenReader) Read([]byte) (int, error) { return 0, errors.New("read failure") }

func TestHandler_BodyReadError(t *testing.T) {
	a, _ := newTestAcceptor(t, fakeResolver{}, NewMemoryStore())
	h := NewHandler(a, nil, nil)
	req := httptest.NewRequest(http.MethodPost, "/api/evidence/v1/envelopes", brokenReader{})
	w := httptest.NewRecorder()
	h.handleEnvelope(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("body read error should be 400, got %d", w.Code)
	}
}

// healthStore serves a fixed read health (and optional records) and fails Commit
// with a fixed error, covering the fail-closed read and write paths.
type healthStore struct {
	err    error
	health SourceHealth
	recs   []Record
}

func (f healthStore) AuthorizeSubject(string) error        { return nil }
func (f healthStore) Commit(context.Context, Record) error { return f.err }
func (f healthStore) List(context.Context) ListResult {
	return ListResult{Records: f.recs, Health: f.health}
}

func TestAcceptor_StoreError(t *testing.T) {
	pub, priv := testKeypair()
	a := NewAcceptor(evidenceenvelope.MapTrustStore{keyID: evidenceenvelope.TrustEntry{PublicKey: pub, ProducerID: "env-a"}}, fakeResolver{}, healthStore{err: errors.New("push rejected")}, fixedNow)
	if _, err := a.Accept(context.Background(), signedEnvelopeBytes(t, priv, 1, "e1", testEvidenceSet())); !errors.Is(err, ErrStoreWrite) {
		t.Errorf("store Commit error should wrap ErrStoreWrite, got %v", err)
	}
}

func TestAccept_CrossDomainIsolation(t *testing.T) {
	store := NewMemoryStore()
	// The resolver returns a "payments" contract for any ref; the DOMAIN comes from
	// the ContractRef, so two same-named services published to different OCI domains
	// must stay distinct — no cross-contamination.
	a, priv := newTestAcceptor(t, fakeResolver{c: contract.Contract{PactoVersion: "2.0", Service: contract.Service{Name: "payments"}}}, store)
	digA := "sha256:" + strings.Repeat("a", 64)
	digB := "sha256:" + strings.Repeat("b", 64)
	mk := func(subject, ref, id string, seq uint64) []byte {
		es := testEvidenceSet()
		es.Subject = evidence.SubjectRef{Kind: "service", Name: subject}
		es.ContractRef = ref
		return signedEnvelopeBytes(t, priv, seq, id, es)
	}
	if _, err := a.Accept(context.Background(), mk("payments-a", "oci://reg-a.io/team/payments@"+digA, "a", 1)); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Accept(context.Background(), mk("payments-b", "oci://reg-b.io/team/payments@"+digB, "b", 2)); err != nil {
		t.Fatal(err)
	}
	// The accepted RECORDS are the live projection; the identity is asserted where
	// Accept writes it, not through a second fleet.Source nobody wired up.
	byDomain := map[string]Record{}
	for _, rec := range store.List(context.Background()).Records {
		byDomain[rec.Domain] = rec
	}
	// Same logical service NAME, distinct domains, distinct revision digests.
	want := map[string]string{"reg-a.io/team": digA, "reg-b.io/team": digB}
	keys := map[fleet.ServiceKey]bool{}
	for dom, dig := range want {
		rec, ok := byDomain[dom]
		if !ok {
			t.Fatalf("missing record for domain %s (got %v)", dom, byDomain)
		}
		if rec.Service != "payments" {
			t.Errorf("domain %s: service = %q, want payments", dom, rec.Service)
		}
		if rec.Digest != dig {
			t.Errorf("domain %s: digest = %q, want %q (crossed?)", dom, rec.Digest, dig)
		}
		keys[fleet.NewServiceKeyDomain(rec.Domain, rec.Service)] = true
	}
	// Domain-qualified, they are two distinct services rather than one merged one.
	if len(keys) != 2 {
		t.Errorf("service keys = %v, want two distinct domain-qualified services", keys)
	}
}

// TestAccept_DomainMatchesFleetIdentity: the record's domain is the one the
// fleet sources key the same contract by (contract.OCIDomain), so evidence lands
// on the service the graph already holds -- a tag before the digest included.
func TestAccept_DomainMatchesFleetIdentity(t *testing.T) {
	store := NewMemoryStore()
	a, priv := newTestAcceptor(t, fakeResolver{c: contract.Contract{PactoVersion: "2.0", Service: contract.Service{Name: "payments"}}}, store)
	dig := "sha256:" + strings.Repeat("c", 64)
	for i, ref := range []string{
		"oci://reg-c.io/team/payments:1.0.0@" + dig,
		"oci://localhost:5000/team/payments@" + dig,
		"oci://payments@" + dig,
	} {
		es := testEvidenceSet()
		es.Subject = evidence.SubjectRef{Kind: "service", Name: fmt.Sprintf("s%d", i)}
		es.ContractRef = ref
		rec, err := a.Accept(context.Background(), signedEnvelopeBytes(t, priv, uint64(i+1), fmt.Sprintf("id%d", i), es))
		if err != nil {
			t.Fatal(err)
		}
		if rec.Domain != contract.OCIDomain(ref) || rec.Digest != dig {
			t.Errorf("%s: domain %q digest %q, want %q %q", ref, rec.Domain, rec.Digest, contract.OCIDomain(ref), dig)
		}
	}
	if got := digestOf("oci://ghcr.io/x:tag"); got != "" {
		t.Errorf("digestOf(no @) = %q, want empty", got)
	}
}

// TestSourceHealth_Reason: the reason names COUNTS only. A registry host,
// repository or credential in this string would reach every unauthenticated
// consumer of the DTO.
func TestSourceHealth_Reason(t *testing.T) {
	cases := []struct {
		h    SourceHealth
		want string
	}{
		{SourceHealth{Status: HealthPartial, Subjects: 3, FailedSubjects: 1, InvalidArtifacts: 2},
			"1 evidence subject(s) or ledger(s) unreadable, 2 invalid evidence artifact(s)"},
		{SourceHealth{Status: HealthUnavailable, Subjects: 2, FailedSubjects: 2},
			"2 evidence subject(s) or ledger(s) unreadable"},
		{SourceHealth{Status: HealthPartial, Subjects: 2, InvalidArtifacts: 1},
			"1 invalid evidence artifact(s)"},
		{SourceHealth{Status: HealthReady, Subjects: 1}, `evidence store health "ready"`},
	}
	for _, tc := range cases {
		if got := tc.h.Reason(); got != tc.want {
			t.Errorf("Reason() = %q, want %q", got, tc.want)
		}
	}
	// The total grows with every revision under a subject prefix, hidden
	// services included, and restricted views keep this text: it never
	// carries the denominator.
	if got := (SourceHealth{Status: HealthPartial, Subjects: 214, FailedSubjects: 1}).Reason(); strings.Contains(got, "214") {
		t.Errorf("Reason() = %q leaks the read-unit total", got)
	}
}

// TestAcceptor_StoreRejectsSubject: trust says which refs a producer MAY report
// on; the store says which the operator actually configured. An authenticated
// producer reporting on an unconfigured revision is refused BEFORE any fetch.
func TestAcceptor_StoreRejectsSubject(t *testing.T) {
	pub, priv := testKeypair()
	resolver := &countingResolver{}
	a := NewAcceptor(
		evidenceenvelope.MapTrustStore{keyID: evidenceenvelope.TrustEntry{PublicKey: pub, ProducerID: "env-a"}},
		resolver, unconfiguredStore{MemoryStore: NewMemoryStore()}, fixedNow)
	_, err := a.Accept(context.Background(), signedEnvelopeBytes(t, priv, 1, "e1", testEvidenceSet()))
	if !errors.Is(err, ErrContractRefPolicy) {
		t.Fatalf("unconfigured subject should be ErrContractRefPolicy, got %v", err)
	}
	if resolver.calls != 0 {
		t.Errorf("the ref was resolved %d times; an unconfigured subject must never be fetched", resolver.calls)
	}
}

type countingResolver struct{ calls int }

func (r *countingResolver) Resolve(context.Context, string) (contract.Contract, error) {
	r.calls++
	return contract.Contract{}, nil
}

// unconfiguredStore rejects every subject, as a store whose configured subject
// set does not contain the reported ref does.
type unconfiguredStore struct{ *MemoryStore }

func (unconfiguredStore) AuthorizeSubject(ref string) error {
	return fmt.Errorf("%w: %q is not a configured evidence subject", ErrContractRefPolicy, ref)
}

// TestNewAcceptor_DefaultClock covers the now==nil default-clock branch of
// NewAcceptor by accepting an envelope valid under the real wall clock.
func TestNewAcceptor_DefaultClock(t *testing.T) {
	pub, priv := testKeypair()
	a := NewAcceptor(evidenceenvelope.MapTrustStore{keyID: evidenceenvelope.TrustEntry{PublicKey: pub, ProducerID: "env-a"}}, fakeResolver{}, NewMemoryStore(), nil)
	env := evidenceenvelope.Envelope{
		ID: "now1", Producer: evidenceenvelope.Producer{ID: "env-a", KeyID: keyID}, Sequence: 1,
		IssuedAt: time.Now().Add(-time.Hour), ExpiresAt: time.Now().Add(365 * 24 * time.Hour),
		EvidenceSet: testEvidenceSet(),
	}
	signed, err := evidenceenvelope.Sign(env, priv)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(signed)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Accept(context.Background(), data); err != nil {
		t.Fatalf("default-clock accept should succeed: %v", err)
	}
}

func TestCheckContractRef(t *testing.T) {
	if err := CheckContractRef("oci://ghcr.io/acme/svc@sha256:" + strings.Repeat("a", 64)); err != nil {
		t.Fatalf("digest ref rejected: %v", err)
	}
	for _, ref := range []string{"./svc", "oci://ghcr.io/acme/svc:1.0.0"} {
		if err := CheckContractRef(ref); err == nil {
			t.Errorf("%q accepted", ref)
		}
	}
}

// ordersRef is a consumer contract in ghcr.io/a/orders.
var ordersRef = "oci://ghcr.io/a/orders@sha256:" + strings.Repeat("b", 64)

func ordersContract() contract.Contract {
	return contract.Contract{
		PactoVersion: "2.4",
		Service:      contract.Service{Name: "orders"},
		Configurations: []contract.Configuration{
			{Name: "db", Ref: "oci://ghcr.io/platform/postgresql@sha256:" + strings.Repeat("c", 64)},
			{Name: "app", Schema: "configuration/schema.json"},
		},
		Dependencies: []contract.Dependency{{Name: "postgresql", Ref: "oci://ghcr.io/platform/postgresql"}},
		Environments: []contract.Environment{{Name: "production", File: "environments/production.yaml"},
			{Name: "pr-482", Offering: &contract.EnvironmentOffering{Ref: "oci://ghcr.io/platform/environment-vcluster:1.0.0@sha256:" + strings.Repeat("d", 64)}}},
	}
}

func provisionedSet(subject string, observed time.Time, obs ...evidence.Observation) evidence.EvidenceSet {
	return evidence.EvidenceSet{
		Subject:      evidence.SubjectRef{Kind: "resource", Name: subject},
		ContractRef:  ordersRef,
		Source:       "platform-adapter",
		ObservedAt:   observed,
		Observations: obs,
	}
}

func provisioned(kind, name, env string) evidence.Observation {
	return evidence.NewResourceProvisioned(evidence.SubjectRef{Kind: kind, Name: name},
		evidence.ProvisionedObservation{Provider: "acme-db", ExternalRef: "orders-db", Phase: evidence.PhaseReady, Environment: env},
		evidence.Provenance{Collector: "platform-adapter", DetectedAt: fixedNow().Add(-time.Minute)})
}

func provisioningAcceptor(t *testing.T, kinds []string) (*Acceptor, ed25519.PrivateKey) {
	t.Helper()
	pub, priv := testKeypair()
	trust := evidenceenvelope.MapTrustStore{keyID: evidenceenvelope.TrustEntry{PublicKey: pub, ProducerID: "env-a", AllowedObservationKinds: kinds}}
	return NewAcceptor(trust, fakeResolver{c: ordersContract()}, NewMemoryStore(), fixedNow), priv
}

// TestAcceptProvisioningWithNoEnvironmentsDeclared: a contract that
// declares no environments takes a provisioning report about any of them,
// as the provision planner provisions there.
func TestAcceptProvisioningWithNoEnvironmentsDeclared(t *testing.T) {
	pub, priv := testKeypair()
	trust := evidenceenvelope.MapTrustStore{keyID: evidenceenvelope.TrustEntry{PublicKey: pub, ProducerID: "env-a", AllowedObservationKinds: []string{string(evidence.ResourceProvisioned)}}}
	c := ordersContract()
	c.Environments = nil
	a := NewAcceptor(trust, fakeResolver{c: c}, NewMemoryStore(), fixedNow)
	set := provisionedSet("ghcr.io/a/orders/staging/db", fixedNow().Add(-time.Minute), provisioned("configuration", "db", "staging"))
	if _, err := a.Accept(context.Background(), signedEnvelopeBytes(t, priv, 1, "e1", set)); err != nil {
		t.Fatalf("Accept = %v", err)
	}
}

func TestAcceptProvisioning(t *testing.T) {
	grant := []string{string(evidence.ResourceProvisioned)}
	before := fixedNow().Add(-time.Minute)
	unobserved, _ := evidence.NewUnobserved(evidence.ResourceProvisioned, evidence.SubjectRef{Kind: "configuration", Name: "db"},
		evidence.Insufficient, evidence.Provenance{Collector: "platform-adapter", DetectedAt: before})
	unobservedIn := func(env string) evidence.Observation {
		o, _ := evidence.NewUnobserved(evidence.ResourceProvisioned, evidence.SubjectRef{Kind: "configuration", Name: "db", Environment: env},
			evidence.Failed, evidence.Provenance{Collector: "platform-adapter", DetectedAt: before})
		return o
	}
	workload := evidence.NewWorkloadObserved(evidence.SubjectRef{Kind: "service", Name: "orders"}, "service",
		evidence.Provenance{Collector: "platform-adapter", DetectedAt: before})
	cases := []struct {
		name  string
		kinds []string
		set   evidence.EvidenceSet
		want  error
	}{
		{"configuration ref", grant, provisionedSet("ghcr.io/a/orders/production/db", before, provisioned("configuration", "db", "production")), nil},
		{"dependency", grant, provisionedSet("ghcr.io/a/orders/default/postgresql", before, provisioned("dependency", "postgresql", "")), nil},
		{"non-Observed outcome", grant, provisionedSet("ghcr.io/a/orders/default/db", before, unobserved), nil},
		{"non-Observed outcome in a declared environment", grant, provisionedSet("ghcr.io/a/orders/production/db", before, unobservedIn("production")), nil},
		{"non-Observed outcome in an undeclared environment", grant, provisionedSet("ghcr.io/a/orders/staging/db", before, unobservedIn("staging")), ErrInvalidEvidence},
		{"subject in the usage space", grant, provisionedSet("ghcr.io/a/orders/production/usage/configuration/db", before, provisioned("configuration", "db", "production")), ErrInvalidEvidence},
		{"unknown configuration", grant, provisionedSet("ghcr.io/a/orders/production/cache", before, provisioned("configuration", "cache", "production")), ErrInvalidEvidence},
		{"local-schema configuration", grant, provisionedSet("ghcr.io/a/orders/production/app", before, provisioned("configuration", "app", "production")), ErrInvalidEvidence},
		{"unknown dependency", grant, provisionedSet("ghcr.io/a/orders/default/redis", before, provisioned("dependency", "redis", "")), ErrInvalidEvidence},
		{"environment declared on an offering", grant, provisionedSet("ghcr.io/a/orders/pr-482/configuration/environment", before, provisioned("configuration", "environment", "pr-482")), nil},
		{"environment declared on no offering", grant, provisionedSet("ghcr.io/a/orders/production/configuration/environment", before, provisioned("configuration", "environment", "production")), ErrInvalidEvidence},
		{"unknown environment", grant, provisionedSet("ghcr.io/a/orders/staging/db", before, provisioned("configuration", "db", "staging")), ErrInvalidEvidence},
		{"mixed with WorkloadObserved", nil, provisionedSet("ghcr.io/a/orders/production/db", before, provisioned("configuration", "db", "production"), workload), evidenceenvelope.ErrKindNotAllowed},
		{"mixed, both kinds granted", append([]string{string(evidence.WorkloadObserved)}, grant...), provisionedSet("ghcr.io/a/orders/production/db", before, provisioned("configuration", "db", "production"), workload), ErrInvalidEvidence},
		{"empty set from a provisioning-only key", grant, provisionedSet("ghcr.io/a/orders/production/db", before), evidenceenvelope.ErrKindNotAllowed},
		{"key without the grant", nil, provisionedSet("ghcr.io/a/orders/production/db", before, provisioned("configuration", "db", "production")), evidenceenvelope.ErrKindNotAllowed},
		{"subject in another repository", grant, provisionedSet("ghcr.io/b/orders/production/db", before, provisioned("configuration", "db", "production")), ErrInvalidEvidence},
		{"subject prefix without a segment boundary", grant, provisionedSet("ghcr.io/a/orders-other/db", before, provisioned("configuration", "db", "production")), ErrInvalidEvidence},
		{"observedAt an hour after accept", grant, provisionedSet("ghcr.io/a/orders/production/db", fixedNow().Add(time.Hour), provisioned("configuration", "db", "production")), ErrInvalidEvidence},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a, priv := provisioningAcceptor(t, tc.kinds)
			rec, err := a.Accept(context.Background(), signedEnvelopeBytes(t, priv, 1, "e1", tc.set))
			if !errors.Is(err, tc.want) {
				t.Fatalf("Accept = %v, want %v", err, tc.want)
			}
			if err == nil && (rec.Compliance != "" || len(rec.Findings) != 0 || rec.Service != "orders") {
				t.Errorf("a provisioning record claims no compliance: %+v", rec)
			}
		})
	}
}

func TestHandleTargetsProvisioning(t *testing.T) {
	a, priv := provisioningAcceptor(t, []string{string(evidence.ResourceProvisioned), string(evidence.WorkloadObserved)})
	before := fixedNow().Add(-time.Minute)
	runtime := testEvidenceSet()
	runtime.ContractRef = ordersRef
	if _, err := a.Accept(context.Background(), signedEnvelopeBytes(t, priv, 1, "e1", runtime)); err != nil {
		t.Fatal(err)
	}
	h := NewHandler(a, nil, nil)
	mux := http.NewServeMux()
	h.Routes(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	var body TargetsResponse
	getJSON(t, srv.URL+TargetsPath, &body)
	if body.SchemaVersion != TargetsSchemaVersion || body.Provisioning != nil {
		t.Errorf("no provisioning records: schema %q, provisioning %+v, want v2 and none", body.SchemaVersion, body.Provisioning)
	}

	expires := fixedNow().Add(72 * time.Hour).UTC()
	objects := []evidence.ProvisionedObject{{Kind: "Certificate", Name: "orders/db-tls", Hash: "sha256:" + strings.Repeat("c", 64),
		Condition: evidence.ConditionReady, Status: evidence.ConditionTrue}}
	stated := evidence.NewResourceProvisioned(evidence.SubjectRef{Kind: "configuration", Name: "db"},
		evidence.ProvisionedObservation{Provider: "acme-db", ExternalRef: "orders-db", Phase: evidence.PhaseReady, Environment: "production",
			UsageNotReported: true, Mismatches: []string{"spec.storageGi"}, ExpiresAt: &expires, Reason: "renewal pending", Objects: objects,
			Status: map[string]string{"endpoints.dsn": "orders-db.acme.internal:5432"}},
		evidence.Provenance{Collector: "platform-adapter", DetectedAt: fixedNow().Add(-time.Minute)})
	set := provisionedSet("ghcr.io/a/orders/production/db", before, stated)
	if _, err := a.Accept(context.Background(), signedEnvelopeBytes(t, priv, 2, "e2", set)); err != nil {
		t.Fatal(err)
	}
	var raw map[string]json.RawMessage
	getJSON(t, srv.URL+TargetsPath, &raw)
	if p := string(raw["provisioning"]); p == "" || !strings.Contains(p, `"producerKeyId":"env-a-2026"`) {
		t.Errorf("provisioning DTO must name the key that signed it: %s", p)
	}
	getJSON(t, srv.URL+TargetsPath, &body)
	if body.SchemaVersion != TargetsSchemaVersionProvisioning {
		t.Errorf("schema = %q, want v3 with provisioning records", body.SchemaVersion)
	}
	if len(body.Targets) != 1 || body.Targets[0].Subject != "payments" {
		t.Errorf("a provisioning report is never a target: %+v", body.Targets)
	}
	want := ProvisioningDTO{Subject: "ghcr.io/a/orders/production/db", Service: "orders", Domain: "ghcr.io/a", Digest: "sha256:" + strings.Repeat("b", 64),
		ContractRef: ordersRef, Producer: "env-a", ProducerKeyID: "env-a-2026", Kind: "configuration", Name: "db", Environment: "production",
		Provider: "acme-db", ExternalRef: "orders-db", Phase: "Ready", Outcome: "Observed", EvidenceAt: before, AcceptedAt: fixedNow(),
		UsageNotReported: true, Mismatches: []string{"spec.storageGi"}, ExpiresAt: &expires, Reason: "renewal pending", Objects: objects,
		Status: map[string]string{"endpoints.dsn": "orders-db.acme.internal:5432"}}
	if len(body.Provisioning) != 1 || !reflect.DeepEqual(body.Provisioning[0], want) {
		t.Errorf("provisioning = %+v, want %+v", body.Provisioning, want)
	}

	assertSharedBudget(t, h, srv.URL)
}

// assertSharedBudget checks that targets and provisioning share one budget and
// one truncation flag (the provisioning record sorts first in the store).
func assertSharedBudget(t *testing.T, h *Handler, url string) {
	t.Helper()
	for _, tc := range []struct{ budget, targets, provisioning int }{{0, 0, 0}, {1, 0, 1}} {
		h.maxTargets = tc.budget
		var body TargetsResponse
		getJSON(t, url+TargetsPath, &body)
		if len(body.Targets) != tc.targets || len(body.Provisioning) != tc.provisioning || !body.Truncated {
			t.Errorf("budget %d: targets %d provisioning %d truncated %v", tc.budget, len(body.Targets), len(body.Provisioning), body.Truncated)
		}
	}
}

// scopedContract is a consumer in ghcr.io/a/orders that takes its "db"
// configuration from cfgRef and declares a ref-less external dependency.
func scopedContract(cfgRef string) contract.Contract {
	c := ordersContract()
	c.Configurations = []contract.Configuration{{Name: "db", Ref: cfgRef}}
	c.Dependencies = append(c.Dependencies, contract.Dependency{Name: "stripe", External: true, Version: "2024-06"})
	return c
}

// acceptScoped reports one Ready provisioning observation about subject
// (kind/name) from a key scoped to scope, against the consumer c.
func acceptScoped(t *testing.T, c contract.Contract, scope []string, kind, name string) error {
	t.Helper()
	pub, priv := testKeypair()
	trust := evidenceenvelope.MapTrustStore{keyID: evidenceenvelope.TrustEntry{
		PublicKey: pub, ProducerID: "env-a",
		AllowedObservationKinds: []string{string(evidence.ResourceProvisioned)},
		ProviderRepos:           scope,
	}}
	a := NewAcceptor(trust, fakeResolver{c: c}, NewMemoryStore(), fixedNow)
	set := provisionedSet("ghcr.io/a/orders/production/"+name, fixedNow().Add(-time.Minute), provisioned(kind, name, "production"))
	_, err := a.Accept(context.Background(), signedEnvelopeBytes(t, priv, 1, "e1", set))
	return err
}

var pgScope = []string{"ghcr.io/acme/platform/postgresql"}

func TestProviderScopeAcceptsOwnRepo(t *testing.T) {
	if err := acceptScoped(t, scopedContract("oci://ghcr.io/acme/platform/postgresql:16.1.0"), pgScope, "configuration", "db"); err != nil {
		t.Fatalf("own provider rejected: %v", err)
	}
}

func TestProviderScopeRejectsForeignRepo(t *testing.T) {
	err := acceptScoped(t, scopedContract("oci://ghcr.io/acme/platform/redis:7"), pgScope, "configuration", "db")
	if !errors.Is(err, ErrProviderNotAllowed) || !errors.Is(err, ErrInvalidEvidence) {
		t.Fatalf("foreign provider = %v, want ErrProviderNotAllowed inside ErrInvalidEvidence", err)
	}
	if !strings.Contains(err.Error(), "ghcr.io/acme/platform/redis") {
		t.Errorf("the server-log detail names no repository: %v", err)
	}
}

func TestProviderScopeSegmentBoundary(t *testing.T) {
	digest := "@sha256:" + strings.Repeat("d", 64)
	cases := []struct {
		ref  string
		want error
	}{
		{"oci://ghcr.io/acme/platform/postgresql-evil:16", ErrProviderNotAllowed},
		{"oci://ghcr.io/acme/platform/postgresql" + digest, nil},
		{"oci://ghcr.io/acme/platform/postgresql:16" + digest, nil},
		{"oci://ghcr.io/acme/platform/postgresql", nil},
		{"oci://ghcr.io/acme/platform/postgresql/sub:1", nil},
	}
	for _, tc := range cases {
		if err := acceptScoped(t, scopedContract(tc.ref), pgScope, "configuration", "db"); !errors.Is(err, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.ref, err, tc.want)
		}
	}
}

func TestProviderScopeRejectsLocalPathRef(t *testing.T) {
	for _, ref := range []string{"../postgresql", "ghcr.io/acme/platform/postgresql"} {
		err := acceptScoped(t, scopedContract(ref), pgScope, "configuration", "db")
		if !errors.Is(err, ErrProviderNotAllowed) {
			t.Errorf("%q: got %v, want ErrProviderNotAllowed", ref, err)
		}
	}
}

func TestProviderScopeRejectsRefLessDependency(t *testing.T) {
	err := acceptScoped(t, scopedContract("oci://ghcr.io/acme/platform/postgresql:16"), pgScope, "dependency", "stripe")
	if !errors.Is(err, ErrProviderNotAllowed) {
		t.Fatalf("ref-less dependency = %v, want ErrProviderNotAllowed", err)
	}
	if !strings.Contains(err.Error(), "no provider repository") {
		t.Errorf("detail = %v", err)
	}
}

func TestProviderScopeUnscopedUnchanged(t *testing.T) {
	cases := []struct{ ref, kind, name string }{
		{"oci://ghcr.io/acme/platform/redis:7", "configuration", "db"},
		{"oci://ghcr.io/acme/platform/postgresql-evil:16", "configuration", "db"},
		{"../postgresql", "configuration", "db"},
		{"oci://ghcr.io/acme/platform/postgresql:16", "dependency", "stripe"},
	}
	for _, tc := range cases {
		if err := acceptScoped(t, scopedContract(tc.ref), nil, tc.kind, tc.name); err != nil {
			t.Errorf("%s %s (%s): unscoped key rejected: %v", tc.kind, tc.name, tc.ref, err)
		}
	}
}

func TestProviderScopeMultiplePrefixes(t *testing.T) {
	scope := []string{"ghcr.io/acme/platform/redis", "ghcr.io/acme/platform/postgresql"}
	if err := acceptScoped(t, scopedContract("oci://ghcr.io/acme/platform/postgresql:16"), scope, "configuration", "db"); err != nil {
		t.Errorf("second prefix: %v", err)
	}
	// The consumer's dependency postgresql refs ghcr.io/platform/postgresql, under neither prefix.
	if err := acceptScoped(t, scopedContract("oci://ghcr.io/acme/platform/postgresql:16"), scope, "dependency", "postgresql"); !errors.Is(err, ErrProviderNotAllowed) {
		t.Errorf("dependency outside every prefix: %v", err)
	}
	if err := acceptScoped(t, scopedContract("oci://ghcr.io/acme/platform/postgresql:16"), append(scope, "ghcr.io/platform"), "dependency", "postgresql"); err != nil {
		t.Errorf("dependency under a registry-path prefix: %v", err)
	}
}

func TestClassifyProviderNotAllowed(t *testing.T) {
	err := fmt.Errorf("%w: observation[0]: %w: configuration \"db\" refers to ghcr.io/acme/platform/redis, outside [ghcr.io/acme/platform/postgresql]", ErrInvalidEvidence, ErrProviderNotAllowed)
	status, code, msg := classifyAcceptError(err)
	if status != http.StatusForbidden || code != "provider_not_allowed" {
		t.Fatalf("got (%d,%q), want (403,provider_not_allowed)", status, code)
	}
	if strings.Contains(msg, "ghcr.io") || strings.Contains(msg, "redis") || strings.Contains(msg, "postgresql") {
		t.Errorf("message leaks the repository: %q", msg)
	}
}

func TestRepoUnder(t *testing.T) {
	cases := []struct {
		repo     string
		prefixes []string
		want     bool
	}{
		{"ghcr.io/acme/svc", []string{"ghcr.io/acme"}, true},
		{"ghcr.io/acme", []string{"ghcr.io/acme"}, true},
		{"ghcr.io/acme-attacker/svc", []string{"ghcr.io/acme"}, false},
		{"ghcr.io/acme/svc", []string{"ghcr.io/other", "ghcr.io/acme/svc"}, true},
		{"ghcr.io/acme/svc", nil, false},
		{"ghcr.io/acme/svc", []string{"ghcr.io/acme/svc/sub"}, false},
	}
	for _, tc := range cases {
		if got := repoUnder(tc.repo, tc.prefixes); got != tc.want {
			t.Errorf("repoUnder(%q, %v) = %v, want %v", tc.repo, tc.prefixes, got, tc.want)
		}
	}
}

func TestProviderScopedKindsIsACopy(t *testing.T) {
	got := ProviderScopedKinds()
	if len(got) != 2 || got[0] != evidence.ResourceProvisioned || got[1] != evidence.ResourceUsage {
		t.Fatalf("ProviderScopedKinds = %v", got)
	}
	got[0] = evidence.WorkloadObserved
	if ProviderScopedKinds()[0] != evidence.ResourceProvisioned {
		t.Error("mutating the returned slice changed the scoped kinds")
	}
}

func TestProducersEndpointListsAdapters(t *testing.T) {
	ts := evidenceenvelope.MapTrustStore{
		"k-prov":   {ProducerID: "crossplane", AllowedObservationKinds: []string{string(evidence.ResourceProvisioned), string(evidence.ResourceUsage)}},
		"k-prov-2": {ProducerID: "crossplane", AllowedObservationKinds: []string{string(evidence.ResourceUsage)}},
		"k-free":   {AllowedObservationKinds: []string{string(evidence.ResourceUsage)}},
		"k-team":   {ProducerID: "team"},
	}
	want := []ProducerAdapter{
		{Producer: "crossplane", Kinds: []string{"ResourceProvisioned", "ResourceUsage"}},
		{Producer: "key k-free", Kinds: []string{"ResourceUsage"}},
	}
	if got := ReportingAdapters(ts); !reflect.DeepEqual(got, want) {
		t.Fatalf("adapters = %+v", got)
	}
	for _, tc := range []struct {
		adapters []ProducerAdapter
		body     string
	}{
		{nil, `{"producers":["env-a"]}`},
		{want, `{"producers":["env-a"],"adapters":[{"producer":"crossplane","kinds":["ResourceProvisioned","ResourceUsage"]},{"producer":"key k-free","kinds":["ResourceUsage"]}]}`},
	} {
		mux := http.NewServeMux()
		NewHandler(nil, []string{"env-a"}, nil).WithAdapters(tc.adapters).Routes(mux)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/evidence/v1/producers", nil))
		if got := strings.TrimSpace(rec.Body.String()); got != tc.body {
			t.Errorf("body = %s, want %s", got, tc.body)
		}
	}
}

const inferredStripe = "oci://ghcr.io/acme/pacto-inferred/stripe:0.0.2"

// TestProviderScopeRejectsInferredRepository: a scope that covers the
// inferred contract still never lets provisioning anchor on it (D7).
func TestProviderScopeRejectsInferredRepository(t *testing.T) {
	err := acceptScoped(t, scopedContract(inferredStripe), []string{"ghcr.io/acme"}, "configuration", "db")
	if !errors.Is(err, ErrProviderNotAllowed) || !strings.Contains(err.Error(), "claim the external first") {
		t.Fatalf("inferred provider = %v, want ErrProviderNotAllowed", err)
	}
}

// TestUnscopedKeyRejectsInferredProvider: an unscoped key is refused too.
func TestUnscopedKeyRejectsInferredProvider(t *testing.T) {
	if err := acceptScoped(t, scopedContract(inferredStripe), nil, "configuration", "db"); !errors.Is(err, ErrProviderNotAllowed) {
		t.Fatalf("unscoped inferred provider = %v, want ErrProviderNotAllowed", err)
	}
}

func TestClassifyAcceptErrorExtensionNotAllowed(t *testing.T) {
	status, code, _ := classifyAcceptError(fmt.Errorf("verify: %w", evidenceenvelope.ErrExtensionNotAllowed))
	if status != http.StatusUnauthorized || code != "unauthorized_producer" {
		t.Errorf("classify = %d %s, want 401 unauthorized_producer", status, code)
	}
}

// TestAdmittedRecordsOnRead: a record read back is used only when its key
// is trusted now, names its producer and may report on its contract
// repository, and it is no contribution; its target is kept apart per
// contract repository (sec-c p12 F25).
func TestAdmittedRecordsOnRead(t *testing.T) {
	ref := "oci://ghcr.io/acme/team-a/orders@sha256:" + strings.Repeat("a", 64)
	rec := func(keyID, producer, contractRef string) Record {
		return Record{Envelope: evidenceenvelope.Envelope{Producer: evidenceenvelope.Producer{ID: producer, KeyID: keyID},
			EvidenceSet: evidence.EvidenceSet{ContractRef: contractRef, Subject: evidence.SubjectRef{Name: "orders"}}}}
	}
	trust := evidenceenvelope.MapTrustStore{
		"k-a":   {ProducerID: "ci-a", ContractRepos: []string{"ghcr.io/acme/team-a"}},
		"k-b":   {ProducerID: "ci-b", ContractRepos: []string{"ghcr.io/acme/team-b"}},
		"k-any": {},
	}
	for name, c := range map[string]struct {
		r  Record
		ok bool
	}{
		"in scope":         {rec("k-a", "ci-a", ref), true},
		"unbound key":      {rec("k-any", "whoever", ref), true},
		"another repo":     {rec("k-b", "ci-b", ref), false},
		"another producer": {rec("k-a", "ci-b", ref), false},
		"untrusted key":    {rec("k-gone", "ci-a", ref), false},
		"a contribution":   {rec("k-any", "x", "oci://ghcr.io/acme/"+contract.InferredRepository+"/orders@sha256:"+strings.Repeat("a", 64)), false},
	} {
		if Admitted(trust, c.r) != c.ok {
			t.Errorf("%s: admitted %v", name, !c.ok)
		}
	}
	other := rec("k-a", "ci-a", "oci://ghcr.io/acme/team-b/orders@sha256:"+strings.Repeat("a", 64))
	if TargetKey(rec("k-a", "ci-a", ref)) == TargetKey(other) {
		t.Fatal("one target name in two repositories shares a key")
	}
}

// TestCanonicalContractRef: a tag-plus-digest reference, as Flux stamps a
// published artifact's contract, signs as repo@digest, the only form the
// evidence store accepts; the digest stays authoritative and the tag is
// dropped. Anything else passes through unchanged, for the policy to judge.
func TestCanonicalContractRef(t *testing.T) {
	dig := "@sha256:" + strings.Repeat("a", 64)
	for in, want := range map[string]string{
		"oci://10.96.0.1:5000/acme/invoices:0.10.0" + dig: "oci://10.96.0.1:5000/acme/invoices" + dig,
		"oci://ghcr.io/acme/invoices" + dig:               "oci://ghcr.io/acme/invoices" + dig,
		"oci://localhost:5000/invoices" + dig:             "oci://localhost:5000/invoices" + dig,
		"oci://ghcr.io/acme/invoices:1.0":                 "oci://ghcr.io/acme/invoices:1.0",
		"ghcr.io/acme/invoices:1.0" + dig:                 "ghcr.io/acme/invoices:1.0" + dig,
		"":                                                "",
	} {
		if got := CanonicalContractRef(in); got != want {
			t.Errorf("CanonicalContractRef(%q) = %q, want %q", in, got, want)
		}
	}
}
