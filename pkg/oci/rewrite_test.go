package oci_test

import (
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/oci"
)

const rewriteYAML = `pactoVersion: "2.4"
service:
  name: gp
  version: 1.0.0
dependencies:
  - ref: oci://src.test/x:1.0
    required: true
    compatibility: "^1.0.0"
  - ref: oci://src.test/x:1.0@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
    required: true
    compatibility: "^1.0.0"
`

// A golden path naming both x:1.0 and x:1.0@sha256:... gets each swapped
// whole: the shorter ref is never replaced inside the longer one.
func TestRewriteBundleRefsLongestFirst(t *testing.T) {
	c, err := contract.Parse(strings.NewReader(rewriteYAML))
	if err != nil {
		t.Fatal(err)
	}
	b := &contract.Bundle{Contract: c, RawYAML: []byte(rewriteYAML), FS: fstest.MapFS{
		"pacto.yaml":         {Data: []byte(rewriteYAML)},
		"docs/README.md":     {Data: []byte("hi")},
		"skeletons/go/.keep": {Data: nil},
	}}
	to := "oci://dst.test/x:1.0@sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	got, err := oci.RewriteBundleRefs(b, map[string]string{
		"oci://src.test/x:1.0": to,
		"oci://src.test/x:1.0@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa": to,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range got.Contract.Dependencies {
		if d.Ref != to {
			t.Errorf("dependency ref %q, want %q", d.Ref, to)
		}
	}
	raw, _ := fs.ReadFile(got.FS, "pacto.yaml")
	if string(raw) != string(got.RawYAML) {
		t.Error("pacto.yaml in the FS differs from RawYAML")
	}
	if d, _ := fs.ReadFile(got.FS, "docs/README.md"); string(d) != "hi" {
		t.Errorf("docs/README.md = %q", d)
	}
	if fi, err := fs.Stat(got.FS, "skeletons"); err != nil || !fi.IsDir() {
		t.Errorf("skeletons is not kept as a directory: %v", err)
	}
	same, err := oci.RewriteBundleRefs(b, map[string]string{"oci://other.test/y:1": "z"})
	if err != nil || same != b {
		t.Errorf("a rewrite that swaps nothing returned a new bundle (%v)", err)
	}
}

// A pulled bundle carries no RawYAML: pacto.yaml is read from its FS.
func TestRewriteBundleRefsPulledBundle(t *testing.T) {
	c, _ := contract.Parse(strings.NewReader(rewriteYAML))
	b := &contract.Bundle{Contract: c, FS: fstest.MapFS{"pacto.yaml": {Data: []byte(rewriteYAML)}}}
	got, err := oci.RewriteBundleRefs(b, map[string]string{"oci://src.test/x:1.0": "oci://dst.test/x:2.0"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Contract.Dependencies[0].Ref != "oci://dst.test/x:2.0" {
		t.Errorf("ref %q", got.Contract.Dependencies[0].Ref)
	}
}

// failFS fails to read the file named bad.
type failFS struct {
	fstest.MapFS
	bad string
}

func (f failFS) Open(name string) (fs.File, error) {
	if name == f.bad {
		return nil, fs.ErrPermission
	}
	return f.MapFS.Open(name)
}

func (f failFS) ReadFile(name string) ([]byte, error) {
	if name == f.bad {
		return nil, fs.ErrPermission
	}
	return f.MapFS.ReadFile(name)
}

// A bundle with no pacto.yaml, a swap that leaves no contract and a file
// that cannot be copied are each an error.
func TestRewriteBundleRefsErrors(t *testing.T) {
	c, _ := contract.Parse(strings.NewReader(rewriteYAML))
	swap := map[string]string{"oci://src.test/x:1.0": "oci://dst.test/x:2.0"}
	if _, err := oci.RewriteBundleRefs(&contract.Bundle{Contract: c, FS: fstest.MapFS{}}, swap); err == nil {
		t.Error("no pacto.yaml was read")
	}
	b := &contract.Bundle{Contract: c, RawYAML: []byte(rewriteYAML), FS: fstest.MapFS{}}
	if _, err := oci.RewriteBundleRefs(b, map[string]string{"pactoVersion": "not a field"}); err == nil {
		t.Error("an unparsable rewrite was returned")
	}
	b.FS = failFS{MapFS: fstest.MapFS{"docs/x": {Data: []byte("x")}}, bad: "docs/x"}
	if _, err := oci.RewriteBundleRefs(b, swap); err == nil {
		t.Error("an unreadable file was not an error")
	}
}

// A reference only the producers file names is swapped there, and the
// contract is copied as it was.
func TestRewriteBundleRefsProducersOnly(t *testing.T) {
	c, _ := contract.Parse(strings.NewReader(rewriteYAML))
	const adapter = "oci://src.test/adapters/cnpg:1.0.0"
	b := &contract.Bundle{Contract: c, RawYAML: []byte(rewriteYAML), FS: fstest.MapFS{
		"pacto.yaml":     {Data: []byte(rewriteYAML)},
		"producers.yaml": {Data: []byte("adapter: " + adapter + "\n")},
	}}
	got, err := oci.RewriteBundleRefs(b, map[string]string{adapter: "oci://dst.test/adapters/cnpg:1.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	if p, _ := fs.ReadFile(got.FS, "producers.yaml"); string(p) != "adapter: oci://dst.test/adapters/cnpg:1.0.0\n" {
		t.Errorf("producers.yaml = %q", p)
	}
	if string(got.RawYAML) != rewriteYAML {
		t.Errorf("pacto.yaml changed: %q", got.RawYAML)
	}
}

// A bundle with no producers file gains none from a rewrite.
func TestRewriteBundleRefsNoProducersFile(t *testing.T) {
	c, _ := contract.Parse(strings.NewReader(rewriteYAML))
	b := &contract.Bundle{Contract: c, RawYAML: []byte(rewriteYAML), FS: fstest.MapFS{"pacto.yaml": {Data: []byte(rewriteYAML)}}}
	got, err := oci.RewriteBundleRefs(b, map[string]string{"oci://src.test/x:1.0": "oci://dst.test/x:2.0"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fs.Stat(got.FS, "producers.yaml"); err == nil {
		t.Error("the rewrite added a producers file")
	}
}
