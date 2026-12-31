package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/facts"
)

// TestPreviewNeverMovesLiveFacts is R17-02 (rule 7, the registry's unmoved relations): a draft running in a temporary
// environment is the reader's trial, never the fleet's state. With a preview of a draft of every service running, every
// fact an unmoved relation names reads the same rows, total and knowledge over every live scope (the scopes
// TestRelatedFactsAgree holds the relation over and every service's slice) as without them; only rows about a temporary
// environment the served facts name (delivery.temporary, the relation's own part) may come and go. An unpublished draft
// in a preview turned payments-webhooks' live Runtime conforms to Problem and raised the To do by one.
func TestPreviewNeverMovesLiveFacts(t *testing.T) {
	srv, h, w := reachDemoWith(t, func(o *dashboard.Options, w *storyWorld) { w.delivery.wire(o) })
	if err := w.delivery.SetPersona("alice", false); err != nil {
		t.Fatal(err)
	}
	unmoved := slices.DeleteFunc(slices.Clone(facts.Relations()), func(r facts.Relation) bool { return r.Kind != facts.RelUnmoved })
	if len(unmoved) == 0 {
		t.Fatal("the registry declares no unmoved relation")
	}
	q0 := w.fold.cur.Load()
	in0 := facts.Input{Q: q0, Live: srv.FactsLive(context.Background(), q0)}
	services := serviceScopes(in0)
	if len(services) < 2 {
		t.Fatalf("the demo has %d services", len(services))
	}
	scopes := map[string][]facts.Scope{}
	for _, r := range unmoved {
		scopes[r.ID] = relationScopes(t, in0, r)
		if r.On == "view" {
			for _, s := range services {
				scopes[r.ID] = append(scopes[r.ID], facts.Scope{Service: s.Object})
			}
		}
	}
	read := func() map[string]string { return readUnmoved(t, srv, w, unmoved, scopes) }
	before := read()
	started, t0 := 0, time.Now()
	for _, s := range services {
		if startTrialPreview(t, h, w, in0, s) {
			started++
		}
	}
	t.Logf("previews of %d of %d services started in %s", started, len(services), time.Since(t0))
	if started < 2 {
		t.Fatalf("previews started for %d of %d services", started, len(services))
	}
	if err := w.fold.fold(); err != nil {
		t.Fatal(err)
	}
	if q := w.fold.cur.Load(); len(temporaryNames(t, facts.Input{Q: q, Live: srv.FactsLive(context.Background(), q)}, unmoved[0].Parts[0])) == 0 {
		t.Fatal("the previews started name no temporary environment: the property compares nothing")
	}
	after := read()
	for k, was := range before {
		if was != after[k] {
			t.Errorf("%s moved with previews running: %s, was %s", k, after[k], was)
		}
	}
}

// readUnmoved is every unmoved relation's fact over each of its scopes, as
// the live fleet answers it now, with the rows naming a temporary
// environment left out (and out of the total).
func readUnmoved(t *testing.T, srv *dashboard.Server, w *storyWorld, unmoved []facts.Relation, scopes map[string][]facts.Scope) map[string]string {
	t.Helper()
	q := w.fold.cur.Load()
	in := facts.Input{Q: q, Live: srv.FactsLive(context.Background(), q)}
	tmp := temporaryNames(t, in, unmoved[0].Parts[0])
	out := map[string]string{}
	for _, r := range unmoved {
		for _, s := range scopes[r.ID] {
			f, err := facts.Compute(in, r.Key, s)
			var refused *facts.Error
			if errors.As(err, &refused) {
				out[fmt.Sprintf("%s over %+v", r.Key, s)] = "refused: " + refused.Error()
				continue
			}
			if err != nil {
				t.Fatalf("%s over %+v: %v", r.Key, s, err)
			}
			live := slices.DeleteFunc(slices.Clone(f.Rows), func(row string) bool { return namesAny(row, tmp) })
			out[fmt.Sprintf("%s over %+v", r.Key, s)] = fmt.Sprintf("known=%t total=%d rows=%q", f.Known, f.Total-(len(f.Rows)-len(live)), live)
		}
	}
	return out
}

// startTrialPreview plans and previews a draft of service s that adds a cache
// configuration no service declares, reporting whether a preview started; a
// service with no published revision, or whose plan or preview the server
// refuses with a code, starts none.
func startTrialPreview(t *testing.T, h http.Handler, w *storyWorld, in0 facts.Input, s facts.Scope) bool {
	t.Helper()
	// a service the registry holds a published revision of (registry.held, what the builder's Add list reads) is one
	// a draft can be made of and previewed
	if held, err := facts.Compute(in0, "registry.held", s); err != nil || !held.Known {
		t.Fatalf("registry.held of %s: %v (known %t)", s.Object, err, held.Known)
	} else if len(held.Rows) == 0 {
		return false
	}
	change := offeringChange(t, w.fold.cur.Load(), s.Object, "cache")
	for _, c := range change.Edit["add_configuration_refs"].([]any) {
		c.(map[string]any)["name"] = "trial-cache" // a configuration no service declares, so every service's plan adds it
	}
	var plan struct {
		IntentDigest string `json:"intentDigest"`
		Code         string `json:"code"`
	}
	status := postAnswer(t, h, "/api/block/plan", change, &plan)
	switch {
	case status == http.StatusUnprocessableEntity && plan.Code != "":
		// the server's own answer that no draft of this service can be planned (its published contract does not
		// parse): no preview of it can run, said here, never skipped unsaid
		t.Logf("%s: no preview, the plan refuses it (%s)", s.Object, plan.Code)
		return false
	case status != http.StatusOK || plan.IntentDigest == "":
		t.Fatalf("%s: %d %+v", s.Object, status, plan)
	}
	var pv struct {
		block.Preview
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	if code := postAnswer(t, h, "/api/block/preview", dashboard.BlockPreviewInput{Changes: []dashboard.BlockPublishInput{{BlockChangeInput: change, IntentDigest: plan.IntentDigest}}}, &pv); code == http.StatusUnprocessableEntity && pv.Code != "" {
		t.Logf("%s: no preview, the preview refuses it (%s: %s)", s.Object, pv.Code, pv.Message)
		return false
	} else if code != http.StatusOK || len(pv.Steps) == 0 {
		t.Fatalf("%s: no preview started: %d %+v", s.Object, code, pv)
	}
	return true
}

// postAnswer is one JSON POST through h decoded into out, answering its status: a refusal decodes too (its code).
func postAnswer(t *testing.T, h http.Handler, path string, in, out any) int {
	t.Helper()
	body, _ := json.Marshal(in)
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", "browser-demo")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
		t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
	}
	return rec.Code
}

// temporaryNames are the temporary environments key (delivery.temporary) serves over the fleet.
func temporaryNames(t *testing.T, in facts.Input, key string) []string {
	t.Helper()
	f, err := facts.Compute(in, key, facts.Scope{})
	if err != nil || !f.Known {
		t.Fatalf("%s: %v (known %t)", key, err, f.Known)
	}
	return f.Rows
}

// namesAny reports whether row names one of envs as a whole word (an environment of a status, a version's list or a
// finding).
func namesAny(row string, envs []string) bool {
	for _, e := range envs {
		if regexp.MustCompile(`(^|[^A-Za-z0-9_.-])` + regexp.QuoteMeta(e) + `($|[^A-Za-z0-9_.-])`).MatchString(row) {
			return true
		}
	}
	return false
}
