/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package installerworkload

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"slices"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	metav1ac "k8s.io/client-go/applyconfigurations/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/producerinstaller"
	"github.com/trianalab/pacto/v4/pkg/signing"
)

const pkgAWS = "xpkg.upbound.io/upbound/provider-aws@sha256:4b2a000000000000000000000000000000000000000000000000000000000000"

func newInstaller(t *testing.T, served bool, funcs interceptor.Funcs, objs ...client.Object) *Installer {
	t.Helper()
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	c := fake.NewClientBuilder().WithScheme(newScheme()).WithInterceptorFuncs(funcs).WithObjects(objs...).Build()
	return &Installer{Reader: c, Client: c, Config: Config{Namespace: "test-ns"}, Fullname: "pacto",
		Image: "ghcr.io/trianalab/pacto-delivery:1.0.0", Registry: "ghcr.io/acme", Key: key,
		Packages: func(_ context.Context, id string) ([]string, error) {
			if id != signing.Hint(key.Public()) {
				return nil, nil
			}
			return []string{pkgAWS}, nil
		},
		Served: func(gv string) (bool, error) { return served && gv == PackagesAPI, nil }}
}

func installerDeployed(i *Installer) bool {
	return i.Client.Get(context.Background(), client.ObjectKey{Namespace: "test-ns", Name: i.Name()}, &appsv1.Deployment{}) == nil
}

func TestInstallerGateOnAppliesDeployment(t *testing.T) {
	i := newInstaller(t, true, interceptor.Funcs{})
	i.Config.InsecureRegistries, i.Config.CredentialsSecret = "zot.local", "pull"
	i.Config.OwnerRef = metav1ac.OwnerReference().WithName("pacto")
	if err := i.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	d := &appsv1.Deployment{}
	if err := i.Client.Get(context.Background(), client.ObjectKey{Namespace: "test-ns", Name: "pacto-producer-installer"}, d); err != nil {
		t.Fatal(err)
	}
	c := d.Spec.Template.Spec.Containers[0]
	if d.Spec.Template.Spec.ServiceAccountName != "pacto-producer-installer" || !slices.Equal(c.Command, []string{"/producer-installer"}) ||
		!slices.Contains(c.Args, "--accepted-configmap=pacto-producer-installer-accepted") ||
		!slices.Contains(c.Args, "--publishers="+PublishersMountPath+"/"+PublishersFile) ||
		!slices.Contains(c.Args, "--trusted-root="+PublishersMountPath+"/"+TrustedRootFile) || len(c.Env) != 2 || len(d.OwnerReferences) != 1 {
		t.Fatalf("deployment %+v", d.Spec.Template.Spec)
	}
	if d.Spec.Template.Spec.Volumes[0].ConfigMap.Name != i.PublishersConfigMap() {
		t.Fatalf("volumes %+v", d.Spec.Template.Spec.Volumes)
	}
}

func TestAcceptedDigestsFromVerifiedDeclarations(t *testing.T) {
	i := newInstaller(t, true, interceptor.Funcs{})
	if err := i.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	cm := &corev1.ConfigMap{}
	if err := i.Client.Get(context.Background(), client.ObjectKey{Namespace: "test-ns", Name: i.AcceptedConfigMap()}, cm); err != nil {
		t.Fatal(err)
	}
	if cm.Data[producerinstaller.IdentityKey] != signing.Hint(i.Key.Public()) || cm.Data[AcceptedPackagesKey] != pkgAWS {
		t.Fatalf("accepted %v", cm.Data)
	}
}

func TestInstallerUnreadPackagesWriteNothing(t *testing.T) {
	i := newInstaller(t, true, interceptor.Funcs{})
	i.Packages = func(context.Context, string) ([]string, error) { return nil, errors.New("registry down") }
	if err := i.Sync(context.Background()); err != nil || installerDeployed(i) {
		t.Fatalf("sync %v; an unread package list deployed the installer", err)
	}
	if err := i.Client.Get(context.Background(), client.ObjectKey{Namespace: "test-ns", Name: i.AcceptedConfigMap()}, &corev1.ConfigMap{}); err == nil {
		t.Fatal("an unread package list wrote the accepted ConfigMap")
	}
}

func TestInstallerApplyErrorsAreLogged(t *testing.T) {
	boom := errors.New("boom")
	i := newInstaller(t, true, interceptor.Funcs{Apply: func(context.Context, client.WithWatch, runtime.ApplyConfiguration, ...client.ApplyOption) error {
		return boom
	}})
	if err := i.Sync(context.Background()); err != nil || installerDeployed(i) {
		t.Fatalf("sync %v", err)
	}
}

// Turning the installer off, or Crossplane going away, removes its
// Deployment and nothing else: every package it installed stays.
func TestInstallerGateOffKeepsPackages(t *testing.T) {
	provider := &unstructured.Unstructured{}
	provider.SetAPIVersion("pkg.crossplane.io/v1")
	provider.SetKind("Provider")
	provider.SetName("provider-aws")
	i := newInstaller(t, true, interceptor.Funcs{}, provider)
	if err := i.Sync(context.Background()); err != nil || !installerDeployed(i) {
		t.Fatalf("sync %v", err)
	}
	i.Served = func(string) (bool, error) { return false, nil }
	if err := i.Sync(context.Background()); err != nil || installerDeployed(i) {
		t.Fatalf("sync %v, deployed %v", err, installerDeployed(i))
	}
	// With Crossplane not served the accepted ConfigMap stays, empty: its
	// binding finds its params and accepts no package.
	cm := &corev1.ConfigMap{}
	if err := i.Client.Get(context.Background(), client.ObjectKey{Namespace: "test-ns", Name: i.AcceptedConfigMap()}, cm); err != nil ||
		cm.Data[AcceptedPackagesKey] != "" || cm.Data[producerinstaller.IdentityKey] != signing.Hint(i.Key.Public()) {
		t.Fatalf("accepted %v (%v)", cm.Data, err)
	}
	i.Off = true
	if err := i.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := &unstructured.Unstructured{}
	got.SetAPIVersion("pkg.crossplane.io/v1")
	got.SetKind("Provider")
	if err := i.Client.Get(context.Background(), client.ObjectKey{Name: "provider-aws"}, got); err != nil {
		t.Fatalf("the installer gate removed a package: %v", err)
	}
	if err := i.Client.Get(context.Background(), client.ObjectKey{Namespace: "test-ns", Name: i.AcceptedConfigMap()}, &corev1.ConfigMap{}); err != nil {
		t.Fatal("turning the installer off removed the accepted ConfigMap")
	}
}

func TestInstallerGateUnknownAndPruneErrorsKeepState(t *testing.T) {
	i := newInstaller(t, true, interceptor.Funcs{})
	if err := i.Sync(context.Background()); err != nil || !installerDeployed(i) {
		t.Fatalf("sync %v", err)
	}
	i.Served = func(string) (bool, error) { return false, errors.New("discovery failed") }
	if err := i.Sync(context.Background()); err != nil || !installerDeployed(i) {
		t.Fatalf("an unknown gate removed the installer (%v)", err)
	}
	p := newInstaller(t, false, interceptor.Funcs{Delete: func(context.Context, client.WithWatch, client.Object, ...client.DeleteOption) error {
		return errors.New("boom")
	}}, &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: "test-ns", Name: "pacto-producer-installer",
		Labels: map[string]string{"app.kubernetes.io/component": InstallerComponent, "app.kubernetes.io/managed-by": "pacto"}}})
	if err := p.Sync(context.Background()); err != nil {
		t.Fatalf("a failed prune failed the sync: %v", err)
	}
}

// Before Crossplane is served the gate writes its accepted ConfigMap empty,
// so Crossplane's own core init is not denied; a failed write is logged.
func TestInstallerNotServedWritesEmptyAccepted(t *testing.T) {
	i := newInstaller(t, false, interceptor.Funcs{})
	if err := i.Sync(context.Background()); err != nil || installerDeployed(i) {
		t.Fatalf("sync %v", err)
	}
	cm := &corev1.ConfigMap{}
	if err := i.Client.Get(context.Background(), client.ObjectKey{Namespace: "test-ns", Name: i.AcceptedConfigMap()}, cm); err != nil || cm.Data[AcceptedPackagesKey] != "" {
		t.Fatalf("accepted %v (%v)", cm.Data, err)
	}
	failing := newInstaller(t, false, interceptor.Funcs{Apply: func(context.Context, client.WithWatch, runtime.ApplyConfiguration, ...client.ApplyOption) error {
		return errors.New("boom")
	}})
	if err := failing.Sync(context.Background()); err != nil {
		t.Fatalf("a failed write failed the sync: %v", err)
	}
}

func TestInstallerStartRunsOnceWhenOff(t *testing.T) {
	i := newInstaller(t, true, interceptor.Funcs{})
	i.Off, i.Interval = true, time.Millisecond
	if err := i.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
}
