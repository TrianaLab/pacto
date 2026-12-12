/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package main

import (
	"strings"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/manager"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/adoptdecl"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/agentaccess"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/settings"
)

// TestAddSettings: the settings reconciler runs inside the chart with a
// registry, verifying under the delivery policy when one is named; a bad
// registry stops the operator.
func TestAddSettings(t *testing.T) {
	isSettings := func(r manager.Runnable) bool { _, ok := r.(*settings.Reconciler); return ok }
	for name, o := range map[string]options{"no registry": {}, "outside the chart": {registry: "registry.example/acme"}} {
		mgr := newFakeManager()
		deployment := map[string]string{"no registry": "pacto-operator"}[name]
		if err := addSettings(mgr, &o, "pacto", deployment, nil); err != nil || mgr.has(isSettings) {
			t.Errorf("%s: %v", name, err)
		}
	}
	mgr := newFakeManager()
	o := &options{registry: "registry.example/acme", deliveryPolicyConfigMap: "pacto/policy"}
	if err := addSettings(mgr, o, "pacto", "pacto-operator", nil); err != nil || !mgr.has(isSettings) {
		t.Fatal(err)
	}
	if r := mgr.added[0].(*settings.Reconciler); r.Policy == nil || r.Deployment != "pacto-operator" {
		t.Fatalf("%+v", r)
	}
	err := addSettings(newFakeManager(), &options{registry: "Not A Registry"}, "pacto", "pacto-operator", nil)
	if err == nil || !strings.Contains(err.Error(), "settings repository") {
		t.Fatal(err)
	}
}

// TestAddAgentAccess: the agent-access reconciler runs inside the chart with
// a registry and a profile that writes, verifying under the delivery policy
// when one is named; a bad registry stops the operator.
func TestAddAgentAccess(t *testing.T) {
	isAgentAccess := func(r manager.Runnable) bool { _, ok := r.(*agentaccess.Reconciler); return ok }
	for name, tc := range map[string]struct {
		o          options
		deployment string
	}{
		"no registry":       {options{}, "pacto-operator"},
		"outside the chart": {options{registry: "registry.example/acme"}, ""},
		"profile observe":   {options{registry: "registry.example/acme", profiles: []string{"observe"}}, "pacto-operator"},
		"namespace scope":   {options{registry: "registry.example/acme", namespaces: []string{"payments"}}, "pacto-operator"},
	} {
		mgr := newFakeManager()
		if err := addAgentAccess(mgr, &tc.o, "pacto", tc.deployment, nil); err != nil || mgr.has(isAgentAccess) {
			t.Errorf("%s: %v", name, err)
		}
	}
	mgr := newFakeManager()
	o := &options{registry: "registry.example/acme", deliveryPolicyConfigMap: "pacto/policy"}
	if err := addAgentAccess(mgr, o, "pacto", "pacto-operator", nil); err != nil || !mgr.has(isAgentAccess) {
		t.Fatal(err)
	}
	if r := mgr.added[0].(*agentaccess.Reconciler); r.Policy == nil || r.Role() != "pacto-operator-agent-read" {
		t.Fatalf("%+v", r)
	}
	err := addAgentAccess(newFakeManager(), &options{registry: "Not A Registry"}, "pacto", "pacto-operator", nil)
	if err == nil || !strings.Contains(err.Error(), "agent-access repository") {
		t.Fatal(err)
	}
}

// TestAddAdoptions: the adoption declarations apply inside the chart with a
// registry, a profile that writes and the whole cluster watched; a bad
// registry stops the operator.
func TestAddAdoptions(t *testing.T) {
	isAdoptions := func(r manager.Runnable) bool { _, ok := r.(*adoptdecl.Reconciler); return ok }
	reg := "registry.example/acme"
	for name, tc := range map[string]struct {
		o          options
		deployment string
	}{
		"no registry":       {options{}, "pacto-operator"},
		"outside the chart": {options{registry: reg}, ""},
		"profile observe":   {options{registry: reg, profiles: []string{"observe"}}, "pacto-operator"},
		"namespaces":        {options{registry: reg, namespaces: []string{"a"}}, "pacto-operator"},
	} {
		mgr := newFakeManager()
		if err := addAdoptions(mgr, &tc.o, "pacto", tc.deployment, nil); err != nil || mgr.has(isAdoptions) {
			t.Errorf("%s: %v", name, err)
		}
	}
	mgr := newFakeManager()
	o := &options{registry: reg, deliveryPolicyConfigMap: "pacto/policy"}
	if err := addAdoptions(mgr, o, "pacto", "pacto-operator", nil); err != nil || !mgr.has(isAdoptions) {
		t.Fatal(err)
	}
	r := mgr.added[0].(*adoptdecl.Reconciler)
	if r.Policy == nil || r.Tags == nil || r.Fetch == nil {
		t.Fatalf("%+v", r)
	}
	err := addAdoptions(newFakeManager(), &options{registry: "Not A Registry"}, "pacto", "pacto-operator", nil)
	if err == nil || !strings.Contains(err.Error(), "adoptions repository") {
		t.Fatal(err)
	}
}
