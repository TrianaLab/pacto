/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"testing"
	"testing/fstest"

	networkingv1 "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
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
}
