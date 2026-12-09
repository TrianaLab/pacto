// Package anypath walks decoded JSON or YAML (nested map[string]any) by key.
package anypath

import "slices"

// Get is the value at path under v, nil when a step is missing or is not a
// map.
func Get(v any, path ...string) any {
	for _, k := range path {
		m, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = m[k]
	}
	return v
}

// String is the string at path under v, "" when it is missing or not a
// string.
func String(v any, path ...string) string {
	s, _ := Get(v, path...).(string)
	return s
}

// Unique is xs with every repeat after the first dropped, in first-seen
// order; nil for none.
func Unique[T comparable](xs []T) []T {
	var out []T
	for _, x := range xs {
		if !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	return out
}
