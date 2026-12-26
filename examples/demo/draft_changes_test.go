package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestDemoDraftSaysBothChangesFieldByField (cold test 15 B2): a person plans
// two changes of postgresql on one draft, the default adapter with its
// values, then the allowed accounts. The ask's preview, the draft's review
// and a plain plan of the same change all answer the same field changes,
// worked out from the one published revision the plan read: the catalog
// offering the tab serves (17.2.0), never another postgresql block.
func TestDemoDraftSaysBothChangesFieldByField(t *testing.T) {
	w := testStoryWorld(t)
	f := w.fold
	tab := newTab(f, w, w.delivery, func(err error) { t.Error(err) })
	k := demoTabKernel(f.byRef, f.cur.Load, tab)
	state := func(*http.Request) dashboard.AuthState {
		return dashboard.AuthState{SignedIn: true, CSRF: "browser-demo", Method: "oidc", User: story.Alice.User, Groups: sessionGroups(story.Alice.Groups)}
	}
	alice := func(*http.Request) string { return story.Alice.User }
	wr := demoBlockWriter{k: k, who: alice, tab: tab}
	h := demoHandler(dashboard.Options{Fleet: func(context.Context) (*fleet.Query, error) { return f.cur.Load(), nil }, Auth: &dashboard.Auth{Login: true, State: state},
		Blocks: k, BlockWrites: wr, Drafts: newDemoDrafts(wr), BlockRegistry: demoDeclareRegistry})
	post := func(path string, in, out any) {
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
	const rds = "oci://ghcr.io/trianalab/pacto/catalog/adapters/postgresql-aws-rds@sha256:70a69bae6dca12519a5ff2bcc9428d9a7ec1347a4efbffce6f50a019b19c8ac2"
	adapter := dashboard.BlockChangeInput{Kind: "offering", Name: "postgresql", Edit: map[string]any{"adapter": rds,
		"adapterValues.region": "eu-west-1", "adapterValues.securityGroups": []any{"sg-0a1b2c3d"}, "adapterValues.subnetGroup": "db"}}
	accounts := dashboard.BlockChangeInput{Kind: "offering", Name: "postgresql", Edit: map[string]any{"allowedAccounts": []any{"123456789012"}}}
	var first dashboard.BlockDraftView
	post("/api/block/drafts/ask", adapter, &first)
	var preview, review, plain dashboard.BlockPlan
	post("/api/block/drafts/ask/plan", accounts, &preview)
	var joined dashboard.BlockDraftView
	post("/api/block/drafts/ask", accounts, &joined)
	post("/api/block/drafts/plan", dashboard.BlockDraftWithdrawInput{ID: joined.ID}, &review)
	said := func(p dashboard.BlockPlan) []string {
		var out []string
		for _, c := range p.Changes {
			out = append(out, c.Key+": "+c.From+" -> "+c.To)
		}
		return out
	}
	for _, want := range []string{"service.version: 17.2.0 -> 17.2.1", "adapterValues.region:  -> eu-west-1", "adapterValues.subnetGroup:  -> db", "allowedAccounts:  -> 123456789012"} {
		if !slices.Contains(said(review), want) {
			t.Errorf("the review does not say %q: %v", want, said(review))
		}
	}
	if i := slices.IndexFunc(review.Changes, func(c block.FieldChange) bool { return c.Key == "adapter" }); i < 0 || !strings.Contains(review.Changes[i].From, "postgresql-cloudnativepg") || review.Changes[i].To != rds {
		t.Errorf("the review does not say the adapter: %v", said(review))
	}
	if !slices.Equal(said(preview), said(review)) || joined.ID != first.ID {
		t.Errorf("the preview and the review disagree:\n%v\n%v", said(preview), said(review))
	}
	post("/api/block/plan", accounts, &plain)
	if !strings.Contains(plain.Base, "version: 17.2.0") || !strings.Contains(preview.Base, "version: 17.2.0") || plain.BaseFiles[block.ProducersFile] != review.BaseFiles[block.ProducersFile] {
		t.Errorf("the plain plan and the draft read different revisions:\n%s\n%s", plain.BaseFiles[block.ProducersFile], review.BaseFiles[block.ProducersFile])
	}
	if !slices.Contains(said(plain), "allowedAccounts:  -> 123456789012") {
		t.Errorf("the plain plan does not say its change: %v", said(plain))
	}
}
