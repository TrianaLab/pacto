package block

import (
	"maps"
	"slices"

	"github.com/trianalab/pacto/v5/pkg/contract"
)

// PartIndex says which configurations of a service are parts and of which
// head. Head maps a part reached from one head to that head; Shared maps a
// part reached from two or more heads to those heads, sorted, and such a
// part folds under neither. A head is in neither map.
type PartIndex struct {
	Head   map[string]string
	Shared map[string][]string
}

// PartsOf derives the parts and heads of a service from needs, which maps
// each configuration to the sibling configurations its needs name, and
// from cfgs, its configurations: each part of a composed offering's claim
// (partOf, D3) folds under the claim, a head that is only a name. Every
// reader of a service's parts calls it with both, so a claim reads the
// same on every surface. A
// configuration that only configurations it reaches back need (none, or the
// rest of its need cycle) is a head, so the members of a cycle nothing
// outside it needs are all heads. Every other configuration is a part of
// the heads that reach it by following needs, so a cycle a head needs folds
// under that head.
//
// ponytail: reachability by one walk per configuration, O(n^2) edges read;
// a service holds at most MaxProvisionChanges claims, so Tarjan buys nothing.
func PartsOf(needs map[string][]string, cfgs []contract.Configuration) PartIndex {
	needs = claimNeeds(needs, cfgs)
	nodes := map[string]bool{}
	for from, tos := range needs {
		nodes[from] = true
		for _, to := range tos {
			nodes[to] = true
		}
	}
	reach := map[string]map[string]bool{}
	for n := range nodes {
		reach[n] = reachable(needs, n)
	}
	isHead := func(n string) bool {
		for m := range nodes {
			if reach[m][n] && !reach[n][m] {
				return false
			}
		}
		return true
	}
	var heads []string
	for _, n := range slices.Sorted(maps.Keys(nodes)) {
		if isHead(n) {
			heads = append(heads, n)
		}
	}
	idx := PartIndex{Head: map[string]string{}, Shared: map[string][]string{}}
	for n := range nodes {
		if slices.Contains(heads, n) {
			continue
		}
		var of []string
		for _, h := range heads {
			if reach[h][n] {
				of = append(of, h)
			}
		}
		if len(of) == 1 {
			idx.Head[n] = of[0]
		} else {
			idx.Shared[n] = of
		}
	}
	return idx
}

// reachable is every configuration n reaches by following one or more
// needs.
func reachable(needs map[string][]string, n string) map[string]bool {
	seen, stack := map[string]bool{}, slices.Clone(needs[n])
	for len(stack) > 0 {
		m := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if !seen[m] {
			seen[m] = true
			stack = append(stack, needs[m]...)
		}
	}
	return seen
}

// claimNeeds is needs with an edge from each claim of cfgs to each of its
// parts (partOf).
func claimNeeds(needs map[string][]string, cfgs []contract.Configuration) map[string][]string {
	out := maps.Clone(needs)
	if out == nil {
		out = map[string][]string{}
	}
	for _, c := range cfgs {
		if c.PartOf != "" && c.PartOf != c.Name {
			out[c.PartOf] = append(slices.Clone(out[c.PartOf]), c.Name)
		}
	}
	return out
}
