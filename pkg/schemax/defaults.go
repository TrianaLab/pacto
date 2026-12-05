package schemax

import "slices"

// DefaultsOutOfRange names, sorted, every node of doc whose default its own
// node does not accept, its enum and bounds included. accepts judges a value
// against one node (validation.ValueAccepted); schemax compiles nothing.
func DefaultsOutOfRange(doc any, accepts func(node map[string]any, v any) bool) []string {
	var out []string
	eachPath(doc, "schema", 1, func(path string, _ int, m map[string]any) bool {
		if d, has := m["default"]; has && !accepts(m, d) {
			out = append(out, path)
		}
		return true
	})
	slices.Sort(out)
	return out
}
