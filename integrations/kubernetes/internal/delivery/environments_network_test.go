/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	sigtest "github.com/trianalab/pacto/v5/pkg/signing/testutil"
)

// TestDefaultDenyCreatesTheServiceNetwork: where the platform map's
// environment denies by default, the promoter creates the service's
// NetworkPolicies beside its suspended Flux objects (block.Network, the
// renderer the service plan uses), each annotated with the node or edge it
// comes from, and its HelmRelease labels every pod through Pacto's one
// postRenderer, which leaves the Stage mediated. An environment that does
// not deny gets neither.
func TestDefaultDenyCreatesTheServiceNetwork(t *testing.T) {
	ss := sigtest.New(t)
	pe := idpEnv(t, contract.ArtifactChart, interceptor.Funcs{}, namespace("staging"), namespace("production"))
	pe.r.Policy = withSigners(delivery.ClassPolicy{}, ss)
	m := block.PlatformMap{Environments: []block.MapEnvironment{{Name: "staging", Limits: &block.EnvLimits{DefaultDeny: true}}, {Name: "production", Upstreams: []string{"staging"}}},
		Ladders: []block.MapLadder{{Name: "default", Path: []string{"staging", "production"}}}}
	pe.r.Platform = func(context.Context) ([]byte, string, error) {
		return signedMap(t, ss, m, string(block.KindLadder), false), "sha256:m", nil
	}
	pe.r.Placement = func(context.Context) (*delivery.PlacementPolicy, string) {
		return &delivery.PlacementPolicy{Rules: []delivery.PlacementRule{{Name: "all", Environments: []string{"*"}, Namespace: "{environment}"}}}, ""
	}
	pe.publish(t, "ledger", &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "ledger", Version: "1.0.0"},
		Interfaces: []contract.Interface{{Name: "api", Type: "openapi", Port: 8080}}}, nil)
	c := idpContract(contract.ArtifactChart)
	c.Dependencies = []contract.Dependency{
		{Name: "ledger", Ref: "oci://" + pe.root + "/ledger@" + acceptedDigest, Requires: []contract.Requirement{{Interface: "api"}}},
		{Name: "fraud", Ref: "oci://" + pe.root + "/fraud@" + acceptedDigest},
	}
	pe.bundles.bundles["oci://"+pe.root+"/payments@"+acceptedDigest].Contract = c
	pe.bundles.bundles["oci://"+pe.root+"/ledger@"+acceptedDigest].FS = fstest.MapFS{"pacto.yaml": {Data: []byte("pactoVersion: \"2.6\"\nservice: {name: ledger, version: 1.0.0}\n" +
		"interfaces: [{name: api, type: openapi, ref: a.yaml, port: 8080}]\n")}}
	pe.pass(t)

	hr := pe.flux(t, "HelmRelease", "staging", "payments-staging")
	renders, _, _ := unstructured.NestedFieldNoCopy(hr.Object, "spec", "postRenderers")
	if !delivery.PodLabelsOnly(renders) || hr.GetAnnotations()[block.AnnotationFrom] != "service/payments" {
		t.Fatalf("helmrelease %v", hr.Object)
	}
	np := &networkingv1.NetworkPolicy{}
	if !pe.has(t, np, "staging", "payments-to-ledger-api") || np.Annotations[block.AnnotationFrom] != "payments->ledger/api" ||
		len(np.Spec.Egress) != 1 || np.Spec.Egress[0].Ports[0].Port.IntValue() != 8080 {
		t.Fatalf("egress %+v", np)
	}
	if !pe.has(t, &networkingv1.NetworkPolicy{}, "staging", "payments-dns") || !pe.has(t, &networkingv1.NetworkPolicy{}, "staging", "payments-to-fraud") {
		t.Fatal("kube-dns and a provider not read")
	}
	if prod := pe.flux(t, "HelmRelease", "production", "payments-production"); prod.Object["spec"].(map[string]any)["postRenderers"] != nil ||
		pe.has(t, &networkingv1.NetworkPolicy{}, "production", "payments-dns") {
		t.Fatalf("production denies nothing: %v", prod.Object)
	}
	edgesChange(t, pe, c)
}

// edgesChange changes the edges of payments in pe: ledger moves its api to
// 9090 and fraud is no longer called. The next pass updates the one and
// deletes the other; the deployer account names the service it is for.
func edgesChange(t *testing.T, pe *placeEnv, c *contract.Contract) {
	t.Helper()
	c.Dependencies = c.Dependencies[:1]
	pe.bundles.bundles["oci://"+pe.root+"/ledger@"+acceptedDigest].FS = fstest.MapFS{"pacto.yaml": {Data: []byte("pactoVersion: \"2.6\"\nservice: {name: ledger, version: 1.0.0}\n" +
		"interfaces: [{name: api, type: openapi, ref: a.yaml, port: 9090}]\n")}}
	pe.pass(t)
	np := &networkingv1.NetworkPolicy{}
	if !pe.has(t, np, "staging", "payments-to-ledger-api") || np.Spec.Egress[0].Ports[0].Port.IntValue() != 9090 || np.Labels[block.LabelService] != "payments" {
		t.Fatalf("egress not updated: %+v", np)
	}
	if pe.has(t, &networkingv1.NetworkPolicy{}, "staging", "payments-to-fraud") {
		t.Fatal("an edge no longer drawn kept its policy")
	}
	sa := &corev1.ServiceAccount{}
	if !pe.has(t, sa, "staging", "payments-deployer") || sa.Annotations[block.AnnotationFrom] != "service/payments" {
		t.Fatalf("deployer %+v", sa.ObjectMeta)
	}
}

// TestSyncNetworkLeavesForeignPolicies: a NetworkPolicy of a name Pacto
// renders that Pacto did not create is never touched and holds back the
// Flux objects, and one that cannot be read, updated or deleted says so.
func TestSyncNetworkLeavesForeignPolicies(t *testing.T) {
	var fail string
	funcs := interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			if fail == "get" && key.Name == "payments-dns" {
				return errors.New("boom")
			}
			return c.Get(ctx, key, obj, opts...)
		},
		Update: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
			if fail == "update" {
				return errors.New("boom")
			}
			return c.Update(ctx, obj, opts...)
		},
		Delete: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
			if fail == "delete" {
				return errors.New("boom")
			}
			return c.Delete(ctx, obj, opts...)
		},
	}
	foreign := &networkingv1.NetworkPolicy{ObjectMeta: metav1.ObjectMeta{Namespace: "staging", Name: "payments-dns"}}
	pe := idpEnv(t, contract.ArtifactChart, funcs, namespace("staging"), foreign)
	svc := delivery.ServiceRef{Name: "payments"}
	policy := func(name string, port int64) block.Object {
		return block.Object{"apiVersion": "networking.k8s.io/v1", "kind": "NetworkPolicy", "metadata": map[string]any{"name": name},
			"spec": map[string]any{"podSelector": map[string]any{}, "egress": []any{map[string]any{"ports": []any{map[string]any{"port": port}}}}}}
	}
	env := func(objs ...block.Object) placedEnv {
		return placedEnv{row: &delivery.PlacementRow{Environment: "staging", Placement: &delivery.Placement{Namespace: "staging"}}, network: objs}
	}
	st := &placementState{}
	if why := pe.r.syncNetwork(t.Context(), st, svc, env(policy("payments-dns", 53))); !strings.Contains(why, "not created by Pacto") {
		t.Fatal(why)
	}
	if _, why := pe.r.ensureAppliers(t.Context(), st, svc, placedEnv{row: env().row, deploy: &delivery.FluxApplierInput{Service: "payments", URL: "oci://r/p", Chart: true},
		network: []block.Object{policy("payments-dns", 53)}}, "payments-staging"); !strings.Contains(why, "not created by Pacto") {
		t.Fatalf("the Flux objects went ahead: %q", why)
	}
	fail = "get"
	if why := pe.r.syncNetwork(t.Context(), st, svc, env(policy("payments-dns", 53))); !strings.Contains(why, "could not be read: boom") {
		t.Fatal(why)
	}
	fail = ""
	if why := pe.r.syncNetwork(t.Context(), st, svc, env(policy("payments-to-ledger", 8080))); why != "" {
		t.Fatal(why)
	}
	fail = "update"
	if why := pe.r.syncNetwork(t.Context(), st, svc, env(policy("payments-to-ledger", 9090))); !strings.Contains(why, "could not be updated: boom") {
		t.Fatal(why)
	}
	fail = "delete"
	if why := pe.r.syncNetwork(t.Context(), st, svc, env()); !strings.Contains(why, "could not be deleted: boom") {
		t.Fatal(why)
	}
}

// TestNetworkOfReadsUsedServicesFromTheIndex: a use egresses where the
// used service, read at its bundle in the organization index, sends: its
// route's gateway on the port the gateway serves. A service the index
// does not list, one that does not pull and one with no contract render
// no egress.
func TestNetworkOfReadsUsedServicesFromTheIndex(t *testing.T) {
	pe := newPlaceEnv(t, interceptor.Funcs{})
	reg := pe.bundles.bundles
	pin := func(name string) string { return "oci://reg.example/acme/" + name + "@" + acceptedDigest }
	reg[pin("obs")] = &contract.Bundle{FS: fstest.MapFS{
		"pacto.yaml": {Data: []byte("pactoVersion: \"2.6\"\nservice: {name: observability, version: 1.0.0, offering: observability}\nconfigurations: [{name: provisioning, schema: s.json}]\n")},
		"s.json":     {Data: []byte(`{"properties":{"backend":{"type":"string","x-pacto-service":"otlp"}}}`)}}}
	reg[pin("gw")] = &contract.Bundle{FS: fstest.MapFS{"pacto.yaml": {Data: []byte("pactoVersion: \"2.6\"\nservice: {name: gateway, version: 1.0.0}\n" +
		"interface: {serves: [{name: otlp, protocol: http, port: 443, allow: any}]}\n")}}}
	reg[pin("edge")] = &contract.Bundle{Contract: &contract.Contract{Service: contract.Service{Name: "edge"},
		Configurations: []contract.Configuration{{Name: "gateway", Ref: pin("gw")}}}}
	reg[pin("hollow")] = &contract.Bundle{}
	st := &placementState{platform: &block.PlatformMap{Environments: []block.MapEnvironment{{Name: "staging", Limits: &block.EnvLimits{DefaultDeny: true}}}},
		bundles: map[string]string{"acme/edge": strings.TrimPrefix(pin("edge"), "oci://"), "acme/hollow": strings.TrimPrefix(pin("hollow"), "oci://"),
			"acme/gone": "reg.example/acme/gone@" + acceptedDigest}}
	uses := func(backend string) []block.Object {
		c := &contract.Contract{Service: contract.Service{Name: "payments"}, Configurations: []contract.Configuration{{Name: "telemetry", Ref: pin("obs"), Values: map[string]any{"backend": backend}}}}
		_, objs := pe.r.networkOf(t.Context(), st, "acme", c, "staging", "payments-staging")
		return objs
	}
	st.state.Objects = []managedObject{{Kind: "HelmRelease", Namespace: "edge-staging", Service: "edge", Environment: "staging"},
		{Kind: "HelmRelease", Namespace: "other-prod", Service: "edge", Environment: "prod"}}
	objs := uses("edge")
	if len(objs) != 2 || objs[1]["metadata"].(map[string]any)["name"] != "payments-uses-telemetry" {
		t.Fatalf("%v", objs)
	}
	// SEC-C2-SUPPLY-02: the egress reaches the gateway's pods only in the namespaces Pacto placed services in, in staging
	to := objs[1]["spec"].(map[string]any)["egress"].([]any)[0].(map[string]any)["to"].([]any)[0].(map[string]any)
	if got := to["namespaceSelector"].(map[string]any)["matchExpressions"].([]any)[0].(map[string]any)["values"]; !reflect.DeepEqual(got, []any{"edge-staging", "payments-staging"}) {
		t.Fatalf("the egress peer reaches namespaces %v", got)
	}
	if rule := objs[1]["spec"].(map[string]any)["egress"].([]any)[0].(map[string]any); rule["ports"].([]any)[0].(map[string]any)["port"] != int64(443) {
		t.Fatalf("%v", rule)
	}
	for _, name := range []string{"missing", "gone", "hollow"} {
		if objs := uses(name); len(objs) != 1 {
			t.Errorf("%s: %v", name, objs)
		}
	}
}
