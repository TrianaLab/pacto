package main

import (
	"fmt"
	"strings"
	"sync"

	"github.com/trianalab/pacto/v4/examples/story"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// rolloutService is the simulated service that keeps moving on Delivery's
// map while the tab is open (#600 M8), as the approved mockup's changes do:
// its CI publishes a new version whenever its test Stage is free, and the
// promoter carries each one region by region, test then prod-eu then
// prod-us, one Stage at a time. Its Stages are autonomous and run no person
// gate, so nothing waits for the reader. It takes no part in the story, and
// its revisions are synthetic (rolloutRevision).
const rolloutService = "search-indexer"

// rolloutPath is the region-by-region ladder its Stages climb.
var rolloutPath = []string{story.Test, "prod-eu", "prod-us"}

// rolloutVersion is the version its CI published n-th.
func rolloutVersion(n int) string { return fmt.Sprintf("1.%d.0", n) }

// rolloutVersions are the versions the tab published, by artifact digest.
// Describe reads it outside the lock.
var rolloutVersions sync.Map

func rolloutDigest(n int) string {
	v := rolloutVersion(n)
	dg := story.ArtifactDigest(rolloutService, v)
	rolloutVersions.Store(dg, v)
	return dg
}

// rolloutRevision is what a digest of rolloutService carries; ok is false
// for any other digest.
func rolloutRevision(service, digest string) (delivery.Revision, bool) {
	v, ok := rolloutVersions.Load(digest)
	if service != rolloutService || !ok {
		return delivery.Revision{}, false
	}
	c := &contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: service, Version: v.(string)}}
	// Pinned like any published contract, outside the story's registry scope.
	return delivery.Revision{Digest: digest, ContractRef: "oci://registry.example/search/" + service + "@" + digest, Bundle: &contract.Bundle{Contract: c}}, true
}

// rolloutStages adds its Stages, each running the first version.
func (d *demoDelivery) rolloutStages() {
	dg := rolloutDigest(0)
	for i, env := range rolloutPath {
		s := newStage(rolloutService, env)
		if i > 0 {
			s.Spec.Candidates = delivery.Candidates{UpstreamStage: &delivery.StageRef{Name: rolloutService, Namespace: rolloutPath[i-1]}}
		}
		s.Status.Conditions = []delivery.Condition{ready}
		s.Status.Pointer, s.Status.Verified, s.Status.Offered = dg, []string{dg}, []string{dg}
		d.stages = append(d.stages, s)
	}
}

// rollout starts the moves; the browser calls it once, after useOrg. later
// runs each step of a move, as the promoter's later runs its steps, so the
// browser can tell the page apart: a move nobody asked for shows while Live
// is on, never under a paused page.
func (d *demoDelivery) rollout(later func(func())) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.rollLater = later
	d.rollTick()
	d.changed()
}

// rollStep runs f as the next step of a move, under the lock.
func (d *demoDelivery) rollStep(f func()) {
	d.rollLater(func() {
		d.mu.Lock()
		defer d.mu.Unlock()
		f()
		d.changed()
	})
}

// rollTick starts every move that can start now: a free Stage fed by the
// registry takes the next published version, a free Stage fed by an upstream
// Stage takes the version that Stage verified once it is free too. Leaf
// first, so a version leaves a Stage before the next one enters it. Every
// move ends by calling it again.
func (d *demoDelivery) rollTick() {
	for i := len(rolloutPath) - 1; i >= 0; i-- {
		env := rolloutPath[i]
		st := d.stage(env, rolloutService)
		if st == nil || d.rolling(env) {
			continue
		}
		to := ""
		switch c := st.Spec.Candidates; {
		case c.Registry != nil && env == rolloutPath[0]:
			d.rolled++
			to = rolloutDigest(d.rolled)
			st.Status.Published = append(st.Status.Published, to)
			st.Status.Published = st.Status.Published[max(0, len(st.Status.Published)-3):]
		case c.Registry != nil: // ?org=flat: straight from the registry
			if latest := rolloutDigest(d.rolled); latest != st.Status.Pointer {
				to = latest
			}
		case c.UpstreamStage != nil:
			if up := c.UpstreamStage.Namespace; !d.rolling(up) && d.stage(up, rolloutService).Status.Pointer != st.Status.Pointer {
				to = d.stage(up, rolloutService).Status.Pointer
			}
		}
		if to != "" {
			d.rollInto(st, to)
		}
	}
}

// rolling reports whether rolloutService's Stage in env has a move that has
// not concluded.
func (d *demoDelivery) rolling(env string) bool {
	for _, o := range d.ops {
		if o.Metadata.Namespace == env && o.Spec.Stage == rolloutService && o.Status.Phase != delivery.PhaseConcluded {
			return true
		}
	}
	return false
}

// rollInto is the promoter promoting to on st: admitted with no person, as
// an autonomous Stage with no person gate admits its own promote, then
// applied, then verified and concluded as start does it. It forgets the concluded moves
// of st but the last, so a long session keeps a short history.
func (d *demoDelivery) rollInto(st *delivery.StageObject, to string) {
	ns := st.Metadata.Namespace
	kept := d.ops[:0]
	for _, o := range d.ops {
		if o.Metadata.Namespace != ns || o.Spec.Stage != rolloutService || o.Status.Phase != delivery.PhaseConcluded || o.Metadata.UID == st.Status.LastOp {
			kept = append(kept, o)
		}
	}
	d.ops = kept
	v, _ := rolloutVersions.Load(to)
	spec := delivery.OperationSpec{Type: delivery.TypePromote, Stage: rolloutService, Facet: delivery.FacetPointer,
		Reason: rolloutService + " " + v.(string) + " passed " + map[bool]string{true: "its CI", false: "the Stage before"}[ns == rolloutPath[0]],
		Actor:  delivery.Actor{User: story.Promoter.User}, Params: delivery.Params{From: st.Status.Pointer, To: to}}
	spec.IntentDigest = delivery.IntentDigest(spec, st.Spec)
	d.n++
	t := stamp(d.clock())
	o := &delivery.OperationObject{Metadata: delivery.ObjectMeta{Namespace: ns, UID: fmt.Sprintf("op-%d", d.n),
		Name: fmt.Sprintf("%s-%s-%d", rolloutService, strings.TrimPrefix(spec.Type, "delivery.pacto.trianalab.io/"), d.n), CreationTimestamp: t}, Spec: spec}
	o.Status.ActorClass, o.Status.ActorClassifiedBy = story.Policy.ClassifyBy(delivery.Identity{User: story.Promoter.User})
	o.Status.Times.Admitted = t
	o.Status.Phase, o.Status.Times.Started = delivery.PhaseRunning, t
	d.ops = append(d.ops, o)
	d.rollStep(func() {
		o.Status.Pointer = delivery.PointerChange{Before: st.Status.Pointer, After: to}
		o.Status.Applied, o.Status.Phase, o.Status.Times.Applied = true, delivery.PhaseVerifying, stamp(d.clock())
		st.Status.Pointer, st.Status.LastOp = to, o.Metadata.UID
		d.rollStep(func() {
			d.verify(o)
			d.rollTick()
		})
	})
}
