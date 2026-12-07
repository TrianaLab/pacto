package dashboard

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// reachedFake is the sample cluster whose payments Stage moved to dRun,
// whose contract is the fleet's payments revision, by a signed record.
func reachedFake() *fakeDelivery {
	f := sampleCluster("acme:team-payments")
	f.contract = "oci://r/payments@" + dContract
	f.history = &delivery.History{Stage: delivery.StageNow{Name: "payments"}, Source: "records", Completeness: "complete", Verified: true, Entries: []delivery.HistoryEntry{{Operation: "ship",
		Kind: delivery.RecordOperation, Record: "rec-1", Outcome: delivery.Succeeded, Pointer: &delivery.PointerChange{After: dRun},
		Applied: "2026-11-01T00:00:00Z"}}}
	return f
}

// startReached serves f over a fleet holding the payments revision.
func startReached(t *testing.T, f *fakeDelivery) string {
	t.Helper()
	return startDeliveryWith(t, f, Options{Fleet: revisionFleet(t, contractRev("payments", dContract)),
		Auth: (&authed{state: AuthState{SignedIn: true}}).auth(false, true)}, true, nil)
}

// entityChanges is the payments service's changes as base answers them.
func entityChanges(t *testing.T, base, query string) fleet.ChangeHistoryPreview {
	t.Helper()
	resp, err := http.Get(base + "/api/fleet/entities/service?key=payments" + query)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close() //nolint:errcheck
	var out struct {
		Service struct {
			Changes fleet.ChangeHistoryPreview `json:"changes"`
		} `json:"service"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("%d %v", resp.StatusCode, err)
	}
	return out.Service.Changes
}

func TestEntityReachedUsesCallerDelivery(t *testing.T) {
	h := entityChanges(t, startReached(t, reachedFake()), "&reached=true")
	expect(t, h.Times == fleet.TimesRead && len(h.Items) > 0, "changes %+v", h)
	want := fleet.ChangeReach{Namespace: "prod", Stage: "payments", At: "2026-11-01T00:00:00Z", Record: "rec-1", Verified: true}
	expect(t, len(h.Items[0].Reached) == 1 && h.Items[0].Reached[0] == want, "reached %+v", h.Items[0].Reached)
}

func TestEntityReachedNotCached(t *testing.T) {
	base := startReached(t, reachedFake())
	entityChanges(t, base, "&reached=true")
	h := entityChanges(t, base, "")
	expect(t, h.Times == fleet.TimesNotRead && h.Items[0].Reached == nil, "a later answer without reached carries none: %+v", h)
}

func TestEntityReachedForbiddenHidden(t *testing.T) {
	f := reachedFake()
	f.forbidAll, f.nsErr = true, Refuse(http.StatusForbidden, refusal.ClusterRefused, "namespaces is forbidden")
	h := entityChanges(t, startReached(t, f), "&reached=true")
	expect(t, h.Times == fleet.TimesHidden && strings.Contains(h.TimesReason, "forbidden"), "changes %+v", h)
}

// A caller allowed to list Stages in no namespace (cluster-wide refused, every
// namespace refused or none allowed) reads hidden, never "time not recorded".
func TestEntityReachedNoNamespaceAllowedHidden(t *testing.T) {
	for name, set := range map[string]func(*fakeDelivery){
		"none allowed":  func(f *fakeDelivery) { f.stageNS = []string{} },
		"each refused":  func(f *fakeDelivery) { f.stageNS, f.forbid = []string{"prod"}, map[string]bool{"prod": true} },
		"guess refused": func(f *fakeDelivery) { f.stageNS, f.forbid = nil, map[string]bool{"prod": true} },
	} {
		f := reachedFake()
		f.forbidAll = true
		set(f)
		h := entityChanges(t, startReached(t, f), "&reached=true")
		expect(t, h.Times == fleet.TimesHidden && strings.Contains(h.Lines()[0], "time hidden"), "%s: changes %+v lines %q", name, h, h.Lines())
	}
}

func TestReachedHiddenKeepsEventCount(t *testing.T) {
	f := reachedFake()
	base := startReached(t, f)
	plain := entityChanges(t, base, "")
	f.forbidAll, f.nsErr = true, Refuse(http.StatusForbidden, refusal.ClusterRefused, "namespaces is forbidden")
	hidden := entityChanges(t, base, "&reached=true")
	expect(t, hidden.Times == fleet.TimesHidden && hidden.Total == plain.Total && len(hidden.Items) == len(plain.Items), "hidden %+v plain %+v", hidden, plain)
}

func TestEntityReachedPartialNamespaces(t *testing.T) {
	f := reachedFake()
	f.forbidAll, f.stageNS, f.forbid = true, []string{"prod", "books"}, map[string]bool{"books": true}
	h := entityChanges(t, startReached(t, f), "&reached=true")
	expect(t, h.Times == fleet.TimesPartial && len(h.TimesUnreadable) == 1 && strings.Contains(h.TimesUnreadable[0], "books"), "changes %+v", h)
	expect(t, len(h.Items[0].Reached) == 1, "what was read still counts: %+v", h.Items[0])
	// A Stage whose history cannot be read is named too.
	f = reachedFake()
	f.historyErr = errors.New("records down")
	h = entityChanges(t, startReached(t, f), "&reached=true")
	expect(t, h.Times == fleet.TimesPartial && strings.Contains(h.TimesUnreadable[0], "prod/payments: "+refusal.CauseHidden), "changes %+v", h)
}

// What was read but leaves a time in doubt is partial and named, never
// "time not recorded": a history that may lack earlier moves, or a moved
// artifact the registry would not describe.
func TestEntityReachedDoubtsPartial(t *testing.T) {
	f := reachedFake()
	f.history.Source, f.history.Completeness = delivery.SourceStatus, "partial"
	h := entityChanges(t, startReached(t, f), "&reached=true")
	expect(t, h.Times == fleet.TimesPartial && slices.Contains(h.TimesUnreadable, "prod/payments: earlier moves may be missing"), "changes %+v", h)
	f = reachedFake()
	f.history.Entries[0].Pointer.After = "sha256:unreadable"
	h = entityChanges(t, startReached(t, f), "&reached=true")
	expect(t, h.Times == fleet.TimesPartial && slices.Contains(h.TimesUnreadable, "sha256:unreadable: its artifact could not be read") &&
		!strings.HasSuffix(h.Lines()[0], "time not recorded"), "changes %+v", h)
}

func TestReachedPartialNamespacesNotRecordedWording(t *testing.T) {
	f := reachedFake()
	f.forbidAll, f.stageNS, f.forbid = true, []string{"prod", "books"}, map[string]bool{"books": true}
	f.history = &delivery.History{}
	h := entityChanges(t, startReached(t, f), "&reached=true")
	expect(t, strings.Contains(h.Lines()[0], "time not recorded in the Stages read ("), "lines %q", h.Lines())
}

func TestEntityReachedDeliveryForErrorNotRead(t *testing.T) {
	base := startServer(t, NewServer(Options{UI: testUI(), Fleet: revisionFleet(t, contractRev("payments", dContract)),
		DeliveryInstalled: func(context.Context) (bool, error) { return false, errors.New("connection refused") },
		Delivery:          func(*http.Request) (DeliveryAPI, error) { return reachedFake(), nil }}))
	h := entityChanges(t, base, "&reached=true")
	expect(t, h.Times == fleet.TimesNotRead && !strings.Contains(h.TimesReason, "connection refused") && h.TimesReason != "", "changes %+v", h)
	// Any other list error reads nothing either.
	f := reachedFake()
	f.listErr = errors.New("apiserver down")
	h = entityChanges(t, startReached(t, f), "&reached=true")
	expect(t, h.Times == fleet.TimesNotRead && strings.Contains(h.TimesReason, refusal.CauseHidden), "changes %+v", h)
}

func TestEntityReachedNoDeliveryHost(t *testing.T) {
	base := startServer(t, NewServer(Options{UI: testUI(), Fleet: revisionFleet(t, contractRev("payments", dContract))}))
	h := entityChanges(t, base, "&reached=true")
	expect(t, h.Times == fleet.TimesNotRead && strings.Contains(h.TimesReason, "no cluster"), "changes %+v", h)
}

// serviceBudgets is the payments service's error budgets as base answers
// them with errorBudget=true.
func serviceBudgets(t *testing.T, base string) fleet.ServiceErrorBudgets {
	t.Helper()
	resp, err := http.Get(base + "/api/fleet/service?key=payments&errorBudget=true")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close() //nolint:errcheck
	var out struct {
		ErrorBudgets *fleet.ServiceErrorBudgets `json:"errorBudgets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || resp.StatusCode != http.StatusOK || out.ErrorBudgets == nil {
		t.Fatalf("%d %v %+v", resp.StatusCode, err, out)
	}
	return *out.ErrorBudgets
}

// TestServiceErrorBudgetsReadAsCaller: the service detail reads, as the
// caller, each Stage's budget when asked; what the caller may not list is
// hidden or partial, and a host or list that cannot be read is not read.
func TestServiceErrorBudgetsReadAsCaller(t *testing.T) {
	b := serviceBudgets(t, startReached(t, reachedFake()))
	expect(t, b.Read == fleet.BudgetsRead && len(b.Items) == 1, "read %+v", b)
	f := reachedFake()
	f.forbidAll, f.stageNS, f.forbid = true, []string{"prod", "books"}, map[string]bool{"books": true}
	b = serviceBudgets(t, startReached(t, f))
	expect(t, b.Read == fleet.BudgetsPartial && len(b.Unreadable) == 1, "partial %+v", b)
	f = reachedFake()
	f.forbidAll, f.nsErr = true, Refuse(http.StatusForbidden, refusal.ClusterRefused, "namespaces is forbidden")
	b = serviceBudgets(t, startReached(t, f))
	expect(t, b.Read == fleet.BudgetsHidden && strings.Contains(b.Reason, "forbidden"), "forbidden %+v", b)
	f = reachedFake()
	f.forbidAll, f.stageNS = true, []string{}
	b = serviceBudgets(t, startReached(t, f))
	expect(t, b.Read == fleet.BudgetsHidden && strings.Contains(b.Reason, "any namespace"), "none allowed %+v", b)
	f = reachedFake()
	f.listErr = errors.New("apiserver down")
	b = serviceBudgets(t, startReached(t, f))
	expect(t, b.Read == fleet.BudgetsNotRead && strings.Contains(b.Reason, refusal.CauseHidden), "list error %+v", b)
	base := startServer(t, NewServer(Options{UI: testUI(), Fleet: revisionFleet(t, contractRev("payments", dContract)),
		DeliveryInstalled: func(context.Context) (bool, error) { return false, errors.New("connection refused") },
		Delivery:          func(*http.Request) (DeliveryAPI, error) { return reachedFake(), nil }}))
	b = serviceBudgets(t, base)
	expect(t, b.Read == fleet.BudgetsNotRead && b.Reason != "" && !strings.Contains(b.Reason, "connection refused"), "deliveryFor %+v", b)
	base = startServer(t, NewServer(Options{UI: testUI(), Fleet: revisionFleet(t, contractRev("payments", dContract))}))
	b = serviceBudgets(t, base)
	expect(t, b.Read == fleet.BudgetsNotRead && strings.Contains(b.Reason, "no cluster"), "no host %+v", b)
	// An unknown service is the lookup's error, and an unreadable fleet its own.
	resp, err := http.Get(base + "/api/fleet/service?key=nope")
	expect(t, err == nil && resp.StatusCode == http.StatusNotFound, "unknown: %v %v", err, resp)
	resp.Body.Close() //nolint:errcheck,gosec
	base = startServer(t, NewServer(Options{UI: testUI(), Fleet: func(context.Context) (*fleet.Query, error) { return nil, errors.New("fleet down") }}))
	resp, err = http.Get(base + "/api/fleet/service?key=payments")
	expect(t, err == nil && resp.StatusCode >= 400, "fleet down: %v %v", err, resp)
	resp.Body.Close() //nolint:errcheck,gosec
}
