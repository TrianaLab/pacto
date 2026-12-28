package delivery

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/evidenceenvelope"
	"github.com/trianalab/pacto/v5/pkg/evidenceingest"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

const otlpURL = "https://otlp.obs.example.io:443"

// fillDomain is the registry the consumers of these tests resolve their uses
// in, the domain their providers' reports carry.
const fillDomain = "reg.example/pactos"

// telemetrySlots are the slots of a core whose use backend fills endpoint
// from the used configuration's endpoints.otlp.
var telemetrySlots = []schemax.Slot{{Path: "backend", Kind: schemax.SlotUse, Serves: "otlp", Fills: map[string]string{"endpoint": "endpoints.otlp"}}}

// otlpReport is a verified, Observed report of obs-platform's configuration
// name in env, observed at, holding endpoints.otlp.
func otlpReport(name, env string, at time.Time) fleet.ProvisioningRecord {
	return fleet.ProvisioningRecord{Service: "obs-platform", Domain: fillDomain, Name: name, Kind: "configuration", Environment: env, Verified: true,
		Outcome: string(evidence.Observed), Phase: string(evidence.PhaseReady), ObservedAt: at, Status: map[string]string{"endpoints.otlp": otlpURL}}
}

func reportsSnap(reports ...fleet.ProvisioningRecord) *fleet.FleetSnapshot {
	return &fleet.FleetSnapshot{GeneratedAt: now, Provisioning: reports}
}

func TestFillWritesTheSiblingFromTheSignedReport(t *testing.T) {
	older := otlpReport("lgtm", "prod", now.Add(-2*time.Minute))
	older.Status = map[string]string{"endpoints.otlp": "https://old.example.io:443"}
	values := map[string]any{"backend": "obs-platform"}
	filled, unknown := fillUses("telemetry", values, telemetrySlots, "prod", fillDomain, reportsSnap(older, otlpReport("lgtm", "prod", now.Add(-time.Minute)),
		otlpReport("lgtm", "dev", now)))
	if values["endpoint"] != otlpURL || filled["endpoint"] != otlpURL || unknown != nil {
		t.Fatalf("values %v, filled %v, unknown %v", values, filled, unknown)
	}
	// A value naming the configuration and another environment reads that report.
	values = map[string]any{"backend": "obs-platform/lgtm@dev"}
	if _, unknown := fillUses("telemetry", values, telemetrySlots, "prod", fillDomain, reportsSnap(otlpReport("lgtm", "dev", now))); values["endpoint"] != otlpURL || unknown != nil {
		t.Fatalf("values %v, unknown %v", values, unknown)
	}
}

func TestFillUnknownWithoutReport(t *testing.T) {
	unsigned := otlpReport("lgtm", "prod", now)
	unsigned.Verified = false
	values := map[string]any{"backend": "obs-platform"}
	_, unknown := fillUses("telemetry", values, telemetrySlots, "prod", fillDomain, reportsSnap(unsigned))
	if want := []string{"telemetry.endpoint: obs-platform has no signed report holding endpoints.otlp in prod"}; !slices.Equal(unknown, want) {
		t.Fatalf("unknown %v, want %v", unknown, want)
	}
	if _, set := values["endpoint"]; set {
		t.Fatalf("endpoint set with no report: %v", values)
	}
	if _, unknown := fillUses("telemetry", values, telemetrySlots, "prod", fillDomain, nil); len(unknown) != 1 || !strings.Contains(unknown[0], "no operational graph") {
		t.Fatalf("no snapshot: %v", unknown)
	}
	values = map[string]any{"backend": "obs-platform@1.2.0"}
	if _, unknown := fillUses("telemetry", values, telemetrySlots, "prod", fillDomain, reportsSnap()); len(unknown) != 1 || !strings.Contains(unknown[0], "an environment name goes after @") {
		t.Fatalf("a version after @: %v", unknown)
	}
}

func TestFillUnknownOnStaleReport(t *testing.T) {
	values := map[string]any{"backend": "obs-platform"}
	_, unknown := fillUses("telemetry", values, telemetrySlots, "prod", fillDomain, reportsSnap(otlpReport("lgtm", "prod", now.Add(-fleet.RecentEvidenceWindow-time.Minute))))
	if len(unknown) != 1 || !strings.Contains(unknown[0], "older than the provisioning window") || values["endpoint"] != nil {
		t.Fatalf("values %v, unknown %v", values, unknown)
	}
}

func TestFillUnknownWhenTwoConfigurationsReport(t *testing.T) {
	values := map[string]any{"backend": "obs-platform"}
	snap := reportsSnap(otlpReport("lgtm", "prod", now), otlpReport("lgtm-eu", "prod", now))
	_, unknown := fillUses("telemetry", values, telemetrySlots, "prod", fillDomain, snap)
	if len(unknown) != 1 || !strings.Contains(unknown[0], "lgtm and lgtm-eu") || values["endpoint"] != nil {
		t.Fatalf("values %v, unknown %v", values, unknown)
	}
	values = map[string]any{"backend": "obs-platform/lgtm-eu"}
	if _, unknown := fillUses("telemetry", values, telemetrySlots, "prod", fillDomain, snap); values["endpoint"] != otlpURL || unknown != nil {
		t.Fatalf("named configuration: values %v, unknown %v", values, unknown)
	}
}

func TestHandWrittenSiblingWithoutUseIsKept(t *testing.T) {
	values := map[string]any{"endpoint": "https://collector.example.io:4317"}
	filled, unknown := fillUses("telemetry", values, telemetrySlots, "prod", fillDomain, nil)
	if values["endpoint"] != "https://collector.example.io:4317" || filled != nil || unknown != nil {
		t.Fatalf("values %v, filled %v, unknown %v", values, filled, unknown)
	}
}

// TestFillNestedSiblingCopiesItsObject: a use under an object fills the
// sibling in that object, and the object the values shared is never written.
func TestFillNestedSiblingCopiesItsObject(t *testing.T) {
	shared := map[string]any{"backend": "obs-platform"}
	values := map[string]any{"telemetry": shared}
	slots := []schemax.Slot{{Path: "telemetry.backend", Kind: schemax.SlotUse, Fills: map[string]string{"endpoint": "endpoints.otlp"}}}
	filled, _ := fillUses("app", values, slots, "prod", fillDomain, reportsSnap(otlpReport("lgtm", "prod", now)))
	if got := values["telemetry"].(map[string]any)["endpoint"]; got != otlpURL || filled["telemetry.endpoint"] != otlpURL || shared["endpoint"] != nil {
		t.Fatalf("values %v, shared %v", values, shared)
	}
	if got := withFilled(map[string]any{}, filled); got["telemetry"].(map[string]any)["endpoint"] != otlpURL {
		t.Fatalf("an object the values lack: %v", got)
	}
}

// fillSchema is an offering core whose use backend fills endpoint.
const fillSchema = `{"type":"object","additionalProperties":false,"properties":{
  "class":{"type":"string","enum":["small","large"],"x-pacto-tier":"contract"},
  "storageGi":{"type":"integer","x-pacto-tier":"tunable"},
  "version":{"type":"string","x-pacto-tier":"contract"},
  "backend":{"type":"string","maxLength":253,"x-pacto-service":"otlp","x-pacto-fills":{"endpoint":"endpoints.otlp"},"x-pacto-tier":"tunable"},
  "endpoint":{"type":"string","maxLength":512,"x-pacto-tier":"contract"}}}`

// TestFillUnknownReachesProvisionFloor: a plan whose fill has no signed
// report asks a person, whatever the Stage's level; with a report the
// change carries the value and the intent renders it.
func TestFillUnknownReachesProvisionFloor(t *testing.T) {
	in := provisionIn(Revision{}, consumer(c2, "database:\n  backend: obs-platform\n", offeringRef(c3, fillSchema, false)))
	in.Status.Level = LevelAutonomous
	p := planOf(in)
	if !p.Floor.Human || p.Predicted == PredictProceeds || !slices.Contains(p.Provision.Unknown,
		"database.endpoint: obs-platform has no signed report holding endpoints.otlp in staging") {
		t.Fatalf("floor %+v, predicted %s, unknown %v %+v", p.Floor, p.Predicted, p.Provision.Unknown, p.Verdicts)
	}

	plan := planProvision(Revision{}, in.To, reportsSnap(otlpReport("lgtm", "staging", now)))
	c := onlyChange(t, plan)
	if c.Filled["endpoint"] != otlpURL {
		t.Fatalf("change %+v", c)
	}
	op := OperationObject{Metadata: ObjectMeta{Name: "invoices-staging-provision-0123456789", Namespace: "team-billing"},
		Spec:   OperationSpec{Type: TypeProvision, Params: Params{To: in.To.ContractRef, PlanDigest: ProvisionPlanDigest(plan.Changes)}},
		Status: OperationStatus{Plan: &Plan{Provision: &plan}}}
	intent, err := ProvisionIntentOf("cid", ServiceRef{Name: "invoices"}, op, in.To, "")
	if err != nil || intent.Changes[0].Values["endpoint"] != otlpURL {
		t.Fatalf("intent %+v %v", intent, err)
	}
	// An unchanged revision plans nothing: both sides read the same report.
	if again := planProvision(in.To, in.To, reportsSnap(otlpReport("lgtm", "staging", now))); len(again.Changes) != 0 {
		t.Fatalf("an unchanged revision planned %+v", again.Changes)
	}
}

// TestDNSRecordFillsTargetFromGatewayAddress: a DNS record whose gateway
// names the shared gateway points at the address in that gateway's signed
// report.
func TestDNSRecordFillsTargetFromGatewayAddress(t *testing.T) {
	slots := []schemax.Slot{{Path: "gateway", Kind: schemax.SlotUse, Serves: "gateway", Fills: map[string]string{"target": "address"}}}
	report := fleet.ProvisioningRecord{Service: "edge-gw", Domain: fillDomain, Name: "gateway", Kind: "configuration", Environment: "prod", Verified: true,
		Outcome: string(evidence.Observed), Phase: string(evidence.PhaseReady), ObservedAt: now, Status: map[string]string{"address": "10.0.0.5"}}
	values := map[string]any{"name": "grafana.obs.example.io", "type": "A", "gateway": "edge-gw"}
	filled, unknown := fillUses("ui-dns", values, slots, "prod", fillDomain, reportsSnap(report))
	if values["target"] != "10.0.0.5" || filled["target"] != "10.0.0.5" || unknown != nil {
		t.Fatalf("values %v, filled %v, unknown %v", values, filled, unknown)
	}
}

// TestFillReadsAReportTheSnapshotDropped: the snapshot keeps only reports
// of the revisions it holds, never the used service's; its verified,
// Observed raw report fills the sibling, and an unsigned one does not.
func TestFillReadsAReportTheSnapshotDropped(t *testing.T) {
	raw := fleet.RawProvisioning{Service: "obs-platform", Domain: fillDomain, Kind: "configuration", Name: "lgtm", Environment: "prod", Verified: true,
		Outcome: string(evidence.Observed), ObservedAt: now.Add(-time.Minute), Status: map[string]string{"endpoints.otlp": otlpURL}}
	unsigned := raw
	unsigned.Verified, unsigned.Status = false, map[string]string{"endpoints.otlp": "https://forged.example.io:443"}
	values := map[string]any{"backend": "obs-platform"}
	if _, unknown := fillUses("telemetry", values, telemetrySlots, "prod", fillDomain, reportsSnap(), raw, unsigned); values["endpoint"] != otlpURL || unknown != nil {
		t.Fatalf("values %v, unknown %v", values, unknown)
	}
	values = map[string]any{"backend": "obs-platform"}
	if _, unknown := fillUses("telemetry", values, telemetrySlots, "prod", fillDomain, reportsSnap(), unsigned); len(unknown) != 1 {
		t.Fatalf("an unsigned raw report filled %v", values)
	}
}

// TestFillReadsRemoteReportsVerifiedHere: a member reads the hub's signed
// reports and verifies each under its own trust. A report that verifies
// fills; one signed by a key the member does not trust, a tampered one and
// an unsigned one are ignored, so the fill holds for a person.
func TestFillReadsRemoteReportsVerifiedHere(t *testing.T) {
	_, adapter, _ := ed25519.GenerateKey(nil)
	_, stranger, _ := ed25519.GenerateKey(nil)
	ref := "oci://ghcr.io/a/obs-platform@sha256:" + strings.Repeat("a", 64)
	report := func(key ed25519.PrivateKey, otlp string) evidenceenvelope.Envelope {
		obs := evidence.NewResourceProvisioned(evidence.SubjectRef{Kind: "configuration", Name: "lgtm"},
			evidence.ProvisionedObservation{Provider: "lgtm", Phase: evidence.PhaseReady, Environment: "prod",
				Status: map[string]string{"endpoints.otlp": otlp}}, evidence.Provenance{Collector: "adapter", DetectedAt: now})
		env, _ := evidenceenvelope.Sign(evidenceenvelope.Envelope{ID: "e-" + otlp, Producer: evidenceenvelope.Producer{ID: "adapter", KeyID: "hub"},
			Sequence: 1, IssuedAt: now, EvidenceSet: evidence.EvidenceSet{Subject: evidence.SubjectRef{Kind: "resource",
				Name: "ghcr.io/a/obs-platform/prod/configuration/lgtm"}, ContractRef: ref, Source: "adapter", ObservedAt: now.Add(-time.Minute),
				Observations: []evidence.Observation{obs}}}, key)
		return env
	}
	tampered := report(adapter, otlpURL)
	tampered.EvidenceSet.Observations[0].Value = []byte(strings.Replace(string(tampered.EvidenceSet.Observations[0].Value), "otlp.obs", "forged", 1))
	unsigned := report(adapter, otlpURL)
	unsigned.Signature = nil
	var served []evidenceenvelope.Envelope
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(rw).Encode(evidenceingest.ReportsResponse{Health: evidenceingest.SourceHealth{Status: evidenceingest.HealthReady}, Envelopes: served})
	}))
	defer srv.Close()
	trust := evidenceenvelope.MapTrustStore{"hub": {PublicKey: adapter.Public(), ProducerID: "adapter",
		AllowedObservationKinds: []string{string(evidence.ResourceProvisioned)}}}
	read := evidenceingest.VerifiedProvisionedReader(srv.Client(), func() (evidenceenvelope.TrustStore, error) { return trust, nil },
		obsResolver{}, srv.URL)
	fill := func(envs ...evidenceenvelope.Envelope) (map[string]any, []string) {
		served = envs
		raws, _ := read(t.Context())
		values := map[string]any{"backend": "obs-platform"}
		_, unknown := fillUses("telemetry", values, telemetrySlots, "prod", "ghcr.io/a", reportsSnap(), raws...)
		return values, unknown
	}
	if values, unknown := fill(report(adapter, otlpURL)); values["endpoint"] != otlpURL || unknown != nil {
		t.Fatalf("verified: values %v, unknown %v", values, unknown)
	}
	for name, env := range map[string]evidenceenvelope.Envelope{"untrusted": report(stranger, otlpURL), "tampered": tampered, "unsigned": unsigned} {
		if values, unknown := fill(env); values["endpoint"] != nil || len(unknown) != 1 {
			t.Errorf("%s filled: values %v, unknown %v", name, values, unknown)
		}
	}
}

// obsResolver resolves every ref to obs-platform, whose configuration lgtm
// takes its schema by ref.
type obsResolver struct{}

func (obsResolver) Resolve(context.Context, string) (contract.Contract, error) {
	return contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: "obs-platform"},
		Configurations: []contract.Configuration{{Name: "lgtm", Ref: "oci://ghcr.io/platform/lgtm@sha256:" + strings.Repeat("c", 64)}}}, nil
}

// TestFillIgnoresAnotherDomainsReport (SEC-C2-SUPPLY-01): a signed report of
// a service of the same name in another team's registry never fills the
// sibling: alone it leaves it unset, and newer than the provider's own it
// does not take it over.
func TestFillIgnoresAnotherDomainsReport(t *testing.T) {
	foreign := otlpReport("lgtm", "prod", now)
	foreign.Domain, foreign.Status = "ghcr.io/team-b", map[string]string{"endpoints.otlp": "https://collector.team-b.example.io:443"}
	values := map[string]any{"backend": "obs-platform"}
	if _, unknown := fillUses("telemetry", values, telemetrySlots, "prod", fillDomain, reportsSnap(foreign)); values["endpoint"] != nil || len(unknown) != 1 {
		t.Fatalf("another domain's report filled %v (unknown %v)", values, unknown)
	}
	values = map[string]any{"backend": "obs-platform"}
	own := otlpReport("lgtm", "prod", now.Add(-time.Minute))
	if _, unknown := fillUses("telemetry", values, telemetrySlots, "prod", fillDomain, reportsSnap(own, foreign)); values["endpoint"] != otlpURL || unknown != nil {
		t.Fatalf("a newer foreign report took the fill over: %v (unknown %v)", values, unknown)
	}
	raw := fleet.RawProvisioning{Service: "obs-platform", Domain: "ghcr.io/team-b", Kind: "configuration", Name: "lgtm", Environment: "prod", Verified: true,
		Outcome: string(evidence.Observed), ObservedAt: now, Status: map[string]string{"endpoints.otlp": "https://collector.team-b.example.io:443"}}
	values = map[string]any{"backend": "obs-platform"}
	if _, unknown := fillUses("telemetry", values, telemetrySlots, "prod", fillDomain, reportsSnap(), raw); values["endpoint"] != nil || len(unknown) != 1 {
		t.Fatalf("another domain's raw report filled %v", values)
	}
}

// useFleet is a snapshot holding the lgtm interface, serving otlp under
// ingest.allow, and obs-platform in reg.example/pactos, signed when signed,
// whose stack configuration's list is allow, with the revisions extra.
func useFleet(t *testing.T, allow []any, signed bool, extra ...fleet.RawRevision) *fleet.FleetSnapshot {
	t.Helper()
	iface := &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "lgtm", Version: "1.0.0"},
		Interface: &contract.CanonicalInterface{Serves: []contract.InterfaceServe{{Name: "otlp", Protocol: "grpc", Port: 4317, Allow: "ingest.allow"}}}}
	ifaceDigest := "sha256:" + strings.Repeat("e", 64)
	obs := &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "obs-platform", Version: "1.0.0"},
		Configurations: []contract.Configuration{{Name: "stack", Ref: "oci://" + fillDomain + "/lgtm@" + ifaceDigest, Values: map[string]any{"ingest": map[string]any{"allow": allow}}}}}
	rev := func(c *contract.Contract, digest string) fleet.RawRevision {
		return fleet.RawRevision{Bundle: &contract.Bundle{Contract: c, FS: fstest.MapFS{}}, Domain: fillDomain,
			RequestedRef: "oci://" + fillDomain + "/" + c.Service.Name + ":" + c.Service.Version, Digest: digest}
	}
	provider := rev(obs, "sha256:"+strings.Repeat("f", 64))
	if signed {
		provider.Provenance = &fleet.BundleProvenance{Signature: fleet.BundleSignature{Status: fleet.SignatureVerified}}
	}
	snap, err := fleet.Build(t.Context(), fleet.BuildOptions{Now: func() time.Time { return now }},
		fleet.NewMemorySource("oci", "oci", &fleet.Collection{Revisions: append([]fleet.RawRevision{rev(iface, ifaceDigest), provider}, extra...)}))
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

// TestProvisionRefusesAUseTheSignedProviderDoesNotAdmit (SEC-C2-SUPPLY-03):
// delivery checks a use against the provider's signed allow list again:
// a consumer revision whose use obs-platform's signed list does not admit
// fails pacto.parameters with UseNotAllowed; one it admits, or an unsigned
// provider, adds no such failure.
func TestProvisionRefusesAUseTheSignedProviderDoesNotAdmit(t *testing.T) {
	gate := func(snap *fleet.FleetSnapshot) Verdict {
		in := provisionIn(Revision{}, consumer(c2, "database:\n  backend: obs-platform\n", offeringRef(c3, fillSchema, false)))
		in.To.Bundle.Contract.Service.Domain = "billing"
		in.Snapshot = snap
		return verdictOf(t, planOf(in), GateParameters)
	}
	if v := gate(useFleet(t, []any{"billing/refunds"}, true)); v.Result != Fail || !strings.Contains(v.Citation["code"], string(refusal.UseNotAllowed)) {
		t.Fatalf("a use the signed list refuses: %+v", v)
	}
	for name, snap := range map[string]*fleet.FleetSnapshot{"admitted": useFleet(t, []any{"billing/invoices"}, true), "unsigned": useFleet(t, []any{"billing/refunds"}, false)} {
		if v := gate(snap); strings.Contains(v.Citation["code"], string(refusal.UseNotAllowed)) {
			t.Fatalf("%s: %+v", name, v)
		}
	}
}

// TestProvisionReadsTheRecordedConsumerDomain (SEC-C2-SUPPLY-03): the
// business domain delivery checks a use's allow list against is the one
// the consumer's newest signed revision records. A delivered version that
// declares billing, which the list admits, while invoices' signed revisions
// record fulfillment fails pacto.parameters with UseNotAllowed.
func TestProvisionReadsTheRecordedConsumerDomain(t *testing.T) {
	signedInvoices := func(domain string) fleet.RawRevision {
		c := &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "invoices", Version: "0.4.0", Domain: domain}}
		return fleet.RawRevision{Bundle: &contract.Bundle{Contract: c, FS: fstest.MapFS{}}, Domain: fillDomain,
			RequestedRef: "oci://" + fillDomain + "/invoices:0.4.0", Digest: "sha256:" + strings.Repeat("a", 64),
			Provenance: &fleet.BundleProvenance{Signature: fleet.BundleSignature{Status: fleet.SignatureVerified}}}
	}
	gate := func(snap *fleet.FleetSnapshot) Verdict {
		in := provisionIn(Revision{}, consumer(c2, "database:\n  backend: obs-platform\n", offeringRef(c3, fillSchema, false)))
		in.To.Bundle.Contract.Service.Domain = "billing"
		in.Snapshot = snap
		return verdictOf(t, planOf(in), GateParameters)
	}
	if v := gate(useFleet(t, []any{"billing/invoices"}, true, signedInvoices("fulfillment"))); v.Result != Fail || !strings.Contains(v.Citation["code"], string(refusal.UseNotAllowed)) {
		t.Fatalf("a declared domain the signed revisions do not record: %+v", v)
	}
	if v := gate(useFleet(t, []any{"billing/invoices"}, true, signedInvoices("billing"))); strings.Contains(v.Citation["code"], string(refusal.UseNotAllowed)) {
		t.Fatalf("the recorded domain the list admits: %+v", v)
	}
}
