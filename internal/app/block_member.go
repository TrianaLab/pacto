package app

import (
	"context"
	"errors"
	"path"
	"slices"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// memberPlanner plans the cluster-member kind: deleting a member of the
// hub the caller's join options read, which the kernel refuses with
// EnvironmentInUse while an environment is placed on it. A member joins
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

// memberUses are the environments placed on the member r names among
// members (read whole when read): the environments it takes requests for,
// the one an environment offering produced it for and the ones it
// advertises, each once. A member the list does not hold, or a list not
// read whole, is unknown, never "not in use".
func memberUses(members []delivery.ClusterJoinState, read bool, r block.Ref) ([]block.Use, error) {
	name := path.Base(r.Repo)
	m, ok := memberNamed(members, name)
	switch {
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
	return out, nil
}
