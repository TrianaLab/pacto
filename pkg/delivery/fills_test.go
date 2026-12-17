package delivery

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

const otlpURL = "https://otlp.obs.example.io:443"

// telemetrySlots are the slots of a core whose use backend fills endpoint
// from the used configuration's endpoints.otlp.
var telemetrySlots = []schemax.Slot{{Path: "backend", Kind: schemax.SlotUse, Serves: "otlp", Fills: map[string]string{"endpoint": "endpoints.otlp"}}}

// otlpReport is a verified, Observed report of obs-platform's configuration
// name in env, observed at, holding endpoints.otlp.
func otlpReport(name, env string, at time.Time) fleet.ProvisioningRecord {
	return fleet.ProvisioningRecord{Service: "obs-platform", Name: name, Kind: "configuration", Environment: env, Verified: true,
		Outcome: string(evidence.Observed), Phase: string(evidence.PhaseReady), ObservedAt: at, Status: map[string]string{"endpoints.otlp": otlpURL}}
}

func reportsSnap(reports ...fleet.ProvisioningRecord) *fleet.FleetSnapshot {
	return &fleet.FleetSnapshot{GeneratedAt: now, Provisioning: reports}
}

func TestFillWritesTheSiblingFromTheSignedReport(t *testing.T) {
	older := otlpReport("lgtm", "prod", now.Add(-2*time.Minute))
	older.Status = map[string]string{"endpoints.otlp": "https://old.example.io:443"}
	values := map[string]any{"backend": "obs-platform"}
	filled, unknown := fillUses("telemetry", values, telemetrySlots, "prod", reportsSnap(older, otlpReport("lgtm", "prod", now.Add(-time.Minute)),
		otlpReport("lgtm", "dev", now)))
	if values["endpoint"] != otlpURL || filled["endpoint"] != otlpURL || unknown != nil {
		t.Fatalf("values %v, filled %v, unknown %v", values, filled, unknown)
	}
	// A value naming the configuration and another environment reads that report.
	values = map[string]any{"backend": "obs-platform/lgtm@dev"}
	if _, unknown := fillUses("telemetry", values, telemetrySlots, "prod", reportsSnap(otlpReport("lgtm", "dev", now))); values["endpoint"] != otlpURL || unknown != nil {
		t.Fatalf("values %v, unknown %v", values, unknown)
	}
}

func TestFillUnknownWithoutReport(t *testing.T) {
	unsigned := otlpReport("lgtm", "prod", now)
	unsigned.Verified = false
	values := map[string]any{"backend": "obs-platform"}
	_, unknown := fillUses("telemetry", values, telemetrySlots, "prod", reportsSnap(unsigned))
	if want := []string{"telemetry.endpoint: obs-platform has no signed report holding endpoints.otlp in prod"}; !slices.Equal(unknown, want) {
		t.Fatalf("unknown %v, want %v", unknown, want)
	}
	if _, set := values["endpoint"]; set {
		t.Fatalf("endpoint set with no report: %v", values)
	}
	if _, unknown := fillUses("telemetry", values, telemetrySlots, "prod", nil); len(unknown) != 1 || !strings.Contains(unknown[0], "no operational graph") {
		t.Fatalf("no snapshot: %v", unknown)
	}
	values = map[string]any{"backend": "obs-platform@1.2.0"}
	if _, unknown := fillUses("telemetry", values, telemetrySlots, "prod", reportsSnap()); len(unknown) != 1 || !strings.Contains(unknown[0], "an environment name goes after @") {
		t.Fatalf("a version after @: %v", unknown)
	}
}

func TestFillUnknownOnStaleReport(t *testing.T) {
	values := map[string]any{"backend": "obs-platform"}
	_, unknown := fillUses("telemetry", values, telemetrySlots, "prod", reportsSnap(otlpReport("lgtm", "prod", now.Add(-fleet.RecentEvidenceWindow-time.Minute))))
	if len(unknown) != 1 || !strings.Contains(unknown[0], "older than the provisioning window") || values["endpoint"] != nil {
		t.Fatalf("values %v, unknown %v", values, unknown)
	}
}

func TestFillUnknownWhenTwoConfigurationsReport(t *testing.T) {
	values := map[string]any{"backend": "obs-platform"}
	snap := reportsSnap(otlpReport("lgtm", "prod", now), otlpReport("lgtm-eu", "prod", now))
	_, unknown := fillUses("telemetry", values, telemetrySlots, "prod", snap)
	if len(unknown) != 1 || !strings.Contains(unknown[0], "lgtm and lgtm-eu") || values["endpoint"] != nil {
		t.Fatalf("values %v, unknown %v", values, unknown)
	}
	values = map[string]any{"backend": "obs-platform/lgtm-eu"}
	if _, unknown := fillUses("telemetry", values, telemetrySlots, "prod", snap); values["endpoint"] != otlpURL || unknown != nil {
		t.Fatalf("named configuration: values %v, unknown %v", values, unknown)
	}
}

func TestHandWrittenSiblingWithoutUseIsKept(t *testing.T) {
	values := map[string]any{"endpoint": "https://collector.example.io:4317"}
	filled, unknown := fillUses("telemetry", values, telemetrySlots, "prod", nil)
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
	filled, _ := fillUses("app", values, slots, "prod", reportsSnap(otlpReport("lgtm", "prod", now)))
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
	report := fleet.ProvisioningRecord{Service: "edge-gw", Name: "gateway", Kind: "configuration", Environment: "prod", Verified: true,
		Outcome: string(evidence.Observed), Phase: string(evidence.PhaseReady), ObservedAt: now, Status: map[string]string{"address": "10.0.0.5"}}
	values := map[string]any{"name": "grafana.obs.example.io", "type": "A", "gateway": "edge-gw"}
	filled, unknown := fillUses("ui-dns", values, slots, "prod", reportsSnap(report))
	if values["target"] != "10.0.0.5" || filled["target"] != "10.0.0.5" || unknown != nil {
		t.Fatalf("values %v, filled %v, unknown %v", values, filled, unknown)
	}
}

// TestFillReadsAReportTheSnapshotDropped: the snapshot keeps only reports
// of the revisions it holds, never the used service's; its verified,
// Observed raw report fills the sibling, and an unsigned one does not.
func TestFillReadsAReportTheSnapshotDropped(t *testing.T) {
	raw := fleet.RawProvisioning{Service: "obs-platform", Kind: "configuration", Name: "lgtm", Environment: "prod", Verified: true,
		Outcome: string(evidence.Observed), ObservedAt: now.Add(-time.Minute), Status: map[string]string{"endpoints.otlp": otlpURL}}
	unsigned := raw
	unsigned.Verified, unsigned.Status = false, map[string]string{"endpoints.otlp": "https://forged.example.io:443"}
	values := map[string]any{"backend": "obs-platform"}
	if _, unknown := fillUses("telemetry", values, telemetrySlots, "prod", reportsSnap(), raw, unsigned); values["endpoint"] != otlpURL || unknown != nil {
		t.Fatalf("values %v, unknown %v", values, unknown)
	}
	values = map[string]any{"backend": "obs-platform"}
	if _, unknown := fillUses("telemetry", values, telemetrySlots, "prod", reportsSnap(), unsigned); len(unknown) != 1 {
		t.Fatalf("an unsigned raw report filled %v", values)
	}
}
