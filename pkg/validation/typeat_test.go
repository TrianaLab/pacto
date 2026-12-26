package validation

import "testing"

// TestTypeAt: a field's JSON Schema type is read through properties by name and items by index; a path the schema does
// not name has no type (R12-34).
func TestTypeAt(t *testing.T) {
	doc := map[string]any{"properties": map[string]any{"hosts": map[string]any{"type": "array", "items": map[string]any{"type": "string"}}}}
	for _, c := range []struct {
		at   []string
		want string
	}{{[]string{"hosts"}, "array"}, {[]string{"hosts", "0"}, "string"}, {[]string{"nope"}, ""}} {
		if got := typeAt(doc, c.at); got != c.want {
			t.Errorf("typeAt(%v) = %q, want %q", c.at, got, c.want)
		}
	}
}
