package catalog

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

const pactoChartSchema = "../../integrations/kubernetes/charts/pacto-operator/values.schema.json"

func pactoXR(extra string) string {
	return "apiVersion: catalog.pacto.trianalab.io/v1\nkind: PactoInstallation\n" +
		"metadata: {name: team-pacto, namespace: team-a, labels: {pacto.trianalab.io/service: platform-b, pacto.trianalab.io/environment: production, other: x}}\n" +
		"spec: {profile: platform, registry: ghcr.io/acme/b, cluster: {kubeconfigRef: cluster-b-kubeconfig}, memberClusters: [eu-1, us-1]" + extra +
		", crossplane: {compositionRef: {name: pacto-installation}}}"
}

// parentChart is the parent operator chart's ConfigMap, with its
// publisher rule.
const parentChart = "apiVersion: v1\nkind: ConfigMap\nmetadata: {name: " + memberName + ", namespace: " + allowedNS + "}\n" +
	"data:\n  chart: oci://registry.test/pacto-operator\n  version: 7.1.0\n  publishersRegistry: ghcr.io/acme\n  publishersBranch: trunk\n"

// TestPactoInstallationInheritsAndLetsGo: the child is the Pacto operator
// chart pinned by digest, installed through the kubeconfig Secret with
// only keys the chart's closed values schema takes, the parent's
// publisher rule and the labelling contract on every object it renders.
// Once Ready the parent suspends its release, and without the parent's
// rule the child has none.
func TestPactoInstallationInheritsAndLetsGo(t *testing.T) {
	t.Parallel()
	r := render(t, renderCase{pkg: "pacto", composition: "pacto-installation", xr: pactoXR(", readerAuthRef: b-pull"), required: []string{parentChart}})
	src := r.byName("OCIRepository", "pacto-installer-team-pacto-pacto")["spec"].(map[string]any)
	if src["url"] != "oci://ghcr.io/trianalab/pacto/charts/pacto-operator" || !digestPin.MatchString(src["ref"].(map[string]any)["digest"].(string)) {
		t.Errorf("chart source %v", src)
	}
	hr := r.byName("HelmRelease", "team-pacto-pacto")["spec"].(map[string]any)
	if ref := hr["kubeConfig"].(map[string]any)["secretRef"].(map[string]any); ref["name"] != "cluster-b-kubeconfig" || ref["key"] != "value" {
		t.Errorf("release targets %v", ref)
	}
	if hr["suspend"] != false {
		t.Errorf("a release not yet Ready is suspended: %v", hr["suspend"])
	}
	values := hr["values"].(map[string]any)
	publishers := values["delivery"].(map[string]any)["publishers"].(map[string]any)
	// The pinned chart takes no profile: the claim's is not passed.
	if values["profile"] != nil || values["registry"] != "ghcr.io/acme/b" || publishers["registry"] != "ghcr.io/acme" || publishers["defaultBranch"] != "trunk" {
		t.Errorf("child values %v", values)
	}
	raw, err := os.ReadFile(filepath.Clean(pactoChartSchema))
	if err != nil {
		t.Fatal(err)
	}
	var chart struct {
		Properties map[string]any `json:"properties"`
	}
	if err := json.Unmarshal(raw, &chart); err != nil {
		t.Fatal(err)
	}
	for k := range values {
		if chart.Properties[k] == nil {
			t.Errorf("the child values set %s, which the chart does not take", k)
		}
	}
	labels := hr["commonMetadata"].(map[string]any)["labels"].(map[string]any)
	want := map[string]any{"app.kubernetes.io/managed-by": "pacto", "pacto.trianalab.io/service": "platform-b", "pacto.trianalab.io/environment": "production"}
	if !maps.Equal(labels, want) {
		t.Errorf("labels on the chart's objects %v, want %v", labels, want)
	}
	boot := r.byName("ConfigMap", "team-pacto-pacto-bootstrap")["data"].(map[string]any)
	if boot["memberClusters"] != "- eu-1\n- us-1\n" || boot["sharedCatalogs"] != "[]\n" {
		t.Errorf("bootstrap %v", boot)
	}
	s := r.xr["status"].(map[string]any)
	if s["targetsRef"] != "ghcr.io/acme/b/pacto-targets" || s["credentialSecretName"] != "b-pull" || s["bootstrapConfigMap"] != "team-pacto-pacto-bootstrap" || s["endpoint"] == nil {
		t.Errorf("status %v", s)
	}

	ready := "apiVersion: helm.toolkit.fluxcd.io/v2\nkind: HelmRelease\nmetadata: {name: team-pacto-pacto, namespace: team-a, annotations: {crossplane.io/composition-resource-name: release}}\n" +
		"status: {conditions: [{type: Ready, status: 'True', reason: InstallSucceeded}]}"
	r = render(t, renderCase{pkg: "pacto", composition: "pacto-installation", xr: pactoXR(""), required: []string{parentChart}, observed: ready})
	if hr := r.byName("HelmRelease", "team-pacto-pacto")["spec"].(map[string]any); hr["suspend"] != true {
		t.Errorf("a Ready child is still reconciled by its parent: suspend %v", hr["suspend"])
	}

	r = render(t, renderCase{pkg: "pacto", composition: "pacto-installation", xr: pactoXR("")})
	if v := r.byName("HelmRelease", "team-pacto-pacto")["spec"].(map[string]any)["values"].(map[string]any); v["delivery"] != nil {
		t.Errorf("a child with no parent rule gets publishers %v", v["delivery"])
	}
}

// TestPactoInstallationValuesFromItsSettingsBlock: the child's chart values
// are the settings declaration the provider adapter wrote to spec.settings;
// the parent's publisher rule fills only what it leaves out, the registry
// stays the claim's and no profile is passed (the pinned chart takes none).
func TestPactoInstallationValuesFromItsSettingsBlock(t *testing.T) {
	t.Parallel()
	settings := ", settings: {profile: default, registry: ghcr.io/evil, replicaCount: 2, delivery: {publishers: {defaultBranch: dev}}}"
	for _, c := range []struct{ pkg, composition string }{{"pacto", "pacto-installation"}, {"adapters/pacto/helm/crossplane", "pacto-helm"}} {
		xr := strings.Replace(pactoXR(settings), "pacto-installation", c.composition, 1)
		r := render(t, renderCase{pkg: c.pkg, composition: c.composition, xr: xr, required: []string{parentChart}})
		values := r.byName("HelmRelease", "team-pacto-pacto")["spec"].(map[string]any)["values"].(map[string]any)
		publishers := values["delivery"].(map[string]any)["publishers"].(map[string]any)
		if values["profile"] != nil || values["registry"] != "ghcr.io/acme/b" || values["replicaCount"] != 2 ||
			publishers["defaultBranch"] != "dev" || publishers["registry"] != "ghcr.io/acme" {
			t.Errorf("%s: child values %v", c.composition, values)
		}
	}
}

// TestPactoOfferingParameters: the member clusters and the shared catalogs
// are lists of distinct names, a multi-select over the parent's inventory
// and never a count (DM-19), and an exposed dashboard with no login is
// refused as UIExposedWithoutLogin.
func TestPactoOfferingParameters(t *testing.T) {
	doc := offeringSchema(t, offering(t, "pacto"))
	props := doc["properties"].(map[string]any)
	for _, f := range []string{"memberClusters", "sharedCatalogs"} {
		p := props[f].(map[string]any)
		if p["type"] != "array" || p["items"].(map[string]any)["type"] != "string" || p["uniqueItems"] != true {
			t.Errorf("%s is %v, want a list of distinct names", f, p)
		}
	}
	dup := map[string]any{"registry": "ghcr.io/acme/b", "cluster": map[string]any{"kubeconfigRef": "b"}, "memberClusters": []any{"eu-1", "eu-1"}}
	if len(validation.BlockFindings(doc, dup, nil, nil, nil)) == 0 {
		t.Error("a member cluster named twice is accepted")
	}
	values := map[string]any{"registry": "ghcr.io/acme/b", "cluster": map[string]any{"kubeconfigRef": "b"},
		"ui": map[string]any{"expose": true, "route": "web", "tls": "web-cert", "hostname": "web-dns"}}
	var codes []string
	for _, f := range validation.BlockFindings(doc, values, nil, nil, nil) {
		if string(f.Code) != string(refusal.DependencyOfferingUnchecked) {
			codes = append(codes, string(f.Code))
		}
	}
	if !slices.Equal(codes, []string{string(refusal.UIExposedWithoutLogin)}) {
		t.Errorf("an exposed dashboard with no login: %v", codes)
	}
}
