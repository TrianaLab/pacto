package cli

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/go-containerregistry/pkg/registry"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/rest"

	"github.com/trianalab/pacto/v5/internal/app"
	pactomcp "github.com/trianalab/pacto/v5/internal/mcp"
	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/publish"
	sigtest "github.com/trianalab/pacto/v5/pkg/signing/testutil"
)

// kubeObject is an object of kind in ns, with fields merged into it.
func kubeObject(apiVersion, kind, ns, name string, fields map[string]any) *unstructured.Unstructured {
	o := map[string]any{"apiVersion": apiVersion, "kind": kind, "metadata": map[string]any{"name": name, "namespace": ns}}
	for k, v := range fields {
		if m, ok := v.(map[string]any); ok && k == "metadata" {
			for mk, mv := range m {
				o["metadata"].(map[string]any)[mk] = mv
			}
			continue
		}
		o[k] = v
	}
	return &unstructured.Unstructured{Object: o}
}

// declareCluster is a cluster where invoices (namespace billing) calls
// ledger, which a Pacto describes at 2.3.1, so the cluster read proposes a
// range for it.
func declareCluster() *dynamicfake.FakeDynamicClient {
	gvr := func(g, v, r string) schema.GroupVersionResource {
		return schema.GroupVersionResource{Group: g, Version: v, Resource: r}
	}
	lists := map[schema.GroupVersionResource]string{
		gvr("apps", "v1", "deployments"): "DeploymentList", gvr("apps", "v1", "statefulsets"): "StatefulSetList", gvr("apps", "v1", "daemonsets"): "DaemonSetList",
		gvr("batch", "v1", "cronjobs"): "CronJobList", gvr("", "v1", "services"): "ServiceList", gvr("", "v1", "pods"): "PodList",
		gvr("apps", "v1", "replicasets"): "ReplicaSetList", gvr("batch", "v1", "jobs"): "JobList", gvr("discovery.k8s.io", "v1", "endpointslices"): "EndpointSliceList",
		gvr("pacto.trianalab.io", "v1", "pactos"): "PactoList", gvr("pacto.trianalab.io", "v1", "noderuntimeobservations"): "NodeRuntimeObservationList",
		gvr("", "v1", "configmaps"): "ConfigMapList",
	}
	now := time.Now().UTC().Format(time.RFC3339)
	owner := func(kind, name string) map[string]any {
		return map[string]any{"ownerReferences": []any{map[string]any{"apiVersion": "apps/v1", "kind": kind, "name": name, "uid": "x", "controller": true}}}
	}
	podMeta := owner("ReplicaSet", "invoices-7f")
	podMeta["uid"], podMeta["labels"] = "u-invoices", map[string]any{"app": "invoices"}
	svc := func(name, ip string) *unstructured.Unstructured {
		return kubeObject("v1", "Service", "billing", name, map[string]any{"spec": map[string]any{"clusterIP": ip, "clusterIPs": []any{ip},
			"selector": map[string]any{"app": name}, "ports": []any{map[string]any{"port": int64(80), "targetPort": int64(8080)}}}})
	}
	objs := []runtime.Object{
		kubeObject("apps/v1", "Deployment", "billing", "invoices", map[string]any{"spec": map[string]any{
			"selector": map[string]any{"matchLabels": map[string]any{"app": "invoices"}}, "template": map[string]any{
				"metadata": map[string]any{"labels": map[string]any{"app": "invoices"}},
				"spec": map[string]any{"containers": []any{map[string]any{"name": "invoices", "image": "reg.io/acme/invoices:1.0.0",
					"ports": []any{map[string]any{"containerPort": int64(8080)}}}}}}}}),
		kubeObject("apps/v1", "ReplicaSet", "billing", "invoices-7f", map[string]any{"metadata": owner("Deployment", "invoices")}),
		kubeObject("v1", "Pod", "billing", "invoices-7f-a", map[string]any{"metadata": podMeta}),
		svc("invoices", "10.0.0.30"), svc("ledger", "10.0.0.60"),
		kubeObject("pacto.trianalab.io/v1", "Pacto", "billing", "ledger", map[string]any{
			"metadata": map[string]any{"generation": int64(1)},
			"spec":     map[string]any{"contractRef": map[string]any{"oci": "oci://reg.io/acme/contracts/ledger:2.3.1"}, "target": map[string]any{"serviceName": "ledger"}},
			"status": map[string]any{"observedGeneration": int64(1), "contract": map[string]any{"serviceName": "ledger", "version": "2.3.1",
				"resolvedRef": "oci://reg.io/acme/contracts/ledger@sha256:aa"}}}),
		kubeObject("v1", "Namespace", "", "kube-system", map[string]any{"metadata": map[string]any{"uid": "3f1c-uid"}}),
		kubeObject("pacto.trianalab.io/v1", "NodeRuntimeObservation", "pacto-system", "node-1", map[string]any{"status": map[string]any{
			"nodeName": "node-1", "pods": []any{map[string]any{"uid": "u-invoices", "connections": []any{
				map[string]any{"address": "10.0.0.60", "port": int64(80), "successes": int64(2), "lastSuccessAt": now}}}}}}),
	}
	return dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), lists, objs...)
}

// declareWorld is a registry, a cluster the kubeconfig reaches and no
// ambient token.
type declareWorld struct {
	host string
	dyn  *dynamicfake.FakeDynamicClient
	// kubeconfig counts the kubeconfig clients built.
	kubeconfig *int
}

func newDeclareWorld(t *testing.T) *declareWorld {
	t.Helper()
	for _, env := range []string{"SIGSTORE_ID_TOKEN", "ACTIONS_ID_TOKEN_REQUEST_URL", "ACTIONS_ID_TOKEN_REQUEST_TOKEN"} {
		t.Setenv(env, "")
	}
	srv := testutil.NewServer(t, registry.New(registry.Logger(log.New(io.Discard, "", 0))))
	w := &declareWorld{host: strings.TrimPrefix(srv.URL, "http://"), dyn: declareCluster(), kubeconfig: new(int)}
	t.Setenv("PACTO_INSECURE_REGISTRIES", w.host)
	// The repository read builds its own client from the kubeconfig: none.
	t.Setenv("KUBECONFIG", filepath.Join(t.TempDir(), "none"))
	old := initDynamic
	t.Cleanup(func() { initDynamic = old })
	initDynamic = func() (dynamic.Interface, error) { *w.kubeconfig++; return w.dyn, nil }
	return w
}

// pulled is the record of the invoices bundle tagged tag.
func (w *declareWorld) pulled(t *testing.T, tag string) *contract.InferredRecord {
	t.Helper()
	b, err := publish.NewClient(oci.NewKeychain(oci.EnvCredentialOptions()), w.host).Pull(t.Context(), w.host+"/acme/invoices:"+tag)
	if err != nil {
		t.Fatal(err)
	}
	rec, err := contract.ReadInferredRecord(b.FS)
	if err != nil || rec == nil || rec.Declaration == nil {
		t.Fatalf("%v %v", err, rec)
	}
	return rec
}

func personToken() string {
	return sigtest.TokenWith(map[string]string{"sub": "ana@acme.com", "email": "ana@acme.com", "email_verified": "true", "iss": "https://accounts.google.com"})
}

// claimFleet is a fleet of services and of external systems, each claimed
// as given (nil: unclaimed), narrowed to nothing hidden.
func claimFleet(t *testing.T, services []string, externals map[fleet.ExternalKey]*fleet.ExternalClaim) *pactomcp.FleetMode {
	t.Helper()
	root := t.TempDir()
	for _, s := range services {
		writeCLIBundle(t, filepath.Join(root, s), s, "1.0.0")
	}
	snap, err := app.NewService(nil, nil).Fleet(context.Background(), app.FleetOptions{LocalRoots: []string{root}})
	if err != nil {
		t.Fatal(err)
	}
	snap.Externals = map[fleet.ExternalKey]*fleet.ExternalRecord{}
	for k, c := range externals {
		snap.Externals[k] = &fleet.ExternalRecord{Key: k, Claim: c}
	}
	return &pactomcp.FleetMode{Src: func(context.Context) (*fleet.Query, error) { return fleet.NewQuery(snap), nil }}
}

// callTool calls name on server through an in-memory session and returns
// its last text content decoded as a map, beside the result.
func callTool(t *testing.T, server *mcpsdk.Server, name string, args map[string]any) (map[string]any, *mcpsdk.CallToolResult) {
	t.Helper()
	ct, st := mcpsdk.NewInMemoryTransports()
	if _, err := server.Connect(context.Background(), st, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "c", Version: "1"}, nil).Connect(context.Background(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = session.Close() }()
	res, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	_ = json.Unmarshal([]byte(res.Content[len(res.Content)-1].(*mcpsdk.TextContent).Text), &out)
	return out, res
}

// stdioBlockServer is `pacto mcp` over stdio, built by the command layer:
// its block tools plan and publish.
func stdioBlockServer(t *testing.T) *mcpsdk.Server {
	t.Helper()
	d := defaultDeps()
	d.clusterConfig = func() (*rest.Config, error) { return nil, errors.New("no kubeconfig") }
	svc := app.NewService(nil, nil)
	cmd := newMCPCommand(svc, "v", d)
	cmd.SetContext(context.Background())
	server, err := buildMCPServer(cmd, svc, "v", nil, d)
	if err != nil {
		t.Fatal(err)
	}
	return server
}
