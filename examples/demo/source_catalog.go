package main

import (
	"embed"
	"io/fs"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// embeddedCatalog holds the Pacto catalog the demo platform builds on: the
// postgresql interface and two of its adapters, cloudnativepg (1.0.0 and
// 1.0.1) and awsRds, copied from catalog/starter. They live apart from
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
