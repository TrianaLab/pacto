package app

import (
	"context"
	"errors"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// DeliveryServed is dyn with one rule for every delivery call (cold test
// 10, C27): a delivery resource the cluster does not serve answers
// refusal.DeliveryAbsent, as the dashboard and pacto_capabilities say it,
// never the apiserver's bare "could not find the requested resource" nor a
// NoStage for a Stage nobody could hold. Other groups pass through.
func DeliveryServed(dyn dynamic.Interface) dynamic.Interface {
	if dyn == nil {
		return nil
	}
	return servedDynamic{dyn}
}

type servedDynamic struct{ dynamic.Interface }

func (d servedDynamic) Resource(gvr schema.GroupVersionResource) dynamic.NamespaceableResourceInterface {
	r := d.Interface.Resource(gvr)
	if gvr.Group != DeliveryGroup {
		return r
	}
	return servedResource{r}
}

// notServed is err as DeliveryAbsent when it is the apiserver's NotFound
// for the resource itself: a missing object names itself in the details.
// ponytail: reads the status details, not discovery; a NotFound with no
// name is only ever the resource.
func notServed(err error) error {
	var api apierrors.APIStatus
	if !errors.As(err, &api) || api.Status().Reason != metav1.StatusReasonNotFound {
		return err
	}
	if d := api.Status().Details; d != nil && d.Name != "" {
		return err
	}
	return refusal.DeliveryAbsent("cluster")
}

// deliveryOff says err is a read of a resource the cluster does not serve:
// the apiserver's NotFound or NoMatch, or DeliveryServed's DeliveryAbsent
// for a delivery resource. Callers for whom delivery off is an answer (no
// Stage carries a switch, nothing was written) read it as one.
func deliveryOff(err error) bool {
	if r, ok := refusal.As(err); ok && r.Code == refusal.DeliveryNotInstalled {
		return true
	}
	return apierrors.IsNotFound(err) || meta.IsNoMatchError(err)
}

type servedResource struct {
	dynamic.NamespaceableResourceInterface
}

func (r servedResource) Namespace(ns string) dynamic.ResourceInterface {
	return servedCalls{r.NamespaceableResourceInterface.Namespace(ns)}
}

// The calls below are the ones Pacto makes on a delivery resource.
func (r servedResource) Get(ctx context.Context, name string, o metav1.GetOptions, sub ...string) (*unstructured.Unstructured, error) {
	return servedCalls{r.NamespaceableResourceInterface}.Get(ctx, name, o, sub...)
}

func (r servedResource) List(ctx context.Context, o metav1.ListOptions) (*unstructured.UnstructuredList, error) {
	return servedCalls{r.NamespaceableResourceInterface}.List(ctx, o)
}

func (r servedResource) Create(ctx context.Context, u *unstructured.Unstructured, o metav1.CreateOptions, sub ...string) (*unstructured.Unstructured, error) {
	return servedCalls{r.NamespaceableResourceInterface}.Create(ctx, u, o, sub...)
}

func (r servedResource) Patch(ctx context.Context, name string, pt types.PatchType, data []byte, o metav1.PatchOptions, sub ...string) (*unstructured.Unstructured, error) {
	return servedCalls{r.NamespaceableResourceInterface}.Patch(ctx, name, pt, data, o, sub...)
}

func (r servedResource) Delete(ctx context.Context, name string, o metav1.DeleteOptions, sub ...string) error {
	return servedCalls{r.NamespaceableResourceInterface}.Delete(ctx, name, o, sub...)
}

type servedCalls struct{ dynamic.ResourceInterface }

func (r servedCalls) Get(ctx context.Context, name string, o metav1.GetOptions, sub ...string) (*unstructured.Unstructured, error) {
	u, err := r.ResourceInterface.Get(ctx, name, o, sub...)
	return u, notServed(err)
}

func (r servedCalls) List(ctx context.Context, o metav1.ListOptions) (*unstructured.UnstructuredList, error) {
	l, err := r.ResourceInterface.List(ctx, o)
	return l, notServed(err)
}

func (r servedCalls) Create(ctx context.Context, u *unstructured.Unstructured, o metav1.CreateOptions, sub ...string) (*unstructured.Unstructured, error) {
	out, err := r.ResourceInterface.Create(ctx, u, o, sub...)
	return out, notServed(err)
}

func (r servedCalls) Patch(ctx context.Context, name string, pt types.PatchType, data []byte, o metav1.PatchOptions, sub ...string) (*unstructured.Unstructured, error) {
	out, err := r.ResourceInterface.Patch(ctx, name, pt, data, o, sub...)
	return out, notServed(err)
}

func (r servedCalls) Delete(ctx context.Context, name string, o metav1.DeleteOptions, sub ...string) error {
	return notServed(r.ResourceInterface.Delete(ctx, name, o, sub...))
}
