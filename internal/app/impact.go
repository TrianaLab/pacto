package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/externalcatalog"
	"github.com/trianalab/pacto/v5/pkg/externalid"

	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/graph"
	"github.com/trianalab/pacto/v5/pkg/impact"
	"github.com/trianalab/pacto/v5/pkg/lock"
	"github.com/trianalab/pacto/v5/pkg/logging"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/orgindex"
	"github.com/trianalab/pacto/v5/pkg/otelobserver"
	"github.com/trianalab/pacto/v5/pkg/override"
)

// ImpactOptions configures blast-radius analysis of a change from an old to a new
// contract revision, projected onto a fleet snapshot assembled from Fleet.
type ImpactOptions struct {
	OldPath string
	NewPath string
	// Domain qualifies the changed service when NewPath cannot: a local path
	// names no registry, so a caller that knows the service's fleet domain
	// (an edit of a checkout of ghcr.io/acme/orders) passes ghcr.io/acme.
	// Empty derives the domain from NewPath.
	Domain string
	// NewDirName is the folder name a local NewPath's service.name is
	// inferred from when NewPath is a staged copy of that folder; empty uses
	// NewPath's own folder.
	NewDirName   string
	OldOverrides override.Overrides
	NewOverrides override.Overrides
	// NewContract, when set, is the pacto.yaml text of an unpublished
	// contract: the new revision is OldPath's files with this document
	// (contract.WithDocument), and NewPath reads as OldPath.
	NewContract []byte
	Fleet       FleetOptions
	// IncludeObserved lets observed (runtime) relationships raise consumer
	// confidence when the graph carries them, and surfaces observed-only
	// consumers derived from Traces.
	IncludeObserved bool
	// Traces is optional OTLP/JSON trace data; its observed caller→provider edges
	// corroborate declared consumers and surface shadow (observed-only) ones.
	Traces []byte
	// TargetSnapshotAuto derives a target snapshot from the change's
	// published ref (D8) when Fleet carries no target input: the CLI, a
	// stdio MCP server and pacto ci set it, the dashboard never does.
	TargetSnapshotAuto bool
	// OnResolved is called by [Service.Impact] once both revisions resolve;
	// nil does nothing. The snapshot paths never call it.
	OnResolved func(old, new *contract.Bundle)
	// Acceptances reads the acceptances attached to the consumers a break
	// in the new revision names, and to the direct consumers whose range is
	// unknown, with this process's registry credentials:
	// the CLI, a stdio MCP server and pacto ci set it, the dashboard and an
	// HTTP MCP server never do.
	Acceptances bool
	// Signers verifies acceptances in place of the installation signer
	// policy the fleet's provenance checker reads; nil reads that.
	Signers *delivery.ClassPolicy
	// Getenv reads SOURCE_DATE_EPOCH for the default expiry of an undated
	// break in a checkout; nil reads none.
	Getenv func(string) string
	// Policy is the range policy a BREAKING answer is held to (--policy).
	Policy impact.Policy
	// RunningRegistries are extra registry hosts [Service.ImpactRunning]
	// may pull running revisions from, beyond the hosts of the target
	// snapshots and of an oci:// NewPath.
	RunningRegistries []string
	// unpublished are the services pacto ci reads from repository folders
	// never published: no index can hold them, so none is reported missing.
	unpublished map[fleet.ServiceKey]bool
	// firstVersion, unreadBaselines, running, notInFleet and newRevisionRuns are impact's
	// Options of the same names; only [Service.ImpactRunning] sets them.
	firstVersion    bool
	unreadBaselines []string
	running         bool
	notInFleet      bool
	newRevisionRuns bool
}

// Impact builds a fleet snapshot from the configured sources and analyzes the
// change's blast radius over it (see [Service.ImpactOnSnapshot], with the new
// revision added when no source holds the changed service).
func (s *Service) Impact(ctx context.Context, opts ImpactOptions) (*impact.Result, error) {
	opts.Fleet = opts.Fleet.withoutListings()
	// Resolve the revisions first, so a bad ref fails before a fleet build.
	oldBundle, newBundle, err := s.resolveImpactPair(ctx, opts)
	if err != nil {
		return nil, err
	}
	if opts.OnResolved != nil {
		opts.OnResolved(oldBundle, newBundle)
	}
	opts.Fleet.indexSrc, _ = s.consumerIndex(opts, newBundle)
	opts, look, _ := s.deriveTargetSnapshot(ctx, opts)
	snap, err := s.Fleet(ctx, opts.Fleet)
	if err != nil {
		return nil, fmt.Errorf("build fleet snapshot: %w", err)
	}
	res, err := s.impactOnResolved(ctx, opts, snap, true, oldBundle, newBundle)
	if err != nil {
		return nil, err
	}
	res.Registry = look
	return res, nil
}

// deriveTargetSnapshot adds the change's target snapshot to opts.Fleet when
// opts asks for it and names no target input of its own: the repository
// [Service.findTargetSnapshot] found, or the failing source of a lookup that
// got no answer. It returns where it looked and whether it added anything.
func (s *Service) deriveTargetSnapshot(ctx context.Context, opts ImpactOptions) (ImpactOptions, *impact.RegistryLookup, bool) {
	if !opts.TargetSnapshotAuto || opts.Fleet.hasTargetInput() {
		return opts, nil, false
	}
	found, look, failed := s.findTargetSnapshot(ctx, opts.OldPath, opts.NewPath)
	switch {
	case failed != nil:
		opts.Fleet.extraSources = append(slices.Clone(opts.Fleet.extraSources), failed)
	case found != "":
		opts.Fleet.TargetSnapshot = []string{found}
	default:
		return opts, look, false
	}
	return opts, look, true
}

// ImpactWithSnapshot analyzes a change's blast radius over an ALREADY-BUILT
// snapshot, resolving only the old and new contract revisions. It exists so a
// caller holding a published snapshot (the dashboard's Fleet Manager) can get an
// impact answer bound to that exact snapshot — same snapshotId, same as-of time,
// same completeness — rather than a freshly rebuilt one. opts.Fleet is ignored.
func (s *Service) ImpactWithSnapshot(ctx context.Context, opts ImpactOptions, snap *fleet.FleetSnapshot) (*impact.Result, error) {
	return s.ImpactOnSnapshot(ctx, opts, snap, false)
}

// ImpactOnSnapshot resolves the old and new contract revisions and analyzes the
// change's blast radius over snap.
//
// With addMissing set and no source holding the changed service, the snapshot
// is built again from opts.Fleet with the new revision added as one more
// source. The services that depend on it are then found, where before the
// answer said "no affected consumers" about a service it could not see. Without
// it the answer is bound to snap and says SERVICE_NOT_IN_FLEET; a caller
// answering from a restricted view must pass false, so no unrestricted rebuild
// leaks.
func (s *Service) ImpactOnSnapshot(ctx context.Context, opts ImpactOptions, snap *fleet.FleetSnapshot, addMissing bool) (*impact.Result, error) {
	opts.Fleet = opts.Fleet.withoutListings()
	if opts.NewContract != nil {
		opts.NewPath = opts.OldPath // an unpublished edit lives where the revision it edits does (its domain, its repository)
	}
	oldBundle, newBundle, err := s.resolveImpactPair(ctx, opts)
	if err != nil {
		return nil, err
	}
	var look *impact.RegistryLookup
	if addMissing {
		var derived bool
		if opts, look, derived = s.deriveTargetSnapshot(ctx, opts); derived {
			if snap, err = s.Fleet(ctx, opts.Fleet); err != nil {
				return nil, fmt.Errorf("build fleet snapshot: %w", err)
			}
		}
	}
	res, err := s.impactOnResolved(ctx, opts, snap, addMissing, oldBundle, newBundle)
	if err != nil {
		return nil, err
	}
	res.Registry = look
	return res, nil
}

// impactOnResolved is [Service.ImpactOnSnapshot] with the revisions resolved.
func (s *Service) impactOnResolved(ctx context.Context, opts ImpactOptions, snap *fleet.FleetSnapshot, addMissing bool, oldBundle, newBundle *contract.Bundle) (*impact.Result, error) {
	p, err := s.prepareImpact(ctx, opts, snap, addMissing, newBundle)
	if err != nil {
		return nil, err
	}
	return s.analyzePrepared(ctx, p, oldBundle, newBundle)
}

// preparedImpact is the snapshot a change is analysed over, with the options
// and index answer that built it.
type preparedImpact struct {
	opts    ImpactOptions
	snap    *fleet.FleetSnapshot
	skipped impact.ConsumerIndex
	added   bool
}

// prepareImpact settles the changed service's domain and, with addMissing
// and no index source from the caller, adds the organization index
// (Decision 12): one rebuild carries the index and, when no source holds the
// changed service, the new revision. It reads opts.OldPath only through its
// repository, so revisions of one repository share the answer.
func (s *Service) prepareImpact(ctx context.Context, opts ImpactOptions, snap *fleet.FleetSnapshot, addMissing bool, newBundle *contract.Bundle) (preparedImpact, error) {
	var skipped impact.ConsumerIndex
	created := false
	if opts.Fleet.indexSrc == nil && addMissing {
		opts.Fleet.indexSrc, skipped = s.consumerIndex(opts, newBundle)
		created = opts.Fleet.indexSrc != nil
	}
	name := newBundle.Contract.Service.Name
	domain := opts.domain(snap, name)
	opts.Domain = domain
	// A source holding the service in the default domain is analysed, and
	// the index consumers name the published one: they would never reach the
	// answer, so the index is dropped (and the snapshot rebuilt without it).
	dropped := false
	if src := opts.Fleet.indexSrc; src != nil && src.provider.Key != fleet.NewServiceKeyDomain(domain, name) {
		opts.Fleet.indexSrc, created, dropped = nil, false, true
		skipped = impact.ConsumerIndex{Status: impact.IndexSkipped, Completeness: fleet.CompletenessEmpty,
			Reason: "a local source holds " + name + ", so its local consumers are read; the index names consumers of " + src.provider.Repo}
	}
	// An inferred contract is never a fleet service, so it is never added as one.
	_, inferred := contract.InferredRef(opts.NewPath)
	// The rebuild reads no whole index (withoutListings), so a service only
	// it held is missing there too.
	held := snap.Services[fleet.NewServiceKeyDomain(domain, name)]
	added := addMissing && !inferred && (held == nil || (created || dropped) && onlyWholeIndex(held))
	if added || created || dropped {
		var err error
		if snap, err = s.Fleet(ctx, withNewRevision(opts, newBundle, added)); err != nil {
			return preparedImpact{}, fmt.Errorf("build fleet snapshot: %w", err)
		}
	}
	return preparedImpact{opts: opts, snap: snap, skipped: skipped, added: added}, nil
}

// onlyWholeIndex reports whether the whole-index source alone holds svc.
func onlyWholeIndex(svc *fleet.ServiceRecord) bool {
	return len(svc.Sources) > 0 && !slices.ContainsFunc(svc.Sources, func(id string) bool { return id != wholeIndexSourceID })
}

// analyzePrepared analyses the change over p.
func (s *Service) analyzePrepared(ctx context.Context, p preparedImpact, oldBundle, newBundle *contract.Bundle) (*impact.Result, error) {
	ix, indexed := p.opts.Fleet.indexSrc.result(p.skipped)
	if listed := indexed; listed != nil && len(p.opts.unpublished) > 0 {
		indexed = func(k fleet.ServiceKey) bool { return listed(k) || p.opts.unpublished[k] }
	}
	res, err := s.analyzeImpact(ctx, p.opts, p.snap, oldBundle, newBundle, ix, indexed)
	if err != nil {
		return nil, err
	}
	res.NewRevisionAdded = p.added
	return res, nil
}

// withNewRevision is opts.Fleet with the new revision as one more source
// when add is set.
func withNewRevision(opts ImpactOptions, newBundle *contract.Bundle, add bool) FleetOptions {
	withNew := opts.Fleet
	if !add {
		return withNew
	}
	rev := fleet.RawRevision{Bundle: newBundle, Domain: opts.Domain, RequestedRef: opts.NewPath}
	// The content digest the local source gives its bundles, so the added
	// revision has the same identity it would have had from --local.
	if h, err := lock.HashFS(contract.WithoutInferredRecord(newBundle.FS)); err == nil {
		rev.Digest = h
	}
	withNew.extraSources = append(slices.Clone(opts.Fleet.extraSources), fleet.NewMemorySource("new-revision", "argument", &fleet.Collection{
		Revisions: []fleet.RawRevision{rev},
	}))
	return withNew
}

// consumerIndex is the organization index source of a change, pure: none
// for a pair of local folders (nothing to derive it from, nothing printed)
// or an HTTP server (IndexNever),
// skipped with a reason for --index none or a --root list, else a source
// reading the candidates of the provider's repository.
func (s *Service) consumerIndex(opts ImpactOptions, newBundle *contract.Bundle) (*indexSource, impact.ConsumerIndex) {
	providerRepo := cmp.Or(ociRepo(opts.OldPath), ociRepo(opts.NewPath))
	skipped := func(reason string) impact.ConsumerIndex {
		return impact.ConsumerIndex{Status: impact.IndexSkipped, Completeness: fleet.CompletenessEmpty, Reason: reason}
	}
	switch {
	case providerRepo == "" || opts.Fleet.Index == IndexNever:
		return nil, impact.ConsumerIndex{}
	case opts.Fleet.Index == IndexNone:
		return nil, skipped("--index none")
	case opts.Fleet.Index == "" && len(opts.Fleet.CatalogRoots) > 0:
		return nil, skipped("--root names the consumers")
	}
	domain := cmp.Or(opts.Domain, revisionDomain(opts.NewPath), revisionDomain(opts.OldPath))
	return &indexSource{
		svc:        s,
		candidates: indexCandidates(opts.Fleet.Index, providerRepo),
		provider:   orgindex.Provider{Repo: providerRepo, Key: fleet.NewServiceKeyDomain(domain, newBundle.Contract.Service.Name)},
	}, impact.ConsumerIndex{}
}

// ociRepo is the repository an oci:// reference names, "" for anything else.
func ociRepo(ref string) string {
	parsed := graph.ParseDependencyRef(ref)
	if !parsed.IsOCI() {
		return ""
	}
	return contract.OCIRepository(parsed.Location)
}

// domain is the changed service's fleet domain: Domain when set, else the
// domain of the reference that resolved the new revision. A local new
// revision of a published old one (oci://ghcr.io/acme/ledger:2.3.0
// ./services/ledger) takes the old ref's domain when no source holds the
// service in the default domain and a target snapshot or the organization
// index is read (their consumers name the published domain) or a source
// holds the service in that domain (a published --root), so local
// consumers (--local, --root) keep resolving it (Decision 14).
func (o ImpactOptions) domain(snap *fleet.FleetSnapshot, name string) string {
	if o.Domain != "" {
		return o.Domain
	}
	if d := revisionDomain(o.NewPath); d != "" {
		return d
	}
	old := revisionDomain(o.OldPath)
	if snap.Services[fleet.NewServiceKeyDomain("", name)] == nil &&
		(len(o.Fleet.TargetSnapshot) > 0 || o.Fleet.indexSrc != nil || snap.Services[fleet.NewServiceKeyDomain(old, name)] != nil) {
		return old
	}
	return ""
}

func (s *Service) resolveImpactPair(ctx context.Context, opts ImpactOptions) (oldBundle, newBundle *contract.Bundle, err error) {
	logging.LoggerFromContext(ctx).Debug("resolving old revision", "path", opts.OldPath)
	if oldBundle, err = s.resolveBundleWithOverrides(ctx, opts.OldPath, opts.OldOverrides); err != nil {
		return nil, nil, fmt.Errorf("old revision: %w", err)
	}
	if opts.NewContract != nil {
		if newBundle, err = contract.WithDocument(oldBundle, opts.NewContract); err != nil {
			return nil, nil, fmt.Errorf("new revision: %w", err)
		}
	} else if newBundle, err = s.resolveNewRevision(ctx, opts); err != nil {
		return nil, nil, err
	}
	return oldBundle, newBundle, nil
}

// resolveNewRevision resolves opts.NewPath with opts.NewOverrides.
func (s *Service) resolveNewRevision(ctx context.Context, opts ImpactOptions) (newBundle *contract.Bundle, err error) {
	logging.LoggerFromContext(ctx).Debug("resolving new revision", "path", opts.NewPath)
	if opts.NewDirName != "" && !graph.ParseDependencyRef(opts.NewPath).IsOCI() {
		var cat *externalcatalog.Catalog
		if cat, err = s.completionCatalog(ctx); err == nil {
			newBundle, err = loadLocalBundleNamed(graph.ParseDependencyRef(opts.NewPath).Location, opts.NewDirName, opts.NewOverrides, contract.InferredInputs{}, cat)
			err = readIncomplete(ctx, err)
		}
	} else {
		newBundle, err = s.resolveBundleWithOverrides(ctx, opts.NewPath, opts.NewOverrides)
	}
	if err != nil {
		return nil, fmt.Errorf("new revision: %w", err)
	}
	return newBundle, nil
}

func (s *Service) analyzeImpact(ctx context.Context, opts ImpactOptions, snap *fleet.FleetSnapshot, oldBundle, newBundle *contract.Bundle, ix *impact.ConsumerIndex, indexed func(fleet.ServiceKey) bool) (*impact.Result, error) {
	err := refuseHidden(snap, opts.Domain, opts.OldPath, oldBundle.Contract, opts.NewPath, newBundle.Contract)
	if err != nil {
		return nil, err
	}
	observed, err := observedEdgesFromTraces(opts.Traces)
	if err != nil {
		return nil, fmt.Errorf("parse traces: %w", err)
	}
	breaks := s.breakInput(ctx, opts, newBundle, snap)
	res := impact.Analyze(ctx, oldBundle.Contract, newBundle.Contract, oldBundle.FS, newBundle.FS, snap,
		impact.Options{
			// Domain-qualify the changed service from its new reference so impact is
			// isolated across domains (a local path yields the default domain).
			Domain:           opts.Domain,
			IncludeObserved:  opts.IncludeObserved,
			ObservedEdges:    observed,
			NameInferredFrom: nameInferredFrom(oldBundle, newBundle),
			InferredProvider: inferredProvider(snap, opts.NewPath, fleet.NewServiceKeyDomain(opts.Domain, newBundle.Contract.Service.Name), newBundle.Contract.Service.Version),
			Index:            ix,
			Indexed:          indexed,
			Breaks:           breaks,
			Acceptances:      s.impactAcceptances(ctx, opts, snap, breaks),
			Policy:           opts.Policy,
			FirstVersion:     opts.firstVersion,
			UnreadBaselines:  opts.unreadBaselines,
			Running:          opts.running,
			NotInFleet:       opts.notInFleet,
			NewRevisionRuns:  opts.newRevisionRuns,
		})
	res.TargetSnapshots = targetSnapshotStates(snap)
	notePublicGood(opts, res)
	return res, nil
}

// notePublicGood says when res counts a signed acceptance (a break a person
// accepted, or a range an acceptance made known) judged with public-good
// issuers because no installation signer policy was read.
func notePublicGood(opts ImpactOptions, res *impact.Result) {
	counted := res.Ranges != nil && res.Ranges.Accepted > 0 ||
		slices.ContainsFunc(res.Consumers, func(c impact.AffectedConsumer) bool { return c.Break != nil && c.Break.By != "" })
	if opts.Acceptances && impactTrust(opts) == nil && counted {
		res.Notes = append(res.Notes, publicGoodNote)
	}
}

// inferredProvider is impact's Options.InferredProvider for a new revision
// read from newPath as version of the service key: the external identity
// when newPath is under pacto-inferred (the location only, so a
// claimed contract that keeps service.external or a surface elsewhere is
// judged), else key's name when only this installation's operator signed that
// revision in snap, else "".
func inferredProvider(snap *fleet.FleetSnapshot, newPath string, key fleet.ServiceKey, version string) string {
	if id, ok := contract.InferredRef(newPath); ok {
		return id
	}
	s := snap.Services[key]
	if s == nil {
		return ""
	}
	for _, rk := range s.Revisions {
		if r := snap.Revisions[rk]; r != nil && r.Version == version && r.Provenance != nil && r.Provenance.Signature.Source == fleet.SignatureSourceOperator {
			return s.Name
		}
	}
	return ""
}

// nameInferredFrom is where the new, else the old, revision's service.name
// was inferred from; empty when both declare it.
func nameInferredFrom(oldBundle, newBundle *contract.Bundle) string {
	for _, b := range []*contract.Bundle{newBundle, oldBundle} {
		if inf, ok := b.NameInferred(); ok {
			return inf.Source
		}
	}
	return ""
}

// ImpactEventOptions configures a what-if about one fleet service: it
// becomes unavailable, is removed or a revision of it regressed.
type ImpactEventOptions struct {
	Event impact.Event
	Fleet FleetOptions
	// Traces is optional OTLP/JSON trace data whose callers join the answer.
	// An event answer always reads observed callers, so there is no opt-in.
	Traces []byte
	// ReadRegression reads the delivery evidence for a regressed event with
	// the caller's own identity. It is called with the event whose service is
	// already resolved to its fleet key, so a bare name reads the Stages of
	// its domain; nil reads none.
	ReadRegression func(ctx context.Context, ev impact.Event) *impact.Regression
}

// ErrTracesWithExternal refuses a trace file with an external subject: the
// external answer never reads it.
var ErrTracesWithExternal = errors.New("traces are read for service events; an external answer reads the observed egress of the fleet's own sources")

// ImpactEvent builds a fleet snapshot from the configured sources and
// answers the event over it (see [Service.ImpactEventOnSnapshot]).
func (s *Service) ImpactEvent(ctx context.Context, opts ImpactEventOptions) (*impact.Result, error) {
	opts.Fleet = opts.Fleet.withoutListings()
	snap, err := s.Fleet(ctx, opts.Fleet)
	if err != nil {
		return nil, fmt.Errorf("build fleet snapshot: %w", err)
	}
	return s.ImpactEventOnSnapshot(ctx, opts, snap)
}

// ImpactEventOnSnapshot answers the event over snap, an already-built
// snapshot (the one on screen, or the caller's view). opts.Fleet is ignored.
// A bare service name resolves to the one service of that name; a name
// several domains share is refused with their keys, a name the snapshot
// does not hold answers SERVICE_NOT_IN_FLEET, and the key of a replaced
// inferred service answers for its successor with SUBJECT_REPLACED.
func (s *Service) ImpactEventOnSnapshot(ctx context.Context, opts ImpactEventOptions, snap *fleet.FleetSnapshot) (*impact.Result, error) {
	if opts.Event.External != "" && len(opts.Traces) > 0 {
		return nil, ErrTracesWithExternal
	}
	observed, err := observedEdgesFromTraces(opts.Traces)
	if err != nil {
		return nil, fmt.Errorf("parse traces: %w", err)
	}
	ev := opts.Event
	if ev.Service != "" { // an offering event names none: impact resolves its providers
		if view, err := fleet.NewQuery(snap).GetService(ev.Service); err == nil && view.ReplacedFrom != nil {
			// The old key of a replaced inferred service: impact follows it
			// itself and adds SUBJECT_REPLACED, never renaming it silently.
			ev.Service = string(view.ReplacedFrom.From)
		} else if err == nil {
			ev.Service = string(view.Service.Key)
		} else if amb := (*fleet.AmbiguousError)(nil); errors.As(err, &amb) {
			return nil, err
		}
	}
	var reg *impact.Regression
	if ev.Kind == impact.EventRegressed && opts.ReadRegression != nil {
		reg = opts.ReadRegression(ctx, ev)
	}
	res := impact.Analyze(ctx, nil, nil, nil, nil, snap, impact.Options{
		Event: &ev, ObservedEdges: observed, Regression: reg,
	})
	res.TargetSnapshots = targetSnapshotStates(snap)
	return res, nil
}

// ParseEventFlag reads the value of an event flag of `pacto impact`: a fleet
// service key, and for regressed the revision after the last "@". For
// unavailable and removed, offering:<name> names every provider of an offering.
// For changed and unavailable, external:<identity> names an external system.
func ParseEventFlag(kind, value string) (impact.Event, error) {
	if id, ok := strings.CutPrefix(value, fleet.ExternalSubjectPrefix); ok {
		return parseExternalEvent(kind, id)
	}
	ev := impact.Event{Kind: kind, Service: value}
	name, offering := strings.CutPrefix(value, offeringPrefix)
	switch kind {
	case impact.EventChanged:
		return impact.Event{}, errors.New("--changed takes external:<identity>; a change to a service of your own is pacto impact <old> <new>")
	case impact.EventRegressed:
		if offering {
			return impact.Event{}, errors.New("--regressed names one service: a regression belongs to one revision")
		}
		i := strings.LastIndex(value, "@")
		if i <= 0 || i == len(value)-1 {
			return impact.Event{}, fmt.Errorf("--regressed takes <service>@<revision>, got %q", value)
		}
		ev.Service, ev.Revision = value[:i], value[i+1:]
	case impact.EventUnavailable, impact.EventRemoved:
		if offering {
			if name == "" || strings.Contains(name, "@") {
				return impact.Event{}, fmt.Errorf("--%s offering: takes an offering name, got %q", kind, value)
			}
			return impact.Event{Kind: kind, Offering: name}, nil
		}
		if value == "" || strings.Contains(value, "@") {
			return impact.Event{}, fmt.Errorf("--%s takes a service key, got %q", kind, value)
		}
	default:
		return impact.Event{}, fmt.Errorf("unknown event %q: use unavailable, removed, regressed or changed", kind)
	}
	return ev, nil
}

// parseExternalEvent reads the identity of an external:<identity> event flag
// value as written: identities are canonical lower-case, so one Pacto would
// have to rewrite is refused.
func parseExternalEvent(kind, id string) (impact.Event, error) {
	switch kind {
	case impact.EventChanged, impact.EventUnavailable:
	case impact.EventRemoved, impact.EventRegressed:
		return impact.Event{}, errors.New("an external system is not yours to remove or regress; ask --unavailable or --changed")
	default:
		return impact.Event{}, fmt.Errorf("unknown event %q: use unavailable or changed for an external system", kind)
	}
	if _, err := externalid.Parse(id); err != nil {
		return impact.Event{}, fmt.Errorf("%w; find its identity with pacto fleet search", err)
	}
	return impact.Event{Kind: kind, External: id}, nil
}

// offeringPrefix marks an event flag value that names an offering.
const offeringPrefix = "offering:"

// refuseHidden keeps a raw-ref impact request from reading a service the
// caller's permissions hide. The refs resolve with this process's registry
// credentials, so on a snapshot narrowed to the caller (it carries
// HIDDEN_BY_PERMISSIONS) both sides must be services the caller can see: the
// old contract leaks through the diff values as much as the new one. A service
// the narrowed snapshot does not hold reads as not found, so a refusal says
// nothing about whether it exists. A local ref names no registry: it is keyed
// in domain, the one the caller placed the service in (an edit of a published
// revision is planned in a folder of its own).
func refuseHidden(snap *fleet.FleetSnapshot, domain, oldRef string, oldC *contract.Contract,
	newRef string, newC *contract.Contract) error {
	if snap == nil || !slices.ContainsFunc(snap.Limitations, func(l fleet.Limitation) bool {
		return l.Code == fleet.LimitationHiddenByPermissions
	}) {
		return nil
	}
	for _, side := range []struct {
		ref string
		c   *contract.Contract
	}{{oldRef, oldC}, {newRef, newC}} {
		if side.c == nil || snap.Services[fleet.NewServiceKeyDomain(cmp.Or(revisionDomain(side.ref), domain),
			side.c.Service.Name)] == nil {
			return &oci.ArtifactNotFoundError{Ref: side.ref}
		}
	}
	return nil
}

// observedEdgesFromTraces derives impact observed edges from OTLP/JSON trace
// data. Empty input yields no edges (declared-only analysis).
func observedEdgesFromTraces(data []byte) ([]impact.ObservedEdge, error) {
	if len(data) == 0 {
		return nil, nil
	}
	td, err := otelobserver.ParseTraces(data)
	if err != nil {
		return nil, err
	}
	edges := otelobserver.DependencyEdges(td)
	out := make([]impact.ObservedEdge, 0, len(edges))
	for _, e := range edges {
		edge := impact.ObservedEdge{Consumer: e.From, Provider: e.To, Count: e.Count}
		if !e.LastSeen.IsZero() {
			edge.LastSeen = &e.LastSeen
		}
		out = append(out, edge)
	}
	return out, nil
}

// revisionDomain derives the impact domain from the reference that resolved the
// new revision, using the SAME classifier that loaded it. fleetsrc.OciDomain
// alone treats only "." "/" and "~" as local, while graph.ParseDependencyRef —
// which actually resolves the bundle — treats only "oci://" as remote. A bare
// multi-segment relative path or a file:// URL therefore loaded locally but was
// keyed under an invented OCI domain, so the domain-qualified identity never
// joined the fleet and every consumer silently went missing.
func revisionDomain(ref string) string {
	parsed := graph.ParseDependencyRef(ref)
	if parsed.IsLocal() {
		return ""
	}
	return contract.OCIDomain(parsed.Location)
}
