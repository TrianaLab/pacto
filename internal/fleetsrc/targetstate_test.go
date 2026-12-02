package fleetsrc

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/evidence"
	"github.com/trianalab/pacto/v4/pkg/finding"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// writeFixture writes body to a temp file and returns its path.
func writeFixture(t *testing.T, name, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestTargetStateFileSource_IDAndKind(t *testing.T) {
	if got := NewTargetStateFileSource("", "/x").ID(); got != "target-state" {
		t.Errorf("default id = %q, want target-state", got)
	}
	if got := NewTargetStateFileSource("custom", "/x").ID(); got != "custom" {
		t.Errorf("custom id = %q, want custom", got)
	}
	if got := NewTargetStateFileSource("", "/x").Kind(); got != "target-state" {
		t.Errorf("kind = %q, want target-state", got)
	}
}

// validFixture is a schema-valid file with a rich target (findings, coverage,
// evidence, labels, observed runtime) and a minimal one (empty compliance).
const validFixture = `schemaVersion: pacto.dev/fleet-targets/v1
targets:
  - scope: prod
    kind: k8s
    name: orders
    service: orders
    requestedRef: oci://x/orders:1.0.0
    resolvedRef: oci://x/orders@sha256:o
    digest: sha256:o
    compliance: NonCompliant
    coverage: { evaluated: 2, required: 3 }
    observedRuntime: { replicas: 3 }
    evidenceAt: 2026-07-29T09:40:00Z
    reconciledAt: 2026-07-29T09:41:00Z
    labels: { env: prod }
    findings:
      - code: DRIFT
        severity: error
        category: RuntimeDrift
        subjectKind: service
        subjectName: orders
        message: drift detected
        evidenceRefs:
          - source: k8s
            observedAt: 2026-07-29T09:40:00Z
            collector: k8s-observer+ebpf
            detectedAt: 2026-07-29T09:39:00Z
  - name: minimal
    service: minimal
state:
  status: available
`

func TestTargetStateFileSource_ValidYAML(t *testing.T) {
	path := writeFixture(t, "targets.yaml", validFixture)
	col, err := NewTargetStateFileSource("", path).Collect(context.Background())
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if len(col.Targets) != 2 {
		t.Fatalf("want 2 targets, got %d", len(col.Targets))
	}
	if len(col.Limitations) != 0 {
		t.Errorf("valid fixture should have no limitations: %+v", col.Limitations)
	}
	if col.State == nil || col.State.Status != fleet.SourceAvailable {
		t.Errorf("state block should map to an available source state: %+v", col.State)
	}
	orders := findTarget(t, col.Targets, "orders")
	if orders.Compliance != fleet.StatusNonCompliant || orders.Digest != "sha256:o" {
		t.Errorf("orders mapped wrong: %+v", orders)
	}
	if orders.Coverage == nil || orders.Coverage.Required != 3 {
		t.Errorf("coverage not mapped: %+v", orders.Coverage)
	}
	assertOrdersFinding(t, orders.Findings)
	// The minimal entry has no findings → toRaw's nil-findings branch.
	if fm := findTarget(t, col.Targets, "minimal"); len(fm.Findings) != 0 {
		t.Errorf("minimal target should carry no findings: %+v", fm.Findings)
	}
}

// assertOrdersFinding checks the one recorded finding on the orders target, kept
// apart so TestTargetStateFileSource_ValidYAML stays under the cyclo gate.
func assertOrdersFinding(t *testing.T, findings []finding.Finding) {
	t.Helper()
	if len(findings) != 1 || findings[0].Code != finding.Code("DRIFT") {
		t.Fatalf("finding not mapped: %+v", findings)
	}
	if findings[0].Subject.Name != "orders" || findings[0].Message != "drift detected" {
		t.Errorf("finding subject/message not mapped: %+v", findings[0])
	}
	if refs := findings[0].EvidenceRefs; len(refs) != 1 || refs[0] != (finding.EvidenceRef{Source: "k8s",
		ObservedAt: "2026-07-29T09:40:00Z", Collector: "k8s-observer+ebpf", DetectedAt: "2026-07-29T09:39:00Z"}) {
		t.Errorf("evidence refs not mapped: %+v", refs)
	}
}

func TestTargetStateFileSource_ValidJSON(t *testing.T) {
	body := `{"schemaVersion":"pacto.dev/fleet-targets/v1","targets":[{"service":"s","name":"n","compliance":"Compliant"}]}`
	path := writeFixture(t, "targets.json", body)
	col, err := NewTargetStateFileSource("", path).Collect(context.Background())
	if err != nil {
		t.Fatalf("Collect JSON: %v", err)
	}
	if len(col.Targets) != 1 || col.Targets[0].Service != "s" {
		t.Errorf("JSON fixture not parsed: %+v", col.Targets)
	}
}

func TestTargetStateFileSource_SchemaVersionErrors(t *testing.T) {
	cases := map[string]string{
		"missing schemaVersion": "targets: []\n",
		"wrong schemaVersion":   "schemaVersion: pacto.dev/other/v9\ntargets: []\n",
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			path := writeFixture(t, "t.yaml", body)
			if _, err := NewTargetStateFileSource("", path).Collect(context.Background()); err == nil {
				t.Error("expected a schema-version error")
			}
		})
	}
}

func TestTargetStateFileSource_UnknownFieldRejected(t *testing.T) {
	body := "schemaVersion: pacto.dev/fleet-targets/v1\ntargets: []\nbogusTopLevel: nope\n"
	path := writeFixture(t, "t.yaml", body)
	if _, err := NewTargetStateFileSource("", path).Collect(context.Background()); err == nil {
		t.Error("strict decoding should reject an unknown field")
	}
}

func TestTargetStateFileSource_SecondDocumentRejected(t *testing.T) {
	body := "schemaVersion: pacto.dev/fleet-targets/v1\ntargets: []\n---\nschemaVersion: pacto.dev/fleet-targets/v1\ntargets: []\n"
	path := writeFixture(t, "t.yaml", body)
	if _, err := NewTargetStateFileSource("", path).Collect(context.Background()); err == nil {
		t.Error("a second YAML document must be rejected (exactly one document)")
	}
}

func TestTargetStateFileSource_MissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "does-not-exist.yaml")
	if _, err := NewTargetStateFileSource("", path).Collect(context.Background()); err == nil {
		t.Error("expected an error for a missing file")
	}
}

func TestTargetStateFileSource_Malformed(t *testing.T) {
	path := writeFixture(t, "t.yaml", "::: not yaml [")
	if _, err := NewTargetStateFileSource("", path).Collect(context.Background()); err == nil {
		t.Error("expected an error for malformed YAML")
	}
}

func TestTargetStateFileSource_ContextCancelled(t *testing.T) {
	path := writeFixture(t, "t.yaml", validFixture)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := NewTargetStateFileSource("", path).Collect(ctx); err == nil {
		t.Error("expected a context-cancelled error")
	}
}

// invalidEntriesFixture has one valid target plus one of every invalidity the
// per-entry validator rejects, so each is skipped with a limitation.
const invalidEntriesFixture = `schemaVersion: pacto.dev/fleet-targets/v1
targets:
  - service: good
    name: good
    compliance: Compliant
  - name: no-service
  - service: no-name
  - service: s
    name: bad-compliance
    compliance: Bogus
  - service: s
    name: neg-coverage
    coverage: { evaluated: -1, required: 0 }
  - service: s
    name: no-finding-code
    findings:
      - severity: error
  - service: s
    name: bad-severity
    findings:
      - code: X
        severity: critical
  - service: s
    name: no-evidence-source
    findings:
      - code: X
        evidenceRefs:
          - collector: k8s-observer+ebpf
`

func TestTargetStateFileSource_InvalidEntriesSkipped(t *testing.T) {
	path := writeFixture(t, "t.yaml", invalidEntriesFixture)
	col, err := NewTargetStateFileSource("ts", path).Collect(context.Background())
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if len(col.Targets) != 1 || col.Targets[0].Name != "good" {
		t.Fatalf("only the valid entry should be kept, got %+v", col.Targets)
	}
	if len(col.Limitations) != 7 {
		t.Fatalf("want 7 SOURCE_RECORD_INVALID limitations, got %d: %+v", len(col.Limitations), col.Limitations)
	}
	for _, l := range col.Limitations {
		if l.Code != fleet.LimitationSourceRecordInvalid || l.Source != "ts" {
			t.Errorf("unexpected limitation: %+v", l)
		}
	}
}

func TestTargetStateFileSource_TooManyTargets(t *testing.T) {
	var b strings.Builder
	b.WriteString("schemaVersion: pacto.dev/fleet-targets/v1\ntargets:\n")
	for i := 0; i <= maxTargetFixtures; i++ { // maxTargetFixtures+1 entries
		b.WriteString("  - {service: s, name: n}\n")
	}
	path := writeFixture(t, "big.yaml", b.String())
	if _, err := NewTargetStateFileSource("", path).Collect(context.Background()); err == nil {
		t.Errorf("expected an error when targets exceed %d", maxTargetFixtures)
	}
}

func TestStateFixtureToState(t *testing.T) {
	// wantSync is whether the built state may carry a LastSuccessfulSync stamped from
	// the build clock. Only available and partial may: stale and unavailable each
	// assert the last GOOD read was not this one, so a sync stamped now would
	// contradict the status sitting in the same struct.
	cases := map[string]struct {
		want     fleet.SourceStatus
		wantSync bool
	}{
		"available":   {fleet.SourceAvailable, true},
		"stale":       {fleet.SourceStale, false},
		"partial":     {fleet.SourcePartial, true},
		"unavailable": {fleet.SourceUnavailable, false},
		"weird":       {fleet.SourceAvailable, true}, // unknown → available fallback
		"":            {fleet.SourceAvailable, true},
	}
	at := time.Date(2026, 7, 29, 12, 0, 0, 0, time.UTC)
	for status, tc := range cases {
		want := tc.want
		t.Run(status, func(t *testing.T) {
			col := &fleet.Collection{State: (stateFixture{Status: status}).toState()}
			src := &staticSource{id: "ts", kind: "target-state", col: col}
			snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return at }}, src)
			if err != nil {
				t.Fatalf("Build: %v", err)
			}
			if len(snap.Sources) != 1 {
				t.Fatalf("sources = %d, want 1", len(snap.Sources))
			}
			got := snap.Sources[0]
			if got.Status != want {
				t.Errorf("status = %q, want %q", got.Status, want)
			}
			// Whatever health it declares, the READ happened, so every declared state
			// carries the read time as ObservedAt. Whether that read SUCCEEDED is
			// exactly what the status says, so LastSuccessfulSync follows the status.
			if got.ObservedAt == nil || !got.ObservedAt.Equal(at) {
				t.Errorf("ObservedAt = %v, want the read time %v", got.ObservedAt, at)
			}
			switch {
			case tc.wantSync && (got.LastSuccessfulSync == nil || !got.LastSuccessfulSync.Equal(at)):
				t.Errorf("LastSuccessfulSync = %v, want %v for a %q source", got.LastSuccessfulSync, at, want)
			case !tc.wantSync && got.LastSuccessfulSync != nil:
				t.Errorf("a %q source must not claim a successful sync, got %v", want, got.LastSuccessfulSync)
			}
		})
	}
}

// A fixture that DECLARES a source state takes fleet.Build's declared-state
// branch, which copies the state verbatim and stamps nothing. Saying "available"
// therefore cost the source both freshness timestamps, and the snapshot reported
// a source it had just read as one that had never synced. Same defect as the
// evidence source's, one file over.
func TestTargetStateFileSource_DeclaredStateKeepsItsFreshness(t *testing.T) {
	path := writeFixture(t, "targets.yaml", validFixture)
	col, err := NewTargetStateFileSource("target-state", path).Collect(context.Background())
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	st := buildOneSourceState(t, &staticSource{id: "target-state", kind: "target-state", col: col})
	if st.Status != fleet.SourceAvailable {
		t.Errorf("status = %q, want the declared available", st.Status)
	}
	if st.LastSuccessfulSync == nil || st.ObservedAt == nil {
		t.Errorf("a source that just read its fixture has synced: state = %+v, want both timestamps set", st)
	}
}

func findTarget(t *testing.T, targets []fleet.RawTarget, name string) fleet.RawTarget {
	t.Helper()
	for _, tg := range targets {
		if tg.Name == name {
			return tg
		}
	}
	t.Fatalf("target %q not found in %+v", name, targets)
	return fleet.RawTarget{}
}

// A v2 file carries provisioning reports beside its targets; an empty outcome
// is Observed and every report is unverified.
func TestTargetStateFileSource_V2Provisioning(t *testing.T) {
	body := `schemaVersion: pacto.dev/fleet-targets/v2
targets: []
provisioning:
  - service: orders
    domain: ghcr.io/acme
    digest: sha256:o
    kind: configuration
    name: db
    environment: production
    provider: aws
    externalRef: orders-db
    phase: Ready
    observedAt: 2026-07-29T09:40:00Z
    producer: platform-adapter
    expiresAt: 2026-08-03T09:40:00Z
    reason: renewal pending
  - service: orders
    digest: sha256:o
    kind: dependency
    name: cache
    outcome: Insufficient
    observedAt: 2026-07-29T09:40:00Z
`
	col, err := NewTargetStateFileSource("", writeFixture(t, "t.yaml", body)).Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(col.Provisioning) != 2 {
		t.Fatalf("provisioning = %+v", col.Provisioning)
	}
	want := fleet.RawProvisioning{Service: "orders", Domain: "ghcr.io/acme", Digest: "sha256:o", Kind: "configuration", Name: "db",
		Environment: "production", Provider: "aws", ExternalRef: "orders-db", Phase: "Ready", Outcome: "Observed",
		Producer: "platform-adapter", ObservedAt: time.Date(2026, 7, 29, 9, 40, 0, 0, time.UTC), Reason: "renewal pending"}
	expires := time.Date(2026, 8, 3, 9, 40, 0, 0, time.UTC)
	want.ExpiresAt = &expires
	if got := col.Provisioning[0]; !reflect.DeepEqual(got, want) {
		t.Errorf("first = %+v, want %+v", got, want)
	}
	if got := col.Provisioning[1]; got.Outcome != "Insufficient" || got.Phase != "" || got.Verified {
		t.Errorf("second = %+v", got)
	}
}

// Provisioning reports need v2: a v1 file that carries them is rejected.
func TestTargetStateFileSource_V1ProvisioningRejected(t *testing.T) {
	body := "schemaVersion: pacto.dev/fleet-targets/v1\ntargets: []\nprovisioning:\n  - service: orders\n"
	_, err := NewTargetStateFileSource("", writeFixture(t, "t.yaml", body)).Collect(context.Background())
	if err == nil || !strings.Contains(err.Error(), "fleet-targets/v2") {
		t.Errorf("err = %v, want the v2 hint", err)
	}
}

// A v2 file carries usage reports too: an empty outcome is Observed and every
// report is unverified, so the fleet never shows its figures as reported.
func TestTargetStateUsageUnsigned(t *testing.T) {
	body := `schemaVersion: pacto.dev/fleet-targets/v2
targets: []
usage:
  - service: orders
    domain: ghcr.io/acme
    digest: sha256:o
    kind: configuration
    name: db
    environment: production
    provider: aws
    externalRef: orders-db
    metrics:
      - name: storage-used
        value: 31
        unit: Gi
    cost:
      amount: "212.40"
      currency: USD
      period: P30D
    observedAt: 2026-07-29T09:40:00Z
    producer: platform-adapter
`
	col, err := NewTargetStateFileSource("", writeFixture(t, "t.yaml", body)).Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := fleet.RawUsage{Service: "orders", Domain: "ghcr.io/acme", Digest: "sha256:o", Kind: "configuration", Name: "db",
		Environment: "production", Provider: "aws", ExternalRef: "orders-db",
		Metrics: []evidence.UsageMetric{{Name: "storage-used", Value: 31, Unit: "Gi"}},
		Cost:    &evidence.UsageCost{Amount: "212.40", Currency: "USD", Period: "P30D"}, Outcome: "Observed",
		Producer: "platform-adapter", ObservedAt: time.Date(2026, 7, 29, 9, 40, 0, 0, time.UTC)}
	if got := col.Usage; len(got) != 1 || !reflect.DeepEqual(got[0], want) {
		t.Errorf("usage = %+v, want %+v", got, want)
	}
	v1 := "schemaVersion: pacto.dev/fleet-targets/v1\ntargets: []\nusage:\n  - service: orders\n"
	if _, err := NewTargetStateFileSource("", writeFixture(t, "v1.yaml", v1)).Collect(context.Background()); err == nil || !strings.Contains(err.Error(), "fleet-targets/v2") {
		t.Errorf("v1 with usage: err = %v, want the v2 hint", err)
	}
}

// TestAttackTargetStateMissingMetricValue: a usage entry whose metric omits
// its value is skipped with a limitation, never read as a measured zero.
func TestAttackTargetStateMissingMetricValue(t *testing.T) {
	body := `schemaVersion: pacto.dev/fleet-targets/v2
targets: []
usage:
  - service: orders
    digest: sha256:o
    kind: configuration
    name: db
    provider: aws
    metrics:
      - name: storage-used
        unit: Gi
    observedAt: 2026-07-29T09:40:00Z
`
	col, err := NewTargetStateFileSource("", writeFixture(t, "t.yaml", body)).Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(col.Usage) != 0 || len(col.Limitations) != 1 || col.Limitations[0].Code != fleet.LimitationSourceRecordInvalid ||
		!strings.Contains(col.Limitations[0].Message, `metric "storage-used" has no value`) {
		t.Errorf("usage %+v limitations %+v, want the entry skipped with a limitation", col.Usage, col.Limitations)
	}
}

// TestTargetStateFileSource_Domain: a target names its service's registry
// domain, so it runs a revision a registry source read.
func TestTargetStateFileSource_Domain(t *testing.T) {
	body := `{"schemaVersion":"pacto.dev/fleet-targets/v1","targets":[{"service":"payments","domain":"ghcr.io/acme","name":"n"}]}`
	col, err := NewTargetStateFileSource("", writeFixture(t, "t.json", body)).Collect(context.Background())
	if err != nil || len(col.Targets) != 1 || col.Targets[0].Domain != "ghcr.io/acme" {
		t.Fatalf("%v %+v", err, col.Targets)
	}
}
