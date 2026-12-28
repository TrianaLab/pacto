package schemax

import (
	"github.com/trianalab/pacto/v5/pkg/words"
)

// The size bounds of an offering's parameter schema: how deep its
// subschemas nest and how many properties it declares in all.
const (
	MaxDepth      = 32
	MaxProperties = 256
)

// CheckBounds says how doc breaches the size bounds, nil when it does not.
// It stops at the first breach and compiles nothing, so a caller charges it
// before compiling a schema it did not write.
func CheckBounds(doc any) []string {
	var out []string
	props := 0
	eachPath(doc, "schema", 1, func(path string, depth int, m map[string]any) bool {
		switch p, _ := m["properties"].(map[string]any); {
		case out != nil:
		case depth > MaxDepth:
			out = []string{path + " nests deeper than " + words.Count(MaxDepth, "schema", "schemas") + ""}
		case props+len(p) > MaxProperties:
			out = []string{"the schema declares more than " + words.Count(MaxProperties, "property", "properties") + ", at " + path}
		default:
			props += len(p)
			return true
		}
		return false
	})
	return out
}
