package validation

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/finding"
	"github.com/trianalab/pacto/v5/pkg/producer"
)

// connectionKeys is every connection key the configuration ref r gives the
// workload, and false when Pacto cannot tell: the interface's outputs.keys
// for a claim of an interface or of an offering that implements one, the
// producers file's for any other offering, and none for a ref that names a
// contract that is no offering.
//
// ponytail: an implementing offering is judged by its interface's keys, the
// ones every adapter gives; an adapter's own keys are not mapped.
func connectionKeys(r ResolvedConfigRef) ([]string, bool) {
	switch {
	case r.Provider == nil:
		return nil, false
	case r.Provider.Interface != nil:
		return r.Provider.Interface.Outputs.Keys, true
	case r.Interface != nil && r.Interface.Contract != nil && r.Interface.Contract.Interface != nil:
		return r.Interface.Contract.Interface.Outputs.Keys, true
	case r.Adapters != nil:
		return nil, false // its interface did not read
	case r.Offering == nil:
		return nil, true
	}
	b, err := producer.ReadBinding(r.OfferingFS)
	return b.WorkloadKeys(), err == nil
}

// checkConnectionEnv reports ConnectionEnvInvalid at path for each key the
// env of cfg maps that the offering r resolved it to gives the workload no
// such key, and for each name another key the workload reads already has.
// A ref Pacto cannot read the keys of reports nothing.
func checkConnectionEnv(res *ValidationResult, path string, cfg contract.Configuration, r ResolvedConfigRef) {
	keys, known := connectionKeys(r)
	if len(cfg.Env) == 0 || !known {
		return
	}
	for _, k := range slices.Sorted(maps.Keys(cfg.Env)) {
		name := cfg.Env[k]
		other := slices.IndexFunc(keys, func(o string) bool { return o != k && cmp.Or(cfg.Env[o], o) == name })
		switch {
		case !slices.Contains(keys, k):
			res.AddError(path+"."+k, string(finding.CodeConnectionEnvInvalid), fmt.Sprintf("configuration %s maps %s, a key its offering does not give the workload; it gives %s",
				cfg.Name, k, cmp.Or(strings.Join(keys, ", "), "none")))
		case other >= 0:
			res.AddError(path+"."+k, string(finding.CodeConnectionEnvInvalid), fmt.Sprintf("configuration %s names %s %s, the name the workload already reads %s as; give each key its own name",
				cfg.Name, k, name, keys[other]))
		}
	}
}
