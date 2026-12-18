/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package targetsnapshot

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"oras.land/oras-go/v2/content"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/declscope"
	core "github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/signing"
	"github.com/trianalab/pacto/v5/pkg/strictjson"
)

var payApp = core.DeclaredObject{Kind: core.KindApplication, Namespace: "payments", Name: "payments"}

// adoptionScheme also serves the three kinds that carry a declaration.
func adoptionScheme() *runtime.Scheme {
	s := newScheme()
	for _, k := range adoptionKinds {
		s.AddKnownTypeWithName(k.list.GroupVersion().WithKind(k.kind), &unstructured.Unstructured{})
		s.AddKnownTypeWithName(k.list, &unstructured.UnstructuredList{})
	}
	return s
}

func adoptionReader(objs ...client.Object) client.WithWatch {
	return fake.NewClientBuilder().WithScheme(adoptionScheme()).WithObjects(objs...).Build()
}

// declared is an object of kind in ns with annotations and labels.
func declared(kind, ns, name string, anns, lbls map[string]string) *unstructured.Unstructured {
	u := &unstructured.Unstructured{Object: map[string]any{}}
	for _, k := range adoptionKinds {
		if k.kind == kind {
			u.SetGroupVersionKind(k.list.GroupVersion().WithKind(kind))
		}
	}
	u.SetNamespace(ns)
	u.SetName(name)
	u.SetAnnotations(anns)
	u.SetLabels(lbls)
	return u
}

// at is a time on the publisher's test day.
func at(hhmm string) time.Time {
	t, _ := time.Parse(time.RFC3339, "2026-11-17T"+hhmm+":00Z")
	return t
}

// gatedApp is the payments Application declaring the gate by annotation at
// 09:00, rendered by plugin at reconciledAt with conds.
func gatedApp(plugin, reconciledAt string, conds ...map[string]any) unstructured.Unstructured {
	u := declared(core.KindApplication, "payments", "payments", map[string]string{core.AnnotationGate: "impact"}, nil)
	u.SetManagedFields([]metav1.ManagedFieldsEntry{{Manager: "kubectl", Operation: metav1.ManagedFieldsOperationUpdate, APIVersion: "argoproj.io/v1alpha1", FieldsType: "FieldsV1", Time: &metav1.Time{Time: at("09:00")},
		FieldsV1: metav1.NewFieldsV1(`{"f:metadata":{"f:annotations":{"f:pacto.trianalab.io/gate":{}}}}`)}})
	if plugin != "" {
		_ = unstructured.SetNestedField(u.Object, plugin, "spec", "source", "plugin", "name")
	}
	_ = unstructured.SetNestedField(u.Object, reconciledAt, "status", "reconciledAt")
	cs := make([]any, 0, len(conds))
	for _, c := range conds {
		cs = append(cs, c)
	}
	_ = unstructured.SetNestedSlice(u.Object, cs, "status", "conditions")
	return *u
}

func comparisonError(msg string) map[string]any {
	return map[string]any{"type": "ComparisonError", "message": msg}
}

// verdictEnv is a publisher whose last statement listed payApp at 09:30 and
// whose impact read answers v.
func verdictEnv(t *testing.T, v core.GateVerdict) *targetsEnv {
	e := newTargetsEnv(t, adoptionReader())
	e.p.listed = map[core.DeclaredObject]time.Time{payApp: at("09:30")}
	e.p.Verdict = func(context.Context, core.DeclaredObject) core.GateVerdict { return v }
	return e
}

func TestAdoptionsReadArgoVerdicts(t *testing.T) {
	helm := gatedApp("", "2026-11-17T09:45:00Z")
	_ = unstructured.SetNestedMap(helm.Object, map[string]any{"valueFiles": []any{"v.yaml"}}, "spec", "source", "helm")
	detected := gatedApp("", "2026-11-17T09:45:00Z")
	_ = unstructured.SetNestedField(detected.Object, "Directory", "status", "sourceType")
	cases := map[string]struct {
		app    unstructured.Unstructured
		gate   core.GateVerdict
		reason string
		code   refusal.Code
	}{
		"blocked":           {gatedApp(pactoPlugin, "2026-11-17T09:45:00Z", comparisonError("rpc error: pacto impact: BLOCKED (reason), exit 1")), core.GateVerdictBlocked, "blocked: GateFailed", ""},
		"unverified render": {gatedApp(pactoPlugin, "2026-11-17T09:45:00Z", comparisonError("pacto impact: UNVERIFIED (reason), exit 2")), core.GateVerdictUnverified, "unverified", ""},
		"error render":      {gatedApp(pactoPlugin, "2026-11-17T09:45:00Z", comparisonError("pacto impact: ERROR (reason), exit 1")), core.GateVerdictUnverified, "unverified", ""},
		"explicit helm":     {helm, core.GateVerdictUnverified, "unverified: GateNotReachable", refusal.GateNotReachable},
		"detected source":   {detected, core.GateVerdictUnverified, "unverified: GateNotReachable", refusal.GateNotReachable},
		"plugin and clear":  {gatedApp(pactoPlugin, "2026-11-17T09:45:00Z", map[string]any{"type": "OrphanedResourceWarning", "message": "x"}), core.GateVerdictClear, "clear", ""},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			e := verdictEnv(t, core.GateVerdictClear)
			a, ok := e.p.adoption(context.Background(), core.KindApplication, c.app, nil, "2026-11-17T10:00:00Z")
			if !ok || a.Gate != c.gate || a.GateReason != c.reason || a.ReconciledAt != "2026-11-17T09:45:00Z" {
				t.Fatalf("%+v", a)
			}
			if (a.Refusal == nil) != (c.code == "") || (a.Refusal != nil && a.Refusal.Code != c.code) {
				t.Fatalf("refusal %+v", a.Refusal)
			}
		})
	}
}

// TestAdoptionsArgoRenderBeforeDeclarationIsUnverified: a render before the
// annotation, before the first statement that listed the object, or with no
// managedFields time is never clear.
func TestAdoptionsArgoRenderBeforeDeclarationIsUnverified(t *testing.T) {
	noTime := gatedApp(pactoPlugin, "2026-11-17T09:45:00Z")
	noTime.SetManagedFields(nil)
	for name, app := range map[string]unstructured.Unstructured{
		"before the annotation": gatedApp(pactoPlugin, "2026-11-17T08:59:00Z"),
		"before the statement":  gatedApp(pactoPlugin, "2026-11-17T09:15:00Z"),
		"no managedFields":      noTime,
		"no reconcile":          gatedApp(pactoPlugin, ""),
	} {
		e := verdictEnv(t, core.GateVerdictClear)
		if a, _ := e.p.adoption(context.Background(), core.KindApplication, app, nil, "x"); a.Gate != core.GateVerdictUnverified {
			t.Errorf("%s: %+v", name, a)
		}
	}
	e := verdictEnv(t, core.GateVerdictClear)
	e.p.listed = nil
	if a, _ := e.p.adoption(context.Background(), core.KindApplication, gatedApp(pactoPlugin, "2026-11-17T09:45:00Z"), nil, "x"); a.Gate != core.GateVerdictUnverified {
		t.Errorf("never listed: %+v", a)
	}
}

func TestAdoptionsOtherPluginIsUnverified(t *testing.T) {
	e := verdictEnv(t, core.GateVerdictClear)
	for _, plugin := range []string{"", "argocd-vault-plugin"} {
		if a, _ := e.p.adoption(context.Background(), core.KindApplication, gatedApp(plugin, "2026-11-17T09:45:00Z"), nil, "x"); a.Gate != core.GateVerdictUnverified {
			t.Errorf("plugin %q: %+v", plugin, a)
		}
	}
}

// TestAdoptionsAllowUnverifiedNeverClear: PACTO_ALLOW_UNVERIFIED turns an
// unverified render into a success Argo CD shows with no error, so only the
// operator's own read makes clear; a nil read never does.
func TestAdoptionsAllowUnverifiedNeverClear(t *testing.T) {
	for _, v := range []core.GateVerdict{core.GateVerdictUnverified, core.GateVerdictBlocked} {
		e := verdictEnv(t, v)
		if a, _ := e.p.adoption(context.Background(), core.KindApplication, gatedApp(pactoPlugin, "2026-11-17T09:45:00Z"), nil, "x"); a.Gate != core.GateVerdictUnverified {
			t.Errorf("operator read %s: %+v", v, a)
		}
	}
	e := verdictEnv(t, core.GateVerdictClear)
	e.p.Verdict = nil
	if a, _ := e.p.adoption(context.Background(), core.KindApplication, gatedApp(pactoPlugin, "2026-11-17T09:45:00Z"), nil, "x"); a.Gate != core.GateVerdictUnverified {
		t.Errorf("no operator read: %+v", a)
	}
}

// TestAdoptionsReadTheFluxGate: a declared Flux object reads what the Flux
// gate last did, its refusal included; with no gate, or one that did not
// judge it, it reads unverified.
func TestAdoptionsReadTheFluxGate(t *testing.T) {
	e := newTargetsEnv(t, adoptionReader())
	ks := *declared(core.KindKustomization, "payments", "payments", map[string]string{core.AnnotationGate: "impact"}, nil)
	if a, _ := e.p.adoption(context.Background(), core.KindKustomization, ks, nil, "x"); a.Gate != core.GateVerdictUnverified {
		t.Fatalf("no gate: %+v", a)
	}
	owned := refusal.New(refusal.SourceOwnedByParent, "spec.suspend", "kustomize-controller owns spec.suspend")
	e.p.FluxGate = func(o core.DeclaredObject) (core.Adoption, bool) {
		return core.Adoption{Gate: core.GateVerdictBlocked, GateReason: "blocked: GateFailed", Refusal: owned}, o.Name == "payments"
	}
	if a, _ := e.p.adoption(context.Background(), core.KindKustomization, ks, nil, "x"); a.Gate != core.GateVerdictBlocked ||
		a.GateReason != "blocked: GateFailed" || a.Refusal != owned {
		t.Fatalf("gate: %+v", a)
	}
	other := *declared(core.KindHelmRelease, "payments", "orders", map[string]string{core.AnnotationGate: "impact"}, nil)
	if a, _ := e.p.adoption(context.Background(), core.KindHelmRelease, other, nil, "x"); a.Gate != core.GateVerdictUnverified {
		t.Fatalf("not judged: %+v", a)
	}
}

// pushedAdoptions reads the published adoptions statement back, strictly,
// and returns it with its JSON payload.
func (e *targetsEnv) pushedAdoptions(t *testing.T) (core.TargetAdoptions, string) {
	t.Helper()
	ctx := context.Background()
	desc, err := e.p.Repo.Resolve(ctx, core.TargetAdoptionsTagPrefix+snapCluster)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := content.FetchAll(ctx, e.p.Repo, desc)
	var m ocispec.Manifest
	_ = json.Unmarshal(raw, &m)
	if m.ArtifactType != core.TargetAdoptionsArtifactType || len(m.Layers) != 1 {
		t.Fatalf("manifest %s", raw)
	}
	bundle, _ := content.FetchAll(ctx, e.p.Repo, m.Layers[0])
	if _, err := (signing.Policy{Key: e.key.Public()}).Verify(bundle, nil); err != nil {
		t.Fatalf("signature: %v", err)
	}
	if _, _, err := core.OpenTargetAdoptions(bundle, nil, signing.OpenKey); err != nil {
		t.Fatalf("the statement does not open: %v", err)
	}
	var env struct {
		DSSEEnvelope struct {
			Payload []byte `json:"payload"`
		} `json:"dsseEnvelope"`
	}
	_ = json.Unmarshal(bundle, &env)
	var st core.TargetAdoptionsStatement
	if err := strictjson.Unmarshal(env.DSSEEnvelope.Payload, &st); err != nil {
		t.Fatal(err)
	}
	if st.PredicateType != core.TargetAdoptionsPredicate || st.Predicate.Check() != nil {
		t.Fatalf("statement %+v", st)
	}
	return st.Predicate, string(env.DSSEEnvelope.Payload)
}

// TestEveryWrittenGateReasonOpens: every gate reason the operator writes,
// the gate's removal included, opens in a signed adoptions statement
// through OpenTargetAdoptions.
func TestEveryWrittenGateReasonOpens(t *testing.T) {
	helm := gatedApp("", "2026-11-17T09:45:00Z")
	_ = unstructured.SetNestedMap(helm.Object, map[string]any{"valueFiles": []any{"v.yaml"}}, "spec", "source", "helm")
	removed := gatedApp(pactoPlugin, "2026-11-17T09:45:00Z")
	removed.SetAnnotations(map[string]string{core.AnnotationGateRefreshed: "impact:clear"})
	ks := *declared(core.KindKustomization, "payments", "payments", map[string]string{core.AnnotationGate: "impact"}, nil)
	cases := map[string]struct {
		kind string
		u    unstructured.Unstructured
	}{
		"blocked: GateFailed":          {core.KindApplication, gatedApp(pactoPlugin, "2026-11-17T09:45:00Z", comparisonError("pacto impact: BLOCKED (reason), exit 1"))},
		"unverified":                   {core.KindKustomization, ks},
		"unverified: GateNotReachable": {core.KindApplication, helm},
		"clear":                        {core.KindApplication, gatedApp(pactoPlugin, "2026-11-17T09:45:00Z")},
		"unverified: GateRemoved":      {core.KindApplication, removed},
	}
	e := verdictEnv(t, core.GateVerdictClear)
	asOf := "2026-11-17T10:00:00Z"
	for want, c := range cases {
		a, ok := e.p.adoption(context.Background(), c.kind, c.u, nil, asOf)
		if !ok || a.GateReason != want {
			t.Fatalf("want %q: %+v", want, a)
		}
		st := core.NewTargetAdoptionsStatement(core.TargetAdoptions{Cluster: snapCluster, AsOf: asOf, Adoptions: []core.Adoption{a},
			Sources: []core.SnapshotSource{{Kind: core.SourceKindKubernetesAdoptions, AsOf: asOf, Completeness: fleet.CompletenessComplete}}})
		bundle, err := core.SignTargetAdoptions(context.Background(), e.p.Signer, st)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := core.OpenTargetAdoptions(bundle, nil, signing.OpenKey); err != nil {
			t.Errorf("%q does not open: %v", want, err)
		}
	}
}

func TestSnapshotAdoptionsCarryNoConditionText(t *testing.T) {
	app := gatedApp(pactoPlugin, "2026-11-17T09:45:00Z", comparisonError("pacto impact: BLOCKED consumer orders on cluster eu-prod breaks at oci://reg/orders:2, exit 1"))
	e := newTargetsEnv(t, adoptionReader(&app))
	if err := e.p.publishAdoptions(context.Background()); err != nil {
		t.Fatal(err)
	}
	a, raw := e.pushedAdoptions(t)
	if len(a.Adoptions) != 1 || a.Adoptions[0].Gate != core.GateVerdictBlocked {
		t.Fatalf("%+v", a)
	}
	for _, leak := range []string{"orders", "eu-prod", "oci://reg"} {
		if strings.Contains(raw, leak) {
			t.Errorf("statement carries %q", leak)
		}
	}
}

func TestAdoptionsSelectorDeclaresGate(t *testing.T) {
	ns := &unstructured.Unstructured{}
	ns.SetGroupVersionKind(schema.GroupVersionKind{Version: "v1", Kind: "Namespace"})
	ns.SetName("platform")
	ns.SetLabels(map[string]string{"pacto.trianalab.io/gated": "true"})
	objs := []client.Object{ns,
		declared(core.KindApplication, "web", "web", nil, map[string]string{"team": "web"}),
		declared(core.KindKustomization, "platform", "infra", nil, nil),
		declared(core.KindHelmRelease, "web", "undeclared", nil, nil),
		declared(core.KindApplication, "web", "bad", map[string]string{core.AnnotationGate: "yes"}, nil),
	}
	e := newTargetsEnv(t, adoptionReader(objs...))
	e.p.Scope, _ = declscope.Parse("team=web", "pacto.trianalab.io/gated=true")
	a := e.p.adoptions(context.Background(), at("10:00"))
	got := map[string]core.DeclaredBy{}
	for _, ad := range a.Adoptions {
		got[ad.Object.Kind+"/"+ad.Object.Name] = ad.DeclaredBy
		if ad.Step != core.AdoptionGate || ad.Gate != core.GateVerdictUnverified {
			t.Errorf("%+v", ad)
		}
	}
	want := map[string]core.DeclaredBy{"Application/web": core.DeclaredBySelector, "Kustomization/infra": core.DeclaredByNamespace,
		"Application/bad": core.DeclaredByAnnotation}
	if len(got) != len(want) || a.Sources[0].Completeness != fleet.CompletenessComplete {
		t.Fatalf("got %v, section %+v", got, a.Sources[0])
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s declared by %q, want %q", k, got[k], v)
		}
	}
	if a.Adoptions[0].Object.Name != "bad" || a.Adoptions[0].Refusal == nil || a.Adoptions[0].Refusal.Code != refusal.AdoptionDeclarationInvalid {
		t.Errorf("first (sorted) entry %+v", a.Adoptions[0])
	}
}

func TestAdoptionsSkipsUnservedKinds(t *testing.T) {
	c := interceptor.NewClient(fakeReader(), interceptor.Funcs{
		List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
			gvk := list.GetObjectKind().GroupVersionKind()
			return &meta.NoKindMatchError{GroupKind: gvk.GroupKind(), SearchedVersions: []string{gvk.Version}}
		}})
	e := newTargetsEnv(t, c)
	a := e.p.adoptions(context.Background(), at("10:00"))
	sec := a.Sources[0]
	if len(a.Adoptions) != 0 || sec.Completeness != fleet.CompletenessComplete || len(sec.Limitations) != 3 {
		t.Fatalf("%+v", a)
	}
	for _, l := range sec.Limitations {
		if l.Code != core.LimitationAdoptionKindNotServed {
			t.Errorf("%+v", l)
		}
	}
}

// TestAdoptionsReadFailuresArePartial: a list that fails, a namespace list
// the selector needs and a scoped operator each leave the section partial.
func TestAdoptionsReadFailuresArePartial(t *testing.T) {
	c := interceptor.NewClient(adoptionReader(), interceptor.Funcs{
		List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
			if k := kindOf(list); k == "Application" || k == "Namespace" {
				return errors.New("forbidden: secret detail")
			}
			return c.List(ctx, list, opts...)
		}})
	e := newTargetsEnv(t, c)
	e.p.Scope, _ = declscope.Parse("", "gated=true")
	a := e.p.adoptions(context.Background(), at("10:00"))
	if sec := a.Sources[0]; sec.Completeness != fleet.CompletenessPartial || len(sec.Limitations) != 2 {
		t.Fatalf("%+v", sec)
	}
	e = newTargetsEnv(t, adoptionReader())
	e.p.Namespaces = []string{"web"}
	a = e.p.adoptions(context.Background(), at("10:00"))
	if sec := a.Sources[0]; sec.Completeness != fleet.CompletenessPartial || sec.Limitations[0].Code != fleet.LimitationTargetSnapshotScoped {
		t.Fatalf("%+v", sec)
	}
}

func TestPublisherPushesAdoptionsOnTheirOwnTag(t *testing.T) {
	app := gatedApp(pactoPlugin, "2026-11-17T09:45:00Z")
	e := newTargetsEnv(t, adoptionReader(&app))
	e.p.attempt(context.Background())
	snap, _ := e.pushed(t)
	if snap.Cluster != snapCluster {
		t.Fatalf("%+v", snap)
	}
	a, _ := e.pushedAdoptions(t)
	if len(a.Adoptions) != 1 || a.Adoptions[0].Object != payApp || a.Adoptions[0].Step != core.AdoptionGate || a.Cluster != snapCluster {
		t.Fatalf("%+v", a)
	}
	if e.p.listed[payApp] != at("10:00") {
		t.Fatalf("listed %v", e.p.listed)
	}
	// A later push keeps the first listing time; a gone object is forgotten.
	e.p.Now = func() time.Time { return at("10:05") }
	if err := e.p.publishAdoptions(context.Background()); err != nil || e.p.listed[payApp] != at("10:00") {
		t.Fatalf("%v %v", err, e.p.listed)
	}
	tags, _, _ := deliveryrecord.ListTargetSnapshotTags(context.Background(), e.p.Repo)
	if len(tags) != 1 || tags[0] != "cluster-"+snapCluster {
		t.Fatalf("cluster tags %v", tags)
	}
}

func TestPublisherAdoptionsFailuresAreLogged(t *testing.T) {
	e := newTargetsEnv(t, adoptionReader())
	e.p.Signer = failingSigner{}
	if err := e.p.publishAdoptions(context.Background()); err == nil {
		t.Fatal("published with a failing signer")
	}
	e.p.Signer = edSigner(e.key)
	e.p.ClusterID = "not a tag"
	e.p.attempt(context.Background())
	if !strings.Contains(e.logged(), "adoptions statement not published") {
		t.Fatalf("logs: %s", e.logged())
	}
}

func TestFieldTimeReadsOnlyTheNamedKeys(t *testing.T) {
	entries := []metav1.ManagedFieldsEntry{
		{Time: &metav1.Time{Time: at("08:00")}, FieldsV1: metav1.NewFieldsV1(`{"f:metadata":{"f:labels":{"f:team":{}}}}`)},
		{Time: &metav1.Time{Time: at("09:00")}, FieldsV1: metav1.NewFieldsV1(`{"f:metadata":{"f:labels":{"f:other":{}}}}`)},
		{Time: &metav1.Time{Time: at("11:00")}, FieldsV1: metav1.NewFieldsV1(`not json`)},
		{FieldsV1: metav1.NewFieldsV1(`{"f:metadata":{"f:labels":{"f:team":{}}}}`)},
		{Time: &metav1.Time{Time: at("12:00")}},
	}
	if got := fieldTime(entries, "labels", []string{"team"}); !got.Equal(at("08:00")) {
		t.Fatal(got)
	}
	if got := fieldTime(entries, "annotations", []string{"team"}); !got.IsZero() {
		t.Fatal(got)
	}
}

// TestAdoptionsRefreshArgoOncePerGateValue: when an Application's gate
// annotation changes, the operator patches one hard refresh on the live
// object, keyed on its gate mark, and never again for the same mark: not
// after Argo CD drops the refresh, nor when a parent that self-heals applies
// the Git manifest again. Removing the gate refreshes once more and drops
// the mark; an Application that never declared the gate is never patched,
// and neither is any under profile observe (no Refresher). A patch that
// fails is logged and asked again at the next cycle.
func TestAdoptionsRefreshArgoOncePerGateValue(t *testing.T) {
	gated := declared(core.KindApplication, "payments", "payments", map[string]string{core.AnnotationGate: "impact"}, nil)
	plain := declared(core.KindApplication, "payments", "other", nil, nil)
	c := adoptionReader(gated, plain)
	var patches []string
	fail := false
	e := newTargetsEnv(t, c)
	e.p.Refresher = interceptor.NewClient(c, interceptor.Funcs{
		Patch: func(ctx context.Context, w client.WithWatch, obj client.Object, p client.Patch, opts ...client.PatchOption) error {
			if fail {
				return errors.New("forbidden")
			}
			body, _ := p.Data(obj)
			patches = append(patches, obj.GetName()+" "+string(body))
			return w.Patch(ctx, obj, p, opts...)
		}})
	live := func() *unstructured.Unstructured {
		u := declared(core.KindApplication, "payments", "payments", nil, nil)
		if err := c.Get(context.Background(), client.ObjectKeyFromObject(u), u); err != nil {
			t.Fatal(err)
		}
		return u
	}
	edit := func(f func(map[string]string)) {
		u := live()
		anns := u.GetAnnotations()
		if anns == nil {
			anns = map[string]string{}
		}
		f(anns)
		u.SetAnnotations(anns)
		if err := c.Update(context.Background(), u); err != nil {
			t.Fatal(err)
		}
	}
	cycle := func() {
		if err := e.p.publishAdoptions(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	fail = true
	cycle()
	if len(patches) != 0 || !strings.Contains(e.logged(), "could not ask Argo CD to refresh") {
		t.Fatalf("a failed patch: %v %s", patches, e.logged())
	}
	fail = false
	cycle()
	want := `payments {"metadata":{"annotations":{"argocd.argoproj.io/refresh":"hard","pacto.trianalab.io/gate-refreshed":"impact"}}}`
	if len(patches) != 1 || patches[0] != want {
		t.Fatalf("patches %v", patches)
	}
	// Argo CD refreshes and drops its annotation; a parent self-heals with
	// the Git manifest, which carries the gate and neither annotation.
	edit(func(anns map[string]string) {
		delete(anns, core.AnnotationArgoRefresh)
		anns[core.AnnotationGate] = "impact"
	})
	cycle()
	cycle()
	if len(patches) != 1 {
		t.Fatalf("refreshed twice for the same gate value: %v", patches)
	}
	edit(func(anns map[string]string) { delete(anns, core.AnnotationGate) })
	// SEC-C-019: the removal is recorded in the signed statement, never a
	// silent pass, then the object reads observe as any other.
	wantGateRemovedOnce(t, e.p, cycle)
	if len(patches) != 2 || patches[1] != `payments {"metadata":{"annotations":{"argocd.argoproj.io/refresh":"hard","pacto.trianalab.io/gate-refreshed":null}}}` {
		t.Fatalf("patches %v", patches)
	}
	if _, marked := live().GetAnnotations()[core.AnnotationGateRefreshed]; marked {
		t.Fatal("the mark outlived the gate")
	}
	e.p.Refresher = nil
	edit(func(anns map[string]string) { anns[core.AnnotationGate] = "impact" })
	cycle()
	if len(patches) != 2 {
		t.Fatalf("patched under observe: %v", patches)
	}
}

// wantGateRemovedOnce: the cycle that sees the gate removed records it in
// the statement, never a silent pass; the next one reads observe as any
// other object (SEC-C-019).
func wantGateRemovedOnce(t *testing.T, p *TargetPublisher, cycle func()) {
	t.Helper()
	removed := p.adoptions(context.Background(), at("10:00")).Adoptions
	if !slices.ContainsFunc(removed, func(a core.Adoption) bool {
		return a.Object.Name == "payments" && a.Step == core.AdoptionObserve && a.GateReason == "unverified: GateRemoved" && a.Refusal.Code == refusal.GateRemoved
	}) {
		t.Fatalf("the gate's removal is not recorded: %+v", removed)
	}
	cycle()
	if again := p.adoptions(context.Background(), at("10:00")).Adoptions; slices.ContainsFunc(again, func(a core.Adoption) bool { return a.Object.Name == "payments" }) {
		t.Fatalf("the removal is recorded once: %+v", again)
	}
}

// TestAdoptionsRefreshArgoWhenTheGateChangesWithoutTheAnnotation: whatever
// changes whether the plugin gates an Application asks Argo CD to drop its
// cached render, not only the gate annotation: the namespace selector
// starting to match, the operator's verdict changing and the selector no
// longer matching each patch one hard refresh, while an annotation added and
// removed under a namespace that still gates it changes nothing. The refresh
// follows the push of the statement that lists the change, so the render it
// triggers never reads the earlier statement; a push that fails asks nothing.
func TestAdoptionsRefreshArgoWhenTheGateChangesWithoutTheAnnotation(t *testing.T) {
	nsObj := &unstructured.Unstructured{}
	nsObj.SetGroupVersionKind(schema.GroupVersionKind{Version: "v1", Kind: "Namespace"})
	nsObj.SetName(payApp.Namespace)
	app := declared(core.KindApplication, payApp.Namespace, payApp.Name, nil, nil)
	c := adoptionReader(nsObj, app)
	scope, err := declscope.Parse("", "gated=true")
	if err != nil {
		t.Fatal(err)
	}
	e := newTargetsEnv(t, c)
	verdict := core.GateVerdictClear
	e.p.Scope = scope
	e.p.Verdict = func(context.Context, core.DeclaredObject) core.GateVerdict { return verdict }
	var patches []string
	e.p.Refresher = interceptor.NewClient(c, refreshAfterPush(t, e, &patches))
	update := func(obj *unstructured.Unstructured, f func(*unstructured.Unstructured)) {
		t.Helper()
		if err := c.Get(context.Background(), client.ObjectKeyFromObject(obj), obj); err != nil {
			t.Fatal(err)
		}
		f(obj)
		if err := c.Update(context.Background(), obj); err != nil {
			t.Fatal(err)
		}
	}
	annotate := func(set bool) {
		update(app, func(u *unstructured.Unstructured) {
			anns := u.GetAnnotations()
			if anns == nil {
				anns = map[string]string{}
			}
			delete(anns, core.AnnotationArgoRefresh) // Argo CD consumed the refresh
			if set {
				anns[core.AnnotationGate] = core.DeclaredGateImpact
			} else {
				delete(anns, core.AnnotationGate)
			}
			u.SetAnnotations(anns)
		})
	}
	label := func(on bool) {
		update(nsObj, func(u *unstructured.Unstructured) {
			if on {
				u.SetLabels(map[string]string{"gated": "true"})
			} else {
				u.SetLabels(nil)
			}
		})
	}
	cycle := func() {
		t.Helper()
		if err := e.p.publishAdoptions(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	want := func(n int, last string) {
		t.Helper()
		if len(patches) != n || last != "" && patches[n-1] != last {
			t.Fatalf("want %d patches, the last %s: %v", n, last, patches)
		}
	}
	refresh := func(mark string) string {
		return `{"metadata":{"annotations":{"argocd.argoproj.io/refresh":"hard","pacto.trianalab.io/gate-refreshed":` + mark + `}}}`
	}

	cycle()
	want(0, "")
	label(true)
	e.reg.fault = func(*http.Request) int { return http.StatusServiceUnavailable }
	if err := e.p.publishAdoptions(context.Background()); err == nil {
		t.Fatal("published to a registry that is down")
	}
	want(0, "")
	e.reg.fault = nil
	cycle()
	want(1, refresh(`"impact:clear"`))
	// The annotation comes and goes while the namespace still gates payments:
	// the plugin gates it all along, so its render stands.
	annotate(true)
	cycle()
	annotate(false)
	cycle()
	want(1, "")
	verdict = core.GateVerdictBlocked
	cycle()
	cycle()
	want(2, refresh(`"impact:blocked"`))
	label(false)
	annotate(false)
	wantGateRemovedOnce(t, e.p, cycle)
	want(3, refresh("null"))
}

// refreshAfterPush records each refresh patch in patches and fails t when a
// refresh for a gate comes before the pushed statement lists the gate: the
// statement is out before Argo CD is asked to render again.
func refreshAfterPush(t *testing.T, e *targetsEnv, patches *[]string) interceptor.Funcs {
	return interceptor.Funcs{Patch: func(ctx context.Context, w client.WithWatch, obj client.Object, p client.Patch, opts ...client.PatchOption) error {
		body, _ := p.Data(obj)
		var doc map[string]map[string]map[string]any
		_ = json.Unmarshal(body, &doc)
		if mark, _ := doc["metadata"]["annotations"][core.AnnotationGateRefreshed].(string); mark != "" {
			a, _ := e.pushedAdoptions(t)
			if !slices.ContainsFunc(a.Adoptions, func(ad core.Adoption) bool { return ad.Object == payApp && ad.Step == core.AdoptionGate }) {
				t.Errorf("refresh for mark %q before the statement listed the gate: %+v", mark, a.Adoptions)
			}
		}
		*patches = append(*patches, string(body))
		return w.Patch(ctx, obj, p, opts...)
	}}
}

func TestGateMark(t *testing.T) {
	for _, c := range []struct {
		step    core.AdoptionStep
		verdict core.GateVerdict
		want    string
	}{
		{core.AdoptionObserve, core.GateVerdictClear, ""},
		{core.AdoptionGate, "", "impact"},
		{core.AdoptionGate, core.GateVerdictUnverified, "impact:unverified"},
		{core.AdoptionOCI, core.GateVerdictBlocked, "oci:blocked"},
	} {
		if got := gateMark(c.step, c.verdict); got != c.want {
			t.Errorf("gateMark(%s, %s) = %q, want %q", c.step, c.verdict, got, c.want)
		}
	}
}
