package catalog

import (
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
)

// contractLabels are the labelling contract's labels of a block serving
// invoices in staging, as the adapter writes them on an XR.
var contractLabels = block.Labels(block.Block{Name: "route", Version: "1.0.0"}, "invoices", "staging")

// TestCompositionsCopyTheLabellingContract: every starter composition picks
// each key of the labelling contract from the XR and sets it on every
// resource it composes, so what Crossplane creates for a Pacto block reads
// back to that block as the XR does.
func TestCompositionsCopyTheLabellingContract(t *testing.T) {
	t.Parallel()
	for _, p := range compositionFiles(t) {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		s := string(data)
		for _, key := range slices.Sorted(maps.Keys(contractLabels)) {
			if !strings.Contains(s, `"`+key+`"`) {
				t.Errorf("%s picks no %s from the XR", p, key)
			}
		}
		if got, want := strings.Count(s, "labels: {{ toJson $pactoLabels }}"), strings.Count(s, "composition-resource-name:"); got != want {
			t.Errorf("%s labels %d of its %d composed resources", p, got, want)
		}
	}
}

// TestComposedResourcesCarryTheLabellingContract renders a composition and
// reads the labelling contract back from every resource it composes.
func TestComposedResourcesCarryTheLabellingContract(t *testing.T) {
	t.Parallel()
	var l []string
	for _, k := range slices.Sorted(maps.Keys(contractLabels)) {
		l = append(l, k+": '"+contractLabels[k]+"'")
	}
	xr := strings.Replace(routeXR("invoices.apps.acme.io", "internal"), "labels: {pacto.trianalab.io/service: invoices}", "labels: {"+strings.Join(l, ", ")+"}", 1)
	r := render(t, renderCase{pkg: "http-route", composition: "gateway", xr: xr, required: []string{acmeLists}})
	if len(r.all) == 0 {
		t.Fatal("the route composed nothing")
	}
	for _, m := range r.all {
		labels, _ := m["metadata"].(map[string]any)["labels"].(map[string]any)
		for k, v := range contractLabels {
			if labels[k] != v {
				t.Errorf("%v: %s=%v, want %s", m["kind"], k, labels[k], v)
			}
		}
	}
}

// podLabelFields are the composed fields whose labels a controller other
// than Kubernetes' copies onto the pods it makes, or that are a pod
// template: Envoy Gateway's infrastructure, a sandbox's podTemplate,
// CloudNativePG's inheritedMetadata, a podMetadata or podLabels, and a
// workload's template.
var podLabelFields = regexp.MustCompile(`^(\s*)(infrastructure|podTemplate|inheritedMetadata|podMetadata|podLabels|template):(.*)$`)

// peerLabel is what writes a NetworkPolicy peer label (pacto.trianalab.io/service
// or a to.pacto.trianalab.io/ label): the key itself or the whole labelling contract.
var peerLabel = regexp.MustCompile(`pacto\.trianalab\.io/service|to\.pacto\.trianalab\.io/|toJson \$pactoLabels`)

// TestCompositionsLabelNoPodAsAPeer: only Pacto's placement of a service
// sets the NetworkPolicy peer labels on a pod (the pod-labels admission
// policy, SEC-C2-SUPPLY-02), so no starter composition writes one into a
// field whose labels land on pods: the gateway's spec.infrastructure.labels
// carried pacto.trianalab.io/service, and the policy refused Envoy Gateway's
// proxy Deployment (composable-blocks).
func TestCompositionsLabelNoPodAsAPeer(t *testing.T) {
	t.Parallel()
	for _, p := range compositionFiles(t) {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(string(data), "\n")
		for i, l := range lines {
			m := podLabelFields.FindStringSubmatch(l)
			if m == nil || (m[2] == "template" && strings.TrimSpace(m[3]) == "|") {
				continue // the go-templating input's template: | is no field
			}
			block := []string{m[3]}
			for _, next := range lines[i+1:] {
				if strings.TrimSpace(next) != "" && len(next)-len(strings.TrimLeft(next, " ")) <= len(m[1]) {
					break
				}
				block = append(block, next)
			}
			if hit := peerLabel.FindString(strings.Join(block, "\n")); hit != "" {
				t.Errorf("%s:%d: %s carries %s onto pods", p, i+1, m[2], hit)
			}
		}
	}
}
