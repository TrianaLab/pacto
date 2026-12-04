package main

import (
	"context"
	"path"
	"slices"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// demoServicePlanner plans, for the tab's kernel, the next version of a
// service the fleet shows that retires it, sets its lifecycle or drops a
// dependency, drafted from its current revision as the app's planner
// drafts it from the newest published one (block.LifecycleDraft). A
// publish answers what a live host answers: a person publishes it from the
// service's folder.
type demoServicePlanner struct {
	q     func() *fleet.Query
	byRef map[string]*contract.Bundle
}

func (p demoServicePlanner) Plan(_ context.Context, c block.Change) (block.Plan, error) {
	if c.Start != nil || !block.LifecycleChange(c) {
		return block.Plan{}, refusal.New(refusal.ArgumentInvalid, "start", "the tab plans the lifecycle of a published service; declare an inferred service from its page")
	}
	raw := p.current(c)
	if raw == nil {
		return block.Plan{}, refusal.New(refusal.ArgumentInvalid, "name", "the fleet shows no published revision of "+c.Name+" to change")
	}
	return block.LifecycleDraft(raw, c, demoNow())
}

// current is the contract text of the current revision of the service c
// names, nil when the tab holds none.
func (p demoServicePlanner) current(c block.Change) []byte {
	if p.q == nil {
		return nil
	}
	key, ok := demoServiceKey(p.q(), c.Name)
	rev := p.q().ProviderCurrentRevision(key)
	if !ok || rev == nil || p.byRef[rev.ResolvedRef] == nil {
		return nil
	}
	return p.byRef[rev.ResolvedRef].RawYAML
}

func (demoServicePlanner) Publish(context.Context, block.Plan, block.Approval) (block.Ref, error) {
	return block.Ref{}, refusal.New(refusal.ArgumentInvalid, "action", block.LifecycleFromFolder)
}

// demoUses is the tab's in-use reader: who uses a block in the fleet the
// tab shows, as the app reads it from its own (fleet.BlockUses).
func demoUses(q func() *fleet.Query) func(context.Context, block.Kind, block.Ref) ([]block.Use, error) {
	if q == nil {
		return nil
	}
	return func(_ context.Context, kind block.Kind, r block.Ref) ([]block.Use, error) {
		if key, ok := demoServiceKey(q(), path.Base(r.Repo)); ok && kind == block.KindService {
			domain, name := fleet.ParseServiceKey(key)
			r.Repo = path.Join(domain, name)
		}
		return fleet.BlockUses(q().SnapshotForSerialization(), kind, r)
	}
}

// demoServiceKey is the key of the contracted service the fleet q names
// name, the first by key when two domains share it: the tab's services sit
// in the default domain and one story domain, never under the registry a
// change names.
func demoServiceKey(q *fleet.Query, name string) (fleet.ServiceKey, bool) {
	var keys []fleet.ServiceKey
	for k, s := range q.SnapshotForSerialization().Services {
		if s.Name == name && !s.Inferred() {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	if len(keys) == 0 {
		return "", false
	}
	return keys[0], true
}
