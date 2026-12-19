package validation

import (
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/finding"
)

func validV20Contract() *contract.Contract {
	return &contract.Contract{
		PactoVersion: "2.0",
		Service: contract.Service{
			Name:    "my-svc",
			Version: "1.0.0",
			Owner:   contract.Owner{Team: "platform"},
		},
		Interfaces: []contract.Interface{
			{Name: "api", Type: "openapi", Ref: "interfaces/openapi.yaml", Visibility: "internal"},
		},
	}
}

func TestValidateServiceVersion_InvalidSemver(t *testing.T) {
	c := validV20Contract()
	c.Service.Version = "not-semver"
	var result ValidationResult
	validateServiceVersion(c, &result)
	if result.IsValid() {
		t.Error("expected error for invalid semver")
	}
	if !hasErrorCode(result, "INVALID_SEMVER") {
		t.Errorf("expected INVALID_SEMVER, got %+v", result.Errors)
	}
}

func TestValidateServiceVersionEmptySkipped(t *testing.T) {
	c := validV20Contract()
	c.Service.Version = ""
	var result ValidationResult
	validateServiceVersion(c, &result)
	if !result.IsValid() {
		t.Errorf("an undeclared version is not a semver error: %+v", result.Errors)
	}
}

func TestValidateEmpty25ContractHasNoErrors(t *testing.T) {
	c, err := contract.Parse(strings.NewReader(""))
	if err != nil {
		t.Fatal(err)
	}
	if r := Validate(c, nil, fstest.MapFS{}); len(r.Errors) > 0 {
		t.Fatalf("empty 2.5 contract: %+v", r.Errors)
	}
}

func TestValidateServiceVersion_Valid(t *testing.T) {
	c := validV20Contract()
	c.Service.Version = "2.3.4"
	var result ValidationResult
	validateServiceVersion(c, &result)
	if !result.IsValid() {
		t.Errorf("expected valid semver, got errors: %v", result.Errors)
	}
}

func TestValidateInterfaceNamesUnique_Duplicate(t *testing.T) {
	c := validV20Contract()
	c.Interfaces = []contract.Interface{
		{Name: "api", Type: "openapi", Ref: "spec1.yaml"},
		{Name: "api", Type: "asyncapi", Ref: "spec2.yaml"},
	}
	var result ValidationResult
	validateNamesUnique(c, contract.DeclarationKindInterface, &result)
	if result.IsValid() {
		t.Error("expected error for duplicate interface names")
	}
	if !hasErrorCode(result, "DUPLICATE_INTERFACE_NAME") {
		t.Errorf("expected DUPLICATE_INTERFACE_NAME, got %+v", result.Errors)
	}
}

// Both validators read the one contract-level rule, which reports duplicates of
// BOTH kinds. So each is given a contract that repeats a configuration name AND a
// policy name, and each has to report only its own kind: a configuration
// duplicate reported as a policy duplicate would point the reader at the wrong
// list, under the wrong index.
func duplicatesOfBothKinds() *contract.Contract {
	c := validV20Contract()
	c.Configurations = []contract.Configuration{
		{Name: "app", Schema: "config/app.json"},
		{Name: "app", Schema: "config/app2.json"},
	}
	c.Policies = []contract.Policy{
		{Name: "security", Schema: "policy/sec.json"},
		{Name: "security", Schema: "policy/sec2.json"},
	}
	return c
}

func TestValidateConfigurationNamesUnique_Duplicate(t *testing.T) {
	var result ValidationResult
	validateNamesUnique(duplicatesOfBothKinds(), contract.ReferenceKindConfig, &result)
	if result.IsValid() {
		t.Error("expected error for duplicate config names")
	}
	if !hasErrorCode(result, "DUPLICATE_CONFIGURATION_NAME") {
		t.Errorf("expected DUPLICATE_CONFIGURATION_NAME, got %+v", result.Errors)
	}
	if hasErrorCode(result, "DUPLICATE_POLICY_NAME") {
		t.Errorf("configuration validator reported a policy duplicate: %+v", result.Errors)
	}
}

func TestValidatePolicyNamesUnique_Duplicate(t *testing.T) {
	var result ValidationResult
	validateNamesUnique(duplicatesOfBothKinds(), contract.ReferenceKindPolicy, &result)
	if result.IsValid() {
		t.Error("expected error for duplicate policy names")
	}
	if !hasErrorCode(result, "DUPLICATE_POLICY_NAME") {
		t.Errorf("expected DUPLICATE_POLICY_NAME, got %+v", result.Errors)
	}
	if hasErrorCode(result, "DUPLICATE_CONFIGURATION_NAME") {
		t.Errorf("policy validator reported a configuration duplicate: %+v", result.Errors)
	}
}

func TestValidateDependencyNamesUnique_Duplicate(t *testing.T) {
	c := validV20Contract()
	c.Dependencies = []contract.Dependency{
		{Name: "cache", Ref: "oci://ghcr.io/acme/redis:1.0.0", Compatibility: "^1.0.0"},
		{Name: "cache", Ref: "oci://ghcr.io/acme/redis:2.0.0", Compatibility: "^2.0.0"},
	}
	var result ValidationResult
	validateNamesUnique(c, contract.DeclarationKindDependency, &result)
	if result.IsValid() {
		t.Error("expected error for duplicate dependency names")
	}
	if !hasErrorCode(result, "DUPLICATE_DEPENDENCY_NAME") {
		t.Errorf("expected DUPLICATE_DEPENDENCY_NAME, got %+v", result.Errors)
	}
}

// The four duplicate-name codes keep their fields and messages: one table
// states them all.
func TestValidateNamesUnique_FourKinds(t *testing.T) {
	c := duplicatesOfBothKinds()
	c.Interfaces = []contract.Interface{{Name: "api", Type: "openapi", Ref: "a.yaml"}, {Name: "api", Type: "openapi", Ref: "b.yaml"}}
	c.Dependencies = []contract.Dependency{{Name: "db"}, {Name: "db"}}
	var got []string
	for _, k := range []string{contract.DeclarationKindInterface, contract.ReferenceKindConfig, contract.ReferenceKindPolicy, contract.DeclarationKindDependency} {
		var result ValidationResult
		validateNamesUnique(c, k, &result)
		for _, e := range result.Errors {
			got = append(got, e.Path+" "+e.Code+" "+e.Message)
		}
	}
	want := []string{
		`interfaces[1].name DUPLICATE_INTERFACE_NAME interface name "api" is already declared at interfaces[0]`,
		`configurations[1].name DUPLICATE_CONFIGURATION_NAME configuration name "app" is already declared at configurations[0]`,
		`policies[1].name DUPLICATE_POLICY_NAME policy name "security" is already declared at policies[0]`,
		`dependencies[1].name DUPLICATE_DEPENDENCY_NAME dependency name "db" is already declared at dependencies[0]`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got\n%s", strings.Join(got, "\n"))
	}
}

func TestValidateCapabilities_BindingInterfaceUnknown(t *testing.T) {
	c := validV20Contract()
	c.Interfaces = []contract.Interface{{Name: "public-api", Type: "openapi", Ref: "i.json"}}
	c.Capabilities = []contract.Capability{{Type: "health", Binding: &contract.CapabilityBinding{Type: "http", Interface: "nope", Path: "/healthz"}}}
	var result ValidationResult
	validateCapabilities(c, &result)
	if !hasErrorCode(result, "CAPABILITY_INTERFACE_UNKNOWN") {
		t.Errorf("expected CAPABILITY_INTERFACE_UNKNOWN, got %+v", result.Errors)
	}
}

func TestValidateCapabilities_BindingInterfaceKnown(t *testing.T) {
	c := validV20Contract()
	c.Interfaces = []contract.Interface{{Name: "public-api", Type: "openapi", Ref: "i.json"}}
	c.Capabilities = []contract.Capability{{Type: "health", Binding: &contract.CapabilityBinding{Type: "http", Interface: "public-api", Path: "/healthz"}}}
	var result ValidationResult
	validateCapabilities(c, &result)
	if hasErrorCode(result, "CAPABILITY_INTERFACE_UNKNOWN") || hasErrorCode(result, "CAPABILITY_PATH_INVALID") {
		t.Errorf("valid binding must produce no binding errors, got %+v", result.Errors)
	}
}

func TestValidateCapabilities_BindingPathInvalid(t *testing.T) {
	for _, bad := range []string{"//evil.example", "/%2Fevil.example", "/%2f%2fevil.example", "http://evil.example", "https://evil.example", "user@host", "#fragment", "relative/no/slash", "/\x7f"} {
		c := validV20Contract()
		c.Interfaces = []contract.Interface{{Name: "public-api", Type: "openapi", Ref: "i.json"}}
		c.Capabilities = []contract.Capability{{Type: "health", Binding: &contract.CapabilityBinding{Type: "http", Interface: "public-api", Path: bad}}}
		var result ValidationResult
		validateCapabilities(c, &result)
		if !hasErrorCode(result, "CAPABILITY_PATH_INVALID") {
			t.Errorf("path %q must be rejected as CAPABILITY_PATH_INVALID, got %+v", bad, result.Errors)
		}
	}
}

func TestValidateCapabilities_BindingPathValid(t *testing.T) {
	for _, ok := range []string{"/healthz", "/metrics", "/a/b/c"} {
		c := validV20Contract()
		c.Interfaces = []contract.Interface{{Name: "public-api", Type: "openapi", Ref: "i.json"}}
		c.Capabilities = []contract.Capability{{Type: "health", Binding: &contract.CapabilityBinding{Type: "http", Interface: "public-api", Path: ok}}}
		var result ValidationResult
		validateCapabilities(c, &result)
		if hasErrorCode(result, "CAPABILITY_PATH_INVALID") {
			t.Errorf("path %q must be accepted, got %+v", ok, result.Errors)
		}
	}
}

func TestValidateCapabilities_DuplicateExtensionRef(t *testing.T) {
	c := validV20Contract()
	c.Capabilities = []contract.Capability{
		{Type: "extension", Ref: "acme.io/backup"},
		{Type: "extension", Ref: "acme.io/backup"},
	}
	var result ValidationResult
	validateCapabilities(c, &result)
	if !hasErrorCode(result, "DUPLICATE_CAPABILITY") {
		t.Errorf("duplicate extension ref must be DUPLICATE_CAPABILITY, got %+v", result.Errors)
	}
}

func TestValidateCapabilities_DistinctExtensionRefs_OK(t *testing.T) {
	c := validV20Contract()
	c.Capabilities = []contract.Capability{
		{Type: "extension", Ref: "acme.io/backup"},
		{Type: "extension", Ref: "acme.io/security-scan"},
	}
	var result ValidationResult
	validateCapabilities(c, &result)
	if hasErrorCode(result, "DUPLICATE_CAPABILITY") {
		t.Errorf("distinct extension refs must NOT collide, got %+v", result.Errors)
	}
}

func TestValidateCapabilities_ValidStandardTypes(t *testing.T) {
	types := []string{"health", "metrics"}
	for _, typ := range types {
		c := validV20Contract()
		c.Capabilities = []contract.Capability{{Type: typ}}
		var result ValidationResult
		validateCapabilities(c, &result)
		if !result.IsValid() {
			t.Errorf("capability type %q should be valid, got errors: %v", typ, result.Errors)
		}
	}
}

func TestValidateCapabilities_Extension_Valid(t *testing.T) {
	c := validV20Contract()
	c.Capabilities = []contract.Capability{{Type: "extension", Ref: "example.com/custom"}}
	var result ValidationResult
	validateCapabilities(c, &result)
	if !result.IsValid() {
		t.Errorf("extension capability should be valid, got errors: %v", result.Errors)
	}
}

func TestValidateCapabilities_Extension_InvalidRef(t *testing.T) {
	c := validV20Contract()
	c.Capabilities = []contract.Capability{{Type: "extension", Ref: "bad-ref"}}
	var result ValidationResult
	validateCapabilities(c, &result)
	if result.IsValid() {
		t.Error("expected error for invalid extension ref")
	}
	if !hasErrorCode(result, "CAPABILITY_REF_INVALID") {
		t.Errorf("expected CAPABILITY_REF_INVALID, got %+v", result.Errors)
	}
}

func TestValidateCapabilities_DuplicateStandard(t *testing.T) {
	c := validV20Contract()
	c.Capabilities = []contract.Capability{
		{Type: "health"},
		{Type: "health"},
	}
	var result ValidationResult
	validateCapabilities(c, &result)
	if result.IsValid() {
		t.Error("expected error for duplicate health capability")
	}
	if !hasErrorCode(result, "DUPLICATE_CAPABILITY") {
		t.Errorf("expected DUPLICATE_CAPABILITY, got %+v", result.Errors)
	}
}

func TestValidateInterfaceFiles_FileNotFound(t *testing.T) {
	c := validV20Contract()
	c.Interfaces[0].Ref = "missing.yaml"
	bundleFS := fstest.MapFS{}
	var result ValidationResult
	validateInterfaceFiles(c, bundleFS, &result)
	if result.IsValid() {
		t.Error("expected error when interface file not found")
	}
	if !hasErrorCode(result, "FILE_NOT_FOUND") {
		t.Errorf("expected FILE_NOT_FOUND, got %+v", result.Errors)
	}
}

func TestValidateInterfaceFiles_FileExists(t *testing.T) {
	c := validV20Contract()
	c.Interfaces[0].Ref = "interfaces/openapi.yaml"
	bundleFS := fstest.MapFS{
		"interfaces/openapi.yaml": &fstest.MapFile{Data: []byte("test")},
	}
	var result ValidationResult
	validateInterfaceFiles(c, bundleFS, &result)
	if !result.IsValid() {
		t.Errorf("expected no error when file exists, got %v", result.Errors)
	}
}

func TestValidateInterfaceFiles_NilBundleFS(t *testing.T) {
	c := validV20Contract()
	var result ValidationResult
	validateInterfaceFiles(c, nil, &result)
	if !result.IsValid() {
		t.Error("expected no error when bundleFS is nil")
	}
}

func TestValidateInterfaceFileContent_ValidYAML(t *testing.T) {
	c := validV20Contract()
	bundleFS := fstest.MapFS{
		"interfaces/openapi.yaml": &fstest.MapFile{Data: []byte("openapi: '3.0.0'\n")},
	}
	var result ValidationResult
	validateInterfaceFileContent(c, bundleFS, &result)
	if !result.IsValid() {
		t.Errorf("expected no error for valid YAML, got %v", result.Errors)
	}
}

func TestValidateInterfaceFileContent_InvalidYAML(t *testing.T) {
	c := validV20Contract()
	bundleFS := fstest.MapFS{
		"interfaces/openapi.yaml": &fstest.MapFile{Data: []byte("\t\t\tinvalid:\n\t-broken")},
	}
	var result ValidationResult
	validateInterfaceFileContent(c, bundleFS, &result)
	if result.IsValid() {
		t.Error("expected error for invalid YAML")
	}
	if !hasErrorCode(result, "INVALID_INTERFACE_SPEC") {
		t.Errorf("expected INVALID_INTERFACE_SPEC, got %+v", result.Errors)
	}
}

func TestValidateInterfaceFileContent_InvalidJSON(t *testing.T) {
	c := validV20Contract()
	c.Interfaces[0].Ref = "interfaces/openapi.json"
	bundleFS := fstest.MapFS{
		"interfaces/openapi.json": &fstest.MapFile{Data: []byte("{not valid")},
	}
	var result ValidationResult
	validateInterfaceFileContent(c, bundleFS, &result)
	if result.IsValid() {
		t.Error("expected error for invalid JSON")
	}
	if !hasErrorCode(result, "INVALID_INTERFACE_SPEC") {
		t.Errorf("expected INVALID_INTERFACE_SPEC, got %+v", result.Errors)
	}
}

func TestValidateInterfaceFileContent_ValidJSON(t *testing.T) {
	c := validV20Contract()
	c.Interfaces[0].Ref = "interfaces/openapi.json"
	bundleFS := fstest.MapFS{
		"interfaces/openapi.json": &fstest.MapFile{Data: []byte(`{"openapi":"3.0.0"}`)},
	}
	var result ValidationResult
	validateInterfaceFileContent(c, bundleFS, &result)
	if !result.IsValid() {
		t.Errorf("expected no error for valid JSON, got %v", result.Errors)
	}
}

// One missing interface spec must produce exactly one finding: the interface
// checks used to repeat the existence check owned by validateInterfaceFiles.
func TestValidateCrossField_MissingInterfaceFileReportedOnce(t *testing.T) {
	c := validV20Contract()
	c.Interfaces[0].Ref = "interfaces/missing.json"
	result := ValidateCrossField(c, fstest.MapFS{})
	if got := countErrorCode(result, "FILE_NOT_FOUND"); got != 1 {
		t.Errorf("expected 1 FILE_NOT_FOUND, got %d: %+v", got, result.Errors)
	}
}

// The de-duplication must not collapse findings about genuinely different files.
func TestValidateCrossField_TwoMissingInterfaceFilesReportedTwice(t *testing.T) {
	c := validV20Contract()
	c.Interfaces = []contract.Interface{
		{Name: "api", Type: "openapi", Ref: "interfaces/one.json"},
		{Name: "events", Type: "asyncapi", Ref: "interfaces/two.yaml"},
	}
	result := ValidateCrossField(c, fstest.MapFS{})
	if got := countErrorCode(result, "FILE_NOT_FOUND"); got != 2 {
		t.Errorf("expected 2 FILE_NOT_FOUND, got %d: %+v", got, result.Errors)
	}
}

// Same root cause as the duplicate FILE_NOT_FOUND: the spec-content check ran twice.
func TestValidateCrossField_InvalidInterfaceSpecReportedOnce(t *testing.T) {
	c := validV20Contract()
	bundleFS := fstest.MapFS{
		"interfaces/openapi.yaml": &fstest.MapFile{Data: []byte("paths: [ this is: broken")},
	}
	result := ValidateCrossField(c, bundleFS)
	if got := countErrorCode(result, "INVALID_INTERFACE_SPEC"); got != 1 {
		t.Errorf("expected 1 INVALID_INTERFACE_SPEC, got %d: %+v", got, result.Errors)
	}
}

// A grpc .proto ref has no format this layer can parse; JSON-parsing it reported
// every valid proto file as an invalid spec.
func TestValidateCrossField_ProtoRefNotParsed(t *testing.T) {
	c := validV20Contract()
	c.Interfaces[0] = contract.Interface{Name: "rpc", Type: "grpc", Ref: "interfaces/service.proto"}
	bundleFS := fstest.MapFS{
		"interfaces/service.proto": &fstest.MapFile{Data: []byte("syntax = \"proto3\";\n")},
	}
	result := ValidateCrossField(c, bundleFS)
	if !result.IsValid() {
		t.Errorf("expected valid proto ref, got %+v", result.Errors)
	}
}

// A ref pointing at a directory satisfies fs.Stat but nothing downstream can
// read it, so pack would ship a bundle whose declared file does not exist.
func TestCrossField_DirectoryRefIsNotAFile(t *testing.T) {
	// fstest.MapFS synthesises the parent directory of any file it holds.
	bundleFS := fstest.MapFS{
		"interfaces/openapi.yaml/inner.txt": &fstest.MapFile{Data: []byte("x")},
		"config/app.json/inner.txt":         &fstest.MapFile{Data: []byte("x")},
		"policy/sec.json/inner.txt":         &fstest.MapFile{Data: []byte("x")},
	}
	tests := []struct {
		name  string
		check func(*contract.Contract, fs.FS, *ValidationResult)
		setup func(*contract.Contract)
	}{
		{"interface spec", validateInterfaceFiles, func(c *contract.Contract) {}},
		{"configuration schema", validateConfigFiles, func(c *contract.Contract) {
			c.Configurations = []contract.Configuration{{Name: "app", Schema: "config/app.json"}}
		}},
		{"policy schema", validatePolicyFields, func(c *contract.Contract) {
			c.Policies = []contract.Policy{{Name: "sec", Schema: "policy/sec.json"}}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := validV20Contract()
			tt.setup(c)
			var result ValidationResult
			tt.check(c, bundleFS, &result)
			if got := countErrorCode(result, "FILE_NOT_FOUND"); got != 1 {
				t.Errorf("expected 1 FILE_NOT_FOUND for a directory ref, got %d: %+v", got, result.Errors)
			}
		})
	}
}

func TestValidateConfigFiles_FileNotFound(t *testing.T) {
	c := validV20Contract()
	c.Configurations = []contract.Configuration{{Name: "app", Schema: "config/app.json"}}
	bundleFS := fstest.MapFS{}
	var result ValidationResult
	validateConfigFiles(c, bundleFS, &result)
	if result.IsValid() {
		t.Error("expected error when config schema file not found")
	}
	if !hasErrorCode(result, "FILE_NOT_FOUND") {
		t.Errorf("expected FILE_NOT_FOUND, got %+v", result.Errors)
	}
}

func TestValidateConfigFiles_FileExists(t *testing.T) {
	c := validV20Contract()
	c.Configurations = []contract.Configuration{{Name: "app", Schema: "config/app.json"}}
	bundleFS := fstest.MapFS{
		"config/app.json": &fstest.MapFile{Data: []byte("{}")},
	}
	var result ValidationResult
	validateConfigFiles(c, bundleFS, &result)
	if !result.IsValid() {
		t.Errorf("expected no error when file exists, got %v", result.Errors)
	}
}

func TestValidateConfigSchemaContent_InvalidJSON(t *testing.T) {
	c := validV20Contract()
	c.Configurations = []contract.Configuration{{Name: "app", Schema: "config/app.json"}}
	bundleFS := fstest.MapFS{
		"config/app.json": &fstest.MapFile{Data: []byte("not json")},
	}
	var result ValidationResult
	validateConfigSchemaContent(c, bundleFS, &result)
	if result.IsValid() {
		t.Error("expected error for invalid JSON")
	}
	if !hasErrorCode(result, "INVALID_CONFIG_JSON") {
		t.Errorf("expected INVALID_CONFIG_JSON, got %+v", result.Errors)
	}
}

func TestValidateConfigSchemaContent_InvalidSchema(t *testing.T) {
	c := validV20Contract()
	c.Configurations = []contract.Configuration{{Name: "app", Schema: "config/app.json"}}
	bundleFS := fstest.MapFS{
		"config/app.json": &fstest.MapFile{Data: []byte(`{"type": 12345}`)},
	}
	var result ValidationResult
	validateConfigSchemaContent(c, bundleFS, &result)
	if result.IsValid() {
		t.Error("expected error for invalid JSON Schema")
	}
	if !hasErrorCode(result, "INVALID_CONFIG_SCHEMA") {
		t.Errorf("expected INVALID_CONFIG_SCHEMA, got %+v", result.Errors)
	}
}

func TestValidateConfigRef_InvalidOCI(t *testing.T) {
	c := validV20Contract()
	c.Configurations = []contract.Configuration{{Name: "app", Ref: "oci://bad"}}
	var result ValidationResult
	validateConfigRef(c, &result)
	if result.IsValid() {
		t.Error("expected error for invalid OCI ref")
	}
	if !hasErrorCode(result, "INVALID_CONFIG_REF") {
		t.Errorf("expected INVALID_CONFIG_REF, got %+v", result.Errors)
	}
}

func TestValidateConfigRef_ValidOCI(t *testing.T) {
	c := validV20Contract()
	c.Configurations = []contract.Configuration{{Name: "app", Ref: "oci://ghcr.io/acme/config:1.0.0"}}
	var result ValidationResult
	validateConfigRef(c, &result)
	if !result.IsValid() {
		t.Errorf("expected valid OCI ref, got errors: %v", result.Errors)
	}
}

func TestValidatePolicyFields_FileNotFound(t *testing.T) {
	c := validV20Contract()
	c.Policies = []contract.Policy{{Name: "sec", Schema: "policy/sec.json"}}
	bundleFS := fstest.MapFS{}
	var result ValidationResult
	validatePolicyFields(c, bundleFS, &result)
	if result.IsValid() {
		t.Error("expected error when policy schema file not found")
	}
	if !hasErrorCode(result, "FILE_NOT_FOUND") {
		t.Errorf("expected FILE_NOT_FOUND, got %+v", result.Errors)
	}
}

func TestValidatePolicyFields_InvalidRef(t *testing.T) {
	c := validV20Contract()
	c.Policies = []contract.Policy{{Name: "sec", Ref: "oci://bad"}}
	var result ValidationResult
	validatePolicyFields(c, nil, &result)
	if result.IsValid() {
		t.Error("expected error for invalid policy ref")
	}
	if !hasErrorCode(result, "INVALID_POLICY_REF") {
		t.Errorf("expected INVALID_POLICY_REF, got %+v", result.Errors)
	}
}

func TestValidatePolicySchemaContent_InvalidJSON(t *testing.T) {
	c := validV20Contract()
	c.Policies = []contract.Policy{{Name: "sec", Schema: "policy/sec.json"}}
	bundleFS := fstest.MapFS{
		"policy/sec.json": &fstest.MapFile{Data: []byte("not json")},
	}
	var result ValidationResult
	validatePolicySchemaContent(c, bundleFS, &result)
	if result.IsValid() {
		t.Error("expected error for invalid JSON")
	}
	if !hasErrorCode(result, "INVALID_POLICY_JSON") {
		t.Errorf("expected INVALID_POLICY_JSON, got %+v", result.Errors)
	}
}

func TestValidatePolicySchemaContent_InvalidSchema(t *testing.T) {
	c := validV20Contract()
	c.Policies = []contract.Policy{{Name: "sec", Schema: "policy/sec.json"}}
	bundleFS := fstest.MapFS{
		"policy/sec.json": &fstest.MapFile{Data: []byte(`{"type": 12345}`)},
	}
	var result ValidationResult
	validatePolicySchemaContent(c, bundleFS, &result)
	if result.IsValid() {
		t.Error("expected error for invalid JSON Schema")
	}
	if !hasErrorCode(result, "INVALID_POLICY_SCHEMA") {
		t.Errorf("expected INVALID_POLICY_SCHEMA, got %+v", result.Errors)
	}
}

func TestValidateDependencyRefs_InvalidOCI(t *testing.T) {
	c := validV20Contract()
	c.Dependencies = []contract.Dependency{{Name: "cache", Ref: "oci://bad", Compatibility: "^1.0.0"}}
	var result ValidationResult
	validateDependencyRefs(c, &result)
	if result.IsValid() {
		t.Error("expected error for invalid OCI ref")
	}
	if !hasErrorCode(result, "INVALID_OCI_REF") {
		t.Errorf("expected INVALID_OCI_REF, got %+v", result.Errors)
	}
}

func TestValidateDependencyRefs_TagNotDigestWarning(t *testing.T) {
	c := validV20Contract()
	c.Dependencies = []contract.Dependency{{Name: "cache", Ref: "oci://ghcr.io/acme/redis:1.0.0", Compatibility: "^1.0.0"}}
	var result ValidationResult
	validateDependencyRefs(c, &result)
	if !hasWarningCode(result, "TAG_NOT_DIGEST") {
		t.Errorf("expected TAG_NOT_DIGEST warning, got %+v", result.Warnings)
	}
}

func TestValidateDependencyRefs_DigestOK(t *testing.T) {
	c := validV20Contract()
	c.Dependencies = []contract.Dependency{{Name: "cache", Ref: "oci://ghcr.io/acme/redis@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", Compatibility: "^1.0.0"}}
	var result ValidationResult
	validateDependencyRefs(c, &result)
	if !result.IsValid() {
		t.Errorf("expected valid digest ref, got errors: %v", result.Errors)
	}
	if hasWarningCode(result, "TAG_NOT_DIGEST") {
		t.Error("expected no TAG_NOT_DIGEST warning for digest ref")
	}
}

func TestValidateDependencyRefs_EmptyCompatibility(t *testing.T) {
	c := validV20Contract()
	c.Dependencies = []contract.Dependency{{Name: "cache", Ref: "oci://ghcr.io/acme/redis:1.0.0", Compatibility: ""}}
	var result ValidationResult
	validateDependencyRefs(c, &result)
	if result.IsValid() {
		t.Error("expected error for empty compatibility")
	}
	if !hasErrorCode(result, "EMPTY_COMPATIBILITY") {
		t.Errorf("expected EMPTY_COMPATIBILITY, got %+v", result.Errors)
	}
}

func TestValidateDependencyRefs_InvalidCompatibility(t *testing.T) {
	c := validV20Contract()
	c.Dependencies = []contract.Dependency{{Name: "cache", Ref: "oci://ghcr.io/acme/redis:1.0.0", Compatibility: "not-a-range"}}
	var result ValidationResult
	validateDependencyRefs(c, &result)
	if result.IsValid() {
		t.Error("expected error for invalid compatibility range")
	}
	if !hasErrorCode(result, "INVALID_COMPATIBILITY") {
		t.Errorf("expected INVALID_COMPATIBILITY, got %+v", result.Errors)
	}
}

func TestValidateConfigValues_WithoutSchema(t *testing.T) {
	c := validV20Contract()
	c.Configurations = []contract.Configuration{{Name: "app", Values: map[string]any{"x": 1}}}
	var result ValidationResult
	validateConfigValues(c, nil, &result)
	if result.IsValid() {
		t.Error("expected error for values without schema")
	}
	if !hasErrorCode(result, "VALUES_WITHOUT_SCHEMA") {
		t.Errorf("expected VALUES_WITHOUT_SCHEMA, got %+v", result.Errors)
	}
}

func TestValidateConfigValues_WithSchema_Valid(t *testing.T) {
	c := validV20Contract()
	c.Configurations = []contract.Configuration{
		{Name: "app", Schema: "config/app.json", Values: map[string]any{"replicas": 3}},
	}
	bundleFS := fstest.MapFS{
		"config/app.json": &fstest.MapFile{Data: []byte(`{"type":"object","properties":{"replicas":{"type":"integer"}}}`)},
	}
	var result ValidationResult
	validateConfigValues(c, bundleFS, &result)
	if !result.IsValid() {
		t.Errorf("expected valid config values, got errors: %v", result.Errors)
	}
}

func TestValidateConfigValues_WithSchema_Invalid(t *testing.T) {
	c := validV20Contract()
	c.Configurations = []contract.Configuration{
		{Name: "app", Schema: "config/app.json", Values: map[string]any{"replicas": "three"}},
	}
	bundleFS := fstest.MapFS{
		"config/app.json": &fstest.MapFile{Data: []byte(`{"type":"object","properties":{"replicas":{"type":"integer"}}}`)},
	}
	var result ValidationResult
	validateConfigValues(c, bundleFS, &result)
	if result.IsValid() {
		t.Error("expected error for config values that don't match schema")
	}
	if !hasErrorCode(result, "CONFIG_VALUES_VALIDATION_FAILED") {
		t.Errorf("expected CONFIG_VALUES_VALIDATION_FAILED, got %+v", result.Errors)
	}
}

func TestValidateStatePersistenceInvariants_StatelessPersistent(t *testing.T) {
	c := validV20Contract()
	c.State = &contract.State{
		Type:            contract.StateStateless,
		Persistence:     contract.Persistence{Scope: "local", Durability: contract.DurabilityPersistent},
		DataCriticality: "low",
	}
	var result ValidationResult
	validateStatePersistenceInvariants(c, &result)
	if result.IsValid() {
		t.Error("expected error for stateless with persistent durability")
	}
	if !hasErrorCode(result, "STATELESS_PERSISTENT_CONFLICT") {
		t.Errorf("expected STATELESS_PERSISTENT_CONFLICT, got %+v", result.Errors)
	}
}

func TestValidateStatePersistenceInvariants_StatefulPersistent(t *testing.T) {
	c := validV20Contract()
	c.State = &contract.State{
		Type:            contract.StateStateful,
		Persistence:     contract.Persistence{Scope: "shared", Durability: contract.DurabilityPersistent},
		DataCriticality: "high",
	}
	var result ValidationResult
	validateStatePersistenceInvariants(c, &result)
	if !result.IsValid() {
		t.Errorf("expected valid stateful+persistent, got errors: %v", result.Errors)
	}
}

func TestValidateReadiness_InvalidExpires(t *testing.T) {
	c := validV20Contract()
	c.Readiness = &contract.Readiness{
		Expires: "2026-1-1",
		Claims:  []contract.ReadinessClaim{{ID: "a", Type: "url", Status: "done", Evidence: "x", Weight: 10}},
	}
	var result ValidationResult
	validateReadiness(c, &result)
	if result.IsValid() {
		t.Error("expected error for non-canonical date")
	}
	if !hasErrorCode(result, "INVALID_READINESS_EXPIRES") {
		t.Errorf("expected INVALID_READINESS_EXPIRES, got %+v", result.Errors)
	}
}

func TestValidateReadiness_ValidExpires(t *testing.T) {
	c := validV20Contract()
	c.Readiness = &contract.Readiness{
		Expires: "2026-12-31",
		Claims:  []contract.ReadinessClaim{{ID: "a", Type: "url", Status: "done", Evidence: "x", Weight: 10}},
	}
	var result ValidationResult
	validateReadiness(c, &result)
	if !result.IsValid() {
		t.Errorf("expected valid readiness, got errors: %v", result.Errors)
	}
}

func TestValidateReadiness_DuplicateClaimID(t *testing.T) {
	c := validV20Contract()
	c.Readiness = &contract.Readiness{
		Expires: "2026-12-31",
		Claims: []contract.ReadinessClaim{
			{ID: "a", Type: "url", Status: "done", Evidence: "x", Weight: 10},
			{ID: "a", Type: "ticket", Status: "done", Evidence: "y", Weight: 10},
		},
	}
	var result ValidationResult
	validateReadiness(c, &result)
	if result.IsValid() {
		t.Error("expected error for duplicate claim ID")
	}
	if !hasErrorCode(result, "DUPLICATE_READINESS_ID") {
		t.Errorf("expected DUPLICATE_READINESS_ID, got %+v", result.Errors)
	}
}

func TestValidateReadiness_EmptyEvidence(t *testing.T) {
	c := validV20Contract()
	c.Readiness = &contract.Readiness{
		Expires: "2026-12-31",
		Claims:  []contract.ReadinessClaim{{ID: "a", Type: "url", Status: "done", Evidence: "  ", Weight: 10}},
	}
	var result ValidationResult
	validateReadiness(c, &result)
	if result.IsValid() {
		t.Error("expected error for blank evidence")
	}
	if !hasErrorCode(result, "EMPTY_READINESS_EVIDENCE") {
		t.Errorf("expected EMPTY_READINESS_EVIDENCE, got %+v", result.Errors)
	}
}

func TestValidateReadiness_BlankDescription(t *testing.T) {
	c := validV20Contract()
	c.Readiness = &contract.Readiness{
		Expires: "2026-12-31",
		Claims:  []contract.ReadinessClaim{{ID: "a", Type: "url", Status: "done", Evidence: "e", Weight: 10, Description: "   "}},
	}
	var result ValidationResult
	validateReadiness(c, &result)
	if result.IsValid() {
		t.Error("expected error for blank description")
	}
	if !hasErrorCode(result, "EMPTY_READINESS_DESCRIPTION") {
		t.Errorf("expected EMPTY_READINESS_DESCRIPTION, got %+v", result.Errors)
	}
}

func TestValidateReadiness_InvalidRevisionDate(t *testing.T) {
	c := validV20Contract()
	c.Readiness = &contract.Readiness{
		Expires: "2026-12-31",
		History: []contract.ReadinessRevision{{Date: "2026-1-1", Version: "1.0.0", Author: "ed", Description: "init"}},
		Claims:  []contract.ReadinessClaim{{ID: "a", Type: "url", Status: "done", Evidence: "e", Weight: 10}},
	}
	var result ValidationResult
	validateReadiness(c, &result)
	if result.IsValid() {
		t.Error("expected error for non-canonical revision date")
	}
	if !hasErrorCode(result, "INVALID_READINESS_REVISION") {
		t.Errorf("expected INVALID_READINESS_REVISION, got %+v", result.Errors)
	}
}

func TestValidateReadiness_BlankRevisionFields(t *testing.T) {
	c := validV20Contract()
	c.Readiness = &contract.Readiness{
		Expires: "2026-12-31",
		History: []contract.ReadinessRevision{{Date: "2026-06-21", Version: "", Author: "ed", Description: "init"}},
		Claims:  []contract.ReadinessClaim{{ID: "a", Type: "url", Status: "done", Evidence: "e", Weight: 10}},
	}
	var result ValidationResult
	validateReadiness(c, &result)
	if result.IsValid() {
		t.Error("expected error for blank revision version")
	}
	if !hasErrorCode(result, "INVALID_READINESS_REVISION") {
		t.Errorf("expected INVALID_READINESS_REVISION, got %+v", result.Errors)
	}
}

func hasErrorCode(r ValidationResult, code string) bool {
	for _, e := range r.Errors {
		if e.Code == code {
			return true
		}
	}
	return false
}

func countErrorCode(r ValidationResult, code string) int {
	n := 0
	for _, e := range r.Errors {
		if e.Code == code {
			n++
		}
	}
	return n
}

func hasWarningCode(r ValidationResult, code string) bool {
	for _, w := range r.Warnings {
		if w.Code == code {
			return true
		}
	}
	return false
}

func TestValidateInterfaceFiles_EmptyRef(t *testing.T) {
	c := validV20Contract()
	c.Interfaces[0].Ref = ""
	bundleFS := fstest.MapFS{}
	var result ValidationResult
	validateInterfaceFiles(c, bundleFS, &result)
	if !result.IsValid() {
		t.Errorf("expected no error for empty ref, got %v", result.Errors)
	}
}

func TestValidateConfigFiles_EmptySchema(t *testing.T) {
	c := validV20Contract()
	c.Configurations = []contract.Configuration{{Name: "app", Schema: ""}}
	bundleFS := fstest.MapFS{}
	var result ValidationResult
	validateConfigFiles(c, bundleFS, &result)
	if !result.IsValid() {
		t.Errorf("expected no error for empty schema, got %v", result.Errors)
	}
}

// A ref configuration's values are left to the configuration-refs stage,
// which checks them against the resolved schema (TestConfigRefStage).
func TestValidateConfigValues_WithRef_LeftToConfigRefStage(t *testing.T) {
	c := validV20Contract()
	c.Configurations = []contract.Configuration{
		{Name: "app", Ref: "oci://ghcr.io/acme/config:1.0.0", Values: map[string]any{"x": 1}},
	}
	var result ValidationResult
	validateConfigValues(c, fstest.MapFS{}, &result)
	if len(result.Errors)+len(result.Warnings) != 0 {
		t.Errorf("expected no cross-field finding, got %+v", result)
	}
}

func TestValidateConfigValues_FileReadError_Silent(t *testing.T) {
	c := validV20Contract()
	c.Configurations = []contract.Configuration{
		{Name: "app", Schema: "missing.json", Values: map[string]any{"x": 1}},
	}
	bundleFS := fstest.MapFS{}
	var result ValidationResult
	validateConfigValues(c, bundleFS, &result)
	if !result.IsValid() {
		t.Errorf("expected file-not-found to be skipped (caught elsewhere), got errors: %v", result.Errors)
	}
}

func TestValidateConfigValues_InvalidSchema_Silent(t *testing.T) {
	c := validV20Contract()
	c.Configurations = []contract.Configuration{
		{Name: "app", Schema: "config/app.json", Values: map[string]any{"x": 1}},
	}
	bundleFS := fstest.MapFS{
		"config/app.json": &fstest.MapFile{Data: []byte(`{"type": 12345}`)},
	}
	var result ValidationResult
	validateConfigValues(c, bundleFS, &result)
	if !result.IsValid() {
		t.Errorf("expected invalid schema to be skipped (caught elsewhere), got errors: %v", result.Errors)
	}
}

func TestValidateInterfaceFileContent_NonYAMLSkipped(t *testing.T) {
	c := validV20Contract()
	c.Interfaces[0].Ref = "interfaces/spec.proto"
	bundleFS := fstest.MapFS{
		"interfaces/spec.proto": &fstest.MapFile{Data: []byte("syntax = \"proto3\";")},
	}
	var result ValidationResult
	validateInterfaceFileContent(c, bundleFS, &result)
	if !result.IsValid() {
		t.Errorf("expected non-YAML to be skipped, got errors: %v", result.Errors)
	}
}

func TestValidateInterfaceFileContent_FileReadError_Silent(t *testing.T) {
	c := validV20Contract()
	bundleFS := fstest.MapFS{}
	var result ValidationResult
	validateInterfaceFileContent(c, bundleFS, &result)
	if !result.IsValid() {
		t.Errorf("expected file-not-found to be skipped (caught elsewhere), got errors: %v", result.Errors)
	}
}

func TestValidateReadiness_AllRevisionFields(t *testing.T) {
	c := validV20Contract()
	c.Readiness = &contract.Readiness{
		Expires: "2026-12-31",
		History: []contract.ReadinessRevision{
			{Date: "2026-06-21", Version: "1.0.0", Author: "ed", Description: "init"},
			{Date: "2026-6-21", Version: "", Author: "", Description: ""},
		},
		Claims: []contract.ReadinessClaim{{ID: "a", Type: "url", Status: "done", Evidence: "e", Weight: 10}},
	}
	var result ValidationResult
	validateReadiness(c, &result)
	if result.IsValid() {
		t.Error("expected errors for bad revision fields")
	}
	if !hasErrorCode(result, "INVALID_READINESS_REVISION") {
		t.Errorf("expected INVALID_READINESS_REVISION, got %+v", result.Errors)
	}
}

func TestCompileConfigSchema_InvalidJSON(t *testing.T) {
	_, err := compileConfigSchema([]byte("not json"))
	if err == nil {
		t.Error("expected error for invalid JSON")
	}
}

// TestCompileConfigSchema_Cache: the same bytes compile once, a compile
// error is never kept, and the cache drops everything at its bound.
func TestCompileConfigSchema_Cache(t *testing.T) {
	a, err := compileConfigSchema([]byte(`{"type":"object"}`))
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := compileConfigSchema([]byte(`{"type":"object"}`)); a != b {
		t.Error("the same schema compiled twice")
	}
	if _, err := compileConfigSchema([]byte(`{"type":7}`)); err == nil {
		t.Error("an invalid schema compiled")
	}
	for i := range schemaCacheSize + 1 {
		if _, err := compileConfigSchema(fmt.Appendf(nil, `{"maxLength":%d}`, i)); err != nil {
			t.Fatal(err)
		}
	}
	contentSchemaCache.Lock()
	n := len(contentSchemaCache.m)
	contentSchemaCache.Unlock()
	if n > schemaCacheSize {
		t.Errorf("the cache holds %d schemas, want at most %d", n, schemaCacheSize)
	}
}

func TestValidateJSONSchemaFile_NoBundleFS(t *testing.T) {
	var result ValidationResult
	validateJSONSchemaFile(nil, "schema.json", "field", "CODE_JSON", "CODE_SCHEMA", &result)
	if !result.IsValid() {
		t.Errorf("expected no error when bundleFS is nil, got %v", result.Errors)
	}
}

func TestValidateJSONSchemaFile_EmptyPath(t *testing.T) {
	bundleFS := fstest.MapFS{}
	var result ValidationResult
	validateJSONSchemaFile(bundleFS, "", "field", "CODE_JSON", "CODE_SCHEMA", &result)
	if !result.IsValid() {
		t.Errorf("expected no error for empty path, got %v", result.Errors)
	}
}

func TestValidateJSONSchemaFile_FileNotFound_Silent(t *testing.T) {
	bundleFS := fstest.MapFS{}
	var result ValidationResult
	validateJSONSchemaFile(bundleFS, "missing.json", "field", "CODE_JSON", "CODE_SCHEMA", &result)
	if !result.IsValid() {
		t.Errorf("expected file-not-found to be skipped (caught elsewhere), got %v", result.Errors)
	}
}

// Every way of failing to produce an enforceable schema must be an error, not a
// nil the caller can mistake for "no policy declared".
func TestResolveLocalPolicySchema_UnusableSchemaIsAnError(t *testing.T) {
	cases := []struct {
		name       string
		bundleFS   fs.FS
		schemaPath string
	}{
		{"no schema path at all", fstest.MapFS{}, ""},
		{"file not found", fstest.MapFS{}, "missing.json"},
		{"invalid json", fstest.MapFS{"policy/sec.json": &fstest.MapFile{Data: []byte("not json")}}, "policy/sec.json"},
		{"invalid schema", fstest.MapFS{"policy/sec.json": &fstest.MapFile{Data: []byte(`{"type": 12345}`)}}, "policy/sec.json"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rp, err := resolveLocalPolicySchema(tc.bundleFS, tc.schemaPath, "origin", 0)
			if err == nil {
				t.Fatal("expected an error")
			}
			if rp != nil {
				t.Error("expected no resolved policy alongside the error")
			}
		})
	}
}

func TestCompilePolicySchema_InvalidJSON(t *testing.T) {
	_, err := compilePolicySchema([]byte("not json"), "mem:///test.json")
	if err == nil {
		t.Error("expected error for invalid JSON")
	}
}

func TestCompilePolicySchema_AddResourceError(t *testing.T) {
	_, err := compilePolicySchema([]byte(`{"type": 12345}`), "mem:///test.json")
	if err == nil {
		t.Error("expected error for invalid schema")
	}
}

func TestValidateConfigValues_NoValues(t *testing.T) {
	c := validV20Contract()
	c.Configurations = []contract.Configuration{{Name: "app", Schema: "config/app.json"}}
	bundleFS := fstest.MapFS{
		"config/app.json": &fstest.MapFile{Data: []byte(`{"type":"object"}`)},
	}
	var result ValidationResult
	validateConfigValues(c, bundleFS, &result)
	if !result.IsValid() {
		t.Errorf("expected no error for config without values, got %v", result.Errors)
	}
}

func TestValidateConfigSchemaContent_EmptySchema(t *testing.T) {
	c := validV20Contract()
	c.Configurations = []contract.Configuration{{Name: "app", Schema: ""}}
	bundleFS := fstest.MapFS{}
	var result ValidationResult
	validateConfigSchemaContent(c, bundleFS, &result)
	if !result.IsValid() {
		t.Errorf("expected no error for empty schema, got %v", result.Errors)
	}
}

func TestValidateInterfaceFileContent_EmptyRef(t *testing.T) {
	c := validV20Contract()
	c.Interfaces[0].Ref = ""
	bundleFS := fstest.MapFS{}
	var result ValidationResult
	validateInterfaceFileContent(c, bundleFS, &result)
	if !result.IsValid() {
		t.Errorf("expected no error for empty ref, got %v", result.Errors)
	}
}

func TestValidateSingleConfigValues_NilBundleFS(t *testing.T) {
	cfg := contract.Configuration{
		Name:   "app",
		Schema: "config/app.json",
		Values: map[string]any{"x": 1},
	}
	var result ValidationResult
	validateSingleConfigValues(cfg, "configurations[0].values", nil, &result)
	if !result.IsValid() {
		t.Errorf("expected no error when bundleFS is nil, got %v", result.Errors)
	}
}

func TestValidatePublish(t *testing.T) {
	codes := func(p *contract.Publish) []string {
		c := validV20Contract()
		c.PactoVersion, c.Publish = "2.1", p
		var r ValidationResult
		validatePublish(c, &r)
		var out []string
		for _, e := range r.Errors {
			out = append(out, e.Code)
		}
		return out
	}
	if got := codes(nil); got != nil {
		t.Fatalf("no publish: %v", got)
	}
	ok := &contract.Publish{Bundle: "oci://r/b", Deploy: "m", Artifacts: []contract.PublishArtifact{
		{Name: "api", Type: "image", Build: contract.PublishBuild{Command: []string{"x"}}, SBOM: "sbom.spdx.json"},
		{Name: "web", Type: "image", Build: contract.PublishBuild{Dockerfile: &contract.DockerfileBuild{Context: "."}}},
		{Name: "m", Type: "manifests", Build: contract.PublishBuild{Command: []string{"x"}}},
	}}
	if got := codes(ok); got != nil {
		t.Fatalf("valid publish: %v", got)
	}
	ok.Artifacts[1].SBOM = "sbom/web.spdx.json"
	if got := codes(ok); len(got) != 1 || got[0] != "PUBLISH_SBOM_DOCKERFILE" {
		t.Fatalf("an SBOM on a dockerfile build: %v", got)
	}
	bad := &contract.Publish{Bundle: "oci://r/b", Deploy: "missing", Artifacts: []contract.PublishArtifact{
		{Name: "c", Type: "chart", Build: contract.PublishBuild{Dockerfile: &contract.DockerfileBuild{Context: "."}}, SBOM: "sbom.spdx.json"},
		{Name: "c", Type: "manifests", Build: contract.PublishBuild{Command: []string{"x"}}},
	}}
	want := []string{"PUBLISH_SBOM_NOT_IMAGE", "PUBLISH_DOCKERFILE_NOT_IMAGE", "DUPLICATE_PUBLISH_ARTIFACT", "PUBLISH_DEPLOY_NOT_MANIFESTS"}
	got := codes(bad)
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

// TestDeployMayNameAChart: the deploy artifact is a manifests or a chart
// artifact; an image is still refused under the same code.
func TestDeployMayNameAChart(t *testing.T) {
	c := validV20Contract()
	c.PactoVersion = "2.5"
	c.Publish = &contract.Publish{Bundle: "oci://r/b", Deploy: "chart", Artifacts: []contract.PublishArtifact{
		{Name: "chart", Type: "chart", Build: contract.PublishBuild{Command: []string{"x"}}},
		{Name: "api", Type: "image", Build: contract.PublishBuild{Command: []string{"x"}}},
	}}
	var r ValidationResult
	validatePublish(c, &r)
	if len(r.Errors) != 0 {
		t.Fatalf("a chart is a deploy artifact: %v", r.Errors)
	}
	c.Publish.Deploy = "api"
	validatePublish(c, &r)
	if len(r.Errors) != 1 || r.Errors[0].Code != "PUBLISH_DEPLOY_NOT_MANIFESTS" || r.Errors[0].Message != `deploy "api" must name a manifests or chart artifact` {
		t.Fatalf("an image is no deploy artifact: %v", r.Errors)
	}
}

func TestValidateMCPInterfaces(t *testing.T) {
	codes := func(c *contract.Contract, fsys fs.FS) []string {
		var r ValidationResult
		validateMCPInterfaces(c, fsys, &r)
		var out []string
		for _, e := range r.Errors {
			out = append(out, e.Path+" "+e.Code)
		}
		return out
	}
	c := validV20Contract()
	c.PactoVersion = "2.1"
	c.Interfaces = []contract.Interface{
		{Name: "api", Type: "openapi", Ref: "openapi.yaml"},
		{Name: "tools", Type: "mcp", Ref: "tools.json"},
		{Name: "gone", Type: "mcp", Ref: "missing.json"},
	}
	good := fstest.MapFS{"tools.json": {Data: []byte(`{"tools":[{"name":"refund"}]}`)}}
	if got := codes(c, good); got != nil {
		t.Fatalf("valid tools: %v", got)
	}
	if got := codes(c, nil); got != nil {
		t.Fatalf("no bundle: %v", got)
	}
	got := codes(c, fstest.MapFS{"tools.json": {Data: []byte(`{"tools":[]}`)}})
	if len(got) != 1 || got[0] != "interfaces[1].ref INVALID_MCP_TOOLS" {
		t.Fatalf("got %v", got)
	}
}

func TestValidateChecks(t *testing.T) {
	codes := func(c *contract.Contract, fsys fs.FS) []string {
		var r ValidationResult
		validateChecks(c, fsys, &r)
		var out []string
		for _, e := range r.Errors {
			out = append(out, e.Path+" "+e.Code)
		}
		return out
	}
	c := validV20Contract()
	c.PactoVersion = "2.1"
	c.Checks = []contract.Check{{Name: "evals", File: "evals.yaml"}, {Name: "smoke", File: "smoke.sh"}}
	good := fstest.MapFS{"evals.yaml": {Data: []byte("cases: []")}, "smoke.sh": {Data: []byte("true")}}
	if got := codes(c, good); got != nil {
		t.Fatalf("valid checks: %v", got)
	}
	c.Checks = append(c.Checks, contract.Check{Name: "evals", File: "gone.yaml"})
	if got := codes(c, nil); len(got) != 1 || got[0] != "checks[2].name DUPLICATE_CHECK_NAME" {
		t.Fatalf("no bundle, duplicate name: %v", got)
	}
	got := codes(c, good)
	if len(got) != 2 || got[1] != "checks[2].file FILE_NOT_FOUND" {
		t.Fatalf("got %v", got)
	}
}

func TestValidateDependencyForm(t *testing.T) {
	cases := map[string]struct {
		dep  contract.Dependency
		want string // "" = valid
	}{
		"ref and range":          {contract.Dependency{Name: "a", Ref: "oci://r/a:1.0.0", Compatibility: "^1.0.0"}, ""},
		"external with ref":      {contract.Dependency{Name: "a", Ref: "oci://r/a:1.0.0", Compatibility: "^1.0.0", External: true}, ""},
		"external no ref":        {contract.Dependency{Name: "model", External: true, Version: "2025-01"}, ""},
		"no ref, not external":   {contract.Dependency{Name: "a", Version: "1"}, "dependencies[0].ref DEPENDENCY_REF_REQUIRED"},
		"external, no version":   {contract.Dependency{Name: "a", External: true}, "dependencies[0].version EXTERNAL_VERSION_REQUIRED"},
		"range without ref":      {contract.Dependency{Name: "a", External: true, Version: "v", Compatibility: "^1"}, "dependencies[0].compatibility COMPATIBILITY_WITHOUT_REF"},
		"version beside the ref": {contract.Dependency{Name: "a", Ref: "oci://r/a:1.0.0", Compatibility: "^1.0.0", Version: "1"}, "dependencies[0].version VERSION_WITH_REF"},
		"ref, no range":          {contract.Dependency{Name: "a", Ref: "oci://r/a:1.0.0"}, "dependencies[0].compatibility EMPTY_COMPATIBILITY"},
	}
	for name, tc := range cases {
		c := validV20Contract()
		c.Dependencies = []contract.Dependency{tc.dep}
		var r ValidationResult
		validateDependencyRefs(c, &r)
		got := ""
		if len(r.Errors) > 0 {
			got = r.Errors[0].Path + " " + r.Errors[0].Code
			if !strings.Contains(r.Errors[0].Message, `"a"`) {
				t.Errorf("%s: the message does not name the dependency: %s", name, r.Errors[0].Message)
			}
		}
		if len(r.Errors) > 1 || got != tc.want {
			t.Errorf("%s: got %v, want %q", name, r.Errors, tc.want)
		}
	}
}

func TestValidateEnvironmentFiles(t *testing.T) {
	c := validV20Contract()
	c.Environments = []contract.Environment{{Name: "staging", File: "s.yaml"}, {Name: "staging", File: "../p.yaml"}}
	var result ValidationResult
	validateEnvironmentFiles(c, fstest.MapFS{"s.yaml": {}}, &result)
	if len(result.Errors) != 2 || result.Errors[0].Code != "DUPLICATE_ENVIRONMENT_NAME" || result.Errors[1].Code != "FILE_NOT_FOUND" ||
		result.Errors[1].Path != "environments[1].file" {
		t.Fatalf("got %+v", result.Errors)
	}
	result = ValidationResult{}
	validateEnvironmentFiles(c, nil, &result)
	if len(result.Errors) != 2 || result.Errors[1].Message != `environment file "../p.yaml" is not a path in the bundle: write it from the bundle root with no leading / or ./ and no .., such as environments/staging.yaml` {
		t.Fatalf("without a bundle the duplicate and the path are reported: %+v", result.Errors)
	}
	c.Environments = []contract.Environment{{Name: "a", File: "/etc/hosts"}, {Name: "b", File: "./a.yaml"}, {Name: "c", File: "a.yaml"}, {Name: "d", File: "d.yaml"}}
	result = ValidationResult{}
	validateEnvironmentFiles(c, fstest.MapFS{"a.yaml": {}}, &result)
	if len(result.Errors) != 3 || result.Errors[2].Message != `environment file "d.yaml" not found in bundle` || !strings.Contains(result.Errors[0].Message, "not a path in the bundle") || !strings.Contains(result.Errors[1].Message, "not a path in the bundle") {
		t.Fatalf("got %+v", result.Errors)
	}
}

// TestCrossFieldSkipsFilelessEnvironment: an environment with no file gets
// no path or existence check.
func TestCrossFieldSkipsFilelessEnvironment(t *testing.T) {
	c := validV20Contract()
	c.Environments = []contract.Environment{{Name: "pr-412"}}
	var result ValidationResult
	validateEnvironmentFiles(c, fstest.MapFS{}, &result)
	if len(result.Errors) != 0 {
		t.Fatalf("got %+v", result.Errors)
	}
}

func TestEnvironmentLifetimeChecks(t *testing.T) {
	for _, tc := range []struct {
		name, lifetime, expires, code string
	}{
		{"temporary with expires", "temporary", "2026-11-20T00:00:00Z", ""},
		{"temporary without expires", "temporary", "", ""},
		{"persistent", "persistent", "", ""},
		{"persistent with expires", "persistent", "2026-11-20T00:00:00Z", "ENVIRONMENT_EXPIRES_NOT_TEMPORARY"},
		{"no lifetime with expires", "", "2026-11-20T00:00:00Z", "ENVIRONMENT_EXPIRES_NOT_TEMPORARY"},
		{"malformed expires", "temporary", "2026-11-20", "INVALID_ENVIRONMENT_EXPIRES"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := validV20Contract()
			c.Environments = []contract.Environment{{Name: "ok", File: "a.yaml"}, {Name: "x", File: "a.yaml", Lifetime: tc.lifetime, Expires: tc.expires}}
			var result ValidationResult
			validateEnvironmentFiles(c, fstest.MapFS{"a.yaml": {}}, &result)
			if tc.code == "" {
				if len(result.Errors) != 0 {
					t.Fatalf("got %+v", result.Errors)
				}
				return
			}
			if len(result.Errors) != 1 || result.Errors[0].Code != tc.code || result.Errors[0].Path != "environments[1].expires" {
				t.Fatalf("got %+v", result.Errors)
			}
		})
	}
}

func TestDependencyNameRequiredWithoutRef(t *testing.T) {
	c := validV20Contract()
	c.Dependencies = []contract.Dependency{{External: true, Version: "2025-01"}}
	var result ValidationResult
	validateDependencyRefs(c, &result)
	if !hasErrorCode(result, "DEPENDENCY_NAME_REQUIRED") || len(result.Errors) != 1 || result.Errors[0].Path != "dependencies[0].name" {
		t.Errorf("want one DEPENDENCY_NAME_REQUIRED on dependencies[0].name, got %+v", result.Errors)
	}
}

func TestCompatibilityUnknownValid(t *testing.T) {
	c := validV20Contract()
	c.Dependencies = []contract.Dependency{{Name: "cache", Ref: "oci://ghcr.io/acme/redis@sha256:" + strings.Repeat("a", 64), Compatibility: contract.CompatibilityUnknown}}
	var result ValidationResult
	validateDependencyRefs(c, &result)
	if !result.IsValid() {
		t.Errorf("compatibility: unknown with a ref is valid, got %+v", result.Errors)
	}
}

func TestCompatibilityUnknownWithoutRefRejected(t *testing.T) {
	c := validV20Contract()
	c.Dependencies = []contract.Dependency{{Name: "cache", External: true, Version: "7", Compatibility: contract.CompatibilityUnknown}}
	var result ValidationResult
	validateDependencyRefs(c, &result)
	if !hasErrorCode(result, "COMPATIBILITY_WITHOUT_REF") {
		t.Errorf("expected COMPATIBILITY_WITHOUT_REF, got %+v", result.Errors)
	}
}

func breakCodes(c *contract.Contract) []string {
	var r ValidationResult
	validateBreaks(c, &r)
	var out []string
	for _, e := range r.Errors {
		out = append(out, e.Path+" "+e.Code)
	}
	return out
}

func TestBreaksDuplicateConsumer(t *testing.T) {
	c := validV20Contract()
	c.Breaks = []contract.Break{{Consumers: []string{"reports", "billing"}, Reason: "x"}, {Consumers: []string{"audit", "reports"}, Reason: "y"}}
	if got, want := breakCodes(c), []string{"breaks[1].consumers[1] DUPLICATE_BREAK_CONSUMER"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestBreaksNamesSelf(t *testing.T) {
	c := validV20Contract()
	c.Breaks = []contract.Break{{Consumers: []string{"reports", c.Service.Name}, Reason: "x"}}
	if got, want := breakCodes(c), []string{"breaks[0].consumers[1] BREAK_NAMES_SELF"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestBreaksInvalidExpires(t *testing.T) {
	c := validV20Contract()
	c.Breaks = []contract.Break{{Consumers: []string{"reports"}, Reason: "x", Expires: "2026-2-30"}}
	if got, want := breakCodes(c), []string{"breaks[0].expires INVALID_BREAK_EXPIRES"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestBreaksValid(t *testing.T) {
	c := validV20Contract()
	c.Breaks = []contract.Break{{Consumers: []string{"reports"}, Reason: "x", Expires: "2026-12-14"}, {Consumers: []string{"billing"}, Reason: "y"}}
	if got := breakCodes(c); len(got) != 0 {
		t.Fatalf("got %v, want none", got)
	}
	// ValidateCrossField runs it.
	c.Breaks[1].Consumers = []string{"reports"}
	if r := ValidateCrossField(c, nil); !hasErrorCode(r, "DUPLICATE_BREAK_CONSUMER") {
		t.Fatalf("ValidateCrossField: %+v", r.Errors)
	}
}

// identityErrors is what validateDependencyRefs reports for dep as
// "path code" lines.
func identityErrors(dep contract.Dependency) []string {
	c := validV20Contract()
	c.Dependencies = []contract.Dependency{dep}
	var r ValidationResult
	validateDependencyRefs(c, &r)
	var got []string
	for _, e := range r.Errors {
		got = append(got, e.Path+" "+e.Code)
	}
	return got
}

func TestIdentityWithoutExternal(t *testing.T) {
	got := identityErrors(contract.Dependency{Name: "pay", Identity: "stripe", Version: "v1"})
	if !slices.Equal(got, []string{"dependencies[0].identity IDENTITY_WITHOUT_EXTERNAL"}) {
		t.Fatalf("got %v", got)
	}
}

func TestIdentityWithRef(t *testing.T) {
	got := identityErrors(contract.Dependency{Name: "pay", External: true, Identity: "stripe", Ref: "oci://r/pay:1.0.0", Compatibility: "^1.0.0"})
	if !slices.Equal(got, []string{"dependencies[0].identity IDENTITY_WITHOUT_EXTERNAL"}) {
		t.Fatalf("got %v", got)
	}
}

func TestIdentityInvalid(t *testing.T) {
	for _, id := range []string{"a..b", "host/a/b", "Stripe", "a//b"} {
		got := identityErrors(contract.Dependency{Name: "pay", External: true, Version: "v1", Identity: id})
		if !slices.Equal(got, []string{"dependencies[0].identity INVALID_EXTERNAL_IDENTITY"}) {
			t.Errorf("%q: got %v", id, got)
		}
	}
}

func TestIdentityReserved(t *testing.T) {
	c := validV20Contract()
	c.Dependencies = []contract.Dependency{{Name: "pay", External: true, Version: "v1", Identity: "other-egress"}}
	var r ValidationResult
	validateDependencyRefs(c, &r)
	if len(r.Errors) != 1 || r.Errors[0].Code != "INVALID_EXTERNAL_IDENTITY" || !strings.Contains(r.Errors[0].Message, "reserved") {
		t.Fatalf("got %+v", r.Errors)
	}
}

func TestIdentityValid(t *testing.T) {
	for _, id := range []string{"stripe", "host/corp-legacy.example", "aws/rds/123456789012/eu-west-1/orders-db"} {
		if got := identityErrors(contract.Dependency{Name: "pay", External: true, Version: "v1", Identity: id}); len(got) != 0 {
			t.Errorf("%q: got %v", id, got)
		}
	}
	// The 2.5 schema takes it on an external dependency.
	data := map[string]any{"pactoVersion": "2.5", "service": map[string]any{"name": "svc", "version": "1.0.0"},
		"dependencies": []any{map[string]any{"name": "pay", "external": true, "version": "v1", "identity": "aws/rds/123456789012/eu-west-1/orders-db"}}}
	if r := ValidateStructural(data); !r.IsValid() {
		t.Fatalf("2.5 identity: %v", r.Errors)
	}
	data["dependencies"].([]any)[0].(map[string]any)["identity"] = "Stripe"
	if r := ValidateStructural(data); r.IsValid() {
		t.Fatal("the 2.5 schema took an upper-case identity")
	}
}

// TestWorkloadIdentity: a spiffe:// identity (pactoVersion 2.6) is the
// provider workload's on a dependency with a ref; without a ref, on an
// external one or malformed it is refused, and a 2.5 contract is told it
// needs 2.6.
func TestWorkloadIdentity(t *testing.T) {
	ok := contract.Dependency{Name: "ledger", Ref: "oci://r/ledger:1.0.0", Compatibility: "^1.0.0", Identity: "spiffe://acme.io/ns/payments/sa/ledger"}
	if got := identityErrors(ok); len(got) != 0 {
		t.Fatalf("valid: got %v", got)
	}
	for _, d := range []contract.Dependency{
		{Name: "ledger", Identity: "spiffe://acme.io/ns/payments/sa/ledger"},
		{Name: "pay", External: true, Version: "v1", Identity: "spiffe://acme.io/sa/pay"},
		{Name: "ledger", Ref: "oci://r/ledger:1.0.0", Compatibility: "^1.0.0", Identity: "spiffe://acme.io"},
		{Name: "ledger", Ref: "oci://r/ledger:1.0.0", Compatibility: "^1.0.0", Identity: "spiffe://Acme.io/sa/x"},
		{Name: "ledger", Ref: "oci://r/ledger:1.0.0", Compatibility: "^1.0.0", Identity: "spiffe://acme.io:8443/sa/x"},
	} {
		if got := identityErrors(d); !slices.Equal(got, []string{"dependencies[0].identity INVALID_WORKLOAD_IDENTITY"}) {
			t.Errorf("%+v: got %v", d, got)
		}
	}
	dep := map[string]any{"name": "ledger", "ref": "oci://r/ledger:1.0.0", "compatibility": "^1.0.0", "identity": "spiffe://acme.io/ns/payments/sa/ledger"}
	data := map[string]any{"pactoVersion": "2.6", "service": map[string]any{"name": "svc", "version": "1.0.0"}, "dependencies": []any{dep}}
	if r := ValidateStructural(data); !r.IsValid() {
		t.Fatalf("2.6 spiffe identity: %v", r.Errors)
	}
	data["pactoVersion"] = "2.5"
	if r := ValidateStructural(data); len(r.Errors) != 1 || r.Errors[0].Code != "NEEDS_PACTO_2_6" || r.Errors[0].Path != "dependencies.0.identity" {
		t.Fatalf("2.5 spiffe identity: %v", r.Errors)
	}
}

// TestBuildDeprecatedWarning: a declared build in a 2.5 contract warns that
// pacto ci --publish detects it; an artifact without one and a 2.4 contract
// get no warning, and a warning is never an error, as a finding either.
func TestBuildDeprecatedWarning(t *testing.T) {
	c := validV20Contract()
	c.PactoVersion = "2.5"
	c.Publish = &contract.Publish{Bundle: "oci://r/b", Artifacts: []contract.PublishArtifact{
		{Name: "api", Type: "image", Build: contract.PublishBuild{Dockerfile: &contract.DockerfileBuild{Context: "."}}},
		{Name: "web", Type: "image"},
	}}
	var r ValidationResult
	validatePublish(c, &r)
	if len(r.Errors) != 0 || len(r.Warnings) != 1 || r.Warnings[0].Code != "PUBLISH_BUILD_DEPRECATED" || r.Warnings[0].Path != "publish.artifacts[0].build" ||
		r.Warnings[0].Message != "deprecated in 2.5: pacto ci --publish detects the build; run pacto migrate to remove build when detection gives the same result" {
		t.Fatalf("errors %v warnings %v", r.Errors, r.Warnings)
	}
	// The finding the operator reports is a warning too, so a deprecated
	// build never makes a running service NonCompliant.
	if f := r.Findings(); len(f) != 1 || f[0].Severity != finding.SeverityWarning {
		t.Fatalf("findings %+v, want one warning", f)
	}
	c.PactoVersion = "2.4"
	r = ValidationResult{}
	validatePublish(c, &r)
	if len(r.Warnings) != 0 {
		t.Fatalf("2.4 warnings %v", r.Warnings)
	}
}

// TestValidateBindings: bindings.yaml that binds an interface the contract
// does not declare is BINDINGS_INVALID; one that fits, or none, passes.
func TestValidateBindings(t *testing.T) {
	c := &contract.Contract{Interfaces: []contract.Interface{{Name: "api"}}}
	for name, tc := range map[string]struct {
		fsys fstest.MapFS
		want bool
	}{
		"none":     {fstest.MapFS{}, false},
		"fits":     {fstest.MapFS{contract.BindingsFile: {Data: []byte("interfaces: [{interface: api, servicePort: http}]\n")}}, false},
		"unknown":  {fstest.MapFS{contract.BindingsFile: {Data: []byte("interfaces: [{interface: grpc, servicePort: \"9090\"}]\n")}}, true},
		"not yaml": {fstest.MapFS{contract.BindingsFile: {Data: []byte("interfaces: {\n")}}, true},
	} {
		var r ValidationResult
		validateBindings(c, tc.fsys, &r)
		if got := slices.ContainsFunc(r.Errors, func(e contract.ValidationError) bool { return e.Code == "BINDINGS_INVALID" }); got != tc.want {
			t.Errorf("%s: errors %v", name, r.Errors)
		}
	}
}
