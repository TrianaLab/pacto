package block

import (
	"context"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// adaptersOf checks the adapters the implementing offering whose files are
// files binds through b, each read by digest (an unpinned ref is
// CheckBinding's OfferingRefNotPinned): an offering whose parameter schema
// is no byte-identical copy of the interface core at the digest it pins,
// or a bundle that is no adapter of the interface the offering implements,
// is AdapterInterfaceMismatch, one key naming two repositories
// AdapterKeyConflict, each adapter passes the conformance kit's static
// leg again (its refusals at the binding path, a partial class coverage a
// note), and the offering's platform values are judged against the
// adapters bound in each environment of available
// (validation.BindingValueFindings). Each adapter needs a current
// conformance proof against the core the offering pins (proofsAt).
func (k *Kernel) adaptersOf(ctx context.Context, files map[string][]byte, b producer.Binding, available []string) ([]refusal.Refusal, []Note) {
	oc, re := ContractOf(Block{Files: files})
	if re != nil {
		return []refusal.Refusal{*re}, nil
	}
	iface, out := k.vendoredCore(ctx, oc, files)
	var notes []Note
	read := validation.OfferingAdapters{Binding: b, ByRef: map[string]validation.OfferingAdapter{}}
	bound := map[string]producer.BoundAdapter{}
	refs := b.AdapterRefs()
	for _, at := range slices.Sorted(maps.Keys(refs)) {
		r := ParseRef(refs[at])
		if _, done := read.ByRef[refs[at]]; done || r.Digest == "" {
			continue
		}
		ad, ab, refused := k.boundAdapter(ctx, oc, r, at)
		if refused != nil {
			out = append(out, *refused)
			continue
		}
		read.ByRef[refs[at]], bound[refs[at]] = ad, producer.BoundAdapter{Key: ad.Key, Binding: ab}
		if iface != nil {
			rep := adapterkit.Static(*iface, ad.Bundle)
			kitOut, kitNotes := staticAt(rep, ad.Bundle.Ref, at)
			out, notes = append(out, kitOut...), append(notes, kitNotes...)
			refused, note := k.proofsAt(ctx, rep, refs[at], at)
			if refused != nil {
				out = append(out, *refused)
			}
			if note != nil {
				notes = append(notes, *note)
			}
		}
	}
	out = append(out, producer.CheckAdapters(b, bound)...)
	return append(out, atOwningLevel(oc, files, b, validation.BindingValueFindings(read, available))...), notes
}

// atOwningLevel is refused with each platform value the binding b sets on
// a field teams fill (a property of the offering's core, a copy of the
// interface's) refused at the level that owns it (unified audit R13-33,
// RC80): its default is the interface's, so the refusal names level 3 and
// its next step is the interface's defaults edit with the value the
// caller gave, never the offering's plan again with nothing set.
func atOwningLevel(oc *contract.Contract, files map[string][]byte, b producer.Binding, refused []refusal.Refusal) []refusal.Refusal {
	params, _ := offeringParams(oc.Configurations, files)
	props, _ := params["properties"].(map[string]any)
	im := oc.Service.Implements
	if len(props) == 0 || im == nil {
		return refused
	}
	iface := ParseRef(im.Ref).Repo
	registry, _, ok := strings.Cut(iface, "/interfaces/")
	if !ok {
		registry = path.Dir(iface)
	}
	for i, r := range refused {
		field := r.Path[strings.LastIndex(r.Path, ".")+1:]
		node, core := props[field].(map[string]any)
		if r.Code != refusal.ParameterNotDeclared || !core || !strings.HasPrefix(r.Path, "adapter") {
			continue
		}
		node = maps.Clone(node)
		node["default"] = bindingValue(b, r.Path)
		name := path.Base(iface)
		refused[i].WithMessage("The field " + field + " is one teams fill, owned by the interface " + name + " (" + LevelName(3) +
			"): its default is set there for every offering of it, never by the offering (" + LevelName(2) + "), which sets only its adapters' platform fields")
		call := CallOf(Change{Kind: KindInterface, Name: name, Registry: registry}, map[string]any{"core.properties." + field: node})
		_ = refused[i].Corrects(call.CLI, call.MCP) // sets it in place
	}
	return refused
}

// bindingValue is the value b sets at the binding path at
// (adapterValues.<field> or adapters.<env>.values.<field>).
func bindingValue(b producer.Binding, at string) any {
	if f, ok := strings.CutPrefix(at, "adapterValues."); ok {
		return b.AdapterValues[f]
	}
	rest, _ := strings.CutPrefix(at, "adapters.")
	env, f, _ := strings.Cut(rest, ".values.")
	return b.Adapters[env].Values[f]
}

// switchesAdapter reports whether set names an adapter of a binding: the
// default, a class's or an environment's (its ref, a class's or the whole
// override), any path but a value.
func switchesAdapter(set map[string]any) bool {
	for k := range set {
		if k == "adapter" || strings.HasPrefix(k, "adapterByClass.") || strings.HasPrefix(k, "adapters.") && !strings.Contains(k, ".values") {
			return true
		}
	}
	return false
}

// DropUndeclared is the one rule of an adapter switch (builder round 10
// B6), for every planner of an offering binding: when set names an
// adapter, the platform values of producers no adapter now bound where they
// apply declares (validation.UndeclaredBindingValues) are removed, each a
// note that says so, so a value only the old adapter took never refuses
// the switch. A value set itself sets stays, for the check to judge. read
// gives the bundle a pinned adapter ref names, nil when it does not read:
// nothing is dropped where such an adapter is bound.
func DropUndeclared(producers []byte, set map[string]any, read func(Ref) *contract.Bundle) ([]byte, []Note) {
	if !switchesAdapter(set) {
		return producers, nil
	}
	b, err := producer.ParseBinding(producers)
	if err != nil {
		return producers, nil // the plan refuses a producers file that does not parse
	}
	a := validation.OfferingAdapters{Binding: b, ByRef: map[string]validation.OfferingAdapter{}}
	for _, ref := range b.AdapterRefs() {
		r := ParseRef(contract.TrimOCIScheme(ref))
		if r.Digest == "" {
			continue
		}
		if ab := read(r); ab != nil {
			if ad, _, err := validation.ReadOfferingAdapter(ab.Contract, ab.FS); err == nil {
				a.ByRef[ref] = ad
			}
		}
	}
	var notes []Note
	for _, at := range validation.UndeclaredBindingValues(a) {
		if _, own := set[at]; own {
			continue
		}
		if raw, err := producer.SetYAML(producers, strings.Split(at, "."), nil); err == nil { // a file that parsed always edits
			producers = raw
			notes = append(notes, Note{Code: refusal.ParameterNotDeclared, Path: at, Message: at[strings.LastIndex(at, ".")+1:] + " will be removed: no adapter bound there takes it"})
		}
	}
	return producers, notes
}

// staticAt is rep, what the conformance kit's static leg found of the
// adapter ref, bound at the binding path at: each refusal at the binding
// path, naming the adapter's own path, and each note of the leg (a
// partial class coverage) a plan note.
func staticAt(rep adapterkit.Report, ref, at string) ([]refusal.Refusal, []Note) {
	var out []refusal.Refusal
	for _, f := range rep.Refusals {
		f.WithMessage("The adapter " + ref + " refuses " + f.Path + ": " + refusal.Clause(f.Message))
		f.Path = at
		out = append(out, f)
	}
	var notes []Note
	for _, n := range rep.Notes {
		notes = append(notes, Note{Code: n.Code, Path: at, Message: ref + ": " + n.Message})
	}
	return out, notes
}

// noProofReader is why an offering plan judges no conformance proof.
const noProofReader = "this Pacto reads no conformance proofs"

// proofsAt is D13: the offering plan refuses to bind the adapter ref, at
// the binding path at, while no proof a trusted attester signed proves it
// against the interface core the offering pins, as the static leg rep
// found it now (AdapterNotConformant). Proofs not read are the note
// ConformanceUnknown, and a proof that holds only because its publisher
// attests it is an AdapterNotConformant note: both leave the plan to a
// person.
func (k *Kernel) proofsAt(ctx context.Context, rep adapterkit.Report, ref, at string) (*refusal.Refusal, *Note) {
	p := adapterkit.Proofs{Ref: ref, Err: noProofReader}
	if k.o.AdapterProofs != nil {
		p = k.o.AdapterProofs(ctx, ref)
	}
	// The test of the adapter by the very reference the binding pins,
	// never a bare name the registry resolves elsewhere (unified audit V20).
	pinned := ref
	if !strings.HasPrefix(pinned, contract.OCIScheme) {
		pinned = contract.OCIScheme + pinned
	}
	next := "pacto block test " + pinned
	held, unknown, refused := p.Judge(rep, true)
	switch {
	case refused != "":
		return refusal.New(refusal.AdapterNotConformant, at, "The adapter "+ref+" does not conform: "+refused).WithCLI(next).WithMCP(`pacto_block_test {"ref":"` + pinned + `"}`), nil
	case unknown != "":
		if strings.Contains(unknown, "--trust-file") {
			next += " --trust-file <file>" // the proofs read once the trust list does
			// an agent's server reads the trust list only when started with it (unified audit R4-38)
			unknown += "; an MCP server reads it only when started as pacto mcp --trust-file <file>"
		}
		return nil, &Note{Code: refusal.ConformanceUnknown, Path: at, Next: next, Message: ref + ": " + unknown}
	}
	if self, _, _ := p.Judge(rep, false); held && !self {
		return nil, &Note{Code: refusal.AdapterNotConformant, Path: at, Next: next,
			Message: ref + ": its only current proof is attested by its own publisher, so a person signs this binding"}
	}
	return nil, nil
}

// vendoredCore refuses an implementing offering oc whose core (its
// CoreConfiguration schema in files) is not the interface's at the digest
// oc pins (validation.CheckVendoredCore), and returns that interface as the
// kit reads it. An interface that is not pinned or does not read is judged
// by none and returned nil: the pin is CheckBinding's, the read the
// registry's.
func (k *Kernel) vendoredCore(ctx context.Context, oc *contract.Contract, files map[string][]byte) (*adapterkit.Bundle, []refusal.Refusal) {
	if oc.Service.Implements == nil {
		return nil, []refusal.Refusal{*refusal.New(refusal.AdapterInterfaceMismatch, "service.implements", "the offering binds adapters and implements no interface")}
	}
	r := ParseRef(contract.TrimOCIScheme(oc.Service.Implements.Ref))
	if r.Digest == "" {
		return nil, nil
	}
	iface, re := k.resolve(ctx, r)
	if re != nil {
		re.Path = "service.implements.ref"
		return nil, []refusal.Refusal{*re}
	}
	ic, re := ContractOf(iface)
	if re != nil {
		return nil, []refusal.Refusal{*re}
	}
	bundle := &adapterkit.Bundle{Ref: iface.Ref.String(), Contract: ic, Files: iface.Files, Signer: iface.Provenance.Signer}
	local, canonical := oc.SchemaOf(contract.CoreConfiguration), ic.SchemaOf(contract.CoreConfiguration)
	if r := validation.CheckVendoredCore(files[local], iface.Files[canonical], local); r != nil && canonical != "" {
		return bundle, []refusal.Refusal{*r}
	}
	return bundle, nil
}

// boundAdapter reads the adapter r names, bound at the binding path at,
// for the offering oc.
func (k *Kernel) boundAdapter(ctx context.Context, oc *contract.Contract, r Ref, at string) (validation.OfferingAdapter, producer.Binding, *refusal.Refusal) {
	blk, re := k.resolve(ctx, r)
	if re != nil {
		re.Path = at
		return validation.OfferingAdapter{}, producer.Binding{}, re
	}
	c, re := ContractOf(blk)
	if re != nil {
		return validation.OfferingAdapter{}, producer.Binding{}, re
	}
	ad, ab, err := validation.ReadOfferingAdapter(c, filesFS(blk.Files))
	ad.Bundle = adapterkit.Bundle{Ref: r.String(), Contract: c, Files: blk.Files, Signer: blk.Provenance.Signer}
	if err != nil {
		return ad, ab, refusal.New(refusal.AdapterInterfaceMismatch, at, "Pacto could not read "+r.String()+": "+err.Error())
	}
	if oc.Service.Implements == nil || !sameInterface(oc.Service.Implements.Ref, c.Service.Implements.Ref) {
		return ad, ab, refusal.New(refusal.AdapterInterfaceMismatch, at, "The reference "+r.String()+" implements "+c.Service.Implements.Ref+", not the interface the offering implements")
	}
	return ad, ab, nil
}

// sameInterface is whether two implements refs name one interface: one
// repository and, when both pin one, one digest.
func sameInterface(a, b string) bool {
	ra, rb := ParseRef(contract.TrimOCIScheme(a)), ParseRef(contract.TrimOCIScheme(b))
	return ra.Repo == rb.Repo && (ra.Digest == "" || rb.Digest == "" || ra.Digest == rb.Digest)
}

// offeringClasses is the class enum of the core an implementing offering
// carries in files, nil when its core has none (a class-less interface, or
// a model's class, which is a name).
func offeringClasses(files map[string][]byte) []string {
	c, re := ContractOf(Block{Files: files})
	if re != nil {
		return nil
	}
	core := adapterkit.SchemaFile(adapterkit.Bundle{Contract: c, Files: files}, contract.CoreConfiguration)
	props, _ := core["properties"].(map[string]any)
	class, _ := props[schemax.ClassProperty].(map[string]any)
	enum, _ := class["enum"].([]any)
	var out []string
	for _, v := range enum {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}
