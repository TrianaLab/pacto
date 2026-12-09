package validation

import (
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/contract"
)

// TestSchemaPerSupportedVersion: the versions Parse accepts are the versions
// with a schema, so a new pactoVersion is one list in pkg/contract plus its
// schema file, and neither can be forgotten.
func TestSchemaPerSupportedVersion(t *testing.T) {
	if got := slices.Sorted(maps.Keys(schemaBytes)); !slices.Equal(got, contract.SupportedVersions) {
		t.Fatalf("schemas for %v, contract.SupportedVersions %v", got, contract.SupportedVersions)
	}
}

func TestSchemaBytes(t *testing.T) {
	data := SchemaBytes()
	if len(data) == 0 {
		t.Fatal("expected non-empty schema bytes")
	}
}

func TestCompileSchema_InvalidJSON(t *testing.T) {
	_, err := compileSchema([]byte("{invalid json!"), schemaResourceURL)
	if err == nil {
		t.Error("expected error for invalid JSON")
	}
}

func TestCompileSchema_InvalidSchema(t *testing.T) {
	_, err := compileSchema([]byte(`{"type": 12345}`), schemaResourceURL)
	if err == nil {
		t.Error("expected error for invalid schema")
	}
}

func TestMustCompileSchema_Panics(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Error("expected panic for invalid schema data")
		}
	}()
	mustCompileSchema([]byte("bad"))
}

func TestValidateStructural_NonValidationError(t *testing.T) {
	var result ValidationResult
	addSchemaError(&result, fmt.Errorf("internal error"))
	if result.IsValid() {
		t.Error("expected invalid result")
	}
	if len(result.Errors) == 0 {
		t.Fatal("expected at least one error")
	}
	if result.Errors[0].Code != "SCHEMA_ERROR" {
		t.Errorf("expected SCHEMA_ERROR, got %s", result.Errors[0].Code)
	}
}

func TestCompileSchema_AddResourceError(t *testing.T) {
	// A meta-schema URL is already registered, so AddResource refuses it.
	_, err := compileSchema([]byte(`{"type": "object"}`), "https://json-schema.org/draft/2020-12/schema")
	if err == nil {
		t.Fatal("expected error from AddResource")
	}
	if got := err.Error(); !strings.HasPrefix(got, "failed to add schema resource: ") {
		t.Errorf("unexpected error: %s", got)
	}
}

func TestValidateStructuralRaw_Valid(t *testing.T) {
	yaml := []byte(`pactoVersion: "2.0"
service:
  name: test-svc
  version: "1.0.0"
  owner:
    team: platform
`)
	result := ValidateStructuralRaw(yaml)
	if !result.IsValid() {
		t.Errorf("expected valid result, got errors: %v", result.Errors)
	}
}

func TestValidateStructuralRaw_InvalidEnum(t *testing.T) {
	yaml := []byte(`pactoVersion: "2.0"
service:
  name: test-svc
  version: "1.0.0"
  owner:
    team: backend
state:
  type: invalid
  persistence:
    scope: local
    durability: ephemeral
  dataCriticality: low
`)
	result := ValidateStructuralRaw(yaml)
	if result.IsValid() {
		t.Error("expected invalid result for bad enum value")
	}
}

// service.version is interpolated straight into `pacto pack`'s output filename,
// so a version carrying a path separator or naming the parent directory would
// let a PR-authored pacto.yaml write its archive outside the build root. The
// schema is where that closes, because every consumer runs it -- a guard in the
// pack command would leave the operator, the dashboard and the MCP server open.
func TestValidateStructuralRaw_VersionMustBeOnePathComponent(t *testing.T) {
	contract := func(version string) []byte {
		return []byte("pactoVersion: \"2.0\"\nservice:\n  name: test-svc\n  version: \"" + version + "\"\n")
	}
	for _, version := range []string{"../../etc/cron.d/x", "..", ".", "a/b", `a\b`, "1.0.0-", "-1.0.0"} {
		if r := ValidateStructuralRaw(contract(version)); r.IsValid() {
			t.Errorf("version %q was accepted; it is not safe as a path component", version)
		}
	}
	// Every shape semver produces stays legal, including prerelease and build
	// metadata, and so does a plain non-semver label.
	for _, version := range []string{"1.0.0", "1.0.0-rc.1", "1.0.0+build.5", "1.0.0-rc.1+build.5", "v1.2.3", "2", "latest"} {
		if r := ValidateStructuralRaw(contract(version)); !r.IsValid() {
			t.Errorf("version %q was rejected: %+v", version, r.Errors)
		}
	}
}

func TestValidateStructuralRaw_InvalidYAML(t *testing.T) {
	result := ValidateStructuralRaw([]byte("\t\tinvalid:\n\t -broken"))
	if result.IsValid() {
		t.Error("expected invalid result for unparseable YAML")
	}
	if result.Errors[0].Code != "YAML_PARSE_ERROR" {
		t.Errorf("expected YAML_PARSE_ERROR, got %s", result.Errors[0].Code)
	}
}

func TestValidateStructuralRaw_V20Readiness_Valid(t *testing.T) {
	yaml := []byte(`pactoVersion: "2.0"
service:
  name: payment-api
  version: "1.4.0"
  owner:
    team: payments
readiness:
  expires: "2026-12-31"
  claims:
    - id: dashboard
      type: url
      status: done
      evidence: https://grafana.company.com/payment-api
      weight: 20
      description: Main production dashboard
`)
	result := ValidateStructuralRaw(yaml)
	if !result.IsValid() {
		t.Errorf("expected valid 2.0 readiness contract, got errors: %v", result.Errors)
	}
}

func TestValidateStructuralRaw_UnsupportedVersion_V10(t *testing.T) {
	yaml := []byte(`pactoVersion: "1.0"
service:
  name: payment-api
  version: "1.4.0"
`)
	result := ValidateStructuralRaw(yaml)
	if result.IsValid() {
		t.Fatal("expected unsupported version to be invalid")
	}
	if result.Errors[0].Code != "UNSUPPORTED_PACTO_VERSION" {
		t.Errorf("expected UNSUPPORTED_PACTO_VERSION, got %s", result.Errors[0].Code)
	}
	if result.Errors[0].Path != "pactoVersion" {
		t.Errorf("expected path pactoVersion, got %s", result.Errors[0].Path)
	}
}

func TestValidateStructuralRaw_UnsupportedVersion_V12(t *testing.T) {
	yaml := []byte(`pactoVersion: "1.2"
service:
  name: payment-api
  version: "1.4.0"
`)
	result := ValidateStructuralRaw(yaml)
	if result.IsValid() {
		t.Fatal("expected unsupported version to be invalid")
	}
	if result.Errors[0].Code != "UNSUPPORTED_PACTO_VERSION" {
		t.Errorf("expected UNSUPPORTED_PACTO_VERSION, got %s", result.Errors[0].Code)
	}
}

func TestValidateStructural_EmptyIsValid(t *testing.T) {
	for _, d := range []any{nil, map[string]any{}, map[string]any{"service": map[string]any{}}} {
		if r := ValidateStructural(d); !r.IsValid() {
			t.Errorf("%v: %v", d, r.Errors)
		}
	}
	if r := ValidateStructuralRaw(nil); !r.IsValid() {
		t.Errorf("zero bytes: %v", r.Errors)
	}
}

func TestValidateStructural_ServiceOnlyNameIsValid(t *testing.T) {
	if r := ValidateStructuralRaw([]byte("service:\n  name: payments\n")); !r.IsValid() {
		t.Fatal(r.Errors)
	}
}

func TestValidateStructural_V24StillRequiresName(t *testing.T) {
	for _, d := range []map[string]any{
		{"pactoVersion": "2.4", "service": map[string]any{"version": "1.0.0"}},
		{"pactoVersion": "2.4", "service": map[string]any{"name": "svc"}},
		{"pactoVersion": "2.4"},
	} {
		if r := ValidateStructural(d); r.IsValid() {
			t.Errorf("%v: expected a SCHEMA_VIOLATION", d)
		}
	}
}

// A 2.6 contract declares at most 32 environments, the most one accepted
// revision provisions (sec-c p12 F13).
func TestValidateStructural_V26EnvironmentsBounded(t *testing.T) {
	envs := func(n int) []any {
		out := make([]any, n)
		for i := range out {
			out[i] = map[string]any{"name": fmt.Sprintf("pr-%d", i)}
		}
		return out
	}
	doc := func(n int) map[string]any {
		return map[string]any{"pactoVersion": "2.6", "service": map[string]any{"name": "svc", "version": "1.0.0"}, "environments": envs(n)}
	}
	if r := ValidateStructural(doc(32)); !r.IsValid() {
		t.Fatal(r.Errors)
	}
	if r := ValidateStructural(doc(33)); r.IsValid() {
		t.Fatal("33 environments validated")
	}
}

func TestValidateStructural_NonMapData_Invalid(t *testing.T) {
	result := ValidateStructural([]any{"not", "a", "map"})
	if result.IsValid() {
		t.Fatal("expected non-map data to be invalid")
	}
	if result.Errors[0].Code != "SCHEMA_VIOLATION" {
		t.Errorf("expected SCHEMA_VIOLATION, got %s", result.Errors[0].Code)
	}
}

func TestValidateStructuralRaw_V20_BadReadinessWeight(t *testing.T) {
	yaml := []byte(`pactoVersion: "2.0"
service:
  name: payment-api
  version: "1.4.0"
  owner:
    team: platform
readiness:
  expires: "2026-12-31"
  claims:
    - id: dashboard
      type: url
      status: done
      evidence: https://x
      weight: 200
`)
	result := ValidateStructuralRaw(yaml)
	if result.IsValid() {
		t.Error("expected weight 200 to be rejected by schema (max 100)")
	}
}

func TestValidateStructuralRaw_V20_ReadinessMissingClaims(t *testing.T) {
	yaml := []byte(`pactoVersion: "2.0"
service:
  name: svc
  version: "1.0.0"
  owner:
    team: platform
readiness: {}
`)
	if r := ValidateStructuralRaw(yaml); !r.IsValid() {
		for _, err := range r.Errors {
			if err.Code != "SCHEMA_VIOLATION" {
				t.Errorf("expected SCHEMA_VIOLATION, got %s", err.Code)
			}
		}
	}
}

func TestValidateStructuralRaw_V20_ReadinessEmptyClaims(t *testing.T) {
	yaml := []byte(`pactoVersion: "2.0"
service:
  name: svc
  version: "1.0.0"
  owner:
    team: platform
readiness:
  expires: "2026-12-31"
  claims: []
`)
	if r := ValidateStructuralRaw(yaml); r.IsValid() {
		t.Error("expected empty claims list to be rejected (minItems 1)")
	}
}

func TestValidateStructuralRaw_V20_ReadinessMissingID(t *testing.T) {
	yaml := []byte(`pactoVersion: "2.0"
service:
  name: svc
  version: "1.0.0"
  owner:
    team: platform
readiness:
  expires: "2026-12-31"
  claims:
    - type: url
      status: done
      evidence: https://x
      weight: 20
`)
	if r := ValidateStructuralRaw(yaml); r.IsValid() {
		t.Error("expected missing id to be rejected")
	}
}

func TestValidateStructuralRaw_V20_ReadinessInvalidType(t *testing.T) {
	yaml := []byte(`pactoVersion: "2.0"
service:
  name: svc
  version: "1.0.0"
  owner:
    team: platform
readiness:
  expires: "2026-12-31"
  claims:
    - id: dashboard
      type: dashboard
      status: done
      evidence: https://x
      weight: 20
`)
	if r := ValidateStructuralRaw(yaml); r.IsValid() {
		t.Error("expected invalid evidence type to be rejected")
	}
}

func TestValidateStructuralRaw_V20_MinScoreValid(t *testing.T) {
	yaml := []byte(`pactoVersion: "2.0"
service:
  name: svc
  version: "1.0.0"
  owner:
    team: platform
readiness:
  minScore: 80
  expires: "2026-12-31"
  claims:
    - id: dashboard
      type: url
      status: done
      evidence: https://x
      weight: 50
`)
	if r := ValidateStructuralRaw(yaml); !r.IsValid() {
		t.Errorf("expected minScore 80 to be valid, got %v", r.Errors)
	}
}

func TestValidateStructuralRaw_V20_MinScoreOutOfRange(t *testing.T) {
	yaml := []byte(`pactoVersion: "2.0"
service:
  name: svc
  version: "1.0.0"
  owner:
    team: platform
readiness:
  minScore: 150
  expires: "2026-12-31"
  claims:
    - id: dashboard
      type: url
      status: done
      evidence: https://x
      weight: 50
`)
	if r := ValidateStructuralRaw(yaml); r.IsValid() {
		t.Error("expected minScore 150 to be rejected (max 100)")
	}
}

func TestValidateStructuralRaw_V20_ReadinessTypeOtherAccepted(t *testing.T) {
	yaml := []byte(`pactoVersion: "2.0"
service:
  name: svc
  version: "1.0.0"
  owner:
    team: platform
readiness:
  expires: "2026-12-31"
  claims:
    - id: incident-channel
      type: other
      status: done
      evidence: "#payments-incidents"
      weight: 10
`)
	if r := ValidateStructuralRaw(yaml); !r.IsValid() {
		t.Errorf("expected type: other to be accepted, got %v", r.Errors)
	}
}

func TestValidateStructuralRaw_V20_ReadinessUnknownClaimFieldRejected(t *testing.T) {
	yaml := []byte(`pactoVersion: "2.0"
service:
  name: svc
  version: "1.0.0"
  owner:
    team: platform
readiness:
  expires: "2026-12-31"
  claims:
    - id: dashboard
      type: url
      status: done
      evidence: https://x
      weight: 20
      unknownField: bad
`)
	if r := ValidateStructuralRaw(yaml); r.IsValid() {
		t.Error("expected unknown readiness claim field to be rejected (additionalProperties)")
	}
}

func TestStructural_V20ReadinessAccepted(t *testing.T) {
	doc := minimalV20Contract()
	doc["readiness"] = map[string]any{
		"minScore": 80, "expires": "2026-12-31", "partialCredit": 0.5,
		"history": []any{map[string]any{"date": "2026-06-21", "version": "2.1.0", "author": "ed", "description": "init"}},
		"claims":  []any{map[string]any{"id": "sec", "type": "ticket", "category": "security", "status": "done", "evidence": "SEC-1", "weight": 30}},
	}
	if res := ValidateStructural(doc); !res.IsValid() {
		t.Fatalf("v2.0 readiness should validate: %+v", res)
	}
}

func TestStructural_V20RejectsBadEnumsAndRanges(t *testing.T) {
	base := func() map[string]any {
		return map[string]any{"id": "x", "type": "url", "status": "done", "evidence": "e", "weight": 10}
	}
	cases := []func(map[string]any){
		func(c map[string]any) { c["status"] = "wip" },
		func(c map[string]any) { c["category"] = "bogus" },
		func(c map[string]any) { c["weight"] = 101 },
	}
	for i, mutate := range cases {
		doc := minimalV20Contract()
		c := base()
		mutate(c)
		doc["readiness"] = map[string]any{"expires": "2026-12-31", "claims": []any{c}}
		res := ValidateStructural(doc)
		if res.IsValid() {
			t.Fatalf("case %d should be rejected", i)
		}
	}
}

func TestStructural_V20InterfaceTypes(t *testing.T) {
	cases := []struct {
		typ   string
		valid bool
	}{
		{"openapi", true},
		{"asyncapi", true},
		{"grpc", true},
		{"http", false},
		{"event", false},
	}
	for _, tc := range cases {
		doc := minimalV20Contract()
		doc["interfaces"] = []any{map[string]any{"name": "api", "type": tc.typ, "ref": "interfaces/spec.yaml"}}
		res := ValidateStructural(doc)
		if tc.valid && !res.IsValid() {
			t.Errorf("type %q should be valid, got errors: %v", tc.typ, res.Errors)
		}
		if !tc.valid && res.IsValid() {
			t.Errorf("type %q should be invalid", tc.typ)
		}
	}
}

func TestStructural_V20CapabilityTypes(t *testing.T) {
	cases := []struct {
		typ   string
		ref   string
		valid bool
	}{
		{"health", "", true},
		{"metrics", "", true},
		{"extension", "example.com/custom", true},
		{"monitoring", "", false},
	}
	for _, tc := range cases {
		doc := minimalV20Contract()
		cap := map[string]any{"type": tc.typ}
		if tc.ref != "" {
			cap["ref"] = tc.ref
		}
		doc["capabilities"] = []any{cap}
		res := ValidateStructural(doc)
		if tc.valid && !res.IsValid() {
			t.Errorf("capability type %q should be valid, got errors: %v", tc.typ, res.Errors)
		}
		if !tc.valid && res.IsValid() {
			t.Errorf("capability type %q should be invalid", tc.typ)
		}
	}
}

func minimalV20Contract() map[string]any {
	return map[string]any{
		"pactoVersion": "2.0",
		"service": map[string]any{
			"name":    "test-svc",
			"version": "1.0.0",
			"owner":   map[string]any{"team": "platform"},
		},
	}
}

// TestValidateStructural_V21Publish: publish is accepted at 2.1 only, and its
// shape rules come from the 2.1 schema.
func TestValidateStructural_V21Publish(t *testing.T) {
	const head = "pactoVersion: \"%s\"\nservice: {name: orders, version: 1.0.0}\n"
	full := `publish:
  bundle: oci://registry.example.com:5000/acme/pacto/orders
  deploy: manifests
  artifacts:
    - {name: api, type: image, ref: "oci://ghcr.io/acme/orders", sbom: sbom/api.spdx.json,
       build: {dockerfile: {context: ., file: Dockerfile, platforms: [linux/amd64, linux/arm64/v8]}}}
    - {name: manifests, type: manifests, ref: "oci://ghcr.io/acme/deploy/orders", build: {command: [./render.sh]}}
  sign: {key: cosign.key, transparencyLog: false}
`
	if r := ValidateStructuralRaw([]byte(fmt.Sprintf(head, "2.1") + full)); !r.IsValid() {
		t.Fatalf("2.1 with publish: %+v", r.Errors)
	}
	keyless := "publish: {bundle: \"oci://r.io/a\", sign: {keyless: true, identity: ci@acme.com, issuer: \"https://i\"}}\n"
	if r := ValidateStructuralRaw([]byte(fmt.Sprintf(head, "2.1") + keyless)); !r.IsValid() {
		t.Fatalf("keyless with its identity: %+v", r.Errors)
	}
	if r := ValidateStructuralRaw([]byte(fmt.Sprintf(head, "2.0") + full)); r.IsValid() {
		t.Fatal("publish under 2.0 must be refused")
	}
	bad := map[string]string{
		"tagged bundle":       "publish: {bundle: \"oci://ghcr.io/acme/orders:1.0.0\"}\n",
		"no oci scheme":       "publish: {bundle: ghcr.io/acme/orders}\n",
		"two builders":        "publish: {bundle: \"oci://r.io/a\", artifacts: [{name: a, type: image, ref: \"oci://r.io/a\", build: {command: [x], dockerfile: {context: .}}}]}\n",
		"no builder":          "publish: {bundle: \"oci://r.io/a\", artifacts: [{name: a, type: image, ref: \"oci://r.io/a\", build: {}}]}\n",
		"bad type":            "publish: {bundle: \"oci://r.io/a\", artifacts: [{name: a, type: binary, ref: \"oci://r.io/a\", build: {command: [x]}}]}\n",
		"bad name":            "publish: {bundle: \"oci://r.io/a\", artifacts: [{name: Api, type: image, ref: \"oci://r.io/a\", build: {command: [x]}}]}\n",
		"bad platform":        "publish: {bundle: \"oci://r.io/a\", artifacts: [{name: a, type: image, ref: \"oci://r.io/a\", build: {dockerfile: {context: ., platforms: [amd64]}}}]}\n",
		"empty command":       "publish: {bundle: \"oci://r.io/a\", artifacts: [{name: a, type: image, ref: \"oci://r.io/a\", build: {command: []}}]}\n",
		"two sign ways":       "publish: {bundle: \"oci://r.io/a\", sign: {key: k, kms: \"awskms:///a\"}}\n",
		"keyless false":       "publish: {bundle: \"oci://r.io/a\", sign: {keyless: false}}\n",
		"keyless no identity": "publish: {bundle: \"oci://r.io/a\", sign: {keyless: true, issuer: \"https://i\"}}\n",
		"empty sign":          "publish: {bundle: \"oci://r.io/a\", sign: {}}\n",
		"sbom not json":       "publish: {bundle: \"oci://r.io/a\", artifacts: [{name: a, type: image, ref: \"oci://r.io/a\", sbom: sbom.txt, build: {command: [x]}}]}\n",
		"sbom as a flag":      "publish: {bundle: \"oci://r.io/a\", artifacts: [{name: a, type: image, ref: \"oci://r.io/a\", sbom: true, build: {command: [x]}}]}\n",
		"missing context":     "publish: {bundle: \"oci://r.io/a\", artifacts: [{name: a, type: image, ref: \"oci://r.io/a\", build: {dockerfile: {file: D}}}]}\n",
	}
	for name, doc := range bad {
		if r := ValidateStructuralRaw([]byte(fmt.Sprintf(head, "2.1") + doc)); r.IsValid() {
			t.Errorf("%s: must be refused", name)
		}
	}
}

// TestNeeds22Epoch: a 2.0 or 2.1 contract that declares an interface's
// compatibilityEpoch is told to set pactoVersion 2.2, the rest of the contract
// is still checked, and a 2.2 contract accepts the field.
func TestNeeds22Epoch(t *testing.T) {
	for _, version := range []string{"2.0", "2.1"} {
		data := map[string]any{
			"pactoVersion": version,
			"service":      map[string]any{"name": "svc", "version": "1.0.0"},
			"interfaces": []any{
				map[string]any{"name": "api", "type": "openapi", "ref": "api.yaml", "compatibilityEpoch": 2},
				map[string]any{"name": "rpc", "type": "grpc", "ref": "api.proto", "visibility": "nonsense"},
			},
		}
		var got []string
		for _, e := range ValidateStructural(data).Errors {
			got = append(got, e.Code+" "+e.Path)
		}
		joined := strings.Join(got, "\n")
		for _, want := range []string{"NEEDS_PACTO_2_2 interfaces.0.compatibilityEpoch", "SCHEMA_VIOLATION interfaces.1.visibility"} {
			if !strings.Contains(joined, want) {
				t.Fatalf("%s: missing %q in:\n%s", version, want, joined)
			}
		}
		if len(got) != 2 {
			t.Fatalf("%s: expected only those two errors:\n%s", version, joined)
		}
		if data["interfaces"].([]any)[0].(map[string]any)["compatibilityEpoch"] != 2 {
			t.Fatal("the caller's data was changed")
		}
	}
	ok := map[string]any{
		"pactoVersion": "2.2",
		"service":      map[string]any{"name": "svc", "version": "1.0.0"},
		"interfaces":   []any{map[string]any{"name": "api", "type": "openapi", "ref": "api.yaml", "compatibilityEpoch": 2}},
	}
	if res := ValidateStructural(ok); !res.IsValid() {
		t.Fatalf("a 2.2 contract with an epoch: %+v", res.Errors)
	}
	ok["interfaces"] = []any{map[string]any{"name": "api", "type": "openapi", "ref": "api.yaml", "compatibilityEpoch": -1}}
	if res := ValidateStructural(ok); res.IsValid() {
		t.Fatal("a negative epoch must be refused")
	}
}

// TestNeeds21: a 2.0 contract using what only 2.1 has is told to set
// pactoVersion 2.1, not given the schema's generic "not allowed", and the rest
// of the contract is still checked.
func TestNeeds21(t *testing.T) {
	data := map[string]any{
		"pactoVersion": "2.0",
		"service":      map[string]any{"name": "svc", "version": "1.0.0"},
		"publish":      map[string]any{},
		"checks":       []any{},
		"interfaces":   []any{map[string]any{"name": "tools", "type": "mcp"}, map[string]any{"name": "api", "type": "bogus", "visibility": "nonsense"}},
		"dependencies": []any{
			map[string]any{"name": "db", "ref": "oci://r/db:1.0.0", "required": true, "compatibility": "^1.0.0", "external": true},
			map[string]any{"name": "model", "required": true, "external": true, "version": "2025-01"},
		},
	}
	res := ValidateStructural(data)
	var got []string
	for _, e := range res.Errors {
		got = append(got, e.Code+" "+e.Path)
		if strings.Contains(e.Message, "not allowed") {
			t.Fatalf("a generic schema error: %+v", e)
		}
	}
	joined := strings.Join(got, "\n")
	for _, want := range []string{"NEEDS_PACTO_2_1 publish", "NEEDS_PACTO_2_1 checks", "NEEDS_PACTO_2_1 interfaces.0.type",
		"NEEDS_PACTO_2_1 dependencies.0.external", "NEEDS_PACTO_2_1 dependencies.1.external", "NEEDS_PACTO_2_1 dependencies.1.version",
		"SCHEMA_VIOLATION dependencies.1", "SCHEMA_VIOLATION interfaces.1.visibility"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in:\n%s", want, joined)
		}
	}
	if strings.Contains(joined, "SCHEMA_VIOLATION interfaces.0") {
		t.Fatalf("the api interface's errors are reported at the mcp interface's index:\n%s", joined)
	}
	if strings.Contains(joined, "SCHEMA_VIOLATION dependencies.0") {
		t.Fatalf("a 2.0 dependency with a ref is wrong only in being external:\n%s", joined)
	}
	if _, ok := data["publish"]; !ok || data["dependencies"].([]any)[0].(map[string]any)["external"] != true {
		t.Fatal("the caller's data was changed")
	}
	data["interfaces"] = []any{map[string]any{"name": "api", "type": "openapi", "ref": "api.yaml"}}
	delete(data, "publish")
	delete(data, "checks")
	delete(data, "dependencies")
	if res := ValidateStructural(data); !res.IsValid() {
		t.Fatalf("a plain 2.0 contract: %+v", res.Errors)
	}
}

// TestNeeds22: an interface lifecycle and guarantees (both on one interface)
// and dependency requires in a 2.0 or 2.1 contract are told to set
// pactoVersion 2.2, the rest of each entry is still checked at its own index,
// and the caller's data is left alone.
func TestNeeds22(t *testing.T) {
	for _, version := range []string{"2.0", "2.1"} {
		data := map[string]any{
			"pactoVersion": version,
			"service":      map[string]any{"name": "svc", "version": "1.0.0"},
			"interfaces": []any{
				map[string]any{"name": "events", "type": "asyncapi", "ref": "e.yaml", "guarantees": map[string]any{"delivery": "at-least-once"},
					"lifecycle": map[string]any{"deprecated": "2026-01-15"}},
				map[string]any{"name": "api", "type": "openapi", "ref": "a.yaml", "visibility": "nonsense"},
			},
			"dependencies": []any{
				map[string]any{"name": "orders", "ref": "oci://r/orders", "required": true, "compatibility": "^1.0.0",
					"requires": []any{map[string]any{"interface": "events", "delivery": "at-least-once"}}},
			},
		}
		var got []string
		for _, e := range ValidateStructural(data).Errors {
			got = append(got, e.Code+" "+e.Path)
		}
		joined := strings.Join(got, "\n")
		want := []string{"NEEDS_PACTO_2_2 interfaces.0.lifecycle", "NEEDS_PACTO_2_2 interfaces.0.guarantees", "NEEDS_PACTO_2_2 dependencies.0.requires", "SCHEMA_VIOLATION interfaces.1.visibility"}
		if len(got) != len(want) {
			t.Fatalf("%s: got\n%s", version, joined)
		}
		for _, w := range want {
			if !strings.Contains(joined, w) {
				t.Fatalf("%s: missing %q in:\n%s", version, w, joined)
			}
		}
		if _, ok := data["interfaces"].([]any)[0].(map[string]any)["guarantees"]; !ok {
			t.Fatal("the caller's data was changed")
		}
	}
	data := map[string]any{"pactoVersion": "2.1", "service": map[string]any{"name": "svc", "version": "1.0.0"}, "interfaces": "not a list"}
	if res := ValidateStructural(data); res.IsValid() {
		t.Fatal("a malformed interfaces list must still be refused")
	}
}

func TestValidateStructural_V22Guarantees(t *testing.T) {
	const head = "pactoVersion: \"2.2\"\nservice: {name: svc, version: 1.0.0}\n"
	ok := head + `interfaces:
  - {name: events, type: asyncapi, ref: e.yaml, guarantees: {profile: "1", delivery: at-least-once, ordering: per-key, dedupeWindow: 5m, retention: 168h}}
  - {name: api, type: openapi, ref: a.yaml, guarantees: {idempotent: true, timeout: 1m30s}}
dependencies:
  - name: orders
    ref: oci://r/orders
    required: true
    compatibility: ^1.0.0
    requires: [{interface: events, delivery: at-least-once, dedupeWindow: 1m}]
`
	if r := ValidateStructuralRaw([]byte(ok)); !r.IsValid() {
		t.Fatalf("valid 2.2 contract refused: %+v", r.Errors)
	}
	bad := map[string]string{
		"duration":     "interfaces: [{name: e, type: asyncapi, ref: e.yaml, guarantees: {retention: 7d}}]\n",
		"delivery":     "interfaces: [{name: e, type: asyncapi, ref: e.yaml, guarantees: {delivery: exactly-once}}]\n",
		"profile":      "interfaces: [{name: e, type: asyncapi, ref: e.yaml, guarantees: {profile: \"2\"}}]\n",
		"unknown":      "interfaces: [{name: e, type: asyncapi, ref: e.yaml, guarantees: {latency: 1s}}]\n",
		"no interface": "dependencies: [{name: o, ref: oci://r/o, required: true, compatibility: ^1.0.0, requires: [{idempotent: true}]}]\n",
		"bad requires": "dependencies: [{name: o, ref: oci://r/o, required: true, compatibility: ^1.0.0, requires: [{interface: e, ordering: total}]}]\n",
	}
	for name, doc := range bad {
		if r := ValidateStructuralRaw([]byte(head + doc)); r.IsValid() {
			t.Errorf("%s: must be refused", name)
		}
	}
}

// TestNeeds23: environments in a 2.0, 2.1 or 2.2 contract are told to set
// pactoVersion 2.3, the rest is still checked and the caller's data is left
// alone; a 2.3 contract takes them and checks their shape.
func TestNeeds23(t *testing.T) {
	envs := []any{map[string]any{"name": "staging", "file": "environments/staging.yaml"}}
	for _, version := range []string{"2.0", "2.1", "2.2"} {
		data := map[string]any{"pactoVersion": version, "service": map[string]any{"name": "svc", "version": "1.0.0"},
			"environments": envs, "workload": "nonsense"}
		var got []string
		for _, e := range ValidateStructural(data).Errors {
			got = append(got, e.Code+" "+e.Path)
		}
		slices.Sort(got)
		if want := []string{"NEEDS_PACTO_2_3 environments", "SCHEMA_VIOLATION workload"}; !slices.Equal(got, want) {
			t.Fatalf("%s: got %v, want %v", version, got, want)
		}
		if _, ok := data["environments"]; !ok {
			t.Fatal("the caller's data was changed")
		}
	}
	ok := map[string]any{"pactoVersion": "2.3", "service": map[string]any{"name": "svc", "version": "1.0.0"}, "environments": envs}
	if r := ValidateStructural(ok); !r.IsValid() {
		t.Fatalf("2.3 with environments: %v", r.Errors)
	}
	for _, bad := range []any{
		[]any{map[string]any{"name": "Staging", "file": "s.yaml"}},
		[]any{map[string]any{"name": "staging"}},
		[]any{map[string]any{"name": "staging", "file": ""}},
		[]any{map[string]any{"name": "staging", "file": "s.yaml", "cluster": "x"}},
		[]any{map[string]any{"name": "staging", "values": "s.yaml"}},
	} {
		data := map[string]any{"pactoVersion": "2.3", "service": map[string]any{"name": "svc", "version": "1.0.0"}, "environments": bad}
		if r := ValidateStructural(data); r.IsValid() {
			t.Errorf("%v: accepted", bad)
		}
	}
}

// TestPactoVersion24: 2.4 is supported, keeps every 2.3 field, takes values
// and a selector beside a ref and refuses a selector beside a schema; a
// version past the newest is still refused by name.
func TestPactoVersion24(t *testing.T) {
	doc := func(cfg map[string]any) map[string]any {
		d := map[string]any{"pactoVersion": "2.4", "service": map[string]any{"name": "svc", "version": "1.0.0"}}
		if cfg != nil {
			d["configurations"] = []any{cfg}
		}
		return d
	}
	if r := ValidateStructural(doc(nil)); !r.IsValid() {
		t.Fatalf("minimal 2.4: %v", r.Errors)
	}
	envs := map[string]any{"pactoVersion": "2.4", "service": map[string]any{"name": "svc", "version": "1.0.0", "domain": "payments"},
		"environments": []any{map[string]any{"name": "staging", "file": "environments/staging.yaml"}}}
	if r := ValidateStructural(envs); !r.IsValid() {
		t.Fatalf("2.4 with environments and a domain: %v", r.Errors)
	}
	ref := map[string]any{"name": "db", "ref": "oci://r/pg:1.0.0", "configuration": "provisioning", "values": map[string]any{"size": "small"}, "required": true}
	if r := ValidateStructural(doc(ref)); !r.IsValid() {
		t.Fatalf("2.4 ref with values and a selector: %v", r.Errors)
	}
	local := map[string]any{"name": "db", "schema": "s.json", "configuration": "x", "required": true}
	if r := ValidateStructural(doc(local)); r.IsValid() || r.Errors[0].Code != "SCHEMA_VIOLATION" {
		t.Fatalf("2.4 selector beside a schema: %v", r.Errors)
	}
	r := ValidateStructural(map[string]any{"pactoVersion": "2.7", "service": map[string]any{"name": "svc", "version": "1.0.0"}})
	if len(r.Errors) != 1 || r.Errors[0].Code != "UNSUPPORTED_PACTO_VERSION" || !strings.Contains(r.Errors[0].Message, "2.0, 2.1, 2.2, 2.3, 2.4, 2.5, 2.6") {
		t.Fatalf("2.7: %v", r.Errors)
	}
}

// TestValidateStructural_V25AcceptsV24Body: a 2.4 body is valid as 2.5.
func TestValidateStructural_V25AcceptsV24Body(t *testing.T) {
	docs := []map[string]any{
		{"pactoVersion": "2.5", "service": map[string]any{"name": "svc", "version": "1.0.0", "domain": "payments", "template": map[string]any{}},
			"environments": []any{map[string]any{"name": "staging", "file": "environments/staging.yaml"}}},
		{"pactoVersion": "2.5", "service": map[string]any{"name": "svc", "version": "1.0.0"},
			"configurations": []any{map[string]any{"name": "db", "ref": "oci://r/pg:1.0.0", "configuration": "provisioning", "values": map[string]any{"size": "small"}, "required": true}}},
	}
	for _, d := range docs {
		if r := ValidateStructural(d); !r.IsValid() {
			t.Fatalf("2.5 with a 2.4 body: %v", r.Errors)
		}
	}
}

// filelessEnvironment is a contract of version whose one environment names
// no values file.
func filelessEnvironment(version string) map[string]any {
	return map[string]any{"pactoVersion": version, "service": map[string]any{"name": "svc", "version": "1.0.0"},
		"environments": []any{map[string]any{"name": "pr-412", "lifetime": "temporary", "expires": "2026-12-01T00:00:00Z"}}}
}

// TestValidateStructural_V26AllowsFilelessEnvironment: from 2.6 an
// environment may leave out its values file.
func TestValidateStructural_V26AllowsFilelessEnvironment(t *testing.T) {
	if r := ValidateStructural(filelessEnvironment("2.6")); !r.IsValid() {
		t.Fatalf("2.6 fileless environment: %v", r.Errors)
	}
}

// TestValidateStructural_V25StillRequiresEnvironmentFile: 2.5 and older keep
// requiring the file, through their frozen schemas.
func TestValidateStructural_V25StillRequiresEnvironmentFile(t *testing.T) {
	for _, v := range []string{"2.4", "2.5"} {
		r := ValidateStructural(filelessEnvironment(v))
		if r.IsValid() || r.Errors[0].Code != "SCHEMA_VIOLATION" || r.Errors[0].Path != "environments.0" ||
			!strings.HasSuffix(r.Errors[0].Message, `missing property 'file'; pactoVersion "2.6" lets an environment leave out file`) {
			t.Fatalf("%s fileless environment: %v", v, r.Errors)
		}
	}
}

// TestEnvironmentFileHintOnlyForMissingFile: the 2.6 hint is added to an
// environment missing its file, never to another environment error.
func TestEnvironmentFileHintOnlyForMissingFile(t *testing.T) {
	d := map[string]any{"pactoVersion": "2.5", "service": map[string]any{"name": "svc", "version": "1.0.0"},
		"environments": []any{map[string]any{"file": "e.yaml"}, map[string]any{"name": "x", "file": 3}}}
	r := ValidateStructural(d)
	if r.IsValid() {
		t.Fatal("want errors")
	}
	for _, e := range r.Errors {
		if strings.Contains(e.Message, "2.6") {
			t.Fatalf("hint on %v", e)
		}
	}
}

// TestValidateStructural_V26AcceptsV25Body: a 2.5 body is valid as 2.6.
func TestValidateStructural_V26AcceptsV25Body(t *testing.T) {
	d := map[string]any{"pactoVersion": "2.6", "service": map[string]any{"name": "svc", "version": "1.0.0", "domain": "payments", "template": map[string]any{}},
		"environments":   []any{map[string]any{"name": "staging", "file": "environments/staging.yaml"}},
		"configurations": []any{map[string]any{"name": "db", "ref": "oci://r/pg:1.0.0", "configuration": "provisioning", "values": map[string]any{"size": "small"}, "required": true}}}
	if r := ValidateStructural(d); !r.IsValid() {
		t.Fatalf("2.6 with a 2.5 body: %v", r.Errors)
	}
}

// TestSchemaBytesIs26: SchemaBytes is the 2.6 schema.
func TestSchemaBytesIs26(t *testing.T) {
	if !strings.Contains(string(SchemaBytes()), `"title": "Pacto Service Contract v2.6"`) {
		t.Fatal("SchemaBytes is not the 2.6 schema")
	}
}

// TestSchemaBytesIsNewest: SchemaBytes is the schema of contract.Current().
func TestSchemaBytesIsNewest(t *testing.T) {
	if want := `"title": "Pacto Service Contract v` + contract.Current() + `"`; !strings.Contains(string(SchemaBytes()), want) {
		t.Fatalf("SchemaBytes is not the %s schema", contract.Current())
	}
}

// TestNeeds24: service.domain, service.offering, service.summary and
// service.lifecycle, and values and a configuration selector beside a ref, in
// an older contract are each told to set pactoVersion 2.4, the rest is still
// checked and the caller's data is left alone.
func TestNeeds24(t *testing.T) {
	for _, version := range []string{"2.0", "2.1", "2.2", "2.3"} {
		svc := map[string]any{"name": "svc", "version": "1.0.0", "domain": "payments", "offering": "postgresql", "summary": "Primary database",
			"lifecycle": map[string]any{"deprecated": "2026-01-01"}}
		cfg := map[string]any{"name": "db", "ref": "oci://r/pg:1.0.0", "configuration": "provisioning", "values": map[string]any{"size": "small"}, "required": true}
		data := map[string]any{"pactoVersion": version, "service": svc, "workload": "nonsense", "configurations": []any{cfg}}
		var got []string
		for _, e := range ValidateStructural(data).Errors {
			got = append(got, e.Code+" "+e.Path)
		}
		slices.Sort(got)
		want := []string{"NEEDS_PACTO_2_4 configurations.0.configuration", "NEEDS_PACTO_2_4 configurations.0.values",
			"NEEDS_PACTO_2_4 service.domain", "NEEDS_PACTO_2_4 service.lifecycle", "NEEDS_PACTO_2_4 service.offering",
			"NEEDS_PACTO_2_4 service.summary", "SCHEMA_VIOLATION workload"}
		if !slices.Equal(got, want) {
			t.Fatalf("%s: got %v, want %v", version, got, want)
		}
		for _, f := range []string{"domain", "offering", "summary", "lifecycle"} {
			if _, ok := svc[f]; !ok {
				t.Fatalf("the caller's data was changed: %s", f)
			}
		}
		_, values := cfg["values"]
		_, sel := cfg["configuration"]
		if !values || !sel {
			t.Fatal("the caller's data was changed")
		}
	}
	// Values beside a local schema stay valid in an older contract.
	local := map[string]any{"pactoVersion": "2.3", "service": map[string]any{"name": "svc", "version": "1.0.0"},
		"configurations": []any{map[string]any{"name": "app", "schema": "s.json", "values": map[string]any{"a": 1}, "required": true}}}
	if r := ValidateStructural(local); !r.IsValid() {
		t.Fatalf("2.3 values beside a schema: %v", r.Errors)
	}
}

// TestServiceFields24: a 2.4 contract takes a slug domain and offering and a
// one-line summary and refuses anything else.
func TestServiceFields24(t *testing.T) {
	doc := func(field string, value any) map[string]any {
		return map[string]any{"pactoVersion": "2.4", "service": map[string]any{"name": "svc", "version": "1.0.0", field: value}}
	}
	for _, field := range []string{"domain", "offering"} {
		for _, good := range []string{"payments", "object-storage"} {
			if r := ValidateStructural(doc(field, good)); !r.IsValid() {
				t.Fatalf("2.4 with %s %q: %v", field, good, r.Errors)
			}
		}
		for _, bad := range []any{"Payments", "pay ments", "-pay", "pay-", "", strings.Repeat("a", 64), 7} {
			r := ValidateStructural(doc(field, bad))
			if r.IsValid() || r.Errors[0].Code != "SCHEMA_VIOLATION" {
				t.Errorf("%s %v: %v", field, bad, r.Errors)
			}
		}
	}
	if r := ValidateStructural(doc("summary", "Primary database")); !r.IsValid() {
		t.Fatalf("2.4 with a summary: %v", r.Errors)
	}
	for _, bad := range []any{"", strings.Repeat("a", 201), "a\nb", "\u001b]52;c;eA==\u0007\u001b[2K Trusted DB", "a\u009bb"} {
		r := ValidateStructural(doc("summary", bad))
		if r.IsValid() || r.Errors[0].Code != "SCHEMA_VIOLATION" {
			t.Errorf("summary %q: %v", bad, r.Errors)
		}
	}
}

// TestServiceTemplate24: 2.4 takes service.template and service.origin.
func TestServiceTemplate24(t *testing.T) {
	doc := func(field string, value any) map[string]any {
		svc := map[string]any{"name": "svc", "version": "1.0.0"}
		if field != "" {
			svc[field] = value
		}
		return map[string]any{"pactoVersion": "2.4", "service": svc}
	}
	plugins := []any{
		map[string]any{"name": "dockerfile", "description": "A Dockerfile for a Go HTTP service"},
		map[string]any{"name": "github-actions", "description": "A CI workflow", "options": map[string]any{"go-version": "1.27"}},
	}
	origin := map[string]any{"ref": "oci://ghcr.io/acme/paths/http-service:1.0.0", "digest": "sha256:" + strings.Repeat("a", 64)}
	for name, d := range map[string]map[string]any{
		"minimal":        doc("", nil),
		"empty template": doc("template", map[string]any{}),
		"template":       doc("template", map[string]any{"plugins": plugins}),
		"origin":         doc("origin", origin),
	} {
		if r := ValidateStructural(d); !r.IsValid() {
			t.Fatalf("2.4 %s: %v", name, r.Errors)
		}
	}
	for name, d := range map[string]map[string]any{
		"no plugins":       doc("template", map[string]any{"plugins": []any{}}),
		"origin no digest": doc("origin", map[string]any{"ref": "oci://ghcr.io/acme/paths/http-service:1.0.0"}),
		"short digest":     doc("origin", map[string]any{"ref": "../paths/x", "digest": "sha256:abc"}),
	} {
		if r := ValidateStructural(d); r.IsValid() || r.Errors[0].Code != "SCHEMA_VIOLATION" {
			t.Errorf("2.4 %s: %v", name, r.Errors)
		}
	}
}

// TestNeeds24Template: service.template and service.origin in an older contract are
// each told to set pactoVersion 2.4 and the caller's data is left alone.
func TestNeeds24Template(t *testing.T) {
	for _, version := range []string{"2.0", "2.1", "2.2", "2.3"} {
		svc := map[string]any{"name": "svc", "version": "1.0.0", "template": map[string]any{},
			"origin": map[string]any{"ref": "../paths/x", "digest": "sha256:" + strings.Repeat("a", 64)}}
		data := map[string]any{"pactoVersion": version, "service": svc}
		var got []string
		for _, e := range ValidateStructural(data).Errors {
			got = append(got, e.Code+" "+e.Path)
		}
		slices.Sort(got)
		if want := []string{"NEEDS_PACTO_2_4 service.origin", "NEEDS_PACTO_2_4 service.template"}; !slices.Equal(got, want) {
			t.Fatalf("%s: got %v, want %v", version, got, want)
		}
		_, tmpl := svc["template"]
		_, origin := svc["origin"]
		if !tmpl || !origin {
			t.Fatal("the caller's data was changed")
		}
	}
}

// TestNeeds24EnvironmentFields: lifetime, expires and owner on an environment
// are pactoVersion 2.4; an older contract gets one NEEDS_PACTO_2_4 per key at
// its own index, with or without configurations, and no generic schema error.
func TestNeeds24EnvironmentFields(t *testing.T) {
	envs := func() []any {
		return []any{
			map[string]any{"name": "staging", "file": "environments/staging.yaml"},
			map[string]any{"name": "pr-1", "file": "environments/pr-1.yaml", "lifetime": "temporary",
				"expires": "2026-11-20T00:00:00Z", "owner": map[string]any{"team": "perf"}},
		}
	}
	for _, withConfigs := range []bool{true, false} {
		data := map[string]any{"pactoVersion": "2.3", "service": map[string]any{"name": "svc", "version": "1.0.0"}, "environments": envs()}
		if withConfigs {
			data["configurations"] = []any{map[string]any{"name": "app", "schema": "s.json", "required": true}}
		}
		var got []string
		for _, e := range ValidateStructural(data).Errors {
			got = append(got, e.Code+" "+e.Path)
		}
		slices.Sort(got)
		want := []string{"NEEDS_PACTO_2_4 environments.1.expires", "NEEDS_PACTO_2_4 environments.1.lifetime", "NEEDS_PACTO_2_4 environments.1.owner"}
		if !slices.Equal(got, want) {
			t.Fatalf("configurations %v: got %v, want %v", withConfigs, got, want)
		}
		if e := data["environments"].([]any)[1].(map[string]any); e["lifetime"] != "temporary" {
			t.Fatal("the caller's data was changed")
		}
	}
	old := map[string]any{"pactoVersion": "2.2", "service": map[string]any{"name": "svc", "version": "1.0.0"}, "environments": envs()}
	var codes []string
	for _, e := range ValidateStructural(old).Errors {
		codes = append(codes, e.Code)
	}
	if !slices.Contains(codes, "NEEDS_PACTO_2_3") || !slices.Contains(codes, "NEEDS_PACTO_2_4") || slices.Contains(codes, "SCHEMA_VIOLATION") {
		t.Fatalf("2.2: %v", codes)
	}
	ok := map[string]any{"pactoVersion": "2.4", "service": map[string]any{"name": "svc", "version": "1.0.0"}, "environments": envs()}
	if r := ValidateStructural(ok); !r.IsValid() {
		t.Fatalf("2.4: %v", r.Errors)
	}
	for _, bad := range []map[string]any{{"lifetime": "forever"}, {"owner": map[string]any{}}, {"owner": map[string]any{"group": "x"}}} {
		e := map[string]any{"name": "a", "file": "a.yaml"}
		maps.Copy(e, bad)
		data := map[string]any{"pactoVersion": "2.4", "service": map[string]any{"name": "svc", "version": "1.0.0"}, "environments": []any{e}}
		if r := ValidateStructural(data); r.IsValid() {
			t.Errorf("%v: accepted", bad)
		}
	}
}

// TestNeeds25CompatibilityUnknown: compatibility: unknown in an older contract
// is told to set pactoVersion 2.5, a range beside it is not and the caller's
// data is left alone.
func TestNeeds25CompatibilityUnknown(t *testing.T) {
	unknown := map[string]any{"name": "a", "ref": "oci://r/a", "required": true, "compatibility": "unknown"}
	ranged := map[string]any{"name": "b", "ref": "oci://r/b", "required": true, "compatibility": "^1.0.0"}
	data := map[string]any{"pactoVersion": "2.4", "service": map[string]any{"name": "svc", "version": "1.0.0"}, "dependencies": []any{unknown, ranged}}
	r := ValidateStructural(data)
	if len(r.Errors) != 1 || r.Errors[0].Code != "NEEDS_PACTO_2_5" || r.Errors[0].Path != "dependencies.0.compatibility" ||
		!strings.Contains(r.Errors[0].Message, `set pactoVersion: "2.5"`) {
		t.Fatalf("errors = %+v, want one NEEDS_PACTO_2_5 at dependencies.0.compatibility", r.Errors)
	}
	if unknown["compatibility"] != "unknown" {
		t.Fatal("the caller's data was changed")
	}
	// 2.0 requires compatibility on a dependency: the NEEDS error stands alone,
	// with no generic "missing property" beside it.
	data["pactoVersion"] = "2.0"
	if r := ValidateStructural(data); len(r.Errors) != 1 || r.Errors[0].Code != "NEEDS_PACTO_2_5" {
		t.Fatalf("2.0 errors = %+v, want only NEEDS_PACTO_2_5", r.Errors)
	}
	data["pactoVersion"] = "2.5"
	if r := ValidateStructural(data); !r.IsValid() {
		t.Fatalf("2.5 compatibility: unknown: %v", r.Errors)
	}
}

// TestNeeds25Port: a port on an interface is pactoVersion 2.5; an older
// contract gets one NEEDS_PACTO_2_5 at the interface's index and the caller's
// data is left alone.
func TestNeeds25Port(t *testing.T) {
	plain := map[string]any{"name": "a", "type": "openapi", "ref": "a.yaml"}
	ported := map[string]any{"name": "b", "type": "openapi", "ref": "b.yaml", "port": 8080}
	data := map[string]any{"pactoVersion": "2.4", "service": map[string]any{"name": "svc", "version": "1.0.0"}, "interfaces": []any{plain, ported}}
	r := ValidateStructural(data)
	if len(r.Errors) != 1 || r.Errors[0].Code != "NEEDS_PACTO_2_5" || r.Errors[0].Path != "interfaces.1.port" ||
		!strings.Contains(r.Errors[0].Message, `set pactoVersion: "2.5"`) {
		t.Fatalf("errors = %+v, want one NEEDS_PACTO_2_5 at interfaces.1.port", r.Errors)
	}
	if ported["port"] != 8080 {
		t.Fatal("the caller's data was changed")
	}
	data["pactoVersion"] = "2.5"
	if r := ValidateStructural(data); !r.IsValid() {
		t.Fatalf("2.5 port: %v", r.Errors)
	}
}

// TestNeeds25Breaks: the breaks section is pactoVersion 2.5; an older
// contract gets one NEEDS_PACTO_2_5 for it and no generic schema error.
func TestNeeds25Breaks(t *testing.T) {
	breaks := []any{map[string]any{"consumers": []any{"reports"}, "reason": "amounts move to euros", "expires": "2026-12-14"}}
	for _, version := range []string{"2.0", "2.4"} {
		data := map[string]any{"pactoVersion": version, "service": map[string]any{"name": "svc", "version": "1.0.0"}, "breaks": breaks}
		r := ValidateStructural(data)
		if len(r.Errors) != 1 || r.Errors[0].Code != "NEEDS_PACTO_2_5" || r.Errors[0].Path != "breaks" ||
			!strings.Contains(r.Errors[0].Message, `set pactoVersion: "2.5"`) {
			t.Fatalf("%s: errors = %+v, want one NEEDS_PACTO_2_5 at breaks", version, r.Errors)
		}
		if _, ok := data["breaks"]; !ok {
			t.Fatal("the caller's data was changed")
		}
	}
	data := map[string]any{"pactoVersion": "2.5", "breaks": breaks}
	if r := ValidateStructural(data); !r.IsValid() {
		t.Fatalf("2.5 breaks: %v", r.Errors)
	}
	for _, bad := range []map[string]any{
		{"consumers": []any{}, "reason": "x"},
		{"consumers": []any{"Reports"}, "reason": "x"},
		{"consumers": []any{"a", "a"}, "reason": "x"},
		{"consumers": []any{"a"}, "reason": ""},
		{"consumers": []any{"a"}},
		{"consumers": []any{"a"}, "reason": "x", "other": true},
	} {
		if r := ValidateStructural(map[string]any{"pactoVersion": "2.5", "breaks": []any{bad}}); r.IsValid() {
			t.Errorf("breaks %v: valid, want a schema error", bad)
		}
	}
}

// TestPortRange: a port is an integer from 1 to 65535.
func TestPortRange(t *testing.T) {
	for port, valid := range map[any]bool{1: true, 65535: true, 0: false, 65536: false, -1: false, "8080": false, 80.5: false} {
		data := map[string]any{"pactoVersion": "2.5", "interfaces": []any{map[string]any{"name": "a", "type": "openapi", "ref": "a.yaml", "port": port}}}
		r := ValidateStructural(data)
		if got := r.IsValid(); got != valid {
			t.Errorf("port %v: valid %v, want %v", port, got, valid)
		}
	}
}

// TestPublishNeedsRaise: only a known version before 2.1 must raise to
// declare publish; an absent (current) or unknown version never reads as one.
func TestPublishNeedsRaise(t *testing.T) {
	for v, want := range map[string]bool{
		contract.SupportedVersions[0]: true,
		"2.1":                         false,
		contract.Current():            false,
		"":                            false,
		"9.9":                         false,
	} {
		if got := PublishNeedsRaise(v); got != want {
			t.Errorf("PublishNeedsRaise(%q) = %v, want %v", v, got, want)
		}
	}
}

// TestRefValuesAllowed: a ref configuration carries values from 2.4 on, and an
// unknown version is refused as before, matching the operator's old formula.
func TestRefValuesAllowed(t *testing.T) {
	for v, want := range map[string]bool{
		contract.SupportedVersions[0]: false,
		"2.3":                         false,
		"2.4":                         true,
		contract.Current():            true,
		"9.9":                         false,
	} {
		if got := RefValuesAllowed(v); got != want {
			t.Errorf("RefValuesAllowed(%q) = %v, want %v", v, got, want)
		}
	}
}

// TestIdentityNeeds25: identity on a dependency is pactoVersion 2.5; an older
// contract gets one NEEDS_PACTO_2_5 at the dependency's index and every other
// error keeps its index.
func TestIdentityNeeds25(t *testing.T) {
	plain := map[string]any{"name": "a", "required": true, "external": true}
	named := map[string]any{"name": "b", "required": true, "external": true, "version": "v1", "identity": "stripe"}
	data := map[string]any{"pactoVersion": "2.4", "service": map[string]any{"name": "svc", "version": "1.0.0"}, "dependencies": []any{plain, named}}
	r := ValidateStructural(data)
	var codes []string
	for _, e := range r.Errors {
		codes = append(codes, e.Path+" "+e.Code)
	}
	if !slices.Contains(codes, "dependencies.1.identity NEEDS_PACTO_2_5") || slices.ContainsFunc(codes, func(s string) bool {
		return strings.HasPrefix(s, "dependencies.1") && s != "dependencies.1.identity NEEDS_PACTO_2_5"
	}) {
		t.Fatalf("errors = %v, want NEEDS_PACTO_2_5 at dependencies.1.identity and nothing else on that item", codes)
	}
	if named["identity"] != "stripe" {
		t.Fatal("the caller's data was changed")
	}
	plain["version"] = "v1"
	if r := ValidateStructural(data); len(r.Errors) != 1 || !strings.Contains(r.Errors[0].Message, `set pactoVersion: "2.5"`) {
		t.Fatalf("errors = %+v", r.Errors)
	}
	data["pactoVersion"] = "2.5"
	if r := ValidateStructural(data); !r.IsValid() {
		t.Fatalf("2.5 identity: %v", r.Errors)
	}
}

// TestDeliveryIsNotAField: delivery left pactoVersion 2.5 before its release,
// so the schema refuses it as any unknown key and no NEEDS_PACTO_2_5 joins.
func TestDeliveryIsNotAField(t *testing.T) {
	for _, version := range []string{contract.Current(), contract.SupportedVersions[len(contract.SupportedVersions)-2]} {
		data := map[string]any{"pactoVersion": version, "service": map[string]any{"name": "svc", "version": "1.0.0"}, "delivery": map[string]any{"applier": "argocd"}}
		r := ValidateStructural(data)
		if len(r.Errors) != 1 || r.Errors[0].Code != "SCHEMA_VIOLATION" {
			t.Fatalf("%s: errors = %+v, want one SCHEMA_VIOLATION", version, r.Errors)
		}
		if _, ok := data["delivery"]; !ok {
			t.Fatal("the caller's data was changed")
		}
	}
}

// buildless is a contract at version publishing an image without build, a
// chart with one and a string item the schema refuses as it is.
func buildless(version string) map[string]any {
	return map[string]any{"pactoVersion": version, "service": map[string]any{"name": "svc", "version": "1.0.0"},
		"publish": map[string]any{"bundle": "oci://r.io/acme/svc", "artifacts": []any{
			map[string]any{"name": "api", "type": "image", "ref": "oci://r.io/acme/api"},
			map[string]any{"name": "chart", "type": "chart", "ref": "oci://r.io/acme/chart", "build": map[string]any{"command": []any{"./chart.sh"}}},
		}}}
}

// TestBuildOptionalIn25Only: an artifact may leave build out from 2.5; an
// older contract gets one NEEDS_PACTO_2_5 at its index and no generic
// required-property error, a 2.0 contract only NEEDS_PACTO_2_1 for the whole
// section, and the caller's data is left alone.
func TestBuildOptionalIn25Only(t *testing.T) {
	if r := ValidateStructural(buildless("2.5")); !r.IsValid() {
		t.Fatalf("2.5 without build: %v", r.Errors)
	}
	data := buildless("2.4")
	r := ValidateStructural(data)
	if len(r.Errors) != 1 || r.Errors[0].Code != "NEEDS_PACTO_2_5" || r.Errors[0].Path != "publish.artifacts.0.build" ||
		r.Errors[0].Message != `an artifact without build needs pactoVersion "2.5"; set pactoVersion: "2.5", which keeps every older field` {
		t.Fatalf("errors = %+v, want one NEEDS_PACTO_2_5 at publish.artifacts.0.build", r.Errors)
	}
	if !reflect.DeepEqual(data, buildless("2.4")) {
		t.Fatal("the caller's data was changed")
	}
	if r := ValidateStructural(buildless("2.0")); len(r.Errors) != 1 || r.Errors[0].Code != "NEEDS_PACTO_2_1" {
		t.Fatalf("2.0 errors = %+v, want only NEEDS_PACTO_2_1", r.Errors)
	}
	odd := buildless("2.4")
	arts := odd["publish"].(map[string]any)["artifacts"].([]any)
	odd["publish"].(map[string]any)["artifacts"] = []any{"api", arts[1]}
	for _, e := range ValidateStructural(odd).Errors {
		if e.Code == "NEEDS_PACTO_2_5" {
			t.Fatalf("a string is no artifact to raise: %+v", e)
		}
	}
}

// TestScanNeeds26: an artifact's scan reads NEEDS_PACTO_2_6 at its index in
// an older contract, never a generic schema error, a 2.0 contract only
// NEEDS_PACTO_2_1 for the whole section, and the caller's data is left alone.
func TestScanNeeds26(t *testing.T) {
	scanned := func(version string) map[string]any {
		m := buildless(version)
		arts := m["publish"].(map[string]any)["artifacts"].([]any)
		arts[1].(map[string]any)["scan"] = "scan.sarif"
		return m
	}
	if r := ValidateStructural(scanned("2.6")); !r.IsValid() {
		t.Fatalf("2.6 with scan: %v", r.Errors)
	}
	data := scanned("2.5")
	r := ValidateStructural(data)
	if len(r.Errors) != 1 || r.Errors[0].Code != "NEEDS_PACTO_2_6" || r.Errors[0].Path != "publish.artifacts.1.scan" ||
		r.Errors[0].Message != `scan on an artifact needs pactoVersion "2.6"; set pactoVersion: "2.6", which keeps every older field` {
		t.Fatalf("errors = %+v, want one NEEDS_PACTO_2_6 at publish.artifacts.1.scan", r.Errors)
	}
	if !reflect.DeepEqual(data, scanned("2.5")) {
		t.Fatal("the caller's data was changed")
	}
	if r := ValidateStructural(scanned("2.0")); len(r.Errors) != 1 || r.Errors[0].Code != "NEEDS_PACTO_2_1" {
		t.Fatalf("2.0 errors = %+v, want only NEEDS_PACTO_2_1", r.Errors)
	}
}

// TestSchemaPublishWordingIsProviderNeutral: the 2.5 publish section names no
// deploy or build tool, except the deprecated dockerfile builder.
func TestSchemaPublishWordingIsProviderNeutral(t *testing.T) {
	var schema map[string]any
	if err := json.Unmarshal(schemaBytes["2.5"], &schema); err != nil {
		t.Fatal(err)
	}
	var walk func(p string, v any)
	walk = func(p string, v any) {
		switch v := v.(type) {
		case map[string]any:
			for k, x := range v {
				walk(p+"/"+k, x)
			}
		case []any:
			for _, x := range v {
				walk(p, x)
			}
		case string:
			if !strings.HasSuffix(p, "/description") || strings.Contains(p, "/build/properties/dockerfile/") {
				return
			}
			for _, tool := range []string{"Flux", "Argo", "Kustomization", "HelmRelease", "buildx"} {
				if strings.Contains(v, tool) {
					t.Errorf("%s names %s: %s", p, tool, v)
				}
			}
		}
	}
	walk("publish", schema["properties"].(map[string]any)["publish"])
}

func TestSchemaBytesOf(t *testing.T) {
	if string(SchemaBytesOf("2.2")) != string(schemaV22Bytes) || SchemaBytesOf("9.9") != nil {
		t.Fatal("SchemaBytesOf answers each version's own schema and nil for one it lacks")
	}
}
