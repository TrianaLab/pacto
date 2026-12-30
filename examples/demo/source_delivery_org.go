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
	// refused is the version the promoter's plan refused on a Stage, by "env/service": the tick never asks for it again
	refused map[string]int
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
	w := &orgWorld{d: d, at: map[string]int{}, refused: map[string]int{}}
	var svcs []orgSvc
	for _, n := range orgDelivered {
		s, _ := orgByName(n)
		svcs = append(svcs, s)
		for _, env := range []string{story.Test, story.Prod} {
			st := newStage(n, env)
			st.Status.Conditions = []delivery.Condition{{Type: delivery.ConditionRecordStoreReady, Status: "True"}, ready}
			st.Status.Applier = adoptedApplier(st, now.Add(-8*24*time.Hour))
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
	// What each Stage ran before the week: version -2, delivered eight days ago.
	for k, s := range svcs {
		t := now.Add(-8*24*time.Hour + time.Duration(k)*20*time.Minute)
		w.done(s, story.Test, -2, t)
		w.done(s, story.Prod, -2, t.Add(3*time.Hour))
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
	// payments-webhooks asks a person for every change in test and prod, as its waiting 1.8.0 says: a version published
	// from the builder waits for team payments there, and its database turns Ready only where it is delivered (cold
	// test 3 B2 C3); payments-router's Stages take everything on their own
	// (orgAsksPerson, the rule the run records' waits follow too). It asks through spec.approval.always, so the promoter
	// still raises the published version's promote and holds it for a person (delivery.Takes "person"); a Stage that
	// advises raises nothing (delivery.AutoPromoteHold), and the published version would never reach a person's To do.
	// payments-batch's prod advises: its autonomy proposal below counts the promotes a person proposed there.
	for _, st := range d.stages {
		if !orgAsksPerson(st.Spec.Service.Name, st.Spec.Environment) {
			continue
		}
		if st.Spec.Service.Name == "payments-webhooks" {
			st.Spec.Approval.Always = true
		} else {
			st.Status.Level = delivery.LevelAdvise
		}
	}
	// payments-ledger's and search-query's teams ask a person for every promote into test.
	for _, n := range []string{"payments-ledger", "search-query"} {
		d.stage(story.Test, n).Spec.Approval.Always = true
	}
	// Held for a person, as the promoter's plan holds them: an agent's rollback of payments-worker in prod and three
	// promotes. Home lists the newest three.
	d.past(now.Add(-200*time.Minute), func() {
		w.rollback(svcs[3], story.Prod, "payments-worker fails its runtime checks in prod since its last change")
	})
	w.held(svcs[1], story.Test, 1, now.Add(-170*time.Minute))
	w.held(svcs[4], story.Prod, 1, now.Add(-120*time.Minute))
	w.held(svcs[11], story.Test, 1, now.Add(-15*time.Minute))
	// An agent's break-glass on payments-worker in prod, approved by alice
	// 20 minutes ago for an hour: Settings lists it among the open grants.
	w.breakGlass(svcs[3], story.Prod, now.Add(-20*time.Minute))
	// A Stage that stopped promoting: alice froze it.
	d.past(now.Add(-30*time.Minute), func() {
		_ = d.freeze(d.stage(story.Prod, "settlement-reports"), story.Alice, "while the settlement batch window runs")
	})
	// A change the readiness gate holds: payments-batch's next version verified in test, and prod refuses it until its
	// runbook claim is done. Its prod Stage still advises and asks for two verified promotes, not the default ten, before
	// the next step up; the readiness gate refused each, so its proposal names that it earned none.
	batch := d.stage(story.Prod, "payments-batch")
	batch.Spec.Autonomy.ProposeAfter = 2
	batch.Status.Proposal = d.proposal(batch)
	// Moving at load, one in each phase, so the first paint already shows the promoter at work.
	for i, n := range []string{"refunds-service", "notification-router", "mobile-bff"} {
		s, _ := orgByName(n)
		if o := w.admit(s, story.Test, w.at[story.Test+"/"+n]+1, now.Add(-time.Duration(3-i)*time.Minute)); o != nil {
			for range i {
				w.advance(o, now)
			}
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
		if env == story.Prod { // the payments team adds an error budget gate of its own on the way into prod, which passes
			left := flagshipBudgetLeft
			st.Spec.Gates.ErrorBudget = &delivery.ErrorBudgetGate{Min: budgetMin}
			st.Status.ErrorBudget = &delivery.ErrorBudget{Remaining: &left, Completeness: "complete", Provenance: "observed", Source: "prometheus", SourceType: "prometheus",
				Query: `slo:error_budget_remaining:ratio{service="` + svc + `"}`, AsOf: stamp(now.Add(-3 * time.Minute))}
		}
		d.stages = append(d.stages, st)
		d.delivered(st, rev.Digest, now.Add(-8*24*time.Hour))
	}
	// and its team asks a person for every promote into prod from then on
	d.stage(story.Prod, svc).Spec.Approval.Always = true
	d.flagshipWaits(rev, now)
}

// flagshipNextVersion is the payments-service version that waits at prod.
const flagshipNextVersion = "2.2.0"

// flagshipWaits is the seed spec's decision (seed_spec_test.go): payments-service
// 2.2.0 is published, verifies in test, and its promote into prod waits for a
// person of team payments. 2.2.0 is 2.1.3's contract at the next version, built
// in memory and never published, like the organization's revisions.
func (d *demoDelivery) flagshipWaits(cur delivery.Revision, now time.Time) {
	const svc = "payments-service"
	c := *cur.Bundle.Contract
	c.Service.Version = flagshipNextVersion
	b := *cur.Bundle
	b.Contract = &c
	dg := recordID("artifact " + svc + " " + flagshipNextVersion)
	next := finished(delivery.Revision{Digest: dg, ContractRef: demoRegistry + svc + "@" + dg, Bundle: &b})
	d.locked[dg] = next
	d.delivered(d.stage(story.Test, svc), dg, now.Add(-40*time.Minute))
	d.past(now.Add(-25*time.Minute), func() { d.offer(d.stage(story.Prod, svc), next, svc+" "+flagshipNextVersion+" passed test") })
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

// release is the promoter carrying r, the next revision of a service a
// person published in the tab, up the service's Stages: the registry watch
// reads it on each Stage that takes versions from the registry, and the
// promoter promotes it there as its plan says (carry). The organization's own
// promoter (tick) leaves the service to this path from then on, so its
// generated versions never overtake the published one. A service with no
// Stage moves nowhere.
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
			delivery.Publish(&st.Status, next.Digest)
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
// older version gives way to it, and the promote of next is admitted as
// delivery.PlanFor judges it (orgPlan): it moves on its own where the plan
// proceeds (the cluster's autoPromote), and waits for a person where it
// holds, with the plan's own question, so the Stage's level, its "why not
// yet" and the held question say one thing (R11-04, RC06). Once it verifies,
// every Stage that takes versions from st is offered it in turn. The caller
// holds the lock.
func (d *demoDelivery) carry(st *delivery.StageObject, next delivery.Revision, reason string) {
	svc, env, v := st.Spec.Service.Name, st.Metadata.Namespace, next.Bundle.Contract.Service.Version
	for _, w := range d.ops {
		if w.Metadata.Namespace == env && w.Spec.Stage == svc && w.Spec.Type == delivery.TypePromote && w.Status.Phase == delivery.PhaseHeld {
			w.Status.Reason, w.Status.Message = string(delivery.Superseded), svc+" "+v+" replaces it"
			d.conclude(w, delivery.Superseded, "")
		}
	}
	cand := st.Status
	cand.Candidate = next.Digest
	if delivery.AutoPromoteHold(st.Spec, cand) != "" {
		return // the promoter raises nothing: next waits as the Stage's candidate, its "why not yet" says why, a person proposes it
	}
	o := d.offer(st, next, reason)
	if o.Status.Phase == delivery.PhaseHeld {
		d.delivers[o.Metadata.UID] = func() { d.move(st, o, next) }
	} else if o.Status.Phase == delivery.PhasePending && o.Status.Plan.Predicted == delivery.PredictProceeds {
		d.move(st, o, next)
	}
}

// offer is the promoter admitting the promote of next on st, as
// delivery.PlanFor judges it (orgPlan); named by the version, never by a
// counter, so a replayed approval names the same promote in a new engine. It
// does not start it. The caller holds the lock.
func (d *demoDelivery) offer(st *delivery.StageObject, next delivery.Revision, reason string) *delivery.OperationObject {
	svc := st.Spec.Service.Name
	typ, _ := delivery.TypeByID(delivery.TypePromote)
	req := delivery.Request{Namespace: st.Metadata.Namespace, Stage: st.Metadata.Name, To: next.Digest, Reason: reason}
	spec := delivery.OperationSpec{Type: typ.ID, Stage: st.Metadata.Name, Facet: typ.Facet, Reason: reason,
		Params: delivery.Params{From: st.Status.Pointer, To: next.Digest}, Actor: delivery.Actor{User: story.Promoter.User}}
	spec.IntentDigest = delivery.IntentDigest(spec, st.Spec)
	id := strings.TrimPrefix(next.Digest, "sha256:")[:12]
	return d.admitOnly(st, spec, d.orgPlan(req, spec, st, story.Promoter), delivery.ObjectMeta{Namespace: st.Metadata.Namespace,
		UID: "op-release-" + st.Metadata.Namespace + "-" + id, Name: fmt.Sprintf("%s-%s-%s", svc, path.Base(typ.ID), id)}, d.clock())
}

// move runs o, the promote of next on st: the pointer moves a promoter step
// later, the version verifies two steps after that, and then every Stage
// that takes versions from st is offered it (carry). The caller holds the
// lock.
func (d *demoDelivery) move(st *delivery.StageObject, o *delivery.OperationObject, next delivery.Revision) {
	d.begin(o)
	d.step(func() {
		d.apply(o)
		d.steps(2, func() {
			d.settle(o, d.clock())
			if o.Status.Outcome != delivery.Succeeded {
				return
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

// stage is the Stage of s in env.
func (w *orgWorld) stage(s orgSvc, env string) *delivery.StageObject { return w.d.stage(env, s.Name) }

// holds is whether the plan of the promote of s's version m to env at at
// waits for a person (admit would hold it).
func (w *orgWorld) holds(s orgSvc, env string, m int, at time.Time) bool {
	d := w.d
	st := w.stage(s, env)
	req, spec := w.promoteOf(s, env, m)
	held := false
	d.past(at, func() { held = d.orgPlan(req, spec, st, story.Promoter).Predicted == delivery.PredictHeld })
	return held
}

// promoteOf is the promote of s's version m to env, as the promoter asks it.
func (w *orgWorld) promoteOf(s orgSvc, env string, m int) (delivery.Request, delivery.OperationSpec) {
	st := w.stage(s, env)
	typ, _ := delivery.TypeByID(delivery.TypePromote)
	req := delivery.Request{Namespace: env, Stage: s.Name, To: orgArtifact(s.Name, s.Version(m))}
	spec := delivery.OperationSpec{Type: typ.ID, Stage: s.Name, Facet: typ.Facet,
		Params: delivery.Params{From: st.Status.Pointer, To: req.To}, Actor: delivery.Actor{User: story.Promoter.User}}
	spec.IntentDigest = delivery.IntentDigest(spec, st.Spec)
	return req, spec
}

// admit is the promoter admitting the promote of s's version m to env at at,
// as delivery.PlanFor judges it (orgPlan): held, it waits for a person;
// refused, it concludes and the tick never asks for it again; otherwise it
// is pending, and the tick moves it (advance). nil when the plan refused it.
func (w *orgWorld) admit(s orgSvc, env string, m int, at time.Time) *delivery.OperationObject {
	d := w.d
	st := w.stage(s, env)
	v := s.Version(m)
	typ, _ := delivery.TypeByID(delivery.TypePromote)
	req, spec := w.promoteOf(s, env, m)
	w.seq++
	oid := strings.TrimPrefix(orgDigest("op", env, s.Name, v, strconv.Itoa(w.seq)), "sha256:")
	var o *delivery.OperationObject
	d.past(at, func() {
		o = d.admitOnly(st, spec, d.orgPlan(req, spec, st, story.Promoter),
			delivery.ObjectMeta{Namespace: env, Name: s.Name + "-" + path.Base(typ.ID) + "-" + oid[:10], UID: "op-org-" + oid[:16]}, d.clock())
	})
	if o.Status.Phase == delivery.PhaseConcluded {
		w.refused[env+"/"+s.Name] = m
		return nil
	}
	return o
}

// advance moves o one step at at: pending → running → verifying → concluded,
// each step the promoter's own (demoDelivery.begin, apply, settle), on the
// clock at names. A promote that waits for a person or for another Stage
// does not move. It reports whether o concluded.
func (w *orgWorld) advance(o *delivery.OperationObject, at time.Time) bool {
	d := w.d
	done := false
	d.past(at, func() {
		switch o.Status.Phase {
		case delivery.PhasePending:
			if o.Status.Plan == nil || o.Status.Plan.Predicted == delivery.PredictProceeds {
				d.begin(o)
			}
		case delivery.PhaseRunning:
			d.apply(o)
		case delivery.PhaseVerifying:
			d.settle(o, at) // its checks read at at
			if o.Status.Outcome == delivery.Succeeded {
				w.at[o.Metadata.Namespace+"/"+o.Spec.Stage] = w.versionOf(o)
			}
			done = o.Status.Phase == delivery.PhaseConcluded
		}
	})
	return done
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

// done is a promote of s's version m to env that concluded at at: the
// registry watch read the version (on the test Stage), the promoter admitted
// it, a person approved it where the plan held it for one, and it ran and
// verified.
func (w *orgWorld) done(s orgSvc, env string, m int, at time.Time) {
	st := w.stage(s, env)
	if c := st.Spec.Candidates; c.UpstreamStage == nil && c.UpstreamRecords == nil {
		delivery.Publish(&st.Status, orgArtifact(s.Name, s.Version(m)))
	}
	o := w.admit(s, env, m, at.Add(-6*time.Minute))
	if o == nil {
		return
	}
	if o.Status.Phase == delivery.PhaseHeld { // the approval runs it to its conclusion
		w.d.past(at.Add(-5*time.Minute), func() {
			w.d.decide(o, w.d.callerOf(story.Alice), o.Status.Plan.Floor.Decision, "", "recorder", delivery.AcceptsFor(o.Status, o.Status.Plan.Floor.Decision))
		})
	}
	for _, t := range []time.Time{at.Add(-5 * time.Minute), at.Add(-3 * time.Minute), at} {
		if w.advance(o, t) {
			break
		}
	}
	if o.Status.Outcome == delivery.Succeeded {
		w.at[env+"/"+s.Name] = m
	}
}

// held is the promote of s's version m to env admitted at at, which the
// promoter's plan holds for a person of s's team.
func (w *orgWorld) held(s orgSvc, env string, m int, at time.Time) {
	w.admit(s, env, m, at)
}

// rollback is an agent asking the promoter to roll back the newest promote
// of s on env, for why: the plan holds an agent's rollback for a person.
func (w *orgWorld) rollback(s orgSvc, env, why string) {
	d := w.d
	var last *delivery.OperationObject
	for _, o := range d.ops {
		if o.Metadata.Namespace == env && o.Spec.Stage == s.Name && o.Spec.Type == delivery.TypePromote && o.Status.Applied {
			last = o
		}
	}
	if last != nil {
		_, _, _ = d.propose(delivery.Request{Namespace: env, Stage: s.Name, Type: delivery.TypeRollback, Undoes: last.Metadata.Name, Reason: why}, story.PayAgent)
	}
}

// breakGlass is an hour's edit elevation in env on s's Stage, asked by the
// payments agent four minutes before at, approved by alice a minute before
// and concluded at at: events into the promoter, which plans, holds and
// concludes it.
func (w *orgWorld) breakGlass(s orgSvc, env string, at time.Time) {
	d := w.d
	var o *delivery.OperationObject
	d.past(at.Add(-4*time.Minute), func() {
		o, _, _ = d.propose(delivery.Request{Namespace: env, Stage: s.Name, Type: delivery.TypeBreakGlass,
			Reason: "the settlement batch is stuck and no Pacto operation reaches its queue",
			Params: &delivery.Params{Role: "edit", Namespace: env, Minutes: 60}}, story.PayAgent)
	})
	if o == nil || o.Status.Phase != delivery.PhaseHeld {
		return
	}
	d.past(at.Add(-time.Minute), func() {
		d.decide(o, d.callerOf(story.Alice), delivery.Approve, "", "recorder", delivery.AcceptsFor(o.Status, delivery.Approve))
	})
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
		// a version the plan refused is never asked for again (chargebacks-service 1.3.0 stays out of prod: its
		// readiness is below the minimum, the seed spec)
		if r, ok := w.refused[env+"/"+s.Name]; moving[env+"/"+s.Name] || d.released[s.Name] || d.stage(env, s.Name).Status.Frozen || ok && r == m {
			continue
		}
		if env == story.Test {
			delivery.Publish(&w.stage(s, env).Status, orgArtifact(s.Name, s.Version(m))) // its CI published it
		}
		// the tick runs on a timer nobody on the page set: it admits no promote a person must decide, so the decisions to
		// take are the seeded ones, the same on every load and at every moment a reader opens a page; one it would hold is
		// never asked for again, as a refused one. The hold is judged on the Stage the promote is admitted to, after its CI
		// published the version: judged before, a publish that turns the plan to held (payouts-service, 81 ticks in) let a
		// decision reach the payments team's To do with nobody acting (fact-divergence rule 5, slow-read)
		if w.holds(s, env, m, now) {
			w.refused[env+"/"+s.Name] = m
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
