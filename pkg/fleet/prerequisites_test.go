package fleet_test

import (
	"errors"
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
	if len(v.Environments) != 1 || v.Environments[0] != "prod" || v.Revision != "sha256:"+strings.Repeat("2", 64) || len(v.Findings) != 3 ||
		v.Findings[0].Code != refusal.GatewayCertMissing || v.Findings[0].Host != "orders.other.io" || v.Findings[0].Who != "team edge" ||
		v.Findings[1].Code != refusal.HostNeedsDnsRecord || v.Findings[1].Fix != "Request the DNS record from platform, or use an address under acme.io." ||
		v.Findings[2].Code != refusal.GatewayNotRunning || v.Findings[2].Request != "Please start edge in prod: orders' address https://orders.other.io/ answers there only once edge runs there." {
		t.Fatalf("%+v", v)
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
}
