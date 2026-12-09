package fleet

import (
	"time"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/evidence"
)

// ConfigurationsProvisioned observes each named configuration of one consumer
// revision through its provisioning reports: c, published under domain at
// digest, each name a configuration reference that resolved. It reads raws by
// the rules every fleet query reads them with (validProvisioning,
// matchProvisioning, provisioningFor), so the operator that judges the
// configuration and every client that shows the use agree: only a report
// about that revision, that configuration and env counts.
//
// The observation is the ResourceProvisioned the report that speaks for the
// use in env carries, Observed with its phase and reason; when none speaks
// (none reported, stale, another revision's, disagreeing) it is Insufficient
// with the fleet's reason as its detail. [validation.Evaluate] judges it.
func ConfigurationsProvisioned(domain string, c *contract.Contract, digest, env string, names []string,
	raws []RawProvisioning, now time.Time) []evidence.Observation {
	sk := NewServiceKeyDomain(domain, c.Service.Name)
	rev := &ContractRevision{Key: NewRevisionKey(sk, digest), Service: c.Service.Name, Domain: domain, ServiceKey: sk,
		Version: c.Service.Version, Digest: digest, Contract: c}
	snap := &FleetSnapshot{GeneratedAt: now, Revisions: map[RevisionKey]*ContractRevision{rev.Key: rev}}
	for _, n := range names {
		snap.Relationships = append(snap.Relationships, Relationship{FromService: sk, FromRevision: rev.Key, To: n,
			Type: RelationshipConfigRef, Provenance: ProvenanceDeclared, Resolved: true})
	}
	ingestProvisioning(snap, NewMemorySource(SourceKindEvidenceHTTP, SourceKindEvidenceHTTP, nil), raws, now)
	matchProvisioning(snap)
	q := &Query{snap: snap}
	idx := q.provisioningIndex()
	out := make([]evidence.Observation, len(names))
	for i, n := range names {
		st := q.unreportedStatus(provisioningHint{}, OfferingUse{}, env)
		sts, _ := q.provisioningFor(OfferingUse{}, []*Relationship{&snap.Relationships[i]}, rev, idx, provisioningHint{})
		for _, s := range sts {
			if s.Environment == env {
				st = s
			}
		}
		out[i] = provisionedObservation(n, st, now)
	}
	return out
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
