package impact

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/diff"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// Product-impact bounds. Every list in a [Product] is bounded; consumers are
// pageable.
const (
	DefaultProductConsumers = 100
	MaxProductConsumers     = 500
	MaxProductPath          = 50
	MaxProductOwners        = 200
	MaxProductActiveTargets = 200
	MaxProductTemplates     = 200
	// MaxProductLimitations bounded the limitations preview.
	//
	// Deprecated: the analysis now caps limitations at [fleet.MaxMetaLimitations].
	MaxProductLimitations = fleet.MaxMetaLimitations
	// MaxProductChanges bounds the field-level change list. MaxChangeValueRunes
	// bounds EACH rendered value, so one changed OpenAPI schema cannot make the
	// answer unbounded; both truncations are reported rather than silent.
	MaxProductChanges   = 300
	MaxChangeValueRunes = 400
	// MaxHighlights bounds [ConsumersPage.Highlights].
	MaxHighlights = 8
	// MaxProductConsumerTargets bounds [ProductConsumer.Targets].
	MaxProductConsumerTargets = 20
)

// ProductConsumer is an affected consumer with route-neutral references and a
// bounded path.
type ProductConsumer struct {
	Service              fleet.EntityRef   `json:"service"`
	Path                 []fleet.EntityRef `json:"path"`
	PathTotal            int               `json:"pathTotal"`
	PathTruncated        bool              `json:"pathTruncated"`
	Depth                int               `json:"depth"`
	Direct               bool              `json:"direct"`
	Confidence           string            `json:"confidence"`
	CompatibilityVerdict string            `json:"compatibilityVerdict"`
	Owner                string            `json:"owner,omitempty"`
	// Note qualifies the verdict, as [AffectedConsumer.Note] does.
	Note string `json:"note,omitempty"`
	// Unmet lists the guarantees the consumer requires that the new revision
	// refuses, as [AffectedConsumer.Unmet] does.
	Unmet []contract.Mismatch `json:"unmet,omitempty"`
	// Compatibility is the version range the consumer declared for the changed
	// service, as written. Empty when it declared none (an inferred or observed-only
	// consumer).
	Compatibility string `json:"compatibility,omitempty"`
	// Blocking is true when this consumer is one of the reasons the release gate is
	// blocked: the change is BREAKING, the consumer does not accept the new version
	// or requires a guarantee it does not meet, and it runs on a known target.
	Blocking bool `json:"blocking,omitempty"`
	// Provenance, Via, Required, Uncontracted and Evidence are the consumer's
	// [AffectedConsumer] facts.
	Provenance   string     `json:"provenance" doc:"Where the consumer is known from: declared, observed, declared+observed or inferred"`
	Via          []string   `json:"via,omitempty" doc:"The edge types that make this service a consumer: dependency, configuration_reference, policy_reference, observed or inferred (named by the consumer's inferred record, never with a known verdict)"`
	Required     bool       `json:"required,omitempty" doc:"The consumer declares its dependency on the changed service as required"`
	Uncontracted bool       `json:"uncontracted,omitempty" doc:"A runtime caller no contract describes: its service reference names no page"`
	Evidence     []Evidence `json:"evidence,omitempty" doc:"The facts behind this consumer and their age, newest first"`
	// Targets are the targets the consumer was reported on, bounded to
	// MaxProductConsumerTargets; TargetsTotal counts them all. StaleTargets
	// names the listed ones whose evidence is not current: of those it is
	// never said that the consumer runs there.
	Targets      []fleet.EntityRef `json:"targets,omitempty" doc:"The targets the consumer was reported on, at most 20; staleTargets names those whose evidence is not current"`
	TargetsTotal int               `json:"targetsTotal,omitempty" doc:"How many targets the consumer was reported on, including those beyond the bound"`
	StaleTargets []string          `json:"staleTargets,omitempty" doc:"The keys of the listed targets whose evidence is older than 24h before asOf, has no time, is marked stale by its source, is missing from the snapshot or sits on a cluster Pacto cannot see right now"`
	// Unseen is true when the consumer runs on a cluster Pacto cannot see right
	// now: its outcome is unknown where its range alone would read compatible.
	Unseen bool `json:"unseen,omitempty" doc:"The consumer runs on a cluster Pacto cannot see right now (its sources are stale or unavailable), so a range that accepts the change counts as unknown"`
	// placements are the named clusters the consumer runs on, over every target.
	placements []placement
	// Clusters are the ids of the clusters the consumer's targets run in,
	// as [AffectedConsumer.Clusters]; names are in the meta's clusters.
	Clusters []string `json:"clusters,omitempty" doc:"The ids of the clusters this consumer's targets run in; names and status are in meta.clusters. Absent with one cluster"`
	// OwnerKey and OwnerRef name the owner canonically; Owner is its label.
	OwnerKey string           `json:"ownerKey,omitempty" doc:"The canonical owner key (for example team:shop); owner is the display label"`
	OwnerRef *fleet.EntityRef `json:"ownerRef,omitempty" doc:"A reference to the owner's page"`
	// Effect, Resources and ResourcesTotal are the consumer's event facts, as
	// [AffectedConsumer] carries them.
	Effect         string                     `json:"effect,omitempty" enum:"breaks,may-degrade,attention,unknown" doc:"What the event does to this consumer: breaks, may-degrade, attention (an external system it uses changed) or unknown"`
	Resources      []fleet.ProvisioningStatus `json:"resources,omitempty" doc:"What this consumer asked the removed service for, one provisioning status per environment, at most 20"`
	ResourcesTotal int                        `json:"resourcesTotal,omitempty" doc:"How many provisioning statuses there are, including those beyond the bound"`
	// Break is where an announced break stands for this consumer, as
	// [AffectedConsumer.Break].
	Break *BreakState `json:"break,omitempty" doc:"Where the break the new revision announces for this consumer stands: announced, accepted (it never blocks) or expired"`
	// Sources and Client are an external answer's facts, as
	// [AffectedConsumer] carries them.
	Sources []string              `json:"sources,omitempty" enum:"declared,observed,inferred,pod-spec,repository" doc:"For an external answer: where each use of the external system was seen; inferred is a call seen from an inferred service"`
	Client  *fleet.ExternalClient `json:"client,omitempty" doc:"For an external answer: the client library and major the consumer's inferred record names; absent when none names a major"`
}

// placement is one named cluster a consumer runs on and whether Pacto can see it.
type placement struct {
	cluster string
	unseen  bool
}

// MaxClusterTallies bounds [ConsumersPage.ByCluster].
const MaxClusterTallies = 8

// ClusterTally is one cluster's share of the affected consumers: every consumer
// that runs there once, by its outcome on that cluster.
type ClusterTally struct {
	Cluster   string        `json:"cluster" doc:"The cluster's display name; never an identity"`
	Unseen    bool          `json:"unseen,omitempty" doc:"Pacto cannot see this cluster right now: a consumer there whose range accepts the change counts as unknown"`
	Consumers int           `json:"consumers" doc:"The consumers that run on this cluster"`
	ByOutcome []TallyBucket `json:"byOutcome" doc:"Those consumers by their outcome on this cluster, only the outcomes some consumer has"`
}

// TallyBucket is one bucket of a COMPLETE consumer distribution: a canonical
// dimension value and how many of the impact's consumers carry it.
type TallyBucket struct {
	Key   string `json:"key"`
	Count int    `json:"count"`
}

// ConsumersPage is a stable, offset-paged consumer answer. Items are ordered by
// outcome (incompatible, unknown, compatible, unclassified), the highlighted
// consumers first within each outcome in their ranked order, then by key.
type ConsumersPage struct {
	Total int `json:"total"`
	// Outcome is the outcome Items are filtered to, when the caller asked for one.
	Outcome string `json:"outcome,omitempty"`
	// Matching counts the consumers Items page over: Total, or the consumers whose
	// outcome is Outcome when the page is filtered. Every tally still covers Total.
	Matching   int               `json:"matching"`
	Count      int               `json:"count"`
	Limit      int               `json:"limit"`
	Offset     int               `json:"offset"`
	Truncated  bool              `json:"truncated"`
	NextOffset *int              `json:"nextOffset,omitempty"`
	Items      []ProductConsumer `json:"items"`
	// ByVerdict and ByConfidence are computed over EVERY consumer, not over Items.
	// They are what a chart must be drawn from: Items is one page, so counting it
	// would present "the first 50 consumers" as the blast radius.
	ByVerdict    []TallyBucket `json:"byVerdict"`
	ByConfidence []TallyBucket `json:"byConfidence"`
	// Refused counts, over EVERY consumer, those the new revision leaves with
	// a guarantee they require unmet. They break whatever their verdict, which
	// judges only the range.
	Refused int `json:"refused"`
	// Highlights are at most MaxHighlights direct consumers, ranked over every
	// consumer (blocking, other incompatible or refused, unknown, compatible, then
	// key). They are identical on every page, so a drawing of them never depends on
	// which page of Items is loaded.
	Highlights []ProductConsumer `json:"highlights"`
	// Direct counts every direct consumer, not only this page's.
	Direct int `json:"direct"`
	// DirectByOutcome counts the direct consumers by outcome, as byOutcome
	// counts every consumer: the source of "N of M callers are
	// incompatible", so the sentence never counts a page.
	DirectByOutcome []TallyBucket `json:"directByOutcome" doc:"The direct consumers (the callers) by outcome, over every page; its counts sum to direct"`
	// DirectIncompatible counts the direct consumers the change breaks (outcome
	// breaks or incompatible), over every page: the "N of M callers are
	// incompatible" figure, computed here once so no surface sums buckets.
	DirectIncompatible int `json:"directIncompatible" doc:"The direct consumers (the callers) the change breaks, outcome breaks or incompatible, over every page"`
	// Hidden counts the direct consumers this viewer may not see. They are in
	// neither Items nor Total, and are never named.
	Hidden int `json:"hidden"`
	// Unseen counts the consumers whose range accepts the change but that run on
	// a cluster Pacto cannot see right now: byOutcome counts them unknown.
	Unseen int `json:"unseen" doc:"The consumers whose range accepts the change that byOutcome counts unknown because they run on a cluster Pacto cannot see right now"`
	// MaxDepth is the most hops from the changed service to a consumer.
	MaxDepth int `json:"maxDepth,omitempty" doc:"The most hops from the changed service to any consumer; 1 when every consumer calls it directly"`
	// ByCluster counts EVERY consumer once per named cluster it runs on, worst
	// first, bounded to MaxClusterTallies; ClustersBeyond counts the rest.
	ByCluster      []ClusterTally `json:"byCluster,omitempty" doc:"The consumers by the named cluster they run on and their outcome there, worst first, at most 8"`
	ClustersBeyond int            `json:"clustersBeyond,omitempty" doc:"The named clusters past byCluster's bound"`
	// ConsumerTallies (byOutcome, byOwner and the owners outside the ranking) cover
	// EVERY consumer, like ByVerdict.
	ConsumerTallies
}

// ProductChange is one field-level semantic difference between the two revisions,
// rendered for display. Values are STRINGS (not `any`): a change can carry a whole
// OpenAPI schema, so it is rendered and bounded here rather than shipped as an
// unbounded, untyped payload the client would have to format.
type ProductChange struct {
	Path           string `json:"path"`
	Type           string `json:"type"`
	Classification string `json:"classification"`
	Reason         string `json:"reason,omitempty"`
	OldValue       string `json:"oldValue,omitempty"`
	NewValue       string `json:"newValue,omitempty"`
	OldTruncated   bool   `json:"oldTruncated,omitempty"`
	NewTruncated   bool   `json:"newTruncated,omitempty"`
}

// ChangesPreview is the bounded field-level diff, ordered breaking first. Total
// counts EVERY change found, so a truncated preview never reads as the complete
// set.
type ChangesPreview struct {
	Total       int             `json:"total"`
	Count       int             `json:"count"`
	Truncated   bool            `json:"truncated"`
	Breaking    int             `json:"breaking"`
	Potential   int             `json:"potential"`
	NonBreaking int             `json:"nonBreaking"`
	Items       []ProductChange `json:"items"`
}

// Product is the bounded, snapshot-anchored impact answer between two canonical
// revisions of one service: route-neutral references for the changed service,
// revisions, consumers, path steps, owners and active targets, every list
// bounded. A host adds its own navigation on top. SnapshotMatch is true ONLY on a
// success, which means BOTH the graph snapshot matched AND the old/new content
// analyzed was the exact immutable content the canonical revisions name.
type Product struct {
	Meta           fleet.ProductMeta        `json:"meta"`
	SnapshotID     string                   `json:"snapshotId"`
	SnapshotMatch  bool                     `json:"snapshotMatch"`
	Service        fleet.EntityRef          `json:"service"`
	OldRevision    *fleet.EntityRef         `json:"oldRevision,omitempty"`
	NewRevision    *fleet.EntityRef         `json:"newRevision,omitempty"`
	Classification string                   `json:"classification"`
	Changes        ChangesPreview           `json:"changes"`
	Consumers      ConsumersPage            `json:"consumers"`
	Owners         fleet.RefPreview         `json:"owners"`
	ActiveTargets  fleet.RefPreview         `json:"activeTargets"`
	Limitations    fleet.LimitationsPreview `json:"limitations"`
	// Templates are the golden paths that reference the changed service's
	// policy, as [Result.Templates]: listed to review, never consumers.
	Templates fleet.RefPreview `json:"templates" doc:"The golden paths that reference the changed service's policy: they run nowhere, so they never hold the gate. Review each"`
	// Offering and Providers name the offering of an offering event and its
	// visible providers, each with its owner; Service is then the offering's
	// own reference.
	Offering  *fleet.EntityRef  `json:"offering,omitempty" doc:"The platform offering an offering event is about; service is then the same offering reference"`
	Providers []fleet.EntityRef `json:"providers,omitempty" doc:"The services that provide the offering of an offering event, each with its owner"`
	// External and Pin are an external event's subject and range-pin YAML,
	// as [Result.External] and [Result.Pin]; Service is then the external's
	// own reference.
	External *ExternalSubject `json:"external,omitempty" doc:"The external system an external event is about; service is then the same external reference"`
	Pin      string           `json:"pin,omitempty" doc:"YAML that pins a range on the external system's inferred contract for a consumer that pins none, or declares the external system when no inferred contract exists"`
	// ChangedOwner is the changed service's own owner.
	ChangedOwner *fleet.EntityRef `json:"changedOwner,omitempty" doc:"A reference to the changed service's owner"`
	// Gate and GateReason are the release gate of the analysis, as
	// [Result.Gate] and [Result.GateReason].
	Gate       string `json:"gate" enum:"blocked,unverified,clear"`
	GateReason string `json:"gateReason"`
	// Event and Regression are the what-if and the delivery evidence of an
	// event answer, as [Result.Event] and [Result.Regression].
	Event      *Event               `json:"event,omitempty" doc:"The what-if this answer is about; absent for a contract change"`
	Regression []RegressionEvidence `json:"regression,omitempty" doc:"The delivery evidence about a regressed revision, at most 50"`
	// Ranges and Notes are the answer's range coverage and informational
	// notes, as [Result.Ranges] and [Result.Notes].
	Ranges *RangeCoverage `json:"ranges,omitempty" doc:"How many direct consumers declare a compatibility range or accepted one, and which ranges stay unknown; absent on an event answer"`
	Notes  []string       `json:"notes,omitempty" doc:"Informational notes, such as a range policy set to warn; never a limitation"`
	// Advisories are the answer's possible breaks on inferred interfaces, as
	// [Result.Advisories].
	Advisories []InferredAdvisory `json:"advisories,omitempty" doc:"Possible breaks on interfaces only pacto.inferred.yaml names: advisory, never part of the classification. A non-BREAKING answer with one reads unverified; it never blocks or clears"`
	// Portability is the answer's portability section, as [Result.Portability].
	Portability *PortabilityImpact `json:"portability,omitempty" doc:"What the change does to consumer portability: the adapters an implementing offering rebinds with the live resources they hold, the consumers it leaves non-portable or reaches, or the canonical offering a retired offering's consumers move to"`
}

// ProductRevisions looks up both revisions, requires them to exist and to belong
// to the same logical service, and (when serviceKey is given) requires it to match
// that service exactly. It returns the verified service key and the two revision
// records so labels come from records, never reconstructed from strings.
func ProductRevisions(snap *fleet.FleetSnapshot, serviceKey, fromKey, toKey string) (fleet.ServiceKey, *fleet.ContractRevision, *fleet.ContractRevision, error) {
	from := snap.Revisions[fleet.RevisionKey(fromKey)]
	if from == nil {
		return "", nil, nil, errors.New("no revision with this fromRevisionKey in the published snapshot")
	}
	to := snap.Revisions[fleet.RevisionKey(toKey)]
	if to == nil {
		return "", nil, nil, errors.New("no revision with this toRevisionKey in the published snapshot")
	}
	if from.ServiceKey != to.ServiceKey {
		return "", nil, nil, fmt.Errorf("the two revisions belong to different services (%s vs %s)", from.ServiceKey, to.ServiceKey)
	}
	if serviceKey != "" && fleet.ServiceKey(serviceKey) != from.ServiceKey {
		return "", nil, nil, fmt.Errorf("serviceKey %q does not match the revisions' service %q", serviceKey, from.ServiceKey)
	}
	return from.ServiceKey, from, to, nil
}

// ImmutableRef returns the IMMUTABLE, canonical, resolver-compatible reference a
// product impact must analyze. This enforces the CONTENT-RETRIEVABILITY dimension
// only: content is retrievable ONLY when the revision's ResolvedRef is a canonical
// OCI digest reference (oci://registry/repo@<validated digest>) AND that digest is
// internally consistent with the revision's recorded content digest. A mutable
// tag, a local filesystem path, a scheme-less ref (which the resolver would treat
// as a local path), a missing ref or an inconsistent/malformed digest is rejected,
// using the SAME classifier (fleet.ClassifyContentIdentity) the detail Retrievable
// flag uses. It is independent of any target's revision-match certainty: a target
// can match this revision EXACTLY (a trusted digest with no canonical ref) yet a
// product impact still rejects it here, because the content is not retrievable
// through a canonical ref.
func ImmutableRef(rev *fleet.ContractRevision) (string, error) {
	ei := fleet.ClassifyContentIdentity(rev.ResolvedRef, rev.Digest)
	if ei.Retrievable() {
		return rev.ResolvedRef, nil
	}
	if ei.Class == fleet.IdentityDigestMismatch {
		return "", fmt.Errorf("revision %s has an inconsistent immutable reference: %s", rev.Key, ei.Reason())
	}
	return "", fmt.Errorf(
		"exact snapshot content is not retrievable for revision %s: %s (%s); use the raw ref-based /api/fleet/impact endpoint for mutable-content analysis",
		rev.Key, ei.Reason(), mutableRefDescription(rev))
}

// mutableRefDescription names the mutable reference a revision resolved through,
// for the rejection message.
func mutableRefDescription(rev *fleet.ContractRevision) string {
	if rev.ResolvedRef != "" {
		return "resolvedRef " + rev.ResolvedRef
	}
	if rev.RequestedRef != "" {
		return "requestedRef " + rev.RequestedRef
	}
	return "no reference"
}

// BuildProduct enriches a raw impact result with canonical references (all looked
// up in the snapshot so identities are exact and labels come from records) and
// bounds every list. SnapshotMatch is true because the caller analyzed only the
// immutable content [ImmutableRef] returned, over this snapshot.
//
// Deprecated: use [BuildProductOutcome] with an empty outcome.
func BuildProduct(meta fleet.ProductMeta, snap *fleet.FleetSnapshot, svcKey fleet.ServiceKey, fromRev, toRev *fleet.ContractRevision, res *Result, limit, offset int) *Product {
	return BuildProductOutcome(meta, snap, svcKey, fromRev, toRev, res, limit, offset, "")
}

// BuildProductOutcome is [BuildProduct] with the consumer page filtered to one
// outcome (one of the Outcome constants); "" pages over every consumer. The tallies, the
// highlights and Total always cover every consumer, so a drawing made from them is
// the same whichever filter the table below it shows.
func BuildProductOutcome(meta fleet.ProductMeta, snap *fleet.FleetSnapshot, svcKey fleet.ServiceKey, fromRev, toRev *fleet.ContractRevision, res *Result, limit, offset int, outcome string) *Product {
	consumers := make([]ProductConsumer, 0, len(res.Consumers))
	clusters := clusterViews(snap)
	for _, c := range res.Consumers {
		consumers = append(consumers, productConsumer(snap, res, c, clusters))
	}
	// Deterministic order so paging is stable across identical requests.
	sort.Slice(consumers, func(i, j int) bool { return consumers[i].Service.Key < consumers[j].Service.Key })

	owners := make([]fleet.EntityRef, 0, len(res.Owners))
	for _, o := range res.Owners {
		owners = append(owners, fleet.OwnerRef(o))
	}
	templates := make([]fleet.EntityRef, 0, len(res.Templates))
	for _, k := range res.Templates {
		templates = append(templates, serviceRef(snap, fleet.ServiceKey(k)))
	}
	// meta describes the snapshot; the analysis can know less than it (a truncated
	// blast radius, a service missing from the fleet), and the answer must say so.
	if r, ok := completenessRank[res.Completeness]; ok && r < completenessRank[meta.Completeness] {
		meta.Completeness = res.Completeness
	}
	targets := make([]fleet.EntityRef, 0, len(res.ActiveTargets))
	for _, tk := range res.ActiveTargets {
		targets = append(targets, targetRef(snap, tk))
	}
	p := &Product{
		Meta: meta, SnapshotID: snap.SnapshotID, SnapshotMatch: true,
		OldRevision:    revisionRef(fromRev),
		NewRevision:    revisionRef(toRev),
		Classification: res.Classification,
		Changes:        boundChanges(res),
		Consumers:      pageConsumersOutcome(consumers, limit, offset, res.Hidden, outcome, res.Event != nil),
		Owners:         boundRefs(owners, MaxProductOwners),
		ActiveTargets:  boundRefs(targets, MaxProductActiveTargets),
		Templates:      boundRefs(templates, MaxProductTemplates),
		Limitations:    limitationsPreview(res),
		ChangedOwner:   ownerRef(res.ChangedOwnerKey),
		Gate:           res.Gate,
		GateReason:     res.GateReason,
		Event:          res.Event,
		Regression:     slices.Clone(res.Regression),
		Ranges:         res.Ranges,
		Notes:          slices.Clone(res.Notes),
		Advisories:     slices.Clone(res.Advisories),
		External:       res.External,
		Pin:            res.Pin,
		Portability:    res.Portability,
	}
	p.setSubject(snap, svcKey, res)
	return p
}

// setSubject sets the service the answer is about or, for an offering event,
// the offering's own reference and its providers, or, for an external event,
// the external's own reference.
func (p *Product) setSubject(snap *fleet.FleetSnapshot, svcKey fleet.ServiceKey, res *Result) {
	if res.Event != nil && res.Event.External != "" {
		p.Service = fleet.ExternalRef(snap, fleet.ExternalKey(res.Event.External))
		return
	}
	if res.Event == nil || res.Event.Offering == "" {
		p.Service = serviceRef(snap, svcKey)
		return
	}
	ref := fleet.OfferingRef(snap, res.Event.Offering)
	p.Service, p.Offering = ref, &ref
	for _, k := range res.Providers {
		pr := serviceRef(snap, fleet.ServiceKey(k))
		if s := snap.Services[fleet.ServiceKey(k)]; s != nil {
			pr.Owner = s.Owner.DisplayString()
		}
		p.Providers = append(p.Providers, pr)
	}
}

// clusterView is what an answer knows of one cluster: its name and whether
// Pacto can see it right now.
type clusterView struct {
	name   string
	unseen bool
}

// clusterViews indexes by id the clusters the snapshot's sources describe. A
// cluster with a stale or unavailable source is unseen: what runs there now is
// unknown. Source health is the same for every reader, so no restricted view
// changes it.
func clusterViews(snap *fleet.FleetSnapshot) map[string]clusterView {
	out := map[string]clusterView{}
	for _, st := range snap.Sources {
		if st.Cluster == nil || st.Cluster.ID == "" {
			continue
		}
		v := out[st.Cluster.ID]
		v.name = cmp.Or(v.name, st.Cluster.Name)
		v.unseen = v.unseen || st.Status == fleet.SourceStale || st.Status == fleet.SourceUnavailable
		out[st.Cluster.ID] = v
	}
	return out
}

// placementsOf are the named clusters the consumer's targets sit on, once each,
// in target order, and whether any of them is unseen.
func placementsOf(snap *fleet.FleetSnapshot, keys []string, clusters map[string]clusterView) ([]placement, bool) {
	var out []placement
	seen, unseen := map[string]bool{}, false
	for _, tk := range keys {
		t := snap.Targets[fleet.TargetKey(tk)]
		if t == nil || t.Cluster == "" || seen[t.Cluster] {
			continue
		}
		seen[t.Cluster] = true
		v := clusters[t.Cluster]
		unseen = unseen || v.unseen
		if name := cmp.Or(t.ClusterName, v.name); name != "" {
			out = append(out, placement{cluster: name, unseen: v.unseen})
		}
	}
	return out, unseen
}

// productConsumer is one affected consumer with route-neutral references and
// a bounded path and target list.
func productConsumer(snap *fleet.FleetSnapshot, res *Result, c AffectedConsumer, clusters map[string]clusterView) ProductConsumer {
	path := pathRefs(snap, c.Path)
	pathTotal := len(path)
	if pathTotal > MaxProductPath {
		path = path[:MaxProductPath]
	}
	var targets []fleet.EntityRef
	var stale []string
	for _, tk := range c.Targets[:min(len(c.Targets), MaxProductConsumerTargets)] {
		targets = append(targets, targetRef(snap, tk))
		if t := snap.Targets[fleet.TargetKey(tk)]; t == nil || t.Stale || staleAt(snap, t.EvidenceAt) || clusters[t.Cluster].unseen {
			stale = append(stale, tk)
		}
	}
	placements, unseen := placementsOf(snap, c.Targets, clusters)
	return ProductConsumer{
		Unseen:               unseen,
		placements:           placements,
		Service:              serviceRef(snap, fleet.NewServiceKeyDomain(c.Domain, c.Service)),
		Path:                 path,
		PathTotal:            pathTotal,
		PathTruncated:        pathTotal > MaxProductPath,
		Depth:                c.Depth,
		Direct:               c.Direct,
		Confidence:           string(c.Confidence),
		CompatibilityVerdict: c.CompatibilityVerdict,
		Owner:                c.Owner,
		Note:                 c.Note,
		Unmet:                slices.Clone(c.Unmet),
		Compatibility:        c.Compatibility,
		Blocking:             res.holds(c),
		Provenance:           c.Provenance,
		Via:                  slices.Clone(c.Via),
		Required:             c.Required,
		Uncontracted:         c.Uncontracted,
		Evidence:             slices.Clone(c.Evidence),
		Targets:              targets,
		TargetsTotal:         len(c.Targets),
		StaleTargets:         stale,
		Clusters:             slices.Clone(c.Clusters),
		OwnerKey:             c.OwnerKey,
		OwnerRef:             ownerRef(c.OwnerKey),
		Effect:               c.Effect,
		Resources:            slices.Clone(c.Resources),
		ResourcesTotal:       c.ResourcesTotal,
		Break:                c.Break,
		Sources:              slices.Clone(c.Sources),
		Client:               c.Client,
	}
}

// ownerRef is the reference to the owner with canonical key, nil for none.
func ownerRef(key string) *fleet.EntityRef {
	if key == "" {
		return nil
	}
	ref := fleet.OwnerRef(key)
	return &ref
}

// completenessRank orders completeness from least to most known.
var completenessRank = map[fleet.Completeness]int{
	fleet.CompletenessEmpty: 0, fleet.CompletenessPartial: 1, fleet.CompletenessComplete: 2,
}

// pageConsumersOutcome offset-pages a sorted consumer list over the consumers of
// one outcome ("" for all), with defaulted/capped limit and a next-offset cursor.
// hidden is the count of direct consumers the viewer may not see. all must be
// sorted by key.
func pageConsumersOutcome(all []ProductConsumer, limit, offset, hidden int, outcome string, event bool) ConsumersPage {
	// The two tallies cover EVERY consumer, not this page. A consumer chart drawn from
	// a page reads exactly like a chart of the whole blast radius, so the complete
	// distributions are computed here and the page carries them.
	refused, unseen, maxDepth := 0, 0, 0
	direct := make([]ProductConsumer, 0, len(all))
	for i := range all {
		if len(all[i].Unmet) > 0 {
			refused++
		}
		if consumerOutcome(all[i]) != rawOutcome(all[i]) {
			unseen++
		}
		maxDepth = max(maxDepth, all[i].Depth)
		if all[i].Direct {
			direct = append(direct, all[i])
		}
	}
	// all is sorted by key, so a stable sort by rank keeps key as the tiebreak.
	sort.SliceStable(direct, func(i, j int) bool { return highlightRank(direct[i]) < highlightRank(direct[j]) })
	highlights := direct[:min(len(direct), MaxHighlights)]
	listed := orderByOutcome(all, highlights, outcome, orderFor(event))
	pg := fleet.Paginate(listed, limit, offset, DefaultProductConsumers, MaxProductConsumers)
	byCluster := tallyClusters(all, orderFor(event))
	return ConsumersPage{
		Refused: refused, Direct: len(direct), DirectByOutcome: tallyConsumers(direct, orderFor(event), consumerOutcome), DirectIncompatible: incompatibleOf(direct), Hidden: hidden, Unseen: unseen, MaxDepth: maxDepth,
		ByCluster: byCluster[:min(len(byCluster), MaxClusterTallies)], ClustersBeyond: max(0, len(byCluster)-MaxClusterTallies),
		Highlights: highlights,
		Total:      len(all), Outcome: outcome, Matching: len(listed),
		Count: len(pg.Items), Limit: pg.Limit, Offset: pg.Offset,
		Truncated: pg.Truncated, NextOffset: pg.NextOffset, Items: pg.Items,
		ByVerdict:       tallyConsumers(all, verdictOrder, func(c ProductConsumer) string { return c.CompatibilityVerdict }),
		ByConfidence:    tallyConsumers(all, confidenceOrder, func(c ProductConsumer) string { return c.Confidence }),
		ConsumerTallies: tallyProductConsumers(all, event),
	}
}

// orderByOutcome keeps the consumers of one outcome ("" for all) and orders them as
// the figure reads: by outcome, the highlighted ones first within each in their
// ranked order, then by key (all is sorted by key and the sort is stable).
func orderByOutcome(all, highlights []ProductConsumer, outcome string, order []string) []ProductConsumer {
	rank := make(map[string]int, len(highlights))
	for i, h := range highlights {
		rank[h.Service.Key] = i
	}
	pos := func(c ProductConsumer) (int, int) {
		r, ok := rank[c.Service.Key]
		if !ok {
			r = len(highlights)
		}
		return slices.Index(order, consumerOutcome(c)), r
	}
	out := make([]ProductConsumer, 0, len(all))
	for _, c := range all {
		if outcome == "" || consumerOutcome(c) == outcome {
			out = append(out, c)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		oi, ri := pos(out[i])
		oj, rj := pos(out[j])
		if oi != oj {
			return oi < oj
		}
		return ri < rj
	})
	return out
}

// consumerOutcome is the outcome a consumer is counted and listed under: a
// compatible one on a cluster Pacto cannot see is unknown, never compatible.
// incompatibleOf counts the consumers the change breaks (outcome breaks or incompatible).
func incompatibleOf(cs []ProductConsumer) int {
	n := 0
	for i := range cs {
		if o := consumerOutcome(cs[i]); o == OutcomeBreaks || o == OutcomeIncompatible {
			n++
		}
	}
	return n
}

func consumerOutcome(c ProductConsumer) string {
	return seenOutcome(rawOutcome(c), c.Unseen)
}

// rawOutcome is what the consumer's verdict, refusals and effect say alone.
func rawOutcome(c ProductConsumer) string {
	return outcomeOf(c.CompatibilityVerdict, len(c.Unmet) > 0, c.Effect)
}

// seenOutcome reads a compatible outcome Pacto cannot confirm as unknown. Any
// other outcome stays: a range that refuses the change refuses it wherever the
// consumer runs.
func seenOutcome(o string, unseen bool) string {
	if unseen && o == OutcomeCompatible {
		return OutcomeUnknown
	}
	return o
}

// tallyClusters counts every consumer once per named cluster it runs on, by its
// outcome there, worst first: the most of order's first outcome, then the most
// unknown, then the most consumers, then by name.
func tallyClusters(all []ProductConsumer, order []string) []ClusterTally {
	type acc struct {
		t  ClusterTally
		by map[string]int
	}
	m := map[string]*acc{}
	for _, c := range all {
		o := rawOutcome(c)
		for _, p := range c.placements {
			a := m[p.cluster]
			if a == nil {
				a = &acc{t: ClusterTally{Cluster: p.cluster, Unseen: p.unseen}, by: map[string]int{}}
				m[p.cluster] = a
			}
			a.t.Consumers++
			a.by[seenOutcome(o, p.unseen)]++
		}
	}
	out := make([]ClusterTally, 0, len(m))
	worst := map[string][2]int{}
	for name, a := range m {
		for _, k := range order {
			if a.by[k] > 0 {
				a.t.ByOutcome = append(a.t.ByOutcome, TallyBucket{Key: k, Count: a.by[k]})
			}
		}
		worst[name] = [2]int{a.by[order[0]], a.by[OutcomeUnknown]}
		out = append(out, a.t)
	}
	sort.Slice(out, func(i, j int) bool {
		wi, wj := worst[out[i].Cluster], worst[out[j].Cluster]
		return cmp.Or(cmp.Compare(wj[0], wi[0]), cmp.Compare(wj[1], wi[1]),
			cmp.Compare(out[j].Consumers, out[i].Consumers), cmp.Compare(out[i].Cluster, out[j].Cluster)) < 0
	})
	return out
}

// highlightRank orders consumers worth drawing: blocking, other broken
// (incompatible or refused), unknown, then compatible. Unknown sorts before
// compatible so a cap hides the positive ones first. The dashboard's verdictOf
// mirrors it.
func highlightRank(c ProductConsumer) int {
	switch {
	case c.Effect != "":
		// An event consumer ranks by its lane: breaks, may-degrade, unknown.
		return slices.Index(eventOrder, c.Effect)
	case c.Blocking:
		return 0
	case verdict(len(c.Unmet) > 0, c.CompatibilityVerdict, "") == VerdictBreaks:
		return 1
	case verdict(len(c.Unmet) > 0, c.CompatibilityVerdict, "") == VerdictCompatible && !c.Unseen:
		return 3
	default:
		return 2
	}
}

// verdictOrder and confidenceOrder are the canonical display orders of the two
// consumer dimensions, worst/strongest first. Verdicts follow the dashboard's one
// order for every distribution: err, warn, unknown, ok, so unknown sits between
// incompatible and compatible and never next to the green bucket's place by accident.
// They are declared here rather than
// derived from the data so an empty bucket keeps its place and the chart does not
// reorder itself between two analyses of the same change.
var (
	verdictOrder    = []string{CompatibilityIncompatible, CompatibilityUnknown, CompatibilityCompatible}
	confidenceOrder = []string{
		string(ConfidenceCorroborated), string(ConfidenceContractual), string(ConfidenceDeclared),
		string(ConfidenceObserved), string(ConfidenceInferred), string(ConfidenceUnknown),
	}
)

// tallyConsumers counts the COMPLETE consumer population by one dimension, emitting
// the known buckets in canonical order followed by any unrecognized value. Buckets
// always sum to len(all), so a consumer can draw a proportion without inventing a
// remainder, and a value the engine grows later shows up as itself instead of
// silently vanishing from the chart.
func tallyConsumers(all []ProductConsumer, order []string, key func(ProductConsumer) string) []TallyBucket {
	counts := map[string]int{}
	for i := range all {
		counts[key(all[i])]++
	}
	out := make([]TallyBucket, 0, len(order))
	for _, k := range order {
		out = append(out, TallyBucket{Key: k, Count: counts[k]})
		delete(counts, k)
	}
	extra := make([]string, 0, len(counts))
	for k := range counts {
		extra = append(extra, k)
	}
	sort.Strings(extra)
	for _, k := range extra {
		out = append(out, TallyBucket{Key: k, Count: counts[k]})
	}
	return out
}

// boundChanges renders the result's three change sets into ONE display-ordered,
// bounded field-level diff: breaking first, then potentially breaking, then
// non-breaking, which is the order a reviewer reads them in. Total counts every
// change found, so a truncated preview is never mistaken for the whole change.
func boundChanges(res *Result) ChangesPreview {
	out := ChangesPreview{
		Breaking:    len(res.BreakingChanges),
		Potential:   len(res.PotentiallyBreakingChanges),
		NonBreaking: len(res.NonBreakingChanges),
		Items:       []ProductChange{},
	}
	out.Total = out.Breaking + out.Potential + out.NonBreaking
	for _, set := range [][]diff.Change{res.BreakingChanges, res.PotentiallyBreakingChanges, res.NonBreakingChanges} {
		for _, ch := range set {
			if len(out.Items) >= MaxProductChanges {
				out.Truncated = true
				out.Count = len(out.Items)
				return out
			}
			oldVal, oldCut := renderChangeValue(ch.OldValue)
			newVal, newCut := renderChangeValue(ch.NewValue)
			out.Items = append(out.Items, ProductChange{
				Path:           ch.Path,
				Type:           ch.Type.String(),
				Classification: ch.Classification.String(),
				Reason:         ch.Reason,
				OldValue:       oldVal, OldTruncated: oldCut,
				NewValue: newVal, NewTruncated: newCut,
			})
		}
	}
	out.Count = len(out.Items)
	return out
}

// renderChangeValue renders one diff value as a bounded display string. Composite
// values are indented JSON; an unmarshalable value falls back to Go's default
// formatting rather than vanishing. It reports whether the value was cut so the
// UI can say so.
func renderChangeValue(v any) (string, bool) {
	if v == nil {
		return "", false
	}
	var s string
	switch t := v.(type) {
	case string:
		s = t
	default:
		if b, err := json.MarshalIndent(v, "", "  "); err == nil {
			s = string(b)
		} else {
			s = fmt.Sprint(v)
		}
	}
	r := []rune(s)
	if len(r) > MaxChangeValueRunes {
		return string(r[:MaxChangeValueRunes]), true
	}
	return s, false
}

// boundRefs bounds a reference list into a preview with truncation metadata.
// Callers always pass a non-nil (make-initialized) slice.
func boundRefs(refs []fleet.EntityRef, limit int) fleet.RefPreview {
	total := len(refs)
	truncated := total > limit
	items := refs
	if truncated {
		items = refs[:limit]
	}
	return fleet.RefPreview{Total: total, Count: len(items), Truncated: truncated, Items: items}
}

// limitationsPreview copies the impact limitations into a preview so the answer
// never aliases the raw impact result. The analysis already capped the list
// (fleet.BoundLimitations), so the preview carries that truncation rather than
// applying a second bound.
func limitationsPreview(res *Result) fleet.LimitationsPreview {
	items := append([]fleet.Limitation{}, res.Limitations...)
	return fleet.LimitationsPreview{Total: len(items), Count: len(items), Truncated: res.LimitationsTruncated, Items: items}
}

// serviceRef builds a route-neutral service reference for an already-canonical
// key, taking the human label from the snapshot record when present and otherwise
// decoding the key (never re-encoding it).
func serviceRef(snap *fleet.FleetSnapshot, key fleet.ServiceKey) fleet.EntityRef {
	if s := snap.Services[key]; s != nil {
		return fleet.ServiceRef(s)
	}
	domain, name := fleet.ParseServiceKey(key)
	return fleet.EntityRef{Kind: fleet.KindService, Key: string(key), Label: name, Domain: domain}
}

// revisionRef builds a route-neutral revision reference whose label is the
// record's service and version, never the raw key.
func revisionRef(rev *fleet.ContractRevision) *fleet.EntityRef {
	if rev == nil {
		// An event answer names no revision pair.
		return nil
	}
	label := rev.Service
	if rev.Version != "" {
		label = rev.Service + " " + rev.Version
	}
	return &fleet.EntityRef{Kind: fleet.KindRevision, Key: string(rev.Key), Label: label, Version: rev.Version, Secondary: rev.Digest, Domain: rev.Domain}
}

// targetRef builds a route-neutral target reference whose label is the record's
// DisplayName when present, otherwise the raw key.
func targetRef(snap *fleet.FleetSnapshot, key string) fleet.EntityRef {
	label, domain := key, ""
	if t := snap.Targets[fleet.TargetKey(key)]; t != nil {
		label, domain = t.DisplayName(), t.Domain
	}
	return fleet.EntityRef{Kind: fleet.KindTarget, Key: key, Label: label, Domain: domain}
}

// pathRefs turns an impact path of ALREADY-CANONICAL service keys into
// route-neutral references. Each element is a canonical ServiceKey (its own domain
// baked in), so it is used verbatim and never re-encoded with another step's domain.
func pathRefs(snap *fleet.FleetSnapshot, keys []string) []fleet.EntityRef {
	out := make([]fleet.EntityRef, 0, len(keys))
	for _, k := range keys {
		if id, ok := fleet.ParseExternalSubject(k); ok {
			out = append(out, fleet.ExternalRef(snap, id))
			continue
		}
		out = append(out, serviceRef(snap, fleet.ServiceKey(k)))
	}
	return out
}
