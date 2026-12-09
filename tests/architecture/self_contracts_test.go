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
// for them, and each binary registers both probes (healthz through
// managerx.New, which builds every binary's manager); the CI validates every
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
		if !strings.Contains(src, `AddReadyzCheck("readyz"`) {
			t.Errorf("%s registers no readyz probe", main)
		}
		if !strings.Contains(src, "managerx.New(") {
			t.Errorf("%s builds its manager outside managerx.New, which registers the healthz probe", main)
		}
	}
	if !strings.Contains(readRepoFile(t, "integrations", "kubernetes", "internal", "managerx", "manager.go"), `AddHealthzCheck("healthz"`) {
		t.Error("managerx.New registers no healthz probe")
	}
	if wf := readRepoFile(t, ".github", "workflows", "pacto.yml"); !strings.Contains(wf, "for d in pactos/*/") {
		t.Error("the pacto workflow validates only some contracts under pactos/")
	}
}
