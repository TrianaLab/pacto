package controller

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/goldentest"
)

// TestPlatformInstallRefusalsGolden (452-R1, operator-16) pins the message
// helm template --debug fails with for every platform.<product>.install the
// chart refuses: under scope namespace, outside profile platform and, for a
// product installed through Flux, with no Flux. The refusals of a product
// already installed need a live cluster and stay with the chart unit tests.
func TestPlatformInstallRefusalsGolden(t *testing.T) {
	helm, err := exec.LookPath("helm")
	if err != nil {
		t.Skip("helm not on PATH")
	}
	chart := filepath.Join("..", "..", "charts", "pacto-operator")
	// helm reads the chart in a child process the test cache cannot see.
	_, _ = os.ReadFile(filepath.Join(chart, "templates", "_helpers.tpl"))
	scoped := []string{"--set", "scope=namespace", "--set", "controller.watchNamespaces={payments}"}
	platform := []string{"--set", "profile=platform", "--set", "registry=ghcr.io/acme",
		"--api-versions", "admissionregistration.k8s.io/v1/ValidatingAdmissionPolicy"}
	got := map[string]string{}
	for _, key := range []string{"flux", "gateway", "certManager", "externalDNS", "crossplane"} {
		install := []string{"--set", "platform." + key + ".install=true"}
		// external-dns needs a provider and the allowed domains under platform.
		dns := []string{"--set", "platform.externalDNS.provider=aws", "--set", "platform.allowed.domains={acme.example}"}
		for name, values := range map[string][]string{
			"scoped":       append(append(append(append([]string{}, scoped...), platform...), install...), dns...),
			"not platform": append([]string{"--set", "profile=govern"}, install...),
			"no flux":      append(append(append([]string{}, platform...), install...), dns...),
		} {
			args := append([]string{"template", "d", chart, "-n", "pacto-system", "--debug"}, values...)
			var stderr bytes.Buffer
			cmd := exec.CommandContext(t.Context(), helm, args...)
			cmd.Stderr, cmd.Stdout = &stderr, nil
			msg := "renders"
			if cmd.Run() != nil {
				msg = stderr.String()
				if i := strings.Index(msg, "Error: "); i >= 0 {
					msg = msg[i:]
				}
				msg = strings.TrimSpace(strings.SplitN(msg, "\n", 2)[0])
			}
			got[key+" / "+name] = msg
		}
	}
	goldentest.Assert(t, "testdata/platform-install-refusals.json", got)
}
