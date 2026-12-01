/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package controller

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// vendoredUpstreamRBAC is the explicit allowlist of the upstream RBAC the chart renders from
// files/<product>/rbac.yaml (templates/idp/upstream-rbac.yaml, hack/vendor-idp-rbac.sh). It lives
// in files/, so TestNoRenderGrantsImpersonate and TestNoClusterRoleGrantsSecrets, which read only
// templates/, never see it; this is what holds it instead. cert-manager's ClusterRoles grant Secrets
// cluster-wide, and they are bound only to cert-manager's own ServiceAccounts, never to an account of
// Pacto's. The version pins the review: a bump of files/<product>/VERSION fails here until someone
// reads the new roles and updates the entry.
var vendoredUpstreamRBAC = map[string]struct {
	version  string
	subjects []string // kind/namespace/name of every binding subject
}{
	"envoy-gateway": {"v1.10.0", []string{
		"ServiceAccount/envoy-gateway-system/envoy-gateway",
		"ServiceAccount/envoy-gateway-system/envoy-gateway-gateway-helm-certgen",
	}},
	"cert-manager": {"v1.21.3", []string{
		"ServiceAccount/cert-manager/cert-manager",
		"ServiceAccount/cert-manager/cert-manager-cainjector",
		"ServiceAccount/cert-manager/cert-manager-startupapicheck",
		"ServiceAccount/cert-manager/cert-manager-webhook",
	}},
	"external-dns": {"1.24.0", []string{
		"ServiceAccount/external-dns/external-dns",
	}},
}

// TestVendoredUpstreamRBAC checks each vendored file against its pin: rbac.yaml matches the sha256
// VERSION lists (no hand edit), VERSION names the allowlisted chart version, the file holds only
// rbac.authorization.k8s.io kinds with no hook annotation, no role grants impersonate, escalate, bind
// or `*`, and every binding subject is an allowlisted upstream ServiceAccount.
func TestVendoredUpstreamRBAC(t *testing.T) {
	tpl, err := os.ReadFile(chartTemplates + "idp/upstream-rbac.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for product, want := range vendoredUpstreamRBAC {
		dir := "../../charts/pacto-operator/files/" + product + "/"
		version, err := os.ReadFile(dir + "VERSION")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(version), "version: "+want.version+"\n") {
			t.Errorf("%s: files/%s/VERSION is not version %s: review the new roles, then update vendoredUpstreamRBAC", product, product, want.version)
		}
		data, err := os.ReadFile(dir + "rbac.yaml")
		if err != nil {
			t.Fatal(err)
		}
		if line := fmt.Sprintf("%x  rbac.yaml\n", sha256.Sum256(data)); !strings.Contains(string(version), line) {
			t.Errorf("%s: rbac.yaml differs from its sha256 in VERSION: never edit it, rerun hack/vendor-%s.sh", product, product)
		}
		if !strings.Contains(string(tpl), `"`+product+`"`) {
			t.Errorf("templates/idp/upstream-rbac.yaml does not render %s", product)
		}
		if bytes.Contains(data, []byte("helm.sh/hook")) {
			t.Errorf("%s: a vendored object keeps a Helm hook annotation: it would be a hook of the Pacto release", product)
		}
		checkUpstreamDocs(t, product, data, want.subjects)
	}
	// The external-dns ClusterRole follows its sources: the vendored render's must be the chart's.
	helpers, err := os.ReadFile(chartTemplates + "_helpers.tpl")
	if err != nil {
		t.Fatal(err)
	}
	script, err := os.ReadFile("../../hack/vendor-idp-rbac.sh")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(helpers, []byte(`"sources" (list "gateway-httproute" "crd")`)) ||
		!bytes.Contains(script, []byte(`"sources":["gateway-httproute","crd"]`)) {
		t.Error("the external-dns sources in pacto-operator.externalDNSValues and hack/vendor-idp-rbac.sh differ")
	}
}

func checkUpstreamDocs(t *testing.T, product string, data []byte, subjects []string) {
	t.Helper()
	rbacKinds := regexp.MustCompile(`^(Cluster)?Role(Binding)?$`)
	dec := yaml.NewDecoder(bytes.NewReader(data))
	seen := 0
	for {
		var d struct {
			APIVersion string     `yaml:"apiVersion"`
			Kind       string     `yaml:"kind"`
			Rules      []rbacRule `yaml:"rules"`
			Subjects   []struct {
				Kind, Name, Namespace string
			} `yaml:"subjects"`
		}
		if err := dec.Decode(&d); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatalf("%s: parse rbac.yaml: %v", product, err)
		}
		seen++
		if d.APIVersion != "rbac.authorization.k8s.io/v1" || !rbacKinds.MatchString(d.Kind) {
			t.Errorf("%s: rbac.yaml holds a %s %s, only RBAC belongs there", product, d.APIVersion, d.Kind)
		}
		for _, r := range d.Rules {
			for _, v := range r.Verbs {
				if slices.Contains([]string{"impersonate", "escalate", "bind", "*"}, v) {
					t.Errorf("%s: an upstream %s grants %q on %v", product, d.Kind, v, r.Resources)
				}
			}
		}
		for _, s := range d.Subjects {
			if id := s.Kind + "/" + s.Namespace + "/" + s.Name; !slices.Contains(subjects, id) {
				t.Errorf("%s: a vendored binding names %s, which vendoredUpstreamRBAC does not allow", product, id)
			}
		}
	}
	if seen == 0 {
		t.Errorf("%s: rbac.yaml holds no object", product)
	}
}
