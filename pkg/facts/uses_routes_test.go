package facts

import (
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestServiceUsesListsTheGatewayOfEachRoute (cold test r4 C11, r17 B2): a route's shared gateway is a service the
// service uses, so the Uses rows the service page draws (the served service.uses rows, RC12) carry it and its row says
// where the route answers; before, the rows were its dependencies only and the route's row was never drawn.
func TestServiceUsesListsTheGatewayOfEachRoute(t *testing.T) {
	q := fleet.NewQuery(testutil.BuildCanonical(t, testutil.CanonicalPrerequisites(t)))
	if got, err := serviceUses(q, Scope{Object: "orders"}); err != nil || !slices.Equal(got, []string{"edge", "gone"}) {
		t.Errorf("service.uses of orders = %v %v, want each route's gateway once", got, err)
	}
	if got, err := serviceUses(q, Scope{Object: "edge"}); err != nil || len(got) != 0 {
		t.Errorf("a service with no dependency and no route uses nothing: %v %v", got, err)
	}
}
