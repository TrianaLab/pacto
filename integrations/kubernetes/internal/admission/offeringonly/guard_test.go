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
`

// cluster holds the namespaces, the writers' grant and the adapter's. The
// adapter's ClusterRole grants the four Crossplane stand-ins, as its
// aggregation does for every kind an aggregated role grants, and a
// ClusterRoleBinding binds it, as the chart does. Nothing is bound to
// system:authenticated.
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

// setup applies the cluster, renders the guard under profile idp with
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
		"--set", "profile=idp", "--set", "registry=ghcr.io/acme",
		"--set", "delivery.recorder.signing.kms=awskms:///alias/pacto-recorder",
		"--set", "idp.namespaceGuard.crossplaneNamespace=crossplane-system",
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
	for {
		err := as("alice").Create(ctx, claim(guarded, uniq("probe")))
		if apierrors.IsForbidden(err) {
			time.Sleep(2 * time.Second)
			return nil
		}
		if ctx.Err() != nil {
			return fmt.Errorf("the namespace guard never started refusing: %v", err)
		}
		time.Sleep(200 * time.Millisecond)
	}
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
