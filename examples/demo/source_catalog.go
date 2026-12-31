package main

import (
	"embed"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"strings"
	"sync"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/catalog/starter"
	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/lock"
	"github.com/trianalab/pacto/v5/pkg/semver"
)

// embeddedCatalog holds the Pacto catalog the demo platform builds on: the
// postgresql interface (1.0.0 and 1.1.0, which takes a backup) and two of its
// adapters, cloudnativepg (1.0.0 and 1.0.1, then 1.1.0, which takes a
// certificate, and 1.1.1) and awsRds (1.0.0 and 1.1.0), copied from
// catalog/starter. They live apart from
// ./bundles because the interface is another "postgresql": the offering
// in ./bundles implements it, and only a second domain keeps the two apart.
//
//go:embed catalog
var embeddedCatalog embed.FS

// The catalog's registry and domain. The refs are the Pacto catalog's own
// repositories (an interface under interfaces/, an adapter under
// adapters/), so the offering's producers.yaml pins them as a real
// platform would.
const (
	catalogRegistry = "oci://ghcr.io/trianalab/pacto/catalog/"
	catalogDomain   = "catalog"
)

// demoCatalogRevisions is every catalog bundle as the catalog registry
// reads it, each signed by the release workflow, and each adapter with the
// conformance proofs attached to its digest (withConformance).
func demoCatalogRevisions() ([]fleet.RawRevision, map[string]*contract.Bundle, error) {
	root, err := fs.Sub(embeddedCatalog, "catalog")
	if err != nil {
		return nil, nil, err
	}
	src, err := NewEmbedSource(root)
	if err != nil {
		return nil, nil, err
	}
	var revs []fleet.RawRevision
	byRef := map[string]*contract.Bundle{}
	for _, name := range src.names {
		for ver, e := range src.byName[name] {
			repo := catalogRegistry + "adapters/" + name
			if e.bundle.Contract.Interface != nil {
				repo = catalogRegistry + "interfaces/" + name
			}
			ref := repo + "@sha256:" + e.hash
			revs = append(revs, fleet.RawRevision{Bundle: e.bundle, Domain: catalogDomain, RequestedRef: repo + ":" + ver,
				ResolvedRef: ref, Digest: "sha256:" + e.hash, Document: e.doc})
			byRef[ref] = e.bundle
		}
	}
	withFetchDates(revs)
	withConformance(revs)
	return revs, byRef, nil
}

// starterCatalog is the catalog the starter offerings were imported from:
// the starter pack's own name (catalog.yaml), which the dashboard names
// "Pacto starter catalog".
const starterCatalog = "starter-catalog"

// starterDomain is the domain of the starter offerings, apart from the
// catalog domain of the interfaces they share a name with.
const starterDomain = "starter"

// starterVersion is the version the starter catalog lists for the offering
// name, "" when it lists none: the one place a demo source reads a starter
// offering's version, so a new catalog version never strands a pin.
func starterVersion(name string) string {
	for _, e := range starter.Entries() {
		if e.Kind == catalogpack.KindOffering && e.Name == name {
			return e.Version
		}
	}
	return ""
}

// starterBundle says the starter entry e is a Pacto bundle the fleet reads
// (an interface, an adapter, an offering or a golden path), not a package
// or an installation document's values.
func starterBundle(e starter.Entry) bool {
	return e.Kind != catalogpack.KindPackage && !catalogpack.Declaration(e.Kind)
}

// starterTarget is the path the import lands e under in the installation's
// registry (catalogpack's Path): the repository whose versions decide, by
// catalogpack.Keeps, whether the platform's own block of that name wins.
func starterTarget(e starter.Entry) string {
	return catalogpack.Entry{Name: e.Name, Kind: e.Kind, Interface: e.Interface, Adapter: e.Adapter}.Path()
}

// heldVersions is, by the path under registry of each revision's requested
// repository, the versions revs hold there: what an import finds at an
// entry's target repository.
func heldVersions(held heldRepos, registry string, revs []fleet.RawRevision) {
	for _, r := range revs {
		if rest, ok := strings.CutPrefix(r.RequestedRef, registry); ok {
			repo, _, _ := strings.Cut(rest, ":")
			held[repo] = append(held[repo], r)
		}
	}
}

// heldRepos is, by target path, the revisions the platform already holds
// there.
type heldRepos map[string][]fleet.RawRevision

// versions is the versions held at repo.
func (h heldRepos) versions(repo string) []string {
	var out []string
	for _, r := range h[repo] {
		_, ver, _ := strings.Cut(r.RequestedRef, repo+":")
		out = append(out, ver)
	}
	return out
}

// newest is the pinned reference of the newest revision held at repo, ""
// when none is: what a starter entry the import leaves out for it is
// repointed to, as an import repoints references to the platform's own.
func (h heldRepos) newest(repo string) string {
	var at, ver string
	for _, r := range h[repo] {
		if _, v, _ := strings.Cut(r.RequestedRef, repo+":"); ver == "" || semver.Compare(v, ver) > 0 {
			at, ver = r.ResolvedRef, v
		}
	}
	return at
}

// demoStarterRevisions is every bundle of the starter catalog Pacto ships
// (starter.FS, the catalog itself) that the demo platform imported, each at
// catalogRegistry/<path> with its catalog.yaml version, signed by the
// release workflow like the rest of the catalog, and each offering recorded
// as imported from the starter catalog. An entry is left out exactly where
// the import leaves it out (catalogpack.Keeps on the installation's starter
// import): held, by target path, names what the platform already holds, so
// its own postgresql and observability-stack and the catalog's postgresql
// interface win. As an
// import does, each reference to an earlier entry (an adapter's interface,
// an offering's interface and adapters, a golden path's interfaces) is
// pinned by that entry's digest: catalog.yaml lists interfaces, then
// adapters, then offerings and golden paths.
func demoStarterRevisions(held heldRepos) ([]fleet.RawRevision, map[string]*contract.Bundle, error) {
	var revs []fleet.RawRevision
	byRef := map[string]*contract.Bundle{}
	var pins []string // old, new pairs for strings.NewReplacer
	for _, e := range starter.Entries() {
		if !starterBundle(e) {
			continue
		}
		if catalogpack.Keeps(held.versions(starterTarget(e)), e.Version, true) {
			// left out for the platform's own: a later entry's reference to it reaches the platform's copy
			// (cold test W8: http-postgres's database read unresolved beside the catalog's postgresql interface)
			if at := held.newest(starterTarget(e)); at != "" {
				pins = append(pins, catalogRegistry+e.Path+":"+e.Version, at)
			}
			continue
		}
		dir, ver := e.Path, e.Version
		b, doc, h, err := pinnedStarter(dir, pins)
		if err != nil {
			return nil, nil, fmt.Errorf("starter %s: %w", dir, err)
		}
		if b.Contract.Service.Version != ver {
			return nil, nil, fmt.Errorf("starter %s: version %s, catalog.yaml says %s", dir, b.Contract.Service.Version, ver)
		}
		repo := catalogRegistry + dir
		ref := repo + "@" + h
		pins = append(pins, repo+":"+ver, ref)
		// an offering is named as the interface it implements (queue and queue):
		// only a second domain keeps the two services apart, as ./catalog does
		domain := catalogDomain
		if b.Contract.Service.Offering != "" {
			domain = starterDomain
		}
		revs = append(revs, fleet.RawRevision{Bundle: b, Domain: domain, RequestedRef: repo + ":" + ver,
			ResolvedRef: ref, Digest: h, Document: doc})
		byRef[ref] = b
	}
	withFetchDates(revs)
	withConformance(revs)
	// the starter import brings every entry, so every one records it: a starter golden path says where it came from as a
	// starter offering does (cold test W8: http-postgres read "made by team platform in Build")
	for i, r := range revs {
		revs[i].Provenance.Import = &fleet.BlockImport{Catalog: starterCatalog, Source: strings.TrimPrefix(r.ResolvedRef, contract.OCIScheme),
			PublisherVerdict: "passed", LocalVerdict: "passed", AsOf: demoNow().AddDate(0, 0, -14)}
	}
	return revs, byRef, nil
}

// demoPinnable is every bundle the platform's own blocks may pin, by its
// pinned ref: the payments story's contracts, the Pacto catalog's and every
// starter bundle, nothing held. The platform's own blocks are built from it
// before demoDomainRegistries knows them all, and so which starter entries
// the import leaves out; an entry it leaves out is one no own block pins
// (TestDemoPinsOnlyWhatTheFleetHolds).
func demoPinnable() (map[string]*contract.Bundle, error) {
	_, out, err := storyRevisions()
	if err != nil {
		return nil, err
	}
	for _, read := range []func() ([]fleet.RawRevision, map[string]*contract.Bundle, error){demoCatalogRevisions, func() ([]fleet.RawRevision, map[string]*contract.Bundle, error) { return demoStarterRevisions(nil) }} {
		_, refs, err := read()
		if err != nil {
			return nil, err
		}
		maps.Copy(out, refs)
	}
	return out, nil
}

// pinnedStarters keeps each starter bundle pinnedBundle built, by its
// directory and pins: the catalog never changes in a tab, and every fold of
// the fleet reads it again (twice: demoPinnable, then demoDomainRegistries).
var pinnedStarters sync.Map

// pinnedBundleOf is one bundle pinnedBundle built.
type pinnedBundleOf struct {
	b   *contract.Bundle
	doc *contract.Document
	h   string
}

// pinnedStarter is pinnedBundle of dir with pins (old, new pairs), built once.
func pinnedStarter(dir string, pins []string) (*contract.Bundle, *contract.Document, string, error) {
	key := dir + "\n" + strings.Join(pins, "\n")
	if v, ok := pinnedStarters.Load(key); ok {
		p := v.(pinnedBundleOf)
		return p.b, p.doc, p.h, nil
	}
	b, doc, h, err := pinnedBundle(dir, strings.NewReplacer(pins...))
	if err == nil {
		pinnedStarters.Store(key, pinnedBundleOf{b, doc, h})
	}
	return b, doc, h, err
}

// pinnedBundle is the bundle under dir in starter.FS with pin applied to
// every file, its document and its content digest.
func pinnedBundle(dir string, pin *strings.Replacer) (*contract.Bundle, *contract.Document, string, error) {
	mfs := fstest.MapFS{}
	err := fs.WalkDir(starter.FS, dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(starter.FS, p)
		mfs[strings.TrimPrefix(p, dir+"/")] = &fstest.MapFile{Data: []byte(pin.Replace(string(data)))}
		return err
	})
	if err != nil {
		return nil, nil, "", err
	}
	raw := mfs["pacto.yaml"].Data
	c, doc, err := contract.ParseDocument(raw)
	if err != nil {
		return nil, nil, "", err
	}
	h, err := lock.HashFS(mfs)
	if err != nil {
		return nil, nil, "", err
	}
	b := &contract.Bundle{Contract: c, RawYAML: raw, FS: mfs}
	b.Complete(path.Base(dir))
	return b, doc, h, nil
}
