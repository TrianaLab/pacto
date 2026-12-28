package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/auditlog"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// R16-09 (RC64): the review said "revision 1.2.0" while the record accepted 1.2.0, 1.3.0, 1.1.0 and 2.0.0. The scope of an
// exception is one plan field (covers): for every advisory and every service it finds affected, the revisions the plan
// covers are the ones the advisory finds affected before the publish, exactly the ones that carry the exception after it,
// and exactly the ones its Audit log event names.
func TestDemoExceptionScopeIsThePlansCovers(t *testing.T) {
	w := testStoryWorld(t)
	f := w.fold
	tab := newTab(f, w, w.delivery, func(err error) { t.Error(err) })
	k := demoTabKernel(f.byRef, f.cur.Load, tab)
	who := story.Alice.User
	state := func(*http.Request) dashboard.AuthState {
		return dashboard.AuthState{SignedIn: true, CSRF: "browser-demo", Method: "oidc", User: who, Groups: story.Alice.Groups}
	}
	wr := demoBlockWriter{k: k, who: func(*http.Request) string { return who }, tab: tab}
	h := demoHandler(dashboard.Options{Fleet: func(context.Context) (*fleet.Query, error) { return f.cur.Load(), nil }, Auth: &dashboard.Auth{Login: true, State: state}, Audit: w.audit.reader,
		Blocks: k, BlockWrites: wr, Drafts: newDemoDrafts(wr), BlockRegistry: demoDeclareRegistry})
	post := func(path string, in, out any) int {
		body, _ := json.Marshal(in)
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(string(body)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-CSRF-Token", "browser-demo")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		_ = json.Unmarshal(rec.Body.Bytes(), out)
		return rec.Code
	}
	carrying := func(id, svc string) []string {
		a, err := f.cur.Load().Affected(fleet.AffectedQuery{Query: id})
		if err != nil {
			t.Fatal(err)
		}
		return fleet.ExceptionCovers(a.Items, svc, true)
	}
	advisories, _, _, _, _ := f.cur.Load().SecurityRows(demoNow(), nil)
	until := demoNow().AddDate(0, 0, 10).Format(time.DateOnly)
	published := 0
	for _, adv := range advisories {
		a, err := f.cur.Load().Affected(fleet.AffectedQuery{Query: adv.ID})
		if err != nil {
			t.Fatal(err)
		}
		for _, svc := range affectedServiceNames(a.Items) {
			before := fleet.ExceptionCovers(a.Items, svc, false)
			in := dashboard.BlockChangeInput{Kind: "service", Name: svc, AcceptVulnerability: &dashboard.BlockAcceptVulnerability{ID: adv.ID, Until: until, Reason: "unused path"}}
			var p dashboard.BlockPlan
			if post("/api/block/plan", in, &p) != http.StatusOK || len(p.Refusals) > 0 {
				if len(before) > 0 && len(carrying(adv.ID, svc)) == 0 {
					t.Errorf("%s on %s: refused %v although the advisory finds %v affected", adv.ID, svc, p.Refusals, before)
				}
				continue
			}
			if !slices.Equal(p.Covers, before) {
				t.Errorf("%s on %s: the plan covers %v, the advisory finds %v affected", adv.ID, svc, p.Covers, before)
			}
			var pub dashboard.BlockPublished
			if post("/api/block/publish", dashboard.BlockPublishInput{BlockChangeInput: in, IntentDigest: p.IntentDigest}, &pub) != http.StatusOK || pub.Draft {
				continue // a draft the owner signs later records nothing yet
			}
			published++
			if got := carrying(adv.ID, svc); !slices.Equal(got, p.Covers) {
				t.Errorf("%s on %s: the review covers %v, the published record covers %v", adv.ID, svc, p.Covers, got)
			}
			_, digest, _ := strings.Cut(pub.Ref, "@")
			assertAuditNamesCovers(t, w.audit.reader, adv.ID, svc, digest, p.Covers)
		}
	}
	if published == 0 {
		t.Fatal("no exception was published: the property held over nothing")
	}
}

// affectedServiceNames is the services the affected items name, each once,
// in the order they first appear.
func affectedServiceNames(items []fleet.AffectedItem) []string {
	var svcs []string
	for _, it := range items {
		if !slices.Contains(svcs, it.Service) {
			svcs = append(svcs, it.Service)
		}
	}
	return svcs
}

// assertAuditNamesCovers holds every Audit log event on svc for the
// published digest to name the accepted advisory id on exactly covers.
func assertAuditNamesCovers(t *testing.T, r *auditlog.Reader, id, svc, digest string, covers []string) {
	t.Helper()
	ev, err := r.Read(auditlog.Filter{Objects: []string{svc}, Limit: auditlog.MaxLimit}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ev.Events {
		if e.Digest == digest && !strings.HasPrefix(e.Action, "accepted "+id+" on "+strings.Join(covers, ", ")+" until ") {
			t.Errorf("%s on %s: the Audit log reads %q, the review covers %v", id, svc, e.Action, covers)
		}
	}
}
