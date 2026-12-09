/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package crossplaneadapter

import (
	"slices"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	k8stesting "k8s.io/client-go/testing"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/envoffering"
	"github.com/trianalab/pacto/v4/pkg/evidence"
)

// envChange is the create of environment pr-482 on an offering that
// produces a cluster, as the environment plan names it.
func envChange(offering string) delivery.ProvisionChange {
	return delivery.ProvisionChange{Action: delivery.ProvisionCreate, Configuration: "environment", Produces: envoffering.ProducesCluster,
		Namespace: delivery.EnvironmentNamespaceOf("pr-482"), Name: delivery.ResourceName("", "pr-482", "environment", "pr-482"),
		Offering: offering, Class: "small", DeletionPolicy: delivery.DeletionOrphan}
}

// withCluster sets the InterfaceV1 status fields of u.
func withCluster(u *unstructured.Unstructured, uid, issuer, key string) {
	for path, v := range map[string]string{"uid": uid, "oidcIssuer": issuer, "memberKeyID": key} {
		if v != "" {
			_ = unstructured.SetNestedField(u.Object, v, "status", "cluster", path)
		}
	}
}

func TestRenderEnvironmentInManagedNamespace(t *testing.T) {
	for _, offering := range []string{"postgresqlinstance", "bucket"} {
		c := envChange(offering)
		obj, err := Render(c, map[string]any{"class": "small"}, classes, nil, delivery.ServiceRef{}, "pr-482", 3, "rec-3", xrds(t))
		if err != nil {
			t.Fatal(err)
		}
		if obj.GetNamespace() != "pacto-env-pr-482" || obj.GetName() != c.Name || obj.GetLabels()[LabelEnvironment] != "pr-482" {
			t.Errorf("%s: object %s/%s labels %v", offering, obj.GetNamespace(), obj.GetName(), obj.GetLabels())
		}
		if secret := str(t, obj, claimSecretRef...); offering == "bucket" && secret != "pr-482-kubeconfig" {
			t.Errorf("the Claim names connection Secret %q, want pr-482-kubeconfig", secret)
		}
	}
}

func TestClusterOfReadsInterfaceV1(t *testing.T) {
	u := &unstructured.Unstructured{Object: map[string]any{}}
	withCluster(u, "4b2a-uid", "https://oidc.pr-482.example", "member-1")
	got, missing := clusterOf(u, "pacto-env-pr-482", "pr-482")
	want := evidence.ProducedCluster{UID: "4b2a-uid", OIDCIssuer: "https://oidc.pr-482.example", MemberKeyID: "member-1",
		KubeconfigSecret: "pacto-env-pr-482/pr-482-kubeconfig"}
	if got == nil || *got != want || missing != nil {
		t.Fatalf("cluster = %+v, missing %v", got, missing)
	}
}

func TestClusterOfMissingKeyIsMismatch(t *testing.T) {
	u := &unstructured.Unstructured{Object: map[string]any{}}
	withCluster(u, "4b2a-uid", "https://oidc.pr-482.example", "")
	ready := func() *outcome { return &outcome{phase: evidence.PhaseReady, mismatches: []string{"spec.size"}} }
	o := ready()
	observeCluster(o, delivery.ProvisionIntentChange{ProvisionChange: envChange("x")}, u, "pr-482")
	if o.cluster != nil || !slices.Equal(o.mismatches, []string{"spec.size", "status.cluster.memberKeyID"}) || o.phase != evidence.PhaseReady {
		t.Fatalf("outcome = %+v; want Ready, no cluster, the missing path a mismatch", o)
	}
	// A value the report could not carry reads as a mismatch on the status.
	withCluster(u, "", "", "member 1")
	o = ready()
	observeCluster(o, delivery.ProvisionIntentChange{ProvisionChange: envChange("x")}, u, "pr-482")
	if o.cluster != nil || !slices.Equal(o.mismatches, []string{"spec.size", "status.cluster"}) {
		t.Fatalf("outcome = %+v", o)
	}
	// Neither a change of a service nor a composite not yet Ready is read.
	withCluster(u, "", "", "member-1")
	o = ready()
	observeCluster(o, delivery.ProvisionIntentChange{ProvisionChange: change(delivery.ProvisionCreate)}, u, "staging")
	notReady := &outcome{phase: evidence.PhaseProvisioning}
	observeCluster(notReady, delivery.ProvisionIntentChange{ProvisionChange: envChange("x")}, u, "pr-482")
	if o.cluster != nil || len(o.mismatches) != 1 || notReady.cluster != nil || notReady.mismatches != nil {
		t.Fatalf("outcomes = %+v %+v", o, notReady)
	}
}

// The adapter's signed report of an environment carries the cluster its
// composite reports once Ready.
func TestRunnerReportsProducedCluster(t *testing.T) {
	e := newAdapterEnv(t)
	e.dyn.PrependReactor("create", "postgresqlinstances", func(a k8stesting.Action) (bool, runtime.Object, error) {
		withCluster(a.(k8stesting.CreateActionImpl).GetObject().(*unstructured.Unstructured), "4b2a-uid", "https://oidc.example", "member-1")
		return false, nil, nil
	})
	p := intent(1, delivery.ProvisionCreate, values(20))
	p.Changes[0].Produces = envoffering.ProducesCluster
	p.PlanDigest = delivery.ProvisionPlanDigest([]delivery.ProvisionChange{p.Changes[0].ProvisionChange})
	e.push(e.key, p)
	e.tick()
	got := provisioned(t, e.reports()[0])
	if got.Cluster == nil || got.Cluster.UID != "4b2a-uid" || got.Cluster.KubeconfigSecret != "team-billing/staging-kubeconfig" {
		t.Fatalf("report %+v", got)
	}
}
