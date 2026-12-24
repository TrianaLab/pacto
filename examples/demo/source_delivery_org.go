package main

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// The organization's delivery (source_org.go): the generated services that
// ship through Stages on test then prod, a week of promotions behind them,
// changes held for their team, and a promoter that keeps moving them while the
// tab is open, so Delivery and Home never read "0 moving". Simulated like the
// rest of the tab: no records are signed for these Stages, so their history
// is read from status, as on a cluster without the recorder.

// orgDelivered are the generated services with Stages: all of team payments
// and one of six other teams, and orgfleet.Second.
// demoOrdersService is the narrative's commerce service with Stages of its own.
const demoOrdersService = "orders-service"

var orgDelivered = []string{"payments-reconciler", "payments-ledger", "payments-batch", "payments-worker", "payments-webhooks",
	"payments-router", "refunds-service", "payouts-service", "chargebacks-service", "settlement-reports",
	"identity-webhooks", "search-query", "notification-router", "reviews-service", "price-engine", "mobile-bff",
	// orgfleet's Second, last so every other service keeps its turn: its contract's Code names its Stages
	"sms-gateway"}

// orgWorld is the organization's part of the delivery world: the version each
// Stage runs (minors past production's) and whose change starts next.
type orgWorld struct {
	d    *demoDelivery
	at   map[string]int // "env/service" → the version it runs, as orgSvc.Version's m
	next int
	// seq numbers the Operations this world admits, in order: their names hash it, never the clock, so a
	// decision's address stays the same across reloads of the demo
	seq int
}

// orgArtifact is the artifact digest of a generated service's version.
func orgArtifact(service, version string) string { return orgDigest("artifact", service, version) }

// orgVersionOf is the version of a generated service whose artifact digest
// is digest, or "".
func orgVersionOf(service, digest string) string {
	s, found := orgByName(service)
	for m := -3; found && m <= 12; m++ {
		if v := s.Version(m); orgArtifact(service, v) == digest {
			return v
		}
	}
	return ""
}

// orgRevision is what Describe reads for a generated service's artifact: its
// contract at that version. ok is false for any other digest.
func orgRevision(service, digest string) (delivery.Revision, bool) {
	s, found := orgByName(service)
	if !found {
		return delivery.Revision{}, false
	}
	for m := -3; m <= 12; m++ {
		v := s.Version(m)
		if orgArtifact(service, v) != digest {
			continue
		}
		b, _, err := s.Bundle(v, "", demoNow())
		if err != nil {
			return delivery.Revision{}, false
		}
		return delivery.Revision{Digest: digest, ContractRef: orgRegistry + service + "@" + orgDigest("contract", service, v), Bundle: b}, true
	}
	return delivery.Revision{}, false
}

// orgDelivery adds the organization's Stages and their week to d, as of now,
// and returns the world the live promoter moves (tick).
func (d *demoDelivery) orgDelivery(now time.Time) *orgWorld {
	d.mu.Lock()
	defer d.mu.Unlock()
	defer d.changed()
	w := &orgWorld{d: d, at: map[string]int{}}
	var svcs []orgSvc
	for _, n := range orgDelivered {
		s, _ := orgByName(n)
		svcs = append(svcs, s)
		for _, env := range []string{story.Test, story.Prod} {
			st := newStage(n, env)
			st.Status.Conditions = []delivery.Condition{{Type: delivery.ConditionRecordStoreReady, Status: "True"}, ready}
			st.Status.Applier = adoptedApplier(st, now.Add(-8*24*time.Hour))
			dg := orgArtifact(n, s.Version(-2))
			st.Status.Pointer, st.Status.Verified, st.Status.Offered = dg, []string{dg}, []string{dg}
			w.at[env+"/"+n] = -2
			d.stages = append(d.stages, st)
		}
	}
	// orders-service, the commerce service the narrative publishes, ships
	// through Flux in test and production too: its Stages have run what its
	// last publish offered since before the week, so its page names where it
	// is delivered and its day-2 operations plan on a Stage.
	for _, env := range []string{story.Test, story.Prod} {
		st := newStage(demoOrdersService, env)
		st.Status.Conditions = []delivery.Condition{{Type: delivery.ConditionRecordStoreReady, Status: "True"}, ready}
		st.Status.Applier = adoptedApplier(st, now.Add(-8*24*time.Hour))
		d.stages = append(d.stages, st)
	}
	// The week: version -1 six days ago, then production's version over the
	// last day, then the next version in test for every second service.
	for k, s := range svcs {
		t0 := now.Add(-6*24*time.Hour + time.Duration(k)*40*time.Minute)
		t1 := now.Add(-30*time.Hour + time.Duration(k)*70*time.Minute)
		w.done(s, story.Test, -1, t0)
		w.done(s, story.Prod, -1, t0.Add(5*time.Hour))
		w.done(s, story.Test, 0, t1)
		w.done(s, story.Prod, 0, t1.Add(6*time.Hour))
		if k%2 == 0 && k < 12 {
			w.done(s, story.Test, 1, now.Add(-95*time.Minute+time.Duration(k)*8*time.Minute))
		}
	}
	// Held for a person: three for team payments, which alice answers for
	// (two placements and a rollback she approves), and one for team
	// search, which she does not. Home lists the newest
	// three: search-query's, the newest of alice's and audit-log's new signer
	// (a trust raise she approves, source_delivery_trust.go).
	w.heldAs(delivery.TypeRollback, svcs[3], story.Prod, -1, now.Add(-200*time.Minute), "payments-worker fails its runtime checks in prod since its last change. Roll it back to 1.%d.0?")
	w.held(svcs[1], story.Test, 1, now.Add(-170*time.Minute), "payments-ledger 1.%d.0 changes the refunds API that refunds-service and payouts-service call; both accept it. Promote it to test?")
	w.held(svcs[4], story.Prod, 1, now.Add(-120*time.Minute), "payments-webhooks 1.%d.0 still asks for payments-ledger ^2.0.0, which no Stage runs. Promote it to prod anyway?")
	w.held(svcs[11], story.Test, 1, now.Add(-15*time.Minute), "search-query 1.%d.0 drops a field search-suggest reads. Promote it to test?")
	// An agent's break-glass on payments-worker in prod, approved by alice
	// 20 minutes ago for an hour: Settings lists it among the open grants.
	w.breakGlass(svcs[3], story.Prod, now.Add(-20*time.Minute))
	// A Stage that stopped promoting.
	frozen := d.stage(story.Prod, "settlement-reports")
	frozen.Status.Frozen, frozen.Status.FrozenReason = true, "frozen by alice@example.com while the settlement batch window runs"
	// payments-webhooks asks a person for every change in test and prod, as its waiting 1.8.0 says: a version published
	// from the builder waits for team payments there, and its database turns Ready only where it is delivered (cold
	// test 3 B2 C3); payments-router's Stages take everything on their own
	// (orgAsksPerson, the rule the run records' waits follow too)
	for _, st := range d.stages {
		if orgAsksPerson(st.Spec.Service.Name, st.Spec.Environment) {
			st.Status.Level = delivery.LevelAdvise
		}
	}
	// A change the readiness gate holds: payments-batch's next version verified in test, and prod refuses it until its
	// runbook claim is done. Its prod Stage still advises, and its two verified promotes earned the next step up (it asks
	// for two, not the default ten), so the mark offers it ("held: readiness below").
	batch := d.stage(story.Prod, "payments-batch")
	batch.Spec.Autonomy.ProposeAfter = 2
	batch.Status.Proposal = d.proposal(batch)
	// Moving at load, one in each phase, so the first paint already shows the promoter at work.
	for i, n := range []string{"refunds-service", "notification-router", "mobile-bff"} {
		s, _ := orgByName(n)
		o := w.admit(s, story.Test, w.at[story.Test+"/"+n]+1, now.Add(-time.Duration(3-i)*time.Minute))
		for range i {
			w.advance(o, now)
		}
	}
	return w
}

// flagship gives payments-service, the narrative's flagship, its Stages in
// test and prod: they run 2.1.3, the version its targets report, so its page
// draws the ladder from Stages, with production's gates on the step into it.
// src is the narrative's bundles, whose 2.1.3 revision Describe reads.
func (d *demoDelivery) flagship(src *EmbedSource, now time.Time) {
	const svc, version = "payments-service", "2.1.3"
	d.mu.Lock()
	defer d.mu.Unlock()
	defer d.changed()
	e := src.byName[svc][version]
	rev := delivery.Revision{Digest: "sha256:" + e.hash, ContractRef: demoRegistry + svc + "@sha256:" + e.hash, Bundle: e.bundle}
	if d.locked == nil {
		d.locked = map[string]delivery.Revision{}
	}
	d.locked[rev.Digest] = rev
	for _, env := range []string{story.Test, story.Prod} {
		st := newStage(svc, env)
		st.Status.Conditions = []delivery.Condition{{Type: delivery.ConditionRecordStoreReady, Status: "True"}, ready}
		st.Status.Applier = adoptedApplier(st, now.Add(-8*24*time.Hour))
		st.Status.Pointer, st.Status.Verified, st.Status.Offered = rev.Digest, []string{rev.Digest}, []string{rev.Digest}
		if env == story.Prod { // the payments team adds an error budget gate of its own on the way into prod, which passes
			left := flagshipBudgetLeft
			st.Spec.Gates.ErrorBudget = &delivery.ErrorBudgetGate{Min: budgetMin}
			st.Status.ErrorBudget = &delivery.ErrorBudget{Remaining: &left, Completeness: "complete", Provenance: "observed", Source: "prometheus", SourceType: "prometheus",
				Query: `slo:error_budget_remaining:ratio{service="` + svc + `"}`, AsOf: stamp(now.Add(-3 * time.Minute))}
		}
		d.stages = append(d.stages, st)
	}
	d.flagshipWaits(rev, now)
}

// flagshipNextVersion is the payments-service version that waits at prod.
const flagshipNextVersion = "2.2.0"

// flagshipWaits is the seed spec's decision (seed_spec_test.go): payments-service
// 2.2.0 verified in test, and its promote into prod waits for a person of team
// payments-leads. 2.2.0 is 2.1.3's contract at the next version, built in memory
// and never published, like the organization's revisions.
func (d *demoDelivery) flagshipWaits(cur delivery.Revision, now time.Time) {
	const svc = "payments-service"
	c := *cur.Bundle.Contract
	c.Service.Version = flagshipNextVersion
	b := *cur.Bundle
	b.Contract = &c
	dg := recordID("artifact " + svc + " " + flagshipNextVersion)
	next := finished(delivery.Revision{Digest: dg, ContractRef: demoRegistry + svc + "@" + dg, Bundle: &b})
	d.locked[dg] = next
	test := d.stage(story.Test, svc)
	test.Status.Pointer, test.Status.Verified, test.Status.Offered = dg, []string{cur.Digest, dg}, []string{cur.Digest, dg}
	d.flagshipHeld(cur.Digest, next, now.Add(-25*time.Minute), now)
}

// finished is r with the readiness claims its contract left open done: the
// flagship's next version finishes them, so it waits at prod for a person
// only, never on readiness.
func finished(r delivery.Revision) delivery.Revision {
	c := *r.Bundle.Contract
	if c.Readiness != nil {
		rd := *c.Readiness
		rd.Claims = slices.Clone(rd.Claims)
		for i := range rd.Claims {
			if rd.Claims[i].Status != contract.StatusDone && rd.Claims[i].Status != contract.StatusDeferred {
				rd.Claims[i].Status = contract.StatusDone
			}
		}
		c.Readiness = &rd
	}
	b := *r.Bundle
	b.Contract = &c
	r.Bundle = &b
	return r
}

// flagshipHeld is the promoter's promote of payments-service from the
// digest from to next into prod, admitted at at and judged at now, waiting
// for a person of flagshipApprovers. The caller holds the lock.
func (d *demoDelivery) flagshipHeld(from string, next delivery.Revision, at, now time.Time) *delivery.OperationObject {
	const svc = "payments-service"
	c, v, dg := next.Bundle.Contract, next.Bundle.Contract.Service.Version, next.Digest
	prod := d.stage(story.Prod, svc)
	typ, _ := delivery.TypeByID(delivery.TypePromote)
	spec := delivery.OperationSpec{Type: typ.ID, Stage: svc, Facet: typ.Facet, Params: delivery.Params{From: from, To: dg}, Actor: delivery.Actor{User: story.Promoter.User}}
	spec.IntentDigest = delivery.IntentDigest(spec, prod.Spec)
	o := &delivery.OperationObject{Metadata: delivery.ObjectMeta{Namespace: story.Prod, Name: svc + "-" + path.Base(typ.ID) + "-" + strings.TrimPrefix(dg, "sha256:")[:10], UID: "op-flagship-" + strings.TrimPrefix(dg, "sha256:")[:16], CreationTimestamp: stamp(at)}, Spec: spec}
	o.Status.ActorClass, o.Status.ActorClassifiedBy = story.Policy.ClassifyBy(delivery.Identity{User: story.Promoter.User})
	o.Status.Verdicts = []delivery.Verdict{{Gate: delivery.GateImpact, Phase: "pre", Result: delivery.Pass, Message: "every declared consumer accepts " + v},
		delivery.ReadinessVerdict(c, now)}
	q := svc + " " + v + " passed test and every caller accepts it. Promote it to prod?"
	p := delivery.Plan{Predicted: delivery.PredictHeld, Question: q, IntentDigest: spec.IntentDigest, Verdicts: o.Status.Verdicts,
		Floor: delivery.Floor{Human: true, Decision: delivery.Approve, Owners: []string{flagshipApprovers}}}
	o.Status.Plan, o.Status.Phase, o.Status.Question = &p, delivery.PhaseHeld, q
	o.Status.Times.Admitted, o.Status.Times.Held = stamp(at), stamp(at)
	d.ops = append(d.ops, o)
	return o
}

// release is the promoter carrying r, the next revision of a service a
// person published in the tab, up the service's Stages: each Stage that
// takes versions from the registry lists it, and carry moves it on as each
// Stage's policy says. The organization's own promoter (tick) leaves the
// service to this path from then on, so its generated versions never
// overtake the published one. A service with no Stage moves nowhere.
func (d *demoDelivery) release(r fleet.RawRevision, who string) {
	if r.Bundle == nil || r.Bundle.Contract == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	defer d.changed()
	svc, v := r.Bundle.Contract.Service.Name, r.Bundle.Contract.Service.Version
	next := finished(delivery.Revision{Digest: r.Digest, ContractRef: r.ResolvedRef, Bundle: r.Bundle, ConfigRefs: d.configRefs(r.Bundle)})
	if d.locked == nil {
		d.locked = map[string]delivery.Revision{}
	}
	d.locked[next.Digest] = next
	for _, st := range d.stages {
		if c := st.Spec.Candidates; st.Spec.Service.Name == svc && c.UpstreamStage == nil && c.UpstreamRecords == nil {
			d.released[svc] = true
			st.Status.Published = append(st.Status.Published, next.Digest)
			d.carry(st, next, svc+" "+v+" was published by "+who)
		}
	}
}

// hasStages says service ships through Stages the promoter moves.
func (d *demoDelivery) hasStages(service string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.ContainsFunc(d.stages, func(st *delivery.StageObject) bool { return st.Spec.Service.Name == service })
}

// runsIn is the environments service has Stages in, each once, in the
// order the Stages were made: where the review judges a route through a
// shared gateway, as the builder reads it.
func (d *demoDelivery) runsIn(service string) []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out []string
	for _, st := range d.stages {
		if st.Spec.Service.Name == service && !slices.Contains(out, st.Spec.Environment) {
			out = append(out, st.Spec.Environment)
		}
	}
	return out
}

// carry is the promoter offering next to st: a promote held there for an
// older version gives way to it. As the cluster's promoter does
// (integrations/kubernetes autoPromote), a Stage that delivery.AutoPromoteHold
// lets move on its own, and that does not ask a person for every change,
// moves to it at once; any other holds it for a person of the service's team,
// with the question naming AutoPromoteHold's reason, so the Stage's level, its
// "why not yet" and the held question say one thing (R11-04, RC06).
// payments-service's prod waits for a person of flagshipApprovers, as the
// story tells. The caller holds the lock.
func (d *demoDelivery) carry(st *delivery.StageObject, next delivery.Revision, reason string) {
	svc, env, v := st.Spec.Service.Name, st.Metadata.Namespace, next.Bundle.Contract.Service.Version
	for _, w := range d.ops {
		if w.Metadata.Namespace == env && w.Spec.Stage == svc && w.Spec.Type == delivery.TypePromote && w.Status.Phase == delivery.PhaseHeld {
			w.Status.Reason, w.Status.Message = string(delivery.Superseded), svc+" "+v+" replaces it"
			d.conclude(w, delivery.Superseded, "")
		}
	}
	at := d.clock()
	if svc == "payments-service" && env == story.Prod {
		d.flagshipHeld(st.Status.Pointer, next, at, at)
		return
	}
	o := d.promoteOp(st, next, reason, at)
	cand := st.Status
	cand.Candidate = next.Digest
	why := delivery.AutoPromoteHold(st.Spec, cand)
	if why == "" && !st.Spec.Approval.Always {
		d.move(st, o, next)
		return
	}
	if why == "" {
		why = "the Stage asks a person to approve every change"
	}
	team := next.Bundle.Contract.Service.Owner.Team
	if s, ok := orgByName(svc); ok {
		team = s.Team
	}
	q := fmt.Sprintf("%s %s is published, and in %s %s. Deliver it to %s?", svc, v, env, why, env)
	p := delivery.Plan{Predicted: delivery.PredictHeld, Question: q, IntentDigest: o.Spec.IntentDigest,
		Floor: delivery.Floor{Human: true, Decision: delivery.Approve, Owners: []string{team}}, Verdicts: o.Status.Verdicts}
	o.Status.Plan, o.Status.Phase, o.Status.Question, o.Status.Times.Held = &p, delivery.PhaseHeld, q, stamp(at)
	d.delivers[o.Metadata.UID] = func() { d.move(st, o, next) }
}

// promoteOp is the promoter's promote of next on st, admitted at at.
func (d *demoDelivery) promoteOp(st *delivery.StageObject, next delivery.Revision, reason string, at time.Time) *delivery.OperationObject {
	svc := st.Spec.Service.Name
	typ, _ := delivery.TypeByID(delivery.TypePromote)
	spec := delivery.OperationSpec{Type: typ.ID, Stage: svc, Facet: typ.Facet, Reason: reason,
		Params: delivery.Params{From: st.Status.Pointer, To: next.Digest}, Actor: delivery.Actor{User: story.Promoter.User}}
	spec.IntentDigest = delivery.IntentDigest(spec, st.Spec)
	// named by the version, never by a counter, so a replayed approval names the same promote in a new engine
	id := strings.TrimPrefix(next.Digest, "sha256:")[:12]
	o := &delivery.OperationObject{Metadata: delivery.ObjectMeta{Namespace: st.Metadata.Namespace, UID: "op-release-" + st.Metadata.Namespace + "-" + id,
		Name: fmt.Sprintf("%s-%s-%s", svc, path.Base(typ.ID), id), CreationTimestamp: stamp(at)}, Spec: spec}
	o.Status.ActorClass, o.Status.ActorClassifiedBy = story.Policy.ClassifyBy(delivery.Identity{User: story.Promoter.User})
	o.Status.Times.Admitted, o.Status.Phase = stamp(at), delivery.PhasePending
	o.Status.Verdicts = []delivery.Verdict{{Gate: delivery.GateImpact, Phase: "pre", Result: delivery.Pass, Message: "every declared consumer accepts " + next.Bundle.Contract.Service.Version}}
	d.ops = append(d.ops, o)
	return o
}

// move runs o, the promote of next on st: the pointer moves a promoter step
// later, the version verifies two steps after that, and then every Stage
// that takes versions from st is offered it (carry). The caller holds the
// lock.
func (d *demoDelivery) move(st *delivery.StageObject, o *delivery.OperationObject, next delivery.Revision) {
	o.Status.Phase, o.Status.Question, o.Status.Times.Started = delivery.PhaseRunning, "", stamp(d.clock())
	d.step(func() {
		o.Status.Pointer = delivery.PointerChange{Before: st.Status.Pointer, After: next.Digest}
		o.Status.Applied, o.Status.Phase, o.Status.Times.Applied = true, delivery.PhaseVerifying, stamp(d.clock())
		st.Status.Pointer, st.Status.LastOp = next.Digest, o.Metadata.UID
		d.startLogs(st, next, o.Status.Times.Applied)
		if d.onDelivered != nil {
			d.onDelivered(st.Metadata.Namespace, st.Spec.Service.Name, next.ContractRef)
		}
		d.steps(2, func() {
			d.conclude(o, delivery.Succeeded, delivery.Verified)
			for _, l := range []*[]string{&st.Status.Verified, &st.Status.Offered} {
				if !slices.Contains(*l, next.Digest) {
					*l = append(*l, next.Digest)
				}
			}
			for _, down := range d.stages {
				if up := down.Spec.Candidates.UpstreamStage; up != nil && up.Name == st.Metadata.Name && up.Namespace == st.Metadata.Namespace {
					d.carry(down, next, o.Spec.Reason)
				}
			}
		})
	})
}

// versionsOf are the versions of service the promoter knows, published or
// not: what a draft must not take.
func (d *demoDelivery) versionsOf(service string) []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out []string
	for _, r := range d.locked {
		if r.Bundle != nil && r.Bundle.Contract != nil && r.Bundle.Contract.Service.Name == service {
			out = append(out, r.Bundle.Contract.Service.Version)
		}
	}
	return out
}

// flagshipBudgetLeft is the percent of payments-service's error budget left,
// above the budgetMin its prod Stage asks for.
const flagshipBudgetLeft = 64

// flagshipApprovers is the team whose person approves payments-service into prod.
const flagshipApprovers = "payments-leads"

// stage is the Stage of s in env.
func (w *orgWorld) stage(s orgSvc, env string) *delivery.StageObject { return w.d.stage(env, s.Name) }

// admit is the promoter admitting the promote of s's version m to env at at.
func (w *orgWorld) admit(s orgSvc, env string, m int, at time.Time) *delivery.OperationObject {
	return w.admitAs(delivery.TypePromote, s, env, m, at)
}

// admitAs is admit for an Operation of type id, named after its verb.
func (w *orgWorld) admitAs(id string, s orgSvc, env string, m int, at time.Time) *delivery.OperationObject {
	st := w.stage(s, env)
	v := s.Version(m)
	typ, _ := delivery.TypeByID(id)
	spec := delivery.OperationSpec{Type: id, Stage: s.Name, Facet: typ.Facet,
		Params: delivery.Params{From: st.Status.Pointer, To: orgArtifact(s.Name, v)}, Actor: delivery.Actor{User: story.Promoter.User}}
	spec.IntentDigest = delivery.IntentDigest(spec, st.Spec)
	w.seq++
	oid := strings.TrimPrefix(orgDigest("op", env, s.Name, v, strconv.Itoa(w.seq)), "sha256:")
	o := &delivery.OperationObject{Metadata: delivery.ObjectMeta{Namespace: env, Name: s.Name + "-" + path.Base(typ.ID) + "-" + oid[:10], UID: "op-org-" + oid[:16], CreationTimestamp: stamp(at)}, Spec: spec}
	o.Status.ActorClass, o.Status.ActorClassifiedBy = story.Policy.ClassifyBy(delivery.Identity{User: story.Promoter.User})
	o.Status.Phase, o.Status.Times.Admitted = delivery.PhasePending, stamp(at)
	o.Status.Verdicts = []delivery.Verdict{{Gate: delivery.GateImpact, Phase: "pre", Result: delivery.Pass, Message: "every declared consumer accepts " + v}}
	if id == delivery.TypePromote {
		// a promote carries its version through pacto.published, so once it verifies here the Stage offers it downstream:
		// prod's candidate is the newest version test verified (chargebacks-service 1.3.0 waits at prod, the seed spec)
		o.Status.Verdicts = append(o.Status.Verdicts, delivery.Verdict{Gate: delivery.GatePublished, Phase: "pre", Result: delivery.Pass, Message: v + " is signed by a trusted publisher"})
	}
	w.d.ops = append(w.d.ops, o)
	return o
}

// advance moves o one step at at: pending → running → verifying → concluded.
// It reports whether o concluded.
func (w *orgWorld) advance(o *delivery.OperationObject, at time.Time) bool {
	st := w.d.stage(o.Metadata.Namespace, o.Spec.Stage)
	switch o.Status.Phase {
	case delivery.PhasePending:
		o.Status.Phase, o.Status.Times.Started = delivery.PhaseRunning, stamp(at)
	case delivery.PhaseRunning:
		o.Status.Pointer = delivery.PointerChange{Before: st.Status.Pointer, After: o.Spec.Params.To}
		o.Status.Applied, o.Status.Phase, o.Status.Times.Applied = true, delivery.PhaseVerifying, stamp(at)
		st.Status.Pointer, st.Status.LastOp = o.Spec.Params.To, o.Metadata.UID
	case delivery.PhaseVerifying:
		o.Status.Verdicts = append(o.Status.Verdicts, delivery.Verdict{Gate: "health", Phase: "verify", Result: delivery.Pass,
			Citation: map[string]string{"provider": "mira"}, Message: "the error ratio stayed under 1% in the verify window"})
		prev := w.d.at
		w.d.at = at.Add(-7 * time.Minute) // conclude stamps the clock, which steps 7 minutes
		w.d.conclude(o, delivery.Succeeded, delivery.Verified)
		w.d.at = prev
		w.at[o.Metadata.Namespace+"/"+o.Spec.Stage] = w.versionOf(o)
		return true
	}
	return false
}

// versionOf is the m of the version o promotes.
func (w *orgWorld) versionOf(o *delivery.OperationObject) int {
	s, _ := orgByName(o.Spec.Stage)
	for m := -3; m <= 12; m++ {
		if orgArtifact(s.Name, s.Version(m)) == o.Spec.Params.To {
			return m
		}
	}
	return 0
}

// done is a promote of s's version m to env that concluded at at.
func (w *orgWorld) done(s orgSvc, env string, m int, at time.Time) {
	o := w.admit(s, env, m, at.Add(-6*time.Minute))
	if env == story.Prod && s.Team == "payments" { // team payments approves every prod promote by hand
		o.Status.Approvals = []delivery.ApprovalRecord{{Name: o.Metadata.Name + "-approval", By: story.Alice.User, Decision: delivery.Approve,
			AuthTime: stamp(at.Add(-5 * time.Minute)), Record: recordID(o.Metadata.Name + "-approval")}}
	}
	w.advance(o, at.Add(-5*time.Minute))
	w.advance(o, at.Add(-3*time.Minute))
	w.advance(o, at)
}

// held is a promote of s's version m to env held at at for s's team; question
// names the version's minor with %d.
func (w *orgWorld) held(s orgSvc, env string, m int, at time.Time, question string) {
	w.heldAs(delivery.TypePromote, s, env, m, at, question)
}

// breakGlass is an hour's edit elevation in env on s's Stage, asked by the
// payments agent and approved by alice, concluded at at.
func (w *orgWorld) breakGlass(s orgSvc, env string, at time.Time) {
	typ, _ := delivery.TypeByID(delivery.TypeBreakGlass)
	spec := delivery.OperationSpec{Type: typ.ID, Stage: s.Name, Facet: typ.Facet, Reason: "the settlement batch is stuck and no Pacto operation reaches its queue",
		Params: delivery.Params{Role: "edit", Namespace: env, Minutes: 60}, Actor: delivery.Actor{User: story.PayAgent.User}}
	spec.IntentDigest = delivery.IntentDigest(spec, w.stage(s, env).Spec)
	w.seq++
	oid := strings.TrimPrefix(orgDigest("op", env, s.Name, "break-glass", strconv.Itoa(w.seq)), "sha256:")
	o := &delivery.OperationObject{Metadata: delivery.ObjectMeta{Namespace: env, Name: s.Name + "-break-glass-" + oid[:10], UID: "op-org-" + oid[:16], CreationTimestamp: stamp(at.Add(-4 * time.Minute))}, Spec: spec}
	o.Status.ActorClass, o.Status.ActorClassifiedBy = story.Policy.ClassifyBy(delivery.Identity{User: story.PayAgent.User})
	o.Status.Approvals = []delivery.ApprovalRecord{{Name: o.Metadata.Name + "-approval", By: story.Alice.User, Decision: delivery.Approve,
		AuthTime: stamp(at.Add(-time.Minute)), Record: recordID(o.Metadata.Name + "-approval")}}
	o.Status.Phase, o.Status.Outcome = delivery.PhaseConcluded, delivery.Succeeded
	o.Status.Times.Admitted, o.Status.Times.Finished = stamp(at.Add(-4*time.Minute)), stamp(at)
	w.d.ops = append(w.d.ops, o)
}

// heldAs is held for an Operation of type id.
func (w *orgWorld) heldAs(id string, s orgSvc, env string, m int, at time.Time, question string) {
	o := w.admitAs(id, s, env, m, at.Add(-time.Minute))
	q := fmt.Sprintf(question, s.Minor+m)
	p := delivery.Plan{Predicted: delivery.PredictHeld, Question: q, IntentDigest: o.Spec.IntentDigest,
		Floor:    delivery.Floor{Human: true, Decision: delivery.Approve, Owners: []string{s.Team}},
		Verdicts: o.Status.Verdicts}
	o.Status.Plan, o.Status.Phase, o.Status.Question, o.Status.Times.Held = &p, delivery.PhaseHeld, q, stamp(at)
}

// tick is one step of the live promoter: every change moving takes its next
// step and the next service's change is admitted, test first, then prod once
// test runs a newer version. Three changes are always moving.
func (w *orgWorld) tick(now time.Time) {
	d := w.d
	d.mu.Lock()
	defer d.mu.Unlock()
	defer d.changed()
	moving := map[string]bool{}
	for _, o := range d.ops {
		if !strings.HasPrefix(o.Metadata.UID, "op-org-") {
			continue
		}
		switch o.Status.Phase {
		case delivery.PhasePending, delivery.PhaseRunning, delivery.PhaseVerifying:
			if !w.advance(o, now) {
				moving[o.Metadata.Namespace+"/"+o.Spec.Stage] = true
			}
		case delivery.PhaseHeld:
			moving[o.Metadata.Namespace+"/"+o.Spec.Stage] = true // a held Stage takes no other change
		}
	}
	for range len(orgDelivered) {
		s, _ := orgByName(orgDelivered[w.next%len(orgDelivered)])
		w.next++
		test, prod := w.at[story.Test+"/"+s.Name], w.at[story.Prod+"/"+s.Name]
		env, m := story.Test, test+1
		if prod < test {
			env, m = story.Prod, test
		}
		// a service below its readiness minimum never moves into prod: chargebacks-service 1.3.0 waits there (seed spec)
		if moving[env+"/"+s.Name] || d.released[s.Name] || d.stage(env, s.Name).Status.Frozen || env == story.Prod && s.BelowMin {
			continue
		}
		w.admit(s, env, m, now)
		return
	}
}

// The demo's organization profiles (#600 M8), picked from the page's ?org=
// (boot.js hands it to the engine as __pactoOrg): "large" adds Globex's
// installation ladder and the Stages of its three ladders beside the
// story's; "flat" drops every promotion order, so each Stage takes new
// artifacts straight from the registry and Delivery draws no ladder. Any
// other value keeps the story as it is.
const (
	orgLarge = "large"
	orgFlat  = "flat"
)

// globexLadder is Globex's installation ladder, root to leaf.
var globexLadder = []string{"build", "integration", "pre-prod", "prod-canary", story.Prod}

// globexPaths are the Globex services and the environments each one's
// Stages climb: the standard ladder, the batch ladder for analytics and the
// partner ladder.
var globexPaths = []struct {
	service string
	envs    []string
}{
	{"billing", globexLadder},
	{"reports", []string{"build", "integration", "batch-soak", story.Prod}},
	{"partner-api", []string{"build", "integration", "partner-uat", story.Prod}},
}

// useOrg switches the world to the profile org; call it once, after
// newDemoDelivery and before the first read.
func (d *demoDelivery) useOrg(org string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	switch org {
	case orgLarge:
		for _, p := range globexPaths {
			for i, env := range p.envs {
				s := newStage(p.service, env)
				s.Status.Conditions = []delivery.Condition{ready}
				if i == 0 {
					s.Spec.Candidates = delivery.Candidates{Registry: &delivery.RegistryCandidates{}}
				} else {
					s.Spec.Candidates = delivery.Candidates{UpstreamStage: &delivery.StageRef{Name: p.service, Namespace: p.envs[i-1]}}
				}
				switch env {
				case "pre-prod":
					s.Spec.Gates.Verify.Window = "2h"
				case "batch-soak":
					s.Spec.Gates.Verify.Window = "6h"
				case "partner-uat", story.Prod:
					s.Spec.Approval.Always = true
				}
				d.stages = append(d.stages, s)
			}
		}
	case orgFlat:
		for _, s := range d.stages {
			if c := s.Spec.Candidates; c.UpstreamStage != nil || c.UpstreamRecords != nil {
				s.Spec.Candidates = delivery.Candidates{Registry: &delivery.RegistryCandidates{}}
			}
		}
	default:
		return
	}
	d.org = org
	d.changed()
}

// orgLadderRungs is the installation ladder the chart declares in the
// current profile.
// Once a person publishes a platform map in the tab, the map is the one
// store of the ladders, as on an installation: its default ladder's path.
func (d *demoDelivery) orgLadderRungs() []delivery.LadderRung {
	source := "the chart value delivery.environments.ladder"
	names := []string{story.Test, story.Prod}
	d.mu.Lock()
	if d.mapPath != nil && d.org == "" {
		source, names = "the platform map platform-map", d.mapPath
	}
	d.mu.Unlock()
	if d.org == orgLarge {
		names = globexLadder
	}
	out := make([]delivery.LadderRung, len(names))
	for i, n := range names {
		out[i] = delivery.LadderRung{Name: n, Source: source, Provenance: delivery.RungDeclared}
		if i > 0 && d.org != orgFlat {
			out[i].Upstream = names[i-1]
		}
	}
	return out
}

// configRefs is what b's configuration refs resolve to: a revision a person
// published names its offerings to a backup or a restore exactly as a seeded
// one does (cold test 6, B2).
func (d *demoDelivery) configRefs(b *contract.Bundle) validation.ConfigRefs {
	if d.refs == nil {
		return nil
	}
	refs, _ := validation.ResolveConfigRefs(context.Background(), b.Contract, b.FS, validation.ConfigRefOptions{Resolver: d.refs})
	return refs
}
