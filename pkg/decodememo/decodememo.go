// Package decodememo remembers what decoding a file's bytes yielded, so a
// fleet whose revisions carry the same file (an environment's values, an
// interface's spec) decodes it once instead of once per revision.
package decodememo

import "sync"

// maxEntries and maxBytes bound a Memo: a long-running process reads many
// fleets, and a file past maxBytes is decoded every time rather than kept.
// ponytail: cleared whole when full; an LRU if a fleet measurably thrashes it.
const (
	maxEntries = 256
	maxBytes   = 256 << 10
)

// Memo maps a file's bytes to what decoding them yielded. The zero value is
// ready to use and safe for concurrent use. Decoding must be a pure function
// of the bytes, and a caller that hands out a mutable result must hand out a
// copy of it (see [Clone]).
type Memo[V any] struct {
	mu sync.Mutex
	m  map[string]V
}

// Do is what decode yields for data, decoded once per distinct data.
func (c *Memo[V]) Do(data []byte, decode func() V) V {
	if len(data) > maxBytes {
		return decode()
	}
	c.mu.Lock()
	v, ok := c.m[string(data)]
	c.mu.Unlock()
	if ok {
		return v
	}
	v = decode()
	c.mu.Lock()
	if c.m == nil || len(c.m) >= maxEntries {
		c.m = map[string]V{}
	}
	c.m[string(data)] = v
	c.mu.Unlock()
	return v
}

// Clone is a deep copy of a decoded JSON or YAML value: its maps and slices
// are new, its scalars are shared (they are immutable).
func Clone(v any) any {
	switch x := v.(type) {
	case map[string]any:
		if x == nil {
			return x
		}
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[k] = Clone(e)
		}
		return out
	case map[any]any:
		if x == nil {
			return x
		}
		out := make(map[any]any, len(x))
		for k, e := range x {
			out[k] = Clone(e)
		}
		return out
	case []any:
		if x == nil {
			return x
		}
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = Clone(e)
		}
		return out
	default:
		return v
	}
}
