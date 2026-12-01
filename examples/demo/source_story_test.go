package main

import (
	"maps"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/examples/story"
	"github.com/trianalab/pacto/v4/pkg/auditlog"
	"github.com/trianalab/pacto/v4/pkg/dashboard"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/impact"
	"github.com/trianalab/pacto/v4/pkg/ociindex"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// testStoryWorld is the story's world over the demo as main_wasm.go wires
// it, at k=0.
func testStoryWorld(t *testing.T) *storyWorld {
	t.Helper()
	src := bundlesFS(t)
	partners, err := NewEmbedSource(os.DirFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	inputs, err := NewEmbedSource(os.DirFS("story"))
	if err != nil {
		t.Fatal(err)
	}
	snap, byRef, err := buildDemoFleet(src, partners)
	if err != nil {
		t.Fatal(err)
	}
	var cur atomic.Pointer[fleet.Query]
	cur.Store(fleet.NewQuery(snap))
	d, err := newDemoDelivery(time.Now, nil)
	if err != nil {
		t.Fatal(err)
	}
	folder := &demoFolder{src: src, partners: partners, byRef: byRef, cur: &cur, refresh: func() {}}
	audit := newDemoAudit(time.Now(), auditServices(cur.Load()))
	return newStoryWorld(time.Now(), src, inputs, folder, audit, d)
}

// storyEvents are the Audit log events the story appended, oldest first.
func storyEvents(t *testing.T, w *storyWorld) []auditlog.Event {
	t.Helper()
	p, err := w.audit.reader.Read(auditlog.Filter{Repositories: []string{"payments-api", "refunds-worker"}, Limit: auditlog.MaxLimit}, nil)
	if err != nil {
		t.Fatal(err)
	}
	slices.Reverse(p.Events)
	return p.Events
}

// TestStoryRunIdempotent: running a request again, or a lower k, changes
// nothing; a higher k runs only what has not run.
func TestStoryRunIdempotent(t *testing.T) {
	w := testStoryWorld(t)
	for _, k := range []int{1, 1, 0} {
		if err := w.Run(k); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(storyEvents(t, w)); n != 2 || w.done != 1 {
		t.Fatalf("after k=1 twice: %d events, done %d", n, w.done)
	}
	if err := w.Run(3); err != nil {
		t.Fatal(err)
	}
	ops := len(w.delivery.ops)
	events := len(storyEvents(t, w))
	if err := w.Run(3); err != nil {
		t.Fatal(err)
	}
	if err := w.Run(9); err != nil {
		t.Fatal(err)
	}
	if len(w.delivery.ops) != ops || len(storyEvents(t, w)) != events || w.done != 3 {
		t.Fatalf("k=3 again moved the world: ops %d→%d events %d→%d done %d", ops, len(w.delivery.ops), events, len(storyEvents(t, w)), w.done)
	}
}

// storyImpact is the impact of payments-api 4.2.0 to version over the world's fleet.
func storyImpact(t *testing.T, w *storyWorld, version string) *impact.Result {
	t.Helper()
	res, err := demoImpactProvider(w.fold.byRef)(t.Context(), w.fold.cur.Load().SnapshotForSerialization(), w.ref("payments-api", "4.2.0"), w.ref("payments-api", version), true)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// incompatible are the consumers res says the change breaks, sorted, and
// every consumer's verdict.
func incompatible(res *impact.Result) ([]string, map[string]string) {
	verdict := map[string]string{}
	var out []string
	for _, c := range res.Consumers {
		verdict[c.Service] = c.CompatibilityVerdict
		if c.CompatibilityVerdict == impact.CompatibilityIncompatible {
			out = append(out, c.Service)
		}
	}
	slices.Sort(out)
	return out, verdict
}

// TestStoryRequest1BlocksTwoConsumers: the agent's 5.0.0 is blocked by
// checkout-api and support-portal, ledger-sync stays unknown, and Change
// analysis can compare the proposed ref like any revision.
func TestStoryRequest1BlocksTwoConsumers(t *testing.T) {
	w := testStoryWorld(t)
	if err := w.Run(1); err != nil {
		t.Fatal(err)
	}
	res := storyImpact(t, w, "5.0.0")
	blocking, verdict := incompatible(res)
	if res.Gate != impact.GateBlocked || !slices.Equal(blocking, []string{"checkout-api", "support-portal"}) || verdict["ledger-sync"] != impact.CompatibilityUnknown {
		t.Fatalf("gate %s blocking %v, verdicts %v", res.Gate, blocking, verdict)
	}
	if res.Completeness == fleet.CompletenessComplete {
		t.Error("a partial snapshot reads complete")
	}
	ev := storyEvents(t, w)
	if len(ev) != 2 || ev[0].Action != "proposed" || ev[0].Object != "payments-api" || !slices.Contains(ev[0].Tags, "5.0.0") {
		t.Fatalf("request 1 events %+v", ev)
	}
	if got := "oci://" + ev[0].Registry + "/" + ev[0].Repository + "@" + ev[0].Digest; got != w.ref("payments-api", "5.0.0") {
		t.Errorf("the proposal names %s, the impact provider knows %s", got, w.ref("payments-api", "5.0.0"))
	}
	if d := time.Since(ev[0].Time); d < 30*time.Second || d > 3*time.Minute {
		t.Errorf("the proposal is stamped %s ago, want about a minute", d)
	}
}

// TestStoryRequest1RefusedEntry: the proposal's one refused entry cites the
// code impact's emitter gives first, about the proposed bundle, after it.
func TestStoryRequest1RefusedEntry(t *testing.T) {
	w := testStoryWorld(t)
	if err := w.Run(1); err != nil {
		t.Fatal(err)
	}
	refusals := storyImpact(t, w, "5.0.0").Refusals("x")
	last, code := lastCode(t, w)
	ev := storyEvents(t, w)
	if len(refusals) == 0 || code != string(refusals[0].Code) || code != string(refusal.DependencyRangeBroken) {
		t.Fatalf("the refused entry cites %q, the emitter gives %+v", code, refusals)
	}
	if last.Action != "refused" || last.Object != "payments-api" || last.Subject != ev[0].Digest || !last.Time.After(ev[0].Time) {
		t.Fatalf("refused entry %+v after proposal %+v", last, ev[0])
	}
	if err := w.Run(1); err != nil || len(storyEvents(t, w)) != 2 {
		t.Fatalf("a repeated request 1 adds entries: %v", err)
	}
}

// TestStoryRequest2Publishes430Clear: 4.3.0 passes the version rule, joins
// the fleet signed and verified, breaks nobody and dev is asked to take it.
func TestStoryRequest2Publishes430Clear(t *testing.T) {
	w := testStoryWorld(t)
	if err := w.Run(2); err != nil {
		t.Fatal(err)
	}
	if !inFleet(w, "payments-api", "4.3.0") {
		t.Fatal("payments-api 4.3.0 is not in the refolded fleet")
	}
	res := storyImpact(t, w, "4.3.0")
	if broken, _ := incompatible(res); res.Gate == impact.GateBlocked || res.Classification == "BREAKING" || len(broken) > 0 {
		t.Fatalf("4.3.0: classification %s gate %s breaks %v", res.Classification, res.Gate, broken)
	}
	ev := storyEvents(t, w)[2:]
	if len(ev) != 2 || ev[0].Action != "published" || !slices.Contains(ev[0].Tags, "4.3.0") || ev[0].Verdict != auditlog.VerdictVerified ||
		ev[1].Action != "signed" || ev[1].Subject != ev[0].Digest || ev[1].Verdict != auditlog.VerdictVerified {
		t.Fatalf("request 2 events %+v", ev)
	}
	checkDevAsked(t, w, ev[0].Digest)
}

// checkDevAsked: the promoter proposes digest to dev, where the partial
// fleet makes the impact gate unknown, so payments-ops is asked to accept
// the unknown: never cleared as safe.
func checkDevAsked(t *testing.T, w *storyWorld, digest string) {
	t.Helper()
	ops, _ := w.delivery.Operations(t.Context(), "dev")
	i := slices.IndexFunc(ops, func(o delivery.OperationObject) bool {
		return o.Spec.Stage == "payments-api" && o.Spec.Params.To == digest
	})
	if i < 0 || ops[i].Status.Phase != delivery.PhaseHeld || ops[i].Status.Plan.Floor.Decision != delivery.AcceptUnknown {
		t.Fatalf("dev's promote of %s: %+v", digest, ops)
	}
}

// inFleet reports whether the world's fleet holds service at version.
func inFleet(w *storyWorld, service, version string) bool {
	return slices.ContainsFunc(slices.Collect(maps.Values(w.fold.cur.Load().SnapshotForSerialization().Revisions)), func(r *fleet.ContractRevision) bool {
		return r.Service == service && r.Version == version
	})
}

// storyProvisions are refunds-worker's provision operations by namespace.
func storyProvisions(t *testing.T, w *storyWorld) map[string]delivery.OperationObject {
	t.Helper()
	ops, _ := w.delivery.Operations(t.Context(), "")
	out := map[string]delivery.OperationObject{}
	for _, o := range ops {
		if o.Spec.Stage == "refunds-worker" && o.Spec.Type == delivery.TypeProvision {
			out[o.Metadata.Namespace] = o
		}
	}
	return out
}

// checkAppliedOnTheirOwn: the agent raised dev's provision for alice, and
// dev and staging concluded it with nobody asked.
func checkAppliedOnTheirOwn(t *testing.T, ops map[string]delivery.OperationObject) {
	t.Helper()
	for _, env := range []string{"dev", "staging"} {
		if o := ops[env]; o.Status.Phase != delivery.PhaseConcluded || o.Status.Outcome != delivery.Succeeded {
			t.Errorf("%s provision %s %s: %s", env, o.Status.Phase, o.Status.Outcome, o.Status.Reason)
		}
	}
	if dev := ops["dev"]; dev.Status.ActorClass != delivery.ClassAgent || dev.Spec.OnBehalfOf == nil || dev.Spec.OnBehalfOf.User != storyPerson {
		t.Errorf("dev provision raised by %s (%s) on behalf of %+v", dev.Spec.Actor.User, dev.Status.ActorClass, dev.Spec.OnBehalfOf)
	}
}

// lastCode is the newest story event and the refusal code its record cites.
func lastCode(t *testing.T, w *storyWorld) (auditlog.Event, string) {
	t.Helper()
	ev := storyEvents(t, w)
	last := ev[len(ev)-1]
	m, err := w.audit.reg.Manifest(t.Context(), last.Registry+"/"+last.Repository, last.Digest)
	if err != nil {
		t.Fatal(err)
	}
	return last, m.Annotations[ociindex.AnnCode]
}

// TestStoryRequest3AgentApproveRefused: refunds-worker 0.2.0 asks for a
// small database; dev and staging apply it on their own, production waits
// for a person and the agent's own approval does not count.
func TestStoryRequest3AgentApproveRefused(t *testing.T) {
	w := testStoryWorld(t)
	if err := w.Run(3); err != nil {
		t.Fatal(err)
	}
	ops := storyProvisions(t, w)
	checkAppliedOnTheirOwn(t, ops)
	prod := ops["production"]
	if prod.Status.Phase != delivery.PhaseHeld || !strings.Contains(prod.Status.Message, "agents cannot approve") || len(prod.Status.Plan.Provision.Changes) == 0 {
		t.Fatalf("production provision %s: %q", prod.Status.Phase, prod.Status.Message)
	}
	if last, code := lastCode(t, w); last.Action != "refused" || last.Object != "refunds-worker" || code != string(refusal.AgentsMayNotApprove) {
		t.Fatalf("the last event %+v cites %q, want the agent's refused approval citing %s", last, code, refusal.AgentsMayNotApprove)
	}
	// A person of payments-ops then approves it, and it concludes.
	d := w.delivery
	d.mu.Lock()
	defer d.mu.Unlock()
	o := d.op("production", prod.Metadata.Name)
	alice := delivery.Caller{Identity: delivery.Identity{User: storyPerson, Groups: []string{"team-payments-ops"}}, Class: delivery.ClassHuman, Policy: story.Policy}
	d.decide(o, alice, delivery.Approve, "", "recorder")
	if o.Status.Phase != delivery.PhaseConcluded || o.Status.Outcome != delivery.Succeeded {
		t.Errorf("approved production provision %s %s", o.Status.Phase, o.Status.Outcome)
	}
}

// TestDemoFolderKeepsClaimsAndPublishes: a claim and a story publish refold
// the fleet together; neither drops the other's revisions.
func TestDemoFolderKeepsClaimsAndPublishes(t *testing.T) {
	w := testStoryWorld(t)
	if err := w.Run(2); err != nil {
		t.Fatal(err)
	}
	if err := w.fold.claimed(nil); err != nil {
		t.Fatal(err)
	}
	if _, ok := w.fold.byRef[w.ref("payments-api", "4.3.0")]; !ok || len(w.fold.story) != 1 {
		t.Fatalf("a claim dropped the story's publish: %d story revisions", len(w.fold.story))
	}
	if !inFleet(w, "payments-api", "4.3.0") {
		t.Fatal("payments-api 4.3.0 left the fleet after a claim")
	}
}

// TestStoryAuditActorsAndActions: each request appends its records in order,
// the agent's under its own name on behalf of alice.
func TestStoryAuditActorsAndActions(t *testing.T) {
	w := testStoryWorld(t)
	if err := w.Run(3); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range storyEvents(t, w) {
		got = append(got, e.Object+" "+e.Action+" "+e.Actor)
	}
	agent := "agent:refunds-agent on behalf of alice@acme.io"
	want := []string{
		"payments-api proposed " + agent,
		"payments-api refused " + agent,
		"payments-api published " + agent,
		"payments-api signed " + agent,
		"refunds-worker published " + agent,
		"refunds-worker signed " + agent,
		"refunds-worker requested " + agent,
		"refunds-worker refused " + agent,
	}
	if !slices.Equal(got, want) {
		t.Fatalf("events\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if storyAgentActor != agent {
		t.Errorf("actor %q", storyAgentActor)
	}
}

// TestStoryFactsFromEngine: the codes come from the engine, never a literal
// in the demo's code (Review focus 1).
func TestStoryFactsFromEngine(t *testing.T) {
	for _, f := range []string{"source_story.go", "source_audit.go", "main_wasm.go"} {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, code := range []refusal.Code{refusal.AgentsMayNotApprove, "DependencyRangeBroken"} {
			if strings.Contains(string(raw), `"`+string(code)+`"`) {
				t.Errorf("%s spells %s as a literal", f, code)
			}
		}
	}
}

// TestStoryStart: a boot runs the whole story unless the page names how far.
func TestStoryStart(t *testing.T) {
	for param, want := range map[string]int{"": 3, "1": 1, "0": 0, "3": 3, "4": 3, "-1": 3, "x": 3} {
		if got := storyStart(param); got != want {
			t.Errorf("storyStart(%q) = %d, want %d", param, got, want)
		}
	}
}

// TestStoryVisitorApprovesProduction: in story mode the visitor is alice of
// payments-ops; her approval through the dashboard concludes the production
// provision and leaves one approved record by her in the Audit log.
func TestStoryVisitorApprovesProduction(t *testing.T) {
	w := testStoryWorld(t)
	if err := w.Run(3); err != nil {
		t.Fatal(err)
	}
	var opts dashboard.Options
	w.delivery.wire(&opts)
	h := demoHandler(opts)
	if err := w.delivery.SetPersona(storyAlice.Name, false); err != nil {
		t.Fatal(err)
	}
	prod := storyProvisions(t, w)["production"]
	if code := call(t, h, "POST", "/api/delivery/operations/production/"+prod.Metadata.Name+"/decision", `{"decision":"approve"}`, nil); code != 201 {
		t.Fatalf("alice's approval: %d", code)
	}
	if o := storyProvisions(t, w)["production"]; o.Status.Phase != delivery.PhaseConcluded || o.Status.Outcome != delivery.Succeeded {
		t.Errorf("approved production provision %s %s", o.Status.Phase, o.Status.Outcome)
	}
	ev := storyEvents(t, w)
	if last := ev[len(ev)-1]; last.Action != "approved" || last.Actor != storyPerson || last.Object != "refunds-worker" {
		t.Fatalf("the last event %+v, want alice's approval", last)
	}
	// Any other decision leaves no record.
	o := &delivery.OperationObject{Spec: delivery.OperationSpec{Stage: "payments-api", Type: delivery.TypePromote}}
	if err := w.decided(o, storyPerson, delivery.Approve); err != nil || len(storyEvents(t, w)) != len(ev) {
		t.Fatalf("a decision outside the story recorded: %v", err)
	}
}
