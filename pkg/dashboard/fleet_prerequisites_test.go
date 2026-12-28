package dashboard

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestFleetPrerequisitesRoute (R15-fields): the route answers a published
// revision's prerequisites by the one rule (pkg/prereq), each gateway's
// Stages read as GET /api/delivery/environments lists them: a gateway its
// Stage delivers to prod that no target runs is asked to start there, one
// no Stage delivers (or whose Stages do not read) to be delivered. An
// unknown service is 404.
func TestFleetPrerequisitesRoute(t *testing.T) {
	q := fleet.NewQuery(testutil.BuildCanonical(t, testutil.CanonicalPrerequisites(t)))
	path := "/api/fleet/prerequisites?service=orders&environments=prod&delivered=true"
	notRunning := func(v fleet.PrerequisitesView) string {
		for _, f := range v.Findings {
			if f.Code == refusal.GatewayNotRunning {
				return f.Request
			}
		}
		return ""
	}
	api := &fakeDelivery{stages: []delivery.StageObject{stage("prod", "edge", "edge", delivery.StageStatus{}), stage("prod", "edge-again", "edge", delivery.StageStatus{})}}
	var v fleet.PrerequisitesView
	getJSON(t, startDeliveryAPI(t, api, Options{Fleet: fleetOf(q)})+path, http.StatusOK, &v)
	if v.Service != "orders" || len(v.Environments) != 1 || !strings.HasPrefix(notRunning(v), "Please start edge in prod:") {
		t.Fatalf("delivered by a Stage: %+v", v)
	}
	for name, api := range map[string]DeliveryAPI{"no Stage reads": &fakeDelivery{listErr: errors.New("down")}, "no delivery": nil} {
		v = fleet.PrerequisitesView{}
		getJSON(t, startDeliveryAPI(t, api, Options{Fleet: fleetOf(q)})+path, http.StatusOK, &v)
		if !strings.HasPrefix(notRunning(v), "Please deliver edge in prod:") {
			t.Errorf("%s: %+v", name, v)
		}
	}
	expectStatus(t, startDeliveryAPI(t, nil, Options{Fleet: fleetOf(q)})+"/api/fleet/prerequisites?service=nobody", http.StatusNotFound)
}

// TestFleetGatewayFitRoute: the route answers whether a shared gateway is
// offered to a service with the gateway's Stages read as GET
// /api/delivery/environments lists them: a gateway its Stages deliver only
// to staging is not offered to a service in prod, while a host that reads
// no delivery judges it on what the gateway serves alone.
func TestFleetGatewayFitRoute(t *testing.T) {
	q := fleet.NewQuery(testutil.BuildCanonical(t, testutil.CanonicalPrerequisites(t)))
	path := "/api/fleet/gateway-fit?service=orders&gateway=edge&environments=prod"
	var v fleet.GatewayFitView
	api := &fakeDelivery{stages: []delivery.StageObject{stage("staging", "edge", "edge", delivery.StageStatus{})}}
	getJSON(t, startDeliveryAPI(t, api, Options{Fleet: fleetOf(q)})+path, http.StatusOK, &v)
	if !v.Read || v.Why != "not offered: it runs in none of the environments orders runs in" {
		t.Fatalf("delivered to staging only: %+v", v)
	}
	v = fleet.GatewayFitView{}
	getJSON(t, startServer(t, NewServer(Options{Fleet: fleetOf(q), UI: testUI(), MiraURL: "http://mira"}))+path, http.StatusOK, &v)
	if !v.Read || v.Gateway != "edge" || strings.Contains(v.Why, "runs in none") {
		t.Fatalf("no delivery read: %+v", v)
	}
}
