/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package evidence

import (
	"context"
	"errors"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/trianalab/pacto/v4/pkg/detect"
)

// fakeAdapter is a provider adapter that answers secret and sum, or err.
type fakeAdapter struct {
	secret, sum, unknown string
	err                  error
}

func (a *fakeAdapter) Sync(context.Context, bool, detect.Entry) (string, string, error) {
	return a.secret, a.sum, a.err
}

func (a *fakeAdapter) Unknown(why string) { a.unknown = why }

// TestReconcilerMountsTheAdapterTrust: the managed trust Secret the adapter
// answers is mounted read-only, passed to the server and stamped by its sum.
func TestReconcilerMountsTheAdapterTrust(t *testing.T) {
	r := autoReconciler(interceptor.Funcs{})
	r.Adapter = &fakeAdapter{secret: "managed-trust", sum: "abc"}
	if err := r.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	d := &appsv1.Deployment{}
	if err := r.Get(context.Background(), client.ObjectKey{Namespace: "test-ns", Name: Name}, d); err != nil {
		t.Fatal(err)
	}
	if d.Spec.Template.Annotations[checksumManagedTrust] != "abc" ||
		!strings.Contains(strings.Join(d.Spec.Template.Spec.Containers[0].Args, " "), "--trust-managed "+ManagedTrustMountPath) {
		t.Fatalf("%v %v", d.Spec.Template.Annotations, d.Spec.Template.Spec.Containers[0].Args)
	}
	mounted := false
	for _, v := range d.Spec.Template.Spec.Volumes {
		mounted = mounted || v.Secret != nil && v.Secret.SecretName == "managed-trust"
	}
	if !mounted {
		t.Fatal(d.Spec.Template.Spec.Volumes)
	}
}

// TestReconcilerAdapterErrorsAndUnknown: an adapter that fails stops both
// the apply and the cleanup, and a gate that cannot tell says why to it.
func TestReconcilerAdapterErrorsAndUnknown(t *testing.T) {
	boom := errors.New("boom")
	r := autoReconciler(interceptor.Funcs{})
	r.Adapter = &fakeAdapter{err: boom}
	// Sync logs a failed auto sync (it never stops the operator): read syncAuto.
	if err := r.syncAuto(context.Background()); !errors.Is(err, boom) || deployed(t, r) {
		t.Fatalf("apply: %v", err)
	}
	r = autoReconciler(interceptor.Funcs{}, managedDeployment("test-ns"), managedService("test-ns"))
	r.Adapter = &fakeAdapter{err: boom}
	r.Gate.Subjects = nil
	if err := r.syncAuto(context.Background()); !errors.Is(err, boom) || !deployed(t, r) {
		t.Fatalf("cleanup: %v", err)
	}
	a := &fakeAdapter{}
	r = autoReconciler(interceptor.Funcs{})
	r.Adapter = a
	r.Gate.LastPush = func() *detect.PushResult { return nil }
	if err := r.Sync(context.Background()); err != nil || a.unknown == "" {
		t.Fatalf("unknown: %v %q", err, a.unknown)
	}
}
