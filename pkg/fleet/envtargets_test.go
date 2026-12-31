package fleet

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/envoffering"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// envCloudSchema closes target to prod-eu and dev-eu, each a ProviderConfig
// of aws.upbound.io/v1beta1.
const envCloudSchema = `{"type":"object","additionalProperties":false,"required":["target"],"properties":{
"target":{"type":"string","enum":["prod-eu","dev-eu"],"x-pacto-provider-config":{"apiVersion":"aws.upbound.io/v1beta1","kind":"ProviderConfig"}}}}`

const envKind = "aws.upbound.io/v1beta1/ProviderConfig"

// envRev is environment-cloud 1.0.0, accepted under a rule, producing a
// cluster, whose required configuration has schema (a missing file and an
// unresolved reference add no target).
func envRev(schema string) RawRevision {
	r := csmRev("env-cloud", "1.0.0", "environment-cloud", csmRule())
	r.Bundle.Contract.Capabilities = []contract.Capability{{Type: contract.CapabilityExtension, Ref: envoffering.Capability}}
	r.Bundle.Contract.Configurations = []contract.Configuration{{Name: "default", Schema: "schema.json", Required: true}, {Name: "extra", Schema: "missing.json"},
		{Name: "shared", Ref: "oci://" + csmDomain + "/base:1.0.0"}}
	r.Bundle.FS = fstest.MapFS{"schema.json": {Data: []byte(schema)}}
	return r
}

// pcRow is a ProviderConfig of envKind named name with credential source.
func pcRow(name, source string) envoffering.ProviderConfigRow {
	return envoffering.ProviderConfigRow{APIVersion: "aws.upbound.io/v1beta1", Kind: "ProviderConfig", Name: name, Source: source, Federation: envoffering.FederationOf(source)}
}

// targetFleet is envRev(schema) beside a detection advertising obs.
func targetFleet(t *testing.T, schema string, obs ...ProviderConfigObservation) *Query {
	t.Helper()
	snap, err := Build(context.Background(), BuildOptions{Now: fixedNow},
		NewMemorySource("oci", "oci", &Collection{Revisions: []RawRevision{envRev(schema)}}),
		NewMemorySource("detected", SourceKindDetection, &Collection{Advisory: true, ProviderConfigs: obs}))
	if err != nil {
		t.Fatal(err)
	}
	return NewQuery(snap)
}

// idpObs is an idp installation in cluster c1 that listed envKind in full.
func idpObs(rows ...envoffering.ProviderConfigRow) ProviderConfigObservation {
	return ProviderConfigObservation{Cluster: "c1", AsOf: fixedNow().Add(-time.Minute), Platform: true, Kinds: []string{envKind}, Rows: rows}
}

// targets is the offering detail's targets of environment-cloud, by name.
func targets(t *testing.T, q *Query) (map[string]EnvironmentTarget, *EntityDetail) {
	t.Helper()
	d, err := q.EntityDetail(KindOffering, "environment-cloud")
	if err != nil {
		t.Fatal(err)
	}
	if d.Offering.Targets == nil {
		return nil, d
	}
	out := map[string]EnvironmentTarget{}
	for _, e := range d.Offering.Targets.Items {
		out[e.Name] = e
	}
	return out, d
}

func TestEnvironmentTargetMissing(t *testing.T) {
	got, d := targets(t, targetFleet(t, envCloudSchema, idpObs(pcRow("dev-eu", "IRSA"))))
	prod, dev := got["prod-eu"], got["dev-eu"]
	if prod.State != TargetUnavailable || prod.Code != string(refusal.ProviderConfigMissing) || prod.Parameter != "target" ||
		prod.ProviderConfig != envKind+"/prod-eu" || !strings.Contains(prod.Reason, "does not exist in cluster c1") ||
		prod.Next != "ask a platform admin to create ProviderConfig 'prod-eu' with federated identity" {
		t.Errorf("prod-eu = %+v", prod)
	}
	if dev.State != TargetAvailable || dev.Code != "" || !strings.Contains(dev.Reason, "federated identity (IRSA)") {
		t.Errorf("dev-eu = %+v", dev)
	}
	ts := d.Offering.Targets
	if ts.Completeness != CompletenessComplete || ts.AsOf == nil || !ts.AsOf.Equal(fixedNow().Add(-time.Minute)) || d.Meta.Completeness == CompletenessPartial {
		t.Errorf("targets %+v, meta %+v", ts, d.Meta)
	}
}

func TestStaticRefusedUnderIDPUnlessAllowed(t *testing.T) {
	allowed := pcRow("dev-eu", "Secret")
	allowed.StaticAllowed = true
	got, _ := targets(t, targetFleet(t, envCloudSchema, idpObs(pcRow("prod-eu", "Secret"), allowed)))
	if p := got["prod-eu"]; p.State != TargetUnavailable || p.Code != string(refusal.StaticCredentialsRefused) ||
		p.Next != "switch ProviderConfig 'prod-eu' to federated identity, or list it in platform.environments.allowStaticCredentials" {
		t.Errorf("prod-eu = %+v", p)
	}
	if d := got["dev-eu"]; d.State != TargetRisk || d.Code != "" || !strings.Contains(d.Reason, "allowStaticCredentials") {
		t.Errorf("dev-eu = %+v", d)
	}
}

func TestStaticIsRiskOutsideIDP(t *testing.T) {
	o := idpObs(pcRow("prod-eu", "Secret"))
	o.Platform = false
	if p, _ := targets(t, targetFleet(t, envCloudSchema, o)); p["prod-eu"].State != TargetRisk || !strings.Contains(p["prod-eu"].Reason, "outside profile platform") {
		t.Errorf("prod-eu = %+v", p["prod-eu"])
	}
}

// TestTargetUnknownWhenDetectionPartial: a kind not listed in full, a stale
// read, an unknown credential source, no observation and an observation
// the view hides each leave the target unknown and the answer partial,
// never missing.
func TestTargetUnknownWhenDetectionPartial(t *testing.T) {
	unlisted := idpObs()
	unlisted.Kinds = nil
	stale := idpObs()
	stale.Stale = true
	for name, tc := range map[string]struct {
		obs  []ProviderConfigObservation
		want string
	}{
		"kind not listed": {[]ProviderConfigObservation{unlisted}, "did not list " + envKind + " in full"},
		"stale":           {[]ProviderConfigObservation{stale}, "are stale"},
		"unknown source":  {[]ProviderConfigObservation{idpObs(pcRow("prod-eu", "Filesystem"))}, "credential source 'Filesystem' is not one Pacto knows"},
		"no observation":  {nil, "no installation in your view"},
	} {
		t.Run(name, func(t *testing.T) {
			got, d := targets(t, targetFleet(t, envCloudSchema, tc.obs...))
			if p := got["prod-eu"]; p.State != TargetUnknown || p.Code != "" || !strings.Contains(p.Reason, tc.want) || p.Next == "" {
				t.Errorf("prod-eu = %+v", p)
			}
			if d.Offering.Targets.Completeness != CompletenessPartial || d.Meta.Completeness != CompletenessPartial {
				t.Errorf("targets %+v, meta %+v", d.Offering.Targets, d.Meta)
			}
		})
	}
	// A view that may not read c1 drops its observation: the missing
	// ProviderConfig there reads unknown, never missing.
	q := targetFleet(t, envCloudSchema, idpObs(pcRow("dev-eu", "IRSA")))
	rq := q.Restrict(func(cluster, _ string) bool { return cluster != "c1" }, anyClusterKind(nil))
	got, _ := targets(t, rq)
	if p := got["prod-eu"]; p.State != TargetUnknown || !strings.Contains(p.Reason, "outside your view") {
		t.Errorf("hidden prod-eu = %+v", p)
	}
}

// TestTargetWithoutProviderConfigKeywordIsAvailable: an environment
// offering whose schema marks no target needs no ProviderConfig: it has no
// targets to judge and stays consumable.
func TestTargetWithoutProviderConfigKeywordIsAvailable(t *testing.T) {
	q := targetFleet(t, `{"type":"object","additionalProperties":false,"properties":{"target":{"type":"string","enum":["in-cluster"]}}}`)
	if got, d := targets(t, q); got != nil || d.Meta.Completeness == CompletenessPartial {
		t.Errorf("targets %+v, meta %+v", got, d.Meta)
	}
	if l := consumableList(t, q); len(l.Entities) != 1 {
		t.Errorf("entities = %+v", l.Entities)
	}
}

// TestConsumableExcludesOfferingWithNoTarget: an environment offering with
// no available or risk target leaves the consumable list with the code of
// why; one usable target keeps it.
func TestConsumableExcludesOfferingWithNoTarget(t *testing.T) {
	unlisted := idpObs()
	unlisted.Kinds = nil
	for name, tc := range map[string]struct {
		obs          ProviderConfigObservation
		code, want   string
		completeness Completeness
	}{
		"missing":        {idpObs(), string(refusal.ProviderConfigMissing), "ProviderConfigs the installation does not have", CompletenessComplete},
		"static refused": {idpObs(pcRow("prod-eu", "Secret")), string(refusal.StaticCredentialsRefused), "static keys profile platform refuses", CompletenessComplete},
		"unknown":        {unlisted, LimitationOfferingAcceptanceUnknown, "platform.environments.providerConfigResources", CompletenessPartial},
	} {
		t.Run(name, func(t *testing.T) {
			wantExcluded(t, consumableList(t, targetFleet(t, envCloudSchema, tc.obs)), tc.code, "environment-cloud: no target is available: prod-eu, dev-eu", tc.want, tc.completeness)
		})
	}
	if l := consumableList(t, targetFleet(t, envCloudSchema, idpObs(pcRow("dev-eu", "WebIdentity")))); len(l.Entities) != 1 {
		t.Errorf("one available target: %+v", l.Entities)
	}
}

// TestBestInstallationSpeaks: across installations the best state wins,
// and the targets are as old as the oldest read they rest on.
func TestBestInstallationSpeaks(t *testing.T) {
	older := idpObs(pcRow("dev-eu", "PodIdentity"))
	older.Cluster, older.AsOf = "c2", fixedNow().Add(-time.Hour)
	got, d := targets(t, targetFleet(t, envCloudSchema, idpObs(), older))
	if got["dev-eu"].State != TargetAvailable || got["prod-eu"].State != TargetUnavailable || !d.Offering.Targets.AsOf.Equal(older.AsOf) {
		t.Errorf("targets = %+v, asOf %v", got, d.Offering.Targets.AsOf)
	}
}

// TestOfferingRowSaysEnvironmentOffering: an offering list row says it is an
// environment offering when its provider produces a cluster, and an offering
// a service consumes says nothing, so no Add list offers environment-cloud to
// a service (cold test W8: vcluster added to payments-service).
func TestOfferingRowSaysEnvironmentOffering(t *testing.T) {
	snap, err := Build(context.Background(), BuildOptions{Now: fixedNow},
		NewMemorySource("oci", "oci", &Collection{Revisions: []RawRevision{envRev(envCloudSchema), csmRev("db", "1.0.0", "postgresql", csmRule())}}))
	if err != nil {
		t.Fatal(err)
	}
	l, err := NewQuery(snap).Entities(EntityFilter{Kinds: []EntityKind{KindOffering}})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, e := range l.Entities {
		got[e.Label] = e.EnvironmentOffering
	}
	if !got["environment-cloud"] || got["postgresql"] {
		t.Errorf("environment offerings %v, want environment-cloud alone", got)
	}
}
