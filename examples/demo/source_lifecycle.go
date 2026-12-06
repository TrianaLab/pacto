package main

import (
	"context"
	"maps"
	"path"
	"slices"
	"strings"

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

// demoContractEdits routes the next version of a published offering or
// golden path that sets its summary or owner, or drops a dependency a golden
// path bundles (edit paths, no start), to the
// tab's lifecycle planner, as the app's planners do (editsContract), and
// every other change of the kind to its own planner. Like the app it keeps
// every other file the block holds in the tab's registry (an offering's
// producers): only its contract changes.
type demoContractEdits struct {
	block.Planner
	edits demoServicePlanner
	held  producerBlocks
}

func editsContract(c block.Change) bool {
	return c.Start == nil && c.Action == "" && c.Edit != nil && len(c.Edit.Set) > 0
}

func (p demoContractEdits) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	if !editsContract(c) {
		return p.Planner.Plan(ctx, c)
	}
	pl, err := p.edits.Plan(ctx, c)
	if i := slices.IndexFunc(p.held, func(b block.Block) bool { return b.Kind == c.Kind && b.Name == c.Name }); err == nil && i >= 0 {
		files := maps.Clone(p.held[i].Files)
		maps.Copy(files, pl.Files)
		var all strings.Builder
		for _, k := range slices.Sorted(maps.Keys(files)) {
			all.WriteString(k + "\n" + string(files[k]) + "\n")
		}
		pl.Files, pl.IntentDigest = files, digestOf(all.String())
	}
	return pl, err
}

func (p demoContractEdits) Publish(ctx context.Context, pl block.Plan, a block.Approval) (block.Ref, error) {
	if editsContract(pl.Change) {
		return p.edits.Publish(ctx, pl, a)
	}
	return p.Planner.Publish(ctx, pl, a)
}
