/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package controller

import (
	"bytes"
	"errors"
	"io"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

type renderedRole struct {
	Kind     string `yaml:"kind"`
	Metadata struct {
		Name string `yaml:"name"`
	} `yaml:"metadata"`
	Rules []struct {
		APIGroups     []string `yaml:"apiGroups"`
		Resources     []string `yaml:"resources"`
		Verbs         []string `yaml:"verbs"`
		ResourceNames []string `yaml:"resourceNames"`
	} `yaml:"rules"`
}

// TestIdpInstallsRBACIsNarrow renders the chart with every platform install on and
// checks the roles they add: no wildcard anywhere, the operator patches only
// the GatewayClasses pacto, pacto-internal and pacto-models, and the installer holds no `*`
// verb on `*` resources.
func TestIdpInstallsRBACIsNarrow(t *testing.T) {
	helm, err := exec.LookPath("helm")
	if err != nil {
		t.Skip("helm not on PATH")
	}
	out, err := exec.Command(helm, "template", "pacto", "../../charts/pacto-operator", "-n", "pacto",
		"--api-versions", "admissionregistration.k8s.io/v1/ValidatingAdmissionPolicy",
		"--set", "profile=platform", "--set", "platform.flux.install=true",
		"--set", "platform.gateway.install=true", "--set", "platform.certManager.install=true",
		"--set", "platform.externalDNS.install=true", "--set", "platform.externalDNS.provider=aws",
		"--set", "platform.allowed.domains={apps.acme.io}").Output()
	if err != nil {
		t.Fatalf("helm template: %v", err)
	}
	seen := map[string]bool{}
	for _, r := range decodeRenderedRoles(t, out) {
		if (r.Kind != "Role" && r.Kind != "ClusterRole") || !strings.Contains(r.Metadata.Name, "-idp-install") &&
			!strings.HasSuffix(r.Metadata.Name, "-idp-gatewayclasses") {
			continue
		}
		seen[r.Metadata.Name] = true
		checkIdpRoleRules(t, r)
	}
	for _, want := range []string{"pacto-pacto-operator-idp-installer", "pacto-pacto-operator-idp-installs",
		"pacto-pacto-operator-idp-gatewayclasses"} {
		if !seen[want] {
			t.Errorf("no role %s rendered", want)
		}
	}
}

// decodeRenderedRoles decodes every document of a helm render as a renderedRole.
func decodeRenderedRoles(t *testing.T, out []byte) []renderedRole {
	t.Helper()
	var roles []renderedRole
	dec := yaml.NewDecoder(bytes.NewReader(out))
	for {
		var r renderedRole
		err := dec.Decode(&r)
		if errors.Is(err, io.EOF) {
			return roles
		}
		if err != nil {
			t.Fatal(err)
		}
		roles = append(roles, r)
	}
}

// checkIdpRoleRules fails on a wildcard in any rule of r and on a GatewayClasses patch beyond
// pacto, pacto-internal and pacto-models.
func checkIdpRoleRules(t *testing.T, r renderedRole) {
	t.Helper()
	for _, rule := range r.Rules {
		for _, list := range [][]string{rule.APIGroups, rule.Resources, rule.Verbs} {
			if slices.Contains(list, "*") {
				t.Errorf("%s %s has a wildcard: %+v", r.Kind, r.Metadata.Name, rule)
			}
		}
		if slices.Contains(rule.Resources, "gatewayclasses") && !slices.Equal(rule.Verbs, []string{"create"}) &&
			!slices.Equal(rule.ResourceNames, []string{"pacto", "pacto-internal", "pacto-models"}) {
			t.Errorf("%s patches GatewayClasses beyond pacto, pacto-internal and pacto-models: %+v", r.Metadata.Name, rule)
		}
	}
}
