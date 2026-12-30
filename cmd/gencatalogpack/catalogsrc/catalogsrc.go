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
	"strings"

	"github.com/google/go-containerregistry/pkg/v1/tarball"
	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/producer"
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
	// Warnings are what Load read under an older name, once each.
	Warnings []string `yaml:"-"`
}

// Entry is one entry of the tree: its name and kind as in the pack, the
// directory holding it (relative to the tree), the version it is
// published under and, for an adapter, the interface it implements and its
// adapter key (which place it in the pack).
type Entry struct {
	Name      string `yaml:"name"`
	Kind      string `yaml:"kind"`
	Path      string `yaml:"path"`
	Version   string `yaml:"version"`
	Interface string `yaml:"interface,omitempty"`
	Adapter   string `yaml:"adapter,omitempty"`
}

// Load reads dir/catalog.yaml strictly; an entry kind under an older name
// reads as its kind now (catalogpack.Kind), each warning once in Warnings.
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
	for i := range s.Entries {
		var w string
		if s.Entries[i].Kind, w = catalogpack.Kind(s.Entries[i].Kind); w != "" && !slices.Contains(s.Warnings, w) {
			s.Warnings = append(s.Warnings, w)
		}
	}
	return s, nil
}

// packEntry is e as a pack entry with no source yet.
func (e Entry) packEntry() catalogpack.Entry {
	return catalogpack.Entry{Name: e.Name, Kind: e.Kind, Version: e.Version, Interface: e.Interface, Adapter: e.Adapter}
}

// PackPath is where e lands in the pack (catalogpack.Entry.Path).
func (e Entry) PackPath() string { return e.packEntry().Path() }

// Repo is where e is published under base: <base>/catalog/<pack path>
// (catalogpack.Entry.Path).
func Repo(base string, e Entry) string {
	return base + "/catalog/" + e.packEntry().Path()
}

// bundleKinds are the kinds of entries that hold a Pacto bundle, in build
// order: an entry is built after every entry it may reference (an adapter
// its interface, an offering its interface and adapters, a golden path its
// offerings and interfaces).
var bundleKinds = []string{catalogpack.KindInterface, catalogpack.KindAdapter, catalogpack.KindOffering, catalogpack.KindGoldenPath}

// Declarations are the gate and ladder entries: each one document's values,
// which an installation publishes as its own gate or path to production.
func (s *Source) Declarations() []Entry {
	var out []Entry
	for _, e := range s.Entries {
		if catalogpack.Declaration(e.Kind) {
			out = append(out, e)
		}
	}
	return out
}

// Declaration is the values file of the gate or ladder entry e
// (<path>/gate.yaml or <path>/ladder.yaml), checked against the document
// of the block kind it is published as.
func (s *Source) Declaration(ctx context.Context, e Entry) ([]byte, error) {
	raw, err := os.ReadFile(filepath.Join(s.dir(e), e.Kind+".yaml"))
	if err != nil {
		return nil, err
	}
	var values map[string]any
	if err := yaml.Unmarshal(raw, &values); err != nil {
		return nil, fmt.Errorf("%s %s: %w", e.Kind, e.Name, err)
	}
	kind, _ := app.CatalogBlockKind(e.Kind)
	var errs []error
	for _, r := range block.CheckDocument(ctx, block.DocumentOf(kind), values) {
		errs = append(errs, fmt.Errorf("%s %s: %s [%s] %s", e.Kind, e.Name, r.Path, r.Code, r.Message))
	}
	return raw, errors.Join(errs...)
}

// Bundles are the entries that hold a Pacto bundle, in build order.
func (s *Source) Bundles() []Entry {
	var out []Entry
	for _, kind := range bundleKinds {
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

// Service is a Service that resolves the tree's own coordinates, as one
// that starts a service from the tree's golden paths would.
func (s *Source) Service() *app.Service { return s.service(true) }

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
// value outside an offering's parameters, any contract error; then the
// tree's own shape (Layout).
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
	for _, e := range s.Declarations() {
		if _, err := s.Declaration(ctx, e); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(append(errs, s.Layout(ctx))...)
}

// entryAt is the entry the tree coordinate ref names (an oci:// scheme, a
// tag and a digest are allowed), and its tag and digest.
func (s *Source) entryAt(ref string) (e Entry, tag, digest string, ok bool) {
	repo, tag, digest := contract.SplitOCIRef(contract.TrimOCIScheme(ref))
	for _, e := range s.Entries {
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
	if !ok || e.Kind == catalogpack.KindPackage || catalogpack.Declaration(e.Kind) || (tag != "" && tag != e.Version) {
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
	if e, _, _, ok := st.s.entryAt(repo); ok && e.Kind != catalogpack.KindPackage && !catalogpack.Declaration(e.Kind) {
		return []string{e.Version}, nil
	}
	return nil, &oci.ArtifactNotFoundError{Ref: repo}
}

func (store) Push(context.Context, string, *contract.Bundle) (string, error) {
	return "", errors.New("the catalog source tree is read only")
}

// Built is a pack built for base: the pack itself, each bundle as it is
// pushed (golden paths with their references pinned), each package's
// built xpkg file and each gate's and ladder's values, keyed by the
// entry's pack path.
type Built struct {
	Pack         catalogpack.Pack
	Bundles      map[string]*contract.Bundle
	Packages     map[string]string
	Declarations map[string][]byte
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
// writing each package's xpkg file under out: the packages first (a
// package after every package of the tree it depends on, that dependency
// pinned to its digest under base), then the bundles in build order, each
// reference to an entry of the tree pinned to its digest under base.
func (s *Source) Build(ctx context.Context, base, version, out string, xpkg XpkgBuilder) (*Built, error) {
	if err := s.Validate(ctx); err != nil {
		return nil, err
	}
	b := &Built{Pack: catalogpack.Pack{Name: s.Name, Version: version}, Bundles: map[string]*contract.Bundle{}, Packages: map[string]string{}, Declarations: map[string][]byte{}}
	digests := map[string]string{} // by pack path
	pkgs, err := s.packageOrder()
	if err != nil {
		return nil, err
	}
	for _, e := range pkgs {
		pe, file, err := s.buildPackage(e, base, out, digests, xpkg)
		if err != nil {
			return nil, err
		}
		digests[pe.Path()] = pe.Digest()
		b.Pack.Entries = append(b.Pack.Entries, pe)
		b.Packages[pe.Path()] = file
	}
	for _, e := range s.Bundles() {
		bundle, refs, err := s.pinned(ctx, e, base, digests)
		if err != nil {
			return nil, err
		}
		d, err := oci.BundleDigest(bundle)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", e.Name, err)
		}
		digests[e.PackPath()] = d
		b.Bundles[e.PackPath()] = bundle
		pe := e.packEntry()
		pe.Ref, pe.References = Repo(base, e)+"@"+d, refs
		b.Pack.Entries = append(b.Pack.Entries, pe)
	}
	for _, e := range s.Declarations() {
		values, err := s.Declaration(ctx, e)
		if err != nil {
			return nil, err
		}
		b.Declarations[e.PackPath()] = values
		pe := e.packEntry()
		pe.Ref = Repo(base, e) + "@" + catalogpack.DeclarationArtifact(values).ManifestDesc.Digest.String()
		b.Pack.Entries = append(b.Pack.Entries, pe)
	}
	return b, b.Pack.Validate()
}

// buildPackage builds the package e into out with its dependencies on
// packages of the tree pinned to their digests under base.
func (s *Source) buildPackage(e Entry, base, out string, digests map[string]string, xpkg XpkgBuilder) (catalogpack.Entry, string, error) {
	dir, err := s.pinnedPackage(e, base, digests)
	if err != nil {
		return catalogpack.Entry{}, "", err
	}
	if dir != s.dir(e) {
		defer func() { _ = os.RemoveAll(dir) }()
	}
	file := filepath.Join(out, e.Name+".xpkg")
	if err := xpkg(dir, file); err != nil {
		return catalogpack.Entry{}, "", err
	}
	img, err := tarball.ImageFromPath(file, nil)
	if err != nil {
		return catalogpack.Entry{}, "", fmt.Errorf("%s: %w", file, err)
	}
	d, err := img.Digest()
	if err != nil {
		return catalogpack.Entry{}, "", fmt.Errorf("%s: %w", file, err)
	}
	pe := e.packEntry()
	pe.Ref = Repo(base, e) + "@" + d.String()
	return pe, file, nil
}

// pinned is e's bundle with every reference to another entry of the tree,
// in its pacto.yaml and its producers file, rewritten to that entry's
// coordinate under base pinned by the digest it was built with, and the
// pack paths of those entries. A bundle that references no entry is
// returned as read, byte for byte.
func (s *Source) pinned(ctx context.Context, e Entry, base string, digests map[string]string) (*contract.Bundle, []string, error) {
	b, err := s.Bundle(ctx, e)
	if err != nil {
		return nil, nil, err
	}
	producers, _ := fs.ReadFile(b.FS, producer.OfferingFile)
	to := map[string]string{}
	var paths []string
	for _, ref := range catalogpack.BundleRefs(b.Contract, producers) {
		e2, tag, _, ok := s.entryAt(ref)
		if !ok {
			continue
		}
		d := digests[e2.PackPath()]
		if tag != e2.Version || d == "" {
			return nil, nil, fmt.Errorf("%s: references %s; the tree holds %s %s as %s", e.Name, ref, e2.Kind, e2.Name, e2.Version)
		}
		to[ref] = Repo(base, e2) + ":" + e2.Version + "@" + d
		if strings.HasPrefix(ref, contract.OCIScheme) {
			to[ref] = contract.OCIScheme + to[ref]
		}
		if !slices.Contains(paths, e2.PackPath()) {
			paths = append(paths, e2.PackPath())
		}
	}
	if paths == nil {
		return b, nil, nil
	}
	nb, err := oci.RewriteBundleRefs(b, to)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", e.Name, err)
	}
	return nb, paths, nil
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
		if e.Kind == catalogpack.KindPackage || catalogpack.Declaration(e.Kind) {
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
		if e.Kind != catalogpack.KindPackage && !catalogpack.Declaration(e.Kind) && e.Repo() == repo && (tag == "" || tag == e.Version) && (digest == "" || digest == e.Digest()) {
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
