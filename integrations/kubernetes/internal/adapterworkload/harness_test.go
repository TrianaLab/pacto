package adapterworkload

import (
	"context"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/evidence"
	"github.com/trianalab/pacto/v4/pkg/detect"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer/capabilities"
)

// Config is the Evidence Server configuration the tests vary.
type Config = evidence.Config

const testSubject = "oci://ghcr.io/acme/payments@sha256:" +
	"1111111111111111111111111111111111111111111111111111111111111111"

// rig is the Evidence Server's reconciler driving the adapter, as the
// operator wires them. Its Adapter field shadows the reconciler's interface,
// so a test reads and replaces the adapter itself; Sync hands it the
// reconciler's clients and configuration first, as cmd/main.go does.
type rig struct {
	*evidence.Reconciler
	Adapter *Adapter
}

func (r *rig) Sync(ctx context.Context) error {
	r.Reconciler.Adapter = nil
	if r.Adapter != nil {
		r.Adapter.Reader, r.Adapter.Client, r.Adapter.Config = r.APIReader, r.Client, r.Config
		r.Reconciler.Adapter = r.Adapter
	}
	return r.Reconciler.Sync(ctx)
}

func newScheme() *runtime.Scheme {
	s := runtime.NewScheme()
	_ = corev1.AddToScheme(s)
	_ = appsv1.AddToScheme(s)
	return s
}

func newReconcilerWithInterceptors(cfg Config, funcs interceptor.Funcs, objs ...client.Object) *rig {
	scheme := newScheme()
	c := fake.NewClientBuilder().WithScheme(scheme).WithInterceptorFuncs(funcs).WithObjects(objs...).Build()
	return &rig{Reconciler: &evidence.Reconciler{Client: c, APIReader: c, Scheme: scheme, Config: cfg}}
}

func enabledCfg() Config {
	return Config{Enabled: true, Image: "ghcr.io/trianalab/pacto:0.1.0", Namespace: "test-ns",
		Subjects: []string{testSubject}, TrustSecret: "trusted-keys"}
}

// autoReconciler is an auto reconciler whose gate reads the reconciler's own
// client and holds every prerequisite.
func autoReconciler(funcs interceptor.Funcs, objs ...client.Object) *rig {
	objs = append(objs, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "test-ns", Name: "trust"},
		Data: map[string][]byte{"ci.pub": []byte("KEYBYTES-ci")}})
	cfg := enabledCfg()
	cfg.Enabled, cfg.Auto, cfg.Subjects = false, true, nil
	r := newReconcilerWithInterceptors(cfg, funcs, objs...)
	r.Gate = &evidence.Gate{Reader: r.APIReader, Namespace: "test-ns", TrustSecret: "trust", Registry: "zot.acme.internal/acme",
		Subjects: []string{"oci://zot.acme.internal/acme/"},
		Probe: func(context.Context) (capabilities.Capabilities, error) {
			return capabilities.Capabilities{Referrers: capabilities.ReferrersNative}, nil
		},
		LastPush: func() *detect.PushResult {
			return &detect.PushResult{At: time.Now(), Ref: "zot.acme.internal/acme/pacto-targets:cluster-x"}
		},
		URL: "http://pacto-evidence.test-ns.svc:8686"}
	return r
}

// checksumManagedTrust is the Evidence Server's annotation the managed trust
// checksum rolls it by.
const checksumManagedTrust = "pacto.trianalab.io/checksum-trust-managed"
