package app

import (
	"context"
	"encoding/json"
	"errors"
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

	"github.com/trianalab/pacto/v4/internal/k8sclient"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/publish"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// exportKinds is what the fake clusters serve: the kinds the export reads,
// a subresource, a kind with no list verb and a kind it skips.
var exportKinds = []*metav1.APIResourceList{
	{GroupVersion: "v1", APIResources: []metav1.APIResource{
		{Name: "secrets", Kind: "Secret", Verbs: []string{"list"}},
		{Name: "configmaps", Kind: "ConfigMap", Verbs: []string{"list"}},
		{Name: "pods", Kind: "Pod", Verbs: []string{"list"}},
		{Name: "bindings", Kind: "Binding", Verbs: []string{"create"}},
	}},
	{GroupVersion: "apps/v1", APIResources: []metav1.APIResource{
		{Name: "deployments", Kind: "Deployment", Verbs: []string{"list"}},
		{Name: "deployments/status", Kind: "Deployment", Verbs: []string{"get"}},
	}},
}

var exportListKinds = map[schema.GroupVersionResource]string{
	{Version: "v1", Resource: "secrets"}:                    "SecretList",
	{Version: "v1", Resource: "configmaps"}:                 "ConfigMapList",
	{Version: "v1", Resource: "pods"}:                       "PodList",
	{Group: "apps", Version: "v1", Resource: "deployments"}: "DeploymentList",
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
	byChart    = map[string]any{"app.kubernetes.io/managed-by": "Helm", "app.kubernetes.io/name": "pacto-operator"}
	partOf     = map[string]any{"app.kubernetes.io/part-of": "pacto"}
	managed    = map[string]any{"delivery.pacto.trianalab.io/managed-by": "pacto"}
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
		"charts/hub/templates/configmap-payments-stage-state.yaml", "charts/edge/templates/configmap-pacto-edge-config.yaml"}
	for _, p := range want {
		if _, ok := res.Files[p]; !ok {
			t.Errorf("no %s in %v", p, slices.Sorted(maps.Keys(res.Files)))
		}
	}
	if res.Objects != 4 || res.Secrets != 1 {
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
	if err != nil || calls != 5 || res.Objects != 2 {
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
	opts := ExportPushOptions{Ref: "oci://" + e.host + "/acme/charts", Signer: edSigner(e.priv), Verify: keyPolicy(e.pub)}
	out, err := e.svc.PushExport(ctx, res, opts)
	if err != nil || out.Ref != e.host+"/acme/charts/pacto-installation:"+res.Version {
		t.Fatalf("%+v: %v", out, err)
	}
	if err := e.verify(t, "acme/charts/pacto-installation", out.Digest); err != nil {
		t.Fatalf("the chart does not verify: %v", err)
	}
	body, ann, err := e.reg.Layer(ctx, e.host+"/acme/charts/pacto-installation", out.Record)
	var rec exportRecord
	if err != nil || json.Unmarshal(body, &rec) != nil || ann[AnnAction] != "exported" || ann[AnnActor] != "alice" || ann[AnnObject] != "installation chart" ||
		rec.Actor != "alice" || rec.Version != res.Version {
		t.Fatalf("record %s %v: %v", body, ann, err)
	}
	if _, err := e.svc.PushExport(ctx, res, opts); err != nil {
		t.Fatal(err)
	}
	sigs, _ := e.reg.Referrers(ctx, e.host+"/acme/charts/pacto-installation", out.Digest, delivery.BundleMediaType)
	if len(sigs) != 1 {
		t.Errorf("%d signatures, want 1", len(sigs))
	}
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
