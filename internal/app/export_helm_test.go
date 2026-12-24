package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/rest"
	k8stesting "k8s.io/client-go/testing"
	clientcmdapi "k8s.io/client-go/tools/clientcmd/api"

	"github.com/trianalab/pacto/v5/internal/k8sclient"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/ociindex"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/signing"
)

// exportKinds is what the fake clusters serve: the kinds the export reads,
// a subresource, a kind with no list verb and a kind it skips.
var exportKinds = []*metav1.APIResourceList{
	{GroupVersion: "v1", APIResources: []metav1.APIResource{
		{Name: "secrets", Kind: "Secret", Namespaced: true, Verbs: []string{"list"}},
		{Name: "configmaps", Kind: "ConfigMap", Namespaced: true, Verbs: []string{"list"}},
		{Name: "pods", Kind: "Pod", Namespaced: true, Verbs: []string{"list"}},
		{Name: "bindings", Kind: "Binding", Namespaced: true, Verbs: []string{"create"}},
	}},
	{GroupVersion: "apps/v1", APIResources: []metav1.APIResource{
		{Name: "deployments", Kind: "Deployment", Namespaced: true, Verbs: []string{"list"}},
		{Name: "deployments/status", Kind: "Deployment", Namespaced: true, Verbs: []string{"get"}},
	}},
	{GroupVersion: "apiextensions.k8s.io/v1", APIResources: []metav1.APIResource{
		{Name: "customresourcedefinitions", Kind: "CustomResourceDefinition", Verbs: []string{"list"}},
	}},
	{GroupVersion: "acme.io/v1", APIResources: []metav1.APIResource{
		{Name: "widgets", Kind: "Widget", Namespaced: true, Verbs: []string{"list"}},
	}},
	{GroupVersion: "external-secrets.io/v1", APIResources: []metav1.APIResource{
		{Name: "externalsecrets", Kind: "ExternalSecret", Namespaced: true, Verbs: []string{"list", "get"}},
	}},
}

var exportListKinds = map[schema.GroupVersionResource]string{
	{Version: "v1", Resource: "secrets"}:                                                  "SecretList",
	{Version: "v1", Resource: "configmaps"}:                                               "ConfigMapList",
	{Version: "v1", Resource: "pods"}:                                                     "PodList",
	{Group: "apps", Version: "v1", Resource: "deployments"}:                               "DeploymentList",
	{Group: "apiextensions.k8s.io", Version: "v1", Resource: "customresourcedefinitions"}: "CustomResourceDefinitionList",
	{Group: "acme.io", Version: "v1", Resource: "widgets"}:                                "WidgetList",
	{Group: "external-secrets.io", Version: "v1", Resource: "externalsecrets"}:            "ExternalSecretList",
	{Group: "external-secrets.io", Version: "v1", Resource: "secretstores"}:               "SecretStoreList",
}

type stubDiscovery struct {
	lists []*metav1.APIResourceList
	err   error
}

func (d stubDiscovery) ServerPreferredResources() ([]*metav1.APIResourceList, error) {
	return d.lists, d.err
}

func exportObj(apiVersion, kind, ns, name string, labels map[string]any, extra map[string]any) *unstructured.Unstructured {
	md := map[string]any{"name": name, "labels": labels, "uid": "uid-" + name, "resourceVersion": "9"}
	if ns != "" {
		md["namespace"] = ns
	}
	o := map[string]any{"apiVersion": apiVersion, "kind": kind, "metadata": md}
	for k, v := range extra {
		o[k] = v
	}
	return &unstructured.Unstructured{Object: o}
}

var (
	byOperator = map[string]any{"app.kubernetes.io/managed-by": "pacto-operator"}
	// byPactoPartOf matches two selectors.
	byPactoPartOf = map[string]any{"app.kubernetes.io/managed-by": "pacto", "app.kubernetes.io/part-of": "pacto"}
	byChart       = map[string]any{"app.kubernetes.io/managed-by": "Helm", "app.kubernetes.io/name": "pacto-operator"}
	partOf        = map[string]any{"app.kubernetes.io/part-of": "pacto"}
	managed       = map[string]any{"delivery.pacto.trianalab.io/managed-by": "pacto"}
)

// hubObjects is a starter hub: the chart's Deployment, the operator's key
// Secret, a managed object and what the export leaves out.
func hubObjects() []runtime.Object {
	owned := exportObj("v1", "ConfigMap", "pacto", "owned", byOperator, nil)
	owned.SetOwnerReferences([]metav1.OwnerReference{{Kind: "Deployment", Name: "x", UID: "u", Controller: new(true)}})
	return []runtime.Object{
		exportObj("apps/v1", "Deployment", "pacto", "pacto-operator", byChart, map[string]any{"spec": map[string]any{"replicas": int64(1)}, "status": map[string]any{"ready": int64(1)}}),
		exportObj("v1", "Secret", "pacto", "pacto-installkey", byOperator, map[string]any{"data": map[string]any{"key": "c2VjcmV0LWtleQ=="}}),
		exportObj("v1", "ConfigMap", "payments", "stage-state", managed, nil),
		// Matched by two selectors, exported once.
		exportObj("v1", "ConfigMap", "pacto", "renamed-config", byPactoPartOf, nil),
		exportObj("v1", "ConfigMap", "pacto", "unlabelled", nil, nil),
		exportObj("v1", "Pod", "pacto", "pacto-operator-abc", byOperator, nil),
		exportObj("v1", "Secret", "pacto", "sa-token", byOperator, map[string]any{"type": "kubernetes.io/service-account-token"}),
		owned,
	}
}

// fakeCluster is a dynamic client over objs; its SelfSubjectReview names user.
func fakeCluster(user string, objs ...runtime.Object) *dynamicfake.FakeDynamicClient {
	c := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), exportListKinds, objs...)
	c.PrependReactor("create", "selfsubjectreviews", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, &unstructured.Unstructured{Object: map[string]any{"status": map[string]any{"userInfo": map[string]any{"username": user}}}}, nil
	})
	return c
}

// exportService is a Service whose current context "hub" and member
// contexts reach the clusters of dyn by host; a context absent from dyn
// does not exist.
func exportService(dyn map[string]dynamic.Interface, disc map[string]stubDiscovery) *Service {
	clients := map[string]*fakeFleetK8sClient{}
	hosts := map[string]string{}
	for name := range dyn {
		clients[name] = clusterFake(name)
		hosts[name] = "https://" + name
	}
	svc := contextService("hub", clients, hosts)
	svc.sys.exportClients = func(cfg *rest.Config) (dynamic.Interface, preferredResources, error) {
		name := strings.TrimPrefix(cfg.Host, "https://")
		d, ok := disc[name]
		if !ok {
			d = stubDiscovery{lists: exportKinds}
		}
		if name == "broken" {
			return nil, nil, errors.New("no client")
		}
		return dyn[name], d, nil
	}
	return svc
}

func TestExportHelmReadsWhatPactoOwns(t *testing.T) {
	t.Parallel()
	svc := exportService(map[string]dynamic.Interface{
		"hub":  fakeCluster("alice@acme.io", hubObjects()...),
		"edge": fakeCluster("", exportObj("v1", "ConfigMap", "pacto", "edge-config", partOf, nil)),
	}, nil)
	res, err := svc.ExportHelm(context.Background(), ExportHelmOptions{Contexts: []string{"edge"}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Actor != "alice@acme.io" || res.Completeness != "complete" || res.AsOf.IsZero() || strings.Join(res.Clusters, ",") != "hub,edge" {
		t.Fatalf("result %+v", res)
	}
	want := []string{"charts/hub/templates/deployment-apps-pacto-pacto-operator.yaml", "charts/hub/templates/secret-pacto-pacto-installkey.yaml",
		"charts/hub/templates/configmap-payments-stage-state.yaml", "charts/edge/templates/configmap-pacto-edge-config.yaml",
		"charts/hub/templates/configmap-pacto-renamed-config.yaml"}
	for _, p := range want {
		if _, ok := res.Files[p]; !ok {
			t.Errorf("no %s in %v", p, slices.Sorted(maps.Keys(res.Files)))
		}
	}
	if res.Objects != 5 || res.Secrets != 1 {
		t.Errorf("objects %d secrets %d: %v", res.Objects, res.Secrets, slices.Sorted(maps.Keys(res.Files)))
	}
	for p, b := range res.Files {
		if strings.Contains(string(b), "c2VjcmV0LWtleQ") || strings.Contains(string(b), "uid-") || strings.Contains(string(b), "ready:") {
			t.Errorf("%s holds a secret value or a cluster-assigned field:\n%s", p, b)
		}
	}
}

func TestExportHelmRefusesAnUnreachableCluster(t *testing.T) {
	t.Parallel()
	svc := exportService(map[string]dynamic.Interface{"hub": fakeCluster("bob", hubObjects()...)}, nil)
	_, err := svc.ExportHelm(context.Background(), ExportHelmOptions{Contexts: []string{"gone"}})
	r, ok := refusal.As(err)
	if !ok || r.Code != refusal.ExportClusterUnreachable || !strings.Contains(r.Message, "gone") {
		t.Fatalf("err = %v", err)
	}
	res, err := svc.ExportHelm(context.Background(), ExportHelmOptions{Contexts: []string{"gone"}, AllowPartial: true})
	if err != nil || res.Completeness != "partial" || !strings.Contains(string(res.Files["templates/NOTES.txt"]), "gone") {
		t.Fatalf("partial export %+v: %v", res, err)
	}
}

func TestExportHelmNeedsAPersonWhoMayReadEverything(t *testing.T) {
	t.Parallel()
	hub := fakeCluster("ci", hubObjects()...)
	hub.PrependReactor("list", "secrets", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewForbidden(schema.GroupResource{Resource: "secrets"}, "", errors.New("no"))
	})
	_, err := exportService(map[string]dynamic.Interface{"hub": hub}, nil).ExportHelm(context.Background(), ExportHelmOptions{AllowPartial: true})
	r, ok := refusal.As(err)
	if !ok || r.Code != refusal.ExportNeedsPerson || !strings.Contains(r.Message, "hub: secrets") {
		t.Fatalf("err = %v", err)
	}
}

// forbidClusterWide makes c refuse every list that is not in a namespace,
// as for a person bound to namespaced Roles, and answer its
// SelfSubjectAccessReviews yes in allowed alone.
func forbidClusterWide(c *dynamicfake.FakeDynamicClient, allowed string) {
	c.PrependReactor("list", "*", func(a k8stesting.Action) (bool, runtime.Object, error) {
		if a.GetNamespace() != "" {
			return false, nil, nil
		}
		return true, nil, apierrors.NewForbidden(a.GetResource().GroupResource(), "", errors.New("namespaced Roles only"))
	})
	c.PrependReactor("create", "selfsubjectaccessreviews", func(a k8stesting.Action) (bool, runtime.Object, error) {
		ns, _, _ := unstructured.NestedString(a.(k8stesting.CreateAction).GetObject().(*unstructured.Unstructured).Object, "spec", "resourceAttributes", "namespace")
		return true, &unstructured.Unstructured{Object: map[string]any{"status": map[string]any{"allowed": ns == allowed}}}, nil
	})
}

// TestExportHelmNamespaceScopedPersonIsNotRefused: a person whose Roles
// cover the namespace Pacto lives in exports what Pacto owns there; the
// cluster-scoped kinds of Pacto's they may not list refuse the export (the
// chart could not reinstall them) unless --allow-partial, which names them,
// and a kind Pacto never writes is no gap.
func TestExportHelmNamespaceScopedPersonIsNotRefused(t *testing.T) {
	t.Parallel()
	hub := fakeCluster("dev@acme.io", hubObjects()...)
	forbidClusterWide(hub, "pacto")
	_, err := exportService(map[string]dynamic.Interface{"hub": hub}, nil).ExportHelm(context.Background(), ExportHelmOptions{Namespaces: []string{"pacto"}})
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ExportNeedsPerson || r.Path != "--allow-partial" ||
		!strings.Contains(r.Message, "hub: customresourcedefinitions.apiextensions.k8s.io") || strings.Contains(r.Message, "widgets") {
		t.Fatalf("err = %v", err)
	}
	res, err := exportService(map[string]dynamic.Interface{"hub": hub}, nil).ExportHelm(context.Background(), ExportHelmOptions{Namespaces: []string{"pacto"}, AllowPartial: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := res.Files["charts/hub/templates/secret-pacto-pacto-installkey.yaml"]; !ok || res.Completeness != "partial" {
		t.Fatalf("completeness %s files %v", res.Completeness, slices.Sorted(maps.Keys(res.Files)))
	}
	notes := string(res.Files["templates/NOTES.txt"])
	if !strings.Contains(notes, "hub: customresourcedefinitions.apiextensions.k8s.io") || strings.Contains(notes, "widgets") {
		t.Errorf("notes:\n%s", notes)
	}
}

// TestExportHelmNamespaceScopedPersonOutsideTheirRoles: the same person
// exporting a namespace their Roles do not cover, or naming none, is refused.
func TestExportHelmNamespaceScopedPersonOutsideTheirRoles(t *testing.T) {
	t.Parallel()
	hub := fakeCluster("dev@acme.io", hubObjects()...)
	forbidClusterWide(hub, "pacto")
	_, err := exportService(map[string]dynamic.Interface{"hub": hub}, nil).ExportHelm(context.Background(), ExportHelmOptions{Namespaces: []string{"pacto", "payments"}})
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ExportNeedsPerson || !strings.Contains(r.Message, "configmaps in payments") || strings.Contains(r.Message, "in pacto") {
		t.Fatalf("err = %v", err)
	}
	// No namespace known: never read as nothing there.
	_, err = exportService(map[string]dynamic.Interface{"hub": hub}, nil).ExportHelm(context.Background(), ExportHelmOptions{})
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ExportNeedsPerson || !strings.Contains(r.Message, "--pacto-namespace") {
		t.Fatalf("err = %v", err)
	}
}

// TestExportHelmReadsTheExternalSecretOwningASecret: a Secret of Pacto's an
// ExternalSecret owns is exported as that ExternalSecret, once.
// TestExportHelmCarriesTheCRDOfEveryCustomResource: a custom resource of
// Pacto's whose CRD another component installed (an EnvironmentConfig of
// Crossplane's) carries that CRD in the chart, so the chart installs on a
// cluster that never served the kind; a built-in kind has no CRD to carry.
func TestExportHelmCarriesTheCRDOfEveryCustomResource(t *testing.T) {
	t.Parallel()
	crd := exportObj("apiextensions.k8s.io/v1", "CustomResourceDefinition", "", "widgets.acme.io", nil,
		map[string]any{"spec": map[string]any{"group": "acme.io", "names": map[string]any{"kind": "Widget", "plural": "widgets"}}})
	objs := append(hubObjects(), crd, exportObj("acme.io/v1", "Widget", "pacto", "baseline", byOperator, nil))
	res, err := exportService(map[string]dynamic.Interface{"hub": fakeCluster("a", objs...)}, nil).ExportHelm(context.Background(), ExportHelmOptions{})
	if err != nil {
		t.Fatal(err)
	}
	b := string(res.Files["charts/hub/crds/customresourcedefinition-apiextensions-k8s-io-widgets-acme-io.yaml"])
	if !strings.Contains(b, "plural: widgets") {
		t.Fatalf("no CRD for Widget in %v", slices.Sorted(maps.Keys(res.Files)))
	}
	if _, ok := res.Files["charts/hub/templates/widget-acme-io-pacto-baseline.yaml"]; !ok {
		t.Errorf("no Widget in %v", slices.Sorted(maps.Keys(res.Files)))
	}
}

// TestExportHelmCarriesTheCrossplaneItsChartInstalls: the Crossplane the
// pacto-operator chart installs (platform.crossplane.install, labelled as
// Crossplane's own chart labels it) is Pacto's, so it moves with the chart; a
// Crossplane another Helm release installed stays out.
func TestExportHelmCarriesTheCrossplaneItsChartInstalls(t *testing.T) {
	t.Parallel()
	xp := map[string]any{"app.kubernetes.io/managed-by": "Helm", "app.kubernetes.io/part-of": "crossplane", "app.kubernetes.io/name": "crossplane"}
	release := func(o *unstructured.Unstructured, ns, name string) *unstructured.Unstructured {
		o.SetAnnotations(map[string]string{"meta.helm.sh/release-name": name, "meta.helm.sh/release-namespace": ns})
		return o
	}
	objs := []runtime.Object{
		release(exportObj("apps/v1", "Deployment", "pacto", "pacto-operator", byChart, nil), "pacto", "pacto-operator"),
		release(exportObj("apps/v1", "Deployment", "pacto", "crossplane", xp, nil), "pacto", "pacto-operator"),
		release(exportObj("apps/v1", "Deployment", "crossplane-system", "crossplane", xp, nil), "crossplane-system", "crossplane"),
		exportObj("v1", "ConfigMap", "pacto", "unreleased", xp, nil),
	}
	res, err := exportService(map[string]dynamic.Interface{"hub": fakeCluster("a", objs...)}, nil).ExportHelm(context.Background(), ExportHelmOptions{})
	if err != nil {
		t.Fatal(err)
	}
	got := slices.Sorted(maps.Keys(res.Files))
	if _, ok := res.Files["charts/hub/templates/deployment-apps-pacto-crossplane.yaml"]; !ok || res.Objects != 2 {
		t.Errorf("objects %d: %v", res.Objects, got)
	}
}

// TestPactoReleasesUnlisted: Deployments that cannot be listed name no
// release, so no Crossplane is taken for Pacto's.
func TestPactoReleasesUnlisted(t *testing.T) {
	t.Parallel()
	c := fakeCluster("a")
	c.PrependReactor("list", "deployments", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, errors.New("boom") })
	if got := pactoReleases(context.Background(), c); len(got) != 0 {
		t.Errorf("releases %v", got)
	}
}

// TestExportHelmCarriesWhatAWorkloadMounts: a Secret or ConfigMap a person
// created that a workload of Pacto's mounts or reads (the Evidence Server's
// trust Secret) carries in the chart, its values supplied at install; a
// missing optional one and the ones already read are no gap.
func TestExportHelmCarriesWhatAWorkloadMounts(t *testing.T) {
	t.Parallel()
	pod := map[string]any{
		"volumes": []any{
			map[string]any{"name": "trust", "secret": map[string]any{"secretName": "evidence-trust"}},
			map[string]any{"name": "cfg", "configMap": map[string]any{"name": "evidence-config"}},
			map[string]any{"name": "both", "projected": map[string]any{"sources": []any{
				map[string]any{"secret": map[string]any{"name": "pacto-installkey"}}, map[string]any{"serviceAccountToken": map[string]any{}}}}},
			map[string]any{"name": "tmp", "emptyDir": map[string]any{}},
		},
		"initContainers": []any{map[string]any{"name": "init", "envFrom": []any{map[string]any{"configMapRef": map[string]any{"name": "absent"}}}}},
		"containers": []any{map[string]any{"name": "evidence",
			"envFrom": []any{map[string]any{"secretRef": map[string]any{"name": "evidence-env"}}},
			"env": []any{map[string]any{"name": "A", "valueFrom": map[string]any{"secretKeyRef": map[string]any{"name": "evidence-env", "key": "a"}}},
				map[string]any{"name": "B", "value": "b"}}}},
	}
	objs := append(hubObjects(),
		exportObj("apps/v1", "Deployment", "pacto", "pacto-evidence", byOperator, map[string]any{"spec": map[string]any{"template": map[string]any{"spec": pod}}}),
		exportObj("v1", "Secret", "pacto", "evidence-trust", nil, map[string]any{"data": map[string]any{"runtime.pub": "cHVi"}}),
		exportObj("v1", "Secret", "pacto", "evidence-env", nil, map[string]any{"data": map[string]any{"a": "YQ=="}}),
		exportObj("v1", "ConfigMap", "pacto", "evidence-config", nil, map[string]any{"data": map[string]any{"k": "v"}}))
	res, err := exportService(map[string]dynamic.Interface{"hub": fakeCluster("a", objs...)}, nil).ExportHelm(context.Background(), ExportHelmOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"secret-pacto-evidence-trust.yaml", "secret-pacto-evidence-env.yaml", "configmap-pacto-evidence-config.yaml", "secret-pacto-pacto-installkey.yaml"} {
		if _, ok := res.Files["charts/hub/templates/"+f]; !ok {
			t.Errorf("no %s in %v", f, slices.Sorted(maps.Keys(res.Files)))
		}
	}
	if res.Objects != 8 || res.Secrets != 3 {
		t.Errorf("objects %d secrets %d", res.Objects, res.Secrets)
	}
}

// TestExportHelmMountReadFailures: a mounted Secret the caller may not read
// refuses the export like any object of Pacto's it may not read; any other
// failure leaves the cluster unread.
func TestExportHelmMountReadFailures(t *testing.T) {
	t.Parallel()
	pod := map[string]any{"volumes": []any{map[string]any{"secret": map[string]any{"secretName": "evidence-trust"}}}}
	for name, tc := range map[string]struct {
		err  error
		want string
	}{
		"forbidden": {apierrors.NewForbidden(schema.GroupResource{Resource: "secrets"}, "evidence-trust", errors.New("no")), "secrets pacto/evidence-trust"},
		"broken":    {errors.New("boom"), "reading Secret pacto/evidence-trust, which pacto-evidence mounts: boom"},
	} {
		c := fakeCluster("a", exportObj("apps/v1", "Deployment", "pacto", "pacto-evidence", byOperator, map[string]any{"spec": map[string]any{"template": map[string]any{"spec": pod}}}))
		c.PrependReactor("get", "secrets", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, tc.err })
		res, err := exportService(map[string]dynamic.Interface{"hub": c}, nil).ExportHelm(context.Background(), ExportHelmOptions{AllowPartial: true})
		got := fmt.Sprint(err)
		if res != nil && len(res.Missing) > 0 {
			got = res.Missing[0].Reason
		}
		if !strings.Contains(got, tc.want) {
			t.Errorf("%s: %s", name, got)
		}
	}
}

// TestExportHelmCRDReadFailures: a CRD the caller may not read is left out,
// any other failure stops the cluster's read.
func TestExportHelmCRDReadFailures(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		err  error
		want string
	}{
		"forbidden": {apierrors.NewForbidden(schema.GroupResource{Resource: "customresourcedefinitions"}, "widgets.acme.io", errors.New("no")), "customresourcedefinitions.apiextensions.k8s.io widgets.acme.io"},
		"broken":    {errors.New("boom"), "reading CRD widgets.acme.io: boom"},
	} {
		c := fakeCluster("a", exportObj("acme.io/v1", "Widget", "pacto", "baseline", byOperator, nil))
		c.PrependReactor("get", "customresourcedefinitions", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, tc.err })
		res, err := exportService(map[string]dynamic.Interface{"hub": c}, nil).ExportHelm(context.Background(), ExportHelmOptions{AllowPartial: true})
		if err != nil || len(res.Missing) != 1 || !strings.Contains(res.Missing[0].Name+" "+res.Missing[0].Reason, tc.want) {
			t.Errorf("%s: %+v %v", name, res, err)
		}
	}
}

func TestExportHelmReadsTheExternalSecretOwningASecret(t *testing.T) {
	t.Parallel()
	es := exportObj("external-secrets.io/v1", "ExternalSecret", "pacto", "db", nil, map[string]any{"spec": map[string]any{"secretStoreRef": map[string]any{"name": "openbao"}}})
	owner := []metav1.OwnerReference{{APIVersion: "external-secrets.io/v1", Kind: "ExternalSecret", Name: "db", UID: "u", Controller: new(true)}}
	secret := func(name string) *unstructured.Unstructured {
		s := exportObj("v1", "Secret", "pacto", name, byOperator, map[string]any{"data": map[string]any{"password": "c2VjcmV0LWtleQ=="}})
		s.SetOwnerReferences(owner)
		return s
	}
	other := exportObj("v1", "Secret", "pacto", "foreign", byOperator, nil)
	other.SetOwnerReferences([]metav1.OwnerReference{{APIVersion: "acme.io/v1", Kind: "ExternalSecret", Name: "p", UID: "u", Controller: new(true)}})
	res, err := exportService(map[string]dynamic.Interface{"hub": fakeCluster("a", es, secret("db"), secret("db-copy"), other)}, nil).ExportHelm(context.Background(), ExportHelmOptions{})
	if err != nil || res.Objects != 1 || res.Secrets != 0 {
		t.Fatalf("%v: %+v %v", err, res, slices.Sorted(maps.Keys(res.Files)))
	}
	b := string(res.Files["charts/hub/templates/externalsecret-external-secrets-io-pacto-db.yaml"])
	if !strings.Contains(b, "openbao") || strings.Contains(b, "c2VjcmV0") {
		t.Fatalf("the ExternalSecret:\n%s", b)
	}
	gone := secret("lost")
	gone.SetOwnerReferences([]metav1.OwnerReference{{APIVersion: "external-secrets.io/v1", Kind: "ExternalSecret", Name: "lost", UID: "u", Controller: new(true)}})
	res, err = exportService(map[string]dynamic.Interface{"hub": fakeCluster("a", gone)}, nil).ExportHelm(context.Background(), ExportHelmOptions{AllowPartial: true})
	if err != nil || len(res.Missing) != 1 || !strings.Contains(res.Missing[0].Reason, "reading ExternalSecret pacto/lost") {
		t.Fatalf("%+v: %v", res, err)
	}
}

// TestExportHelmReadsApprovedMembers: an approved member is read through the
// kubeconfig context that reaches it; one no context reaches, and a member
// list read partly, are unreachable.
func TestExportHelmReadsApprovedMembers(t *testing.T) {
	t.Parallel()
	svc := exportService(map[string]dynamic.Interface{"hub": fakeCluster("a", hubObjects()...),
		"eu": fakeCluster("a", exportObj("v1", "ConfigMap", "pacto", "eu-config", partOf, nil))}, nil)
	svc.sys.kubeContexts = func() []string { return []string{"eu", "hub", "stale"} }
	list := delivery.ClusterJoinList{Completeness: fleet.CompletenessComplete, Clusters: []delivery.ClusterJoinState{
		{UID: "eu", Name: "eu", State: delivery.JoinApproved}, {UID: "pending", State: delivery.JoinPending}, {UID: "hub", State: delivery.JoinApproved}}}
	members := func(context.Context) delivery.ClusterJoinList { return list }
	res, err := svc.ExportHelm(context.Background(), ExportHelmOptions{Members: members})
	if err != nil || strings.Join(res.Clusters, ",") != "hub,eu" {
		t.Fatalf("%+v: %v", res, err)
	}
	if _, ok := res.Files["charts/eu/templates/configmap-pacto-eu-config.yaml"]; !ok {
		t.Errorf("no member object in %v", slices.Sorted(maps.Keys(res.Files)))
	}
	if res, err := svc.ExportHelm(context.Background(), ExportHelmOptions{Members: members, Cluster: "eu"}); err != nil || strings.Join(res.Clusters, ",") != "eu" {
		t.Fatalf("--cluster eu: %+v: %v", res, err)
	}
	list.Clusters = append(list.Clusters, delivery.ClusterJoinState{UID: "us-uid", Name: "us", State: delivery.JoinApproved})
	_, err = svc.ExportHelm(context.Background(), ExportHelmOptions{Members: members})
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ExportClusterUnreachable || !strings.Contains(r.Message, "us: no kubeconfig context reaches approved member us-uid") {
		t.Fatalf("err = %v", err)
	}
	_, err = svc.ExportHelm(context.Background(), ExportHelmOptions{Members: members, Cluster: "us"})
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ExportClusterUnreachable {
		t.Fatalf("--cluster us: %v", err)
	}
	list = delivery.ClusterJoinList{Completeness: fleet.CompletenessPartial, Limitations: []fleet.Limitation{{Message: "registry down"}}}
	res, err = svc.ExportHelm(context.Background(), ExportHelmOptions{Members: members, AllowPartial: true})
	if err != nil || res.Completeness != "partial" || res.Actor != "a" || !strings.Contains(string(res.Files["templates/NOTES.txt"]), "registry down") {
		t.Fatalf("%+v: %v", res, err)
	}
}

func TestKubeContextsDefault(t *testing.T) {
	t.Parallel()
	if (&Service{}).kubeContextsFn() == nil {
		t.Fatal("no default")
	}
}

func TestExportHelmClusterSelectsOne(t *testing.T) {
	t.Parallel()
	svc := exportService(map[string]dynamic.Interface{"hub": fakeCluster("a", hubObjects()...), "edge": fakeCluster("a")}, nil)
	res, err := svc.ExportHelm(context.Background(), ExportHelmOptions{Contexts: []string{"edge"}, Cluster: "edge", Name: "mine", Version: "3.0.0"})
	if err != nil || strings.Join(res.Clusters, ",") != "edge" || res.Name != "mine" || res.Version != "3.0.0" || res.Actor != "a" {
		t.Fatalf("%+v: %v", res, err)
	}
	_, err = svc.ExportHelm(context.Background(), ExportHelmOptions{Cluster: "nope"})
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ArgumentInvalid || r.Path != "--cluster" {
		t.Fatalf("err = %v", err)
	}
}

// TestExportHelmLeavesOutWhatItCannotRead: a cluster whose discovery, list
// or client fails, one reported from another server and one with no config
// are each missing, never an empty subchart.
func TestExportHelmLeavesOutWhatItCannotRead(t *testing.T) {
	t.Parallel()
	failing := fakeCluster("a")
	failing.PrependReactor("list", "configmaps", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("etcd down")
	})
	svc := exportService(map[string]dynamic.Interface{"hub": fakeCluster("a"), "nodisc": fakeCluster("a"), "failing": failing, "broken": nil, "clone": fakeCluster("a")},
		map[string]stubDiscovery{"nodisc": {err: errors.New("aggregated API down")}})
	svc.sys.newK8s = func(read string) (k8sclient.K8sClient, error) {
		switch read {
		case "":
			return clusterFake("hub"), nil
		case "clone": // the hub's id from another server
			c := clusterFake("hub")
			c.identity.Name = "clone"
			return c, nil
		}
		return clusterFake(read), nil
	}
	res, err := svc.ExportHelm(context.Background(), ExportHelmOptions{Contexts: []string{"nodisc", "failing", "broken", "clone", "noconfig"}, AllowPartial: true})
	if err != nil {
		t.Fatal(err)
	}
	reasons := map[string]string{}
	for _, m := range res.Missing {
		reasons[m.Name] = m.Reason
	}
	for name, want := range map[string]string{"nodisc": "aggregated API down", "failing": "listing configmaps: etcd down", "broken": "no client",
		"clone": "from another server", "noconfig": "has no config"} {
		if !strings.Contains(reasons[name], want) {
			t.Errorf("%s: reason %q, want %q (%+v)", name, reasons[name], want, res.Missing)
		}
	}
}

func TestExportHelmReadsEveryPage(t *testing.T) {
	t.Parallel()
	hub := fakeCluster("a")
	calls := 0
	hub.PrependReactor("list", "configmaps", func(a k8stesting.Action) (bool, runtime.Object, error) {
		calls++
		l := &unstructured.UnstructuredList{Object: map[string]any{"apiVersion": "v1", "kind": "ConfigMapList"}}
		if calls == 1 {
			l.SetContinue("next")
		}
		l.Items = []unstructured.Unstructured{*exportObj("v1", "ConfigMap", "pacto", "page-"+string(rune('0'+calls)), byOperator, nil)}
		return true, l, nil
	})
	res, err := exportService(map[string]dynamic.Interface{"hub": hub}, nil).ExportHelm(context.Background(), ExportHelmOptions{})
	// The fake filters each answer by its selector: only the first
	// selector's two pages match byOperator.
	if err != nil || calls != 6 || res.Objects != 2 {
		t.Fatalf("calls %d objects %d: %v", calls, res.Objects, err)
	}
}

func TestExportClientsFromConfig(t *testing.T) {
	t.Parallel()
	if _, _, err := (&Service{}).exportClientsFn()(&rest.Config{Host: "https://127.0.0.1:1"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := exportClients(&rest.Config{Host: "https://127.0.0.1:1", ExecProvider: &clientcmdapi.ExecConfig{}, AuthProvider: &clientcmdapi.AuthProviderConfig{}}); err == nil {
		t.Fatal("a broken TLS config built clients")
	}
}

// exportedChart is a small rendered export to push.
func exportedChart(t *testing.T) *ExportHelmResult {
	t.Helper()
	svc := exportService(map[string]dynamic.Interface{"hub": fakeCluster("alice", hubObjects()...)}, nil)
	res, err := svc.ExportHelm(context.Background(), ExportHelmOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// TestPushExportSignsAndRecords: the pushed chart verifies with the key and
// carries one audit record naming the action, the actor and the object; a
// second push signs nothing more.
func TestPushExportSignsAndRecords(t *testing.T) {
	t.Parallel()
	e := newPushEnv(t, plainRegistry())
	ctx := context.Background()
	res := exportedChart(t)
	kp, err := signing.FromPrivateKey(e.priv)
	if err != nil {
		t.Fatal(err)
	}
	signer, verify := KeyedExportSigning(kp)
	opts := ExportPushOptions{Ref: "oci://" + e.host + "/acme/charts", Signer: signer, Verify: verify}
	out, err := e.svc.PushExport(ctx, res, opts)
	if err != nil || out.Ref != e.host+"/acme/charts/pacto-installation:"+res.Version {
		t.Fatalf("%+v: %v", out, err)
	}
	if err := e.verify(t, "acme/charts/pacto-installation", out.Digest); err != nil {
		t.Fatalf("the chart does not verify: %v", err)
	}
	body, ann, err := e.reg.Layer(ctx, e.host+"/acme/charts/pacto-installation", out.Record)
	var rec exportRecord
	if err != nil || json.Unmarshal(body, &rec) != nil || ann[ociindex.AnnAction] != "exported" || ann[ociindex.AnnActor] != "alice" || ann[ociindex.AnnObject] != "installation chart" ||
		rec.Actor != "alice" || rec.Version != res.Version {
		t.Fatalf("record %s %v: %v", body, ann, err)
	}
	again, err := e.svc.PushExport(ctx, res, opts)
	if err != nil || again.Record != out.Record || strings.Join(again.Actors, ",") != "alice" {
		t.Fatalf("%+v: %v", again, err)
	}
}

// TestPushExportNamesEveryExporter: another person pushing the same chart
// is added to its one record's actors, once; who exported it unread is never
// recorded as a first export.
func TestPushExportNamesEveryExporter(t *testing.T) {
	t.Parallel()
	e := newPushEnv(t, plainRegistry())
	ctx := context.Background()
	res := exportedChart(t)
	opts := ExportPushOptions{Ref: "oci://" + e.host + "/acme/charts", Signer: edSigner(e.priv), Verify: keyPolicy(e.pub)}
	out, err := e.svc.PushExport(ctx, res, opts)
	if err != nil {
		t.Fatal(err)
	}
	// Another person pushing the same chart is added to the record's actors,
	// once; the chart still has one record.
	bob := *res
	bob.Actor = "bob"
	for range 2 {
		b, err := e.svc.PushExport(ctx, &bob, opts)
		if err != nil || b.Record != out.Record || strings.Join(b.Actors, ",") != "alice,bob" {
			t.Fatalf("bob: %+v: %v", b, err)
		}
	}
	repo := e.host + "/acme/charts/pacto-installation"
	sigs, _ := e.reg.Referrers(ctx, repo, out.Digest, delivery.BundleMediaType)
	recs, _ := e.reg.Referrers(ctx, repo, out.Digest, ExportRecordType)
	added, _ := e.reg.Referrers(ctx, repo, out.Record, ExportRecordType)
	if len(sigs) != 1 || len(recs) != 1 || len(added) != 1 {
		t.Errorf("%d signatures, %d records and %d added exporters, want 1 each", len(sigs), len(recs), len(added))
	}
	e.svc.sys.publishRegistry = func() publish.Registry { return failingReads{Registry: e.reg, referrers: out.Digest} }
	if _, err := e.svc.PushExport(ctx, &bob, opts); err == nil || !strings.Contains(err.Error(), "reading its export records failed") {
		t.Errorf("chart referrers: %v", err)
	}
	for name, reg := range map[string]publish.Registry{"referrers": failingReads{Registry: e.reg, referrers: out.Record}, "layer": failingReads{Registry: e.reg, layer: out.Record}} {
		e.svc.sys.publishRegistry = func() publish.Registry { return reg }
		if _, err := e.svc.PushExport(ctx, &bob, opts); err == nil || !strings.Contains(err.Error(), "reading who exported it failed") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// failingReads fails the export record Referrers of the referrers subject
// and the Layer of the layer manifest.
type failingReads struct {
	publish.Registry
	referrers, layer string
}

func (r failingReads) Referrers(ctx context.Context, repo, digest, artifactType string) ([]string, error) {
	if digest == r.referrers && artifactType == ExportRecordType {
		return nil, errors.New("registry down")
	}
	return r.Registry.Referrers(ctx, repo, digest, artifactType)
}

func (r failingReads) Layer(ctx context.Context, repo, digest string) ([]byte, map[string]string, error) {
	if digest == r.layer {
		return nil, nil, errors.New("registry down")
	}
	return r.Registry.Layer(ctx, repo, digest)
}

// nthWriteFails fails the n-th write.
type nthWriteFails struct {
	publish.Registry
	n, seen *int
}

func (r nthWriteFails) Write(ctx context.Context, repo string, a publish.Artifact) (string, error) {
	*r.seen++
	if *r.seen == *r.n {
		return "", errors.New("write refused")
	}
	return r.Registry.Write(ctx, repo, a)
}

func TestPushExportFailures(t *testing.T) {
	t.Parallel()
	res := exportedChart(t)
	e := newPushEnv(t, plainRegistry())
	ctx := context.Background()
	opts := ExportPushOptions{Ref: "oci://" + e.host + "/acme/charts", Signer: edSigner(e.priv), Verify: keyPolicy(e.pub)}
	for _, ref := range []string{"ghcr.io/acme", "oci://", "oci://ghcr.io/acme:1.0.0"} {
		o := opts
		o.Ref = ref
		if _, err := e.svc.PushExport(ctx, res, o); err == nil || !strings.Contains(err.Error(), "is no oci://") {
			t.Errorf("%s: %v", ref, err)
		}
	}
	for n, want := range map[int]string{1: "pushing the chart", 2: "signing it failed", 3: "recording the export failed"} {
		seen := 0
		e.svc.sys.publishRegistry = func() publish.Registry { return nthWriteFails{e.reg, &n, &seen} }
		o := opts
		o.Ref = "oci://" + e.host + "/fail" + string(rune('0'+n))
		if _, err := e.svc.PushExport(ctx, res, o); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("write %d: %v, want %q", n, err, want)
		}
	}
}

// TestFindDetection: the one operator detection a hub holds is found
// cluster-wide or, for a caller who may not list it there, in the
// namespaces named; none is no hub; several, or a failed read, refuse.
func TestFindDetection(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	detection := map[string]any{"app.kubernetes.io/part-of": "pacto", "app.kubernetes.io/component": "detection"}
	one := exportObj("v1", "ConfigMap", "pacto", "pacto-operator-detected", detection, nil)
	if ref, err := FindDetection(ctx, fakeCluster("a", exportObj("v1", "ConfigMap", "pacto", "other", partOf, nil)), nil); err != nil || ref != "" {
		t.Fatalf("none: %q %v", ref, err)
	}
	if ref, err := FindDetection(ctx, fakeCluster("a", one), nil); err != nil || ref != "k8s:pacto/pacto-operator-detected" {
		t.Fatalf("one: %q %v", ref, err)
	}
	two := fakeCluster("a", one, exportObj("v1", "ConfigMap", "pacto-b", "b-detected", detection, nil))
	if _, err := FindDetection(ctx, two, nil); err == nil || !strings.Contains(err.Error(), "holds 2 operator detections (k8s:pacto-b/b-detected, k8s:pacto/pacto-operator-detected): name one with --detected") {
		t.Fatalf("two: %v", err)
	}
	scoped := fakeCluster("a", one)
	forbidClusterWide(scoped, "")
	scoped.PrependReactor("list", "configmaps", func(a k8stesting.Action) (bool, runtime.Object, error) {
		if a.GetNamespace() == "locked" {
			return true, nil, apierrors.NewForbidden(schema.GroupResource{Resource: "configmaps"}, "", errors.New("no"))
		}
		if a.GetNamespace() == "broken" {
			return true, nil, errors.New("etcd down")
		}
		return false, nil, nil
	})
	if ref, err := FindDetection(ctx, scoped, []string{"locked", "pacto"}); err != nil || ref != "k8s:pacto/pacto-operator-detected" {
		t.Fatalf("namespaced: %q %v", ref, err)
	}
	if _, err := FindDetection(ctx, scoped, []string{"broken"}); err == nil || !strings.Contains(err.Error(), "in broken: etcd down") {
		t.Fatalf("namespaced failure: %v", err)
	}
	down := fakeCluster("a")
	down.PrependReactor("list", "configmaps", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, errors.New("etcd down") })
	if _, err := FindDetection(ctx, down, nil); err == nil || !strings.Contains(err.Error(), "listing the operator's detections: etcd down") {
		t.Fatalf("failure: %v", err)
	}
}

// TestExportHelmNamespacedReadFailures: a namespace read that fails, or an
// ExternalSecret it cannot read, leaves the cluster out, never empty.
func TestExportHelmNamespacedReadFailures(t *testing.T) {
	t.Parallel()
	failing := fakeCluster("dev")
	forbidClusterWide(failing, "pacto")
	failing.PrependReactor("list", "configmaps", func(a k8stesting.Action) (bool, runtime.Object, error) {
		if a.GetNamespace() == "pacto" {
			return true, nil, errors.New("etcd down")
		}
		return false, nil, nil
	})
	lost := exportObj("v1", "Secret", "pacto", "lost", byOperator, nil)
	lost.SetOwnerReferences([]metav1.OwnerReference{{APIVersion: "external-secrets.io/v1", Kind: "ExternalSecret", Name: "lost", UID: "u", Controller: new(true)}})
	unreadable := fakeCluster("dev", lost)
	forbidClusterWide(unreadable, "pacto")
	for want, hub := range map[string]*dynamicfake.FakeDynamicClient{"listing configmaps in pacto: etcd down": failing, "reading ExternalSecret pacto/lost": unreadable} {
		res, err := exportService(map[string]dynamic.Interface{"hub": hub}, nil).ExportHelm(context.Background(), ExportHelmOptions{Namespaces: []string{"pacto"}, AllowPartial: true})
		if err != nil || len(res.Missing) == 0 || !strings.Contains(res.Missing[0].Reason, want) {
			t.Errorf("%s: %+v: %v", want, res, err)
		}
	}
}

// TestExportHelmFindsAStoreByTheLabellingContract (PX3.5): the starter
// secrets-store composition copies the labelling contract onto the
// SecretStore it composes, so the export finds that store by its
// managed-by label and exports it; a store without the labels is not
// Pacto's and stays out.
func TestExportHelmFindsAStoreByTheLabellingContract(t *testing.T) {
	t.Parallel()
	labels := map[string]any{}
	for k, v := range block.Labels(block.Block{Name: "secrets", Version: "1.0.0"}, "payments", "staging") {
		labels[k] = v
	}
	store := func(name string, l map[string]any) *unstructured.Unstructured {
		return exportObj("external-secrets.io/v1", "SecretStore", "payments", name, l, map[string]any{"spec": map[string]any{"provider": map[string]any{}}})
	}
	disc := map[string]stubDiscovery{"hub": {lists: append(slices.Clone(exportKinds), &metav1.APIResourceList{GroupVersion: "external-secrets.io/v1",
		APIResources: []metav1.APIResource{{Name: "secretstores", Kind: "SecretStore", Namespaced: true, Verbs: []string{"list"}}}})}}
	res, err := exportService(map[string]dynamic.Interface{"hub": fakeCluster("a", store("payments-secrets", labels), store("hand-made", nil))}, disc).
		ExportHelm(context.Background(), ExportHelmOptions{Namespaces: []string{"payments"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := res.Files["charts/hub/templates/secretstore-external-secrets-io-payments-payments-secrets.yaml"]; !ok || res.Objects != 1 {
		t.Fatalf("%d objects: %v", res.Objects, slices.Sorted(maps.Keys(res.Files)))
	}
}
