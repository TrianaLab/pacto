package catalogpack

import (
	"maps"
	"slices"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/producer"
)

// BundleRefs are the OCI references a bundle names, which a pack build
// pins and a catalog copy rewrites: the configuration, policy and
// implements refs and the dependencies of its contract c, and in its
// producers file (producer.OfferingFile, nil for none) the adapters an
// offering binds (adapter, adapterByClass, adapters.<env>.ref and
// adapters.<env>.classes) and the package an adapter installs (producer).
func BundleRefs(c *contract.Contract, producers []byte) []string {
	var out []string
	for _, r := range c.ReferenceRefs() {
		out = append(out, r.Ref)
	}
	for _, d := range c.Dependencies {
		if d.Ref != "" {
			out = append(out, d.Ref)
		}
	}
	b, err := producer.ParseBinding(producers)
	if err != nil || producers == nil {
		return out
	}
	// two classes may bind one adapter: name each reference once
	out = append(out, slices.Compact(slices.Sorted(maps.Values(b.AdapterRefs())))...)
	if b.Producer != "" {
		out = append(out, b.Producer)
	}
	return out
}
