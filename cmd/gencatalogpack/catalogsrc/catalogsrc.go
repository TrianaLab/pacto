// Package catalogsrc reads the source tree of a catalog pack (catalog.yaml
// and the entry directories it names), checks every bundle as pacto check
// does, with a resolver that answers the tree's own coordinates, and builds
// the pack: each golden path's references to entries of the tree pinned by
// digest, each package built with the crossplane CLI. cmd/gencatalogpack
// wires it; tests/catalog pins its behaviour.
package catalogsrc

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing/fstest"

	"github.com/google/go-containerregistry/pkg/v1/tarball"
	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/catalogpack"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/oci"
)

// SourceBase is the registry path the tree's own coordinates name: a golden
// path references an entry as oci://<SourceBase>/catalog/<name>:<version>,
// the coordinate the entry is published at.
const SourceBase = "ghcr.io/trianalab/pacto"

// Source is a catalog source tree: the pack name and its entries.
type Source struct {
	Dir     string  `yaml:"-"`
	Name    string  `yaml:"name"`
	Entries []Entry `yaml:"entries"`
}

// Entry is one entry of the tree: its name and kind as in the pack, the
// directory holding it (relative to the tree) and the version it is
// published under.
type Entry struct {
	Name    string `yaml:"name"`
	Kind    string `yaml:"kind"`
	Path    string `yaml:"path"`
	Version string `yaml:"version"`
}

// Load reads dir/catalog.yaml strictly.
func Load(dir string) (*Source, error) {
	b, err := os.ReadFile(filepath.Join(dir, "catalog.yaml"))
	if err != nil {
		return nil, err
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	s := &Source{Dir: dir}
	if err := dec.Decode(s); err != nil {
		return nil, fmt.Errorf("reading %s/catalog.yaml: %w", dir, err)
	}
	return s, nil
}

// packEntry is e as a pack entry with no source yet.
func (e Entry) packEntry() catalogpack.Entry {
	return catalogpack.Entry{Name: e.Name, Kind: e.Kind, Version: e.Version}
}

// Repo is where e is published under base: <base>/catalog/<name>, a package
// under <base>/catalog/crossplane/<name>.
func Repo(base string, e Entry) string {
	return base + "/catalog/" + e.packEntry().Path()
}

// Bundles are the entries that hold a Pacto bundle, offerings first, so a
// golden path is built after every offering it references.
func (s *Source) Bundles() []Entry {
	var out []Entry
	for _, kind := range []string{catalogpack.KindOffering, catalogpack.KindTemplate} {
		for _, e := range s.Entries {
			if e.Kind == kind {
				out = append(out, e)
			}
		}
	}
	return out
}

// dir is e's directory.
func (s *Source) dir(e Entry) string { return filepath.Join(s.Dir, e.Path) }

// service reads local bundles; with the tree's store it resolves the tree's
// own coordinates too.
func (s *Source) service(withStore bool) *app.Service {
	if !withStore {
		return app.NewService(nil, nil)
	}
	return app.NewService(store{s}, nil)
}

// Bundle reads e's bundle as pacto push would.
func (s *Source) Bundle(ctx context.Context, e Entry) (*contract.Bundle, error) {
	return s.service(false).ResolveBundle(ctx, s.dir(e))
}

// Check runs pacto check on e's bundle; withStore resolves the tree's own
// coordinates, as a published golden path resolves its offerings.
func (s *Source) Check(ctx context.Context, e Entry, withStore bool) (*app.ValidateResult, error) {
	return s.service(withStore).Validate(ctx, app.ValidateOptions{Path: s.dir(e)})
}

// Validate runs Check, with the tree's store, on every bundle and fails on
// any error: an offering's open or badly defaulted schema, a golden path's
// value outside an offering's parameters, any contract error.
func (s *Source) Validate(ctx context.Context) error {
	var errs []error
	for _, e := range s.Bundles() {
		r, err := s.Check(ctx, e, true)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", e.Name, err))
			continue
		}
		for _, v := range r.Errors {
			errs = append(errs, fmt.Errorf("%s: %s [%s] %s", e.Name, v.Path, v.Code, v.Message))
		}
	}
	return errors.Join(errs...)
}

// entryAt is the bundle entry the tree coordinate ref names (an oci://
// scheme, a tag and a digest are allowed), and its tag and digest.
func (s *Source) entryAt(ref string) (e Entry, tag, digest string, ok bool) {
	repo, tag, digest := contract.SplitOCIRef(contract.TrimOCIScheme(ref))
	for _, e := range s.Bundles() {
		if Repo(SourceBase, e) == repo {
			return e, tag, digest, true
		}
	}
	return Entry{}, "", "", false
}

// store is an oci.BundleStore over the tree: it answers each bundle
// entry's coordinate under SourceBase at its version with the local
// bundle, and nothing else.
type store struct{ s *Source }

func (st store) Pull(ctx context.Context, ref string) (*contract.Bundle, error) {
	e, tag, digest, ok := st.s.entryAt(ref)
	if !ok || (tag != "" && tag != e.Version) {
		return nil, &oci.ArtifactNotFoundError{Ref: ref}
	}
	b, err := st.s.Bundle(ctx, e)
	if err != nil || digest == "" {
		return b, err
	}
	if d, err := oci.BundleDigest(b); err != nil || d != digest {
		return nil, fmt.Errorf("%s: the tree's %s is %s, not %s (%v)", ref, e.Name, d, digest, err)
	}
	return b, nil
}

func (st store) Resolve(ctx context.Context, ref string) (string, error) {
	b, err := st.Pull(ctx, ref)
	if err != nil {
		return "", err
	}
	return oci.BundleDigest(b)
}

func (st store) ListTags(_ context.Context, repo string) ([]string, error) {
	if e, _, _, ok := st.s.entryAt(repo); ok {
		return []string{e.Version}, nil
	}
	return nil, &oci.ArtifactNotFoundError{Ref: repo}
}

func (store) Push(context.Context, string, *contract.Bundle) (string, error) {
	return "", errors.New("the catalog source tree is read only")
}

// Built is a pack built for base: the pack itself, each bundle as it is
// pushed (golden paths with their references pinned) and each package's
// built xpkg file, keyed by the entry's pack path.
type Built struct {
	Pack     catalogpack.Pack
	Bundles  map[string]*contract.Bundle
	Packages map[string]string
}

// XpkgBuilder builds the Crossplane package in dir into the file out.
type XpkgBuilder func(dir, out string) error

// CrossplaneXpkg builds a package with the crossplane CLI.
func CrossplaneXpkg(dir, out string) error {
	if _, err := exec.LookPath("crossplane"); err != nil {
		return errors.New("the crossplane CLI is needed to build Configuration packages: install it (https://docs.crossplane.io/latest/cli/) and run again")
	}
	cmd := exec.Command("crossplane", "xpkg", "build", "--package-root", dir, "--examples-root", filepath.Join(dir, "examples"), "--package-file", out)
	if b, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("crossplane xpkg build %s: %v\n%s", dir, err, b)
	}
	return nil
}

// Build validates the tree and builds its pack at version for base,
// writing each package's xpkg file under out.
func (s *Source) Build(ctx context.Context, base, version, out string, xpkg XpkgBuilder) (*Built, error) {
	if err := s.Validate(ctx); err != nil {
		return nil, err
	}
	b := &Built{Pack: catalogpack.Pack{Name: s.Name, Version: version}, Bundles: map[string]*contract.Bundle{}, Packages: map[string]string{}}
	digests := map[string]string{}
	for _, e := range s.Bundles() {
		bundle, refs, err := s.pinned(ctx, e, base, digests)
		if err != nil {
			return nil, err
		}
		d, err := oci.BundleDigest(bundle)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", e.Name, err)
		}
		digests[e.Name] = d
		b.Bundles[e.packEntry().Path()] = bundle
		pe := e.packEntry()
		pe.Ref, pe.References = Repo(base, e)+"@"+d, refs
		b.Pack.Entries = append(b.Pack.Entries, pe)
	}
	for _, e := range s.Entries {
		if e.Kind != catalogpack.KindPackage {
			continue
		}
		file := filepath.Join(out, e.Name+".xpkg")
		if err := xpkg(s.dir(e), file); err != nil {
			return nil, err
		}
		img, err := tarball.ImageFromPath(file, nil)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		d, err := img.Digest()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		pe := e.packEntry()
		pe.Ref = Repo(base, e) + "@" + d.String()
		b.Pack.Entries = append(b.Pack.Entries, pe)
		b.Packages[pe.Path()] = file
	}
	return b, b.Pack.Validate()
}

// pinned is e's bundle with every reference to another entry of the tree
// rewritten to that entry's coordinate under base pinned by the digest it
// was built with, and the names of those entries. A bundle that references
// no entry is returned as read, byte for byte.
func (s *Source) pinned(ctx context.Context, e Entry, base string, digests map[string]string) (*contract.Bundle, []string, error) {
	b, err := s.Bundle(ctx, e)
	if err != nil {
		return nil, nil, err
	}
	raw := b.RawYAML
	var names []string
	for _, ref := range bundleRefs(b.Contract) {
		to, tag, _, ok := s.entryAt(ref)
		if !ok {
			continue
		}
		if tag != to.Version || digests[to.Name] == "" {
			return nil, nil, fmt.Errorf("%s: references %s; the tree holds %s %s as %s", e.Name, ref, to.Kind, to.Name, to.Version)
		}
		raw = bytes.ReplaceAll(raw, []byte(ref), []byte(contract.OCIScheme+Repo(base, to)+":"+to.Version+"@"+digests[to.Name]))
		if !slices.Contains(names, to.Name) {
			names = append(names, to.Name)
		}
	}
	if names == nil {
		return b, nil, nil
	}
	c, err := contract.Parse(bytes.NewReader(raw))
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", e.Name, err)
	}
	files, err := withFile(b.FS, "pacto.yaml", raw)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", e.Name, err)
	}
	return &contract.Bundle{Contract: c, RawYAML: raw, FS: files, Inferred: b.Inferred}, names, nil
}

// bundleRefs are the OCI references c names: its configuration and policy
// refs and its dependencies'.
func bundleRefs(c *contract.Contract) []string {
	var out []string
	for _, r := range c.ReferenceRefs() {
		out = append(out, r.Ref)
	}
	for _, d := range c.Dependencies {
		if d.Ref != "" {
			out = append(out, d.Ref)
		}
	}
	return out
}

// withFile is a copy of src with name holding data.
func withFile(src fs.FS, name string, data []byte) (fstest.MapFS, error) {
	out := fstest.MapFS{}
	err := fs.WalkDir(src, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(src, p)
		out[p] = &fstest.MapFile{Data: b, Mode: 0o644}
		return err
	})
	out[name] = &fstest.MapFile{Data: data, Mode: 0o644}
	return out, err
}

// PackRef is where the pack built for base is published.
func PackRef(base string, p catalogpack.Pack) string {
	return base + "/" + p.Name + ":" + p.Version
}

// Test runs the block conformance suite (pacto block test) on every bundle
// entry of the pack, each read from the pack at its digest, and fails on
// any failed check. A check that does not run (no signature is verified at
// build time) keeps a report incomplete, never failed. render runs check
// 9 (nil leaves it not run).
func (b *Built) Test(ctx context.Context, render block.RenderFunc) ([]block.Report, error) {
	svc := app.NewService(builtStore{b}, nil)
	svc.BlockRender = render
	k := svc.BlockKernel()
	var reports []block.Report
	var errs []error
	for _, e := range b.Pack.Entries {
		if e.Kind == catalogpack.KindPackage {
			continue
		}
		rep := k.Test(ctx, block.Ref{Repo: e.Repo(), Version: e.Version, Digest: e.Digest()}, block.TestOptions{})
		reports = append(reports, rep)
		for _, c := range rep.Checks {
			for _, r := range c.Refusals {
				if c.Verdict == block.VerdictFailed {
					errs = append(errs, fmt.Errorf("%s: check %d (%s) [%s] %s", e.Name, c.Check, c.Name, r.Code, r.Message))
				}
			}
		}
	}
	return reports, errors.Join(errs...)
}

// builtStore is an oci.BundleStore over a built pack: it answers each
// bundle entry's repository at its version or digest with the bundle as
// it is pushed, and nothing else.
type builtStore struct{ b *Built }

func (st builtStore) entry(ref string) (catalogpack.Entry, bool) {
	repo, tag, digest := contract.SplitOCIRef(contract.TrimOCIScheme(ref))
	for _, e := range st.b.Pack.Entries {
		if e.Kind != catalogpack.KindPackage && e.Repo() == repo && (tag == "" || tag == e.Version) && (digest == "" || digest == e.Digest()) {
			return e, true
		}
	}
	return catalogpack.Entry{}, false
}

func (st builtStore) Pull(_ context.Context, ref string) (*contract.Bundle, error) {
	if e, ok := st.entry(ref); ok {
		return st.b.Bundles[e.Path()], nil
	}
	return nil, &oci.ArtifactNotFoundError{Ref: ref}
}

func (st builtStore) Resolve(_ context.Context, ref string) (string, error) {
	if e, ok := st.entry(ref); ok {
		return e.Digest(), nil
	}
	return "", &oci.ArtifactNotFoundError{Ref: ref}
}

func (st builtStore) ListTags(_ context.Context, repo string) ([]string, error) {
	if e, ok := st.entry(repo); ok {
		return []string{e.Version}, nil
	}
	return nil, &oci.ArtifactNotFoundError{Ref: repo}
}

func (builtStore) Push(context.Context, string, *contract.Bundle) (string, error) {
	return "", errors.New("a built pack is read only")
}
