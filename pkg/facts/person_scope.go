package facts

import (
	"net/url"
	"slices"
	"strings"
)

// Person-scoped facts (RC02): a fact whose rows are what the caller is asked to do (their own To do, the drafts they may
// publish, the actions they may take on a Stage) lists only rows the one rule lets them do. Each such key names the act
// a row asks (actOf: the object it acts on and the verb, decided by MayOf on the object's owner), and Compute drops a row
// MayOf refuses, so a view-only person is never handed a row that invites an act they cannot take.
var personActs = map[string]func(in Input, s Scope, row string) May{
	"todo.own.decide": todoRowMay,
	"todo.own.fix":    todoRowMay,
	"todo.own.review": todoRowMay,
	"todo.own":        todoRowMay,
	"drafts.review":   todoRowMay,
	"person.actions":  func(in Input, s Scope, _ string) May { return onObject(in, "stage:"+s.Object, "operate") },
}

// PersonKeys are the person-scoped keys, sorted.
func PersonKeys() []string {
	out := make([]string, 0, len(personActs))
	for k := range personActs {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// RowMay is what the caller of in may do with the act row of person-scoped key asks, over scope s; ok is false for a
// key that is not person-scoped or a caller nobody identified.
func RowMay(in Input, key string, s Scope, row string) (m May, ok bool) {
	act := personActs[key]
	if act == nil || in.Live == nil || in.Live.Caller == nil {
		return May{}, false
	}
	return act(in, s, row), true
}

// mayRows keeps the rows act lets the caller of in do; unknown (none) when nobody is identified.
func mayRows(in Input, s Scope, act func(Input, Scope, string) May, rows []string, known bool) ([]string, bool) {
	if in.Live == nil || in.Live.Caller == nil {
		return nil, false
	}
	return slices.DeleteFunc(rows, func(r string) bool { return !act(in, s, r).Allowed }), known
}

// onObject is what the caller may do with verb on the object ref names, by its owner as ObjectOwner reads it.
func onObject(in Input, ref, verb string) May {
	c := *in.Live.Caller
	return MayOfObject(c, ObjectOwner(in.Q, &c, ref), verb)
}

// todoRowMay is the act a To do or draft row asks: a Fix edits its service (checks:<svc>:<dim>, range:<svc>) or its entity
// (ent:<kind>:<key>); a decision (<ns>/<name> <svc> <version> <env>) decides its Stage; a draft (<id> <kind> <name>)
// publishes its block; the installation ladder (ladder:<digest>) is decided by its owner; a preview (preview:...) is the
// requester's own; the CI step (review:ci) is a change to the caller's own team's repositories.
func todoRowMay(in Input, _ Scope, row string) May {
	switch {
	case strings.HasPrefix(row, "checks:"), strings.HasPrefix(row, "range:"):
		return onObject(in, "service:"+strings.SplitN(row, ":", 3)[1], "edit")
	case strings.HasPrefix(row, "ent:"):
		kind, key, _ := strings.Cut(strings.TrimPrefix(row, "ent:"), ":")
		k, _ := url.QueryUnescape(key)
		return onObject(in, kind+":"+k, "edit")
	case strings.HasPrefix(row, "ladder:"):
		return onObject(in, "ladder:installation", "decide")
	case strings.HasPrefix(row, "preview:"):
		return MayOf(*in.Live.Caller, in.Live.Caller.User, "withdraw")
	case row == "review:ci":
		return onObject(in, "mine", "edit")
	}
	f := strings.Fields(row)
	if len(f) == 4 && strings.Contains(f[0], "/") { // a decision row
		return onObject(in, "stage:"+f[1]+"/"+f[3], "decide")
	}
	if len(f) >= 2 { // a draft row: its name may be empty (settings) or hold spaces
		return onObject(in, f[1]+":"+strings.Join(f[2:], " "), "publish")
	}
	return May{}
}
