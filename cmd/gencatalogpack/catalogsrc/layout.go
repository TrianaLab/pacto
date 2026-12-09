package catalogsrc

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v4/pkg/catalogpack"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/producer"
)

// packageMeta is the crossplane.yaml file of a package directory.
const packageMeta = "crossplane.yaml"

// Layout is what the tree's canonical interfaces and adapters must hold
// beyond pacto check: an interface's embedded XRD is byte for byte the one
// its package (the package entry of its name) publishes; an adapter names
// the interface and adapter key its contract implements, and its producers
// file installs a package of the tree that depends on the interface's
// package.
func (s *Source) Layout(ctx context.Context) error {
	var errs []error
	for _, e := range s.Entries {
		var err error
		switch e.Kind {
		case catalogpack.KindInterface:
			err = s.interfaceLayout(ctx, e)
		case catalogpack.KindAdapter:
			err = s.adapterLayout(ctx, e)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("%s %s: %w", e.Kind, e.Name, err))
		}
	}
	return errors.Join(errs...)
}

// packageNamed is the package entry of the tree named name.
func (s *Source) packageNamed(name string) (Entry, bool) {
	for _, e := range s.Entries {
		if e.Kind == catalogpack.KindPackage && e.Name == name {
			return e, true
		}
	}
	return Entry{}, false
}

// interfaceLayout: the interface's embedded XRD is a file of its package.
func (s *Source) interfaceLayout(ctx context.Context, e Entry) error {
	b, err := s.Bundle(ctx, e)
	if err != nil {
		return err
	}
	if b.Contract.Interface == nil {
		return errors.New("its bundle declares no interface block")
	}
	xrd, err := fs.ReadFile(b.FS, path.Clean(b.Contract.Interface.XRD))
	if err != nil {
		return err
	}
	pkg, ok := s.packageNamed(e.Name)
	if !ok {
		return fmt.Errorf("no package entry %s publishes its XRD (crossplane/%s)", e.Name, e.Name)
	}
	files, _ := os.ReadDir(s.dir(pkg))
	for _, f := range files {
		if data, err := os.ReadFile(filepath.Join(s.dir(pkg), f.Name())); err == nil && bytes.Equal(data, xrd) {
			return nil
		}
	}
	return fmt.Errorf("its embedded XRD %s differs from every file of its package %s: the bundle and the package publish one XRD", b.Contract.Interface.XRD, pkg.Path)
}

// adapterLayout: the adapter's entry names what its contract implements,
// and its producers file installs a package of the tree that depends on
// the interface's package.
func (s *Source) adapterLayout(ctx context.Context, e Entry) error {
	b, err := s.Bundle(ctx, e)
	if err != nil {
		return err
	}
	im := b.Contract.Service.Implements
	if im == nil || im.Adapter != e.Adapter {
		return fmt.Errorf("the entry names the adapter key %q, and the contract implements %+v", e.Adapter, im)
	}
	if to, _, _, ok := s.entryAt(im.Ref); !ok || to.Kind != catalogpack.KindInterface || to.Name != e.Interface {
		return fmt.Errorf("the entry names the interface %s, and the contract implements %s, which is no interface %s of the tree", e.Interface, im.Ref, e.Interface)
	}
	data, _ := fs.ReadFile(b.FS, producer.OfferingFile)
	doc, err := producer.ParseBinding(data)
	if err != nil {
		return err
	}
	pkg, _, _, ok := s.entryAt(doc.Producer)
	if !ok || pkg.Kind != catalogpack.KindPackage {
		return fmt.Errorf("its producer %q is no package of the tree", doc.Producer)
	}
	iface, _ := s.packageNamed(e.Interface)
	deps, err := s.packageDeps(pkg)
	if err != nil {
		return err
	}
	if !slices.Contains(deps, iface.Name) || iface.Name == "" {
		return fmt.Errorf("its package %s does not depend on the interface's package crossplane/%s", pkg.Name, e.Interface)
	}
	return nil
}

// meta is the crossplane.yaml of the package e, as a document.
func (s *Source) meta(e Entry) (map[string]any, error) {
	var m map[string]any
	return m, readYAML(filepath.Join(s.dir(e), packageMeta), &m)
}

// dependsOn is the dependsOn list of meta.
func dependsOn(meta map[string]any) []any {
	spec, _ := meta["spec"].(map[string]any)
	deps, _ := spec["dependsOn"].([]any)
	return deps
}

// treeDep is the package of the tree the dependsOn item d names, by its
// coordinate under SourceBase.
func (s *Source) treeDep(d any) (Entry, bool) {
	m, _ := d.(map[string]any)
	ref, _ := m["configuration"].(string)
	to, _, _, ok := s.entryAt(ref)
	return to, ok && ref != "" && to.Kind == catalogpack.KindPackage
}

// packageDeps are the names of the packages of the tree e depends on.
func (s *Source) packageDeps(e Entry) ([]string, error) {
	meta, err := s.meta(e)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, d := range dependsOn(meta) {
		if to, ok := s.treeDep(d); ok {
			out = append(out, to.Name)
		}
	}
	return out, nil
}

// packageOrder is the tree's packages, each after every package of the
// tree it depends on, else in tree order; a cycle is refused.
func (s *Source) packageOrder() ([]Entry, error) {
	var left []Entry
	deps := map[string][]string{}
	for _, e := range s.Entries {
		if e.Kind != catalogpack.KindPackage {
			continue
		}
		d, err := s.packageDeps(e)
		if err != nil {
			return nil, err
		}
		left, deps[e.Name] = append(left, e), d
	}
	var out []Entry
	done := map[string]bool{}
	for len(left) > 0 {
		n := len(left)
		left = slices.DeleteFunc(left, func(e Entry) bool {
			for _, d := range deps[e.Name] {
				if !done[d] {
					return false
				}
			}
			out, done[e.Name] = append(out, e), true
			return true
		})
		if len(left) == n {
			return nil, fmt.Errorf("the packages %v depend on each other", left)
		}
	}
	return out, nil
}

// pinnedPackage is the directory to build the package e from: its own
// when it depends on no package of the tree, else a copy whose
// crossplane.yaml names each such dependency under base pinned to the
// digest it was built with.
func (s *Source) pinnedPackage(e Entry, base string, digests map[string]string) (string, error) {
	meta, err := s.meta(e)
	if err != nil {
		return "", err
	}
	pinned := false
	for _, d := range dependsOn(meta) {
		to, ok := s.treeDep(d)
		if !ok {
			continue
		}
		m := d.(map[string]any)
		m["configuration"], m["version"] = Repo(base, to), digests[to.PackPath()]
		pinned = true
	}
	if !pinned {
		return s.dir(e), nil
	}
	dir, err := os.MkdirTemp("", "gencatalogpack-pkg-")
	if err != nil {
		return "", err
	}
	raw, _ := yaml.Marshal(meta) // decoded YAML marshals back
	if err := os.CopyFS(dir, os.DirFS(s.dir(e))); err != nil {
		_ = os.RemoveAll(dir)
		return "", err
	}
	return dir, os.WriteFile(filepath.Join(dir, packageMeta), raw, 0o600)
}

// interfaceOf is the tree's interface entry the adapter contract c
// implements.
func (s *Source) interfaceOf(c *contract.Contract) (Entry, bool) {
	if c == nil || c.Service.Implements == nil {
		return Entry{}, false
	}
	repo, _, _ := contract.SplitOCIRef(contract.TrimOCIScheme(c.Service.Implements.Ref))
	for _, e := range s.Entries {
		if e.Kind == catalogpack.KindInterface && e.Name == path.Base(repo) {
			return e, true
		}
	}
	return Entry{}, false
}
