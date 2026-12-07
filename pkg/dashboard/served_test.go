package dashboard

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/oci"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// TestRestrictedCallersReadNoTransportError: a viewer of a shared dashboard
// never reads what a registry or cluster answered at an address the server
// dialed: a RegistryUnreadable or ClusterUnreachable refusal says its
// catalog meaning, and the person running a local dashboard reads the cause
// (sec-c p12 F4).
func TestRestrictedCallersReadNoTransportError(t *testing.T) {
	const cause = "dial tcp 10.0.0.1:5000: connect: connection refused"
	a := &authed{state: AuthState{SignedIn: true}}
	f := &fakeDelivery{caller: person(), callerErr: Refuse(http.StatusBadGateway, refusal.RegistryUnreadable, cause)}
	// The person running a local dashboard reads the cause; a signed-in
	// viewer of a shared dashboard does not, with or without a view (sec-c
	// p12 fixE).
	for _, c := range callerModes(shopView) {
		local, view := c.local, c.view
		base := startServer(t, NewServer(Options{UI: testUI(), Auth: a.auth(local, !local), View: view,
			Delivery: func(*http.Request) (DeliveryAPI, error) { return f, nil }}))
		code, body := call(t, http.MethodGet, base+"/api/delivery/caller", nil)
		expect(t, body["code"] == "RegistryUnreadable" && strings.Contains(fmt.Sprint(body), "10.0.0.1") == local,
			"registry (local %v): %d %v", local, code, body)
		down := startServer(t, NewServer(Options{UI: testUI(), Auth: a.auth(local, !local), View: view,
			DeliveryInstalled: func(context.Context) (bool, error) { return false, errors.New(cause) },
			Delivery:          func(*http.Request) (DeliveryAPI, error) { return f, nil }}))
		code, body = call(t, http.MethodGet, down+"/api/delivery/caller", nil)
		expect(t, body["code"] == "ClusterUnreachable" && strings.Contains(fmt.Sprint(body), "10.0.0.1") == local,
			"cluster (local %v): %d %v", local, code, body)
	}
}

// TestRestrictedCallersReadNoCauseInReasons: every reason, note and
// unreadable entry a delivery or fleet route builds from a cluster call's
// error reads fixed words for a restricted caller (a viewer of a shared
// dashboard), and the cause for the person running a local dashboard
// (sec-c p12 fixD).
func TestRestrictedCallersReadNoCauseInReasons(t *testing.T) {
	const cause = "dial tcp 10.0.0.1:5000: connect: connection refused"
	routes := []string{
		"/api/delivery/caller", "/api/delivery/inbox", "/api/delivery/environments", "/api/delivery/autonomy",
		"/api/delivery/published", "/api/delivery/trust", "/api/delivery/history?service=payments",
		"/api/delivery/lifecycle?service=payments", "/api/delivery/refusals", "/api/delivery/progress?service=payments",
		"/api/fleet/entities/service?key=payments",
	}
	everyone := func(_ context.Context, q *fleet.Query) (*fleet.Query, error) { return q, nil }
	err := errors.New(cause)
	faults := []func(*fakeDelivery){
		func(f *fakeDelivery) { f.ladderErr = err }, func(f *fakeDelivery) { f.heartbeatErr = err },
		func(f *fakeDelivery) { f.historyErr = err }, func(f *fakeDelivery) { f.opsErr = err },
		func(f *fakeDelivery) { f.listErr = err }, func(f *fakeDelivery) { f.nsErr = err },
		func(f *fakeDelivery) { f.canErr = err }, func(f *fakeDelivery) { f.recordErr = err },
		func(f *fakeDelivery) { f.refusalsErr = err }, func(f *fakeDelivery) { f.trustErr = err },
		func(f *fakeDelivery) { f.stageErr = err }, func(f *fakeDelivery) { f.caller.PolicyErr = cause },
		func(f *fakeDelivery) { f.accessErr = cause },
	}
	for _, c := range callerModes(everyone) {
		local, view := c.local, c.view
		seen := false
		for i, fault := range faults {
			f := &fakeDelivery{caller: person(), stages: []delivery.StageObject{stage("prod", "payments", "payments", delivery.StageStatus{})}}
			f.ops = []delivery.OperationObject{operation("prod", "op-1", "payments", held("team-payments"))}
			fault(f)
			base := startDeliveryWith(t, f, Options{Fleet: ownedFleet(t), View: view, Auth: (&authed{state: AuthState{SignedIn: true}}).auth(local, !local)}, true, nil)
			for _, path := range routes {
				code, body := call(t, http.MethodGet, base+path, nil)
				leaked := strings.Contains(fmt.Sprint(body), "10.0.0.1")
				seen = seen || leaked
				if leaked && !local {
					t.Errorf("fault %d: %s answers a restricted caller the cause: %d %v", i, path, code, body)
				}
			}
		}
		expect(t, seen == local, "the local caller reads the cause: %v", seen)
	}
}

type callerMode struct {
	local bool
	view  func(context.Context, *fleet.Query) (*fleet.Query, error)
}

// callerModes is the local caller, then a shared dashboard's viewer without
// and with a view.
func callerModes(view func(context.Context, *fleet.Query) (*fleet.Query, error)) []callerMode {
	return []callerMode{{local: true}, {}, {view: view}}
}

// TestServedReasonsHideTheCause: a restricted caller's access review failure
// and delivery read refusal read fixed words; the local caller reads them.
func TestServedReasonsHideTheCause(t *testing.T) {
	const cause = "dial tcp 10.0.0.1:5000: connect: connection refused"
	remote := refusal.Remote(t.Context())
	got := servedCaller{&fakeDelivery{accessErr: cause}}.WorkloadAccess(remote, "prod", delivery.WorkloadRef{Name: "payments"})
	expect(t, got.Unverified == refusal.CauseHidden, "access review: %+v", got)
	refused := Refuse(http.StatusBadGateway, refusal.RegistryUnreadable, cause)
	expect(t, !strings.Contains(deliveryReason(remote, refused), "10.0.0.1"), "remote reason: %s", deliveryReason(remote, refused))
	expect(t, strings.Contains(deliveryReason(t.Context(), refused), "10.0.0.1"), "local reason: %s", deliveryReason(t.Context(), refused))
}

// TestImpactErrorsHideTheCauseFromARestrictedCaller: an impact read the
// registry refused or could not reach answers a restricted caller fixed
// words, never the credentials the server tried or what the address said;
// the person running a local dashboard reads both (sec-c p12 fixE item 2).
func TestImpactErrorsHideTheCauseFromARestrictedCaller(t *testing.T) {
	const cause = "dial tcp 10.0.0.1:5000: connect: connection refused"
	for _, err := range []error{
		&oci.AuthenticationError{Ref: "reg/repo", Tried: []string{"docker config"}, Err: errors.New(cause)},
		&oci.RegistryUnreachableError{Ref: "reg/repo", Err: errors.New(cause)},
		fmt.Errorf("build fleet snapshot: %s", cause),
	} {
		for remote, ctx := range map[bool]context.Context{true: refusal.Remote(t.Context()), false: t.Context()} {
			b, _ := json.Marshal(impactHTTPError(ctx, err))
			if strings.Contains(string(b), "10.0.0.1") == remote || strings.Contains(string(b), "docker config") && remote {
				t.Errorf("%T (remote %v): %s", err, remote, b)
			}
		}
	}
}

// TestNoAuthCallerIsLocalUnlessRemote: a dashboard with no identity layer
// (mode none: the in-browser demo, an embedder without Auth) answers the
// person in front of it, so a call's error reads its cause; the same server
// answering a request a remote MCP session made (refusal.Remote) reads fixed
// words (sec-c p12 fixF item 4).
func TestNoAuthCallerIsLocalUnlessRemote(t *testing.T) {
	const cause = "dial tcp 10.0.0.1:5000: connect: connection refused"
	f := &fakeDelivery{caller: person(), callerErr: Refuse(http.StatusBadGateway, refusal.RegistryUnreadable, cause)}
	srv := NewServer(Options{UI: testUI(), Delivery: func(*http.Request) (DeliveryAPI, error) { return f, nil }})
	expect(t, srv.authSummary(t.Context()).Mode == "none", "no Auth is mode none")
	for remote, leaks := range map[bool]bool{false: true, true: false} {
		ctx := t.Context()
		if remote {
			ctx = refusal.Remote(ctx)
		}
		r := httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/delivery/caller", nil)
		w := httptest.NewRecorder()
		srv.APIHandler().ServeHTTP(w, r)
		expect(t, strings.Contains(w.Body.String(), "RegistryUnreadable") && strings.Contains(w.Body.String(), "10.0.0.1") == leaks,
			"remote %v: %d %s", remote, w.Code, w.Body.String())
	}
}

// TestRestrictedCallersReadNoVerdictCause: a gate verdict the promoter
// persisted in Operation and Stage status keeps a failed call's error in
// its cause; a restricted caller reads fixed words in its place, and the
// person running a local dashboard reads it (sec-c p12 fixI).
func TestRestrictedCallersReadNoVerdictCause(t *testing.T) {
	const cause = "dial tcp 10.0.0.1:5000: connect: connection refused"
	everyone := func(_ context.Context, q *fleet.Query) (*fleet.Query, error) { return q, nil }
	for _, c := range callerModes(everyone) {
		op := operation("prod", "op-1", "payments", held("team-payments"))
		op.Status.Verdicts = []delivery.Verdict{{Gate: "health", Phase: "verify", Result: delivery.Unknown, Message: refusal.CauseInVerdict, Cause: cause}}
		f := &fakeDelivery{caller: person(), stages: []delivery.StageObject{stage("prod", "payments", "payments", delivery.StageStatus{})},
			ops: []delivery.OperationObject{op}}
		base := startDeliveryWith(t, f, Options{Fleet: ownedFleet(t), View: c.view, Auth: (&authed{state: AuthState{SignedIn: true}}).auth(c.local, !c.local)}, true, nil)
		code, body := call(t, http.MethodGet, base+"/api/delivery/operations/prod/op-1", nil)
		s := fmt.Sprint(body)
		expect(t, code == http.StatusOK && strings.Contains(s, "10.0.0.1") == c.local && strings.Contains(s, refusal.CauseHidden) != c.local,
			"local %v: %d %v", c.local, code, body)
		if !c.local {
			continue
		}
		// The listed operation the host shares is never changed by a
		// remote caller's answer.
		expect(t, f.ops[0].Status.Verdicts[0].Cause == cause, "shared operation: %+v", f.ops[0].Status.Verdicts)
	}
}
