/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"errors"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
)

// TestMarkRaisedNoneReturnsAFailedPatch: a promote that cannot be marked is
// an error, so the provision pass runs again.
func TestMarkRaisedNoneReturnsAFailedPatch(t *testing.T) {
	op := dv1.Operation{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "p"}}
	c := interceptor.NewClient(fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(&op).Build(), interceptor.Funcs{
		Patch: func(context.Context, client.WithWatch, client.Object, client.Patch, ...client.PatchOption) error {
			return errors.New("patch refused")
		}})
	if err := markRaisedNone(t.Context(), c, []dv1.Operation{op}, "running"); err == nil || err.Error() != "patch refused" {
		t.Fatalf("err %v", err)
	}
}
