package block

import (
	"bytes"
	"cmp"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// contractRefusals holds the contract a plan of a kind a contract describes
// would publish to the structural validation the fleet runs first on every
// published revision (validation.ValidateStructuralRaw), so the review
// refuses what the fleet would mark structurally invalid: one
// ContractInvalid per error, at its path. Declarations that are no contract
// document (an acceptance record) are another engine's to check.
// ponytail: structural only; the file checks need the whole bundle, and a
// planner may draft only the declarations it changes.
func contractRefusals(spec KindSpec, p Plan) []refusal.Refusal {
	if !bytes.Equal(spec.Document, validation.SchemaBytes()) {
		return nil
	}
	if _, _, err := contract.ParseDocument(p.Declarations); err != nil || len(p.Declarations) == 0 {
		return nil
	}
	res := validation.ValidateStructuralRaw(p.Declarations)
	out := make([]refusal.Refusal, 0, len(res.Errors))
	for _, e := range res.Errors {
		at := cmp.Or(e.Path, "pacto.yaml")
		out = append(out, *refusal.New(refusal.ContractInvalid, at,
			"the contract "+p.Name+" is not valid at "+at+": "+e.Message+"; fix "+at+" and plan again"))
	}
	return out
}
