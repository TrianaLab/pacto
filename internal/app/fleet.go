package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/trianalab/pacto/v5/internal/ci"
	"github.com/trianalab/pacto/v5/internal/fleetsrc"
	"github.com/trianalab/pacto/v5/internal/k8sclient"
	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/backstage"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/detect"
	"github.com/trianalab/pacto/v5/pkg/externalcatalog"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/ociindex"
	ociregistry "github.com/trianalab/pacto/v5/pkg/ociindex/registry"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/workloadmanager"
)

// errNoBundleStore marks an OCI or cache source configured without a store.
var errNoBundleStore = errors.New("no bundle store configured (registry credentials/cache unavailable)")

// bundleStoreCacheDir returns the store's on-disk cache directory when it
// exposes one, else "" (the cache source then finds nothing).
func bundleStoreCacheDir(store any) string {
	if cs, ok := store.(oci.CacheLocator); ok {
		return cs.CacheDir()
	}
	return ""
}

// FleetOptions configures how a fleet snapshot is assembled from sources. Local
// bundle roots supply contract revisions; target-state fixture files supply
// operational targets for cluster-free demos and tests; Evidence Server URLs
// supply accepted-evidence targets ingested from remote producers. Additional
// source kinds (OCI, live Kubernetes) attach here without changing callers.
type FleetOptions struct {
	LocalRoots       []string
	TargetStateFiles []string
	// TerraformStates are local Terraform or OpenTofu state files whose
	// managed resources join the snapshot, type, id and region only.
	TerraformStates []string
	// EvidenceURLs are base URLs of Evidence Servers whose read-only Operational
	// Graph contribution is consumed over HTTP; each becomes a fleet source of
	// external targets. This is the ONLY way to read accepted evidence: the
	// records live in the contract registry, and only the Evidence Server holds
	// the credentials and the verification logic that make them meaningful.
	EvidenceURLs []string
	// MiraURLs are base URLs of Mira nodes whose /api/v1/map supplies observed
	// edges; operator configuration only, never taken from a request.
	MiraURLs []string
	// BackstageURL is the base URL of a Backstage catalog whose owners,
	// systems and dependencies join the snapshot as inferred values; operator
	// configuration, never taken from a request.
	BackstageURL string
	// BackstageToken is the catalog reader token, from PACTO_BACKSTAGE_TOKEN;
	// never echoed, sent only to BackstageURL and never to a detected endpoint.
	BackstageToken string
	// OpenCost are the OpenCost cost sources whose actual spend joins the
	// snapshot (see [fleet.Query.Cost]); operator configuration only.
	OpenCost []fleetsrc.OpenCostSpec
	// ObservationSources are offline OTLP/JSON trace files supplying
	// runtime-observed dependency edges; each becomes an observation source whose
	// edges Build folds into the snapshot as domain-qualified observed
	// relationships.
	ObservationSources []ObservationSourceSpec
	// CatalogRoots are contract roots whose whole dependency CLOSURE joins the
	// snapshot: each root is resolved and its declarations followed, so a bundle
	// that depends on a registry reference brings that reference in rather than
	// leaving a dangling edge. It is the same discovery `pacto mcp --root`
	// performs, through the same resolver, so the two cannot disagree.
	CatalogRoots []string
	// OCIRefs are registry references to include as published-baseline revisions.
	// Requires a configured BundleStore.
	OCIRefs []string
	// Provenance, when set, checks the signature and lists the referrers of
	// every revision the OCI source reads. One checker is shared across builds
	// so its memo outlives each refresh.
	Provenance *ProvenanceChecker
	// RegistryProbe, when set, probes each registry host the OCI source reads
	// and adds one Registry row per host to the detected providers.
	RegistryProbe fleetsrc.RegistryProbe
	// LongRunning says the process builds again later (the dashboard, pacto
	// mcp), so a background check started now can report on a later
	// build. A one-shot command never starts the default catalog's check.
	LongRunning bool
	// ExternalCatalogRef is the organization external catalog merged over the
	// default, as oci://REPOSITORY@sha256:DIGEST; a tag is refused.
	ExternalCatalogRef string
	// IncludeCache adds every bundle in the local OCI disk cache as an offline
	// baseline revision. Requires a configured BundleStore.
	IncludeCache bool
	// IncludeK8s adds a live source that reads Pacto CRs from the current
	// Kubernetes cluster as targets. An unreachable cluster surfaces as an
	// unavailable-source limitation rather than a build failure.
	IncludeK8s bool
	// K8sContexts are kubeconfig contexts read like IncludeK8s reads the
	// current one, each cluster once (also in a pod).
	K8sContexts []string
	// K8sNamespaces scopes the live Kubernetes sources; empty means all namespaces.
	K8sNamespaces []string
	// LiveEdges, set only by the dashboard, turns the trace backends the
	// operator detected into live edge sources sharing it; nil keeps them
	// detected rows (a laptop cannot reach their in-cluster URLs).
	LiveEdges *fleetsrc.LiveEdges
	// Detected adds what the operator detected as inferred provider rows:
	// k8s:<namespace>/<name> of its ConfigMap, read with the kubeconfig, or a
	// file holding the same JSON. The source is advisory; --k8s never adds it.
	Detected string
	// Fingerprints is a file (YAML or JSON) of the installation's workload
	// managers and promoters; each promoter found is a promotion row of the
	// workload source. Empty adds none.
	Fingerprints    string
	FreshnessWindow time.Duration
	// AdapterSilence is fleet.BuildOptions.AdapterSilence; zero keeps
	// fleet.DefaultAdapterSilence.
	AdapterSilence time.Duration
	Concurrency    int
	// DisallowPartial makes a single source failure fatal instead of yielding a
	// partial snapshot with explicit limitations.
	DisallowPartial bool
	// TargetSnapshot is one oci:// ref of a pacto-targets repository, whose
	// every cluster snapshot is read, or one or more pinned cluster-<uid> tags
	// or digests; empty reads none.
	TargetSnapshot []string
	// TargetSnapshotTrustFile is the delivery trust config the snapshots are
	// verified with; empty reads $PACTO_DELIVERY_TRUST.
	TargetSnapshotTrustFile string
	// ClusterJoins reads the member clusters a person approved in this hub
	// from the registry, each verified under its approved key; nil reads
	// none.
	ClusterJoins *JoinOptions
	// MemberLinks returns the hub's member link facts by cluster id at each
	// build; nil adds no source.
	MemberLinks func() map[string]fleet.ClusterLink
	// Now overrides the build clock (freshness classification); defaults to
	// time.Now. Injected in tests for deterministic staleness.
	Now func() time.Time
	// Index names the organization index impact reads: "" derives
	// <registry>/pacto-index from the provider reference, IndexNone reads
	// none, anything else is the repository. Only impact reads it.
	Index string
	// ReadIndex is an organization index repository whose every listed
	// service joins the snapshot: the newest entry of each, pulled by digest
	// with the same provenance and owner checks as OCIRefs, and the inferred
	// contracts they name under the installation's own pacto-inferred. Empty
	// reads none. Impact rebuilds and registry writes clear it
	// (withoutListings): an index alone never clears a gate.
	ReadIndex string
	// Discover are registry prefixes, host[/path], whose golden paths and
	// offerings join the snapshot: listed from <prefix>/pacto-index, then
	// _catalog. Requires a BundleStore. Impact and CIPlan ignore it
	// (withoutListings).
	Discover []string
	// extraSources join the configured ones. Impact uses it to add the new
	// revision when no configured source holds the changed service.
	extraSources []fleet.Source
	// indexSrc is the organization index impact reads, nil for none.
	indexSrc *indexSource
	// ladders, when set, gets the installation ladder each verified target
	// snapshot carries, by cluster; pacto ci reads promotions from it.
	ladders map[string]delivery.EnvironmentsView
}

// hasTargetInput reports whether o names a source of targets: a cluster, a
// target-state file, an Evidence Server or a target snapshot.
func (o FleetOptions) hasTargetInput() bool {
	return o.IncludeK8s || len(o.K8sContexts) > 0 || len(o.TargetStateFiles) > 0 || len(o.EvidenceURLs) > 0 || len(o.TargetSnapshot) > 0
}

// withoutListings is o without the sources that list a whole registry
// repository: what impact rebuilds and registry writes build from.
func (o FleetOptions) withoutListings() FleetOptions {
	o.ReadIndex = ""
	o.Discover = nil
	return o
}

// addedSources are the sources impact adds: extraSources, then the
// organization index when it reads one.
func (o FleetOptions) addedSources() []fleet.Source {
	if o.indexSrc == nil {
		return o.extraSources
	}
	return append(slices.Clone(o.extraSources), o.indexSrc)
}

// memberLinkSources is the carrier of the hub's member link facts when o
// has them.
func (o FleetOptions) memberLinkSources() []fleet.Source {
	if o.MemberLinks == nil {
		return nil
	}
	return []fleet.Source{fleetsrc.NewMemberLinkSource(o.MemberLinks)}
}

// ConsumerSources names, one printable entry each, the sources set in o that
// can name a consumer of a changed service, redacted: the one place that
// says which source flags can. LocalRoots never counts (it is the repository
// itself), and whether a source actually answered is read from the snapshot.
// Index never counts either: an index alone is never a consumer source, since
// without a target source it is CONSUMER_INDEX_UNCHECKED (509-S7 Decision 16).
func (o FleetOptions) ConsumerSources() []string {
	var out []string
	add := func(flag string, values ...string) {
		for _, v := range values {
			out = append(out, ci.Redact(strings.TrimSpace(flag+" "+v)))
		}
	}
	add("--root", o.CatalogRoots...)
	add("--oci", o.OCIRefs...)
	if o.IncludeCache {
		add("--cache", "")
	}
	ns := "(all namespaces)"
	if len(o.K8sNamespaces) > 0 {
		ns = "(namespace " + strings.Join(o.K8sNamespaces, ",") + ")"
	}
	if o.IncludeK8s {
		add("--k8s", ns)
	}
	for _, c := range o.K8sContexts {
		add("--context", c+" "+ns)
	}
	add("--evidence-url", o.EvidenceURLs...)
	add("--mira-source", o.MiraURLs...)
	add("--target-state", o.TargetStateFiles...)
	add("--target-snapshot", o.TargetSnapshot...)
	if o.Detected != "" {
		// Only the workloads the operator linked with no Pacto: alone it
		// never covers the cluster (see consumerEvidence).
		add("--detected", o.Detected+" (linked workloads only)")
	}
	for _, spec := range o.ObservationSources {
		add("--traces", spec.Path)
	}
	return out
}

// Fleet builds an immutable [fleet.FleetSnapshot] from the configured sources.
// The snapshot is a pure read model; query it with [fleet.NewQuery]. Source
// failures are surfaced as explicit limitations unless DisallowPartial is set.
func (s *Service) Fleet(ctx context.Context, opts FleetOptions) (*fleet.FleetSnapshot, error) {
	ctx = withReferrerCache(ctx) // one listing of each subject's referrers per read
	discover, err := checkDiscovers(opts.Discover)
	if err != nil {
		return nil, err
	}
	opts.Discover = discover
	cat, catLims, err := s.externalCatalog(ctx, opts)
	if err != nil {
		return nil, err
	}
	var sources []fleet.Source
	for i, root := range opts.LocalRoots {
		local := fleetsrc.NewLocalSource(sourceID("local", i, len(opts.LocalRoots)), root)
		local.Catalog = cat
		sources = append(sources, local)
	}
	if len(opts.CatalogRoots) > 0 {
		sources = append(sources, &catalogSource{id: "catalog", svc: s, roots: opts.CatalogRoots})
	}
	sources = append(sources, s.fileSources(opts, cat)...)
	// A malformed --detected ref is a usage error, refused before any read.
	remote, err := s.httpSources(opts)
	fp, fpErr := loadFingerprints(opts.Fingerprints)
	snaps, snapErr := s.targetSnapshotSources(ctx, opts)
	if err := errors.Join(err, CheckDetectedRef(opts.Detected), fpErr, snapErr); err != nil {
		return nil, err
	}
	sources = append(sources, remote...)
	for _, spec := range opts.ObservationSources {
		sources = append(sources, fleetsrc.NewObservationSource(spec.ID, spec.Root, spec.Path))
	}
	if len(opts.OCIRefs) > 0 {
		if s.BundleStore != nil {
			sources = append(sources, s.ociSourceFor("oci", opts.OCIRefs, opts))
		} else {
			sources = append(sources, fleet.NewFailingSource("oci", "oci", errNoBundleStore))
		}
	}
	if opts.IncludeCache {
		if s.BundleStore != nil {
			sources = append(sources, fleetsrc.NewCacheSource("cache", bundleStoreCacheDir(s.BundleStore)))
		} else {
			sources = append(sources, fleet.NewFailingSource("cache", "cache", errNoBundleStore))
		}
	}
	sources = append(sources, s.indexFleetSources(opts)...)
	sources = append(sources, s.registrySources(opts)...)
	sources = append(sources, s.installedSources(ctx, opts)...)
	if opts.IncludeK8s || len(opts.K8sContexts) > 0 {
		sources = append(sources, s.k8sSources(ctx, opts, fp.Promoters)...)
	}
	sources = append(sources, s.detectionSources(ctx, opts, slices.Concat(sources, snaps, opts.addedSources()))...)
	sources = append(sources, s.linkedSources(opts.Detected)...)
	sources = append(sources, snaps...)
	sources = append(sources, opts.memberLinkSources()...)
	sources = append(sources, opts.addedSources()...)
	if err := checkSourceIDsAreUnique(sources); err != nil {
		return nil, err
	}
	declarers := s.declarationSigners(ctx, opts)
	var declarersFor func(string) *fleet.DeclarationSignerPolicy
	if declarers != nil {
		// Each offering revision is judged with the owner policy read for
		// its own repository, as the provision gate reads it.
		declarersFor = func(repo string) *fleet.DeclarationSignerPolicy { return opts.Provenance.DeclarationSigners(ctx, repo) }
	}
	return fleet.Build(ctx, fleet.BuildOptions{
		DeclarationSigners:         declarers,
		DeclarationSignersFor:      declarersFor,
		AcceptedMarks:              s.marks(),
		ExternalCatalog:            cat,
		ExternalCatalogLimitations: catLims,
		Now:                        opts.Now,
		FreshnessWindow:            opts.FreshnessWindow,
		AdapterSilence:             opts.AdapterSilence,
		Concurrency:                opts.Concurrency,
		DisallowPartial:            opts.DisallowPartial,
		// The product answers say when freshness was not checked; the delivery
		// planner's own build leaves this false.
		DiscloseUncheckedFreshness: true,
	}, sources...)
}

// fileSources are the sources of the local files opts names: target-state
// fixtures and Terraform states, the states classified with cat.
func (s *Service) fileSources(opts FleetOptions, cat *externalcatalog.Catalog) []fleet.Source {
	var out []fleet.Source
	for i, path := range opts.TargetStateFiles {
		out = append(out, fleetsrc.NewTargetStateFileSource(sourceID("target-state", i, len(opts.TargetStateFiles)), path))
	}
	for i, path := range opts.TerraformStates {
		out = append(out, fleetsrc.NewTerraformStateSource(sourceID("tf-state", i, len(opts.TerraformStates)), path, cat, s.env().now))
	}
	for _, spec := range opts.OpenCost {
		out = append(out, fleetsrc.NewOpenCostSource(spec, nil, s.env().now))
	}
	return out
}

// ociSourceFor is the registry source id over refs with the provenance,
// owner-right and registry-probe checks opts asks for: every source that
// pulls published bundles is built here, so all are checked alike.
func (s *Service) ociSourceFor(id string, refs []string, opts FleetOptions) *fleetsrc.OCISource {
	src := fleetsrc.NewOCISource(id, s.BundleStore, refs)
	if opts.Provenance != nil {
		opts.Provenance.withAcceptances(s.revisionAcceptances(opts.Provenance))
		src.Provenance = opts.Provenance.withConformance(s.fleetAdapterProofs(opts.Detected, opts.Provenance.TrustedRoot))
		policy := s.fleetOwnerPolicy(opts.TargetSnapshotTrustFile)
		src.OwnerRights, src.Evidence = opts.Provenance.ownerRights(policy), opts.Provenance.evidenceOf(policy)
		src.ProvenanceBudget = opts.Provenance.Budget
	}
	src.RegistryProbe = opts.RegistryProbe
	if s.RegistryIndex {
		src.Tags = s.revisions.tags
	}
	return src
}

// fleetAdapterProofs is adapterProofs for a fleet read: under the trust the
// caller read, else under the trust the installation the detection at
// detected advertises, a keyless proof verified under trustedRoot (the
// --trusted-root the provenance check reads). Without either, who may attest
// adapters is unknown and adapterProofs says so.
func (s *Service) fleetAdapterProofs(detected, trustedRoot string) func(context.Context, string) adapterkit.Proofs {
	installation := s.InstallationConfig(detected)
	return func(ctx context.Context, ref string) adapterkit.Proofs {
		caller := BlockCallerOf(ctx)
		if installation != nil && !caller.Facts.Read {
			caller.Facts = InstallationFacts(installation(ctx))
			caller.Declare.Signing.TrustedRoot = cmp.Or(caller.Declare.Signing.TrustedRoot, trustedRoot)
		}
		return s.adapterProofs(WithBlockCaller(ctx, caller), ref)
	}
}

// declarationSigners is the installation signer policy a declared
// revision's signer is judged with. Only the registry sources (OCIRefs,
// ReadIndex and Discover) check provenance, so only they can show a declaration's
// cluster facts: without them none is read.
func (s *Service) declarationSigners(ctx context.Context, opts FleetOptions) *fleet.DeclarationSignerPolicy {
	if opts.Provenance == nil || (len(opts.OCIRefs) == 0 && opts.ReadIndex == "" && len(opts.Discover) == 0) || s.BundleStore == nil {
		return nil
	}
	// The owner policy is the installation's, read as this Service reads it
	// (its OwnerPolicyPath mount, else the signed target snapshots beside
	// the first repository the registry sources read).
	opts.Provenance.withOwnerPolicy(s.fleetOwnerPolicy(opts.TargetSnapshotTrustFile))
	repo := opts.ReadIndex
	if repo == "" {
		repo = slices.Concat(opts.Discover, opts.OCIRefs)[0]
	}
	return opts.Provenance.DeclarationSigners(ctx, repo)
}

// CheckDetectedRef refuses a --detected k8s: reference that does not name
// one ConfigMap as k8s:<namespace>/<name>. Any other value is a file, checked
// when it is read.
func CheckDetectedRef(ref string) error {
	rest, ok := strings.CutPrefix(ref, "k8s:")
	if !ok {
		return nil
	}
	if ns, name, _ := strings.Cut(rest, "/"); ns == "" || name == "" || strings.Contains(name, "/") {
		return fmt.Errorf("--detected %q is not k8s:<namespace>/<name>", ref)
	}
	return nil
}

// detectionReader is the advisory detection source of ref, checked by
// [CheckDetectedRef], nil when ref is empty: k8s:NS/NAME reads that
// ConfigMap, anything else is a file. A dynamic client that cannot be built
// is an unavailable source that says so. It is the one reader of a
// detection: the fleet and pacto ci's installation advertisement both use it.
func (s *Service) detectionReader(ref string) *fleetsrc.DetectionSource {
	const id = "detection"
	rest, ok := strings.CutPrefix(ref, "k8s:")
	switch {
	case ref == "":
		return nil
	case !ok:
		return fleetsrc.NewDetectionFileSource(id, ref, s.env().now)
	}
	ns, name, _ := strings.Cut(rest, "/")
	dyn, err := s.env().newDynamic()
	if err != nil {
		return fleetsrc.NewDetectionFailedSource(id, fmt.Errorf("%w: %w", fleetsrc.ErrDetectionNoCluster, err))
	}
	return fleetsrc.NewDetectionK8sSource(id, dyn, ns, name, s.env().now)
}

// linkedSources are the sources of the workloads the operator linked to a
// published contract with no Pacto, read from the detection at ref (checked
// by [CheckDetectedRef]), none when ref is empty: k8s:NS/NAME reads the
// linked key of that ConfigMap; a detection file has the linked file beside
// it when one is there. A dynamic client that cannot be built is an
// unavailable source that says so.
func (s *Service) linkedSources(ref string) []fleet.Source {
	const linkedID = "linked"
	rest, ok := strings.CutPrefix(ref, "k8s:")
	switch {
	case ref == "":
		return nil
	case !ok:
		if linked := filepath.Join(filepath.Dir(ref), delivery.LinkedConfigMapKey); fileThere(linked) {
			return []fleet.Source{fleetsrc.NewLinkedFileSource(linkedID, linked, s.env().now)}
		}
		return nil
	}
	ns, name, _ := strings.Cut(rest, "/")
	dyn, err := s.env().newDynamic()
	if err != nil {
		return []fleet.Source{fleetsrc.NewLinkedFailedSource(linkedID, fmt.Errorf("%w: %w", fleetsrc.ErrDetectionNoCluster, err))}
	}
	return []fleet.Source{fleetsrc.NewLinkedK8sSource(linkedID, dyn, ns, name, s.env().now)}
}

// fileThere reports whether path names something Stat can read.
func fileThere(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// liveEdgeIDs are, per detected kind a live edge source takes, the id of that
// source. A Collector entry is taken only by the OTLP receiver, when it runs;
// the service graph only reads it.
var liveEdgeIDs = map[string]string{"jaeger": "detected-jaeger", "tempo": serviceGraphID, "otel-collector": receiverID}

// InstallationConfig reads what the operator was configured with from the
// detection at ref (as [Service.detectionReader] reads it) on each call, for
// the installation capability: nil when ref is empty.
// ponytail: one read per call (one ConfigMap GET for k8s:); cache it with
// the published snapshot if a profile shows it hot.
func (s *Service) InstallationConfig(ref string) func(context.Context) (*fleet.InstallationDeclared, fleet.SourceState) {
	src := s.detectionReader(ref)
	if src == nil {
		return nil
	}
	// A file ref is a path on this host: remote callers read a fixed label.
	label := "a detection file"
	if strings.HasPrefix(ref, "k8s:") {
		label = ref
	}
	return func(ctx context.Context) (*fleet.InstallationDeclared, fleet.SourceState) {
		res, st := src.Read(ctx)
		return res.Declared(label), st
	}
}

// serviceGraphID and receiverID are the ids of the service-graph and OTLP
// receiver edge sources.
const (
	serviceGraphID = "detected-service-graph"
	receiverID     = "otlp-receiver"
)

// detectionSources are the detection sources of opts.Detected and the OTLP
// receiver's source. Only the dashboard (opts.LiveEdges set) reads live
// edges: it reads the detection once, gives each entry a live edge source
// takes to that source and the rest to the detection source, so each backend
// is one row. Elsewhere, and when the detection cannot be read, the detection
// source reads as it always did. The receiver's source is built whenever the
// receiver runs, with the Collector entry when one was read. assembled are
// the sources gathered so far.
func (s *Service) detectionSources(ctx context.Context, opts FleetOptions, assembled []fleet.Source) []fleet.Source {
	// ponytail: a configured source holding an id (a --trace-source
	// detected-jaeger=...) wins; the backend stays a detected row.
	free := func(id string) bool {
		return !slices.ContainsFunc(assembled, func(a fleet.Source) bool { return a.ID() == id })
	}
	receiver := opts.LiveEdges != nil && opts.LiveEdges.Receiver != nil && free(receiverID)
	var bare []fleet.Source
	if receiver {
		bare = []fleet.Source{fleetsrc.NewReceiverSource(receiverID, nil, nil, opts.LiveEdges)}
	}
	src := s.detectionReader(opts.Detected)
	if src == nil {
		return bare
	}
	s.readOfferings(src, opts)
	if opts.LiveEdges == nil && opts.BackstageURL == "" {
		return []fleet.Source{src}
	}
	res, st := src.Read(ctx)
	if st.Status == fleet.SourceUnavailable {
		return append([]fleet.Source{src}, bare...)
	}
	if opts.LiveEdges == nil {
		return []fleet.Source{fleetsrc.NewDetectionResultSource(src.ID(), withoutNotDetectedBackstage(res), s.env().now)}
	}
	var kinds []string
	for kind, id := range liveEdgeIDs {
		if free(id) && (id != receiverID || receiver) {
			kinds = append(kinds, kind)
		}
	}
	rest, taken := detect.SplitEdgeKinds(res, kinds)
	if opts.BackstageURL != "" {
		rest = withoutNotDetectedBackstage(rest)
	}
	fixed := fleetsrc.NewDetectionResultSource(src.ID(), rest, s.env().now)
	s.readOfferings(fixed, opts)
	out := append([]fleet.Source{fixed}, s.liveEdgeSources(res, taken, free(serviceGraphID), opts)...)
	out = append(out, s.detectedBackstage(res, free(backstage.SourceKind))...)
	if !slices.ContainsFunc(taken, func(e detect.Entry) bool { return e.Kind == "otel-collector" }) {
		out = append(out, bare...)
	}
	return out
}

// readOfferings makes src read the inferred offerings its installation
// advertises through the reader the Evidence Server sources use, with the
// fleet's freshness window.
func (s *Service) readOfferings(src *fleetsrc.DetectionSource, opts FleetOptions) {
	now, window := s.env().now, opts.FreshnessWindow
	if opts.Now != nil {
		now = opts.Now
	}
	if window == 0 {
		window = fleet.RecentEvidenceWindow
	}
	src.Contributions, src.Freshness = s.contributionReader(opts, now), window
}

// withoutNotDetectedBackstage is res without its not-detected Backstage row,
// for a host with a configured catalog: that catalog's own state row speaks
// for it, so never advise setting what is already set.
func withoutNotDetectedBackstage(res detect.Result) detect.Result {
	res.Entries = slices.DeleteFunc(slices.Clone(res.Entries), func(e detect.Entry) bool { return e.Kind == "backstage" && e.Value == detect.NotDetected })
	return res
}

// detectedBackstage is the tokenless Backstage source over the detected
// catalog's Endpoint, none when the id is taken (a configured --backstage-url
// wins) or no catalog was detected with one. The entry stays a detection
// row: a proposal, and the row names the Service read. The source's state
// says only "detected": a restricted view redacts the row of a namespace the
// viewer cannot read, never a source's Ref.
func (s *Service) detectedBackstage(res detect.Result, free bool) []fleet.Source {
	i := slices.IndexFunc(res.Entries, func(e detect.Entry) bool { return e.Kind == "backstage" && e.Endpoint != "" })
	if !free || i < 0 {
		return nil
	}
	// Decode kept only an Endpoint detect.CheckEndpoint accepts,
	// http://<svc>.<ns>.svc[.cluster.local]:<port>, so the source always builds.
	src, _ := fleetsrc.NewDetectedBackstageSource(backstage.SourceKind, res.Entries[i].Endpoint, "detected", s.env().now)
	return []fleet.Source{src}
}

// liveEdgeSources are the live edge sources of the taken entries of res. A
// taken Tempo is read through the service graph; with none and graph free, a
// Collector entry with a Prometheus Endpoint is read through it too, without
// being taken. A taken Collector is the OTLP receiver's row.
func (s *Service) liveEdgeSources(res detect.Result, taken []detect.Entry, graph bool, opts FleetOptions) []fleet.Source {
	var out []fleet.Source
	for _, e := range taken {
		switch e.Kind {
		case "jaeger":
			out = append(out, fleetsrc.NewJaegerSource(liveEdgeIDs[e.Kind], res, e, opts.LiveEdges, s.env().now))
		case "tempo":
			out = append(out, fleetsrc.NewServiceGraphSource(serviceGraphID, res, e, opts.LiveEdges, s.env().now))
			graph = false
		case "otel-collector":
			out = append(out, fleetsrc.NewReceiverSource(receiverID, &res, &e, opts.LiveEdges))
		}
	}
	if i := slices.IndexFunc(res.Entries, func(e detect.Entry) bool { return e.Kind == "otel-collector" && e.Endpoint != "" }); graph && i >= 0 {
		out = append(out, fleetsrc.NewServiceGraphSource(serviceGraphID, res, res.Entries[i], opts.LiveEdges, s.env().now))
	}
	return out
}

// workloadsSuffix and meshSuffix name a cluster's workload and mesh sources
// after its Pacto source.
const (
	workloadsSuffix = "-workloads"
	meshSuffix      = "-mesh"
)

// liveK8sSources are a cluster's three live sources: its Pacto CRs, its
// workloads and the calls a service mesh records, the Pacto source named id
// and the others after it. cluster is nil when the cluster identity could not
// be read. meshMemo keeps the mesh source's last read across builds; now is
// the mesh source's clock; observe says the cluster's operator runs under
// profile observe.
func liveK8sSources(id string, cluster *fleet.Cluster, client k8sclient.K8sClient, namespaces []string, promoters []workloadmanager.Fingerprint,
	meshMemo *fleetsrc.MeshMemo, now func() time.Time, observe bool) []fleet.Source {
	return []fleet.Source{
		fleetsrc.NewK8sSource(id, cluster, client, namespaces).WithObserveProfile(observe),
		fleetsrc.NewWorkloadSource(id+workloadsSuffix, cluster, client, namespaces).WithPromoters(promoters),
		fleetsrc.NewMeshSource(id+meshSuffix, cluster, client, namespaces).WithMemo(meshMemo).WithClock(now),
	}
}

// loadFingerprints reads the --fingerprints file, none when path is empty.
// A file that is unreadable or invalid is a usage error, refused before any
// source is read.
func loadFingerprints(path string) (workloadmanager.Fingerprints, error) {
	if path == "" {
		return workloadmanager.Fingerprints{}, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return workloadmanager.Fingerprints{}, fmt.Errorf("--fingerprints: %w", err)
	}
	defer func() { _ = f.Close() }()
	fp, err := workloadmanager.ParseFingerprints(f)
	if err != nil {
		return workloadmanager.Fingerprints{}, fmt.Errorf("--fingerprints %s: %w", path, err)
	}
	return fp, nil
}

// checkSourceIDsAreUnique refuses to build a snapshot whose sources do not have
// one id each.
//
// A source id is not decoration: it is the Data Source key the Product publishes,
// and everything a source contributed is attributed to it under that key. Two
// sources sharing one key means one of them is unaddressable — a detail lookup
// answers with whichever the snapshot happens to hold first — while their
// attribution and their limitations pile up under a single identity that belongs
// to neither. There is no honest repair: renaming one silently makes the
// configuration mean something the operator did not write, and serving both makes
// the Product's answer depend on assembly order.
//
// The check lives here, over the FINAL assembled set, because that is the only
// place the whole namespace is known. Ids come from four different places — a
// declared observation name, a positional suffix, a fixed kind name, and the
// ambient kubeconfig context (which in a pod with no context falls back to
// "k8s", exactly where a source declared "k8s" would land on top of it). A rule
// written anywhere earlier would be a guess about the other sources.
//
// [fleet.Build] keeps reporting a duplicate as a DUPLICATE_SOURCE_ID limitation
// for callers that assemble their own sources; the difference is that a Pacto
// configuration is something we can refuse to run, so it never reaches a Product.
func checkSourceIDsAreUnique(sources []fleet.Source) error {
	kinds := make(map[string][]string, len(sources))
	var collided []string
	for _, src := range sources {
		id := src.ID()
		if len(kinds[id]) == 1 {
			collided = append(collided, id)
		}
		kinds[id] = append(kinds[id], src.Kind())
	}
	if len(collided) == 0 {
		return nil
	}
	// Sorted, so the same misconfiguration reports the same error however its
	// entries were ordered.
	slices.Sort(collided)
	details := make([]string, 0, len(collided))
	for _, id := range collided {
		details = append(details, fmt.Sprintf("%q is claimed by %s", id, strings.Join(kinds[id], " and ")))
	}
	return fmt.Errorf(
		"configured data sources do not have one identity each: %s; rename a source so every data source has its own name",
		strings.Join(details, "; "),
	)
}

// ObservationSourceSpec is one offline OTLP/JSON trace file contributed as an
// observation source under an EXPLICIT provenance id.
//
// The id, not the file path and not the position in a list, is the identity
// consumers see (the fleet [fleet.SourceState] id, and through it the Product
// Data Source). Keeping the two apart is what makes a declarative configuration
// safe: reordering entries never renames a source, and two sources whose files
// happen to share a basename never merge. The path is configuration — where the
// bytes happen to live right now.
type ObservationSourceSpec struct {
	ID   string
	Path string
	// Root is the directory this source is allowed to read inside, with Path
	// resolved relative to it. Set for a source whose storage Pacto does not own —
	// the operator-managed dashboard's read-only mount — so nothing the volume
	// contains can point the read at the container's own filesystem. Empty for the
	// ad-hoc command line, where Path is read as given.
	Root string
}

// TraceFileSources adapts path-only trace inputs (the ad-hoc `--traces`
// convenience) to observation sources with the positional ids `observation`,
// `observation-1`, ... Positional ids are honest for a one-off command line and
// nowhere else: anything declarative — notably the operator-managed dashboard —
// must carry explicit ids, because reordering its entries must not rewrite
// Data Source identity.
func TraceFileSources(paths []string) []ObservationSourceSpec {
	if len(paths) == 0 {
		return nil
	}
	specs := make([]ObservationSourceSpec, 0, len(paths))
	for i, p := range paths {
		specs = append(specs, ObservationSourceSpec{ID: sourceID("observation", i, len(paths)), Path: p})
	}
	return specs
}

// httpSources returns the Evidence Server sources, then the Mira sources, then
// the Backstage catalog source. Every Evidence Server, Mira and Backstage URL
// is checked first: a bad one fails the whole build, like a duplicate source
// id. With a bundle store, each Evidence Server source reads the records its producers
// contribute under the registry roots opts reads, remembering verified
// digests across builds.
func (s *Service) httpSources(opts FleetOptions) ([]fleet.Source, error) {
	now, window := s.env().now, opts.FreshnessWindow
	if opts.Now != nil {
		now = opts.Now
	}
	if window == 0 {
		window = fleet.RecentEvidenceWindow
	}
	reader := s.contributionReader(opts, now)
	var sources []fleet.Source
	for i, url := range opts.EvidenceURLs {
		if err := fleetsrc.CheckSourceURL("evidence", url); err != nil {
			return nil, err
		}
		src := fleetsrc.NewEvidenceHTTPSource(sourceID("evidence-http", i, len(opts.EvidenceURLs)), url)
		src.Contributions, src.Freshness, src.Now = reader, window, now
		sources = append(sources, src)
	}
	for i, u := range opts.MiraURLs {
		if err := fleetsrc.CheckSourceURL("mira", u); err != nil {
			return nil, err
		}
		sources = append(sources, fleetsrc.NewMiraSource(sourceID("mira", i, len(opts.MiraURLs)), u))
	}
	if opts.BackstageURL != "" {
		src, err := fleetsrc.NewBackstageSource(backstage.SourceKind, opts.BackstageURL, opts.BackstageToken, now)
		if err != nil {
			return nil, err
		}
		sources = append(sources, src)
	}
	return sources, nil
}

// contributionReader is the reader of the records producers contribute
// under the registry roots opts reads, remembering verified digests across
// builds; nil without a bundle store. The Evidence Server and detection
// sources share it.
func (s *Service) contributionReader(opts FleetOptions, now func() time.Time) fleetsrc.ContributionReader {
	if s.BundleStore == nil {
		return nil
	}
	return &contributionReader{Store: s.BundleStore, Registry: s.env().publishRegistry(), Roots: contributionRoots(opts),
		Now: now, Memo: &s.contributionsVerified}
}

// contributionRoots are the registry roots a producer's contribution
// repository may live under: every root of the registry refs opts reads,
// and every registry prefix it discovers from (the installation registry a
// managed dashboard is configured with, under which the operator publishes
// its inferred offerings).
func contributionRoots(opts FleetOptions) []string {
	var roots []string
	for _, ref := range slices.Concat(opts.OCIRefs, opts.TargetSnapshot) {
		for _, r := range snapshotRoots(ref) {
			if !slices.Contains(roots, r) {
				roots = append(roots, r)
			}
		}
	}
	for _, p := range opts.Discover {
		if !slices.Contains(roots, p) {
			roots = append(roots, p)
		}
	}
	return roots
}

// sourceID returns a stable provenance id, suffixing the index only when more
// than one source of a kind is configured so single-source ids stay clean.
func sourceID(kind string, i, total int) string {
	if total <= 1 {
		return kind
	}
	return fmt.Sprintf("%s-%d", kind, i+1)
}

// revisionIndex is the shared registry index (pkg/ociindex, #637 27j) the
// fleet's registry sources read a repository's tags through, built on first
// use over the CLI's keychain.
type revisionIndex struct {
	once sync.Once
	ix   *ociindex.Index
}

// tags is the tags of repo after a delta sync, ok only when the index holds
// the repository completely.
func (r *revisionIndex) tags(ctx context.Context, repo string) ([]string, bool) {
	r.once.Do(func() {
		reg := ociregistry.New(ocireferrer.Options{Keychain: oci.NewKeychain(oci.EnvCredentialOptions()), Insecure: oci.EnvInsecureRegistries()})
		r.ix = ociindex.New(reg, ociindex.Options{})
	})
	if err := r.ix.Sync(ctx, repo); err != nil {
		return nil, false
	}
	tags, c := r.ix.Tags(repo)
	return tags, c.Complete
}
