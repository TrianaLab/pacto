package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/runrecord"
)

// previewService is the service the demo preview changes.
const previewService = "loyalty-service"

// previewDemo is the tab's dashboard over a story world's fleet with the
// writer and the adapter main_wasm.go wires, signed in as alice; adapter
// runs the adapter's turn at once. An extend's turn runs as it publishes,
// as main_wasm.go runs it (previewKept).
func previewDemo(t *testing.T) (h http.Handler, adapter func(), f *demoFolder, d *demoDelivery) {
	t.Helper()
	w := testStoryWorld(t)
	f, d = w.fold, w.delivery
	d.emitting = true
	var pending []fleet.RawRevision
	tab := &tabPublished{taken: w.delivery.versionsOf, onRevision: publishedTo(f, d), onPreview: func(r fleet.RawRevision) {
		if !previewKept(f.ready, r) {
			pending = append(pending, r)
			return
		}
		f.ready = previewTurn(f.ready, r, demoNow())
		if err := f.fold(); err != nil {
			t.Fatal(err)
		}
	}}
	k := demoTabKernel(f.byRef, f.cur.Load, tab)
	state := func(*http.Request) dashboard.AuthState {
		return dashboard.AuthState{SignedIn: true, CSRF: "browser-demo", Method: "oidc", User: story.Alice.User}
	}
	h = demoHandler(dashboard.Options{Fleet: func(context.Context) (*fleet.Query, error) { return f.cur.Load(), nil }, Auth: &dashboard.Auth{Login: true, State: state},
		Blocks: k, BlockWrites: demoBlockWriter{k: k, who: func(*http.Request) string { return story.Alice.User }, tab: tab}})
	return h, func() {
		for _, r := range pending {
			f.ready = previewTurn(f.ready, r, demoNow())
		}
		pending = nil
		if err := f.fold(); err != nil {
			t.Fatal(err)
		}
	}, f, d
}

// previewState is GET /api/block/preview/state of env through h: its
// status and answer.
func previewState(t *testing.T, h http.Handler, env string) (int, fleet.PreviewState) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/block/preview/state?environment="+env, nil))
	var st fleet.PreviewState
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	return rec.Code, st
}

// TestDemoPreview is the "Try a change before it ships" demo: a person
// previews loyalty-service with a route and a database; the preview
// revision folds at once and its boxes read unknown, then the adapter's
// turn makes the service and its database ready with the connection
// working, and the route opens the demo app page naming the service and
// the version that answers; an extend keeps every box ready and the
// countdown longer; a discard leaves nothing declaring the environment.
func TestDemoPreview(t *testing.T) {
	h, adapter, f, d := previewDemo(t)
	add := map[string]any{"add_configuration_refs": []any{
		map[string]any{"name": "web", "ref": routeRef(t, f.cur.Load()), "configuration": "provisioning", "required": true,
			"values": map[string]any{"host": "loyalty.apps.example.io", "visibility": "internal"}},
		map[string]any{"name": "points", "ref": "oci://ghcr.io/trianalab/pacto/postgresql:16.1.0@" + demoDigest(f.src, "postgresql", "16.1.0"), "required": true, "configuration": "provisioning", "values": map[string]any{"size": "small", "storageGi": 20}},
	}}
	change := dashboard.BlockChangeInput{Kind: "service", Name: previewService, Edit: add}
	digest := planDigest(t, h, change)
	pv := startPreview(t, h, change, digest)
	adapter()
	checkReadyPreview(t, h, pv)
	// the reviewed plan stays the same while the preview runs: it starts from the release, never the preview's prerelease
	if again := planDigest(t, h, change); again != digest {
		t.Fatalf("planned again during the preview: %s, want %s", again, digest)
	}
	// a link to the preview (a to-do) reads the revision it extends or discards, pinned to the same digest
	_, st := previewState(t, h, pv.Environment)
	if len(st.Refs) != 1 || st.Refs[0] != pv.Steps[0].Ref {
		t.Fatalf("refs %v, want the preview's %s", st.Refs, pv.Steps[0].Ref)
	}
	var out dashboard.BlockPublishedSet
	post(t, h, "/api/block/preview/discard", dashboard.BlockPreviewDiscardInput{Refs: []string{extendPreview(t, h, pv)}}, &out)
	adapter()
	if code, _ := previewState(t, h, pv.Environment); len(out.Steps) != 1 || code != http.StatusNotFound {
		t.Fatalf("discard %+v, then %d", out, code)
	}
	// the preview, its extend and its discard each wrote a publish record (R11-02, RC13)
	if published := previewPublished(d); len(published) != 3 || !strings.Contains(published[1], "-preview."+pv.ID+".1") {
		t.Errorf("publish records %v, want the preview, its extend and its discard", published)
	}
}

// startPreview previews change, planned as digest: one published preview revision, whose boxes read not ready yet,
// owned by alice with a countdown running.
func startPreview(t *testing.T, h http.Handler, change dashboard.BlockChangeInput, digest string) block.Preview {
	t.Helper()
	var pv block.Preview
	post(t, h, "/api/block/preview", dashboard.BlockPreviewInput{Changes: []dashboard.BlockPublishInput{{BlockChangeInput: change, IntentDigest: digest}}}, &pv)
	if len(pv.Steps) != 1 || pv.Steps[0].Status != block.StepPublished || !strings.Contains(pv.Steps[0].Ref, "-preview."+pv.ID) {
		t.Fatalf("preview %+v", pv)
	}
	if code, st := previewState(t, h, pv.Environment); code != http.StatusOK || st.Ready || st.TTLLeft == 0 || st.Owner != story.Alice.User || len(st.Boxes) != 3 {
		t.Fatalf("before the adapter: %d %+v", code, st)
	}
	return pv
}

// planDigest is the intent digest /api/block/plan answers for change.
func planDigest(t *testing.T, h http.Handler, change dashboard.BlockChangeInput) string {
	t.Helper()
	var plan struct {
		IntentDigest string `json:"intentDigest"`
	}
	post(t, h, "/api/block/plan", change, &plan)
	return plan.IntentDigest
}

// previewPublished is the new revision of each published run record of the preview service, in order.
func previewPublished(d *demoDelivery) []string {
	var published []string
	for _, e := range d.runs {
		if r := e.Record; r.Kind == runrecord.KindPublish && r.Service == previewService && r.Outcome == runrecord.OutcomePublished {
			published = append(published, r.NewRevision)
		}
	}
	return published
}

// extendPreview: an extend of preview pv publishes its next revision, every
// box keeps its state and the countdown grows to the new expires; it
// answers the extended revision's ref.
func extendPreview(t *testing.T, h http.Handler, pv block.Preview) string {
	t.Helper()
	_, before := previewState(t, h, pv.Environment)
	var x dashboard.BlockPreviewExtended
	post(t, h, "/api/block/preview/extend", dashboard.BlockPreviewExtendInput{Refs: []string{pv.Steps[0].Ref}, Minutes: 4320}, &x)
	if _, st := previewState(t, h, pv.Environment); len(x.Steps) != 1 || !strings.Contains(x.Steps[0].Ref, "-preview."+pv.ID+".1@") || st.Ready != before.Ready ||
		boxStates(st) != boxStates(before) || st.TTLLeft <= before.TTLLeft || st.Expires != x.Expires {
		t.Fatalf("extend %+v, then %+v (before %+v)", x, st, before)
	}
	return x.Steps[0].Ref
}

// boxStates is each box of st with its state, in order.
func boxStates(st fleet.PreviewState) string {
	var b strings.Builder
	for _, x := range st.Boxes {
		b.WriteString(x.Service + "/" + x.Configuration + "=" + x.State + " ")
	}
	return b.String()
}

// checkReadyPreview: once the adapter's turn ran, the service and its
// database read ready with the connection working, and the route opens the
// demo app page naming the service and the version that answers.
func checkReadyPreview(t *testing.T, h http.Handler, pv block.Preview) {
	t.Helper()
	_, st := previewState(t, h, pv.Environment)
	byName := map[string]fleet.PreviewBox{}
	for _, b := range st.Boxes {
		byName[b.Service+"/"+b.Configuration] = b
	}
	svc, db, web := byName[previewService+"/"], byName[previewService+"/points"], byName[previewService+"/web"]
	if svc.State != fleet.BoxReady || db.State != fleet.BoxReady || !strings.HasPrefix(web.URL, demoAppPage+"?") ||
		!strings.Contains(web.URL, "service="+previewService) || !strings.Contains(web.URL, "-preview."+pv.ID) {
		t.Fatalf("after the adapter: %+v", st)
	}
	for _, c := range st.Connections {
		if c.To == previewService+"/points" && (c.OK == nil || !*c.OK) {
			t.Errorf("connection %+v", c)
		}
	}
}

// TestDemoPreviewRefusals: a discard of a revision the tab does not hold
// is refused, and the state of an environment nothing declares is 404.
func TestDemoPreviewRefusals(t *testing.T) {
	p := demoServicePlanner{byRef: map[string]*contract.Bundle{}}
	pinned := block.Ref{Repo: "demo.pacto.local/x", Digest: "sha256:00"}
	if _, err := p.planPreview(context.Background(), block.Change{Kind: block.KindService, Name: "x", Preview: "ab", Start: &block.Start{Revision: &pinned}}); err == nil {
		t.Fatal("a discard of nothing")
	}
	h, _, _, _ := previewDemo(t)
	if code, _ := previewState(t, h, "preview-none"); code != http.StatusNotFound {
		t.Fatalf("%d", code)
	}
}

// routeRef is the pinned reference of the starter catalog's http-route
// offering, as the canvas's palette offers it.
func routeRef(t *testing.T, q *fleet.Query) string {
	t.Helper()
	for _, r := range q.SnapshotForSerialization().Revisions {
		if r.Contract != nil && r.Contract.Service.Name == "http-route" && r.Contract.Service.Offering == "http-route" {
			return r.ResolvedRef
		}
	}
	t.Fatal("no http-route offering")
	return ""
}

// TestDemoPreviewStaysOffTheServicePage: while a preview of loyalty-service
// runs a database, the service's page reads its released revision: no
// "points" data store, and the current revision is no preview's
// (cold test 1 C7).
func TestDemoPreviewStaysOffTheServicePage(t *testing.T) {
	h, adapter, f, _ := previewDemo(t)
	add := map[string]any{"add_configuration_refs": []any{map[string]any{"name": "points", "ref": "oci://ghcr.io/trianalab/pacto/postgresql:16.1.0@" + demoDigest(f.src, "postgresql", "16.1.0"),
		"required": true, "configuration": "provisioning", "values": map[string]any{"size": "small", "storageGi": 20}}}}
	change := dashboard.BlockChangeInput{Kind: "service", Name: previewService, Edit: add}
	var plan struct {
		IntentDigest string `json:"intentDigest"`
	}
	post(t, h, "/api/block/plan", change, &plan)
	var pv block.Preview
	post(t, h, "/api/block/preview", dashboard.BlockPreviewInput{Changes: []dashboard.BlockPublishInput{{BlockChangeInput: change, IntentDigest: plan.IntentDigest}}}, &pv)
	adapter()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/fleet/entities/service?key="+previewService, nil))
	var d fleet.EntityDetail
	if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil || d.Service == nil || d.Service.CurrentRevision == nil {
		t.Fatalf("detail %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(d.Service.CurrentRevision.Label, "-preview.") {
		t.Errorf("current revision %s is the preview's", d.Service.CurrentRevision.Label)
	}
	for _, c := range d.Service.Configurations.Items {
		if c.Name == "points" {
			t.Errorf("the preview's data store shows on the service page: %+v", c)
		}
	}
}

// TestDemoPreviewWaitReadsNoClock (cold test 10 B9): a preview a person
// asks for is ready demoReadyAfter later, a discard and a preview replayed
// into a new engine at once, whatever the engine's clock says: each load
// starts the tab's clock at the epoch again, so a wait measured against the
// write's time grew with every reload and the preview stayed starting.
func TestDemoPreviewWaitReadsNoClock(t *testing.T) {
	h, _, f, _ := previewDemo(t)
	change := offeringChange(t, f.cur.Load(), "payments-webhooks", "cache")
	var plan struct {
		IntentDigest string `json:"intentDigest"`
	}
	post(t, h, "/api/block/plan", change, &plan)
	var pv block.Preview
	atWrite(demoNow().Add(time.Hour).UnixMilli(), func() { // asked an hour into a load the engine has not reached
		post(t, h, "/api/block/preview", dashboard.BlockPreviewInput{Changes: []dashboard.BlockPublishInput{{BlockChangeInput: change, IntentDigest: plan.IntentDigest}}}, &pv)
	})
	var rev fleet.RawRevision
	for _, r := range f.story {
		if _, ok := block.PreviewOf(r.Bundle.Contract.Service.Version); ok {
			rev = r
		}
	}
	if rev.Bundle == nil || previewWait(rev, false) != demoReadyAfter || previewWait(rev, true) != 0 {
		t.Fatalf("wait %v, replayed %v", previewWait(rev, false), previewWait(rev, true))
	}
	gone := rev
	gone.Bundle = &contract.Bundle{Contract: &contract.Contract{Service: contract.Service{Name: "payments-webhooks", Version: rev.Bundle.Contract.Service.Version}}}
	if previewWait(gone, false) != 0 {
		t.Fatal("a discard waits")
	}
	d := &demoDelivery{}
	d.Replaying(true)
	if !d.isReplaying() || !(&demoFolder{replaying: d.isReplaying}).replayed() || (&demoFolder{}).replayed() {
		t.Fatal("replaying not read")
	}
}

// TestDemoPreviewMembersOncePerCluster (audit r3 W07): an extend republishes
// the preview, so two revisions report its environment; the tab joins its
// cluster once, and no source id repeats ("Duplicate source id").
func TestDemoPreviewMembersOncePerCluster(t *testing.T) {
	r := fleet.RawProvisioning{Name: fleet.EnvironmentUse, Environment: "preview-afcfc110", Cluster: &evidence.ProducedCluster{UID: previewClusterUID("preview-afcfc110")}}
	got := demoPreviewMembers([]fleet.RawProvisioning{r, r}, nil)
	if len(got) != 1 {
		t.Fatalf("members = %d, want 1", len(got))
	}
}
