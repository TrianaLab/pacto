package catalog

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/block"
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
	paths, _ := filepath.Glob(filepath.Join(tree, "crossplane", "*", "composition-*.yaml"))
	if len(paths) == 0 {
		t.Fatal("no starter composition found")
	}
	for _, p := range paths {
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
