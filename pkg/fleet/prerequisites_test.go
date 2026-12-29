package fleet_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestPrerequisitesOfARevision (R15-fields): GET /api/fleet/prerequisites
// answers a published revision by the one rule the plan answers: its newest
// revision by default, in every environment a target runs it in, each
// gateway read from the view with its targets and its Stages; a named
// digest answers that revision.
func TestPrerequisitesOfARevision(t *testing.T) {
	q := fleet.NewQuery(testutil.BuildCanonical(t, testutil.CanonicalPrerequisites(t)))
	v, err := q.Prerequisites(fleet.PrerequisitesQuery{Service: "orders", Stages: func(s string) []string { return []string{"prod"} }})
	if err != nil {
		t.Fatal(err)
	}
	if !newestRevisionFindings(v) {
		t.Fatalf("%+v", v)
	}
	// R15-fields: each route's address and whether it answers are served beside the findings it waits on
	if !newestRevisionRoutes(v) {
		t.Fatalf("routes: %+v", v.Routes)
	}
	if v.Certificates == nil {
		t.Fatalf("certificates are served, empty when none: %+v", v)
	}
	v, err = q.Prerequisites(fleet.PrerequisitesQuery{Service: "orders", Revision: "sha256:" + strings.Repeat("1", 64), Environments: []string{"test"}, Delivered: true})
	if err != nil || len(v.Findings) != 1 || v.Findings[0].Code != refusal.GatewayNotRunning || v.Findings[0].Request != "Please deliver edge in test: orders' address https://orders.acme.io/ answers there only once edge runs there." {
		t.Fatalf("named revision: %+v %v", v, err)
	}
	var nf *fleet.NotFoundError
	if _, err := q.Prerequisites(fleet.PrerequisitesQuery{Service: "orders", Revision: "sha256:nope"}); !errors.As(err, &nf) {
		t.Errorf("unknown revision: %v", err)
	}
	if _, err := q.Prerequisites(fleet.PrerequisitesQuery{Service: "nobody"}); err == nil {
		t.Error("unknown service")
	}
	// the read a gateway's Running takes, served to the kernel's Running port: no target reports edge running anywhere
	if got := q.TargetEnvironments("edge"); got == nil || len(got) != 0 || q.TargetEnvironments("nobody") != nil {
		t.Errorf("target environments: %v", got)
	}
}

// newestRevisionFindings is whether v answers orders' newest revision in prod
// with its three findings in order: edge's missing certificate, the DNS record
// to request and edge not running there.
func newestRevisionFindings(v *fleet.PrerequisitesView) bool {
	return len(v.Environments) == 1 && v.Environments[0] == "prod" && v.Revision == "sha256:"+strings.Repeat("2", 64) && len(v.Findings) == 3 &&
		v.Findings[0].Code == refusal.GatewayCertMissing && v.Findings[0].Host == "orders.other.io" && v.Findings[0].Who == "team edge" &&
		v.Findings[1].Code == refusal.HostNeedsDnsRecord && v.Findings[1].Fix == "Request the DNS record from platform, or use an address under acme.io." &&
		v.Findings[2].Code == refusal.GatewayNotRunning && v.Findings[2].Request == "Please start edge in prod: orders' address https://orders.other.io/ answers there only once edge runs there."
}

// newestRevisionRoutes is whether v serves orders' two routes: gone's address
// answering, and edge's one address not answering yet, waiting on the three
// findings, with the route's words.
func newestRevisionRoutes(v *fleet.PrerequisitesView) bool {
	return len(v.Routes) == 2 && v.Routes[1].Gateway == "gone" && v.Routes[1].Addresses[0].Answers && v.Routes[0].Gateway == "edge" && len(v.Routes[0].Addresses) == 1 && v.Routes[0].Addresses[0].Host == "orders.other.io" &&
		!v.Routes[0].Addresses[0].Answers && len(v.Routes[0].Addresses[0].WaitsOn) == 3 && strings.HasPrefix(v.Routes[0].Said, "route configured, ")
}

// TestGatewayFit (R15-fields): whether a shared gateway is offered to a
// service is the server's rule over the gateway's newest revision and its
// Stages (pkg/prereq SharedFit); a gateway the view does not hold is unread.
func TestGatewayFit(t *testing.T) {
	q := fleet.NewQuery(testutil.BuildCanonical(t, testutil.CanonicalPrerequisites(t)))
	prod := func(string) []string { return []string{"prod"} }
	if v := q.GatewayFit("pay", "edge", []string{"prod"}, prod); !edgeRefusedForPay(v) {
		t.Fatalf("%+v", v)
	}
	if v := q.GatewayFit("pay", "edge", []string{"dev"}, prod); v.Why != "not offered: it runs in none of the environments pay runs in" {
		t.Fatalf("apart: %+v", v)
	}
	if v := q.GatewayFit("pay", "edge", []string{"dev"}, nil); v.Why == "" || strings.Contains(v.Why, "none of the environments") {
		t.Fatalf("no Stages read: %+v", v)
	}
	if v := q.GatewayFit("pay", "gone", []string{"prod"}, prod); !gatewayUnread(v) {
		t.Fatalf("unread: %+v", v)
	}
	// R15-fields: with no service, only what is read of the gateway, in the environments asked
	if v := q.GatewayFit("", "edge", []string{"prod"}, prod); !v.Read || v.Domains["prod"] != "acme.io" || v.Why != "" || len(v.Addresses) != 0 || v.Address != "" {
		t.Fatalf("gateway only: %+v", v)
	}
}

// edgeRefusedForPay is whether v refuses edge to pay in prod for its
// certificate, having read edge's certificate and base domain.
func edgeRefusedForPay(v *fleet.GatewayFitView) bool {
	return v.Gateway == "edge" && v.Why == "not offered: its certificate covers only *.acme.io, not pay.prod.acme.io" &&
		len(v.Addresses) == 1 && v.Addresses[0].Host == "pay.prod.acme.io" && v.Address == "pay.acme.io" && v.Read && v.Domains["prod"] == "acme.io" && slices.Equal(v.Certs, []string{"*.acme.io"})
}

// gatewayUnread is whether v answers a gateway Pacto has not read: not
// offered yet, with no address, certificate or base domain.
func gatewayUnread(v *fleet.GatewayFitView) bool {
	return v.Why == "not offered yet: Pacto has not read its certificate and base domains" && v.Addresses[0].Host == "" && v.Address == "" && !v.Read && v.Certs == nil && v.Domains == nil
}
