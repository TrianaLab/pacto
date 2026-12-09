// Package boundedmap is a concurrency-safe map that holds at most a bound
// of entries and is cleared whole when a put finds it full: the cache shape
// of a process that must not grow without bound and can always read again.
package boundedmap

import "sync"

// Map is a bounded map. The zero value is ready to use; a nil *Map keeps
// nothing (Get misses, Put drops).
// ponytail: cleared whole when full; an LRU where a cache measurably thrashes.
type Map[K comparable, V any] struct {
	mu sync.Mutex
	m  map[K]V
}

// Get is the value under k, and whether there is one.
func (c *Map[K, V]) Get(k K) (V, bool) {
	var zero V
	if c == nil {
		return zero, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.m[k]
	return v, ok
}

// Put keeps v under k, first clearing the map when it already holds max
// entries.
func (c *Map[K, V]) Put(k K, v V, max int) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil || len(c.m) >= max {
		c.m = map[K]V{}
	}
	c.m[k] = v
}
