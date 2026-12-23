/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package crossplaneadapter

import (
	"slices"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	k8stesting "k8s.io/client-go/testing"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/envoffering"
	"github.com/trianalab/pacto/v5/pkg/evidence"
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

// TestEnvironmentDeletePropagation: an environment the plan deletes with
// policy Delete takes what it composed with it; one whose offering keeps
// state is deleted orphaning what it composed, so its volumes stay.
func TestEnvironmentDeletePropagation(t *testing.T) {
	for policy, want := range map[string]metav1.DeletionPropagation{
		delivery.DeletionDelete: metav1.DeletePropagationBackground,
		delivery.DeletionOrphan: metav1.DeletePropagationOrphan,
	} {
		c := envChange("postgresqlinstance")
		c.Stateful, c.DeletionPolicy = policy == delivery.DeletionOrphan, policy
		obj, err := Render(c, map[string]any{"class": "small"}, classes, nil, delivery.ServiceRef{}, "pr-482", 3, "rec-3", xrds(t))
		if err != nil {
			t.Fatal(err)
		}
		if obj.GetAnnotations()[AnnotationDeletionPolicy] != policy {
			t.Errorf("%s: annotations %v", policy, obj.GetAnnotations())
		}
		c.Action = delivery.ProvisionDelete
		opts, why := DeleteOptions(obj, c)
		if why != "" || opts.PropagationPolicy == nil || *opts.PropagationPolicy != want {
			t.Errorf("%s: opts %+v, why %q, want %s", policy, opts, why, want)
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

// TestClusterOfReadsTheIssuerCA: the optional issuer CA is read when the
// composite reports it.
func TestClusterOfReadsTheIssuerCA(t *testing.T) {
	u := &unstructured.Unstructured{Object: map[string]any{}}
	withCluster(u, "4b2a-uid", "https://oidc.pr-482.example", "member-1")
	_ = unstructured.SetNestedField(u.Object, "PEM", "status", "cluster", "issuerCA")
	if got, _ := clusterOf(u, "pacto-env-pr-482", "pr-482"); got == nil || got.IssuerCA != "PEM" {
		t.Fatalf("cluster = %+v, want issuer CA PEM", got)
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
	// The next tick reads the same cluster and reports nothing again.
	e.tick()
	if n := len(e.reports()); n != 1 {
		t.Fatalf("an unchanged environment was reported again: %d reports", n)
	}
}

// TestObserveAppliedReportsProducedCluster: the adapter reports an
// environment's composite again with the cluster it produced. A cluster its
// status names only after it read Ready is reported on the next tick, and a
// composite that left Ready and came back is reported Ready with its
// cluster: a report naming no cluster would replace the one the recorder
// joins the member by, and the member would never join.
func TestObserveAppliedReportsProducedCluster(t *testing.T) {
	e := newAdapterEnv(t)
	p := intent(1, delivery.ProvisionCreate, values(20))
	p.Changes[0].Produces = envoffering.ProducesCluster
	p.PlanDigest = delivery.ProvisionPlanDigest([]delivery.ProvisionChange{p.Changes[0].ProvisionChange})
	e.push(e.key, p)
	e.tick()
	if got := provisioned(t, e.reports()[0]); got.Cluster != nil {
		t.Fatalf("a composite whose status names no cluster yet reported %+v", got.Cluster)
	}
	update := func(edit func(u *unstructured.Unstructured)) {
		u := e.object()
		edit(u)
		must(t, e.dyn.Tracker().Update(xrGVR, u, "team-billing"))
		e.tick()
	}
	update(func(u *unstructured.Unstructured) { withCluster(u, "4b2a-uid", "https://oidc.example", "member-1") })
	r := e.reports()
	if len(r) != 2 || provisioned(t, r[1]).Cluster == nil || provisioned(t, r[1]).Cluster.UID != "4b2a-uid" {
		t.Fatalf("the cluster named after Ready was not reported: %d reports", len(r))
	}
	update(func(u *unstructured.Unstructured) {
		_ = unstructured.SetNestedSlice(u.Object, []any{map[string]any{"type": "Ready", "status": "False"}}, "status", "conditions")
	})
	update(markReady)
	r = e.reports()
	if got := provisioned(t, r[len(r)-1]); len(r) != 4 || got.Phase != evidence.PhaseReady || got.Cluster == nil || got.Cluster.MemberKeyID != "member-1" {
		t.Fatalf("a composite Ready again reported %+v (%d reports)", got, len(r))
	}
	// One unchanged is not reported again.
	e.tick()
	if n := len(e.reports()); n != 4 {
		t.Fatalf("an unchanged composite was reported again: %d reports", n)
	}
}

// TestRunnerReportsDeleteWithNoKind: a delete the adapter was handed but
// cannot find the kind of (it names no offering) is refused with a signed
// report, never only logged. The intent names no consumer revision, so
// the report is about the revision the object served when the adapter last
// reported on it; the object stays and the log names why. With no such
// object the refusal is logged as an error, never as information.
func TestRunnerReportsDeleteWithNoKind(t *testing.T) {
	e := newAdapterEnv(t)
	e.push(e.key, intent(1, delivery.ProvisionCreate, values(20)))
	e.tick()
	before := len(e.reports())
	del := intent(2, delivery.ProvisionDelete, nil)
	del.Changes[0].Offering, del.Revision = "", ""
	del.PlanDigest = delivery.ProvisionPlanDigest([]delivery.ProvisionChange{del.Changes[0].ProvisionChange})
	e.push(e.key, del)
	e.tick()
	r := e.reports()
	if len(r) != before+1 || r[before].Outcome != evidence.Insufficient {
		t.Fatalf("the refused delete was not reported: %d reports after %d", len(r), before)
	}
	if e.object() == nil || !e.logged("the kind to delete cannot be found") {
		t.Fatalf("object %v logs %v", e.object(), e.logs)
	}
	e.runner.seen = map[string]seenObject{}
	p := intent(3, delivery.ProvisionDelete, nil)
	p.Revision = ""
	e.runner.report(p, p.Changes[0], outcome{why: "the kind to delete cannot be found"})
	if !slices.ContainsFunc(e.logs, func(l string) bool {
		return strings.Contains(l, "no report signed") && strings.Contains(l, `"error"=`)
	}) {
		t.Fatalf("an unsigned refusal was not logged as an error: %v", e.logs)
	}
}
