/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package adapterworkload

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	appsv1ac "k8s.io/client-go/applyconfigurations/apps/v1"
	corev1ac "k8s.io/client-go/applyconfigurations/core/v1"
	metav1ac "k8s.io/client-go/applyconfigurations/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/yaml"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/component"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/crossplaneadapter"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/delivery"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/evidence"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/installkey"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/detect"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

var recorderTrustKey = client.ObjectKey{Namespace: "pacto-delivery", Name: "pacto-delivery-recorder-trust"}

func recorderTrust(signer string) *corev1.ConfigMap {
	return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: recorderTrustKey.Namespace, Name: recorderTrustKey.Name},
		Data: map[string]string{delivery.ProvisionSignerFile: signer}}
}

func newAdapter(served bool) *Adapter {
	return &Adapter{Fullname: "pacto", Image: "ghcr.io/trianalab/pacto-delivery:1.0.0", RecorderTrust: recorderTrustKey,
		RecordsRepository: "ghcr.io/acme/pacto-delivery", Registry: "ghcr.io/acme", ApproverPolicy: "pacto-delivery/pacto-delivery-identities",
		Served: func(gv string) (bool, error) { return served && gv == CrossplaneAPI, nil }}
}

// adapterReconciler is an enabled Evidence Server reconciler with the
// adapter on: Crossplane served and the recorder's identity published.
func adapterReconciler(funcs interceptor.Funcs, objs ...client.Object) *rig {
	objs = append(objs, recorderTrust("keys: [{name: recorder}]"))
	r := newReconcilerWithInterceptors(enabledCfg(), funcs, objs...)
	r.Adapter = newAdapter(true)
	return r
}

func get[T client.Object](t *testing.T, r *rig, name string, obj T) T {
	t.Helper()
	if err := r.Get(context.Background(), client.ObjectKey{Namespace: "test-ns", Name: name}, obj); err != nil {
		t.Fatalf("get %s: %v", name, err)
	}
	return obj
}

func adapterDeployed(r *rig) bool {
	err := r.Get(context.Background(), client.ObjectKey{Namespace: "test-ns", Name: r.Adapter.Name()}, &appsv1.Deployment{})
	return err == nil
}

func TestAdapterFilesMatchTheRecorder(t *testing.T) {
	if delivery.ProvisionSignerFile != crossplaneadapter.SignerFile || delivery.ProvisionRecordTrustFile != crossplaneadapter.RecordTrustFile {
		t.Fatal("the recorder publishes files the adapter does not read")
	}
}

// TestAdapterCarriesTheBudget: the installation's budget reaches the
// adapter, which refuses an agent's intent past it; none sets no flag.
func TestAdapterCarriesTheBudget(t *testing.T) {
	r := adapterReconciler(interceptor.Funcs{})
	if err := r.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	if args := get(t, r, "pacto-crossplane-adapter", &appsv1.Deployment{}).Spec.Template.Spec.Containers[0].Args; slices.ContainsFunc(args,
		func(a string) bool { return strings.HasPrefix(a, "--budget=") }) {
		t.Errorf("no ceiling passed --budget: %v", args)
	}
	zero := 0.0
	r.Adapter.Budget = block.Budget{Monthly: &zero, Currency: "USD", Mode: block.BudgetWarn}
	if err := r.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	args := get(t, r, "pacto-crossplane-adapter", &appsv1.Deployment{}).Spec.Template.Spec.Containers[0].Args
	if !slices.Contains(args, `--budget={"monthly":0,"currency":"USD","mode":"warn"}`) {
		t.Errorf("args = %v", args)
	}
}

func TestAdapterGateOnAppliesDeployment(t *testing.T) {
	r := adapterReconciler(interceptor.Funcs{})
	if err := r.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	d := get(t, r, "pacto-crossplane-adapter", &appsv1.Deployment{})
	c := d.Spec.Template.Spec.Containers[0]
	if d.Spec.Template.Spec.ServiceAccountName != "pacto-crossplane-adapter" || c.Image != r.Adapter.Image ||
		!slices.Equal(c.Command, []string{"/crossplane-adapter"}) ||
		!slices.Contains(c.Args, "--evidence-url=http://pacto-evidence.test-ns.svc:8686") ||
		!slices.Contains(c.Args, "--key-secret=pacto-crossplane-adapter-key") ||
		!slices.Contains(c.Args, "--state-configmap=pacto-crossplane-adapter-state") ||
		!slices.Contains(c.Args, "--registry=ghcr.io/acme") ||
		!slices.Contains(c.Args, "--approver-policy-configmap=pacto-delivery/pacto-delivery-identities") {
		t.Errorf("deployment = %+v", d.Spec.Template.Spec)
	}
	if e := r.Adapter.Entry(); e.Value != "on" || e.Kind != fleet.ProviderProvisioner {
		t.Errorf("row = %+v", e)
	}
	if got := ProvisionerPiece(r.Adapter); len(got) != 1 || got[0].Value != "on" {
		t.Errorf("pieces = %+v", got)
	}
	if ProvisionerPiece(nil) != nil {
		t.Error("no adapter wrote a row")
	}
}

func TestAdapterGateOnMountsRecorderTrust(t *testing.T) {
	r := adapterReconciler(interceptor.Funcs{})
	r.Config.CredentialsSecret, r.Config.InsecureRegistries = "regcreds", "zot:5000"
	r.Config.OwnerRef = metav1ac.OwnerReference().WithAPIVersion("apps/v1").WithKind("Deployment").WithName("pacto").WithUID("u").WithController(true)
	if err := r.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	cm := get(t, r, "pacto-crossplane-adapter-trust", &corev1.ConfigMap{})
	if cm.Data[crossplaneadapter.SignerFile] != "keys: [{name: recorder}]" {
		t.Errorf("trust copy = %v", cm.Data)
	}
	spec := get(t, r, "pacto-crossplane-adapter", &appsv1.Deployment{}).Spec.Template
	c := spec.Spec.Containers[0]
	if !slices.Contains(c.Args, "--records-trust="+RecordsTrustMountPath) ||
		!slices.ContainsFunc(spec.Spec.Volumes, func(v corev1.Volume) bool {
			return v.ConfigMap != nil && v.ConfigMap.Name == "pacto-crossplane-adapter-trust"
		}) ||
		!slices.ContainsFunc(spec.Spec.Volumes, func(v corev1.Volume) bool { return v.Secret != nil && v.Secret.SecretName == "regcreds" }) ||
		!slices.ContainsFunc(c.Env, func(e corev1.EnvVar) bool { return e.Name == component.DockerConfigEnvVar }) ||
		!slices.ContainsFunc(c.Env, func(e corev1.EnvVar) bool { return e.Value == "zot:5000" }) {
		t.Errorf("pod = %+v", spec.Spec)
	}
	before := spec.Annotations[checksumRecordsTrust]
	// A new recorder identity rolls the adapter.
	other := &corev1.ConfigMap{}
	if err := r.Get(context.Background(), recorderTrustKey, other); err != nil {
		t.Fatal(err)
	}
	other.Data[delivery.ProvisionSignerFile] = "keys: [{name: rotated}]"
	if err := r.Update(context.Background(), other); err != nil {
		t.Fatal(err)
	}
	if err := r.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	if after := get(t, r, "pacto-crossplane-adapter", &appsv1.Deployment{}).Spec.Template.Annotations[checksumRecordsTrust]; after == before {
		t.Error("a new recorder identity did not roll the adapter")
	}
}

func TestOperatorCreatesAdapterKeyAndState(t *testing.T) {
	r := adapterReconciler(interceptor.Funcs{})
	if err := r.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := installkey.Read(context.Background(), r, "test-ns", "pacto-crossplane-adapter-key"); err != nil {
		t.Fatal(err)
	}
	get(t, r, "pacto-crossplane-adapter-state", &corev1.ConfigMap{})
	// A second sync keeps both.
	key := get(t, r, "pacto-crossplane-adapter-key", &corev1.Secret{})
	if err := r.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	if again := get(t, r, "pacto-crossplane-adapter-key", &corev1.Secret{}); string(again.Data[installkey.KeyName]) != string(key.Data[installkey.KeyName]) {
		t.Error("the key changed")
	}
}

func TestManagedTrustEntryScopesAdapter(t *testing.T) {
	r := adapterReconciler(interceptor.Funcs{})
	r.Config.SubjectPrefixes = []string{"oci://ghcr.io/acme/"}
	if err := r.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	s := get(t, r, "pacto-evidence-managed-trust", &corev1.Secret{})
	var cfg struct {
		APIVersion string            `json:"apiVersion"`
		Keys       []managedTrustKey `json:"keys"`
	}
	if err := yaml.Unmarshal(s.Data[managedTrustFile], &cfg); err != nil {
		t.Fatal(err)
	}
	key, _ := installkey.Read(context.Background(), r, "test-ns", "pacto-crossplane-adapter-key")
	k := cfg.Keys[0]
	if cfg.APIVersion != "pacto.dev/evidence-trust/v1" || len(cfg.Keys) != 1 || k.KeyID != crossplaneadapter.KeyID(key) ||
		k.ProducerID != "crossplane-adapter" || k.PublicKeyFile != managedPubFile ||
		!slices.Equal(k.AllowedObservationKinds, []string{"ResourceProvisioned"}) ||
		!slices.Equal(k.AllowedProviderRepos, []string{"ghcr.io/acme"}) ||
		!slices.Equal(k.AllowedContractRepos, []string{"ghcr.io/acme", strings.TrimPrefix(strings.Split(testSubject, "@")[0], "oci://")}) ||
		len(s.Data[managedPubFile]) == 0 {
		t.Errorf("managed trust = %+v", cfg)
	}
	// Chart-set provider repositories replace the registry.
	r.Adapter.ProviderRepos = []string{"ghcr.io/acme/platform"}
	if got := r.Adapter.managedTrust(key, r.Config); !strings.Contains(string(got[managedTrustFile]), "ghcr.io/acme/platform") {
		t.Errorf("trust = %s", got[managedTrustFile])
	}
}

func TestManagedTrustChecksumRollsServer(t *testing.T) {
	r := adapterReconciler(interceptor.Funcs{})
	if err := r.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	server := get(t, r, evidence.Name, &appsv1.Deployment{}).Spec.Template
	sum := server.Annotations[checksumManagedTrust]
	if sum == "" || !slices.Contains(server.Spec.Containers[0].Args, "--trust-managed") ||
		!slices.ContainsFunc(server.Spec.Volumes, func(v corev1.Volume) bool {
			return v.Secret != nil && v.Secret.SecretName == "pacto-evidence-managed-trust"
		}) {
		t.Fatalf("server = %+v", server)
	}
	// A new adapter key is a new trust entry, which rolls the server.
	if err := r.Delete(context.Background(), get(t, r, "pacto-crossplane-adapter-key", &corev1.Secret{})); err != nil {
		t.Fatal(err)
	}
	if err := r.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	if get(t, r, evidence.Name, &appsv1.Deployment{}).Spec.Template.Annotations[checksumManagedTrust] == sum {
		t.Error("a new adapter key did not roll the Evidence Server")
	}
}

func TestAdapterGateOffWithoutCrossplane(t *testing.T) {
	r := adapterReconciler(interceptor.Funcs{})
	r.Adapter.Served = func(string) (bool, error) { return false, nil }
	if err := r.Sync(context.Background()); err != nil || adapterDeployed(r) {
		t.Fatalf("err %v, deployed %v", err, adapterDeployed(r))
	}
	if e := r.Adapter.Entry(); e.Value != "off" || !strings.Contains(e.Evidence, CrossplaneAPI) {
		t.Errorf("row = %+v", e)
	}
	// The Evidence Server runs without the managed trust.
	if args := get(t, r, evidence.Name, &appsv1.Deployment{}).Spec.Template.Spec.Containers[0].Args; slices.Contains(args, "--trust-managed") {
		t.Errorf("args = %v", args)
	}
}

func TestAdapterGateOffWithoutRecorderIdentity(t *testing.T) {
	r := newReconcilerWithInterceptors(enabledCfg(), interceptor.Funcs{})
	r.Adapter = newAdapter(true)
	if err := r.Sync(context.Background()); err != nil || adapterDeployed(r) {
		t.Fatalf("err %v", err)
	}
	if e := r.Adapter.Entry(); e.Value != "off" || !strings.Contains(e.Evidence, "recorder") {
		t.Errorf("row = %+v", e)
	}
}

func TestAdapterGateOffWhenEvidenceOff(t *testing.T) {
	r := autoReconciler(interceptor.Funcs{}, recorderTrust("keys: []"))
	r.Adapter = newAdapter(true)
	r.Gate.Subjects = nil
	if err := r.Sync(context.Background()); err != nil || adapterDeployed(r) {
		t.Fatalf("err %v", err)
	}
	e := r.Adapter.Entry()
	row := detect.ProviderRows(detect.Result{Entries: []detect.Entry{e}}, "detected", time.Now())[0]
	if !strings.HasPrefix(row.Evidence, fleet.ProvisionerEvidenceOff) || len(row.Details) != 1 ||
		!strings.Contains(row.Details[0], "set evidence.registry.subjectPrefixes") {
		t.Errorf("row = %+v", row)
	}
	// Evidence disabled entirely: the same row, with that reason.
	r = newReconcilerWithInterceptors(Config{Namespace: "test-ns"}, interceptor.Funcs{})
	r.Adapter = newAdapter(true)
	if err := r.Sync(context.Background()); err != nil || !strings.Contains(r.Adapter.Entry().Details[0], "evidence.enabled is false") {
		t.Errorf("err %v, row %+v", err, r.Adapter.Entry())
	}
}

func TestAdapterGateOffRemovesDeploymentOnly(t *testing.T) {
	r := adapterReconciler(interceptor.Funcs{})
	if err := r.Sync(context.Background()); err != nil || !adapterDeployed(r) {
		t.Fatalf("err %v", err)
	}
	r.Adapter.Served = func(string) (bool, error) { return false, nil }
	if err := r.Sync(context.Background()); err != nil || adapterDeployed(r) {
		t.Fatalf("err %v, deployed %v", err, adapterDeployed(r))
	}
	// The key, the state and the recorder's identity stay.
	get(t, r, "pacto-crossplane-adapter-key", &corev1.Secret{})
	get(t, r, "pacto-crossplane-adapter-state", &corev1.ConfigMap{})
	get(t, r, "pacto-crossplane-adapter-trust", &corev1.ConfigMap{})
}

// Turning the adapter off (crossplane.adapter.enabled false) removes the
// Deployment an earlier configuration applied, keeps every other object and
// writes no row.
func TestAdapterTurnedOffRemovesDeployment(t *testing.T) {
	r := adapterReconciler(interceptor.Funcs{})
	if err := r.Sync(context.Background()); err != nil || !adapterDeployed(r) {
		t.Fatalf("err %v", err)
	}
	r.Adapter = &Adapter{Fullname: "pacto", Off: true}
	if err := r.Sync(context.Background()); err != nil || adapterDeployed(r) {
		t.Fatalf("err %v, deployed %v", err, adapterDeployed(r))
	}
	get(t, r, "pacto-crossplane-adapter-key", &corev1.Secret{})
	if ProvisionerPiece(r.Adapter) != nil {
		t.Fatal("an adapter that is not turned on writes a row")
	}
}

func TestAdapterGateUnknownKeepsState(t *testing.T) {
	r := adapterReconciler(interceptor.Funcs{})
	if err := r.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	sum := r.Adapter.managedChecksum()
	r.Adapter.Served = func(string) (bool, error) { return false, errors.New("discovery down") }
	if err := r.Sync(context.Background()); err != nil || !adapterDeployed(r) {
		t.Fatalf("unknown removed the adapter: %v", err)
	}
	if e := r.Adapter.Entry(); e.Completeness != detect.Unknown || get(t, r, evidence.Name, &appsv1.Deployment{}).Spec.Template.Annotations[checksumManagedTrust] != sum {
		t.Errorf("row = %+v", e)
	}
	// A recorder identity that cannot be read is unknown too.
	r = adapterReconciler(interceptor.Funcs{Get: func(ctx context.Context, c client.WithWatch, k client.ObjectKey, o client.Object, opts ...client.GetOption) error {
		if k == recorderTrustKey {
			return apierrors.NewForbidden(schema.GroupResource{Resource: "configmaps"}, k.Name, errors.New("no"))
		}
		return c.Get(ctx, k, o, opts...)
	}})
	if err := r.Sync(context.Background()); err != nil || r.Adapter.Entry().Completeness != detect.Unknown || adapterDeployed(r) {
		t.Errorf("err %v, row %+v", err, r.Adapter.Entry())
	}
	// An Evidence Server gate that cannot tell says so on the row.
	r = autoReconciler(interceptor.Funcs{})
	r.Adapter = newAdapter(true)
	r.Gate.LastPush = func() *detect.PushResult { return nil }
	if err := r.Sync(context.Background()); err != nil || !strings.Contains(r.Adapter.Entry().Reason, "Evidence Server gate cannot tell") {
		t.Errorf("err %v, row %+v", err, r.Adapter.Entry())
	}
	if e := newAdapter(true).Entry(); e.Completeness != detect.Unknown || newAdapter(true).managedChecksum() != "" {
		t.Errorf("first row = %+v", e)
	}
}

// failOn fails every write of a T apply configuration, a Create of a
// ConfigMap or the Get of the state ConfigMap, as asked.
func failOn[T runtime.ApplyConfiguration]() interceptor.Funcs {
	return interceptor.Funcs{Apply: func(ctx context.Context, c client.WithWatch, obj runtime.ApplyConfiguration, opts ...client.ApplyOption) error {
		if _, ok := obj.(T); ok {
			return errors.New("simulated apply error")
		}
		return c.Apply(ctx, obj, opts...)
	}}
}

func TestAdapterWriteErrorsFailTheSync(t *testing.T) {
	stateGet := interceptor.Funcs{Get: func(ctx context.Context, c client.WithWatch, k client.ObjectKey, o client.Object, opts ...client.GetOption) error {
		if k.Name == "pacto-crossplane-adapter-state" {
			return errors.New("down")
		}
		return c.Get(ctx, k, o, opts...)
	}}
	keyGet := interceptor.Funcs{Get: func(ctx context.Context, c client.WithWatch, k client.ObjectKey, o client.Object, opts ...client.GetOption) error {
		if k.Name == "pacto-crossplane-adapter-key" {
			return errors.New("down")
		}
		return c.Get(ctx, k, o, opts...)
	}}
	stateCreate := interceptor.Funcs{Create: func(ctx context.Context, c client.WithWatch, o client.Object, opts ...client.CreateOption) error {
		if o.GetName() == "pacto-crossplane-adapter-state" {
			return errors.New("denied")
		}
		return c.Create(ctx, o, opts...)
	}}
	pruneGet := interceptor.Funcs{Get: func(ctx context.Context, c client.WithWatch, k client.ObjectKey, o client.Object, opts ...client.GetOption) error {
		if k.Name == "pacto-crossplane-adapter" {
			return errors.New("down")
		}
		return c.Get(ctx, k, o, opts...)
	}}
	for name, funcs := range map[string]interceptor.Funcs{
		"key": keyGet, "state get": stateGet, "state create": stateCreate,
		"trust copy": failOn[*corev1ac.ConfigMapApplyConfiguration](), "managed trust": failOn[*corev1ac.SecretApplyConfiguration](),
	} {
		r := adapterReconciler(funcs)
		if err := r.Sync(context.Background()); err == nil || !strings.Contains(err.Error(), "provider adapter") {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	// The adapter Deployment is applied before the server's, which a failure stops.
	r := adapterReconciler(failOn[*appsv1ac.DeploymentApplyConfiguration]())
	if err := r.Sync(context.Background()); err == nil || !strings.Contains(err.Error(), "provider adapter") {
		t.Errorf("deployment: err = %v", err)
	}
	// A failing removal fails the cleanup.
	r = newReconcilerWithInterceptors(Config{Namespace: "test-ns"}, pruneGet)
	r.Adapter = newAdapter(true)
	if err := r.Sync(context.Background()); err == nil || !strings.Contains(err.Error(), "provider adapter") {
		t.Errorf("prune: err = %v", err)
	}
	// A state ConfigMap another replica created first is kept.
	r = adapterReconciler(interceptor.Funcs{Create: func(ctx context.Context, c client.WithWatch, o client.Object, opts ...client.CreateOption) error {
		if o.GetName() == "pacto-crossplane-adapter-state" {
			return apierrors.NewAlreadyExists(schema.GroupResource{Resource: "configmaps"}, o.GetName())
		}
		return c.Create(ctx, o, opts...)
	}})
	if err := r.Sync(context.Background()); err != nil {
		t.Errorf("a state another replica created failed the sync: %v", err)
	}
}

// TestContractReposDropTagAndDigest: a subject's grant is its repository
// alone; a tag beside the digest used to stay on it and match nothing.
func TestContractReposDropTagAndDigest(t *testing.T) {
	d := "@sha256:" + strings.Repeat("a", 64)
	got := contractRepos(Config{Subjects: []string{"oci://r.io/a/svc" + d, "oci://r.io/a/svc:1.0.0" + d},
		SubjectPrefixes: []string{"oci://r.io/b/"}})
	if want := []string{"r.io/a/svc", "r.io/b"}; !slices.Equal(got, want) {
		t.Fatalf("contractRepos = %v, want %v", got, want)
	}
}
