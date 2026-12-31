package fleet

import (
	"cmp"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/finding"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// MaxImplementationItems bounds the consumers and the joined resources an
// offering's implementation lists, on a list row and a detail alike, so
// every surface answers the same items.
const MaxImplementationItems = 20

// The conformance states of a bound adapter (see [AdapterConformance]).
const (
	ConformanceConformant    = "conformant"
	ConformanceNotConformant = "notConformant"
	ConformanceUnknown       = "unknown"
)

// The ways a consumer configuration names what it consumes (see
// [ConfigurationPortability.Via]).
const (
	ViaOffering  = "offering"
	ViaInterface = "interface"
)

// OfferingImplementation is what an OFFERING that implements a canonical
// interface says beyond its providers: the interface, every adapter its
// producers file binds per environment and class with that adapter's
// conformance, the composites of a bound adapter's target the view holds
// (joined to the offering, portable) and the portability of every consumer
// configuration, read through the one interface resolver (MQ1).
type OfferingImplementation struct {
	Interface ImplementedInterface `json:"interface"`
	Adapters  []AdapterBinding     `json:"adapters" nullable:"false"`
	// AllowedAccounts is the cloud accounts the offering's claims may reach
	// (producers.yaml allowedAccounts); empty is every account.
	AllowedAccounts []string `json:"allowedAccounts,omitempty" doc:"The cloud accounts the offering's claims may reach; absent is every account a producer's identity names"`
	// Unread says why the producers file could not be read: the adapters
	// are then unknown, never none.
	Unread string `json:"unread,omitempty" doc:"Why the offering's producers file could not be read; the adapters are then unknown"`
	// Overlay and EnvOverlays are the defaults, limits and hidden fields
	// the offering sets on its interface's fields (D2, producers.yaml
	// overlay and adapters.<env>.overlay).
	Overlay     map[string]any            `json:"overlay,omitempty" doc:"The defaults, limits and hidden fields (x-pacto-hidden) the offering sets on its interface's fields in every environment (producers.yaml overlay)"`
	EnvOverlays map[string]map[string]any `json:"envOverlays,omitempty" doc:"Per environment, the overlay that narrows the offering's overlay further there (producers.yaml adapters.<env>.overlay)"`
	Resources   JoinedResources           `json:"resources"`
	Portability ImplementationPortability `json:"portability"`
}

// ImplementedInterface is the canonical interface an offering implements:
// its pinned reference and name and, when this view holds its revision,
// its version, category and family.
type ImplementedInterface struct {
	Ref      string `json:"ref"`
	Name     string `json:"name"`
	Read     bool   `json:"read" doc:"Whether this view holds the interface's revision; version, category and family are unknown otherwise"`
	Version  string `json:"version,omitempty"`
	Category string `json:"category,omitempty"`
	Family   string `json:"family,omitempty"`
}

// AdapterBinding is one adapter the offering's producers file binds: the
// environment ("" for every environment that does not override it) and
// class ("" for every class) it serves, the binding path that names it,
// its pinned reference and, when this view holds it, its adapter key and
// target, with its conformance.
type AdapterBinding struct {
	Environment string `json:"environment,omitempty" doc:"The environment it serves; absent for every environment that does not override it"`
	Class       string `json:"class,omitempty" doc:"The class it serves; absent for every class"`
	At          string `json:"at" doc:"The producers.yaml path that binds it"`
	Ref         string `json:"ref"`
	Adapter     string `json:"adapter,omitempty" doc:"Its adapter key; absent when this view does not hold the adapter"`
	Version     string `json:"version,omitempty" doc:"The adapter's version; absent when this view does not hold the adapter"`
	Target      string `json:"target,omitempty" doc:"The apiVersion and kind it writes"`
	// Values is the platform values set beside it: adapterValues for the
	// default adapter, an environment's own values for its adapter.
	Values      map[string]any     `json:"values,omitempty" doc:"The platform values set beside this binding: adapterValues for the default adapter, the environment's values for its own"`
	Conformance AdapterConformance `json:"conformance"`
}

// AdapterConformance is whether a bound adapter implements the interface
// (D14): the static leg run again over the two bundles, then the
// conformance proofs a source read, judged as the offering gate judges
// them. The classes it serves, the core domains it narrows and each
// guarantee as verified (the live leg observed it) or attested.
type AdapterConformance struct {
	State        string                 `json:"state" enum:"conformant,notConformant,unknown"`
	Reason       string                 `json:"reason,omitempty"`
	Serves       []string               `json:"serves,omitempty"`
	Narrows      []string               `json:"narrows,omitempty"`
	Guarantees   []adapterkit.Guarantee `json:"guarantees,omitempty"`
	Brownfield   bool                   `json:"brownfield,omitempty" doc:"Its proof was taken on a brownfield platform: a change of the target XRD or a class Composition since then is drift, the reason names it"`
	SelfAttested bool                   `json:"selfAttested,omitempty" doc:"Its only current proof is attested by its own publisher, so a person signs each binding of it"`
}

// JoinedResources are the composites of a bound adapter's target the view
// holds: the platform's existing resources, joined to the offering and
// portable, at most MaxImplementationItems.
type JoinedResources struct {
	Total     int               `json:"total"`
	Truncated bool              `json:"truncated,omitempty"`
	Items     []ManagedResource `json:"items" nullable:"false"`
}

// ImplementationPortability tallies and lists the consumer configurations
// of an implementing offering by portability, at most
// MaxImplementationItems.
type ImplementationPortability struct {
	Portable    int                        `json:"portable"`
	NonPortable int                        `json:"nonPortable"`
	Truncated   bool                       `json:"truncated,omitempty"`
	Items       []ConfigurationPortability `json:"items" nullable:"false"`
}

// ConfigurationPortability is one consumer configuration of the offering
// (D12): what its ref names (the offering itself, or the interface that
// resolves to the offering in Environments), whether it is portable, the
// adapters it is tied to and why.
type ConfigurationPortability struct {
	Consumer      EntityRef           `json:"consumer"`
	Configuration string              `json:"configuration"`
	Via           string              `json:"via" enum:"offering,interface"`
	Environments  []string            `json:"environments,omitempty" doc:"On an interface reference: the environments the platform map resolves it to this offering in"`
	Portable      bool                `json:"portable"`
	Adapters      []string            `json:"adapters,omitempty" doc:"The adapter keys the configuration is tied to"`
	Reasons       []PortabilityReason `json:"reasons,omitempty"`
	// KeysUnread says why the adapter-prefixed keys its workloads read are
	// unknown: one reads a managed resource's connection Secret whole, and
	// Pacto holds no grant to read Secret data.
	KeysUnread string `json:"keysUnread,omitempty" doc:"Why the adapter-prefixed output keys its workloads read are unknown: a workload reads a connection Secret whole and Pacto reads no Secret data. Unknown is never portable or not"`
}

// PortabilityReason is one reason a configuration is not portable: the
// code (OFFERING_NOT_PORTABLE for a reference to the offering instead of
// its interface, EXTENSION_NOT_PORTABLE for an extension set or an
// adapter-prefixed output key read, ADAPTER_PARTIAL_COVERAGE for a class a
// bound adapter does not serve), where and what.
type PortabilityReason struct {
	Code    string `json:"code" enum:"OFFERING_NOT_PORTABLE,EXTENSION_NOT_PORTABLE,ADAPTER_PARTIAL_COVERAGE"`
	Field   string `json:"field"`
	Message string `json:"message"`
}

// implementation is what one implementing offering's facts are read from.
type implementation struct {
	q        *Query
	offering string
	rev      *ContractRevision // the implementing provider revision
	iface    *ContractRevision // nil when not in view
	binding  producer.Binding
	adapters validation.OfferingAdapters
	keys     []string // every adapter key bound, sorted
	// pinned holds, per consumer revision, the configuration refs that
	// resolve to a provider of the offering.
	pinned map[RevisionKey]map[string]bool
}

// OfferingImplementation is what the offering named says of the canonical
// interface it implements, nil when no visible provider implements one.
// Impact reads consumers and adapters through it.
func (q *Query) OfferingImplementation(offering string) *OfferingImplementation {
	return q.offeringImplementation(offering, q.offeringProviders(offering))
}

// offeringImplementation is [Query.OfferingImplementation] over providers.
func (q *Query) offeringImplementation(offering string, providers []*ServiceRecord) *OfferingImplementation {
	im := q.implementationOf(offering, providers)
	if im == nil {
		return nil
	}
	out := &OfferingImplementation{Interface: im.interfaceFacts(), Adapters: []AdapterBinding{}, AllowedAccounts: im.binding.AllowedAccounts, Overlay: im.binding.Overlay}
	for env, a := range im.binding.Adapters {
		if a.Overlay != nil {
			if out.EnvOverlays == nil {
				out.EnvOverlays = map[string]map[string]any{}
			}
			out.EnvOverlays[env] = a.Overlay
		}
	}
	if _, err := bindingOf(im.rev); err != nil {
		out.Unread = "the producers file does not read: " + err.Error()
	}
	conf := map[string]AdapterConformance{}
	refs := im.binding.AdapterRefs()
	for _, at := range slices.Sorted(maps.Keys(refs)) {
		out.Adapters = append(out.Adapters, im.adapterBinding(at, refs[at], conf))
	}
	out.Resources = im.joinedResources()
	out.Portability = im.portability()
	return out
}

// implementationOf reads the implementing offering among providers (the
// first by key whose current revision implements an interface); nil when
// none does.
func (q *Query) implementationOf(offering string, providers []*ServiceRecord) *implementation {
	slices.SortFunc(providers, func(a, b *ServiceRecord) int { return cmp.Compare(a.Key, b.Key) })
	for _, p := range providers {
		rev := q.implementingRevision(p)
		if rev == nil {
			continue
		}
		im := &implementation{q: q, offering: offering, rev: rev, iface: q.revisionAt(rev.Contract.Service.Implements.Ref)}
		im.binding, _ = bindingOf(rev) // an unread file binds nothing; offeringImplementation says why
		im.adapters = validation.OfferingAdapters{Binding: im.binding, ByRef: map[string]validation.OfferingAdapter{}}
		for _, ref := range im.binding.AdapterRefs() {
			if a := q.revisionAt(ref); a != nil {
				if ad, _, err := validation.ReadOfferingAdapter(a.Contract, a.BundleFS()); err == nil {
					im.adapters.ByRef[ref] = ad
					if !slices.Contains(im.keys, ad.Key) {
						im.keys = append(im.keys, ad.Key)
					}
					continue
				}
			}
			im.adapters.Partial = true
		}
		slices.Sort(im.keys)
		return im
	}
	return nil
}

// interfaceFacts is the interface im's offering implements.
func (im *implementation) interfaceFacts() ImplementedInterface {
	ref := im.rev.Contract.Service.Implements.Ref
	out := ImplementedInterface{Ref: ref}
	out.Name, _ = block.InterfaceOf(ref)
	if im.iface != nil && im.iface.Contract.Interface != nil {
		ci := im.iface.Contract.Interface
		out.Read, out.Version, out.Category, out.Family = true, im.iface.Version, ci.Category, ci.Family
		out.Name = cmp.Or(im.iface.Contract.Service.Name, out.Name)
	}
	return out
}

// adapterBinding is the adapter ref bound at the producers.yaml path at,
// its conformance judged once per ref (conf).
func (im *implementation) adapterBinding(at, ref string, conf map[string]AdapterConformance) AdapterBinding {
	b := AdapterBinding{At: at, Ref: ref}
	parts := strings.Split(at, ".")
	switch {
	case parts[0] == "adapterByClass":
		b.Class = parts[1]
	case parts[0] == "adapter":
		b.Values = im.binding.AdapterValues
	case parts[0] == "adapters" && len(parts) == 3:
		b.Environment, b.Values = parts[1], im.binding.Adapters[parts[1]].Values
	case parts[0] == "adapters":
		b.Environment, b.Class = parts[1], parts[3]
	}
	if ad, read := im.adapters.ByRef[ref]; read {
		b.Adapter, b.Version = ad.Key, ad.Bundle.Contract.Service.Version
		if t := ad.Binding.Target; t != nil {
			b.Target = strings.TrimSpace(t.APIVersion + " " + t.Kind)
		}
	}
	c, done := conf[ref]
	if !done {
		c = im.conformance(ref)
		conf[ref] = c
	}
	b.Conformance = c
	return b
}

// conformance is what the view can say of the adapter ref implementing
// im's interface: the static leg run again over both bundles, then the
// proofs a source attached to the adapter's revision, judged as the
// offering plan judges them.
func (im *implementation) conformance(ref string) AdapterConformance {
	unknown := func(why string) AdapterConformance { return AdapterConformance{State: ConformanceUnknown, Reason: why} }
	adapter := im.q.revisionAt(ref)
	switch {
	case adapter == nil:
		return unknown("this view holds no revision of the adapter " + ref)
	case im.iface == nil:
		return unknown("this view holds no revision of the interface " + im.rev.Contract.Service.Implements.Ref + ", so the static leg cannot run")
	}
	rep := adapterkit.Static(kitBundle(im.iface), kitBundle(adapter))
	out := AdapterConformance{Serves: rep.Serves, Narrows: rep.Narrows, Guarantees: rep.Guarantees}
	if len(rep.Refusals) > 0 {
		f := rep.Refusals[0]
		out.State, out.Reason = ConformanceNotConformant, string(f.Code)+" at "+f.Path+": "+f.Message
		return out
	}
	var proofs *adapterkit.Proofs
	if adapter.Provenance != nil {
		proofs = adapter.Provenance.Conformance
	}
	if proofs == nil {
		out.State, out.Reason = ConformanceUnknown, "no source read its conformance proofs"
		return out
	}
	proofs = im.withBrownfield(ref, proofs)
	held, why, refused := proofs.Judge(rep, true)
	switch {
	case refused != "":
		out.State, out.Reason = ConformanceNotConformant, refused
	case why != "":
		out.State, out.Reason = ConformanceUnknown, why
	case held:
		out.State = ConformanceConformant
		self, _, _ := proofs.Judge(rep, false)
		out.SelfAttested = !self
	}
	for _, p := range proofs.Proofs {
		out.Brownfield = out.Brownfield || p.Proof.Brownfield != nil
		if out.State == ConformanceConformant && p.Attests && p.Proof.Stale(rep) == "" {
			out.Guarantees = provenGuarantees(out.Guarantees, p.Proof.Guarantees)
		}
	}
	return out
}

// withBrownfield is proofs with the cluster's current read of the adapter's
// target when the proofs carry none and the adapter binds a target.
func (im *implementation) withBrownfield(ref string, proofs *adapterkit.Proofs) *adapterkit.Proofs {
	t := im.adapters.ByRef[ref].Binding.Target
	if t == nil || proofs.Cluster != nil {
		return proofs
	}
	judged := *proofs
	judged.Cluster = im.q.brownfieldNow(t.Key(), proofs)
	return &judged
}

// provenGuarantees is gs with each guarantee a current proof records as
// verified marked verified: only the live leg verifies one.
func provenGuarantees(gs, proven []adapterkit.Guarantee) []adapterkit.Guarantee {
	out := slices.Clone(gs)
	for i, g := range out {
		if slices.ContainsFunc(proven, func(p adapterkit.Guarantee) bool { return p.Name == g.Name && p.Status != adapterkit.GuaranteeAttested }) {
			out[i].Status = "verified"
		}
	}
	return out
}

// joinedResources is every resource the view holds whose type is the
// target of an adapter im binds: the platform's existing composites, joined
// to the offering. They are read from both stores the view keeps: the
// managed resources a catalog classified and the XRs and claims of an XRD
// (the inferred offering's resources), each object once.
func (im *implementation) joinedResources() JoinedResources {
	types := map[string]bool{}
	for _, ad := range im.adapters.ByRef {
		if t := ad.Binding.Target; t != nil {
			types[t.Key()] = true
		}
	}
	type object struct{ cluster, namespace, name, typ string }
	seen := map[object]bool{}
	var all []ManagedResource
	add := func(r ManagedResource) {
		if k := (object{r.Cluster, r.Namespace, r.Name, r.Type}); types[r.Type] && !seen[k] {
			seen[k] = true
			all = append(all, r)
		}
	}
	for _, k := range slices.Sorted(maps.Keys(im.q.externals)) {
		for _, r := range im.q.externals[k].Resources {
			add(r)
		}
	}
	for _, r := range im.q.snap.offeringResources {
		add(ManagedResource{Source: "crossplane", Type: r.raw.Type, Namespace: r.raw.Namespace, Name: r.raw.Name,
			Cluster: r.raw.Cluster, ClusterName: r.raw.ClusterName, Provenance: ProvenanceInferred,
			ObservedAt: copyTime(r.raw.ObservedAt)})
	}
	slices.SortFunc(all, func(a, b ManagedResource) int {
		return cmp.Or(cmp.Compare(a.Cluster, b.Cluster), cmp.Compare(a.Namespace, b.Namespace),
			cmp.Compare(a.Name, b.Name), cmp.Compare(a.Type, b.Type))
	})
	shown, total, trunc := boundSlice(all, MaxImplementationItems)
	return JoinedResources{Total: total, Truncated: trunc, Items: append([]ManagedResource{}, shown...)}
}

// portability tallies every consumer configuration of im's offering and
// lists the first MaxImplementationItems.
func (im *implementation) portability() ImplementationPortability {
	all := im.consumers()
	out := ImplementationPortability{Items: []ConfigurationPortability{}}
	for _, c := range all {
		if c.Portable {
			out.Portable++
		} else {
			out.NonPortable++
		}
	}
	shown, _, trunc := boundSlice(all, MaxImplementationItems)
	out.Items, out.Truncated = append(out.Items, shown...), trunc
	return out
}

// consumers is every consumer configuration of im's offering, by consumer
// key: the configurations that reference one of its providers and the ones
// that reference its interface and resolve to it in some environment.
func (im *implementation) consumers() []ConfigurationPortability {
	im.pinned = map[RevisionKey]map[string]bool{}
	for _, rel := range im.q.snap.Relationships {
		if p := im.q.snap.Services[rel.ToService]; rel.Type == RelationshipConfigRef && p != nil && p.Offering == im.offering {
			if im.pinned[rel.FromRevision] == nil {
				im.pinned[rel.FromRevision] = map[string]bool{}
			}
			im.pinned[rel.FromRevision][rel.RequestedRef] = true
		}
	}
	var all []ConfigurationPortability
	for _, k := range slices.Sorted(maps.Keys(im.q.snap.Services)) {
		s := im.q.snap.Services[k]
		if s.Inferred() || s.Offering == im.offering {
			continue
		}
		rev := newestReadable(serviceRevisions(im.q.snap, s))
		if rev == nil {
			continue
		}
		all = append(all, im.consumerConfigurations(s, rev)...)
	}
	return all
}

// OfferingConsumers is every consumer configuration of the offering named
// with its portability, unbounded: impact reads consumers through it, the
// interface references the platform map resolves to the offering included.
// None when no visible provider implements an interface.
func (q *Query) OfferingConsumers(offering string) []ConfigurationPortability {
	im := q.implementationOf(offering, q.offeringProviders(offering))
	if im == nil {
		return nil
	}
	return im.consumers()
}

// BoundAdapter is the adapter the pinned ref names, read from this view as
// validation reads it (the one loader of a bound adapter); false when the
// view holds no adapter at that digest.
func (q *Query) BoundAdapter(ref string) (validation.OfferingAdapter, bool) {
	rev := q.revisionAt(ref)
	if rev == nil {
		return validation.OfferingAdapter{}, false
	}
	ad, _, err := validation.ReadOfferingAdapter(rev.Contract, rev.BundleFS())
	return ad, err == nil
}

// offeringProviders is the declared providers of offering.
func (q *Query) offeringProviders(offering string) []*ServiceRecord {
	var out []*ServiceRecord
	for _, s := range q.snap.Services {
		if s.Offering == offering && !s.Inferred() {
			out = append(out, s)
		}
	}
	return out
}

// consumerConfigurations are the configurations of rev, s's newest
// readable revision, that consume im's offering, each judged.
func (im *implementation) consumerConfigurations(s *ServiceRecord, rev *ContractRevision) []ConfigurationPortability {
	var out []ConfigurationPortability
	for i, cfg := range rev.Contract.Configurations {
		if cfg.Ref == "" {
			continue
		}
		c := ConfigurationPortability{Consumer: serviceEntityRef(s), Configuration: cfg.Name}
		switch {
		case im.pinned[rev.Key][cfg.Ref]:
			c.Via = ViaOffering
			c.Reasons = append(c.Reasons, PortabilityReason{Code: string(finding.CodeOfferingNotPortable), Field: configAt(i) + ".ref",
				Message: "it references the offering " + im.offering + " instead of the interface it implements, so it only works where that offering is available"})
		default:
			envs := im.resolvedEnvironments(rev, cfg)
			if len(envs) == 0 {
				continue
			}
			c.Via, c.Environments = ViaInterface, envs
		}
		im.judge(&c, i, cfg, s.Key)
		out = append(out, c)
	}
	return out
}

// resolvedEnvironments are the environments in which cfg, when it
// references a canonical interface, resolves to im's offering through the
// one resolver (block.ResolveInterface over the platform map the view
// read): the environments rev declares, else every one of the map.
func (im *implementation) resolvedEnvironments(rev *ContractRevision, cfg contract.Configuration) []string {
	iface, ok := block.InterfaceOf(cfg.Ref)
	m := im.q.snap.PlatformMap
	if !ok || m == nil {
		return nil
	}
	var envs []string
	for _, e := range rev.Contract.Environments {
		envs = append(envs, e.Name)
	}
	if len(envs) == 0 {
		for _, e := range m.Environments {
			envs = append(envs, e.Name)
		}
	}
	class, _ := cfg.Values[schemax.ClassProperty].(string)
	var out []string
	for _, env := range envs {
		res, re := block.ResolveInterface(*m, env, iface, class, im.q.offeringBinding)
		if re == nil && res.Offering == im.offering {
			out = append(out, env)
		}
	}
	return out
}

// offeringBinding is the producers file of the offering named, as the
// resolver reads it: from its implementing provider's current revision.
func (q *Query) offeringBinding(offering string) (producer.Binding, error) {
	for _, s := range q.snap.Services {
		if s.Offering == offering {
			if rev := q.implementingRevision(s); rev != nil {
				return bindingOf(rev)
			}
		}
	}
	return producer.Binding{}, &NotFoundError{Kind: "offering", ID: offering}
}

// judge adds to c, configuration i (cfg) of the consumer svc, the reasons
// D12 names beside the reference itself: each adapter key it sets
// extensions for, each adapter-prefixed output key its workloads read and a
// class a bound adapter does not serve. It is portable with no reason.
func (im *implementation) judge(c *ConfigurationPortability, i int, cfg contract.Configuration, svc ServiceKey) {
	tie := func(key string) {
		if !slices.Contains(c.Adapters, key) {
			c.Adapters = append(c.Adapters, key)
		}
	}
	ext, _ := cfg.Values[schemax.ExtensionsProperty].(map[string]any)
	for _, key := range slices.Sorted(maps.Keys(ext)) {
		set, _ := ext[key].(map[string]any)
		tie(key)
		c.Reasons = append(c.Reasons, PortabilityReason{Code: string(finding.CodeExtensionNotPortable), Field: configAt(i) + ".values.extensions." + key,
			Message: "it sets " + strings.Join(slices.Sorted(maps.Keys(set)), ", ") + " of adapter " + key + ": it only works where that adapter is bound"})
	}
	for _, key := range im.keys {
		if read := im.q.snap.prefixedKeys(svc, key); len(read) > 0 {
			tie(key)
			c.Reasons = append(c.Reasons, PortabilityReason{Code: string(finding.CodeExtensionNotPortable), Field: "workloads",
				Message: "a workload reads " + strings.Join(read, ", ") + ", output keys only adapter " + key + " writes"})
		}
	}
	if whole := im.q.snap.wholeConnectionReads(svc); len(whole) > 0 {
		c.KeysUnread = "a workload reads the whole connection Secret " + strings.Join(whole, ", ") +
			": Pacto reads no Secret data, so which adapter-prefixed keys it uses is unknown"
	}
	if class, _ := cfg.Values[schemax.ClassProperty].(string); class != "" {
		for _, ad := range im.boundAdapters() {
			if !slices.Contains(ad.Classes, class) {
				c.Reasons = append(c.Reasons, PortabilityReason{Code: string(finding.CodeAdapterPartialCoverage), Field: configAt(i) + ".values.class",
					Message: "class " + class + " is not one adapter " + ad.Key + " serves (" + strings.Join(ad.Classes, ", ") + ")"})
			}
		}
	}
	slices.Sort(c.Adapters)
	c.Portable = len(c.Reasons) == 0
}

// boundAdapters is every adapter im binds that the view read, once each, by key.
func (im *implementation) boundAdapters() []validation.OfferingAdapter {
	var out []validation.OfferingAdapter
	for _, ref := range slices.Sorted(maps.Values(im.binding.AdapterRefs())) {
		if ad, read := im.adapters.ByRef[ref]; read && !slices.ContainsFunc(out, func(o validation.OfferingAdapter) bool { return o.Key == ad.Key }) {
			out = append(out, ad)
		}
	}
	return out
}

// configAt is the contract path of configuration i.
func configAt(i int) string { return "configurations[" + strconv.Itoa(i) + "]" }
