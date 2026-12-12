package main

import (
	"slices"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// applyMap is the promoter reading the platform map a person just published
// in the tab (was, the map before it), as an installation's promoter does
// on its next pass: the installation ladder becomes the default ladder's
// path, and an environment a ladder gains between two of its steps gets a
// Stage for every service that promotes along that step, fed by the step
// before it and feeding the step after it. The Stage into the old target
// keeps its gates, so inserting a step never weakens it.
// ponytail: inserts only; a step a ladder drops keeps its Stages, as a
// promoter that never deletes a Stage on its own does.
func (d *demoDelivery) applyMap(was, now block.PlatformMap) {
	d.mu.Lock()
	defer d.mu.Unlock()
	defer d.changed()
	for _, a := range now.Assignments {
		if a.Default {
			if i := slices.IndexFunc(now.Ladders, func(l block.MapLadder) bool { return l.Name == a.Ladder }); i >= 0 {
				d.mapPath = slices.Clone(now.Ladders[i].Path)
			}
		}
	}
	for _, l := range now.Ladders {
		i := slices.IndexFunc(was.Ladders, func(o block.MapLadder) bool { return o.Name == l.Name })
		if i < 0 {
			continue
		}
		old := was.Ladders[i].Path
		for k := 1; k < len(l.Path); k++ {
			if env := l.Path[k]; !slices.Contains(old, env) {
				if next := nextIn(l.Path[k+1:], old); next != "" {
					d.insertStages(l.Path[k-1], env, next)
				}
			}
		}
	}
}

// nextIn is the first of path that old holds, "" when none does.
func nextIn(path, old []string) string {
	for _, e := range path {
		if slices.Contains(old, e) {
			return e
		}
	}
	return ""
}

// insertStages puts env between from and to for every service whose Stage
// in to takes its versions from its Stage in from: a Stage in env, running
// what the one in to runs, fed by from; the Stage in to is then fed by env.
// The caller holds d.mu.
func (d *demoDelivery) insertStages(from, env, to string) {
	for _, st := range slices.Clone(d.stages) {
		u := st.Spec.Candidates.UpstreamStage
		if st.Spec.Environment != to || st.Metadata.Cluster != "" || u == nil || u.Namespace != from || d.stage(env, st.Metadata.Name) != nil {
			continue
		}
		in := newStage(st.Spec.Service.Name, env)
		in.Metadata.Name = st.Metadata.Name
		in.Spec.Candidates = delivery.Candidates{UpstreamStage: &delivery.StageRef{Name: u.Name, Namespace: from}}
		in.Status.Conditions = []delivery.Condition{ready}
		in.Status.Applier = adoptedApplier(in, d.now())
		in.Status.Level = st.Status.Level
		in.Status.Pointer, in.Status.Verified, in.Status.Offered = st.Status.Pointer, slices.Clone(st.Status.Verified), slices.Clone(st.Status.Offered)
		d.stages = append(d.stages, in)
		st.Spec.Candidates.UpstreamStage = &delivery.StageRef{Name: in.Metadata.Name, Namespace: env}
	}
}
