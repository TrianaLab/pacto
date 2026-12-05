package delivery

import (
	"cmp"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/adapterkit"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/producer"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/schemax"
	"github.com/trianalab/pacto/v4/pkg/validation"
)

// AdapterProofs is what the installation's trust made of the conformance
// proofs attached to one adapter a provision binds
// (PlanSources.AdapterProofs): Ref as the offering binds it, Publisher the
// verified signer of the adapter bundle ("" when unknown), each proof with
// its verified signer, Cluster the brownfield target as the cluster holds
// it now (nil when it was not read) and Err why the proofs could not be
// read, which leaves the adapter's conformance unknown, never proven.
type AdapterProofs struct {
	Ref       string
	Publisher string
	Proofs    []SignedProof
	Cluster   *adapterkit.Brownfield
	Err       string
}

// SignedProof is one conformance proof whose signature verified: the
// proof, its signer and whether the installation's trust lists that
// signer with attests: [adapter] (block.Publisher.AttestsFor).
type SignedProof struct {
	Proof   adapterkit.Proof
	Signer  string
	Attests bool
}

// UnreadProofs is AdapterProofs for a reader that reads no conformance
// proofs: each of refs with why, so every adapter's conformance is unknown
// and a person decides.
func UnreadProofs(refs []string, why string) []AdapterProofs {
	out := make([]AdapterProofs, len(refs))
	for i, ref := range refs {
		out[i] = AdapterProofs{Ref: ref, Err: why}
	}
	return out
}

// adapterRefs is every adapter ref the implementing offerings rev's
// configurations reference bind, sorted: the ones a provision reads the
// conformance proofs of.
func adapterRefs(rev Revision) []string {
	var out []string
	for _, r := range rev.ConfigRefs {
		if r.Adapters != nil {
			out = slices.AppendSeq(out, maps.Values(r.Adapters.Binding.AdapterRefs()))
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// bindAdapter fills req, the request of a configuration whose offering r
// implements an interface, with the adapter r binds in env for its class:
// the adapter's repository and digest, the Composition it picks for the
// class (an absent class reads as the adapter's default), the adapter's
// producers file as the request's (its creates, outputs and rendersOn,
// with the offering's secretStore) and the values it renders. why says why
// no adapter is bound or the bound one could not be read.
func bindAdapter(req *request, r validation.ResolvedConfigRef, env string) string {
	a := r.Adapters
	ref, _ := a.Binding.AdapterFor(env, req.class)
	if ref == "" {
		return "offering " + req.provider + " binds no adapter for class " + cmp.Or(req.class, producer.DefaultClass) + " in " + env
	}
	req.adapter, _, req.adapterDigest = contract.SplitOCIRef(contract.TrimOCIScheme(ref))
	ad, read := a.ByRef[ref]
	if !read {
		return "the adapter " + ref + " offering " + req.provider + " binds in " + env + " could not be read"
	}
	req.composition, req.ext = ad.Binding.Composition(req.class), ad.Ext
	b := ad.Binding
	if req.binding != nil {
		b.Outputs.SecretStore = req.binding.Outputs.SecretStore
	}
	req.binding = &b
	req.values, req.dropped = renderValues(req.values, ad, a.Binding, env)
	return ""
}

// renderValues is the values the adapter ad renders in env: the
// consumer's, with extensions only under ad's own key (another adapter's
// are dropped, EXTENSION_NOT_APPLIED), and the platform values the binding
// b sets there for the fields ad's extensions schema marks platform-owned,
// merged under extensions.<key>. Ownership keeps the two sets disjoint, so
// no value overrides another (D8). dropped is the consumer's other
// extension keys, sorted.
func renderValues(values map[string]any, ad validation.OfferingAdapter, b producer.Binding, env string) (out map[string]any, dropped []string) {
	out = maps.Clone(values)
	if out == nil {
		out = map[string]any{}
	}
	ext, _ := values[schemax.ExtensionsProperty].(map[string]any)
	for _, k := range slices.Sorted(maps.Keys(ext)) {
		if k != ad.Key {
			dropped = append(dropped, k)
		}
	}
	mine, _ := ext[ad.Key].(map[string]any)
	mine = maps.Clone(mine)
	if mine == nil {
		mine = map[string]any{}
	}
	platform, _ := b.ValuesFor(env)
	props, _ := ad.Ext["properties"].(map[string]any)
	for k, v := range platform {
		node, _ := props[k].(map[string]any)
		if owner, _ := schemax.Owner(node); node != nil && owner == schemax.OwnerPlatform {
			mine[k] = v
		}
	}
	delete(out, schemax.ExtensionsProperty)
	if len(mine) > 0 {
		out[schemax.ExtensionsProperty] = map[string]any{ad.Key: mine}
	}
	return out, dropped
}

// changeAdapter is the adapter the implementing offering r binds that
// change c renders through, false when c binds none or r did not read it.
func changeAdapter(r validation.ResolvedConfigRef, c ProvisionChange) (validation.OfferingAdapter, bool) {
	if r.Adapters == nil || c.Adapter == "" {
		return validation.OfferingAdapter{}, false
	}
	for ref, ad := range r.Adapters.ByRef {
		if sameAdapter(ref, c) {
			return ad, true
		}
	}
	return validation.OfferingAdapter{}, false
}

// sameAdapter reports whether ref names the adapter c renders through.
func sameAdapter(ref string, c ProvisionChange) bool {
	repo, _, digest := contract.SplitOCIRef(contract.TrimOCIScheme(ref))
	return repo == c.Adapter && digest == c.AdapterDigest
}

// adapterNotes judges the adapter change c renders through (D14): the
// static leg of the conformance kit runs again here over the interface and
// the adapter as the consumer's registry reads them, each refusal a Fail,
// and the adapter must carry a current conformance proof signed by a
// trusted attester (proofNotes). A change of a standalone offering is not
// judged here.
func adapterNotes(in PlanInput, c ProvisionChange, r validation.ResolvedConfigRef) []note {
	ad, ok := changeAdapter(r, c)
	if !ok {
		return nil
	}
	subject := "adapter " + c.Adapter + " of configuration " + c.Configuration
	next := "pacto block test adapter/" + path.Base(c.Adapter)
	if r.Interface == nil {
		return []note{{result: Unknown, next: next, msg: subject + ": the interface its offering implements could not be read, so Pacto cannot run the conformance kit"}}
	}
	rep := adapterkit.Static(*r.Interface, ad.Bundle)
	var out []note
	for _, f := range rep.Refusals {
		out = append(out, note{Fail, f.Code, next, subject + ": " + f.Path + ": " + f.Message})
	}
	return append(out, proofNotes(in, c, r, rep, subject, next)...)
}

// proofNotes judges the conformance proofs of the adapter change c renders
// through against rep, what the static leg found now: one proof signed by
// an identity the trust lists with attests: [adapter], not self-attested
// by the adapter's publisher unless a person signed the offering's
// binding, naming this adapter, interface and core and, for a brownfield
// adapter, matching the cluster's target as it is now, passes. None is
// AdapterNotConformant; proofs that were not read, or a brownfield target
// the cluster was not read for, are Unknown.
func proofNotes(in PlanInput, c ProvisionChange, r validation.ResolvedConfigRef, rep adapterkit.Report, subject, next string) []note {
	i := slices.IndexFunc(in.Adapters, func(a AdapterProofs) bool { return sameAdapter(a.Ref, c) })
	switch {
	case i < 0:
		return []note{{result: Unknown, next: next, msg: subject + ": its conformance proofs were not read"}}
	case in.Adapters[i].Err != "":
		return []note{{result: Unknown, next: next, msg: subject + ": its conformance proofs could not be read: " + in.Adapters[i].Err}}
	}
	a := in.Adapters[i]
	byPerson := bindingByPerson(in, r)
	var why []string
	unread := false
	for _, p := range a.Proofs {
		switch {
		case !p.Attests:
			why = append(why, p.Signer+" is not trusted to attest adapters")
		case a.Publisher != "" && p.Signer == a.Publisher && !byPerson:
			why = append(why, "its publisher "+p.Signer+" attests it and no person signed the offering's binding")
		case p.Proof.Stale(rep) != "":
			why = append(why, p.Proof.Stale(rep))
		case p.Proof.Brownfield != nil && a.Cluster == nil:
			unread = true
		case p.Proof.Brownfield != nil && p.Proof.Drift(*a.Cluster) != "":
			why = append(why, "the platform drifted since its proof: "+p.Proof.Drift(*a.Cluster))
		default:
			return nil
		}
	}
	if unread {
		return []note{{result: Unknown, next: next, msg: subject + ": its brownfield proof names a target XRD and Compositions the cluster was not read for"}}
	}
	if len(why) == 0 {
		why = []string{"no proof is attached"}
	}
	return []note{{Fail, refusal.AdapterNotConformant, next, subject + ": no conformance proof holds: " + strings.Join(why, "; ")}}
}

// bindingByPerson reports whether a person signed the offering r names,
// whose producers file is the binding: one of its verified signers is of
// class human.
func bindingByPerson(in PlanInput, r validation.ResolvedConfigRef) bool {
	i := slices.IndexFunc(in.Offerings, func(o OfferingRevision) bool { return sameRef(o.Ref, r.Ref) })
	if i < 0 || in.Offerings[i].Signature == nil {
		return false
	}
	return slices.ContainsFunc(in.Offerings[i].Signature.Signers, func(s fleet.VerifiedSigner) bool { return s.Class == string(ClassHuman) })
}

// adapterValueNotes is the D11 check of the values the configuration r
// resolved gives in env (its defaults with the environment's values over
// them) against the adapters its offering binds: a key naming no bound
// adapter, a platform-owned field, a value outside the adapter's
// extensions schema, a class the adapter env binds does not serve and an
// environment value on a field the adapter marks contract tier each Fail;
// extensions of an adapter bound only elsewhere are dropped, a note the
// plan shows and the gate does not refuse.
func adapterValueNotes(r validation.ResolvedConfigRef, defaults, given map[string]any, env, subject, next string) []note {
	if r.Adapters == nil {
		return nil
	}
	values, _ := validation.EffectiveValues(defaults, given).(map[string]any)
	info := refusal.CodesOf(refusal.FamilyInfo)
	var out []note
	for _, f := range validation.ExtensionValueFindings(*r.Adapters, env, "values", values) {
		code := refusal.Code(f.Code)
		if slices.Contains(info, code) {
			continue
		}
		out = append(out, note{Fail, code, next, subject + ": " + f.Message})
	}
	class, _ := values[schemax.ClassProperty].(string)
	ref, _ := r.Adapters.Binding.AdapterFor(env, class)
	ad, read := r.Adapters.ByRef[ref]
	ext, _ := given[schemax.ExtensionsProperty].(map[string]any)
	set, _ := ext[ad.Key].(map[string]any)
	for _, p := range changedPaths(nil, set, "") {
		if tier, _ := schemax.TierAt(ad.Ext, strings.Split(p, ".")); read && tier == schemax.TierContract {
			out = append(out, note{Fail, refusal.TierNotTunable, next, subject + ": environment " + env + " sets values.extensions." + ad.Key + "." + p +
				", which adapter " + ad.Key + " marks contract tier: set it once in values"})
		}
	}
	return out
}

// withoutExtensions is values without its extensions; nil stays nil.
func withoutExtensions(values map[string]any) map[string]any {
	if _, set := values[schemax.ExtensionsProperty]; !set {
		return values
	}
	out := maps.Clone(values)
	delete(out, schemax.ExtensionsProperty)
	return out
}
