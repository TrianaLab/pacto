package architecture

import (
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// The Crossplane adapter is replaceable: any adapter can do its job over the
// same two seams, signed intents in the registry and reports to the Evidence
// Server. So it reaches Pacto only through the core's exported packages and
// three operator packages of its own kind (its rules, the pure XRD mapper and
// the key reader), never the promoter, the controllers, the Evidence Server,
// the operator's API types or the core's internals.
var adapterOperatorPkgs = []string{
	operatorRoot + "internal/crossplaneadapter",
	operatorRoot + "internal/xrdoffering",
	operatorRoot + "internal/installkey",
	operatorRoot + "cmd/crossplane-adapter",
}

func TestCrossplaneAdapterImportsOnlyPublicSeams(t *testing.T) {
	cmd := exec.Command("go", "list", "-deps", "./cmd/crossplane-adapter", "./internal/crossplaneadapter")
	cmd.Dir = "../../integrations/kubernetes"
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, out)
	}
	deps := strings.Fields(string(out))
	if !slices.Contains(deps, operatorRoot+"internal/crossplaneadapter") {
		t.Fatalf("go list did not list the adapter: %s", out)
	}
	for _, p := range deps {
		switch {
		case !strings.HasPrefix(p, "github.com/trianalab/"):
		case strings.HasPrefix(p, modRoot+"pkg/"):
		case slices.Contains(adapterOperatorPkgs, p):
		default:
			t.Errorf("the Crossplane adapter reaches %s: it may use only %spkg/... and %v", p, modRoot, adapterOperatorPkgs)
		}
	}
}
