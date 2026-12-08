package fleet

import (
	"maps"
	"slices"
	"time"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/digest"
	"github.com/trianalab/pacto/v4/pkg/evidence"
)

// ConfigurationsRead is the consumer revision whose configurations
// [ConfigurationsProvisioned] observes: Bundle, published under Domain at
// Digest and running in Namespace in Environment, Names its configuration
// references that resolved, and Raws the provisioning reports to read.
// Earlier reads an earlier revision of the consumer by digest (nil when it
// cannot), so a report about it can speak for this one when the request is
// unchanged ([Query.carries]); nil reads none.
type ConfigurationsRead struct {
	Domain, Digest, Environment, Namespace string
	Bundle                                 *contract.Bundle
	Names                                  []string
	Raws                                   []RawProvisioning
	Earlier                                func(digest string) *contract.Bundle
	Now                                    time.Time
}

// MaxEarlierRevisions is how many earlier revisions, newest report first,
// [ConfigurationsProvisioned] reads to tell whether their reports speak for
// the current one; a report about any other stays another revision's.
const MaxEarlierRevisions = 3

// ConfigurationsProvisioned observes each named configuration of one consumer
// revision through its provisioning reports. It reads raws by the rules every
// fleet query reads them with (validProvisioning, matchProvisioning,
// provisioningFor), so the operator that judges the configuration and every
// client that shows the use agree: only a report about that revision, that
// configuration and env counts, or one about an earlier revision that asked
// for exactly the same resource ([Query.carries]).
//
// The observation is the ResourceProvisioned the report that speaks for the
// use in env carries, Observed with its phase and reason; when none speaks
// (none reported, stale, another revision's, disagreeing) it is Insufficient
// with the fleet's reason as its detail. [validation.Evaluate] judges it.
func ConfigurationsProvisioned(in ConfigurationsRead) []evidence.Observation {
	c := in.Bundle.Contract
	sk := NewServiceKeyDomain(in.Domain, c.Service.Name)
	rev := &ContractRevision{Key: NewRevisionKey(sk, in.Digest), Service: c.Service.Name, Domain: in.Domain, ServiceKey: sk,
		Version: c.Service.Version, Digest: in.Digest, Contract: c, bundle: in.Bundle}
	tk := NewTargetKey(in.Namespace, "", c.Service.Name)
	snap := &FleetSnapshot{GeneratedAt: in.Now, Revisions: map[RevisionKey]*ContractRevision{rev.Key: rev},
		Services: map[ServiceKey]*ServiceRecord{sk: {Key: sk, Targets: []TargetKey{tk}}},
		Targets: map[TargetKey]*TargetRecord{tk: {Key: tk, Scope: in.Namespace, ServiceKey: sk, Environment: in.Environment,
			ContractRevision: rev.Key, RevisionMatch: revisionMatchExact}}}
	revs := append([]*ContractRevision{rev}, earlierRevisions(in, sk)...)
	rels := make([][]*Relationship, len(in.Names))
	for _, r := range revs {
		snap.Revisions[r.Key] = r
		for _, n := range in.Names {
			snap.Relationships = append(snap.Relationships, Relationship{FromService: sk, FromRevision: r.Key, To: n,
				Type: RelationshipConfigRef, Provenance: ProvenanceDeclared, Resolved: true})
		}
	}
	for ni := range in.Names {
		for ri := range revs {
			rels[ni] = append(rels[ni], &snap.Relationships[ri*len(in.Names)+ni])
		}
	}
	ingestProvisioning(snap, NewMemorySource(SourceKindEvidenceHTTP, SourceKindEvidenceHTTP, nil), in.Raws, in.Now)
	matchProvisioning(snap)
	q := &Query{snap: snap}
	idx := q.provisioningIndex()
	out := make([]evidence.Observation, len(in.Names))
	for i, n := range in.Names {
		st := q.unreportedStatus(provisioningHint{}, OfferingUse{}, in.Environment)
		sts, _ := q.provisioningFor(OfferingUse{}, rels[i], rev, idx, provisioningHint{})
		for _, s := range sts {
			if s.Environment == in.Environment {
				st = s
			}
		}
		out[i] = provisionedObservation(n, st, in.Now)
	}
	return out
}

// earlierRevisions is every other revision of the consumer sk a raw is about,
// so a report about one reads as another revision's rather than as none.
// The MaxEarlierRevisions with the newest report that may carry are read
// through in.Earlier, so the request each asked for can be compared.
func earlierRevisions(in ConfigurationsRead, sk ServiceKey) []*ContractRevision {
	newest := map[string]time.Time{}
	var carry []string
	for _, raw := range in.Raws {
		if NewServiceKeyDomain(raw.Domain, raw.Service) != sk || raw.Digest == in.Digest || !digest.Valid(raw.Digest) {
			continue
		}
		if at, seen := newest[raw.Digest]; !seen || at.Before(rawAt(raw)) {
			newest[raw.Digest] = rawAt(raw)
		}
		if mayCarry(in, raw) && !slices.Contains(carry, raw.Digest) {
			carry = append(carry, raw.Digest)
		}
	}
	slices.SortFunc(carry, func(a, b string) int { return newest[b].Compare(newest[a]) })
	carry = carry[:min(len(carry), MaxEarlierRevisions)]
	name := in.Bundle.Contract.Service.Name
	var out []*ContractRevision
	for _, d := range slices.Sorted(maps.Keys(newest)) {
		r := &ContractRevision{Key: NewRevisionKey(sk, d), Service: name, Domain: in.Domain, ServiceKey: sk, Digest: d}
		if b := readEarlier(in, d, slices.Contains(carry, d)); b != nil {
			r.Version, r.Contract, r.bundle = b.Contract.Service.Version, b.Contract, b
		}
		out = append(out, r)
	}
	return out
}

// rawAt orders raws as [ProvisioningRecord.at] orders records.
func rawAt(raw RawProvisioning) time.Time {
	if raw.AcceptedAt != nil {
		return *raw.AcceptedAt
	}
	return raw.ObservedAt
}

// mayCarry reports whether raw is a report [Query.carries] may let speak for
// in's revision: a signed, Observed Ready report on one of its
// configurations in its environment.
func mayCarry(in ConfigurationsRead, raw RawProvisioning) bool {
	return raw.Kind == provisioningConfiguration && raw.Verified && raw.Outcome == string(evidence.Observed) &&
		raw.Phase == string(evidence.PhaseReady) && raw.Environment == in.Environment && slices.Contains(in.Names, raw.Name)
}

// readEarlier is the earlier revision d read through in.Earlier when read,
// nil when it is not read or holds no contract of the same service.
func readEarlier(in ConfigurationsRead, d string, read bool) *contract.Bundle {
	if !read || in.Earlier == nil {
		return nil
	}
	b := in.Earlier(d)
	if b == nil || b.Contract == nil || b.Contract.Service.Name != in.Bundle.Contract.Service.Name {
		return nil
	}
	return b
}

// provisionedObservation is the ResourceProvisioned observation of the
// configuration name that st speaks for.
func provisionedObservation(name string, st ProvisioningStatus, now time.Time) evidence.Observation {
	subj := evidence.SubjectRef{Kind: provisioningConfiguration, Name: name}
	prov := evidence.Provenance{Collector: st.Producer, DetectedAt: now}
	if st.AsOf != nil {
		prov.DetectedAt = *st.AsOf
	}
	if st.Phase == StatusUnknown {
		// ponytail: every reason a one-revision read can give is a short fixed sentence, under MaxObservationDetail.
		obs, _ := evidence.NewUnobservedDetail(evidence.ResourceProvisioned, subj, evidence.Insufficient, prov, st.Reason)
		return obs
	}
	return evidence.NewResourceProvisioned(subj, evidence.ProvisionedObservation{Provider: st.Provider,
		ExternalRef: st.ExternalRef, Phase: evidence.ProvisionPhase(st.Phase), Environment: st.Environment,
		Reason: st.Reason}, prov)
}
