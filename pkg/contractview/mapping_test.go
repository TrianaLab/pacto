package contractview

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"
	"testing/fstest"
	"time"
	"unicode/utf8"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/validation"
)

func TestServiceFromContract(t *testing.T) {
	c := &contract.Contract{
		Service: contract.Service{
			Name:     "my-service",
			Version:  "1.2.3",
			Owner:    contract.Owner{Team: "team-a"},
			Domain:   "payments",
			Offering: "postgresql",
			Summary:  "Primary database",
		},
	}

	svc := ServiceFromContract(c, "local")
	if svc.Domain != "payments" {
		t.Errorf("expected domain 'payments', got %q", svc.Domain)
	}
	if svc.Offering != "postgresql" || svc.Summary != "Primary database" {
		t.Errorf("expected offering and summary, got %q %q", svc.Offering, svc.Summary)
	}
	if svc.Name != "my-service" {
		t.Errorf("expected name 'my-service', got %q", svc.Name)
	}
	if svc.Version != "1.2.3" {
		t.Errorf("expected version '1.2.3', got %q", svc.Version)
	}
	if svc.Owner.DisplayString() != "team-a" {
		t.Errorf("expected owner 'team-a', got %q", svc.Owner.DisplayString())
	}
	if svc.Source != "local" {
		t.Errorf("expected source 'local', got %q", svc.Source)
	}
	if svc.ContractStatus != StatusUnknown {
		t.Errorf("expected status Unknown, got %q", svc.ContractStatus)
	}
}

func TestServiceDetailsFromBundle_Interfaces(t *testing.T) {
	c := &contract.Contract{
		Service: contract.Service{Name: "svc", Version: "1.0.0"},
		Interfaces: []contract.Interface{
			{Name: "api", Type: contract.InterfaceTypeOpenAPI, Visibility: contract.VisibilityPublic, Ref: "openapi.yaml"},
		},
	}

	details := ServiceDetailsFromBundle(&contract.Bundle{Contract: c}, "local")
	if len(details.Interfaces) != 1 {
		t.Fatalf("expected 1 interface, got %d", len(details.Interfaces))
	}
	iface := details.Interfaces[0]
	if iface.Name != "api" {
		t.Errorf("expected interface name 'api', got %q", iface.Name)
	}
	if !iface.HasContractFile {
		t.Error("expected HasContractFile to be true")
	}
}

func TestServiceDetailsFromBundle_WorkloadAndState(t *testing.T) {
	c := &contract.Contract{
		Service:  contract.Service{Name: "svc", Version: "1.0.0"},
		Workload: contract.WorkloadService,
		State: &contract.State{
			Type:            contract.StateStateful,
			DataCriticality: contract.DataCriticalityHigh,
			Persistence: contract.Persistence{
				Scope:      contract.ScopeShared,
				Durability: contract.DurabilityPersistent,
			},
		},
	}

	details := ServiceDetailsFromBundle(&contract.Bundle{Contract: c}, "local")
	if details.Workload != "service" {
		t.Errorf("expected workload 'service', got %q", details.Workload)
	}
	if details.State == nil {
		t.Fatal("expected state to be set")
	}
	if details.State.Type != "stateful" {
		t.Errorf("expected state 'stateful', got %q", details.State.Type)
	}
	if details.State.DataCriticality != "high" {
		t.Errorf("expected criticality 'high', got %q", details.State.DataCriticality)
	}
}

func TestServiceDetailsFromBundle_NotEvaluatedStatus(t *testing.T) {
	// Valid contract with workload but no runtime evaluation.
	raw := []byte(`pactoVersion: "2.0"
service:
  name: svc
  version: 1.0.0
workload: service
`)
	c, _ := contract.Parse(bytes.NewReader(raw))
	details := ServiceDetailsFromBundle(&contract.Bundle{Contract: c, RawYAML: raw}, "oci")
	if details.ContractStatus != StatusNotEvaluated {
		t.Errorf("expected NotEvaluated, got %q", details.ContractStatus)
	}
}

func TestServiceDetailsFromBundle_Dependencies(t *testing.T) {
	c := &contract.Contract{
		Service: contract.Service{Name: "svc", Version: "1.0.0"},
		Dependencies: []contract.Dependency{
			{Name: "db", NameFromRef: true, Ref: "oci://ghcr.io/org/db:1.0.0", Required: true, Compatibility: "^1.0.0"},
			{Ref: "cache-svc", Required: false},
		},
	}
	details := ServiceDetailsFromBundle(&contract.Bundle{Contract: c}, "local")
	if len(details.Dependencies) != 2 {
		t.Fatalf("expected 2 dependencies, got %d", len(details.Dependencies))
	}
	if details.Dependencies[0].Ref != "oci://ghcr.io/org/db:1.0.0" {
		t.Errorf("expected ref, got %q", details.Dependencies[0].Ref)
	}
	if !details.Dependencies[0].Required {
		t.Error("expected first dep required=true")
	}
	if !details.Dependencies[0].NameFromRef || details.Dependencies[1].NameFromRef {
		t.Error("nameFromRef is carried from the contract")
	}
	if details.Dependencies[0].Compatibility != "^1.0.0" {
		t.Errorf("expected compatibility '^1.0.0', got %q", details.Dependencies[0].Compatibility)
	}
}

func TestServiceDetailsFromBundle_Configuration(t *testing.T) {
	c := &contract.Contract{
		Service: contract.Service{Name: "svc", Version: "1.0.0"},
		Configurations: []contract.Configuration{
			{
				Name:   "default",
				Schema: "config.schema.json",
				Ref:    "shared-config",
				Values: map[string]any{
					"port":    float64(8080),
					"enabled": true,
				},
			},
		},
	}
	details := ServiceDetailsFromBundle(&contract.Bundle{Contract: c}, "local")
	if len(details.Configurations) != 1 {
		t.Fatal("expected 1 configuration entry")
	}
	cfg := details.Configurations[0]
	if !cfg.HasSchema {
		t.Error("expected HasSchema=true")
	}
	if cfg.Schema != "config.schema.json" {
		t.Errorf("expected schema path, got %q", cfg.Schema)
	}
	if cfg.Ref != "shared-config" {
		t.Errorf("expected ref 'shared-config', got %q", cfg.Ref)
	}
	if len(cfg.Values) != 2 {
		t.Fatalf("expected 2 config values, got %d", len(cfg.Values))
	}
}

// TestServiceDetailsFromBundle_Scaling removed: Scaling is not in v2 model

func TestServiceDetailsFromBundle_Policy(t *testing.T) {
	c := &contract.Contract{
		Service: contract.Service{Name: "svc", Version: "1.0.0"},
		Policies: []contract.Policy{{
			Schema: "policy.schema.json",
			Ref:    "shared-policy",
		}},
	}
	details := ServiceDetailsFromBundle(&contract.Bundle{Contract: c}, "local")
	if len(details.Policies) != 1 {
		t.Fatal("expected 1 policy entry")
	}
	if !details.Policies[0].HasSchema {
		t.Error("expected HasSchema=true")
	}
	if details.Policies[0].Schema != "policy.schema.json" {
		t.Errorf("expected schema, got %q", details.Policies[0].Schema)
	}
	if details.Policies[0].Ref != "shared-policy" {
		t.Errorf("expected ref, got %q", details.Policies[0].Ref)
	}
}

func TestServiceDetailsFromBundle_Metadata(t *testing.T) {
	c := &contract.Contract{
		Service: contract.Service{Name: "svc", Version: "1.0.0"},
		Metadata: map[string]any{
			"team": "platform",
			"tier": "backend",
		},
	}
	details := ServiceDetailsFromBundle(&contract.Bundle{Contract: c}, "local")
	if details.Metadata == nil {
		t.Fatal("expected metadata to be set")
	}
	if details.Metadata["team"] != "platform" {
		t.Errorf("expected team='platform', got %q", details.Metadata["team"])
	}
	if details.Metadata["tier"] != "backend" {
		t.Errorf("expected tier='backend', got %q", details.Metadata["tier"])
	}
}

func TestServiceDetailsFromBundle_Metadata_NonStringSkipped(t *testing.T) {
	c := &contract.Contract{
		Service: contract.Service{Name: "svc", Version: "1.0.0"},
		Metadata: map[string]any{
			"team":  "platform",
			"count": 42, // non-string, should be skipped
		},
	}
	details := ServiceDetailsFromBundle(&contract.Bundle{Contract: c}, "local")
	if len(details.Metadata) != 1 {
		t.Errorf("expected 1 metadata entry (non-string skipped), got %d", len(details.Metadata))
	}
}

// TestServiceDetailsFromBundle_ImageAndChart removed: Image/Chart are not in v2 model

func TestValidationInfoFromResult_WithErrors(t *testing.T) {
	// Test that validation errors and warnings are mapped correctly
	c := &contract.Contract{
		PactoVersion: "1.0",
		Service:      contract.Service{Name: "svc", Version: "1.0.0"},
	}
	yaml := `invalid yaml content here: [[[`
	bundle := &contract.Bundle{Contract: c, RawYAML: []byte(yaml)}
	details := ServiceDetailsFromBundle(bundle, "local")
	// The validation result should exist regardless
	if details.Validation == nil {
		t.Fatal("expected validation to be present")
	}
}

// TestServiceDetailsFromBundle_InterfaceNilPort removed: Port is not in v2 Interface

// TestServiceDetailsFromBundle_ScalingNilFields removed: Scaling is not in v2 model

func TestServiceDetailsFromBundle_ConfigurationSchemaExtract(t *testing.T) {
	c := &contract.Contract{
		Service: contract.Service{Name: "svc", Version: "1.0.0"},
		Configurations: []contract.Configuration{
			{Name: "default", Schema: "config.schema.json"},
		},
	}
	fsys := fstest.MapFS{
		"config.schema.json": &fstest.MapFile{
			Data: []byte(`{
				"type": "object",
				"properties": {
					"port": {"type": "integer", "default": 8080}
				}
			}`),
		},
	}
	bundle := &contract.Bundle{Contract: c, FS: fsys}
	details := ServiceDetailsFromBundle(bundle, "local")
	if len(details.Configurations) != 1 {
		t.Fatal("expected 1 configuration entry")
	}
	cfg := details.Configurations[0]
	if len(cfg.Values) != 1 {
		t.Fatalf("expected 1 config value from schema, got %d", len(cfg.Values))
	}
	if cfg.Values[0].Key != "port" {
		t.Errorf("expected key 'port', got %q", cfg.Values[0].Key)
	}
}

func TestServiceDetailsFromBundle_PolicyContent(t *testing.T) {
	c := &contract.Contract{
		Service: contract.Service{Name: "svc", Version: "1.0.0"},
		Policies: []contract.Policy{{
			Ref: "policy.yaml",
		}},
	}
	fsys := fstest.MapFS{
		"policy.yaml": &fstest.MapFile{
			Data: []byte("enforce: true\nlevel: strict\n"),
		},
	}
	bundle := &contract.Bundle{Contract: c, FS: fsys}
	details := ServiceDetailsFromBundle(bundle, "local")
	if len(details.Policies) != 1 {
		t.Fatal("expected 1 policy entry")
	}
	if details.Policies[0].Content == "" {
		t.Error("expected policy content to be populated")
	}
	if len(details.Policies[0].Values) == 0 {
		t.Error("expected policy values parsed from content")
	}
}

func TestServiceDetailsFromBundle_PolicySchemaFallback(t *testing.T) {
	c := &contract.Contract{
		Service: contract.Service{Name: "svc", Version: "1.0.0"},
		Policies: []contract.Policy{{
			Schema: "policy.schema.json",
		}},
	}
	fsys := fstest.MapFS{
		"policy.schema.json": &fstest.MapFile{
			Data: []byte(`{
				"type": "object",
				"properties": {
					"enforce": {"type": "boolean", "default": true}
				}
			}`),
		},
	}
	bundle := &contract.Bundle{Contract: c, FS: fsys}
	details := ServiceDetailsFromBundle(bundle, "local")
	if len(details.Policies) != 1 {
		t.Fatal("expected 1 policy entry")
	}
	if len(details.Policies[0].Values) != 1 {
		t.Fatalf("expected 1 value from schema, got %d", len(details.Policies[0].Values))
	}
}

func TestServiceDetailsFromBundle_PolicyProviderAutoDetect(t *testing.T) {
	// Bundle has policy/schema.json but no policies declared in contract.
	c := &contract.Contract{
		Service: contract.Service{Name: "shared-policy", Version: "1.0.0"},
	}
	fsys := fstest.MapFS{
		"policy/schema.json": &fstest.MapFile{
			Data: []byte(`{
				"title": "Platform HTTP Policy",
				"description": "Enforces platform standards",
				"type": "object",
				"properties": {
					"service": {"type": "object", "required": ["owner"]}
				},
				"required": ["service"]
			}`),
		},
	}
	bundle := &contract.Bundle{Contract: c, FS: fsys}
	details := ServiceDetailsFromBundle(bundle, "oci")
	if len(details.Policies) != 1 {
		t.Fatalf("expected 1 auto-detected policy, got %d", len(details.Policies))
	}
	if !details.Policies[0].HasSchema {
		t.Error("expected HasSchema=true")
	}
	if details.Policies[0].Schema != validation.PolicySchemaPath {
		t.Errorf("expected schema=%q, got %q", validation.PolicySchemaPath, details.Policies[0].Schema)
	}
	if details.Policies[0].Content == "" {
		t.Error("expected content to be populated")
	}
	if len(details.Policies[0].Values) == 0 {
		t.Error("expected values extracted from schema")
	}
	if details.Policies[0].Title != "Platform HTTP Policy" {
		t.Errorf("expected title, got %q", details.Policies[0].Title)
	}
	if details.Policies[0].Description != "Enforces platform standards" {
		t.Errorf("expected description, got %q", details.Policies[0].Description)
	}
}

func TestServiceDetailsFromBundle_PolicyProviderAutoDetectNoProperties(t *testing.T) {
	// Auto-detected policy schema with no "properties" — falls back to parseContentAsValues.
	c := &contract.Contract{
		Service: contract.Service{Name: "shared-policy", Version: "1.0.0"},
	}
	fsys := fstest.MapFS{
		"policy/schema.json": &fstest.MapFile{
			Data: []byte(`{"title": "Simple", "type": "boolean"}`),
		},
	}
	bundle := &contract.Bundle{Contract: c, FS: fsys}
	details := ServiceDetailsFromBundle(bundle, "oci")
	if len(details.Policies) != 1 {
		t.Fatalf("expected 1 auto-detected policy, got %d", len(details.Policies))
	}
	if details.Policies[0].Title != "Simple" {
		t.Errorf("expected title 'Simple', got %q", details.Policies[0].Title)
	}
}

func TestServiceDetailsFromBundle_PolicyProviderNoAutoDetectWhenDeclared(t *testing.T) {
	// Bundle has policy/schema.json AND explicit policies — use declared only.
	c := &contract.Contract{
		Service:  contract.Service{Name: "svc", Version: "1.0.0"},
		Policies: []contract.Policy{{Ref: "other-policy"}},
	}
	fsys := fstest.MapFS{
		"policy/schema.json": &fstest.MapFile{
			Data: []byte(`{"type":"object"}`),
		},
	}
	bundle := &contract.Bundle{Contract: c, FS: fsys}
	details := ServiceDetailsFromBundle(bundle, "local")
	if len(details.Policies) != 1 {
		t.Fatalf("expected 1 policy, got %d", len(details.Policies))
	}
	if details.Policies[0].Ref != "other-policy" {
		t.Errorf("expected declared policy ref, got %q", details.Policies[0].Ref)
	}
}

func TestValidationInfoFromResult_WithWarnings(t *testing.T) {
	r := validation.ValidationResult{
		Warnings: []contract.ValidationWarning{
			{Code: "W001", Path: "service.owner", Message: "owner is recommended"},
		},
	}
	vi := validationInfoFromResult(r)
	if !vi.Valid {
		t.Error("expected valid=true (no errors)")
	}
	if len(vi.Warnings) != 1 {
		t.Fatalf("expected 1 warning, got %d", len(vi.Warnings))
	}
	if vi.Warnings[0].Code != "W001" {
		t.Errorf("expected warning code 'W001', got %q", vi.Warnings[0].Code)
	}
}

func TestValidationInfoFromResult_ValidNoIssues(t *testing.T) {
	r := validation.ValidationResult{}
	vi := validationInfoFromResult(r)
	if !vi.Valid {
		t.Error("expected valid=true")
	}
	if len(vi.Errors) != 0 {
		t.Errorf("expected 0 errors, got %d", len(vi.Errors))
	}
	if len(vi.Warnings) != 0 {
		t.Errorf("expected 0 warnings, got %d", len(vi.Warnings))
	}
}

func TestServiceDetailsFromBundle_InterfaceContractContentFallback(t *testing.T) {
	c := &contract.Contract{
		Service: contract.Service{Name: "svc", Version: "1.0.0"},
		Interfaces: []contract.Interface{
			{Name: "api", Type: contract.InterfaceTypeGRPC, Ref: "service.proto"},
		},
	}
	fsys := fstest.MapFS{
		"service.proto": &fstest.MapFile{
			Data: []byte("syntax = \"proto3\";\nservice MyService {}"),
		},
	}
	bundle := &contract.Bundle{Contract: c, FS: fsys}
	details := ServiceDetailsFromBundle(bundle, "local")
	if len(details.Interfaces) != 1 {
		t.Fatalf("expected 1 interface, got %d", len(details.Interfaces))
	}
	if details.Interfaces[0].ContractContent == "" {
		t.Error("expected raw contract content as fallback")
	}
}

func TestExtractSchemaProperties_PropertiesNotMapValue(t *testing.T) {
	fsys := fstest.MapFS{
		"schema.json": &fstest.MapFile{
			Data: []byte(`{"type": "object", "properties": [1, 2, 3]}`),
		},
	}
	values := extractSchemaProperties(fsys, "schema.json")
	if len(values) != 0 {
		t.Errorf("expected 0 values when properties is an array, got %d", len(values))
	}
}

func TestServiceDetailsFromBundle_ValidationValid(t *testing.T) {
	yamlContent := `pactoVersion: "2.0"
service:
  name: svc
  version: 1.0.0
`
	c := &contract.Contract{
		PactoVersion: "1.0",
		Service:      contract.Service{Name: "svc", Version: "1.0.0"},
	}
	details := ServiceDetailsFromBundle(&contract.Bundle{Contract: c, RawYAML: []byte(yamlContent)}, "local")
	if details.Validation == nil {
		t.Fatal("expected validation to be set")
	}
}

// TestServiceDetailsFromBundle_RuntimeMetrics removed: Runtime is not in v2 model

func TestExtractSchemaProperties_ValidSchema(t *testing.T) {
	fsys := fstest.MapFS{
		"schema.json": &fstest.MapFile{
			Data: []byte(`{
				"type": "object",
				"properties": {
					"port": {"type": "integer", "default": 8080},
					"host": {"type": "string"}
				}
			}`),
		},
	}
	values := extractSchemaProperties(fsys, "schema.json")
	if len(values) != 2 {
		t.Fatalf("expected 2 values, got %d", len(values))
	}
}

func TestExtractSchemaProperties_NoProperties(t *testing.T) {
	fsys := fstest.MapFS{
		"schema.json": &fstest.MapFile{
			Data: []byte(`{"type": "object"}`),
		},
	}
	values := extractSchemaProperties(fsys, "schema.json")
	if len(values) != 0 {
		t.Errorf("expected 0 values (no properties key), got %d", len(values))
	}
}

func TestExtractSchemaProperties_FileNotFound(t *testing.T) {
	fsys := fstest.MapFS{}
	values := extractSchemaProperties(fsys, "missing.json")
	if len(values) != 0 {
		t.Errorf("expected 0 values for missing file, got %d", len(values))
	}
}

func TestExtractSchemaProperties_InvalidJSON(t *testing.T) {
	fsys := fstest.MapFS{
		"schema.json": &fstest.MapFile{Data: []byte(`not json`)},
	}
	values := extractSchemaProperties(fsys, "schema.json")
	if len(values) != 0 {
		t.Errorf("expected 0 values for invalid JSON, got %d", len(values))
	}
}

func TestParseContentAsValues_YAML(t *testing.T) {
	data := []byte("port: 8080\nhost: localhost\n")
	values := parseContentAsValues(data, "config.yaml")
	if len(values) != 2 {
		t.Fatalf("expected 2 values, got %d", len(values))
	}
}

func TestParseContentAsValues_JSON(t *testing.T) {
	data := []byte(`{"port": 8080, "host": "localhost"}`)
	values := parseContentAsValues(data, "config.json")
	if len(values) != 2 {
		t.Fatalf("expected 2 values, got %d", len(values))
	}
}

func TestParseContentAsValues_EmptyContent(t *testing.T) {
	data := []byte("")
	values := parseContentAsValues(data, "config.yaml")
	if values != nil {
		t.Errorf("expected nil for empty content, got %v", values)
	}
}

func TestServiceDetailsFromBundle_ConfigurationValuesWithKeys(t *testing.T) {
	// Ensure ValueKeys is populated when Configuration has inline Values.
	c := &contract.Contract{
		Service: contract.Service{Name: "svc", Version: "1.0.0"},
		Configurations: []contract.Configuration{
			{
				Name: "default",
				Values: map[string]any{
					"port": float64(8080),
				},
			},
		},
	}
	details := ServiceDetailsFromBundle(&contract.Bundle{Contract: c}, "local")
	if len(details.Configurations) != 1 {
		t.Fatal("expected 1 configuration entry")
	}
	if len(details.Configurations[0].ValueKeys) != 1 {
		t.Fatalf("expected 1 value key, got %d", len(details.Configurations[0].ValueKeys))
	}
}

func TestServiceDetailsFromBundle_LargeContractContentTruncated(t *testing.T) {
	// Test that large contract content (>10KB) is truncated in fallback.
	c := &contract.Contract{
		Service: contract.Service{Name: "svc", Version: "1.0.0"},
		Interfaces: []contract.Interface{
			{Name: "api", Type: contract.InterfaceTypeGRPC, Ref: "big.proto"},
		},
	}
	// Create a file larger than 10KB
	bigContent := make([]byte, 11000)
	for i := range bigContent {
		bigContent[i] = 'x'
	}
	fsys := fstest.MapFS{
		"big.proto": &fstest.MapFile{Data: bigContent},
	}
	bundle := &contract.Bundle{Contract: c, FS: fsys}
	details := ServiceDetailsFromBundle(bundle, "local")
	if len(details.Interfaces[0].ContractContent) != 10240+len("\n... (truncated)") {
		t.Errorf("expected truncated content at 10240+suffix, got length %d", len(details.Interfaces[0].ContractContent))
	}
}

func TestServiceDetailsFromBundle_LargePolicyContentTruncated(t *testing.T) {
	// Test that large policy content (>10KB) is truncated.
	c := &contract.Contract{
		Service: contract.Service{Name: "svc", Version: "1.0.0"},
		Policies: []contract.Policy{{
			Ref: "policy.yaml",
		}},
	}
	bigContent := make([]byte, 11000)
	for i := range bigContent {
		bigContent[i] = 'y'
	}
	fsys := fstest.MapFS{
		"policy.yaml": &fstest.MapFile{Data: bigContent},
	}
	bundle := &contract.Bundle{Contract: c, FS: fsys}
	details := ServiceDetailsFromBundle(bundle, "local")
	if len(details.Policies) != 1 {
		t.Fatal("expected 1 policy entry")
	}
	if len(details.Policies[0].Content) != 10240+len("\n... (truncated)") {
		t.Errorf("expected truncated content, got length %d", len(details.Policies[0].Content))
	}
}

func TestServiceDetailsFromBundle_InterfaceOpenAPIEndpoints(t *testing.T) {
	// Test interface with a valid OpenAPI spec that yields endpoints.
	c := &contract.Contract{
		Service: contract.Service{Name: "svc", Version: "1.0.0"},
		Interfaces: []contract.Interface{
			{Name: "api", Type: contract.InterfaceTypeOpenAPI, Ref: "openapi.yaml"},
		},
	}
	fsys := fstest.MapFS{
		"openapi.yaml": &fstest.MapFile{
			Data: []byte(`openapi: "3.0.0"
info:
  title: Test API
  version: "1.0.0"
paths:
  /health:
    get:
      summary: Health check
`),
		},
	}
	bundle := &contract.Bundle{Contract: c, FS: fsys}
	details := ServiceDetailsFromBundle(bundle, "local")
	if len(details.Interfaces) != 1 {
		t.Fatalf("expected 1 interface, got %d", len(details.Interfaces))
	}
	if len(details.Interfaces[0].Endpoints) == 0 {
		t.Error("expected endpoints parsed from OpenAPI spec")
	}
}

func TestServiceFromContract_StructuredOwner(t *testing.T) {
	c := &contract.Contract{
		Service: contract.Service{
			Name:    "my-service",
			Version: "1.0.0",
			Owner:   contract.Owner{Team: "foundations", DRI: "alice"},
		},
	}

	svc := ServiceFromContract(c, "oci")
	if svc.Owner.Team != "foundations" {
		t.Errorf("expected team 'foundations', got %q", svc.Owner.Team)
	}
	if svc.Owner.DRI != "alice" {
		t.Errorf("expected dri 'alice', got %q", svc.Owner.DRI)
	}
	if svc.Owner.DisplayString() != "foundations" {
		t.Errorf("expected display 'foundations', got %q", svc.Owner.DisplayString())
	}
}

func TestServiceFromContract_EmptyOwner(t *testing.T) {
	c := &contract.Contract{
		Service: contract.Service{
			Name:    "my-service",
			Version: "1.0.0",
		},
	}

	svc := ServiceFromContract(c, "local")
	if !svc.Owner.IsEmpty() {
		t.Error("expected empty owner")
	}
	if svc.Owner.DisplayString() != "" {
		t.Errorf("expected empty display, got %q", svc.Owner.DisplayString())
	}
}

func TestServiceDetailsFromBundle_MultiConfig(t *testing.T) {
	c := &contract.Contract{
		Service: contract.Service{Name: "svc", Version: "1.0.0"},
		Configurations: []contract.Configuration{
			{Name: "app", Schema: "config/app.json", Values: map[string]any{"PORT": float64(8080)}},
			{Name: "db", Ref: "oci://ghcr.io/acme/db-config:1.0.0"},
		},
	}
	details := ServiceDetailsFromBundle(&contract.Bundle{Contract: c}, "local")
	if len(details.Configurations) != 2 {
		t.Fatalf("expected 2 configuration entries, got %d", len(details.Configurations))
	}
	app := details.Configurations[0]
	if app.Name != "app" {
		t.Errorf("expected name 'app', got %q", app.Name)
	}
	if !app.HasSchema {
		t.Error("expected HasSchema=true for app config")
	}
	if len(app.Values) != 1 {
		t.Fatalf("expected 1 value, got %d", len(app.Values))
	}

	db := details.Configurations[1]
	if db.Name != "db" {
		t.Errorf("expected name 'db', got %q", db.Name)
	}
	if db.Ref != "oci://ghcr.io/acme/db-config:1.0.0" {
		t.Errorf("expected ref, got %q", db.Ref)
	}
}

func TestServiceDetailsFromBundle_NilConfiguration(t *testing.T) {
	c := &contract.Contract{
		Service: contract.Service{Name: "svc", Version: "1.0.0"},
	}
	details := ServiceDetailsFromBundle(&contract.Bundle{Contract: c}, "local")
	if len(details.Configurations) != 0 {
		t.Errorf("expected 0 configurations, got %d", len(details.Configurations))
	}
}

func TestServiceDetailsFromBundle_EmptyConfiguration(t *testing.T) {
	// Configurations present but empty slice → returns empty.
	c := &contract.Contract{
		Service:        contract.Service{Name: "svc", Version: "1.0.0"},
		Configurations: []contract.Configuration{},
	}
	details := ServiceDetailsFromBundle(&contract.Bundle{Contract: c}, "local")
	if len(details.Configurations) != 0 {
		t.Errorf("expected 0 configurations for empty Configuration, got %d", len(details.Configurations))
	}
}

// --- Readiness mapping ---

func TestReadinessFromContract_Nil(t *testing.T) {
	if got := readinessFromContract(&contract.Contract{}, nil, time.Now()); got != nil {
		t.Errorf("expected nil readiness for contract without readiness, got %+v", got)
	}
}

func TestServiceDetailsFromBundle_Readiness(t *testing.T) {
	c := &contract.Contract{
		PactoVersion: "2.0",
		Service:      contract.Service{Name: "payment-api", Version: "1.4.0"},
		Readiness: &contract.Readiness{
			Expires: "2099-12-31",
			Claims: []contract.ReadinessClaim{
				{ID: "dashboard", Type: "url", Category: "observability", Status: "done", Evidence: "https://x", Weight: 60, Description: "Main"},
				{ID: "security-review", Type: "ticket", Status: "not-done", Evidence: "SEC-1", Weight: 40},
			},
			History: []contract.ReadinessRevision{
				{Date: "2026-06-21", Version: "2.1.0", Author: "ed", Description: "initial"},
			},
		},
	}
	details := serviceDetailsAt(context.Background(), &contract.Bundle{Contract: c}, "local", time.Date(2026, 6, 8, 12, 0, 0, 0, time.UTC), nil)
	if details.Readiness == nil {
		t.Fatal("expected readiness info to be present")
	}
	r := details.Readiness
	type field struct {
		label string
		got   any
		want  any
	}
	fields := []field{
		{"score", r.Score, 60},
		{"totalWeight", r.TotalWeight, 100},
		{"earnedWeight", r.EarnedWeight, 60},
		{"expires", r.Expires, "2099-12-31"},
		{"expired", r.Expired, false},
		{"minScore", r.MinScore, 100},
		{"passing", r.Passing, false},
		{"doneCount", r.DoneCount, 1},
		{"notDoneCount", r.NotDoneCount, 1},
		{"partialCount", r.PartialCount, 0},
		{"deferredCount", r.DeferredCount, 0},
		{"checks length", len(r.Checks), 2},
	}
	for _, f := range fields {
		if f.got != f.want {
			t.Errorf("%s: got %v, want %v", f.label, f.got, f.want)
		}
	}
	if len(r.Checks) > 0 && (r.Checks[0].Status != "done" || r.Checks[0].Category != "observability" || r.Checks[0].EarnedWeight != 60) {
		t.Errorf("unexpected first check: %+v", r.Checks[0])
	}
	if len(r.Checks) > 1 && (r.Checks[1].Status != "not-done" || r.Checks[1].EarnedWeight != 0) {
		t.Errorf("unexpected second check: %+v", r.Checks[1])
	}
	if len(r.Revisions) != 1 || r.Revisions[0].Author != "ed" {
		t.Errorf("expected mapped revision history, got %+v", r.Revisions)
	}
}

// --- in-bundle docs ---

// readFailDocsFS lists files (via embedded MapFS ReadDir) but fails ReadFile for
// .md files, to exercise the "skip unreadable doc" path.
type readFailDocsFS struct{ fstest.MapFS }

func (f readFailDocsFS) ReadFile(name string) ([]byte, error) {
	if strings.HasSuffix(name, ".md") {
		return nil, fmt.Errorf("read denied: %s", name)
	}
	return f.MapFS.ReadFile(name)
}

func TestDocsFromContract_NilFS(t *testing.T) {
	if got := docsFromContract(nil, prodDocLimits); got != nil {
		t.Errorf("expected nil for nil FS, got %+v", got)
	}
}

func TestDocsFromContract_NoDocsDir(t *testing.T) {
	fsys := fstest.MapFS{"pacto.yaml": &fstest.MapFile{Data: []byte("x")}}
	if got := docsFromContract(fsys, prodDocLimits); len(got) != 0 {
		t.Errorf("expected no docs, got %+v", got)
	}
}

func TestDocsFromContract_ReadsSortedTitlesIgnoresNonMd(t *testing.T) {
	fsys := fstest.MapFS{
		"docs/overview.md":        &fstest.MapFile{Data: []byte("# Overview\n\nhi")},
		"docs/runbooks/deploy.md": &fstest.MapFile{Data: []byte("no h1 here")},
		"docs/notes.txt":          &fstest.MapFile{Data: []byte("ignored")},
	}
	got := docsFromContract(fsys, prodDocLimits)
	if len(got) != 2 {
		t.Fatalf("expected 2 md docs, got %d (%+v)", len(got), got)
	}
	if got[0].Path != "docs/overview.md" || got[0].Title != "Overview" {
		t.Errorf("unexpected first doc: %+v", got[0])
	}
	if got[0].Content == "" || got[0].Truncated {
		t.Errorf("unexpected content/truncation: %+v", got[0])
	}
	if got[1].Path != "docs/runbooks/deploy.md" || got[1].Title != "deploy" {
		t.Errorf("expected filename title 'deploy', got %+v", got[1])
	}
}

func TestDocsFromContract_PerDocTruncation(t *testing.T) {
	fsys := fstest.MapFS{"docs/big.md": &fstest.MapFile{Data: []byte("0123456789")}}
	got := docsFromContract(fsys, docLimits{docBytes: 5, totalBytes: maxTotalDocBytes, count: maxDocCount})
	if len(got) != 1 || !got[0].Truncated || got[0].Content != "01234" {
		t.Errorf("expected truncated '01234', got %+v", got)
	}
}

func TestDocsFromContract_CountCap(t *testing.T) {
	fsys := fstest.MapFS{
		"docs/a.md": &fstest.MapFile{Data: []byte("# A")},
		"docs/b.md": &fstest.MapFile{Data: []byte("# B")},
	}
	if got := docsFromContract(fsys, docLimits{docBytes: maxDocBytes, totalBytes: maxTotalDocBytes, count: 1}); len(got) != 1 {
		t.Errorf("expected count cap to 1, got %d", len(got))
	}
}

func TestDocsFromContract_TotalCap(t *testing.T) {
	fsys := fstest.MapFS{
		"docs/a.md": &fstest.MapFile{Data: []byte("aaaa")},
		"docs/b.md": &fstest.MapFile{Data: []byte("bbbb")},
	}
	got := docsFromContract(fsys, docLimits{docBytes: maxDocBytes, totalBytes: 6, count: maxDocCount})
	if len(got) != 2 {
		t.Fatalf("expected 2 docs, got %d (%+v)", len(got), got)
	}
	if got[1].Content != "bb" || !got[1].Truncated {
		t.Errorf("expected second doc trimmed to 'bb' truncated, got %+v", got[1])
	}
}

func TestDocsFromContract_UnreadableFileSkipped(t *testing.T) {
	fsys := readFailDocsFS{fstest.MapFS{"docs/a.md": &fstest.MapFile{Data: []byte("# A")}}}
	if got := docsFromContract(fsys, prodDocLimits); len(got) != 0 {
		t.Errorf("expected unreadable doc skipped, got %+v", got)
	}
}

func TestServiceDetailsFromBundle_ReadinessDocPath(t *testing.T) {
	c := &contract.Contract{
		PactoVersion: "2.0",
		Service:      contract.Service{Name: "svc", Version: "1.0.0"},
		Readiness: &contract.Readiness{
			Expires: "2099-12-31",
			Claims: []contract.ReadinessClaim{
				{ID: "runbook", Type: "document", Status: "done", Evidence: "docs/runbooks/deploy.md", Weight: 50},
				{ID: "dashboard", Type: "url", Status: "done", Evidence: "https://grafana/x", Weight: 50},
			},
		},
	}
	fsys := fstest.MapFS{"docs/runbooks/deploy.md": &fstest.MapFile{Data: []byte("# Deploy")}}
	details := serviceDetailsAt(context.Background(), &contract.Bundle{Contract: c, FS: fsys}, "local", time.Date(2026, 6, 8, 12, 0, 0, 0, time.UTC), nil)
	if len(details.Docs) != 1 || details.Docs[0].Path != "docs/runbooks/deploy.md" {
		t.Fatalf("expected 1 doc, got %+v", details.Docs)
	}
	if details.Readiness == nil || details.Readiness.Checks[0].DocPath != "docs/runbooks/deploy.md" {
		t.Errorf("expected runbook DocPath set, got %+v", details.Readiness)
	}
	if details.Readiness.Checks[1].DocPath != "" {
		t.Errorf("expected url check DocPath empty, got %q", details.Readiness.Checks[1].DocPath)
	}
}

func mustParse(t *testing.T, data []byte) *contract.Contract {
	t.Helper()
	c, err := contract.Parse(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestServiceDetailsFromBundle_PopulatesSBOM(t *testing.T) {
	spdx := `{"spdxVersion":"SPDX-2.3","packages":[{"name":"libfoo","versionInfo":"1.2.3","licenseConcluded":"MIT"}]}`
	fsys := fstest.MapFS{
		"pacto.yaml":          &fstest.MapFile{Data: []byte("pactoVersion: \"2.0\"\nservice:\n  name: svc\n  version: 1.0.0\n")},
		"sbom/sbom.spdx.json": &fstest.MapFile{Data: []byte(spdx)},
	}
	c, err := contract.Parse(bytes.NewReader(fsys["pacto.yaml"].Data))
	if err != nil {
		t.Fatal(err)
	}
	b := &contract.Bundle{Contract: c, RawYAML: fsys["pacto.yaml"].Data, FS: fsys}
	d := ServiceDetailsFromBundle(b, "local")
	if d.SBOM == nil {
		t.Fatal("expected SBOM populated")
	}
	if d.SBOM.Format != "spdx" || len(d.SBOM.Packages) != 1 || d.SBOM.Packages[0].Name != "libfoo" {
		t.Fatalf("unexpected SBOM: %+v", d.SBOM)
	}
}

func TestServiceDetailsFromBundle_NoSBOM(t *testing.T) {
	fsys := fstest.MapFS{
		"pacto.yaml": &fstest.MapFile{Data: []byte("pactoVersion: \"2.0\"\nservice:\n  name: svc\n  version: 1.0.0\n")},
	}
	b := &contract.Bundle{Contract: mustParse(t, fsys["pacto.yaml"].Data), RawYAML: fsys["pacto.yaml"].Data, FS: fsys}
	d := ServiceDetailsFromBundle(b, "local")
	if d.SBOM != nil {
		t.Fatalf("expected nil SBOM, got %+v", d.SBOM)
	}
}

var prodDocLimits = docLimits{docBytes: maxDocBytes, totalBytes: maxTotalDocBytes, count: maxDocCount}

func TestServiceDetailsFromBundle_LifecycleAndSelector(t *testing.T) {
	l := &contract.InterfaceLifecycle{Deprecated: "2026-01-01", Sunset: "2027-06-30"}
	c := &contract.Contract{
		PactoVersion:   "2.4",
		Service:        contract.Service{Name: "pg", Version: "16.1.0", Lifecycle: l},
		Configurations: []contract.Configuration{{Name: "db", Ref: "oci://r/pg:16.1.0", ProviderConfiguration: "provisioning"}},
	}
	d := ServiceDetailsFromBundle(&contract.Bundle{Contract: c}, "local")
	if d.Lifecycle != l || d.Configurations[0].Configuration != "provisioning" {
		t.Errorf("lifecycle %+v, configuration %q", d.Lifecycle, d.Configurations[0].Configuration)
	}
}

func TestServiceFromContract_TemplateOrigin(t *testing.T) {
	tpl := &contract.Template{Plugins: []contract.TemplatePlugin{{Name: "dockerfile"}}}
	o := &contract.Origin{Ref: "oci://r/http-service:1.0.0", Digest: "sha256:abc"}
	s := ServiceFromContract(&contract.Contract{Service: contract.Service{Name: "svc", Template: tpl, Origin: o}}, "local")
	if s.Template != tpl || s.Origin != o {
		t.Errorf("template %+v, origin %+v", s.Template, s.Origin)
	}
}

type pgRefResolver struct{ b *contract.Bundle }

func (r pgRefResolver) ResolveBundle(context.Context, string) (*contract.Bundle, error) {
	if r.b == nil {
		return nil, fmt.Errorf("unreachable")
	}
	return r.b, nil
}

// A contract view built with configuration-ref options runs the
// configuration-refs stage through the resolver; one built without warns that
// it did not enforce the ref.
func TestServiceDetailsFromBundleWith_ConfigRefStage(t *testing.T) {
	raw := []byte(`pactoVersion: "2.4"
service:
  name: orders
  version: 1.0.0
configurations:
  - name: db
    ref: oci://r/pg:16.1.0
    required: true
    values:
      size: huge
`)
	c, err := contract.Parse(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	pg := &contract.Bundle{
		Contract: &contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: "pg", Version: "16.1.0"}, Configurations: []contract.Configuration{{Name: "provisioning", Schema: "s.json"}}},
		FS:       fstest.MapFS{"s.json": {Data: []byte(`{"type":"object","properties":{"size":{"enum":["small"]}}}`)}},
	}
	stage := func(d *ServiceDetails) string {
		for _, s := range d.Stages {
			if s.Name == "configuration-refs" {
				return s.Status
			}
		}
		return ""
	}
	codes := func(d *ServiceDetails) string {
		var out []string
		for _, i := range append(d.Validation.Errors, d.Validation.Warnings...) {
			out = append(out, i.Code)
		}
		return strings.Join(out, ",")
	}
	bundle := &contract.Bundle{Contract: c, RawYAML: raw, FS: fstest.MapFS{}}
	for _, tc := range []struct {
		name        string
		d           *ServiceDetails
		status, has string
	}{
		{"resolved", ServiceDetailsFromBundleWith(t.Context(), bundle, "local", validation.ConfigRefOptions{Resolver: pgRefResolver{pg}}), "fail", "CONFIG_VALUES_VALIDATION_FAILED"},
		{"unreachable", ServiceDetailsFromBundleWith(t.Context(), bundle, "local", validation.ConfigRefOptions{Resolver: pgRefResolver{}}), "skip", "CONFIG_REF_UNVERIFIED"},
		{"local only", ServiceDetailsFromBundle(bundle, "local"), "skip", "CONFIG_REF_NOT_ENFORCED"},
	} {
		if got := stage(tc.d); got != tc.status || !strings.Contains(codes(tc.d), tc.has) {
			t.Errorf("%s: stage %q, codes %s", tc.name, got, codes(tc.d))
		}
	}
}

// TestServiceDetailsEnvironmentsAsOf: the expired flag of each environment
// comes with the time it was inferred against; no environments, no time.
func TestServiceDetailsEnvironmentsAsOf(t *testing.T) {
	now := time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC)
	c := &contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: "web", Version: "1.0.0"},
		Environments: []contract.Environment{{Name: "pr-1", File: "e/pr-1.yaml", Lifetime: contract.EnvironmentTemporary, Expires: "2026-11-20T00:00:00Z"}}}
	d := serviceDetailsAt(context.Background(), &contract.Bundle{Contract: c}, "local", now, nil)
	if len(d.Environments) != 1 || !d.Environments[0].Expired || d.EnvironmentsAsOf != "2026-11-21T00:00:00Z" {
		t.Fatalf("environments %+v as of %q", d.Environments, d.EnvironmentsAsOf)
	}
	c.Environments = nil
	if d := serviceDetailsAt(context.Background(), &contract.Bundle{Contract: c}, "local", now, nil); d.EnvironmentsAsOf != "" {
		t.Fatalf("no environments, as of %q", d.EnvironmentsAsOf)
	}
}

func TestMappingPortUnknownBreaks(t *testing.T) {
	c := &contract.Contract{
		PactoVersion: "2.5",
		Service:      contract.Service{Name: "payments", Version: "2.0.0"},
		Interfaces:   []contract.Interface{{Name: "api", Type: "openapi", Port: 8080}},
		Dependencies: []contract.Dependency{
			{Name: "ledger", Ref: "oci://x/ledger", Compatibility: contract.CompatibilityUnknown, Required: true},
			{Name: "auth", Ref: "oci://x/auth", Compatibility: "^1.0.0", Required: true},
		},
		Breaks: []contract.Break{{Consumers: []string{"reports"}, Reason: "drops /v1", Expires: "2026-12-14"}},
	}
	d := ServiceDetailsFromBundle(&contract.Bundle{Contract: c}, "local")
	if d.Interfaces[0].Port != 8080 {
		t.Errorf("port = %d", d.Interfaces[0].Port)
	}
	if !d.Dependencies[0].CompatibilityUnknown || d.Dependencies[1].CompatibilityUnknown {
		t.Errorf("dependencies = %+v", d.Dependencies)
	}
	if len(d.Breaks) != 1 || d.Breaks[0].Consumers[0] != "reports" || d.Breaks[0].Reason != "drops /v1" || d.Breaks[0].Expires != "2026-12-14" {
		t.Fatalf("breaks = %+v", d.Breaks)
	}
	c.Breaks[0].Consumers[0] = "changed"
	if d.Breaks[0].Consumers[0] != "reports" {
		t.Error("breaks alias the contract")
	}
}

// A name the contract leaves out and Pacto inferred names where it came from.
func TestServiceDetailsNameInferredFrom(t *testing.T) {
	b := &contract.Bundle{Contract: &contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: "payments"}},
		Inferred: []contract.Inferred{{Field: "service.name", Value: "payments", Source: "chart/Chart.yaml:2"}}}
	if d := ServiceDetailsFromBundle(b, "local"); d.NameInferredFrom != "chart/Chart.yaml:2" {
		t.Fatalf("NameInferredFrom = %q", d.NameInferredFrom)
	}
}

// TestTruncateContentKeepsUTF8 pins go-pkg-20: a multi-byte character at the
// cut stays whole, so the shown content is valid UTF-8.
func TestTruncateContentKeepsUTF8(t *testing.T) {
	got := truncateContent(strings.Repeat("a", 10239) + "é" + strings.Repeat("b", 100))
	if !utf8.ValidString(got) || !strings.HasSuffix(got, "é\n... (truncated)") {
		t.Fatalf("truncated content ends %q, valid=%v", got[len(got)-20:], utf8.ValidString(got))
	}
}
