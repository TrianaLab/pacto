package block

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/validation"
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
	// Command is the CLI command the next step runs, kept apart from Next
	// (cold test r14 C15): a page shows it behind a Code toggle, never as
	// the next step a person reads.
	Command string `json:"command,omitempty"`
	// MCP is Command as an MCP call: an MCP answer names it in Next in
	// place of Command (ForMCP), so an agent on MCP is never handed a CLI
	// command (unified audit R9-32).
	MCP string `json:"mcp,omitempty"`
	// Agent is the step an agent takes where Command is a person's
	// (refusal.AgentStep): "" when Command is safe for an agent as
	// written (unified audit R6-17).
	Agent string `json:"agent,omitempty"`
	// Person is the note as a person reads it in the dashboard: plain
	// words, short block names, what it means and what to do, with no
	// command (refusal.PersonSentence, unified audit R18-11).
	Person string `json:"person,omitempty"`
	// Warning marks a note every verdict reads as a warning
	// (refusal.WarningNote): set on every rendered note (Redacted), so
	// the dashboard, the CLI and MCP read the same flag (R15-fields).
	Warning bool `json:"warning,omitempty"`
}

// ForMCP is the notes as an MCP answer names them: a note with an MCP
// form names that call in Next where it named Command, and carries no
// CLI command. The one rendering every MCP answer of notes goes through.
func ForMCP(notes []Note) []Note {
	out := slices.Clone(notes)
	for i, n := range out {
		if n.MCP == "" {
			continue
		}
		if n.Command != "" && strings.Contains(n.Next, n.Command) {
			n.Next = strings.ReplaceAll(n.Next, n.Command, n.MCP)
		} else {
			n.Next = strings.TrimSuffix(n.Next, ".") + ": " + n.MCP
		}
		n.Command, n.Agent = "", ""
		out[i] = n
	}
	return out
}

// Checked is [Check] with its notes: each field closed against an
// installation list when in.Facts.Allowed is nil, and each field naming a
// configuration in.Refs did not resolve. A block with an overlay is
// checked against allOf[Params, Overlay]: an overlay that would widen the
// parameters refuses with OverlayWidens at each path (SchemaTooLarge past
// the size bounds) and no value is checked; otherwise the values are
// judged against the publisher's parameters, then against them narrowed by
// the overlay, keeping the first refusal per field, so a value outside the
// publisher's bound names that bound and one inside it but outside the
// overlay names the overlay's. The tier of each field is the stricter of
// the two.
func Checked(_ context.Context, in Input) ([]refusal.Refusal, []Note) {
	if r := acceptance(in); r != nil {
		return []refusal.Refusal{*r}, nil
	}
	if in.Block.Overlay == nil {
		return findings(in, in.Block.Params)
	}
	if widens := CheckOverlay(in.Block); widens != nil {
		return widens, nil
	}
	out, notes := findings(in, in.Block.Params)
	more, moreNotes := findings(in, overlaid(in.Block.Params, in.Block.Overlay))
	for _, r := range more {
		if !slices.ContainsFunc(out, func(o refusal.Refusal) bool { return o.Path == r.Path }) {
			out = append(out, r)
		}
	}
	for _, n := range moreNotes {
		if !slices.Contains(notes, n) {
			notes = append(notes, n)
		}
	}
	return out, notes
}

// findings is the value check of in's values against params.
func findings(in Input, params schemax.Doc) ([]refusal.Refusal, []Note) {
	var out []refusal.Refusal
	var notes []Note
	if in.Block.Kind == KindOffering {
		for _, env := range slices.Sorted(maps.Keys(in.Environments)) {
			if r := in.Facts.Map.unavailable(env, in.Block.Name); r != nil {
				out = append(out, *r)
			}
		}
	}
	for _, f := range validation.BlockFindings(params, in.Values, in.Environments, in.Refs, in.Facts.Allowed) {
		if c, _ := refusal.Parse(string(f.Code)); slices.Contains(refusal.CodesOf(refusal.FamilyInfo), c) {
			e, _ := refusal.Lookup(c)
			notes = append(notes, Note{Code: c, Path: f.Field, Message: f.Message, Next: e.Next})
			continue
		}
		out = append(out, *refusal.Recorded(string(f.Code), refusal.FamilyParameters, f.Field, f.Message).WithClosest(closestOf(f)).WithType(f.Type))
	}
	return out, notes
}

// CheckOverlay refuses b's overlay when it is past the size bounds or
// would widen b's parameters, nil when it only narrows them.
func CheckOverlay(b Block) []refusal.Refusal {
	if breach := schemax.CheckBounds(map[string]any(b.Overlay)); breach != nil {
		return []refusal.Refusal{*refusal.New(refusal.SchemaTooLarge, "overlay", "the overlay is too large: "+breach[0])}
	}
	var out []refusal.Refusal
	for _, p := range schemax.Narrows(map[string]any(b.Params), map[string]any(b.Overlay), validation.ValueAccepted) {
		at := "overlay" + strings.TrimPrefix(p, "schema")
		out = append(out, *refusal.New(refusal.OverlayWidens, at, "The overlay field "+at+" would widen what "+b.Name+" accepts: an overlay only narrows it"))
	}
	return out
}

// overlaid is the publisher's parameters pub narrowed by the overlay ov:
// each keyword the overlay sets replaces the publisher's at the same node,
// properties and items are narrowed in turn, and required lists join.
// Judged after pub itself, every keyword of both is applied: allOf. A
// property only the overlay names is left out (CheckOverlay refused it).
func overlaid(pub, ov map[string]any) map[string]any {
	out := maps.Clone(pub)
	if out == nil {
		out = map[string]any{}
	}
	for k, v := range ov {
		pubSub, _ := pub[k].(map[string]any)
		ovSub, _ := v.(map[string]any)
		switch {
		case k == "properties" && pubSub != nil:
			props := maps.Clone(pubSub)
			for name, sub := range ovSub {
				p, ok := pubSub[name].(map[string]any)
				o, _ := sub.(map[string]any)
				if ok {
					props[name] = overlaid(p, o)
				}
			}
			out[k] = props
		case k == "items" && pubSub != nil && ovSub != nil:
			out[k] = overlaid(pubSub, ovSub)
		case k == "required":
			req, _ := pub[k].([]any)
			add, _ := v.([]any)
			for _, r := range add {
				if !slices.Contains(req, r) {
					req = append(slices.Clone(req), r)
				}
			}
			if req != nil {
				out[k] = req
			}
		default:
			out[k] = v
		}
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
	return refusal.New(refusal.OfferingNotAccepted, "offerings["+name+"]", "The offering "+name+" is not one you may consume here: pacto fleet offerings --consumable lists those you may")
}

// closestOf is a value check's closest value as text, "" for none (an
// enum's first value stands for its list).
func closestOf(f validation.OfferingValueRefusal) string {
	if f.Closest == nil {
		return ""
	}
	return fmt.Sprint(f.Closest)
}
