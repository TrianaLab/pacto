package evidence

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func prov() Provenance                { return Provenance{Collector: "k8s-observer", DetectedAt: time.Unix(1, 0)} }
func sr(kind, name string) SubjectRef { return SubjectRef{Kind: kind, Name: name} }

// allObserved returns one Observed observation of every kind, with a correct Subject.Kind pairing.
func allObserved() []Observation {
	return []Observation{
		NewCapabilityObserved(SubjectRef{Kind: "capability", Name: "health"}, true, prov()),
		NewWorkloadObserved(SubjectRef{Kind: "service", Name: "orders"}, "service", prov()),
		NewInterfaceObserved(SubjectRef{Kind: "interface", Name: "public-api"}, "openapi", true, prov()),
		NewDependencyReachable(SubjectRef{Kind: "dependency", Name: "payments"}, true, prov()),
		NewConfigurationPresent(SubjectRef{Kind: "configuration", Name: "app"}, true, true, prov()),
		NewPersistenceObserved(SubjectRef{Kind: "service", Name: "orders"}, true, prov()),
		NewResourceProvisioned(SubjectRef{Kind: "configuration", Name: "db"},
			ProvisionedObservation{Provider: "acme-db", Phase: PhaseReady}, prov()),
	}
}

func TestRoundTrip_ObservedAndUnobserved(t *testing.T) {
	nonObserved := []Outcome{Unsupported, Failed, Stale, Insufficient}
	for _, o := range allObserved() {
		t.Run(string(o.Kind), func(t *testing.T) {
			testObservedRoundTrip(t, o)
			testUnobservedRoundTrip(t, o, nonObserved)
		})
	}
}

func testObservedRoundTrip(t *testing.T, o Observation) {
	data, err := json.Marshal(o)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(data), `"value"`) {
		t.Errorf("Observed must carry a value key: %s", data)
	}
	var back Observation
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if back.Kind != o.Kind || back.Subject != o.Subject || back.Outcome != Observed {
		t.Errorf("round-trip envelope mismatch: %+v", back)
	}
	re, err := json.Marshal(back)
	if err != nil || string(re) != string(data) {
		t.Errorf("not byte-identical re-marshal")
	}
}

func testUnobservedRoundTrip(t *testing.T, o Observation, outcomes []Outcome) {
	for _, oc := range outcomes {
		t.Run(string(oc), func(t *testing.T) {
			u, err := NewUnobserved(o.Kind, o.Subject, oc, prov())
			if err != nil {
				t.Fatalf("NewUnobserved: %v", err)
			}
			ud, err := json.Marshal(u)
			if err != nil {
				t.Fatalf("marshal unobserved: %v", err)
			}
			if strings.Contains(string(ud), `"value"`) {
				t.Errorf("must NOT carry a value key: %s", ud)
			}
			var ub Observation
			if err := json.Unmarshal(ud, &ub); err != nil {
				t.Fatalf("unmarshal unobserved: %v", err)
			}
			if ub.Outcome != oc || len(ub.Value) != 0 {
				t.Errorf("round-trip mismatch: %+v", ub)
			}
		})
	}
}

func TestConfirmedAbsent_CarriesPayload(t *testing.T) {
	o := NewInterfaceObserved(SubjectRef{Kind: "interface", Name: "public-api"}, "openapi", false, prov())
	iface, err := o.GetInterfaceObservation()
	if err != nil || iface.Present {
		t.Fatalf("confirmed-absent interface: %+v err=%v", iface, err)
	}
	data, _ := json.Marshal(o)
	if !strings.Contains(string(data), `"present":false`) {
		t.Errorf("confirmed-absent must carry present:false: %s", data)
	}
}

func TestAllGetters(t *testing.T) {
	obs := allObserved()
	if c, err := obs[0].GetCapabilityObservation(); err != nil || !c.Present {
		t.Errorf("capability getter: %+v %v", c, err)
	}
	if w, err := obs[1].GetWorkloadObservation(); err != nil || w.Type != "service" {
		t.Errorf("workload getter: %+v %v", w, err)
	}
	if i, err := obs[2].GetInterfaceObservation(); err != nil || i.Type != "openapi" || !i.Present {
		t.Errorf("interface getter: %+v %v", i, err)
	}
	if d, err := obs[3].GetDependencyObservation(); err != nil || !d.Reachable {
		t.Errorf("dependency getter: %+v %v", d, err)
	}
	if cf, err := obs[4].GetConfigurationObservation(); err != nil || !cf.Present || !cf.Conformant {
		t.Errorf("configuration getter: %+v %v", cf, err)
	}
	if p, err := obs[5].GetPersistenceObservation(); err != nil || !p.Durable {
		t.Errorf("persistence getter: %+v %v", p, err)
	}
}

func TestProvisionedGetter(t *testing.T) {
	if p, err := allObserved()[6].GetProvisionedObservation(); err != nil || p.Phase != PhaseReady || p.Provider != "acme-db" {
		t.Errorf("provisioned getter: %+v %v", p, err)
	}
}

func TestGetterGuard(t *testing.T) {
	u, _ := NewUnobserved(CapabilityObserved, SubjectRef{Kind: "capability", Name: "health"}, Failed, prov())
	if _, err := u.GetCapabilityObservation(); err == nil {
		t.Error("getter must error for non-Observed outcome")
	}
	c := NewCapabilityObserved(SubjectRef{Kind: "capability", Name: "health"}, true, prov())
	if _, err := c.GetWorkloadObservation(); err == nil {
		t.Error("getter must error on kind mismatch")
	}
	// every getter errors on a kind mismatch, exercising each get[T] path
	if _, err := c.GetInterfaceObservation(); err == nil {
		t.Error("interface getter mismatch")
	}
	if _, err := c.GetDependencyObservation(); err == nil {
		t.Error("dependency getter mismatch")
	}
	if _, err := c.GetConfigurationObservation(); err == nil {
		t.Error("configuration getter mismatch")
	}
	if _, err := c.GetPersistenceObservation(); err == nil {
		t.Error("persistence getter mismatch")
	}
	if _, err := c.GetProvisionedObservation(); err == nil {
		t.Error("provisioned getter mismatch")
	}
}

func TestUnmarshal_RejectsBadCombos(t *testing.T) {
	cases := []string{
		`{"kind":"CapabilityObserved","subject":{"kind":"capability","name":"health"},"outcome":"Failed","value":{"present":true},"provenance":{"collector":"c","detectedAt":"2026-01-01T00:00:00Z"}}`,
		`{"kind":"CapabilityObserved","subject":{"kind":"capability","name":"health"},"outcome":"Observed","provenance":{"collector":"c","detectedAt":"2026-01-01T00:00:00Z"}}`,
		`{"kind":"CapabilityObserved","subject":{"kind":"capability","name":"health"},"outcome":"","provenance":{"collector":"c","detectedAt":"2026-01-01T00:00:00Z"}}`,
		`{"kind":"Nope","subject":{"kind":"x","name":"y"},"outcome":"Failed","provenance":{"collector":"c","detectedAt":"2026-01-01T00:00:00Z"}}`,
		`{"kind":"CapabilityObserved","subject":{"kind":"capability","name":"health"},"outcome":"Observed","value":{"nope":true},"provenance":{"collector":"c","detectedAt":"2026-01-01T00:00:00Z"}}`,
		`not json`, // fails in the json scanner before UnmarshalJSON is dispatched
		`123`,      // valid JSON token, wrong shape: reaches UnmarshalJSON and fails its inner decode
		// An unknown field inside an observation is rejected (review section S8): a
		// custom UnmarshalJSON does not inherit the outer decoder's strictness, so
		// the observation must decode strictly on its own.
		`{"kind":"CapabilityObserved","subject":{"kind":"capability","name":"health"},"outcome":"Failed","provenance":{"collector":"c","detectedAt":"2026-01-01T00:00:00Z"},"surprise":1}`,
	}
	for i, s := range cases {
		var o Observation
		if err := json.Unmarshal([]byte(s), &o); err == nil {
			t.Errorf("case %d: expected rejection, got nil", i)
		}
	}
}

func TestMarshal_RejectsInvalid(t *testing.T) {
	// A hand-built invalid Observation (Observed with no value) must fail Marshal.
	bad := Observation{Kind: CapabilityObserved, Subject: SubjectRef{Kind: "capability", Name: "h"}, Outcome: Observed}
	if _, err := json.Marshal(bad); err == nil {
		t.Error("marshal of Observed-without-value must fail")
	}
}

func TestSubjectKindPairing_INV1c(t *testing.T) {
	wrong := NewWorkloadObserved(SubjectRef{Kind: "workload", Name: "orders"}, "service", prov())
	if _, err := json.Marshal(wrong); err == nil {
		t.Error("WorkloadObserved with Subject.Kind=workload must be rejected (INV-1c)")
	}
	if _, err := NewUnobserved(InterfaceObserved, SubjectRef{Kind: "service", Name: "x"}, Failed, prov()); err == nil {
		t.Error("InterfaceObserved paired with service subject must be rejected (INV-1c)")
	}
	if _, err := NewUnobserved(WorkloadObserved, SubjectRef{Kind: "service", Name: "orders"}, Observed, prov()); err == nil {
		t.Error("NewUnobserved must reject Observed outcome")
	}
	if _, err := NewUnobserved("Bogus", SubjectRef{Kind: "x", Name: "y"}, Failed, prov()); err == nil {
		t.Error("NewUnobserved must reject unknown kind")
	}
}

func TestValidateEvidenceSet(t *testing.T) {
	good := EvidenceSet{
		Subject:      SubjectRef{Kind: "service", Name: "ns/orders"},
		ContractRef:  "oci://x",
		Source:       "k8s",
		ObservedAt:   time.Unix(1, 0),
		Observations: allObserved(),
	}
	if errs := ValidateEvidenceSet(good); len(errs) != 0 {
		t.Fatalf("good set: %v", errs)
	}
	// Empty top-level fields (5) + one observation hitting each per-observation branch:
	// empty subject, empty collector, zero detectedAt, and a validate() failure.
	bad := EvidenceSet{Observations: []Observation{
		{Kind: WorkloadObserved, Subject: SubjectRef{}, Outcome: Failed, Provenance: prov()},                                                  // empty subject
		{Kind: WorkloadObserved, Subject: SubjectRef{Kind: "service", Name: "s"}, Outcome: Failed},                                            // empty collector
		{Kind: PersistenceObserved, Subject: SubjectRef{Kind: "service", Name: "s"}, Outcome: Failed, Provenance: Provenance{Collector: "c"}}, // zero detectedAt (distinct identity)
		{Kind: CapabilityObserved, Subject: SubjectRef{Kind: "capability", Name: "h"}, Outcome: Observed, Provenance: prov()},                 // validate() fail: Observed no value
	}}
	errs := ValidateEvidenceSet(bad)
	if len(errs) < 9 { // 5 top-level + 4 per-observation
		t.Fatalf("bad set must produce >=9 errors, got %d: %v", len(errs), errs)
	}
}

func TestMustMarshal_PanicsOnUnmarshalable(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("mustMarshal must panic on an unmarshalable payload, not return empty evidence")
		}
	}()
	_ = mustMarshal(make(chan int)) // channels cannot be JSON-encoded
}

func TestValidateEvidenceSet_DuplicateIdentity(t *testing.T) {
	good := func(obs ...Observation) EvidenceSet {
		return EvidenceSet{Subject: sr("service", "ns/orders"), ContractRef: "o", Source: "k8s", ObservedAt: time.Unix(1, 0), Observations: obs}
	}
	iface := func(present bool) Observation {
		return NewInterfaceObserved(sr("interface", "public-api"), "openapi", present, prov())
	}
	// duplicate identical -> rejected
	if errs := ValidateEvidenceSet(good(iface(true), iface(true))); len(errs) == 0 {
		t.Error("duplicate identical observation must be rejected")
	}
	// duplicate with conflicting payload -> rejected (this is the dangerous case)
	if errs := ValidateEvidenceSet(good(iface(true), iface(false))); len(errs) == 0 {
		t.Error("duplicate conflicting-payload observation must be rejected")
	}
	// duplicate with different Outcome -> rejected
	uns, _ := NewUnobserved(InterfaceObserved, sr("interface", "public-api"), Failed, prov())
	if errs := ValidateEvidenceSet(good(iface(true), uns)); len(errs) == 0 {
		t.Error("duplicate identity with different Outcome must be rejected")
	}
	// same Subject.Name under different ObservationKind -> valid
	sameName := good(
		NewDependencyReachable(sr("dependency", "shared"), true, prov()),
		NewConfigurationPresent(sr("configuration", "shared"), true, true, prov()),
	)
	if errs := ValidateEvidenceSet(sameName); len(errs) != 0 {
		t.Errorf("same name under different kinds must be valid: %v", errs)
	}
	// workload + persistence share the service Subject but differ in Kind -> valid
	svcScoped := good(
		NewWorkloadObserved(sr("service", "orders"), "service", prov()),
		NewPersistenceObserved(sr("service", "orders"), true, prov()),
	)
	if errs := ValidateEvidenceSet(svcScoped); len(errs) != 0 {
		t.Errorf("workload+persistence sharing a service name must be valid: %v", errs)
	}
}

func TestConfigurationObservation_ConformantField(t *testing.T) {
	cases := []struct {
		name       string
		present    bool
		conformant bool
	}{
		{"absent", false, false},
		{"present-conformant", true, true},
		{"present-nonconformant", true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o := NewConfigurationPresent(sr("configuration", "app"), tc.present, tc.conformant, prov())
			data, err := json.Marshal(o)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			var back Observation
			if err := json.Unmarshal(data, &back); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			cfg, err := back.GetConfigurationObservation()
			if err != nil {
				t.Fatalf("getter: %v", err)
			}
			if cfg.Present != tc.present || cfg.Conformant != tc.conformant {
				t.Errorf("want {present:%v conformant:%v}, got %+v", tc.present, tc.conformant, cfg)
			}
		})
	}
}

// Producers that do not set the runtime-conformance facts must emit exactly the JSON they emitted before
// those fields existed, so an older reader decoding strictly never sees a key it does not know.
func TestFactFields_OmittedWhenUnset_ByteIdentical(t *testing.T) {
	cases := map[string]struct {
		obs  Observation
		want string
	}{
		"interface":   {allObserved()[2], `{"type":"openapi","present":true}`},
		"dependency":  {allObserved()[3], `{"reachable":true}`},
		"persistence": {allObserved()[5], `{"durable":true}`},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if string(tc.obs.Value) != tc.want {
				t.Errorf("payload = %s, want %s", tc.obs.Value, tc.want)
			}
			data, err := json.Marshal(tc.obs)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			want := `{"kind":"` + string(tc.obs.Kind) + `","subject":{"kind":"` + tc.obs.Subject.Kind + `","name":"` +
				tc.obs.Subject.Name + `"},"outcome":"Observed","value":` + tc.want +
				`,"provenance":{"collector":"k8s-observer","detectedAt":"` + prov().DetectedAt.Format(time.RFC3339Nano) + `"}}`
			if string(data) != want {
				t.Errorf("marshal =\n%s\nwant\n%s", data, want)
			}
		})
	}
}

func TestFactFields_RoundTrip(t *testing.T) {
	shared := true
	iface := NewInterfaceObservation(sr("interface", "api"),
		InterfaceObservation{Type: "grpc", Present: true, Protocol: ProtocolHTTP2, Exposure: ExposureInternal}, prov())
	dep := NewDependencyObservation(sr("dependency", "billing"),
		DependencyObservation{Reachable: true, Version: "1.2.3", Undeclared: true}, prov())
	pers := NewPersistenceObservation(sr("service", "orders"),
		PersistenceObservation{Durable: true, Shared: &shared}, prov())

	for _, o := range []Observation{iface, dep, pers} {
		data, err := json.Marshal(o)
		if err != nil {
			t.Fatalf("marshal %s: %v", o.Kind, err)
		}
		var back Observation
		if err := json.Unmarshal(data, &back); err != nil {
			t.Fatalf("unmarshal %s: %v", o.Kind, err)
		}
		if string(back.Value) != string(o.Value) {
			t.Errorf("%s value = %s, want %s", o.Kind, back.Value, o.Value)
		}
	}
	if i, _ := iface.GetInterfaceObservation(); i.Protocol != ProtocolHTTP2 || i.Exposure != ExposureInternal {
		t.Errorf("interface facts lost: %+v", i)
	}
	if d, _ := dep.GetDependencyObservation(); d.Version != "1.2.3" || !d.Undeclared {
		t.Errorf("dependency facts lost: %+v", d)
	}
	if p, _ := pers.GetPersistenceObservation(); p.Shared == nil || !*p.Shared {
		t.Errorf("persistence facts lost: %+v", p)
	}
	// shared=false is a fact, not an absence: it must survive the wire as false, not vanish into nil.
	notShared := false
	local := NewPersistenceObservation(sr("service", "orders"), PersistenceObservation{Durable: true, Shared: &notShared}, prov())
	if string(local.Value) != `{"durable":true,"shared":false}` {
		t.Errorf("shared=false payload = %s", local.Value)
	}
}

// TestUnmarshal_RequiresVerdictKeys: an Observed payload missing (or nulling) a verdict-bearing key would
// decode to the zero value and read as a confirmed violation, so it is rejected; complete payloads pass.
func TestUnmarshal_RequiresVerdictKeys(t *testing.T) {
	obs := func(kind, subject, value string) string {
		return `{"kind":"` + kind + `","subject":{"kind":"` + subject + `","name":"x"},"outcome":"Observed","value":` + value +
			`,"provenance":{"collector":"c","detectedAt":"2026-01-01T00:00:00Z"}}`
	}
	reject := []string{
		obs("CapabilityObserved", "capability", `{}`),
		obs("CapabilityObserved", "capability", `{"present":null}`),
		obs("CapabilityObserved", "capability", `[]`),
		obs("CapabilityObserved", "capability", `{"present":true,"extra":1}`),
		obs("WorkloadObserved", "service", `{}`),
		obs("InterfaceObserved", "interface", `{"present":true}`),
		obs("InterfaceObserved", "interface", `{"type":"http"}`),
		obs("DependencyReachable", "dependency", `{"version":"1.0.0"}`),
		obs("ConfigurationPresent", "configuration", `{}`),
		obs("ConfigurationPresent", "configuration", `{"present":true}`),
		obs("PersistenceObserved", "service", `{"shared":true}`),
	}
	for i, s := range reject {
		var o Observation
		if err := json.Unmarshal([]byte(s), &o); err == nil {
			t.Errorf("reject case %d: expected rejection, got nil", i)
		}
	}
	accept := []string{
		obs("CapabilityObserved", "capability", `{"present":false}`),
		obs("WorkloadObserved", "service", `{"type":""}`),
		obs("InterfaceObserved", "interface", `{"type":"http","present":false}`),
		obs("DependencyReachable", "dependency", `{"reachable":false}`),
		obs("ConfigurationPresent", "configuration", `{"present":false}`),
		obs("ConfigurationPresent", "configuration", `{"present":true,"conformant":false}`),
		obs("PersistenceObserved", "service", `{"durable":false}`),
	}
	for i, s := range accept {
		var o Observation
		if err := json.Unmarshal([]byte(s), &o); err != nil {
			t.Errorf("accept case %d: %v", i, err)
		}
	}
	// First-party constructors emit every verdict key even when false (no omitempty), so they round-trip.
	s := SubjectRef{Kind: "configuration", Name: "x"}
	if _, err := json.Marshal(NewConfigurationPresent(s, true, false, prov())); err != nil {
		t.Errorf("constructor payload rejected: %v", err)
	}
}

func TestResourceProvisioned(t *testing.T) {
	obs := func(subject, outcome, value string) string {
		v := ""
		if value != "" {
			v = `"value":` + value + `,`
		}
		return `{"kind":"ResourceProvisioned","subject":{"kind":"` + subject + `","name":"db"},"outcome":"` + outcome + `",` + v +
			`"provenance":{"collector":"c","detectedAt":"2026-01-01T00:00:00Z"}}`
	}
	cases := []struct {
		name string
		in   string
		ok   bool
	}{
		{"valid observed", obs("configuration", "Observed", `{"provider":"acme-db","externalRef":"orders-db-7f","phase":"Ready","environment":"production"}`), true},
		{"dependency subject", obs("dependency", "Observed", `{"provider":"acme-db","phase":"Requested"}`), true},
		{"missing phase", obs("configuration", "Observed", `{"provider":"acme-db"}`), false},
		{"missing provider", obs("configuration", "Observed", `{"phase":"Ready"}`), false},
		{"extra key", obs("configuration", "Observed", `{"provider":"acme-db","phase":"Ready","accountId":"123"}`), false},
		{"provider not a slug", obs("configuration", "Observed", `{"provider":"Crossplane","phase":"Ready"}`), false},
		{"provider too long", obs("configuration", "Observed", `{"provider":"`+strings.Repeat("a", 64)+`","phase":"Ready"}`), false},
		{"unknown phase", obs("configuration", "Observed", `{"provider":"acme-db","phase":"Done"}`), false},
		{"externalRef control char", obs("configuration", "Observed", `{"provider":"acme-db","phase":"Ready","externalRef":"x\ny"}`), false},
		{"externalRef 253 bytes", obs("configuration", "Observed", `{"provider":"acme-db","phase":"Ready","externalRef":"`+strings.Repeat("x", 253)+`"}`), true},
		{"externalRef 254 bytes", obs("configuration", "Observed", `{"provider":"acme-db","phase":"Ready","externalRef":"`+strings.Repeat("x", 254)+`"}`), false},
		{"externalRef URL with credentials", obs("configuration", "Observed", `{"provider":"acme-db","phase":"Ready","externalRef":"postgres://orders:S3cr3t@db.internal:5432/orders"}`), false},
		{"externalRef URL with a user", obs("configuration", "Observed", `{"provider":"acme-db","phase":"Ready","externalRef":"https://admin@db.internal/orders"}`), false},
		{"externalRef URL without credentials", obs("configuration", "Observed", `{"provider":"acme-db","phase":"Ready","externalRef":"https://db.internal/orders@v2"}`), true},
		{"environment not a slug", obs("configuration", "Observed", `{"provider":"acme-db","phase":"Ready","environment":"Prod"}`), false},
		{"interface subject", obs("interface", "Observed", `{"provider":"acme-db","phase":"Ready"}`), false},
		{"unsupported with payload", obs("configuration", "Unsupported", `{"provider":"acme-db","phase":"Ready"}`), false},
		{"unsupported without payload", obs("configuration", "Unsupported", ""), true},
		{"subject environment without payload", strings.Replace(obs("configuration", "Failed", ""), `"name":"db"`, `"name":"db","environment":"production"`, 1), true},
		{"subject environment not a slug", strings.Replace(obs("configuration", "Failed", ""), `"name":"db"`, `"name":"db","environment":"Prod"`, 1), false},
		{"subject environment on an Observed report", strings.Replace(obs("configuration", "Observed", `{"provider":"acme-db","phase":"Ready"}`), `"name":"db"`, `"name":"db","environment":"production"`, 1), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var o Observation
			err := json.Unmarshal([]byte(tc.in), &o)
			if (err == nil) != tc.ok {
				t.Errorf("ok=%v, err=%v", tc.ok, err)
			}
		})
	}
	if !ResourceProvisioned.Known() || ObservationKind("Bogus").Known() {
		t.Error("Known must report ResourceProvisioned and reject an unknown kind")
	}
}

// Only a non-Observed ResourceProvisioned observation carries a subject
// environment, and the evidence set subject never does.
func TestSubjectEnvironmentScope(t *testing.T) {
	if _, err := NewUnobserved(CapabilityObserved, SubjectRef{Kind: "capability", Name: "c", Environment: "production"}, Insufficient, prov()); err == nil {
		t.Error("a runtime kind accepted a subject environment")
	}
	o, err := NewUnobserved(ResourceProvisioned, SubjectRef{Kind: "configuration", Name: "db", Environment: "production"}, Failed, prov())
	if err != nil || o.ProvisionedEnvironment() != "production" {
		t.Fatalf("observation = %+v, %v", o, err)
	}
	observed := NewResourceProvisioned(SubjectRef{Kind: "configuration", Name: "db"}, ProvisionedObservation{Provider: "acme-db", Phase: PhaseReady, Environment: "staging"}, prov())
	if observed.ProvisionedEnvironment() != "staging" {
		t.Errorf("Observed environment = %q, want the payload's", observed.ProvisionedEnvironment())
	}
	es := EvidenceSet{Subject: SubjectRef{Kind: "resource", Name: "r", Environment: "production"}, ContractRef: "oci://x/y@sha256:" + strings.Repeat("a", 64), Source: "s", ObservedAt: prov().DetectedAt, Observations: []Observation{o}}
	if errs := ValidateEvidenceSet(es); len(errs) != 1 {
		t.Errorf("errors = %v, want one for the set subject environment", errs)
	}
}

func TestObservationDetailRefusedOnObserved(t *testing.T) {
	o := NewCapabilityObserved(sr("capability", "health"), true, prov())
	o.Detail = "why"
	if err := o.validate(); err == nil {
		t.Fatal("an Observed observation must not carry a detail")
	}
	if _, err := NewUnobservedDetail(CapabilityObserved, sr("capability", "health"), Observed, prov(), "why"); err == nil {
		t.Fatal("NewUnobservedDetail must refuse Observed")
	}
}

func TestObservationDetailBounded(t *testing.T) {
	subj := sr("configuration", "app")
	if _, err := NewUnobservedDetail(ConfigurationPresent, subj, Unsupported, prov(), strings.Repeat("x", MaxObservationDetail+1)); err == nil {
		t.Fatal("a detail past the bound must be refused")
	}
	o, err := NewUnobservedDetail(ConfigurationPresent, subj, Unsupported, prov(), strings.Repeat("x", MaxObservationDetail))
	if err != nil || len(o.Detail) != MaxObservationDetail {
		t.Fatalf("a detail at the bound must be kept: %v", err)
	}
}

func TestObservationDetailNeverSerialized(t *testing.T) {
	subj := sr("configuration", "app")
	plain, err := NewUnobserved(ConfigurationPresent, subj, Unsupported, prov())
	if err != nil {
		t.Fatal(err)
	}
	withDetail, err := NewUnobservedDetail(ConfigurationPresent, subj, Unsupported, prov(), "the operator may not read Secret ns/app")
	if err != nil {
		t.Fatal(err)
	}
	want, _ := json.Marshal(plain)
	got, err := json.Marshal(withDetail)
	if err != nil || string(got) != string(want) {
		t.Fatalf("marshal with a detail = %s (%v), want %s", got, err, want)
	}
	var back Observation
	if err := json.Unmarshal(got, &back); err != nil || back.Detail != "" {
		t.Fatalf("unmarshal must leave Detail empty: %q %v", back.Detail, err)
	}
}

func TestEnvelopeWithDetailRejected(t *testing.T) {
	data := `{"Subject":{"kind":"service","name":"ns/orders"},"Source":"k8s","ObservedAt":"2026-01-01T00:00:00Z",` +
		`"Observations":[{"kind":"ConfigurationPresent","subject":{"kind":"configuration","name":"app"},"outcome":"Unsupported",` +
		`"provenance":{"collector":"c","detectedAt":"2026-01-01T00:00:00Z"},"detail":"injected"}]}`
	var es EvidenceSet
	if err := json.Unmarshal([]byte(data), &es); err == nil {
		t.Fatal("an observation carrying a detail key must fail the strict decode")
	}
}

func TestExtensionSubject(t *testing.T) {
	cases := []struct {
		s    SubjectRef
		want bool
	}{
		{SubjectRef{Kind: "capability", Name: "x.acme.io/backup"}, true},
		{SubjectRef{Kind: "capability", Name: "health"}, false},
		{SubjectRef{Kind: "capability", Name: "metrics"}, false},
		{SubjectRef{Kind: "capability", Name: "cap1"}, false},
		{SubjectRef{Kind: "service", Name: "a/b"}, false},
	}
	for _, c := range cases {
		if got := ExtensionSubject(c.s); got != c.want {
			t.Errorf("ExtensionSubject(%+v) = %v, want %v", c.s, got, c.want)
		}
	}
}

func TestCapabilityObservationDetailsTable(t *testing.T) {
	obs := func(name, outcome, value string) string {
		v := ""
		if value != "" {
			v = `"value":` + value + `,`
		}
		return `{"kind":"CapabilityObserved","subject":{"kind":"capability","name":"` + name + `"},"outcome":"` + outcome + `",` + v +
			`"provenance":{"collector":"c","detectedAt":"2026-01-01T00:00:00Z"}}`
	}
	big := `{"k":"` + strings.Repeat("x", MaxCapabilityDetailsBytes-7) + `"}`
	if len(big) != MaxCapabilityDetailsBytes+1 {
		t.Fatalf("fixture is %d bytes", len(big))
	}
	cases := []struct {
		name, json, wantErr string
	}{
		{"details on extension", obs("x.acme.io/backup", "Observed", `{"present":true,"details":{"lastBackup":"2026-11-22T03:00:00Z"}}`), ""},
		{"extension without details", obs("x.acme.io/backup", "Observed", `{"present":false}`), ""},
		{"details on health", obs("health", "Observed", `{"present":true,"details":{"a":1}}`), "only an extension capability carries details"},
		{"details array", obs("x.acme.io/backup", "Observed", `{"present":true,"details":[1]}`), "details must be a JSON object"},
		{"details null", obs("x.acme.io/backup", "Observed", `{"present":true,"details":null}`), "details must be a JSON object"},
		{"details too large", obs("x.acme.io/backup", "Observed", `{"present":true,"details":`+big+`}`), "details exceed"},
		{"healthy on extension", obs("x.acme.io/backup", "Observed", `{"present":true,"healthy":true}`), "reports present only"},
		{"healthy on health", obs("health", "Observed", `{"present":true,"healthy":true}`), ""},
		{"details on non-Observed", obs("x.acme.io/backup", "Failed", `{"present":true,"details":{}}`), "must not carry a value payload"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var o Observation
			err := json.Unmarshal([]byte(c.json), &o)
			switch {
			case c.wantErr == "" && err != nil:
				t.Fatalf("unexpected error: %v", err)
			case c.wantErr != "" && (err == nil || !strings.Contains(err.Error(), c.wantErr)):
				t.Fatalf("error = %v, want %q", err, c.wantErr)
			}
		})
	}
}

func TestProvisionedMismatchesBounded(t *testing.T) {
	base := ProvisionedObservation{Provider: "acme-db", Phase: PhaseReady}
	paths := make([]string, MaxProvisionMismatches)
	for i := range paths {
		paths[i] = fmt.Sprintf("spec.field%d", i)
	}
	base.Mismatches = paths
	if err := ValidateProvisioned(base); err != nil {
		t.Errorf("%d mismatches refused: %v", MaxProvisionMismatches, err)
	}
	base.Mismatches = append(paths, "spec.one-more")
	if err := ValidateProvisioned(base); err == nil {
		t.Errorf("%d mismatches accepted", MaxProvisionMismatches+1)
	}
	base.Mismatches = []string{strings.Repeat("a", 254)}
	if err := ValidateProvisioned(base); err == nil {
		t.Error("a 254-byte path accepted")
	}
}

func TestProvisionedMismatchRejectsValues(t *testing.T) {
	for _, path := range []string{"spec.storageGi: declared 50, observed 20", "a=b", "spec.size 20", "", "spec:x"} {
		p := ProvisionedObservation{Provider: "acme-db", Phase: PhaseReady, Mismatches: []string{path}}
		if err := ValidateProvisioned(p); err == nil {
			t.Errorf("mismatch %q accepted", path)
		}
	}
	ok := ProvisionedObservation{Provider: "acme-db", Phase: PhaseReady, Mismatches: []string{"spec.storageGi", "spec.tags[0]", "spec.parameters.max_conn-x"}}
	if err := ValidateProvisioned(ok); err != nil {
		t.Errorf("dot paths refused: %v", err)
	}
}

func TestProvisionedUsageNotReportedRoundTrip(t *testing.T) {
	in := `{"kind":"ResourceProvisioned","subject":{"kind":"configuration","name":"db"},"outcome":"Observed",` +
		`"value":{"provider":"acme-db","phase":"Ready","usageNotReported":true,"mismatches":["spec.storageGi"]},` +
		`"provenance":{"collector":"c","detectedAt":"2026-01-01T00:00:00Z"}}`
	var o Observation
	if err := json.Unmarshal([]byte(in), &o); err != nil {
		t.Fatal(err)
	}
	p, err := o.GetProvisionedObservation()
	if err != nil || !p.UsageNotReported || !slices.Equal(p.Mismatches, []string{"spec.storageGi"}) {
		t.Fatalf("payload = %+v, %v", p, err)
	}
	out, err := json.Marshal(o)
	if err != nil || !strings.Contains(string(out), `"usageNotReported":true`) || !strings.Contains(string(out), `"mismatches":["spec.storageGi"]`) {
		t.Errorf("round trip = %s, %v", out, err)
	}
	bad := strings.Replace(in, `["spec.storageGi"]`, `["a=b"]`, 1)
	if err := json.Unmarshal([]byte(bad), &o); err == nil {
		t.Error("a mismatch value accepted on decode")
	}
	plain, _ := json.Marshal(NewResourceProvisioned(SubjectRef{Kind: "configuration", Name: "db"}, ProvisionedObservation{Provider: "acme-db", Phase: PhaseReady}, prov()))
	if strings.Contains(string(plain), "usageNotReported") || strings.Contains(string(plain), "mismatches") {
		t.Errorf("unset fields serialized: %s", plain)
	}
}

func TestProvisionedWrapState(t *testing.T) {
	for _, w := range []string{"", WrapObserve, WrapReadyToManage, WrapValuesUnobservable} {
		if err := ValidateProvisioned(ProvisionedObservation{Provider: "acme-db", Phase: PhaseReady, Wrap: w}); err != nil {
			t.Errorf("wrap %q refused: %v", w, err)
		}
	}
	if ValidateProvisioned(ProvisionedObservation{Provider: "acme-db", Phase: PhaseReady, Wrap: "managed"}) == nil {
		t.Error("an unknown wrap state accepted")
	}
}

// TestProvisionedConnectionSecret: the connection Secret is a Kubernetes
// object name or nothing, never a value.
func TestProvisionedConnectionSecret(t *testing.T) {
	for _, s := range []string{"", "orders-db-production", "a.b"} {
		if err := ValidateProvisioned(ProvisionedObservation{Provider: "acme-db", Phase: PhaseReady, ConnectionSecret: s}); err != nil {
			t.Errorf("secret %q refused: %v", s, err)
		}
	}
	for _, s := range []string{"Orders", "a=b", "-a", strings.Repeat("a", 254)} {
		if ValidateProvisioned(ProvisionedObservation{Provider: "acme-db", Phase: PhaseReady, ConnectionSecret: s}) == nil {
			t.Errorf("secret %q accepted", s)
		}
	}
}

// TestProvisionedComposed: what a resource composed is a bounded list of
// Kind[.group]/name refs, never a value.
func TestProvisionedComposed(t *testing.T) {
	ok := []string{"Secret/orders-db-staging-app", "Cluster.postgresql.cnpg.io/orders-db-staging", "HelmRelease.helm.toolkit.fluxcd.io/a.b"}
	if err := ValidateProvisioned(ProvisionedObservation{Provider: "acme-db", Phase: PhaseDeleting, Composed: ok}); err != nil {
		t.Errorf("composed %v refused: %v", ok, err)
	}
	for _, c := range []string{"secret/x/y", "Secret", "Secret/Orders", "1Secret/x", "Secret.Apps/x", "Secret/" + strings.Repeat("a", 254), strings.Repeat("A", 64) + "/x", "Secret." + strings.Repeat("a", 254) + "/x"} {
		if ValidateProvisioned(ProvisionedObservation{Provider: "acme-db", Phase: PhaseReady, Composed: []string{c}}) == nil {
			t.Errorf("composed %q accepted", c)
		}
	}
	if ValidateProvisioned(ProvisionedObservation{Provider: "acme-db", Phase: PhaseReady, Composed: make([]string, MaxProvisionComposed+1)}) == nil {
		t.Error("composed past its bound accepted")
	}
}

// TestConfigurationMismatchesRoundTrip: parameter mismatches survive the
// strict decode, and a conformant observation carries none on the wire.
func TestConfigurationMismatchesRoundTrip(t *testing.T) {
	want := ParameterMismatch{Code: "ParameterOutOfRange", Path: "values.storageGi"}
	raw, err := json.Marshal(NewConfigurationPresent(SubjectRef{Kind: "configuration", Name: "db"}, true, false, prov(), want))
	if err != nil {
		t.Fatal(err)
	}
	var o Observation
	if err := json.Unmarshal(raw, &o); err != nil {
		t.Fatal(err)
	}
	if p, err := o.GetConfigurationObservation(); err != nil || len(p.Mismatches) != 1 || p.Mismatches[0] != want {
		t.Fatalf("got %+v, %v", p, err)
	}
	clean, _ := json.Marshal(NewConfigurationPresent(SubjectRef{Kind: "configuration", Name: "db"}, true, true, prov()))
	if strings.Contains(string(clean), "mismatches") {
		t.Fatalf("a conformant observation names mismatches: %s", clean)
	}
}

func TestProvisionedObservationExpiresAtRoundTrip(t *testing.T) {
	in := `{"kind":"ResourceProvisioned","subject":{"kind":"configuration","name":"cert"},"outcome":"Observed",` +
		`"value":{"provider":"acme-tls","phase":"Ready","expiresAt":"2026-12-01T10:00:00Z","reason":"renewal pending"},` +
		`"provenance":{"collector":"c","detectedAt":"2026-01-01T00:00:00Z"}}`
	var o Observation
	if err := json.Unmarshal([]byte(in), &o); err != nil {
		t.Fatal(err)
	}
	p, err := o.GetProvisionedObservation()
	want := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	if err != nil || p.ExpiresAt == nil || !p.ExpiresAt.Equal(want) || p.Reason != "renewal pending" {
		t.Fatalf("payload = %+v, %v", p, err)
	}
	out, err := json.Marshal(o)
	if err != nil || !strings.Contains(string(out), `"expiresAt":"2026-12-01T10:00:00Z"`) || !strings.Contains(string(out), `"reason":"renewal pending"`) {
		t.Errorf("round trip = %s, %v", out, err)
	}
}

func TestProvisionedObservationReasonBounded(t *testing.T) {
	ok := ProvisionedObservation{Provider: "acme-tls", Phase: PhaseFailed, Reason: strings.Repeat("a", MaxProvisionReasonBytes)}
	if err := ValidateProvisioned(ok); err != nil {
		t.Errorf("a %d-byte reason refused: %v", MaxProvisionReasonBytes, err)
	}
	for name, reason := range map[string]string{
		"too long":    strings.Repeat("a", MaxProvisionReasonBytes+1),
		"control":     "issuer down\x1b[2J",
		"newline":     "line\nbreak",
		"credentials": "cannot reach postgres://admin:secret@db:5432",
	} {
		if ValidateProvisioned(ProvisionedObservation{Provider: "acme-tls", Phase: PhaseFailed, Reason: reason}) == nil {
			t.Errorf("%s reason accepted", name)
		}
	}
	// BoundProvisionReason makes any text a valid reason, or drops it.
	long := strings.Repeat("é", MaxProvisionReasonBytes) // two bytes a rune: cut on a rune boundary
	for in, want := range map[string]string{
		"issuer\nletsencrypt is down": "issuer letsencrypt is down",
		"see https://u:p@host/x":      "",
		"  ":                          "",
	} {
		if got := BoundProvisionReason(in); got != want {
			t.Errorf("BoundProvisionReason(%q) = %q, want %q", in, got, want)
		}
	}
	if got := BoundProvisionReason(long); len(got) > MaxProvisionReasonBytes || !utf8.ValidString(got) ||
		ValidateProvisioned(ProvisionedObservation{Provider: "acme-tls", Phase: PhaseFailed, Reason: got}) != nil {
		t.Errorf("bounded reason %q is not valid", got)
	}
}

// TestProvisionedObservationKeepsKeys: every key keeps its JSON name, and the
// optional ones stay off the wire when unset.
func TestProvisionedObservationKeepsKeys(t *testing.T) {
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	full, _ := json.Marshal(ProvisionedObservation{Provider: "p", ExternalRef: "r", Phase: PhaseReady, Environment: "e",
		UsageNotReported: true, Mismatches: []string{"a"}, Wrap: WrapObserve, ExpiresAt: &at, Reason: "x"})
	var keys map[string]any
	_ = json.Unmarshal(full, &keys)
	want := []string{"environment", "expiresAt", "externalRef", "mismatches", "phase", "provider", "reason", "usageNotReported", "wrap"}
	if got := slices.Sorted(maps.Keys(keys)); !slices.Equal(got, want) {
		t.Errorf("keys = %v, want %v", got, want)
	}
	plain, _ := json.Marshal(ProvisionedObservation{Provider: "p", Phase: PhaseReady})
	if string(plain) != `{"provider":"p","phase":"Ready"}` {
		t.Errorf("minimal report = %s", plain)
	}
}

// TestExpiresAtDecodeFailureUnknown: a reader refuses a report with a key it
// does not know, as a release-B reader refuses expiresAt, and a malformed
// expiry, naming why; the report never reaches the fleet, which then reads
// the resource Unknown.
func TestExpiresAtDecodeFailureUnknown(t *testing.T) {
	base := `{"kind":"ResourceProvisioned","subject":{"kind":"configuration","name":"cert"},"outcome":"Observed",` +
		`"value":{"provider":"acme-tls","phase":"Ready",VALUE},"provenance":{"collector":"c","detectedAt":"2026-01-01T00:00:00Z"}}`
	for value, why := range map[string]string{`"notAfter":"2026-12-01T10:00:00Z"`: "notAfter", `"expiresAt":"tomorrow"`: `parsing time "tomorrow"`} {
		var o Observation
		err := json.Unmarshal([]byte(strings.Replace(base, "VALUE", value, 1)), &o)
		if err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("%s: decode error = %v, want one naming %s", value, err, why)
		}
	}
}

// A produced cluster is checked like externalRef: every field set, bounded,
// printable and free of URL credentials, the kubeconfig Secret namespace/name.
func TestProducedClusterBounded(t *testing.T) {
	ok := ProducedCluster{UID: "4b2a-uid", OIDCIssuer: "https://oidc.pr-482.example", MemberKeyID: "member-1",
		KubeconfigSecret: "pacto-env-pr-482/pr-482-kubeconfig"}
	base := ProvisionedObservation{Provider: "environment-vcluster", Phase: PhaseReady, Environment: "pr-482", Cluster: &ok}
	if err := ValidateProvisioned(base); err != nil {
		t.Fatalf("a complete cluster refused: %v", err)
	}
	for name, edit := range map[string]func(*ProducedCluster){
		"empty uid":        func(c *ProducedCluster) { c.UID = "" },
		"long issuer":      func(c *ProducedCluster) { c.OIDCIssuer = "https://" + strings.Repeat("a", MaxProducedClusterBytes) },
		"control char":     func(c *ProducedCluster) { c.MemberKeyID = "k\x1b1" },
		"space":            func(c *ProducedCluster) { c.MemberKeyID = "k 1" },
		"credential url":   func(c *ProducedCluster) { c.OIDCIssuer = "https://user:pass@oidc.example" },
		"secret no ns":     func(c *ProducedCluster) { c.KubeconfigSecret = "pr-482-kubeconfig" },
		"secret bad ns":    func(c *ProducedCluster) { c.KubeconfigSecret = "Not_A_NS/x" },
		"secret no name":   func(c *ProducedCluster) { c.KubeconfigSecret = "pacto-environments/" },
		"secret two parts": func(c *ProducedCluster) { c.KubeconfigSecret = "a/b/c" },
		"ca not pem":       func(c *ProducedCluster) { c.IssuerCA = "not a certificate" },
		"ca a key": func(c *ProducedCluster) {
			c.IssuerCA = "-----BEGIN PRIVATE KEY-----\nAAAA\n-----END PRIVATE KEY-----\n"
		},
		"ca trailing text": func(c *ProducedCluster) { c.IssuerCA = testCA + "tail" },
		"ca too long":      func(c *ProducedCluster) { c.IssuerCA = strings.Repeat(testCA, MaxIssuerCABytes/len(testCA)+1) },
	} {
		c := ok
		edit(&c)
		p := base
		p.Cluster = &c
		if err := ValidateProvisioned(p); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	raw, _ := json.Marshal(base)
	if !strings.Contains(string(raw), `"cluster":{"uid":"4b2a-uid","oidcIssuer":"https://oidc.pr-482.example","memberKeyID":"member-1","kubeconfigSecret":"pacto-env-pr-482/pr-482-kubeconfig"}`) {
		t.Errorf("wire form = %s", raw)
	}
}

// testCA is a PEM certificate block (its body is never parsed).
const testCA = "-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----\n"

// TestProducedClusterIssuerCA: a cluster may name the PEM certificate
// authority its issuer serves with, and one or more certificate blocks pass.
func TestProducedClusterIssuerCA(t *testing.T) {
	c := ProducedCluster{UID: "4b2a-uid", OIDCIssuer: "https://oidc.pr-482.example", MemberKeyID: "member-1",
		KubeconfigSecret: "pacto-env-pr-482/pr-482-kubeconfig", IssuerCA: testCA + testCA}
	if err := c.Validate(); err != nil {
		t.Fatalf("a cluster with its issuer CA refused: %v", err)
	}
}

// TestProvisionedObjects: each object names a kind Pacto reads, a condition
// that kind reports, a Kubernetes status, a sha256 hash and an object name;
// a NetworkPolicy never reads Enforced False, and a report holds at most
// MaxProvisionObjects.
func TestProvisionedObjects(t *testing.T) {
	ok := ProvisionedObject{Kind: "Gateway", Name: "infra/shared", Hash: "sha256:" + strings.Repeat("0", 64),
		Condition: ConditionProgrammed, Status: ConditionFalse}
	p := ProvisionedObservation{Provider: "gateway-api", Phase: PhaseReady, Objects: []ProvisionedObject{ok,
		{Kind: "NetworkPolicy", Name: "deny", Hash: ok.Hash, Condition: ConditionEnforced, Status: ConditionUnknown}}}
	if err := ValidateProvisioned(p); err != nil {
		t.Fatal(err)
	}
	for name, mod := range map[string]func(*ProvisionedObject){
		"kind":           func(o *ProvisionedObject) { o.Kind = "Pod" },
		"condition":      func(o *ProvisionedObject) { o.Condition = ConditionReady },
		"status":         func(o *ProvisionedObject) { o.Status = "Maybe" },
		"enforced false": func(o *ProvisionedObject) { o.Kind, o.Condition = "NetworkPolicy", ConditionEnforced },
		"hash":           func(o *ProvisionedObject) { o.Hash = "md5:00" },
		"name":           func(o *ProvisionedObject) { o.Name = "A/B/C" },
		"long name":      func(o *ProvisionedObject) { o.Name = strings.Repeat("a", 63) + "/" + strings.Repeat("a", 254) },
	} {
		o := ok
		mod(&o)
		if err := ValidateProvisioned(ProvisionedObservation{Provider: "gateway-api", Phase: PhaseReady, Objects: []ProvisionedObject{o}}); err == nil {
			t.Errorf("%s: accepted %+v", name, o)
		}
	}
	p.Objects = make([]ProvisionedObject, MaxProvisionObjects+1)
	if err := ValidateProvisioned(p); err == nil {
		t.Error("too many objects accepted")
	}
}

func TestValidateProvisionedBoundsStatus(t *testing.T) {
	base := ProvisionedObservation{Provider: "acme-db", Phase: PhaseReady}
	full := map[string]string{}
	for i := range MaxProvisionStatus {
		full[fmt.Sprintf("endpoints.e%d", i)] = "https://e.example.io:443"
	}
	base.Status = full
	if err := ValidateProvisioned(base); err != nil {
		t.Errorf("%d status values refused: %v", MaxProvisionStatus, err)
	}
	more := maps.Clone(full)
	more["endpoints.one-more"] = "x"
	for name, st := range map[string]map[string]string{
		"17 values":       more,
		"513 bytes":       {"endpoints.otlp": strings.Repeat("a", MaxProvisionStatusBytes+1)},
		"credentials":     {"endpoints.otlp": "https://user:secret@otlp.example.io"},
		"not printable":   {"endpoints.otlp": "a\x1b[31m"},
		"path with value": {"endpoints otlp=1": "x"},
	} {
		base.Status = st
		if err := ValidateProvisioned(base); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if !ValidStatusValue(strings.Repeat("a", MaxProvisionStatusBytes)) || ValidStatusValue("ftp://u:p@h") {
		t.Error("ValidStatusValue disagrees with the bounds")
	}
}
