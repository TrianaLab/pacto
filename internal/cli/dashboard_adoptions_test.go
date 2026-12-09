package cli

import (
	"context"
	"errors"
	"net/http/httptest"
	"slices"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/rest"

	"github.com/trianalab/pacto/v4/internal/authn"
	"github.com/trianalab/pacto/v4/pkg/dashboard"
)

// adoptionsClient serves one Application per namespace, each declaring the
// impact gate.
func adoptionsClient(namespaces ...string) dynamic.Interface {
	var objs []runtime.Object
	for _, ns := range namespaces {
		u := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "argoproj.io/v1alpha1", "kind": "Application",
			"metadata": map[string]any{"namespace": ns, "name": "app", "annotations": map[string]any{"pacto.trianalab.io/gate": "impact"}}}}
		objs = append(objs, u)
	}
	lists := map[schema.GroupVersionResource]string{
		{Group: "argoproj.io", Version: "v1alpha1", Resource: "applications"}:             "ApplicationList",
		{Group: "kustomize.toolkit.fluxcd.io", Version: "v1", Resource: "kustomizations"}: "KustomizationList",
		{Group: "helm.toolkit.fluxcd.io", Version: "v2", Resource: "helmreleases"}:        "HelmReleaseList",
		{Group: "delivery.pacto.trianalab.io", Version: "v1", Resource: "stages"}:         "StageList",
		{Group: "delivery.pacto.trianalab.io", Version: "v1", Resource: "operations"}:     "OperationList",
	}
	return dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), lists, objs...)
}

func sharedAdoptionsIdentity() *dashboardIdentity {
	dyn := adoptionsClient("payments", "vault")
	return &dashboardIdentity{auth: authn.NewOpen(), cluster: &rest.Config{}, newClient: func(*rest.Config) (dynamic.Interface, error) { return dyn, nil },
		state: func(context.Context) authn.State {
			return authn.State{SignedIn: true, Person: authn.Person{User: "alice"}}
		}}
}

// TestDashboardAdoptionsRefusesWithoutReviewer: a shared dashboard without a
// reviewer refuses rather than listing as itself.
func TestDashboardAdoptionsRefusesWithoutReviewer(t *testing.T) {
	r := httptest.NewRequest("GET", "/api/delivery/adoptions", nil)
	var de *dashboard.DeliveryError
	if _, err := sharedAdoptionsIdentity().adoptions(r, ""); !errors.As(err, &de) || de.Status != 403 {
		t.Fatalf("no reviewer: %v", err)
	}
}

// TestDashboardAdoptionsReviewsTheReader: a shared dashboard asks, per kind
// and namespace, whether the reader may list; a visitor is the anonymous user.
func TestDashboardAdoptionsReviewsTheReader(t *testing.T) {
	id := sharedAdoptionsIdentity()
	r := httptest.NewRequest("GET", "/api/delivery/adoptions", nil)
	var asked []string
	id.viewer = authn.NewViewer(oneReview(func(_ context.Context, p authn.Person, ns string, res authn.ResourceAttributes) (bool, error) {
		asked = append(asked, p.User+" "+res.Group+"/"+res.Resource+" "+res.Verb+" "+ns)
		return ns != "vault", nil
	}))
	l, err := id.adoptions(r, "")
	if err != nil || l.Completeness != "partial" || !slices.Equal(l.Unlisted, []string{"Applications in vault"}) || len(l.Adoptions) != 1 {
		t.Fatalf("%+v %v", l, err)
	}
	if !slices.Contains(asked, "alice argoproj.io/applications list vault") {
		t.Fatalf("asked %v", asked)
	}
	id.state = func(context.Context) authn.State { return authn.State{} }
	asked = nil
	if _, err := id.adoptions(r, ""); err != nil || len(asked) == 0 || asked[0][:len(authn.Anonymous.User)] != authn.Anonymous.User {
		t.Fatalf("a visitor is the anonymous user: %v %v", asked, err)
	}
}

// TestDashboardAdoptionsLocal: a local dashboard lists as the kubeconfig
// user, refuses without a client and wires the route.
func TestDashboardAdoptionsLocal(t *testing.T) {
	r := httptest.NewRequest("GET", "/api/delivery/adoptions", nil)
	dyn := adoptionsClient("payments", "vault")
	local := &dashboardIdentity{auth: authn.NewLocal(), cluster: &rest.Config{}, newClient: func(*rest.Config) (dynamic.Interface, error) { return dyn, nil }}
	if l, err := local.adoptions(r, ""); err != nil || len(l.Adoptions) != 2 || l.Completeness != "complete" {
		t.Fatalf("local: %+v %v", l, err)
	}
	broken := &dashboardIdentity{auth: authn.NewLocal(), cluster: &rest.Config{}, newClient: func(*rest.Config) (dynamic.Interface, error) { return nil, errors.New("bad config") }}
	if _, err := broken.adoptions(r, ""); err == nil {
		t.Fatal("no client lists")
	}
	var o dashboard.Options
	local.options(&o)
	if o.Adoptions == nil {
		t.Fatal("a dashboard with a cluster lists no adoptions")
	}
}
