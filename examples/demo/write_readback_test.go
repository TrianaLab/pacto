package main

import (
	"context"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// The one write path, Go side (unified audit round 3, M1: RC03 and RC51).
// Every write route the demo serves is listed here: with the read every view
// uses that shows it next (blockList, fleetEntities, the drafts list, the
// audit log or the operation record) and the test that proves that read
// shows it, or as a route that writes nothing. A new write route fails
// TestDemoEveryWriteRouteReadsBack until it names its read-back.
var writeReadBack = map[string]struct{ read, proof string }{
	"block-publish":               {"blockList, fleetAffected, audit", "TestDemoWritesReadBack"},
	"block-draft-ask":             {"blockDrafts", "TestDemoWritesReadBack"},
	"block-draft-withdraw":        {"blockDrafts", "TestDemoWritesReadBack"},
	"block-draft-publish":         {"blockDrafts", "TestDemoSeededDrafts"},
	"block-publish-set":           {"blockList", "TestDemoWritesReadBack"},
	"block-preview":               {"blockPreviewState", "TestDemoPreview"},
	"block-preview-discard":       {"blockList", "TestDemoPreview"},
	"block-preview-extend":        {"blockPreviewState", "TestDemoPreview"},
	"delivery-propose":            {"deliveryOperation, fleetBackups", "TestDemoSubmittedRestoreStaysOnItsDataPage"},
	"delivery-decide":             {"deliveryOperation, audit", "TestDemoApprovalSigners"},
	"delivery-cancel":             {"deliveryOperation", "TestDemoPeopleDecideWhatSomeoneElseAsked"},
	"delivery-ladder-confirm":     {"deliveryEnvironments", "TestDemoConfirmLadder"},
	"fleet-cluster-approve":       {"fleetClusters", "TestDemoApproveCluster"},
	"fleet-accept-execute":        {"fleetEntities", "TestDemoDeclareAcceptRange"},
	"fleet-declare-accept":        {"fleetEntities", "TestDemoClaimReadsBackEverywhere"},
	"fleet-create-service-accept": {"blockList", "TestDemoCreatorSavesDraft"},
}

// the POST routes that write nothing: they plan, check, project or re-read
var readOnlyRoutes = []string{"verify-audit-event", "block-check", "field-check", "version-order", "block-draft-ask-plan", "block-draft-plan", "block-plan", "block-test", "delivery-plan", "fleet-accept", "fleet-declare", "fleet-impact-post", "fleet-create-service", "refresh"}

func TestDemoEveryWriteRouteReadsBack(t *testing.T) {
	api := humago.New(http.NewServeMux(), dashboard.APIConfig())
	dashboard.NewServer(dashboard.Options{}).RegisterOperations(api)
	tests := packageTests(t)
	for path, item := range api.OpenAPI().Paths {
		for method, op := range map[string]*huma.Operation{"POST": item.Post, "PUT": item.Put, "PATCH": item.Patch, "DELETE": item.Delete} {
			if op == nil {
				continue
			}
			rb, ok := writeReadBack[op.OperationID]
			switch {
			case slices.Contains(readOnlyRoutes, op.OperationID):
			case !ok:
				t.Errorf("%s %s (%s) writes: name the read every view uses that shows it and the test that proves it in writeReadBack, or list it in readOnlyRoutes", method, path, op.OperationID)
			case !tests[rb.proof]:
				t.Errorf("%s: its read-back proof %s is no test of this package", op.OperationID, rb.proof)
			}
		}
	}
}

// packageTests is every Test function of this package's test files
func packageTests(t *testing.T) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	files, _ := filepath.Glob("*_test.go")
	for _, f := range files {
		pf, err := parser.ParseFile(token.NewFileSet(), f, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range pf.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil && strings.HasPrefix(fn.Name.Name, "Test") {
				out[fn.Name.Name] = true
			}
		}
	}
	return out
}

// TestDemoWritesReadBack (M1): a publish, an ordered publish, an ask and a
// withdraw each show in the very next read every view uses.
func TestDemoWritesReadBack(t *testing.T) {
	w := testStoryWorld(t)
	f := w.fold
	tab := newTab(f, w, w.delivery, func(err error) { t.Error(err) })
	k := demoTabKernel(f.byRef, f.cur.Load, tab)
	state := func(*http.Request) dashboard.AuthState {
		return dashboard.AuthState{SignedIn: true, CSRF: "browser-demo", Method: "oidc", User: story.Alice.User, Groups: story.Alice.Groups}
	}
	alice := func(*http.Request) string { return story.Alice.User }
	wr := demoBlockWriter{k: k, who: alice, tab: tab}
	h := demoHandler(dashboard.Options{Fleet: func(context.Context) (*fleet.Query, error) { return f.cur.Load(), nil }, Auth: &dashboard.Auth{Login: true, State: state}, Audit: w.audit.reader,
		Blocks: k, BlockWrites: wr, Drafts: newDemoDrafts(wr), BlockRegistry: demoDeclareRegistry})
	for _, step := range []struct {
		name string
		run  func(readback)
	}{
		{"block-publish", readbackPublish},
		{"block-publish-set", readbackPublishSet},
		{"block-draft-ask-withdraw", readbackDraft},
		{"block-publish-exception", readbackException},
		{"block-publish-retire", readbackRetire},
	} {
		t.Run(step.name, func(t *testing.T) { step.run(readback{t: t, h: h}) })
	}
}

// readback is the demo handler a write read-back test sends to and reads.
type readback struct {
	t *testing.T
	h http.Handler
}

func (r readback) send(path string, in, out any) {
	r.t.Helper()
	body, _ := json.Marshal(in)
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", "browser-demo")
	rec := httptest.NewRecorder()
	r.h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), out) != nil {
		r.t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
	}
}

func (r readback) listed(kind, name, ref string) bool {
	var l dashboard.BlockList
	getJSON(r.t, r.h, "/api/block/list?kind="+kind+"&q="+name+"&pageSize=50", &l)
	return slices.ContainsFunc(l.Blocks, func(b dashboard.BlockView) bool {
		return b.Name == name && (ref == "" || "oci://"+b.Ref == ref || b.Ref == ref)
	})
}

func (r readback) drafted(id string) bool {
	var l dashboard.BlockDraftList
	getJSON(r.t, r.h, "/api/block/drafts", &l)
	return slices.ContainsFunc(l.Drafts, func(d dashboard.BlockDraftView) bool { return d.ID == id })
}

// readbackPublish: a new offering shows in the block list at once.
func readbackPublish(r readback) {
	in := dashboard.BlockChangeInput{Kind: "offering", Name: "queue", Version: "1.0.0", Owner: "payments", Start: map[string]any{"catalog": ""}}
	var p dashboard.BlockPlan
	r.send("/api/block/plan", in, &p)
	var pub dashboard.BlockPublished
	r.send("/api/block/publish", dashboard.BlockPublishInput{BlockChangeInput: in, IntentDigest: p.IntentDigest}, &pub)
	if !r.listed("offering", "queue", pub.Ref) {
		r.t.Errorf("published %s: the block list does not show it", pub.Ref)
	}
	// R5-01 (RC03): the catalog, Offerings and the offering's page read the fleet, so a published offering shows there
	// too (or, published as a draft, the fleet answers nothing yet and the dashboard lists it as pending)
	if !pub.Draft {
		var l struct{ Entities []struct{ Label string } }
		getJSON(r.t, r.h, "/api/fleet/entities?kinds=offering&limit=500", &l)
		if !slices.ContainsFunc(l.Entities, func(e struct{ Label string }) bool { return e.Label == "queue" }) {
			r.t.Errorf("published %s: the fleet's offerings (Offerings, the catalog, its page) do not list it", pub.Ref)
		}
	}
}

// readbackRetire: retiring a service's only version reads back as the client's untilGone reads it (write.ts): the service's
// page no longer serves that published revision (crawl 2026-12-31: Retire version 2.0.0 > Publish ended "Pacto sent
// payments-reconciler 2.0.0, but does not read it back yet").
func readbackRetire(r readback) {
	in := dashboard.BlockChangeInput{Kind: "service", Name: "payments-reconciler", Action: "retire", Version: "2.0.0"}
	var p dashboard.BlockPlan
	r.send("/api/block/plan", in, &p)
	var pub dashboard.BlockPublished
	r.send("/api/block/publish", dashboard.BlockPublishInput{BlockChangeInput: in, IntentDigest: p.IntentDigest}, &pub)
	if pub.Draft {
		r.t.Fatalf("alice's retire was kept as a draft: %+v", pub)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/fleet/entities/service?key=payments-reconciler", nil)
	rec := httptest.NewRecorder()
	r.h.ServeHTTP(rec, req)
	if rec.Code == http.StatusNotFound {
		return
	}
	if rec.Code != http.StatusOK {
		r.t.Fatalf("the service's page read: %d %s", rec.Code, rec.Body)
	}
	var d struct {
		Service *struct {
			PublishedRevision *struct{ Key, Label string } `json:"publishedRevision"`
		} `json:"service"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &d)
	if d.Service != nil && d.Service.PublishedRevision != nil && (strings.HasSuffix(d.Service.PublishedRevision.Label, "2.0.0") || strings.Contains(d.Service.PublishedRevision.Key, "@2.0.0")) {
		r.t.Errorf("retired payments-reconciler 2.0.0: its page still serves it as published (%d %+v)", rec.Code, *d.Service.PublishedRevision)
	}
}

// readbackPublishSet: each published step shows in the block list.
func readbackPublishSet(r readback) {
	in := dashboard.BlockChangeInput{Kind: "offering", Name: "stream", Version: "1.0.0", Owner: "payments", Start: map[string]any{"catalog": ""}}
	var p dashboard.BlockPlan
	r.send("/api/block/plan", in, &p)
	var set dashboard.BlockPublishedSet
	r.send("/api/block/publish/set", dashboard.BlockPublishSetInput{Changes: []dashboard.BlockPublishInput{{BlockChangeInput: in, IntentDigest: p.IntentDigest}}}, &set)
	for _, s := range set.Steps {
		if s.Status == "published" && !r.listed(string(s.Kind), s.Name, s.Ref) {
			r.t.Errorf("published %s %s in a set: the block list does not show it", s.Kind, s.Name)
		}
	}
}

// readbackDraft: the drafts list shows an ask, then not once withdrawn.
func readbackDraft(r readback) {
	ask := dashboard.BlockChangeInput{Kind: "offering", Name: "postgresql", Edit: map[string]any{"allowedAccounts": []any{"123456789012"}}}
	var d dashboard.BlockDraftView
	r.send("/api/block/drafts/ask", ask, &d)
	if !r.drafted(d.ID) {
		r.t.Fatalf("asked %s: the drafts list does not show it", d.ID)
	}
	var closed dashboard.BlockDraftClosed
	r.send("/api/block/drafts/withdraw", dashboard.BlockDraftWithdrawInput{ID: d.ID}, &closed)
	if r.drafted(d.ID) {
		r.t.Errorf("withdrew %s: the drafts list still shows it", d.ID)
	}
}

// readbackException (R4-01): Exceptions in force and the Audit log read a
// published exception at once, and a withdrawal ends it.
func readbackException(r readback) {
	covered := func() bool {
		var a dashboard.ProductAffected
		getJSON(r.t, r.h, "/api/fleet/affected?query=CVE-2026-48213&pageSize=200", &a)
		return slices.ContainsFunc(a.Items, func(it fleet.AffectedItem) bool {
			return it.Service == "payments-reconciler" && it.Exception != nil
		})
	}
	until := demoNow().AddDate(0, 0, 10).Format(time.DateOnly)
	for _, wd := range []bool{false, true} {
		acc := &dashboard.BlockAcceptVulnerability{ID: "CVE-2026-48213", Until: until, Reason: "unused path", Withdraw: wd}
		if wd {
			acc.Until = ""
		}
		exc := dashboard.BlockChangeInput{Kind: "service", Name: "payments-reconciler", AcceptVulnerability: acc}
		var p dashboard.BlockPlan
		r.send("/api/block/plan", exc, &p)
		var pub dashboard.BlockPublished
		r.send("/api/block/publish", dashboard.BlockPublishInput{BlockChangeInput: exc, IntentDigest: p.IntentDigest}, &pub)
		if pub.Draft || covered() == wd {
			r.t.Errorf("exception withdraw=%v published %s (draft %v): Exceptions in force reads it covered=%v", wd, pub.Ref, pub.Draft, covered())
		}
	}
	var log map[string]any
	getJSON(r.t, r.h, "/api/audit?limit=200", &log)
	if !strings.Contains(fmt.Sprint(log), "accepted CVE-2026-48213") || !strings.Contains(fmt.Sprint(log), "withdrew the exception for CVE-2026-48213") {
		r.t.Errorf("the Audit log names no exception: %v", log)
	}
}
