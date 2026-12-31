package app

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	pathpkg "path"
	"slices"
	"strconv"
	"strings"

	"github.com/sigstore/sigstore/pkg/cryptoutils"
	"gopkg.in/yaml.v3"
	"k8s.io/client-go/dynamic"

	"github.com/trianalab/pacto/v5/internal/producerpkg"
	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/envoffering"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/impact"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/orgindex"
	"github.com/trianalab/pacto/v5/pkg/positioning"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/semver"
	"github.com/trianalab/pacto/v5/pkg/signing"
	"github.com/trianalab/pacto/v5/pkg/words"
	"github.com/trianalab/pacto/v5/pkg/workloadmanager"
)

// BlockKernel is the kernel every block goes through, with this service's
// planners (service, offering, golden path, producer, adoption and the
// installation's own documents), its registry, who uses a block in the
// caller's fleet view, the reader of producer schemas, the render of an
// offering that hosts its producer, the objects Pacto wrote and the sandbox
// instances a test starts.
func (s *Service) BlockKernel() *block.Kernel {
	schemas := s.producerReader()
	return block.NewKernel(block.Options{Planners: s.blockPlanners(schemas.Schema), Registry: blockRegistry{s}, Uses: s.blockUses, ProducerSchema: schemas.Schema,
		Availability: s.availability, Renderer: blockRenderer{}, Applier: blockApplier{}, Inventory: blockInventory{s}, Sandbox: blockSandbox{}, Installation: s.installation,
		Catalogs: blockCatalogs{s}, Render: s.BlockRender, Facts: blockFacts, AdapterProofs: s.adapterProofs, Live: s.blockLive, Runs: s.blockRuns, Signer: s.blockSigner, SignedHead: s.blockSignedHead,
		Repository: func(ctx context.Context, c block.Change) string {
			return s.indexedRepo(ctx, c, BlockCallerOf(ctx).Declare.Registry)
		}})
}

// blockSigner is who signs the publish of kind ctx's caller runs, as the
// declare engine picks it, without logging in (plannedSigner): a login
// classified human is a person; a key, an ambient token or no signer names
// none, so block.Decide drafts it whatever the flags. pacto push and pacto
// publish of the folder's own bundle, the installation's starter import
// and a key the installation advertises as a publisher of kind
// (blocks.publishers) in a detection read from the cluster, never a file the
// caller supplies (--trust-file or a file --detected), are the
// organization's own publishing identity (block.SignerRelease).
func (s *Service) blockSigner(ctx context.Context, kind block.Kind) block.Signer {
	if k := blockSigner(ctx, kind); k != block.SignerKey && k != block.SignerToken || !s.sys.keyIsPerson {
		return k
	}
	return block.SignerPerson
}

// blockSigner is Service.blockSigner with no test seam.
func blockSigner(ctx context.Context, kind block.Kind) block.Signer {
	bc := BlockCallerOf(ctx)
	if bc.Bundle != nil || bc.StarterImport {
		return block.SignerRelease
	}
	o := bc.Declare.Signing
	if o.Login == nil {
		o.Login = bc.Declare.Login
	}
	c, err := plannedSigner(ctx, o, false)
	switch {
	case err == nil && c.MayDeclare:
		return block.SignerPerson
	case err == nil && c.Source == signerKey && bc.Facts.TrustFromCluster && trustedPublisherKey(bc.Facts.Trust, o.Key, kind):
		return block.SignerRelease
	case err == nil && c.Source == signerAmbient:
		return block.SignerToken
	case err == nil && c.Source != signerNone:
		return block.SignerKey
	}
	return block.SignerNone
}

// trustedPublisherKey reports whether the key file at path is one t lists
// as a publisher of kind.
func trustedPublisherKey(t *block.Trust, path string, kind block.Kind) bool {
	if t == nil {
		return false
	}
	kp, err := signing.LoadKey(path)
	if err != nil {
		return false
	}
	mine := signing.Hint(kp.GetPublicKey())
	for _, p := range t.Publishers {
		if pub, err := cryptoutils.UnmarshalPEMToPublicKey([]byte(p.Key)); err == nil && p.Judges(kind) && signing.Hint(pub) == mine {
			return true
		}
	}
	return false
}

// producerReader reads producer packages and schemas with the CLI's
// registry credentials and the caller's kubeconfig contexts.
func (s *Service) producerReader() *producerpkg.Reader {
	return &producerpkg.Reader{Config: s.env().contextConfig, Keychain: oci.NewKeychain(oci.EnvCredentialOptions()),
		Insecure: oci.EnvInsecureRegistries(), CacheDir: producerpkg.CacheDir()}
}

// droppedInUse is sys.droppedInUse, the producer package reader's when unset.
func (s *Service) droppedInUse(ctx context.Context, dyn dynamic.Interface, configuration, pkg string) ([]string, error) {
	if s.sys.droppedInUse != nil {
		return s.sys.droppedInUse(ctx, dyn, configuration, pkg)
	}
	return s.producerReader().DroppedInUse(ctx, dyn, configuration, pkg)
}

// blockFacts are the installation facts of the caller: what its surface
// read, with the platform map it read.
func blockFacts(ctx context.Context) block.Facts {
	bc := BlockCallerOf(ctx)
	f := bc.Facts
	f.Map = bc.Map
	f.Flows, f.FlowsRead = observedFlows(bc.Declare.Fleet)
	return f
}

// callSources are the kinds of fleet source that observe calls between
// services.
var callSources = []string{fleet.SourceKindMira, fleet.SourceKindMesh, fleet.SourceKindTraces, fleet.SourceKindOTLPReceiver}

// observedFlows are the calls snap observed between services, one per
// environment they ran in (none known: one with no environment), each saying
// whether a contract declares it, and whether a source that observes calls
// was read: without one, no call is known to run.
func observedFlows(snap *fleet.FleetSnapshot) ([]block.Flow, bool) {
	if snap == nil || !slices.ContainsFunc(snap.Sources, func(s fleet.SourceState) bool {
		return slices.Contains(callSources, s.Kind) && s.Status != fleet.SourceUnavailable
	}) {
		return nil, false
	}
	name := func(k fleet.ServiceKey) string {
		if rec := snap.Services[k]; rec != nil {
			return rec.Name
		}
		return string(k)
	}
	declared := map[[2]fleet.ServiceKey]bool{}
	for _, rel := range snap.Relationships {
		if rel.Provenance == fleet.ProvenanceDeclared || rel.Provenance == fleet.ProvenanceDeclaredObserved {
			declared[[2]fleet.ServiceKey{rel.FromService, rel.ToService}] = true
		}
	}
	var out []block.Flow
	for _, rel := range snap.Relationships {
		if rel.Provenance != fleet.ProvenanceObserved && rel.Provenance != fleet.ProvenanceDeclaredObserved {
			continue
		}
		f := block.Flow{From: name(rel.FromService), To: name(rel.ToService), Declared: declared[[2]fleet.ServiceKey{rel.FromService, rel.ToService}]}
		envs := snap.CallEnvironments(rel)
		if envs == nil {
			envs = []string{""} // where it ran is unknown
		}
		for _, f.Environment = range envs {
			out = append(out, f)
		}
	}
	return out, true
}

// errNoPlatformMap is why availability is unknown when the caller names no
// registry: the platform map, which says what each environment of a ladder
// offers, is published under one.
var errNoPlatformMap = errors.New("no registry was named, so no platform map of the offerings each environment of a ladder offers was read")

// availability is the platform map's offerings per environment of each
// ladder: the one the caller read, else the one published under the
// caller's registry; unknown when none is.
func (s *Service) availability(ctx context.Context) (block.Availability, error) {
	if s.Availability != nil {
		return s.Availability(ctx)
	}
	bc := BlockCallerOf(ctx)
	m := bc.Map
	if m == nil {
		reg := bc.Declare.Registry
		if reg == "" {
			return nil, errNoPlatformMap
		}
		var err error
		if m, _, err = s.InstalledMap(ctx, reg); err != nil {
			return nil, err
		}
		if m == nil {
			return nil, errors.New("no platform map is published under " + reg)
		}
	}
	return m.Availability(), nil
}

// InstallationFacts are the block facts an installation's advertisement
// gives: its trust list, read whole only from a detection read whole that
// advertises one. A missing list (blocks.publishers and blocks.catalogs
// empty) is an empty one, read; an unread detection or an operator that
// advertises none leaves Read false, so an import waits for a person.
// Whether the cluster's CNI enforces FQDN egress policies comes from the
// same detection, with or without a trust list. Only a detection read from
// the cluster raises a key its list names to the release signer
// (TrustFromCluster); a detection file judges with it but raises none.
func InstallationFacts(d *fleet.InstallationDeclared, st fleet.SourceState) block.Facts {
	if d == nil || st.Status != fleet.SourceAvailable {
		return block.Facts{}
	}
	f := block.Facts{FQDNEgress: d.FQDNEgress, Allowed: d.Allowed}
	if d.Trust != nil {
		f.Read, f.Trust, f.TrustFromCluster = true, d.Trust, d.FromCluster
	}
	return f
}

// blockPlanners are the planners of the kinds this service plans, each a
// thin caller of the engine that planned the kind before the kernel; the
// producer planner reads package schemas through schema.
func (s *Service) blockPlanners(schema func(context.Context, producer.Doc, block.Target) (producer.Schema, error)) map[block.Kind]block.Planner {
	return map[block.Kind]block.Planner{block.KindService: servicePlanner{s}, block.KindOffering: offeringPlanner{s}, block.KindGoldenPath: goldenPathPlanner{s},
		block.KindProducer: producerPlanner{reg: blockRegistry{s}, members: s.producerMembers, publish: s.publishProducer, schema: schema,
			fetch: helmFetch, publisherKeys: producerPublisherKeys, pushChart: s.pushProducerChart},
		block.KindEnvironmentOffering: environmentPlanner{s}, block.KindSource: sourcePlanner{s},
		block.KindAdoption: adoptionPlanner{s}, block.KindSettings: settingsPlanner{documentPlanner{block.KindSettings}, s}, block.KindPolicy: policyPlanner{documentPlanner{block.KindPolicy}, s},
		block.KindAgentAccess: agentAccessPlanner{documentPlanner{block.KindAgentAccess}, s}, block.KindLadder: ladderPlanner{documentPlanner{block.KindLadder}, s.blockUses, s},
		block.KindPlacement: placementPlanner{documentPlanner{block.KindPlacement}, s}, block.KindClusterMember: memberPlanner{},
		block.KindCatalog:   catalogDocPlanner{documentPlanner{block.KindCatalog}, s},
		block.KindStage:     stagePlanner{documentPlanner{block.KindStage}, s},
		block.KindInterface: canonicalPlanner{importPlanner{s, block.KindInterface}}, block.KindAdapter: canonicalPlanner{importPlanner{s, block.KindAdapter}}}
}

// BlockCaller is what a surface knows of its caller and the kernel's change
// does not carry: the declare request and the accept options its own
// credentials, cluster client, signing, view and trust fill. A planner
// starts from them and sets what the change names.
type BlockCaller struct {
	Declare DeclareRequest
	Accept  AcceptOptions
	// Delivery is the caller's delivery client on the hub: an environment
	// plan reads its policy and ladder, and its publish proposes there; an
	// adoption plan reads the cluster with it, as the caller. Nil plans
	// with the default policy and no ladder, reads none and publishes
	// nothing.
	Delivery *Delivery
	// RunTrust is whom the person trusts for this run, on an import or a
	// catalog start (the CLI's --trust-publisher, --trust-issuer and
	// --trust-key); a catalog pack it does not name is checked against the
	// Pacto release signer.
	RunTrust RunTrust
	// AcceptUnsigned is the digests of unsigned producer packages a person
	// accepts for this run on a catalog start (the CLI's --accept-unsigned):
	// the publish records each as the person's acceptance, which later runs
	// read in its place. The MCP tools and the HTTP routes never set it.
	AcceptUnsigned []string
	// Facts are the installation facts the kernel judges with (a trust
	// file, or the advertisement of the installation --detected names):
	// none when the surface read none.
	Facts block.Facts
	// Map is the installation's platform map the caller read, which an
	// offering's values per environment and a ladder plan are checked
	// against; nil when none was.
	Map *block.PlatformMap
	// MapBase is the digest of the declaration Map was read from, "" when
	// none was published: a ladder publish over another map is refused.
	MapBase string
	// Gates is the type of each gate block the caller read, by name, which
	// one gate of each type per ladder step is checked against; a gate it
	// does not name counts for no type.
	Gates map[string]string
	// Release is the operator Deployment of the installation as the caller
	// read it (PactoRelease), whose managers tell whether a GitOps tool
	// applies Pacto's release; nil when none was read.
	Release *workloadmanager.Object
	// Managed reads the objects Pacto manages (relation managed) a
	// settings plan that lowers the profile must hand over first; nil when
	// no inventory is configured, which refuses the lowering.
	Managed func(context.Context) (block.TouchedPage, error)
	// OpenAPI reads the target cluster's OpenAPI a placement's limits are
	// judged against; nil leaves them unchecked.
	OpenAPI block.OpenAPIReader
	// Objects reads the target cluster's dynamic client a placement's
	// objects are compared with (their drift); nil leaves the drift unknown.
	Objects dynamic.Interface
	// Live is what Pacto's release runs with, for a settings plan's
	// declared-versus-live drift; nil when it was not read.
	Live *LiveValues
	// Seen, when set, receives the engine's own plan and result, for a
	// surface that prints them whole.
	Seen *BlockSeen
	// Joins, when set, is how the hub's members are read, which a producer
	// change resolves its install members against; nil reads none.
	Joins *JoinOptions
	// Members, when set, lists the hub's members as the caller may see
	// them, read with the server's own credentials (an HTTP caller's token
	// reads no join records); it replaces Joins.
	Members func(context.Context) (delivery.ClusterJoinList, error)
	// Sandbox is where a test's sandbox instance lands.
	Sandbox BlockSandbox
	// EditContract edits the bundle of a published service revision with
	// pacto_edit's engine, for a service change that sets its fields; nil
	// refuses one.
	EditContract ContractEditor
	// LiveCluster is the cluster an adapter's live leg provisions on, reached
	// with the caller's own kube credentials (the CLI's kubeconfig, a stdio
	// MCP server's); nil on the HTTP surfaces, which refuse a live test.
	LiveCluster adapterkit.LiveCluster
	// Bundle, when set, is pacto push's or pacto publish's write of the
	// folder's bundle, which a service change with no start or edit plans.
	Bundle *BundleWrite
	// StarterImport marks the installation's own import of the starter
	// catalog (pacto block starter): a catalog start then keeps every entry
	// whose repository holds any version, so what the platform published
	// under a name always wins over the catalog's.
	StarterImport bool
	// SeedLadder, on a starter import, is the installation's seed ladder
	// (the chart's delivery.environments.ladder), in promotion order: the
	// import publishes the catalog's ladder only when it names these
	// environments, so a seed of your own is never replaced. Empty: no seed.
	SeedLadder []string
}

// BlockSeen is what the engines behind a kernel call planned and did, as
// they report it: the declare plan and result, the accept plan and result.
type BlockSeen struct {
	DeclarePlan *DeclarePlan
	Declared    *DeclareResult
	AcceptPlan  *AcceptPlan
	Accepted    *AcceptResult
	// Catalog is what a catalog publish did with each entry.
	Catalog []CatalogPublished
	// Environment is what an environment plan read and decided.
	Environment *EnvironmentPlan
	// Pushed and Published are what a bundle write's engine did.
	Pushed    *PushResult
	Published *publish.Result
}

// seen is the caller's BlockSeen, a throwaway one when it set none.
func seen(ctx context.Context) *BlockSeen {
	return cmp.Or(BlockCallerOf(ctx).Seen, &BlockSeen{})
}

type blockCallerKey struct{}

// WithBlockCaller is ctx carrying c for the planners of BlockKernel.
func WithBlockCaller(ctx context.Context, c BlockCaller) context.Context {
	return context.WithValue(ctx, blockCallerKey{}, c)
}

// BlockCallerOf is the caller ctx carries, zero when none.
func BlockCallerOf(ctx context.Context) BlockCaller {
	c, _ := ctx.Value(blockCallerKey{}).(BlockCaller)
	return c
}

// planDeclared plans req through the declare engine: the declarations are
// the exact pacto.yaml it would publish (the baseline's own when nothing
// changed).
func planDeclared(ctx context.Context, s *Service, req DeclareRequest) (block.Plan, error) {
	p, d, err := s.PlanDeclare(ctx, req)
	seen(ctx).DeclarePlan = p
	if err != nil {
		return block.Plan{}, err
	}
	files := maps.Clone(p.unchangedFiles)
	if d != nil {
		files = d.Files()
	}
	if p.Unchanged != "" {
		// Nothing to publish: the engine's answer is the baseline as it stands.
		seen(ctx).Declared = &DeclareResult{Plan: *p, Files: p.unchangedFiles}
	}
	return block.Plan{Name: p.Service, Declarations: files[DefaultContractPath], Files: files, IntentDigest: p.IntentDigest}, nil
}

// declareBlock publishes the plan p reviewed through the declare engine,
// bound to its intent digest: a person signs the declared version, an
// agent writes a draft on behalf of whom the approval names.
func declareBlock(ctx context.Context, s *Service, req DeclareRequest, p block.Plan, a block.Approval) (block.Ref, error) {
	req.IntentDigest, req.Agent, req.OnBehalfOf = p.IntentDigest, req.Agent || a.Agent, cmp.Or(a.OnBehalfOf, req.OnBehalfOf)
	res, err := s.Declare(ctx, req)
	seen(ctx).Declared = res
	if err != nil {
		return block.Ref{}, err
	}
	if res.Published == "" {
		return block.Ref{Repo: res.Plan.BundleRepo, Version: res.Plan.Unchanged}, nil
	}
	r := block.ParseRef(res.Published)
	r.Version = res.Tag
	return r, nil
}

// blockRegistry reads published blocks through the service's bundle store
// and lists them from the organization index.
type blockRegistry struct{ s *Service }

// Resolve reads the bundle r pins as a block, or the producer artifact
// when r is a producer repository: through the service's bundle store when
// it has one and the caller's declare engine names no registry of its own,
// else through the registry Head and Previous read. A bundle is narrowed by
// the overlay of its newest accepted import. Imports that cannot be read
// leave the parameters unread, never judged without the overlay; an
// acceptance whose overlay is missing is OfferingAcceptanceUnknown.
func (g blockRegistry) Resolve(ctx context.Context, r block.Ref) (block.Block, error) {
	if producer.IsRepository(r.Repo) {
		return g.producer(ctx, r)
	}
	if kind, ok := documentKind(r.Repo); ok {
		return g.document(ctx, r, kind)
	}
	if b, ok := starterOfflineBlock(r); ok { // a starter entry by tag reads from the catalog this binary embeds
		return b, nil
	}
	b, err := g.pull(ctx, r)
	if undecodable(err) {
		return block.Block{}, readFailed(ctx, r.String(), r.String(), err)
	}
	if err != nil {
		return block.Block{}, notFound(err)
	}
	out := blockOf(r, b)
	ov, err := g.s.importOverlay(ctx, r)
	switch {
	case errors.Is(err, errOverlayMissing):
		return block.Block{}, refusal.New(refusal.OfferingAcceptanceUnknown, r.String(), "The reference "+r.String()+" is not accepted here: "+err.Error())
	case err != nil:
		out.ParamsUnread = cmp.Or(out.ParamsUnread, "whether an import narrows "+r.String()+" is unknown: "+refusal.Cause(ctx, err))
	}
	out.Overlay = ov
	verdicts, err := g.s.blockVerdicts(ctx, r, out.Kind)
	out.Provenance.Verdicts, out.Provenance.Verdict = verdicts, newestVerdict(verdicts, err)
	return out, nil
}

// producer reads the producer artifact r pins, through the registry the
// caller's declare engine writes to: its declaration and hosted files,
// bounded before any is read. An artifact of another type, or whose
// declaration does not parse, is no producer.
func (g blockRegistry) producer(ctx context.Context, r block.Ref) (block.Block, error) {
	mt, files, err := g.s.store(BlockCallerOf(ctx).Declare).Files(ctx, r.Repo, r.Digest, producer.MaxBytes+producer.MaxHostedBytes)
	if err != nil {
		return block.Block{}, notFound(err)
	}
	d, err := producer.Parse(files[producer.File])
	if err == nil && mt != producer.MediaType {
		err = errors.New("it is a " + mt + " artifact")
	}
	if err != nil {
		return block.Block{}, fmt.Errorf("%s holds no producer: %w", r, err)
	}
	return block.Block{Ref: r, Kind: block.KindProducer, Name: d.Name, Version: d.Version, Files: files}, nil
}

// documentRepos are the installation repositories whose artifacts are
// signed declarations of one whole-document kind, never Pacto bundles: the
// listing (kindLists) and the planners read them with readDeclaration, so
// pacto block get reads them the same way (unified audit W23).
var documentRepos = map[string]block.Kind{
	oci.SettingsRepository: block.KindSettings, oci.LadderRepository: block.KindLadder, oci.GatesRepository: block.KindPolicy,
	oci.StagesRepository: block.KindStage, oci.PlacementsRepository: block.KindPlacement, oci.AgentAccessRepository: block.KindAgentAccess,
	oci.CatalogsRepository: block.KindCatalog,
}

// documentKind is the whole-document kind whose declarations repo holds.
func documentKind(repo string) (block.Kind, bool) {
	k, ok := documentRepos[pathpkg.Base(repo)]
	return k, ok
}

// document reads the declaration r pins in an installation repository of
// kind, as the listing and the planner read it: its name is its tag less
// the -<n> suffix (the kind itself when r names no tag). A declaration that
// does not decode is BlockUndecodable, never a registry problem.
func (g blockRegistry) document(ctx context.Context, r block.Ref, kind block.Kind) (block.Block, error) {
	st := declStore{repo: r.Repo, kind: string(kind)}
	if kind == block.KindSettings {
		st.kind = "" // the settings declare no kind (settingsStore)
	}
	values, dgst, err := g.s.readDeclaration(ctx, st, cmp.Or(r.Digest, r.Version))
	if err != nil {
		return block.Block{}, refusal.New(refusal.BlockUndecodable, r.String(), "The reference "+r.String()+" is not a "+string(kind)+" declaration Pacto can read: "+refusal.Cause(ctx, err)).
			WithCLI("pacto block list --kind " + string(kind) + " --registry " + pathpkg.Dir(r.Repo)).
			WithMCP(`pacto_block_list {"kind":"` + string(kind) + `","registry":"` + pathpkg.Dir(r.Repo) + `"}`)
	}
	if values == nil {
		return block.Block{}, fmt.Errorf("%w: %s holds no %s declaration", block.ErrNotFound, r, kind)
	}
	name := string(kind)
	if i := strings.LastIndex(r.Version, "-"); i > 0 {
		name = r.Version[:i]
	}
	doc, _ := yaml.Marshal(values) // decoded values always marshal
	return block.Block{Ref: block.Ref{Repo: r.Repo, Version: r.Version, Digest: cmp.Or(r.Digest, dgst)}, Kind: kind, Name: name, Version: r.Version,
		Files: map[string][]byte{string(kind) + ".yaml": doc}}, nil
}

// undecodable is whether err says the registry served an artifact that
// does not decode as a Pacto bundle.
func undecodable(err error) bool {
	bad := (*oci.InvalidBundleError)(nil)
	return errors.As(err, &bad)
}

// readFailed is the one refusal of a read of at, at path, that failed with
// err (unified audit W23): an artifact the registry served that does not
// decode is BlockUndecodable, naming what it is, never a registry or
// credentials problem; anything else is RegistryUnreadable.
func readFailed(ctx context.Context, path, at string, err error) *refusal.Refusal {
	registry := ""
	if repo := block.ParseRef(at).Repo; strings.Contains(repo, "/") {
		registry = pathpkg.Dir(repo)
	}
	if bad := (*oci.InvalidBundleError)(nil); errors.As(err, &bad) {
		return refusal.New(refusal.BlockUndecodable, path, "The reference "+at+" is no Pacto bundle: "+refusal.Cause(ctx, bad.Err)).AtRegistry(registry)
	}
	return refusal.New(refusal.RegistryUnreadable, path, "reading "+at+": "+refusal.Cause(ctx, err)).AtRegistry(registry)
}

// notFound is err wrapping block.ErrNotFound when the registry answered
// the artifact is missing.
func notFound(err error) error {
	if nf := (*oci.ArtifactNotFoundError)(nil); errors.As(err, &nf) {
		return fmt.Errorf("%w: %w", block.ErrNotFound, err)
	}
	return err
}

// pull reads the bundle r names as Resolve does.
func (g blockRegistry) pull(ctx context.Context, r block.Ref) (*contract.Bundle, error) {
	if req := BlockCallerOf(ctx).Declare; req.Store == nil && g.s.BundleStore != nil {
		return g.s.ResolveBundle(ctx, contract.OCIScheme+r.String())
	}
	return g.s.store(BlockCallerOf(ctx).Declare).Pull(ctx, r.String())
}

// Head is the digest of repo's newest version, "" when the registry holds
// no such repository or no version in it, read through the registry the
// caller's declare engine writes to. A preview's revision is never the head.
func (g blockRegistry) Head(ctx context.Context, repo string) (string, error) {
	reg := g.s.store(BlockCallerOf(ctx).Declare)
	tags, err := reg.Tags(ctx, repo)
	if err != nil {
		return "", err
	}
	tag := semver.Newest(block.WithoutPreviews(tags))
	if tag == "" {
		return "", nil
	}
	r, err := reg.Head(ctx, repo+":"+tag)
	switch {
	case err != nil:
		return "", err
	case r == nil:
		return "", fmt.Errorf("%s lists tag %s, whose manifest it does not serve", repo, tag)
	}
	return r.Digest, nil
}

// Previous is the pinned reference of the newest version of r's repository
// below r's version that no preview published, no digest when none is, read
// through the registry the caller's declare engine writes to.
func (g blockRegistry) Previous(ctx context.Context, r block.Ref) (block.Ref, error) {
	reg := g.s.store(BlockCallerOf(ctx).Declare)
	tags, err := reg.Tags(ctx, r.Repo)
	if err != nil {
		return block.Ref{}, err
	}
	for _, t := range semver.Filter(block.WithoutPreviews(tags)) {
		if semver.Compare(t, r.Version) >= 0 {
			continue
		}
		head, err := reg.Head(ctx, r.Repo+":"+t)
		if err != nil || head == nil {
			return block.Ref{}, err
		}
		return block.Ref{Repo: r.Repo, Version: t, Digest: head.Digest}, nil
	}
	return block.Ref{}, nil
}

// List is one page of the blocks the registry's organization index lists,
// read newest entry per service, from the cursor (an entry index) and
// filtered by kind. A page reads at most q.Limit entries, matching or not,
// so a kind filter answers a short page with Next rather than pulling the
// whole index. An index read in part, or a listed bundle that cannot be
// read, makes the page partial. The settings kind lists the settings
// history instead (settingsHistory), the placement kind each placement's
// newest declaration (listPlacements).
// The index lists published versions only, so a draft or inferred listing
// answers a partial empty page, and a consumable one keeps the offerings
// the caller may consume in the fleet the registry publishes. With no
// registry named it is NoRegistry, and an index that could not be read at
// all is RegistryUnreadable: never an empty page (cold test 5, C21).
func (g blockRegistry) List(ctx context.Context, q block.ListQuery) (block.ListPage, error) {
	if q.State == block.StateDraft || q.State == block.StateInferred {
		return block.ListPage{Partial: "the organization index lists published blocks only, so no " + string(q.State) + " block was read"}, nil
	}
	if list, ok := kindLists[q.Kind]; ok {
		return list(g.s, ctx, q)
	}
	if q.Kind == block.KindCatalog {
		return g.s.importedCatalogs(ctx, q)
	}
	if q.Registry == "" && !q.Consumable && (q.Kind == "" || slices.Contains(slices.Collect(maps.Values(catalogKinds)), q.Kind)) {
		return starterOfflineList(q), nil // the catalog this binary embeds, offline
	}
	if q.Registry == "" {
		return block.ListPage{}, refusal.New(refusal.NoRegistry, "registry", "no registry was given or configured, so no organization index can be read").
			WithCLI(listCommand(q, refusal.RegistryPlaceholder)).WithMCP(blockListNext)
	}
	var page block.ListPage
	var consumable map[string]bool
	if q.Consumable {
		var err error
		if consumable, page.Partial, err = g.consumable(ctx, q.Registry); err != nil {
			return block.ListPage{}, err
		}
	}
	rd, start, err := g.indexAt(ctx, q)
	if err != nil {
		return block.ListPage{}, err
	}
	entries := rd.entries
	if q.Kind == "" || q.Kind == block.KindProducer {
		entries = append(slices.Clip(entries), rd.producers...) // every kind the index holds (unified audit R6-37)
	}
	g.listFrom(ctx, q, consumable, entries, start, &page)
	if q.Consumable && start == 0 && len(page.Blocks) == 0 {
		page.Limitations = append(page.Limitations, noneConsumable(q.Registry, len(consumable)))
	}
	if q.Kind == block.KindEnvironmentOffering {
		page.Limitations = append(page.Limitations, envOfferingUse)
	}
	return page, nil
}

// indexAt reads the organization index of q.Registry and the position
// q.Cursor names in it: an index that is missing is IndexMissing, and a
// cursor that names no position in it is ArgumentInvalid.
func (g blockRegistry) indexAt(ctx context.Context, q block.ListQuery) (*indexRead, int, error) {
	rd, err := g.index(ctx, q.Registry, string(q.Kind))
	if err != nil {
		return nil, 0, err
	}
	if rd.status == impact.IndexNotFound {
		return nil, 0, indexMissing(q.Registry)
	} // else read whole: index refused an index it could not read
	start, err := strconv.Atoi(cmp.Or(q.Cursor, "0"))
	if err != nil || start < 0 || start > len(rd.entries)+len(rd.producers) {
		return nil, 0, refusal.New(refusal.ArgumentInvalid, "cursor",
			fmt.Sprintf("The argument cursor %q is no position in this index of %s: pass the next a page answered", q.Cursor, words.Count(len(rd.entries)+len(rd.producers), "entry", "entries")))
	}
	return rd, start, nil
}

// noneConsumable is why a consumable listing of registry holds nothing:
// the fleet names no offering the caller may consume, or names some (n)
// that registry does not publish; and how to go on.
func noneConsumable(registry string, n int) string {
	why := "your view of the fleet names no offering you may consume"
	if n > 0 {
		why = fmt.Sprintf("the %s you may consume are not published under %s", words.Count(n, "offering", "offerings"), registry)
	}
	return "no offering is listed: " + why + ". List without consumable to see every offering, or ask the team that owns one to share it with yours"
}

// index reads the organization index of registry: q.Registry is a prefix
// (host/path) the blocks are pushed under, and a push of host/path/<name>
// keeps its entry in the index of a repository under it, so it reads the
// candidates such a push writes to. An index that could not be read at all
// is RegistryUnreadable (cold test 5, C21); List refuses no registry first.
func (g blockRegistry) index(ctx context.Context, registry, kind string) (*indexRead, error) {
	rd := g.s.IndexEntries(ctx, indexCandidates("", strings.TrimSuffix(registry, "/")+"/_"))
	if rd.status == impact.IndexUnavailable && len(rd.entries) == 0 {
		// the catalog's one next step (refusal.UnreadableNext), at the caller's registry and kind (unified audit R6-17, R7-33)
		cli, mcp := refusal.UnreadableNext(registry, kind)
		return nil, refusal.New(refusal.RegistryUnreadable, "registry", "the organization index of "+registry+" could not be read, so its blocks are unknown: "+cmp.Or(rd.note, "the registry did not answer")).
			WithCLI(cli).WithMCP(mcp)
	}
	return rd, nil
}

// indexMissing refuses a listing of registry, which holds no organization
// index (cold test r12 B6): nothing was published there yet, and the next
// step fills it or names the registry that holds the blocks.
func indexMissing(registry string) *refusal.Refusal {
	return refusal.New(refusal.IndexMissing, "registry", "The registry "+registry+" holds no organization index, so no block is published there yet. "+
		"To try Pacto with no installation, start on your laptop: "+positioning.StartPage).
		WithCLI("pacto block starter --registry " + registry + " --sign-key <installation key>, or ask the platform team which registry holds your blocks")
}

// listCommand is the pacto block list of q at registry, the caller's own
// filters kept (unified audit U20).
func listCommand(q block.ListQuery, registry string) string {
	cmd := "pacto block list --registry " + refusal.ShellQuote(registry)
	if q.Kind != "" {
		cmd += " --kind " + refusal.ShellQuote(string(q.Kind))
	}
	if q.Q != "" {
		cmd += " --q " + refusal.ShellQuote(q.Q)
	}
	return cmd
}

// blockListNext is the listing a refused registry read is retried with
// (flow audit C17).
const blockListNext = `pacto_block_list {"registry":"` + refusal.RegistryPlaceholder + `"}`

// envOfferingUse is what a page of environment offerings says of them:
// each is an offering that produces a cluster, which a service names.
var envOfferingUse = "an environment offering is an offering that declares capability " + envoffering.Capability +
	", listed as kind offering: a service runs a temporary environment on one by naming its ref in a service edit's add_environments[].offering"

// maxListScan is the most index entries one page reads, matched or not (a
// variable so a test reads few).
var maxListScan = 10 * block.MaxListPage

// listFrom reads into page at most q.Limit of the blocks q lists from
// entries, from start, reading at most maxListScan entries, and sets
// page.Next where it stopped. It counts the blocks it keeps, not the
// entries it reads, so a filtered page fills from later entries: a page
// with no cursor is the last, and an empty page with one says it stopped
// reading, never an empty last page with a cursor (cold test r11 C27).
func (g blockRegistry) listFrom(ctx context.Context, q block.ListQuery, consumable map[string]bool, entries []orgindex.Entry, start int, page *block.ListPage) {
	for i := start; i < len(entries); i++ {
		if ctx.Err() != nil { // a cancelled command (Ctrl+C, SIGTERM) stops reading (unified audit U51)
			page.Next, page.Partial = strconv.Itoa(i), "the listing was cancelled: pass nextCursor to read on"
			return
		}
		if len(page.Blocks) == q.Limit || i-start == maxListScan {
			page.Next = strconv.Itoa(i)
			if len(page.Blocks) == 0 {
				page.Partial = cmp.Or(page.Partial, fmt.Sprintf("read %d index entries and none is listed yet: pass nextCursor to read on", i-start))
			}
			return
		}
		r := block.ParseRef(entries[i].Bundle)
		r.Version = entries[i].Version
		if !q.Named(entries[i].Name) {
			continue // the name filter runs before the block is read
		}
		if !q.Sees(r.Repo) && !q.Shared(r.Repo) {
			page.Hidden++ // never pulled: an index entry may name any host
			continue
		}
		b, err := g.Resolve(ctx, r)
		switch {
		case err != nil && !q.Sees(r.Repo):
			// Its kind is unknown, so it may be one the caller reads: say
			// so without naming it.
			page.Hidden++
			page.Partial = "a block outside your view could not be read, " +
				"so whether it is a catalog block you may read is unknown"
			continue
		case err != nil:
			page.Partial = "reading " + r.String() + ": " + refusal.Cause(ctx, err)
			continue
		case !q.SeesBlock(b):
			page.Hidden++
			continue
		}
		if listed(q, consumable, b) {
			page.Blocks = append(page.Blocks, b)
		}
	}
}

// kindLists lists the kinds whose page is not read from the index.
var kindLists = map[block.Kind]func(*Service, context.Context, block.ListQuery) (block.ListPage, error){
	block.KindSource:    (*Service).listSources,
	block.KindSettings:  (*Service).settingsHistory,
	block.KindPlacement: (*Service).listPlacements,
	// The gates, the Stages and the platform map are installation
	// documents too, each listed by its newest declaration (unified audit
	// V22): a listing that answered "no block matches" hid them.
	block.KindPolicy: func(s *Service, ctx context.Context, q block.ListQuery) (block.ListPage, error) {
		return s.listNamed(ctx, q, block.KindPolicy, oci.GatesRepository, gateStore)
	},
	block.KindStage: func(s *Service, ctx context.Context, q block.ListQuery) (block.ListPage, error) {
		return s.listNamed(ctx, q, block.KindStage, oci.StagesRepository, stageStore)
	},
	block.KindLadder: func(s *Service, ctx context.Context, q block.ListQuery) (block.ListPage, error) {
		return s.listNamed(ctx, q, block.KindLadder, oci.LadderRepository, func(registry, _ string) declStore { return ladderStore(registry) })
	},
}

// listed is whether b is of q's kind and, for a consumable listing, among
// the offerings consumable names. An environment offering is an offering
// whose contract produces a cluster (envoffering.Produces), the test the
// validator applies to add_environments[].offering.
func listed(q block.ListQuery, consumable map[string]bool, b block.Block) bool {
	return (q.Kind == "" || b.Kind == q.Kind || q.Kind == block.KindEnvironmentOffering && producesCluster(b)) &&
		(!q.Consumable || consumable[b.Name])
}

// producesCluster is whether b is an offering whose pacto.yaml declares
// that it produces a cluster.
func producesCluster(b block.Block) bool {
	if b.Kind != block.KindOffering {
		return false
	}
	c, err := contract.Parse(bytes.NewReader(b.Files["pacto.yaml"]))
	return err == nil && envoffering.Produces(c)
}

// consumable is the offerings, by name, the caller may consume in its
// fleet (the declare request's, else the fleet registry publishes), and
// why the read may miss some ("" when read whole).
func (g blockRegistry) consumable(ctx context.Context, registry string) (map[string]bool, string, error) {
	snap := BlockCallerOf(ctx).Declare.Fleet
	if snap == nil {
		var opts FleetOptions
		if registry != "" {
			opts.Discover = []string{registry}
		}
		var err error
		if snap, err = g.s.Fleet(ctx, opts); err != nil {
			return nil, "", err
		}
	}
	list, _ := fleet.NewQuery(snap).Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindOffering}, Consumable: true, Limit: fleet.MaxEntityLimit,
		Installations: fleet.DeclaredInstallations(ctx, g.s.InstallationConfig(""))}) // ponytail: a fixed valid filter
	names := map[string]bool{}
	for _, e := range list.Entities {
		names[e.Key] = true
	}
	if list.Meta.Completeness != fleet.CompletenessComplete || list.Truncated {
		return names, "the offerings you may consume were read in part, so one missing here may be consumable", nil
	}
	return names, "", nil
}

// blockOf is the bundle b as the kernel reads it (block.FromBundle), with
// every file it holds and the external systems requiresOf names.
func blockOf(r block.Ref, b *contract.Bundle) block.Block {
	files := map[string][]byte{}
	_ = fs.WalkDir(b.FS, ".", func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files[path], _ = fs.ReadFile(b.FS, path)
		}
		return nil
	})
	out := block.FromBundle(r, b.Contract, files)
	for _, q := range requiresOf(b.Contract) {
		if q.Kind == block.RequirementExternal { // FromBundle reads the configuration refs
			out.Requires = append(out.Requires, q)
		}
	}
	return out
}

// requiresOf is what c requires: its configuration refs and the external
// systems with no contract it depends on, each with its setup provider and
// the readiness claim that checks its setup.
func requiresOf(c *contract.Contract) []block.Requirement {
	var out []block.Requirement
	for _, cfg := range c.Configurations {
		if cfg.Ref != "" {
			out = append(out, block.Requirement{Kind: "configuration", Name: cfg.Name, Ref: cfg.Ref})
		}
	}
	for _, d := range c.Dependencies {
		if d.External && d.Ref == "" {
			out = append(out, block.Requirement{Kind: block.RequirementExternal, Name: d.Name,
				Readiness: setupClaim(c, d.Name), Provider: block.SetupProvider(cmp.Or(d.Identity, d.Name))})
		}
	}
	return out
}

// setupClaim is the readiness claim that checks the external system name
// once set up (id setup-<name>), "" when c declares none.
func setupClaim(c *contract.Contract, name string) string {
	if c.Readiness == nil {
		return ""
	}
	for _, cl := range c.Readiness.Claims {
		if cl.ID == "setup-"+name {
			return cl.ID
		}
	}
	return ""
}

// schemaDoc is raw as a parameter schema, nil when it is no JSON object.
func schemaDoc(raw []byte) schemax.Doc {
	var doc schemax.Doc
	_ = json.Unmarshal(raw, &doc)
	return doc
}
