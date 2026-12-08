package cli

import (
	"testing"

	"k8s.io/apimachinery/pkg/runtime"
	dynamicfake "k8s.io/client-go/dynamic/fake"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/pkg/block"
)

// TestCallerNeedsPerKind (R2.5, go-internal-05) pins, for every block kind,
// what the caller reads beyond the kernel: why it reads the cluster (with and
// without a k8s detection), whether it reads the hub's members and whether
// it reads the installed platform map and gates.
func TestCallerNeedsPerKind(t *testing.T) {
	dyn := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())
	want := map[block.Kind][3]string{
		block.KindProducer:      {"resolving the producer's members", "resolving the producer's members", "joins"},
		block.KindClusterMember: {"reading the hub's members", "reading the hub's members", "joins"},
		block.KindSettings:      {"", "reading who applies the release of k8s:pacto/pacto", ""},
	}
	platform := map[block.Kind]bool{block.KindLadder: true, block.KindPolicy: true, block.KindPlacement: true}
	for _, spec := range block.Kinds() {
		c := block.Change{Kind: spec.Kind, Name: "x"}
		w := want[spec.Kind]
		got := [3]string{clusterNeed(c, app.DeclareRequest{}), clusterNeed(c, app.DeclareRequest{Detected: "k8s:pacto/pacto"}), ""}
		if producerJoins(c, dyn, "zot/acme") != nil {
			got[2] = "joins"
		}
		if got != w {
			t.Errorf("%s: needs %q, want %q", spec.Kind, got, w)
		}
		if g := readsPlatform(c); g != platform[spec.Kind] {
			t.Errorf("%s: reads the platform %v, want %v", spec.Kind, g, platform[spec.Kind])
		}
	}
	// a golden path that names a ladder reads the platform too
	if !readsPlatform(block.Change{Kind: block.KindGoldenPath, Edit: &block.Edit{Values: map[string]any{"ladder": "web"}}}) {
		t.Error("a golden path naming a ladder reads no platform")
	}
}
