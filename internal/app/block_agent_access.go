package app

import (
	"context"
	"slices"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/oci"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// agentAccessStore holds the agent-access grant: agent-access-<n> of
// <registry>/pacto-agent-access.
func agentAccessStore(registry string) declStore {
	return declStore{repo: installationRepo(registry, oci.AgentAccessRepository), prefix: delivery.AgentAccessTagPrefix, kind: string(block.KindAgentAccess)}
}

// agentAccessPlanner plans the agent-access grant: the document plan, each
// tool it names checked against tools/list at this version (NotFound),
// the read-only Role each namespace binds to, and SettingNeedsPerson for
// every key whose effective set the change widens against the newest
// published grant. A grant that cannot be read counts as read-only (it
// grants nothing), so then every key it sets widens; an agent publishes a
// narrowing alone. A rollback plans the older grant's values, judged the
// same way.
type agentAccessPlanner struct {
	documentPlanner
	s *Service
}

// Plan is the document plan of c, judged against the installed grant.
func (p agentAccessPlanner) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	if c.Action == block.ActionDelete || c.Action == block.ActionRetire {
		return removalPlan(c), nil // revoking publishes the empty grant: it grants nothing
	}
	out, err := p.documentPlanner.Plan(ctx, c)
	if err != nil || len(out.Refusals) > 0 {
		return out, err
	}
	next := c.Edit.Values
	for _, tool := range stringsOf(next["tools"]) {
		if !slices.Contains(block.AgentTools(), tool) {
			out.Refusals = append(out.Refusals, *refusal.New(refusal.NotFound, "tools", "the tool "+tool+" is not in tools/list at this version: name a tool pacto mcp lists"))
		}
	}
	st := agentAccessStore(c.Registry)
	var was map[string]any
	d := out.Detail.(DocumentPlan)
	if st.repo != "" {
		var rerr error
		if was, d.Base, rerr = p.s.readDeclaration(ctx, st, ""); rerr != nil {
			was, d.Base = nil, ""
			out.Notes = append(out.Notes, block.Note{Code: refusal.RegistryUnreadable, Path: "registry", Message: "the agent-access grant in " + st.repo + " cannot be read, so it counts as read-only: " + rerr.Error()})
		}
	}
	d.Changed = block.ChangedKeys(was, next)
	d.NeedsPerson = AgentAccessWidening(was, next)
	out.NeedsPerson = nil
	if len(d.NeedsPerson) > 0 {
		out.NeedsPerson = []refusal.Code{refusal.SettingNeedsPerson}
	}
	out.Detail = d
	out.IntentDigest = filesDigest(map[string][]byte{"agent-access.yaml": out.Declarations, "base": []byte(d.Base)})
	out.Render = ReadOnlyRoles(stringsOf(next["namespaces"]))
	return out, nil
}

// Publish signs the grant as the caller and pushes it as the next
// agent-access-<n>: an agent publishes only a narrowing.
func (p agentAccessPlanner) Publish(ctx context.Context, pl block.Plan, a block.Approval) (block.Ref, error) {
	fresh, err := republish(ctx, p.Plan, pl)
	if err != nil {
		return block.Ref{}, err
	}
	var values map[string]any // a revocation publishes the empty grant
	if pl.Change.Edit != nil {
		values = pl.Change.Edit.Values
	}
	return p.s.publishDeclaration(ctx, agentAccessStore(pl.Change.Registry), values, fresh.Detail.(DocumentPlan), a)
}

// AgentAccessWidening is each key of the grant next whose effective set is
// wider than was's (nil was grants nothing): an identity, tool, namespace,
// environment or operation it adds, a namespace "*" it adds, environments
// it stops narrowing (absent means every environment), or a daily change
// budget it raises or drops (absent means no budget).
func AgentAccessWidening(was, next map[string]any) []string {
	var out []string
	for _, k := range []string{"identities", "tools", "namespaces", "operations"} {
		before := stringsOf(was[k])
		if k == "namespaces" && slices.Contains(before, "*") {
			continue
		}
		if slices.ContainsFunc(stringsOf(next[k]), func(v string) bool { return !slices.Contains(before, v) }) {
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
	after := stringsOf(next["environments"])
	if was == nil {
		return !nextSet || len(after) > 0
	}
	if _, wasSet := was["environments"]; !wasSet {
		return false
	}
	before := stringsOf(was["environments"])
	return !nextSet || slices.ContainsFunc(after, func(v string) bool { return !slices.Contains(before, v) })
}

// budgetRaised says whether next allows more changes a day than was: no
// budget is the most, and nil was allows none.
func budgetRaised(was, next map[string]any) bool {
	n, nextSet := asInt(next["maxChangesPerDay"])
	if was == nil {
		return !nextSet || n > 0
	}
	w, wasSet := asInt(was["maxChangesPerDay"])
	return wasSet && (!nextSet || n > w)
}

// asInt is v as an integer and whether it was set.
func asInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	}
	return 0, false
}

// stringsOf is the strings of a decoded list, nil for anything else.
func stringsOf(v any) []string {
	list, _ := v.([]any)
	out := make([]string, 0, len(list))
	for _, e := range list {
		if s, ok := e.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// agentReadRules are what the Role an agent-access namespace binds to
// allows: reading Pacto's own objects, never a write verb.
var agentReadRules = []any{map[string]any{
	"apiGroups": []any{"pacto.trianalab.io", "delivery.pacto.trianalab.io"},
	"resources": []any{"*"},
	"verbs":     []any{"get", "list", "watch"},
}}

// ReadOnlyRoles are the Roles the grant's namespaces bind to, one
// pacto-agent-read per namespace and a ClusterRole for "*", labelled with
// the labelling contract.
func ReadOnlyRoles(namespaces []string) []block.Object {
	out := make([]block.Object, 0, len(namespaces))
	for _, ns := range namespaces {
		meta := map[string]any{"name": "pacto-agent-read", "labels": map[string]any{block.LabelManagedBy: block.ManagedBy, block.LabelBlock: string(block.KindAgentAccess)}}
		kind := "ClusterRole"
		if ns != "*" {
			kind, meta["namespace"] = "Role", ns
		}
		out = append(out, block.Object{"apiVersion": "rbac.authorization.k8s.io/v1", "kind": kind, "metadata": meta, "rules": agentReadRules})
	}
	return out
}
