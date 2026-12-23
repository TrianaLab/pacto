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
	"block-preview-extend":        {"blockList", "TestDemoPreview"},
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
var readOnlyRoutes = []string{"verify-audit-event", "block-check", "block-draft-ask-plan", "block-draft-plan", "block-plan", "block-test", "delivery-plan", "fleet-accept", "fleet-declare", "fleet-impact-post", "fleet-create-service", "refresh"}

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
		return dashboard.AuthState{SignedIn: true, CSRF: "browser-demo", Method: "oidc", User: story.Alice.User}
	}
	alice := func(*http.Request) string { return story.Alice.User }
	wr := demoBlockWriter{k: k, who: alice, tab: tab}
	h := demoHandler(dashboard.Options{Fleet: func(context.Context) (*fleet.Query, error) { return f.cur.Load(), nil }, Auth: &dashboard.Auth{Login: true, State: state}, Audit: w.audit.reader,
		Blocks: k, BlockWrites: wr, Drafts: newDemoDrafts(wr), BlockRegistry: demoDeclareRegistry})
	send := func(path string, in, out any) {
		t.Helper()
		body, _ := json.Marshal(in)
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(string(body)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-CSRF-Token", "browser-demo")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), out) != nil {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
		}
	}
	listed := func(kind, name, ref string) bool {
		var l dashboard.BlockList
		getJSON(t, h, "/api/block/list?kind="+kind+"&q="+name+"&pageSize=50", &l)
		return slices.ContainsFunc(l.Blocks, func(b dashboard.BlockView) bool {
			return b.Name == name && (ref == "" || "oci://"+b.Ref == ref || b.Ref == ref)
		})
	}
	drafted := func(id string) bool {
		var l dashboard.BlockDraftList
		getJSON(t, h, "/api/block/drafts", &l)
		return slices.ContainsFunc(l.Drafts, func(d dashboard.BlockDraftView) bool { return d.ID == id })
	}

	// block-publish: a new offering shows in the block list at once
	in := dashboard.BlockChangeInput{Kind: "offering", Name: "queue", Version: "1.0.0", Owner: "payments", Start: map[string]any{"catalog": ""}}
	var p dashboard.BlockPlan
	send("/api/block/plan", in, &p)
	var pub dashboard.BlockPublished
	send("/api/block/publish", dashboard.BlockPublishInput{BlockChangeInput: in, IntentDigest: p.IntentDigest}, &pub)
	if !listed("offering", "queue", pub.Ref) {
		t.Errorf("published %s: the block list does not show it", pub.Ref)
	}

	// block-publish-set: each published step shows in the block list
	in2 := dashboard.BlockChangeInput{Kind: "offering", Name: "stream", Version: "1.0.0", Owner: "payments", Start: map[string]any{"catalog": ""}}
	send("/api/block/plan", in2, &p)
	var set dashboard.BlockPublishedSet
	send("/api/block/publish/set", dashboard.BlockPublishSetInput{Changes: []dashboard.BlockPublishInput{{BlockChangeInput: in2, IntentDigest: p.IntentDigest}}}, &set)
	for _, s := range set.Steps {
		if s.Status == "published" && !listed(string(s.Kind), s.Name, s.Ref) {
			t.Errorf("published %s %s in a set: the block list does not show it", s.Kind, s.Name)
		}
	}

	// block-draft-ask and block-draft-withdraw: the drafts list shows the ask, then not
	ask := dashboard.BlockChangeInput{Kind: "offering", Name: "postgresql", Edit: map[string]any{"allowedAccounts": []any{"123456789012"}}}
	var d dashboard.BlockDraftView
	send("/api/block/drafts/ask", ask, &d)
	if !drafted(d.ID) {
		t.Fatalf("asked %s: the drafts list does not show it", d.ID)
	}
	var closed dashboard.BlockDraftClosed
	send("/api/block/drafts/withdraw", dashboard.BlockDraftWithdrawInput{ID: d.ID}, &closed)
	if drafted(d.ID) {
		t.Errorf("withdrew %s: the drafts list still shows it", d.ID)
	}

	// block-publish of an exception (R4-01): Exceptions in force and the Audit log read it at once, and a withdrawal ends it
	covered := func() bool {
		var a dashboard.ProductAffected
		getJSON(t, h, "/api/fleet/affected?query=CVE-2026-48213&pageSize=200", &a)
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
		send("/api/block/plan", exc, &p)
		send("/api/block/publish", dashboard.BlockPublishInput{BlockChangeInput: exc, IntentDigest: p.IntentDigest}, &pub)
		if pub.Draft || covered() == wd {
			t.Errorf("exception withdraw=%v published %s (draft %v): Exceptions in force reads it covered=%v", wd, pub.Ref, pub.Draft, covered())
		}
	}
	var log map[string]any
	getJSON(t, h, "/api/audit?limit=200", &log)
	if !strings.Contains(fmt.Sprint(log), "accepted CVE-2026-48213") || !strings.Contains(fmt.Sprint(log), "withdrew the exception for CVE-2026-48213") {
		t.Errorf("the Audit log names no exception: %v", log)
	}
}
