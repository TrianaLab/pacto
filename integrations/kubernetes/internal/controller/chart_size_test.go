/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package controller

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// helmReleaseBudget is under Helm's 1 MiB release Secret limit, with room for
// the release record's own fields.
const helmReleaseBudget = 900 << 10

// TestChartReleaseFitsHelmLimit packages the chart and renders it with every
// platform install on, and checks that base64(gzip(chart archive + manifest)) stays
// under the budget. The release Secret stores the templates and files/ (the
// vendored Flux and Crossplane payloads) as well as the manifest, gzipped and
// base64-encoded.
func TestChartReleaseFitsHelmLimit(t *testing.T) {
	helm, err := exec.LookPath("helm")
	if err != nil {
		t.Skip("helm not on PATH")
	}
	dir := t.TempDir()
	chart := "../../charts/pacto-operator"
	if out, err := exec.Command(helm, "package", chart, "-d", dir).CombinedOutput(); err != nil {
		t.Fatalf("helm package: %v\n%s", err, out)
	}
	manifest, err := exec.Command(helm, "template", "pacto", chart, "-n", "pacto",
		"--api-versions", "admissionregistration.k8s.io/v1/ValidatingAdmissionPolicy",
		"--set", "profile=platform", "--set", "platform.flux.install=true", "--set", "platform.crossplane.install=true",
		"--set", "platform.gateway.install=true", "--set", "platform.certManager.install=true").Output()
	if err != nil {
		t.Fatalf("helm template: %v", err)
	}
	archives, err := filepath.Glob(filepath.Join(dir, "*.tgz"))
	if err != nil || len(archives) != 1 {
		t.Fatalf("packaged archives: %v %v", archives, err)
	}
	archive, err := os.ReadFile(archives[0])
	if err != nil {
		t.Fatal(err)
	}
	var gz bytes.Buffer
	w, _ := gzip.NewWriterLevel(&gz, gzip.BestCompression)
	_, _ = w.Write(append(archive, manifest...))
	_ = w.Close()
	if size := base64.StdEncoding.EncodedLen(gz.Len()); size >= helmReleaseBudget {
		t.Errorf("the release Secret would hold %d bytes, over the %d byte budget", size, helmReleaseBudget)
	} else {
		t.Logf("release Secret estimate: %d bytes of %d", size, helmReleaseBudget)
	}
}
