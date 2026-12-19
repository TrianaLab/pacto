package main

import (
	"bytes"
	"context"
	"fmt"
	"maps"
	"sync"
)

// parallel starts every branch together and waits for all of them, as a
// bash `cmd & cmd & wait` did: two agents proposing at once, two people
// approving at once. A branch runs on its own copy of everything it writes
// (saved values, output, passes, timings, background processes), merged
// back in branch order once every branch has finished: branches never race
// on the runner, a later action reads what they saved, and the output reads
// branch by branch. The first failing branch is the failure, named.
func (r *Runner) parallel(ctx context.Context, cur *cursor, s *scope, list []Action) error {
	type branch struct {
		r   *Runner
		s   *scope
		cur *cursor
		out bytes.Buffer
		err error
	}
	before := r.fork(nil)
	saved := maps.Clone(s.saved)
	branches := make([]*branch, len(list))
	var wg sync.WaitGroup
	for i, a := range list {
		b := &branch{}
		b.r = r.fork(&b.out)
		bs := *s
		bs.saved = maps.Clone(saved)
		b.s = &bs
		c := *cur
		c.report = &StepReport{}
		b.cur = &c
		branches[i] = b
		wg.Add(1)
		go func() {
			defer wg.Done()
			b.err = b.r.action(ctx, b.cur, b.s, i, a)
		}()
	}
	wg.Wait()
	var first *Failure
	for i, b := range branches {
		r.printf("  -- parallel branch %d (%s) --\n%s", i, list[i].kind(), b.out.String())
		r.join(before, b.r)
		mergeKeys(s.saved, saved, b.s.saved, func(x, y string) bool { return x == y })
		cur.report.Passes = append(cur.report.Passes, b.cur.report.Passes...)
		if f, ok := b.err.(*Failure); ok {
			f.Action = "parallel branch " + f.Action
			r.printf("  branch %d FAIL: %s\n", i, f)
			if first == nil {
				first = f
			}
		}
	}
	if first == nil {
		return nil
	}
	return first
}

// fork is a copy of the runner for one parallel branch: its own output,
// report, background stops and maps of what runs in the background.
func (r *Runner) fork(out *bytes.Buffer) *Runner {
	c := *r
	c.out, c.stops, c.report = out, nil, &Report{}
	c.forwards, c.clusters, c.named = maps.Clone(r.forwards), maps.Clone(r.clusters), maps.Clone(r.named)
	return &c
}

// join merges a finished branch back: the stops it kept, the timings it
// recorded and what it started or stopped in the background since before.
func (r *Runner) join(before, b *Runner) {
	r.stops = append(r.stops, b.stops...)
	r.report.Timings = append(r.report.Timings, b.report.Timings...)
	same := func(func(), func()) bool { return true } // ponytail: funcs do not compare; a branch that stops and restarts one name leaves the old stop under it (the new one still runs at the end, from stops)
	mergeKeys(r.forwards, before.forwards, b.forwards, same)
	mergeKeys(r.named, before.named, b.named, same)
	mergeKeys(r.clusters, before.clusters, b.clusters, func(x, y chan Result) bool { return x == y })
}

// mergeKeys applies to dst what a branch did to its copy of before: the
// keys it added or changed (same says equal) and the keys it deleted.
func mergeKeys[V any](dst, before, after map[string]V, same func(V, V) bool) {
	for k, v := range after {
		if old, ok := before[k]; !ok || !same(old, v) {
			dst[k] = v
		}
	}
	for k := range before {
		if _, ok := after[k]; !ok {
			delete(dst, k)
		}
	}
}

// validateParallel: two branches at least, each a valid action; what the
// branches read or save is theirs, so the parallel takes no expect or save.
func (sc *Scenario) validateParallel(w string, a Action) []error {
	var errs []error
	if len(a.Parallel) < 2 {
		errs = append(errs, fmt.Errorf("%s: parallel runs two branches or more", w))
	}
	if a.Expect != nil || a.Save != nil {
		errs = append(errs, fmt.Errorf("%s: a parallel takes no expect or save (put them on its branches)", w))
	}
	return append(errs, sc.validateActions(w+" branch", a.Parallel)...)
}
