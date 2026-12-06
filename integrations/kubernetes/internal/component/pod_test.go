/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package component

import (
	"context"
	"errors"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	corev1ac "k8s.io/client-go/applyconfigurations/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/loader"
)

// TestPodSpecRunsRestricted: the pod runs as the distroless nonroot user
// under the runtime's seccomp profile and pulls with the names it is given.
func TestPodSpecRunsRestricted(t *testing.T) {
	p := PodSpec([]string{"pull-a", "pull-b"})
	sc := p.SecurityContext
	if !*sc.RunAsNonRoot || *sc.RunAsUser != nonRootUID || *sc.SeccompProfile.Type != corev1.SeccompProfileTypeRuntimeDefault {
		t.Fatalf("%+v", sc)
	}
	if len(p.ImagePullSecrets) != 2 || *p.ImagePullSecrets[1].Name != "pull-b" {
		t.Fatalf("%+v", p.ImagePullSecrets)
	}
}

// TestRegistryAccess: nothing without settings.
func TestRegistryAccess(t *testing.T) {
	if env, mounts, vols := RegistryAccess("", ""); env != nil || mounts != nil || vols != nil {
		t.Fatal(env, mounts, vols)
	}
}

// TestRegistryAccessInsecureHosts: the insecure hosts alone.
func TestRegistryAccessInsecureHosts(t *testing.T) {
	env, mounts, _ := RegistryAccess("reg:5000", "")
	if len(env) != 1 || *env[0].Name != loader.InsecureRegistriesEnvVar || *env[0].Value != "reg:5000" || mounts != nil {
		t.Fatal(env, mounts)
	}
}

// TestRegistryAccessCredentials: the credentials Secret mounted read-only as config.json under
// DOCKER_CONFIG.
func TestRegistryAccessCredentials(t *testing.T) {
	env, mounts, vols := RegistryAccess("", "creds")
	if len(env) != 1 || *env[0].Name != DockerConfigEnvVar || *env[0].Value != RegistryMountPath {
		t.Fatal(env)
	}
	if len(mounts) != 1 || !*mounts[0].ReadOnly || *mounts[0].MountPath != RegistryMountPath {
		t.Fatal(mounts)
	}
	if len(vols) != 1 || *vols[0].Secret.SecretName != "creds" || *vols[0].Secret.Items[0].Path != "config.json" {
		t.Fatal(vols)
	}
}

// unmarshalable is an apply configuration json.Marshal refuses.
type unmarshalable struct{ C chan int }

func (unmarshalable) IsApplyConfiguration() {}

// kindless marshals to an object with no kind, which unstructured refuses.
type kindless struct {
	Name string `json:"name"`
}

func (kindless) IsApplyConfiguration() {}

// TestApplierErrors: every read and write of the hand-over that fails is
// returned, and with no earlier manager nothing is read.
func TestApplierErrors(t *testing.T) {
	boom := errors.New("boom")
	cm := corev1ac.ConfigMap("cm", "default")
	live := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "cm", Namespace: "default"}}
	// The fake client keeps no managed fields: the read names the old manager.
	ownedByOld := func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
		err := c.Get(ctx, key, obj, opts...)
		obj.SetManagedFields([]metav1.ManagedFieldsEntry{{Manager: "old"}})
		return err
	}
	failGet := interceptor.Funcs{Get: func(context.Context, client.WithWatch, client.ObjectKey, client.Object, ...client.GetOption) error {
		return boom
	}}
	calls := 0
	failSecond := interceptor.Funcs{Get: ownedByOld, Apply: func(context.Context, client.WithWatch, runtime.ApplyConfiguration, ...client.ApplyOption) error {
		calls++
		if calls == 2 {
			return boom
		}
		return nil
	}}
	failFirst := interceptor.Funcs{Apply: func(context.Context, client.WithWatch, runtime.ApplyConfiguration, ...client.ApplyOption) error {
		return boom
	}}
	ok := interceptor.Funcs{Apply: func(context.Context, client.WithWatch, runtime.ApplyConfiguration, ...client.ApplyOption) error {
		return nil
	}}
	for name, c := range map[string]struct {
		funcs interceptor.Funcs
		from  string
		ac    runtime.ApplyConfiguration
		err   bool
	}{
		"apply fails":       {failFirst, "old", cm, true},
		"no earlier owner":  {ok, "", cm, false},
		"cannot marshal":    {ok, "old", unmarshalable{}, true},
		"no kind":           {ok, "old", kindless{Name: "cm"}, true},
		"live unreadable":   {interceptor.Funcs{Apply: ok.Apply, Get: failGet.Get}, "old", cm, true},
		"hand-over refused": {failSecond, "old", cm, true},
	} {
		t.Run(name, func(t *testing.T) {
			calls = 0
			c2 := fake.NewClientBuilder().WithObjects(live.DeepCopy()).WithInterceptorFuncs(c.funcs).Build()
			a := &Applier{Reader: c2, Client: c2, Manager: "new", From: c.from}
			if err := a.Apply(t.Context(), c.ac); (err != nil) != c.err {
				t.Fatal(err)
			}
		})
	}
}
