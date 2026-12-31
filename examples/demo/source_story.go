package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/auditlog"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/blockdraft"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v5/pkg/diff"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/impact"
	"github.com/trianalab/pacto/v5/pkg/ociindex"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/semver"
)

// The browser demo's story world: the three requests the agent makes for
// alice, replayed through the engine when the story reaches them.
//
//  1. It proposes payments-api 5.0.0, which removes POST /v1/refunds: the
//     block kernel plans it, impact.Analyze judges it against the fleet and
//     the kernel refuses it; the proposed bundle joins the impact provider
//     by ref.
//  2. It publishes 4.3.0, which deprecates the operation: the kernel plans
//     it, the version rule admits it, the kernel publishes it with the
//     agent's approval, the tab's key signs it, the fleet refolds with it
//     and dev picks it up.
//  3. It publishes refunds-worker 0.2.0, which asks the postgresql offering
//     for a small database: dev and staging provision it on their own,
//     production waits for a person and the agent's own approval does not
//     count.
//
// The agent plans and publishes through the block kernel the agent's tools
// call (pacto_block_plan, pacto_block_publish), with the same arguments and
// the same agent approval; storyPlanner stands in for the service planner
// of an installed Pacto, as demoOfferingPlanner does for offerings.
// TestStoryParityWithTools pins each request's code and intent digest to
// what the in-process tools answer for the same input.
//
// Each request appends what it leaves to the Audit log's registry. The
// agent's inputs are embedded apart from ./bundles, since nothing publishes
// them before the story does.

// The story's people (Decision 8). The agent runs as a service account, so
// the delivery policy classifies it as an agent; the Audit log names it the
// way an agent's records do. The person it works for is the demo's Alice
// (story.Alice.User): one person, one name in every row and in the user chip.
const (
	storyPerson     = "alice@example.com"
	storyTeam       = "team-payments-ops"
	storyAgentUser  = "system:serviceaccount:agents:refunds-agent"
	storyAgentOf    = "agent:refunds-agent on behalf of "
	storyAgentActor = storyAgentOf + storyPerson
)

// storyAlice is Alice as the agent's world signs her in: team payments-ops,
// which owns payments-api and refunds-worker, with update rights in the
// agent's Stages.
var storyAlice = story.Persona{Name: "acme-alice", User: storyPerson, Groups: []string{storyTeam}}

// storyAuditRegistry is the registry host the Audit log reads the story's
// records under: the demo registry the fleet refs name, so a record's
// repository and digest are the revision ref the impact provider knows.
const storyAuditRegistry = "demo.pacto.local/"

// storyWorld replays the story's requests. done counts the requests run.
type storyWorld struct {
	done     int
	writes   int // the writes a person or an agent recorded in the tab under a tag of their own (wrote)
	boot     time.Time
	last     time.Time    // the newest record's time
	src      *EmbedSource // the published bundles: baselines and offerings
	inputs   *EmbedSource // the agent's bundles
	fold     *demoFolder
	audit    *demoAuditStore
	delivery *demoDelivery
	kernel   *block.Kernel
	planned  []block.Plan // the kernel's plan of each change the agent asked for, in order
}

// newStoryWorld is the world before any request: the story starts at boot.
func newStoryWorld(boot time.Time, src, inputs *EmbedSource, fold *demoFolder, audit *demoAuditStore, d *demoDelivery) *storyWorld {
	w := &storyWorld{boot: boot, src: src, inputs: inputs, fold: fold, audit: audit, delivery: d}
	w.kernel = block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: storyPlanner{w}}, Signer: demoKernelSigner})
	d.decided, d.proposed = w.decided, w.dataAsked
	return w
}

// dataAsked records who asked for a restore or a backup in the Audit log:
// "alice asked for a restore of subscriptions 1.0.0 · production". The caller
// holds the delivery lock.
func (w *storyWorld) dataAsked(o *delivery.OperationObject, by string) error {
	return w.dataRecord(o, by, "asked for", "requested")
}

// dataRecord records by's verb on the restore or backup o, about the
// version its Stage runs, in a repository of the environment's operations on
// the service: a tag per operation, so a second restore never replaces the
// first. tag is the word the Audit log reads past the version (audVer).
func (w *storyWorld) dataRecord(o *delivery.OperationObject, by, verb, tag string) error {
	what := map[string]string{delivery.TypeRestore: "a restore of", delivery.TypeBackup: "a backup of"}[o.Spec.Type]
	if what == "" {
		return nil
	}
	env, svc, ver := o.Metadata.Namespace, o.Spec.Stage, ""
	if st := w.delivery.stage(o.Metadata.Namespace, o.Spec.Stage); st != nil {
		svc, env = st.Spec.Service.Name, cmp.Or(st.Spec.Environment, env)
		if r := w.delivery.Describe(context.Background(), st, st.Status.Pointer); r.Bundle != nil && r.Bundle.Contract != nil {
			ver = r.Bundle.Contract.Service.Version + "-"
		}
	}
	path := storyAuditRegistry + "operations/" + o.Metadata.Namespace + "/" + svc
	id := ver + tag + "-" + o.Metadata.Name
	d := auditDemoDesc(path, id, auditDecision, verb+" "+what, by, svc, "", w.stamp(writeNow()))
	d.Annotations[ociindex.AnnEnvironment] = env
	return w.audit.append(path, id, d, auditlog.VerdictVerified)
}

// decided records a person's decision in the Audit log, by the person who
// decided: the record a decision leaves. A promotion's Approve or Reject
// names the service, the version and the environment; the story's
// production provision its approval. The caller holds the delivery lock.
func (w *storyWorld) decided(o *delivery.OperationObject, by string, decision delivery.Decision) error {
	if o.Spec.Type == delivery.TypePromote {
		return w.promoteDecided(o, by, decision)
	}
	if done := map[delivery.Decision]string{delivery.Approve: "approved", delivery.AcceptUnknown: "approved", delivery.Reject: "rejected"}[decision]; done != "" {
		if err := w.dataRecord(o, by, done, done); err != nil {
			return err
		}
	}
	if decision != delivery.Approve || o.Spec.Stage != "refunds-worker" || o.Spec.Type != delivery.TypeProvision {
		return nil
	}
	_, digest, _ := strings.Cut(o.Spec.Params.To, "@")
	_, err := w.recordAs(by, "refunds-worker", "0.2.0-approved-"+o.Metadata.Namespace, auditDecision, "approved", digest, "", w.stamp(writeNow()), auditlog.VerdictVerified)
	return err
}

// promoteDecided records a promotion's decision (approve, reject or accept-unknown): "alice approved
// payments-service 2.2.0 · prod", tagged by the version in a repository of
// the environment's decisions about the service.
func (w *storyWorld) promoteDecided(o *delivery.OperationObject, by string, decision delivery.Decision) error {
	env, svc := o.Metadata.Namespace, o.Spec.Stage
	st := w.delivery.stage(env, o.Spec.Stage)
	ver := o.Metadata.Name
	if st != nil {
		svc = st.Spec.Service.Name
		if r := w.delivery.Describe(context.Background(), st, o.Spec.Params.To); r.Bundle != nil && r.Bundle.Contract != nil {
			ver = r.Bundle.Contract.Service.Version
		}
	}
	// the demo's past tense of the record's decision; an accepted unknown keeps the recorder's own spelling
	action := cmp.Or(map[delivery.Decision]string{delivery.Approve: "approved", delivery.Reject: "rejected"}[decision], string(decision))
	path := storyAuditRegistry + "decisions/" + env + "/" + svc
	// a tagged record, never a referrer of the version: the decisions repository holds no artifact of the service, so a
	// subject there would read as dangling (the version is in the tag and the object)
	d := auditDemoDesc(path, o.Metadata.Name+"/"+action, auditDecision, action, by, svc, "", w.stamp(writeNow()))
	d.Annotations[ociindex.AnnEnvironment] = env
	// what the person signed, as the recorder indexes an approval record (deliveryrecord.ApprovalAnnotations over the
	// one record builder): the reason, the version digest, the gates when signed and what it accepted or approved past
	for k, v := range signedAnnotations(o, by, decision) {
		if k != ociindex.AnnAction {
			d.Annotations[k] = v
		}
	}
	// one tag per decision (a reject and a later approval of one version are two records), led by the version
	return w.audit.append(path, ver+"-"+action+"-"+o.Metadata.Name, d, auditlog.VerdictVerified)
}

// signedAnnotations are the index annotations of the approval record by's decision on o leaves (the newest of theirs
// that o's status holds), built by the one record builder (delivery.NewApprovalRecord) and indexed as the recorder
// indexes it; nil when o holds none.
func signedAnnotations(o *delivery.OperationObject, by string, decision delivery.Decision) map[string]string {
	for i := len(o.Status.Approvals) - 1; i >= 0; i-- {
		a := o.Status.Approvals[i]
		if a.By != by || a.Decision != decision {
			continue
		}
		spec := delivery.ApprovalSpec{Operation: o.Metadata.Name, OperationUID: o.Metadata.UID, IntentDigest: o.Spec.IntentDigest,
			Decision: a.Decision, Note: a.Note, By: a.By, Accepts: a.Accepted}
		return deliveryrecord.ApprovalAnnotations(delivery.NewApprovalRecord(delivery.RecordStage{}, "", *o, spec, delivery.ApprovalSigner{Kind: delivery.SignerPerson}, ""))
	}
	return nil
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

// storyStart is how far a boot runs the agent's requests: the page's
// ?story=k when it names a request, else all of them.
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

// demoWrite is what one write did, as its Audit log record names it (R10-09, RC33): who did action to the exact object, at
// the revision the write answered (its version and digest), in the environment it names, if any.
type demoWrite struct {
	who, object, version, digest, action, env string
	// repo is the repository under the story's registry the record is tagged in; empty is the object's own, where a
	// publish is tagged by its version
	repo string
	kind string
}

// wrote is the one record every write the tab serves leaves in the Audit log (R10-09, RC33): a publish, a draft sent,
// an exception, a retire, a claim. It names the exact object and the revision the write answered, by the digest the
// dashboard's "See in Audit log" asks for (objectAuditHref). A digest already recorded records nothing, so a write the
// tab records twice reads once. A world with no story (a generated fleet) records nothing.
func (w *storyWorld) wrote(e demoWrite) error {
	if w == nil {
		return nil
	}
	if _, done := w.audit.verdicts[e.digest]; done && e.digest != "" {
		return nil
	}
	repo, tag := storyAuditRegistry+cmp.Or(e.repo, e.object), e.version
	if e.repo != "" || e.action != "published" {
		w.writes++ // a tag per write, so a later record never replaces an earlier one
		tag = cmp.Or(e.version, "0.0.0") + "-" + strings.Fields(e.action)[0] + "-" + strconv.Itoa(w.writes)
	}
	d := auditDemoDesc(repo, tag, cmp.Or(e.kind, auditContract), e.action, e.who, e.object, "", w.stamp(writeNow()))
	if e.digest != "" {
		d.Digest = e.digest
	}
	if e.env != "" {
		d.Annotations[ociindex.AnnEnvironment] = e.env
	}
	return w.audit.append(repo, tag, d, auditlog.VerdictVerified)
}

// personPublished records who's publish of rev in the Audit log: "alice published payments-service 2.3.0", by the digest
// the dashboard's See in Audit log asks for.
func (w *storyWorld) personPublished(who string, rev fleet.RawRevision) error {
	if w == nil || rev.Bundle == nil || rev.Bundle.Contract == nil {
		return nil
	}
	c := rev.Bundle.Contract.Service
	return w.wrote(demoWrite{who: who, object: c.Name, version: c.Version, digest: rev.Digest, action: "published"})
}

// wroteBlock records a publish the fleet does not fold as a revision (a ladder, a gate, a golden path, an offering edit,
// the settings), a draft a person or an agent sent, an exception and a retire, through wrote: the object its reference
// names, at the version and digest the write answered. A reference with no digest gets the record's, so the result's
// link opens the record (R10-09: "See in Audit log" opened a digest the log did not know).
func (w *storyWorld) wroteBlock(who string, p block.Plan, ref block.Ref, draft bool) (block.Ref, error) {
	if w == nil {
		return ref, nil
	}
	e := demoWrite{who: who, object: cmp.Or(path.Base(ref.Repo), p.Name), version: ref.Version, action: "published"}
	switch {
	case draft && person(who):
		e.action = "saved a draft of"
	case draft:
		e.action = "proposed"
	case p.Change.Action == block.ActionRetire || p.Change.Action == block.ActionDelete:
		e.object, e.version, e.action, e.repo = p.Change.Name, p.Change.Version, "retired", "retired/"+p.Change.Name
		if !slices.Contains(auditServices(w.fold.cur.Load()), p.Change.Name) {
			e.action = "removed" // the last version's retire removed the service, the word the Remove service dialog uses
		}
	}
	if r := acceptanceOf(p); r != nil && !draft {
		e.object, e.repo = r.Service, "accepted/"+r.Service
		e.version, e.action = excepted(r, p.Covers)
	}
	if ref.Digest == "" {
		ref.Digest = auditDemoDigest(ref.Repo + ":" + ref.Version + "#" + e.action)
	}
	e.digest = ref.Digest
	return ref, w.wrote(e)
}

// wroteDraft records a draft asked of another team, or withdrawn, through wrote: about the object it changes, by the
// draft's own id, so each ask reads once.
func (w *storyWorld) wroteDraft(d blockdraft.Draft, who, action string) error {
	if w == nil {
		return nil
	}
	return w.wrote(demoWrite{who: who, object: cmp.Or(d.Name, string(d.Kind)), version: d.Change.Version, digest: auditDemoDigest("draft " + d.ID + "#" + action), action: action, repo: "drafts/" + cmp.Or(d.Name, string(d.Kind))})
}

// acceptanceOf is the acceptance record an exception's plan declares, nil for any other plan.
func acceptanceOf(p block.Plan) *delivery.AcceptanceRecord {
	if p.Change.Edit == nil || p.Change.Edit.Vulnerability == nil {
		return nil
	}
	var r delivery.AcceptanceRecord
	if json.Unmarshal(p.Declarations, &r) != nil || r.Vulnerability == nil {
		return nil
	}
	return &r
}

// excepted is the revision an exception record excepts and its words: the revisions its plan covers (block.Plan.Covers,
// R16-09), the scope its review named, the first one the entry's version (R10-09: never the newest version the record is
// attached to).
func excepted(r *delivery.AcceptanceRecord, covers []string) (string, string) {
	v := r.Vulnerability
	on := cmp.Or(strings.Join(covers, ", "), r.Version)
	first, _, _ := strings.Cut(on, ", ")
	if v.Withdrawn {
		return first, "withdrew the exception for " + v.ID + " on " + on
	}
	until := v.Until
	if t, err := time.Parse(time.DateOnly, v.Until); err == nil {
		until = t.Format(time.DateOnly)
	}
	return first, "accepted " + v.ID + " on " + on + " until " + until
}

// request1 is the agent's proposal of payments-api 5.0.0 and the kernel's
// refusal of it: one refused entry about the proposed bundle, citing the
// code the kernel refused it with, the first code impact's one emitter
// gives, the code pacto ci and the PR comment give for the same change.
func (w *storyWorld) request1(ctx context.Context) error {
	_, err := w.plan(ctx, w.agentArgs("payments-api", "5.0.0"))
	r, ok := refusal.As(err)
	switch {
	case err == nil:
		return errors.New("the fleet no longer refuses payments-api 5.0.0")
	case !ok:
		return err
	}
	e := w.entry("payments-api", "5.0.0")
	w.fold.byRef[w.ref("payments-api", "5.0.0")] = e.bundle
	d := auditDemoDesc(storyAuditRegistry+"payments-api", "5.0.0", auditContract, "proposed", storyAgentActor, "payments-api", "", w.stamp(w.boot.Add(-time.Minute)))
	d.Digest = "sha256:" + e.hash // the proposed bundle itself, by the digest the impact provider resolves
	// A proposal is pushed unsigned: nobody vouches for it before it is published.
	if err := w.audit.append(storyAuditRegistry+"payments-api", "5.0.0", d, auditlog.VerdictUnsigned); err != nil {
		return err
	}
	_, err = w.record("payments-api", "5.0.0-refused", auditDecision, "refused", d.Digest, string(r.Code), w.stamp(w.boot.Add(-time.Minute)), auditlog.VerdictVerified)
	return err
}

// agentArgs are the arguments the agent passes pacto_block_plan to publish
// service at version from the bundle it wrote: a service change that starts
// from that revision, on behalf of the story's person.
func (w *storyWorld) agentArgs(service, version string) block.ChangeArgs {
	start, _ := json.Marshal(map[string]any{"revision": map[string]string{"digest": "sha256:" + w.entry(service, version).hash}}) // plain strings always marshal
	return block.ChangeArgs{Kind: string(block.KindService), Name: service, Registry: demoDeclareRegistry, Version: version, Start: start, OnBehalfOf: storyPerson}
}

// plan is the kernel's plan of args, as pacto_block_plan reads them.
func (w *storyWorld) plan(ctx context.Context, args block.ChangeArgs) (block.Plan, error) {
	c, err := args.Change()
	if err != nil {
		return block.Plan{}, err
	}
	p, err := w.kernel.PlanChange(ctx, c)
	w.planned = append(w.planned, p)
	return p, err
}

// agentPublish is the agent planning service at version, then publishing
// the plan with its approval, as pacto_block_publish does: the revision it
// added to the fleet.
func (w *storyWorld) agentPublish(ctx context.Context, service, version string) (fleet.RawRevision, error) {
	p, err := w.plan(ctx, w.agentArgs(service, version))
	if err != nil {
		return fleet.RawRevision{}, err
	}
	if _, err := w.kernel.Publish(ctx, p, block.Approval{Agent: true, OnBehalfOf: storyPerson}); err != nil {
		return fleet.RawRevision{}, err
	}
	return w.fold.story[len(w.fold.story)-1], nil
}

// request2 is the agent's publish of payments-api 4.3.0; the promoter then
// proposes it to dev. The fleet is partial (ledger-sync's traffic cannot be
// read), so the impact gate reads unknown and the promote waits for
// payments-ops to accept the unknown: Pacto never reads unknown as safe.
func (w *storyWorld) request2(ctx context.Context) error {
	rev, err := w.agentPublish(ctx, "payments-api", "4.3.0")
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
	delivery.Publish(&st.Status, rev.Digest)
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
	rev, err := w.agentPublish(ctx, "refunds-worker", "0.2.0")
	if err != nil {
		return err
	}
	to := locked(w.src, w.entry("refunds-worker", "0.2.0"), "refunds-worker")
	if _, err := w.record("refunds-worker", "0.2.0-requested", auditDecision, "requested", rev.Digest, "", w.stamp(writeNow()), auditlog.VerdictVerified); err != nil {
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
	d, now := w.delivery, w.stamp(writeNow())
	a := delivery.ApprovalSpec{Operation: o.Metadata.Name, OperationUID: o.Metadata.UID, IntentDigest: o.Spec.IntentDigest,
		Decision: delivery.Approve, By: storyAgentUser, AuthTime: stamp(now), Accepts: delivery.AcceptsFor(o.Status, delivery.Approve)}
	code, why := delivery.ApprovalRefusal(o.Spec, o.Status, o.Metadata.UID, a, now, story.Policy, 0, delivery.WorkloadAccess{Allowed: true})
	if code == "" {
		return errors.New("the promoter counted the agent's approval")
	}
	d.n++
	o.Status.Message = fmt.Sprintf("Approval %s-approval-%d by %s does not count: %s", o.Metadata.Name, d.n, storyAgentUser, why)
	_, err := w.record("refunds-worker", "0.2.0-refused", auditDecision, "refused", subject, string(code), now, auditlog.VerdictVerified)
	return err
}

// storyPlanner plans and publishes, for the block kernel, the service
// versions the agent wrote in the tab (a revision start pinning one of its
// bundles): the version rule against the highest published version below
// it (the rule pacto publish applies, pkg/diff's bump), then impact over the
// fleet, whose blocked answer refuses the plan with impact's one emitter.
type storyPlanner struct{ w *storyWorld }

// Plan is the plan of c, or the first rule it fails.
func (pl storyPlanner) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	w := pl.w
	if c.Start == nil || c.Start.Revision == nil {
		return block.Plan{}, block.NoStart(c)
	}
	e := w.inputs.byName[c.Name][c.Version]
	if e == nil || "sha256:"+e.hash != c.Start.Revision.Digest {
		return block.Plan{}, refusal.New(refusal.NotFound, "start.revision", "The revision "+c.Start.Revision.String()+" is no bundle the agent wrote in this tab")
	}
	decl, _ := fs.ReadFile(e.bundle.FS, "pacto.yaml") // every bundle holds its contract
	baseline := w.baseline(c.Name, c.Version)
	p := block.Plan{Name: c.Name, Declarations: decl, IntentDigest: digestOf(string(decl) + "\n" + baseline + "\n" + c.Start.Revision.Digest)}
	b := w.entry(c.Name, baseline)
	if b == nil {
		return p, nil
	}
	if cls := diff.Compare(ctx, b.bundle.Contract, e.bundle.Contract, b.bundle.FS, e.bundle.FS).Classification; diff.CheckBump(baseline, c.Version, diff.RequiredBump(cls, baseline)) != nil {
		return p, refusal.New(refusal.VersionBumpRequired, "service.version", fmt.Sprintf("the version rule refuses %s %s: %s since %s", c.Name, c.Version, cls, baseline))
	}
	refs := maps.Clone(w.fold.byRef)
	oldRef, newRef := w.ref(c.Name, baseline), w.ref(c.Name, c.Version)
	refs[newRef] = e.bundle
	res, err := demoImpactProvider(refs)(ctx, w.fold.cur.Load().SnapshotForSerialization(), oldRef, newRef, true)
	if err != nil {
		return p, err
	}
	if res.Gate == impact.GateBlocked {
		p.Refusals = res.Refusals("pacto impact " + oldRef + " " + newRef)
	}
	return p, nil
}

// Publish publishes p in the tab for the agent the approval names; the tab
// has no sign-in, so nobody publishes as a person.
func (pl storyPlanner) Publish(ctx context.Context, p block.Plan, a block.Approval) (block.Ref, error) {
	if !a.Agent {
		return block.Ref{}, refusal.New(refusal.PersonSigningUnavailable, "approval", demoNoSignIn+", so only an agent's draft is written here")
	}
	c := p.Change
	rev, err := pl.w.publish(ctx, c.Name, c.Version, storyAgentOf+a.OnBehalfOf)
	return block.Ref{Repo: path.Join(c.Registry, c.Name), Version: c.Version, Digest: rev.Digest}, err
}

// baseline is the highest version of service published below version, ""
// for none: the bundles and the versions the story published.
func (w *storyWorld) baseline(service, version string) string {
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
	return baseline
}

// publish is actor publishing service at version in the tab: a signature
// by the tab's key, the revision added to the fleet, and the published
// record and its signature in the Audit log.
func (w *storyWorld) publish(ctx context.Context, service, version, actor string) (fleet.RawRevision, error) {
	e := w.inputs.byName[service][version]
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
	now := w.stamp(writeNow())
	pub := auditDemoDesc(storyAuditRegistry+service, version, auditContract, "published", actor, service, "", now)
	pub.Digest = digest
	if err := w.audit.append(storyAuditRegistry+service, version, pub, verdict); err != nil {
		return rev, err
	}
	_, err := w.recordAs(actor, service, version+"-signed", auditSignature, "signed", digest, "", w.stamp(now), verdict)
	// the publish leaves its run record, as pacto publish writes it (Metrics count it from the next read)
	w.delivery.keepPublish(publishRun(service, w.baseline(service, version), version, digest, now))
	return rev, err
}

// raise admits spec on st as the promoter admits an operation: the actor's
// class, the principal an agent names (behalf), the plan delivery.PlanFor
// makes over in, then held, refused or carried out (admit). The caller holds
// the lock.
func (d *demoDelivery) raise(st *delivery.StageObject, spec delivery.OperationSpec, behalf string, in delivery.PlanInput) (*delivery.OperationObject, error) {
	if behalf != "" {
		spec.OnBehalfOf = &delivery.Principal{User: behalf}
	}
	class, _ := story.Policy.ClassifyBy(delivery.Identity{User: spec.Actor.User})
	if code, why := delivery.AdmitPrincipal(spec, class, story.Policy); code != "" {
		return nil, fmt.Errorf("%s: %s", code, why.String())
	}
	spec.IntentDigest = delivery.IntentDigest(spec, st.Spec)
	in.Spec, in.Stage, in.Status, in.Namespace, in.Class = spec, st.Spec, st.Status, st.Metadata.Namespace, class
	p := delivery.PlanFor(context.Background(), in)
	d.n++
	o := d.admit(st, spec, p, delivery.ObjectMeta{Namespace: st.Metadata.Namespace, UID: fmt.Sprintf("op-%d", d.n),
		Name: fmt.Sprintf("%s-%s-%d", spec.Stage, strings.TrimPrefix(spec.Type, "delivery.pacto.trianalab.io/"), d.n)}, d.clock())
	if p.Predicted == delivery.PredictRejected {
		return nil, fmt.Errorf("%s in %s was rejected: %s", spec.Type, st.Metadata.Namespace, strings.Join(p.Conflicts, "; "))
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
	// ready is what the provider reported since the tab loaded: the
	// resources a person's request created (provisioned)
	ready []fleet.RawProvisioning
	// reports are the provider's reports since the tab loaded, oldest first:
	// each says an environment's workloads of a service now run a revision
	// (delivered). The tab keeps no status of its own: pkg/facts
	// status.perEnv derives published, approved, delivered and observed from
	// the registry, the Stages and the targets these reports move.
	reports []providerReport
	// asked are the requests a person published, by service (ask); staged
	// says a service ships through Stages, so its requests turn Ready as the
	// promoter delivers them (readyIn); nil stages nothing
	asked  map[string][]block.Change
	staged func(service string) bool
	// replaying says boot.js is replaying the browser's writes into this engine (previewWait)
	replaying func() bool
	// excepted are the vulnerability exceptions a person published or
	// withdrew in the tab, oldest first (source_exception.go)
	excepted []tabException
	// batching holds every fold until batch ends, which folds once: the
	// story's boot publishes many revisions, and a grown fleet (?scale=) is
	// rebuilt whole by each fold (R13-12: the engine ran out of memory)
	batching, folded bool
}

// batch runs f with every fold it asks for held, then folds once if any was asked.
func (f *demoFolder) batch(run func() error) error {
	f.batching = true
	err := run()
	f.batching = false
	if err == nil && f.folded {
		f.folded = false
		err = f.fold()
	}
	return err
}

func (f *demoFolder) fold() error {
	if f.batching {
		f.folded = true
		return nil
	}
	s, refs, err := buildDemoFleetWith(f.src, f.partners, f.ready, f.running(), f.excepted, append(slices.Clone(f.story), f.claims...)...)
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

// providerReport is one provider event: env's workloads of service run ref.
type providerReport struct{ Env, Service, Ref string }

// delivered refolds with the provider's report that the Stage of service in
// env runs the revision ref names, which the promoter just moved it to.
func (f *demoFolder) delivered(env, service, ref string) error {
	f.reports = append(f.reports, providerReport{env, service, ref})
	f.readyIn(env, service, ref, writeNow().UTC())
	return f.fold()
}

// running is what each environment's workloads run, by
// "<environment>/<service>": as a target reports, the newest report wins.
func (f *demoFolder) running() map[string]string {
	out := map[string]string{}
	for _, r := range f.reports {
		out[r.Env+"/"+r.Service] = r.Ref
	}
	return out
}

// retire drops the revision of service at version the tab published (a
// person created it in the tab), reporting whether it held one; the caller
// refolds. A revision of the story's own fleet stays: the tab drops only
// what it published.
func (f *demoFolder) retire(service, version string) bool {
	n := len(f.story)
	gone := map[string]bool{}
	f.story = slices.DeleteFunc(f.story, func(r fleet.RawRevision) bool {
		c := r.Bundle.Contract
		if c.Service.Name != service || c.Service.Version != version {
			return false
		}
		gone[r.ResolvedRef] = true
		return true
	})
	if len(f.story) == n {
		return false
	}
	// a retired revision runs nowhere: the provider's reports of it go with it
	f.reports = slices.DeleteFunc(f.reports, func(r providerReport) bool { return gone[r.Ref] })
	return true
}

// publish refolds with one more published revision.
func (f *demoFolder) publish(r fleet.RawRevision) error {
	// a revision joins the service published at its repository (fleet Query.ServiceOfRepository), in that service's
	// domain: a story service's next version, or a preview of it, never becomes a second service of the same name
	if q := f.cur.Load(); q != nil && r.Domain == "" {
		repo, _, _ := strings.Cut(r.ResolvedRef, "@")
		if key, ok := q.ServiceOfRepository(repo); ok {
			r.Domain, _ = fleet.ParseServiceKey(key)
		}
	}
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
