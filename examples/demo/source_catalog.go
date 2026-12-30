package main

import (
	"embed"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"strings"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/lock"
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

// embeddedStarter is the starter catalog Pacto ships (catalog/starter),
// copied whole but for the postgresql family the demo's ./catalog already
// holds: catalog.yaml and every interface, adapter and offering it lists.
// The demo platform imported it, so Offerings, the Request story and Build >
// Offer something show each starter offering with its interface and the
// adapter it binds; the platform's own postgresql replaces the starter one.
//
//go:embed starter
var embeddedStarter embed.FS

// starterCatalog is the catalog the starter offerings were imported from:
// the starter pack's own name (catalog.yaml), which the dashboard names
// "Pacto starter catalog".
const starterCatalog = "starter-catalog"

// starterDomain is the domain of the starter offerings, apart from the
// catalog domain of the interfaces they share a name with.
const starterDomain = "starter"

// starterEntry is one catalog.yaml entry: what it is, where its bundle sits
// in the pack (and so its repository under catalogRegistry) and its version.
var starterEntry = regexp.MustCompile(`\{name: [a-z0-9-]+, kind: (?:interface|adapter|offering), path: ([a-z0-9/-]+), version: ([0-9.]+)`)

// starterVersion is the version the starter catalog lists for the offering
// name, "" when it lists none: the one place a demo source reads a starter
// offering's version, so a new catalog version never strands a pin.
func starterVersion(name string) string {
	idx, _ := fs.ReadFile(embeddedStarter, "starter/catalog.yaml") // embedded: it reads
	for _, m := range starterEntry.FindAllStringSubmatch(string(idx), -1) {
		if m[1] == "offerings/"+name {
			return m[2]
		}
	}
	return ""
}

// demoStarterRevisions is every starter interface, adapter and offering the
// demo copied, each at catalogRegistry/<path> with its catalog.yaml version,
// signed by the release workflow like the rest of the catalog, and each
// offering recorded as imported from the starter catalog. As an import does,
// each reference to an earlier entry (an adapter's interface, an offering's
// interface and adapters) is pinned by that entry's digest: catalog.yaml
// lists interfaces, then adapters, then offerings.
func demoStarterRevisions() ([]fleet.RawRevision, map[string]*contract.Bundle, error) {
	idx, err := fs.ReadFile(embeddedStarter, "starter/catalog.yaml")
	if err != nil {
		return nil, nil, err
	}
	var revs []fleet.RawRevision
	byRef := map[string]*contract.Bundle{}
	var pins []string // old, new pairs for strings.NewReplacer
	for _, m := range starterEntry.FindAllStringSubmatch(string(idx), -1) {
		dir, ver := m[1], m[2]
		if _, err := fs.Stat(embeddedStarter, "starter/"+dir); err != nil {
			continue // the postgresql family, which ./catalog holds
		}
		b, doc, h, err := pinnedBundle("starter/"+dir, strings.NewReplacer(pins...))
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
	for i, r := range revs {
		if r.Bundle.Contract.Service.Offering != "" {
			revs[i].Provenance.Import = &fleet.BlockImport{Catalog: starterCatalog, Source: strings.TrimPrefix(r.ResolvedRef, contract.OCIScheme),
				PublisherVerdict: "passed", LocalVerdict: "passed", AsOf: demoNow().AddDate(0, 0, -14)}
		}
	}
	return revs, byRef, nil
}

// pinnedBundle is the bundle under dir in embeddedStarter with pin applied to
// every file, its document and its content digest.
func pinnedBundle(dir string, pin *strings.Replacer) (*contract.Bundle, *contract.Document, string, error) {
	mfs := fstest.MapFS{}
	err := fs.WalkDir(embeddedStarter, dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(embeddedStarter, p)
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
