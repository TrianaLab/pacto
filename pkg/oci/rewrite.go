package oci

import (
	"bytes"
	"cmp"
	"io/fs"
	"slices"
	"strings"
	"testing/fstest"

	"github.com/trianalab/pacto/v4/pkg/contract"
)

// producersFile is producer.OfferingFile, named here so the bundle rewrite
// needs no producer import.
const producersFile = "producers.yaml"

// RewriteBundleRefs is b with every reference to (old ref to new ref) names
// swapped in its pacto.yaml and its producers file (producers.yaml: the
// adapters an offering binds, the package an adapter installs), in one pass that tries the longest reference
// first, so a shorter one a longer one starts with (the same ref without its
// digest) is never swapped inside it. The contract is parsed again and every
// other file and directory is copied. b itself is returned when to swaps
// nothing.
func RewriteBundleRefs(b *contract.Bundle, to map[string]string) (*contract.Bundle, error) {
	raw := b.RawYAML
	if raw == nil {
		var err error
		if raw, err = fs.ReadFile(b.FS, "pacto.yaml"); err != nil {
			return nil, err
		}
	}
	producers, _ := fs.ReadFile(b.FS, producersFile) // none: nil, which holds no reference
	olds := make([]string, 0, len(to))
	for old := range to {
		if old != "" && (bytes.Contains(raw, []byte(old)) || bytes.Contains(producers, []byte(old))) {
			olds = append(olds, old)
		}
	}
	if len(olds) == 0 {
		return b, nil
	}
	slices.SortFunc(olds, func(a, b string) int { return cmp.Or(len(b)-len(a), strings.Compare(a, b)) })
	var pairs []string // no capacity from a sum: CodeQL go/allocation-size-overflow
	for _, old := range olds {
		pairs = append(pairs, old, to[old])
	}
	swap := strings.NewReplacer(pairs...)
	raw = []byte(swap.Replace(string(raw)))
	c, err := contract.Parse(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	files := fstest.MapFS{}
	err = fs.WalkDir(b.FS, ".", func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil || p == ".":
			return err
		case d.IsDir():
			files[p] = &fstest.MapFile{Mode: fs.ModeDir | 0o755}
			return nil
		}
		data, err := fs.ReadFile(b.FS, p)
		files[p] = &fstest.MapFile{Data: data, Mode: 0o644}
		return err
	})
	if err != nil {
		return nil, err
	}
	files["pacto.yaml"] = &fstest.MapFile{Data: raw, Mode: 0o644}
	if producers != nil {
		files[producersFile] = &fstest.MapFile{Data: []byte(swap.Replace(string(producers))), Mode: 0o644}
	}
	return &contract.Bundle{Contract: c, RawYAML: raw, FS: files, Inferred: b.Inferred}, nil
}
