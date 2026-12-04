package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/controller"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/dashboard"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/detection"
	core "github.com/trianalab/pacto/v4/pkg/delivery"
)

// observeManager is a fakeManager whose API server answers 404 to every request, so detection and the
// cluster identity read nothing, and whose REST mapper serves no kind. It has no event recorder: asking
// for one panics, so the test also shows observe records no Event.
type observeManager struct {
	*fakeManager
	cfg *rest.Config
}

func (m *observeManager) GetConfig() *rest.Config        { return m.cfg }
func (m *observeManager) GetRESTMapper() meta.RESTMapper { return meta.NewDefaultRESTMapper(nil) }

// writesOutside records every write the client sends outside namespace, cluster-scoped ones included,
// and passes it on.
func writesOutside(namespace string, mu *sync.Mutex, writes *[]string) interceptor.Funcs {
	rec := func(verb, ns, name string) {
		if ns != namespace {
			mu.Lock()
			*writes = append(*writes, fmt.Sprintf("%s %s/%s", verb, ns, name))
			mu.Unlock()
		}
	}
	return interceptor.Funcs{
		Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
			rec("create", obj.GetNamespace(), obj.GetName())
			return c.Create(ctx, obj, opts...)
		},
		Update: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
			rec("update", obj.GetNamespace(), obj.GetName())
			return c.Update(ctx, obj, opts...)
		},
		Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, p client.Patch,
			opts ...client.PatchOption) error {
			rec("patch", obj.GetNamespace(), obj.GetName())
			return c.Patch(ctx, obj, p, opts...)
		},
		Delete: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
			rec("delete", obj.GetNamespace(), obj.GetName())
			return c.Delete(ctx, obj, opts...)
		},
		DeleteAllOf: func(ctx context.Context, c client.WithWatch, obj client.Object,
			opts ...client.DeleteAllOfOption) error {
			rec("deletecollection", obj.GetNamespace(), obj.GetName())
			return c.DeleteAllOf(ctx, obj, opts...)
		},
		Apply: func(_ context.Context, _ client.WithWatch, obj runtime.ApplyConfiguration, _ ...client.ApplyOption) error {
			var m struct {
				Metadata metav1.ObjectMeta `json:"metadata"`
			}
			raw, _ := json.Marshal(obj)
			_ = json.Unmarshal(raw, &m)
			rec("apply", m.Metadata.Namespace, m.Metadata.Name)
			return nil // the fake client's apply needs type information these tests do not carry
		},
		SubResourceUpdate: func(_ context.Context, _ client.Client, sub string, obj client.Object,
			_ ...client.SubResourceUpdateOption) error {
			rec("update "+sub, "", obj.GetName()) // every status write is a write on a watched object
			return nil
		},
		SubResourcePatch: func(_ context.Context, _ client.Client, sub string, obj client.Object, _ client.Patch,
			_ ...client.SubResourcePatchOption) error {
			rec("patch "+sub, "", obj.GetName())
			return nil
		},
	}
}

// TestObserveRegistersNoClusterWriter registers every controller under profile observe and runs one pass
// of each managed component (detection and the dashboard included): none writes outside the release
// namespace, no Pacto controller is set up and no Event recorder is asked for.
func TestObserveRegistersNoClusterWriter(t *testing.T) {
	const ns = "pacto"
	t.Setenv("OPERATOR_DEPLOYMENT_NAME", "pacto-operator")
	prev := dashboardImage
	dashboardImage = "ghcr.io/trianalab/pacto:test"
	t.Cleanup(func() { dashboardImage = prev })
	api := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(api.Close)

	var mu sync.Mutex
	var writes []string
	operator := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: "pacto-operator", Namespace: ns, UID: "u-1"}}
	c := fake.NewClientBuilder().WithScheme(clientgoscheme.Scheme).WithObjects(operator).
		WithInterceptorFuncs(writesOutside(ns, &mu, &writes)).Build()
	mgr := &observeManager{fakeManager: &fakeManager{c: c}, cfg: &rest.Config{Host: api.URL}}
	o := &options{profiles: []string{"observe"}, enableDashboard: true, enableNodeAgent: false,
		memberRequests: true, nodeAgentNamespace: "pacto-node-agent", dashboardIndex: dashboardIndexAuto}

	if err := registerControllers(mgr, o, ns, nil, nil, &controller.PactoReconciler{}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var detected, dashboards int
	for _, r := range mgr.added {
		switch r := r.(type) {
		case *controller.RevisionMirror:
			t.Fatal("observe registers the revision mirror, which writes PactoRevisions")
		case *detection.Detector:
			detected++
			_ = r.Sync(ctx)
		case *dashboard.Reconciler:
			dashboards++
			if !r.Config.ChartOwnsClusterRole {
				t.Fatal("observe leaves the dashboard ClusterRole to the operator")
			}
			if err := r.Sync(ctx); err != nil {
				t.Fatal(err)
			}
		case interface{ Sync(context.Context) error }:
			_ = r.Sync(ctx)
		}
	}
	if detected != 1 || dashboards != 1 {
		t.Fatalf("ran %d detection and %d dashboard passes, want one each", detected, dashboards)
	}
	if len(writes) > 0 {
		t.Fatalf("profile observe wrote outside %s: %v", ns, writes)
	}
}

// TestFluxGateOnlyWhenOnAndWriting: the Flux gate patches declared Flux
// objects, so it registers only with adoption.flux.gate and never under
// profile observe; a selector it cannot parse fails start-up.
func TestFluxGateOnlyWhenOnAndWriting(t *testing.T) {
	for name, o := range map[string]*options{
		"off":     {},
		"observe": {adoptionFluxGate: true, profiles: []string{"observe"}},
	} {
		mgr := &fakeManager{}
		if err := addFluxGate(mgr, o); err != nil || len(mgr.added) != 0 || o.fluxGateState() != nil {
			t.Fatalf("%s: %v %v", name, err, mgr.added)
		}
	}
	mgr := &fakeManager{c: fake.NewClientBuilder().Build()}
	o := &options{adoptionFluxGate: true, adoptionFluxAllowUnverified: true,
		adoptionGateSelector: "gated=true", adoptionGateNamespaceSelector: "platform"}
	if err := addFluxGate(mgr, o); err != nil || len(mgr.added) != 1 || o.fluxGateState() == nil ||
		!o.fluxGate.AllowUnverified || o.fluxGate.GateSelector == nil || o.fluxGate.GateNamespaceSelector == nil {
		t.Fatalf("%v %+v", err, o.fluxGate)
	}
	for _, o := range []*options{
		{adoptionFluxGate: true, adoptionGateSelector: "a in ("},
		{adoptionFluxGate: true, adoptionGateNamespaceSelector: "a in ("},
	} {
		if err := addFluxGate(&fakeManager{}, o); err == nil {
			t.Fatalf("%+v: a bad selector must fail", o)
		}
	}
}

// TestJudgeWithReadsThePactos: with no Pacto to read, a declared object's
// impact never reads clear.
func TestJudgeWithReadsThePactos(t *testing.T) {
	v := judgeWith(fake.NewClientBuilder().Build())(context.Background())(context.Background(),
		core.DeclaredObject{Kind: core.KindKustomization, Namespace: "prod", Name: "payments"})
	if v != core.GateVerdictUnverified {
		t.Fatal(v)
	}
}
