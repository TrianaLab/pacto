package cli

import (
	"errors"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/rest"

	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// TestCILadderReadsTheAmbientCluster: no cluster config reads nothing; a
// client that cannot be built and a cluster with no ladder are errors; a
// published ladder is read in the delivery namespace.
func TestCILadderReadsTheAmbientCluster(t *testing.T) {
	if ciLadder(deps{}) != nil {
		t.Fatal("a ladder reader without a cluster config")
	}
	ok := func() (*rest.Config, error) { return &rest.Config{}, nil }
	cluster := func(dyn dynamic.Interface, err error) deps {
		return deps{clusterConfig: ok, newDynamic: func() (dynamic.Interface, error) { return dyn, err }}
	}
	if _, err := ciLadder(cluster(nil, errors.New("no client")))(t.Context()); err == nil || err.Error() != "no client" {
		t.Fatalf("client error %v", err)
	}
	empty := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())
	if _, err := ciLadder(cluster(empty, nil))(t.Context()); err == nil {
		t.Fatal("no ladder read as one")
	}
	cm := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "v1", "kind": "ConfigMap",
		"metadata": map[string]any{"namespace": delivery.PolicyNamespace, "name": delivery.EnvironmentsConfigMap},
		"data":     map[string]any{"view.json": `{"declared":[{"name":"production","source":"chart","provenance":"declared"}],"proposal":[]}`}}}
	v, err := ciLadder(cluster(dynamicfake.NewSimpleDynamicClient(runtime.NewScheme(), cm), nil))(t.Context())
	if err != nil || len(v.Declared) != 1 || v.Declared[0].Name != "production" {
		t.Fatalf("%+v %v", v, err)
	}
}
