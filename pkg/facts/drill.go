package facts

import (
	"cmp"
	"net/url"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// The drill's four-state tally (R11, a drill's headline): the distinct open
// findings of a drill's subject, by the state each one draws: a problem
// (error), a warning, one Pacto cannot tell (its evidence) and a suggestion
// (info). object is the drill key the dashboard opens: checks:<service>:<dimension>,
// range:<service>, undecl:<service>, gap:<service> or ent:<kind>:<escaped key>.
// The drill, its node and its lede read these, never a tally of the list.

func init() {
	obj := []string{sObject}
	for k, cls := range map[string]string{"drill.error": "error", "drill.warning": "warning", "drill.unknown": "unknown", "drill.ok": "ok"} {
		d := Def{Unit: map[string]string{"error": "problem", "warning": "warning", "unknown": "finding Pacto can't tell", "ok": "suggestion"}[cls], Scopes: obj, rows: count(drillOf(cls))}
		if cls == "unknown" {
			d.Many = "findings Pacto can't tell"
		}
		defs[k] = d
	}
}

// drillDim is a finding category's drill dimension (the dashboard's DIM).
var drillDim = map[string]string{
	"non-compliant": "runtime", "invalid": "contract", "health": "health", "out-of-range": "deps", "undeclared": "deps", "unresolved": "deps",
	"readiness": "readiness", "knowledge": "knowledge", "stale": "evidence", "unknown": "evidence", "unowned": "owner", "cluster": "cluster",
	"lifecycle": "lifecycle", "golden-path": "template", "provisioning": "provisioning", "cross-environment": "environments", "vulnerability": "security",
}

// drillStrip: a status strip's dimension folds several finding dimensions, so its mark opens all of them.
var drillStrip = map[string][]string{"deps": {"deps", "lifecycle"}, "contract": {"contract", "readiness"}, "runtime": {"runtime", "evidence"}}

// drillAlias: the short drill keys and the dimension each opens.
var drillAlias = map[string]string{"range": "deps", "undecl": "deps", "gap": "knowledge"}

// drillSvc is the service an item is about, by name, as a drill key names it.
func drillSvc(it fleet.AttentionItem) string {
	if k := cmp.Or(it.Service, it.Entity.ParentService); k != "" {
		_, name, _ := strings.Cut(k, "/")
		if !strings.Contains(k, "/") {
			name = k
		}
		return strings.NewReplacer("%2F", "/", "%25", "%").Replace(name)
	}
	return cmp.Or(it.Entity.Label, it.Label)
}

// drillClass is the state a finding draws: info is a suggestion, an evidence
// finding is one Pacto cannot tell, else its severity.
func drillClass(it fleet.AttentionItem) string {
	switch {
	case it.Severity == "info":
		return "ok"
	case it.Category == "stale" || it.Category == "unknown":
		return "unknown"
	case it.Severity == "error":
		return "error"
	}
	return "warning"
}

// drillItems is the drill's finding set: the subject's own open findings in
// every environment, of the drill's dimension.
func drillItems(q *fleet.Query, key string) ([]fleet.AttentionItem, error) {
	typ, rest, _ := strings.Cut(key, ":")
	s0, d0, _ := strings.Cut(rest, ":")
	if typ == "ent" {
		k, err := url.PathUnescape(d0)
		if err != nil || s0 == "" || k == "" {
			return nil, &Error{"a drill of an entity names it as ent:<kind>:<escaped key>"}
		}
		return attentionItems(q, fleet.AttentionFilter{Kind: s0, Key: k})
	}
	if s0 == "" || !slices.Contains([]string{"checks", "range", "undecl", "gap"}, typ) {
		return nil, &Error{"a drill names its subject as checks:<service>:<dimension>, range:<service>, undecl:<service>, gap:<service> or ent:<kind>:<key>"}
	}
	dim := cmp.Or(drillAlias[typ], d0)
	dims := drillStrip[dim]
	if dims == nil {
		dims = []string{dim}
	}
	type answer struct {
		items []fleet.AttentionItem
		err   error
	}
	// every open finding, read once per snapshot: each drill keeps its subject's
	a := q.Memo("drillAll", func() any { it, err := attentionItems(q, fleet.AttentionFilter{}); return answer{it, err} }).(answer)
	if a.err != nil {
		return nil, a.err
	}
	return slices.DeleteFunc(slices.Clone(a.items), func(it fleet.AttentionItem) bool {
		return drillSvc(it) != s0 || (dim != "" && !slices.Contains(dims, cmp.Or(drillDim[it.Category], it.Category))) || (typ == "range" && it.Category != "out-of-range")
	}), nil
}

// drillOf is the distinct findings (one per summary) of the drill object of
// state cls, in the order the attention list holds them.
func drillOf(cls string) func(*fleet.Query, Scope) ([]string, error) {
	return func(q *fleet.Query, s Scope) ([]string, error) {
		items, err := drillItems(q, s.Object)
		if err != nil {
			return nil, err
		}
		// worst first, as the drill draws them, so a finding repeated at two severities counts at its worst
		rank := map[string]int{"error": 0, "warning": 1, "info": 2}
		slices.SortStableFunc(items, func(a, b fleet.AttentionItem) int {
			return cmp.Compare(rankOf(rank, a.Severity), rankOf(rank, b.Severity))
		})
		var rows []string
		seen := map[string]bool{}
		for _, it := range items {
			k := cmp.Or(it.Summary, it.Label)
			if seen[k] {
				continue
			}
			seen[k] = true
			if drillClass(it) == cls {
				rows = append(rows, k)
			}
		}
		return rows, nil
	}
}

func rankOf(rank map[string]int, sev string) int {
	if r, ok := rank[sev]; ok {
		return r
	}
	return 3
}
