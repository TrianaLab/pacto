package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"

	"github.com/trianalab/pacto/v4/examples/story"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/producer"
)

// What makes the demo's offerings (515-S5b), served by the same kernel the
// CLI and MCP read: GET /api/block/list, /api/block/get?detail=install
// (each producer per member, its cloud identity and the policy generated
// from the offerings that use it) and /api/block/get on the offering (its
// producer per environment). Two producer declarations sit on the hub's
// registry: cloudnative-pg installs on the hub (production) and is
// installed there; provider-aws installs on the hub and eu-prod, runs under
// an IRSA role on each and is missing on eu-prod. postgresql names
// cloudnative-pg for test and provider-aws for prod. The registry lives in
// the tab: nothing here is a published demo bundle (bundle versions are
// immutable).

const demoProducerRegistry = "demo.pacto.local"

// makerDigest is a fixed digest for what s names.
func makerDigest(s string) string {
	sum := sha256.Sum256([]byte(s))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// demoProducerBlock is the producer declaration doc names at version,
// signed by the platform team.
func demoProducerBlock(name, version, doc string) block.Block {
	return block.Block{Ref: block.Ref{Repo: producer.Repository(demoProducerRegistry, name), Version: version, Digest: makerDigest(name + " declaration " + version)},
		Kind: block.KindProducer, Name: name, Files: map[string][]byte{producer.File: []byte(doc)},
		Provenance: block.Provenance{Signer: "oidc:alice@northwind.example"}}
}

func demoProducerBlocks() []block.Block {
	return []block.Block{
		demoProducerBlock("cloudnative-pg", "0.23.0", "kind: Producer\nname: cloudnative-pg\nversion: 0.23.0\nspec:\n  type: chart\n"+
			"  package: oci://ghcr.io/cloudnative-pg/charts/cloudnative-pg@"+makerDigest("cloudnative-pg 0.23.0")+"\n  install:\n    - member: production\n"),
		demoProducerBlock("provider-aws", "1.14.0", "kind: Producer\nname: provider-aws\nversion: 1.14.0\nspec:\n  type: provider\n"+
			"  package: xpkg.upbound.io/upbound/provider-aws@"+makerDigest("provider-aws 1.14.0")+"\n  install:\n    - member: production\n    - member: eu-prod\n"+
			"  identity:\n"+
			"    - {member: production, cloud: aws, source: IRSA, principal: \"arn:aws:iam::123456789012:role/pacto-provider-aws-production\"}\n"+
			"    - {member: eu-prod, cloud: aws, source: IRSA, principal: \"arn:aws:iam::210987654321:role/pacto-provider-aws-eu-prod\"}\n"),
	}
}

// demoPostgresOffering is postgresql as the block registry holds it: its
// producer per environment and what its producers may create for a claim.
func demoPostgresOffering(producers []block.Block) block.Block {
	cnpg, aws := producers[0].Ref.String(), producers[1].Ref.String()
	file := fmt.Sprintf("producers:\n  %s: %q\n  %s: %q\ncreates:\n  - {group: rds.aws.upbound.io, version: v1beta1, kind: Instance}\n"+
		"  - {group: postgresql.cnpg.io, version: v1, kind: Cluster}\n", story.Test, cnpg, story.Prod, aws)
	return block.Block{Ref: block.Ref{Repo: demoProducerRegistry + "/offerings/postgresql", Version: "1.0.0", Digest: makerDigest("postgresql offering 1.0.0")},
		Kind: block.KindOffering, Name: "postgresql", Files: map[string][]byte{block.ProducersFile: []byte(file)},
		Requires: []block.Requirement{
			{Kind: block.RequirementProducer, Name: story.Prod, Ref: aws, Environments: []string{story.Prod}},
			{Kind: block.RequirementProducer, Name: story.Test, Ref: cnpg, Environments: []string{story.Test}}},
		Provenance: block.Provenance{Signer: "oidc:alice@northwind.example"}}
}

// producerBlocks is the tab's block registry: the producers, then postgresql,
// then the settings history (source_settings.go).
type producerBlocks []block.Block

func (r producerBlocks) Resolve(_ context.Context, ref block.Ref) (block.Block, error) {
	for _, b := range r {
		if b.Ref.Repo == ref.Repo && b.Ref.Digest == ref.Digest {
			return b, nil
		}
	}
	return block.Block{}, fmt.Errorf("%w: %s", block.ErrNotFound, ref)
}

func (r producerBlocks) List(_ context.Context, q block.ListQuery) (block.ListPage, error) {
	start, _ := strconv.Atoi(q.Cursor)
	var page block.ListPage
	for i := start; i < len(r); i++ {
		if q.Kind != "" && r[i].Kind != q.Kind {
			continue
		}
		page.Blocks = append(page.Blocks, r[i])
	}
	return page, nil
}

func (r producerBlocks) Head(_ context.Context, repo string) (string, error) {
	for _, b := range r {
		if b.Ref.Repo == repo {
			return b.Ref.Digest, nil
		}
	}
	return "", nil
}

func (producerBlocks) Previous(context.Context, block.Ref) (block.Ref, error) {
	return block.Ref{}, nil
}

// demoBlockKernel is the tab's block kernel: demoBlocks' offering planner,
// the lifecycle of the services the fleet q shows (demoServicePlanner) and
// who uses each block in it, and fleet bundles behind the producer
// registry, with the members' producer inventory: the hub holds both
// producers' packages, eu-prod none.
func demoBlockKernel(byRef map[string]*contract.Bundle, q func() *fleet.Query) *block.Kernel {
	producers := demoProducerBlocks()
	reg := tabBlocks{own: append(append(producerBlocks(producers), demoPostgresOffering(producers)), append(append(append(demoSettingsHistory(), demoAgentAccess()...), demoPlacements()...), append(append(demoGateBlocks(), demoCatalogBlocks()...), demoPlatformMap())...)...)}
	if byRef != nil {
		reg.fleet = embedBlocks(byRef)
	}
	held := func(name, version string) block.InstalledProducer {
		return block.InstalledProducer{Name: name, Digest: makerDigest(name + " " + version), Health: "Healthy"}
	}
	inventory := map[string][]block.InstalledProducer{"production": {held("cloudnative-pg", "0.23.0"), held("provider-aws", "1.14.0")}, "eu-prod": {}}
	svc := demoServicePlanner{q, byRef}
	return block.NewKernel(block.Options{Registry: reg, Planners: map[block.Kind]block.Planner{block.KindOffering: demoContractEdits{demoOfferingPlanner{svc}, svc, reg.own}, block.KindService: svc, block.KindSource: demoSourcePlanner{},
		block.KindSettings: demoDocumentPlanner{block.KindSettings}, block.KindAgentAccess: demoDocumentPlanner{block.KindAgentAccess},
		block.KindLadder: demoDocumentPlanner{block.KindLadder}, block.KindPolicy: demoDocumentPlanner{block.KindPolicy}, block.KindPlacement: demoDocumentPlanner{block.KindPlacement}, block.KindCatalog: demoDocumentPlanner{block.KindCatalog},
		block.KindGoldenPath: demoContractEdits{demoGoldenPathPlanner{q}, svc, reg.own}, block.KindAdoption: demoAdoptionPlanner{},
		block.KindInterface: demoContractEdits{demoCanonicalPlanner{svc}, svc, reg.own}, block.KindAdapter: demoContractEdits{demoCanonicalPlanner{svc}, svc, reg.own}},
		Inventory: demoInventory{},
		Uses:      demoUses(q),
		Facts: func(context.Context) block.Facts {
			return block.Facts{Read: true, Producers: inventory, Map: demoPlatformMapFacts()}
		}})
}

// tabBlocks reads the producer registry first, then the fleet's bundles by
// their pinned reference.
type tabBlocks struct {
	own   producerBlocks
	fleet embedBlocks
}

func (r tabBlocks) Resolve(ctx context.Context, ref block.Ref) (block.Block, error) {
	b, err := r.own.Resolve(ctx, ref)
	if errors.Is(err, block.ErrNotFound) && r.fleet != nil {
		return r.fleet.Resolve(ctx, ref)
	}
	return b, err
}

func (r tabBlocks) List(ctx context.Context, q block.ListQuery) (block.ListPage, error) {
	return r.own.List(ctx, q)
}

func (r tabBlocks) Head(ctx context.Context, repo string) (string, error) {
	return r.own.Head(ctx, repo)
}

func (tabBlocks) Previous(context.Context, block.Ref) (block.Ref, error) { return block.Ref{}, nil }
