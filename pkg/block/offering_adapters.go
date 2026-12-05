package block

import (
	"context"
	"maps"
	"path"
	"slices"

	"github.com/trianalab/pacto/v4/pkg/adapterkit"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/producer"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/schemax"
	"github.com/trianalab/pacto/v4/pkg/validation"
)

// adaptersOf checks the adapters the implementing offering whose files are
// files binds through b, each read by digest (an unpinned ref is
// CheckBinding's OfferingRefNotPinned): an offering whose parameter schema
// is no byte-identical copy of the interface core at the digest it pins,
// or a bundle that is no adapter of the interface the offering implements,
// is AdapterInterfaceMismatch, one key
// naming two repositories AdapterKeyConflict, and the offering's platform
// values are judged against the adapters bound in each environment of
// available (validation.BindingValueFindings).
func (k *Kernel) adaptersOf(ctx context.Context, files map[string][]byte, b producer.Binding, available []string) []refusal.Refusal {
	oc, re := contractOf(Block{Files: files})
	if re != nil {
		return []refusal.Refusal{*re}
	}
	out := k.vendoredCore(ctx, oc, files)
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
	}
	out = append(out, producer.CheckAdapters(b, bound)...)
	return append(out, validation.BindingValueFindings(read, available)...)
}

// vendoredCore refuses an implementing offering oc whose core (its
// CoreConfiguration schema in files) is not the interface's at the digest
// oc pins (validation.CheckVendoredCore). An interface that is not pinned
// or does not read is judged by none: the pin is CheckBinding's, the read
// the registry's.
func (k *Kernel) vendoredCore(ctx context.Context, oc *contract.Contract, files map[string][]byte) []refusal.Refusal {
	if oc.Service.Implements == nil {
		return []refusal.Refusal{*refusal.New(refusal.AdapterInterfaceMismatch, "service.implements", "the offering binds adapters and implements no interface")}
	}
	r := ParseRef(contract.TrimOCIScheme(oc.Service.Implements.Ref))
	if r.Digest == "" {
		return nil
	}
	iface, re := k.resolve(ctx, r)
	if re != nil {
		re.Path = "service.implements.ref"
		return []refusal.Refusal{*re}
	}
	ic, re := contractOf(iface)
	if re != nil {
		return []refusal.Refusal{*re}
	}
	local, canonical := coreSchemaPath(oc), coreSchemaPath(ic)
	if r := validation.CheckVendoredCore(files[local], iface.Files[canonical], local); r != nil && canonical != "" {
		return []refusal.Refusal{*r}
	}
	return nil
}

// coreSchemaPath is the schema file of c's CoreConfiguration, "" for none.
func coreSchemaPath(c *contract.Contract) string {
	for _, cfg := range c.Configurations {
		if cfg.Name == contract.CoreConfiguration {
			return path.Clean(cfg.Schema)
		}
	}
	return ""
}

// boundAdapter reads the adapter r names, bound at the binding path at,
// for the offering oc.
func (k *Kernel) boundAdapter(ctx context.Context, oc *contract.Contract, r Ref, at string) (validation.OfferingAdapter, producer.Binding, *refusal.Refusal) {
	blk, re := k.resolve(ctx, r)
	if re != nil {
		re.Path = at
		return validation.OfferingAdapter{}, producer.Binding{}, re
	}
	c, re := contractOf(blk)
	if re != nil {
		return validation.OfferingAdapter{}, producer.Binding{}, re
	}
	ad, ab, err := validation.ReadOfferingAdapter(c, filesFS(blk.Files))
	if err != nil {
		return ad, ab, refusal.New(refusal.AdapterInterfaceMismatch, at, r.String()+": "+err.Error())
	}
	if oc.Service.Implements == nil || !sameInterface(oc.Service.Implements.Ref, c.Service.Implements.Ref) {
		return ad, ab, refusal.New(refusal.AdapterInterfaceMismatch, at, r.String()+" implements "+c.Service.Implements.Ref+", not the interface the offering implements")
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
	c, re := contractOf(Block{Files: files})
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
