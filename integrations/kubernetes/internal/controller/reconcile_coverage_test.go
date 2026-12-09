/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package controller

import (
	"fmt"
	"slices"
	"testing"
	"testing/fstest"

	pactov1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/v1"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/loader"
	"github.com/trianalab/pacto/v4/pkg/contract"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// These tests target specific uncovered branches in populateContractStatus
// and other reconcile helper functions to drive coverage to 100%.

func TestPopulateContractStatus_FullContract(t *testing.T) {
	pacto := &pactov1.Pacto{
		ObjectMeta: metav1.ObjectMeta{Name: "full", Namespace: "default"},
	}

	// Contract with all optional fields populated
	lr := &loader.LoadResult{
		Contract: &contract.Contract{
			Service: contract.Service{
				Name:     "my-service",
				Version:  "1.0.0",
				Domain:   "payments",
				Offering: "postgresql",
				Summary:  "Primary database",
				Owner: contract.Owner{
					Team: "platform",
					DRI:  "alice@example.com",
					Contacts: []contract.OwnerContact{
						{Type: "email", Value: "team@example.com"},
					},
				},
			},
			Interfaces: []contract.Interface{
				{Name: "http", Type: "openapi", Ref: "openapi.yaml", Visibility: "public"},
			},
			Capabilities: []contract.Capability{
				{Type: "persistence", Ref: "db-claim"},
			},
			Configurations: []contract.Configuration{
				{
					Name:   "default",
					Schema: "config/schema.json",
					Values: map[string]any{
						"db_host":     "localhost",
						"secret_key":  "secret://vault/key",
						"port":        "5432",
						"other_value": 123,
					},
				},
				{
					Name:   "prod",
					Schema: "",
					Values: map[string]any{},
				},
			},
			Dependencies: []contract.Dependency{
				{Name: "database", Ref: "ghcr.io/org/db-pacto:1.0.0", Required: true, Compatibility: "^1.0.0", External: true},
				{Name: "model", Required: true, External: true, Version: "2025-01"},
			},
			Policies: []contract.Policy{
				{Name: "security", Schema: "policy/security.json"},
				{Name: "performance", Ref: "ghcr.io/org/perf-policy:1.0.0"},
			},
			Metadata: map[string]any{
				"team":        "platform",
				"cost_center": "cc-123",
				"priority":    1,
			},
		},
		ResolvedRef: "ghcr.io/org/my-service-pacto:1.0.0",
		BundleFS: fstest.MapFS{
			"config/schema.json": &fstest.MapFile{
				Data: []byte(`{"title":"Config","description":"Service config","properties":{"db_host":{"type":"string","default":"localhost"},"port":{"type":"string","default":"5432"}}}`),
			},
			"policy/security.json": &fstest.MapFile{
				Data: []byte(`{"title":"Security Policy","description":"Security requirements","properties":{"tls_version":{"type":"string","default":"1.3"}}}`),
			},
		},
	}

	r := newReconciler()
	r.populateContractStatus(pacto, lr, nil)

	assertFullContractInfo(t, pacto)
	assertFullInterfacesAndCapabilities(t, pacto)
	assertFullConfigurations(t, pacto)
	assertFullDependencies(t, pacto)
	assertFullPolicies(t, pacto)
	assertFullMetadata(t, pacto)
}

func assertFullContractInfo(t *testing.T, pacto *pactov1.Pacto) {
	t.Helper()
	if pacto.Status.Contract.ServiceName != "my-service" {
		t.Errorf("expected serviceName=my-service, got %s", pacto.Status.Contract.ServiceName)
	}
	if pacto.Status.Contract.Version != "1.0.0" {
		t.Errorf("expected version=1.0.0, got %s", pacto.Status.Contract.Version)
	}
	if pacto.Status.Contract.ResolvedRef != "ghcr.io/org/my-service-pacto:1.0.0" {
		t.Errorf("unexpected resolvedRef: %s", pacto.Status.Contract.ResolvedRef)
	}
	if pacto.Status.Contract.Owner == nil || pacto.Status.Contract.Owner.Team != "platform" {
		t.Errorf("expected owner.team=platform, got %+v", pacto.Status.Contract.Owner)
	}
	if pacto.Status.Contract.OwnerDisplay == "" {
		t.Error("expected ownerDisplay to be set")
	}
	if pacto.Status.Contract.Domain != "payments" {
		t.Errorf("expected domain=payments, got %q", pacto.Status.Contract.Domain)
	}
	if pacto.Status.Contract.Offering != "postgresql" {
		t.Errorf("expected offering=postgresql, got %q", pacto.Status.Contract.Offering)
	}
	if pacto.Status.Contract.Summary != "Primary database" {
		t.Errorf("expected summary=Primary database, got %q", pacto.Status.Contract.Summary)
	}
}

func assertFullInterfacesAndCapabilities(t *testing.T, pacto *pactov1.Pacto) {
	t.Helper()
	if len(pacto.Status.Interfaces) != 1 {
		t.Fatalf("expected 1 interface, got %d", len(pacto.Status.Interfaces))
	}
	if pacto.Status.Interfaces[0].Name != "http" || pacto.Status.Interfaces[0].Type != "openapi" {
		t.Errorf("unexpected interface: %+v", pacto.Status.Interfaces[0])
	}

	// Verify capabilities
	if len(pacto.Status.Capabilities) != 1 {
		t.Fatalf("expected 1 capability, got %d", len(pacto.Status.Capabilities))
	}
	if pacto.Status.Capabilities[0].Type != "persistence" {
		t.Errorf("unexpected capability type: %s", pacto.Status.Capabilities[0].Type)
	}
}

func assertFullConfigurations(t *testing.T, pacto *pactov1.Pacto) {
	t.Helper()
	if len(pacto.Status.Configurations) != 2 {
		t.Fatalf("expected 2 configurations, got %d", len(pacto.Status.Configurations))
	}
	defaultCfg := pacto.Status.Configurations[0]
	if defaultCfg.Name != "default" || !defaultCfg.HasSchema {
		t.Errorf("unexpected default config: %+v", defaultCfg)
	}
	if len(defaultCfg.ValueKeys) != 4 {
		t.Errorf("expected 4 value keys, got %d: %v", len(defaultCfg.ValueKeys), defaultCfg.ValueKeys)
	}
	if len(defaultCfg.SecretKeys) != 1 || defaultCfg.SecretKeys[0] != "secret_key" {
		t.Errorf("expected secretKeys=[secret_key], got %v", defaultCfg.SecretKeys)
	}
	if len(defaultCfg.Properties) == 0 {
		t.Error("expected properties to be populated from values")
	}

	prodCfg := pacto.Status.Configurations[1]
	if prodCfg.Name != "prod" || prodCfg.HasSchema {
		t.Errorf("unexpected prod config: %+v", prodCfg)
	}
}

func assertFullDependencies(t *testing.T, pacto *pactov1.Pacto) {
	t.Helper()
	if len(pacto.Status.Dependencies) != 2 {
		t.Fatalf("expected 2 dependencies, got %d", len(pacto.Status.Dependencies))
	}
	if d := pacto.Status.Dependencies[0]; d.Name != "database" || !d.Required || !d.External {
		t.Errorf("unexpected dependency: %+v", d)
	}
	if d := pacto.Status.Dependencies[1]; d.Name != "model" || !d.External || d.Version != "2025-01" || d.Ref != "" {
		t.Errorf("the external dependency keeps its version: %+v", d)
	}
}

func assertFullPolicies(t *testing.T, pacto *pactov1.Pacto) {
	t.Helper()
	if len(pacto.Status.Policies) != 2 {
		t.Fatalf("expected 2 policies, got %d", len(pacto.Status.Policies))
	}
	if pacto.Status.Policies[0].Name != "security" || !pacto.Status.Policies[0].HasSchema {
		t.Errorf("unexpected security policy: %+v", pacto.Status.Policies[0])
	}
	if pacto.Status.Policies[0].Title != "Security Policy" {
		t.Errorf("expected policy title to be populated, got %s", pacto.Status.Policies[0].Title)
	}
	if len(pacto.Status.Policies[0].Properties) == 0 {
		t.Error("expected policy properties to be populated from schema")
	}
}

func assertFullMetadata(t *testing.T, pacto *pactov1.Pacto) {
	t.Helper()
	if len(pacto.Status.Metadata) != 3 {
		t.Fatalf("expected 3 metadata entries, got %d", len(pacto.Status.Metadata))
	}
	if pacto.Status.Metadata["team"] != "platform" {
		t.Errorf("expected metadata[team]=platform, got %s", pacto.Status.Metadata["team"])
	}
	if pacto.Status.Metadata["priority"] != "1" {
		t.Errorf("expected metadata[priority]=1 (stringified), got %s", pacto.Status.Metadata["priority"])
	}
}

func TestPopulateContractStatus_MinimalContract(t *testing.T) {
	pacto := &pactov1.Pacto{
		ObjectMeta: metav1.ObjectMeta{Name: "minimal", Namespace: "default"},
	}

	lr := &loader.LoadResult{
		Contract: &contract.Contract{
			Service: contract.Service{
				Name:    "minimal-service",
				Version: "0.1.0",
			},
		},
		ResolvedRef: "inline",
	}

	r := newReconciler()
	r.populateContractStatus(pacto, lr, nil)

	// Verify empty slices are initialized (not nil)
	if pacto.Status.Configurations == nil {
		t.Error("expected configurations to be initialized to empty slice")
	}
	if pacto.Status.Policies == nil {
		t.Error("expected policies to be initialized to empty slice")
	}
	if pacto.Status.Capabilities == nil {
		t.Error("expected capabilities to be initialized to empty slice")
	}

	// Verify basic contract info
	if pacto.Status.Contract.ServiceName != "minimal-service" {
		t.Errorf("expected serviceName=minimal-service, got %s", pacto.Status.Contract.ServiceName)
	}
	if pacto.Status.Contract.Owner != nil {
		t.Error("expected owner to be nil for empty owner")
	}
	if pacto.Status.Contract.OwnerDisplay != "" {
		t.Error("expected ownerDisplay to be empty for empty owner")
	}
}

func TestPopulateContractStatus_ConfigurationWithSchema(t *testing.T) {
	pacto := &pactov1.Pacto{
		ObjectMeta: metav1.ObjectMeta{Name: "cfg-schema", Namespace: "default"},
	}

	lr := &loader.LoadResult{
		Contract: &contract.Contract{
			Service: contract.Service{Name: "svc", Version: "1.0.0"},
			Configurations: []contract.Configuration{
				{Name: "empty-values", Schema: "cfg.json", Values: map[string]any{}},
			},
		},
		ResolvedRef: "ref",
		BundleFS: fstest.MapFS{
			"cfg.json": &fstest.MapFile{
				Data: []byte(`{"properties":{"key":{"type":"string","default":"value"}}}`),
			},
		},
	}

	r := newReconciler()
	r.populateContractStatus(pacto, lr, nil)

	if len(pacto.Status.Configurations) != 1 {
		t.Fatalf("expected 1 configuration, got %d", len(pacto.Status.Configurations))
	}
	cfg := pacto.Status.Configurations[0]
	if len(cfg.Properties) == 0 {
		t.Error("expected properties to be populated from schema when values are empty")
	}
}

// A contract with more unverified facets than the CRD allows must not get its status write rejected.
func TestCapUnverified(t *testing.T) {
	paths := make([]string, 0, maxUnverified+10)
	for i := range maxUnverified + 10 {
		paths = append(paths, fmt.Sprintf("interfaces[name=i%04d].type", i))
	}
	got := capUnverified(paths)
	if len(got) != maxUnverified || !slices.IsSorted(got) || got[0] != paths[0] {
		t.Fatalf("capUnverified kept %d paths (sorted=%v), want the first %d", len(got), slices.IsSorted(got), maxUnverified)
	}
	if got := capUnverified(paths[:3]); len(got) != 3 {
		t.Fatalf("short list changed: %v", got)
	}
}
