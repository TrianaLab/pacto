package catalog

import (
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/trianalab/pacto/v4/cmd/gencatalogpack/catalogsrc"
	"github.com/trianalab/pacto/v4/pkg/adapterkit"
	"github.com/trianalab/pacto/v4/pkg/catalogpack"
	kit "github.com/trianalab/pacto/v4/tests/adapterkit"
)

// TestStarterAdaptersPassTheKit: every starter adapter passes the static
// leg of the conformance kit against the interface it implements, read
// from the tree, and, built into the pack, the render leg through the
// crossplane render: each core-only fixture of its interface, the
// all-extensions one and the seeded one, with its platform values and the
// installation objects it reads.
func TestStarterAdaptersPassTheKit(t *testing.T) {
	s := source(t)
	adapters := entries(s, catalogpack.KindAdapter)
	if len(adapters) == 0 {
		t.Fatal("the tree holds no adapter")
	}
	for _, a := range adapters {
		iface := kit.Load(t, filepath.Join(tree, "interfaces", a.Interface), "", "pacto release")
		r := kit.Run(t, iface, kit.Load(t, filepath.Join(tree, a.Path), "", ""))
		t.Logf("%s serves %v, guarantees %v", a.Name, r.Serves, r.Guarantees)
	}

	// No skip: CI provides the renderer, and a run without one is no proof.
	if _, err := exec.LookPath("crossplane"); err != nil {
		t.Fatal("crossplane render needs a renderer: put the crossplane CLI on PATH and run a Docker daemon")
	}
	built, err := s.Build(t.Context(), "registry.test/acme", "1.2.0", t.TempDir(), fakeXpkg)
	if err != nil {
		t.Fatal(err)
	}
	proofs, err := built.Proofs(t.Context(), s, catalogsrc.CrossplaneCLI)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range adapters {
		p, ok := proofs[a.Name]
		if ok && p.Render == "" {
			t.Fatalf("crossplane render needs a renderer: %s rendered nothing (is a Docker daemon running?)", a.Name)
		}
		if !ok || p.Render != adapterkit.ResultPassed || len(p.Serves) == 0 {
			t.Errorf("%s: proof %+v", a.Name, p)
		}
	}
	if len(proofs) != len(adapters) {
		t.Errorf("%d proofs for %d adapters", len(proofs), len(adapters))
	}
}
