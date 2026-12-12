package app

import (
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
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
// tool it names checked against tools/list at this version (NotFound,
// its message naming the closest listed tool),
// the bindings the operator applies (each identity bound to the chart's
// read-only ClusterRole per namespace), and SettingNeedsPerson for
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
		next, err := p.revoked(ctx, c)
		if err != nil || next == nil {
			return removalPlan(c), err // revoking the whole grant publishes the empty grant: it grants nothing
		}
		return p.Plan(ctx, block.Change{Kind: c.Kind, Name: c.Name, Registry: c.Registry, Edit: &block.Edit{Values: next}})
	}
	out, err := p.documentPlanner.Plan(ctx, c)
	if err != nil || len(out.Refusals) > 0 {
		return out, err
	}
	next := c.Edit.Values
	for _, tool := range stringsOf(next["tools"]) {
		if !slices.Contains(block.AgentTools(), tool) {
			out.Refusals = append(out.Refusals, *refusal.New(refusal.NotFound, "tools", "the tool "+tool+" is not in tools/list at this version: name a tool pacto mcp lists"+contract.DidYouMean(tool, block.AgentTools())))
		}
	}
	st := agentAccessStore(c.Registry)
	var was map[string]any
	d := out.Detail.(DocumentPlan)
	if st.repo != "" {
		var rerr error
		if was, d.Base, rerr = p.s.readDeclaration(ctx, st, ""); rerr != nil {
			was, d.Base = nil, ""
			out.Notes = append(out.Notes, block.Note{Code: refusal.RegistryUnreadable, Path: "registry", Message: "the agent-access grant in " + st.repo + " cannot be read, so it counts as read-only: " + refusal.Cause(ctx, rerr)})
		}
	}
	d.Changed = block.ChangedKeys(was, next)
	d.NeedsPerson = block.AgentAccessWidening(was, next)
	out.NeedsPerson = nil
	if len(d.NeedsPerson) > 0 {
		out.NeedsPerson = []refusal.Code{refusal.SettingNeedsPerson}
	}
	out.Detail = d
	out.IntentDigest = filesDigest(map[string][]byte{"agent-access.yaml": out.Declarations, "base": []byte(d.Base)})
	out.Render = block.AgentAccessBindings(next, block.DefaultAgentReadRole)
	return out, nil
}

// Publish signs the grant as the caller and pushes it as the next
// agent-access-<n>: an agent publishes only a narrowing.
func (p agentAccessPlanner) Publish(ctx context.Context, pl block.Plan, a block.Approval) (block.Ref, error) {
	fresh, err := republish(ctx, p.Plan, pl)
	if err != nil {
		return block.Ref{}, err
	}
	var values map[string]any // a revocation of the whole grant publishes the empty grant
	switch {
	case pl.Change.Edit != nil:
		values = pl.Change.Edit.Values
	case pl.Change.Action == block.ActionDelete || pl.Change.Action == block.ActionRetire:
		if values, err = p.revoked(ctx, pl.Change); err != nil {
			return block.Ref{}, err
		}
	}
	return p.s.publishDeclaration(ctx, agentAccessStore(pl.Change.Registry), values, fresh.Detail.(DocumentPlan), a)
}

// grantName is the name the agent-access grant lists under: its tag
// prefix without the dash. Revoking it revokes the whole grant.
var grantName = strings.TrimSuffix(delivery.AgentAccessTagPrefix, "-")

// revoked is the grant a delete of c leaves: the published grant without
// the identity or the namespace c names, nil (the empty grant, which grants
// nothing) when c names the grant itself, the grant names nothing else or
// no registry is named. A name the grant does not hold is NotFound, so a
// mistyped row never revokes every agent's access; a grant that cannot be
// read is RegistryUnreadable.
func (p agentAccessPlanner) revoked(ctx context.Context, c block.Change) (map[string]any, error) {
	st := agentAccessStore(c.Registry)
	if st.repo == "" || c.Name == "" || c.Name == grantName {
		return nil, nil
	}
	was, _, err := p.s.readDeclaration(ctx, st, "")
	if err != nil {
		return nil, refusal.New(refusal.RegistryUnreadable, "registry", "the agent-access grant in "+st.repo+" cannot be read, so what revoking "+c.Name+" leaves is unknown: "+err.Error())
	}
	for _, k := range []string{"identities", "namespaces"} {
		have := stringsOf(was[k])
		if !slices.Contains(have, c.Name) {
			continue
		}
		left := slices.DeleteFunc(have, func(v string) bool { return v == c.Name })
		if len(left) == 0 {
			return nil, nil
		}
		next := maps.Clone(was)
		next[k] = anyOf(left)
		return next, nil
	}
	return nil, refusal.New(refusal.NotFound, "name", "the agent-access grant names no identity or namespace "+c.Name+": revoke one it names, or "+grantName+" for the whole grant")
}

// anyOf is ss as a decoded list.
func anyOf(ss []string) []any {
	out := make([]any, len(ss))
	for i, s := range ss {
		out[i] = s
	}
	return out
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
