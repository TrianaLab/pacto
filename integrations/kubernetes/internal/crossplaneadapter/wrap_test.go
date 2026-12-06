/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package crossplaneadapter

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	k8stesting "k8s.io/client-go/testing"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/evidence"
)

var objectGVR = schema.GroupVersionResource{Group: "kubernetes.m.crossplane.io", Version: "v1alpha1", Resource: "objects"}

// deployment is a Deployment manifest with replicas and an image.
func deployment(replicas int64, image string) map[string]any {
	return map[string]any{"apiVersion": "apps/v1", "kind": "Deployment", "metadata": map[string]any{"name": "web", "namespace": "team-billing"},
		"spec": map[string]any{"replicas": replicas, "template": map[string]any{"spec": map[string]any{
			"containers": []any{map[string]any{"name": "web", "image": image}}}}}}
}

// composedObject is the provider-kubernetes Object a wrap composes, in
// phase, rendering want; it observed running, nil for not yet.
func composedObject(phase string, want, running map[string]any) *unstructured.Unstructured {
	u := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{"managementPolicies": []any{"Observe"},
		"forProvider": map[string]any{"manifest": want}}}}
	u.SetAPIVersion("kubernetes.m.crossplane.io/v1alpha1")
	u.SetKind("Object")
	u.SetNamespace("team-billing")
	u.SetName("web-deployment")
	u.SetAnnotations(map[string]string{AnnotationWrapPhase: phase, compositionResourceName: "deployment-web"})
	if running != nil {
		_ = unstructured.SetNestedMap(u.Object, running, "status", "atProvider", "manifest")
	}
	return u
}

// wrapEnv is an env whose XR, created by the adapter at seq 1, composes obj.
func wrapEnv(t *testing.T, obj *unstructured.Unstructured) *adapterEnv {
	t.Helper()
	e := newAdapterEnv(t)
	e.push(e.key, intent(1, delivery.ProvisionCreate, values(20)))
	e.tick()
	e.compose(obj)
	must(t, e.dyn.Tracker().Add(obj))
	e.mu.Lock()
	e.got = nil
	e.mu.Unlock()
	return e
}

// compose references obj from the XR, as Crossplane does: a field the
// adapter's apply leaves to Crossplane, which the fake apply drops.
func (e *adapterEnv) compose(obj *unstructured.Unstructured, extra ...any) {
	e.t.Helper()
	u := e.object()
	_ = unstructured.SetNestedSlice(u.Object, append([]any{map[string]any{"apiVersion": obj.GetAPIVersion(), "kind": obj.GetKind(), "name": obj.GetName()},
		map[string]any{"apiVersion": "a/b/c", "kind": "X", "name": "y"}}, extra...),
		"spec", "crossplane", "resourceRefs")
	must(e.t, e.dyn.Tracker().Update(xrGVR, u, "team-billing"))
}

// wrapReports are the reports the Evidence Server took that state a wrap.
func (e *adapterEnv) wrapReports() []evidence.ProvisionedObservation {
	var out []evidence.ProvisionedObservation
	for _, o := range e.reports() {
		if p, err := o.GetProvisionedObservation(); err == nil && p.Wrap != "" {
			out = append(out, p)
		}
	}
	return out
}

func TestWrapDiffReportsPathsOnly(t *testing.T) {
	running := deployment(2, "web:2")
	running["status"] = map[string]any{"readyReplicas": 2}
	_ = unstructured.SetNestedField(running, "IfNotPresent", "spec", "template", "spec", "containers", "0", "imagePullPolicy")
	c := running["spec"].(map[string]any)["template"].(map[string]any)["spec"].(map[string]any)["containers"].([]any)[0].(map[string]any)
	c["imagePullPolicy"] = "IfNotPresent" // a field the cluster defaults is no difference
	got := WrapDiff(deployment(3, "web:secret-value"), running, nil)
	want := []string{"spec.replicas", "spec.template.spec.containers[0].image"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	grammar := regexp.MustCompile(`^[A-Za-z0-9_.\[\]-]{1,253}$`)
	for _, p := range got {
		if !grammar.MatchString(p) || strings.Contains(p, "secret-value") {
			t.Errorf("path %q", p)
		}
	}
	// A list of another length differs as a whole; the paths are bounded.
	two := deployment(3, "web:1")
	_ = unstructured.SetNestedSlice(two, []any{map[string]any{"name": "a"}, map[string]any{"name": "b"}}, "spec", "template", "spec", "containers")
	if got := WrapDiff(two, deployment(3, "web:1"), nil); !slices.Equal(got, []string{"spec.template.spec.containers"}) {
		t.Errorf("length: %v", got)
	}
	many := map[string]any{}
	for i := range 30 {
		many[string(rune('a'+i%26))+strings.Repeat("x", i)] = i
	}
	if got := WrapDiff(many, map[string]any{}, nil); len(got) != evidence.MaxProvisionMismatches || !slices.IsSorted(got) {
		t.Errorf("bound: %v", got)
	}
}

func TestWrapDiffSkipsWriteOnly(t *testing.T) {
	rendered := map[string]any{"replicaCount": 2, "auth": map[string]any{"token": "x"}}
	if got := WrapDiff(rendered, map[string]any{"replicaCount": 2}, map[string]bool{"auth.token": true}); len(got) != 0 {
		t.Errorf("got %v", got)
	}
	// An Object's sensitive paths are its composition entry's.
	want, run := deployment(3, "web:1"), deployment(3, "web:1")
	_ = unstructured.SetNestedField(want, "a", "spec", "token")
	_ = unstructured.SetNestedField(run, "b", "spec", "token")
	if got, ok := ComposedDiff(composedObject(WrapObserve, want, run), map[string]bool{"deployment-web.spec.token": true, "other": true}); !ok || len(got) != 0 {
		t.Errorf("object: %v %v", got, ok)
	}
	if got, _ := ComposedDiff(composedObject(WrapObserve, want, run), nil); !slices.Equal(got, []string{"deployment-web.spec.token"}) {
		t.Errorf("object paths: %v", got)
	}
}

func TestWrapComposedDiffReleaseAndOtherKinds(t *testing.T) {
	rel := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{"forProvider": map[string]any{"chart": map[string]any{"version": "1.2.3"}}}}}
	rel.SetKind("Release")
	if _, ok := ComposedDiff(rel, nil); ok {
		t.Error("a Release its provider has not observed was compared")
	}
	// Observe-only, provider-helm reads synced whatever the values: synced is
	// never read, so it never stands for them.
	_ = unstructured.SetNestedMap(rel.Object, map[string]any{"state": "deployed", "version": "1.2.3"}, "status", "atProvider")
	for _, synced := range []bool{true, false} {
		_ = unstructured.SetNestedField(rel.Object, synced, "status", "synced")
		if got, ok := ComposedDiff(rel, nil); !ok || len(got) != 0 {
			t.Errorf("synced %v: %v %v", synced, got, ok)
		}
	}
	_ = unstructured.SetNestedField(rel.Object, "1.2.2", "status", "atProvider", "version")
	_ = unstructured.SetNestedField(rel.Object, "failed", "status", "atProvider", "state")
	if got, _ := ComposedDiff(rel, nil); !slices.Equal(got, []string{"chart.version", "values"}) {
		t.Errorf("differs: %v", got)
	}
	if _, ok := ComposedDiff(composedObject(WrapObserve, deployment(1, "a"), nil), nil); ok {
		t.Error("an Object its provider has not observed was compared")
	}
	other := &unstructured.Unstructured{}
	other.SetKind("Bucket")
	if _, ok := ComposedDiff(other, nil); ok {
		t.Error("an unknown kind was compared")
	}
}

// webSchema is a wrapped Helm release's offering schema: the values the
// draft captured as the choices' defaults.
func webSchema() map[string]any {
	return map[string]any{"type": "object", "properties": map[string]any{
		"class":        map[string]any{"type": "string", "default": "web-wrap"},
		"replicaCount": map[string]any{"type": "integer", "default": float64(2)},
		"image":        map[string]any{"type": "object", "properties": map[string]any{"tag": map[string]any{"type": "string", "default": "1.0"}}},
		"auth":         map[string]any{"type": "object", "properties": map[string]any{"token": map[string]any{"type": "string", "default": "x"}}},
		"secrets":      map[string]any{"type": "object", "properties": map[string]any{"password": map[string]any{"type": "object"}}},
	}}
}

func TestWrapDraftEvidence(t *testing.T) {
	sensitive := map[string]bool{"auth.token": true}
	same := map[string]any{"replicaCount": int64(2), "image": map[string]any{"tag": "1.0"}, "auth": map[string]any{"token": "y"}}
	if got := DraftEvidence(same, webSchema(), sensitive); len(got) != 0 {
		t.Errorf("captured values: %v", got)
	}
	changed := map[string]any{"replicaCount": int64(3)}
	if got := DraftEvidence(changed, webSchema(), sensitive); !slices.Equal(got, []string{"image.tag", "replicaCount"}) {
		t.Errorf("changed: %v", got)
	}
	if got := DraftEvidence(changed, nil, nil); len(got) != 0 {
		t.Errorf("no schema: %v", got)
	}
}

// composedRelease is the provider-helm Release a Helm wrap composes,
// observe-only, rendering values; deployed and reading synced, as an
// observe-only release always does.
func composedRelease(values map[string]any) *unstructured.Unstructured {
	u := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{"managementPolicies": []any{"Observe"},
		"forProvider": map[string]any{"chart": map[string]any{"version": "1.2.3"}, "values": values}},
		"status": map[string]any{"synced": true, "atProvider": map[string]any{"state": "deployed", "version": "1.2.3"}}}}
	u.SetAPIVersion("helm.m.crossplane.io/v1beta1")
	u.SetKind("Release")
	u.SetNamespace("team-billing")
	u.SetName("web-release")
	u.SetAnnotations(map[string]string{AnnotationWrapPhase: WrapObserve, compositionResourceName: "release"})
	return u
}

// releaseEnv is a wrapEnv composing rel, whose offering is the web schema.
func releaseEnv(t *testing.T, rel *unstructured.Unstructured) *adapterEnv {
	t.Helper()
	e := wrapEnv(t, rel)
	e.runner.offerings = map[string]offeringSchema{offeringRepo + "@" + offeringDig: {classes: []string{"small"}, version: "1.0.0", doc: webSchema(),
		sensitive: map[string]bool{"auth.token": true}}}
	return e
}

// TestWrapHelmValuesNeverReadReady: an observe-only Helm release reads
// synced whatever its values, so it never reads ready-to-manage: it reads
// values-unobservable, with where it differs from the values captured at
// draft as evidence.
func TestWrapHelmValuesNeverReadReady(t *testing.T) {
	e := releaseEnv(t, composedRelease(map[string]any{"replicaCount": int64(2), "image": map[string]any{"tag": "1.0"}}))
	for range wrapMatches + 2 {
		e.tick()
	}
	r := e.wrapReports()
	if len(r) != 1 || r[0].Wrap != evidence.WrapValuesUnobservable || len(r[0].Mismatches) != 0 {
		t.Fatalf("captured values: %+v", r)
	}
	changed := releaseEnv(t, composedRelease(map[string]any{"replicaCount": int64(3), "image": map[string]any{"tag": "1.0"}}))
	changed.tick()
	if r := changed.wrapReports(); len(r) != 1 || r[0].Wrap != evidence.WrapValuesUnobservable || !slices.Equal(r[0].Mismatches, []string{"replicaCount"}) {
		t.Fatalf("changed: %+v", r)
	}
	if changed.logged("WrapWouldChangeWorkload") {
		t.Error("evidence was logged as a verdict")
	}
}

// TestWrapHelmSwitch: a person confirmed a release whose render matches the
// values captured at draft, so it moves to managed; one whose render
// differs from them stays observe-only.
func TestWrapHelmSwitch(t *testing.T) {
	e := releaseEnv(t, composedRelease(map[string]any{"replicaCount": int64(2), "image": map[string]any{"tag": "1.0"}}))
	e.push(e.key, manage(2))
	e.tick()
	if a := e.object().GetAnnotations(); a[AnnotationWrapPhase] != WrapManaged {
		t.Fatalf("not switched: %v %v", a, e.logs)
	}
	changed := releaseEnv(t, composedRelease(map[string]any{"replicaCount": int64(3), "image": map[string]any{"tag": "1.0"}}))
	changed.push(changed.key, manage(2))
	changed.tick()
	if changed.object().GetAnnotations()[AnnotationWrapPhase] != "" ||
		!changed.logged("WrapValuesUnobservable: the values it renders differ from the ones captured at draft at replicaCount") {
		t.Fatalf("switched: %v %v", changed.object().GetAnnotations(), changed.logs)
	}
}

func TestWrapStaysObserveUntilRenderMatches(t *testing.T) {
	e := wrapEnv(t, composedObject(WrapObserve, deployment(3, "web:1"), deployment(2, "web:1")))
	e.tick()
	e.tick()
	r := e.wrapReports()
	if len(r) != 1 || r[0].Wrap != evidence.WrapObserve || !slices.Equal(r[0].Mismatches, []string{"deployment-web.spec.replicas"}) {
		t.Fatalf("reports %+v", r)
	}
	if !e.logged("WrapWouldChangeWorkload") {
		t.Error("the finding was not logged")
	}
	obj, err := e.dyn.Resource(objectGVR).Namespace("team-billing").Get(t.Context(), "web-deployment", metav1.GetOptions{})
	must(t, err)
	if p, _, _ := unstructured.NestedStringSlice(obj.Object, "spec", "managementPolicies"); !slices.Equal(p, []string{"Observe"}) ||
		e.object().GetAnnotations()[AnnotationWrapPhase] != "" || e.object().GetAnnotations()[block.AnnotationRelation] != "" {
		t.Fatalf("switched: %v %v", p, e.object().GetAnnotations())
	}
	// The same state is reported again once wrapReportEvery passed.
	e.runner.wraps["team-billing/"+change("").Name].at = time.Now().Add(-2 * wrapReportEvery)
	e.tick()
	if len(e.wrapReports()) != 2 {
		t.Errorf("reports %+v", e.wrapReports())
	}
}

func TestWrapReadyAfterThreeMatches(t *testing.T) {
	obj := composedObject(WrapObserve, deployment(3, "web:1"), deployment(3, "web:1"))
	e := wrapEnv(t, obj)
	for range wrapMatches {
		e.tick()
	}
	r := e.wrapReports()
	if len(r) != 2 || r[0].Wrap != evidence.WrapObserve || r[1].Wrap != evidence.WrapReadyToManage || len(r[1].Mismatches) != 0 {
		t.Fatalf("reports %+v", r)
	}
	// A difference starts the count again.
	_ = unstructured.SetNestedField(obj.Object, int64(4), "status", "atProvider", "manifest", "spec", "replicas")
	must(t, e.dyn.Tracker().Update(objectGVR, obj, "team-billing"))
	e.tick()
	if r := e.wrapReports(); r[2].Wrap != evidence.WrapObserve || len(r[2].Mismatches) != 1 {
		t.Fatalf("reports %+v", r)
	}
	// Not observed yet, or managed: nothing is reported and the count is gone.
	unstructured.RemoveNestedField(obj.Object, "status")
	must(t, e.dyn.Tracker().Update(objectGVR, obj, "team-billing"))
	e.tick()
	if len(e.wrapReports()) != 3 || e.runner.wraps["team-billing/"+change("").Name] != nil {
		t.Fatalf("unobserved reported %+v", e.wrapReports())
	}
}

// TestWrapNeverReadyWithAComposedResourceMissing: a composed resource not
// created yet was never compared with what runs, so the wrap is never
// ready to manage on the ones that exist.
func TestWrapNeverReadyWithAComposedResourceMissing(t *testing.T) {
	obj := composedObject(WrapObserve, deployment(3, "web:1"), deployment(3, "web:1"))
	e := wrapEnv(t, obj)
	e.compose(obj, map[string]any{"apiVersion": "kubernetes.m.crossplane.io/v1alpha1", "kind": "Object", "name": "gone"})
	for range wrapMatches + 1 {
		e.tick()
	}
	if r := e.wrapReports(); len(r) != 0 {
		t.Fatalf("reports %+v", r)
	}
	st, err := e.runner.wrapState(t.Context(), e.object(), offeringSchema{})
	if err != nil || st.observed || !st.wrapped {
		t.Fatalf("state %+v, %v", st, err)
	}
}

// TestWrapReadsOnlyWhatAWrapComposes: a kind no wrap composes (a ConfigMap
// an offering composes itself) is never read, so the adapter, which may not
// read it, still compares the wrap and still deletes the composite.
func TestWrapReadsOnlyWhatAWrapComposes(t *testing.T) {
	obj := composedObject(WrapObserve, deployment(3, "web:1"), deployment(3, "web:1"))
	e := wrapEnv(t, obj)
	e.compose(obj, map[string]any{"apiVersion": "v1", "kind": "ConfigMap", "name": "db"})
	e.dyn.PrependReactor("get", "configmaps", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("configmaps is forbidden")
	})
	st, err := e.runner.wrapState(t.Context(), e.object(), offeringSchema{})
	if err != nil || !st.wrapped || !st.observed {
		t.Fatalf("state %+v, %v", st, err)
	}
}

func TestWrapObserveReadFailures(t *testing.T) {
	boom := errors.New("boom")
	e := wrapEnv(t, composedObject(WrapObserve, deployment(3, "web:1"), deployment(3, "web:1")))
	e.dyn.PrependReactor("get", "objects", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, boom })
	e.tick()
	if len(e.wrapReports()) != 0 || !e.logged("wrapped workload not compared") {
		t.Fatal("a failed read was reported")
	}
	e2 := wrapEnv(t, composedObject(WrapObserve, deployment(3, "web:1"), deployment(3, "web:1")))
	e2.dyn.PrependReactor("list", "postgresqlinstances", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, boom })
	e2.tick()
	e3 := wrapEnv(t, composedObject(WrapObserve, deployment(3, "web:1"), deployment(3, "web:1")))
	n := 0
	e3.dyn.PrependReactor("list", "compositeresourcedefinitions", func(k8stesting.Action) (bool, runtime.Object, error) {
		if n++; n > 2 { // the sweep's and the intents' reads pass, the wraps' fails
			return true, nil, boom
		}
		return false, nil, nil
	})
	e3.push(e3.key, intent(2, delivery.ProvisionUpdate, values(20)))
	e3.tick()
	if len(e2.wrapReports())+len(e3.wrapReports()) != 0 || !e2.logged("wrapped workloads not compared") || !e3.logged("wrapped workloads not compared") {
		t.Fatal("a failed list was reported")
	}
	// An offering the registry does not answer for still compares, with no
	// sensitive paths.
	e4 := wrapEnv(t, composedObject(WrapObserve, deployment(3, "web:1"), deployment(3, "web:1")))
	e4.runner = e4.newRunner()
	e4.runner.Pull = failingPull
	e4.tick()
	if len(e4.wrapReports()) != 1 {
		t.Fatalf("reports %+v", e4.wrapReports())
	}
}

// manage is the intent at seq that moves the wrapped workload to managed.
func manage(seq int64) delivery.ProvisionIntent {
	p := intent(seq, delivery.ProvisionUpdate, values(20))
	p.Changes[0].Wrap = delivery.WrapManage
	p.PlanDigest = delivery.ProvisionPlanDigest([]delivery.ProvisionChange{p.Changes[0].ProvisionChange})
	return p
}

func TestWrapSwitchNeverAddsDelete(t *testing.T) {
	e := wrapEnv(t, composedObject(WrapObserve, deployment(3, "web:1"), deployment(3, "web:1")))
	e.dyn.ClearActions()
	e.push(e.key, manage(2))
	e.tick()
	if a := e.object().GetAnnotations(); a[AnnotationWrapPhase] != WrapManaged || a[block.AnnotationRelation] != string(block.RelationWrapped) {
		t.Fatalf("not switched, or no wrapped relation: %v", a)
	}
	// The adapter writes the composite alone: the composition moves each
	// composed resource to managed, and its managed policies list no Delete.
	for _, a := range e.dyn.Actions() {
		if a.GetResource().Resource == "objects" && a.GetVerb() != "get" {
			t.Errorf("wrote a composed resource: %v", a)
		}
	}
	if _, found, _ := unstructured.NestedFieldNoCopy(e.object().Object, "spec", "managementPolicies"); found {
		t.Error("the composite carries managementPolicies")
	}
	// A later update keeps the switch.
	e.push(e.key, intent(3, delivery.ProvisionUpdate, values(30)))
	e.tick()
	if a := e.object().GetAnnotations(); a[AnnotationWrapPhase] != WrapManaged || a[block.AnnotationRelation] != string(block.RelationWrapped) {
		t.Fatalf("a later update dropped the switch or the relation: %v", a)
	}
	// Managed already: the same switch again changes nothing.
	obj, err := e.dyn.Resource(objectGVR).Namespace("team-billing").Get(t.Context(), "web-deployment", metav1.GetOptions{})
	must(t, err)
	obj.SetAnnotations(map[string]string{AnnotationWrapPhase: WrapManaged})
	must(t, e.dyn.Tracker().Update(objectGVR, obj, "team-billing"))
	e.compose(obj)
	e.push(e.key, manage(4))
	e.tick()
	if e.object().GetAnnotations()[AnnotationIntentSeq] != "4" {
		t.Fatalf("a repeated switch was refused: %v", e.logs)
	}
}

func TestWrapSwitchRefusedUntilRenderMatches(t *testing.T) {
	cases := map[string]*unstructured.Unstructured{
		"WrapWouldChangeWorkload: managing it would change deployment-web.spec.replicas": composedObject(WrapObserve, deployment(3, "web:1"), deployment(2, "web:1")),
		"has not observed the wrapped workload yet":                                      composedObject(WrapObserve, deployment(3, "web:1"), nil),
		"the object is no wrapped workload": func() *unstructured.Unstructured {
			o := composedObject(WrapObserve, deployment(3, "web:1"), nil)
			o.SetAnnotations(nil)
			return o
		}(),
	}
	for want, obj := range cases {
		e := wrapEnv(t, obj)
		e.push(e.key, manage(2))
		e.tick()
		if e.object().GetAnnotations()[AnnotationWrapPhase] != "" || !e.logged(want) {
			t.Errorf("%s: switched %v, logs %v", want, e.object().GetAnnotations(), e.logs)
		}
	}
	// A failed read of the composed resource is retried.
	e := wrapEnv(t, composedObject(WrapObserve, deployment(3, "web:1"), deployment(3, "web:1")))
	e.dyn.PrependReactor("get", "objects", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, errors.New("boom") })
	e.push(e.key, manage(2))
	if err := e.runner.Tick(t.Context()); err == nil || e.lastSeq() != "1" {
		t.Fatalf("tick %v, state %q", err, e.lastSeq())
	}
}

func TestWrapOrphansOnDelete(t *testing.T) {
	e := wrapEnv(t, composedObject(WrapManaged, deployment(3, "web:1"), deployment(3, "web:1")))
	var opts metav1.DeleteOptions
	e.dyn.PrependReactor("delete", "postgresqlinstances", func(a k8stesting.Action) (bool, runtime.Object, error) {
		opts = a.(k8stesting.DeleteActionImpl).DeleteOptions
		return false, nil, nil
	})
	p := intent(2, delivery.ProvisionDelete, nil)
	p.Changes[0].Stateful, p.Changes[0].DeletionPolicy = false, delivery.DeletionDelete // a wrap is stateless
	p.PlanDigest = delivery.ProvisionPlanDigest([]delivery.ProvisionChange{p.Changes[0].ProvisionChange})
	e.push(e.key, p)
	e.tick()
	if opts.PropagationPolicy == nil || *opts.PropagationPolicy != metav1.DeletePropagationOrphan {
		t.Fatalf("delete %+v", opts)
	}
	// A failed read of the composed resources stops the delete.
	e2 := wrapEnv(t, composedObject(WrapManaged, deployment(3, "web:1"), deployment(3, "web:1")))
	e2.dyn.PrependReactor("get", "objects", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, errors.New("boom") })
	e2.push(e2.key, p)
	if err := e2.runner.Tick(t.Context()); err == nil || e2.object() == nil {
		t.Fatalf("tick %v", err)
	}
}

func TestWrapSkipsClusterScopedXRDs(t *testing.T) {
	cluster := xrd(t, "xrd-v2.yaml")
	cluster.SetName("clusterinstances.database.acme.io")
	_ = unstructured.SetNestedField(cluster.Object, "Cluster", "spec", "scope")
	e := newAdapterEnv(t, &cluster)
	e.tick() // a cluster-scoped XRD composes no wrap: it is never listed
	for _, a := range e.dyn.Actions() {
		if a.GetVerb() == "list" && a.GetResource().Resource != "compositeresourcedefinitions" && a.GetResource() != xrGVR {
			t.Errorf("listed %v", a.GetResource())
		}
	}
}
