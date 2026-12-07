package dashboard

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/fleet"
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
	for _, view := range []func(context.Context, *fleet.Query) (*fleet.Query, error){nil, shopView} {
		local := view == nil
		base := startServer(t, NewServer(Options{UI: testUI(), Auth: a.auth(false, true), View: view,
			Delivery: func(*http.Request) (DeliveryAPI, error) { return f, nil }}))
		code, body := call(t, http.MethodGet, base+"/api/delivery/caller", nil)
		expect(t, body["code"] == "RegistryUnreadable" && strings.Contains(fmt.Sprint(body), "10.0.0.1") == local,
			"registry (local %v): %d %v", local, code, body)
		down := startServer(t, NewServer(Options{UI: testUI(), Auth: a.auth(false, true), View: view,
			DeliveryInstalled: func(context.Context) (bool, error) { return false, errors.New(cause) },
			Delivery:          func(*http.Request) (DeliveryAPI, error) { return f, nil }}))
		code, body = call(t, http.MethodGet, down+"/api/delivery/caller", nil)
		expect(t, body["code"] == "ClusterUnreachable" && strings.Contains(fmt.Sprint(body), "10.0.0.1") == local,
			"cluster (local %v): %d %v", local, code, body)
	}
}
