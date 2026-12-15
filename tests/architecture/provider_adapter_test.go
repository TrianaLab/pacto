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
	operatorRoot + "internal/settingsdecl",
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

// The producer installer holds the only install right (KB-S5-2), so it is
// kept as narrow as the adapter: the core's exported packages, its own
// rules and the installation key reader, never the promoter, the
// controllers, the Evidence Server, the operator's API types or the core's
// internals.
var installerOperatorPkgs = []string{
	operatorRoot + "internal/producerinstaller",
	operatorRoot + "internal/installkey",
	operatorRoot + "cmd/producer-installer",
}

func TestProducerInstallerImportsOnlyPublicSeams(t *testing.T) {
	cmd := exec.Command("go", "list", "-deps", "./cmd/producer-installer", "./internal/producerinstaller")
	cmd.Dir = "../../integrations/kubernetes"
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, out)
	}
	deps := strings.Fields(string(out))
	if !slices.Contains(deps, operatorRoot+"internal/producerinstaller") {
		t.Fatalf("go list did not list the installer: %s", out)
	}
	for _, p := range deps {
		switch {
		case !strings.HasPrefix(p, "github.com/trianalab/"):
		case strings.HasPrefix(p, modRoot+"pkg/"):
		case slices.Contains(installerOperatorPkgs, p):
		default:
			t.Errorf("the producer installer reaches %s: it may use only %spkg/... and %v", p, modRoot, installerOperatorPkgs)
		}
	}
}
