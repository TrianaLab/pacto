/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package selfobserve

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

// TestObserverAppliesOwnPactos: a component with a contract gets a Pacto in
// the installation's namespace that points at its bundle and targets its
// Deployment; a component without one has its Pacto deleted, and an absent
// one is no error.
func TestObserverAppliesOwnPactos(t *testing.T) {
	var applied []map[string]any
	var deleted []string
	c := fake.NewClientBuilder().WithScheme(clientgoscheme.Scheme).WithInterceptorFuncs(interceptor.Funcs{
		Apply: func(_ context.Context, _ client.WithWatch, obj runtime.ApplyConfiguration, opts ...client.ApplyOption) error {
			raw, _ := json.Marshal(obj)
			var m map[string]any
			_ = json.Unmarshal(raw, &m)
			applied = append(applied, m)
			return nil
		},
		Delete: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
			deleted = append(deleted, obj.GetNamespace()+"/"+obj.GetName())
			return c.Delete(ctx, obj, opts...) // absent: NotFound
		},
	}).Build()
	o := &Observer{Client: c, Namespace: "pacto-system", Components: []Component{
		{Service: "pacto-operator", Deployment: "pacto", Contract: "ghcr.io/trianalab/pacto/operator-contract:7.1.0"},
		{Service: "pacto-evidence", Deployment: "pacto-evidence"},
	}}
	if err := o.Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(applied) != 1 || !slices.Equal(deleted, []string{"pacto-system/pacto-evidence"}) {
		t.Fatalf("applied %v, deleted %v", applied, deleted)
	}
	raw, _ := json.Marshal(applied[0])
	want := `{"apiVersion":"pacto.trianalab.io/v1","kind":"Pacto","metadata":{"labels":{"app.kubernetes.io/component":"self-observation","app.kubernetes.io/managed-by":"pacto","app.kubernetes.io/name":"pacto-operator"},"name":"pacto-operator","namespace":"pacto-system"},"spec":{"contractRef":{"oci":"ghcr.io/trianalab/pacto/operator-contract:7.1.0"},"target":{"serviceName":"pacto-operator","workloadRef":{"kind":"Deployment","name":"pacto"}}}}`
	if string(raw) != want {
		t.Fatalf("got  %s\nwant %s", raw, want)
	}
}

// TestStartLogsAFailedSync: a Pacto the API refuses to delete or apply
// leaves the manager running.
func TestStartLogsAFailedSync(t *testing.T) {
	refused := errors.New("refused")
	c := fake.NewClientBuilder().WithScheme(clientgoscheme.Scheme).WithInterceptorFuncs(interceptor.Funcs{
		Apply: func(context.Context, client.WithWatch, runtime.ApplyConfiguration, ...client.ApplyOption) error {
			return refused
		},
		Delete: func(context.Context, client.WithWatch, client.Object, ...client.DeleteOption) error { return refused },
	}).Build()
	o := &Observer{Client: c, Namespace: "pacto-system", Components: []Component{
		{Service: "pacto-operator", Deployment: "pacto", Contract: "ghcr.io/trianalab/pacto/operator-contract:7.1.0"},
		{Service: "pacto-evidence", Deployment: "pacto-evidence"},
	}}
	if err := o.Sync(t.Context()); !errors.Is(err, refused) {
		t.Fatalf("%v", err)
	}
	if err := o.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
}
