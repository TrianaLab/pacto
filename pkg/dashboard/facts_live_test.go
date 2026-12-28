package dashboard

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/auditlog"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/blockdraft"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/ociindex"
	"github.com/trianalab/pacto/v5/pkg/runrecord/stats"
)

// liveFactsHost serves the facts over every source a live fact reads, each
// the dashboard's own route's: the delivery cluster (Stages, held and moving
// operations, what the caller may ask for), the drafts store, the Audit log,
// the block kernel (blocks, the ladder block) and its inventory of touched
// objects. broken makes every one of them fail.
func liveFactsHost(t *testing.T, broken bool, many int) string {
	t.Helper()
	f := ladderCluster()
	f.ops = []delivery.OperationObject{operation("payments-staging", "op-1", "payments-staging", held("team-payments")),
		operation("payments-staging", "op-2", "payments-staging", delivery.OperationStatus{Phase: delivery.PhaseRunning,
			Approvals: []delivery.ApprovalRecord{{Name: "a-1", By: "ana", Decision: delivery.Approve}}})}
	// payments runs in two environments: what the caller may ask for on it reads every page of its Stages
	prod := stage("payments-prod", "payments-prod", "payments", delivery.StageStatus{})
	prod.Spec.Environment = "production"
	prod.Metadata.Labels = delivery.ManagedLabels(delivery.ServiceRef{Name: "payments"}, "production")
	f.stages = append(f.stages, prod)
	// a Stage that declares every gate kind
	f.stages[0].Spec.Gates = delivery.Gates{Vulnerabilities: &delivery.VulnerabilityGate{}, Waves: &delivery.WavesGate{}, ErrorBudget: &delivery.ErrorBudgetGate{},
		Verify: delivery.VerifyGates{Checks: []delivery.GateCheck{{}}}}
	// more drafts, blocks and touched objects than one page of each read holds: a fact reads every page
	st := &fakeDrafts{closed: map[string]blockdraft.Closed{}}
	for i := range many {
		st.pending = append(st.pending, draftOn(fmt.Sprint(i), "seen"))
	}
	inv := pagedTouched{{Name: "edge", Relation: block.RelationObserved}}
	for i := range many {
		inv = append(inv, block.TouchedObject{Name: fmt.Sprintf("orders-db-%d", i), Relation: block.RelationManaged, Cluster: "c1"})
	}
	blocks := []block.Block{}
	for i := range min(many, 51) {
		blocks = append(blocks, testBlock(t, fmt.Sprintf("reg.io/acme/seen-%d", i)))
	}
	var touched block.Inventory = inv
	if broken {
		f.listErr, f.opsErr, st.err, touched = errors.New("cluster down"), errors.New("cluster down"), errors.New("drafts down"), touchedDown{}
	}
	o := Options{Fleet: ownedFleet(t), Auth: (&authed{state: AuthState{SignedIn: true, User: "ana", Groups: []string{"team-payments", "acme:team-payments"}}}).auth(false, true), Drafts: st, Audit: auditReader(t),
		Blocks: block.NewKernel(block.Options{Registry: &testBlocks{blocks: blocks}, Inventory: touched})}
	var factoryErr error
	if broken {
		factoryErr = errors.New("no client")
		o.Audit = &auditlog.Reader{Paths: []string{"ghcr.io/acme/svc"}, Index: ociindex.New(auditRegistry{}, ociindex.Options{})}
		o.Blocks = block.NewKernel(block.Options{Registry: &testBlocks{err: errors.New("registry down")}, Inventory: touched})
	}
	return startDeliveryWith(t, f, o, true, factoryErr)
}

// TestFactsReadEveryLiveSource: every live fact, over the reads the
// dashboard's own routes answer, is its rows; with every source failing a
// live fact is an error or unknown, never a figure.
func TestFactsReadEveryLiveSource(t *testing.T) {
	was := factsPage
	factsPage = 1 // every read pages
	defer func() { factsPage = was }()
	objects := []string{"", "sha256:" + strings.Repeat("a", 64), "payments", "payments/staging", "payments/production", "staging", "staging/impact", "team:team-payments", "offering", "offering/seen",
		"!service", "managed", "written@c1,", "sha256:d", "agent", "main/staging>production", "staging>production"}
	for _, broken := range []bool{false, true} {
		base := liveFactsHost(t, broken, 1)
		known := 0
		for _, k := range facts.Keys() {
			if facts.ReadsLive(k) {
				known += liveFactKnown(t, base, k, objects)
			}
		}
		if !broken && known == 0 {
			t.Error("no live fact answered over the live sources")
		}
	}
	factsEveryPageAndBrokenSources(t)
	factsMetricsAndNoSource(t)
}

// liveFactKnown asks the live fact k of every object (an object the fact refuses skipped), checks each answer's total is
// its rows and counts the known answers.
func liveFactKnown(t *testing.T, base, k string, objects []string) int {
	t.Helper()
	known := 0
	for _, o := range objects {
		var a facts.Answer
		code, _ := call(t, http.MethodGet, base+"/api/facts?rows=-1&keys="+url.QueryEscape(k)+"&object="+url.QueryEscape(o), nil)
		if code != http.StatusOK {
			continue
		}
		getJSON(t, base+"/api/facts?rows=-1&keys="+url.QueryEscape(k)+"&object="+url.QueryEscape(o), http.StatusOK, &a)
		for _, x := range a.Facts {
			if x.Total != len(x.Rows) {
				t.Errorf("%s %q: total %d over %d rows", k, o, x.Total, len(x.Rows))
			}
			if x.Known {
				known++
			}
		}
	}
	return known
}

// factsEveryPageAndBrokenSources: each fact reads every page of its source, and a broken delivery or Audit log is an
// error, never a figure (TestFactsReadEveryLiveSource).
func factsEveryPageAndBrokenSources(t *testing.T) {
	t.Helper()
	// more drafts, touched objects and blocks than one page holds: each fact reads every page
	var a0 facts.Answer
	getJSON(t, liveFactsHost(t, false, 3)+"/api/facts?keys=drafts.pending,touched.byRelation,settings.gated,platform.environments", http.StatusOK, &a0)
	for _, x := range a0.Facts {
		if x.Key == "touched.byRelation" && x.Total < 3 {
			t.Errorf("%s over every page: %d", x.Key, x.Total)
		}
	}
	// a delivery that cannot say who calls, or cannot list, and an Audit log that cannot be read: an error, never a figure
	for _, f := range []*fakeDelivery{{callerErr: errors.New("who?")}, {caller: person("acme:team-payments"), listErr: errors.New("list down")}} {
		b := startDeliveryWith(t, f, Options{Fleet: ownedFleet(t)}, true, nil)
		if code, _ := call(t, http.MethodGet, b+"/api/facts?keys=delivery.stages", nil); code < 400 {
			t.Errorf("a broken delivery answered %d", code)
		}
	}
	ga := factAudit
	factAudit = func(*Server, context.Context, *auditInput) (*auditOutput, error) {
		return nil, errors.New("audit down")
	}
	b := mapServer(t, Options{Fleet: ownedFleet(t), Audit: auditReader(t)})
	for _, k := range []string{"audit.registries", "registry.referrers&object=sha256:x"} {
		if code, _ := call(t, http.MethodGet, b+"/api/facts?keys="+k, nil); code < 400 {
			t.Errorf("%s over a broken Audit log answered %d", k, code)
		}
	}
	factAudit = ga
	// a referrer of a digest is counted from every page of the Audit log that names it as its subject
	d := "sha256:" + strings.Repeat("a", 64)
	factAudit = func(_ *Server, _ context.Context, in *auditInput) (*auditOutput, error) {
		if in.Cursor == "" {
			return &auditOutput{Body: auditlog.Page{Events: []auditlog.Event{{Subject: d, Kind: "signature", Digest: "sha256:e"}, {Subject: "other"}}, Next: "2"}}, nil
		}
		return &auditOutput{Body: auditlog.Page{Events: []auditlog.Event{{Subject: d, Kind: "sbom", Digest: "sha256:f"}}}}, nil
	}
	var ra facts.Answer
	getJSON(t, b+"/api/facts?keys=registry.referrers&object="+d, http.StatusOK, &ra)
	factAudit = ga
	if len(ra.Facts) != 1 || ra.Facts[0].Total != 2 {
		t.Errorf("referrers over two pages = %+v", ra.Facts)
	}
	// what the caller may ask for on a service reads every page of its Stages
	ge := factEnvironments
	factEnvironments = func(_ *Server, _ context.Context, in *environmentsInput) (*environmentsOutput, error) {
		out := &environmentsOutput{}
		out.Body.Environments = []EnvironmentRow{{Service: "payments", Environment: []string{"staging", "production"}[min(in.Offset, 1)], Offers: []delivery.Offer{{Action: "promote", Available: true}}}}
		if in.Offset == 0 {
			out.Body.Page.NextOffset = new(1)
		}
		return out, nil
	}
	var pa facts.Answer
	getJSON(t, liveFactsHost(t, false, 1)+"/api/facts?keys=person.actions&object=payments/production", http.StatusOK, &pa)
	factEnvironments = ge
	if len(pa.Facts) != 1 || pa.Facts[0].Total != 1 {
		t.Errorf("actions on the second page = %+v", pa.Facts)
	}
}

// factsMetricsAndNoSource: every summary fact, a team's metric over its records, and the facts of a dashboard with no
// delivery, no drafts store or no readable fleet (TestFactsReadEveryLiveSource).
func factsMetricsAndNoSource(t *testing.T) {
	t.Helper()
	// every summary fact when none is named
	expectStatus(t, liveFactsHost(t, false, 1)+"/api/facts", http.StatusOK)
	// a team's metric reads the run records of the services in its scope (none in scope counts no record), a record
	// read that fails fails the answer, and a scope the fleet refuses is a refusal
	base := mapServer(t, Options{Fleet: ownedFleet(t), Stats: fixedSet(stats.RecordSet{})})
	expectStatus(t, base+"/api/facts?keys=metric.promotions&team=team:team-payments&service=payments", http.StatusOK)
	expectStatus(t, base+"/api/facts?keys=metric.promotions&service=nobody", http.StatusOK)
	expectStatus(t, base+"/api/facts?keys=offering.consumers&object=Not%20A%20Slug", http.StatusUnprocessableEntity)
	down := mapServer(t, Options{Fleet: ownedFleet(t), Stats: func(context.Context, []string) (stats.RecordSet, error) {
		return stats.RecordSet{}, errors.New("records down")
	}})
	if code, _ := call(t, http.MethodGet, down+"/api/facts?keys=metric.promotions", nil); code < 400 {
		t.Errorf("a failed record read answered %d", code)
	}
	// a dashboard with no delivery and no drafts store counts no decision and no draft (known, never unknown)
	var a facts.Answer
	getJSON(t, mapServer(t, Options{Fleet: ownedFleet(t)})+"/api/facts?keys=todo.decide,drafts.pending", http.StatusOK, &a)
	for _, x := range a.Facts {
		if !x.Known || x.Total != 0 {
			t.Errorf("%s with no source: %+v", x.Key, x)
		}
	}
	// a fleet that cannot be read is no answer
	broken := mapServer(t, Options{Fleet: func(context.Context) (*fleet.Query, error) { return nil, errors.New("fleet down") }})
	if code, _ := call(t, http.MethodGet, broken+"/api/facts?keys=services", nil); code < 400 {
		t.Errorf("an unread fleet answered %d", code)
	}
}

// pagedTouched answers its objects a page at a time, the cursor the offset of the next.
type pagedTouched []block.TouchedObject

func (o pagedTouched) Touched(_ context.Context, q block.ListQuery) (block.TouchedPage, error) {
	at, _ := strconv.Atoi(q.Cursor) // an empty cursor is the first page
	end := min(at+q.Limit, len(o))
	page := block.TouchedPage{Objects: append([]block.TouchedObject{}, o[at:end]...)}
	if end < len(o) {
		page.Next = fmt.Sprint(end)
	}
	return page, nil
}

// TestDraftsFactIsTheDraftsRoute: drafts.pending is the drafts GET
// /api/block/drafts lists the caller, every page, per kind and for one object.
func TestDraftsFactIsTheDraftsRoute(t *testing.T) {
	base, _, _, _ := draftHost(t)
	var l BlockDraftList
	getJSON(t, base+"/api/block/drafts?pageSize=500", http.StatusOK, &l)
	count := func(object string) int {
		var a facts.Answer
		getJSON(t, base+"/api/facts?rows=-1&keys=drafts.pending&object="+url.QueryEscape(object), http.StatusOK, &a)
		return a.Facts[0].Total
	}
	if n := count(""); n != len(l.Drafts) || n == 0 {
		t.Errorf("drafts.pending %d, the drafts route %d", n, len(l.Drafts))
	}
	for _, d := range l.Drafts {
		want := 0
		for _, x := range l.Drafts {
			if x.Kind == d.Kind && x.Name == d.Name {
				want++
			}
		}
		if n := count(d.Kind + "/" + d.Name); n != want {
			t.Errorf("drafts.pending of %s/%s: %d, the route %d", d.Kind, d.Name, n, want)
		}
	}
}

// TestFactsReadTheStepAndHistoryReads: a Stage's promotions are its history
// route's changes (refused: failed, rejected or errored), a step's checks the
// step evaluation's, a ladder step's the environments read's, and a read that
// fails answers an error, never a figure; an unidentified caller's
// permission is unknown.
func TestFactsReadTheStepAndHistoryReads(t *testing.T) {
	base := liveFactsHost(t, false, 1)
	gh, gs, ge := factHistory, factStepsRead, factEnvironments
	defer func() { factHistory, factStepsRead, factEnvironments = gh, gs, ge }()
	factsHistoryReads(t, base)
	factsStepAndLadderReads(t, base)
	factsPersonMay(t, base)
}

// factsHistoryReads: a Stage's promotions and the changes verified into an environment today are History's, and a
// history that cannot be read is an error (TestFactsReadTheStepAndHistoryReads).
func factsHistoryReads(t *testing.T, base string) {
	t.Helper()
	factHistory = func(*Server, context.Context, *historyInput) (*historyOutput, error) {
		out := &historyOutput{}
		out.Body.Histories = []StageHistory{{History: delivery.History{Entries: []delivery.HistoryEntry{{Operation: "a", Type: "promote", Outcome: delivery.Failed}, {Operation: "b", Type: "promote", Outcome: delivery.Succeeded}, {Operation: "c", Type: "freeze"}}}}}
		return out, nil
	}
	var a facts.Answer
	getJSON(t, base+"/api/facts?keys=stage.promotions,stage.promotionsRefused&object=payments/staging", http.StatusOK, &a)
	if len(a.Facts) != 2 || a.Facts[0].Total != 2 || a.Facts[1].Total != 1 {
		t.Errorf("promotions = %+v", a.Facts)
	}
	factsVerifiedTodayRead(t, base)
}

// factsVerifiedTodayRead: the changes verified into an environment today are History's, every page, and a history that
// cannot be read is an error for it and for a Stage's promotions (factsHistoryReads).
func factsVerifiedTodayRead(t *testing.T, base string) {
	t.Helper()
	// the changes verified into an environment today: History's succeeded and verified changes there, every page of them
	factHistory = func(_ *Server, _ context.Context, in *historyInput) (*historyOutput, error) {
		out := &historyOutput{}
		if in.Environment != "staging" || !in.Changes || !in.Timed || !strings.HasSuffix(in.Since, "T00:00:00Z") {
			t.Errorf("verifiedToday read %+v", in)
		}
		entries := []delivery.HistoryEntry{{Operation: "v1", Outcome: delivery.Succeeded, Verification: delivery.Verified}, {Operation: "u", Outcome: delivery.Succeeded}, {Operation: "f", Outcome: delivery.Failed}}
		if in.Offset == 0 {
			next := 1
			out.Body.Page.NextOffset = &next
			entries = entries[:2]
		} else {
			entries = []delivery.HistoryEntry{{Operation: "v2", Outcome: delivery.Succeeded, Verification: delivery.Verified}}
		}
		out.Body.Histories = []StageHistory{{Namespace: "ns", History: delivery.History{Entries: entries}}}
		return out, nil
	}
	var vt facts.Answer
	getJSON(t, base+"/api/facts?keys=environment.verifiedToday&object=staging", http.StatusOK, &vt)
	if f := vt.Facts[0]; f.Total != 2 || f.Rows[0] != "ns/v1" || f.Rows[1] != "ns/v2" || f.Window != "day" || f.Unit != "change" {
		t.Errorf("environment.verifiedToday = %+v", f)
	}
	boom := errors.New("down")
	// a history that cannot be read, over Stages that can: an error, never a figure
	factHistory = func(*Server, context.Context, *historyInput) (*historyOutput, error) { return nil, boom }
	if code, _ := call(t, http.MethodGet, base+"/api/facts?keys=environment.verifiedToday&object=staging", nil); code < 400 {
		t.Errorf("verifiedToday over a failing history answered %d", code)
	}
	if code, _ := call(t, http.MethodGet, base+"/api/facts?keys=stage.promotions&object=payments/staging", nil); code < 400 {
		t.Errorf("promotions over a failing history answered %d", code)
	}
}

// factsStepAndLadderReads: a step's checks are the step evaluation's and a ladder step's the environments read's, and
// a read that fails is an error (TestFactsReadTheStepAndHistoryReads).
func factsStepAndLadderReads(t *testing.T, base string) {
	t.Helper()
	boom := errors.New("down")
	// a step evaluation's gates and the environments read's ladders, each read through the route's own answer
	factStepsRead = func(*Server, context.Context, *stepsInput) (*stepsOutput, error) {
		out := &stepsOutput{}
		out.Body.Steps = []StepEvaluation{{Service: "payments", Namespace: "ns", Stage: "st", Environment: "staging", Gates: []StepGateResult{{Type: "check", Result: StepPass, Platform: true, In: true}, {Type: "verify", Result: StepPass, After: true}}}}
		return out, nil
	}
	factEnvironments = func(*Server, context.Context, *environmentsInput) (*environmentsOutput, error) {
		out := &environmentsOutput{}
		out.Body.Environments = []EnvironmentRow{{StageRow: delivery.StageRow{Service: "payments", Environment: "staging", Namespace: "ns", Stage: "st", Paused: &delivery.Paused{Message: "promoter down"}}}}
		out.Body.Ladders = []DeliveryLadder{{Name: "main", Segments: []LadderSegment{{From: "staging", To: "production", Gates: []SegmentGate{{Type: "person", State: GateHolding, Platform: true}}}}}}
		return out, nil
	}
	var g facts.Answer
	getJSON(t, base+"/api/facts?keys=step.checks&object=payments/staging", http.StatusOK, &g)
	if g.Facts[0].Total != 1 {
		t.Errorf("step.checks = %+v", g.Facts[0])
	}
	var l facts.Answer
	getJSON(t, base+"/api/facts?keys=ladder.checks,ladder.tone&object=main/staging>production", http.StatusOK, &l)
	if l.Facts[0].Total != 1 || l.Facts[1].Rows[0] != "warn" {
		t.Errorf("ladder facts = %+v", l.Facts)
	}
	factStepsRead = func(*Server, context.Context, *stepsInput) (*stepsOutput, error) { return nil, boom }
	factEnvironments = func(*Server, context.Context, *environmentsInput) (*environmentsOutput, error) { return nil, boom }
	for _, q := range []string{"step.checks&object=payments/staging", "ladder.checks&object=main/staging>production", "delivery.waiting"} {
		if code, _ := call(t, http.MethodGet, base+"/api/facts?keys="+q, nil); code < 400 {
			t.Errorf("%s over a failing read answered %d", q, code)
		}
	}
}

// factsPersonMay: an unidentified caller's permission is unknown and a signed-in person's the rule's answer for their
// teams (TestFactsReadTheStepAndHistoryReads).
func factsPersonMay(t *testing.T, base string) {
	t.Helper()
	// a shared dashboard nobody signed in to: who reads is unknown, so is every permission
	b := mapServer(t, Options{Fleet: ownedFleet(t), Auth: (&authed{state: AuthState{}}).auth(false, true)})
	var p facts.Answer
	if code, _ := call(t, http.MethodGet, b+"/api/facts?keys=person.may&object=payments|publish", nil); code == http.StatusOK {
		getJSON(t, b+"/api/facts?keys=person.may&object=payments|publish", http.StatusOK, &p)
		if len(p.Facts) == 1 && p.Facts[0].Known {
			t.Errorf("an unidentified caller's permission is known: %+v", p.Facts[0])
		}
	}
	// a signed-in person on a shared dashboard: the rule answers for their teams
	var q facts.Answer
	getJSON(t, base+"/api/facts?keys=person.may&object=payments|publish", http.StatusOK, &q)
	if len(q.Facts) != 1 || !q.Facts[0].Known || q.Facts[0].Rows[0] != facts.MayOf(facts.Caller{Mode: "shared", Teams: []string{"payments"}}, "payments", "publish").Encode() {
		t.Errorf("person.may = %+v", q.Facts)
	}
}

// TestFactsDeliveryNowReadTheRoutes is R11-01 (RC12): Moving now counts the
// changes the environments answer moves and does not hold, and Waiting the
// changes the inbox (every page of its errored changes and what the caller
// asked for) and the held and blocked step evaluations list, a Stage an
// errored change already stands for once; a read that fails answers an error.
func TestFactsDeliveryNowReadTheRoutes(t *testing.T) {
	base := liveFactsHost(t, false, 1)
	var env struct {
		Moving []MovingChange `json:"moving"`
	}
	getJSON(t, base+"/api/delivery/environments", http.StatusOK, &env)
	moving := 0
	for _, m := range env.Moving {
		if m.State != "waiting" {
			moving++
		}
	}
	var a facts.Answer
	getJSON(t, base+"/api/facts?keys=delivery.moving", http.StatusOK, &a)
	if moving == 0 || a.Facts[0].Total != moving || a.Facts[0].Unit != "change" {
		t.Errorf("delivery.moving = %+v over %d moving changes", a.Facts[0], moving)
	}
	gi, gs, gd := factInbox, factStepsRead, factDrafts
	defer func() { factInbox, factStepsRead, factDrafts = gi, gs, gd }()
	// the caller's drafts someone else must review, every page of them: one by ana that ana may not publish counts
	factDrafts = func(_ *Server, _ context.Context, _ BlockDrafts, in *blockDraftsInput) (*blockDraftsOutput, error) {
		out := &blockDraftsOutput{}
		if in.Cursor == "" {
			out.Body.Drafts, out.Body.NextCursor = []BlockDraftView{{ID: "d1", Author: "ana", NotPublishable: "you planned it yourself"}, {ID: "d2", Author: "bo", NotPublishable: "x"}}, "c"
		} else {
			out.Body.Drafts = []BlockDraftView{{ID: "d3", Author: "ana"}}
		}
		return out, nil
	}
	factInbox = func(_ *Server, _ context.Context, in *inboxInput) (*inboxOutput, error) {
		out := &inboxOutput{}
		if in.Errored == 0 {
			next := 1
			out.Body.Errored, out.Body.ErroredPage.NextOffset = []InboxItem{{Namespace: "payments-staging", Name: "e-1", Stage: "payments-staging", Service: "payments"}}, &next
			out.Body.Asked = []InboxItem{{Namespace: "ns", Name: "asked", Stage: "st"}}
		} else {
			// a failed change the caller only reads is the To do's of whoever may act on it, never this caller's Waiting
			out.Body.Errored = []InboxItem{{Namespace: "ns", Name: "e-2", Stage: "other"}, {Namespace: "ns", Name: "ro", Stage: "ro", ReadOnly: true}}
			out.Body.Asked = []InboxItem{{Namespace: "ns", Name: "asked"}} // the same list on every page: read once
		}
		return out, nil
	}
	factStepsRead = func(_ *Server, _ context.Context, in *stepsInput) (*stepsOutput, error) {
		out := &stepsOutput{}
		if in.Held {
			out.Body.Steps = []StepEvaluation{{Namespace: "payments-staging", Stage: "payments-staging", Service: "payments", Environment: "staging", Condition: "frozen", Held: true},
				{Namespace: "ns", Stage: "paused-one", Service: "orders", Environment: "staging", Condition: "paused", Held: true}}
		} else {
			out.Body.Steps = []StepEvaluation{{Namespace: "ns", Stage: "refused", Service: "orders", Environment: "production", Gates: []StepGateResult{{Type: "impact", Result: "fail"}}}}
		}
		return out, nil
	}
	var w facts.Answer
	getJSON(t, base+"/api/facts?keys=delivery.waiting", http.StatusOK, &w)
	if want := "ns/asked payments-staging/e-1 ns/e-2 paused:ns/paused-one blocked:ns/refused draft:d1"; strings.Join(w.Facts[0].Rows, " ") != want || w.Facts[0].Unit != "change" {
		t.Errorf("delivery.waiting = %v, want %s", w.Facts[0].Rows, want)
	}
	getJSON(t, base+"/api/facts?keys=delivery.waiting&env=production", http.StatusOK, &w)
	if slices.Contains(w.Facts[0].Rows, "payments-staging/e-1") {
		t.Errorf("an errored change is placed in its Stage's environment, never in every one: %v", w.Facts[0].Rows)
	}
	factsWaitingFailingReads(t, base)
}

// factsWaitingFailingReads: Waiting over failing drafts, steps, inbox or delivery is an error, never a figure
// (TestFactsDeliveryNowReadTheRoutes, which restores the readers).
func factsWaitingFailingReads(t *testing.T, base string) {
	t.Helper()
	boom := errors.New("down")
	factDrafts = func(*Server, context.Context, BlockDrafts, *blockDraftsInput) (*blockDraftsOutput, error) {
		return nil, boom
	}
	if code, _ := call(t, http.MethodGet, base+"/api/facts?keys=delivery.waiting", nil); code < 400 {
		t.Errorf("waiting over failing drafts answered %d", code)
	}
	factStepsRead = func(*Server, context.Context, *stepsInput) (*stepsOutput, error) { return nil, boom }
	if code, _ := call(t, http.MethodGet, base+"/api/facts?keys=delivery.waiting", nil); code < 400 {
		t.Errorf("waiting over failing steps answered %d", code)
	}
	factInbox = func(*Server, context.Context, *inboxInput) (*inboxOutput, error) { return nil, boom }
	if code, _ := call(t, http.MethodGet, base+"/api/facts?keys=delivery.waiting", nil); code < 400 {
		t.Errorf("waiting over a failing inbox answered %d", code)
	}
	broken := liveFactsHost(t, true, 1)
	if code, _ := call(t, http.MethodGet, broken+"/api/facts?keys=delivery.waiting", nil); code < 400 {
		t.Errorf("waiting over a failing delivery answered %d", code)
	}
}

// TestFactsPersonMayConfiguredAgentGroup (SEC-C2-AGENT-03): a caller in the
// installation's configured agentGroups (an OIDC agent) is an agent to
// person.may, even when it is in the owning team's group.
func TestFactsPersonMayConfiguredAgentGroup(t *testing.T) {
	f := &fakeDelivery{policy: &delivery.ClassPolicy{AgentGroups: []string{"ai-agents"}}}
	b := mapServer(t, Options{Fleet: ownedFleet(t), Auth: (&authed{state: AuthState{SignedIn: true, User: "bot@acme.io", Groups: []string{"ai-agents", "payments"}}}).auth(false, true),
		Delivery: func(*http.Request) (DeliveryAPI, error) { return f, nil }})
	var q facts.Answer
	getJSON(t, b+"/api/facts?keys=person.may&object=payments|publish", http.StatusOK, &q)
	want := facts.MayOf(facts.Caller{Mode: "shared", Agent: true, Teams: []string{"payments"}}, "payments", "publish")
	if len(q.Facts) != 1 || !q.Facts[0].Known || q.Facts[0].Rows[0] != want.Encode() || want.Allowed {
		t.Errorf("person.may for a configured agent group = %+v, want %+v", q.Facts, want)
	}
}

// TestFactsReadEachLiveSourceOnce (SEC-C2-WEB-02): keys backed by one
// Stage read do one environments read, a repeated key is refused (sec-c
// SEC-C3-WEB-01) and a request for more than facts.MaxKeys keys is refused
// before any read.
func TestFactsReadEachLiveSourceOnce(t *testing.T) {
	ge := factEnvironments
	defer func() { factEnvironments = ge }()
	var reads atomic.Int32
	factEnvironments = func(*Server, context.Context, *environmentsInput) (*environmentsOutput, error) {
		reads.Add(1)
		out := &environmentsOutput{}
		out.Body.Environments = []EnvironmentRow{{Service: "payments", Environment: "production", Offers: []delivery.Offer{{Action: "promote", Available: true}}}}
		return out, nil
	}
	base := liveFactsHost(t, false, 1)
	var a facts.Answer
	getJSON(t, base+"/api/facts?keys=person.actions,person.refused&object=payments/production", http.StatusOK, &a)
	if len(a.Facts) != 2 || reads.Load() != 1 {
		t.Fatalf("2 Stage keys answered %d facts over %d environments reads, want 2 over 1", len(a.Facts), reads.Load())
	}
	if code, _ := call(t, http.MethodGet, base+"/api/facts?keys="+strings.Repeat("person.actions,", 50)+"person.refused&object=payments/production", nil); code != http.StatusUnprocessableEntity {
		t.Fatalf("a repeated key answered %d, want 422", code)
	}
	if _, err := facts.Many(facts.Input{}, slices.Repeat([]string{"services"}, facts.MaxKeys+1), facts.Scope{}, 0, -1); err == nil {
		t.Fatal("more than MaxKeys keys were answered")
	}
}

// TestFactAutonomyOf (R17-12): agents.autonomy reads one service's Stages and their levels through the autonomy read,
// and a read that fails is an error.
func TestFactAutonomyOf(t *testing.T) {
	was := factAutonomy
	t.Cleanup(func() { factAutonomy = was })
	factAutonomy = func(_ *Server, _ context.Context, in *autonomyInput) (*autonomyOutput, error) {
		out := &autonomyOutput{}
		out.Body.Stages = []AutonomyStage{{Service: in.Service, Environment: "prod", Level: "advise"}}
		return out, nil
	}
	var l facts.Live
	(&Server{}).liveDelivery(context.Background(), nil, &l)
	if got, err := l.Autonomy("pay-agent"); err != nil || len(got) != 1 || got[0] != (facts.StageLevel{Environment: "prod", Level: "advise"}) {
		t.Fatalf("Autonomy = %+v %v", got, err)
	}
	factAutonomy = func(*Server, context.Context, *autonomyInput) (*autonomyOutput, error) {
		return nil, errors.New("down")
	}
	if _, err := (&Server{}).factAutonomyOf(context.Background(), "pay-agent"); err == nil {
		t.Error("a failed autonomy read is no answer")
	}
}
