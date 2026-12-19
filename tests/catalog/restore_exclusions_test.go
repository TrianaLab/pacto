package catalog

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"

	"gopkg.in/yaml.v3"
)

// TestVeleroRestoreExcludesPactoKinds: a Velero Restore never writes what
// Pacto writes from published versions (admission refuses Velero as its
// writer and the restore ends PartiallyFailed), so both velero compositions
// exclude every kind of the Pacto groups: each catalog XRD and each
// operator CRD.
func TestVeleroRestoreExcludesPactoKinds(t *testing.T) {
	var want []string
	xrds, _ := filepath.Glob(filepath.Join(tree, "interfaces", "*", "crossplane", "xrd.yaml"))
	crds, _ := filepath.Glob("../../integrations/kubernetes/config/crd/bases/*.yaml")
	if len(xrds) == 0 || len(crds) == 0 {
		t.Fatalf("no XRDs (%d) or CRDs (%d) found", len(xrds), len(crds))
	}
	for _, f := range append(xrds, crds...) {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Metadata struct{ Name string } `yaml:"metadata"`
		}
		if err := yaml.Unmarshal(b, &doc); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if !slices.Contains(want, doc.Metadata.Name) {
			want = append(want, doc.Metadata.Name)
		}
	}
	item := regexp.MustCompile(`(?m)^\s+- ([a-z]+\.(?:[a-z]+\.)?pacto\.trianalab\.io)$`)
	for _, f := range []string{"crossplane/backup/composition-velero.yaml", "adapters/backup/velero/crossplane/composition-backup-velero.yaml"} {
		b, err := os.ReadFile(filepath.Join(tree, f))
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, m := range item.FindAllStringSubmatch(string(b), -1) {
			got = append(got, m[1])
		}
		for _, w := range want {
			if !slices.Contains(got, w) {
				t.Errorf("%s: the Velero Restore does not exclude %s", f, w)
			}
		}
	}
}
