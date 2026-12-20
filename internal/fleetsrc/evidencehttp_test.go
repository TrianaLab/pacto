package fleetsrc

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/evidenceingest"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// targetsJSON is a full v2 DTO: identity, contract linkage, full findings,
// freshness, provenance and a registry every configured subject was read from.
const targetsJSON = `{"schemaVersion":"pacto.dev/evidence-source/v2","generatedAt":"2026-07-29T12:00:00Z","health":{"status":"ready","subjects":1,"failedSubjects":0,"invalidArtifacts":0},"truncated":false,"targets":[{"subject":"payments-prod-01","service":"payments","domain":"ghcr.io/acme","digest":"sha256:abc","producer":"prod-eu","producerKeyId":"k1","compliance":"Compliant","coverage":{"evaluated":3,"required":5},"findings":[{}],"contractRef":"oci://ghcr.io/acme/payments@sha256:abc","evidenceAt":"2026-07-29T11:00:00Z","acceptedAt":"2026-07-29T11:05:00Z"}]}`

func serveJSON(t *testing.T, payload string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == evidenceingest.ProducersPath {
			http.NotFound(w, r) // a server that predates /producers
			return
		}
		_, _ = w.Write([]byte(payload))
	}))
}

func TestEvidenceHTTPSource_IDKind(t *testing.T) {
	if s := NewEvidenceHTTPSource("", ""); s.ID() != "evidence-http" || s.Kind() != "evidence-http" {
		t.Errorf("defaults wrong: id=%q kind=%q", s.ID(), s.Kind())
	}
	if NewEvidenceHTTPSource("prod", "").ID() != "prod" {
		t.Error("custom id not honored")
	}
}

// collectOneTarget serves the full v2 DTO and returns its single mapped target,
// asserting the healthy-store shape (no forced state, exactly one target). Kept
// small so the per-aspect tests below stay low-complexity.
func collectOneTarget(t *testing.T) fleet.RawTarget {
	t.Helper()
	srv := serveJSON(t, targetsJSON)
	defer srv.Close()
	col, err := NewEvidenceHTTPSource("evidence-http", srv.URL).Collect(context.Background())
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if col.State != nil {
		t.Errorf("healthy store should not force a source state: %+v", col.State)
	}
	if len(col.Targets) != 1 {
		t.Fatalf("targets = %d, want 1", len(col.Targets))
	}
	return col.Targets[0]
}

func TestEvidenceHTTPSource_Collect(t *testing.T) {
	tgt := collectOneTarget(t)
	// Name is the operational target (subject); Service/Domain are the resolved
	// logical identity — Service is NOT inferred from Subject.
	if tgt.Scope != "prod-eu" || tgt.Kind != "external" || tgt.Name != "payments-prod-01" {
		t.Errorf("identity wrong: %+v", tgt)
	}
	if tgt.Service != "payments" || tgt.Domain != "ghcr.io/acme" {
		t.Errorf("resolved service/domain wrong: service=%q domain=%q", tgt.Service, tgt.Domain)
	}
	if tgt.Compliance != "Compliant" {
		t.Errorf("compliance = %q, want Compliant", tgt.Compliance)
	}
	if tgt.Coverage == nil || tgt.Coverage.Evaluated != 3 || tgt.Coverage.Required != 5 {
		t.Errorf("coverage wrong: %+v", tgt.Coverage)
	}
}

// TestEvidenceHTTPSource_Collect_FaithfulProjection proves the consumer keeps the
// full record — findings, contract linkage and both timestamps — not a summary.
func TestEvidenceHTTPSource_Collect_FaithfulProjection(t *testing.T) {
	tgt := collectOneTarget(t)
	if len(tgt.Findings) != 1 {
		t.Errorf("findings not reconstructed: %+v", tgt.Findings)
	}
	if tgt.ResolvedRef != "oci://ghcr.io/acme/payments@sha256:abc" || tgt.Digest != "sha256:abc" {
		t.Errorf("contract linkage lost: ref=%q digest=%q", tgt.ResolvedRef, tgt.Digest)
	}
	if tgt.EvidenceAt == nil || tgt.EvidenceAt.Year() != 2026 {
		t.Errorf("evidenceAt wrong: %v", tgt.EvidenceAt)
	}
	if tgt.ReconciledAt == nil || tgt.ReconciledAt.Year() != 2026 {
		t.Errorf("acceptedAt→reconciledAt wrong: %v", tgt.ReconciledAt)
	}
}

func TestEvidenceHTTPSource_Collect_SchemaMismatch(t *testing.T) {
	// v1 was the bucket-backed DTO. A server still speaking it has a different
	// health model, so reading it as v2 would silently invent readiness.
	srv := serveJSON(t, `{"schemaVersion":"pacto.dev/evidence-source/v1","targets":[]}`)
	defer srv.Close()
	if _, err := NewEvidenceHTTPSource("evidence-http", srv.URL).Collect(context.Background()); err == nil {
		t.Fatal("a mismatched schema version must be an error, not a silent read")
	}
}

func TestEvidenceHTTPSource_Collect_UnknownField(t *testing.T) {
	srv := serveJSON(t, `{"schemaVersion":"pacto.dev/evidence-source/v2","targets":[],"surprise":true}`)
	defer srv.Close()
	if _, err := NewEvidenceHTTPSource("evidence-http", srv.URL).Collect(context.Background()); err == nil {
		t.Fatal("strict decode must reject an unknown field")
	}
}

func TestEvidenceHTTPSource_Collect_InvalidCompliance(t *testing.T) {
	srv := serveJSON(t, `{"schemaVersion":"pacto.dev/evidence-source/v2","health":{"status":"ready","subjects":1},"targets":[{"subject":"payments","producer":"prod-eu","compliance":"Bogus","coverage":{},"evidenceAt":"2026-07-29T11:00:00Z","acceptedAt":"2026-07-29T11:00:00Z"}]}`)
	defer srv.Close()
	col, err := NewEvidenceHTTPSource("evidence-http", srv.URL).Collect(context.Background())
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if len(col.Targets) != 0 {
		t.Errorf("a target with unknown compliance must be dropped, got %d", len(col.Targets))
	}
	if !hasLimitationCode(col.Limitations, fleet.LimitationSourceRecordInvalid) {
		t.Errorf("dropped record must surface a limitation: %+v", col.Limitations)
	}
}

func TestEvidenceHTTPSource_Collect_Degraded(t *testing.T) {
	cases := map[string]string{
		"status":           `"health":{"status":"partial","subjects":2}`,
		"failedSubjects":   `"health":{"status":"ready","subjects":2,"failedSubjects":1}`,
		"invalidArtifacts": `"health":{"status":"ready","subjects":2,"invalidArtifacts":2}`,
		"truncated":        `"health":{"status":"ready","subjects":1},"truncated":true`,
	}
	for name, health := range cases {
		t.Run(name, func(t *testing.T) {
			payload := `{"schemaVersion":"pacto.dev/evidence-source/v2",` + health + `,"targets":[{"subject":"payments","producer":"prod-eu","compliance":"Compliant","coverage":{},"evidenceAt":"2026-07-29T11:00:00Z","acceptedAt":"2026-07-29T11:00:00Z"}]}`
			srv := serveJSON(t, payload)
			defer srv.Close()
			col, err := NewEvidenceHTTPSource("evidence-http", srv.URL).Collect(context.Background())
			if err != nil {
				t.Fatalf("Collect: %v", err)
			}
			// Usable targets are still kept — degraded means partial, not empty.
			if len(col.Targets) != 1 {
				t.Errorf("degraded source should still keep usable targets, got %d", len(col.Targets))
			}
			if !hasLimitationCode(col.Limitations, fleet.LimitationSourcePartial) {
				t.Errorf("degraded source must surface SOURCE_PARTIAL: %+v", col.Limitations)
			}
			// The snapshot is what consumers read, so assert the state THERE rather
			// than the collection field that produces it: a degraded source is partial
			// AND it just answered, so it still has both freshness timestamps.
			st := buildOneSourceState(t, &staticSource{id: "evidence-http", kind: "evidence-http", col: col})
			if st.Status != fleet.SourcePartial {
				t.Errorf("degraded source must be SourcePartial: %+v", st)
			}
			if st.LastSuccessfulSync == nil || st.ObservedAt == nil {
				t.Errorf("a source that just answered has synced: state = %+v, want both timestamps set", st)
			}
		})
	}
}

// The consumer reports the server's OWN summary of the server's own health, not
// a second phrasing of it. A store that could neither read some subjects nor
// parse some artifacts says both; the mirrored copy here had drifted to a switch
// that returned on the first count and silently dropped the other, so a consumer
// was told about one half of a two-part failure.
func TestEvidenceHTTPSource_Collect_DegradedReasonIsTheServersOwn(t *testing.T) {
	health := evidenceingest.SourceHealth{Status: "partial", Subjects: 4, FailedSubjects: 1, InvalidArtifacts: 2}
	payload, err := json.Marshal(evidenceingest.TargetsResponse{
		SchemaVersion: evidenceingest.TargetsSchemaVersion,
		Health:        health,
	})
	if err != nil {
		t.Fatal(err)
	}
	srv := serveJSON(t, string(payload))
	defer srv.Close()
	col, err := NewEvidenceHTTPSource("evidence-http", srv.URL).Collect(context.Background())
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if len(col.Limitations) != 1 {
		t.Fatalf("want one SOURCE_PARTIAL limitation, got %+v", col.Limitations)
	}
	if got := col.Limitations[0].Message; got != health.Reason() {
		t.Errorf("limitation message = %q, want the server's own reason %q", got, health.Reason())
	}
}

// staticSource replays an already-collected collection through [fleet.Build], so
// a test can assert the SourceState the snapshot actually carries.
type staticSource struct {
	id, kind string
	col      *fleet.Collection
}

func (s *staticSource) ID() string   { return s.id }
func (s *staticSource) Kind() string { return s.kind }
func (s *staticSource) Collect(context.Context) (*fleet.Collection, error) {
	return s.col, nil
}

func buildOneSourceState(t *testing.T, src fleet.Source) fleet.SourceState {
	t.Helper()
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, src)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if len(snap.Sources) != 1 {
		t.Fatalf("sources = %d, want 1", len(snap.Sources))
	}
	return snap.Sources[0]
}

func hasLimitationCode(ls []fleet.Limitation, code string) bool {
	for _, l := range ls {
		if l.Code == code {
			return true
		}
	}
	return false
}

func TestEvidenceHTTPSource_Collect_Non200(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	if _, err := NewEvidenceHTTPSource("evidence-http", srv.URL).Collect(context.Background()); err == nil {
		t.Fatal("expected an error for a non-200 response")
	}
}

func TestEvidenceHTTPSource_Collect_TransportError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	srv.Close() // closed server → connection refused

	if _, err := NewEvidenceHTTPSource("evidence-http", srv.URL).Collect(context.Background()); err == nil {
		t.Fatal("expected a transport error against a closed server")
	}
}

func TestEvidenceHTTPSource_Collect_BadURL(t *testing.T) {
	// A control character makes request construction fail before any transport.
	if _, err := NewEvidenceHTTPSource("evidence-http", "http://\x7f").Collect(context.Background()); err == nil {
		t.Fatal("expected a request-construction error for a bad URL")
	}
}

func TestEvidenceHTTPSource_Collect_MalformedJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("{not json"))
	}))
	defer srv.Close()

	if _, err := NewEvidenceHTTPSource("evidence-http", srv.URL).Collect(context.Background()); err == nil {
		t.Fatal("expected a decode error for a malformed body")
	}
}

func TestEvidenceHTTPSource_Collect_ContextCancelled(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(targetsJSON))
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := NewEvidenceHTTPSource("evidence-http", srv.URL).Collect(ctx); err == nil {
		t.Fatal("expected a context-cancellation error")
	}
}

// A v3 body is v2 plus provisioning records: the reader accepts both versions.
func TestEvidenceHTTPSource_Collect_ProvisioningSchema(t *testing.T) {
	payload, err := json.Marshal(evidenceingest.TargetsResponse{
		SchemaVersion: evidenceingest.TargetsSchemaVersionProvisioning,
		Health:        evidenceingest.SourceHealth{Status: evidenceingest.HealthReady},
		Targets:       []evidenceingest.TargetDTO{},
		Provisioning:  []evidenceingest.ProvisioningDTO{{Subject: "ghcr.io/a/orders/default/db", Service: "orders", Kind: "configuration", Name: "db", Outcome: "Observed"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	srv := serveJSON(t, string(payload))
	defer srv.Close()
	col, err := NewEvidenceHTTPSource("evidence-http", srv.URL).Collect(context.Background())
	if err != nil {
		t.Fatalf("a v3 body must be accepted: %v", err)
	}
	if len(col.Provisioning) != 1 {
		t.Fatalf("provisioning = %+v", col.Provisioning)
	}
	if p := col.Provisioning[0]; p.Service != "orders" || p.Kind != "configuration" || p.Name != "db" || p.Outcome != "Observed" || !p.Verified || p.AcceptedAt == nil {
		t.Errorf("provisioning record = %+v", p)
	}
}

// Each DTO becomes a verified raw record carrying the server's accept time and
// the producer; a missing digest falls back to the contract ref's, and the
// record keeps the contract ref the producer signed.
func TestEvidenceHTTPSource_Collect_ProvisioningMapped(t *testing.T) {
	at, accepted := time.Date(2026, 7, 29, 9, 0, 0, 0, time.UTC), time.Date(2026, 7, 29, 9, 1, 0, 0, time.UTC)
	payload, err := json.Marshal(evidenceingest.TargetsResponse{
		SchemaVersion: evidenceingest.TargetsSchemaVersionProvisioning,
		Health:        evidenceingest.SourceHealth{Status: evidenceingest.HealthReady},
		Targets:       []evidenceingest.TargetDTO{},
		Provisioning: []evidenceingest.ProvisioningDTO{{
			Subject: "ghcr.io/a/orders/production/db", Service: "orders", Domain: "ghcr.io/a", ContractRef: "oci://ghcr.io/a/orders@sha256:abc",
			Producer: "platform-adapter", ProducerKeyID: "adapter-key", Kind: "configuration", Name: "db", Environment: "production", Provider: "aws",
			ExternalRef: "orders-db", Phase: "Ready", Outcome: "Observed", EvidenceAt: at, AcceptedAt: accepted,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	srv := serveJSON(t, string(payload))
	defer srv.Close()
	col, err := NewEvidenceHTTPSource("evidence-http", srv.URL).Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := fleet.RawProvisioning{Service: "orders", Domain: "ghcr.io/a", Digest: "sha256:abc", Kind: "configuration", Name: "db",
		Environment: "production", Provider: "aws", ExternalRef: "orders-db", Phase: "Ready", Outcome: "Observed",
		Producer: "platform-adapter", ProducerKeyID: "adapter-key", ObservedAt: at, AcceptedAt: &accepted, Verified: true,
		ContractRef: "oci://ghcr.io/a/orders@sha256:abc"}
	if got := col.Provisioning; len(got) != 1 || !reflect.DeepEqual(got[0], want) {
		t.Errorf("provisioning = %+v, want %+v", got, want)
	}
}

// A v4 body is v3 plus usage records: each becomes a verified raw record with
// the server's accept time; a missing digest falls back to the contract ref's.
func TestEvidenceHTTPReadsV4Usage(t *testing.T) {
	at, accepted := time.Date(2026, 7, 29, 9, 0, 0, 0, time.UTC), time.Date(2026, 7, 29, 9, 1, 0, 0, time.UTC)
	metrics := []evidence.UsageMetric{{Name: "storage-used", Value: 31, Unit: "Gi"}}
	cost := &evidence.UsageCost{Amount: "212.40", Currency: "USD", Period: "P30D"}
	payload, err := json.Marshal(evidenceingest.TargetsResponse{
		SchemaVersion: evidenceingest.TargetsSchemaVersionUsage,
		Health:        evidenceingest.SourceHealth{Status: evidenceingest.HealthReady},
		Targets:       []evidenceingest.TargetDTO{},
		Usage: []evidenceingest.UsageDTO{{
			Subject: "ghcr.io/a/orders/production/usage/configuration/db", Service: "orders", Domain: "ghcr.io/a", ContractRef: "oci://ghcr.io/a/orders@sha256:abc",
			Producer: "platform-adapter", ProducerKeyID: "adapter-key", Kind: "configuration", Name: "db", Environment: "production", Provider: "aws",
			ExternalRef: "orders-db", Metrics: metrics, Cost: cost, Outcome: "Observed", EvidenceAt: at, AcceptedAt: accepted,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	srv := serveJSON(t, string(payload))
	defer srv.Close()
	col, err := NewEvidenceHTTPSource("evidence-http", srv.URL).Collect(context.Background())
	if err != nil {
		t.Fatalf("a v4 body must be accepted: %v", err)
	}
	want := fleet.RawUsage{Service: "orders", Domain: "ghcr.io/a", Digest: "sha256:abc", Kind: "configuration", Name: "db",
		Environment: "production", Provider: "aws", ExternalRef: "orders-db", Metrics: metrics, Cost: cost, Outcome: "Observed",
		Producer: "platform-adapter", ProducerKeyID: "adapter-key", ObservedAt: at, AcceptedAt: &accepted, Verified: true}
	if got := col.Usage; len(got) != 1 || !reflect.DeepEqual(got[0], want) {
		t.Errorf("usage = %+v, want %+v", got, want)
	}
}

// A usage metric with no value is dropped with a counted limitation, never
// read as a signed, measured zero.
func TestEvidenceHTTPDropsValuelessUsageMetric(t *testing.T) {
	at := time.Date(2026, 7, 29, 9, 0, 0, 0, time.UTC)
	payload, err := json.Marshal(evidenceingest.TargetsResponse{
		SchemaVersion: evidenceingest.TargetsSchemaVersionUsage,
		Health:        evidenceingest.SourceHealth{Status: evidenceingest.HealthReady},
		Targets:       []evidenceingest.TargetDTO{},
		Usage: []evidenceingest.UsageDTO{
			{Service: "orders", Kind: "configuration", Name: "db", Metrics: []evidence.UsageMetric{{Name: "storage-used", Value: 1, Unit: "Gi"}}, Outcome: "Observed", EvidenceAt: at, AcceptedAt: at},
			{Service: "orders", Kind: "configuration", Name: "replica", Metrics: []evidence.UsageMetric{{Name: "storage-used", Value: 2, Unit: "Gi"}}, Outcome: "Observed", EvidenceAt: at, AcceptedAt: at},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	// Strip the replica's value, as a non-conforming server would send it.
	body := strings.Replace(string(payload), `"value":2,`, ``, 1)
	if body == string(payload) {
		t.Fatalf("fixture did not drop the value: %s", payload)
	}
	srv := serveJSON(t, body)
	defer srv.Close()
	col, err := NewEvidenceHTTPSource("evidence-http", srv.URL).Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(col.Usage) != 1 || col.Usage[0].Name != "db" {
		t.Errorf("usage = %+v, want the db record only", col.Usage)
	}
	if len(col.Limitations) != 1 || col.Limitations[0].Code != fleet.LimitationSourceRecordInvalid {
		t.Errorf("limitations = %+v, want one invalid-record limitation", col.Limitations)
	}
}

// evidenceNow is one hour after targetsJSON's evidence.
func evidenceNow() time.Time { return time.Date(2026, 7, 29, 12, 0, 0, 0, time.UTC) }

// TestEvidenceSourceReadsAdapters: GET /producers adapters become producer
// rows beside the rows of the producers that reported targets; an older
// server, a failed or unreadable read leaves the target producers alone.
func TestEvidenceSourceReadsAdapters(t *testing.T) {
	collect := func(producers http.HandlerFunc) ([]fleet.Provider, []fleet.Limitation) {
		t.Helper()
		mux := http.NewServeMux()
		mux.HandleFunc("GET "+evidenceingest.TargetsPath, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(targetsJSON)) })
		mux.HandleFunc("GET "+evidenceingest.ProducersPath, producers)
		srv := httptest.NewServer(mux)
		defer srv.Close()
		src := NewEvidenceHTTPSource("ev", srv.URL)
		src.Now = evidenceNow
		col, err := src.Collect(t.Context())
		if err != nil || len(col.Targets) != 1 {
			t.Fatalf("collect: %v %+v", err, col)
		}
		return publicRows(t, col.Providers), col.Limitations
	}
	write := func(body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) }
	}
	reported := evidenceNow().Add(-time.Hour)
	prodEU := fleet.Provider{ID: "producer/prod-eu", Name: "prod-eu", UsedFor: []string{fleet.UseReportedTargets}, Status: fleet.SourceAvailable,
		Evidence: "reports targets through the Evidence Server; newest report 1h ago", AsOf: &reported}
	got, lims := collect(write(`{"producers":["crossplane"],"adapters":[{"producer":"crossplane","kinds":["ResourceProvisioned","ResourceUsage"]}]}`))
	want := []fleet.Provider{{ID: "producer/crossplane", Name: "crossplane", UsedFor: []string{fleet.UseReporting}, Status: fleet.SourceAvailable,
		Evidence: "the trust config allows it to report ResourceProvisioned and ResourceUsage"}, prodEU}
	if !reflect.DeepEqual(got, want) || len(lims) != 0 {
		t.Errorf("rows = %+v lims = %+v", got, lims)
	}
	// A server that lists no adapter, or predates /producers, has no
	// contributor; any other failed read leaves the contributors unknown.
	for name, tc := range map[string]struct {
		h      http.HandlerFunc
		unread bool
	}{
		"older server": {write(`{"producers":["crossplane"]}`), false},
		"no route":     {http.NotFound, false},
		"not json":     {write(`{`), true},
		"forbidden":    {func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) }, true},
		"unavailable":  {func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }, true},
		"dropped":      {func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }, true},
	} {
		rows, lims := collect(tc.h)
		unread := len(lims) == 1 && lims[0].Code == fleet.LimitationContributionUnread && lims[0].Source == "ev" &&
			strings.HasPrefix(lims[0].Message, "the producer list could not be read (")
		if !reflect.DeepEqual(rows, []fleet.Provider{prodEU}) || unread != tc.unread || (!tc.unread && len(lims) != 0) {
			t.Errorf("%s: rows = %+v lims = %+v", name, rows, lims)
		}
	}
}

// publicRows are rows as a client reads them: their serialised fields.
func publicRows(t *testing.T, rows []fleet.Provider) []fleet.Provider {
	t.Helper()
	data, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	var out []fleet.Provider
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestReportingRowsFromEvidenceProducers: the adapters reach the snapshot as
// reporting rows of the evidence source.
func TestReportingRowsFromEvidenceProducers(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+evidenceingest.TargetsPath, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(targetsJSON)) })
	mux.HandleFunc("GET "+evidenceingest.ProducersPath, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"producers":[],"adapters":[{"producer":"billing","kinds":["ResourceUsage"]}]}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	snap, err := fleet.Build(t.Context(), fleet.BuildOptions{}, NewEvidenceHTTPSource("ev", srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap).Providers()
	if len(q.Providers) != 2 || q.Providers[0].Source != "ev" || q.Providers[0].Name != "billing" || !slices.Equal(q.Providers[0].UsedFor, []string{fleet.UseReporting}) {
		t.Errorf("providers = %+v", q.Providers)
	}
}

// evidenceServer serves targets and producers.
func evidenceServer(t *testing.T, targets string, producers evidenceingest.ProducersResponse) *httptest.Server {
	t.Helper()
	body, _ := json.Marshal(producers)
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+evidenceingest.TargetsPath, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(targets)) })
	mux.HandleFunc("GET "+evidenceingest.ProducersPath, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(body) })
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// fakeReader reads one contributed record per contributor, made an hour
// before evidenceNow, and counts the contributors it read.
type fakeReader struct{ read int }

func (r *fakeReader) Read(_ context.Context, _ string, c evidenceingest.ProducerContributor, f *fleet.ProducerFacts) ([]fleet.RawRevision, []fleet.Limitation) {
	r.read++
	made := evidenceNow().Add(-time.Hour)
	f.Repository, f.Read, f.NewestContribution = c.Repository, 1, &made
	return []fleet.RawRevision{{Contributor: &fleet.Contributor{Producer: c.Producer, AsOf: made}}}, nil
}

// TestEvidenceHTTPOneRowPerProducer: a producer that is an adapter, reports
// targets and contributes has one row with every use.
func TestEvidenceHTTPOneRowPerProducer(t *testing.T) {
	c := evidenceingest.ProducerContributor{Producer: "prod-eu", Repository: contract.ContributionRepository("ghcr.io/acme", "prod-eu")}
	srv := evidenceServer(t, targetsJSON, evidenceingest.ProducersResponse{Producers: []string{"prod-eu"},
		Adapters: []evidenceingest.ProducerAdapter{{Producer: "prod-eu", Kinds: []string{"ResourceUsage"}}}, Contributors: []evidenceingest.ProducerContributor{c}})
	src := NewEvidenceHTTPSource("ev", srv.URL)
	src.Contributions, src.Now = &fakeReader{}, evidenceNow
	col, err := src.Collect(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(col.Providers) != 1 || col.Providers[0].ID != "producer/prod-eu" || col.Providers[0].Status != fleet.SourceAvailable ||
		!slices.Equal(col.Providers[0].UsedFor, []string{fleet.UseReportedTargets, fleet.UseReporting, fleet.UseContributedRecords}) {
		t.Errorf("rows = %+v", col.Providers)
	}
	if len(col.Revisions) != 1 || col.Revisions[0].Contributor.Producer != "prod-eu" || len(col.Limitations) != 0 {
		t.Errorf("revisions = %+v limitations = %+v", col.Revisions, col.Limitations)
	}
}

// TestEvidenceHTTPReadsAtMostMaxContributors: past MaxContributors, the
// rest are not read and one CONTRIBUTION_UNREAD says how many.
func TestEvidenceHTTPReadsAtMostMaxContributors(t *testing.T) {
	cs := make([]evidenceingest.ProducerContributor, 0, MaxContributors+1)
	for i := range MaxContributors + 1 {
		p := fmt.Sprintf("p%02d", MaxContributors-i)
		cs = append(cs, evidenceingest.ProducerContributor{Producer: p, Repository: contract.ContributionRepository("ghcr.io/acme", p)})
	}
	srv := evidenceServer(t, targetsJSON, evidenceingest.ProducersResponse{Producers: []string{}, Contributors: cs})
	src, r := NewEvidenceHTTPSource("ev", srv.URL), &fakeReader{}
	src.Contributions, src.Now = r, evidenceNow
	col, err := src.Collect(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if r.read != MaxContributors || len(col.Limitations) != 1 || col.Limitations[0].Code != fleet.LimitationContributionUnread ||
		!strings.Contains(col.Limitations[0].Message, "the 1 past the first 32 were not read") || slices.ContainsFunc(col.Providers, func(p fleet.Provider) bool { return p.Name == "p32" }) {
		t.Errorf("read = %d limitations = %+v", r.read, col.Limitations)
	}
}

// TestEvidenceHTTPSilentProducerRowStale: a producer whose newest target is
// older than the window has a stale row.
func TestEvidenceHTTPSilentProducerRowStale(t *testing.T) {
	srv := evidenceServer(t, targetsJSON, evidenceingest.ProducersResponse{Producers: []string{"prod-eu"}})
	src := NewEvidenceHTTPSource("ev", srv.URL)
	src.Now, src.Freshness = func() time.Time { return evidenceNow().Add(25 * time.Hour) }, 24*time.Hour
	col, err := src.Collect(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(col.Providers) != 1 || col.Providers[0].Status != fleet.SourceStale || col.Providers[0].Limitations[0].Message != "last reported 26h ago" {
		t.Errorf("rows = %+v", col.Providers)
	}
}

// TestEvidenceHTTPNoBundleStoreRow: with no reader, an advertised
// contributor's row says nothing reads its records, once, naming every
// repository it is granted.
func TestEvidenceHTTPNoBundleStoreRow(t *testing.T) {
	repo := contract.ContributionRepository("ghcr.io/acme", "my-idp")
	beta := contract.ContributionRepository("ghcr.io/beta", "my-idp")
	srv := evidenceServer(t, targetsJSON, evidenceingest.ProducersResponse{Producers: []string{},
		Contributors: []evidenceingest.ProducerContributor{{Producer: "my-idp", Repository: repo}, {Producer: "my-idp", Repository: beta}}})
	col, err := NewEvidenceHTTPSource("ev", srv.URL).Collect(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(col.Providers) != 2 || col.Providers[0].ID != "producer/my-idp" || col.Providers[0].Status != fleet.SourcePartial ||
		!strings.HasSuffix(col.Providers[0].Evidence, repo+" and "+beta) || len(col.Providers[0].Limitations) != 1 ||
		col.Providers[0].Limitations[0].Message != "no registry is configured to read contributions" || len(col.Limitations) != 0 {
		t.Errorf("rows = %+v limitations = %+v", col.Providers, col.Limitations)
	}
}
