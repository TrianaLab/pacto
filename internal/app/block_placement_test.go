package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// TestPlacementPlanReturnsTheLimitsAsCode: a placement is checked against
// the platform map the caller read; a namespace target's plan renders the
// namespace, quota and default deny its environment's limits set, judged
// against the target cluster's OpenAPI when it is read and unchecked
// otherwise; with no map the environment is unknown.
func TestPlacementPlanReturnsTheLimitsAsCode(t *testing.T) {
	m := &block.PlatformMap{Environments: []block.MapEnvironment{
		{Name: "staging", Limits: &block.EnvLimits{DefaultDeny: true}},
		{Name: "preview", Limits: &block.EnvLimits{Offering: map[string]any{"cpu": "2"}}}, {Name: "dev"}},
		Ladders: []block.MapLadder{{Name: "web", Path: []string{"dev", "staging"}}}}
	k := NewService(nil, nil).BlockKernel()
	plan := func(bc BlockCaller, values map[string]any) (block.Plan, error) {
		return k.PlanChange(WithBlockCaller(t.Context(), bc), block.Change{Kind: block.KindPlacement, Name: "staging-team-a", Edit: &block.Edit{Values: values}})
	}
	ns := map[string]any{"environment": "staging", "target": map[string]any{"cluster": "team-a", "namespace": "team-a-staging"}}
	if _, err := plan(BlockCaller{}, ns); refusedWith(err) != refusal.NotFound {
		t.Fatalf("no map: %v", err)
	}
	p, err := plan(BlockCaller{Map: m}, ns)
	if err != nil || len(p.Render) != 2 || p.Render[1]["kind"] != "NetworkPolicy" || len(p.Notes) != 1 || p.Notes[0].Code != refusal.LimitsUnchecked ||
		len(p.NeedsPerson) == 0 {
		t.Fatalf("%+v %v", p, err)
	}
	served := func(context.Context, string) ([]byte, error) {
		return []byte(`{"components": {"schemas": {"np": {"type": "object", "x-kubernetes-group-version-kind": [{"group": "networking.k8s.io", "version": "v1", "kind": "NetworkPolicy"}]},` +
			`"ns": {"type": "object", "x-kubernetes-group-version-kind": [{"group": "", "version": "v1", "kind": "Namespace"}]}}}}`), nil
	}
	if p, err = plan(BlockCaller{Map: m, OpenAPI: served}, ns); err != nil || len(p.Notes) != 0 {
		t.Fatalf("read: %+v %v", p.Notes, err)
	}
}

// TestPlacementPlanTargets: a system namespace is refused; an environment
// offering target's limits go to that offering's schema, and a target with
// no namespace renders nothing.
func TestPlacementPlanTargets(t *testing.T) {
	m := &block.PlatformMap{Environments: []block.MapEnvironment{
		{Name: "staging"}, {Name: "preview", Limits: &block.EnvLimits{Offering: map[string]any{"cpu": "2"}}}, {Name: "dev"}},
		Ladders: []block.MapLadder{{Name: "web", Path: []string{"dev", "staging"}}}}
	k := NewService(nil, nil).BlockKernel()
	plan := func(values map[string]any) (block.Plan, error) {
		return k.PlanChange(WithBlockCaller(t.Context(), BlockCaller{Map: m}), block.Change{Kind: block.KindPlacement, Name: "p", Edit: &block.Edit{Values: values}})
	}
	if _, err := plan(map[string]any{"environment": "staging", "target": map[string]any{"region": "eu"}}); refusedWith(err) != refusal.ParameterNotDeclared {
		t.Fatalf("a field the document does not declare: %v", err)
	}
	_, err := plan(map[string]any{"environment": "staging", "target": map[string]any{"cluster": "team-a", "namespace": "kube-system"}})
	if refusedWith(err) != refusal.NamespaceNotOwned {
		t.Fatalf("system namespace: %v", err)
	}
	vc := "reg.io/acme/vcluster@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	p, err := plan(map[string]any{"environment": "dev", "target": map[string]any{"offering": vc}})
	if err != nil || p.Render != nil {
		t.Fatalf("an offering target with no limits: %+v %v", p, err)
	}
	if p, _ = plan(map[string]any{"environment": "preview", "target": map[string]any{"offering": vc}}); len(p.Refusals) == 0 {
		t.Fatalf("the offering's limits are judged against its schema, unread here: %+v", p)
	}
	if p, err = plan(map[string]any{"environment": "dev", "target": map[string]any{"cluster": "team-a"}}); err != nil || p.Render != nil {
		t.Fatalf("a whole-cluster target writes no namespace: %+v %v", p, err)
	}
}

// TestPlacementPlanReportsDrift: with the target cluster read, each object
// the placement carries is missing, differs or same; unread, or a read
// that fails, the drift is unknown, never none.
func TestPlacementPlanReportsDrift(t *testing.T) {
	m := &block.PlatformMap{Environments: []block.MapEnvironment{{Name: "staging", Limits: &block.EnvLimits{DefaultDeny: true}}, {Name: "dev"}},
		Ladders: []block.MapLadder{{Name: "web", Path: []string{"dev", "staging"}}}}
	values := map[string]any{"environment": "staging", "target": map[string]any{"cluster": "team-a", "namespace": "team-a-staging"}}
	pl, _ := block.ParsePlacement(values)
	objs := block.EnvironmentObjects("p", *m, pl)
	plan := func(dyn dynamic.Interface) *ObjectsDrift {
		t.Helper()
		p, err := NewService(nil, nil).BlockKernel().PlanChange(WithBlockCaller(t.Context(), BlockCaller{Map: m, Objects: dyn}),
			block.Change{Kind: block.KindPlacement, Name: "p", Edit: &block.Edit{Values: values}})
		if err != nil {
			t.Fatal(err)
		}
		return p.Detail.(DocumentPlan).Objects
	}
	if d := plan(nil); d == nil || d.Objects != nil || d.Unknown == "" {
		t.Fatalf("unread: %+v", d)
	}
	ns := &unstructured.Unstructured{Object: objs[0]}
	np := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "networking.k8s.io/v1", "kind": "NetworkPolicy",
		"metadata": map[string]any{"name": "pacto-staging", "namespace": "team-a-staging", "labels": objs[1]["metadata"].(map[string]any)["labels"]},
		"spec":     map[string]any{"podSelector": map[string]any{}, "policyTypes": []any{"Egress"}}}}
	dyn := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme(), ns, np)
	d := plan(dyn)
	if d == nil || len(d.Objects) != 2 || d.Objects[0].State != "same" || d.Objects[1].State != "differs" {
		t.Fatalf("read: %+v", d)
	}
	if d := plan(dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())); d.Objects[0].State != "missing" {
		t.Fatalf("none created: %+v", d)
	}
	ns.SetLabels(map[string]string{"other": "x"})
	if d := plan(dynamicfake.NewSimpleDynamicClient(runtime.NewScheme(), ns)); d.Objects[0].State != "differs" {
		t.Fatalf("labels moved: %+v", d)
	}
	failing := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())
	failing.PrependReactor("get", "namespaces", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, errors.New("forbidden") })
	if d := plan(failing); d.Objects != nil || !strings.Contains(d.Unknown, "forbidden") {
		t.Fatalf("unreadable: %+v", d)
	}
}
