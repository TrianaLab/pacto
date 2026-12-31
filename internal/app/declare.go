package app

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"oras.land/oras-go/v2/registry/remote"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v5/pkg/digest"
	"github.com/trianalab/pacto/v5/pkg/refusal"

	"github.com/sigstore/sigstore-go/pkg/root"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/dynamic"

	"github.com/trianalab/pacto/v5/internal/discover"
	"github.com/trianalab/pacto/v5/internal/pactify"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/diff"
	"github.com/trianalab/pacto/v5/pkg/externalid"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/semver"
	"github.com/trianalab/pacto/v5/pkg/signing"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// DeclareRequest is one declare run: the workload to declare (name, ns/name
// or ns/Kind/name), or the folder pacto init --cluster wrote, the registry
// its contract is published to, the proposed ranges to accept and how it may
// sign. Dynamic reads the cluster with the caller's own credentials.
type DeclareRequest struct {
	Service, Namespace, Dir, Registry   string
	Accept                              []string
	OnBehalfOf, IntentDigest, FromDraft string
	MaxItems                            int
	CallWindow                          time.Duration
	Signing                             declareSigning
	Dynamic                             dynamic.Interface
	// RequirePostQuantum (--require-post-quantum) accepts only ML-DSA
	// signatures by the publishers, catalogs and producers this run reads
	// (delivery.KindPublisher), as blocks.requirePostQuantum does.
	RequirePostQuantum bool
	// DeliveryTrust is the trust config the signed target snapshots that
	// carry the owner policy are verified with ($PACTO_DELIVERY_TRUST when
	// empty).
	DeliveryTrust string
	// Agent is a run on an agent's behalf: it writes a draft, never a
	// declared record.
	Agent bool
	// OnPlan, when set, is handed the plan before any login starts or
	// anything is written; an error refuses the run there.
	OnPlan func(*DeclarePlan) error
	// Draft writes a draft-<n> a person accepts later, without starting the
	// login, even when a person runs it.
	Draft bool
	// Visible says which namespaces the person the read runs for may read;
	// nil means the API server already authorized the caller's credentials.
	Visible func(namespace string) bool
	// Login is a login the caller already ran for this request; when set it
	// replaces the service's login and counts as the person's interactive
	// login.
	Login func(context.Context) (string, error)
	// Store is the registry the run reads and writes through; nil is the
	// one the service's own credentials reach.
	Store publish.Registry
	// Open opens the repository an installation document (a ladder, a
	// gate, a placement, agent access, settings) is written to; nil opens
	// it with the service's own credentials. A server writes through a push
	// scope that holds that one repository.
	Open func(path string) (*remote.Repository, error)
	// Observed is what an HTTP surface's caller sees of the workload in
	// their restricted fleet view. When set, the plan never reads the
	// cluster or the running image with the service's own identity for the
	// repository.
	Observed *DeclareObserved
	// PR asks for a pull request after the bundle is written: the plan
	// then reads RepoMap and refuses a repository a person did not confirm.
	PR bool
	// Repository and Folder are the person's own answer (rung given);
	// RepoMap is a repository map file, read only with PR.
	Repository, Folder, RepoMap string
	// GitHost is the person's --git-host, replayed by every command the
	// plan prints; the intent never binds it.
	GitHost string
	// draft is the draft tag fromDraft re-plans from its temp folder: the
	// workload is still read for the repository, and commands name the
	// draft, not the folder.
	draft string
	// Owner and Name are set only on a claim (Service external:<identity>):
	// the team the claim names as owner and the service name it publishes
	// under (when empty, ClaimName: the contract standing for the system in
	// Fleet, else the identity's last segment). Owner also names the
	// owner of an accepted offering (Service offering:<name>).
	Owner, Name string
	// Version, From and Detected are set only on an offering acceptance:
	// the version the person publishes, the contribution ref the offering
	// is accepted from, and the detection (k8s:<namespace>/<name>, or a
	// file) whose installation key verifies From. An environment plan
	// reads its ProviderConfigs from Detected to judge the targets.
	Version, From, Detected string
	// ContributionTrust is a contribution trust config (pacto.dev/evidence-trust/v1)
	// whose grants verify From when no detection does.
	ContributionTrust string
	// Orphan is set only on a settings change that lowers the profile: the
	// person confirms that what Pacto still manages, or could not list, is
	// left to its GitOps tool unmanaged instead of handed over first.
	Orphan bool
	// Template is the inferred golden path the declaration accepts, as the
	// caller's view or a catalog read names it; when set nothing reads a
	// cluster workload. TemplateSubject is its template:<namespace>/<name>
	// subject as typed (Service is then the template's name), and
	// BackstageURL the catalog a local run or the stdio MCP server reads it
	// from.
	Template                      *fleet.InferredTemplate
	TemplateSubject, BackstageURL string
	// Offering is set only on a claim: the platform offering the external
	// system is meant to join, written as the display-only metadata
	// run.pacto.external.offering and never as the service's own offering, so a claim
	// never lists the system as a provider of the offering.
	Offering string
	// Interfaces are set only on a claim: the interfaces the external
	// system exposes, each with its port and protocol, written with a blank
	// spec each.
	Interfaces []block.InlineInterface
	// Fleet is the fleet the offering's providers are read from; nil reads
	// the offerings published under Registry.
	Fleet *fleet.FleetSnapshot
	// Proposed are the service fields a source outside the cluster read
	// (a catalog) reports for the workload: service.owner as an owner key
	// and service.domain. Each stays inferred unless Accept names it.
	Proposed []ProposedField
	// Create creates Service from a golden path: its first version, a
	// declaration with no workload behind it.
	Create *CreateFrom
	// Preview and PreviewEnvironments are set only on a new service a
	// preview runs (withPreview): the declaration publishes as the
	// preview's prerelease with those environments added (previewContract).
	Preview             string
	PreviewEnvironments []any
	// Adapter is set only on an acceptance as an adapter (D17): the
	// inferred offering From names is drafted as an adapter of the canonical
	// interface Adapter.Implements pins, under Service's name, and no
	// declared offering is created for its source.
	Adapter *AdapterAcceptance
}

// AdapterAcceptance is how an inferred offering is accepted as an adapter:
// the canonical interface it implements, pinned by digest.
type AdapterAcceptance struct {
	Implements string
}

// DeclareObserved is a workload as the caller's restricted fleet view shows
// it: its cluster and GitOps repositories, and why that list may be
// incomplete (hidden by the caller's permissions or past the bound).
type DeclareObserved struct {
	Cluster, Namespace, Kind, Name string
	Repositories                   []fleet.InferredRepository
	RepositoryUnknown              string
}

// claimed is the external system req claims, and whether req is a claim.
func (req DeclareRequest) claimed() (fleet.ExternalKey, bool) {
	k, ok := strings.CutPrefix(req.Service, fleet.ExternalSubjectPrefix)
	if !ok {
		return "", false
	}
	return fleet.ExternalKey(k), true
}

// ClaimName is the service name a claim publishes under: req.Name, else
// the contract that already stands for the claimed system in req.Fleet, so
// the claim continues its series, else the identity's own name
// (fleet.FleetSnapshot.ClaimName).
func (req DeclareRequest) ClaimName() string {
	k, _ := req.claimed()
	return cmp.Or(req.Name, req.Fleet.ClaimName(k))
}

// store is the registry req reads and writes through, listing each
// subject's referrers once per read when ctx carries a referrer cache
// (referrersOnce).
func (s *Service) store(req DeclareRequest) publish.Registry {
	if req.Store != nil {
		return referrersOnce(req.Store)
	}
	return referrersOnce(s.env().publishRegistry())
}

// DeclarePlan is what a declare run would publish, signed by whom, decided
// without writing anything.
type DeclarePlan struct {
	Service    string `json:"service"`
	Version    string `json:"version"`
	BundleRepo string `json:"bundleRepo"`
	// State is declared for a person's login, else draft.
	State        string           `json:"state"`
	InferredFrom string           `json:"inferredFrom"`
	Cluster      string           `json:"cluster,omitempty"`
	Baseline     *DeclareBaseline `json:"baseline,omitempty"`
	// Deploy is the baseline deploy artifact the version reuses, or none.
	Deploy string          `json:"deploy"`
	Ranges []DeclaredRange `json:"ranges"`
	// Fields are the service fields a source proposes (service.owner,
	// service.domain): each stays out of pacto.yaml unless Accept names it.
	Fields []DeclaredField `json:"fields,omitempty"`
	Owner  string          `json:"owner,omitempty"`
	// MayAccept names who may set the owner this plan changes: the current
	// owner's members and the default approvers. Empty when the owner does
	// not change.
	MayAccept  []string                    `json:"mayAccept,omitempty"`
	Signer     SignerView                  `json:"signer"`
	PolicyNote string                      `json:"policyNote,omitempty"`
	Coverage   []contract.InferredCoverage `json:"coverage,omitempty"`
	Hidden     *contract.InferredHidden    `json:"hidden,omitempty"`
	// ClusterAsOf is when the cluster read the plan comes from was taken.
	ClusterAsOf  string `json:"clusterAsOf,omitempty"`
	IntentDigest string `json:"intentDigest"`
	// AcceptCLI is the command a person runs to accept a draft.
	AcceptCLI string `json:"acceptCLI,omitempty"`
	// AcceptURL is the dashboard page a person reviews and signs a created
	// draft at; a created draft carries no AcceptCLI.
	AcceptURL string `json:"acceptURL,omitempty"`
	// Unchanged is the baseline version when nothing changed since it: the
	// plan then writes nothing.
	Unchanged string `json:"unchanged,omitempty"`
	// Skipped are the versions never taken as the baseline, with who signed.
	Skipped []SkippedTag `json:"skipped,omitempty"`
	Notes   []string     `json:"notes,omitempty"`
	// Unbacked are declared changes neither the baseline, the cluster read
	// nor an accepted range backs (an accepted draft).
	Unbacked []string `json:"unbacked,omitempty"`
	// UnbackedUnchecked is why the unbacked check did not run: then nothing
	// is known about what backs the declared changes.
	UnbackedUnchecked string       `json:"unbackedUnchecked,omitempty"`
	Publish           publish.Plan `json:"publish"`
	// Drafts are the bundle repository's draft-<n> tags, newest first, at
	// most MaxListedDrafts; DraftsTotal counts them all.
	Drafts      []DraftView `json:"drafts,omitempty"`
	DraftsTotal int         `json:"draftsTotal,omitempty"`
	// Repository is where the service's source lives and how it was found;
	// nil when no rung named it, and RepositoryTried says why each gave
	// nothing.
	Repository      *contract.InferredSourceRepository `json:"repository,omitempty"`
	RepositoryTried []RungNote                         `json:"repositoryTried,omitempty"`
	// PullRequest is the pull request --pr opens, filled by the CLI before
	// it prints the plan; it stays off the dashboard API.
	PullRequest *PRPlan `json:"-"`
	// Create is what a create adds: the golden path, the revision and the
	// pacto init that recreates the folder.
	Create *CreatePlan `json:"create,omitempty"`
	// create binds a create's inputs into the intent.
	create string
	// pr is the pull request target the intent binds, <url>#<folder>; set
	// only with --pr.
	pr string
	// unchangedFiles are the baseline bundle's own pacto.yaml and
	// pacto.inferred.yaml when the plan is unchanged.
	unchangedFiles map[string][]byte
}

// PRPlan is the pull request --pr would open: the Git host kind, the
// repository, the folder the files go in, the branch and where the token
// comes from.
type PRPlan struct {
	Kind        string `json:"kind"`
	URL         string `json:"url"`
	Folder      string `json:"folder"`
	Branch      string `json:"branch"`
	TokenSource string `json:"tokenSource"`
}

// DeclareBaseline is the published version a declaration starts from and
// who signed it.
type DeclareBaseline struct {
	contract.InferredBaseline
	Signer string `json:"signer,omitempty"`
	// From is the workload the baseline's own declaration was inferred
	// from, ns/Kind/name in cluster; empty for a baseline no declaration
	// published.
	From Declared `json:"from,omitzero"`
	// State is the baseline record's declaration state, "" for a baseline
	// no declaration published.
	State string `json:"-"`
}

// Declared is the workload a declaration or a draft was inferred from.
type Declared struct {
	InferredFrom string `json:"inferredFrom,omitempty"`
	Cluster      string `json:"cluster,omitempty"`
}

// declaredFrom is the workload b's record says its declaration was inferred
// from and the declaration's state; zero when b carries no declaration.
func declaredFrom(b *contract.Bundle) (Declared, string) {
	rec, err := contract.ReadInferredRecord(b.FS)
	if err != nil || rec == nil || rec.Declaration == nil {
		return Declared{}, ""
	}
	return Declared{InferredFrom: rec.Declaration.InferredFrom, Cluster: rec.Declaration.Cluster}, rec.Declaration.State
}

// DeclaredRange is one dependency of the declaration: its declared
// compatibility, the range the cluster read proposed, the versions observed
// and whether this run accepted the proposal.
type DeclaredRange struct {
	Dependency    string `json:"dependency"`
	Compatibility string `json:"compatibility"`
	Proposed      string `json:"proposed,omitempty"`
	Observed      string `json:"observed,omitempty"`
	Accepted      bool   `json:"accepted,omitempty"`
}

// ProposedField is a service field a source proposes for a declaration:
// service.owner (an owner key, team:<name> or dri:<name>) or service.domain,
// and where it was read.
type ProposedField struct {
	Field, Value, Source string
}

// DeclaredField is a service field the plan proposes and whether the
// declaration accepts it into pacto.yaml.
type DeclaredField struct {
	Field    string `json:"field"`
	Value    string `json:"value"`
	Source   string `json:"source"`
	Accepted bool   `json:"accepted,omitempty"`
}

// The service fields a declaration may accept besides the proposed ranges.
const (
	fieldOwner  = "service.owner"
	fieldDomain = "service.domain"
)

// SignerView is who signs a declare run: the identity (empty for a person
// before the login), its class, where it comes from (key, ambient, login or
// none) and why it writes what it writes.
type SignerView struct {
	Subject string `json:"subject,omitempty"`
	Issuer  string `json:"issuer,omitempty"`
	Class   string `json:"class"`
	Source  string `json:"source"`
	Why     string `json:"why,omitempty"`
}

// SkippedTag is a version a declaration does not start from: who signed it
// and why that does not count.
type SkippedTag struct {
	Tag    string `json:"tag"`
	Signer string `json:"signer"`
	Why    string `json:"why"`
}

// DeclareError is a declare refusal: the one refusal shape, with its code,
// the input it is about, what happened and the next step.
type DeclareError = refusal.Refusal

// CreateError is the refusal of a create that refused several inputs: the
// first refusal, carrying every message, and each refused input at its path.
type CreateError struct {
	*DeclareError
	Refusals []CreateRefusal `json:"refusals,omitempty"`
}

// Unwrap is the first refusal, so errors.As finds it.
func (e *CreateError) Unwrap() error { return e.DeclareError }

// firstDeclaration is the version of a service its registry holds none of.
const firstDeclaration = contract.FirstDeclaredVersion

// plannedPerson is the asker of a planned declaration before the person
// logs in: the declared record is rebuilt with the login's identity.
const plannedPerson = "you"

// declaration is what a plan would publish: the bundle and its record, the
// folder files it was packed from, the bundle repository, the publish input
// and the signing options with the installation policy read.
type declaration struct {
	files   fstest.MapFS
	raw     []byte
	record  *contract.InferredRecord
	bundle  *contract.Bundle
	repo    string
	input   publish.Input
	signing declareSigning
	// owner is the owner change a person's signature must have the right
	// to make; nil when the owner does not change.
	owner *ownerCheck
	// joins is the offering an accepted claim draft joins; nil for none.
	joins *offeringJoin
	// reg is the registry the plan read and the run writes through.
	reg publish.Registry
}

// Contract is pacto.yaml as the declaration would publish it.
func (d *declaration) Contract() []byte { return d.raw }

// Record is pacto.inferred.yaml as the declaration would publish it.
func (d *declaration) Record() []byte { return d.record.Marshal() }

// Files is every file the declaration would publish, by path.
func (d *declaration) Files() map[string][]byte { return allFiles(d.files) }

// ownerCheck is an owner change a declaration makes: from the service's
// effective owner to the proposed one, under the owner policy read (nil, and
// why, when none was).
type ownerCheck struct {
	current, proposed delivery.OwnerClaim
	policy            *delivery.OwnerPolicy
	from              string
	// first is a created service's first owner (DecideFirstOwner).
	first bool
}

// PlanDeclare plans declaring one workload: it drafts its contract from the
// cluster (or reads req.Dir and re-reads the cluster), finds the baseline,
// derives the version, applies the owner rule and the accepted ranges, packs
// the bundle with the record's declaration and decides it against the
// registry. It writes nothing outside a scratch folder it removes. A run
// without a registry is refused before any read. With req.FromDraft it plans
// accepting that draft, the plan a later run with --yes carries out.
func (s *Service) PlanDeclare(ctx context.Context, req DeclareRequest) (*DeclarePlan, *declaration, error) {
	if req.Registry == "" {
		return nil, nil, refusal.New(refusal.NoRegistry, "--registry", "declaring a service needs the registry its contract is published to (--registry)").WithCLI(req.command(""))
	}
	req.Signing.Login, req.Signing.Draft = req.Login, req.Draft
	if req.TemplateSubject != "" && req.Template == nil {
		return nil, nil, refusal.New(refusal.TemplateNotFound, req.TemplateSubject, "no template "+req.TemplateSubject+" was read: accepting one reads it from the catalog first").WithCLI(req.command(""))
	}
	switch {
	case req.FromDraft != "" && req.Create != nil:
		return s.fromCreatedDraft(ctx, req)
	case req.FromDraft != "":
		return s.fromDraft(ctx, req)
	}
	scratch, err := s.env().mkdirTemp("", "pacto-declare-")
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = os.RemoveAll(scratch) }()
	pl := &declarePlanner{s: s, req: req, scratch: scratch, reg: s.store(req), plan: &DeclarePlan{Deploy: "none"}}
	pl.claim, pl.claiming = req.claimed()
	pl.offer, pl.offering = req.offered()
	d, err := pl.run(ctx)
	return pl.plan, d, err
}

// declarePlanner holds one plan while it is decided.
type declarePlanner struct {
	s       *Service
	req     DeclareRequest
	scratch string
	reg     publish.Registry
	plan    *DeclarePlan
	// dir is the workload folder, <scratch>/<ns>/<name>; object is its
	// workload as ns/Kind/name.
	dir, object string
	// raw, folder and rec are the folder's pacto.yaml, its contract and
	// its inferred record.
	raw      []byte
	folder   *contract.Contract
	rec      *contract.InferredRecord
	choice   signerChoice
	policy   *delivery.ClassPolicy
	rules    []delivery.PublisherRule
	baseline *contract.Bundle
	// baseSigner is the identity the baseline counts by (nil without one):
	// its CI certificate may name the source repository.
	baseSigner *delivery.PublisherIdentity
	judged     map[string]bool
	owned      *ownerCheck
	joins      *offeringJoin
	// tags and root are the bundle repository's tags and the trusted root
	// findBaseline read them with (root only when it holds a version).
	tags []string
	root root.TrustedMaterial
	// ownerPol is the owner policy read on first need, and why there is
	// none (policyFrom is nil until it is read).
	ownerPol   *delivery.OwnerPolicy
	policyFrom *string
	// claim is the external system a claim names, and claiming whether
	// the plan is a claim.
	claim    fleet.ExternalKey
	claiming bool
	// offer is the offering an acceptance names, offering whether the plan
	// is one, and offeringFrom the inferredFrom it records.
	offer, offeringFrom string
	// clusterInferred: the contribution's record infers that the offering
	// produces a cluster, which the accepted pacto.yaml then declares.
	clusterInferred bool
	offering        bool
}

func (pl *declarePlanner) run(ctx context.Context) (*declaration, error) {
	raw, err := pl.prepare(ctx)
	if err != nil {
		return nil, err
	}
	if pl.req.Create == nil {
		pl.plan.Drafts, pl.plan.DraftsTotal = pl.drafts(ctx) // a create listed only the caller's own
	}
	pl.identify(ctx)
	return pl.finish(ctx, raw, pl.rec)
}

// prepare drafts the workload, plans the signer, finds the baseline and
// returns pacto.yaml with the owner rule and the accepted ranges applied.
func (pl *declarePlanner) prepare(ctx context.Context) ([]byte, error) {
	if err := pl.source(ctx); err != nil {
		return nil, err
	}
	if err := pl.signer(ctx); err != nil {
		return nil, err
	}
	if err := pl.findBaseline(ctx); err != nil {
		return nil, err
	}
	if pl.offering && pl.baseline == nil && pl.folder.Service.Owner.IsEmpty() {
		return nil, block.OwnerRequiredFirst(pl.offer, "accepted").WithCLI(pl.req.command(""))
	}
	return pl.edit(ctx)
}

// source drafts the workload into the scratch folder, from the cluster or
// from req.Dir re-read against the cluster.
func (pl *declarePlanner) source(ctx context.Context) error {
	var err error
	switch {
	case pl.req.Create != nil:
		err = pl.fromGoldenPath(ctx)
	case pl.req.Template != nil:
		err = pl.fromTemplate(ctx)
	case pl.claiming:
		err = pl.externalSource(ctx)
	case pl.offering:
		err = pl.offeringSource(ctx)
	case pl.req.Dir != "":
		err = pl.fromDir(ctx)
	case pl.req.Dynamic == nil:
		err = errors.New("declaring a workload reads the cluster: no Kubernetes client was configured")
	default:
		var nss []string
		if pl.req.Namespace != "" {
			nss = []string{pl.req.Namespace}
		}
		err = pl.draft(ctx, pl.req.Service, nss)
	}
	if err != nil {
		return err
	}
	b, err := readLocalBundle(pl.dir)
	if err != nil {
		return err
	}
	pl.raw, pl.folder = b.RawYAML, b.Contract
	pl.plan.Service = cmp.Or(b.Contract.Service.Name, filepath.Base(pl.dir))
	pl.plan.BundleRepo = pl.repo()
	return nil
}

// externalSource writes a claim's folder (Decision 4): a pacto.yaml at the
// current pactoVersion naming the service, the external system it describes
// and its owner, and a record that infers nothing. With req.Dir (the draft folder an accepted
// draft was written to) the name and owner are the draft's, and a different
// --owner is refused. Nothing is read from a cluster.
func (pl *declarePlanner) externalSource(ctx context.Context) error {
	if _, err := externalid.Parse(string(pl.claim)); err != nil {
		return refusal.New(refusal.ExternalUnknown, string(pl.claim), "no external system can be claimed as "+string(pl.claim)+": "+err.Error())
	}
	name, owner, drafted, err := pl.claimNameOwner()
	if err != nil {
		return err
	}
	offering, err := pl.claimOffering(ctx, owner, drafted)
	if err != nil {
		return err
	}
	if repo, _, _ := publish.Layout(pl.req.Registry, name, ""); inferredRepo(repo) {
		return refusal.New(refusal.ClaimRepositoryInferred, "--registry", repo+" is where Pacto publishes inferred contracts: claim into a registry path outside "+
			contract.InferredRepository).WithCLI(pl.req.command(""))
	}
	pl.dir = filepath.Join(pl.scratch, name)
	raw := fmt.Sprintf("pactoVersion: %q\nservice:\n  name: %s\n  version: %s\n  external: %s\n  owner:\n    team: %s\n",
		contract.Current(), discover.Quote(name), firstDeclaration, discover.Quote(string(pl.claim)), discover.Quote(owner))
	if offering != "" {
		raw += "metadata:\n  " + fleet.ExternalOfferingMetadataKey + ": " + discover.Quote(offering) + "\n"
	}
	entries, files := inlineInterfaces(name, pl.req.Interfaces)
	files[DefaultContractPath] = []byte(raw + entries)
	pl.rec = &contract.InferredRecord{Format: contract.InferredRecordFormat, Inputs: contract.InferredInputs{Pacto: pl.s.buildVersion()}, Fields: []contract.Inferred{}}
	for path, data := range files {
		if err := pl.writeFile(path, data); err != nil {
			return err
		}
	}
	return nil
}

// inferredRepo reports whether repo is under a pacto-inferred segment.
func inferredRepo(repo string) bool {
	_, ok := contract.InferredRef("oci://" + repo)
	return ok
}

// claimNameOwner is the name and owner team a claim publishes and the
// offering a draft folder names: the request's, or with req.Dir the draft
// folder's, which a different --owner may not change. A claim with no owner
// is refused: a claim exists to name one.
func (pl *declarePlanner) claimNameOwner() (name, owner, offering string, err error) {
	name, owner = pl.req.ClaimName(), pl.req.Owner
	if pl.req.Dir != "" {
		b, err := readLocalBundle(pl.req.Dir)
		if err != nil {
			return "", "", "", err
		}
		team := b.Contract.Service.Owner.Team
		if owner != "" && !contract.SameTeam(owner, team) {
			return "", "", "", refusal.New(refusal.OwnerRequired, "--owner", "the draft names owner "+cmp.Or(team, "none")+", not "+owner+
				": accept it without --owner, or claim again with the owner you want")
		}
		name, owner = b.Contract.Service.Name, team
		offering, _ = b.Contract.Metadata[fleet.ExternalOfferingMetadataKey].(string)
	}
	if owner == "" {
		return "", "", "", refusal.New(refusal.OwnerRequired, "--owner", "claiming "+string(pl.claim)+" names its owner: "+refusal.Arg("--owner <team>")).WithCLI(pl.req.command(""))
	}
	if !contract.ValidServiceName(name) {
		return "", "", "", refusal.New(refusal.FieldNotAcceptable, "--name", fmt.Sprintf("%q is not a service name: use lower-case letters, digits and dashes, at most 63, with --name", name)).WithCLI(pl.req.command(""))
	}
	return name, owner, offering, nil
}

// draft runs the cluster read for workload into the scratch folder.
// For a viewer (req.Visible) the read is scoped to the workload's namespace
// whenever it is known, and a namespace the viewer may not read is never
// listed: it reads as no workload, so a hidden namespace answers as a
// missing one.
func (pl *declarePlanner) draft(ctx context.Context, workload string, nss []string) error {
	ns, _, named := strings.Cut(workload, "/")
	if len(nss) > 0 {
		ns, named = nss[0], true
	}
	if pl.req.Visible != nil && named {
		if !pl.req.Visible(ns) {
			return refusal.New(refusal.WorkloadNotFound, workload, "no workload "+workload+" was found")
		}
		nss = []string{ns}
	}
	co := pactify.ClusterOptions{Workload: workload, Namespaces: nss, Out: pl.scratch, MaxItems: pl.req.MaxItems, CallWindow: pl.req.CallWindow, Visible: pl.req.Visible}
	b, err := pactify.Cluster(ctx, pl.req.Dynamic, pactify.Options{}, co, pl.s.env().writeFile)
	for code, kind := range map[refusal.Code]error{refusal.WorkloadNotFound: pactify.ErrWorkloadNotFound, refusal.WorkloadAmbiguous: pactify.ErrWorkloadAmbiguous, refusal.AlreadyDeclared: pactify.ErrAlreadyDeclared} {
		if errors.Is(err, kind) {
			return refusal.New(code, workload, err.Error())
		}
	}
	if err != nil {
		return fmt.Errorf("reading the workload from the cluster: %w", err)
	}
	pl.dir, pl.rec = b.Results[0].Dir, b.Results[0].Inferred
	pl.object = pl.rec.Inputs.Cluster.Object
	return nil
}

// fromDir copies the folder pacto init --cluster wrote into the scratch
// folder and re-reads the workload it names: published cluster facts are
// always this run's. When the re-read fails, the folder's cluster facts are
// dropped and the plan says why.
func (pl *declarePlanner) fromDir(ctx context.Context) error {
	raw, err := os.ReadFile(filepath.Join(pl.req.Dir, contract.InferredRecordFile))
	var rec *contract.InferredRecord
	if err == nil {
		rec, err = contract.ParseInferredRecord(raw)
	}
	if err != nil || rec.Inputs.Cluster == nil {
		return refusal.New(refusal.WorkloadNotFound, "--dir", "the folder holds no cluster draft: run pacto init --cluster first").WithCLI("pacto init --cluster --out <folder>")
	}
	pl.object = rec.Inputs.Cluster.Object
	ns, _, name := splitObject(pl.object)
	pl.dir = filepath.Join(pl.scratch, ns, name)
	if err := pl.copyFolder(os.DirFS(pl.req.Dir)); err != nil {
		return err
	}
	why := "no Kubernetes client was configured"
	if pl.req.Dynamic != nil {
		var de *DeclareError
		switch err = pl.draft(ctx, pl.object, []string{ns}); {
		case err == nil:
			return nil
		case errors.As(err, &de) && de.Code != refusal.WorkloadNotFound:
			return err // a read that found a contract or two workloads is no failed read
		}
		why = err.Error()
	}
	pl.plan.Notes = append(pl.plan.Notes, "the cluster was not read again ("+why+"), so the folder's cluster facts are dropped and unknown")
	pl.rec = withoutClusterFacts(rec)
	return nil
}

// copyFolder writes every file of src into the workload folder but its
// manifests (redrafted from the cluster) and its inferred record (read
// again): a kept manifests.yaml would make the record cite it.
func (pl *declarePlanner) copyFolder(src fs.FS) error {
	return fs.WalkDir(src, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path == manifestsFile || path == contract.InferredRecordFile {
			return err
		}
		data, err := fs.ReadFile(src, path)
		if err == nil {
			err = pl.writeFile(path, data)
		}
		return err
	})
}

// manifestsFile is the workload snapshot a cluster draft writes: never part
// of a declaration, which is a contract and no deploy artifact.
const manifestsFile = "manifests.yaml"

// writeFile writes one file of the workload folder.
func (pl *declarePlanner) writeFile(path string, data []byte) error {
	full := filepath.Join(pl.dir, path)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	return pl.s.env().writeFile(full, data, 0o644)
}

// withoutClusterFacts is rec with no cluster read: its cluster-sourced
// fields, cluster input, coverage and hidden counts dropped.
func withoutClusterFacts(rec *contract.InferredRecord) *contract.InferredRecord {
	out := *rec
	out.Fields = slices.DeleteFunc(slices.Clone(rec.Fields), func(f contract.Inferred) bool { return strings.HasPrefix(f.Source, "cluster:") })
	out.Inputs.Cluster, out.Coverage, out.Hidden = nil, nil, nil
	return &out
}

// splitObject splits ns/Kind/name.
func splitObject(object string) (ns, kind, name string) {
	parts := strings.SplitN(object, "/", 3)
	parts = append(parts, "", "", "")
	return parts[0], parts[1], parts[2]
}

// signer reads the installation signer policy and plans who signs.
func (pl *declarePlanner) signer(ctx context.Context) error {
	o := &pl.req.Signing
	if pl.req.Dynamic != nil {
		var publishers, classNote string
		o.Policy, publishers, o.PolicyNote = readSignerPolicy(ctx, pl.req.Dynamic)
		pl.rules = publisherRules(publishers)
		if o.Rules, classNote = policyClasses(ctx, pl.reg, publishers); classNote != "" {
			pl.plan.Notes = append(pl.plan.Notes, classNote)
		}
	} else {
		o.PolicyNote = "no installation signer policy was read (no Kubernetes client was configured); readers judge this signature with their own"
	}
	pl.policy = o.Policy
	c, err := plannedSigner(ctx, *o, pl.req.Agent)
	if err != nil {
		return err
	}
	pl.choice = c
	p := pl.plan
	p.Signer = SignerView{Subject: c.Identity.Subject, Issuer: c.Identity.Issuer, Class: string(c.Class), Source: c.Source, Why: c.Why}
	p.State, p.PolicyNote = contract.DeclarationDraft, o.PolicyNote
	if c.MayDeclare {
		p.State = contract.DeclarationDeclared
	}
	if c.Source == signerAmbient {
		p.Notes = append(p.Notes, "an ambient OIDC token is set: this run writes a draft; a person accepts it with "+
			cmp.Or(pl.req.AcceptCLI(p.Service, "<tag>"), "the dashboard's Create service"))
	}
	if n := rekorNotice(c.Identity, o.RekorURL); n != "" {
		p.Notes = append(p.Notes, n)
	}
	return nil
}

// findBaseline lists the bundle repository's versions and takes the newest
// final one that counts as the baseline (Decision 4): one a publisher the
// installation trusts signed, or an earlier declaration by a person its
// signer policy allows. Every higher version is listed as skipped; versions
// present with none that counts refuse the plan. With a baseline its files
// are written into the workload folder and the workload is drafted again,
// so its declared contract is kept.
func (pl *declarePlanner) findBaseline(ctx context.Context) error {
	tags, err := pl.reg.Tags(ctx, pl.repo())
	if err != nil {
		return refusal.New(refusal.RegistryUnreadable, pl.repo(), "listing the versions in "+pl.repo()+": "+err.Error())
	}
	tags = block.WithoutPreviews(tags) // a preview's revision is never a baseline
	pl.tags = tags
	if len(semver.Filter(tags)) == 0 {
		return nil
	}
	tag, digest, err := pl.countingTag(ctx, tags)
	if err != nil {
		return err
	}
	base, err := pl.reg.Pull(ctx, pl.repo()+"@"+digest)
	if err != nil {
		return readFailed(ctx, tag, "the baseline "+tag, err)
	}
	if err := pl.checkBaseline(base); err != nil {
		return err
	}
	pl.baseline = base
	deploy, err := baselineDeploy(ctx, pl.reg, base, tag)
	if err != nil {
		return refusal.New(refusal.RegistryUnreadable, tag, "reading the deploy artifact of the baseline "+tag+": "+err.Error())
	}
	pl.plan.Baseline.InferredBaseline = contract.InferredBaseline{Version: tag, Bundle: pl.repo() + "@" + digest, Deploy: deploy}
	pl.plan.Baseline.From, pl.plan.Baseline.State = declaredFrom(base)
	pl.plan.Deploy = cmp.Or(pl.plan.Baseline.Deploy, "none")
	return pl.redraft(ctx, base)
}

// repo is the bundle repository: always --registry's, so a baseline never
// chooses where the person's credentials push.
func (pl *declarePlanner) repo() string {
	if pl.req.Create != nil && pl.req.Create.Repository != "" {
		return pl.req.Create.Repository // checked against the registry by createRepo
	}
	bundle, _, _ := publish.Layout(pl.req.Registry, pl.plan.Service, "")
	return bundle
}

// countingTag is the newest final version that counts as the baseline,
// listing every higher one as skipped. With none, the plan is refused.
func (pl *declarePlanner) countingTag(ctx context.Context, tags []string) (string, string, error) {
	tm, err := declareRoot(pl.req.Signing.TrustedRoot)
	if err != nil {
		return "", "", err
	}
	pl.root, pl.judged = tm, map[string]bool{}
	for _, t := range semver.Filter(tags) {
		if strings.Contains(t, "-") {
			continue // a candidate is never a baseline
		}
		r, err := pl.reg.Head(ctx, pl.repo()+":"+t)
		if err != nil {
			return "", "", refusal.New(refusal.RegistryUnreadable, pl.repo(), "reading "+pl.repo()+":"+t+": "+err.Error())
		}
		if r == nil {
			continue // the tag went away since the listing
		}
		counts, signer, why := pl.judge(ctx, tm, r.Digest)
		pl.judged[r.Digest] = counts
		if counts {
			pl.plan.Baseline = &DeclareBaseline{Signer: signer}
			return t, r.Digest, nil
		}
		pl.plan.Skipped = append(pl.plan.Skipped, SkippedTag{Tag: t, Signer: signer, Why: why})
	}
	if len(pl.plan.Skipped) == 0 {
		return "", "", refusal.New(refusal.VersionConflict, pl.repo(), pl.repo()+" holds only candidates: declare from a final version")
	}
	top := pl.plan.Skipped[0]
	return "", "", refusal.New(refusal.VersionConflict, pl.repo(), fmt.Sprintf("%s holds %s, signed by %s, which no publisher the installation trusts "+
		"and no person its signer policy allows signed; it is never written over, so no version can be declared above it", pl.repo(), top.Tag, top.Signer))
}

// identityText is a signer as a plan names it: subject (issuer).
func identityText(id delivery.PublisherIdentity) string { return id.Subject + " (" + id.Issuer + ")" }

// judge is whether repo@digest counts as a baseline, who signed it and,
// when it does not count, why.
func (pl *declarePlanner) judge(ctx context.Context, tm root.TrustedMaterial, digest string) (bool, string, string) {
	signers, err := publish.SignersOf(ctx, pl.reg, tm, pl.req.Signing.RekorURL != "", pl.repo(), digest)
	signer := "nobody"
	switch {
	case len(signers) > 0:
		signer = identityText(signers[0])
	case !errors.Is(err, publish.ErrNoSignature):
		signer = "unknown (its signatures could not be read)"
	}
	v := publish.JudgeRead(digest, signers, err, delivery.ServiceRef{Name: pl.plan.Service}, "", pl.rules, delivery.PublisherSourceRule, nil, nil)
	if v.Verdict == delivery.VerdictAccepted {
		pl.baseSigner = v.Identity
		return true, identityText(*v.Identity), ""
	}
	// ponytail: a person the signer policy allows counts whatever the
	// bundle holds; reading its record to see it is a declaration is the
	// upgrade path.
	for _, sg := range signers {
		if sg.Class == delivery.ClassHuman && pl.policy != nil && checkInstallationSigner(sg, pl.policy) == nil {
			pl.baseSigner = &sg
			return true, identityText(sg), ""
		}
	}
	return false, signer, cmp.Or(v.Reason, "signed by no publisher the installation trusts")
}

// checkBaseline refuses a baseline that names another bundle repository or,
// except for a claim, which migrates it, is below pactoVersion 2.5, the
// first a declaration's record has.
func (pl *declarePlanner) checkBaseline(base *contract.Bundle) error {
	if err := cmp.Or(pl.checkExternalBaseline(base), pl.checkOfferingBaseline(base)); err != nil {
		return err
	}
	if svc := base.Contract.Service; svc.Offering != "" && !pl.offering && !pl.claiming && pl.req.Template == nil && pl.req.Create == nil {
		// A workload's declaration over an offering would publish the
		// offering's next version from files no offering path rebuilt.
		return refusal.New(refusal.OfferingMismatch, "--registry", fmt.Sprintf("%s holds %s %s, which offers %s, and a service's declaration never publishes over an offering: declare into another registry path",
			pl.repo(), svc.Name, svc.Version, svc.Offering))
	}
	if pub := base.Contract.Publish; pub != nil && publish.Repo(pub.Bundle) != pl.repo() {
		return refusal.New(refusal.BundleRepoMismatch, "--registry", fmt.Sprintf("the baseline declares publish.bundle %s, not %s: declare with the registry it publishes to",
			publish.Repo(pub.Bundle), pl.repo()))
	}
	if v := base.Contract.PactoVersion; !pl.claiming && contract.Older(v, "2.5") { // a claim migrates its baseline (reclaim)
		return refusal.New(refusal.BaselineNeedsMigration, pl.repo(), "the baseline is at pactoVersion "+v+", and a declaration needs 2.5 or newer: migrate it and publish it first").WithCLI("pacto migrate <dir>")
	}
	return nil
}

// checkExternalBaseline refuses a claim whose repository holds a service
// that describes another external system, or none (Decision 5), unless it
// is the contract that already stands for the claimed system in the
// caller's fleet (fleet.FleetSnapshot.Standing): the claim continues it.
func (pl *declarePlanner) checkExternalBaseline(base *contract.Bundle) error {
	svc := base.Contract.Service
	if !pl.claiming || svc.External == string(pl.claim) {
		return nil
	}
	if s := pl.req.Fleet.Standing(pl.claim); s != nil && svc.External == "" && s.Name == svc.Name {
		return nil
	}
	return refusal.New(refusal.ExternalMismatch, "--name", fmt.Sprintf("%s already holds %s %s, which describes %s: claim with --name <other-name>",
		pl.repo(), svc.Name, svc.Version, cmp.Or(svc.External, "no external")))
}

// baselineDeploy is the baseline's deploy artifact at version, repo@digest,
// or "" when it declares none or the tag is not there. A read that fails is
// an error, never "none": an unread deploy artifact is unknown.
func baselineDeploy(ctx context.Context, reg publish.Registry, base *contract.Bundle, version string) (string, error) {
	pub := base.Contract.Publish
	if pub == nil {
		return "", nil
	}
	for _, a := range pub.Artifacts {
		if a.Name != pub.Deploy {
			continue
		}
		r, err := reg.Head(ctx, publish.Repo(a.Ref)+":"+version)
		if err != nil {
			return "", err
		}
		if r != nil {
			return publish.Repo(a.Ref) + "@" + r.Digest, nil
		}
	}
	return "", nil
}

// redraft writes the baseline's files into a fresh workload folder and
// drafts the workload again: the cluster read keeps the baseline's
// pacto.yaml and completes its record. With req.Dir the person's file is the
// declaration and is kept as it is.
func (pl *declarePlanner) redraft(ctx context.Context, base *contract.Bundle) error {
	if pl.claiming {
		return pl.reclaim(ctx, base)
	}
	if pl.offering {
		pl.reoffer(base)
		return nil
	}
	if pl.req.Dir != "" {
		return nil
	}
	// ponytail: a folder that is not removed keeps its manifests.yaml, which
	// the record then cites and the bundle leaves out: validation refuses it.
	_ = os.RemoveAll(pl.dir)
	if err := pl.copyFolder(contract.WithoutInferredRecord(base.FS)); err != nil {
		return err
	}
	ns, _, _ := splitObject(pl.object)
	// The cluster read keeps the baseline's pacto.yaml as it is.
	pl.raw, pl.folder = base.RawYAML, base.Contract
	return pl.draft(ctx, pl.object, []string{ns})
}

// reclaim continues the baseline of a claim (fleet.ContinueClaim): its
// pacto.yaml and files, migrated to the current pactoVersion (a plan note
// says so), describing the claimed system and owned by the claim's owner.
// A baseline the migration cannot raise is refused.
func (pl *declarePlanner) reclaim(ctx context.Context, base *contract.Bundle) error {
	_ = os.RemoveAll(pl.dir)
	cc, err := fleet.ContinueClaim(ctx, base, pl.claim, pl.folder.Service.Owner, pl.s.env().now())
	if err != nil {
		return refusal.New(refusal.BaselineNeedsMigration, pl.repo(), err.Error()+": migrate it and publish it first").WithCLI("pacto migrate <dir>")
	}
	if cc.Note != "" {
		pl.plan.Notes = append(pl.plan.Notes, cc.Note)
	}
	pl.raw, pl.folder = cc.Raw, cc.Contract
	return pl.copyFolder(contract.WithoutInferredRecord(base.FS))
}

// edit applies the owner rule and the accepted ranges to the folder's
// pacto.yaml and record.
func (pl *declarePlanner) edit(ctx context.Context) ([]byte, error) {
	raw, err := pl.owner(ctx)
	if err != nil {
		return nil, err
	}
	raw, accepted, err := applyAccept(raw, pl.rec, slices.DeleteFunc(slices.Clone(pl.req.Accept), isServiceField))
	if err != nil {
		return nil, err
	}
	if raw, err = pl.domain(raw); err != nil {
		return nil, err
	}
	pl.rec.Fields = withoutDeclaredProposals(pl.rec.Fields, pl.folder, accepted)
	pl.rec.Declaration = &contract.InferredDeclaration{Accepted: accepted}
	return raw, nil
}

// withoutDeclaredProposals drops each proposal for a dependency pacto.yaml
// already declares a range for, unless this run accepted it: the declared
// range (the baseline's, or the person's own file) stands, and a proposal
// nobody accepted beside it is moot.
func withoutDeclaredProposals(fields []contract.Inferred, c *contract.Contract, accepted []contract.InferredAcceptance) []contract.Inferred {
	return slices.DeleteFunc(fields, func(f contract.Inferred) bool {
		if f.Proposed == "" || slices.ContainsFunc(accepted, func(a contract.InferredAcceptance) bool { return a.Field == f.Field }) {
			return false
		}
		return slices.ContainsFunc(c.Dependencies, func(d contract.Dependency) bool {
			return "dependencies["+d.Name+"].compatibility" == f.Field && d.Compatibility != contract.CompatibilityUnknown && d.Compatibility != ""
		})
	})
}

// owner applies the owner rule against the service's effective owner. An
// unchanged owner stays. A changed owner in a folder (the person's file, or
// an accepted draft) stays in pacto.yaml, and a person's signature must have
// the right to set it before anything is pushed. A cluster draft's new owner
// leaves pacto.yaml and stays in the record as inferred: a label sets no
// owner.
func (pl *declarePlanner) owner(ctx context.Context) ([]byte, error) {
	if pl.req.Create != nil {
		return pl.createOwner(ctx), nil
	}
	// a person's folder, a claim, an offering or a template accepted with the
	// owner the change names: each is the person's own owner, under the rule
	folder := pl.req.Dir != "" || pl.claiming || pl.offering || pl.req.TemplateSubject != ""
	planned, source, err := pl.proposedOwner(folder)
	if err != nil {
		return nil, err
	}
	current, err := pl.currentOwner(ctx)
	if err != nil {
		return nil, err
	}
	proposed := delivery.OwnerClaim{Owner: planned, Provenance: fleet.OwnerProvenanceDeclared}
	pl.plan.Owner = planned.KeyString()
	if !ownerChange(current, proposed, !planned.IsEmpty(), true) {
		return pl.raw, nil
	}
	if pl.acceptOwner(planned, source) {
		folder = true // an accepted proposal is the person's own owner: it stays in pacto.yaml under the owner rule
	}
	if !folder && pl.baseline != nil {
		return pl.keepCurrentOwner(current, planned)
	}
	policy, from := pl.ownerPolicy(ctx)
	right := delivery.DecideOwnerRight(pl.plan.Service, pl.choice.Identity, current, proposed, policy, from, pl.s.env().now())
	pl.plan.MayAccept = right.MayAccept
	if folder || planned.IsEmpty() {
		pl.owned = &ownerCheck{current: current, proposed: proposed, policy: policy, from: from}
		who := cmp.Or(strings.Join(right.MayAccept, ", "), "the default approvers")
		if policy == nil {
			who = strings.Join(append(right.MayAccept, "the default approvers (unknown until a verified owner policy is read)"), ", ")
		}
		pl.plan.Notes = append(pl.plan.Notes, "service.owner changes from "+ownerText(current.Owner)+" to "+ownerText(planned)+
			": only a person among "+who+" may set it")
		return pl.raw, nil
	}
	rec := pl.rec
	pl.plan.Owner = ""
	if pl.folder.Service.Owner.IsEmpty() {
		return pl.raw, nil // a catalog's owner is listed in the plan alone: the record holds what Pacto read itself
	}
	pl.plan.Notes = append(pl.plan.Notes, "service.owner "+planned.KeyString()+" stays in pacto.inferred.yaml as inferred: "+
		"a label sets no owner; declare it in pacto.yaml with --dir to set it")
	rec.Fields = append(rec.Fields, ownerField(planned, rec))
	slices.SortFunc(rec.Fields, func(a, b contract.Inferred) int {
		return cmp.Or(strings.Compare(a.Field, b.Field), strings.Compare(a.Source, b.Source))
	})
	return contract.RemoveServiceOwner(pl.raw)
}

// keepCurrentOwner is the cluster read's pacto.yaml when the baseline it
// keeps names an owner that is not the service's effective one (a later
// candidate changed it, or the baseline's own change was refused): the
// cluster read changes no owner, so pacto.yaml carries the effective owner
// when it is declared, and none when it is attested or there is none.
func (pl *declarePlanner) keepCurrentOwner(current delivery.OwnerClaim, baseline contract.Owner) ([]byte, error) {
	pl.plan.Owner = ""
	note := "service.owner " + ownerText(baseline) + " of the baseline is not the current owner (" + ownerText(current.Owner) + ")"
	if current.Provenance == fleet.OwnerProvenanceDeclared {
		pl.plan.Owner = current.Owner.KeyString()
		pl.plan.Notes = append(pl.plan.Notes, note+", so the declaration keeps "+ownerText(current.Owner))
		return contract.SetServiceOwner(pl.raw, current.Owner)
	}
	pl.plan.Notes = append(pl.plan.Notes, note+", so the declaration names none")
	return contract.RemoveServiceOwner(pl.raw)
}

// ownerText names an owner in a plan note, none for no owner.
func ownerText(o contract.Owner) string {
	return cmp.Or(o.KeyString(), "none")
}

// ownerField is the owner a cluster draft read from the workload's team
// label, as the record field it stays as.
func ownerField(o contract.Owner, rec *contract.InferredRecord) contract.Inferred {
	value, declare := o.Team, "service:\n  owner:\n    team: "+discover.Quote(o.Team)+"\n"
	if o.Team == "" {
		value, declare = o.DRI+" (dri)", "service:\n  owner:\n    dri: "+discover.Quote(o.DRI)+"\n"
	}
	return contract.Inferred{Field: "service.owner", Value: value, Source: "cluster:label " + rec.Inputs.Cluster.Object + " team",
		Confidence: contract.ConfidenceLikely, Declare: declare, AsOf: rec.Inputs.Cluster.AsOf}
}

// proposedOwner is the owner a first cluster draft proposes and where it
// was read: the workload's team label, else the owner a catalog reports. A
// folder's owner is the person's own and a baseline's stays, so neither
// proposes anything (source "").
// Accepting service.owner when nothing proposes one is refused.
func (pl *declarePlanner) proposedOwner(folder bool) (contract.Owner, string, error) {
	planned := pl.folder.Service.Owner
	switch {
	case folder || pl.baseline != nil || pl.rec.Inputs.Cluster == nil:
		// the person's folder, or the baseline's owner, which a cluster read never changes
		if slices.Contains(pl.req.Accept, fieldOwner) {
			return planned, "", refusal.New(refusal.RangeNotProposed, "--accept", "no owner is proposed for "+pl.req.Service+": only a first declaration from a cluster read proposes one")
		}
		return planned, "", nil
	case !planned.IsEmpty():
		return planned, ownerField(planned, pl.rec).Source, nil
	}
	if f, ok := pl.proposal(fieldOwner); ok {
		if k, err := contract.ParseOwnerKey(f.Value); err == nil {
			o := contract.Owner{Team: k.Value}
			if k.Kind == contract.OwnerKindDRI {
				o = contract.Owner{DRI: k.Value}
			}
			return o, f.Source, nil
		}
	}
	if slices.Contains(pl.req.Accept, fieldOwner) {
		return planned, "", refusal.New(refusal.RangeNotProposed, "--accept", "no owner is proposed for "+pl.req.Service+": neither a team label nor a catalog names one")
	}
	return planned, "", nil
}

// domain lists the domain a catalog proposes when pacto.yaml declares none
// and declares it when Accept names service.domain; the record holds only
// what Pacto read itself, so an unaccepted one is in the plan alone. Accepting service.domain when nothing proposes one is
// refused.
func (pl *declarePlanner) domain(raw []byte) ([]byte, error) {
	take := slices.Contains(pl.req.Accept, fieldDomain)
	f, ok := pl.proposal(fieldDomain)
	if !ok || pl.folder.Service.Domain != "" {
		if take {
			return nil, refusal.New(refusal.RangeNotProposed, "--accept", "no domain is proposed for "+pl.req.Service+": no catalog names one, or pacto.yaml declares it")
		}
		return raw, nil
	}
	pl.plan.Fields = append(pl.plan.Fields, DeclaredField{Field: fieldDomain, Value: f.Value, Source: f.Source, Accepted: take})
	if take {
		return contract.SetServiceDomain(raw, f.Value)
	}
	return raw, nil
}

// proposal is the proposed service field named field.
func (pl *declarePlanner) proposal(field string) (ProposedField, bool) {
	i := slices.IndexFunc(pl.req.Proposed, func(p ProposedField) bool { return p.Field == field && p.Value != "" })
	if i < 0 {
		return ProposedField{}, false
	}
	return pl.req.Proposed[i], true
}

// isServiceField reports whether an accepted name is a proposed service
// field rather than a dependency.
func isServiceField(name string) bool { return name == fieldOwner || name == fieldDomain }

// acceptOwner lists the owner a source proposes (none when source is "")
// and, when Accept names service.owner, declares it in pacto.yaml; it
// reports whether it did.
func (pl *declarePlanner) acceptOwner(o contract.Owner, source string) bool {
	if source == "" {
		return false
	}
	take := slices.Contains(pl.req.Accept, fieldOwner)
	pl.plan.Fields = append(pl.plan.Fields, DeclaredField{Field: fieldOwner, Value: o.KeyString(), Source: source, Accepted: take})
	if take {
		pl.raw = setOwner(pl.raw, o)
	}
	return take
}

// setOwner is raw declaring o as service.owner.
func setOwner(raw []byte, o contract.Owner) []byte {
	out, err := contract.SetServiceOwner(raw, o)
	if err != nil {
		return raw // ponytail: raw parsed as a contract with a service, so this does not fail
	}
	return out
}

// applyAccept declares the proposed range of each named dependency in raw,
// in place of compatibility: unknown, and returns the acceptances. A name
// with no proposed range is refused.
func applyAccept(raw []byte, rec *contract.InferredRecord, names []string) ([]byte, []contract.InferredAcceptance, error) {
	var out []contract.InferredAcceptance
	for _, n := range slices.Compact(slices.Sorted(slices.Values(names))) {
		field := "dependencies[" + n + "].compatibility"
		i := slices.IndexFunc(rec.Fields, func(f contract.Inferred) bool { return f.Field == field && f.Proposed != "" })
		if i < 0 {
			return nil, nil, refusal.New(refusal.RangeNotProposed, "--accept", "no range is proposed for "+n+": accept a dependency the cluster read proposes a range for")
		}
		var err error
		if raw, err = contract.SetCompatibility(raw, n, rec.Fields[i].Proposed); err != nil {
			return nil, nil, refusal.New(refusal.RangeNotProposed, "--accept", err.Error())
		}
		out = append(out, contract.InferredAcceptance{Field: field, Range: rec.Fields[i].Proposed})
	}
	return raw, out, nil
}

// identify names the inferred service the declaration comes from and reads
// the cluster's kube-system namespace uid, empty when it cannot.
func (pl *declarePlanner) identify(ctx context.Context) {
	if pl.req.Template != nil || pl.req.Create != nil {
		return // a golden path, or a service created from one, is inferred from no workload and names no cluster
	}
	if pl.claiming {
		pl.plan.InferredFrom = contract.ExternalInferredFrom(string(pl.claim))
		return
	}
	if pl.offering {
		pl.plan.InferredFrom = pl.offeringFrom
		return
	}
	ns, kind, name := splitObject(pl.object)
	pl.plan.InferredFrom = fleet.K8sCaller("", ns, kind, name)
	why := "no Kubernetes client was configured"
	if pl.req.Dynamic != nil && pl.rec.Inputs.Cluster == nil {
		why = "this run read no fact from the cluster"
	} else if pl.req.Dynamic != nil {
		o, err := pl.req.Dynamic.Resource(gvrNamespaces).Get(ctx, "kube-system", metav1.GetOptions{})
		if err == nil {
			pl.plan.Cluster = string(o.GetUID())
			return
		}
		why = err.Error()
	}
	pl.plan.Notes = append(pl.plan.Notes, "the cluster's identity was not read ("+why+"), so the declaration names no cluster")
}

// finish builds the record's declaration, derives the version, packs the
// bundle, computes the intent digest and decides the bundle against the
// registry.
func (pl *declarePlanner) finish(ctx context.Context, raw []byte, rec *contract.InferredRecord) (*declaration, error) {
	p := pl.plan
	accepted := rec.Declaration.Accepted
	rec.Declaration = pl.declarationBlock(accepted)
	if err := pl.repository(ctx, rec.Declaration); err != nil {
		return nil, err
	}
	p.Coverage, p.Hidden = rec.Coverage, rec.Hidden
	if c := rec.Inputs.Cluster; c != nil {
		p.ClusterAsOf = c.AsOf
	}
	if p.State == contract.DeclarationDraft && pl.req.Create == nil {
		p.AcceptCLI = pl.req.AcceptCLI(p.Service, "<tag>") // a created draft is reviewed in the dashboard
	}
	version, err := pl.version(ctx, raw, rec)
	if err != nil || p.Unchanged != "" {
		return nil, err
	}
	// ponytail: raw parsed as a contract, so it decodes and service is a mapping.
	raw, _ = contract.SetServiceVersion(raw, version)
	if pl.req.Preview != "" {
		raw, version = previewContract(raw, pl.req.Preview, pl.req.PreviewEnvironments), block.PreviewVersion(version, "", pl.req.Preview, false)
	}
	d, err := pl.pack(raw, rec)
	if err != nil {
		return nil, err
	}
	d.owner, d.joins = pl.owned, pl.joins
	p.Version, p.Ranges = version, ranges(d.bundle.Contract, rec, accepted)
	p.IntentDigest = intentDigest(p, raw, accepted, "")
	revision := "declare:" + p.IntentDigest
	if p.Create != nil {
		revision = p.Create.Revision
	}
	d.input = publish.Input{Bundle: d.bundle, Revision: revision, ContractOnly: true, BaselineDeploy: strings.TrimSuffix(p.Deploy, "none"),
		Publish: &contract.Publish{Bundle: "oci://" + pl.repo()},
		Checks:  []publish.Check{{Name: "signer", Passed: true, Message: "signed by " + signerText(p.Signer)}}}
	p.Publish = publish.MakePlan(ctx, pl.reg, d.input)
	return d, nil
}

// declarationBlock is the record's declaration as planned: the asker is who
// would sign (the person before the login), a draft requests the ranges a
// declaration accepts.
func (pl *declarePlanner) declarationBlock(accepted []contract.InferredAcceptance) *contract.InferredDeclaration {
	p := pl.plan
	d := &contract.InferredDeclaration{State: p.State, Asker: askerOf(pl.choice), InferredFrom: p.InferredFrom, Cluster: p.Cluster}
	if p.Baseline != nil {
		b := p.Baseline.InferredBaseline
		d.Baseline = &b
	}
	if p.State == contract.DeclarationDraft {
		d.OnBehalfOf, d.Requested = pl.req.OnBehalfOf, accepted
		return d
	}
	d.Accepted = accepted
	return d
}

// askerOf is the record's asker for a planned signer: the identity that
// signs, {"", none, agent} for an unsigned draft and the person before the
// login. An ambient token of a person's class signs a draft as an agent: a
// certificate cannot show who held the token, so it never stands for the
// person.
func askerOf(c signerChoice) contract.InferredSigner {
	switch {
	case c.Source == signerNone:
		return contract.InferredSigner{Issuer: contract.SignerUnsigned, Class: contract.SignerClassAgent}
	case c.Source == signerKey:
		return contract.InferredSigner{Issuer: signerKey, Class: contract.SignerClassAgent}
	case c.MayDeclare:
		return contract.InferredSigner{Subject: cmp.Or(c.Identity.Subject, plannedPerson), Issuer: c.Identity.Issuer, Class: contract.SignerClassHuman}
	}
	class := string(c.Class)
	if c.Class == delivery.ClassHuman {
		class = contract.SignerClassAgent
	}
	return contract.InferredSigner{Subject: c.Identity.Subject, Issuer: cmp.Or(c.Identity.Issuer, "unknown"), Class: class}
}

// version is the version the declaration publishes as (Decision 4): 0.1.0
// with no baseline, else the baseline raised by the change since it. A
// declaration that holds what its baseline published sets Unchanged.
func (pl *declarePlanner) version(ctx context.Context, raw []byte, rec *contract.InferredRecord) (string, error) {
	if pl.offering {
		return pl.offeringVersion()
	}
	if pl.baseline == nil {
		return firstDeclaration, nil
	}
	local, err := pl.pack(raw, rec)
	if err != nil {
		return "", err
	}
	d, err := publish.DeriveVersion(ctx, pl.reg, publish.DeriveInput{Repo: pl.repo(), Local: local.bundle, Unchanged: Unchanged,
		Publish: &contract.Publish{Bundle: "oci://" + pl.repo()},
		Verify: func(_ context.Context, _, ref string) error {
			if _, digest, _ := strings.Cut(ref, "@"); pl.judged[digest] {
				return nil
			}
			return publish.ErrNoSignature
		}})
	if err != nil {
		return "", refusal.New(refusal.VersionConflict, pl.repo(), "the version was not published").WithCause(err)
	}
	if d.Unchanged {
		pl.plan.Unchanged, pl.plan.Version = d.Version, d.Version
		pl.plan.unchangedFiles = bundleFiles(pl.baseline.FS)
	}
	return d.Version, nil
}

// pack writes raw and rec into the workload folder and packs the
// declaration bundle from it.
func (pl *declarePlanner) pack(raw []byte, rec *contract.InferredRecord) (*declaration, error) {
	if err := pl.writeFile(DefaultContractPath, raw); err != nil {
		return nil, err
	}
	b, err := declarationBundle(pl.dir, rec)
	if err != nil {
		return nil, err
	}
	return &declaration{files: b.FS.(fstest.MapFS), raw: raw, record: rec, bundle: b, repo: pl.repo(), signing: pl.req.Signing, reg: pl.reg}, nil
}

// declarationBundle packs the folder dir as a declaration: every file the
// .pactoignore keeps but manifests.yaml, with rec as its inferred record, in
// memory. pacto.yaml must be at pactoVersion 2.5 or newer, and the bundle must
// validate (the declaration stage included), so an invalid declaration is
// never signed.
func declarationBundle(dir string, rec *contract.InferredRecord) (*contract.Bundle, error) {
	b, err := readLocalBundle(dir)
	if err != nil {
		return nil, err
	}
	if v := b.Contract.PactoVersion; contract.Older(v, "2.5") {
		return nil, fmt.Errorf("a declaration is at pactoVersion 2.5 or newer, not %q", v)
	}
	files, err := copyFSWithReplace(contract.WithoutFile(contract.WithoutInferredRecord(b.FS), manifestsFile), "", nil)
	if err != nil {
		return nil, err
	}
	files[contract.InferredRecordFile] = &fstest.MapFile{Data: rec.Marshal(), Mode: 0o644}
	out := &contract.Bundle{Contract: b.Contract, RawYAML: b.RawYAML, FS: files}
	return out, validDeclaration(out)
}

// validDeclaration refuses a declaration bundle that does not validate, the
// declaration stage included.
func validDeclaration(b *contract.Bundle) error {
	r := validation.Validate(b.Contract, b.RawYAML, b.FS)
	if r.IsValid() {
		return nil
	}
	msgs := make([]string, 0, len(r.Errors))
	for _, e := range r.Errors {
		msgs = append(msgs, e.Path+": "+e.Message)
	}
	return errors.New("the declaration is not valid: " + strings.Join(msgs, "; "))
}

// ranges are the declaration's dependencies as the plan lists them.
func ranges(c *contract.Contract, rec *contract.InferredRecord, accepted []contract.InferredAcceptance) []DeclaredRange {
	out := []DeclaredRange{}
	for _, dep := range c.Dependencies {
		r := DeclaredRange{Dependency: dep.Name, Compatibility: dep.Compatibility}
		field := "dependencies[" + dep.Name + "].compatibility"
		if i := slices.IndexFunc(rec.Fields, func(f contract.Inferred) bool { return f.Field == field }); i >= 0 {
			r.Proposed = rec.Fields[i].Proposed
			if v, ok := strings.CutPrefix(rec.Fields[i].Source, "cluster:fleet reported versions "); ok {
				r.Observed = v
			}
		}
		r.Accepted = slices.ContainsFunc(accepted, func(a contract.InferredAcceptance) bool { return a.Field == field })
		out = append(out, r)
	}
	return out
}

// signerText is how a plan names who signs.
func signerText(v SignerView) string {
	switch {
	case v.Source == signerLogin:
		return "you, after a Sigstore login (" + v.Issuer + ")"
	case v.Source == signerNone:
		return "nobody (an unsigned draft)"
	case v.Subject == "":
		return "a " + v.Source + " that names no person"
	}
	return v.Subject + " (" + v.Issuer + ")"
}

// intentDigest binds what a declaration declares, never what was observed
// or who signs (Decision 15): the inferred service, the service, version
// and bundle repository, pacto.yaml, the accepted (or requested) ranges, the
// baseline bundle, the draft accepted and, only with --pr, the pull
// request's repository and folder.
func intentDigest(p *DeclarePlan, raw []byte, accepted []contract.InferredAcceptance, draft string) string {
	acc := slices.Clone(accepted)
	slices.SortFunc(acc, func(a, b contract.InferredAcceptance) int { return strings.Compare(a.Field, b.Field) })
	baseline := ""
	if p.Baseline != nil {
		baseline = p.Baseline.Bundle
	}
	intent, _ := json.Marshal(struct {
		Subject    string                        `json:"subject"`
		Service    string                        `json:"service"`
		Version    string                        `json:"version"`
		BundleRepo string                        `json:"bundleRepo"`
		Contract   string                        `json:"contract"`
		Accepted   []contract.InferredAcceptance `json:"accepted"`
		Baseline   string                        `json:"baseline"`
		Draft      string                        `json:"draft"`
		PR         string                        `json:"pr,omitempty"`
		Create     string                        `json:"create,omitempty"`
	}{p.InferredFrom, p.Service, p.Version, p.BundleRepo, digest.Of(raw), acc, baseline, draft, p.pr, p.create})
	return digest.Of(intent)
}

// DeclareResult is what a declare run did: the plan it carried out, whether
// it wrote anything, the bundle it pushed (repo@digest) under which tag, and
// whether that is a draft and is signed.
type DeclareResult struct {
	Plan      DeclarePlan `json:"plan"`
	Executed  bool        `json:"executed"`
	Published string      `json:"published,omitempty"`
	Tag       string      `json:"tag,omitempty"`
	Draft     bool        `json:"draft,omitempty"`
	Signed    bool        `json:"signed,omitempty"`
	// Files are the exact pacto.yaml and pacto.inferred.yaml written, or
	// the baseline bundle's own for an unchanged plan: what --pr commits.
	Files map[string][]byte `json:"-"`
	// PullRequest is the pull request --pr opened; PullRequestError is why
	// it failed after the write.
	PullRequest      *PullRequestResult `json:"pullRequest,omitempty"`
	PullRequestError *DeclareError      `json:"pullRequestError,omitempty"`
	// Created is a published create's handover.
	Created *CreatedService `json:"created,omitempty"`
}

// PullRequestResult is a pull request --pr opened: its URL, the login of
// the token that opened it, its branch and where the token came from.
type PullRequestResult struct {
	URL         string `json:"url"`
	Login       string `json:"login"`
	Branch      string `json:"branch"`
	TokenSource string `json:"tokenSource"`
}

// bundleFiles is pacto.yaml and pacto.inferred.yaml as fsys holds them; a
// missing one is left out.
func bundleFiles(fsys fs.FS) map[string][]byte {
	out := map[string][]byte{}
	for _, name := range []string{DefaultContractPath, contract.InferredRecordFile} {
		if b, err := fs.ReadFile(fsys, name); err == nil {
			out[name] = b
		}
	}
	return out
}

// Declare plans a declaration (or the acceptance of req.FromDraft) and
// carries it out. Only a person's interactive Sigstore login publishes the
// declared version, contract only and checked to be signed by exactly that
// person before any tag is written; every other signer writes the next
// draft-<n> tag a person accepts with --from-draft. A plan with nothing new
// writes nothing.
func (s *Service) Declare(ctx context.Context, req DeclareRequest) (*DeclareResult, error) {
	plan, d, err := s.PlanDeclare(ctx, req)
	res := &DeclareResult{}
	if plan != nil {
		res.Plan = *plan
	}
	if err != nil || plan.Unchanged != "" {
		res.Files = res.Plan.unchangedFiles
		return res, err
	}
	if err := checkDeclarable(req, plan); err != nil {
		return res, err
	}
	if req.OnPlan != nil {
		if err := req.OnPlan(plan); err != nil {
			return res, err
		}
	}
	c, err := s.declareSigner(ctx, d.signing, req.Agent)
	switch {
	case err != nil:
		return res, err
	case c.MayDeclare:
		if err := s.ownerRight(req, plan, d, c); err != nil {
			return res, err
		}
		if err := s.publishDeclared(ctx, res, d, c); err != nil || req.Create == nil {
			return res, err
		}
		res.Created, res.Files = s.createdHandover(ctx, req, res, d), allFiles(d.files)
		return res, nil
	case req.FromDraft != "":
		return res, refusal.New(refusal.SignerNotAllowed, "--sign-key", "accepting a draft takes a person's Sigstore login: "+c.Why)
	}
	return res, s.writeDraft(ctx, req, res, d, c)
}

// ownerRight refuses a declaration that changes the owner when the person
// who logged in has no right to: before anything is built or pushed. An
// agent's on_behalf_of is never an input.
func (s *Service) ownerRight(req DeclareRequest, plan *DeclarePlan, d *declaration, c signerChoice) error {
	if err := d.joins.refusal(plan.Service, c.Identity, s.env().now()); err != nil {
		return err
	}
	if d.owner == nil {
		return nil
	}
	o := d.owner
	r := delivery.DecideOwnerRight(plan.Service, c.Identity, o.current, o.proposed, o.policy, o.from, s.env().now())
	if o.first {
		r = delivery.DecideFirstOwner(plan.Service, c.Identity, o.proposed, o.policy, o.from, s.env().now())
	}
	if r.Allowed {
		return nil
	}
	return refusal.New(r.Code, "--owner", r.Message).WithCLI(req.command(plan.IntentDigest))
}

// checkDeclarable refuses a run whose intent digest is not the fresh plan's,
// and a declared version the registry refuses, before anyone logs in.
func checkDeclarable(req DeclareRequest, p *DeclarePlan) error {
	if req.IntentDigest != "" && req.IntentDigest != p.IntentDigest {
		return refusal.StalePlan("--intent", req.IntentDigest, p.IntentDigest).WithCLI(req.command(p.IntentDigest))
	}
	if p.State == contract.DeclarationDeclared && !p.Publish.Ready {
		return refusal.New(refusal.VersionConflict, p.Service, "the registry refuses "+p.Service+" "+p.Version+": "+publish.Refusal(p.Publish))
	}
	return nil
}

// Command is the pacto block command that replays req, as command builds
// it.
func (req DeclareRequest) Command(intent string) string { return req.command(intent) }

// command is the pacto block command that replays req: every argument the
// intent digest binds; pacto block plan prints the plan, and with intent set
// pacto block publish publishes the plan bound to it.
func (req DeclareRequest) command(intent string) string {
	if req.Create != nil {
		return req.createCommand() // a create is replayed locally with pacto init
	}
	if _, ok := req.offered(); ok {
		return req.offeringCommand(intent)
	}
	if req.TemplateSubject != "" {
		return req.templateCommand(intent)
	}
	if k, ok := req.claimed(); ok {
		subject, owner, offering := "service", "", ""
		if name := req.ClaimName(); req.Name != "" || name != k.ServiceName() {
			subject += "/" + name // a standing contract's name, which a replay without the fleet would not choose
		}
		if req.FromDraft == "" {
			owner, offering = cmp.Or(req.Owner, "<team>"), req.Offering
		}
		return blockCommand(intent, subject, "external:"+string(k), "--owner", owner, "--offering", offering,
			"--registry", cmp.Or(req.Registry, "<registry>"), "--from-draft", req.FromDraft)
	}
	flags := []string{"--namespace", req.Namespace, "--dir", req.Dir, "--registry", cmp.Or(req.Registry, "<registry>")}
	for _, n := range req.Accept {
		flags = append(flags, "--accept", n)
	}
	flags = append(flags, "--from-draft", req.FromDraft, "--repository", req.Repository, "--folder", req.Folder, "--repo-map", req.RepoMap,
		"--git-host", req.GitHost)
	if req.MaxItems != 0 {
		flags = append(flags, "--max-items", strconv.Itoa(req.MaxItems))
	}
	if req.CallWindow != 0 {
		flags = append(flags, "--call-window", req.CallWindow.String())
	}
	cmd := blockCommand(intent, "service", "workload:"+req.Service, flags...)
	if req.PR {
		cmd += " --pr"
	}
	return cmd
}

// AcceptCLI is the command a person accepts the draft tag of service with.
func (req DeclareRequest) AcceptCLI(service, tag string) string {
	switch _, offer := req.offered(); {
	case req.Create != nil:
		return "" // a created draft is reviewed and signed in the dashboard's Create service
	case req.TemplateSubject != "":
		req.FromDraft = tag
		return req.templateCommand("")
	case offer:
		req.Dir, req.Owner, req.FromDraft = "", "", tag
		return req.command("")
	}
	if _, ok := req.claimed(); ok {
		req.FromDraft = tag
		return req.command("")
	}
	return AcceptDraftCLI(service, req.Registry, tag)
}

// AcceptDraftCLI is the command a person accepts the draft tag of service with.
func AcceptDraftCLI(service, registry, tag string) string {
	return blockCommand("", "service", "workload:"+service, "--registry", registry, "--from-draft", tag)
}

// draftPolicy is what a draft's own signature is checked against when it is
// written: the key, or any identity under the trusted root (the record names
// who signed). An unsigned draft checks nothing.
func draftPolicy(o declareSigning, c signerChoice) signing.Policy {
	switch c.Source {
	case signerNone:
		return signing.Policy{}
	case signerKey:
		return signing.Policy{Key: c.Signer.Keypair.GetPublicKey()}
	}
	return signing.Policy{AnyIdentity: true, Root: c.Signer.Root, Tlog: o.RekorURL != ""}
}

// declareWriteError is a publish failure as a declare refusal: a tag another
// run wrote, or a registry that refuses the version since the plan, is a
// version conflict.
func declareWriteError(err error) error {
	var de *DeclareError
	switch {
	case err == nil, errors.As(err, &de):
		return err
	case errors.Is(err, publish.ErrTagRace), errors.Is(err, publish.ErrNotReady):
		return refusal.New(refusal.VersionConflict, "--yes", err.Error())
	}
	return err
}

// checkedTools signs as execTools does, then runs check on what it signed,
// before publish writes any tag.
type checkedTools struct {
	execTools
	check func(ctx context.Context, ref string) error
}

// Sign implements publish.Tools.
func (t checkedTools) Sign(ctx context.Context, sign contract.PublishSign, ref string) (bool, error) {
	signed, err := t.execTools.Sign(ctx, sign, ref)
	if err == nil {
		err = t.check(ctx, ref)
	}
	return signed, err
}

// redeclare replaces the record's declaration in the bundle, which must
// still validate.
func (d *declaration) redeclare(dec *contract.InferredDeclaration) error {
	d.record.Declaration = dec
	d.files[contract.InferredRecordFile] = &fstest.MapFile{Data: d.record.Marshal(), Mode: 0o644}
	return validDeclaration(d.bundle)
}

// fromDraft plans accepting a draft: the draft's pacto.yaml is the
// declaration, with every range the agent requested back to unknown, the
// workload read again under the person's own credentials (the draft's cluster
// facts are never signed again), the version and owner rule decided against
// today's baseline, and every declared change neither the baseline, this
// cluster read nor an accepted range backs listed as unbacked.
func (s *Service) fromDraft(ctx context.Context, req DeclareRequest) (*DeclarePlan, *declaration, error) {
	name := req.Service
	if _, ok := req.claimed(); ok {
		name = req.ClaimName()
	}
	if o, ok := req.offered(); ok {
		name = o
	}
	repo, _, _ := publish.Layout(req.Registry, name, "")
	dr, err := readDraft(ctx, s.store(req), repo, req)
	if err != nil {
		return nil, nil, err
	}
	dir, err := s.env().mkdirTemp("", "pacto-draft-")
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	if err := dr.writeTo(dir, s.env().writeFile); err != nil {
		return nil, nil, err
	}
	sub := req
	sub.Dir, sub.FromDraft, sub.draft = dir, "", req.FromDraft
	_, offer := req.offered()
	_, claim := req.claimed()
	if why := offeringOnly(dr.bundle); why != "" && !claim && !offer && req.Template == nil {
		// A workload draft's files reach what the person signs: one that
		// makes the service an offering, or binds a producer or an adapter,
		// would be declared and accepted as the person's offering. An
		// offering is accepted only from its verified contribution.
		return nil, nil, refusal.New(refusal.FieldNotAcceptable, "--from-draft", "the draft "+req.FromDraft+" of "+req.Service+" "+why+
			": a service's draft never makes it an offering, so accepting it is refused; an offering is accepted from its producer's contribution").
			WithCLI(blockCommand("", "offering/<name>", "inferred:<contribution>", "--registry", cmp.Or(req.Registry, "<registry>")))
	}
	if offer || req.Template != nil {
		// A golden path is drafted again from the template just read, and an
		// offering from the contribution req.From names, verified as signed
		// by its producer: the draft's files are anyone's with registry
		// write, so they never reach what the person signs. An offering
		// draft proposes its owner team alone, which the plan names.
		sub.Dir = ""
	}
	proposedOwner := offer && sub.Owner == "" && dr.bundle.Contract.Service.Owner.Team != ""
	if proposedOwner {
		sub.Owner = dr.bundle.Contract.Service.Owner.Team
	}
	plan, d, err := s.PlanDeclare(ctx, sub)
	switch {
	case err != nil || plan.Unchanged != "":
		return plan, d, err
	case plan.State != contract.DeclarationDeclared:
		return plan, nil, refusal.New(refusal.SignerNotAllowed, "--sign-key", "accepting a draft takes a person's Sigstore login: "+plan.Signer.Why)
	}
	if !claim && !offer && req.Template == nil {
		// A claim's folder is written from its name and owner alone, an
		// offering's again from its verified contribution (never from the
		// draft's files) and a golden path's from the template: nothing in it
		// is left to back.
		plan.Unbacked, plan.UnbackedUnchecked = s.unbacked(ctx, req, dr.object, d.bundle)
	}
	plan.Notes = append(plan.Notes, dr.notes(req.Accept)...)
	if proposedOwner {
		plan.Notes = append(plan.Notes, "owner team "+sub.Owner+" is the draft's proposal: pass --owner to name another")
	}
	// The record is packed again with the person as asker before it is signed.
	dec := d.record.Declaration
	dec.Draft = &contract.InferredDraft{Tag: req.FromDraft, Digest: repo + "@" + dr.digest, Asker: dr.dec.Asker, OnBehalfOf: dr.dec.OnBehalfOf}
	plan.IntentDigest = intentDigest(plan, d.raw, dec.Accepted, dec.Draft.Digest)
	return plan, d, nil
}

// draftRead is a draft pulled from the registry: its bundle, digest,
// declaration, the workload it names (ns/Kind/name) and what its signature
// shows.
type draftRead struct {
	bundle         *contract.Bundle
	digest, object string
	dec            *contract.InferredDeclaration
	signature      string
}

// readDraft pulls req.FromDraft from repo by digest and checks it is a draft
// of req.Service whose signature, when it names an identity, verifies as its
// asker.
func readDraft(ctx context.Context, reg publish.Registry, repo string, req DeclareRequest) (*draftRead, error) {
	ref := repo + ":" + req.FromDraft
	r, err := reg.Head(ctx, ref)
	if err == nil && r != nil && strings.HasPrefix(req.FromDraft, publish.DraftPrefix) {
		var b *contract.Bundle
		if b, err = reg.Pull(ctx, repo+"@"+r.Digest); err == nil {
			return checkDraft(ctx, reg, repo, req, &draftRead{bundle: b, digest: r.Digest})
		}
	}
	if err != nil {
		return nil, readFailed(ctx, ref, ref, err)
	}
	cli := blockCommand("", "service", "workload:"+req.Service, "--registry", req.Registry)
	_, offer := req.offered()
	if _, ok := req.claimed(); ok || offer || req.TemplateSubject != "" || req.Create != nil {
		sub := req
		sub.FromDraft = ""
		cli = sub.command("")
	}
	return nil, refusal.New(refusal.DraftNotFound, "--from-draft", "there is no draft "+ref).WithCLI(cli)
}

// checkDraft checks dr holds a draft declaration of req.Service and what its
// signature shows.
func checkDraft(ctx context.Context, reg publish.Registry, repo string, req DeclareRequest, dr *draftRead) (*draftRead, error) {
	rec, err := contract.ReadInferredRecord(dr.bundle.FS)
	if err != nil || rec == nil || rec.Declaration == nil || rec.Declaration.State != contract.DeclarationDraft {
		return nil, refusal.New(refusal.DraftNotFound, "--from-draft", repo+":"+req.FromDraft+" holds no draft declaration of "+req.Service)
	}
	if err := draftSubject(repo, req, dr, rec); err != nil {
		return nil, err
	}
	dr.dec = rec.Declaration
	a := dr.dec.Asker
	if a.Subject == "" || a.Issuer == signerKey {
		dr.signature = "the draft's signer names no identity Pacto can check: its proposer is asserted"
		return dr, nil
	}
	tm, err := declareRoot(req.Signing.TrustedRoot)
	if err != nil {
		return nil, err
	}
	got, err := publish.SignersOf(ctx, reg, tm, req.Signing.RekorURL != "", repo, dr.digest)
	if err == nil {
		err = sameSigner(delivery.PublisherIdentity{Subject: a.Subject, Issuer: a.Issuer}, got)
	}
	if err != nil {
		return nil, refusal.New(refusal.SignerUnverified, "--from-draft", "the draft "+req.FromDraft+" is not signed by the asker it names: "+err.Error())
	}
	dr.signature = "the draft is signed by " + a.Subject + " (" + a.Issuer + ")"
	return dr, nil
}

// draftSubject checks the draft rec declares req's subject: a claim draft
// claims req's external system under its service name (it carries no
// cluster input); a workload draft names req.Service and the workload it was
// read from, which it sets on dr.
func draftSubject(repo string, req DeclareRequest, dr *draftRead, rec *contract.InferredRecord) error {
	name := dr.bundle.Contract.Service.Name
	if o, ok := req.offered(); ok {
		if _, _, _, from := contract.InferredFromOffering(rec.Declaration.InferredFrom); !from || name != o {
			return refusal.New(refusal.DraftNotFound, "--from-draft", repo+":"+req.FromDraft+" holds no draft accepting offering "+o)
		}
		return nil
	}
	if req.TemplateSubject != "" {
		if rec.Inputs.Cluster != nil || rec.Declaration.InferredFrom != "" || name != req.Service || dr.bundle.Contract.Service.Template == nil {
			return refusal.New(refusal.DraftNotFound, "--from-draft", repo+":"+req.FromDraft+" holds no draft of the golden path "+req.TemplateSubject)
		}
		return nil
	}
	if ok, err := createdDraftSubject(repo, req, dr, rec); ok {
		return err
	}
	if k, ok := req.claimed(); ok {
		if rec.Declaration.InferredFrom != contract.ExternalInferredFrom(string(k)) || name != req.ClaimName() {
			return refusal.New(refusal.DraftNotFound, "--from-draft", repo+":"+req.FromDraft+" claims another system, not "+string(k))
		}
		return nil
	}
	if rec.Inputs.Cluster == nil || name != req.Service {
		return refusal.New(refusal.DraftNotFound, "--from-draft", repo+":"+req.FromDraft+" holds no draft declaration of "+req.Service)
	}
	dr.object = rec.Inputs.Cluster.Object
	return nil
}

// writeTo writes the draft's files into dir, with every range the agent
// requested back to compatibility: unknown, so only a range this run
// accepts is declared.
func (dr *draftRead) writeTo(dir string, write func(string, []byte, os.FileMode) error) error {
	return fs.WalkDir(dr.bundle.FS, ".", func(path string, de fs.DirEntry, err error) error {
		if err != nil || de.IsDir() {
			return err
		}
		data, err := fs.ReadFile(dr.bundle.FS, path)
		for _, r := range dr.dec.Requested {
			if path != DefaultContractPath || err != nil {
				break
			}
			name := strings.TrimSuffix(strings.TrimPrefix(r.Field, "dependencies["), "].compatibility")
			data, err = contract.UnsetCompatibility(data, name, r.Range)
		}
		if err == nil {
			err = os.MkdirAll(filepath.Dir(filepath.Join(dir, path)), 0o755)
		}
		if err == nil {
			err = write(filepath.Join(dir, path), data, 0o644)
		}
		return err
	})
}

// notes say what the draft's signature shows and what the agent requested
// that this run does not accept.
func (dr *draftRead) notes(accept []string) []string {
	out := []string{dr.signature}
	for _, r := range dr.dec.Requested {
		name := strings.TrimSuffix(strings.TrimPrefix(r.Field, "dependencies["), "].compatibility")
		if !slices.Contains(accept, name) {
			out = append(out, "requested by the agent: "+name+" "+r.Range+"; it stays unknown unless you pass --accept "+name)
		}
	}
	return out
}

// offeringOnly is what of b, a service's draft, only an offering holds:
// service.offering, service.implements (an adapter's target) or a producers
// file binding adapters; "" when it holds none.
func offeringOnly(b *contract.Bundle) string {
	svc := b.Contract.Service
	_, producers := fs.Stat(b.FS, producer.OfferingFile)
	switch {
	case svc.Offering != "":
		return "sets service.offering " + svc.Offering
	case svc.Implements != nil:
		return "sets service.implements " + svc.Implements.Ref
	case producers == nil:
		return "carries " + producer.OfferingFile
	}
	return ""
}

// unbacked lists each declared change of final (path and value) that
// neither the baseline, this run's cluster read nor an accepted range backs:
// final compared with the declaration this run would make of object from the
// cluster and the baseline alone, and, in full, every file of final that
// differs from that declaration's (or that it lacks or adds): the person
// signs only what the plan shows. When that check cannot run, it lists every
// file of final in full and says why.
func (s *Service) unbacked(ctx context.Context, req DeclareRequest, object string, final *contract.Bundle) ([]string, string) {
	scratch, err := s.env().mkdirTemp("", "pacto-declare-")
	if err != nil {
		return differingFiles(final.FS, nil), err.Error()
	}
	defer func() { _ = os.RemoveAll(scratch) }()
	ref := req
	ref.Service, ref.Namespace, ref.Dir, ref.FromDraft = object, "", "", ""
	pl := &declarePlanner{s: s, req: ref, scratch: scratch, reg: s.store(req), plan: &DeclarePlan{}}
	raw, err := pl.prepare(ctx)
	var base *contract.Contract
	if err == nil {
		base, err = contract.Parse(bytes.NewReader(raw))
	}
	if err != nil {
		return differingFiles(final.FS, nil), err.Error()
	}
	out := []string{}
	for _, c := range diff.Compare(ctx, base, final.Contract, os.DirFS(pl.dir), final.FS).Changes {
		if c.Path != "service.version" && !strings.HasPrefix(c.Path, "inferred.") {
			out = append(out, c.Path+" "+fmt.Sprint(cmp.Or(c.NewValue, c.OldValue)))
		}
	}
	if !reflect.DeepEqual(base.Publish, final.Contract.Publish) {
		out = append(out, "publish")
	}
	return append(out, differingFiles(final.FS, os.DirFS(pl.dir))...), ""
}

// differingFiles is every file of final but its contract and record (the
// plan shows those) that backed (nil: nothing is known to back it) does not
// hold byte for byte, as "file <path>:" and its content in full, then every
// file backed holds that final drops; a cluster draft's manifests are never
// bundled.
func differingFiles(final, backed fs.FS) []string {
	var out []string
	skip := func(p string) bool {
		return p == DefaultContractPath || p == contract.InferredRecordFile || p == manifestsFile
	}
	_ = fs.WalkDir(final, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || skip(p) {
			return err
		}
		data, _ := fs.ReadFile(final, p) // walked just now
		if backed != nil {
			if was, rerr := fs.ReadFile(backed, p); rerr == nil && bytes.Equal(was, data) {
				return nil
			}
		}
		out = append(out, "file "+p+":\n"+string(data))
		return nil
	})
	if backed != nil {
		_ = fs.WalkDir(backed, ".", func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && !skip(p) {
				if _, serr := fs.Stat(final, p); serr != nil {
					out = append(out, "file "+p+" dropped")
				}
			}
			return err
		})
	}
	return out
}
