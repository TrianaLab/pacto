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
