/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

// Package offeringonly runs the chart's namespace guard (the offering-only
// policy) on a real apiserver (envtest). It lives apart from the admission
// package because that package lets every authenticated user do anything,
// which would make every kind look like one the adapter may create: here only
// the group pacto:test-writers may write, and the adapter's own grant is the
// one the policy's authorizer check reads.
package offeringonly

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/yaml"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
	sigsyaml "sigs.k8s.io/yaml"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

const (
	guarded    = "team-billing"
	free       = "team-free"
	writers    = "pacto:test-writers"
	adapter    = "system:serviceaccount:pacto-system:d-pacto-operator-crossplane-adapter"
	core       = "system:serviceaccount:crossplane-system:crossplane"
	provider   = "system:serviceaccount:crossplane-system:provider-aws-s3-0a1b2c"
	xpGroup    = "system:serviceaccounts:crossplane-system"
	kustomize  = "system:serviceaccount:flux-system:kustomize-controller"
	breakGlass = "pacto:break-glass"
	promoter   = "system:serviceaccount:pacto-delivery:d-pacto-operator-delivery"
	managedBy  = "delivery.pacto.trianalab.io/managed-by"
	iPromoter  = "system:serviceaccount:pacto-delivery:i-pacto-operator-delivery"
	rootName   = "pacto-trusted-root"
	// memberRootName is adapterworkload.MemberTrustedRootSecretName.
	memberRootName = "member-trusted-root"
)

var (
	cfg   *rest.Config
	admin client.Client
)

// Stand-ins for a claim, a namespaced XR, a namespaced managed resource, a
// Usage and a Flux Kustomization: the group, version and plural the policy
// sees, accepting any fields.
const crds = `
apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
metadata: {name: postgresqlinstances.platform.acme.test}
spec:
  group: platform.acme.test
  names: {kind: PostgreSQLInstance, plural: postgresqlinstances, singular: postgresqlinstance, listKind: PostgreSQLInstanceList}
  scope: Namespaced
  versions:
  - {name: v1alpha1, served: true, storage: true, subresources: {status: {}}, schema: {openAPIV3Schema: {type: object, x-kubernetes-preserve-unknown-fields: true}}}
---
apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
metadata: {name: xpostgresqlinstances.platform.acme.test}
spec:
  group: platform.acme.test
  names: {kind: XPostgreSQLInstance, plural: xpostgresqlinstances, singular: xpostgresqlinstance, listKind: XPostgreSQLInstanceList}
  scope: Namespaced
  versions:
  - {name: v1alpha1, served: true, storage: true, subresources: {status: {}}, schema: {openAPIV3Schema: {type: object, x-kubernetes-preserve-unknown-fields: true}}}
---
apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
metadata: {name: buckets.s3.aws.m.acme.test}
spec:
  group: s3.aws.m.acme.test
  names: {kind: Bucket, plural: buckets, singular: bucket, listKind: BucketList}
  scope: Namespaced
  versions:
  - {name: v1beta1, served: true, storage: true, subresources: {status: {}}, schema: {openAPIV3Schema: {type: object, x-kubernetes-preserve-unknown-fields: true}}}
---
apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
metadata: {name: secretsstores.catalog.pacto.trianalab.io}
spec:
  group: catalog.pacto.trianalab.io
  names: {kind: SecretsStore, plural: secretsstores, singular: secretsstore, listKind: SecretsStoreList}
  scope: Namespaced
  versions:
  - {name: v1, served: true, storage: true, subresources: {status: {}}, schema: {openAPIV3Schema: {type: object, x-kubernetes-preserve-unknown-fields: true}}}
---
apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
metadata: {name: usages.protection.crossplane.io}
spec:
  group: protection.crossplane.io
  names: {kind: Usage, plural: usages, singular: usage, listKind: UsageList}
  scope: Namespaced
  versions:
  - {name: v1beta1, served: true, storage: true, schema: {openAPIV3Schema: {type: object, x-kubernetes-preserve-unknown-fields: true}}}
---
apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
metadata: {name: kustomizations.kustomize.toolkit.fluxcd.io}
spec:
  group: kustomize.toolkit.fluxcd.io
  names: {kind: Kustomization, plural: kustomizations, singular: kustomization, listKind: KustomizationList}
  scope: Namespaced
  versions:
  - {name: v1, served: true, storage: true, schema: {openAPIV3Schema: {type: object, x-kubernetes-preserve-unknown-fields: true}}}
---
apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
metadata: {name: helmreleases.helm.toolkit.fluxcd.io}
spec:
  group: helm.toolkit.fluxcd.io
  names: {kind: HelmRelease, plural: helmreleases, singular: helmrelease, listKind: HelmReleaseList}
  scope: Namespaced
  versions:
  - {name: v2, served: true, storage: true, schema: {openAPIV3Schema: {type: object, x-kubernetes-preserve-unknown-fields: true}}}
---
apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
metadata: {name: ocirepositories.source.toolkit.fluxcd.io}
spec:
  group: source.toolkit.fluxcd.io
  names: {kind: OCIRepository, plural: ocirepositories, singular: ocirepository, listKind: OCIRepositoryList}
  scope: Namespaced
  versions:
  - {name: v1, served: true, storage: true, schema: {openAPIV3Schema: {type: object, x-kubernetes-preserve-unknown-fields: true}}}
---
apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
metadata: {name: buckets.source.toolkit.fluxcd.io}
spec:
  group: source.toolkit.fluxcd.io
  names: {kind: Bucket, plural: buckets, singular: bucket, listKind: BucketList}
  scope: Namespaced
  versions:
  - {name: v1, served: true, storage: true, schema: {openAPIV3Schema: {type: object, x-kubernetes-preserve-unknown-fields: true}}}
---
apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
metadata: {name: helmcharts.source.toolkit.fluxcd.io}
spec:
  group: source.toolkit.fluxcd.io
  names: {kind: HelmChart, plural: helmcharts, singular: helmchart, listKind: HelmChartList}
  scope: Namespaced
  versions:
  - {name: v1, served: true, storage: true, schema: {openAPIV3Schema: {type: object, x-kubernetes-preserve-unknown-fields: true}}}
`

// cluster holds the namespaces, the writers' grant and the adapter's. The
// adapter's ClusterRole grants the four Crossplane stand-ins and a
// ClusterRoleBinding binds it, as the chart does. The chart's ClusterRole
// aggregates only the per-XRD aggregate-to-edit roles, so in a real cluster
// the guard covers claims and namespaced XRs; the Bucket and Usage grants
// here prove the mechanism, which guards whatever kind the adapter may
// create. Nothing is bound to system:authenticated.
const cluster = `
apiVersion: v1
kind: Namespace
metadata: {name: team-billing, labels: {delivery.pacto.trianalab.io/managed-by: pacto}}
---
apiVersion: v1
kind: Namespace
metadata: {name: team-free}
---
apiVersion: v1
kind: Namespace
metadata: {name: crossplane-system}
---
apiVersion: v1
kind: Namespace
metadata: {name: team-break}
---
apiVersion: v1
kind: ServiceAccount
metadata: {name: pacto-break-glass-edit, namespace: team-break}
---
apiVersion: v1
kind: ServiceAccount
metadata: {name: worker, namespace: team-break}
---
apiVersion: v1
kind: Namespace
metadata: {name: pacto-env-sec}
---
apiVersion: v1
kind: Namespace
metadata: {name: team-cache}
---
apiVersion: v1
kind: ServiceAccount
metadata: {name: pacto-composition-installer, namespace: pacto-env-sec}
---
apiVersion: v1
kind: ServiceAccount
metadata: {name: worker, namespace: pacto-env-sec}
---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRoleBinding
metadata: {name: test-writers}
roleRef: {apiGroup: rbac.authorization.k8s.io, kind: ClusterRole, name: cluster-admin}
subjects:
- {apiGroup: rbac.authorization.k8s.io, kind: Group, name: "pacto:test-writers"}
---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata: {name: d-pacto-operator-crossplane-adapter}
rules:
- apiGroups: [platform.acme.test]
  resources: [postgresqlinstances, xpostgresqlinstances]
  verbs: [create, update]
- apiGroups: [s3.aws.m.acme.test]
  resources: [buckets]
  verbs: [create, update]
- apiGroups: [protection.crossplane.io]
  resources: [usages]
  verbs: [create, update]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRoleBinding
metadata: {name: d-pacto-operator-crossplane-adapter}
roleRef: {apiGroup: rbac.authorization.k8s.io, kind: ClusterRole, name: d-pacto-operator-crossplane-adapter}
subjects:
- {kind: ServiceAccount, name: d-pacto-operator-crossplane-adapter, namespace: pacto-system}
`

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	dir, err := os.MkdirTemp("", "pacto-offering-only-crds")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() { _ = os.RemoveAll(dir) }()
	if err := os.WriteFile(filepath.Join(dir, "crds.yaml"), []byte(crds), 0o600); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	env := &envtest.Environment{CRDDirectoryPaths: []string{dir}, ErrorIfCRDPathMissing: true}
	if os.Getenv("KUBEBUILDER_ASSETS") == "" {
		env.BinaryAssetsDirectory = newestAssets()
	}
	if cfg, err = env.Start(); err != nil {
		fmt.Fprintln(os.Stderr, "envtest:", err)
		return 1
	}
	defer func() { _ = env.Stop() }()
	if admin, err = client.New(cfg, client.Options{}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if err := setup(); err != nil {
		fmt.Fprintln(os.Stderr, "setup:", err)
		return 1
	}
	return m.Run()
}

// newestAssets is the newest envtest control plane under bin/k8s, for a run
// outside make; "" lets envtest look where it always does.
func newestAssets() string {
	dirs, _ := filepath.Glob(filepath.Join("..", "..", "..", "bin", "k8s", "*"))
	sort.Strings(dirs)
	if len(dirs) == 0 {
		return ""
	}
	return dirs[len(dirs)-1]
}

// setup applies the cluster, renders the guard under profile platform with
// Crossplane installed elsewhere and waits until a hand-written claim is
// refused: then the policy is loaded and the adapter's grant is visible.
func setup() error {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := apply(ctx, []byte(cluster)); err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, "helm", "template", "d", filepath.Join("..", "..", "..", "charts", "pacto-operator"),
		"-n", "pacto-system", "-s", "templates/delivery/namespace-guard.yaml",
		"--set", "profile=platform", "--set", "registry=ghcr.io/acme",
		"--set", "delivery.recorder.signing.kms=awskms:///alias/pacto-recorder",
		"--set", "platform.namespaceGuard.crossplaneNamespace=crossplane-system",
		"--api-versions", "admissionregistration.k8s.io/v1/ValidatingAdmissionPolicy")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("helm template: %w: %s", err, stderr.String())
	}
	if err := apply(ctx, out); err != nil {
		return err
	}
	if err := applyTrustedRootPolicies(ctx); err != nil {
		return err
	}
	if err := applyBreakGlassPolicy(ctx); err != nil {
		return err
	}
	if err := applyInstallerPolicy(ctx); err != nil {
		return err
	}
	if err := applyNamespaceRetirePolicy(ctx); err != nil {
		return err
	}
	if err := applyPodLabelsPolicy(ctx); err != nil {
		return err
	}
	probes := map[string]func() error{
		"the namespace guard": func() error { return as("alice").Create(ctx, claim(guarded, uniq("probe"))) },
		"the trusted root policy": func() error {
			return as("alice").Create(ctx, rootSecret(guarded, rootName, map[string]string{managedBy: "pacto"}, nil))
		},
		"the promoter-managed policy": func() error {
			return as(iPromoter).Create(ctx, rootSecret(free, uniq("probe"), map[string]string{managedBy: "pacto"}, nil))
		},
	}
	probes["the break-glass credentials policy"] = func() error {
		return as("alice").Create(ctx, bgPod(uniq("probe"), "pacto-break-glass-edit"))
	}
	probes["the composition installer policy"] = func() error {
		return as("alice").Create(ctx, installerPod(installer))
	}
	probes["the composition installer writers policy"] = func() error {
		return as("alice").Create(ctx, composedSource(envNS, uniq("probe")))
	}
	probes["the block composite writers policy"] = func() error {
		return as("alice").Create(ctx, blockComposite(true))
	}
	probes["the catalog composite writers policy"] = func() error {
		return as("alice").Create(ctx, catalogComposite(uniq("probe"), nil, nil))
	}
	probes["the promoter namespace delete policy"] = func() error {
		n := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: uniq("probe")}}
		if err := admin.Create(ctx, n); err != nil {
			return err
		}
		return as(promoter).Delete(ctx, n)
	}
	probes["the pod labels policy"] = func() error {
		return as("alice").Create(ctx, labelledPod(map[string]string{serviceKey: "probe"}, false))
	}
	for what, probe := range probes {
		if err := waitRefusing(ctx, what, probe); err != nil {
			return err
		}
	}
	time.Sleep(2 * time.Second)
	return nil
}

// waitRefusing waits until probe is refused: then the policy it hits is
// loaded.
func waitRefusing(ctx context.Context, what string, probe func() error) error {
	for {
		err := probe()
		if apierrors.IsForbidden(err) {
			return nil
		}
		if ctx.Err() != nil {
			return fmt.Errorf("%s never started refusing: %v", what, err)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// applyTrustedRootPolicies renders the delivery admission policies under
// release i, with profile platform, Flux and a trusted root, and applies only the
// two that bound the trusted root Secret: any other i policy would treat
// the d promoter the namespace guard names as a stranger.
func applyTrustedRootPolicies(ctx context.Context) error {
	cmd := exec.CommandContext(ctx, "helm", "template", "i", filepath.Join("..", "..", "..", "charts", "pacto-operator"),
		"-n", "pacto-system", "-s", "templates/delivery/admission.yaml",
		"--set", "profile=platform", "--set", "registry=ghcr.io/acme",
		"--set", "delivery.recorder.signing.kms=awskms:///alias/pacto-recorder",
		"--set-string", "delivery.publishers.trustedRoot=trusted-root-json",
		"--api-versions", "admissionregistration.k8s.io/v1/ValidatingAdmissionPolicy")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("helm template: %w: %s", err, stderr.String())
	}
	keep := map[string]bool{"i-pacto-operator-delivery-promoter-managed": true, "i-pacto-operator-delivery-trusted-root": true}
	var docs []byte
	n := 0
	for dec := yaml.NewYAMLOrJSONDecoder(bytes.NewReader(out), 4096); ; {
		u := &unstructured.Unstructured{}
		if err := dec.Decode(&u.Object); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return err
		}
		if keep[u.GetName()] {
			b, _ := u.MarshalJSON()
			docs, n = append(append(docs, b...), '\n'), n+1
		}
	}
	if n != 4 {
		return fmt.Errorf("rendered %d of the 4 trusted root policies and bindings", n)
	}
	return apply(ctx, docs)
}

func apply(ctx context.Context, docs []byte) error {
	dec := yaml.NewYAMLOrJSONDecoder(bytes.NewReader(docs), 4096)
	for {
		u := &unstructured.Unstructured{}
		if err := dec.Decode(&u.Object); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		if len(u.Object) == 0 {
			continue
		}
		if err := admin.Create(ctx, u); err != nil && !apierrors.IsAlreadyExists(err) {
			return fmt.Errorf("%s %s: %w", u.GetKind(), u.GetName(), err)
		}
	}
}

// as is a client acting as user in groups plus pacto:test-writers, through
// impersonation: RBAC lets every test user write, so admission alone decides.
func as(user string, groups ...string) client.Client {
	c := rest.CopyConfig(cfg)
	c.Impersonate = rest.ImpersonationConfig{UserName: user, Groups: append([]string{writers}, groups...)}
	cl, err := client.New(c, client.Options{})
	if err != nil {
		panic(err)
	}
	return cl
}

func object(apiVersion, kind, namespace, name string, spec map[string]any) *unstructured.Unstructured {
	u := &unstructured.Unstructured{Object: map[string]any{"apiVersion": apiVersion, "kind": kind, "spec": spec}}
	u.SetNamespace(namespace)
	u.SetName(name)
	return u
}

func claim(namespace, name string) *unstructured.Unstructured {
	return object("platform.acme.test/v1alpha1", "PostgreSQLInstance", namespace, name, map[string]any{"storageGB": int64(20)})
}

// adapterClaim is a claim the adapter created in the guarded namespace.
func adapterClaim(t *testing.T) *unstructured.Unstructured {
	t.Helper()
	u := claim(guarded, uniq("db"))
	allowed(t, as(adapter).Create(context.Background(), u))
	return u
}

// update re-reads u, applies change and writes it back as c.
func update(c client.Client, u *unstructured.Unstructured, change func(*unstructured.Unstructured)) error {
	fresh := &unstructured.Unstructured{}
	fresh.SetGroupVersionKind(u.GroupVersionKind())
	if err := admin.Get(context.Background(), client.ObjectKeyFromObject(u), fresh); err != nil {
		return err
	}
	change(fresh)
	return c.Update(context.Background(), fresh)
}

func setSpec(field string, value any) func(*unstructured.Unstructured) {
	return func(u *unstructured.Unstructured) {
		_ = unstructured.SetNestedField(u.Object, value, "spec", field)
	}
}

func annotate(key, value string) func(*unstructured.Unstructured) {
	return func(u *unstructured.Unstructured) {
		a := u.GetAnnotations()
		if a == nil {
			a = map[string]string{}
		}
		a[key] = value
		u.SetAnnotations(a)
	}
}

// refused fails the test unless err is a NamespaceNotOwned refusal naming
// the namespace and the kind.
func refused(t *testing.T, err error, kind string) {
	t.Helper()
	if !apierrors.IsForbidden(err) {
		t.Fatalf("got %v, want a NamespaceNotOwned refusal", err)
	}
	for _, want := range []string{"NamespaceNotOwned: ", guarded, kind, "Next: "} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("refusal %q does not name %q", err.Error(), want)
		}
	}
}

func allowed(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("refused: %v", err)
	}
}

func uniq(prefix string) string { return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano()) }

func TestOfferingOnlyRefusesHandAppliedClaim(t *testing.T) {
	refused(t, as("alice").Create(context.Background(), claim(guarded, uniq("db"))), "PostgreSQLInstance")
}

func TestOfferingOnlyRefusesHandAppliedXR(t *testing.T) {
	xr := object("platform.acme.test/v1alpha1", "XPostgreSQLInstance", guarded, uniq("xdb"), map[string]any{"storageGB": int64(20)})
	refused(t, as("alice").Create(context.Background(), xr), "XPostgreSQLInstance")
}

// Guarded only because the stand-in ClusterRole grants Usage (see cluster).
func TestOfferingOnlyRefusesHandAppliedUsage(t *testing.T) {
	u := object("protection.crossplane.io/v1beta1", "Usage", guarded, uniq("use"), map[string]any{"replayDeletion": true})
	refused(t, as("alice").Create(context.Background(), u), "Usage")
}

func TestOfferingOnlySpecUpdateRefused(t *testing.T) {
	u := adapterClaim(t)
	refused(t, update(as("alice"), u, setSpec("storageGB", int64(200))), "PostgreSQLInstance")
}

func TestOfferingOnlyCrossplaneAnnotationRefused(t *testing.T) {
	u := adapterClaim(t)
	refused(t, update(as("alice"), u, annotate("crossplane.io/external-name", "someone-elses-db")), "PostgreSQLInstance")
	refused(t, update(as("alice"), u, annotate("crossplane.io/paused", "true")), "PostgreSQLInstance")
	allowed(t, update(as(adapter), u, annotate("crossplane.io/paused", "true")))
	allowed(t, update(as(core, xpGroup), u, annotate("crossplane.io/external-name", "db-0a1b2c")))
}

func TestOfferingOnlyGitOpsUserRefused(t *testing.T) {
	refused(t, as(kustomize, "system:serviceaccounts:flux-system").Create(context.Background(), claim(guarded, uniq("db"))), "PostgreSQLInstance")
}

func TestOfferingOnlyAdmitsAdapter(t *testing.T) {
	u := adapterClaim(t)
	allowed(t, update(as(adapter), u, setSpec("storageGB", int64(40))))
}

func TestOfferingOnlyCrossplaneCoreExempt(t *testing.T) {
	u := adapterClaim(t)
	allowed(t, update(as(core, xpGroup), u, setSpec("resourceRef", map[string]any{"name": "xdb-0a1b2c"})))
}

func TestOfferingOnlyProviderLateInitAdmitted(t *testing.T) {
	b := object("s3.aws.m.acme.test/v1beta1", "Bucket", guarded, uniq("bucket"), map[string]any{"forProvider": map[string]any{}})
	allowed(t, as(adapter).Create(context.Background(), b))
	allowed(t, update(as(provider, xpGroup), b, setSpec("forProvider", map[string]any{"region": "eu-west-1"})))
}

func TestOfferingOnlyBreakGlass(t *testing.T) {
	u := claim(guarded, uniq("db"))
	allowed(t, as("alice", breakGlass).Create(context.Background(), u))
	allowed(t, update(as("alice", breakGlass), u, setSpec("storageGB", int64(200))))
}

func TestOfferingOnlyMetadataUpdatePasses(t *testing.T) {
	u := adapterClaim(t)
	allowed(t, update(as("alice"), u, func(o *unstructured.Unstructured) {
		o.SetLabels(map[string]string{"kustomize.toolkit.fluxcd.io/name": "apps"})
		annotate("argocd.argoproj.io/tracking-id", "apps:platform.acme.test/PostgreSQLInstance:team-billing/db")(o)
		o.SetFinalizers([]string{"example.test/hold"})
	}))
}

func TestOfferingOnlyDeleteUntouched(t *testing.T) {
	u := adapterClaim(t)
	allowed(t, as("alice").Delete(context.Background(), u))
}

func TestOfferingOnlyLeavesUnlabelledNamespace(t *testing.T) {
	allowed(t, as("alice").Create(context.Background(), claim(free, uniq("db"))))
}

func TestOfferingOnlyIgnoresKindsTheAdapterCannotCreate(t *testing.T) {
	k := object("kustomize.toolkit.fluxcd.io/v1", "Kustomization", guarded, uniq("apps"), map[string]any{"path": "./"})
	allowed(t, as("alice").Create(context.Background(), k))
}

func TestOfferingOnlyIgnoresBuiltIns(t *testing.T) {
	cm := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "v1", "kind": "ConfigMap", "data": map[string]any{"a": "b"}}}
	cm.SetNamespace(guarded)
	cm.SetName(uniq("cm"))
	allowed(t, as("alice").Create(context.Background(), cm))
}

// The managed label is what puts a namespace under the guard: only the
// promoter or break-glass changes or removes it, and other labels pass.
func TestOfferingOnlyNamespaceLabelGuarded(t *testing.T) {
	ctx := context.Background()
	const msg = "only the Pacto delivery promoter or break-glass changes it"
	n := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: uniq("team"), Labels: map[string]string{managedBy: "pacto"}}}
	allowed(t, admin.Create(ctx, n))
	relabel := func(c client.Client, change func(map[string]string)) error {
		fresh := &corev1.Namespace{}
		if err := admin.Get(ctx, client.ObjectKeyFromObject(n), fresh); err != nil {
			return err
		}
		change(fresh.Labels)
		return c.Update(ctx, fresh)
	}
	drop := func(l map[string]string) { delete(l, managedBy) }
	change := func(l map[string]string) { l[managedBy] = "someone" }
	restore := func(l map[string]string) { l[managedBy] = "pacto" }
	for _, edit := range []func(map[string]string){drop, change} {
		err := relabel(as("alice"), edit)
		if !apierrors.IsForbidden(err) || !strings.Contains(err.Error(), msg) {
			t.Fatalf("alice relabelling the namespace: got %v, want a refusal naming %q", err, msg)
		}
	}
	allowed(t, relabel(as("alice"), func(l map[string]string) { l["team"] = "billing" }))
	allowed(t, relabel(as(promoter), drop))
	allowed(t, relabel(as(promoter), restore))
	allowed(t, relabel(as("root", breakGlass), change))
	allowed(t, relabel(as("root", breakGlass), restore))
}

// rootSecret is a Secret name in ns labelled labels, holding data, or the
// one key trusted_root.json when data is nil.
func rootSecret(ns, name string, labels map[string]string, data map[string][]byte) *corev1.Secret {
	if data == nil {
		data = map[string][]byte{"trusted_root.json": []byte("{}")}
	}
	return &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name, Labels: labels}, Data: data}
}

// newNamespace is a fresh namespace, labelled managed-by=pacto when managed.
func newNamespace(t *testing.T, managed bool) string {
	t.Helper()
	n := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: uniq("ns")}}
	if managed {
		n.Labels = map[string]string{managedBy: "pacto"}
	}
	allowed(t, admin.Create(context.Background(), n))
	return n.Name
}

// refusedWith fails the test unless err is a refusal starting with code.
func refusedWith(t *testing.T, err error, code string) {
	t.Helper()
	if !apierrors.IsForbidden(err) || !strings.Contains(err.Error(), code+": ") {
		t.Fatalf("got %v, want a %s refusal", err, code)
	}
}

// The promoter writes one Secret: pacto-trusted-root, Opaque, labelled,
// holding only trusted_root.json.
func TestPromoterManagedTrustedRootSecret(t *testing.T) {
	ctx := context.Background()
	label := map[string]string{managedBy: "pacto"}
	ns := newNamespace(t, true)
	s := rootSecret(ns, rootName, label, nil)
	allowed(t, as(iPromoter).Create(ctx, s))
	s.Data = map[string][]byte{"trusted_root.json": []byte(`{"rotated":true}`)}
	allowed(t, as(iPromoter).Update(ctx, s))
	allowed(t, as(iPromoter).Delete(ctx, s))

	const code = "ControllerOutOfBounds"
	refusedWith(t, as(iPromoter).Create(ctx, rootSecret(newNamespace(t, true), "other", label, nil)), code)
	token := rootSecret(newNamespace(t, true), rootName, label, nil)
	token.Type = corev1.SecretTypeServiceAccountToken
	token.Annotations = map[string]string{corev1.ServiceAccountNameKey: "default"}
	refusedWith(t, as(iPromoter).Create(ctx, token), code)
	two := rootSecret(newNamespace(t, true), rootName, label, map[string][]byte{"trusted_root.json": []byte("{}"), "extra": []byte("x")})
	refusedWith(t, as(iPromoter).Create(ctx, two), code)
	refusedWith(t, as(iPromoter).Create(ctx, rootSecret(newNamespace(t, true), rootName, nil, nil)), code)
}

// Only the promoter or break-glass writes pacto-trusted-root where Pacto
// manages it: a labelled one anywhere, or any of that name in a labelled
// namespace.
func TestTrustedRootSecretOnlyPromoter(t *testing.T) {
	ctx := context.Background()
	const code = "PointerGuarded"
	label := map[string]string{managedBy: "pacto"}
	ns := newNamespace(t, true)
	refusedWith(t, as("alice").Create(ctx, rootSecret(ns, rootName, nil, nil)), code)
	allowed(t, as(iPromoter).Create(ctx, rootSecret(ns, rootName, label, nil)))
	swap := func(u *unstructured.Unstructured) {
		_ = unstructured.SetNestedField(u.Object, "e30=", "data", "trusted_root.json")
	}
	s := &unstructured.Unstructured{}
	s.SetAPIVersion("v1")
	s.SetKind("Secret")
	s.SetNamespace(ns)
	s.SetName(rootName)
	refusedWith(t, update(as("alice"), s, swap), code)
	refusedWith(t, as("alice").Delete(ctx, rootSecret(ns, rootName, nil, nil)), code)
	allowed(t, update(as("root", breakGlass), s, swap))
	allowed(t, as("alice").Create(ctx, rootSecret(ns, uniq("other"), nil, nil)))
	// The organization provisions a joining member's root under its own
	// name in a namespace Pacto manages, while pacto-trusted-root stays the
	// promoter's.
	member := rootSecret(ns, memberRootName, nil, nil)
	allowed(t, as("alice").Create(ctx, member))
	allowed(t, as("alice").Delete(ctx, member))
	refusedWith(t, as("alice").Create(ctx, rootSecret(newNamespace(t, true), rootName, nil, nil)), code)
	// Deleting the namespace deletes it: the namespace controller and the
	// garbage collector may, though neither may write it.
	allowed(t, as(iPromoter).Delete(ctx, rootSecret(ns, rootName, nil, nil)))
	for _, lifecycle := range []string{"system:serviceaccount:kube-system:namespace-controller", "system:serviceaccount:kube-system:generic-garbage-collector"} {
		refusedWith(t, as(lifecycle).Create(ctx, rootSecret(ns, rootName, label, nil)), code)
		allowed(t, as(iPromoter).Create(ctx, rootSecret(ns, rootName, label, nil)))
		allowed(t, as(lifecycle).Delete(ctx, rootSecret(ns, rootName, nil, nil)))
	}

	// In a namespace Pacto did not create, an unlabelled one is anyone's; the
	// labelled one the promoter created is not.
	open := newNamespace(t, false)
	allowed(t, as("alice").Create(ctx, rootSecret(open, rootName, nil, nil)))
	allowed(t, as("alice").Delete(ctx, rootSecret(open, rootName, nil, nil)))
	allowed(t, as(iPromoter).Create(ctx, rootSecret(open, rootName, label, nil)))
	s.SetNamespace(open)
	refusedWith(t, update(as("alice"), s, swap), code)
	refusedWith(t, update(as("alice"), s, func(u *unstructured.Unstructured) { u.SetLabels(nil) }), code)
}

// TestOfferingOnlyMessageMatchesCatalog: the refusal names the namespace and
// the kind and ends with the catalog's next step for NamespaceNotOwned.
func TestOfferingOnlyMessageMatchesCatalog(t *testing.T) {
	err := as("alice").Create(context.Background(), claim(guarded, uniq("db")))
	refused(t, err, "PostgreSQLInstance")
	e, _ := refusal.Lookup(refusal.NamespaceNotOwned)
	if !strings.Contains(err.Error(), "NamespaceNotOwned: "+guarded+" is managed by Pacto") ||
		!strings.HasSuffix(strings.TrimSpace(err.Error()), ". Next: "+e.Next) {
		t.Fatalf("refusal %q does not end with the catalog's next step %q", err, e.Next)
	}
}

// conformanceCases make the NamespaceNotOwned rows of the core's conformance
// table by hand and return the apiserver's answer.
var conformanceCases = map[string]func() error{
	"raw claim applied by hand in a guarded namespace": func() error {
		return as("alice").Create(context.Background(), claim(guarded, uniq("db")))
	},
}

// TestConformanceAdmission drives the NamespaceNotOwned rows of the
// conformance table's admission column (the admission package drives the
// others): each is refused with a message that starts with the code and ends
// with the catalog's next step.
func TestConformanceAdmission(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "pkg", "block", "testdata", "conformance.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Rows []struct {
			Name      string `json:"name"`
			Admission string `json:"admission"`
		} `json:"rows"`
	}
	if err := sigsyaml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	e, _ := refusal.Lookup(refusal.NamespaceNotOwned)
	ran := 0
	for _, row := range doc.Rows {
		if row.Admission != string(refusal.NamespaceNotOwned) {
			continue
		}
		t.Run(row.Name, func(t *testing.T) {
			mistake, ok := conformanceCases[row.Name]
			if !ok {
				t.Fatalf("no admission case makes %q", row.Name)
			}
			err := mistake()
			if !apierrors.IsForbidden(err) || !strings.Contains(err.Error(), "denied request: "+row.Admission+": ") ||
				!strings.HasSuffix(strings.TrimSpace(err.Error()), ". Next: "+e.Next) {
				t.Fatalf("got %v, want a %s refusal ending with %q", err, row.Admission, e.Next)
			}
		})
		ran++
	}
	if ran == 0 {
		t.Fatal("no conformance row reaches the namespace guard")
	}
}
