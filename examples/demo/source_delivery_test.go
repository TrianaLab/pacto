package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// demoServer is the dashboard the wasm binary serves, over the story.
func demoServer(t *testing.T) (*demoDelivery, http.Handler) {
	t.Helper()
	return demoServerWith(t, nil)
}

// demoServerWith is demoServer with more options set by with.
func demoServerWith(t *testing.T, with func(*dashboard.Options)) (*demoDelivery, http.Handler) {
	t.Helper()
	d, err := newDemoDelivery(writeNow, nil)
	if err != nil {
		t.Fatal(err)
	}
	var opts dashboard.Options
	d.wire(&opts)
	if with != nil {
		with(&opts)
	}
	d.emitting = true // the tab's own operations and publishes leave run records Metrics read (emitRun, keepPublish)
	if opts.Stats != nil {
		opts.Stats = d.withRuns(opts.Stats)
	}
	return d, demoHandler(opts)
}

func call(t *testing.T, h http.Handler, method, path, body string, out any) int {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if out != nil && rec.Code < 300 {
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			t.Fatalf("%s %s: %v: %s", method, path, err, rec.Body)
		}
	}
	if rec.Code >= 300 {
		t.Logf("%s %s -> %d %s", method, path, rec.Code, rec.Body)
	}
	return rec.Code
}

func digest(svc, v string) string { return story.ArtifactDigest(svc, v) }

// withAccepts is body, a decision on the operation decideURL posts to, with the unknowns the operation serves (its accepts)
// when the decision accepts any: what the confirm step sends, so a test decides as a person in the tab does.
func withAccepts(t *testing.T, h http.Handler, decideURL, body string) string {
	t.Helper()
	var b map[string]any
	if err := json.Unmarshal([]byte(body), &b); err != nil {
		t.Fatal(err)
	}
	var op struct {
		Accepts []delivery.UnknownCheck `json:"accepts"`
	}
	call(t, h, "GET", strings.TrimSuffix(decideURL, "/decision"), "", &op)
	if b["decision"] != string(delivery.Reject) && len(op.Accepts) > 0 {
		b["accepts"] = op.Accepts
	}
	out, _ := json.Marshal(b)
	return string(out)
}

type held struct {
	Held []dashboard.InboxItem `json:"held"`
}

func inbox(t *testing.T, h http.Handler) []dashboard.InboxItem {
	t.Helper()
	var out held
	if code := call(t, h, "GET", "/api/delivery/inbox", "", &out); code != 200 {
		t.Fatalf("inbox %d", code)
	}
	return out.Held
}

// TestDeliveryStory plays the guided path through the dashboard's own
// handlers: the replayed history, the held breaking change, the consumer that
// moves first, who may decide, the approval, the rollback and the records.
func TestDeliveryStory(t *testing.T) {
	d, h := demoServer(t)
	storyReplayed(t, d)
	op, decide := storyHeld(t, d, h)
	storyApproved(t, d, h, decide)
	storyUnknown(t, d, h, op, decide)
	storyRolledBack(t, d, h, op)
}

// TestRejectedUnknownRollsBack: rejecting a version held Unknown after it
// shipped fails it and rolls it back, as the decision panel says.
func TestRejectedUnknownRollsBack(t *testing.T) {
	d, h := demoServer(t)
	op, decide := storyHeld(t, d, h)
	storyApproved(t, d, h, decide)
	if code := call(t, h, "POST", decide, `{"decision":"reject","note":"too few spans to trust it"}`, nil); code != 201 {
		t.Fatalf("reject: %d", code)
	}
	got, _ := d.Get(t.Context(), story.Prod, op.Metadata.Name)
	prod, _ := d.Stage(t.Context(), story.Prod, "payments")
	if got.Status.Outcome != delivery.Failed || prod.Status.Pointer != digest("payments", "2.3.0") {
		t.Fatalf("rejected unknown: %+v, pointer %s", got.Status, prod.Status.Pointer)
	}
}

// The reads hand out views made once per change; a step the promoter takes
// later, outside any request, drops them too.
func TestViewsFollowALaterStep(t *testing.T) {
	var queued []func()
	d, err := newDemoDelivery(time.Now, func(f func()) { queued = append(queued, f) })
	if err != nil {
		t.Fatal(err)
	}
	pointer := func() string {
		stages, _ := d.Stages(t.Context(), story.Prod)
		for _, s := range stages {
			if s.Metadata.Name == "checkout" {
				return s.Status.Pointer
			}
		}
		return ""
	}
	before := pointer()
	if _, _, err := d.Propose(t.Context(), delivery.Request{Namespace: story.Prod, Stage: "checkout", To: digest("checkout", "1.9.0"), OnBehalfOf: story.Dana.User}); err != nil {
		t.Fatal(err)
	}
	if pointer() != before || len(queued) != 1 {
		t.Fatalf("moved before the step: %s, %d steps", pointer(), len(queued))
	}
	queued[0]()
	if got := pointer(); got != digest("checkout", "1.9.0") {
		t.Fatalf("the step moved checkout to %s, the read still says %s", digest("checkout", "1.9.0"), got)
	}
}

// storyUnknown is B8: too little telemetry leaves 3.0.0 Unknown after it
// shipped, so it waits for carol to accept the unknown.
func storyUnknown(t *testing.T, d *demoDelivery, h http.Handler, op delivery.OperationObject, decide string) {
	t.Helper()
	got, _ := d.Get(t.Context(), story.Prod, op.Metadata.Name)
	if got.Status.Phase != delivery.PhaseHeld || !got.Status.Applied || got.Status.Reason != "VerifyUnknown" ||
		!strings.Contains(got.Status.Question, "Accept the unknown") {
		t.Fatalf("B8 hold: %+v", got.Status)
	}
	if code := call(t, h, "POST", decide, withAccepts(t, h, decide, `{"decision":"accept-unknown","note":"spans were thin at night"}`), nil); code != 201 {
		t.Fatalf("accept-unknown: %d", code)
	}
	got, _ = d.Get(t.Context(), story.Prod, op.Metadata.Name)
	if got.Status.Outcome != delivery.Succeeded || got.Status.Verification != delivery.AcceptedUnknown {
		t.Fatalf("B8 accepted: %+v", got.Status)
	}
}

// storyReplayed checks the history replayed at load and what Environments offers.
func storyReplayed(t *testing.T, d *demoDelivery) {
	t.Helper()
	// The replay: B2 rolled payments prod back to 2.3.0 and 2.4.0 failed
	// there; B3's 2.4.2 failed in test; 3.0.0 runs in test.
	prod, _ := d.Stage(t.Context(), story.Prod, "payments")
	if prod.Status.Pointer != digest("payments", "2.3.0") || !slices.Contains(prod.Status.FailedDigests, digest("payments", "2.4.0")) {
		t.Fatalf("payments prod after B2: %+v", prod.Status)
	}
	test, _ := d.Stage(t.Context(), story.Test, "payments")
	if test.Status.Pointer != digest("payments", "3.0.0") || !slices.Contains(test.Status.FailedDigests, digest("payments", "2.4.2")) {
		t.Fatalf("payments test after B4: %+v", test.Status)
	}

	// What Environments offers to promote: 3.0.0 to payments prod, 1.9.0 to
	// checkout prod and fraud's first version to prod.
	stages, _ := d.Stages(t.Context(), story.Prod)
	cands := map[string]string{}
	for _, s := range stages {
		cands[s.Metadata.Name] = versionOf(s.Metadata.Name, s.Status.Candidate)
	}
	// audit-log and notification-worker travel paths of their own (SPEC 21) and offer nothing yet; the refunds story's
	// payments-api and refunds-worker reach prod last and run no version yet.
	if want := map[string]string{"payments": "3.0.0", "checkout": "1.9.0", "fraud": "1.0.0", "orders": "1.4.1", "pay-agent": "", "audit-log": "", "notification-worker": "", rampService: "", budgetService: "", stackGateway: "", "payments-api": "", "refunds-worker": ""}; !maps.Equal(cands, want) {
		t.Fatalf("prod candidates %v, want %v", cands, want)
	}

}

// storyHeld is B5: pay-agent proposes 3.0.0 for prod; it is held for
// checkout and orders, and checkout 1.9.0 can move first.
func storyHeld(t *testing.T, d *demoDelivery, h http.Handler) (delivery.OperationObject, string) {
	t.Helper()
	body := `{"namespace":"prod","stage":"payments","onBehalfOf":"dana@example.com","to":"` + digest("payments", "3.0.0") + `"}`
	var proposed struct {
		Operation delivery.OperationObject `json:"operation"`
	}
	if code := call(t, h, "POST", "/api/delivery/operations", body, &proposed); code != 201 {
		t.Fatalf("propose %d", code)
	}
	op := proposed.Operation
	if op.Status.Phase != delivery.PhaseHeld || !slices.Equal(op.Status.Plan.Floor.Owners, []string{"checkout", "orders"}) {
		t.Fatalf("B5: %+v", op.Status)
	}
	if o := op.Status.Plan.Order; o == nil || !slices.ContainsFunc(o.MoveFirst, func(m delivery.MoveFirst) bool {
		return m.Candidate != nil && m.Candidate.Version == "1.9.0"
	}) {
		t.Fatalf("B5 order: %+v", op.Status.Plan.Order)
	}
	decide := "/api/delivery/operations/prod/" + op.Metadata.Name + "/decision"
	if code := call(t, h, "POST", decide, `{"decision":"approve"}`, nil); code != 403 {
		t.Fatalf("pay-agent decided: %d", code)
	}
	return op, decide
}

// storyApproved is B6 and B7: checkout moves first, then only orders is asked.
func storyApproved(t *testing.T, d *demoDelivery, h http.Handler, decide string) {
	t.Helper()
	var proposed struct {
		Operation delivery.OperationObject `json:"operation"`
	}

	// B6: checkout 1.9.0 ships with nobody, and the held change now asks
	// only orders.
	body := `{"namespace":"prod","stage":"checkout","onBehalfOf":"dana@example.com","to":"` + digest("checkout", "1.9.0") + `"}`
	if code := call(t, h, "POST", "/api/delivery/operations", body, &proposed); code != 201 || proposed.Operation.Status.Phase != delivery.PhaseConcluded {
		t.Fatalf("B6 checkout: %d %+v", code, proposed.Operation.Status)
	}
	if items := inbox(t, h); len(items) != 0 {
		t.Fatalf("an agent's inbox holds what only people answer: %+v", items)
	}
	_ = d.SetPersona("carol", false)
	// audit-log's new signer waits for any person who may update it, carol too.
	// the simulated waves and error budget holds (source_delivery_waves.go) take no part in the story
	items := slices.DeleteFunc(inbox(t, h), func(it dashboard.InboxItem) bool {
		return it.Type == delivery.TypeTrust || it.Service == budgetService || it.Service == wavesService
	})
	if len(items) != 1 || !slices.Equal(items[0].Owners, []string{"orders"}) || !strings.Contains(items[0].Question, "Asked of: orders") {
		t.Fatalf("B6 inbox: %+v", items)
	}

	// B7: alice is not on the asked team; carol is, and her sign-in of half
	// an hour ago decides: the simulated Stages ask for no recent sign-in.
	if err := d.SetPersona("alice", true); err != nil {
		t.Fatal(err)
	}
	if code := call(t, h, "POST", decide, `{"decision":"approve"}`, nil); code != 403 {
		t.Fatalf("alice decided: %d", code)
	}
	_ = d.SetPersona("carol", false)
	if code := call(t, h, "POST", decide, withAccepts(t, h, decide, `{"decision":"approve"}`), nil); code != 201 {
		t.Fatalf("carol: %d", code)
	}
	prod, _ := d.Stage(t.Context(), story.Prod, "payments")
	if prod.Status.Pointer != digest("payments", "3.0.0") {
		t.Fatalf("3.0.0 did not ship: %+v", prod.Status)
	}

}

// storyRolledBack is B9 and the records: carol rolls op back, and history,
// blame, undo and the refused publish read as the story says.
func storyRolledBack(t *testing.T, d *demoDelivery, h http.Handler, op delivery.OperationObject) {
	t.Helper()
	var proposed struct {
		Operation delivery.OperationObject `json:"operation"`
	}
	// B9: carol rolls it back; automation holds off.
	body := `{"namespace":"prod","stage":"payments","type":"delivery.pacto.trianalab.io/rollback","undoes":"` + op.Metadata.Name + `"}`
	if code := call(t, h, "POST", "/api/delivery/operations", body, &proposed); code != 201 {
		t.Fatalf("rollback %d", code)
	}
	prod, _ := d.Stage(t.Context(), story.Prod, "payments")
	if prod.Status.Pointer != digest("payments", "2.3.0") || !prod.Status.AutoHold {
		t.Fatalf("B9: %+v", prod.Status)
	}

	storyRecords(t, d, op, proposed.Operation.Metadata.Name)
}

// storyRecords: prod reads verified and complete; blame names carol's
// approval of op, the change that brought 3.0.0, and undo plans a rollback of
// rollback.
func storyRecords(t *testing.T, d *demoDelivery, op delivery.OperationObject, rollback string) {
	t.Helper()
	ph, _ := d.History(t.Context(), story.Prod, "payments", nil)
	if ph.Source != delivery.SourceRecords || !ph.Verified || ph.Completeness != "complete" {
		t.Fatalf("prod history: %+v", ph)
	}
	b, _ := d.Blame(t.Context(), story.Prod, "payments", digest("payments", "3.0.0"))
	if b.Change == nil || b.Change.Operation != op.Metadata.Name || len(b.Approvals) != 2 || b.Approvals[0].By != story.Carol.User || b.Approvals[1].Decision != delivery.AcceptUnknown {
		t.Fatalf("blame: %+v", b)
	}
	u, _ := d.Undo(t.Context(), story.Prod, rollback, "")
	if u.Kind != "rollback" || u.Plan == nil || len(u.Plan.Next) == 0 { // the undo's plan says what proposing it leads to
		t.Fatalf("undo: %+v", u)
	}

	storyProblems(t, d)
}

// storyProblems: the deliberate problems (a gap and an untrusted record in
// payments test, fraud read from status only) and the refused publish (B4).
func storyProblems(t *testing.T, d *demoDelivery) {
	t.Helper()
	th, _ := d.History(t.Context(), story.Test, "payments", nil)
	if th.Completeness != "partial" || len(th.Problems) == 0 || len(th.Unreadable) != 1 {
		t.Fatalf("test history: %+v", th)
	}
	fh, _ := d.History(t.Context(), story.Test, "fraud", nil)
	if fh.Source != delivery.SourceStatus || len(fh.Entries) != 0 { // it observes: GitOps moved it, not an operation
		t.Fatalf("fraud history: %+v", fh)
	}

	// The refused publish (B4).
	r, _ := d.PublishRefusals(t.Context(), "")
	if len(r.Refusals) != 3 || r.Refusals[0].RequiredBump != "major" || r.Refusals[0].Verified {
		t.Fatalf("refusals: %+v", r)
	}
}

// The world at load shows the autonomy ladder from examples/story, one test
// per beat.

// TestReplayFraudEarnsAdvise: fraud observes and Pacto noted it would have
// shipped 1.0.0, which earns the proposal of advise, decided by team risk.
func TestReplayFraudEarnsAdvise(t *testing.T) {
	d, h := demoServer(t)
	fraud, _ := d.Stage(t.Context(), story.Test, "fraud")
	sh := fraud.Status.Shadow
	if fraud.Status.Level != delivery.LevelObserve || fraud.Status.Pointer != "" || len(sh) != 1 || sh[0].Predicted != delivery.PredictProceeds ||
		sh[0].Verification != delivery.Verified || fraud.Status.Proposal == nil || fraud.Status.Proposal.Level != delivery.LevelAdvise {
		t.Fatalf("fraud observes: %+v", fraud.Status)
	}
	body := `{"namespace":"test","stage":"fraud","type":"` + delivery.TypeAutonomy + `","from":"observe","to":"advise"}`
	var p delivery.Plan
	if code := call(t, h, "POST", "/api/delivery/plan", body, &p); code != 200 || p.Predicted != delivery.PredictHeld || !slices.Equal(p.Floor.Owners, []string{"risk"}) {
		t.Fatalf("the raise of fraud: %d %+v", code, p)
	}
}

// TestReplayPaymentsStepsDown: payments in prod stepped down after B2's failure.
func TestReplayPaymentsStepsDown(t *testing.T) {
	d, _ := demoServer(t)
	prod, _ := d.Stage(t.Context(), story.Prod, "payments")
	down := d.op(story.Prod, "payments-autonomy-4")
	if prod.Status.Level != delivery.LevelAutoNonBreaking || down == nil || down.Status.Outcome != delivery.Succeeded ||
		down.Spec.Cause == nil || down.Spec.Cause.Operation != d.op(story.Prod, "payments-promote-2").Metadata.UID {
		t.Fatalf("payments prod steps down after B2: %+v %+v", prod.Status, down)
	}
}

// TestReplayEnvironmentHeld: payments 2.4.1 declares environments but none
// for prod, so the prod promote waited for team payments, and alice rejected it.
func TestReplayEnvironmentHeld(t *testing.T) {
	d, _ := demoServer(t)
	o := d.op(story.Prod, "payments-promote-6")
	i := slices.IndexFunc(o.Status.Verdicts, func(v delivery.Verdict) bool { return v.Gate == delivery.GateEnvironment })
	if o.Status.Outcome != delivery.Rejected || len(o.Status.Approvals) != 1 || o.Status.Approvals[0].Decision != delivery.Reject ||
		!slices.Equal(o.Status.Plan.Floor.Owners, []string{"payments"}) || i < 0 ||
		o.Status.Verdicts[i].Message != "version 2.4.1 declares no environment prod for Stage payments (it declares test)" {
		t.Fatalf("payments 2.4.1 in prod: %+v", o.Status)
	}
}

// TestReplayUnknownCallerAccepted: a workload with no contract held the
// breaking 3.0.0 in test until alice accepted that unknown.
func TestReplayUnknownCallerAccepted(t *testing.T) {
	d, _ := demoServer(t)
	b4 := d.op(story.Test, "payments-promote-12")
	if len(b4.Status.Approvals) != 1 || b4.Status.Approvals[0].Decision != delivery.AcceptUnknown || b4.Status.Outcome != delivery.Succeeded ||
		!strings.Contains(b4.Status.Plan.Question, "ledger-export calls payments at runtime") {
		t.Fatalf("B4 waits on ledger-export's missing contract: %+v", b4.Status)
	}
}

// TestReplaySignedEvals: pay-agent's evals ran through a runner that signed
// its count.
func TestReplaySignedEvals(t *testing.T) {
	d, _ := demoServer(t)
	failed := d.op(story.Test, "pay-agent-promote-17")
	i := slices.IndexFunc(failed.Status.Verdicts, func(v delivery.Verdict) bool { return v.Gate == "evals" })
	if failed.Status.Outcome != delivery.Failed || i < 0 {
		t.Fatalf("pay-agent 1.1.0: %+v", failed.Status)
	}
	v := failed.Status.Verdicts[i]
	if v.Result != delivery.Fail || v.Citation["passed"] != "1" || v.Citation["total"] != "2" || v.Citation["runner"] != story.RunnerName {
		t.Fatalf("the eval verdict: %+v", v)
	}
	if _, _, err := delivery.OpenEvalAnswer([]byte(v.Citation["runnerBundle"]), runners); err != nil {
		t.Fatalf("the runner's signed answer does not verify: %v", err)
	}
}

// TestDemoApprovalSigners: the dashboard path's approvals are signed by the
// recorder for the person, alice's prod rejection by alice keyless, and an
// admitted operation on a recorded Stage names its intent record.
func TestDemoApprovalSigners(t *testing.T) {
	d, _ := demoServer(t)
	if r := d.op(story.Test, "pay-agent-promote-17").Status.IntentRecord; r == nil || !strings.HasPrefix(r.Ref, "registry.pacto.demo/story/records@sha256:") {
		t.Fatalf("pay-agent 1.1.0 names its intent record: %+v", r)
	}
	if r := d.op("prod-us", "checkout-promote-20").Status.IntentRecord; r != nil {
		t.Fatalf("a Stage no recorder anchors has no intent record: %+v", r)
	}
	person := d.op(story.Prod, "payments-promote-6").Status.Approvals[0]
	recorder := d.op(story.Test, "payments-promote-12").Status.Approvals[0]
	if person.Record == "" || person.Signer == nil || person.Signer.Kind != "person" || person.Signer.OnBehalfOf != nil {
		t.Fatalf("alice signs her prod rejection keyless: %+v", person)
	}
	if recorder.Signer == nil || recorder.Signer.Kind != "recorder" || recorder.Signer.OnBehalfOf == nil ||
		recorder.Signer.OnBehalfOf.User != recorder.By || recorder.Signer.OnBehalfOf.Verified != "admission" {
		t.Fatalf("the recorder signs for the person admission checked: %+v", recorder)
	}
}

// TestDemoRecord: a history line's record reads back by its id, verified
// with the tab's key; an id outside the stream and a missing Stage are 404s.
func TestDemoRecord(t *testing.T) {
	d, _ := demoServer(t)
	ctx := t.Context()
	h, _ := d.History(ctx, story.Prod, "payments", nil)
	i := slices.IndexFunc(h.Entries, func(e delivery.HistoryEntry) bool { return e.Record != "" })
	if i < 0 {
		t.Fatalf("no recorded line: %+v", h.Entries)
	}
	v, err := d.Record(ctx, story.Prod, "payments", h.Entries[i].Record)
	if err != nil || v.Record != h.Entries[i].Record || !v.Verified || !strings.Contains(v.Trust, d.KeyHint()) ||
		v.Entry.Operation != h.Entries[i].Operation || v.AsOf == "" {
		t.Fatalf("record = %+v %v", v, err)
	}
	if _, err := d.Record(ctx, story.Prod, "payments", "sha256:nothing"); err == nil {
		t.Fatal("a record outside the stream")
	}
	if _, err := d.Record(ctx, story.Prod, "missing", "sha256:nothing"); err == nil {
		t.Fatal("a record of a missing Stage")
	}
}

// TestWasmBuildHasNoKubernetes: the browser demo links no Kubernetes client.
// The delivery it shows is pkg/delivery over fixed data, never internal/app,
// which would bring client-go and several times the download.
func TestWasmBuildHasNoKubernetes(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "go", "list", "-deps", ".")
	cmd.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm")
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range strings.Fields(string(out)) {
		if strings.Contains(p, "k8s.io") {
			t.Fatalf("the wasm build links %s", p)
		}
	}
}

// TestDemoPathsDiffer: the demo's services travel different declared paths
// (SPEC 21 rule 6): checkout forks from test into three prod regions,
// audit-log has one Stage fed by artifacts and notification-worker one fed
// by another cluster's records, which the promoter trusts.
func TestDemoPathsDiffer(t *testing.T) {
	_, h := demoServer(t)
	type graph struct {
		Promotion struct {
			Nodes []struct {
				Environment string            `json:"environment"`
				Upstream    delivery.Upstream `json:"upstream"`
			} `json:"nodes"`
			Edges []struct{ From, To string } `json:"edges"`
		} `json:"promotion"`
	}
	read := func(svc string) graph {
		var g graph
		if code := call(t, h, "GET", "/api/delivery/environments?service="+svc, "", &g); code != 200 {
			t.Fatalf("%s: %d", svc, code)
		}
		return g
	}
	if g := read("checkout"); len(g.Promotion.Nodes) != 4 || len(g.Promotion.Edges) != 3 {
		t.Fatalf("checkout forks from test into prod, prod-eu and prod-us: %+v", g.Promotion)
	}
	if g := read("audit-log"); len(g.Promotion.Nodes) != 1 || g.Promotion.Nodes[0].Upstream.Kind != "artifact" {
		t.Fatalf("audit-log: one Stage fed by artifacts: %+v", g.Promotion)
	}
	if g := read("notification-worker"); len(g.Promotion.Nodes) != 1 || g.Promotion.Nodes[0].Upstream.Kind != "records" || g.Promotion.Nodes[0].Upstream.Trust != "trusted" {
		t.Fatalf("notification-worker: one Stage fed by trusted records: %+v", g.Promotion)
	}
}

// TestDemoPlanHasNext: the demo answers a plan, a propose and a stale
// propose with what proposing leads to, as the cluster dashboard does (the
// undo's plan is checked in storyRecords).
func TestDemoPlanHasNext(t *testing.T) {
	d, h := demoServer(t)
	req := `{"namespace":"` + story.Prod + `","stage":"checkout","onBehalfOf":"dana@example.com","to":"` + digest("checkout", "1.9.0") + `"}`
	var p delivery.PlanAnswer
	if code := call(t, h, "POST", "/api/delivery/plan", req, &p); code != 200 || p.IntentDigest == "" || len(p.Next) == 0 {
		t.Fatalf("plan %d %+v", code, p)
	}
	var out struct {
		Plan delivery.PlanAnswer `json:"plan"`
	}
	if code := call(t, h, "POST", "/api/delivery/operations", req, &out); code != 201 || len(out.Plan.Next) == 0 {
		t.Fatalf("propose %d %+v", code, out)
	}
	_, _, err := d.Propose(t.Context(), delivery.Request{Namespace: story.Prod, Stage: "checkout", To: digest("checkout", "1.9.0"), IntentDigest: "stale", OnBehalfOf: story.Dana.User})
	var refused *dashboard.DeliveryError
	if !errors.As(err, &refused) || refused.Plan == nil || len(refused.Plan.Next) == 0 {
		t.Fatalf("a stale propose carries the fresh plan with next: %v", err)
	}
}

// TestDemoProgress: the demo says why a Stage can or cannot move through the
// dashboard's own handler.
func TestDemoProgress(t *testing.T) {
	_, h := demoServer(t)
	var p struct {
		delivery.Progress
		Stage string `json:"stage"`
	}
	if code := call(t, h, "GET", "/api/delivery/progress?namespace="+story.Prod+"&stage=checkout", "", &p); code != 200 ||
		p.State == "" || p.Reasons == nil || p.Summary == "" || p.AsOf == "" || p.Stage != "checkout" {
		t.Fatalf("progress %d %+v", code, p)
	}
	t.Logf("checkout: %s %+v", p.State, p.Reasons)
}

// TestDemoLifecycle: the demo follows a version through its Stages through
// the dashboard's own handler, with events from the records the tab signed.
func TestDemoLifecycle(t *testing.T) {
	d, h := demoServer(t)
	st, err := d.Stage(t.Context(), story.Prod, "checkout")
	if err != nil {
		t.Fatal(err)
	}
	var l delivery.Lifecycle
	if code := call(t, h, "GET", "/api/delivery/lifecycle?service=checkout&digest="+st.Status.Pointer, "", &l); code != 200 || l.Version == "" {
		t.Fatalf("lifecycle by digest %d %+v", code, l)
	}
	var byVersion delivery.Lifecycle
	if code := call(t, h, "GET", "/api/delivery/lifecycle?service=checkout&version="+l.Version, "", &byVersion); code != 200 ||
		byVersion.Digest != st.Status.Pointer || len(byVersion.Stages) == 0 {
		t.Fatalf("lifecycle by version %d %+v", code, byVersion)
	}
	events := 0
	for _, s := range byVersion.Stages {
		events += len(s.Events)
		t.Logf("%s/%s: running %v verified %s failed %s, %d events, %s", s.Namespace, s.Stage, s.Running, s.Verified, s.Failed, len(s.Events), s.Completeness)
	}
	if events == 0 {
		t.Fatalf("no events for checkout %s on the demo Stages: %+v", l.Version, byVersion)
	}
	t.Logf("checkout %s: %s %v, %s: %s", l.Version, byVersion.Signature, byVersion.SignedOn, byVersion.Completeness, byVersion.Note)
}

// environments is the board's rows, for one service or ("") every one.
func environments(t *testing.T, h http.Handler, service string) []dashboard.EnvironmentRow {
	t.Helper()
	var out struct {
		Environments []dashboard.EnvironmentRow `json:"environments"`
	}
	path := "/api/delivery/environments?limit=200"
	if service != "" {
		path += "&service=" + service
	}
	if code := call(t, h, "GET", path, "", &out); code != 200 {
		t.Fatalf("environments %s: %d", service, code)
	}
	return out.Environments
}

// rowOf is the row of namespace/stage among rows.
func rowOf(t *testing.T, rows []dashboard.EnvironmentRow, ns, stage string) dashboard.EnvironmentRow {
	t.Helper()
	i := slices.IndexFunc(rows, func(r dashboard.EnvironmentRow) bool { return r.Namespace == ns && r.Stage == stage })
	if i < 0 {
		t.Fatalf("no row %s/%s", ns, stage)
	}
	return rows[i]
}

// TestDemoLastCheckAndWatched: the promoter re-checked each version that
// shipped verified, so its row is watched; once payments moves to 3.0.0 in
// prod, the re-check speaks of the version before and the row says the
// running one was not re-checked.
func TestDemoLastCheckAndWatched(t *testing.T) {
	d, h := demoServer(t)
	watchedOnlyWhenCurrent(t, h)
	for _, r := range environments(t, h, "payments") {
		if r.LastCheck == nil || !r.LastCheck.Current || r.LastCheck.Result != delivery.Pass ||
			r.Watched == nil || r.Watched.Status != "True" || r.Watched.Reason != "Rechecked" || len(r.Offers) == 0 {
			t.Errorf("payments %s: lastCheck %+v watched %+v offers %+v", r.Namespace, r.LastCheck, r.Watched, r.Offers)
		}
	}
	_, decide := storyHeld(t, d, h)
	storyApproved(t, d, h, decide)
	prod := rowOf(t, environments(t, h, "payments"), story.Prod, "payments")
	if prod.LastCheck == nil || prod.LastCheck.Current || prod.Watched == nil || prod.Watched.Status != "Unknown" || prod.Watched.Reason != "NotRechecked" {
		t.Fatalf("payments prod after 3.0.0 shipped: lastCheck %+v watched %+v", prod.LastCheck, prod.Watched)
	}
}

// watchedOnlyWhenCurrent: no row reads watched about a version it does not run.
func watchedOnlyWhenCurrent(t *testing.T, h http.Handler) {
	t.Helper()
	for _, r := range environments(t, h, "") {
		if r.Watched != nil && r.Watched.Status == "True" && (r.LastCheck == nil || !r.LastCheck.Current) {
			t.Errorf("%s/%s reads watched about a version it does not run: %+v %+v", r.Namespace, r.Stage, r.Watched, r.LastCheck)
		}
	}
}

// TestDemoLastCheckOnlyAfterVerified: a re-check is only ever about the
// operation that shipped the running version, concluded Succeeded and
// verified, and runs after that operation finished.
func TestDemoLastCheckOnlyAfterVerified(t *testing.T) {
	d, _ := demoServer(t)
	stages, _ := d.Stages(t.Context(), "")
	checked := 0
	for _, st := range stages {
		lc := st.Status.LastCheck
		if lc == nil {
			continue
		}
		checked++
		i := slices.IndexFunc(d.ops, func(o *delivery.OperationObject) bool { return o.Metadata.UID == lc.Operation })
		if i < 0 {
			t.Errorf("%s/%s: re-check of %s, which is not here", st.Metadata.Namespace, st.Metadata.Name, lc.Operation)
			continue
		}
		o := d.ops[i]
		at, _ := time.Parse(time.RFC3339, lc.At)
		done, _ := time.Parse(time.RFC3339, o.Status.Times.Finished)
		if o.Status.Outcome != delivery.Succeeded || o.Status.Verification != delivery.Verified || o.Spec.Params.To != lc.Digest ||
			lc.Digest != st.Status.Pointer || !at.After(done) {
			t.Errorf("%s/%s: re-check %+v of %s %+v", st.Metadata.Namespace, st.Metadata.Name, lc, o.Metadata.Name, o.Status)
		}
	}
	if checked == 0 {
		t.Fatal("no Stage was re-checked")
	}
}

// TestDemoNotReadyStage: every Stage reports Ready; audit-log's registry
// watch reads the registry, so it is ready while its new signer waits.
func TestDemoNotReadyStage(t *testing.T) {
	d, h := demoServer(t)
	stages, _ := d.Stages(t.Context(), "")
	for _, st := range stages {
		if !slices.ContainsFunc(st.Status.Conditions, func(c delivery.Condition) bool { return c.Type == delivery.ConditionReady }) {
			t.Errorf("%s/%s reports no Ready", st.Metadata.Namespace, st.Metadata.Name)
		}
	}
	if r := rowOf(t, environments(t, h, "audit-log"), story.Prod, "audit-log"); r.Ready != "True: "+delivery.ConditionReady {
		t.Fatalf("audit-log: ready %q fix %q message %q", r.Ready, r.ReadyFix, r.ReadyMessage)
	}
}

// TestDemoPausedStage: the demo has one paused Stage, pay-agent in prod-us,
// whose promoter reported its applier watch failing; the others run.
func TestDemoPausedStage(t *testing.T) {
	_, h := demoServer(t)
	paused := 0
	for _, r := range environments(t, h, "") {
		if r.Paused != nil {
			paused++
		}
	}
	r := rowOf(t, environments(t, h, "pay-agent"), "prod-us", "pay-agent")
	if paused != 1 || r.State != "paused" || r.Paused == nil || r.Paused.Reason != delivery.PausedWatchFailed || r.Paused.AsOf == "" {
		t.Fatalf("%d paused, prod-us/pay-agent %+v", paused, r.Paused)
	}
}

// TestDemoProgressStates: through the dashboard's own handler the demo shows
// a Stage up to date, one blocked and one waiting for a person, the frozen
// Stage names its freeze, its held promote and the plan a person decides, and
// no Stage that reports Ready True reads unknown.
func TestDemoProgressStates(t *testing.T) {
	d, h := demoServer(t)
	stages, _ := d.Stages(t.Context(), "")
	states := map[string]bool{}
	for _, st := range stages {
		var p delivery.Progress
		url := "/api/delivery/progress?namespace=" + st.Metadata.Namespace + "&stage=" + st.Metadata.Name
		if code := call(t, h, "GET", url, "", &p); code != 200 {
			t.Fatalf("%s: %d", url, code)
		}
		states[p.State] = true
		ready := slices.ContainsFunc(st.Status.Conditions, func(c delivery.Condition) bool { return c.Type == delivery.ConditionReady && c.Status == "True" })
		if ready && p.State == "unknown" {
			t.Errorf("%s/%s is ready and reads unknown: %+v", st.Metadata.Namespace, st.Metadata.Name, p.Reasons)
		}
		if st.Status.Frozen {
			var codes []string
			for _, r := range p.Reasons {
				codes = append(codes, r.Code)
			}
			for _, want := range []string{"Frozen", "Held", "PlanHeld"} {
				if !slices.Contains(codes, want) {
					t.Errorf("frozen %s/%s: reasons %v lack %s", st.Metadata.Namespace, st.Metadata.Name, codes, want)
				}
			}
		}
	}
	for _, want := range []string{"up-to-date", "blocked", "needs-person"} {
		if !states[want] {
			t.Errorf("no Stage reads %s: %v", want, states)
		}
	}
	if !slices.ContainsFunc(stages, func(st delivery.StageObject) bool { return st.Status.Frozen }) {
		t.Error("no Stage is frozen")
	}
}

// TestDemoHistoryFilters: B1's promote to prod carries a change ticket, and
// the rollback and step-down its failed health check raised inherit it, so
// the correlation filter finds all three (newest first), and the cause filter
// finds the rollback and the step-down.
func TestDemoHistoryFilters(t *testing.T) {
	_, h := demoServer(t)
	ops := func(query string) []string {
		var out struct {
			Histories []struct {
				Entries []delivery.HistoryEntry `json:"entries"`
			} `json:"histories"`
		}
		if code := call(t, h, "GET", "/api/delivery/history?namespace="+story.Prod+"&stage=payments&"+query, "", &out); code != 200 || len(out.Histories) != 1 {
			t.Fatalf("history %s: %d %+v", query, code, out)
		}
		var names []string
		for _, e := range out.Histories[0].Entries {
			names = append(names, e.Operation)
		}
		return names
	}
	if got := ops("correlationID=" + demoCorrelation); !slices.Equal(got, []string{"payments-autonomy-4", "payments-rollback-3", "payments-promote-2"}) {
		t.Errorf("correlation: %v", got)
	}
	if got := ops("cause=error+ratio"); !slices.Equal(got, []string{"payments-autonomy-4", "payments-rollback-3"}) {
		t.Errorf("cause: %v", got)
	}
}

// TestDemoBoundsCorrelationID: the demo refuses a correlation id the CLI
// would print raw, as the cluster dashboard does.
func TestDemoBoundsCorrelationID(t *testing.T) {
	_, h := demoServer(t)
	req := `{"namespace":"` + story.Prod + `","stage":"checkout","to":"` + digest("checkout", "1.9.0") + `","correlationID":"` + strings.Repeat("x", delivery.MaxCorrelationID+1) + `"}`
	var p delivery.PlanAnswer
	if code := call(t, h, "POST", "/api/delivery/plan", req, &p); code != 422 {
		t.Fatalf("a long correlation id: %d", code)
	}
}

// TestDemoProposeStaleNamesReason: a propose that only adds a reason to the
// plan it read is refused PlanStale naming the reason, as the cluster does; a
// propose against a digest that matches nothing names nothing.
func TestDemoProposeStaleNamesReason(t *testing.T) {
	d, _ := demoServer(t)
	req := delivery.Request{Namespace: story.Prod, Stage: "checkout", To: digest("checkout", "1.9.0"), OnBehalfOf: story.Dana.User}
	p, err := d.Plan(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	req.Reason, req.IntentDigest = "CHG-1 hotfix", p.IntentDigest
	_, _, err = d.Propose(t.Context(), req)
	var refused *dashboard.DeliveryError
	if !errors.As(err, &refused) || refused.Code != "PlanStale" || refused.Differs != "reason" || !strings.Contains(refused.Detail, "reason") {
		t.Fatalf("a typed reason is named: %v", err)
	}
	req.IntentDigest = "stale"
	_, _, err = d.Propose(t.Context(), req)
	if !errors.As(err, &refused) || refused.Differs != "" {
		t.Fatalf("a real move names nothing: %v", err)
	}
}

// TestDemoAgentProposeNeedsPrincipal: pay-agent's propose that names nobody,
// itself or a service account is refused 403 with the promoter's code, as
// the cluster dashboard answers it.
func TestDemoAgentProposeNeedsPrincipal(t *testing.T) {
	d, h := demoServer(t)
	to := digest("checkout", "1.9.0")
	if got := call(t, h, "POST", "/api/delivery/operations", `{"namespace":"prod","stage":"checkout","to":"`+to+`"}`, nil); got != 403 {
		t.Errorf("no principal: %d", got)
	}
	for behalf, code := range map[string]string{"": "NoPrincipal", story.PayAgent.User: "SelfPrincipal", story.Promoter.User: "NotAPerson"} {
		_, _, err := d.Propose(t.Context(), delivery.Request{Namespace: story.Prod, Stage: "checkout", To: to, OnBehalfOf: behalf})
		var refused *dashboard.DeliveryError
		if !errors.As(err, &refused) || refused.Status != 403 || string(refused.Code) != code {
			t.Errorf("on behalf of %q: %v", behalf, err)
		}
	}
	if ops, _ := d.Operations(t.Context(), story.Prod); slices.ContainsFunc(ops, func(o delivery.OperationObject) bool { return o.Spec.Params.To == to }) {
		t.Fatal("a refused propose created an operation")
	}
}

// TestDemoAgentPlansWithoutPrincipal: a plan is a preview and names nobody.
func TestDemoAgentPlansWithoutPrincipal(t *testing.T) {
	_, h := demoServer(t)
	var p delivery.PlanAnswer
	if code := call(t, h, "POST", "/api/delivery/plan", `{"namespace":"prod","stage":"checkout","to":"`+digest("checkout", "1.9.0")+`"}`, &p); code != 200 || p.IntentDigest == "" {
		t.Fatalf("plan %d %+v", code, p)
	}
}

// TestDemoReplanHeldAsAgent: pay-agent's held change is planned again, with
// no principal, once checkout moves first, and then asks only orders.
func TestDemoReplanHeldAsAgent(t *testing.T) {
	d, h := demoServer(t)
	op, _ := storyHeld(t, d, h)
	if _, _, err := d.Propose(t.Context(), delivery.Request{Namespace: story.Prod, Stage: "checkout", To: digest("checkout", "1.9.0"), OnBehalfOf: story.Dana.User}); err != nil {
		t.Fatal(err)
	}
	got, _ := d.Get(t.Context(), story.Prod, op.Metadata.Name)
	if got.Spec.OnBehalfOf == nil || got.Spec.OnBehalfOf.User != story.Dana.User || !slices.Equal(got.Status.Plan.Floor.Owners, []string{"orders"}) {
		t.Fatalf("replanned: %+v %+v", got.Spec.OnBehalfOf, got.Status.Plan.Floor)
	}
}

// TestDemoApproverWithoutRights: a person of an asked team who may not
// update the workload is refused, as the dashboard refuses dana on prod.
func TestDemoApproverWithoutRights(t *testing.T) {
	d, h := demoServer(t)
	op, _ := storyHeld(t, d, h)
	op.Spec.OnBehalfOf = &delivery.Principal{User: "someone@example.com"}
	dana := d.callerOf(story.Dana)
	dana.Groups = []string{"team-orders", "team-checkout"}
	access := d.accessOf(story.Dana, story.Prod, d.stage(story.Prod, "payments").Spec.WorkloadOf())
	if code := answerRefusalOf(&op, dana, access); code != "CannotUpdateWorkload" {
		t.Fatalf("dana on prod: %q", code)
	}
	if a := d.accessOf(story.Dana, story.Test, delivery.WorkloadRef{Kind: "Deployment", Name: "payments"}); !a.Allowed || a.Source != delivery.AccessBySelfReview {
		t.Fatalf("dana on test: %+v", a)
	}
	if a := d.accessOf(story.Alice, story.Prod, delivery.WorkloadRef{Kind: "Rollout", Name: "payments"}); a.Unverified == "" {
		t.Fatalf("an unknown kind: %+v", a)
	}
}

// answerRefusalOf is the code the dashboard's answerRefusal gives.
func answerRefusalOf(op *delivery.OperationObject, c delivery.Caller, access delivery.WorkloadAccess) string {
	a := delivery.ApprovalSpec{OperationUID: op.Metadata.UID, IntentDigest: op.Spec.IntentDigest, Decision: delivery.Approve, By: c.User, Groups: c.Groups}
	code, _ := delivery.ApprovalRefusal(op.Spec, op.Status, op.Metadata.UID, a, time.Now(), c.Policy, 0, access)
	return string(code)
}

// TestDemoApprovalRecordsAccess: a decision keeps how its author was
// classified and the access that let them decide.
func TestDemoApprovalRecordsAccess(t *testing.T) {
	d, h := demoServer(t)
	op, decide := storyHeld(t, d, h)
	storyApproved(t, d, h, decide)
	got, _ := d.Get(t.Context(), story.Prod, op.Metadata.Name)
	a := got.Status.Approvals[len(got.Status.Approvals)-1]
	if a.ClassifiedBy != delivery.ClassByUser || a.Access != "update deployments/payments in prod" ||
		a.AccessSource != delivery.AccessBySelfReview || a.AccessAt == "" {
		t.Fatalf("approval: %+v", a)
	}
	if w := d.WorkloadAccess(t.Context(), story.Prod, delivery.WorkloadRef{Kind: "Deployment", Name: "payments"}); !w.Allowed {
		t.Fatalf("the persona may update payments in prod: %+v", w)
	}
	if got.Status.ActorClass != delivery.ClassAgent || got.Status.ActorClassifiedBy != delivery.ClassByServiceAccount {
		t.Fatalf("the asker's classification is recorded: %s %q", got.Status.ActorClass, got.Status.ActorClassifiedBy)
	}
}

// TestDemoStagesCarryApplier: every demo Stage reports the manager that
// applies it, adopted, with a fresh asOf: payments through Argo CD
// Applications, the other services through Flux OCIRepositories.
func TestDemoStagesCarryApplier(t *testing.T) {
	d, h := demoServer(t)
	stages, _ := d.Stages(t.Context(), "")
	for _, st := range stages {
		id, a := st.Metadata.Namespace+"/"+st.Metadata.Name, st.Status.Applier
		if a == nil {
			t.Fatalf("%s reports no applier", id)
		}
		if a.State != delivery.ApplierAdopted || a.Stale(time.Now()) {
			t.Errorf("%s: applier %+v", id, *a)
		}
		wantKind, wantManager := delivery.ApplierFlux, "flux"
		if st.Spec.Service.Name == "payments" || st.Spec.Service.Name == rampService {
			wantKind, wantManager = delivery.ApplierArgoCD, "argocd"
		}
		if cmp.Or(st.Spec.ApplyRef.Kind, delivery.ApplierFlux) != wantKind || a.Manager != wantManager {
			t.Errorf("%s: applyRef kind %q, manager %q", id, st.Spec.ApplyRef.Kind, a.Manager)
		}
	}
	for svc, want := range map[string]string{"payments": "Argo CD (Application payments in namespace prod, tracking annotation)",
		"orders": "Flux (Kustomization orders in namespace prod, kustomize-controller labels)"} {
		if r := rowOf(t, environments(t, h, svc), story.Prod, svc); r.Applier == nil || r.Applier.Display != want {
			t.Errorf("%s: dashboard row applier %+v, want %q", svc, r.Applier, want)
		}
	}
	ops, _ := d.Operations(t.Context(), story.Test)
	if !slices.ContainsFunc(ops, func(o delivery.OperationObject) bool {
		return o.Status.Plan != nil && slices.ContainsFunc(o.Status.Plan.Verdicts, func(v delivery.Verdict) bool {
			return v.Gate == delivery.GateApplier && v.Result == delivery.Pass
		})
	}) {
		t.Error("no demo plan carries a Pass pacto.applier verdict")
	}
}

// TestDemoStagesRecordRegistryMode: every demo Stage with a record stream
// says how the recorder writes it, as the recorder does on a cluster.
func TestDemoStagesRecordRegistryMode(t *testing.T) {
	d, _ := demoServer(t)
	n := 0
	for _, s := range d.stages {
		if s.Status.Stream.Anchor == "" {
			continue
		}
		n++
		if s.Status.Stream.RegistryMode != "native" {
			t.Errorf("stage %s: registryMode %q, want native", s.Metadata.Name, s.Status.Stream.RegistryMode)
		}
	}
	if n == 0 {
		t.Fatal("no demo Stage has a record stream")
	}
}

// TestDemoRefusalsListAPromote: the refused list holds one refused promote
// beside the refused publish and the member row, on a Stage and version of
// the story.
func TestDemoRefusalsListAPromote(t *testing.T) {
	_, h := demoServer(t)
	var out struct {
		Total    int                        `json:"total"`
		Refusals []dashboard.PublishRefusal `json:"refusals"`
	}
	if code := call(t, h, "GET", "/api/delivery/refusals", "", &out); code != 200 || out.Total != 3 {
		t.Fatalf("refusals %d %+v", code, out)
	}
	i := slices.IndexFunc(out.Refusals, func(r dashboard.PublishRefusal) bool { return r.Check == "manifests" })
	if i < 0 {
		t.Fatalf("no refused promote: %+v", out.Refusals)
	}
	r := out.Refusals[i]
	// Simulated: it advertises no record the tab cannot open, and is not
	// verified.
	if r.Service != "pay-agent" || r.Namespace != story.Prod || r.Stage != "pay-agent" || r.Digest != digest(r.Service, r.Version) ||
		versionOf(r.Service, r.Digest) == "" || r.Verified || r.Record != "" ||
		!strings.Contains(r.Reason, "ClusterRoleBinding pay-agent-admin is cluster-scoped") {
		t.Fatalf("refused promote: %+v", r)
	}
	if d, _ := demoServer(t); d.stage(story.Prod, r.Stage) == nil {
		t.Fatalf("no Stage %s in prod", r.Stage)
	}
}

// TestDemoInspectedPlanComesFromPlanFor: prod/checkout inspects what a
// promote applies, and the pacto.manifests verdict comes from PlanFor over a
// simulated inspection of checkout's workload.
func TestDemoInspectedPlanComesFromPlanFor(t *testing.T) {
	_, h := demoServer(t)
	req := `{"namespace":"` + story.Prod + `","stage":"checkout","onBehalfOf":"dana@example.com","to":"` + digest("checkout", "1.9.0") + `"}`
	var p delivery.PlanAnswer
	if code := call(t, h, "POST", "/api/delivery/plan", req, &p); code != 200 {
		t.Fatalf("plan %d", code)
	}
	i := slices.IndexFunc(p.Verdicts, func(v delivery.Verdict) bool { return v.Gate == delivery.GateManifests })
	if i < 0 {
		t.Fatalf("no pacto.manifests verdict: %+v", p.Verdicts)
	}
	v := p.Verdicts[i]
	if v.Result != delivery.Pass || !strings.Contains(v.Citation["artifact"], "simulated") ||
		v.Citation["objects"] != "Deployment checkout, Service checkout" || v.Message != "every one of the 2 objects stays in prod" {
		t.Fatalf("pacto.manifests: %+v", v)
	}
	// Only the chosen Stages (prod/checkout and prod/payments) are inspected.
	req = strings.Replace(req, `"namespace":"`+story.Prod+`"`, `"namespace":"prod-eu"`, 1)
	if code := call(t, h, "POST", "/api/delivery/plan", req, &p); code != 200 ||
		slices.ContainsFunc(p.Verdicts, func(v delivery.Verdict) bool { return v.Gate == delivery.GateManifests }) {
		t.Fatalf("prod-eu plan %d %+v", code, p.Verdicts)
	}
}

// TestDemoPaymentsPlanCitesValues: payments ships through Argo CD with one
// values file per environment. Each Stage records the file its Application
// selects, as SelectedValues reads it, and a promote to prod cites the file
// it applies from the version.
func TestDemoPaymentsPlanCitesValues(t *testing.T) {
	d, h := demoServer(t)
	for _, env := range []string{story.Test, story.Prod} {
		want := "values-" + env + ".yaml"
		if r := rowOf(t, environments(t, h, "payments"), env, "payments"); r.Applier == nil || r.Applier.Values != want {
			t.Errorf("%s: applier %+v, want values %s", env, r.Applier, want)
		}
	}
	p := d.op(story.Prod, "payments-promote-2").Status.Plan
	i := slices.IndexFunc(p.Verdicts, func(v delivery.Verdict) bool { return v.Gate == delivery.GateManifests })
	if i < 0 {
		t.Fatalf("no pacto.manifests verdict: %+v", p.Verdicts)
	}
	v := p.Verdicts[i]
	if v.Citation["valuesFile"] != "values-prod.yaml" || v.Citation["valuesDigest"] != "" ||
		!strings.HasPrefix(v.Citation["artifact"], "chart (simulated") {
		t.Fatalf("pacto.manifests: %+v", v)
	}
}

// TestDemoStagesAreManaged: payments' Stages are the ones Pacto created from
// the installation ladder, labelled and annotated as the promoter writes them,
// so the board marks where each runs and who confirmed it; every other Stage
// a Stage block applied.
func TestDemoStagesAreManaged(t *testing.T) {
	_, h := demoServer(t)
	rows := environments(t, h, "")
	for _, c := range []struct{ ns, svc, source, provenance, by string }{
		{story.Test, "payments", delivery.DesiredFromLadder, delivery.PlacementObserved, ""},
		{story.Prod, "payments", delivery.DesiredFromLadder, delivery.PlacementDefault, story.Alice.User},
		{story.Prod, "orders", delivery.PlacementFromStage, delivery.PlacementDeclared, ""}, // a Stage block's
	} {
		r := rowOf(t, rows, c.ns, c.svc)
		if r.Source != c.source || r.Placement == nil || r.Placement.Provenance != c.provenance || r.Placement.Namespace != c.ns || r.Placement.ConfirmedBy != c.by {
			t.Errorf("%s/%s: source %q placement %+v", c.ns, c.svc, r.Source, r.Placement)
		}
	}
	var out struct {
		Unplaced []dashboard.UnplacedRow `json:"unplaced"`
	}
	if code := call(t, h, "GET", "/api/delivery/environments", "", &out); code != 200 {
		t.Fatalf("environments %d", code)
	}
	// The Helm-owned one says why in its evidence.
	if len(out.Unplaced) != 2 || out.Unplaced[0].Service != "checkout" || out.Unplaced[0].Environment != demoLeaf ||
		out.Unplaced[0].Reason != "namespace orders belongs to orders (team-orders)" ||
		out.Unplaced[1].Reason != "owned by Helm (release fraud, release annotations): Pacto does not add another applier" {
		t.Errorf("unplaced %+v", out.Unplaced)
	}
}

// TestDemoLadderProposal: the inbox offers the open installation ladder
// proposal with the digest ProposalDigest gives, and only a person may
// confirm it.
func TestDemoLadderProposal(t *testing.T) {
	d, h := demoServer(t)
	ladder := func() dashboard.InboxLadder {
		t.Helper()
		var out struct {
			Ladder *dashboard.InboxLadder `json:"ladder"`
		}
		if code := call(t, h, "GET", "/api/delivery/inbox", "", &out); code != 200 || out.Ladder == nil {
			t.Fatalf("inbox %d, ladder %v", code, out.Ladder)
		}
		return *out.Ladder
	}
	l := ladder()
	names := func(rs []delivery.LadderRung) (out []string) {
		for _, r := range rs {
			out = append(out, r.Name)
		}
		return out
	}
	if !slices.Equal(names(l.Declared), []string{story.Test, story.Prod}) || !slices.Equal(names(l.Confirmed), []string{demoLeaf}) ||
		len(l.Proposal) != 1 || l.Proposal[0].Name != "perf" || l.Proposal[0].Source != "namespaces *-perf, 3 found" {
		t.Fatalf("ladder %+v", l)
	}
	if l.ProposalDigest != delivery.ProposalDigest(l.Proposal) || l.Command != "pacto delivery ladder confirm --proposal "+l.ProposalDigest {
		t.Errorf("digest %q command %q", l.ProposalDigest, l.Command)
	}
	if l.CanConfirm {
		t.Error("the agent persona may confirm the installation ladder")
	}
	if err := d.SetPersona(story.Alice.Name, true); err != nil {
		t.Fatal(err)
	}
	if !ladder().CanConfirm {
		t.Error("alice may not confirm the installation ladder")
	}
}

// TestDemoReadinessBeatPlays: the B-readiness beat plays in the demo. A
// promote of payments 2.4.4 into prod is rejected by the pacto.readiness
// verdict, which cites READINESS_BELOW_MINIMUM and the claim it misses.
func TestDemoReadinessBeatPlays(t *testing.T) {
	d, h := demoServer(t)
	// 2.4.4 verified in test, so prod may take it and only its readiness decides.
	dg := digest("payments", "2.4.4")
	d.mu.Lock()
	d.delivered(d.stage(story.Test, "payments"), dg, time.Now()) // published, promoted and verified in test
	d.mu.Unlock()
	req := `{"namespace":"` + story.Prod + `","stage":"payments","onBehalfOf":"dana@example.com","to":"` + dg + `"}`
	var p delivery.PlanAnswer
	if code := call(t, h, "POST", "/api/delivery/plan", req, &p); code != 200 {
		t.Fatalf("plan %d", code)
	}
	i := slices.IndexFunc(p.Verdicts, func(v delivery.Verdict) bool { return v.Gate == delivery.GateReadiness })
	if p.Predicted != delivery.PredictRejected || i < 0 || p.Verdicts[i].Result != delivery.Fail ||
		p.Verdicts[i].Citation["code"] != delivery.CodeReadinessBelowMinimum || p.Verdicts[i].Citation["missing"] != "load-test" {
		t.Fatalf("plan %+v", p)
	}
}

// TestDemoRampItem: the promoter raises a service-wide raise only once
// delivery.ProposeRamp finds it earned. receipts has no contract running in
// production and no verified promotes, so it earns none: nothing waits in
// alice's inbox, and the proposal says why.
func TestDemoRampItem(t *testing.T) {
	d, h := demoServer(t)
	if err := d.SetPersona(story.Alice.Name, true); err != nil {
		t.Fatal(err)
	}
	if i := slices.IndexFunc(inbox(t, h), func(it dashboard.InboxItem) bool { return it.Type == delivery.TypeAutonomyRamp }); i >= 0 {
		t.Fatal("a service-wide raise nobody earned waits in alice's inbox")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	var stages []delivery.StageObject
	for _, s := range d.stages {
		stages = append(stages, *s)
	}
	owned := func(s delivery.StageObject) bool {
		return s.Metadata.Labels[delivery.ManagedLabel] == delivery.ManagedBy
	}
	prop := delivery.ProposeRamp(delivery.ServiceRef{Name: rampService}, stages, owned, []string{story.Prod}, nil, d.now())
	if !slices.ContainsFunc(prop.Blockers, func(b delivery.Blocker) bool { return b.Kind == delivery.BlockerReadiness }) {
		t.Fatalf("receipts' raise blockers %+v, want its production readiness among them", prop.Blockers)
	}
}

// TestDemoRefusalsCarryNext: every refused row the demo lists carries its
// catalog code and the next command, and the refused publish is the version
// rule's VersionBumpRequired.
func TestDemoRefusalsCarryNext(t *testing.T) {
	_, h := demoServer(t)
	var out struct {
		Refusals []dashboard.PublishRefusal `json:"refusals"`
	}
	if code := call(t, h, "GET", "/api/delivery/refusals", "", &out); code != 200 || len(out.Refusals) == 0 {
		t.Fatalf("refusals %d %+v", code, out)
	}
	for _, r := range out.Refusals {
		if r.Code == "" || r.CLI == "" {
			t.Errorf("%s %s (%s): code %q cli %q", r.Service, r.Version, r.Check, r.Code, r.CLI)
		}
		if r.Check == "version" && r.Code != refusal.VersionBumpRequired {
			t.Errorf("refused publish code %q, want %s", r.Code, refusal.VersionBumpRequired)
		}
	}
}

// TestDemoSixLadders: the metro map's demo draws six ladders (#600 P37d):
// the installation ladder test then prod, the demo story's dev, staging then
// production (source_story_seed.go), notification-worker's, which starts
// at the edge cluster's staging Stage it reads records from, checkout's
// two region forks, which pay-agent shares, and search-indexer's climb
// through both regions (source_delivery_rollout.go), each step with its gates;
// checkout 1.9.0 waits for a person at the gate into prod-us, and pay-agent
// 1.0.0 at the gates into both regions.
func TestDemoSixLadders(t *testing.T) {
	_, h := demoServer(t)
	var out struct {
		Ladders []dashboard.DeliveryLadder `json:"ladders"`
		Moving  []dashboard.MovingChange   `json:"moving"`
	}
	if code := call(t, h, "GET", "/api/delivery/environments?limit=1", "", &out); code != 200 {
		t.Fatalf("environments: %d", code)
	}
	var ids []string
	for _, l := range out.Ladders {
		ids = append(ids, l.ID)
	}
	if !slices.Equal(ids, []string{"test>prod", "dev>staging>prod", "test>prod-eu", "test>prod-us", "edge-cluster/staging>prod", "test>prod-eu>prod-us"}) || out.Ladders[0].Provenance != "declared" {
		t.Fatalf("ladders %v", ids)
	}
	edge := out.Ladders[4].Segments[0]
	var types []string
	for _, g := range edge.Gates {
		types = append(types, g.Type)
	}
	if !slices.Equal(types, []string{"check", "impact", "readiness", "soak"}) { // prod judges each release for 2h
		t.Fatalf("edge gates %+v", edge.Gates)
	}
	if !slices.ContainsFunc(out.Moving, func(m dashboard.MovingChange) bool {
		return m.State == "waiting" && m.Ladder == "test>prod-us" && m.Version == "1.9.0"
	}) {
		t.Fatalf("moving %+v", out.Moving)
	}
	for _, l := range []string{"test>prod-eu", "test>prod-us"} {
		if !slices.ContainsFunc(out.Moving, func(m dashboard.MovingChange) bool {
			return m.State == "waiting" && m.Ladder == l && m.Service == "pay-agent" && m.Version == "1.0.0"
		}) {
			t.Fatalf("no pay-agent waiting on %s: %+v", l, out.Moving)
		}
	}
}

// TestDemoOrgProfiles: ?org=large adds Globex's three ladders beside the
// story's, with the soak and approval gates of their steps; ?org=flat drops
// every promotion order, so Delivery draws no ladder at all (#600 M8).
func TestDemoOrgProfiles(t *testing.T) {
	ladders := func(org string) []dashboard.DeliveryLadder {
		d, err := newDemoDelivery(time.Now, nil)
		if err != nil {
			t.Fatal(err)
		}
		d.useOrg(org)
		var opts dashboard.Options
		d.wire(&opts)
		var out struct {
			Ladders []dashboard.DeliveryLadder `json:"ladders"`
		}
		if code := call(t, demoHandler(opts), "GET", "/api/delivery/environments?limit=1", "", &out); code != 200 {
			t.Fatalf("%s environments: %d", org, code)
		}
		return out.Ladders
	}
	byID := map[string]dashboard.DeliveryLadder{}
	for _, l := range ladders("large") {
		byID[l.ID] = l
	}
	for _, id := range []string{"build>integration>pre-prod>prod-canary>prod", "build>integration>batch-soak>prod", "build>integration>partner-uat>prod", "test>prod"} {
		if _, ok := byID[id]; !ok {
			t.Fatalf("large: no ladder %s in %v", id, slices.Collect(maps.Keys(byID)))
		}
	}
	if l := byID["build>integration>pre-prod>prod-canary>prod"]; l.Provenance != "declared" || l.Services == 0 {
		t.Fatalf("large: standard ladder %+v", l)
	}
	soak := byID["build>integration>batch-soak>prod"].Segments[1]
	if !slices.ContainsFunc(soak.Gates, func(g dashboard.SegmentGate) bool { return g.Type == "soak" && strings.Contains(g.Rule, "6h") }) {
		t.Fatalf("large: batch-soak gates %+v", soak.Gates)
	}
	if got := ladders("flat"); len(got) != 0 {
		t.Fatalf("flat: ladders %+v", got)
	}
	if got := ladders(""); len(got) != 6 {
		t.Fatalf("default: %d ladders", len(got))
	}
}

// TestDemoReplayIsPast: every replayed operation happened before the tab
// opened, so History's newest line is the newest change.
func TestDemoReplayIsPast(t *testing.T) {
	d, _ := demoServer(t)
	now := time.Now().UTC().Format(time.RFC3339)
	for _, o := range d.ops {
		if o.Metadata.CreationTimestamp > now {
			t.Fatalf("%s/%s created at %s, after %s", o.Metadata.Namespace, o.Metadata.Name, o.Metadata.CreationTimestamp, now)
		}
	}
}

// TestOrgStagesRideTheLadders: the organization's Stages (orgDelivery) join
// the M8 ladders: the default profile still draws its six ladders, with every
// org service on test then prod, and ?org=large adds Globex's beside them.
func TestOrgStagesRideTheLadders(t *testing.T) {
	ladders := func(withOrg bool, org string) map[string]dashboard.DeliveryLadder {
		d, err := newDemoDelivery(time.Now, nil)
		if err != nil {
			t.Fatal(err)
		}
		if withOrg {
			d.orgDelivery(time.Now())
		}
		d.useOrg(org)
		var opts dashboard.Options
		d.wire(&opts)
		var out struct {
			Ladders []dashboard.DeliveryLadder `json:"ladders"`
		}
		if code := call(t, demoHandler(opts), "GET", "/api/delivery/environments?limit=1", "", &out); code != 200 {
			t.Fatalf("%q environments: %d", org, code)
		}
		by := map[string]dashboard.DeliveryLadder{}
		for _, l := range out.Ladders {
			by[l.ID] = l
		}
		return by
	}
	plain, def, large := ladders(false, ""), ladders(true, ""), ladders(true, "large")
	if len(def) != 6 {
		t.Fatalf("default with the org: %d ladders %v", len(def), slices.Collect(maps.Keys(def)))
	}
	if got, base := def["test>prod"].Services, plain["test>prod"].Services; got < base+len(orgDelivered) {
		t.Fatalf("test>prod follows %d services with the org, %d without; want %d more", got, base, len(orgDelivered))
	}
	if _, ok := large["build>integration>pre-prod>prod-canary>prod"]; !ok || large["test>prod"].Services != def["test>prod"].Services {
		t.Fatalf("large with the org: %v", slices.Collect(maps.Keys(large)))
	}
}

// TestDemoConfirmLadder: an agent may not confirm the ladder proposal; a
// person confirms exactly the proposal they read, its rungs become
// confirmed and the proposal closes; a stale digest is refused.
func TestDemoConfirmLadder(t *testing.T) {
	d, h := demoServer(t)
	var in struct {
		Ladder *dashboard.InboxLadder `json:"ladder"`
	}
	if call(t, h, "GET", "/api/delivery/inbox", "", &in); in.Ladder == nil || len(in.Ladder.Proposal) == 0 {
		t.Fatalf("no open proposal: %+v", in.Ladder)
	}
	body := `{"proposalDigest":"` + in.Ladder.ProposalDigest + `"}`
	if code := call(t, h, "POST", "/api/delivery/ladder/confirmation", body, nil); code != 403 {
		t.Fatalf("an agent confirmed the ladder: %d", code)
	}
	if err := d.SetPersona("alice", true); err != nil {
		t.Fatal(err)
	}
	stale := `{"proposalDigest":"sha256:` + strings.Repeat("0", 64) + `"}`
	if code := call(t, h, "POST", "/api/delivery/ladder/confirmation", stale, nil); code != 409 {
		t.Fatalf("a stale proposal: %d", code)
	}
	var out struct {
		Record string `json:"record"`
	}
	if code := call(t, h, "POST", "/api/delivery/ladder/confirmation", body, &out); code != 201 || out.Record == "" {
		t.Fatalf("alice: %d %+v", code, out)
	}
	v, _, _, _ := d.Environments(t.Context())
	if v.ProposalDigest != "" || v.ConfirmedBy != story.Alice.User || !slices.ContainsFunc(v.Confirmed, func(r delivery.LadderRung) bool { return r.Name == in.Ladder.Proposal[0].Name }) {
		t.Fatalf("after the confirmation: %+v", v)
	}
}

// TestDemoDay2Facts: a Stage's scale-override is bounded by the room its
// namespace's pod quota leaves.
func TestDemoDay2Facts(t *testing.T) {
	_, h := demoServer(t)
	var r struct {
		delivery.Day2Facts
		Max int32 `json:"max"`
	}
	if code := call(t, h, "GET", "/api/delivery/day2-facts?namespace="+story.Prod+"&stage=payments", "", &r); code != 200 || r.Replicas == nil || r.Pods == nil ||
		r.Max != *r.Replicas+int32(*r.Pods-*r.PodsUsed) || r.Quota == "" || len(r.Snapshots) != 3 || r.Snapshots[0].Taken <= r.Snapshots[1].Taken {
		t.Fatalf("%d %+v", code, r)
	}
}

// TestDemoOrgReadinessHold: the organization holds one change for its
// readiness: payments-batch's next version,
// verified in test and prod refuses it, missing its runbook claim, while
// its prod Stage earned the next step up.
func TestDemoOrgReadinessHold(t *testing.T) {
	d, err := newDemoDelivery(time.Now, nil)
	if err != nil {
		t.Fatal(err)
	}
	d.orgDelivery(time.Now())
	var opts dashboard.Options
	d.wire(&opts)
	h := demoHandler(opts)
	var p struct {
		Reasons []struct{ Code, Message string } `json:"reasons"`
	}
	call(t, h, "GET", "/api/delivery/progress?namespace="+story.Prod+"&stage=payments-batch", "", &p)
	if !slices.ContainsFunc(p.Reasons, func(r struct{ Code, Message string }) bool {
		return r.Code == "PlanRejected" && strings.Contains(r.Message, "readiness") && strings.Contains(r.Message, "runbook")
	}) {
		t.Fatalf("reasons %+v", p.Reasons)
	}
	// the readiness gate refused every promote into prod, so the Stage earned no raise: the proposal names why
	if st, _ := d.Stage(t.Context(), story.Prod, "payments-batch"); st.Status.Proposal == nil || st.Status.Proposal.Level != "" ||
		!slices.ContainsFunc(st.Status.Proposal.Blockers, func(b delivery.Blocker) bool { return b.Kind == delivery.BlockerNeedsVerified }) {
		t.Fatalf("proposal %+v", st.Status.Proposal)
	}
}

// TestDemoApproveCluster: an agent may not approve the pending ap-dev; a
// person approves it under the key its snapshot names, a stale key is
// refused, and the member reads approved, signed by them.
func TestDemoApproveCluster(t *testing.T) {
	d, h := demoServerWith(t, func(o *dashboard.Options) {
		o.ClusterJoins = func(context.Context) (delivery.ClusterJoinList, error) { return demoClusterJoins(), nil }
	})
	t.Cleanup(func() { demoJoinMu.Lock(); clear(demoJoinApprovals); demoJoinMu.Unlock() })
	var ap delivery.ClusterJoinState
	for _, c := range demoClusterJoins().Clusters {
		if c.Name == "ap-dev" {
			ap = c
		}
	}
	path, body := "/api/fleet/clusters/"+ap.UID+"/approval", `{"keyID":"sha256:`+ap.KeyID+`"}`
	if code := call(t, h, "POST", path, body, nil); code != 403 {
		t.Fatalf("an agent approved ap-dev: %d", code)
	}
	if err := d.SetPersona("alice", true); err != nil {
		t.Fatal(err)
	}
	if code := call(t, h, "POST", path, `{"keyID":"sha256:`+strings.Repeat("0", 64)+`"}`, nil); code != 409 {
		t.Fatalf("a stale key: %d", code)
	}
	var out struct {
		Record string `json:"record"`
	}
	if code := call(t, h, "POST", path, body, &out); code != 201 || out.Record == "" {
		t.Fatalf("alice: %d %+v", code, out)
	}
	for _, c := range demoClusterJoins().Clusters {
		if c.UID == ap.UID && (c.State != delivery.JoinApproved || c.Approver != story.Alice.User) {
			t.Fatalf("after the approval: %+v", c)
		}
	}
	if code := call(t, h, "POST", path, body, nil); code != 409 {
		t.Fatalf("approving an approved member again: %d", code)
	}
}

// A verified conclusion in the demo stamps status.verifiedAt with the time
// it finished, as the promoter does, so a waves wait reads it instead of
// WavesUnknown. The time is on the story's clock (story.Now at load), the
// clock every demo plan judges by, so the replayed verifications lie before
// it and a waves wait shorter than the gap passes.
func TestDemoStampsVerifiedAt(t *testing.T) {
	d, err := newDemoDelivery(time.Now, nil)
	if err != nil {
		t.Fatal(err)
	}
	stamped := 0
	for _, s := range d.stages {
		if s.Status.VerifiedAt == "" {
			continue
		}
		at, err := time.Parse(time.RFC3339, s.Status.VerifiedAt)
		if err != nil || len(s.Status.Verified) == 0 {
			t.Fatalf("%s/%s: verifiedAt %q with verified %v", s.Metadata.Namespace, s.Metadata.Name, s.Status.VerifiedAt, s.Status.Verified)
		}
		if !at.Before(story.Now) || at.Before(story.Now.Add(-24*time.Hour)) {
			t.Fatalf("%s/%s: verifiedAt %s is not on the story clock (the replay ends at %s)", s.Metadata.Namespace, s.Metadata.Name, at, story.Now)
		}
		stamped++
	}
	if stamped == 0 {
		t.Fatal("no Stage the replay verified on carries verifiedAt")
	}
}

// TestDemoBreakingPaymentsHeldForItsConsumers: payments 3.0.0 proposed into
// prod is held for the two teams whose ranges it breaks, however many of the
// organization's generated services run beside it there: the story plans only
// the services it has contracts for.
func TestDemoBreakingPaymentsHeldForItsConsumers(t *testing.T) {
	d, _ := demoServer(t)
	d.orgDelivery(time.Now())
	o, _, err := d.Propose(t.Context(), delivery.Request{Namespace: story.Prod, Stage: "payments", To: digest("payments", "3.0.0"), OnBehalfOf: story.Dana.User})
	if err != nil {
		t.Fatal(err)
	}
	if o.Status.Phase != delivery.PhaseHeld || !strings.Contains(o.Status.Question, "Asked of: checkout, orders") {
		t.Fatalf("%s %q", o.Status.Phase, o.Status.Question)
	}
}

// TestDemoFlagshipStages: payments-service runs through Stages in test and
// prod: test runs the 2.2.0 that waits at prod (the seed spec); prod's
// readiness gate refused 2.1.3 (70 of 80), so its Stage runs nothing yet, and
// prod's Stage judges each release, so the service's ladder has a gate into
// production.
func TestDemoFlagshipStages(t *testing.T) {
	src, _ := demoNarrativeFleet(t)
	d, h := demoServer(t)
	d.flagship(src, time.Now())
	rows := environments(t, h, "payments-service")
	for env, want := range map[string]string{story.Test: flagshipNextVersion, story.Prod: ""} {
		if r := rowOf(t, rows, env, "payments-service"); r.Version != want {
			t.Errorf("%s version = %q, want %s", env, r.Version, want)
		}
	}
	if st := d.stage(story.Prod, "payments-service"); st.Spec.Gates.Verify.Window == "" {
		t.Errorf("prod gates = %+v", st.Spec.Gates)
	}
}

// TestDemoPausedStageOffersNoDecision (R10-03): no change on the paused
// pay-agent/prod-us Stage is in the inbox, and every in-flight decision on it
// names the pause and is not the caller's to decide.
func TestDemoPausedStageOffersNoDecision(t *testing.T) {
	_, h := demoServer(t)
	var inbox struct {
		Held []dashboard.InboxItem `json:"held"`
	}
	if code := call(t, h, "GET", "/api/delivery/inbox?limit=200", "", &inbox); code != 200 {
		t.Fatalf("inbox: %d", code)
	}
	for _, it := range inbox.Held {
		if it.Hold != nil && it.Hold.Kind == "paused" {
			t.Fatalf("a paused step's change waits on nobody: %+v", it)
		}
	}
	var inf struct {
		Decisions []dashboard.InflightDecision `json:"decisions"`
	}
	if code := call(t, h, "GET", "/api/delivery/inflight", "", &inf); code != 200 {
		t.Fatalf("inflight: %d", code)
	}
	for _, d := range inf.Decisions {
		if d.Hold != nil && d.Hold.Kind == "paused" && d.MayDecide {
			t.Fatalf("a paused step's change is offered: %+v", d)
		}
	}
	// the held promote into prod-us: its own read names the pause and offers no decision
	r := rowOf(t, environments(t, h, "pay-agent"), "prod-us", "pay-agent")
	var op struct {
		Actions []string            `json:"actions"`
		Hold    *dashboard.StepHold `json:"hold"`
	}
	if r.HeldOperation == "" || call(t, h, "GET", "/api/delivery/operations/prod-us/"+r.HeldOperation, "", &op) != 200 {
		t.Fatalf("prod-us holds pay-agent's promote: %+v", r)
	}
	if op.Hold == nil || op.Hold.Kind != "paused" || slices.Contains(op.Actions, "approve") {
		t.Fatalf("the paused step's change: hold %+v actions %v", op.Hold, op.Actions)
	}
}
