package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestOpenTelemetryOperatorFiltersPactoLabels (environment-offerings-fullstack):
// the observability composition labels the OpenTelemetryCollector with the
// labelling contract, and the OpenTelemetry Operator copies a collector's
// labels onto its pods. Only Pacto's placement of a service may set
// pacto.trianalab.io/service or a to.pacto.trianalab.io/ label on a pod (the
// pod-labels admission policy), so the collector's Deployment was refused and
// Observability never turned Ready. Every install of the operator, in a kind
// harness or scenario and in the adapter's setup docs, filters both away.
func TestOpenTelemetryOperatorFiltersPactoLabels(t *testing.T) {
	var files []string
	_ = filepath.WalkDir("..", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && (strings.HasSuffix(p, ".sh") || strings.HasSuffix(p, ".yaml")) {
			files = append(files, p)
		}
		return err
	})
	files = append(files, "../../../../catalog/starter/adapters/observability/otel-collector/docs/setup/generic.md")
	installs := 0
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		s := string(b)
		if !strings.Contains(s, "install opentelemetry-operator") && !strings.Contains(s, "install, opentelemetry-operator") && !strings.Contains(s, "opentelemetry-operator/releases/download") {
			continue
		}
		installs++
		for _, want := range []string{"--labels-filter=pacto.trianalab.io/service", "--labels-filter=to.pacto.trianalab.io/*"} {
			if !strings.Contains(s, want) {
				t.Errorf("%s installs the OpenTelemetry Operator without %s", f, want)
			}
		}
	}
	if installs < 4 {
		t.Fatalf("found %d installs of the OpenTelemetry Operator, want every one", installs)
	}
}
