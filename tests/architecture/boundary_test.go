// Package architecture holds static import-boundary gates for the Pacto monorepo.
//
// The dependency direction MUST be:
//
//	k8s operator -> k8s collector -> Pacto evidence/evaluation APIs -> Pacto core
//
// The platform-neutral core packages below must NEVER acquire a Kubernetes,
// controller-runtime, or integration dependency (directly or transitively), so
// that external/third-party collectors can consume the core without pulling k8s.
package architecture

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// corePackages are the platform-neutral packages that must stay k8s-free.
//
// This is the full set of engine packages the k8s integration consumes (its
// v2/pkg/... import closure). Everything here MUST remain consumable by an
// external collector without pulling k8s.
//
// pkg/dashboard used to be excluded because it embedded its own client-go
// ingestion stack. That stack is gone: the dashboard now reads a fleet snapshot
// its caller builds, so the cluster client lives on the caller's side of the
// seam and the dashboard is a rendering layer over the same platform-neutral
// core as everything else here. Keeping it gated is what stops that from
// silently reverting.
//
// pkg/contractview is the rendering half of that layer, split out so pkg/doc can
// render one bundle offline without linking a server. It is gated for the same
// reason and more strictly: it is the leaf both the dashboard and the offline
// exporter build on, so a k8s edge here would reach every consumer of either.
var corePackages = []string{
	"github.com/trianalab/pacto/v5/internal/fleetgen",
	"github.com/trianalab/pacto/v5/pkg/adapterkit/...",
	"github.com/trianalab/pacto/v5/pkg/auditlog/...",
	"github.com/trianalab/pacto/v5/pkg/backstage/...",
	"github.com/trianalab/pacto/v5/pkg/block/...",
	"github.com/trianalab/pacto/v5/pkg/catalog/...",
	"github.com/trianalab/pacto/v5/pkg/contract/...",
	"github.com/trianalab/pacto/v5/pkg/contractview/...",
	"github.com/trianalab/pacto/v5/pkg/dashboard/...",
	"github.com/trianalab/pacto/v5/pkg/delivery/...",
	"github.com/trianalab/pacto/v5/pkg/detect/...",
	"github.com/trianalab/pacto/v5/pkg/envoffering/...",
	"github.com/trianalab/pacto/v5/pkg/evidence/...",
	"github.com/trianalab/pacto/v5/pkg/evidenceenvelope/...",
	"github.com/trianalab/pacto/v5/pkg/evidenceingest/...",
	"github.com/trianalab/pacto/v5/pkg/externalcatalog/...",
	"github.com/trianalab/pacto/v5/pkg/externalid/...",
	"github.com/trianalab/pacto/v5/pkg/finding/...",
	"github.com/trianalab/pacto/v5/pkg/fleet/...",
	"github.com/trianalab/pacto/v5/pkg/graph/...",
	"github.com/trianalab/pacto/v5/pkg/impact/...",
	"github.com/trianalab/pacto/v5/pkg/managedres/...",
	"github.com/trianalab/pacto/v5/pkg/memberlink/...",
	"github.com/trianalab/pacto/v5/pkg/oci/...",
	"github.com/trianalab/pacto/v5/pkg/ociindex", // exact: its registry adapter subpackage needs oras
	"github.com/trianalab/pacto/v5/pkg/orgindex/...",
	"github.com/trianalab/pacto/v5/pkg/positioning/...",
	"github.com/trianalab/pacto/v5/pkg/refusal/...",
	"github.com/trianalab/pacto/v5/pkg/otelobserver/...",
	"github.com/trianalab/pacto/v5/pkg/probe/...",
	"github.com/trianalab/pacto/v5/pkg/producer/...",
	"github.com/trianalab/pacto/v5/pkg/readiness/...",
	"github.com/trianalab/pacto/v5/pkg/reconcile/...",
	"github.com/trianalab/pacto/v5/pkg/runrecord",       // exact: its registry subpackage needs oras
	"github.com/trianalab/pacto/v5/pkg/runrecord/stats", // exact: the registry subpackage stays outside
	"github.com/trianalab/pacto/v5/pkg/runtimefacts/...",
	"github.com/trianalab/pacto/v5/pkg/schemax/...",
	"github.com/trianalab/pacto/v5/pkg/semver/...",
	"github.com/trianalab/pacto/v5/pkg/validation/...",
	"github.com/trianalab/pacto/v5/pkg/vuln/...",
	"github.com/trianalab/pacto/v5/pkg/workloadmanager/...",
	"github.com/trianalab/pacto/v5/pkg/wrapgen/...",
}

// forbiddenPrefixes are import-path prefixes a core package may never reach.
var forbiddenPrefixes = []string{
	"k8s.io/",
	"sigs.k8s.io/",
	"github.com/trianalab/pacto/integrations/", // no core -> integration edge
	// The registry client belongs behind the evidence Store adapter
	// (internal/evidenceoci). pkg/evidenceingest owns the port and the HTTP host;
	// if it could reach a registry directly the store would stop being swappable
	// and an external collector would inherit registry credentials it never needs.
	"oras.land/",
	// The kernel collector lives in internal/runtimewatch/ebpf, behind `pacto
	// agent`; pkg/runtimefacts carries its facts without linking the loader.
	"github.com/cilium/ebpf",
}

// evidenceConsumers read accepted evidence. They must reach it ONLY through the
// Evidence Server's HTTP DTO: no registry client, no credentials, no referrers
// enumeration of their own.
var evidenceConsumers = []string{
	"github.com/trianalab/pacto/v5/pkg/dashboard/...",
	"github.com/trianalab/pacto/v5/internal/fleetsrc/...",
}

func TestEvidenceConsumersNeverReachTheRegistryStore(t *testing.T) {
	const store = "github.com/trianalab/pacto/v5/internal/evidenceoci"
	for _, pkg := range evidenceConsumers {
		for _, dep := range deps(t, pkg) {
			if dep == store || strings.HasPrefix(dep, "oras.land/") {
				t.Errorf("boundary violation: evidence consumer %q reaches %q; it must read evidence over the Evidence Server HTTP DTO", pkg, dep)
			}
		}
	}
}

// catalogForbidden are the delivery mechanisms the contract-catalog core must
// never reach. The catalog answers what a set of contract roots and their
// closure contain; the moment it depends on a protocol, a command line, an HTTP
// server or a cluster, that answer becomes a property of one delivery mechanism
// instead of a property of the contracts.
var catalogForbidden = []string{
	"github.com/trianalab/pacto/v5/internal/mcp",
	"github.com/trianalab/pacto/v5/internal/cli",
	"github.com/trianalab/pacto/v5/pkg/dashboard",
	"github.com/trianalab/pacto/v5/integrations/",
	"github.com/trianalab/pacto/integrations/",
	"k8s.io/",
	"sigs.k8s.io/",
}

// catalogAllowedPacto is everything inside this repository the catalog core may
// import. Reference parsing, credentials, caching and registry access reach it
// through the caller-supplied Resolver port instead, which is what keeps the
// catalog model reusable and keeps its tests hermetic.
var catalogAllowedPacto = map[string]bool{
	"github.com/trianalab/pacto/v5/pkg/catalog":  true,
	"github.com/trianalab/pacto/v5/pkg/contract": true,
	// The leaves pkg/contract parses with: no registry, network or delivery
	// mechanism in any of them.
	"github.com/trianalab/pacto/v5/pkg/boundio": true,
	"github.com/trianalab/pacto/v5/pkg/digest":  true,
	"github.com/trianalab/pacto/v5/pkg/k8sname": true,
	"github.com/trianalab/pacto/v5/pkg/semver":  true,
	"github.com/trianalab/pacto/v5/pkg/words":   true,
}

func TestCatalogCoreIsFrameworkIndependent(t *testing.T) {
	for _, dep := range deps(t, "github.com/trianalab/pacto/v5/pkg/catalog/...") {
		for _, bad := range catalogForbidden {
			if strings.HasPrefix(dep, bad) {
				t.Errorf("boundary violation: the catalog core reaches %q (prefix %q); catalog semantics must not depend on a delivery mechanism", dep, bad)
			}
		}
		if strings.HasPrefix(dep, "github.com/trianalab/pacto/") && !catalogAllowedPacto[dep] {
			t.Errorf("boundary violation: the catalog core reaches Pacto package %q; it may reuse only pkg/contract and its leaves, and everything else belongs behind the Resolver port", dep)
		}
	}
}

// TestTheFleetNeverReachesTheCatalog keeps the two knowledge models apart.
//
// pkg/catalog answers what a set of contract roots and their closure DECLARE. It
// is a frozen discovery session: no runtime observation, no source health, no
// staleness, and nothing in it outlives the call that produced it. pkg/fleet
// answers what is actually RUNNING, from live sources that each carry their own
// availability and completeness.
//
// An import edge would dissolve that. A declaration-only closure would become
// reachable as operational truth: a revision that exists only because someone
// pointed the catalog at a repository would appear as a fleet record, and a
// catalog closure that is complete (every declared reference resolved) would be
// readable as a fleet that is complete (every source answered), which is a
// different claim about a different world.
//
// The opposite direction is already closed by TestCatalogCoreIsFrameworkIndependent:
// pkg/fleet is absent from catalogAllowedPacto, so the catalog cannot reach the
// fleet either. This is the half that was unguarded.
func TestTheFleetNeverReachesTheCatalog(t *testing.T) {
	const catalogRoot = "github.com/trianalab/pacto/v5/pkg/catalog"
	for _, dep := range deps(t, "github.com/trianalab/pacto/v5/pkg/fleet/...") {
		if dep == catalogRoot || strings.HasPrefix(dep, catalogRoot+"/") {
			t.Errorf("boundary violation: pkg/fleet reaches %q; a frozen contract-catalog session is declaration-only knowledge and must never be readable as operational fleet truth", dep)
		}
	}
}

// TestEvidenceAndFindingNeverImportEachOther keeps an observation apart from a
// judgement about one.
//
// pkg/evidence records what a collector saw, and deliberately has no way to say
// something is absent: evidence.Outcome is Observed/Unsupported/Failed/Stale/
// Insufficient and there is no OutcomeAbsent. pkg/finding records a verdict
// reached by comparing a contract against evidence, and distinguishes
// CategoryMissingEvidence (we could not look) from CategoryInconclusive (we
// looked and could not decide). validation.Evaluate is the single bridge.
//
// Either edge would collapse the distinction:
//
//   - pkg/evidence importing pkg/finding lets a collector ship verdicts alongside
//     its observations, so "we could not reach the workload" arrives already
//     rendered as a violation -- absence of evidence delivered as evidence of
//     absence, from the one layer that is defined to have no opinion.
//   - pkg/finding importing pkg/evidence lets a Finding carry an observation
//     payload instead of the metadata-only finding.EvidenceRef (source and
//     timestamp). A consumer could then re-derive the verdict from the embedded
//     payload, and its answer and Evaluate's answer would drift apart with no
//     way to tell which one the user is reading.
func TestEvidenceAndFindingNeverImportEachOther(t *testing.T) {
	const (
		evidencePkg = "github.com/trianalab/pacto/v5/pkg/evidence"
		findingPkg  = "github.com/trianalab/pacto/v5/pkg/finding"
	)
	for _, c := range []struct{ from, to, why string }{
		{evidencePkg, findingPkg, "a collector records what it observed, never a verdict about it"},
		{findingPkg, evidencePkg, "a finding cites evidence by metadata (finding.EvidenceRef), never by carrying an observation payload"},
	} {
		for _, dep := range deps(t, c.from) {
			if dep == c.to {
				t.Errorf("boundary violation: %s reaches %s; %s. The only bridge is validation.Evaluate.", c.from, c.to, c.why)
			}
		}
	}
}

// deps returns the full transitive import closure of a package pattern.
func deps(t *testing.T, pkg string) []string {
	t.Helper()
	out, err := exec.Command("go", "list", "-deps", "-f", "{{.ImportPath}}", pkg).CombinedOutput()
	if err != nil {
		t.Fatalf("go list -deps %s: %v\n%s", pkg, err, out)
	}
	return strings.Split(strings.TrimSpace(string(out)), "\n")
}

// leafPackages are the rule leaves (bounded reads, digest identity, version parsing,
// Kubernetes names, a count and its noun) that import no other Pacto package, so the domain model
// may build on them without inverting the layering.
var leafPackages = []string{
	"github.com/trianalab/pacto/v5/pkg/boundio",
	"github.com/trianalab/pacto/v5/pkg/digest",
	"github.com/trianalab/pacto/v5/pkg/k8sname",
	"github.com/trianalab/pacto/v5/pkg/semver",
	"github.com/trianalab/pacto/v5/pkg/words",
}

// TestContractIsTheLeaf keeps pkg/contract the domain layer every other
// package builds on (ARCHITECTURE.md, strict layering): it may reach no other
// Pacto package but the rule leaves, which reach none, or the layering
// inverts and an import cycle is one edit away.
func TestContractIsTheLeaf(t *testing.T) {
	const self = "github.com/trianalab/pacto/v5/pkg/contract"
	for _, dep := range deps(t, self) {
		if strings.HasPrefix(dep, "github.com/trianalab/pacto/") && dep != self && !slices.Contains(leafPackages, dep) {
			t.Errorf("boundary violation: pkg/contract reaches %q; the domain model imports no other Pacto package", dep)
		}
	}
	// a leaf reaches no Pacto package but another rule leaf that itself reaches none (a pure leaf, computed here from go
	// list): the layering stays two levels deep and a tree, whichever leaf builds on which
	pacto := map[string][]string{}
	for _, leaf := range leafPackages {
		pacto[leaf] = pactoDeps(t, leaf)
	}
	for _, leaf := range leafPackages {
		for _, dep := range pacto[leaf] {
			if !slices.Contains(leafPackages, dep) || len(pacto[dep]) > 0 {
				t.Errorf("boundary violation: leaf %s reaches %q, which is no rule leaf that reaches no Pacto package", leaf, dep)
			}
		}
	}
}

// pactoDeps is every Pacto package pkg reaches, itself left out.
func pactoDeps(t *testing.T, pkg string) []string {
	t.Helper()
	var out []string
	for _, dep := range deps(t, pkg) {
		if strings.HasPrefix(dep, "github.com/trianalab/pacto/") && dep != pkg {
			out = append(out, dep)
		}
	}
	return out
}

// TestWorkloadShapeReadsNoCluster keeps pkg/workloadshape a standard
// library leaf: it reads a decoded workload object, so a folder reader that
// must never reach a cluster may share it with the cluster source.
func TestWorkloadShapeReadsNoCluster(t *testing.T) {
	const self = "github.com/trianalab/pacto/v5/pkg/workloadshape"
	for _, dep := range deps(t, self) {
		for _, bad := range []string{"k8s.io/", "sigs.k8s.io/", "github.com/trianalab/pacto/"} {
			if strings.HasPrefix(dep, bad) && dep != self {
				t.Errorf("boundary violation: pkg/workloadshape reaches %q; it imports only the standard library", dep)
			}
		}
	}
}

// TestRefusalIsALeaf keeps pkg/refusal on the standard library alone, so
// every layer (pkg/delivery, pkg/publish, internal/*, the WASM demo and the
// operator) imports the catalog without a cycle.
func TestRefusalIsALeaf(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "-f", "{{if not .Standard}}{{.ImportPath}}{{end}}", "github.com/trianalab/pacto/v5/pkg/refusal").CombinedOutput()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, out)
	}
	if got := strings.TrimSpace(string(out)); got != "github.com/trianalab/pacto/v5/pkg/refusal" {
		t.Errorf("boundary violation: pkg/refusal reaches %q; it imports only the standard library", got)
	}
}

// TestBlockImportsNoDelivery keeps the block kernel below every caller:
// pkg/delivery's gates, the CLI and the adapters call block.Check, so
// pkg/block reaching pkg/delivery, internal/* or an adapter would invert
// the layering (one validator, called from every layer).
func TestBlockImportsNoDelivery(t *testing.T) {
	const mod = "github.com/trianalab/pacto/v5/"
	for _, dep := range deps(t, mod+"pkg/block/...") {
		for _, bad := range []string{mod + "pkg/delivery", mod + "internal/", mod + "pkg/wrapgen", mod + "pkg/managedres", "github.com/trianalab/pacto/integrations/"} {
			if strings.HasPrefix(dep, bad) {
				t.Errorf("boundary violation: pkg/block reaches %q; the kernel imports no delivery, internal package or adapter", dep)
			}
		}
	}
}

// TestPublicPackagesNeverReachInternal keeps pkg/* importable by external Go
// programs: a pkg/* -> internal/* edge would compile here and fail for every
// outside caller, and drag the CLI's wiring into the public API.
func TestPublicPackagesNeverReachInternal(t *testing.T) {
	for _, dep := range deps(t, "github.com/trianalab/pacto/v5/pkg/...") {
		if strings.HasPrefix(dep, "github.com/trianalab/pacto/v5/internal/") {
			t.Errorf("boundary violation: a pkg/* package reaches %q; public packages must not depend on internal/*", dep)
		}
	}
}

func TestCorePackagesHaveNoKubernetesOrIntegrationDeps(t *testing.T) {
	for _, pkg := range corePackages {
		for _, dep := range deps(t, pkg) {
			for _, bad := range forbiddenPrefixes {
				if strings.HasPrefix(dep, bad) {
					t.Errorf("boundary violation: core package pattern %q transitively imports forbidden %q (prefix %q)", pkg, dep, bad)
				}
			}
		}
	}
}

// TestDeliveryRecordIsKubernetesFree keeps pkg/deliveryrecord, where the
// hub's join reading lives, usable by the operator module: it reaches the
// registry (so it is not a core package, which may never reach oras) and
// never a Kubernetes client, an integration or the CLI's internal packages,
// so the operator's promoter computes the join states the hub's surfaces do.
func TestDeliveryRecordIsKubernetesFree(t *testing.T) {
	const mod = "github.com/trianalab/pacto/v5/"
	for _, dep := range deps(t, mod+"pkg/deliveryrecord/...") {
		for _, bad := range []string{"k8s.io/", "sigs.k8s.io/", "github.com/trianalab/pacto/integrations/", mod + "integrations/", mod + "internal/"} {
			if strings.HasPrefix(dep, bad) {
				t.Errorf("boundary violation: pkg/deliveryrecord reaches %q; it stays Kubernetes-free", dep)
			}
		}
	}
}

// TestInferredContractIsKubernetesFree keeps pkg/inferredcontract usable by
// the CLI and the operator alike: it publishes through pkg/publish (which
// reaches the registry, so it is not a core package) and never reaches a
// Kubernetes client, an integration or the CLI's internal packages. Only
// k8s.io/klog, the logger pkg/signing's sigstore dependencies log through,
// is allowed.
func TestInferredContractIsKubernetesFree(t *testing.T) {
	const mod = "github.com/trianalab/pacto/v5/"
	for _, dep := range deps(t, mod+"pkg/inferredcontract") {
		if strings.HasPrefix(dep, "k8s.io/klog/") {
			continue
		}
		for _, bad := range []string{"k8s.io/", "sigs.k8s.io/", "github.com/trianalab/pacto/integrations/", mod + "integrations/", mod + "internal/"} {
			if strings.HasPrefix(dep, bad) {
				t.Errorf("boundary violation: pkg/inferredcontract reaches %q; it stays Kubernetes-free", dep)
			}
		}
	}
}

// TestDiscoverReadsNoClusterOrRuntime keeps folder discovery a pure read of
// the repository: what Pacto infers for a contract comes from files, never
// from a cluster or runtime observation, so internal/discover reaches no
// Kubernetes client, runtime watcher, fleet source or the pactify package
// that drafts from a cluster. internal/ci, which plans a repository for a CI
// run, is held to the same fence.
func TestDiscoverReadsNoClusterOrRuntime(t *testing.T) {
	const mod = "github.com/trianalab/pacto/v5/"
	forbidden := []string{"k8s.io/", "sigs.k8s.io/", mod + "internal/k8sclient", mod + "internal/runtimewatch", mod + "pkg/runtimefacts", mod + "internal/fleetsrc", mod + "internal/pactify"}
	for _, pkg := range []string{"internal/discover", "internal/ci"} {
		for _, dep := range deps(t, mod+pkg) {
			for _, bad := range forbidden {
				if strings.HasPrefix(dep, bad) {
					t.Errorf("boundary violation: %s reaches %q; discovery and the CI plan read the repository only", pkg, dep)
				}
			}
		}
	}
}

// fleetPath is the package whose cluster views a gate must not read.
const fleetPath = "github.com/trianalab/pacto/v5/pkg/fleet"

// readerDependent are the parts of pkg/fleet's cluster views that change with
// who asks: the access marks and the records that carry them, a summary's
// shown-target count, the truncation of a restricted list and the Cluster
// filter. A cluster's id, name, source status and age are the same for every
// reader, so impact's stale-cluster rule may read them.
var (
	readerDependentObjects = []string{"ClusterRecord", "ClusterNoAccess", "ClusterReviewFailed", "ClusterNotReviewable"}
	readerDependentFields  = map[string][]string{"ClusterSummary": {"Access", "Targets"}, "ClusterRecord": nil, "EntityFilter": {"Cluster"}}
)

// TestNoGateReadsClusterAccess keeps cluster access marks, the records that
// carry them and the Cluster list filter out of every gate: they describe what
// one reader may see, so a gate that read them would pass or fail by who
// asked. It type-checks each gate package, so a selector is judged by the
// type it reads (a hub join list's Clusters is no fleet view) and no file is
// named.
func TestNoGateReadsClusterAccess(t *testing.T) {
	for _, pkg := range []string{"pkg/impact", "pkg/delivery", "internal/ci"} {
		fset, files, info := typecheck(t, "./"+pkg)
		for _, f := range files {
			for _, at := range clusterViewReads(fset, f, info) {
				t.Errorf("%s: a gate reads cluster access, a cluster record or the Cluster filter", at)
			}
		}
	}
}

// TestClusterViewReadsSeeded proves the rule sees real reads: a seeded gate
// that reads an access mark, a summary's Access, a record and the Cluster
// filter fails, and one that reads a cluster's status and a join list's
// Clusters passes.
func TestClusterViewReadsSeeded(t *testing.T) {
	bad := `package seed
import "` + fleetPath + `"
func a(s fleet.ClusterSummary, snap *fleet.FleetSnapshot) bool {
	_ = fleet.EntityFilter{Cluster: "c"}
	var f fleet.EntityFilter
	f.Cluster = "c"
	return s.Access == fleet.ClusterNoAccess || len(snap.Clusters) > 0
}`
	good := `package seed
import "` + fleetPath + `"
type joinList struct{ Clusters []string }
func b(s fleet.ClusterSummary, m fleet.ProductMeta, l joinList) bool {
	return s.Status == fleet.SourceStale && len(m.Clusters) > 1 && len(l.Clusters) > 0
}`
	if got := seededReads(t, bad); len(got) != 5 {
		t.Errorf("the seeded gate's reads: %v, want the filter twice, Access, the mark and the records", got)
	}
	if got := seededReads(t, good); len(got) != 0 {
		t.Errorf("reader-independent reads flagged: %v", got)
	}
}

func seededReads(t *testing.T, src string) []string {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "seed.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, exports := listExports(t, "./pkg/fleet")
	info := newInfo()
	if _, err := (&types.Config{Importer: exportImporter(fset, exports)}).Check("seed", fset, []*ast.File{f}, info); err != nil {
		t.Fatal(err)
	}
	return clusterViewReads(fset, f, info)
}

// clusterViewReads lists, as file:line, every read of a reader-dependent
// part of a fleet cluster view in f.
func clusterViewReads(fset *token.FileSet, f *ast.File, info *types.Info) []string {
	var out []string
	at := func(n ast.Node) {
		out = append(out, filepath.Base(fset.Position(n.Pos()).Filename)+":"+strconv.Itoa(fset.Position(n.Pos()).Line))
	}
	fleetNamed := func(t types.Type) string {
		for {
			p, ok := t.(*types.Pointer)
			if !ok {
				break
			}
			t = p.Elem()
		}
		if n, ok := t.(*types.Named); ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == fleetPath {
			return n.Obj().Name()
		}
		return ""
	}
	carriesRecord := func(t types.Type) bool { return strings.Contains(t.String(), fleetPath+".ClusterRecord") }
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.SelectorExpr:
			if sel := info.Selections[n]; sel != nil && sel.Kind() == types.FieldVal {
				recv := fleetNamed(sel.Recv())
				fields, banned := readerDependentFields[recv]
				if (banned && (fields == nil || slices.Contains(fields, n.Sel.Name))) || (recv != "" && (n.Sel.Name == "ClustersTruncated" || carriesRecord(sel.Type()))) {
					at(n)
				}
			} else if o := info.Uses[n.Sel]; o != nil && o.Pkg() != nil && o.Pkg().Path() == fleetPath && slices.Contains(readerDependentObjects, o.Name()) {
				at(n)
			}
		case *ast.CompositeLit:
			if tv, ok := info.Types[n]; ok && fleetNamed(tv.Type) == "EntityFilter" && slices.ContainsFunc(n.Elts, func(e ast.Expr) bool {
				kv, ok := e.(*ast.KeyValueExpr)
				k, isID := kv.Key.(*ast.Ident)
				return ok && isID && k.Name == "Cluster"
			}) {
				at(n)
			}
		}
		return true
	})
	return out
}

func newInfo() *types.Info {
	return &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Uses: map[*ast.Ident]types.Object{}, Selections: map[*ast.SelectorExpr]*types.Selection{}}
}

// listExports is pkg's own Go files and the export data of everything it
// imports, from go list (the build cache answers a warm run).
func listExports(t *testing.T, pkg string) (goFiles []string, exports map[string]string) {
	t.Helper()
	cmd := exec.Command("go", "list", "-export", "-deps", "-json=ImportPath,Dir,GoFiles,Export,DepOnly", pkg)
	cmd.Dir = repoRoot(t)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list -export %s: %v", pkg, err)
	}
	exports = map[string]string{}
	for dec := json.NewDecoder(bytes.NewReader(out)); dec.More(); {
		var p struct {
			ImportPath, Dir, Export string
			GoFiles                 []string
			DepOnly                 bool
		}
		if err := dec.Decode(&p); err != nil {
			t.Fatal(err)
		}
		exports[p.ImportPath] = p.Export
		if !p.DepOnly {
			for _, f := range p.GoFiles {
				goFiles = append(goFiles, filepath.Join(p.Dir, f))
			}
		}
	}
	return goFiles, exports
}

func exportImporter(fset *token.FileSet, exports map[string]string) types.Importer {
	return importer.ForCompiler(fset, "gc", func(path string) (io.ReadCloser, error) {
		if e := exports[path]; e != "" {
			return os.Open(e) //nolint:gosec // a build cache path go list named
		}
		return nil, fmt.Errorf("no export data for %s", path)
	})
}

// typecheck parses and type-checks pkg's non-test files.
func typecheck(t *testing.T, pkg string) (*token.FileSet, []*ast.File, *types.Info) {
	t.Helper()
	paths, exports := listExports(t, pkg)
	fset := token.NewFileSet()
	var files []*ast.File
	for _, p := range paths {
		f, err := parser.ParseFile(fset, p, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	info := newInfo()
	if _, err := (&types.Config{Importer: exportImporter(fset, exports)}).Check(pkg, fset, files, info); err != nil {
		t.Fatalf("type-checking %s: %v", pkg, err)
	}
	return fset, files, info
}
