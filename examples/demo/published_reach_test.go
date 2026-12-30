package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/auditlog"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// reachDemo is the tab's dashboard as main_wasm.go wires it (newTab), signed
// in as alice, with the adapter's turn on a request run at once.
func reachDemo(t *testing.T) (http.Handler, *storyWorld) {
	t.Helper()
	_, h, w := reachDemoWith(t, nil)
	return h, w
}

// reachDemoWith is reachDemo with with's options on top, and its dashboard server.
func reachDemoWith(t *testing.T, with func(*dashboard.Options, *storyWorld)) (*dashboard.Server, http.Handler, *storyWorld) {
	t.Helper()
	w := testStoryWorld(t)
	f := w.fold
	tab := newTab(f, w, w.delivery, func(err error) { t.Error(err) })
	tab.onRequest = func(rev fleet.RawRevision, c block.Change) {
		if f.ask(rev, c) { // a service with Stages turns Ready as the promoter delivers it
			return
		}
		f.ready = requestTurn(f.ready, requestReady(f.cur.Load(), rev, c, demoNow()))
		if err := f.fold(); err != nil {
			t.Fatal(err)
		}
	}
	k := demoTabKernel(f.byRef, f.cur.Load, tab)
	state := func(*http.Request) dashboard.AuthState {
		return dashboard.AuthState{SignedIn: true, CSRF: "browser-demo", Method: "oidc", User: story.Alice.User}
	}
	alice := func(*http.Request) string { return story.Alice.User }
	creator := newDemoCreator(alice)
	creator.tab = tab
	opts := dashboard.Options{Fleet: func(context.Context) (*fleet.Query, error) { return f.cur.Load(), nil }, Auth: &dashboard.Auth{Login: true, State: state},
		Audit: w.audit.reader, Blocks: k, BlockWrites: demoBlockWriter{k: k, who: alice, tab: tab}, CreateService: creator}
	if with != nil {
		with(&opts, w)
	}
	if opts.Now != nil {
		// one clock for the dashboard and its delivery: a dashboard pinned to its fleet's instant (demoNow, when the
		// package loaded) judges the promoter's heartbeat at that instant, so a delivery stamping it on the wall clock
		// renewed its Lease in the future once the package had run 5 s, and every Stage read paused (the facts read
		// before and after that edge disagreed: alone at random, always after the x1000 scale walk)
		w.delivery.now = opts.Now
	}
	srv, h := demoDashboard(opts)
	return srv, h, w
}

// TestReachDemoKeepsOneClock: a dashboard pinned to an instant an hour before the wall clock (a package run that long
// past its load, where demoNow sits) reads its delivery's Stages as one pinned to the wall clock does: the promoter's
// heartbeat is the dashboard's own instant, never one from its future that pauses every Stage.
func TestReachDemoKeepsOneClock(t *testing.T) {
	paused := func(at time.Time) int {
		_, h, _ := reachDemoWith(t, func(o *dashboard.Options, w *storyWorld) {
			w.delivery.wire(o)
			o.Now = func() time.Time { return at }
		})
		var a facts.Answer
		if code := call(t, h, "GET", "/api/facts?keys=stages.paused", "", &a); code != 200 || len(a.Facts) != 1 || !a.Facts[0].Known {
			t.Fatalf("stages.paused at %v: %d %+v", at, code, a)
		}
		return a.Facts[0].Total
	}
	now := time.Now()
	if wall, past := paused(now), paused(now.Add(-time.Hour)); wall != past || wall == 0 {
		t.Errorf("an hour back the dashboard reads %v Stages paused, %v on the wall clock", past, wall)
	}
}

// getJSON reads path through h into out.
func getJSON(t *testing.T, h http.Handler, path string, out any) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
		t.Fatal(err)
	}
}

// offeringChange is the change the service builder draws when a person
// adds offering to svc: the offering's consume snippet, as configuration
// offering.
func offeringChange(t *testing.T, q *fleet.Query, svc, offering string) dashboard.BlockChangeInput {
	t.Helper()
	d, err := q.EntityDetail(fleet.KindOffering, offering)
	if err != nil || d.Offering == nil || len(d.Offering.Providers.Items) == 0 || d.Offering.Providers.Items[0].Consume == nil {
		t.Fatalf("%s: no consume snippet: %v", offering, err)
	}
	e := d.Offering.Providers.Items[0].Consume.Entries
	edit := map[string]any{}
	if e.Dependency != nil {
		edit["add_dependencies"] = []any{map[string]any{"name": e.Dependency.Name, "ref": e.Dependency.Ref, "required": true, "compatibility": e.Dependency.Compatibility}}
	}
	var cfgs []any
	for _, c := range e.Configurations {
		cfgs = append(cfgs, map[string]any{"name": offering, "ref": c.Ref, "required": true})
	}
	edit["add_configuration_refs"] = cfgs
	return dashboard.BlockChangeInput{Kind: "service", Name: svc, Edit: edit, Origin: "canvas"}
}

// publishChange plans and publishes change through h as Review and publish
// does, and answers the version published.
func publishChange(t *testing.T, h http.Handler, change dashboard.BlockChangeInput) string {
	t.Helper()
	var plan struct {
		IntentDigest string `json:"intentDigest"`
	}
	post(t, h, "/api/block/plan", change, &plan)
	var out dashboard.BlockPublishedSet
	post(t, h, "/api/block/publish/set", dashboard.BlockPublishSetInput{Changes: []dashboard.BlockPublishInput{{BlockChangeInput: change, IntentDigest: plan.IntentDigest}}}, &out)
	if len(out.Steps) != 1 || out.Steps[0].Status != "published" {
		t.Fatalf("publish %+v", out)
	}
	return block.ParseRef(out.Steps[0].Ref).Version
}

// serviceDetail is GET /api/fleet/entities/service of svc through h.
func serviceDetail(t *testing.T, h http.Handler, svc string) fleet.ServiceDetailData {
	t.Helper()
	var d struct {
		Service fleet.ServiceDetailData `json:"service"`
	}
	getJSON(t, h, "/api/fleet/entities/service?key="+url.QueryEscape(svc), &d)
	return d.Service
}

// TestDemoPublishReachesTheServicePage (cold test 2, B1 and B2): a database
// a person publishes from the builder is in the revision the service page
// builds its sections from (the newest published), next to the versions
// that run, and the publish is in the Audit log.
func TestDemoPublishReachesTheServicePage(t *testing.T) {
	const svc = "payments-webhooks"
	h, w := reachDemo(t)
	before := serviceDetail(t, h, svc)
	v := publishChange(t, h, offeringChange(t, w.fold.cur.Load(), svc, "postgresql"))
	after := serviceDetail(t, h, svc)
	if after.PublishedRevision == nil || after.PublishedRevision.Version != v {
		t.Fatalf("the service page reads %+v, want the published %s", after.PublishedRevision, v)
	}
	if after.CurrentRevision == nil || before.CurrentRevision == nil || after.CurrentRevision.Version != before.CurrentRevision.Version {
		t.Errorf("what runs moved with a publish nobody delivered: %+v, was %+v", after.CurrentRevision, before.CurrentRevision)
	}
	var rev struct {
		Revision struct {
			Configurations struct {
				Items []struct {
					Name string `json:"name"`
				} `json:"items"`
			} `json:"configurations"`
		} `json:"revision"`
	}
	getJSON(t, h, "/api/fleet/entities/revision?key="+url.QueryEscape(after.PublishedRevision.Key), &rev)
	found := false
	for _, c := range rev.Revision.Configurations.Items {
		found = found || c.Name == "postgresql"
	}
	if !found {
		t.Errorf("the published revision holds no postgresql: %+v", rev.Revision.Configurations.Items)
	}
	if n := audited(t, h, svc, v); n != 1 {
		t.Errorf("the Audit log holds %d publishes of %s %s, want 1", n, svc, v)
	}
	// Changes' Just landed reads the feed
	var feed dashboard.FeedAnswer
	getJSON(t, h, "/api/fleet/feed?type=publish", &feed)
	if !slices.ContainsFunc(feed.Events, func(e dashboard.FeedEvent) bool { return e.Entity.Label == svc+" "+v }) {
		t.Errorf("the feed holds no publish of %s %s: %+v", svc, v, feed.Events)
	}
}

// audited counts the Audit log's publishes of svc at version v, read through h.
func audited(t *testing.T, h http.Handler, svc, v string) int {
	t.Helper()
	var page auditlog.Page
	getJSON(t, h, "/api/audit?object="+svc+"&action=published", &page)
	n := 0
	for _, e := range page.Events {
		if slices.Contains(e.Tags, v) {
			n++
		}
	}
	return n
}

// TestDemoPublishFromThePreview (cold test 2, B2): publishing what a preview
// runs takes the one publish path: it publishes the service's next version,
// which the service page reads, and records it in the Audit log, and the
// discard that follows leaves that version the newest published.
func TestDemoPublishFromThePreview(t *testing.T) {
	const svc = "payments-webhooks"
	h, w := reachDemo(t)
	change := offeringChange(t, w.fold.cur.Load(), svc, "cache")
	var plan struct {
		IntentDigest string `json:"intentDigest"`
	}
	post(t, h, "/api/block/plan", change, &plan)
	in := []dashboard.BlockPublishInput{{BlockChangeInput: change, IntentDigest: plan.IntentDigest}}
	var pv block.Preview
	post(t, h, "/api/block/preview", dashboard.BlockPreviewInput{Changes: in}, &pv)
	var out dashboard.BlockPublishedSet
	post(t, h, "/api/block/publish/set", dashboard.BlockPublishSetInput{Changes: in, ChangeSet: pv.ChangeSet}, &out)
	if len(out.Steps) != 1 || out.Steps[0].Status != "published" {
		t.Fatalf("publish from the preview %+v", out)
	}
	v := block.ParseRef(out.Steps[0].Ref).Version
	if _, preview := block.PreviewOf(v); preview {
		t.Fatalf("publishing from the preview published the preview's %s", v)
	}
	var gone dashboard.BlockPublishedSet
	post(t, h, "/api/block/preview/discard", dashboard.BlockPreviewDiscardInput{Refs: []string{pv.Steps[0].Ref}, ChangeSet: pv.ChangeSet}, &gone)
	if d := serviceDetail(t, h, svc); d.PublishedRevision == nil || d.PublishedRevision.Version != v {
		t.Fatalf("the service page reads %+v, want the published %s", d.PublishedRevision, v)
	}
	if n := audited(t, h, svc, v); n != 1 {
		t.Errorf("the Audit log holds %d publishes of %s %s, want 1", n, svc, v)
	}
}

// TestDemoGoldenPathServiceIsFound (cold test 2, B3): a service a person
// creates from a golden path is in the fleet as soon as it is published, so
// search finds it and its page reads 0.1.0, and the Audit log records it.
func TestDemoGoldenPathServiceIsFound(t *testing.T) {
	h, _ := reachDemo(t)
	in := dashboard.CreateServiceInput{Path: httpServicePath, Name: "payments-notifier", Owner: "payments", Namespace: "team-payments"}
	var plan dashboard.CreateServiceAnswer
	post(t, h, "/api/fleet/services", in, &plan)
	if plan.Plan == nil {
		t.Fatalf("plan %+v", plan)
	}
	in.IntentDigest = plan.Plan.IntentDigest
	var signed dashboard.CreateServiceAcceptAnswer
	post(t, h, "/api/fleet/services/accept", dashboard.CreateServiceAcceptInput{CreateServiceInput: in, Mode: "sign"}, &signed)
	if !signed.Signed || signed.Tag != "0.1.0" {
		t.Fatalf("signed %+v", signed)
	}
	var found struct {
		Entities []struct {
			Label          string `json:"label"`
			Owner          string `json:"owner"`
			BusinessDomain string `json:"businessDomain"`
			Targets        int    `json:"targets"`
		} `json:"entities"`
	}
	getJSON(t, h, "/api/fleet/entities?kinds=service&text=payments-notifier", &found)
	if len(found.Entities) == 0 || found.Entities[0].Label != "payments-notifier" {
		t.Fatalf("search finds %+v", found.Entities)
	}
	if d := serviceDetail(t, h, "payments-notifier"); d.PublishedRevision == nil || d.PublishedRevision.Version != "0.1.0" {
		t.Errorf("its page reads %+v", d.PublishedRevision)
	}
	if n := audited(t, h, "payments-notifier", "0.1.0"); n != 1 {
		t.Errorf("the Audit log holds %d publishes of payments-notifier 0.1.0, want 1", n)
	}
}

// TestDemoRouteReachesBothServices (cold test 2, B1 and C8): a route a
// person publishes through edge-gateway reaches the gateway, whose owner
// accepts nothing, and the gateway's page lists the route behind it.
func TestDemoRouteReachesBothServices(t *testing.T) {
	const svc = "payments-webhooks"
	h, w := reachDemo(t)
	// test and prod share a cluster, so each serves a host of its own (R16-08), as the builder writes it
	change := dashboard.BlockChangeInput{Kind: "service", Name: svc, Origin: "canvas", Edit: withHostPerEnvironment(map[string]any{"add_configuration_refs": []any{
		map[string]any{"name": "http-route-edge-gateway-api", "ref": routeRef(t, w.fold.cur.Load()), "required": true,
			"values": map[string]any{"host": svc + ".edge-gateway", "visibility": "public", "gateway": "edge-gateway", "interface": "api"}}}},
		"http-route-edge-gateway-api", svc+".edge-gateway", svc+"-prod.edge-gateway")}
	var plan dashboard.BlockPlan
	post(t, h, "/api/block/plan", change, &plan)
	// the plan pins the gateway and asks no second person: its owner does not accept a route (pkg/block/gateway.go)
	if len(plan.Impact) != 1 || plan.Impact[0].Service != "edge-gateway" || len(plan.NeedsPerson) > 0 {
		t.Fatalf("the plan reaches %+v and needs %v", plan.Impact, plan.NeedsPerson)
	}
	publishChange(t, h, change)
	gw := serviceDetail(t, h, "edge-gateway")
	found := false
	for _, r := range gw.RoutesBehind {
		found = found || (r.Service == svc && r.Configuration == "http-route-edge-gateway-api")
	}
	if !found {
		t.Errorf("edge-gateway lists no route of %s: %+v", svc, gw.RoutesBehind)
	}
}

// TestDemoCreatedServiceLandsInItsTeamsDomain (cold test 2, B3): a service
// team payments creates from a golden path declares the domain the team's
// services declare, so Home's payments count grows by one at the publish.
func TestDemoCreatedServiceLandsInItsTeamsDomain(t *testing.T) {
	h, w := reachDemo(t)
	inPayments := func() int {
		l, err := w.fold.cur.Load().Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindService}, BusinessDomain: "payments"})
		if err != nil {
			t.Fatal(err)
		}
		return l.Total
	}
	before := inPayments()
	in := dashboard.CreateServiceInput{Path: httpServicePath, Name: "payments-notifier2", Owner: "payments", Namespace: "payments"}
	var ans dashboard.CreateServiceAnswer
	post(t, h, "/api/fleet/services", in, &ans)
	if ans.Plan == nil || !strings.Contains(ans.Plan.Contract.Text, "  domain: payments\n") || !strings.Contains(ans.Plan.InitCLI, "--domain payments") {
		t.Fatalf("plan = %+v refusal %+v %+v", ans.Plan, ans.Refusal, ans.Refusals)
	}
	in.IntentDigest = ans.Plan.IntentDigest
	var signed dashboard.CreateServiceAcceptAnswer
	post(t, h, "/api/fleet/services/accept", dashboard.CreateServiceAcceptInput{CreateServiceInput: in, Mode: "sign"}, &signed)
	if !signed.Signed {
		t.Fatalf("signed = %+v", signed)
	}
	if got := inPayments(); got != before+1 {
		t.Errorf("payments holds %d services after the publish, want %d", got, before+1)
	}
}

// releaseDemoAsked is releaseDemo with prod of payments-webhooks asking a
// person to approve every promote.
func releaseDemoAsked(t *testing.T) (http.Handler, *storyWorld) {
	t.Helper()
	h, w := releaseDemo(t, delivery.LevelAutonomous)
	w.delivery.stage(story.Prod, "payments-webhooks").Spec.Approval.Always = true
	return h, w
}

// releaseDemo is reachDemo with the organization's Stages, alice signed in
// to the promoter, and prod of payments-webhooks at level (its test Stage
// takes everything on its own).
func releaseDemo(t *testing.T, level delivery.Level) (http.Handler, *storyWorld) {
	t.Helper()
	h, w := reachDemo(t)
	d := w.delivery
	d.orgDelivery(time.Now())
	for env, l := range map[string]delivery.Level{story.Test: delivery.LevelAutonomous, story.Prod: level} {
		st := d.stage(env, "payments-webhooks")
		st.Status.Level, st.Spec.Approval.Always = l, false // the organization's asks a person in both (orgDelivery)
	}
	if err := d.SetPersona("alice", true); err != nil {
		t.Fatal(err)
	}
	return h, w
}

// runs is the version the Stage of svc in env runs.
func runs(t *testing.T, d *demoDelivery, env, svc string) string {
	t.Helper()
	st := d.stage(env, svc)
	r := d.Describe(t.Context(), st, st.Status.Pointer)
	if r.Bundle == nil || r.Bundle.Contract == nil {
		return st.Status.Pointer
	}
	return r.Bundle.Contract.Service.Version
}

// heldFor are the promotes held for a person on the Stage of svc in env.
func heldFor(d *demoDelivery, env, svc string) []*delivery.OperationObject {
	var out []*delivery.OperationObject
	for _, o := range d.ops {
		if o.Metadata.Namespace == env && o.Spec.Stage == svc && o.Spec.Type == delivery.TypePromote && o.Status.Phase == delivery.PhaseHeld {
			out = append(out, o)
		}
	}
	return out
}

// TestDemoPublishMovesOnItsOwn (cold test 3 B2): a version a person
// publishes from the builder is the promoter's candidate: on Stages that
// take everything on their own it moves through test, then prod, and
// replaces the older version that waited at prod; the registry watch lists
// it, so Delivery's Published names it.
func TestDemoPublishMovesOnItsOwn(t *testing.T) {
	const svc = "payments-webhooks"
	h, w := releaseDemo(t, delivery.LevelAutonomous)
	d := w.delivery
	// what the Stages report is what the promoter does: both take a new version on their own
	if got := takesOf(d, svc); got[story.Test] != "own" || got[story.Prod] != "own" {
		t.Fatalf("the Stages report %v, want own in test and prod (they move it on their own)", got)
	}
	v := publishChange(t, h, offeringChange(t, w.fold.cur.Load(), svc, "postgresql"))
	if got := runs(t, d, story.Test, svc); got != v {
		t.Errorf("test runs %s, want the published %s", got, v)
	}
	if got := runs(t, d, story.Prod, svc); got != v {
		t.Errorf("prod runs %s, want the published %s", got, v)
	}
	if held := heldFor(d, story.Prod, svc); len(held) != 0 {
		t.Errorf("prod still holds %d older promotes", len(held))
	}
	// what runs follows the Stages: the service page reads the published version as the one that runs
	if cur := serviceDetail(t, h, svc).CurrentRevision; cur == nil || cur.Version != v {
		t.Errorf("the service page reads %+v as running, want the delivered %s", cur, v)
	}
	if !slices.Contains(d.stage(story.Test, svc).Status.Published, d.stage(story.Test, svc).Status.Pointer) {
		t.Errorf("the registry watch lists no %s: %v", v, d.stage(story.Test, svc).Status.Published)
	}
}

// takesOf is what each Stage of svc reports it does with a new version,
// by environment: StageRow.takes, through delivery.RowOf, the row every
// Delivery read serves and the builder's Review words (deliverWords).
func takesOf(d *demoDelivery, svc string) map[string]string {
	out := map[string]string{}
	for _, env := range []string{story.Test, story.Prod} {
		out[env] = delivery.RowOf(*d.stage(env, svc), delivery.RowInput{}).Takes
	}
	return out
}

// TestDemoPublishWaitsForAPersonWhereAsked (cold test 3 B2): on a Stage
// that asks a person to approve every promote, the promoter raises the
// published version's promote and its plan (delivery.PlanFor) holds it, asked
// of the service's team; one approval delivers it.
func TestDemoPublishWaitsForAPersonWhereAsked(t *testing.T) {
	const svc = "payments-webhooks"
	h, w := releaseDemoAsked(t)
	d := w.delivery
	if got := takesOf(d, svc); got[story.Test] != "own" || got[story.Prod] != "person" {
		t.Fatalf("the Stages report %v, want own in test and person in prod, as the promoter acts below", got)
	}
	v := publishChange(t, h, offeringChange(t, w.fold.cur.Load(), svc, "postgresql"))
	if got := runs(t, d, story.Test, svc); got != v {
		t.Errorf("test runs %s, want the published %s", got, v)
	}
	held := heldFor(d, story.Prod, svc)
	if len(held) != 1 || held[0].Spec.Params.To != d.stage(story.Test, svc).Status.Pointer ||
		held[0].Status.Plan == nil || !slices.Equal(held[0].Status.Plan.Floor.Owners, []string{"payments"}) {
		t.Fatalf("prod holds %+v, want one promote of %s asked of payments", held, v)
	}
	if _, err := d.Approve(t.Context(), story.Prod, held[0].Metadata.Name, delivery.Approve, "", nil); err != nil {
		t.Fatal(err)
	}
	if got := runs(t, d, story.Prod, svc); got != v {
		t.Errorf("prod runs %s after the approval, want %s", got, v)
	}
	// R11-04 (RC06): the tab keeps no status of its own; the served status.perEnv (pkg/facts, the one function the
	// dashboard, pacto fleet facts and pacto_fleet_facts read) derives each environment's record from the registry,
	// the Stages the promoter moved and the targets the provider's reports moved
	read := demoHandler(dashboard.Options{Fleet: func(context.Context) (*fleet.Query, error) { return w.fold.cur.Load(), nil },
		Delivery: func(*http.Request) (dashboard.DeliveryAPI, error) { return d, nil }})
	get := func(path string, out any) { t.Helper(); getJSON(t, read, path, out) }
	st := served(t, get, "status.perEnv", url.Values{"object": {svc + "@" + v}})
	// approved is from approval records only (R11-04): prod's promote a person approved reads OK, test's, which the
	// Stage's level let go on its own with nobody asked, reads Unknown (delivered never stands in for approved)
	want := map[string]bool{
		story.Test + ": published=OK approved=Unknown delivered=OK observed=OK": true,
		story.Prod + ": published=OK approved=OK delivered=OK observed=OK":      true,
	}
	for _, r := range st.Rows {
		k, _, _ := strings.Cut(r, " conformant=")
		delete(want, k)
	}
	if !st.Known || len(want) > 0 {
		t.Errorf("status.perEnv of %s@%s is %+v, missing %v", svc, v, st, want)
	}
	if got := w.fold.running()[story.Prod+"/"+svc]; w.fold.byRef[got] == nil || w.fold.byRef[got].Contract.Service.Version != v {
		t.Errorf("the provider reports prod's targets run %q, want %s", got, v)
	}
}

// TestDemoOrgPublishWaitsInTestForAPerson (cold tests 16 C2, 17 B1 B2): on
// the organization's own Stages (no level forced), payments-webhooks asks a
// person in test, so a version published from the builder is raised there as
// a held promote, the decision Delivery's To do lists; a Stage that advises
// would raise nothing and the version would wait unseen.
func TestDemoOrgPublishWaitsInTestForAPerson(t *testing.T) {
	const svc = "payments-webhooks"
	h, w := reachDemo(t)
	d := w.delivery
	d.orgDelivery(time.Now())
	if err := d.SetPersona("alice", true); err != nil {
		t.Fatal(err)
	}
	publishChange(t, h, offeringChange(t, w.fold.cur.Load(), svc, "postgresql"))
	if held := heldFor(d, story.Test, svc); len(held) != 1 {
		t.Fatalf("test holds %d promotes of %s after the publish, want 1 for a person", len(held), svc)
	}
}

// TestDemoApprovalSurvivesTheReplay (cold test 3 B2 follow-up): boot.js
// replays the browser's writes into a new engine; while it does, the
// promoter takes its steps at once, so a promote it held after the publish
// is there, under the same name, when the person's approval of it replays.
func TestDemoApprovalSurvivesTheReplay(t *testing.T) {
	const svc = "payments-webhooks"
	var queued []func()
	run := func(replay bool) (string, string) {
		h, w := releaseDemoAsked(t)
		d := w.delivery
		d.later = func(f func()) { queued = append(queued, f) } // the tab: each step waits for its timer
		d.Replaying(replay)
		v := publishChange(t, h, offeringChange(t, w.fold.cur.Load(), svc, "postgresql"))
		d.Replaying(false)
		for _, o := range heldFor(d, story.Prod, svc) {
			if o.Spec.Params.To == d.stage(story.Test, svc).Status.Pointer && runs(t, d, story.Test, svc) == v { // the published version's
				return v, o.Metadata.Name
			}
		}
		return v, ""
	}
	if _, name := run(false); name != "" {
		t.Fatalf("outside a replay prod held %s at once: the steps must wait", name)
	}
	v, name := run(true)
	if name == "" {
		t.Fatalf("after the replayed publish of %s, prod holds no promote for the replayed approval to find", v)
	}
	_, again := run(true)
	if again != name {
		t.Errorf("the held promote is %s in one engine and %s in the next: the replayed approval names one of them", name, again)
	}
}

// readyEnvs are the environments the adapter reported svc's postgresql Ready in.
func readyEnvs(w *storyWorld, svc string) []string {
	var out []string
	for _, r := range w.fold.ready {
		if r.Service == svc && r.Name == "postgresql" && r.Phase == "Ready" && !slices.Contains(out, r.Environment) {
			out = append(out, r.Environment)
		}
	}
	slices.Sort(out)
	return out
}

// TestDemoRequestReadyFollowsDelivery (cold test 3 C3): what a request adds
// is Ready in an environment only once the revision that adds it is
// delivered there: nothing before the promoter moves it, test once test
// runs it, prod once a person delivered it to prod.
func TestDemoRequestReadyFollowsDelivery(t *testing.T) {
	const svc = "payments-webhooks"
	h, w := releaseDemoAsked(t)
	d := w.delivery
	var queued []func()
	d.later = func(f func()) { queued = append(queued, f) }
	drain := func() {
		for len(queued) > 0 {
			f := queued[0]
			queued = queued[1:]
			f()
		}
	}
	v := publishChange(t, h, offeringChange(t, w.fold.cur.Load(), svc, "postgresql"))
	if got := readyEnvs(w, svc); len(got) != 0 {
		t.Fatalf("%s is delivered nowhere yet, and its database reads Ready in %v", v, got)
	}
	drain()
	if got := readyEnvs(w, svc); !slices.Equal(got, []string{story.Test}) {
		t.Fatalf("test runs %s, prod waits for a person: Ready in %v, want test only", v, got)
	}
	var held string
	for _, o := range heldFor(d, story.Prod, svc) {
		if o.Spec.Params.To == d.stage(story.Test, svc).Status.Pointer {
			held = o.Metadata.Name
		}
	}
	if _, err := d.Approve(t.Context(), story.Prod, held, delivery.Approve, "", nil); err != nil {
		t.Fatal(err)
	}
	drain()
	if got := readyEnvs(w, svc); !slices.Equal(got, []string{story.Prod, story.Test}) {
		t.Errorf("prod runs %s too: Ready in %v, want prod and test", v, got)
	}
}

// TestDemoOwnerEditReachesEveryView (unified audit round 1, U03): an edit of a
// service a person publishes, such as a new owner, is its next revision, which
// the service page and the Audit log read; it is never a reference the tab
// answers without writing it.
func TestDemoOwnerEditReachesEveryView(t *testing.T) {
	const svc = "fee-calculator"
	h, _ := reachDemo(t)
	v := publishChange(t, h, dashboard.BlockChangeInput{Kind: string(block.KindService), Name: svc, Edit: map[string]any{"service.owner.team": "billing"}})
	after := serviceDetail(t, h, svc)
	if after.PublishedRevision == nil || after.PublishedRevision.Version != v {
		t.Fatalf("the service page reads %+v, want the published %s", after.PublishedRevision, v)
	}
	if n := audited(t, h, svc, v); n != 1 {
		t.Errorf("the Audit log holds %d publishes of %s %s, want 1", n, svc, v)
	}
}

// TestDemoTabKeepsWhatItDoesNotFold (U03): a publish of a kind the tab does
// not fold is kept as the newest block of its kind, so the block list reads
// it back.
func TestDemoTabKeepsWhatItDoesNotFold(t *testing.T) {
	tab := &tabPublished{}
	p := block.Plan{Change: block.Change{Kind: block.KindGoldenPath, Registry: "registry.example/gp/", Version: "1.0.0"}, Name: "springboot-service", Declarations: []byte("kind: golden-path\n")}
	ref := tab.keep(p, "alice@example.com")
	if ref.Repo != "registry.example/gp/springboot-service" || ref.Version != "1.0.0" || ref.Digest == "" {
		t.Errorf("ref %+v", ref)
	}
	got := tab.list(block.ListQuery{Kind: block.KindGoldenPath})
	if len(got) != 1 || got[0].Name != "springboot-service" || got[0].Provenance.Signer != "oidc:alice@example.com" {
		t.Errorf("the block list reads %+v", got)
	}
	if b, ok := tab.resolve(context.Background(), ref); !ok || b.Name != "springboot-service" {
		t.Errorf("resolve %v %+v", ok, b)
	}
	if r := (*tabPublished)(nil).keep(p, "x"); r.Repo != ref.Repo {
		t.Errorf("a nil tab answers %+v", r)
	}
	if r := tab.keep(block.Plan{Change: block.Change{Kind: block.KindOffering}, Name: "cache"}, "x"); r.Repo != demoProducerRegistry+"/cache" {
		t.Errorf("no registry answers %+v", r)
	}
}

// withHostPerEnvironment is edit with test and prod declared, each with its
// values file setting configuration cfg's host (testHost, prodHost): what the
// builder writes for a service whose environments share a cluster, where
// each serves a host of its own (R16-08).
func withHostPerEnvironment(edit map[string]any, cfg, testHost, prodHost string) map[string]any {
	edit["add_environments"] = []any{map[string]any{"name": "test", "file": "environments/test.yaml"}, map[string]any{"name": "prod", "file": "environments/prod.yaml"}}
	edit["set_environment_values"] = []any{map[string]any{"environment": "test", "configuration": cfg, "values": map[string]any{"host": testHost}},
		map[string]any{"environment": "prod", "configuration": cfg, "values": map[string]any{"host": prodHost}}}
	return edit
}
