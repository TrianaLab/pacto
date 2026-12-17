package delivery

import (
	"maps"
	"slices"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// Workload-identity ingest: a configuration whose interface serves an entry
// with an allow list (contract.InterfaceServe.Allow) trusts, for each entry
// of the list, the ServiceAccount token of the admitted service on the
// clusters placement names for it. The planner writes that trust into the
// claim beside the allow list (TrustProperty) and, on the other side, the
// ServiceAccount into a use whose sibling auth.mode is WorkloadIdentity, so
// both sides compute one name from the allow entry alone.
const (
	// TrustProperty is the sibling of an allow list the planner writes the
	// trust of its entries into ([]IngestTrust); a value a consumer wrote
	// there is dropped.
	TrustProperty = "trust"
	// IdentityModePath and IdentityAccountPath are the siblings of a use
	// that ask for workload identity and that the planner writes the
	// ServiceAccount into.
	IdentityModePath    = "auth.mode"
	IdentityAccountPath = "auth.serviceAccount"
	// WorkloadIdentity is the IdentityModePath value that asks for it.
	WorkloadIdentity = "workloadIdentity"
)

// IngestPlace is what the trust of an ingest reads beside where its claims
// render (RenderPlace.Ingest).
type IngestPlace struct {
	// Rules are the rules of the verified placement policy; none trusts
	// nothing.
	Rules []PlacementRule
}

// ingestPlan writes the ingest trust and the workload identities of both
// sides of a provision plan (ingestRequests).
func ingestPlan(in ProvisionInput, from, to map[string]*request) {
	known := KnownClusters(in.Place, in.Snapshot, in.Reports)
	for _, reqs := range []map[string]*request{from, to} {
		ingestRequests(reqs, in.Service.Domain, in.Service.Name, in.Environment, in.Place.Ingest.Rules, known)
	}
}

// MaxIngestTrust bounds the pairs one claim carries (ProvisionChange.Trust).
const MaxIngestTrust = 512

// IngestTrust is one (cluster, subject) pair an ingest trusts and the
// tenant it maps the pair to. The ingest reads the cluster's issuer from
// the issuers the operator writes (ConfigMap pacto-operator-idp-members):
// a namespace environment's host cluster, a vcluster's own API server or a
// member cluster, whichever placement names.
type IngestTrust struct {
	Cluster string `json:"cluster" doc:"The uid of the cluster whose ServiceAccount tokens the pair trusts"`
	Subject string `json:"subject" doc:"The token subject, system:serviceaccount:<namespace>:<name>"`
	Tenant  string `json:"tenant" doc:"The tenant the ingest maps the pair to"`
}

// IngestServiceAccount is the ServiceAccount a service of domain sends to
// the served name serves with in environment: ResourceName with the served
// name where a configuration name goes, so the serving side computes it
// from an allow entry before the sending service publishes anything.
func IngestServiceAccount(domain, service, serves, environment string) string {
	return ResourceName(domain, service, serves, environment)
}

// AdmittedTrust is the trust of each entry of allow (an allow list of the
// served name serves, in a claim of environment claimEnv): per entry, the
// clusters the first rule that places the entry's service in its
// environment names (every one of knownClusters when it names none), each
// with the subject of IngestServiceAccount in the namespace PlacedNamespace
// renders there and the entry's tenant. An entry no rule places, or that
// does not parse, trusts nothing. It reads no revision of the admitted
// service, so the trust is the same before and after it publishes.
func AdmittedTrust(rules []PlacementRule, allow []string, serves, claimEnv string, knownClusters []string) []IngestTrust {
	var out []IngestTrust
	for _, s := range allow {
		e, err := block.ParseAllowEntry(s)
		if err != nil {
			continue
		}
		env := claimEnv
		if e.Environment != "" {
			env = e.Environment
		}
		i := slices.IndexFunc(rules, func(r PlacementRule) bool { return r.Places(e.Service, env) })
		if i < 0 {
			continue
		}
		clusters := rules[i].ClusterUIDs
		if len(clusters) == 0 {
			clusters = knownClusters
		}
		sa := IngestServiceAccount(e.Domain, e.Service, serves, env)
		for _, c := range clusters {
			if ns, ok := PlacedNamespace(rules, c, e.Service, env); ok {
				out = append(out, IngestTrust{Cluster: c, Subject: "system:serviceaccount:" + ns + ":" + sa, Tenant: e.Tenant()})
			}
		}
	}
	return out
}

// KnownClusters are the clusters an ingest may trust with no rule naming
// one: this cluster and its hub (place), and every cluster a verified,
// Ready environment report of snap or of reports names, sorted. reports
// are the provisioning reports the plan reads beside snap, the ones the
// operator lists each environment's issuer from, so a cluster whose issuer
// is listed is known even before snap carries its report.
func KnownClusters(place RenderPlace, snap *fleet.FleetSnapshot, reports []fleet.RawProvisioning) []string {
	set := map[string]bool{}
	for _, c := range []string{place.Cluster, place.Hub} {
		if c != "" {
			set[c] = true
		}
	}
	if snap != nil {
		for _, r := range snap.Provisioning {
			if r.Verified && r.Phase == string(evidence.PhaseReady) && r.Cluster != nil {
				set[r.Cluster.UID] = true
			}
		}
	}
	for _, r := range reports {
		if r.Verified && r.Phase == string(evidence.PhaseReady) && r.Cluster != nil {
			set[r.Cluster.UID] = true
		}
	}
	return slices.Sorted(maps.Keys(set))
}

// ingestRequests writes, into each request of reqs in env, the trust of
// every allow list its interface serves (AdmittedTrust, replacing any value
// a consumer wrote) and the ServiceAccount of every use that asks for
// workload identity (IngestServiceAccount of service, recorded in filled).
func ingestRequests(reqs map[string]*request, domain, service, env string, rules []PlacementRule, known []string) {
	for _, r := range reqs {
		if r == nil {
			continue
		}
		for _, s := range r.serves {
			if !allowList(s) {
				continue
			}
			var allow []string
			items, _ := leaf(r.values, s.Allow).([]any)
			for _, it := range items {
				if v, ok := it.(string); ok {
					allow = append(allow, v)
				}
			}
			r.values = cloneValues(r.values)
			// ponytail: the trust of every allow list of the interface lands
			// beside each; one list per interface is all the catalog has.
			r.trust = append(r.trust, AdmittedTrust(rules, allow, s.Name, env, known)...)
			// ponytail: pairs past MaxIngestTrust are dropped, which trusts
			// less, never more; 64 entries on 8 clusters each fit.
			r.trust = r.trust[:min(len(r.trust), MaxIngestTrust)]
			setValue(r.values, siblingPath(s.Allow, TrustProperty), trustValue(r.trust))
		}
		for _, sl := range schemax.Slots(r.doc) {
			if sl.Kind != schemax.SlotUse || sl.Value(r.values) == nil || leaf(r.values, siblingPath(sl.Path, IdentityModePath)) != WorkloadIdentity {
				continue
			}
			at, sa := siblingPath(sl.Path, IdentityAccountPath), IngestServiceAccount(domain, service, sl.Serves, env)
			r.values = cloneValues(r.values)
			setValue(r.values, at, sa)
			if r.filled == nil {
				r.filled = map[string]string{}
			}
			r.filled[at] = sa
		}
	}
}

// cloneValues is a shallow copy of values; setValue copies each object on
// its path, so the copy never writes a map another request shares.
func cloneValues(values map[string]any) map[string]any {
	out := maps.Clone(values)
	if out == nil {
		out = map[string]any{}
	}
	return out
}

// trustValue is trust as claim values: a list of objects, empty for none.
func trustValue(trust []IngestTrust) []any {
	out := []any{}
	for _, t := range trust {
		out = append(out, map[string]any{"cluster": t.Cluster, "subject": t.Subject, "tenant": t.Tenant})
	}
	return out
}

// withTrust is values with trust written beside each allow list serves
// names, as the approved change carries it; values itself when no entry of
// serves has an allow list.
func withTrust(values map[string]any, serves []contract.InterfaceServe, trust []IngestTrust) map[string]any {
	i := slices.IndexFunc(serves, allowList)
	if i < 0 {
		return values
	}
	out := cloneValues(values)
	for _, s := range serves[i:] {
		if allowList(s) {
			setValue(out, siblingPath(s.Allow, TrustProperty), trustValue(trust))
		}
	}
	return out
}

// allowList reports whether s admits services by an allow list.
func allowList(s contract.InterfaceServe) bool {
	return s.Allow != "" && s.Allow != contract.ServeAllowAny
}
