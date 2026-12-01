package block

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/validation"
)

// Check is the one validator of a block's values: the offering must be one
// the caller may consume (OfferingNotAccepted, or OfferingAcceptanceUnknown
// when the list was read partially and does not name it), then every value
// is judged against the block's closed parameters, once and per
// environment (an environment the platform map says does not make the
// offering available is OfferingNotAccepted at environments.<env>), with
// one code per mistake (see [validation.BlockFindings]).
// Each refusal's path is the field (values.<key> or
// environments[<env>].values.<key>) and its closest value the nearest one
// the schema accepts, never the refused value. nil means the values are
// inside the block's parameters. A rule Check could not judge, because a
// fact it needs was not read, is a note only [Checked] returns: a caller
// that decides calls Checked, so an unchecked rule never reads as a pass.
func Check(ctx context.Context, in Input) []refusal.Refusal {
	out, _ := Checked(ctx, in)
	return out
}

// Note is a rule Check could not judge, a code of family info: the field
// (Path), what was not read and the next step. A caller that decides reads
// a note as unknown, never as a pass or a refusal.
type Note struct {
	Code    refusal.Code `json:"code"`
	Path    string       `json:"path,omitempty"`
	Message string       `json:"message"`
	Next    string       `json:"next,omitempty"`
}

// Checked is [Check] with its notes: each field closed against an
// installation list when in.Facts.Allowed is nil, and each field naming a
// configuration in.Refs did not resolve.
func Checked(_ context.Context, in Input) ([]refusal.Refusal, []Note) {
	if r := acceptance(in); r != nil {
		return []refusal.Refusal{*r}, nil
	}
	var out []refusal.Refusal
	var notes []Note
	if in.Block.Kind == KindOffering {
		for _, env := range slices.Sorted(maps.Keys(in.Environments)) {
			if r := in.Facts.Map.unavailable(env, in.Block.Name); r != nil {
				out = append(out, *r)
			}
		}
	}
	for _, f := range validation.BlockFindings(in.Block.Params, in.Values, in.Environments, in.Refs, in.Facts.Allowed) {
		if c, _ := refusal.Parse(string(f.Code)); slices.Contains(refusal.CodesOf(refusal.FamilyInfo), c) {
			e, _ := refusal.Lookup(c)
			notes = append(notes, Note{Code: c, Path: f.Field, Message: f.Message, Next: e.Next})
			continue
		}
		out = append(out, *refusal.Recorded(string(f.Code), refusal.FamilyParameters, f.Field, f.Message).WithClosest(closestOf(f)))
	}
	return out, notes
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
