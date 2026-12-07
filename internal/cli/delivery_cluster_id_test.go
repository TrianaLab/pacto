package cli

import (
	"context"
	"errors"
	"testing"

	"github.com/spf13/viper"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/trianalab/pacto/v4/pkg/evidence"
)

// namespaceBoundDeps is wrapDeps for a caller bound in prod: no read of
// kube-system succeeds, and payments-prod's promoter published its cluster
// uid-promoter in the Stage's status.
func namespaceBoundDeps(t *testing.T) deps {
	t.Helper()
	d := wrapDeps(t)
	plain := d.newDynamic
	d.newDynamic = func() (dynamic.Interface, error) {
		c, err := plain()
		f := c.(*dynamicfake.FakeDynamicClient)
		f.PrependReactor("get", "namespaces", func(k8stesting.Action) (bool, runtime.Object, error) {
			return true, nil, apierrors.NewForbidden(schema.GroupResource{Resource: "namespaces"}, "kube-system", errors.New("bound in prod"))
		})
		stages := f.Resource(schema.GroupVersionResource{Group: "delivery.pacto.trianalab.io", Version: "v1", Resource: "stages"}).Namespace("prod")
		s, gerr := stages.Get(context.Background(), "payments-prod", metav1.GetOptions{})
		expect(t, gerr == nil, "stage: %v", gerr)
		s.Object["status"].(map[string]any)["cluster"] = map[string]any{"id": "uid-promoter"}
		_, gerr = stages.Update(context.Background(), s, metav1.UpdateOptions{})
		expect(t, gerr == nil, "stage: %v", gerr)
		return f, err
	}
	return d
}

// TestProvisionPlansOnThePromotersCluster: a caller bound in one namespace,
// who may not read kube-system, plans a provision that renders on the
// workload cluster on the cluster the Stage's promoter publishes, the one it
// binds into the plan digest: `pacto delivery plan`, the stdio and remote MCP
// servers, a dashboard watching only prod and its /mcp plan the same change
// set, naming uid-promoter, with one intent digest.
func TestProvisionPlansOnThePromotersCluster(t *testing.T) {
	plans := surfacePlansWith(t, namespaceBoundDeps(t), wrapEvidence(t, evidence.WrapReadyToManage).URL, func(v *viper.Viper) {
		v.Set("dashboard.namespace", "prod")
		v.Set("dashboard.review", reviewLocal)
	})
	p := samePlans(t, plans)
	expect(t, len(p.Provision.Changes) == 1 && p.Provision.Changes[0].Cluster == "uid-promoter", "cli: %+v", p.Provision)
}
