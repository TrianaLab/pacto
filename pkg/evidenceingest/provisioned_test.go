package evidenceingest

import (
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/evidenceenvelope"
)

// TestProvisionedReaderReadsTheTargets: the reports come from the Evidence
// Server's targets projection; a server that reads in part says why.
func TestProvisionedReaderReadsTheTargets(t *testing.T) {
	digest := "sha256:" + strings.Repeat("a", 64)
	body := TargetsResponse{SchemaVersion: TargetsSchemaVersionExtensions, Targets: []TargetDTO{},
		Health: SourceHealth{Status: HealthReady}, Provisioning: []ProvisioningDTO{{Subject: "s", Service: "invoices",
			ContractRef: "oci://r/invoices@" + digest, Producer: "crossplane-adapter", Kind: "dependency", Name: "xpostgresql"}}}
	raw := []byte(nil)
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path != TargetsPath {
			http.NotFound(rw, r)
			return
		}
		_, _ = rw.Write(raw)
	}))
	defer srv.Close()
	read := ProvisionedReader(srv.Client(), srv.URL+"/")
	raw, _ = json.Marshal(body)
	if raws, why := read(t.Context()); len(raws) != 1 || raws[0].Service != "invoices" || !raws[0].Verified || why != "" {
		t.Fatalf("complete: %+v %q", raws, why)
	}
	body.Truncated = true
	raw, _ = json.Marshal(body)
	if raws, why := read(t.Context()); len(raws) != 1 || !strings.Contains(why, "truncated") {
		t.Fatalf("partial: %+v %q", raws, why)
	}
	// Two servers: both servers' reports, and why each reads in part.
	two := ProvisionedReader(srv.Client(), srv.URL, srv.URL+"/x")
	if raws, why := two(t.Context()); len(raws) != 1 || !strings.Contains(why, "truncated") || !strings.Contains(why, "could not be read") {
		t.Fatalf("two: %+v %q", raws, why)
	}
}

// TestProvisionedReaderUnreadable: a server that cannot be read or answers
// garbage reads nothing, with why.
func TestProvisionedReaderUnreadable(t *testing.T) {
	status, raw := http.StatusOK, []byte("{")
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		rw.WriteHeader(status)
		_, _ = rw.Write(raw)
	}))
	defer srv.Close()
	read := ProvisionedReader(srv.Client(), srv.URL)
	if raws, why := read(t.Context()); raws != nil || !strings.Contains(why, "cannot read") {
		t.Fatalf("garbage: %+v %q", raws, why)
	}
	status = http.StatusServiceUnavailable
	if raws, why := read(t.Context()); raws != nil || !strings.Contains(why, "status 503") {
		t.Fatalf("unavailable: %+v %q", raws, why)
	}
	unreachable := ProvisionedReader(srv.Client(), "http://127.0.0.1:0")
	if raws, why := unreachable(t.Context()); raws != nil || !strings.Contains(why, "could not be read") {
		t.Fatalf("unreachable: %+v %q", raws, why)
	}
	if raws, why := ProvisionedReader(srv.Client(), "::")(t.Context()); raws != nil || why == "" {
		t.Fatalf("bad url: %+v %q", raws, why)
	}
	if ProvisionedReader(srv.Client()) != nil {
		t.Fatal("no url reads reports")
	}
}

// signedReport is env-a's signed provisioning report of orders' db in
// production, with no expiry, as a provider adapter signs one.
func signedReport(t *testing.T, priv ed25519.PrivateKey, seq uint64) evidenceenvelope.Envelope {
	t.Helper()
	obs := evidence.NewResourceProvisioned(evidence.SubjectRef{Kind: "configuration", Name: "db"},
		evidence.ProvisionedObservation{Provider: "acme-db", Phase: evidence.PhaseReady, Environment: "production",
			Status: map[string]string{"endpoints.otlp": "https://otlp.example.io:443"}},
		evidence.Provenance{Collector: "platform-adapter", DetectedAt: fixedNow()})
	env, err := evidenceenvelope.Sign(evidenceenvelope.Envelope{ID: "e" + string(rune('0'+seq)), Producer: evidenceenvelope.Producer{ID: "env-a", KeyID: keyID},
		Sequence: seq, IssuedAt: fixedNow(), EvidenceSet: provisionedSet("ghcr.io/a/orders/production/db", fixedNow(), obs)}, priv)
	if err != nil {
		t.Fatal(err)
	}
	return env
}

// reportsServer serves body at ReportsPath.
func reportsServer(t *testing.T, body *ReportsResponse) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path != ReportsPath {
			http.NotFound(rw, r)
			return
		}
		_ = json.NewEncoder(rw).Encode(body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// TestVerifiedProvisionedReaderVerifiesHere: a report reads only when its
// envelope verifies under the reader's own trust and is accepted against the
// contract the reader resolves; the service it names is that contract's.
// An untrusted key, a tampered envelope, an unsigned one and a runtime
// report are ignored.
func TestVerifiedProvisionedReaderVerifiesHere(t *testing.T) {
	pub, priv := testKeypair()
	_, untrusted := testKeypair2()
	trust := evidenceenvelope.MapTrustStore{keyID: evidenceenvelope.TrustEntry{PublicKey: pub, ProducerID: "env-a",
		AllowedObservationKinds: []string{string(evidence.ResourceProvisioned), string(evidence.WorkloadObserved)}}}
	tampered := signedReport(t, priv, 3)
	tampered.EvidenceSet.Observations[0].Value = json.RawMessage(strings.Replace(string(tampered.EvidenceSet.Observations[0].Value),
		"otlp.example.io", "forged.example.io", 1))
	unsigned := signedReport(t, priv, 4)
	unsigned.Signature = nil
	runtime, _ := evidenceenvelope.Sign(evidenceenvelope.Envelope{ID: "r1", Producer: evidenceenvelope.Producer{ID: "env-a", KeyID: keyID},
		Sequence: 5, IssuedAt: fixedNow(), EvidenceSet: testEvidenceSet()}, priv)
	body := &ReportsResponse{Health: SourceHealth{Status: HealthReady},
		Envelopes: []evidenceenvelope.Envelope{signedReport(t, priv, 1), signedReport(t, untrusted, 2), tampered, unsigned, runtime}}
	srv := reportsServer(t, body)
	trusted := func() (evidenceenvelope.TrustStore, error) { return trust, nil }
	read := VerifiedProvisionedReader(srv.Client(), trusted, fakeResolver{c: ordersContract()}, srv.URL)
	raws, why := read(t.Context())
	if len(raws) != 1 || why != "" || !raws[0].Verified || raws[0].Service != "orders" || raws[0].Environment != "production" ||
		raws[0].Name != "db" || raws[0].Status["endpoints.otlp"] != "https://otlp.example.io:443" {
		t.Fatalf("raws %+v, why %q", raws, why)
	}
}

// TestVerifiedProvisionedReaderReadsInPart: an unresolvable contract, a
// truncated body, an unreadable trust and an unreadable or foreign server
// each read nothing more than they can vouch for, and say why.
func TestVerifiedProvisionedReaderReadsInPart(t *testing.T) {
	pub, priv := testKeypair()
	trust := evidenceenvelope.MapTrustStore{keyID: evidenceenvelope.TrustEntry{PublicKey: pub, ProducerID: "env-a",
		AllowedObservationKinds: []string{string(evidence.ResourceProvisioned)}}}
	body := &ReportsResponse{Health: SourceHealth{Status: HealthReady}, Envelopes: []evidenceenvelope.Envelope{signedReport(t, priv, 1)}}
	srv := reportsServer(t, body)
	trusted := func() (evidenceenvelope.TrustStore, error) { return trust, nil }
	read := VerifiedProvisionedReader(srv.Client(), trusted, fakeResolver{c: ordersContract()}, srv.URL)
	// A contract that cannot be resolved here accepts nothing.
	if raws, _ := VerifiedProvisionedReader(srv.Client(), trusted, fakeResolver{err: errors.New("down")}, srv.URL)(t.Context()); raws != nil {
		t.Fatalf("unresolved: %+v", raws)
	}
	// A truncated body reads in part.
	body.Truncated = true
	if raws, why := read(t.Context()); len(raws) != 1 || !strings.Contains(why, "truncated") {
		t.Fatalf("truncated: %+v %q", raws, why)
	}
	// A trust that cannot be read reads nothing, and says so.
	broken := VerifiedProvisionedReader(srv.Client(), func() (evidenceenvelope.TrustStore, error) { return nil, errors.New("gone") },
		fakeResolver{}, srv.URL)
	if raws, why := broken(t.Context()); raws != nil || !strings.Contains(why, "evidence trust could not be read (gone)") {
		t.Fatalf("broken trust: %+v %q", raws, why)
	}
	// A server that cannot be read, or answers what Pacto cannot read.
	if raws, why := VerifiedProvisionedReader(srv.Client(), trusted, fakeResolver{}, srv.URL+"/x")(t.Context()); raws != nil || !strings.Contains(why, "could not be read") {
		t.Fatalf("unreadable: %+v %q", raws, why)
	}
	garbage := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) { _, _ = rw.Write([]byte(`{"verified":true}`)) }))
	defer garbage.Close()
	if raws, why := VerifiedProvisionedReader(srv.Client(), trusted, fakeResolver{}, garbage.URL)(t.Context()); raws != nil || !strings.Contains(why, "cannot read") {
		t.Fatalf("garbage: %+v %q", raws, why)
	}
	if VerifiedProvisionedReader(srv.Client(), trusted, fakeResolver{}) != nil {
		t.Fatal("no url reads reports")
	}
	if (acceptAll{}).List(t.Context()).Records != nil {
		t.Fatal("acceptAll holds nothing")
	}
}

// TestHandlerReports: GET ReportsPath serves the signed envelopes of the
// resource reports alone, bounded, and refuses a store nobody could read.
func TestHandlerReports(t *testing.T) {
	_, priv := testKeypair()
	recs := []Record{{Envelope: signedReport(t, priv, 1)}, {Envelope: evidenceenvelope.Envelope{EvidenceSet: testEvidenceSet()}},
		{Envelope: signedReport(t, priv, 2)}}
	store := healthStore{recs: recs, health: SourceHealth{Status: HealthReady}}
	h := NewHandler(NewAcceptor(evidenceenvelope.MapTrustStore{}, fakeResolver{}, store, fixedNow), nil, nil)
	h.maxTargets = 1
	mux := http.NewServeMux()
	h.Routes(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	var body ReportsResponse
	getJSON(t, srv.URL+ReportsPath, &body)
	if len(body.Envelopes) != 1 || body.Envelopes[0].ID != recs[0].Envelope.ID || !body.Truncated {
		t.Fatalf("body %+v", body)
	}
	down := NewHandler(NewAcceptor(evidenceenvelope.MapTrustStore{}, fakeResolver{}, healthStore{health: SourceHealth{Status: HealthUnavailable}}, fixedNow), nil, nil)
	mux = http.NewServeMux()
	down.Routes(mux)
	srv2 := httptest.NewServer(mux)
	defer srv2.Close()
	expectGET(t, srv2.URL+ReportsPath, http.StatusServiceUnavailable)
}
