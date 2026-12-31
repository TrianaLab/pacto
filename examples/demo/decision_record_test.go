package main

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/auditlog"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/delivery"
)

// TestEverySignedDecisionIsOnTheOneRecord (W9 cold approver, root a): every decision a person signs on a held change
// (approve, accept-unknown or reject, with exactly the unknowns the operation serves) leaves one record that the Audit
// log, the decision's gate list and its history all read: the Audit log names it at once, with its version and what it
// accepted; the Approval gate says who decided (never "not run" under a header that says approved); and the history
// entry lists the decision. One fresh boot per decision, so each reads the record of its own decision only.
func TestEverySignedDecisionIsOnTheOneRecord(t *testing.T) {
	type held struct{ Namespace, Name string }
	first := bootFixture(t, demoFixtures()[0])
	if err := first.Delivery.SetPersona("alice", false); err != nil {
		t.Fatal(err)
	}
	var inbox struct {
		Held []held `json:"held"`
	}
	call(t, first.Handler, http.MethodGet, "/api/delivery/inbox", "", &inbox)
	decided := map[delivery.Decision]int{}
	for _, h := range inbox.Held {
		var op struct {
			Operation *delivery.OperationObject `json:"operation"`
			Actions   []string                  `json:"actions"`
			Accepts   []delivery.UnknownCheck   `json:"accepts"`
		}
		call(t, first.Handler, http.MethodGet, "/api/delivery/operations/"+h.Namespace+"/"+h.Name, "", &op)
		if op.Operation == nil || op.Operation.Spec.Type != delivery.TypePromote {
			continue
		}
		for _, a := range op.Actions {
			d := delivery.Decision(a)
			if d != delivery.Approve && d != delivery.AcceptUnknown && d != delivery.Reject {
				continue
			}
			b := bootFixture(t, demoFixtures()[0])
			if err := b.Delivery.SetPersona("alice", false); err != nil {
				t.Fatal(err)
			}
			var shown struct {
				Steps []dashboard.StepEvaluation `json:"steps"`
			}
			call(t, b.Handler, http.MethodGet, "/api/delivery/steps?"+url.Values{"namespace": {h.Namespace}, "operation": {h.Name}}.Encode(), "", &shown)
			body := map[string]any{"decision": d, "accepts": op.Accepts}
			if d == delivery.Reject {
				body = map[string]any{"decision": d, "note": "the release notes are missing"}
			}
			raw, _ := json.Marshal(body)
			if code := call(t, b.Handler, http.MethodPost, "/api/delivery/operations/"+h.Namespace+"/"+h.Name+"/decision", string(raw), nil); code != http.StatusCreated {
				t.Errorf("%s %s: deciding with the served accepts %v answered %d", h.Name, d, op.Accepts, code)
				continue
			}
			decided[d]++
			var page auditlog.Page
			getJSON(t, b.Handler, "/api/audit?"+url.Values{"actor": {"alice@example.com"}, "since": {"2000-01-01T00:00:00Z"}}.Encode(), &page)
			var rec *auditlog.Event
			for i, e := range page.Events {
				if e.Environment != "" && e.Run == "" && (e.Action == "approved" || e.Action == "rejected" || e.Action == string(delivery.AcceptUnknown)) && strings.Contains(strings.Join(e.Tags, ","), h.Name) {
					rec = &page.Events[i]
				}
			}
			switch {
			case rec == nil:
				t.Errorf("%s %s: the Audit log holds no record of the decision", h.Name, d)
			case rec.Version == "":
				t.Errorf("%s %s: the Audit log's record names no version: %+v", h.Name, d, *rec)
			case d != delivery.Reject && len(rec.Accepted) != len(op.Accepts):
				t.Errorf("%s %s: the record accepted %v, the decision sent %v", h.Name, d, rec.Accepted, op.Accepts)
			}
			if rec != nil {
				if want, got := gatesShown(shown.Steps), gatesSigned(rec.GatesSaid); !slices.Equal(want, got) {
					t.Errorf("%s %s: the decision page showed the gates %q, the signed record says %q", h.Name, d, want, got)
				}
			}
			var steps struct {
				Steps []dashboard.StepEvaluation `json:"steps"`
			}
			call(t, b.Handler, http.MethodGet, "/api/delivery/steps?"+url.Values{"namespace": {h.Namespace}, "operation": {h.Name}}.Encode(), "", &steps)
			for _, s := range steps.Steps {
				for _, g := range s.Gates {
					if g.Type == dashboard.GateTypePerson && (g.By != "alice@example.com" || (g.Result == dashboard.StepPass) == (d == delivery.Reject)) {
						t.Errorf("%s %s: the Approval gate reads %s by %q (%s)", h.Name, d, g.Result, g.By, g.Reason)
					}
				}
			}
		}
	}
	if decided[delivery.Reject] == 0 || decided[delivery.Approve]+decided[delivery.AcceptUnknown] == 0 || decided[delivery.AcceptUnknown] == 0 {
		t.Fatalf("the demo offered too few decisions to hold the class: %v", decided)
	}
}

// TestEveryDecisionEventNamesItsVersion (W9 cold approver, root e): every approval or rejection the demo's Audit log
// holds names the version it decided, seeded or made in the tab: a record about a version that carries no tag of its
// own reads its subject's.
func TestEveryDecisionEventNamesItsVersion(t *testing.T) {
	b := bootFixture(t, demoFixtures()[0])
	var page auditlog.Page
	getJSON(t, b.Handler, "/api/audit?"+url.Values{"action": {"approved,rejected,accept-unknown,approve,reject"}, "limit": {"1000"}}.Encode(), &page)
	if len(page.Events) == 0 {
		t.Fatal("the demo's Audit log holds no decision")
	}
	for _, e := range page.Events {
		if e.Version == "" && !e.Dangling {
			t.Errorf("%s %s %s · %s names no version (tags %v)", e.Actor, e.Action, e.Object, e.Environment, e.Tags)
		}
	}
}

// gatesShown are the gates the decision page lists that judged the change when the person signed, as "<label>: <kind>":
// every gate on the way in but the person's own (the decision is its result), one this Stage does not run (it signs no
// result for it, and says so) and one that has not run yet (no evidence to sign).
func gatesShown(steps []dashboard.StepEvaluation) []string {
	var out []string
	for _, s := range steps {
		for _, g := range s.Gates {
			if g.In && !g.After && g.Type != dashboard.GateTypePerson && g.Result != dashboard.StepNotHere && g.Result != dashboard.StepNotRun {
				out = append(out, strings.TrimPrefix(delivery.StepGateLabel(g.Type), "the ")+": "+string(g.Verdict))
			}
		}
	}
	return out
}

// gatesSigned are the record's Gates when signed in the same form, the Approval gate's own row (the record itself) left out.
func gatesSigned(said []string) []string {
	var out []string
	for _, g := range said {
		label, result, _ := strings.Cut(strings.TrimPrefix(g, "The "), ": ")
		label, _, _ = strings.Cut(label, " (")
		if label != strings.TrimPrefix(delivery.StepGateLabel(delivery.StepGatePerson), "the ") {
			out = append(out, label+": "+result)
		}
	}
	return out
}

// TestEveryDecisionComparesWithWhatRuns (W9 cold approver, root b): every held promote is compared with the one base
// (changeBase): where the service's Changes page reads a version running in the environment (service.versionStates),
// the decision compares with that version, never "the first version" nor a record older than what runs; and it offers
// the compare page only when the catalog holds a contract of both versions.
func TestEveryDecisionComparesWithWhatRuns(t *testing.T) {
	b := bootFixture(t, demoFixtures()[0])
	if err := b.Delivery.SetPersona("alice", false); err != nil {
		t.Fatal(err)
	}
	var inbox struct {
		Held []struct{ Namespace, Name, Service, ToVersion string } `json:"held"`
	}
	call(t, b.Handler, http.MethodGet, "/api/delivery/inbox", "", &inbox)
	checked := 0
	for _, h := range inbox.Held {
		var op struct {
			Operation   *delivery.OperationObject `json:"operation"`
			Environment string                    `json:"environment"`
			Base        *dashboard.ChangeBase     `json:"base"`
		}
		call(t, b.Handler, http.MethodGet, "/api/delivery/operations/"+h.Namespace+"/"+h.Name, "", &op)
		if op.Operation == nil || op.Operation.Spec.Type != delivery.TypePromote || h.Service == "" {
			continue
		}
		var ans struct {
			Facts []struct {
				Rows []string `json:"rows"`
			} `json:"facts"`
		}
		getJSON(t, b.Handler, "/api/facts?"+url.Values{"keys": {"service.versionStates"}, "object": {h.Service}, "rows": {"1000"}}.Encode(), &ans)
		published, running := map[string]bool{}, []string{}
		for _, f := range ans.Facts {
			for _, r := range f.Rows {
				p := strings.Split(r, "\t")
				if len(p) < 3 {
					continue
				}
				published[p[0]] = p[1] != "unpublished"
				if p[0] != h.ToVersion && slices.Contains(strings.Split(p[2], ","), op.Environment) {
					running = append(running, p[0])
				}
			}
		}
		checked++
		switch {
		case len(running) > 0 && (op.Base == nil || op.Base.Source == "recorded" || op.Base.Source == "running" && !slices.Contains(running, op.Base.Version)):
			t.Errorf("%s: the Changes page reads %v running in %s, the decision compares with %+v", h.Name, running, op.Environment, op.Base)
		case op.Base != nil && op.Base.Comparable != (published[op.Base.Version] && published[h.ToVersion]):
			t.Errorf("%s: compares %s with %s, comparable %v, but the catalog holds %v", h.Name, op.Base.Version, h.ToVersion, op.Base.Comparable, published)
		}
	}
	if checked == 0 {
		t.Fatal("the demo holds no promote to compare")
	}
}
