package fleet

import (
	"cmp"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// UseConsumer is one service that sends to a service through a use (a
// service_reference edge of its newest revision): where it sets the use,
// the name it uses, the environment and cluster of its target, the tenant
// the allow entry that admits it maps it to, whether it is admitted (nil
// when unknown: the provider's allow list was not read inline) and the
// label an allow entry names it by.
type UseConsumer struct {
	Service     ServiceKey `json:"service"`
	Label       string     `json:"label" doc:"The service as an allow entry names it, <business domain>/<name>; with no business domain read, its registry domain and name"`
	Via         string     `json:"via"`
	Serves      string     `json:"serves,omitempty"`
	Environment string     `json:"environment,omitempty"`
	Cluster     string     `json:"cluster,omitempty"`
	Tenant      string     `json:"tenant,omitempty"`
	Admitted    *bool      `json:"admitted,omitempty"`
}

// UseConsumers are the services whose newest revision uses the service
// name names, sorted by service and via; nil for none or an unknown
// service.
func (q *Query) UseConsumers(name string) []UseConsumer {
	s, err := q.resolveService(name)
	if err != nil {
		return nil
	}
	return q.useConsumersOf(s)
}

// useConsumersOf are the services whose newest revision uses s (see
// [Query.UseConsumers]).
func (q *Query) useConsumersOf(s *ServiceRecord) []UseConsumer {
	provider := NewestRevision(q.snap, s, func(r *ContractRevision) bool { return r.Contract != nil })
	var out []UseConsumer
	for _, rel := range q.snap.Relationships {
		if rel.Type != RelationshipServiceRef || rel.ToService != s.Key {
			continue
		}
		rec := q.snap.Services[rel.FromService]
		newest := NewestRevision(q.snap, rec, func(r *ContractRevision) bool { return r.Contract != nil })
		if newest == nil || newest.Key != rel.FromRevision {
			continue
		}
		serves, _, _ := UsedName(q.snap, rel)
		env, cluster := ConsumerPlace(q.snap, rec, rel.Cluster)
		c := UseConsumer{Service: rec.Key, Label: entryLabel(rec), Via: rel.Via, Serves: serves, Environment: env, Cluster: cluster}
		c.Tenant, c.Admitted = q.admission(provider, s.Name, rec, newest, rel.Via, serves, env)
		out = append(out, c)
	}
	slices.SortFunc(out, func(a, b UseConsumer) int {
		return cmp.Or(strings.Compare(string(a.Service), string(b.Service)), strings.Compare(a.Via, b.Via))
	})
	return out
}

// entryLabel is rec as an allow entry names it, <business domain>/<name>
// (block.Admit.Admits reads the same); with no business domain read, its
// registry domain and name, or its name alone in the default domain.
func entryLabel(rec *ServiceRecord) string {
	domain, name := ParseServiceKey(rec.Key)
	if d := cmp.Or(rec.BusinessDomain, domain); d != "" {
		return d + "/" + name
	}
	return name
}

// admission is the tenant and admitted state of consumer rec, running rev
// in env, using serves from provider (named name) through the use at via:
// the allow list of provider's configuration that serves it, read inline
// (block.Admitting). Admitted is nil when no such list is read, since an
// environment file may set it.
// ponytail: inline values only; environment files of the provider are not
// read, so a list set only there answers unknown.
func (q *Query) admission(provider *ContractRevision, name string, rec *ServiceRecord, rev *ContractRevision, via, serves, env string) (string, *bool) {
	if provider == nil {
		return "", nil
	}
	cfgName, path, _ := strings.Cut(via, ".")
	i := slices.IndexFunc(rev.Contract.Configurations, func(c contract.Configuration) bool { return c.Name == cfgName })
	v, _ := schemax.Slot{Path: path}.Value(rev.Contract.Configurations[i].Values).(string)
	u, _ := block.ParseUseValue(v)
	cfg, sv, found := q.servingConfiguration(provider, u.Configuration, serves)
	if !found {
		return "", nil
	}
	at := cmp.Or(u.Environment, env)
	if sv.Allow == "" || sv.Allow == contract.ServeAllowAny {
		ok := block.Admits(sv, cfg.Values, name, rec.BusinessDomain, rec.Name, env, at)
		return "", &ok
	}
	e, ok := block.Admitting(sv, cfg.Values, rec.BusinessDomain, rec.Name, env, at)
	if list, _ := (schemax.Slot{Path: sv.Allow}).Value(cfg.Values).([]any); ok || list != nil {
		return e.Tenant(), &ok
	}
	return "", nil
}

// servingConfiguration is the configuration of provider (the one named
// configuration, when named) whose interface serves serves, with its
// serves entry; false when none does.
func (q *Query) servingConfiguration(provider *ContractRevision, configuration, serves string) (contract.Configuration, contract.InterfaceServe, bool) {
	for _, cfg := range provider.Contract.Configurations {
		iface := q.revisionAt(cfg.Ref)
		if iface != nil && iface.Contract.Interface == nil && iface.Contract.Service.Implements != nil {
			iface = q.revisionAt(iface.Contract.Service.Implements.Ref)
		}
		if iface == nil || iface.Contract.Interface == nil || configuration != "" && configuration != cfg.Name {
			continue
		}
		if i := slices.IndexFunc(iface.Contract.Interface.Serves, func(sv contract.InterfaceServe) bool { return sv.Name == serves }); i >= 0 {
			return cfg, iface.Contract.Interface.Serves[i], true
		}
	}
	return contract.Configuration{}, contract.InterfaceServe{}, false
}

// servesName reports whether the newest revision of s has a configuration
// whose interface serves name (servingConfiguration): what a field naming
// a service by what it serves (x-pacto-service) offers.
func (q *Query) servesName(s *ServiceRecord, name string) bool {
	rev := NewestRevision(q.snap, s, func(r *ContractRevision) bool { return r.Contract != nil })
	if rev == nil {
		return false
	}
	_, _, found := q.servingConfiguration(rev, "", name)
	return found
}

// ConsumerPlace is the environment and cluster of rec's target whose
// cluster is uid (any of its targets when uid is ""): the cluster's name,
// else uid. Both "" when no target matches.
func ConsumerPlace(snap *FleetSnapshot, rec *ServiceRecord, uid string) (env, cluster string) {
	for _, tk := range slices.Sorted(slices.Values(rec.Targets)) {
		if t := snap.Targets[tk]; t != nil && (uid == "" || t.Cluster == uid) {
			return t.Environment, cmp.Or(t.ClusterName, t.Cluster)
		}
	}
	return "", uid
}

// SignedRevision is the newest revision of the service named name in
// registry domain whose publisher signature verified, the one delivery and
// the kernel read a service's allow list and business domain from; nil
// when Pacto read none. judged says Pacto read a signature verdict for one
// of its revisions, so nil with judged is a service none of whose
// revisions verified.
func (q *Query) SignedRevision(domain, name string) (rev *ContractRevision, judged bool) {
	var rec *ServiceRecord
	for _, s := range q.snap.Services {
		if s.Name == name && s.Domain == domain {
			rec = s
			break
		}
	}
	rev = NewestRevision(q.snap, rec, func(r *ContractRevision) bool {
		judged = judged || r.Provenance != nil && r.Provenance.Signature.Status != SignatureUnknown
		return r.Contract != nil && r.Provenance != nil && r.Provenance.Signature.Status == SignatureVerified
	})
	return rev, judged
}

// UseAdmits says whether the newest signature-verified revision of the
// service u names in registry domain admits the consumer (its business
// domain and name) running in env to use what it serves as serves
// (block.Admits): the check delivery runs against what the provider
// signed, never an unsigned newer tag. nil when Pacto read no such
// revision or no configuration of it that serves serves.
func (q *Query) UseAdmits(domain string, u block.UseValue, serves, consumerDomain, consumerName, env string) *bool {
	provider, _ := q.SignedRevision(domain, u.Service)
	if provider == nil {
		return nil
	}
	cfg, sv, found := q.servingConfiguration(provider, u.Configuration, serves)
	if !found {
		return nil
	}
	ok := block.Admits(sv, cfg.Values, u.Service, consumerDomain, consumerName, env, cmp.Or(u.Environment, env))
	return &ok
}
