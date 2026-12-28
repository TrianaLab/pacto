package fleet

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/digest"
	"github.com/trianalab/pacto/v5/pkg/evidence"
)

// Provisioning record kinds: the consumer entry a report is about.
const (
	provisioningConfiguration = "configuration"
	provisioningDependency    = "dependency"
)

// ProvisioningStatus is the provisioning state of one offering use in one
// environment, joined from provider reports at query time. Entry names the
// consumer's configuration or dependency entry when the use has more than one,
// each with its own status. Phase is the effective phase: Unknown when no
// provider reported, when the newest report is older than the provisioning
// window or its adapter has not reported for longer than the adapter silence
// (Stale, see [FleetSnapshot.AdapterSilent]), when its outcome is not
// Observed, when it is about a consumer revision other than the current one
// (unless the current revision asks for exactly what that one did, see
// [Query.carries]; Revision then names the revision the report is about), or
// when current reporters (fresh and about the current revision) disagree
// (Conflict lists their phases).
// ReportedPhase keeps what the newest report said. Reason says why the phase
// is Unknown, else carries the provider's own words from the report that
// speaks for the use. Verified is true only for reports accepted through
// signed envelopes.
type ProvisioningStatus struct {
	Environment   string                       `json:"environment,omitempty"`
	Entry         string                       `json:"entry,omitempty"`
	Phase         string                       `json:"phase" enum:"Requested,Provisioning,Ready,Failed,Deleting,Unknown"`
	ReportedPhase string                       `json:"reportedPhase,omitempty"`
	Revision      *EntityRef                   `json:"revision,omitempty"`
	Provider      string                       `json:"provider,omitempty"`
	ExternalRef   string                       `json:"externalRef,omitempty"`
	Secret        string                       `json:"secret,omitempty" doc:"The Secret the provider wrote the connection keys to, from the current signed report; empty when no such report names one"`
	Source        string                       `json:"source,omitempty"`
	SourceKind    string                       `json:"sourceKind,omitempty"`
	Producer      string                       `json:"producer,omitempty"`
	ProducerKeyID string                       `json:"producerKeyId,omitempty"`
	Provenance    string                       `json:"provenance" enum:"observed"`
	Verified      bool                         `json:"verified"`
	AsOf          *time.Time                   `json:"asOf,omitempty"`
	Stale         bool                         `json:"stale,omitempty"`
	Conflict      []string                     `json:"conflict,omitempty"`
	Reason        string                       `json:"reason,omitempty"`
	Suggestion    string                       `json:"suggestion,omitempty" doc:"One step a person may take when nothing reported provisioning: accept Crossplane's inferred offerings, or write an adapter. Empty when nothing is known for certain"`
	Conformance   string                       `json:"conformance,omitempty" enum:"mismatch" doc:"mismatch when the current signed report lists paths where the resource differs from the request; empty when no such report says so"`
	Mismatches    []string                     `json:"mismatches,omitempty" doc:"The paths the current signed report found different after apply, never values"`
	Wired         string                       `json:"wired,omitempty" enum:"yes,no,unknown" doc:"For an offering that gives its connection keys to the workload: yes when a workload of the consumer references the Secret the current signed report names, no when the consumer's workloads were read and none does, unknown when they could not be read in full; empty when no such report names a Secret"`
	Wrap          string                       `json:"wrap,omitempty" enum:"observe,ready-to-manage,values-unobservable" doc:"For a wrapped workload adopted read-only: observe while its render differs from what runs (mismatches lists the paths) or has not matched long enough, ready-to-manage once it matched, values-unobservable for a Helm release whose values its provider does not report (mismatches lists where its render differs from the values captured at draft, evidence only); empty for any other resource"`
	ExpiresAt     *time.Time                   `json:"expiresAt,omitempty" doc:"When the provider says the resource stops being usable unless renewed, from the report that speaks for the use; empty when it states none"`
	Objects       []evidence.ProvisionedObject `json:"objects,omitempty" doc:"The native objects the resource composed, each with a hash and one condition, from the current signed report; empty when it names none"`
	// usageNotReportedBy is the producer of the current signed report when it
	// states it reports no usage; never serialized.
	usageNotReportedBy string
	// reporters are the reports the status was read from: every current
	// reporter, or the newest report per reporter when none is current. The
	// offering's adapters are grouped from them; never serialized.
	reporters []provisioningReporter
}

// provisioningReporter is one (source, producer) report a status was read
// from, as the offering's adapters name it.
// Outcome and Phase are what its own report said; Current is false for the
// newest report of a slot with no current report.
type provisioningReporter struct {
	Provider, Producer, Source, SourceKind string
	Outcome, Phase                         string
	Verified, Current                      bool
	ObservedAt                             time.Time
}

// reportersOf is the reporters behind recs.
func reportersOf(recs []*ProvisioningRecord, current bool) []provisioningReporter {
	out := make([]provisioningReporter, len(recs))
	for i, r := range recs {
		out[i] = provisioningReporter{Provider: r.Provider, Producer: r.Producer, Source: r.Source, SourceKind: r.SourceKind,
			Outcome: r.Outcome, Phase: r.Phase, Verified: r.Verified, Current: current, ObservedAt: r.ObservedAt}
	}
	return out
}

// ingestProvisioning validates one source's provisioning reports into the
// snapshot and returns one counted limitation for those it dropped. The message
// names no service: the snapshot may not hold it, so a restricted view could
// not hide its name.
func ingestProvisioning(snap *FleetSnapshot, src Source, raws []RawProvisioning, now time.Time) []Limitation {
	invalid := 0
	for _, raw := range raws {
		if !validProvisioning(raw, now) {
			invalid++
			continue
		}
		snap.Provisioning = append(snap.Provisioning, ProvisioningRecord{
			ServiceKey: NewServiceKeyDomain(raw.Domain, raw.Service), Service: raw.Service, Domain: raw.Domain,
			Digest: raw.Digest, Kind: raw.Kind, Name: raw.Name, Environment: raw.Environment,
			Provider: raw.Provider, ExternalRef: raw.ExternalRef, Phase: raw.Phase, Outcome: raw.Outcome,
			Producer: raw.Producer, ProducerKeyID: raw.ProducerKeyID, ObservedAt: raw.ObservedAt,
			AcceptedAt: copyTime(raw.AcceptedAt), Verified: raw.Verified, Source: src.ID(), SourceKind: src.Kind(),
			UsageNotReported: raw.UsageNotReported, Mismatches: slices.Clone(raw.Mismatches), Wrap: raw.Wrap,
			ConnectionSecret: raw.ConnectionSecret,
			ExpiresAt:        copyTime(raw.ExpiresAt), Reason: raw.Reason, Cluster: copyCluster(raw.Cluster), Composed: slices.Clone(raw.Composed),
			Objects: slices.Clone(raw.Objects), Status: maps.Clone(raw.Status),
		})
		snap.sawAdapter(&snap.Provisioning[len(snap.Provisioning)-1])
	}
	if invalid == 0 {
		return nil
	}
	return []Limitation{{Code: LimitationSourceRecordInvalid, Source: src.ID(),
		Message: fmt.Sprintf("%d provisioning records were invalid and dropped", invalid)}}
}

// printable reports whether s holds only printable runes: no control
// character a terminal would run and no format character (zero-width, bidi
// override) that would make two values read the same.
func printable(s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool { return !unicode.IsPrint(r) })
}

// validProvisioning applies the ResourceProvisioned rules to a raw record: a
// named consumer revision with a complete digest and entry, a producer with only printable characters, a known outcome, the payload (all but the
// environment) only for an Observed outcome, and an observedAt no more than MaxProvisioningClockSkew
// after the time it was accepted (now for a record with no accept time).
func validProvisioning(raw RawProvisioning, now time.Time) bool {
	if raw.Service == "" || !digest.Valid(raw.Digest) || raw.Name == "" || raw.ObservedAt.IsZero() ||
		(raw.Kind != provisioningConfiguration && raw.Kind != provisioningDependency) || !evidence.Outcome(raw.Outcome).Valid() {
		return false
	}
	// The producer of an unsigned file is free text every surface prints as the
	// adapter's name, so a control character a terminal would run drops the record.
	// Format characters (zero-width, bidi overrides) are refused too, as
	// externalRef's are: they would make two producers read the same.
	if !printable(raw.Producer) {
		return false
	}
	if aheadOfAccept(raw.ObservedAt, raw.AcceptedAt, now) {
		return false
	}
	if raw.Outcome != string(evidence.Observed) {
		return unobservedProvisioning(raw)
	}
	return evidence.ValidateProvisioned(evidence.ProvisionedObservation{Provider: raw.Provider, ExternalRef: raw.ExternalRef,
		Phase: evidence.ProvisionPhase(raw.Phase), Environment: raw.Environment, UsageNotReported: raw.UsageNotReported, Mismatches: raw.Mismatches, Wrap: raw.Wrap,
		ExpiresAt: raw.ExpiresAt, Reason: raw.Reason, ConnectionSecret: raw.ConnectionSecret, Cluster: raw.Cluster, Composed: raw.Composed, Objects: raw.Objects, Status: raw.Status}) == nil
}

// copyCluster is a copy of c, so a record never shares its source's.
func copyCluster(c *evidence.ProducedCluster) *evidence.ProducedCluster {
	if c == nil {
		return nil
	}
	out := *c
	return &out
}

// unobservedProvisioning reports whether raw, a non-Observed report, carries
// no payload; the environment it is about still names its row.
func unobservedProvisioning(raw RawProvisioning) bool {
	return raw.Provider == "" && raw.ExternalRef == "" && raw.Phase == "" && !raw.UsageNotReported && raw.Mismatches == nil && raw.Wrap == "" && raw.ConnectionSecret == "" &&
		raw.ExpiresAt == nil && raw.Reason == "" && raw.Cluster == nil && raw.Composed == nil && raw.Objects == nil && raw.Status == nil && (raw.Environment == "" || evidence.ValidEnvironment(raw.Environment))
}

// aheadOfAccept reports whether a report dated observedAt runs more than
// MaxProvisioningClockSkew ahead of the time it was accepted (now when
// acceptedAt is nil).
func aheadOfAccept(observedAt time.Time, acceptedAt *time.Time, now time.Time) bool {
	return observedAt.After(cmp.Or(acceptedAt, &now).Add(MaxProvisioningClockSkew))
}

// provisioningKey names the consumer entry a report is about.
type provisioningKey struct {
	service      ServiceKey
	digest, kind string
	name         string
}

func provisioningKind(relType string) string {
	if relType == RelationshipConfigRef {
		return provisioningConfiguration
	}
	return provisioningDependency
}

// provisioningUse reports whether rel is a use a provider may report on: a
// declared, resolved dependency or configuration reference of a revision.
func provisioningUse(rel *Relationship) bool {
	return rel.Provenance == ProvenanceDeclared && rel.Resolved && rel.FromRevision != "" &&
		(rel.Type == RelationshipDependency || rel.Type == RelationshipConfigRef)
}

// matchProvisioning drops the reports whose (service, digest) names no
// revision in the snapshot or whose revision resolves no use of that kind and
// name, with one counted limitation per source that names no service, then
// keeps the newest MaxProvisioningRecords.
func matchProvisioning(snap *FleetSnapshot) {
	snap.Provisioning = keepUsed(snap, snap.Provisioning, LimitationProvisioningUnmatched, "provisioning")
	snap.Provisioning, snap.provisioningDropped = boundNewest(snap, snap.Provisioning, MaxProvisioningRecords, LimitationProvisioningTruncated, "provisioning")
}

// usedReport is a provider report about one consumer entry.
type usedReport[T any] interface {
	*T
	reportRecord
	use() provisioningKey
	source() string
}

// keepUsed drops the reports that name no use of snap ([useKeys]), with one
// counted limitation per source that names no service.
func keepUsed[T any, P usedReport[T]](snap *FleetSnapshot, recs []T, code, noun string) []T {
	uses := useKeys(snap)
	unmatched := map[string]int{}
	recs = slices.DeleteFunc(recs, func(rec T) bool {
		if uses[P(&rec).use()] {
			return false
		}
		unmatched[P(&rec).source()]++
		return true
	})
	for _, src := range slices.Sorted(maps.Keys(unmatched)) {
		snap.Limitations = append(snap.Limitations, Limitation{Code: code, Source: src,
			Message: fmt.Sprintf("%d %s reports name no contract revision in this snapshot or a use it resolves", unmatched[src], noun)})
	}
	return recs
}

// boundNewest keeps the newest limit reports (ties keep their order), with one
// limitation for the fleet-wide drop, and counts the dropped reports per
// consumer service so a restricted view can say how many of its own were
// dropped. dropped is nil when nothing was.
func boundNewest[T any, P usedReport[T]](snap *FleetSnapshot, recs []T, limit int, code, noun string) (kept []T, dropped map[ServiceKey]int) {
	if len(recs) <= limit {
		return recs, nil
	}
	slices.SortStableFunc(recs, func(a, b T) int { return P(&b).at().Compare(P(&a).at()) })
	snap.Limitations = append(snap.Limitations, Limitation{Code: code,
		Message: fmt.Sprintf("%d %s reports exceed the limit of %d; the oldest were dropped", len(recs), noun, limit)})
	dropped = map[ServiceKey]int{}
	for i := range recs[limit:] {
		dropped[P(&recs[limit+i]).use().service]++
	}
	return recs[:limit], dropped
}

// indexByUse groups recs by the consumer entry they are about, so each use
// looks up its own instead of scanning every report.
func indexByUse[T any, P usedReport[T]](recs []T) map[provisioningKey][]P {
	idx := map[provisioningKey][]P{}
	for i := range recs {
		rec := P(&recs[i])
		idx[rec.use()] = append(idx[rec.use()], rec)
	}
	return idx
}

// useKeys is every consumer entry of snap a provider may report on.
func useKeys(snap *FleetSnapshot) map[provisioningKey]bool {
	uses := map[provisioningKey]bool{}
	for i := range snap.Relationships {
		rel := &snap.Relationships[i]
		if r := snap.Revisions[rel.FromRevision]; r != nil && provisioningUse(rel) {
			uses[provisioningKey{rel.FromService, r.Digest, provisioningKind(rel.Type), rel.To}] = true
		}
	}
	for _, r := range snap.Revisions {
		if r.Contract != nil && slices.ContainsFunc(r.Contract.Environments, func(e contract.Environment) bool { return e.Offering != nil }) {
			uses[provisioningKey{r.ServiceKey, r.Digest, provisioningConfiguration, EnvironmentUse}] = true
		}
	}
	return uses
}

// EnvironmentUse is the consumer entry a provider reports an environment
// under: the revision that declares the environment on an offering is the
// consumer, and the environment itself the configuration it asked for.
const EnvironmentUse = "environment"

// at orders reports: the server's accept time when there is one, else the
// report's own time.
func (r *ProvisioningRecord) at() time.Time {
	if r.AcceptedAt != nil {
		return *r.AcceptedAt
	}
	return r.ObservedAt
}

func sortProvisioning(recs []ProvisioningRecord) {
	slices.SortFunc(recs, func(a, b ProvisioningRecord) int {
		return cmp.Or(cmp.Compare(a.ServiceKey, b.ServiceKey), cmp.Compare(a.Digest, b.Digest), cmp.Compare(a.Kind, b.Kind),
			cmp.Compare(a.Name, b.Name), cmp.Compare(a.Environment, b.Environment), cmp.Compare(a.Source, b.Source),
			cmp.Compare(a.Producer, b.Producer), a.at().Compare(b.at()), cmp.Compare(a.Phase, b.Phase), cmp.Compare(a.Outcome, b.Outcome),
			cmp.Compare(a.Provider, b.Provider), cmp.Compare(a.ExternalRef, b.ExternalRef))
	})
}

// provisioningIndex groups the snapshot's reports by the consumer entry they
// are about.
func (q *Query) provisioningIndex() map[provisioningKey][]*ProvisioningRecord {
	return indexByUse(q.snap.Provisioning)
}

// provisioningSlot is one status of a use: an environment and the consumer
// entry (a configuration or dependency name) the reports are about.
type provisioningSlot struct{ env, entry string }

// provisioningFor joins the reports about a use's relationships (each matched
// by the declaring revision's digest, so a report attaches to the provider that
// revision asked for) into one status per environment and consumer entry.
// current is the consumer revision the use speaks for: each of its entries gets
// a status in every environment it declares (the default one when it declares
// none), Unknown when nothing reported there. Entry is set only when the use
// has more than one entry, so one entry's Ready never speaks for another.
// hint, from [Query.provisioningHint], gives a status nothing reported on its
// Suggestion.
func (q *Query) provisioningFor(use OfferingUse, rels []*Relationship, current *ContractRevision, idx map[provisioningKey][]*ProvisioningRecord, hint provisioningHint) ([]ProvisioningStatus, []Limitation) {
	slots, revs := useSlots(q.snap, rels, current, idx)
	if len(slots) == 0 {
		return []ProvisioningStatus{q.unreportedStatus(hint, use, "")}, nil
	}
	return q.provisioningStatuses(use, slots, revs, current, hint)
}

// useSlots groups idx's reports about rels by environment and consumer entry,
// seeds current's entries (see seedProvisioningSlots) and returns the
// declaring revisions by digest.
func useSlots[R envRecord](snap *FleetSnapshot, rels []*Relationship, current *ContractRevision, idx map[provisioningKey][]R) (map[provisioningSlot][]R, map[string]*ContractRevision) {
	revs := map[string]*ContractRevision{}
	slots := map[provisioningSlot][]R{}
	seen := map[provisioningKey]bool{}
	var currentEntries []string
	for _, rel := range rels {
		r := snap.Revisions[rel.FromRevision]
		if r == nil {
			continue
		}
		revs[r.Digest] = r
		k := provisioningKey{rel.FromService, r.Digest, provisioningKind(rel.Type), rel.To}
		if seen[k] {
			continue
		}
		seen[k] = true
		for _, rec := range idx[k] {
			sl := provisioningSlot{rec.env(), rel.To}
			slots[sl] = append(slots[sl], rec)
		}
		if current != nil && r.Key == current.Key {
			currentEntries = append(currentEntries, rel.To)
		}
	}
	seedProvisioningSlots(slots, currentEntries, current)
	return slots, revs
}

// noProvisioningReport is the reason of a status nothing reported.
const noProvisioningReport = "no provider has reported provisioning for this use"

// unreportedStatus is the Unknown status of use in env nothing reported on,
// with hint's suggestion and, when the provisioner there is off because the
// Evidence Server is off, why.
func (q *Query) unreportedStatus(hint provisioningHint, use OfferingUse, env string) ProvisioningStatus {
	st := ProvisioningStatus{Environment: env, Phase: StatusUnknown, Provenance: ProvenanceObserved, Reason: noProvisioningReport,
		Suggestion: q.suggestion(hint, use, env)}
	if off := hint.evidenceOffFor(use, env); off != "" {
		st.Reason += "; provisioner off: the Evidence Server is off (" + off + "); see Evidence storage"
	}
	return st
}

// The suggestions a status nothing reported on may carry.
const (
	suggestCrossplane    = "Crossplane detected in %s: accept its inferred offerings"
	suggestNoProvisioner = "no provisioner found: see Write an adapter (https://pacto.run/latest/provision-infrastructure/#write-an-adapter)"
)

// provisioningHint is what the caller's own view knows of provisioners: the
// visible clusters a running Crossplane was detected in, sorted by name, and
// whether every visible cluster is known to run no Crossplane while no adapter
// reported. It is computed per call from the view, never kept on a Query,
// which serves concurrent reads.
type provisioningHint struct {
	running       []crossplaneCluster
	noProvisioner bool
	// envs indexes the clusters of each service's targets per environment,
	// built only when a Crossplane runs or a provisioner is off.
	envs map[serviceEnv]map[string]bool
	// evidenceOff are the visible clusters, sorted by name, whose provisioner
	// row says it is off because the Evidence Server is off, each with the
	// Evidence Server's reason; allOff says every visible cluster is one.
	evidenceOff []provisionerOffCluster
	allOff      bool
	// serviceClusters indexes the clusters of each service's targets in any
	// environment, built only when a provisioner is off.
	serviceClusters map[ServiceKey]map[string]bool
}

// provisionerOffCluster is a cluster whose provisioner is off, and why.
type provisionerOffCluster struct{ id, name, reason string }

// evidenceOffFor is the Evidence Server's reason when the provisioner is off
// where use's consumer runs in env: in a cluster its targets there run in,
// (any of its targets for the default environment, which a contract that
// declares none runs in), else in every visible cluster. Empty when that is
// not known.
func (h provisioningHint) evidenceOffFor(use OfferingUse, env string) string {
	in := h.envs[serviceEnv{ServiceKey(use.Consumer.Key), env}]
	if env == "" {
		in = h.serviceClusters[ServiceKey(use.Consumer.Key)]
	}
	for _, c := range h.evidenceOff {
		if in[c.id] {
			return c.reason
		}
	}
	if h.allOff {
		return h.evidenceOff[0].reason
	}
	return ""
}

// provisionerOff reads the visible, current provisioner rows of the view that
// say the Evidence Server is off. A row of a hidden cluster is left out.
func (q *Query) provisionerOff(clusters map[string]string) ([]provisionerOffCluster, bool) {
	var out []provisionerOffCluster
	for _, p := range q.snap.Providers {
		if p.ID != ProviderProvisioner || p.Provenance != ProvenanceInferred || p.Cluster == "" || p.Status != SourceAvailable ||
			!strings.HasPrefix(p.Evidence, ProvisionerEvidenceOff) {
			continue
		}
		reason := "no reason given"
		if len(p.Details) > 0 {
			reason = cmp.Or(p.Details[0], reason)
		}
		out = append(out, provisionerOffCluster{providerCluster(p, clusters), p.Cluster, reason})
	}
	slices.SortFunc(out, func(a, b provisionerOffCluster) int { return cmp.Compare(a.name, b.name) })
	all := len(out) > 0 && !slices.ContainsFunc(q.snap.Clusters, func(c ClusterRecord) bool {
		return !slices.ContainsFunc(out, func(o provisionerOffCluster) bool { return o.id == c.ID })
	})
	return out, all
}

// crossplaneCluster is a cluster's id and display name.
type crossplaneCluster struct{ id, name string }

// serviceEnv is a service in one environment.
type serviceEnv struct {
	svc ServiceKey
	env string
}

// provisioningHint reads the detected crossplane rows of the view and the
// provisioning reports it holds. A stale, partial or unknown row is neither
// running nor none found, and neither is a row of a cluster the view hides
// (Restrict blanks its cluster) or a visible cluster with no row: each makes
// "no provisioner found" unknown. A partial view, a restricted one included,
// may miss a report, so it never says none either: unknown is never positive.
func (q *Query) provisioningHint() provisioningHint {
	clusters := clusterOfSource(q.snap)
	var h provisioningHint
	unknown, none := false, map[string]bool{}
	for _, p := range q.snap.Providers {
		if p.ID != ProviderCrossplane || p.Provenance != ProvenanceInferred {
			continue
		}
		switch {
		case p.Cluster == "":
			unknown = true
		case crossplaneRunning(p):
			h.running = append(h.running, crossplaneCluster{providerCluster(p, clusters), p.Cluster})
		case crossplaneNoneFound(p):
			none[providerCluster(p, clusters)] = true
		default:
			unknown = true
		}
	}
	slices.SortFunc(h.running, func(a, b crossplaneCluster) int { return cmp.Compare(a.name, b.name) })
	h.evidenceOff, h.allOff = q.provisionerOff(clusters)
	if len(h.running) > 0 || len(h.evidenceOff) > 0 {
		h.envs = envClusterIndex(q.snap)
	}
	if len(h.evidenceOff) > 0 {
		h.serviceClusters = serviceClusterIndex(q.snap)
	}
	h.noProvisioner = len(h.running) == 0 && !unknown && len(none) > 0 && len(q.snap.Provisioning) == 0 &&
		q.snap.Completeness != CompletenessPartial && !slices.ContainsFunc(q.snap.Clusters, func(c ClusterRecord) bool { return !none[c.ID] })
	return h
}

// crossplaneRunning reports whether p, a detected crossplane row, says a
// Crossplane controller runs: complete and controller-backed.
func crossplaneRunning(p Provider) bool {
	return p.Status == SourceAvailable && !strings.HasPrefix(p.Evidence, CrossplaneNoneFound+" ")
}

// crossplaneNoneFound reports whether p, a detected crossplane row, knows for
// certain that no Crossplane runs.
func crossplaneNoneFound(p Provider) bool {
	return p.Status == SourceAvailable && strings.HasPrefix(p.Evidence, CrossplaneNoneFound+" ")
}

// suggestion is the step hint offers a status of use in env nothing reported
// on: accept the inferred offerings of a running Crossplane, naming the
// cluster the consumer's targets in env run in when one runs it, else the
// first; or write an adapter when no provisioner is known anywhere in view.
func (q *Query) suggestion(hint provisioningHint, use OfferingUse, env string) string {
	if len(hint.running) == 0 {
		if hint.noProvisioner {
			return suggestNoProvisioner
		}
		return ""
	}
	in := hint.envs[serviceEnv{ServiceKey(use.Consumer.Key), env}]
	for _, c := range hint.running {
		if in[c.id] {
			return fmt.Sprintf(suggestCrossplane, c.name)
		}
	}
	return fmt.Sprintf(suggestCrossplane, hint.running[0].name)
}

// envClusterIndex is the clusters each service's targets run in, per named
// environment; the default environment "" has none.
func envClusterIndex(s *FleetSnapshot) map[serviceEnv]map[string]bool {
	out := map[serviceEnv]map[string]bool{}
	for _, t := range s.Targets {
		if t.Environment == "" || t.Cluster == "" {
			continue
		}
		k := serviceEnv{t.ServiceKey, t.Environment}
		if out[k] == nil {
			out[k] = map[string]bool{}
		}
		out[k][t.Cluster] = true
	}
	return out
}

// serviceClusterIndex is the clusters each service's targets run in.
func serviceClusterIndex(s *FleetSnapshot) map[ServiceKey]map[string]bool {
	out := map[ServiceKey]map[string]bool{}
	for _, t := range s.Targets {
		if t.Cluster == "" {
			continue
		}
		if out[t.ServiceKey] == nil {
			out[t.ServiceKey] = map[string]bool{}
		}
		out[t.ServiceKey][t.Cluster] = true
	}
	return out
}

// ReportPlacer answers the cluster each provisioning report of s is
// attributed to (see reportCluster), "" when nothing places it: in a
// restricted snapshot, the attribution Restrict made from the unrestricted
// one. The installation answer and the delivery plan's host rule read
// reports through it, so both place a report alike.
func (s *FleetSnapshot) ReportPlacer() func(ProvisioningRecord) string {
	if s.reportsPlaced {
		return func(rec ProvisioningRecord) string { return rec.cluster }
	}
	clusters, envs := clusterOfSource(s), envClusterIndex(s)
	return func(rec ProvisioningRecord) string { return reportCluster(&rec, clusters, envs) }
}

// ClusterCount is how many clusters the fleet knows, the same for every
// reader: in a restricted snapshot, the unrestricted one's count, which
// Restrict kept with the reports it placed. A gate reads it in place of the
// cluster records, which carry what one reader may see (R15-hosts).
func (s *FleetSnapshot) ClusterCount() int {
	if s.reportsPlaced {
		return s.knownClusters
	}
	return len(s.Clusters)
}

// reportCluster is the cluster rec is attributed to: its source's, else the
// one cluster its service's targets in its environment run in, else "".
func reportCluster(rec *ProvisioningRecord, clusters map[string]string, envs map[serviceEnv]map[string]bool) string {
	if c := clusters[rec.Source]; c != "" {
		return c
	}
	if cs := envs[serviceEnv{rec.ServiceKey, rec.Environment}]; len(cs) == 1 {
		for id := range cs {
			return id
		}
	}
	return ""
}

// seedProvisioningSlots gives each entry of the current revision a slot in
// every environment it declares, so an environment nothing reported on reads
// Unknown. A revision that declares none gets the default environment, unless
// a report already speaks for the entry.
func seedProvisioningSlots[R any](slots map[provisioningSlot][]R, entries []string, current *ContractRevision) {
	var envs []string
	if current != nil && current.Contract != nil {
		for _, e := range current.Contract.Environments {
			envs = append(envs, e.Name)
		}
	}
	for _, entry := range entries {
		seed := envs
		if len(seed) == 0 {
			if slices.ContainsFunc(slices.Collect(maps.Keys(slots)), func(sl provisioningSlot) bool { return sl.entry == entry }) {
				continue
			}
			seed = []string{""}
		}
		for _, env := range seed {
			if _, ok := slots[provisioningSlot{env, entry}]; !ok {
				slots[provisioningSlot{env, entry}] = nil
			}
		}
	}
}

// provisioningStatuses is one status per slot, sorted by environment and
// entry, and the conflicts they raise.
func (q *Query) provisioningStatuses(use OfferingUse, slots map[provisioningSlot][]*ProvisioningRecord, revs map[string]*ContractRevision, current *ContractRevision, hint provisioningHint) ([]ProvisioningStatus, []Limitation) {
	entries := map[string]bool{}
	for sl := range slots {
		entries[sl.entry] = true
	}
	keys := slices.SortedFunc(maps.Keys(slots), func(a, b provisioningSlot) int {
		return cmp.Or(cmp.Compare(a.env, b.env), cmp.Compare(a.entry, b.entry))
	})
	var out []ProvisioningStatus
	var lims []Limitation
	for _, sl := range keys {
		st := q.unreportedStatus(hint, use, sl.env)
		if len(slots[sl]) > 0 {
			st = q.provisioningStatus(sl.env, slots[sl], revs, current)
		}
		where := cmp.Or(sl.env, "default")
		if len(entries) > 1 {
			st.Entry, where = sl.entry, where+" for "+sl.entry
		}
		if st.Conflict != nil {
			lims = append(lims, Limitation{Code: LimitationProvisioningConflict, Message: fmt.Sprintf(
				"provisioning reports for %s on %s disagree in environment %s", use.Consumer.Label, use.Provider.Label, where)})
		}
		out = append(out, st)
	}
	return out, lims
}

// reportRecord is what latestReports and newestReport need of a provisioning,
// usage or extension report.
type reportRecord interface {
	at() time.Time
	origin() string
}

// envRecord is a reportRecord useSlots can group by environment.
type envRecord interface {
	reportRecord
	env() string
}

// latestReports is the newest report per (source, producer), in a stable order.
func latestReports[R reportRecord](recs []R) []R {
	latest := map[string]R{}
	for _, r := range recs {
		k := r.origin()
		if l, ok := latest[k]; !ok || l.at().Before(r.at()) {
			latest[k] = r
		}
	}
	out := make([]R, 0, len(latest))
	for _, k := range slices.Sorted(maps.Keys(latest)) {
		out = append(out, latest[k])
	}
	return out
}

// newestReport is the most recently accepted of recs, which is not empty.
func newestReport[R reportRecord](recs []R) R {
	newest := recs[0]
	for _, r := range recs[1:] {
		if newest.at().Before(r.at()) {
			newest = r
		}
	}
	return newest
}

func (r *ProvisioningRecord) origin() string { return r.Source + "\x00" + r.Producer }
func (r *ProvisioningRecord) source() string { return r.Source }
func (r *ProvisioningRecord) use() provisioningKey {
	return provisioningKey{r.ServiceKey, r.Digest, r.Kind, r.Name}
}
func (r *ProvisioningRecord) env() string { return r.Environment }

// staleReport reports whether r is older than the provisioning window.
func (q *Query) staleReport(r *ProvisioningRecord) bool {
	return q.snap.ReportStale(r.ObservedAt)
}

// ReportStale reports whether a report observed at t is older than the
// snapshot's freshness window (RecentEvidenceWindow when unset).
func (snap *FleetSnapshot) ReportStale(t time.Time) bool {
	return snap.GeneratedAt.Sub(t) > cmp.Or(snap.provisioningWindow, RecentEvidenceWindow)
}

// DefaultAdapterSilence is how long a provisioning adapter may go without
// any report before every report it made reads Unknown: three times the hour
// the first-party adapter reports each unchanged resource again in.
const DefaultAdapterSilence = 3 * time.Hour

// AdapterSilenceFlag is the adapter silence as a command-line value: a Go
// duration that must be positive. It serves the flag and pflag packages.
type AdapterSilenceFlag time.Duration

func (d *AdapterSilenceFlag) String() string { return time.Duration(*d).String() }
func (d *AdapterSilenceFlag) Type() string   { return "duration" }

// Set parses s, refusing a duration that is not positive.
func (d *AdapterSilenceFlag) Set(s string) error {
	v, err := time.ParseDuration(s)
	if err != nil {
		return err
	}
	if v <= 0 {
		return fmt.Errorf("the adapter silence must be positive, such as %s, not %s", DefaultAdapterSilence, s)
	}
	*d = AdapterSilenceFlag(v)
	return nil
}

// adapterOf names the adapter that signed r: its signing key, else (a server
// that names none) its source and producer. "" for an unsigned report: a file
// has no adapter to keep alive, and its Ready is never positive anyway.
func adapterOf(r *ProvisioningRecord) string {
	switch {
	case !r.Verified:
		return ""
	case r.ProducerKeyID != "":
		return "key\x00" + r.ProducerKeyID
	}
	return "producer\x00" + r.origin()
}

// sawAdapter records r as a report of the adapter that signed it.
func (snap *FleetSnapshot) sawAdapter(r *ProvisioningRecord) {
	k := adapterOf(r)
	if k == "" {
		return
	}
	if snap.adapterSeen == nil {
		snap.adapterSeen = map[string]time.Time{}
	}
	if snap.adapterSeen[k].Before(r.ObservedAt) {
		snap.adapterSeen[k] = r.ObservedAt
	}
}

// adapterLastReport is when the adapter that signed r last reported: its newest
// report about any use, r included. A liveness signal that needs no write of
// its own: a running adapter reports each resource again on its cadence.
func (snap *FleetSnapshot) adapterLastReport(r *ProvisioningRecord) time.Time {
	if seen := snap.adapterSeen[adapterOf(r)]; seen.After(r.ObservedAt) {
		return seen
	}
	return r.ObservedAt
}

// AdapterSilent reports whether the adapter that signed r has not reported
// for longer than the snapshot's adapter silence (DefaultAdapterSilence when
// unset): it stopped, so nothing renews r and r reads Unknown. An unsigned
// report is never silent: only the freshness window ages it.
func (snap *FleetSnapshot) AdapterSilent(r *ProvisioningRecord) bool {
	return r.Verified && snap.GeneratedAt.Sub(snap.adapterLastReport(r)) > cmp.Or(snap.adapterSilence, DefaultAdapterSilence)
}

// provisioningStatus is one slot's status from its reports: the newest report
// per (source, producer), then the Unknown rules of ProvisioningStatus. Only
// current reports (fresh, about the current consumer revision or about an
// earlier one whose request it carries, see [Query.carries]) can disagree or
// speak for the slot; with none, the newest report explains the Unknown.
func (q *Query) provisioningStatus(env string, recs []*ProvisioningRecord, revs map[string]*ContractRevision, current *ContractRevision) ProvisioningStatus {
	current = q.slotRevision(env, recs, current)
	st := ProvisioningStatus{Environment: env, Phase: StatusUnknown, Provenance: ProvenanceObserved}
	latest := latestReports(recs)
	currentReports, carried := q.currentReports(env, recs, latest, revs, current)
	st.reporters = reportersOf(latest, false)
	if len(currentReports) > 0 {
		st.reporters = reportersOf(currentReports, true)
	}
	phases := map[string]bool{}
	for _, r := range currentReports {
		if r.Outcome == string(evidence.Observed) {
			phases[r.Phase] = true
		}
	}
	if len(phases) > 1 {
		st.Conflict, st.Reason = slices.Sorted(maps.Keys(phases)), "the providers that report on this use disagree"
		return st
	}
	newest := newestReport(latest)
	if len(currentReports) > 0 {
		newest = newestReport(currentReports)
	}
	asOf := newest.ObservedAt
	st.ReportedPhase, st.Provider, st.ExternalRef, st.AsOf = newest.Phase, newest.Provider, newest.ExternalRef, &asOf
	st.Source, st.SourceKind, st.Producer, st.ProducerKeyID, st.Verified = newest.Source, newest.SourceKind, newest.Producer, newest.ProducerKeyID, newest.Verified
	if !newest.Verified {
		st.SourceKind += " (unsigned)"
	}
	rev := revs[newest.Digest]
	ref := revisionEntityRef(rev)
	st.Revision = &ref
	switch {
	case newest.Outcome != string(evidence.Observed):
		st.Reason = "the provider reported " + strings.ToLower(newest.Outcome)
	case q.staleReport(newest):
		st.Stale, st.Reason = true, "the last report is older than the provisioning window"
	case q.snap.AdapterSilent(newest):
		st.Stale, st.Reason = true, "the provisioning adapter has not reported since "+q.snap.adapterLastReport(newest).UTC().Format(time.RFC3339)
	case current != nil && rev.Key != current.Key && !carried[newest]:
		st.Reason = fmt.Sprintf("last report is for %s; %s has no report yet", cmp.Or(rev.Version, rev.Digest), cmp.Or(current.Version, current.Digest))
	default:
		st.Phase, st.ExpiresAt, st.Reason = newest.Phase, copyTime(newest.ExpiresAt), newest.Reason
		st.readStatements(newest)
		if newest.Verified && newest.ConnectionSecret != "" {
			st.Secret, st.Wired = newest.ConnectionSecret, q.snap.wired(newest.ServiceKey, newest.ConnectionSecret)
		}
	}
	return st
}

// currentReports is the reports of latest, the newest of recs per reporter,
// that may speak for current in env: fresh, from an adapter still reporting,
// and about current or carried
// from an earlier revision ([Query.carriedReports]).
func (q *Query) currentReports(env string, recs, latest []*ProvisioningRecord, revs map[string]*ContractRevision,
	current *ContractRevision) (out []*ProvisioningRecord, carried map[*ProvisioningRecord]bool) {
	carried = q.carriedReports(env, recs, latest, revs, current)
	out = slices.DeleteFunc(slices.Clone(latest), func(r *ProvisioningRecord) bool {
		return q.staleReport(r) || q.snap.AdapterSilent(r) || current != nil && revs[r.Digest].Key != current.Key && !carried[r]
	})
	return out, carried
}

// slotRevision is the consumer revision the slot env of recs speaks for:
// the one running in env, else current. A newer revision published but
// running nowhere there has nothing to report yet.
func (q *Query) slotRevision(env string, recs []*ProvisioningRecord, current *ContractRevision) *ContractRevision {
	if current == nil || len(recs) == 0 {
		return current
	}
	if r := q.runningRevision(recs[0].ServiceKey, env); r != nil {
		return r
	}
	return current
}

// runningRevision is the one revision every target of svc labelled env runs,
// linked by digest; nil when env is empty, no target there is linked
// exactly, or its targets run different revisions.
func (q *Query) runningRevision(svc ServiceKey, env string) *ContractRevision {
	s := q.snap.Services[svc]
	if env == "" || s == nil {
		return nil
	}
	var running *ContractRevision
	for _, tk := range s.Targets {
		t := q.snap.Targets[tk]
		if t == nil || t.Environment != env {
			continue
		}
		r := q.snap.Revisions[t.ContractRevision]
		if r == nil || t.RevisionMatch != revisionMatchExact || running != nil && running.Key != r.Key {
			return nil
		}
		running = r
	}
	return running
}

// readStatements copies what rec, the report that speaks for st, states about
// conformance and usage, when it is signed: an unsigned report states nothing.
func (st *ProvisioningStatus) readStatements(rec *ProvisioningRecord) {
	if !rec.Verified {
		return
	}
	st.Mismatches, st.Wrap, st.Objects = slices.Clone(rec.Mismatches), rec.Wrap, slices.Clone(rec.Objects)
	// A Helm release's mismatches are evidence captured at draft, never a
	// difference found in what runs.
	if len(st.Mismatches) > 0 && st.Wrap != evidence.WrapValuesUnobservable {
		st.Conformance = conformanceMismatch
	}
	if rec.UsageNotReported {
		st.usageNotReportedBy = rec.Producer
	}
}

// conformanceMismatch is the Conformance of a status whose current signed
// report lists mismatches.
const conformanceMismatch = "mismatch"
