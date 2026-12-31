package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/Masterminds/semver/v3"
	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// What makes the demo's offerings (515-S5b), served by the same kernel the
// CLI and MCP read: GET /api/block/list, /api/block/get?detail=install
// (each producer per member, its cloud identity and the policy generated
// from the offerings that use it) and /api/block/get on the offering (its
// producer per environment). Two producer declarations sit on the hub's
// registry: cloudnative-pg installs on the hub (hub-eu-west) and is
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
		Provenance: block.Provenance{Signer: "oidc:alice@example.com"}}
}

func demoProducerBlocks() []block.Block {
	return []block.Block{
		demoProducerBlock("cloudnative-pg", "0.23.0", "kind: Producer\nname: cloudnative-pg\nversion: 0.23.0\nspec:\n  type: chart\n"+
			"  package: oci://ghcr.io/cloudnative-pg/charts/cloudnative-pg@"+makerDigest("cloudnative-pg 0.23.0")+"\n  install:\n    - member: "+demoHubName+"\n"),
		demoProducerBlock("provider-aws", "1.14.0", "kind: Producer\nname: provider-aws\nversion: 1.14.0\nspec:\n  type: provider\n"+
			"  package: xpkg.upbound.io/upbound/provider-aws@"+makerDigest("provider-aws 1.14.0")+"\n  install:\n    - member: "+demoHubName+"\n    - member: eu-prod\n"+
			"  identity:\n"+
			"    - {member: "+demoHubName+", cloud: aws, source: IRSA, principal: \"arn:aws:iam::123456789012:role/pacto-provider-aws-"+demoHubName+"\"}\n"+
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
		Provenance: block.Provenance{Signer: "oidc:alice@example.com"}}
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
	return demoTabKernel(byRef, q, nil)
}

// demoTabKernel is demoBlockKernel over tab, what a person published in the
// tab (nil keeps nothing): its registry lists them first, the ladder and
// gate planners plan against them and the kernel reads the newest map.
func demoTabKernel(byRef map[string]*contract.Bundle, q func() *fleet.Query, tab *tabPublished) *block.Kernel {
	producers := demoProducerBlocks()
	reg := tabBlocks{tab: tab, q: q, own: append(append(producerBlocks(producers), demoPostgresOffering(producers)), append(append(append(demoSettingsHistory(), demoAgentAccess()...), demoPlacements()...), append(append(append(demoGateBlocks(), demoCatalogBlocks()...), demoSourceBlocks()...), demoPlatformMap())...)...)}
	if byRef != nil {
		reg.fleet = embedBlocks(byRef)
	}
	held := func(name, version string) block.InstalledProducer {
		return block.InstalledProducer{Name: name, Digest: makerDigest(name + " " + version), Health: "Healthy"}
	}
	inventory := map[string][]block.InstalledProducer{demoHubName: {held("cloudnative-pg", "0.23.0"), held("provider-aws", "1.14.0")}, "eu-prod": {}}
	svc := demoServicePlanner{q: q, byRef: byRef, tab: tab}
	return block.NewKernel(block.Options{Registry: reg, Signer: demoKernelSigner, Planners: map[block.Kind]block.Planner{block.KindOffering: demoContractEdits{demoOfferingPlanner{svc}, svc, reg.own}, block.KindService: svc, block.KindSource: demoSourcePlanner{reg}, block.KindProducer: demoProducerPlanner{},
		block.KindSettings: demoDocumentPlanner{kind: block.KindSettings}, block.KindAgentAccess: demoDocumentPlanner{kind: block.KindAgentAccess},
		block.KindLadder: demoDocumentPlanner{kind: block.KindLadder, tab: tab, q: q}, block.KindPolicy: demoDocumentPlanner{kind: block.KindPolicy, tab: tab}, block.KindPlacement: demoDocumentPlanner{kind: block.KindPlacement}, block.KindCatalog: demoDocumentPlanner{kind: block.KindCatalog},
		block.KindGoldenPath: demoContractEdits{demoGoldenPathPlanner{q}, svc, reg.own}, block.KindAdoption: demoAdoptionPlanner{},
		block.KindInterface: demoContractEdits{demoCanonicalPlanner{svc}, svc, reg.own}, block.KindAdapter: demoContractEdits{demoCanonicalPlanner{svc}, svc, reg.own}},
		Inventory:  demoInventory{},
		Repository: demoRepository(q),
		Uses:       demoUses(q),
		Runs:       tab.runsOf,
		// where a target reports a service running, apart from its Stages: a gateway with Stages that runs nothing yet is
		// delivered there, not running (the fleet's prerequisites read, cold test 17 B2)
		Running: func(_ context.Context, repo string) []string { return q().TargetEnvironments(path.Base(repo)) },
		Facts: func(context.Context) block.Facts {
			return block.Facts{Read: true, Producers: inventory, Map: tab.platformMap()}
		}})
}

// tabBlocks reads what a person published in the tab first, then the
// producer registry, then the fleet's bundles by their pinned reference.
type tabBlocks struct {
	tab   *tabPublished
	own   producerBlocks
	fleet embedBlocks
	// q is the fleet the tab reads: a service listing lists its published
	// services (fleetServiceBlocks), so the registry index declare, the
	// builder's Add list and the route panel read holds what the fleet's
	// revisions were read from (R13-11)
	q func() *fleet.Query
}

func (r tabBlocks) query() *fleet.Query {
	if r.q == nil {
		return nil
	}
	return r.q()
}

// fleetServiceBlocks is the newest published (never a preview's) revision
// of every service repository snap read, as a service block, by repository.
func fleetServiceBlocks(snap *fleet.FleetSnapshot) []block.Block {
	serviceBlocksMu.Lock()
	defer serviceBlocksMu.Unlock()
	if serviceBlocksOf != snap {
		serviceBlocksOf, serviceBlocks = snap, readServiceBlocks(snap)
	}
	return serviceBlocks
}

// serviceBlocks is fleetServiceBlocks memoized for the one snapshot the tab
// reads now (serviceBlocksOf): a listing per request never walks every
// revision again.
var (
	serviceBlocksMu sync.Mutex
	serviceBlocksOf *fleet.FleetSnapshot
	serviceBlocks   []block.Block
)

func readServiceBlocks(snap *fleet.FleetSnapshot) []block.Block {
	newest := map[string]block.Block{}
	for _, r := range snap.Revisions {
		repo, digest, ok := strings.Cut(strings.TrimPrefix(r.ResolvedRef, contract.OCIScheme), "@")
		if !ok || r.Tried() || r.Contract == nil {
			continue
		}
		b := block.FromBundle(block.Ref{Repo: repo, Version: r.Version, Digest: digest}, r.Contract, nil)
		if was, seen := newest[repo]; b.Kind == block.KindService && (!seen || newerVersion(b.Version, was.Version)) {
			newest[repo] = b
		}
	}
	out := make([]block.Block, 0, len(newest))
	for _, repo := range slices.Sorted(maps.Keys(newest)) {
		out = append(out, newest[repo])
	}
	return out
}

// newerVersion reports whether a is a newer version than b (an unreadable
// one is never newer).
func newerVersion(a, b string) bool {
	va, err := semver.NewVersion(a)
	if err != nil {
		return false
	}
	vb, err := semver.NewVersion(b)
	return err != nil || va.GreaterThan(vb)
}

func (r tabBlocks) Resolve(ctx context.Context, ref block.Ref) (block.Block, error) {
	if b, ok := r.tab.resolve(ctx, ref); ok {
		return b, nil
	}
	b, err := r.own.Resolve(ctx, ref)
	if errors.Is(err, block.ErrNotFound) && r.fleet != nil {
		return r.fleet.Resolve(ctx, ref)
	}
	return b, err
}

func (r tabBlocks) List(ctx context.Context, q block.ListQuery) (block.ListPage, error) {
	// a listing filters by name before it holds a block, as the registry's own lister does (internal/app block list):
	// registry.held asks one name per service, and a copy of every service block per question was the cost at scale
	page, err := r.own.List(ctx, q)
	page.Blocks = slices.DeleteFunc(append(r.tab.list(q), page.Blocks...), func(b block.Block) bool { return !q.Named(b.Name) })
	if fq := r.query(); fq != nil && err == nil && q.Kind == block.KindService {
		named := map[string]bool{}
		for _, b := range page.Blocks {
			named[b.Name] = true
		}
		for _, b := range fleetServiceBlocks(fq.SnapshotForSerialization()) {
			if !named[b.Name] && q.Named(b.Name) {
				page.Blocks = append(page.Blocks, b)
			}
		}
	}
	return page, err
}

func (r tabBlocks) Head(ctx context.Context, repo string) (string, error) {
	for _, b := range r.tab.newest() {
		if b.Ref.Repo == repo {
			return b.Ref.Digest, nil
		}
	}
	if d, err := r.own.Head(ctx, repo); d != "" || err != nil || r.fleet == nil {
		return d, err
	}
	return r.fleet.Head(ctx, repo)
}

func (tabBlocks) Previous(context.Context, block.Ref) (block.Ref, error) { return block.Ref{}, nil }

// demoTrustedPublishers are the publishers the tab's installation trusts for
// producer packages: those of the two producers it already runs.
var demoTrustedPublishers = []string{"xpkg.upbound.io/upbound", "ghcr.io/cloudnative-pg"}

// demoProducerPlanner plans a producer in the tab as an installation does
// before it reads the package: the package is pinned by digest
// (ParameterOutOfRange) and its publisher is trusted
// (BlockPublisherNotTrusted). A removal the kernel lets through plans the
// empty declaration; the tab signs nothing, so nothing publishes.
type demoProducerPlanner struct{}

func (demoProducerPlanner) Plan(_ context.Context, c block.Change) (block.Plan, error) {
	if c.Action == block.ActionDelete || c.Action == block.ActionRetire {
		return block.Plan{Name: c.Name, IntentDigest: digestOf("removed producer/" + c.Name)}, nil
	}
	if c.Edit == nil || c.Edit.Values == nil {
		return block.Plan{}, refusal.New(refusal.ArgumentInvalid, "values", "a producer plan takes its declaration as values, nothing else")
	}
	// a change to a published producer sets only what changed, over its newest declaration (the Edit and the cloud
	// identity of Data sources send one field): a package it already names is never asked for again (round 9 B6)
	spec, version := demoProducerSpec(c.Name)
	for k, v := range c.Edit.Values {
		spec[k] = v
	}
	pkg, _ := spec["package"].(string)
	// the version as the installation drafts it: the change's, the package tag's, else the newest declaration's
	decl, _ := yaml.Marshal(map[string]any{"kind": "Producer", "name": c.Name, "version": producer.DraftVersion(c.Version, pkg, version), "spec": spec}) // decoded values always marshal
	out := block.Plan{Name: c.Name, Declarations: decl, IntentDigest: digestOf("producer\n" + string(decl))}
	out.Refusals = demoProducerRefusals(pkg)
	return out, nil
}

// demoProducerSpec is the spec and version of the newest declaration of
// the producer name, or an empty spec for a producer the tab does not declare.
func demoProducerSpec(name string) (map[string]any, string) {
	for _, b := range demoProducerBlocks() {
		var d struct {
			Version string         `yaml:"version"`
			Spec    map[string]any `yaml:"spec"`
		}
		if b.Name == name && yaml.Unmarshal(b.Files[producer.File], &d) == nil && d.Spec != nil {
			return d.Spec, d.Version
		}
	}
	return map[string]any{}, ""
}

// demoProducerRefusals is what the tab's installation refuses in a package
// reference before it reads the package.
func demoProducerRefusals(pkg string) []refusal.Refusal {
	if strings.TrimSpace(pkg) == "" {
		return []refusal.Refusal{*refusal.New(refusal.ParameterRequired, "package", "Name the package: an OCI reference pinned by digest.")}
	}
	ref, digest, pinned := strings.Cut(strings.TrimPrefix(pkg, "oci://"), "@sha256:")
	if !pinned || len(digest) != 64 || strings.Trim(digest, "0123456789abcdef") != "" {
		return []refusal.Refusal{*refusal.New(refusal.ParameterOutOfRange, "package", "The package "+pkg+" is not pinned by digest: add @sha256:<digest> so every cluster installs the same bytes")}
	}
	if !slices.ContainsFunc(demoTrustedPublishers, func(p string) bool { return strings.HasPrefix(ref, p+"/") }) {
		return []refusal.Refusal{*refusal.New(refusal.BlockPublisherNotTrusted, "package", "its publisher is no publisher trusted for producer: add it in Settings, or pick a package from "+strings.Join(demoTrustedPublishers, ", "))}
	}
	return nil
}

// Publish writes nothing: the tab signs nothing.
func (demoProducerPlanner) Publish(context.Context, block.Plan, block.Approval) (block.Ref, error) {
	return block.Ref{}, refusal.New(refusal.PersonSigningUnavailable, dashboard.RequestPath, demoDocumentNoPublish)
}
