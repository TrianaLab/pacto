package block

import (
	"bytes"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// UpgradeFiles three-way merges a golden path's change between two
// revisions (base, the revision a service records, and theirs, the one it
// moves to) over the service's own files (ours), by path; pacto.yaml is
// merged apart (MergeContract). It returns the files the upgrade writes and
// one OriginUpgradeConflict note per file it leaves alone: a file both
// sides changed in the same lines, one the team removed or wrote itself, a
// file the path removes, a sensitive file (never changed by an upgrade) or
// a path no golden path may write. A conflict never overwrites the team's
// file.
func UpgradeFiles(base, theirs, ours map[string][]byte) (map[string][]byte, []Note) {
	changes := map[string][]byte{}
	var notes []Note
	names := slices.Sorted(maps.Keys(base))
	for n := range theirs {
		if _, ok := base[n]; !ok {
			names = append(names, n)
		}
	}
	slices.Sort(names)
	for _, name := range names {
		if name == "pacto.yaml" {
			continue
		}
		data, why := upgradeFile(name, side(base, name), side(theirs, name), side(ours, name))
		switch {
		case why != "":
			notes = append(notes, Note{Code: refusal.OriginUpgradeConflict, Path: name, Message: why})
		case data != nil:
			changes[name] = data
		}
	}
	return changes, notes
}

// file is one side of a file: its bytes and whether the side holds it.
type file struct {
	data []byte
	ok   bool
}

// side is files' side of name.
func side(files map[string][]byte, name string) file {
	data, ok := files[name]
	return file{data, ok}
}

// upgradeFile is what the upgrade writes at name (nil for nothing) or why
// it leaves the file alone (see UpgradeFiles).
func upgradeFile(name string, b, t, o file) ([]byte, string) {
	switch {
	case b.ok == t.ok && bytes.Equal(b.data, t.data):
		return nil, ""
	case CheckTemplatePath(name) != nil:
		return nil, "the golden path names a file outside the service folder, which an upgrade never writes"
	case SensitiveTemplateFile(name, t.data) || SensitiveTemplateFile(name, b.data):
		return nil, "a sensitive file (CI, code owners, a Dockerfile or a secret reference): an upgrade never changes it, so review the golden path's change and apply it by hand"
	case !t.ok:
		return nil, "the golden path no longer ships this file: it was left in place, so remove it by hand if nothing uses it"
	case !b.ok && !o.ok:
		return t.data, ""
	case !b.ok && !bytes.Equal(o.data, t.data):
		return nil, "the golden path now ships this file and the service already holds its own: merge them by hand"
	case !o.ok:
		return nil, "the service removed this file and the golden path changed it: restore it by hand if you want the change"
	}
	merged, ok := Merge3(b.data, o.data, t.data)
	switch {
	case !ok:
		return nil, "the golden path and the service changed the same lines: merge them by hand"
	case bytes.Equal(merged, o.data):
		return nil, ""
	}
	return merged, ""
}

// maxMergeCells bounds the line comparison of one file (lines of base
// times lines of a side). ponytail: an O(n*m) LCS; a file past it merges
// only when one side left it unchanged, else it is a conflict.
const maxMergeCells = 4_000_000

// Merge3 merges ours and theirs, two edits of base, line by line: lines
// only one side changed take that side, lines both changed the same way
// take it once, and lines both changed differently are a conflict, which
// keeps ours and answers false.
func Merge3(base, ours, theirs []byte) ([]byte, bool) {
	switch {
	case bytes.Equal(ours, theirs), bytes.Equal(base, theirs):
		return ours, true
	case bytes.Equal(base, ours):
		return theirs, true
	}
	b, o, t := lines(base), lines(ours), lines(theirs)
	if len(b)*max(len(o), len(t)) > maxMergeCells {
		return ours, false
	}
	mo, mt := matches(b, o), matches(b, t)
	var out []string
	i, j, k := 0, 0, 0
	for a := 0; a <= len(b); a++ {
		jo, okO := mo[a]
		kt, okT := mt[a]
		if a < len(b) && (!okO || !okT || jo < j || kt < k) {
			continue
		}
		if a == len(b) {
			jo, kt = len(o), len(t)
		}
		chunk, ok := resolve(b[i:a], o[j:jo], t[k:kt])
		if !ok {
			return ours, false
		}
		out = append(out, chunk...)
		if a < len(b) {
			out = append(out, b[a])
		}
		i, j, k = a+1, jo+1, kt+1
	}
	return []byte(strings.Join(out, "")), true
}

// resolve is the chunk between two lines all three sides share, false when
// both sides changed it differently.
func resolve(b, o, t []string) ([]string, bool) {
	switch {
	case slices.Equal(o, b), slices.Equal(o, t):
		return t, true
	case slices.Equal(t, b):
		return o, true
	}
	return nil, false
}

// lines splits data into lines, each with its line end.
func lines(data []byte) []string {
	if len(data) == 0 {
		return nil
	}
	return strings.SplitAfter(string(data), "\n")
}

// matches maps each line of a in a longest common subsequence of a and b
// to its line in b.
func matches(a, b []string) map[int]int {
	n, m := len(a), len(b)
	dp := make([][]int, n+1)
	for i := range dp {
		dp[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else {
				dp[i][j] = max(dp[i+1][j], dp[i][j+1])
			}
		}
	}
	out := map[int]int{}
	for i, j := 0, 0; i < n && j < m; {
		switch {
		case a[i] == b[j]:
			out[i] = j
			i, j = i+1, j+1
		case dp[i+1][j] >= dp[i][j+1]:
			i++
		default:
			j++
		}
	}
	return out
}

// absent stands for a key a side does not hold.
type absent struct{}

// claimLists are the contract lists whose entries a service claims: a
// golden path revision that removes one the service still holds is
// reported, never applied.
var claimLists = []string{"dependencies", "configurations"}

// MergeContract three-way merges a golden path's contract change (base to
// theirs, both decoded) over the service's contract (ours): a field only
// the path changed takes its value, one the team changed keeps the team's,
// and a field both changed differently keeps the team's with an
// OriginUpgradeConflict note at pacto.yaml#<field>. Lists of named objects
// merge by name; removing a dependency or configuration the service still
// holds is reported, never applied. The caller makes the fields a created
// service never takes from its path (its identity, origin and publish)
// equal on all three sides first.
func MergeContract(base, ours, theirs map[string]any) (map[string]any, []Note) {
	var notes []Note
	out, _ := mergeValue(base, ours, theirs, "", &notes).(map[string]any)
	return out, notes
}

// mergeValue merges one field at path (see MergeContract).
func mergeValue(b, o, t any, at string, notes *[]Note) any {
	claims := slices.Contains(claimLists, strings.TrimPrefix(at, "."))
	switch {
	case reflect.DeepEqual(b, t), reflect.DeepEqual(o, t):
		return o
	case reflect.DeepEqual(b, o) && !claims:
		return t
	}
	bm, bok := b.(map[string]any)
	om, ook := o.(map[string]any)
	tm, tok := t.(map[string]any)
	if bok && ook && tok {
		return mergeMaps(bm, om, tm, at, notes)
	}
	if lists, order, ok := namedLists(b, o, t); ok {
		return mergeNamed(lists, order, at, notes)
	}
	*notes = append(*notes, Note{Code: refusal.OriginUpgradeConflict, Path: "pacto.yaml#" + strings.TrimPrefix(at, "."),
		Message: "the golden path and the service both changed this field: the service's value was kept, so merge the path's change by hand"})
	return o
}

// mergeMaps merges three objects key by key; a key a side lacks is absent.
func mergeMaps(b, o, t map[string]any, at string, notes *[]Note) map[string]any {
	out := map[string]any{}
	keys := slices.Sorted(maps.Keys(o))
	for _, m := range []map[string]any{b, t} {
		for k := range m {
			if !slices.Contains(keys, k) {
				keys = append(keys, k)
			}
		}
	}
	slices.Sort(keys)
	for _, k := range keys {
		if v := mergeValue(get(b, k), get(o, k), get(t, k), at+"."+k, notes); v != (absent{}) {
			out[k] = v
		}
	}
	return out
}

// get is m[k], absent when m does not hold k.
func get(m map[string]any, k string) any {
	if v, ok := m[k]; ok {
		return v
	}
	return absent{}
}

// namedLists is b, o and t as objects keyed by name, and each one's names
// in order; false when one of them is anything else (an absent side is an
// empty list).
func namedLists(vals ...any) ([]map[string]any, [][]string, bool) {
	var out []map[string]any
	var order [][]string
	for _, v := range vals {
		m := map[string]any{}
		var names []string
		list, isList := v.([]any)
		if !isList && v != (absent{}) {
			return nil, nil, false
		}
		for _, e := range list {
			em, _ := e.(map[string]any)
			name, named := em["name"].(string)
			if !named {
				return nil, nil, false
			}
			m[name], names = e, append(names, name)
		}
		out, order = append(out, m), append(order, names)
	}
	return out, order, true
}

// mergeNamed merges three named lists (base, ours, theirs) entry by entry,
// in the service's order then the path's new entries in its order.
func mergeNamed(lists []map[string]any, order [][]string, at string, notes *[]Note) any {
	b, o, t := lists[0], lists[1], lists[2]
	var out []any
	names := order[1]
	for _, n := range order[2] {
		if _, ok := o[n]; !ok {
			names = append(names, n)
		}
	}
	for _, n := range names {
		field := fmt.Sprintf("%s[%s]", at, n)
		bv, ov, tv := get(b, n), get(o, n), get(t, n)
		if tv == (absent{}) && ov != (absent{}) && bv != (absent{}) && slices.Contains(claimLists, strings.TrimPrefix(at, ".")) {
			*notes = append(*notes, Note{Code: refusal.OriginUpgradeConflict, Path: "pacto.yaml#" + strings.TrimPrefix(field, "."),
				Message: "the golden path removes " + n + ", which the service still claims: reported, never applied; remove it by hand once nothing needs it"})
			out = append(out, ov)
			continue
		}
		if v := mergeValue(bv, ov, tv, field, notes); v != (absent{}) {
			out = append(out, v)
		}
	}
	if out == nil {
		return absent{}
	}
	return out
}
