// Package adapterkit runs the conformance kit's static leg as a test: any
// adapter bundle and the interface it implements can run Run. It is
// importable (no build tag), as tests/provideradapter is, so a catalog or
// a brownfield adapter's own module runs it over its bundles.
package adapterkit

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/adapterkit"
	"github.com/trianalab/pacto/v4/pkg/contract"
)

// Load reads the bundle folder dir as the kit reads a published bundle,
// read at ref and signed by signer.
func Load(t *testing.T, dir, ref, signer string) adapterkit.Bundle {
	t.Helper()
	files := map[string][]byte{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		files[filepath.ToSlash(rel)], err = os.ReadFile(p)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	c, err := contract.Parse(bytes.NewReader(files["pacto.yaml"]))
	if err != nil {
		t.Fatalf("%s: %v", dir, err)
	}
	return adapterkit.Bundle{Ref: ref, Contract: c, Files: files, Signer: signer}
}

// Run checks that adapter implements iface: the static leg refuses
// nothing, names the interface's identity, digests the core and the
// adapter, and the adapter serves at least one class.
func Run(t *testing.T, iface, adapter adapterkit.Bundle) adapterkit.Report {
	t.Helper()
	r := adapterkit.Static(iface, adapter)
	for _, re := range r.Refusals {
		t.Errorf("%s at %s: %s", re.Code, re.Path, re.Message)
	}
	switch {
	case r.Interface.Slug != iface.Contract.Service.Name || r.Interface.Signer != iface.Signer:
		t.Errorf("interface identity %+v, want %s signed by %s", r.Interface, iface.Contract.Service.Name, iface.Signer)
	case r.Core == "" || r.Adapter == "":
		t.Errorf("no canonical digest: core %q, adapter %q", r.Core, r.Adapter)
	case len(r.Serves) == 0:
		t.Error("the adapter serves no class")
	}
	return r
}
