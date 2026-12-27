package main

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/auditlog"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// R10-09 (RC33, REPEAT): every write leaves exactly one Audit log event naming the exact object and the revision the
// write answered, by the digest "See in Audit log" opens (objectAuditHref). The cases walk each branch of the tab's one
// writer (a folded publish, a kept block, an exception, an agent's draft) and of the declarer (a claim); the static
// test below fails a write handler that does not reach the one recorder (storyWorld.wrote).

// eventsFor are the Audit log events about object whose digest is digest.
func eventsFor(t *testing.T, w *storyWorld, object, digest string) []auditlog.Event {
	t.Helper()
	p, err := w.audit.reader.Read(auditlog.Filter{Objects: []string{object}, Limit: auditlog.MaxLimit}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var out []auditlog.Event
	for _, e := range p.Events {
		if e.Digest == digest {
			out = append(out, e)
		}
	}
	return out
}

func TestDemoEveryWriteRecordsOneEvent(t *testing.T) {
	w := testStoryWorld(t)
	f := w.fold
	tab := newTab(f, w, w.delivery, func(err error) { t.Error(err) })
	k := demoTabKernel(f.byRef, f.cur.Load, tab)
	who := story.Alice.User
	state := func(*http.Request) dashboard.AuthState {
		return dashboard.AuthState{SignedIn: true, CSRF: "browser-demo", Method: "oidc", User: who, Groups: sessionGroups(story.Alice.Groups)}
	}
	wr := demoBlockWriter{k: k, who: func(*http.Request) string { return who }, tab: tab}
	h := demoHandler(dashboard.Options{Fleet: func(context.Context) (*fleet.Query, error) { return f.cur.Load(), nil }, Auth: &dashboard.Auth{Login: true, State: state}, Audit: w.audit.reader,
		Blocks: k, BlockWrites: wr, Drafts: newDemoDrafts(wr), BlockRegistry: demoDeclareRegistry})
	r := readback{t: t, h: h}
	publish := func(in dashboard.BlockChangeInput) dashboard.BlockPublished {
		var p dashboard.BlockPlan
		r.send("/api/block/plan", in, &p)
		var pub dashboard.BlockPublished
		r.send("/api/block/publish", dashboard.BlockPublishInput{BlockChangeInput: in, IntentDigest: p.IntentDigest}, &pub)
		return pub
	}
	one := func(name, object string, pub dashboard.BlockPublished) auditlog.Event {
		t.Helper()
		_, digest, _ := strings.Cut(pub.Ref, "@")
		got := eventsFor(t, w, object, digest)
		if digest == "" || len(got) != 1 {
			t.Fatalf("%s: published %s, the Audit log holds %d events about %s with its digest, want 1", name, pub.Ref, len(got), object)
		}
		return got[0]
	}

	one("a folded publish", "queue", publish(dashboard.BlockChangeInput{Kind: "offering", Name: "queue", Version: "1.0.0", Owner: "payments", Start: map[string]any{"catalog": ""}}))

	until := demoNow().AddDate(0, 0, 10).Format(time.DateOnly)
	exc := one("an exception", "payments-reconciler", publish(dashboard.BlockChangeInput{Kind: "service", Name: "payments-reconciler",
		AcceptVulnerability: &dashboard.BlockAcceptVulnerability{ID: "CVE-2026-48213", Until: until, Reason: "unused path"}}))
	vs := auditVersions(f.cur.Load())["payments-reconciler"]
	if newest := vs[len(vs)-1]; !strings.HasPrefix(exc.Action, "accepted CVE-2026-48213 on ") || (strings.HasPrefix(exc.Tags[0], newest+"-") && !strings.Contains(exc.Action, " on "+newest)) {
		t.Errorf("the exception reads %q tagged %v: it names the revision it excepts, never the version it is planned on", exc.Action, exc.Tags)
	}

	// a draft asked of another team (the sent Argo CD draft) and its withdrawal each read once
	var d dashboard.BlockDraftView
	r.send("/api/block/drafts/ask", dashboard.BlockChangeInput{Kind: "offering", Name: "postgresql", Edit: map[string]any{"allowedAccounts": []any{"123456789012"}}}, &d)
	asked := eventsFor(t, w, "postgresql", auditDemoDigest("draft "+d.ID+"#asked for a change to"))
	var closed dashboard.BlockDraftClosed
	r.send("/api/block/drafts/withdraw", dashboard.BlockDraftWithdrawInput{ID: d.ID}, &closed)
	withdrew := eventsFor(t, w, "postgresql", auditDemoDigest("draft "+d.ID+"#withdrew the draft of"))
	if len(asked) != 1 || len(withdrew) != 1 {
		t.Errorf("asked and withdrew draft %s: the Audit log holds %d and %d events, want 1 each", d.ID, len(asked), len(withdrew))
	}
}

// TestDemoClaimRecordsOneEvent: Take ownership of an external (the Stripe claim) leaves its one record, by the digest
// the accept answered.
func TestDemoClaimRecordsOneEvent(t *testing.T) {
	f := &claimFlow{t: t, who: "alice@example.com"}
	var d *demoDeclarer
	f.h, d = claimDemo(t, &f.who, &f.claims)
	var got []demoWrite
	d.wrote = func(e demoWrite) error { got = append(got, e); return nil }
	p := f.planInferredFrom()
	f.ask(dashboard.DeclareInput{ClaimInput: claimTeam, IntentDigest: p.IntentDigest})
	f.personSignsAndPublishes(p)
	if len(got) != 1 || got[0].object != "stripe-api" || got[0].version != f.version || got[0].action != "claimed" || !strings.HasPrefix(got[0].digest, "sha256:") {
		t.Fatalf("the claim recorded %+v, want one claimed stripe-api %s (the series stripe's standing contract continues) by its digest", got, f.version)
	}
}

// TestDemoWriteHandlersReachTheRecorder: every write handler of the tab (the block writer's Publish and the declarer's
// Accept, the two the write routes of writeReadBack land in besides the delivery store's own records) calls the one
// recorder, so a new branch cannot publish without its event.
func TestDemoWriteHandlersReachTheRecorder(t *testing.T) {
	handlers := map[string]string{"demoBlockWriter.personPublish": "wrote", "demoBlockWriter.Publish": "wrote", "demoDeclarer.Accept": "wrote"}
	files, _ := filepath.Glob("*.go")
	seen := map[string]bool{}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		pf, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range pf.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || len(fn.Recv.List) == 0 {
				continue
			}
			key := recvName(fn) + "." + fn.Name.Name
			want, ok := handlers[key]
			if !ok {
				continue
			}
			seen[key] = true
			if !callsMethod(fn.Body, want) {
				t.Errorf("%s writes but never calls %s: every write leaves its one Audit log event (R10-09)", key, want)
			}
		}
	}
	for k := range handlers {
		if !seen[k] {
			t.Errorf("no write handler %s: update the list", k)
		}
	}
}

// recvName is the name of fn's receiver type, a pointer's element; "" when it
// is no plain named type.
func recvName(fn *ast.FuncDecl) string {
	typ := fn.Recv.List[0].Type
	if s, ok := typ.(*ast.StarExpr); ok {
		typ = s.X
	}
	if id, ok := typ.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

// callsMethod reports whether body calls a method or function selected as name.
func callsMethod(body ast.Node, name string) bool {
	calls := false
	ast.Inspect(body, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok {
			if sel, ok := c.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == name {
				calls = true
			}
		}
		return true
	})
	return calls
}
