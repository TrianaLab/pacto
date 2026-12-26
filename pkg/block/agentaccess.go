package block

import (
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/workloadshape"
)

// DefaultAgentReadRole is the read-only ClusterRole the chart ships for
// agents (<fullname>-agent-read, with the default fullname): the floor an
// agent-access grant binds its identities to, never widened by a grant.
const DefaultAgentReadRole = "pacto-operator-agent-read"

// AgentAccessBinding names the RoleBinding an agent-access grant writes in
// each namespace it names; the ClusterRoleBinding of "*" is
// <role>-agent-access.
const AgentAccessBinding = "pacto-agent-access"

// AgentAccessBindings are the bindings the operator applies for the grant
// values: per namespace a RoleBinding of each identity (an OIDC subject, a
// User) to the read-only ClusterRole role, and for "*" one
// ClusterRoleBinding; labelled with the labelling contract, so the
// reconciler prunes what a newer grant no longer names. None without an
// identity.
func AgentAccessBindings(values map[string]any, role string) []Object {
	var subjects []any
	for _, id := range listOf(values["identities"]) {
		subjects = append(subjects, map[string]any{"apiGroup": "rbac.authorization.k8s.io", "kind": "User", "name": id})
	}
	if len(subjects) == 0 {
		return nil
	}
	namespaces := listOf(values["namespaces"])
	slices.Sort(namespaces)
	out := make([]Object, 0, len(namespaces))
	for _, ns := range slices.Compact(namespaces) {
		meta := map[string]any{"name": AgentAccessBinding, "labels": map[string]any{LabelManagedBy: ManagedBy, LabelBlock: string(KindAgentAccess)}}
		kind := "RoleBinding"
		if ns == "*" {
			kind, meta["name"] = "ClusterRoleBinding", role+"-agent-access"
		} else {
			meta["namespace"] = ns
		}
		out = append(out, Object{"apiVersion": "rbac.authorization.k8s.io/v1", "kind": kind, "metadata": meta,
			"roleRef":  map[string]any{"apiGroup": "rbac.authorization.k8s.io", "kind": "ClusterRole", "name": role},
			"subjects": subjects})
	}
	return out
}

// AgentAccessWidening is each key of the grant next whose effective set is
// wider than was's (nil was grants nothing): an identity, tool, namespace,
// environment or operation it adds, a namespace "*" it adds, environments
// it stops narrowing (absent means every environment), or a daily change
// budget it raises or drops (absent means no budget).
func AgentAccessWidening(was, next map[string]any) []string {
	var out []string
	for _, k := range []string{"identities", "tools", "namespaces", "operations"} {
		before := listOf(was[k])
		if k == "namespaces" && slices.Contains(before, "*") {
			continue
		}
		if slices.ContainsFunc(listOf(next[k]), func(v string) bool { return !slices.Contains(before, v) }) {
			out = append(out, k)
		}
	}
	if environmentsWidened(was, next) {
		out = append(out, "environments")
	}
	if budgetRaised(was, next) {
		out = append(out, "maxChangesPerDay")
	}
	return out
}

// environmentsWidened says whether next reaches an environment was does
// not: absent environments reach every one, and nil was reaches none.
func environmentsWidened(was, next map[string]any) bool {
	_, nextSet := next["environments"]
	after := listOf(next["environments"])
	if was == nil {
		return !nextSet || len(after) > 0
	}
	if _, wasSet := was["environments"]; !wasSet {
		return false
	}
	before := listOf(was["environments"])
	return !nextSet || slices.ContainsFunc(after, func(v string) bool { return !slices.Contains(before, v) })
}

// budgetRaised says whether next allows more changes a day than was: no
// budget is the most, and nil was allows none.
func budgetRaised(was, next map[string]any) bool {
	n, nextSet := workloadshape.Number(next["maxChangesPerDay"])
	if was == nil {
		return !nextSet || n > 0
	}
	w, wasSet := workloadshape.Number(was["maxChangesPerDay"])
	return wasSet && (!nextSet || n > w)
}

// listOf is the strings of a decoded list, nil for anything else.
func listOf(v any) []string {
	list, _ := v.([]any)
	out := make([]string, 0, len(list))
	for _, e := range list {
		if s, ok := e.(string); ok && strings.TrimSpace(s) != "" {
			out = append(out, s)
		}
	}
	return out
}

// AgentAccessTools is the tools the applied grant values let user call
// over MCP, and whether the grant governs user at all: an identity it names
// calls only its tools, an agent it does not name (agent: the caller's
// class is agent) calls none, so dropping an agent from the grant or
// revoking the whole grant narrows that agent instead of lifting its limit,
// and a person it does not name is no concern of it.
func AgentAccessTools(values map[string]any, user string, agent bool) ([]string, bool) {
	if user != "" && slices.Contains(listOf(values["identities"]), user) {
		return listOf(values["tools"]), true
	}
	return nil, agent
}
