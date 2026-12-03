package architecture

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"
)

// TestSelfContractsStateTheProbes: the operator's and the promoter's own
// contracts state the probe and metrics paths controller-runtime serves
// for them, and each binary registers both probes; the CI validates every
// contract under pactos/.
func TestSelfContractsStateTheProbes(t *testing.T) {
	for name, main := range map[string]string{
		"pacto-operator": "integrations/kubernetes/cmd/main.go",
		"pacto-promoter": "integrations/kubernetes/cmd/delivery/main.go",
	} {
		var spec struct {
			Paths map[string]any `json:"paths"`
		}
		if err := json.Unmarshal([]byte(readRepoFile(t, "pactos", name, "interfaces", "openapi.json")), &spec); err != nil {
			t.Fatal(err)
		}
		if got := slices.Sorted(maps.Keys(spec.Paths)); !slices.Equal(got, []string{"/healthz", "/metrics", "/readyz"}) {
			t.Errorf("%s states %v", name, got)
		}
		src := readRepoFile(t, main)
		for _, probe := range []string{`AddHealthzCheck("healthz"`, `AddReadyzCheck("readyz"`} {
			if !strings.Contains(src, probe) {
				t.Errorf("%s registers no %s", main, probe)
			}
		}
	}
	if wf := readRepoFile(t, ".github", "workflows", "pacto.yml"); !strings.Contains(wf, "for d in pactos/*/") {
		t.Error("the pacto workflow validates only some contracts under pactos/")
	}
}
