package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/auditlog"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// reachDemo is the tab's dashboard as main_wasm.go wires it (newTab), signed
// in as alice, with the adapter's turn on a request run at once.
func reachDemo(t *testing.T) (http.Handler, *storyWorld) {
	t.Helper()
	w := testStoryWorld(t)
	f := w.fold
	tab := newTab(f, w, w.delivery, func(err error) { t.Error(err) })
	tab.onRequest = func(rev fleet.RawRevision, c block.Change) {
		f.ready = append(f.ready, requestReady(f.cur.Load(), rev, c)...)
		if err := f.fold(); err != nil {
			t.Fatal(err)
		}
	}
	k := demoTabKernel(f.byRef, f.cur.Load, tab)
	state := func(*http.Request) dashboard.AuthState {
		return dashboard.AuthState{SignedIn: true, CSRF: "browser-demo", Method: "oidc", User: story.Alice.User}
	}
	h := demoHandler(dashboard.Options{Fleet: func(context.Context) (*fleet.Query, error) { return f.cur.Load(), nil }, Auth: &dashboard.Auth{Login: true, State: state},
		Audit: w.audit.reader, Blocks: k, BlockWrites: demoBlockWriter{k: k, who: func(*http.Request) string { return story.Alice.User }, tab: tab}})
	return h, w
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
	var page auditlog.Page
	getJSON(t, h, "/api/audit?object="+svc+"&action=published", &page)
	audited := false
	for _, e := range page.Events {
		for _, tag := range e.Tags {
			audited = audited || tag == v
		}
	}
	if !audited {
		t.Errorf("the Audit log holds no publish of %s %s: %+v", svc, v, page.Events)
	}
	// Changes' Just landed reads the feed
	var feed dashboard.FeedAnswer
	getJSON(t, h, "/api/fleet/feed?type=publish", &feed)
	landed := false
	for _, e := range feed.Events {
		landed = landed || e.Entity.Label == svc+" "+v
	}
	if !landed {
		t.Errorf("the feed holds no publish of %s %s: %+v", svc, v, feed.Events)
	}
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
	var page auditlog.Page
	getJSON(t, h, "/api/audit?object="+svc+"&action=published", &page)
	audited := 0
	for _, e := range page.Events {
		for _, tag := range e.Tags {
			if tag == v {
				audited++
			}
		}
	}
	if audited != 1 {
		t.Errorf("the Audit log holds %d publishes of %s %s, want 1: %+v", audited, svc, v, page.Events)
	}
}
