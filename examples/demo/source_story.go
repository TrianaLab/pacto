package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/trianalab/pacto/v4/examples/story"
	"github.com/trianalab/pacto/v4/pkg/auditlog"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/diff"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/impact"
	"github.com/trianalab/pacto/v4/pkg/ociindex"
	"github.com/trianalab/pacto/v4/pkg/semver"
)

// The browser demo's story world: the three requests the agent makes for
// alice, replayed through the engine when the story reaches them.
//
//  1. It proposes payments-api 5.0.0, which removes POST /v1/refunds: the
//     proposed bundle joins the impact provider by ref and impact.Analyze
//     judges it against the fleet.
//  2. It publishes 4.3.0, which deprecates the operation: the version rule
//     admits it, the tab's key signs it, the fleet refolds with it and dev
//     picks it up.
//  3. It publishes refunds-worker 0.2.0, which asks the postgresql offering
//     for a small database: dev and staging provision it on their own,
//     production waits for a person and the agent's own approval does not
//     count.
//
// Each request appends what it leaves to the Audit log's registry. The
// agent's inputs are embedded apart from ./bundles, since nothing publishes
// them before the story does.

// The story's people (Decision 8). The agent runs as a service account, so
// the delivery policy classifies it as an agent; the Audit log names it the
// way an agent's records do.
const (
	storyPerson     = "alice@acme.io"
	storyTeam       = "team-payments-ops"
	storyAgentUser  = "system:serviceaccount:agents:refunds-agent"
	storyAgentActor = "agent:refunds-agent on behalf of " + storyPerson
)

// storyAlice is the person the story's agent works for, as the visitor acts
// in story mode: team payments-ops, which owns payments-api and
// refunds-worker, with update rights in the story's Stages.
var storyAlice = story.Persona{Name: "acme-alice", User: storyPerson, Groups: []string{storyTeam}}

// storyAuditRegistry is the registry host the Audit log reads the story's
// records under: the demo registry the fleet refs name, so a record's
// repository and digest are the revision ref the impact provider knows.
const storyAuditRegistry = "demo.pacto.local/"

// storyWorld replays the story's requests. done counts the requests run.
type storyWorld struct {
	done     int
	boot     time.Time
	last     time.Time    // the newest record's time
	src      *EmbedSource // the published bundles: baselines and offerings
	inputs   *EmbedSource // the agent's bundles
	fold     *demoFolder
	audit    *demoAuditStore
	delivery *demoDelivery
}

// newStoryWorld is the world before any request: the story starts at boot.
func newStoryWorld(boot time.Time, src, inputs *EmbedSource, fold *demoFolder, audit *demoAuditStore, d *demoDelivery) *storyWorld {
	w := &storyWorld{boot: boot, src: src, inputs: inputs, fold: fold, audit: audit, delivery: d}
	d.decided = w.decided
	return w
}

// decided records a person's approval of the story's production provision
// in the Audit log, by the person who decided: the record a decision leaves.
// The caller holds the delivery lock.
func (w *storyWorld) decided(o *delivery.OperationObject, by string, decision delivery.Decision) error {
	if decision != delivery.Approve || o.Spec.Stage != "refunds-worker" || o.Spec.Type != delivery.TypeProvision {
		return nil
	}
	_, digest, _ := strings.Cut(o.Spec.Params.To, "@")
	_, err := w.recordAs(by, "refunds-worker", "ref-0.2.0-approved-"+o.Metadata.Namespace, auditDecision, "approved", digest, "", w.stamp(time.Now()), auditlog.VerdictVerified)
	return err
}

// Run runs the requests 1..k that have not run yet, in order. A request runs
// once, so a lower or repeated k changes nothing.
func (w *storyWorld) Run(k int) error {
	requests := []func(context.Context) error{w.request1, w.request2, w.request3}
	for w.done < min(k, len(requests)) {
		if err := requests[w.done](context.Background()); err != nil {
			return fmt.Errorf("story request %d: %w", w.done+1, err)
		}
		w.done++
	}
	return nil
}

// stamp is t to the second, a second after the last record when it would
// not be later: the Audit log orders by time, so each record of a request
// reads after the one before it.
func (w *storyWorld) stamp(t time.Time) time.Time {
	t = t.Truncate(time.Second)
	if !t.After(w.last) {
		t = w.last.Add(time.Second)
	}
	w.last = t
	return t
}

// storyStart is how far a boot runs the story: the page's ?story=k when it
// names a request, else all of them.
func storyStart(param string) int {
	if k, err := strconv.Atoi(param); err == nil && k >= 0 && k <= 3 {
		return k
	}
	return 3
}

// entry is the bundle of service at version: the agent's when it made one,
// else the published one.
func (w *storyWorld) entry(service, version string) *versionEntry {
	if e := w.inputs.byName[service][version]; e != nil {
		return e
	}
	return w.src.byName[service][version]
}

// ref is the revision reference of service at version, as the fleet names it.
func (w *storyWorld) ref(service, version string) string {
	return demoRegistry + service + "@sha256:" + w.entry(service, version).hash
}

// record appends a record about service to the Audit log: an artifact
// tagged tag, or a referrer of subject.
func (w *storyWorld) record(service, tag, kind, action, subject, code string, at time.Time, verdict string) (ociindex.Descriptor, error) {
	return w.recordAs(storyAgentActor, service, tag, kind, action, subject, code, at, verdict)
}

// recordAs is record by actor.
func (w *storyWorld) recordAs(actor, service, tag, kind, action, subject, code string, at time.Time, verdict string) (ociindex.Descriptor, error) {
	d := auditDemoDesc(storyAuditRegistry+service, tag, kind, action, actor, service, subject, at)
	if code != "" {
		d.Annotations[ociindex.AnnCode] = code
	}
	return d, w.audit.append(storyAuditRegistry+service, tag, d, verdict)
}

// request1 is the agent's proposal of payments-api 5.0.0 and the gate's
// refusal of it: one refused entry about the proposed bundle, citing the
// first code impact's one emitter gives, the code pacto ci and the PR
// comment give for the same change.
func (w *storyWorld) request1(ctx context.Context) error {
	e := w.entry("payments-api", "5.0.0")
	w.fold.byRef[w.ref("payments-api", "5.0.0")] = e.bundle
	res, err := demoImpactProvider(w.fold.byRef)(ctx, w.fold.cur.Load().SnapshotForSerialization(), w.ref("payments-api", "4.2.0"), w.ref("payments-api", "5.0.0"), true)
	if err != nil {
		return err
	}
	if res.Gate != impact.GateBlocked {
		return fmt.Errorf("the fleet no longer blocks payments-api 5.0.0: %s", res.GateReason)
	}
	d := auditDemoDesc(storyAuditRegistry+"payments-api", "5.0.0", auditContract, "proposed", storyAgentActor, "payments-api", "", w.stamp(w.boot.Add(-time.Minute)))
	d.Digest = "sha256:" + e.hash // the proposed bundle itself, by the digest the impact provider resolves
	// A proposal is pushed unsigned: nobody vouches for it before it is published.
	if err := w.audit.append(storyAuditRegistry+"payments-api", "5.0.0", d, auditlog.VerdictUnsigned); err != nil {
		return err
	}
	refusals := res.Refusals("pacto impact " + w.ref("payments-api", "4.2.0") + " " + w.ref("payments-api", "5.0.0"))
	if len(refusals) == 0 {
		return errors.New("the blocked proposal of payments-api 5.0.0 has no refusal")
	}
	_, err = w.record("payments-api", "5.0.0-refused", auditDecision, "refused", d.Digest, string(refusals[0].Code), w.stamp(w.boot.Add(-time.Minute)), auditlog.VerdictVerified)
	return err
}

// request2 is the agent's publish of payments-api 4.3.0; the promoter then
// proposes it to dev. The fleet is partial (ledger-sync's traffic cannot be
// read), so the impact gate reads unknown and the promote waits for
// payments-ops to accept the unknown: Pacto never reads unknown as safe.
func (w *storyWorld) request2(ctx context.Context) error {
	rev, err := w.publish(ctx, "payments-api", "4.3.0")
	if err != nil {
		return err
	}
	d := w.delivery
	d.mu.Lock()
	defer d.mu.Unlock()
	defer d.changed()
	to := delivery.Revision{Digest: rev.Digest, ContractRef: rev.ResolvedRef, Bundle: rev.Bundle}
	st := d.stage(storyLadder[0], "payments-api")
	// The registry watch reads the new version and judges its publisher.
	st.Status.Published = append(st.Status.Published, rev.Digest)
	d.judge(st, stamp(d.clock()))
	spec := delivery.OperationSpec{Type: delivery.TypePromote, Stage: "payments-api", Facet: delivery.FacetPointer,
		Reason: "payments-api 4.3.0 was published", Params: delivery.Params{From: st.Status.Pointer, To: rev.Digest}, Actor: delivery.Actor{User: story.Promoter.User}}
	_, err = d.raise(st, spec, "", delivery.PlanInput{To: to, Snapshot: w.fold.cur.Load().SnapshotForSerialization()})
	return err
}

// request3 is the agent's publish of refunds-worker 0.2.0 and the database
// it asks for. The agent raises the dev provision for alice; the promoter
// raises staging and production as the version climbs. Production waits
// for a person, and the agent's approval is judged as the promoter judges
// any approval: it does not count.
func (w *storyWorld) request3(ctx context.Context) error {
	rev, err := w.publish(ctx, "refunds-worker", "0.2.0")
	if err != nil {
		return err
	}
	to := locked(w.src, w.entry("refunds-worker", "0.2.0"), "refunds-worker")
	if _, err := w.record("refunds-worker", "ref-0.2.0-requested", auditDecision, "requested", rev.Digest, "", w.stamp(time.Now()), auditlog.VerdictVerified); err != nil {
		return err
	}
	d := w.delivery
	d.mu.Lock()
	defer d.mu.Unlock()
	defer d.changed()
	snap := w.fold.cur.Load().SnapshotForSerialization()
	var held *delivery.OperationObject
	for i, env := range storyLadder {
		actor, behalf := story.Promoter.User, ""
		if i == 0 {
			actor, behalf = storyAgentUser, storyPerson
		}
		st := d.stage(env, "refunds-worker")
		changes := delivery.PlanProvision(delivery.ProvisionInput{Environment: env, Namespace: env, Service: st.Spec.Service, To: to, Snapshot: snap}).Changes
		spec := delivery.OperationSpec{Type: delivery.TypeProvision, Stage: "refunds-worker", Facet: delivery.FacetProvision,
			Reason: "refunds-worker 0.2.0 asks for a database", Actor: delivery.Actor{User: actor},
			Params: delivery.Params{To: to.ContractRef, PlanDigest: delivery.ProvisionPlanDigest(changes)}}
		o, err := d.raise(st, spec, behalf, delivery.PlanInput{To: to, Running: to.ContractRef, Snapshot: snap, Production: []string{storyLadder[2]},
			Offerings: storyOfferings(to)})
		if err != nil {
			return err
		}
		if o.Status.Phase == delivery.PhaseHeld {
			held = o
			break
		}
	}
	if held == nil || held.Metadata.Namespace != storyLadder[2] {
		return errors.New("production did not wait for a person")
	}
	return w.agentApproves(held, rev.Digest)
}

// storyOfferings stands in for the cluster's check of who signed each
// offering to's configurations name (Publishers.Offerings): the demo has no
// registry and no Sigstore, so each pinned offering reads as signed by its
// publish workflow on main, which the installation's publisher rule covers,
// as the demo registry reads postgresql's newest revision
// (source_fleet_provenance.go).
func storyOfferings(to delivery.Revision) []delivery.OfferingRevision {
	var out []delivery.OfferingRevision
	for _, name := range slices.Sorted(maps.Keys(to.ConfigRefs)) {
		r := to.ConfigRefs[name]
		_, digest, ok := strings.Cut(contract.TrimOCIScheme(r.Ref), "@")
		if !ok || r.Offering == nil {
			continue
		}
		subject := "https://github.com/trianalab/" + r.Offering.Service.Name + "/.github/workflows/publish.yml@refs/heads/main"
		out = append(out, delivery.OfferingRevision{Ref: r.Ref, Digest: digest, Signature: &fleet.BundleProvenance{Signature: fleet.BundleSignature{
			Status: fleet.SignatureVerified, Source: "rule", Signer: subject, Issuer: "https://token.actions.githubusercontent.com", Bundles: 1,
			Reason: "signed by " + subject + ", which the publisher rule \"derived from ghcr.io/trianalab\" covers"}}})
	}
	return out
}

// agentApproves is the agent approving the held o: the promoter's own rule
// refuses it, the operation says so as the promoter does, and the Audit log
// records the refusal with its code, about the revision subject. The caller
// holds the delivery lock.
func (w *storyWorld) agentApproves(o *delivery.OperationObject, subject string) error {
	d, now := w.delivery, w.stamp(time.Now())
	a := delivery.ApprovalSpec{Operation: o.Metadata.Name, OperationUID: o.Metadata.UID, IntentDigest: o.Spec.IntentDigest,
		Decision: delivery.Approve, By: storyAgentUser, AuthTime: stamp(now)}
	code, why := delivery.ApprovalRefusal(o.Spec, o.Status, o.Metadata.UID, a, now, story.Policy, 0, delivery.WorkloadAccess{Allowed: true})
	if code == "" {
		return errors.New("the promoter counted the agent's approval")
	}
	d.n++
	o.Status.Message = fmt.Sprintf("Approval %s-approval-%d by %s does not count: %s", o.Metadata.Name, d.n, storyAgentUser, why)
	_, err := w.record("refunds-worker", "ref-0.2.0-refused", auditDecision, "refused", subject, string(code), now, auditlog.VerdictVerified)
	return err
}

// publish is the agent publishing service at version in the tab: the
// version rule against the highest published version below it (the rule
// pacto publish applies, pkg/diff's bump), a signature by the tab's key, the
// revision added to the fleet, and the published record and its signature
// in the Audit log.
func (w *storyWorld) publish(ctx context.Context, service, version string) (fleet.RawRevision, error) {
	e := w.inputs.byName[service][version]
	published := slices.Collect(maps.Keys(w.src.byName[service]))
	for _, r := range w.fold.story {
		if r.Bundle.Contract.Service.Name == service {
			published = append(published, r.Bundle.Contract.Service.Version)
		}
	}
	baseline := ""
	for _, v := range published {
		if semver.Compare(v, version) < 0 && (baseline == "" || semver.Compare(v, baseline) > 0) {
			baseline = v
		}
	}
	if b := w.entry(service, baseline); b != nil {
		c := diff.Compare(ctx, b.bundle.Contract, e.bundle.Contract, b.bundle.FS, e.bundle.FS).Classification
		if err := diff.CheckBump(baseline, version, diff.RequiredBump(c, baseline)); err != nil {
			return fleet.RawRevision{}, fmt.Errorf("the version rule refuses %s %s: %s since %s: %w", service, version, c, baseline, err)
		}
	}
	digest := "sha256:" + e.hash
	statement, _ := json.Marshal(map[string]any{"subject": []map[string]any{{"name": storyAuditRegistry + service, "digest": map[string]string{"sha256": e.hash}}}})
	sig, _ := edSigner{w.delivery.key}.Sign(ctx, "application/vnd.in-toto+json", statement) // ed25519 signing cannot fail
	verdict := auditlog.VerdictVerified
	if w.delivery.verifier("", 0, sig) != nil {
		verdict = auditlog.VerdictInvalid
	}
	rev := fleet.RawRevision{Bundle: e.bundle, RequestedRef: requestedRef(demoRegistry, service, version), ResolvedRef: w.ref(service, version), Digest: digest, Document: e.doc}
	if err := w.fold.publish(rev); err != nil {
		return rev, err
	}
	now := w.stamp(time.Now())
	pub := auditDemoDesc(storyAuditRegistry+service, version, auditContract, "published", storyAgentActor, service, "", now)
	pub.Digest = digest
	if err := w.audit.append(storyAuditRegistry+service, version, pub, verdict); err != nil {
		return rev, err
	}
	_, err := w.record(service, "ref-"+version+"-signed", auditSignature, "signed", digest, "", w.stamp(now), verdict)
	return rev, err
}

// raise admits spec on st as the promoter admits an operation: the actor's
// class, the principal an agent names (behalf), the plan delivery.PlanFor
// makes over in, then held, refused or carried out. A carried out change
// concludes at once. The caller holds the lock.
func (d *demoDelivery) raise(st *delivery.StageObject, spec delivery.OperationSpec, behalf string, in delivery.PlanInput) (*delivery.OperationObject, error) {
	if behalf != "" {
		spec.OnBehalfOf = &delivery.Principal{User: behalf}
	}
	class, by := story.Policy.ClassifyBy(delivery.Identity{User: spec.Actor.User})
	if code, why := delivery.AdmitPrincipal(spec, class, story.Policy); code != "" {
		return nil, fmt.Errorf("%s: %s", code, why)
	}
	spec.IntentDigest = delivery.IntentDigest(spec, st.Spec)
	in.Spec, in.Stage, in.Status, in.Namespace, in.Class = spec, st.Spec, st.Status, st.Metadata.Namespace, class
	p := delivery.PlanFor(context.Background(), in)
	d.n++
	t := d.clock()
	o := &delivery.OperationObject{Metadata: delivery.ObjectMeta{Namespace: st.Metadata.Namespace, UID: fmt.Sprintf("op-%d", d.n),
		Name: fmt.Sprintf("%s-%s-%d", spec.Stage, strings.TrimPrefix(spec.Type, "delivery.pacto.trianalab.io/"), d.n), CreationTimestamp: stamp(t)}, Spec: spec}
	o.Status.ActorClass, o.Status.ActorClassifiedBy = class, by
	o.Status.Plan, o.Status.Verdicts, o.Status.Times.Admitted = &p, p.Verdicts, stamp(t)
	d.ops = append(d.ops, o)
	switch p.Predicted {
	case delivery.PredictRejected:
		return nil, fmt.Errorf("%s in %s was rejected: %s", spec.Type, st.Metadata.Namespace, strings.Join(p.Conflicts, "; "))
	case delivery.PredictHeld, delivery.PredictWaits:
		o.Status.Phase, o.Status.Question, o.Status.Times.Held = delivery.PhaseHeld, p.Question, stamp(t)
	default:
		o.Status.Phase, o.Status.Times.Started, o.Status.Applied, o.Status.Times.Applied = delivery.PhaseRunning, stamp(t), true, stamp(t)
		if spec.Facet == delivery.FacetPointer {
			o.Status.Pointer = delivery.PointerChange{Before: st.Status.Pointer, After: spec.Params.To}
			st.Status.Pointer, st.Status.LastOp = spec.Params.To, o.Metadata.UID
		}
		d.conclude(o, delivery.Succeeded, delivery.Verified)
	}
	return o, nil
}

// demoFolder refolds the narrative fleet with the tab's own revisions: the
// systems a visitor claimed and the versions the story published. Every view
// reads the new fleet from the next request on.
type demoFolder struct {
	src, partners *EmbedSource
	byRef         map[string]*contract.Bundle
	cur           *atomic.Pointer[fleet.Query]
	refresh       func()
	claims, story []fleet.RawRevision
}

func (f *demoFolder) fold() error {
	s, refs, err := buildDemoFleet(f.src, f.partners, append(slices.Clone(f.story), f.claims...)...)
	if err != nil {
		return err
	}
	maps.Copy(f.byRef, refs)
	f.cur.Store(fleet.NewQuery(s))
	f.refresh()
	return nil
}

// claimed refolds with every claimed revision of the tab (source_declare.go).
func (f *demoFolder) claimed(claims []fleet.RawRevision) error {
	f.claims = claims
	return f.fold()
}

// publish refolds with one more published revision.
func (f *demoFolder) publish(r fleet.RawRevision) error {
	f.story = append(f.story, r)
	return f.fold()
}

// demoImpactProvider returns the impact provider the demo wires into the
// dashboard. It analyzes against the snapshot the dashboard hands it, the SAME
// published snapshot the Operational Graph serves (so snapshotIds match, section 2.2), resolving the two revisions from the
// in-memory ref index. Observed edges are folded into that snapshot by
// buildDemoFleet, so include-observed is a real capability driven by the SAME
// pipeline the Operational Graph uses (surfacing a shadow consumer), not a placebo
// and not a second, divergent source of observed data.
func demoImpactProvider(byRef map[string]*contract.Bundle) func(context.Context, *fleet.FleetSnapshot, string, string, bool) (*impact.Result, error) {
	return func(ctx context.Context, snap *fleet.FleetSnapshot, oldRef, newRef string, includeObserved bool) (*impact.Result, error) {
		oldB, newB := byRef[oldRef], byRef[newRef]
		if oldB == nil || newB == nil {
			return nil, fmt.Errorf("unknown revision reference (old=%q new=%q)", oldRef, newRef)
		}
		// An inferred contract is read like the CLI reads it: by its location.
		inferred, _ := contract.InferredRef(newRef)
		return impact.Analyze(ctx, oldB.Contract, newB.Contract, oldB.FS, newB.FS, snap, impact.Options{
			IncludeObserved:  includeObserved,
			InferredProvider: inferred,
		}), nil
	}
}
