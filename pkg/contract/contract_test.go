package contract

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

func TestInterfaceLifecycle_SunsetReached(t *testing.T) {
	noon := func(s string) time.Time { d, _ := time.Parse(time.DateOnly, s); return d.Add(12 * time.Hour) }
	l := &InterfaceLifecycle{Deprecated: "2026-01-15", Sunset: "2026-07-01"}
	if l.SunsetReached(noon("2026-06-30")) {
		t.Error("the day before the sunset")
	}
	if !l.SunsetReached(noon("2026-07-01")) || !l.SunsetReached(noon("2026-07-02")) {
		t.Error("on and after the sunset")
	}
	if got := l.String(); got != "deprecated 2026-01-15, sunset 2026-07-01" {
		t.Errorf("String() = %q", got)
	}
	if got := (&InterfaceLifecycle{Deprecated: "2026-01-15", Successor: "v2"}).String(); got != "deprecated 2026-01-15, successor v2" {
		t.Errorf("String() = %q", got)
	}
	for _, s := range []string{"", "soon"} {
		if (&InterfaceLifecycle{Sunset: s}).SunsetReached(noon("2099-01-01")) {
			t.Errorf("sunset %q is never reached", s)
		}
	}
}

func TestRequired_SerializationRoundTrip(t *testing.T) {
	// required is MANDATORY in the v2 schema, so a false value MUST survive marshaling
	// (no omitempty) or the re-emitted contract would fail the schema on reload. Spec section 5.2.
	c := Contract{
		PactoVersion:   "2.0",
		Service:        Service{Name: "orders", Version: "1.0.0"},
		Dependencies:   []Dependency{{Name: "dep", Ref: "oci://x", Required: false, Compatibility: "^1.0.0"}},
		Configurations: []Configuration{{Name: "cfg", Schema: "config/schema.json", Required: false}},
	}
	for _, tc := range []struct {
		val      bool
		yamlWant string
		jsonWant string
	}{
		{false, "required: false", `"required":false`},
		{true, "required: true", `"required":true`},
	} {
		c.Dependencies[0].Required = tc.val
		c.Configurations[0].Required = tc.val
		y, err := yaml.Marshal(c)
		if err != nil {
			t.Fatalf("yaml marshal: %v", err)
		}
		if got := strings.Count(string(y), tc.yamlWant); got != 2 {
			t.Errorf("yaml: want 2 %q (dependency+configuration), got %d\n%s", tc.yamlWant, got, y)
		}
		j, err := json.Marshal(c)
		if err != nil {
			t.Fatalf("json marshal: %v", err)
		}
		if got := strings.Count(string(j), tc.jsonWant); got != 2 {
			t.Errorf("json: want 2 %q, got %d\n%s", tc.jsonWant, got, j)
		}
	}
}

func TestConfiguration_Fields(t *testing.T) {
	cs := Configuration{
		Name:   "app",
		Schema: "config/schema.json",
		Values: map[string]any{"KEY": "val"},
	}
	if cs.Name != "app" {
		t.Errorf("expected name app, got %s", cs.Name)
	}
	if cs.Schema != "config/schema.json" {
		t.Errorf("expected schema config/schema.json, got %s", cs.Schema)
	}
	if cs.Values["KEY"] != "val" {
		t.Error("expected KEY=val")
	}
}

func TestConfiguration_RefOnly(t *testing.T) {
	cs := Configuration{
		Name: "ext",
		Ref:  "oci://example.com/config:1.0",
	}
	if cs.Ref != "oci://example.com/config:1.0" {
		t.Errorf("expected ref, got %s", cs.Ref)
	}
}

func TestContract_Configurations(t *testing.T) {
	c := &Contract{
		Configurations: []Configuration{
			{Name: "app", Schema: "config/app.json"},
			{Name: "db", Ref: "oci://example.com/db-config:1.0", Values: map[string]any{"HOST": "localhost"}},
		},
	}
	if len(c.Configurations) != 2 {
		t.Fatalf("expected 2 configurations, got %d", len(c.Configurations))
	}
	if c.Configurations[0].Name != "app" || c.Configurations[0].Schema != "config/app.json" {
		t.Errorf("first config mismatch: %+v", c.Configurations[0])
	}
	if c.Configurations[1].Name != "db" || c.Configurations[1].Ref != "oci://example.com/db-config:1.0" {
		t.Errorf("second config mismatch: %+v", c.Configurations[1])
	}
	if c.Configurations[1].Values["HOST"] != "localhost" {
		t.Error("expected HOST=localhost in second config")
	}
}

func TestContract_EmptyConfigurations(t *testing.T) {
	c := &Contract{}
	if c.Configurations != nil {
		t.Errorf("expected nil configurations, got %v", c.Configurations)
	}
}

func TestPolicy_NameField(t *testing.T) {
	ps := Policy{
		Name:   "scaling",
		Schema: "policy/scaling.json",
	}
	if ps.Name != "scaling" {
		t.Errorf("expected name scaling, got %s", ps.Name)
	}
}

func TestPolicy_Target(t *testing.T) {
	ps := Policy{
		Name:   "compliance",
		Schema: "policy/compliance.json",
		Target: PolicyTargetContract,
	}
	if ps.Target != "contract" {
		t.Errorf("expected target contract, got %s", ps.Target)
	}
}

func TestDependency_NameField(t *testing.T) {
	d := Dependency{
		Name:          "auth-svc",
		Ref:           "oci://ghcr.io/acme/auth:1.0.0",
		Compatibility: "^1.0.0",
	}
	if d.Name != "auth-svc" {
		t.Errorf("expected name auth-svc, got %s", d.Name)
	}
}

func TestReadiness_ParseV2Shape(t *testing.T) {
	src := []byte(`
minScore: 80
expires: 2026-12-31
partialCredit: 0.5
history:
  - date: 2026-06-21
    version: 2.1.0
    author: ed
    description: initial
claims:
  - id: sec
    type: ticket
    category: security
    status: done
    evidence: SEC-1
    weight: 30
`)
	var r Readiness
	if err := yaml.Unmarshal(src, &r); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if r.Expires != "2026-12-31" || r.PartialCredit == nil || *r.PartialCredit != 0.5 {
		t.Fatalf("bad top-level: %+v", r)
	}
	if len(r.History) != 1 || r.History[0].Author != "ed" {
		t.Fatalf("bad history: %+v", r.History)
	}
	c := r.Claims[0]
	if c.Status != StatusDone || c.Category != CategorySecurity || c.Type != "ticket" {
		t.Fatalf("bad claim: %+v", c)
	}
}

func TestReadinessClaim_Fields(t *testing.T) {
	rc := ReadinessClaim{
		ID:          "dashboard",
		Type:        EvidenceTypeURL,
		Category:    CategoryObservability,
		Status:      StatusDone,
		Evidence:    "https://grafana.company.com/payment-api",
		Weight:      20,
		Description: "Main production dashboard",
	}
	if rc.ID != "dashboard" {
		t.Errorf("expected id dashboard, got %s", rc.ID)
	}
	if rc.Type != "url" {
		t.Errorf("expected type url, got %s", rc.Type)
	}
	if rc.Category != "observability" {
		t.Errorf("expected category observability, got %s", rc.Category)
	}
	if rc.Status != "done" {
		t.Errorf("expected status done, got %s", rc.Status)
	}
	if rc.Evidence != "https://grafana.company.com/payment-api" {
		t.Errorf("expected evidence, got %s", rc.Evidence)
	}
	if rc.Weight != 20 {
		t.Errorf("expected weight 20, got %d", rc.Weight)
	}
	if rc.Description != "Main production dashboard" {
		t.Errorf("expected description, got %s", rc.Description)
	}
}

func TestReadinessStatusConstants(t *testing.T) {
	want := []string{"done", "partial", "not-done", "deferred"}
	got := []string{StatusDone, StatusPartial, StatusNotDone, StatusDeferred}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("status %d: expected %s, got %s", i, want[i], got[i])
		}
	}
}

func TestReadinessCategoryConstants(t *testing.T) {
	want := []string{
		"architecture", "testing", "code-quality", "observability", "security",
		"documentation", "infrastructure", "ci-cd", "deployment", "resilience",
		"backup-recovery", "incident-response", "compliance", "other",
	}
	got := []string{
		CategoryArchitecture, CategoryTesting, CategoryCodeQuality, CategoryObservability, CategorySecurity,
		CategoryDocumentation, CategoryInfrastructure, CategoryCICD, CategoryDeployment, CategoryResilience,
		CategoryBackupRecovery, CategoryIncidentResponse, CategoryCompliance, CategoryOther,
	}
	if len(got) != len(want) {
		t.Fatalf("expected %d categories, got %d", len(want), len(got))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("category %d: expected %s, got %s", i, want[i], got[i])
		}
	}
}

func TestEvidenceTypeConstants(t *testing.T) {
	want := []string{"url", "document", "ticket", "report", "artifact", "identifier", "other"}
	got := []string{
		EvidenceTypeURL,
		EvidenceTypeDocument,
		EvidenceTypeTicket,
		EvidenceTypeReport,
		EvidenceTypeArtifact,
		EvidenceTypeIdentifier,
		EvidenceTypeOther,
	}
	if len(got) != len(want) {
		t.Fatalf("expected %d evidence types, got %d", len(want), len(got))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("evidence type %d: expected %s, got %s", i, want[i], got[i])
		}
	}
}

func TestContract_Readiness(t *testing.T) {
	c := &Contract{
		Readiness: &Readiness{
			Expires: "2026-12-31",
			Claims: []ReadinessClaim{
				{ID: "dashboard", Type: EvidenceTypeURL, Status: StatusDone, Evidence: "https://x", Weight: 60},
				{ID: "runbook", Type: EvidenceTypeDocument, Status: StatusDone, Evidence: "docs/rb.md", Weight: 40},
			},
		},
	}
	if c.Readiness == nil {
		t.Fatal("expected readiness to be present")
	}
	if len(c.Readiness.Claims) != 2 {
		t.Fatalf("expected 2 claims, got %d", len(c.Readiness.Claims))
	}
	if c.Readiness.Claims[1].ID != "runbook" {
		t.Errorf("expected second claim runbook, got %s", c.Readiness.Claims[1].ID)
	}
}

func TestContract_EmptyReadiness(t *testing.T) {
	c := &Contract{}
	if c.Readiness != nil {
		t.Errorf("expected nil readiness, got %v", c.Readiness)
	}
}

func TestReadiness_MinScore(t *testing.T) {
	min := 80
	r := &Readiness{
		MinScore: &min,
		Expires:  "2026-12-31",
		Claims:   []ReadinessClaim{{ID: "dashboard", Type: EvidenceTypeURL, Status: StatusDone, Evidence: "https://x", Weight: 100}},
	}
	if r.MinScore == nil || *r.MinScore != 80 {
		t.Errorf("expected minScore 80, got %v", r.MinScore)
	}
}

// TestContract_ReferenceRefs asserts the order (policies first, then configs),
// the empty-Ref skip (inline schemas excluded) and the kind/name/ref mapping —
// the single source of truth both lock builders consume.
func TestContract_ReferenceRefs(t *testing.T) {
	c := &Contract{
		Configurations: []Configuration{
			{Name: "cfg-ref", Ref: "oci://r/cfg"},
			{Name: "cfg-inline", Schema: "config/schema.json"},
		},
		Policies: []Policy{
			{Name: "pol-ref", Ref: "oci://r/pol"},
			{Name: "pol-inline", Schema: "policy/schema.json"},
		},
	}
	got := c.ReferenceRefs()
	want := []ReferenceRef{
		{Kind: ReferenceKindPolicy, Name: "pol-ref", Ref: "oci://r/pol"},
		{Kind: ReferenceKindConfig, Name: "cfg-ref", Ref: "oci://r/cfg"},
	}
	if len(got) != len(want) {
		t.Fatalf("expected %d refs, got %d: %+v", len(want), len(got), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("ref[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
}

// OCIRefs lists the reference refs, then every dependency ref, skipping a
// dependency that names none.
func TestContract_OCIRefs(t *testing.T) {
	c := &Contract{
		Configurations: []Configuration{{Name: "cfg", Ref: "oci://r/cfg"}},
		Policies:       []Policy{{Name: "pol", Ref: "oci://r/pol"}},
		Dependencies:   []Dependency{{Ref: "oci://r/dep:1"}, {}},
	}
	got := c.OCIRefs()
	if want := []string{"oci://r/pol", "oci://r/cfg", "oci://r/dep:1"}; !slices.Equal(got, want) {
		t.Errorf("OCIRefs() = %v, want %v", got, want)
	}
}

// TestContract_ReferenceRefs_Implements: the interface a contract implements
// is a reference pacto lock pins, last.
func TestContract_ReferenceRefs_Implements(t *testing.T) {
	c := &Contract{Configurations: []Configuration{{Name: "db", Ref: "oci://r/cfg"}},
		Service: Service{Implements: &Implements{Ref: "oci://r/interfaces/postgresql", Adapter: "awsRds"}}}
	got := c.ReferenceRefs()
	if len(got) != 2 || got[1] != (ReferenceRef{Kind: ReferenceKindImplements, Name: "implements", Ref: "oci://r/interfaces/postgresql"}) {
		t.Fatalf("got %+v", got)
	}
}

// TestContract_ReferenceRefs_Empty covers a contract with no ref-bearing
// configs/policies (nil result).
func TestContract_ReferenceRefs_Empty(t *testing.T) {
	c := &Contract{
		Configurations: []Configuration{{Name: "cfg", Schema: "config/schema.json"}},
		Policies:       []Policy{{Name: "pol", Schema: "policy/schema.json"}},
	}
	if got := c.ReferenceRefs(); got != nil {
		t.Errorf("expected nil refs for inline-only contract, got %+v", got)
	}
}

// The rule stated over DECLARATIONS, not over refs: a name declared once inline
// and once by ref is still declared twice, and one name used for a configuration
// AND for a policy is legal, because the two are looked up under different kinds.
func TestContract_DuplicateDeclarations(t *testing.T) {
	c := &Contract{
		Configurations: []Configuration{
			{Name: "app", Schema: "config/app.json"},
			{Name: "shared", Ref: "oci://r/cfg"},
			{Name: "app", Ref: "oci://r/app"},
		},
		Policies: []Policy{
			{Name: "shared", Schema: "policy/shared.json"},
			{Name: "sec", Schema: "policy/sec.json"},
			{Name: "sec", Ref: "oci://r/sec"},
		},
	}
	want := []Duplicate{
		{Kind: ReferenceKindPolicy, Name: "sec", Index: 2, First: 1},
		{Kind: ReferenceKindConfig, Name: "app", Index: 2, First: 0},
	}
	got := c.DuplicateDeclarations()
	if len(got) != len(want) {
		t.Fatalf("expected %d duplicates, got %d: %+v", len(want), len(got), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("duplicate[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestContract_DuplicateDeclarations_InterfacesAndDependencies(t *testing.T) {
	c := &Contract{
		Interfaces:   []Interface{{Name: "api"}, {Name: "grpc"}, {Name: "api"}},
		Dependencies: []Dependency{{Name: "db"}, {Name: "db"}},
		Policies:     []Policy{{Name: "api"}},
	}
	want := []Duplicate{
		{Kind: DeclarationKindInterface, Name: "api", Index: 2, First: 0},
		{Kind: DeclarationKindDependency, Name: "db", Index: 1, First: 0},
	}
	if got := c.DuplicateDeclarations(); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestContract_DuplicateDeclarations_None(t *testing.T) {
	c := &Contract{
		Configurations: []Configuration{{Name: "app"}, {Name: "other"}},
		Policies:       []Policy{{Name: "sec"}},
	}
	if got := c.DuplicateDeclarations(); got != nil {
		t.Errorf("expected no duplicates, got %+v", got)
	}
}

func TestCapability_StandardTypes(t *testing.T) {
	h := Capability{Type: CapabilityHealth}
	m := Capability{Type: CapabilityMetrics}
	if h.Type != "health" {
		t.Errorf("expected health type, got %s", h.Type)
	}
	if m.Type != "metrics" {
		t.Errorf("expected metrics type, got %s", m.Type)
	}
	if h.Ref != "" || m.Ref != "" {
		t.Error("standard capabilities should have no ref")
	}
}

func TestCapability_Extension(t *testing.T) {
	ext := Capability{Type: CapabilityExtension, Ref: "example.com/custom"}
	if ext.Type != "extension" {
		t.Errorf("expected extension type, got %s", ext.Type)
	}
	if ext.Ref != "example.com/custom" {
		t.Errorf("expected namespaced ref, got %s", ext.Ref)
	}
}

func TestCapability_AssertionKey(t *testing.T) {
	if got := (Capability{Type: CapabilityHealth}).AssertionKey(); got != "health" {
		t.Errorf("health key = %q, want health", got)
	}
	if got := (Capability{Type: CapabilityMetrics}).AssertionKey(); got != "metrics" {
		t.Errorf("metrics key = %q, want metrics", got)
	}
	if got := (Capability{Type: CapabilityExtension, Ref: "acme.io/backup"}).AssertionKey(); got != "acme.io/backup" {
		t.Errorf("extension key = %q, want the ref", got)
	}
}

func TestCapability_DiscriminatedBinding(t *testing.T) {
	src := `pactoVersion: "2.0"
service:
  name: orders
  version: 1.0.0
interfaces:
  - name: public-api
    type: openapi
    ref: interfaces/openapi.json
capabilities:
  - type: health
    binding:
      type: http
      interface: public-api
      path: /healthz
  - type: metrics
    binding:
      type: http
      interface: public-api
      path: /metrics
  - type: extension
    ref: example.com/custom
`
	c, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(c.Capabilities) != 3 {
		t.Fatalf("want 3 capabilities, got %d", len(c.Capabilities))
	}
	h := c.Capabilities[0]
	if h.Binding == nil || h.Binding.Type != "http" || h.Binding.Interface != "public-api" || h.Binding.Path != "/healthz" {
		t.Errorf("health binding not parsed: %+v", h.Binding)
	}
	if c.Capabilities[2].Binding != nil {
		t.Error("extension capability must not carry a binding")
	}
	if c.Capabilities[2].Ref != "example.com/custom" {
		t.Errorf("extension ref = %q", c.Capabilities[2].Ref)
	}
}

func TestWorkloadConstants(t *testing.T) {
	want := []string{"service", "job", "scheduled"}
	got := []string{WorkloadService, WorkloadJob, WorkloadScheduled}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("workload %d: expected %s, got %s", i, want[i], got[i])
		}
	}
}

func TestInterfaceTypeConstants(t *testing.T) {
	want := []string{"openapi", "asyncapi", "grpc"}
	got := []string{InterfaceTypeOpenAPI, InterfaceTypeAsyncAPI, InterfaceTypeGRPC}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("interface type %d: expected %s, got %s", i, want[i], got[i])
		}
	}
}

func TestValidCapabilityPath(t *testing.T) {
	for path, want := range map[string]bool{
		"/health": true, "/a?b=c": true, "": false, "health": false, "//evil.example": false,
		"/%2Fevil.example": false, "/a#frag": false, "/%zz": false,
	} {
		if got := ValidCapabilityPath(path); got != want {
			t.Errorf("ValidCapabilityPath(%q) = %v, want %v", path, got, want)
		}
	}
}

func TestDependencyNameFromRef(t *testing.T) {
	for ref, want := range map[string]string{
		"oci://ghcr.io/acme/ledger":                   "ledger",
		"ghcr.io/acme/ledger:1.2.0":                   "ledger",
		"oci://ghcr.io/acme/ledger@sha256:" + hex64(): "ledger",
		"oci://localhost:5000/acme/ledger:1.0.0":      "ledger",
		"file://../ledger":                            "ledger",
		"../ledger/":                                  "ledger",
		"":                                            "",
	} {
		if got := DependencyName(ref); got != want {
			t.Errorf("DependencyName(%q) = %q, want %q", ref, got, want)
		}
	}
}

func hex64() string { return strings.Repeat("a", 64) }

// parseBoth parses doc through Parse and ParseDocument, failing the test when
// they disagree on success.
func parseBoth(t *testing.T, doc string) []*Contract {
	t.Helper()
	a, err := Parse(strings.NewReader(doc))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	b, _, err := ParseDocument([]byte(doc))
	if err != nil {
		t.Fatalf("ParseDocument: %v", err)
	}
	return []*Contract{a, b}
}

func TestDependencyRequiredDefaultsTrue(t *testing.T) {
	for _, c := range parseBoth(t, "dependencies:\n  - ref: oci://ghcr.io/acme/ledger\n    compatibility: ^1.0.0\n") {
		d := c.Dependencies[0]
		if !d.Required || d.Name != "ledger" {
			t.Errorf("dependency = %+v, want name ledger and required true", d)
		}
	}
}

// TestRefLessDependencyDefaultsToUnknown: a dependency by name with no range
// reads unknown; an external one and a given range are kept.
func TestRefLessDependencyDefaultsToUnknown(t *testing.T) {
	doc := "dependencies:\n  - name: ledger\n  - name: audit\n    compatibility: ^2.0.0\n  - name: model\n    external: true\n    version: \"1\"\n"
	for _, c := range parseBoth(t, doc) {
		if got := []string{c.Dependencies[0].Compatibility, c.Dependencies[1].Compatibility, c.Dependencies[2].Compatibility}; got[0] != CompatibilityUnknown || got[1] != "^2.0.0" || got[2] != "" {
			t.Errorf("compatibility = %q", got)
		}
	}
}

func TestDependencyRequiredFalseKept(t *testing.T) {
	for _, c := range parseBoth(t, "dependencies:\n  - name: ledger\n    ref: oci://ghcr.io/acme/ledger\n    required: false\n") {
		if c.Dependencies[0].Required {
			t.Error("an explicit required: false is kept")
		}
	}
}

func TestDependencyRequiredFromMergeKeyKept(t *testing.T) {
	var root yaml.Node
	if err := yaml.Unmarshal([]byte("dependencies:\n  - &a\n    <<: [{required: false}]\n    ref: oci://ghcr.io/acme/ledger\n  - <<: {required: false}\n    ref: oci://ghcr.io/acme/ledger\n  - *a\n"), &root); err != nil {
		t.Fatal(err)
	}
	got := &Contract{Dependencies: make([]Dependency, 3)}
	applyDependencyDefaults(&root, got)
	for i, d := range got.Dependencies {
		if d.Required {
			t.Errorf("dependency %d: required from a merge key is kept false", i)
		}
	}
}

func TestDependencyNameFromRefMarked(t *testing.T) {
	doc := "dependencies:\n  - ref: oci://ghcr.io/acme/ledger\n    compatibility: ^1.0.0\n  - name: billing\n    ref: oci://ghcr.io/acme/billing\n    compatibility: ^1.0.0\n"
	for _, c := range parseBoth(t, doc) {
		if !c.Dependencies[0].NameFromRef || c.Dependencies[1].NameFromRef {
			t.Errorf("NameFromRef = %v, %v; want true, false", c.Dependencies[0].NameFromRef, c.Dependencies[1].NameFromRef)
		}
	}
}

func TestParseDependencyUnknownFieldStillRejected(t *testing.T) {
	doc := "dependencies:\n  - ref: oci://ghcr.io/acme/ledger\n    bogus: 1\n"
	if _, err := Parse(strings.NewReader(doc)); err == nil {
		t.Error("Parse accepts an unknown dependency field")
	}
	if _, _, err := ParseDocument([]byte(doc)); err == nil {
		t.Error("ParseDocument accepts an unknown dependency field")
	}
}

func TestParseNodeFastPathKeptWithDependencies(t *testing.T) {
	var root yaml.Node
	if err := yaml.Unmarshal([]byte("dependencies:\n  - ref: oci://ghcr.io/acme/ledger\n    compatibility: ^1.0.0\n"), &root); err != nil {
		t.Fatal(err)
	}
	if !knownFields(&root, reflect.TypeFor[Contract]()) {
		t.Error("knownFields gives up on a contract with dependencies, so it leaves the fast path")
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("disk gone") }

func TestParseReadError(t *testing.T) {
	var pe *ParseError
	if _, err := Parse(failingReader{}); !errors.As(err, &pe) || !strings.Contains(err.Error(), "disk gone") {
		t.Errorf("Parse(failing reader) = %v, want a ParseError naming the read error", err)
	}
}

func TestNamespacedRef(t *testing.T) {
	for ref, want := range map[string]bool{
		"example.com/custom": true,
		"custom":             false,
		"example/custom":     false,
		"/x":                 false,
		"":                   false,
	} {
		if got := NamespacedRef(ref); got != want {
			t.Errorf("NamespacedRef(%q) = %v, want %v", ref, got, want)
		}
	}
}

func TestSchemaOf(t *testing.T) {
	c := &Contract{Configurations: []Configuration{{Name: "inline"}, {Name: CoreConfiguration, Schema: "./configuration/core.json"}}}
	for name, want := range map[string]string{CoreConfiguration: "configuration/core.json", "inline": "", "absent": ""} {
		if got := c.SchemaOf(name); got != want {
			t.Errorf("SchemaOf(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestCanonicalInterfaceParsesServes(t *testing.T) {
	c, err := Parse(strings.NewReader(`pactoVersion: "2.6"
service: {name: lgtm, version: 1.0.0}
interface:
  apiVersion: catalog.pacto.trianalab.io/v1
  kind: LGTM
  xrd: crossplane/xrd.yaml
  category: observability
  family: stack
  outputs: {}
  conditions: [Ready]
  creates: [{group: helm.crossplane.io}]
  serves: [{name: otlp, protocol: grpc, port: 4317, route: ingest.route, allow: ingest.allow}]
`))
	if err != nil {
		t.Fatal(err)
	}
	want := []InterfaceServe{{Name: "otlp", Protocol: "grpc", Port: 4317, Route: "ingest.route", Allow: "ingest.allow"}}
	if !reflect.DeepEqual(c.Interface.Serves, want) {
		t.Fatalf("got %+v", c.Interface.Serves)
	}
}

// TestIsAgent (R17-12): a contract is an AI agent exactly when it exposes tools (an interface of type mcp), the definition
// pacto_schema documents; no contract is no agent.
func TestIsAgent(t *testing.T) {
	var none *Contract
	if none.IsAgent() || (&Contract{Interfaces: []Interface{{Type: InterfaceTypeOpenAPI}}}).IsAgent() || !(&Contract{Interfaces: []Interface{{Type: InterfaceTypeOpenAPI}, {Type: InterfaceTypeMCP}}}).IsAgent() {
		t.Fatal("IsAgent: nil and an openapi-only contract are no agent, one exposing mcp tools is")
	}
}
