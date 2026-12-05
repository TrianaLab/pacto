package app

import (
	"context"
	"errors"
	"maps"
	"path"
	"slices"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// memberPlanner plans the cluster-member kind: deleting a member of the
// hub the caller's join options read, which the kernel refuses with
// EnvironmentInUse while an environment is placed on it: by the member's
// own state or by a placement published under the change's registry. A member joins
// with its own signed snapshot and a person's approval, and leaves by a
// person's signed removal, so the plan never writes either.
type memberPlanner struct{}

// Plan plans deleting the member c names; any other action is refused.
func (memberPlanner) Plan(_ context.Context, c block.Change) (block.Plan, error) {
	if c.Action != block.ActionDelete {
		return block.Plan{}, refusal.New(refusal.ArgumentInvalid, "action",
			"a cluster joins this hub with its own signed snapshot and a person's approval (pacto cluster approve <uid>): plan a member only to delete it")
	}
	return block.Plan{Name: c.Name, IntentDigest: filesDigest(map[string][]byte{"delete": []byte(c.Name)})}, nil
}

// Publish writes nothing: a member leaves the hub by a person's signed
// removal, which the plan names.
func (memberPlanner) Publish(_ context.Context, p block.Plan, _ block.Approval) (block.Ref, error) {
	return block.Ref{}, refusal.New(refusal.DestructiveNeedsPerson, p.Change.Name,
		"no environment is placed on "+p.Change.Name+" any more: a person removes it from the hub, signed as them, with pacto cluster remove <uid>")
}

// errMembersUnread: the hub's members were not read whole, so whether an
// environment is placed on one is unknown.
var errMembersUnread = errors.New("the hub's members were not read whole")

// errPlacementsUnread: the change names no registry, where the placements
// are published, so whether one targets the member is unknown.
var errPlacementsUnread = errors.New("the placements were not read: name the registry they are published under")

// memberPlacements are the placements published under the registry r
// names, by name: no registry is unknown, never "none placed".
func (s *Service) memberPlacements(ctx context.Context, r block.Ref) (map[string]block.Placement, error) {
	registry := path.Dir(r.Repo)
	if registry == "." {
		return nil, errPlacementsUnread
	}
	return s.InstalledPlacements(ctx, registry)
}

// memberUses are the environments placed on the member r names among
// members (read whole when read): the environments it takes requests for,
// the one an environment offering produced it for and the ones it
// advertises, each once, then each of placements whose target is the
// member. A placement names it in use even when members miss it; else a
// member the list does not hold, or a list not read whole, is unknown,
// never "not in use".
func memberUses(members []delivery.ClusterJoinState, read bool, r block.Ref, placements map[string]block.Placement) ([]block.Use, error) {
	name := path.Base(r.Repo)
	m, ok := memberNamed(members, name)
	placed := placedOn(placements, name, m.Name, m.UID)
	switch {
	case !ok && len(placed) > 0:
		return placed, nil
	case !ok && !read:
		return nil, errMembersUnread
	case !ok:
		return nil, errors.New("the hub holds no member " + name)
	}
	var envs []string
	if m.Requests != nil {
		envs = append(envs, m.Requests.Environments...)
	}
	if m.Provision != nil {
		envs = append(envs, m.Provision.Environment)
	}
	for _, e := range m.Environments {
		envs = append(envs, e.Name)
	}
	slices.Sort(envs)
	var out []block.Use
	for _, e := range slices.Compact(envs) {
		out = append(out, block.Use{Place: "environment " + e})
	}
	return append(out, placed...), nil
}

// placedOn are the placements whose target cluster is one of ids (a
// member's name or UID), by placement name, each naming its environment.
func placedOn(placements map[string]block.Placement, ids ...string) []block.Use {
	var out []block.Use
	for _, n := range slices.Sorted(maps.Keys(placements)) {
		if c := placements[n].Target.Cluster; c != "" && slices.Contains(ids, c) {
			out = append(out, block.Use{Place: "placement " + n + " (environment " + placements[n].Environment + ")"})
		}
	}
	return out
}
