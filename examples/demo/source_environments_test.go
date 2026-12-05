package main

import (
	"slices"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// TestDemoEnvironmentFixture: pr-482 is an environment entity declared by
// checkout-web on environment-vcluster.
func TestDemoEnvironmentFixture(t *testing.T) {
	d, err := fleet.NewQuery(demoFleet(t)).EntityDetail(fleet.KindEnvironment, demoPreviewEnv)
	if err != nil {
		t.Fatal(err)
	}
	e := d.Environment
	if len(e.Declarations) != 1 || e.Declarations[0].Service.Label != "checkout-web" || e.Declarations[0].OfferingDigest == "" || !e.Preview {
		t.Errorf("declarations = %+v preview %v", e.Declarations, e.Preview)
	}
	if e.Offering == nil || e.Offering.Key != "environment-vcluster" {
		t.Errorf("offering = %+v", e.Offering)
	}
}

// TestDemoEnvironmentRunning: pr-482 is Ready as reported, joined as the
// member it produced, with two services running there.
func TestDemoEnvironmentRunning(t *testing.T) {
	d, err := fleet.NewQuery(demoFleet(t)).EntityDetail(fleet.KindEnvironment, demoPreviewEnv)
	if err != nil {
		t.Fatal(err)
	}
	e := d.Environment
	if e.Provisioning == nil || e.Provisioning.Phase != "Ready" || e.Join != fleet.JoinJoined || e.Cluster == nil || e.Cluster.ID != demoPreviewClusterUID {
		t.Errorf("provisioning %+v join %q cluster %+v", e.Provisioning, e.Join, e.Cluster)
	}
	if e.Running != 2 || e.Services == nil || e.Services.Total != 2 {
		t.Errorf("running %d services %+v", e.Running, e.Services)
	}
}

// TestDemoOfferingTargets: environment-cloud's prod-eu target is
// unavailable and dev-eu available.
func TestDemoOfferingTargets(t *testing.T) {
	o, err := fleet.NewQuery(demoFleet(t)).EntityDetail(fleet.KindOffering, "environment-cloud")
	if err != nil {
		t.Fatal(err)
	}
	states := map[string]fleet.EnvironmentTarget{}
	for _, it := range o.Offering.Targets.Items {
		states[it.Name] = it
	}
	if states["prod-eu"].State != fleet.TargetUnavailable || states["prod-eu"].Code != string(refusal.ProviderConfigMissing) || states["dev-eu"].State != fleet.TargetAvailable {
		t.Errorf("targets = %+v", states)
	}
}

// TestDemoEnvironmentDeleteHeld: the delete of pr-301, which no accepted
// revision declares any more and which was created persistent, waits for
// a person with EnvironmentDeleteNeedsPerson.
func TestDemoEnvironmentDeleteHeld(t *testing.T) {
	d, err := newDemoDelivery(time.Now, nil)
	if err != nil {
		t.Fatal(err)
	}
	o := d.op(demoDeliveryNamespace, demoRetiredEnv+"-provision-7f3c1")
	if o == nil || o.Spec.Stage != "" || o.Spec.Environment != demoRetiredEnv || o.Status.Phase != delivery.PhaseHeld || !o.Status.Plan.Floor.Human {
		t.Fatalf("operation = %+v", o)
	}
	if c := o.Status.Plan.Provision.Changes; len(c) != 1 || c[0].Action != delivery.ProvisionDelete {
		t.Errorf("changes = %+v", c)
	}
	if !slices.ContainsFunc(o.Status.Verdicts, func(v delivery.Verdict) bool {
		return v.Gate == delivery.GateDestructive && v.Citation["code"] == string(refusal.EnvironmentDeleteNeedsPerson)
	}) {
		t.Errorf("verdicts = %+v", o.Status.Verdicts)
	}
}
