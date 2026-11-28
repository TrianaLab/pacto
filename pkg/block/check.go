package block

import (
	"context"
	"fmt"
	"slices"

	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/validation"
)

// Check is the one validator of a block's values: the offering must be one
// the caller may consume (OfferingNotAccepted, or OfferingAcceptanceUnknown
// when the list was read partially and does not name it), then every value
// is judged against the block's closed parameters, once and per
// environment, with one code per mistake (see [validation.BlockFindings]).
// Each refusal's path is the field (values.<key> or
// environments[<env>].values.<key>) and its closest value the nearest one
// the schema accepts, never the refused value. nil means the values are
// inside the block's parameters.
func Check(_ context.Context, in Input) []refusal.Refusal {
	if r := acceptance(in); r != nil {
		return []refusal.Refusal{*r}
	}
	var out []refusal.Refusal
	for _, f := range validation.BlockFindings(in.Block.Params, in.Values, in.Environments) {
		out = append(out, *refusal.Recorded(string(f.Code), refusal.FamilyParameters, f.Field, f.Message).WithClosest(closestOf(f)))
	}
	return out
}

// acceptance refuses a block the facts say the caller may not consume, and
// is nil when the facts judge no acceptance or name the block.
func acceptance(in Input) *refusal.Refusal {
	name := in.Block.Name
	if in.Facts.Consumable == nil || slices.Contains(in.Facts.Consumable, name) {
		return nil
	}
	if !in.Facts.Read {
		return refusal.New(refusal.OfferingAcceptanceUnknown, "offerings["+name+"]", "Pacto could not confirm "+name+" is consumable: the offerings list is partial")
	}
	return refusal.New(refusal.OfferingNotAccepted, "offerings["+name+"]", name+" is not an offering you may consume here: pacto fleet offerings --consumable lists those you may")
}

// closestOf is a value check's closest value as text, "" for none (an
// enum's first value stands for its list).
func closestOf(f validation.OfferingValueRefusal) string {
	if f.Closest == nil {
		return ""
	}
	return fmt.Sprint(f.Closest)
}
