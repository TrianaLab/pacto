package fleet

import (
	"io/fs"
	"maps"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// The entity kinds of canonical interfaces and their adapters (D1): listed
// only when asked for, never consumable and never the provider of an
// offering. One shape, [CanonicalFacts], serves both (MQ8).
const (
	KindInterface EntityKind = "interface"
	KindAdapter   EntityKind = "adapter"
)

// CanonicalFacts is what an INTERFACE or ADAPTER reference says, one shape
// for both kinds: the version of its newest readable revision; on an
// adapter the interface it implements, its adapter key and the target it
// writes; on an interface the adapters of it this view holds; and on both
// the offerings that implement the interface or bind the adapter.
type CanonicalFacts struct {
	Version    string   `json:"version,omitempty"`
	Implements string   `json:"implements,omitempty" doc:"On an adapter: the reference of the interface it implements"`
	Interface  string   `json:"interface,omitempty" doc:"On an adapter: the name of the interface it implements"`
	Adapter    string   `json:"adapter,omitempty" doc:"On an adapter: its adapter key"`
	Target     string   `json:"target,omitempty" doc:"On an adapter: the apiVersion and kind it writes"`
	Adapters   []string `json:"adapters,omitempty" doc:"On an interface: the service keys of its adapters this view holds"`
	Offerings  []string `json:"offerings,omitempty" doc:"The offerings that implement the interface or bind the adapter"`
	// Cost is, on an adapter, what one instance it makes costs as of the
	// snapshot (producer.Cost.Summary of its producers file): where it runs,
	// whether it fits a free tier and each class's price, the same summary
	// block get serves (cold test W8: an adapter's page said nothing of it).
	Cost *producer.CostSummary `json:"cost,omitempty" doc:"On an adapter: where an instance runs, whether it fits a free tier and each class's price, as its producers file declares"`
}

// LimitationPlatformMapUnread: a source could not read the platform map the
// installation publishes, so no interface reference resolves to an
// offering through it; the source's own state is unchanged.
const LimitationPlatformMapUnread = "PLATFORM_MAP_UNREAD"

// canonicalKind is the kind rev's contract publishes as when it is an
// interface or an adapter, "" otherwise.
func canonicalKind(rev *ContractRevision) EntityKind {
	switch {
	case rev == nil || rev.Contract == nil:
		return ""
	case rev.Contract.Interface != nil:
		return KindInterface
	case rev.Contract.Service.Implements != nil && rev.Contract.Service.Implements.Adapter != "":
		return KindAdapter
	}
	return ""
}

// listed reports whether s is a service row, tally or count: no canonical
// interface or adapter, which Build classifies once (see
// [ServiceRecord.Canonical]) and which lists as its own kind alone, and no
// service only a preview tried ([ServiceRecord.Tried]): a try is no live
// service.
func (s *ServiceRecord) listed() bool { return s.Canonical == "" && s.External == "" && !s.tried }

// canonicalListRefs is one row per service Build classified as kind (an
// interface or an adapter).
func (q *Query) canonicalListRefs(kind EntityKind) []EntityRef {
	var refs []EntityRef
	for _, s := range q.snap.Services {
		if s.Canonical == kind {
			refs = append(refs, q.canonicalRef(s, newestReadable(serviceRevisions(q.snap, s))))
		}
	}
	return refs
}

// canonicalRef is the row of s, an interface or adapter whose newest
// readable revision is rev.
func (q *Query) canonicalRef(s *ServiceRecord, rev *ContractRevision) EntityRef {
	ref := serviceEntityRef(s)
	ref.Kind = canonicalKind(rev)
	facts := &CanonicalFacts{Version: rev.Version}
	c := rev.Contract
	if ci := c.Interface; ci != nil {
		ref.Category, ref.Family = ci.Category, ci.Family
		for _, a := range q.snap.Services {
			if a.Canonical != KindAdapter {
				continue
			}
			arev := newestReadable(serviceRevisions(q.snap, a))
			if name, _ := block.InterfaceOf(arev.Contract.Service.Implements.Ref); name == s.Name {
				facts.Adapters = append(facts.Adapters, string(a.Key))
			}
		}
		slices.Sort(facts.Adapters)
	} else {
		facts.Implements, facts.Adapter = c.Service.Implements.Ref, c.Service.Implements.Adapter
		facts.Interface, _ = block.InterfaceOf(facts.Implements)
		if iface := q.revisionAt(facts.Implements); iface != nil && iface.Contract.Interface != nil {
			ref.Category, ref.Family = iface.Contract.Interface.Category, iface.Contract.Interface.Family
		}
		if b, err := bindingOf(rev); err == nil {
			if b.Target != nil {
				facts.Target = strings.TrimSpace(b.Target.APIVersion + " " + b.Target.Kind)
			}
			facts.Cost = new(b.Cost.Summary(q.AsOf()))
		}
	}
	facts.Offerings = q.offeringsUsing(ref.Kind, s.Name, rev)
	ref.Canonical = facts
	return ref
}

// offeringsUsing is the offerings whose current provider revision
// implements the interface name (kind interface) or binds the adapter rev
// (kind adapter), sorted.
func (q *Query) offeringsUsing(kind EntityKind, name string, rev *ContractRevision) []string {
	var out []string
	for _, s := range q.snap.Services {
		cur := q.implementingRevision(s)
		if cur == nil || slices.Contains(out, s.Offering) {
			continue
		}
		iface, _ := block.InterfaceOf(cur.Contract.Service.Implements.Ref)
		if kind == KindInterface && iface == name || kind == KindAdapter && bindsRevision(cur, rev, q) {
			out = append(out, s.Offering)
		}
	}
	slices.Sort(out)
	return out
}

// bindsRevision reports whether the producers file of offering, an
// implementing offering's revision, binds adapter.
func bindsRevision(offering, adapter *ContractRevision, q *Query) bool {
	b, err := bindingOf(offering)
	if err != nil {
		return false
	}
	for _, ref := range b.AdapterRefs() {
		if q.revisionAt(ref) == adapter {
			return true
		}
	}
	return false
}

// implementingRevision is the current revision of s, a declared provider of
// an offering, when it implements a canonical interface; nil otherwise.
func (q *Query) implementingRevision(s *ServiceRecord) *ContractRevision {
	if s.Offering == "" || s.Inferred() {
		return nil
	}
	cur := q.providerCurrentRevision(s)
	if cur == nil || cur.Contract == nil || cur.Contract.Service.Implements == nil || cur.Contract.Service.Implements.Adapter != "" {
		return nil
	}
	return cur
}

// revisionAt is the revision of this view whose digest ref pins, nil when
// ref pins none or no revision has it: a repository rewritten by an import
// keeps the digest, so the digest alone names the content.
func (q *Query) revisionAt(ref string) *ContractRevision {
	_, dgst, err := ParseCanonicalOCIRef(contract.OCIScheme + contract.TrimOCIScheme(ref))
	if err != nil {
		return nil
	}
	var match *ContractRevision
	for _, rev := range q.snap.Revisions {
		if rev.Digest == dgst.String() && rev.Contract != nil && (match == nil || rev.Key < match.Key) {
			match = rev
		}
	}
	return match
}

// bindingOf is the producers file rev's bundle holds; an absent file binds
// nothing.
func bindingOf(rev *ContractRevision) (producer.Binding, error) {
	fsys := rev.BundleFS()
	if fsys == nil {
		return producer.Binding{}, fs.ErrNotExist
	}
	data, _ := fs.ReadFile(fsys, producer.OfferingFile)
	return producer.ParseBinding(data)
}

// kitBundle is rev as the conformance kit reads it.
func kitBundle(rev *ContractRevision) adapterkit.Bundle {
	return adapterkit.Bundle{Ref: rev.ResolvedRef, Contract: rev.Contract, Files: adapterkit.FilesOf(rev.BundleFS())}
}

// validTaxonomyFilter reports whether s is a category (family false) or a
// family (family true) the contract schema's closed table names.
func validTaxonomyFilter(family bool) func(string) bool {
	return func(s string) bool {
		if family {
			return validation.KnownFamily(s)
		}
		_, ok := validation.InterfaceTaxonomy()[s]
		return ok
	}
}

// taxonomyMatches is the one category and family filter every surface
// shares (MQ7): an unset filter keeps every row, a set one only the
// interface, adapter and offering rows classified so.
func taxonomyMatches(r EntityRef, f EntityFilter) bool {
	return (f.Category == "" || r.Category == f.Category) && (f.Family == "" || r.Family == f.Family)
}

// The offering origins [EntityFilter.Origin] keeps.
const (
	OriginStarter = "starter"
	OriginOwn     = "own"
)

func validOrigin(v string) bool { return v == OriginStarter || v == OriginOwn }

// originMatches keeps an offering row of the origin asked: imported from the
// Pacto starter catalog, or the platform's own; an unset origin keeps every row.
func originMatches(r EntityRef, origin string) bool {
	if origin == "" {
		return true
	}
	return slices.ContainsFunc(r.ImportedFrom, func(c string) bool { return strings.Contains(c, StarterCatalog) }) == (origin == OriginStarter)
}

// replacesStarter is the starter offering r, an offering row, replaces: its
// name when r is the platform's own (OriginOwn) and starter, the offering
// names of the starter catalog (BuildOptions.StarterOfferings), holds it,
// which the starter import then leaves out because the platform's own wins
// by name (catalogpack.Keeps); "" otherwise.
func replacesStarter(r EntityRef, starter []string) string {
	if r.Kind == KindOffering && originMatches(r, OriginOwn) && slices.Contains(starter, r.Key) {
		return r.Key
	}
	return ""
}

// TaxonomyText is the closed table as one line, for flag help and errors:
// "database (relational, document, ...); cache (keyValue); ...".
func TaxonomyText() string {
	t := validation.InterfaceTaxonomy()
	parts := make([]string, 0, len(t))
	for _, c := range slices.Sorted(maps.Keys(t)) {
		parts = append(parts, c+" ("+strings.Join(t[c], ", ")+")")
	}
	return strings.Join(parts, "; ")
}

// canonicalDetail is the detail of the interface or adapter (kind) the
// service key names: its reference, with the same facts as its list row.
func (q *Query) canonicalDetail(kind EntityKind, key string) (*EntityDetail, error) {
	s := q.snap.Services[ServiceKey(key)]
	if s == nil || s.Canonical != kind {
		return nil, &NotFoundError{Kind: string(kind), ID: key}
	}
	return &EntityDetail{Meta: q.productMetaWith(nil), Entity: q.canonicalRef(s, newestReadable(serviceRevisions(q.snap, s)))}, nil
}

// MovesTo is the canonical offering the consumers of offering move to once
// a person mapped the inferred offering it was accepted from to an
// interface (D17): the first offering, by name, binding an adapter accepted
// from that same inferred offering; "" when none does.
func (q *Query) MovesTo(offering string) string {
	from := map[string]bool{}
	for _, s := range q.offeringProviders(offering) {
		from[s.offeringFrom] = s.offeringFrom != ""
	}
	var out []string
	for _, a := range q.snap.Services {
		if from[a.offeringFrom] && a.Canonical == KindAdapter {
			out = append(out, q.offeringsUsing(KindAdapter, a.Name, newestReadable(serviceRevisions(q.snap, a)))...)
		}
	}
	slices.Sort(out)
	if len(out) == 0 {
		return ""
	}
	return out[0]
}

// BrownfieldTarget is one composite kind a cluster defines (Target, its
// <group>/<Kind>) and the hashes of its XRD and Compositions there now.
type BrownfieldTarget struct {
	Target string `json:"target"`
	adapterkit.Brownfield
}

// BrownfieldTargets is bs by target: what adapterkit.Proofs.Targets holds
// for the cluster bs was read in.
func BrownfieldTargets(bs []BrownfieldTarget) map[string]adapterkit.Brownfield {
	out := make(map[string]adapterkit.Brownfield, len(bs))
	for _, b := range bs {
		out[b.Target] = b.Brownfield
	}
	return out
}

// brownfieldNow is target as the cluster a proof of p names holds it now,
// nil when no source read it there: a brownfield proof is then unknown,
// never held.
func (q *Query) brownfieldNow(target string, p *adapterkit.Proofs) *adapterkit.Brownfield {
	for _, sp := range p.Proofs {
		for _, b := range q.snap.Brownfield {
			if was := sp.Proof.Brownfield; was != nil && b.Target == target && b.Cluster == was.Cluster {
				now := b.Brownfield
				return &now
			}
		}
	}
	return nil
}
