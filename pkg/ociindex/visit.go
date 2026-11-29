package ociindex

// Visit calls fn with every entry inside the window of the repositories in
// q's scope (q.Registry and q.Repository; the other fields are ignored), each
// repository newest first, and returns their coverage. dangling says the
// entry names a subject its repository does not hold, inside the window or
// past it, in a repository read in full with nothing pending: a referrer whose
// subject is gone. fn runs under the index's read lock: it must not keep e,
// change it or call the index. It returns false to stop.
//
// A reader that needs facets or a filter the value indexes cannot answer (a
// set of values per field) reads the window once through Visit.
func (ix *Index) Visit(q Query, fn func(e *Entry, dangling bool) bool) Coverage {
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	stop := false
	return ix.each(Query{Registry: q.Registry, Repository: q.Repository}, func(_ string, r *repo) {
		whole := unknown(r) == ""
		for _, e := range r.sorted {
			if stop {
				return
			}
			dangling := whole && e.Subject != "" && r.items[e.Subject] == nil && !r.cold.has(e.Subject)
			stop = !fn(e, dangling)
		}
	})
}
