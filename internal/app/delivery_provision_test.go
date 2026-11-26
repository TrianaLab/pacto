package app

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// TestClientPlanSourcesProvision: the client reads a provision's consumer
// contract through the apply repository's registry client, checks the
// offerings' signatures and reads the provisioning reports only with the
// readers it was given, and otherwise says they are unread.
func TestClientPlanSourcesProvision(t *testing.T) {
	ctx := context.Background()
	d, _, _ := deliveryFixture(t, "bob", nil, nil)
	stage, err := d.Stage(ctx, "prod", "payments-prod")
	if err != nil {
		t.Fatal(err)
	}
	if r := (planSources{d}).Contract(ctx, *stage, "oci://reg/pactos/payments@"+dlD); r.Bundle == nil || r.Bundle.Contract.Service.Version != "1.1.0" || r.Digest != dlD {
		t.Fatalf("contract: %+v", r)
	}
	gone := *stage
	gone.Spec.ApplyRef = delivery.ApplyRef{Kind: delivery.ApplierHelmRelease, Name: "gone"}
	if r := (planSources{d}).Contract(ctx, gone, "oci://reg/pactos/payments@"+dlD); r.Bundle != nil || !strings.Contains(r.Err, "gone") {
		t.Fatalf("unreadable applier: %+v", r)
	}
	if got := (planSources{d}).Offerings(ctx, *stage, []string{"x"}); got != nil {
		t.Errorf("no checker: %+v", got)
	}
	if raws, why := (planSources{d}).Provisioned(ctx); raws != nil || why != noProvisioningReports {
		t.Errorf("no reader: %+v %q", raws, why)
	}
	var asked []string
	d.Offerings = func(_ context.Context, refs []string) []delivery.OfferingRevision {
		asked = refs
		return []delivery.OfferingRevision{{Ref: refs[0]}}
	}
	d.Provisioned = func(context.Context) ([]fleet.RawProvisioning, string) {
		return []fleet.RawProvisioning{{Service: "orders"}}, ""
	}
	if got := (planSources{d}).Offerings(ctx, *stage, []string{"x"}); len(got) != 1 || !slices.Equal(asked, []string{"x"}) {
		t.Errorf("checker: %+v %v", got, asked)
	}
	if got := (planSources{d}).Offerings(ctx, *stage, nil); got != nil {
		t.Errorf("no refs: %+v", got)
	}
	if raws, why := (planSources{d}).Provisioned(ctx); len(raws) != 1 || why != "" {
		t.Errorf("reader: %+v %q", raws, why)
	}
}
