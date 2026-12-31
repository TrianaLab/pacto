package main

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/internal/mcp"
	"github.com/trianalab/pacto/v5/pkg/auditlog"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/impact"
	"github.com/trianalab/pacto/v5/pkg/ociindex"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// testStoryWorld is the story's world over the demo as main_wasm.go wires
// it, at k=0.
func testStoryWorld(t *testing.T) *storyWorld {
	t.Helper()
	src := bundlesFS(t)
	partners, err := NewEmbedSource(treeFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	inputs, err := NewEmbedSource(treeFS("story"))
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
	audit := newOwnedDemoAudit(time.Now(), func(o string) string { return auditOwners(cur.Load())[o] }, auditServices(cur.Load()), nil) // as boot seeds it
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
		t.Fatalf("request 1 event %+v", ev)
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
	prod := ops[story.Prod]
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
	o := d.op(story.Prod, prod.Metadata.Name)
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
	agent := storyAgentActor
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
	for _, f := range []string{"source_story.go", "source_audit.go", "main_wasm.go", "boot.go"} {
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

// TestStoryStart: a boot runs the agent's requests unless the page names how far.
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
	prod := storyProvisions(t, w)[story.Prod]
	if code := call(t, h, "POST", "/api/delivery/operations/"+story.Prod+"/"+prod.Metadata.Name+"/decision", `{"decision":"approve"}`, nil); code != 201 {
		t.Fatalf("alice's approval: %d", code)
	}
	if o := storyProvisions(t, w)[story.Prod]; o.Status.Phase != delivery.PhaseConcluded || o.Status.Outcome != delivery.Succeeded {
		t.Errorf("approved production provision %s %s", o.Status.Phase, o.Status.Outcome)
	}
	ev := storyEvents(t, w)
	if last := ev[len(ev)-1]; last.Action != "approved" || last.Actor != storyPerson || last.Object != "refunds-worker" {
		t.Fatalf("the last event %+v, want alice's approval", last)
	}
}

// TestStoryDecisionRecords: a promotion's decision names the service and the
// environment in the Audit log; any other decision leaves no record.
func TestStoryDecisionRecords(t *testing.T) {
	w := testStoryWorld(t)
	if err := w.Run(3); err != nil {
		t.Fatal(err)
	}
	o := &delivery.OperationObject{Metadata: delivery.ObjectMeta{Namespace: "prod", Name: "payments-api-promote-1"}, Spec: delivery.OperationSpec{Stage: "payments-api", Type: delivery.TypePromote}}
	if err := w.decided(o, storyPerson, delivery.Reject); err != nil {
		t.Fatal(err)
	}
	pr, err := w.audit.reader.Read(auditlog.Filter{Objects: []string{"payments-api"}, Environments: []string{"prod"}, Limit: auditlog.MaxLimit}, nil)
	if err != nil || len(pr.Events) == 0 {
		t.Fatalf("no decision about payments-api in prod: %v", err)
	}
	if e := pr.Events[0]; e.Action != "rejected" || e.Actor != storyPerson || e.Kind != auditDecision {
		t.Fatalf("the newest event %+v, want alice's rejection", e)
	}
	// Any other decision leaves no record.
	ev := storyEvents(t, w)
	o = &delivery.OperationObject{Spec: delivery.OperationSpec{Stage: "payments-api", Type: delivery.TypeRestart}}
	if err := w.decided(o, storyPerson, delivery.Approve); err != nil || len(storyEvents(t, w)) != len(ev) {
		t.Fatalf("a decision outside the story recorded: %v", err)
	}
}

// storyTools are the agent's tools in-process over w, as an installed Pacto
// serves them: pacto_block_plan and pacto_block_publish over w's kernel, and
// pacto_impact over w's fleet, the agent's bundles resolvable by ref as the
// registry holds them once pushed.
func storyTools(t *testing.T, w *storyWorld) *mcpsdk.ClientSession {
	t.Helper()
	refs := maps.Clone(w.fold.byRef)
	for _, s := range []string{"payments-api@5.0.0", "payments-api@4.3.0", "refunds-worker@0.2.0"} {
		service, version, _ := strings.Cut(s, "@")
		refs[w.ref(service, version)] = w.entry(service, version).bundle
	}
	server, err := mcp.New("test", mcp.Authoring{}, mcp.Modes{Transport: "stdio", Blocks: &mcp.BlockMode{Kernel: w.kernel, Writes: true},
		Fleet: &mcp.FleetMode{Src: func(context.Context) (*fleet.Query, error) { return w.fold.cur.Load(), nil }, Opts: mcp.FleetOptions{
			Impact: func(ctx context.Context, snap *fleet.FleetSnapshot, req mcp.ImpactRequest) (*impact.Result, error) {
				return demoImpactProvider(refs)(ctx, snap, req.OldRef, req.NewRef, req.IncludeObserved)
			}}}})
	if err != nil {
		t.Fatal(err)
	}
	t1, t2 := mcpsdk.NewInMemoryTransports()
	if _, err := server.Connect(t.Context(), t1, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "agent", Version: "1"}, nil).Connect(t.Context(), t2, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// callTool calls tool with args and decodes its structured answer into out.
func callTool(t *testing.T, s *mcpsdk.ClientSession, tool string, args, out any) {
	t.Helper()
	res, err := s.CallTool(t.Context(), &mcpsdk.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(res.StructuredContent)
	if err := json.Unmarshal(raw, out); err != nil {
		t.Fatalf("%s answered %s: %v", tool, raw, err)
	}
}

// TestStoryParityWithTools: each change the agent asks for in the story has
// the code and the intent digest the agent's own tools answer for the same
// input, asked of a fresh world at the same point of the story:
// pacto_block_plan over the kernel, pacto_impact over the fleet for the
// refused proposal, and pacto_block_publish writes the record the story's
// publish writes, by the same agent on behalf of the same person.
func TestStoryParityWithTools(t *testing.T) {
	story := testStoryWorld(t)
	if err := story.Run(3); err != nil {
		t.Fatal(err)
	}
	changes := []struct{ service, version string }{{"payments-api", "5.0.0"}, {"payments-api", "4.3.0"}, {"refunds-worker", "0.2.0"}}
	if len(story.planned) != len(changes) {
		t.Fatalf("the story planned %d changes, want %d", len(story.planned), len(changes))
	}
	for i, c := range changes {
		tools := testStoryWorld(t)
		if err := tools.Run(i); err != nil {
			t.Fatal(err)
		}
		session := storyTools(t, tools)
		var plan struct {
			IntentDigest string           `json:"intentDigest"`
			Refusal      *refusal.Refusal `json:"refusal"`
		}
		callTool(t, session, "pacto_block_plan", toolArgs(t, tools.agentArgs(c.service, c.version)), &plan)
		want, code := story.planned[i], refusal.Code("")
		if len(want.Refusals) > 0 {
			code = want.Refusals[0].Code
		}
		// A refused plan carries no intent digest (cold test r13 B2); any other carries the story's.
		if (plan.IntentDigest == "") != (code != "") || plan.IntentDigest != want.IntentDigest || (plan.Refusal == nil) != (code == "") || plan.Refusal != nil && plan.Refusal.Code != code {
			t.Errorf("%s %s: the tool plans %s refused %+v, the story %s refused %s", c.service, c.version, plan.IntentDigest, plan.Refusal, want.IntentDigest, code)
		}
		if code != "" {
			checkImpactParity(t, session, story, c.service, c.version, code)
			continue
		}
		checkPublishParity(t, session, story, tools, c.service, c.version, plan.IntentDigest)
	}
}

// checkPublishParity: pacto_block_publish of the plan under intent writes
// service at version into tools' fleet, and its published record is the
// story's: the same agent on behalf of the same person, digest and verdict.
func checkPublishParity(t *testing.T, s *mcpsdk.ClientSession, story, tools *storyWorld, service, version, intent string) {
	t.Helper()
	var wrote struct {
		Written bool   `json:"written"`
		Ref     string `json:"ref"`
	}
	callTool(t, s, "pacto_block_publish", map[string]string{"intent_digest": intent, "on_behalf_of": storyPerson}, &wrote)
	if !wrote.Written || !strings.HasSuffix(wrote.Ref, "@sha256:"+tools.entry(service, version).hash) || !inFleet(tools, service, version) {
		t.Fatalf("%s %s: the tool wrote %+v", service, version, wrote)
	}
	if got, want := published(t, tools, service, version), published(t, story, service, version); got.Actor != want.Actor || got.Digest != want.Digest || got.Verdict != want.Verdict {
		t.Errorf("%s %s: the tool's record %+v, the story's %+v", service, version, got, want)
	}
}

// checkImpactParity: pacto_impact over the same fleet blocks the change,
// and the consumers it reads as incompatible are exactly the ones the
// kernel's refusals of the story's plan cite with code, as the story's
// refused entry does.
func checkImpactParity(t *testing.T, s *mcpsdk.ClientSession, story *storyWorld, service, version string, code refusal.Code) {
	t.Helper()
	var res struct {
		Gate      string `json:"gate"`
		Consumers []struct {
			Service string `json:"service"`
			Verdict string `json:"compatibilityVerdict"`
		} `json:"consumers"`
	}
	callTool(t, s, "pacto_impact", map[string]any{"old_ref": story.ref(service, "4.2.0"), "new_ref": story.ref(service, version), "include_observed": true}, &res)
	var tool, cited []string
	for _, c := range res.Consumers {
		if c.Verdict == impact.CompatibilityIncompatible {
			tool = append(tool, c.Service)
		}
	}
	for _, r := range story.planned[0].Refusals {
		if r.Code == code {
			cited = append(cited, r.Subject)
		}
	}
	slices.Sort(tool)
	slices.Sort(cited)
	if res.Gate != impact.GateBlocked || len(tool) == 0 || !slices.Equal(tool, cited) {
		t.Errorf("pacto_impact %s %s: gate %s breaks %v, the story's refusals cite %v", service, version, res.Gate, tool, cited)
	}
	if _, entry := lastCodeOf(t, story, "5.0.0-refused"); entry != string(code) {
		t.Errorf("the story's refused entry cites %q, the kernel refused with %s", entry, code)
	}
}

// toolArgs are args as an agent sends them: the fields it sets, none empty.
func toolArgs(t *testing.T, args block.ChangeArgs) map[string]any {
	t.Helper()
	raw, _ := json.Marshal(args)
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	for k, v := range out {
		if v == nil || v == "" {
			delete(out, k)
		}
	}
	return out
}

// published is w's published record of service at version.
func published(t *testing.T, w *storyWorld, service, version string) auditlog.Event {
	t.Helper()
	for _, e := range storyEvents(t, w) {
		if e.Action == "published" && e.Object == service && slices.Contains(e.Tags, version) {
			return e
		}
	}
	t.Fatalf("no published record of %s %s", service, version)
	return auditlog.Event{}
}

// lastCodeOf is w's record tagged tag and the refusal code it cites.
func lastCodeOf(t *testing.T, w *storyWorld, tag string) (auditlog.Event, string) {
	t.Helper()
	for _, e := range storyEvents(t, w) {
		if slices.Contains(e.Tags, tag) {
			m, err := w.audit.reg.Manifest(t.Context(), e.Registry+"/"+e.Repository, e.Digest)
			if err != nil {
				t.Fatal(err)
			}
			return e, m.Annotations[ociindex.AnnCode]
		}
	}
	t.Fatalf("no record tagged %s", tag)
	return auditlog.Event{}, ""
}

// TestStoryWorldRecordsRestoresAndBackups: the Audit log records who asked
// for a restore or a backup and who approved or rejected it, one record each,
// two restores apart; any other operation's request records nothing.
func TestStoryWorldRecordsRestoresAndBackups(t *testing.T) {
	w := testStoryWorld(t)
	restore := func(n string) *delivery.OperationObject {
		return &delivery.OperationObject{Metadata: delivery.ObjectMeta{Namespace: "subscriptions", Name: n}, Spec: delivery.OperationSpec{Stage: "subscriptions", Type: delivery.TypeRestore}}
	}
	backup := &delivery.OperationObject{Metadata: delivery.ObjectMeta{Namespace: "subscriptions", Name: "subscriptions-backup-3"}, Spec: delivery.OperationSpec{Stage: "subscriptions", Type: delivery.TypeBackup}}
	for _, step := range []func() error{
		func() error { return w.delivery.proposed(restore("subscriptions-restore-1"), story.Alice.User) },
		func() error { return w.decided(restore("subscriptions-restore-1"), story.Lena.User, delivery.Approve) },
		func() error { return w.delivery.proposed(restore("subscriptions-restore-2"), story.Alice.User) },
		func() error { return w.decided(restore("subscriptions-restore-2"), story.Lena.User, delivery.Reject) },
		func() error { return w.delivery.proposed(backup, story.Alice.User) },
		func() error {
			return w.delivery.proposed(&delivery.OperationObject{Spec: delivery.OperationSpec{Stage: "subscriptions", Type: delivery.TypeRestart}}, story.Alice.User)
		},
	} {
		if err := step(); err != nil {
			t.Fatal(err)
		}
	}
	p, err := w.audit.reader.Read(auditlog.Filter{Objects: []string{"subscriptions"}, Environments: []string{"subscriptions"}, Limit: auditlog.MaxLimit}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range p.Events {
		got = append(got, e.Actor+" "+e.Action)
	}
	want := []string{story.Alice.User + " asked for a backup of", story.Lena.User + " rejected a restore of", story.Alice.User + " asked for a restore of",
		story.Lena.User + " approved a restore of", story.Alice.User + " asked for a restore of"}
	if !slices.Equal(got, want) {
		t.Fatalf("events newest first %q, want %q", got, want)
	}
}
