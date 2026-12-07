package admission

import (
	"bytes"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/goldentest"
)

// TestAdmissionPolicyTemplatesGolden (452-R1, operator-12) pins, byte for
// byte, the helm template output of every admission policy and binding the
// chart renders, under the value sets that reach each branch: Flux, Argo CD
// and the recorder; profile platform with environments, where the promoter
// creates its appliers; and the gates beside delivery. Moving a block into a
// named template must change none of it.
// docBlankLines is the blank lines before a document separator or the end:
// helm 4.0 drops them and 4.3 keeps them, and CI installs the latest helm.
var docBlankLines = regexp.MustCompile(`\n{2,}(---\n|$)`)

func TestAdmissionPolicyTemplatesGolden(t *testing.T) {
	if _, err := exec.LookPath("helm"); err != nil {
		t.Skip("helm is not installed")
	}
	// helm reads the chart in a child process the test cache cannot see:
	// reading it here makes a chart edit rerun the test.
	chart := filepath.Join("..", "..", "charts", "pacto-operator")
	if err := filepath.WalkDir(chart, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			_, err = os.ReadFile(path)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	const vap = "admissionregistration.k8s.io/v1/ValidatingAdmissionPolicy"
	delivery := []string{"--set", "delivery.enabled=true", "--set", "delivery.argocd.enabled=true",
		"--set", "delivery.flux.enabled=true", "--set", "delivery.recorder.enabled=true",
		"--set", "delivery.recorder.streamsRepository=reg.example/streams", "--set", "delivery.recorder.signing.kms=awskms://k",
		"--set", "delivery.publishers.trustedRoot=trusted-root-json", "--api-versions", vap}
	for _, v := range []struct {
		golden string
		args   []string
	}{
		{"admission-delivery.yaml", append([]string{"-s", "templates/delivery/admission.yaml"}, delivery...)},
		{"admission-delivery-platform.yaml", append([]string{"-s", "templates/delivery/admission.yaml",
			"--set", "profile=platform", "--set", "registry=reg.example", "--set", "delivery.environments.enabled=true"}, delivery...)},
		{"admission-gates.yaml", []string{"-s", "templates/adoption-flux-admission.yaml", "-s", "templates/nodeagent-admission.yaml",
			"-s", "templates/idp/producer-installer-admission.yaml",
			"--set", "adoption.flux.gate=true", "--set", "profile=platform", "--set", "registry=reg.example",
			"--set", "nodeAgent.enabled=true", "--set", "delivery.enabled=true", "--api-versions", vap}},
	} {
		t.Run(v.golden, func(t *testing.T) {
			args := append([]string{"template", "d", chart, "-n", "pacto-system"}, v.args...)
			cmd := exec.CommandContext(t.Context(), "helm", args...)
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("helm template: %v: %s", err, stderr.String())
			}
			out = docBlankLines.ReplaceAll(out, []byte("\n$1"))
			path := filepath.Join("testdata", v.golden)
			if os.Getenv(goldentest.UpdateEnv) == "1" {
				if err := os.WriteFile(path, out, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(want, out) {
				t.Errorf("%s drifted from its golden (%s=1 rewrites it)", path, goldentest.UpdateEnv)
			}
		})
	}
}
