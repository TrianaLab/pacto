package facts

import (
	"net/url"
	"slices"
	"strings"
)

// Person-scoped facts (RC02): a fact whose rows are what the caller is asked to do (their To do, the drafts they may
// publish, the Stages waiting for them, the actions they may take on a Stage) names, as its Def.Act, the act a row asks:
// the object it acts on and the verb, decided by MayOf on the object's owner. Compute drops a row MayOf refuses, so a
// view-only person is never handed a row that invites an act they cannot take.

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

// stageRowMay is the act a Stage row asks (<service> <environment> (<namespace>/<name>)): deciding the change that waits there.
func stageRowMay(in Input, _ Scope, row string) May {
	svc, rest, _ := strings.Cut(row, " ")
	env, _, _ := strings.Cut(rest, " ")
	return onObject(in, "stage:"+svc+"/"+env, "decide")
}

// stageActMay is the act every row of one Stage's actions asks (object: <service>/<environment>): operating it.
func stageActMay(in Input, s Scope, _ string) May { return onObject(in, "stage:"+s.Object, "operate") }
