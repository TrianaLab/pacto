package schemax

import (
	"maps"
	"slices"
	"strings"
)

// FillsKeyword, beside ServiceKeyword, maps sibling properties to status
// paths of the used configuration's signed provisioning report: the planner
// writes each status value into its sibling. JSON Schema validation ignores
// it.
const FillsKeyword = "x-pacto-fills"

// The kinds of a Slot.
const (
	SlotNeed = "need" // a sibling configuration of the same service (DependencyKeyword)
	SlotUse  = "use"  // another service by what it serves (ServiceKeyword)
)

// Slot is one field of a core (or an adapter's extensions) schema that
// names another block: a need or a use. Slots is the one reader of the
// keywords that mark them.
// It is served beside every schema a surface draws, so no reader names
// the keywords.
type Slot struct {
	Path        string            `json:"path" doc:"Dotted field path"`
	Kind        string            `json:"kind" enum:"need,use" doc:"need: a sibling configuration; use: a service"`
	Offering    string            `json:"offering,omitempty" doc:"A need's offering"`
	Serves      string            `json:"serves,omitempty" doc:"A use's served name"`
	Required    bool              `json:"required,omitempty"`
	Adapter     string            `json:"adapter,omitempty"`
	Fills       map[string]string `json:"fills,omitempty" doc:"A use: sibling field to report status path"`
	Description string            `json:"description,omitempty"`
}

// Value is the value values (a configuration's values) set at s, nil when
// they set none.
func (s Slot) Value(values map[string]any) any {
	var v any = values
	for seg := range strings.SplitSeq(s.Path, ".") {
		m, _ := v.(map[string]any)
		v = m[seg]
	}
	return v
}

// Slots are the needs and uses of doc, a core schema, following properties
// at any depth, sorted by Path; nil when it has none.
func Slots(doc any) []Slot {
	if d, ok := doc.(Doc); ok {
		doc = map[string]any(d)
	}
	var out []Slot
	walkSlots(doc, "", &out)
	slices.SortFunc(out, func(a, b Slot) int { return strings.Compare(a.Path, b.Path) })
	return out
}

// ExtensionSlots are the Slots of doc, the extensions schema of the adapter
// keyed adapter, each with Adapter set.
func ExtensionSlots(adapter string, doc any) []Slot {
	out := Slots(doc)
	for i := range out {
		out[i].Adapter = adapter
	}
	return out
}

// walkSlots appends the slots under node's properties, at prefix.
func walkSlots(node any, prefix string, out *[]Slot) {
	m, _ := node.(map[string]any)
	props, _ := m["properties"].(map[string]any)
	required, _ := m["required"].([]any)
	for _, name := range slices.Sorted(maps.Keys(props)) {
		sub, _ := props[name].(map[string]any)
		path := name
		if prefix != "" {
			path = prefix + "." + name
		}
		s := Slot{Path: path, Required: slices.Contains(required, any(name))}
		s.Description, _ = sub["description"].(string)
		if offering, ok := Dependency(sub); ok {
			s.Kind, s.Offering = SlotNeed, offering
			*out = append(*out, s)
		} else if serves, ok := Service(sub); ok {
			s.Kind, s.Serves, s.Fills = SlotUse, serves, fills(sub[FillsKeyword])
			*out = append(*out, s)
		}
		walkSlots(sub, path, out)
	}
}

// fills is v as a map of strings; nil for any other shape.
func fills(v any) map[string]string {
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, val := range m {
		s, ok := val.(string)
		if !ok {
			return nil
		}
		out[k] = s
	}
	return out
}
