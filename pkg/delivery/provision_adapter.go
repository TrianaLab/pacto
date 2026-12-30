package delivery

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// AdapterProofs is what the installation's trust made of the conformance
// proofs attached to one adapter a provision binds
// (PlanSources.AdapterProofs).
type AdapterProofs = adapterkit.Proofs

// SignedProof is one conformance proof with its signer.
type SignedProof = adapterkit.SignedProof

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
	req.composition, req.ext, req.extKey = ad.Binding.Composition(req.class), ad.Ext, ad.Key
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
	out = map[string]any{}
	maps.Copy(out, values)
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
// change c renders through, false when c binds none. A change PlanProvision
// made from r always names an adapter r read (bindAdapter refuses one it
// did not), so there is no separate "not read" case.
func changeAdapter(r validation.ResolvedConfigRef, c ProvisionChange) (validation.OfferingAdapter, bool) {
	if r.Adapters != nil && c.Adapter != "" {
		for ref, ad := range r.Adapters.ByRef {
			if sameAdapter(ref, c) {
				return ad, true
			}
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
	return append(out, proofNotes(in, c, r, ad, rep, subject, next)...)
}

// proofNotes judges the conformance proofs of the adapter change c renders
// through, ad, against rep, what the static leg found now
// (adapterkit.Proofs.Judge), a brownfield proof against ad's target as the
// cluster holds it now: none that holds is AdapterNotConformant;
// proofs that were not read, or a brownfield target the cluster was not
// read for, are Unknown.
func proofNotes(in PlanInput, c ProvisionChange, r validation.ResolvedConfigRef, ad validation.OfferingAdapter, rep adapterkit.Report, subject, next string) []note {
	i := slices.IndexFunc(in.Adapters, func(a AdapterProofs) bool { return sameAdapter(a.Ref, c) })
	if i < 0 {
		return []note{{result: Unknown, next: in.Place.unreadNext(next), msg: subject + ": its conformance proofs were not read"}}
	}
	proofs := in.Adapters[i]
	if proofs.Err != "" {
		next = in.Place.unreadNext(next)
	}
	if ad.Binding.Target != nil {
		proofs = proofs.On(ad.Binding.Target.Key())
	}
	held, unknown, refused := proofs.Judge(rep, bindingByPerson(in, r, c))
	switch {
	case held:
		return nil
	case unknown != "":
		return []note{{result: Unknown, next: next, msg: subject + ": " + unknown}}
	}
	return []note{{Fail, refusal.AdapterNotConformant, next, subject + ": " + refused}}
}

// bindingByPerson reports whether a person published the bundle that
// provides the offering r names, whose producers file is the binding, and
// vouched for the adapter change c renders through: the acceptance rule
// accepted it as that person's declaration (fleet.AcceptanceDeclaration),
// so the person is verified, covered by the installation signer policy and
// scoped to it, and the declaration lists the adapter
// (contract.InferredDeclaration.Adapters: one its version adds or changes,
// one a person-declared base vouched for or one its plan named for the
// person to acknowledge). A co-signer classed human is no such person, and
// an adapter a version inherited unnamed keeps its publisher's
// self-attestation refused.
func bindingByPerson(in PlanInput, r validation.ResolvedConfigRef, c ProvisionChange) bool {
	how, _, _, _ := offeringAcceptance(in, r)
	if how != fleet.AcceptanceDeclaration {
		return false
	}
	rec, _ := contract.ReadInferredRecord(r.OfferingFS) // accepted as a declaration: it read
	return slices.ContainsFunc(rec.Declaration.Adapters, func(a string) bool { return sameAdapter(a, c) })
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
	for _, f := range validation.ExtensionValueFindings(*r.Adapters, env, "values", values, nil) {
		code, _ := refusal.Parse(string(f.Code)) // every value finding is a catalog code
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

// OpenConformance verifies a conformance proof bundle with verify, given
// the raw sha256 its statement's subject names, and returns its proof
// (predicate pacto.trianalab.io/adapter-conformance/v1). A field a newer
// kit adds is ignored; one this reader knows must decode.
func OpenConformance(bundle []byte, verify func(bundle, subject []byte) error) (adapterkit.Proof, error) {
	var st struct {
		Type          string           `json:"_type"`
		Subject       []Subject        `json:"subject"`
		PredicateType string           `json:"predicateType"`
		Predicate     adapterkit.Proof `json:"predicate"`
	}
	if _, err := openTolerantStatement(bundle, adapterkit.PredicateConformance, &st); err != nil {
		return adapterkit.Proof{}, err
	}
	var sum []byte
	if len(st.Subject) > 0 {
		sum, _ = hex.DecodeString(st.Subject[0].Digest["sha256"])
	}
	if len(sum) != sha256.Size {
		return adapterkit.Proof{}, errors.New("the statement names no sha256 subject")
	}
	if err := verify(bundle, sum); err != nil {
		return adapterkit.Proof{}, fmt.Errorf("signature: %w", err)
	}
	return st.Predicate, nil
}
