package block

import (
	"bytes"
	"context"
	"path"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/adapterkit"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/producer"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/schemax"
	"github.com/trianalab/pacto/v4/pkg/validation"
)

// ContractOf is the contract b's bundle declares, or why it does not read.
func ContractOf(b Block) (*contract.Contract, *refusal.Refusal) {
	c, err := contract.Parse(bytes.NewReader(b.Files["pacto.yaml"]))
	if err != nil {
		return nil, refusal.New(refusal.ContractInvalid, "pacto.yaml", err.Error())
	}
	return c, nil
}

// interfaceCoreCheck: the interface's core keeps the rules of a canonical
// core (validation.InterfaceRefusals) against its embedded XRD.
func interfaceCoreCheck(_ context.Context, _ *Kernel, b Block) []refusal.Refusal {
	c, re := ContractOf(b)
	if re != nil {
		return []refusal.Refusal{*re}
	}
	return validation.InterfaceRefusals(c, filesFS(b.Files))
}

// kitCheck runs the conformance kit's static leg on the adapter b against
// the interface it implements, read by digest: a same-slug interface whose
// signer the trust policy does not accept is another interface. An
// interface that cannot be read leaves the check not run; the served
// classes, the narrowed domains and a partial coverage are its why.
func kitCheck(ctx context.Context, k *Kernel, b Block) (string, string, []refusal.Refusal) {
	c, re := ContractOf(b)
	if re != nil {
		return "", "", []refusal.Refusal{*re}
	}
	if c.Service.Implements == nil {
		return "", "", []refusal.Refusal{*refusal.New(refusal.AdapterInterfaceMismatch, "service.implements", "the adapter declares no service.implements, so it implements no interface")}
	}
	r := ParseRef(c.Service.Implements.Ref)
	iface, re := k.resolve(ctx, r)
	if re != nil {
		return VerdictNotRun, "the interface " + r.String() + " was not read, so the adapter was not checked against it: " + re.Message, nil
	}
	ic, re := ContractOf(iface)
	if re != nil {
		return "", "", []refusal.Refusal{*re}
	}
	var out []refusal.Refusal
	if trust := k.facts(ctx).Trust; iface.Provenance.Signer != "" && trust != nil && !slices.Contains(trust.Signers, iface.Provenance.Signer) {
		out = append(out, *refusal.New(refusal.AdapterInterfaceMismatch, "service.implements.ref", "the interface "+r.String()+" is signed by "+
			iface.Provenance.Signer+", whom the trust policy does not accept: an interface of the same slug from another signer is another interface"))
	}
	rep := adapterkit.Static(adapterkit.Bundle{Ref: iface.Ref.String(), Contract: ic, Files: iface.Files, Signer: iface.Provenance.Signer},
		adapterkit.Bundle{Ref: b.Ref.String(), Contract: c, Files: b.Files})
	why := []string{"serves " + strings.Join(rep.Serves, ", ")}
	if len(rep.Narrows) > 0 {
		why = append(why, "narrows "+strings.Join(rep.Narrows, "; "))
	}
	for _, n := range rep.Notes {
		why = append(why, string(n.Code)+": "+n.Message)
	}
	return "", strings.Join(why, "; "), append(out, rep.Refusals...)
}

// interfaceBindings is where the core field p of an interface lands: the
// class picks the Composition, any other field sits at the same path under
// spec of the interface's XRD (the core is a subset of its spec, else
// InterfaceInvalid).
func interfaceBindings(_ Block, p string) (string, bool) {
	if p == schemax.ClassProperty {
		return classField, true
	}
	return compositeField(p), true
}

// adapterBindings is where the extension field p of the adapter b lands:
// its fields entry (extensions.<key>.<p>), else spec.extensions.<key>.<p>.
func adapterBindings(b Block, p string) (string, bool) {
	c, re := ContractOf(b)
	if re != nil || c.Service.Implements == nil {
		return "", false
	}
	doc, _ := producer.ParseBinding(b.Files[ProducersFile]) // an unreadable file maps nothing: identity
	return doc.FieldTarget("extensions." + c.Service.Implements.Adapter + "." + p).To, true
}

// catalogRegistry is the registry a block published at repo sits under:
// a catalog's interfaces/<x> and adapters/<x>/<adapter> sit two and three
// levels down, any other block one.
func catalogRegistry(repo string) string {
	for _, under := range []string{"/interfaces/", "/adapters/"} {
		if i := strings.LastIndex(repo, under); i >= 0 {
			return repo[:i]
		}
	}
	return path.Dir(repo)
}

// interfaceInUse is every adapter and offering that implements the
// interface r names. A listing not read whole answers the uses read and
// the error, never "not in use".
func interfaceInUse(ctx context.Context, k *Kernel, r Ref) ([]Use, error) {
	implements := func(b Block) bool {
		return slices.ContainsFunc(b.Requires, func(q Requirement) bool {
			return q.Kind == string(KindInterface) && ParseRef(q.Ref).Repo == r.Repo
		})
	}
	var uses []Use
	for _, kind := range []Kind{KindAdapter, KindOffering} {
		blocks, err := listedWhere(ctx, k, kind, catalogRegistry(r.Repo), implements)
		for _, b := range blocks {
			uses = append(uses, Use{Place: string(kind) + " " + b.Name})
		}
		if err != nil {
			return uses, err
		}
	}
	return uses, nil
}

// adapterInUse is every offering whose producers file binds the adapter r
// names. A listing not read whole answers the uses read and the error.
// ponytail: the composites that run on the adapter join once the provider adapter reports them (CI5).
func adapterInUse(ctx context.Context, k *Kernel, r Ref) ([]Use, error) {
	offerings, err := listedWhere(ctx, k, KindOffering, catalogRegistry(r.Repo), func(b Block) bool {
		return slices.ContainsFunc(b.Requires, func(q Requirement) bool { return q.Ref != "" && ParseRef(q.Ref).Repo == r.Repo })
	})
	uses := make([]Use, len(offerings))
	for i, b := range offerings {
		uses[i] = Use{Place: "offering " + b.Name}
	}
	return uses, err
}
