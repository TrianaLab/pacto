package main

import (
	"context"
	"fmt"
	"io/fs"
	"strings"
	"testing/fstest"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/catalog/starter"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/oci"
)

// The small fleet (?fleet=small, boot.js hands it to the engine as
// __pactoFleet): a small team's whole platform beside the enterprise world,
// which stays the default. It holds the starter catalog as it ships and two
// services created from its golden paths, an HTTP API with a database
// (http-postgres) and a worker on a queue (worker-queue), each claiming the
// starter offerings its golden path names through the starter ladder. One
// team owns both, the team the starter approval gate names, so no separate
// approvers stand between its people and production. Built in memory: no
// published bundle changes.

// smallDomain is the business domain of the small team's services: theirs,
// apart from the starter offerings, which name none (cold test W8: Domains
// by attention read 0 domains over a map of one No domain group).
const smallDomain = "shop"

// smallFleetParam is the ?fleet= value that opens the small fleet.
const smallFleetParam = "small"

// smallWorld is whether this boot is the small fleet's, set once per boot
// as scale is: the declarations the tab's registry seeds (demoGateBlocks,
// demoPlatformMap and the rest) are then the small team's own, the starter
// gates and the starter ladder its starter import published, never the
// enterprise world's map and gates.
var smallWorld bool

// smallGateBlocks are the starter gates as the small team's gate blocks,
// published by its starter import under the installation's gates
// repository (block_import_gate.go writes the same documents).
func smallGateBlocks() []block.Block {
	entries, _ := fs.ReadDir(starter.FS, "gates") // embedded: it reads
	var out []block.Block
	for _, e := range entries {
		raw, _ := starter.FS.ReadFile("gates/" + e.Name() + "/gate.yaml")
		tag := e.Name() + "-1"
		out = append(out, block.Block{Ref: block.Ref{Repo: demoProducerRegistry + "/" + oci.GatesRepository, Version: tag, Digest: makerDigest("gate " + tag)},
			Kind: block.KindPolicy, Name: e.Name(), Version: tag, Files: map[string][]byte{"policy.yaml": raw},
			Provenance: block.Provenance{Signer: "oidc:" + smallTeam() + "@example.com"}})
	}
	return out
}

// smallPlatformMap is the starter ladder as the small team's published
// platform map: the document its starter import published, since it had
// none of its own.
func smallPlatformMap() block.Block {
	raw, _ := starter.FS.ReadFile("ladders/default/ladder.yaml") // embedded: it reads
	tag := delivery.LadderTagPrefix + "1"
	return block.Block{Ref: block.Ref{Repo: demoProducerRegistry + "/" + oci.LadderRepository, Version: tag, Digest: makerDigest("ladder small " + tag)},
		Kind: block.KindLadder, Name: "platform-map", Version: tag, Files: map[string][]byte{"ladder.yaml": raw},
		Provenance: block.Provenance{Signer: "oidc:" + smallTeam() + "@example.com"}}
}

// smallServices are the small fleet's services, each by the starter golden
// path it was created from.
var smallServices = []struct{ name, goldenPath, summary string }{
	{"shop-api", "http-postgres", "Takes and lists the shop's orders"},
	{"shop-worker", "worker-queue", "Sends each order's confirmation"},
}

// starterDoc is the YAML document of the starter catalog at name ("" with
// the error when it does not decode).
func starterDoc(name string) (map[string]any, error) {
	raw, err := starter.FS.ReadFile(name)
	if err != nil {
		return nil, err
	}
	var v map[string]any
	return v, yaml.Unmarshal(raw, &v)
}

// smallTeam is the one team of the small fleet: the team the starter
// approval gate names as its approvers.
func smallTeam() string {
	g, _ := starterDoc("gates/approval/gate.yaml") // embedded: it decodes
	approvers, _ := g["approvers"].([]any)
	if len(approvers) == 0 {
		return ""
	}
	team, _ := approvers[0].(string)
	return strings.TrimPrefix(team, "team:")
}

// smallGates are the starter gates by name, the gates the starter ladder
// places on its step into production.
func smallGates() (map[string]map[string]any, error) {
	entries, err := fs.ReadDir(starter.FS, "gates")
	if err != nil {
		return nil, err
	}
	out := map[string]map[string]any{}
	for _, e := range entries {
		if out[e.Name()], err = starterDoc("gates/" + e.Name() + "/gate.yaml"); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// smallLadder is the starter ladder as the small team's platform map.
func smallLadder() (*block.PlatformMap, error) {
	v, err := starterDoc("ladders/default/ladder.yaml")
	if err != nil {
		return nil, err
	}
	m, err := block.ParsePlatformMap(v)
	return &m, err
}

// smallService is the service name created from the starter golden path gp
// (its pinned bundle): the golden path's contract under the service's name
// at 1.0.0, owned by team, its origin the golden path, with the files it
// references but the skeletons and template the creation consumed.
func smallService(gp fleet.RawRevision, name, summary, team string) (fleet.RawRevision, error) {
	var doc map[string]any
	if err := yaml.Unmarshal(gp.Bundle.RawYAML, &doc); err != nil {
		return fleet.RawRevision{}, err
	}
	svc, _ := doc["service"].(map[string]any)
	delete(svc, "template")
	svc["name"], svc["version"], svc["summary"] = name, "1.0.0", summary
	svc["owner"] = map[string]any{"team": team}
	svc["domain"] = smallDomain
	svc["origin"] = map[string]any{"ref": strings.TrimSuffix(gp.RequestedRef, "@"+gp.Digest), "digest": gp.Digest}
	raw, err := yaml.Marshal(doc)
	if err != nil {
		return fleet.RawRevision{}, err
	}
	fsys := fstest.MapFS{"pacto.yaml": {Data: raw}}
	err = fs.WalkDir(gp.Bundle.FS, ".", func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && (p == "skeletons" || p == "template" || p == "docs"):
			return fs.SkipDir
		case d.IsDir() || p == "pacto.yaml":
			return nil
		}
		data, err := fs.ReadFile(gp.Bundle.FS, p)
		fsys[p] = &fstest.MapFile{Data: data}
		return err
	})
	if err != nil {
		return fleet.RawRevision{}, err
	}
	b, d, h := offeringBundle(fsys)
	at := demoNow().Add(-24 * time.Hour)
	return fleet.RawRevision{Bundle: b, Document: d, RequestedRef: requestedRef(demoRegistry, name, "1.0.0"),
		ResolvedRef: demoRegistry + name + "@" + h, Digest: h, FetchedAt: &at}, nil
}

// buildSmallFleet is the small fleet's snapshot and its ref index: the
// starter catalog's registry (every starter bundle, nothing held, so the
// import brings all of it) and the team's registry with its two services
// and the starter ladder as its platform map.
func buildSmallFleet() (*fleet.FleetSnapshot, map[string]*contract.Bundle, error) {
	catalogRevs, byRef, err := demoStarterRevisions(nil)
	if err != nil {
		return nil, nil, err
	}
	ladder, err := smallLadder()
	if err != nil {
		return nil, nil, err
	}
	team := smallTeam()
	own := &fleet.Collection{PlatformMap: ladder}
	for _, s := range smallServices {
		i := -1
		for j, r := range catalogRevs {
			if r.Bundle.Contract.Service.Name == s.goldenPath && r.Bundle.Contract.Service.Template != nil {
				i = j
			}
		}
		if i < 0 {
			return nil, nil, fmt.Errorf("the starter catalog holds no golden path %s", s.goldenPath)
		}
		r, err := smallService(catalogRevs[i], s.name, s.summary, team)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", s.name, err)
		}
		addRevisions(own, byRef, r)
	}
	withProvenance(own.Revisions, "local")
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: demoNow, FreshnessWindow: 24 * time.Hour, StarterOfferings: starter.OfferingNames()},
		fleet.NewMemorySource("local", "local", own), fleet.NewMemorySource("catalog-registry", "oci", &fleet.Collection{Revisions: catalogRevs}))
	return snap, byRef, err
}
