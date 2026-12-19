package app

import (
	"context"
	"errors"
	"testing"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	k8stesting "k8s.io/client-go/testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// unserved is the apiserver's answer for a resource it does not serve.
var unserved = &apierrors.StatusError{ErrStatus: metav1.Status{Status: metav1.StatusFailure, Reason: metav1.StatusReasonNotFound,
	Code: 404, Message: "the server could not find the requested resource", Details: &metav1.StatusDetails{}}}

// TestDeliveryServedIsOneRule (cold test 10, C27): every call on a delivery
// resource the cluster does not serve refuses DeliveryAbsent with the one
// sentence the dashboard and pacto_capabilities give; a missing object
// stays NotFound (a Stage still says NoStage) and other groups pass
// through.
func TestDeliveryServedIsOneRule(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d, c, _ := deliveryFixture(t, "alice", nil, nil)
	if DeliveryServed(nil) != nil {
		t.Fatal("no client wraps to no client")
	}
	d.Dynamic = DeliveryServed(c)
	if _, err := d.Stage(ctx, "prod", "nope"); func() bool { r, ok := refusal.As(err); return !ok || r.Code != refusal.NoStage }() {
		t.Fatalf("a missing Stage: %v", err)
	}
	forbidden := apierrors.NewForbidden(schema.GroupResource{Group: DeliveryGroup, Resource: "stages"}, "payments-prod", errors.New("no"))
	c.PrependReactor("get", "stages", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, forbidden })
	if _, err := d.Stage(ctx, "prod", "payments-prod"); !apierrors.IsForbidden(err) {
		t.Fatalf("another refusal passes through: %v", err)
	}
	c.PrependReactor("*", "*", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, unserved })
	isAbsent := func(what string, err error) {
		t.Helper()
		r, ok := refusal.As(err)
		if !ok || r.Code != refusal.DeliveryNotInstalled || r.Message != refusal.DeliveryAbsentMessage || apierrors.IsNotFound(err) {
			t.Errorf("%s: %v", what, err)
		}
	}
	_, err := d.Stage(ctx, "prod", "payments-prod")
	isAbsent("Stage", err)
	_, err = d.Get(ctx, "prod", "op")
	isAbsent("Get", err)
	ops := d.Dynamic.Resource(d.gvr(DeliveryGroup, "operations"))
	_, err = ops.List(ctx, metav1.ListOptions{})
	isAbsent("List", err)
	_, err = ops.Get(ctx, "op", metav1.GetOptions{})
	isAbsent("cluster-wide Get", err)
	_, err = ops.Create(ctx, &unstructured.Unstructured{}, metav1.CreateOptions{})
	isAbsent("cluster-wide Create", err)
	_, err = ops.Patch(ctx, "op", "application/merge-patch+json", []byte("{}"), metav1.PatchOptions{})
	isAbsent("cluster-wide Patch", err)
	isAbsent("cluster-wide Delete", ops.Delete(ctx, "op", metav1.DeleteOptions{}))
	ns := ops.Namespace("prod")
	_, err = ns.Create(ctx, &unstructured.Unstructured{}, metav1.CreateOptions{})
	isAbsent("Create", err)
	_, err = ns.Patch(ctx, "op", "application/merge-patch+json", []byte("{}"), metav1.PatchOptions{})
	isAbsent("Patch", err)
	isAbsent("Delete", ns.Delete(ctx, "op", metav1.DeleteOptions{}))
	_, err = d.Dynamic.Resource(schema.GroupVersionResource{Version: "v1", Resource: "namespaces"}).Get(ctx, "prod", metav1.GetOptions{})
	if !errors.Is(err, unserved) {
		t.Errorf("another group passes through: %v", err)
	}
}

// TestDeliveryOffReadsEveryUnservedAnswer: delivery off is the apiserver's
// NotFound for the resource and DeliveryServed's DeliveryAbsent alike, so an
// adoption on a cluster without delivery reads no Stage instead of failing.
func TestDeliveryOffReadsEveryUnservedAnswer(t *testing.T) {
	if !deliveryOff(refusal.DeliveryAbsent("cluster")) || !deliveryOff(unserved) || deliveryOff(errors.New("boom")) || deliveryOff(refusal.New(refusal.NoStage, "stage", "x")) {
		t.Fatal("deliveryOff misreads an answer")
	}
}
