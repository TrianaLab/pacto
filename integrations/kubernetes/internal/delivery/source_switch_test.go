/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

const (
	switchStageUID = types.UID("stage-uid")
	switchGit      = "https://git.example/payments.git"
	switchOCI      = "oci://reg.example/apps/payments-deploy"
)

var (
	switchFrom = delivery.SourceRef{Kind: "git", URL: switchGit, Revision: "main", Path: "deploy"}
	switchTo   = delivery.SourceRef{Kind: "oci", URL: switchOCI, Revision: dB, Path: "."}
)

// switchWorld is the prod Stage applying through the declared object of
// kind, applying from Git (or switched already), and the private state
// recording the source it returns to.
type switchWorld struct {
	*env
	envs  *EnvironmentReconciler
	stage *dv1.Stage
	obj   *unstructured.Unstructured
	rec   recordedSource
}

func newSwitchWorld(t *testing.T, kind string, switched bool, mutate func(w *switchWorld)) *switchWorld {
	t.Helper()
	w := &switchWorld{stage: stageObj("")}
	w.stage.UID = switchStageUID
	w.stage.Status.Level = delivery.LevelObserve
	o := delivery.DeclaredObject{Kind: kind, Namespace: ns, Name: "payments"}
	switch kind {
	case delivery.KindApplication:
		w.stage.Spec.ApplyRef = delivery.ApplyRef{Kind: delivery.ApplierArgoCD, Name: "payments"}
		w.obj = application(ns, "payments", nil)
		_ = unstructured.SetNestedMap(w.obj.Object, map[string]any{"repoURL": switchGit, "targetRevision": "main", "path": "deploy"}, "spec", "source")
		_ = unstructured.SetNestedField(w.obj.Object, "abc123", "status", "sync", "revision")
	default:
		w.stage.Spec.ApplyRef = delivery.ApplyRef{Kind: delivery.ApplierFlux, Name: "payments-prod"}
		w.obj = &unstructured.Unstructured{Object: map[string]any{"metadata": map[string]any{"namespace": ns, "name": "payments"},
			"spec": map[string]any{"interval": "1m", "path": "./deploy", "sourceRef": map[string]any{"kind": "GitRepository", "name": "payments"}}}}
		w.obj.SetGroupVersionKind(fluxGVK(kind))
		if kind == delivery.KindHelmRelease {
			w.obj.Object["spec"] = map[string]any{"chart": map[string]any{"spec": map[string]any{"chart": "./chart",
				"sourceRef": map[string]any{"kind": "GitRepository", "name": "payments"}}}}
		}
	}
	w.rec = recordedSource{Stage: switchStageUID, Object: o, Source: switchFrom, Spec: restoreSpec(kind, w.obj)}
	if switched {
		w.obj.SetLabels(map[string]string{delivery.ApplyRefLabel: w.stage.Name})
		switch kind {
		case delivery.KindApplication:
			_ = unstructured.SetNestedMap(w.obj.Object, map[string]any{"repoURL": switchOCI, "targetRevision": dB, "path": "."}, "spec", "source")
		case delivery.KindKustomization:
			_ = unstructured.SetNestedMap(w.obj.Object, map[string]any{"kind": "OCIRepository", "name": "payments-prod"}, "spec", "sourceRef")
			_ = unstructured.SetNestedField(w.obj.Object, "./", "spec", "path")
		}
	} else {
		w.obj.SetAnnotations(map[string]string{delivery.AnnotationDelivery: delivery.DeliveryOCI})
	}
	if mutate != nil {
		mutate(w)
	}
	b, _ := json.Marshal(managedState{Sources: []recordedSource{w.rec}})
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: deliveryNS, Name: delivery.PlacementsConfigMap}, Data: map[string]string{stateKey: string(b)}}
	w.env = newEnv(t, w.stage, w.obj, cm, pactoObj("payments", "payments", c1, "Compliant", 2))
	w.envs = &EnvironmentReconciler{Client: w.c, APIReader: w.c, Namespace: deliveryNS, Now: func() time.Time { return w.now }}
	w.op.Environments = w.envs
	return w
}

// raise creates the adopt (or release) of the world's Stage, raised by the
// promoter.
func (w *switchWorld) raise(typ string, src delivery.SourceSwitch) *dv1.Operation {
	w.t.Helper()
	op := opObj("s1", typ, "", dB, promoterSA)
	if typ == delivery.TypeRelease {
		op.Spec.Params.From = dB
	}
	op.Spec.Facet, op.Spec.Source = delivery.FacetSource, &src
	op.Spec.IntentDigest = delivery.IntentDigest(op.Spec, w.stage.Spec)
	w.create(op)
	return op
}

// live is the declared object as the cluster holds it.
func (w *switchWorld) live() *unstructured.Unstructured {
	w.t.Helper()
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(w.obj.GroupVersionKind())
	if err := w.c.Get(context.Background(), client.ObjectKeyFromObject(w.obj), u); err != nil {
		w.t.Fatal(err)
	}
	return u
}

// sources is what the private state records now.
func (w *switchWorld) sources() []recordedSource {
	w.t.Helper()
	s, err := w.envs.store().readState(context.Background())
	if err != nil {
		w.t.Fatal(err)
	}
	return s.Sources
}

// heldThenApproved drives the operation to the person's question, then
// approves it as one.
func (w *switchWorld) heldThenApproved(name string) *dv1.Operation {
	w.t.Helper()
	o := w.drive(name)
	if o.Status.Phase != delivery.PhaseHeld || !strings.Contains(o.Status.Question, "The applier keeps applying") {
		w.t.Fatalf("want held for a person, got %s %s: %s", o.Status.Phase, o.Status.Reason, o.Status.Message)
	}
	w.approve(o, "ap-"+name, "alice@example.com", delivery.Approve)
	return w.drive(name)
}

// wantArgoSwitched: the Application applies the bundle, carries the Stage's
// apply-ref label and is asked to refresh.
func wantArgoSwitched(t *testing.T, app *unstructured.Unstructured) {
	t.Helper()
	src, _, _ := unstructured.NestedStringMap(app.Object, "spec", "source")
	if !reflect.DeepEqual(src, map[string]string{"repoURL": switchOCI, "targetRevision": dB, "path": "."}) ||
		app.GetLabels()[delivery.ApplyRefLabel] != "payments-prod" || app.GetAnnotations()["argocd.argoproj.io/refresh"] != "normal" {
		t.Fatalf("application %v", app.Object)
	}
}

// wantSwitchPointer: the OCIRepository Pacto created points at the bundle
// digest, unsuspended, labelled for the Stage and managed by Pacto.
func wantSwitchPointer(t *testing.T, ptr *unstructured.Unstructured) {
	t.Helper()
	url, _, _ := unstructured.NestedString(ptr.Object, "spec", "url")
	digest, _, _ := unstructured.NestedString(ptr.Object, "spec", "ref", "digest")
	_, suspended, _ := unstructured.NestedBool(ptr.Object, "spec", "suspend")
	if url != switchOCI || digest != dB || suspended || ptr.GetLabels()[delivery.ApplyRefLabel] != "payments-prod" ||
		ptr.GetLabels()[delivery.ManagedLabel] != delivery.ManagedBy {
		t.Fatalf("pointer %v", ptr.Object)
	}
}

func TestApprovedAdoptSwitchesArgoSourceAndLabels(t *testing.T) {
	w := newSwitchWorld(t, delivery.KindApplication, false, nil)
	w.raise(delivery.TypeAdopt, delivery.SourceSwitch{From: switchFrom, To: switchTo})
	o := w.heldThenApproved("s1")
	if o.Status.Phase != delivery.PhaseRunning || !o.Status.Applied || !strings.Contains(o.Status.Message, "has not synced") {
		t.Fatalf("want running and switched, got %s applied=%v %s", o.Status.Phase, o.Status.Applied, o.Status.Message)
	}
	app := w.live()
	wantArgoSwitched(t, app)
	if s := w.getStage(); s.Status.Pointer != dB || s.Status.LastOp != "uid-s1" || s.Status.Locks[delivery.FacetSource] != "uid-s1" {
		t.Fatalf("stage %+v", s.Status)
	}
	// Argo CD applies the bundle: the adopt concludes, and the next version
	// is a normal promote from the digest the Stage now runs.
	_ = unstructured.SetNestedField(app.Object, dB, "status", "sync", "revision")
	_ = unstructured.SetNestedField(app.Object, "Synced", "status", "sync", "status")
	_ = unstructured.SetNestedField(app.Object, "Healthy", "status", "health", "status")
	if err := w.c.Update(context.Background(), app); err != nil {
		t.Fatal(err)
	}
	o = w.drive("s1")
	wantOutcome(t, o, delivery.Succeeded, "Adopted")
	s := w.getStage()
	if s.Status.Pointer != dB || len(s.Status.Locks) != 0 {
		t.Fatalf("stage after %+v", s.Status)
	}
	promote := opObj("p1", delivery.TypePromote, dB, dC, bot)
	if why, err := w.op.pointerRefusal(context.Background(), promote, s); why != "" || err != nil {
		t.Fatalf("the next promote %q %v", why, err)
	}
	// The source recorded at adopt time stays: it is what a release returns to.
	if got := w.sources(); len(got) != 1 || got[0].Source != switchFrom {
		t.Fatalf("sources %+v", got)
	}
}

func TestAdoptWithoutPersonNeverExecutes(t *testing.T) {
	w := newSwitchWorld(t, delivery.KindApplication, false, func(w *switchWorld) { w.stage.Status.Level = delivery.LevelAutonomous })
	op := w.raise(delivery.TypeAdopt, delivery.SourceSwitch{From: switchFrom, To: switchTo})
	o := w.drive("s1")
	if o.Status.Phase != delivery.PhaseHeld {
		t.Fatalf("an autonomous Stage still asks: %s %s", o.Status.Phase, o.Status.Message)
	}
	// An agent's approval and the promoter's own never count.
	w.approveAs(op, "ap-agent", "bot", []string{"pacto:agents"}, delivery.Approve)
	w.approveAs(op, "ap-promoter", promoterSA, nil, delivery.Approve)
	o = w.drive("s1")
	if o.Status.Phase != delivery.PhaseHeld || o.Status.Applied {
		t.Fatalf("want still held, got %s applied=%v %s", o.Status.Phase, o.Status.Applied, o.Status.Message)
	}
	if src, _, _ := unstructured.NestedString(w.live().Object, "spec", "source", "repoURL"); src != switchGit || w.live().GetLabels() != nil {
		t.Fatalf("the Application was switched: %v", w.live().Object)
	}
}

func TestApprovedAdoptCreatesPointerAndRepointsKustomization(t *testing.T) {
	w := newSwitchWorld(t, delivery.KindKustomization, false, nil)
	// The pass keeps the service's deploy input, which names no environment
	// or namespace: the pointer takes the Stage's.
	w.envs.adopted.keep(w.stage, nil, &delivery.FluxApplierInput{Service: "payments",
		URL: "oci://stale/repo", Publisher: delivery.PublisherIdentity{Issuer: "https://issuer", Subject: "ci@acme"}})
	to := delivery.SourceRef{Kind: "oci", URL: switchOCI, Revision: dB, Path: "./"}
	w.raise(delivery.TypeAdopt, delivery.SourceSwitch{From: switchFrom, To: to})
	o := w.heldThenApproved("s1")
	if o.Status.Phase != delivery.PhaseRunning || !o.Status.Applied {
		t.Fatalf("want running and switched, got %s %s", o.Status.Phase, o.Status.Message)
	}
	ptr := &unstructured.Unstructured{}
	ptr.SetGroupVersionKind(gvkOCIRepository)
	if err := w.c.Get(context.Background(), client.ObjectKey{Namespace: ns, Name: "payments-prod"}, ptr); err != nil {
		t.Fatal(err)
	}
	wantSwitchPointer(t, ptr)
	ks := w.live()
	ref, _, _ := unstructured.NestedStringMap(ks.Object, "spec", "sourceRef")
	path, _, _ := unstructured.NestedString(ks.Object, "spec", "path")
	if !reflect.DeepEqual(ref, map[string]string{"kind": "OCIRepository", "name": "payments-prod"}) || path != "./" ||
		ks.GetLabels()[delivery.ApplyRefLabel] != "payments-prod" {
		t.Fatalf("kustomization %v", ks.Object)
	}
	if got := w.sources(); len(got) != 1 || got[0].Pointer != ptr.GetUID() {
		t.Fatalf("sources %+v", got)
	}
	// Flux fetches and applies the bundle: the adopt concludes.
	_ = unstructured.SetNestedField(ptr.Object, "latest@"+dB, "status", "artifact", "revision")
	if err := w.c.Update(context.Background(), ptr); err != nil {
		t.Fatal(err)
	}
	_ = unstructured.SetNestedSlice(ks.Object, []any{map[string]any{"type": conditionReady, "status": statusTrue, "reason": "ReconciliationSucceeded"}}, "status", "conditions")
	_ = unstructured.SetNestedField(ks.Object, "latest@"+dB, "status", "lastAppliedRevision")
	if err := w.c.Update(context.Background(), ks); err != nil {
		t.Fatal(err)
	}
	wantOutcome(t, w.drive("s1"), delivery.Succeeded, "Adopted")
}

func TestApprovedAdoptPointerCarriesTrustedRoot(t *testing.T) {
	w := newSwitchWorld(t, delivery.KindHelmRelease, false, nil)
	w.envs.TrustedRoot = []byte(`{"root":true}`)
	w.envs.adopted.keep(w.stage, nil, &delivery.FluxApplierInput{Service: "payments", Environment: "prod", Namespace: ns, Chart: true,
		Publisher: delivery.PublisherIdentity{Issuer: "https://issuer", Subject: "ci@acme"}})
	op := w.raise(delivery.TypeAdopt, delivery.SourceSwitch{From: switchFrom, To: switchTo})
	if why, err := w.envs.switchSource(context.Background(), op, w.stage); why != "" || err != nil {
		t.Fatalf("switch %q %v", why, err)
	}
	sec := &corev1.Secret{}
	if err := w.c.Get(context.Background(), client.ObjectKey{Namespace: ns, Name: delivery.TrustedRootSecretName}, sec); err != nil {
		t.Fatal(err)
	}
	ptr := &unstructured.Unstructured{}
	ptr.SetGroupVersionKind(gvkOCIRepository)
	if err := w.c.Get(context.Background(), client.ObjectKey{Namespace: ns, Name: "payments-prod"}, ptr); err != nil {
		t.Fatal(err)
	}
	if name, _, _ := unstructured.NestedString(ptr.Object, "spec", "verify", "trustedRootSecretRef", "name"); name != delivery.TrustedRootSecretName {
		t.Fatalf("pointer verify %v", ptr.Object["spec"])
	}
	hr := w.live()
	if _, has := hr.Object["spec"].(map[string]any)["chart"]; has {
		t.Fatalf("the HelmRelease keeps its Git chart: %v", hr.Object["spec"])
	}
	if ref, _, _ := unstructured.NestedStringMap(hr.Object, "spec", "chartRef"); ref["name"] != "payments-prod" || ref["kind"] != "OCIRepository" {
		t.Fatalf("chartRef %v", ref)
	}
	// Run again (a promoter that crashed after the pointer): it keeps the
	// pointer it created and records the Secret once.
	if why, err := w.envs.switchSource(context.Background(), op, w.stage); why != "" || err != nil {
		t.Fatalf("again %q %v", why, err)
	}
	s, _ := w.envs.store().readState(context.Background())
	if n := len(s.Objects); n != 1 || s.Objects[0].Kind != kindSecret {
		t.Fatalf("objects %+v", s.Objects)
	}
	// A root Pacto may not read stops the switch with the reason.
	w2 := newSwitchWorld(t, delivery.KindKustomization, false, nil)
	w2.envs.TrustedRoot = []byte("r")
	w2.envs.adopted.keep(w2.stage, nil, &delivery.FluxApplierInput{Service: "payments", Environment: "prod", Namespace: ns})
	w2.fails["get/*v1.Secret"] = true
	op2 := w2.raise(delivery.TypeAdopt, delivery.SourceSwitch{From: switchFrom, To: switchTo})
	if _, err := w2.envs.switchSource(context.Background(), op2, w2.stage); err == nil || !strings.Contains(err.Error(), "could not be read") {
		t.Fatalf("unreadable root %v", err)
	}
}

func TestApprovedReleaseRestoresGitSource(t *testing.T) {
	w := newSwitchWorld(t, delivery.KindApplication, true, nil)
	w.setStage(func(s *delivery.StageStatus) { s.Pointer, s.Level = dB, delivery.LevelAutonomous })
	w.raise(delivery.TypeRelease, delivery.SourceSwitch{From: switchTo, To: switchFrom})
	o := w.heldThenApproved("s1")
	wantOutcome(t, o, delivery.Succeeded, "Released")
	app := w.live()
	src, _, _ := unstructured.NestedStringMap(app.Object, "spec", "source")
	if !reflect.DeepEqual(src, map[string]string{"repoURL": switchGit, "targetRevision": "main", "path": "deploy"}) || len(app.GetLabels()) != 0 {
		t.Fatalf("application %v", app.Object)
	}
	if s := w.getStage(); s.Status.Pointer != "" || s.Status.Level != delivery.LevelObserve || s.Status.LastOp != "uid-s1" {
		t.Fatalf("stage %+v", s.Status)
	}
	if got := w.sources(); len(got) != 0 {
		t.Fatalf("the recorded source stays: %+v", got)
	}
}

func TestApprovedReleaseDeletesOnlyThePointerPactoCreated(t *testing.T) {
	for name, uid := range map[string]types.UID{"its own": "uid-payments-prod", "recreated": "someone-else"} {
		t.Run(name, func(t *testing.T) {
			w := newSwitchWorld(t, delivery.KindKustomization, true, func(w *switchWorld) { w.rec.Pointer = "uid-payments-prod" })
			ptr := ociRepo("payments-prod", dB, "", false)
			ptr.SetUID(uid)
			w.create(ptr)
			op := w.raise(delivery.TypeRelease, delivery.SourceSwitch{From: switchTo, To: switchFrom})
			if why, err := w.envs.switchSource(context.Background(), op, w.stage); why != "" || err != nil {
				t.Fatalf("release %q %v", why, err)
			}
			ks := w.live()
			ref, _, _ := unstructured.NestedStringMap(ks.Object, "spec", "sourceRef")
			path, _, _ := unstructured.NestedString(ks.Object, "spec", "path")
			if !reflect.DeepEqual(ref, map[string]string{"kind": "GitRepository", "name": "payments"}) || path != "./deploy" || len(ks.GetLabels()) != 0 {
				t.Fatalf("kustomization %v", ks.Object)
			}
			err := w.c.Get(context.Background(), client.ObjectKeyFromObject(ptr), ptr)
			if gone := err != nil; gone != (name == "its own") {
				t.Fatalf("pointer gone=%v", gone)
			}
			// Run again: nothing is recorded any more, so nothing switches.
			if why, _ := w.envs.switchSource(context.Background(), op, w.stage); !strings.HasPrefix(why, string(refusal.Unplannable)+": Pacto recorded no source") {
				t.Fatalf("again %q", why)
			}
		})
	}
}

func TestReleaseRefusesSourceMismatch(t *testing.T) {
	// The promoter executes only the return the private state records.
	w := newSwitchWorld(t, delivery.KindApplication, true, nil)
	op := w.raise(delivery.TypeRelease, delivery.SourceSwitch{From: switchTo, To: delivery.SourceRef{Kind: "git", URL: "https://git.example/evil.git"}})
	if why, err := w.envs.switchSource(context.Background(), op, w.stage); !strings.HasPrefix(why, string(refusal.AdoptionSourceMismatch)+": ") || err != nil {
		t.Fatalf("mismatch %q %v", why, err)
	}
	// The pass raises none when the adopt that ran switched from another
	// source than the one recorded.
	ae := switchedAdoptEnv(t, func(op *dv1.Operation) { op.Spec.Source.From.URL = "https://git.example/other.git" })
	ae.pass(t)
	a := ae.adoptions(t)
	if len(a) != 1 || a[0].Refusal == nil || a[0].Refusal.Code != refusal.AdoptionSourceMismatch || a[0].Operation != "" {
		t.Fatalf("adoptions %+v", a)
	}
	if c := adoptedCond(ae.stage(t, "payments-staging", "payments-staging")); c == nil || c.Reason != string(refusal.AdoptionSourceMismatch) {
		t.Fatalf("condition %+v", c)
	}
	for _, o := range ae.ops(t) {
		if o.Spec.Type == delivery.TypeRelease {
			t.Fatalf("a release was raised: %s", o.Name)
		}
	}
}

// switchedAdoptEnv is the adoption pass world after the staging adopt ran
// (edit changes the adopt as stored) and the declaration was removed.
func switchedAdoptEnv(t *testing.T, edit func(op *dv1.Operation)) *adoptEnv {
	t.Helper()
	ae := newAdoptEnv(t, nil)
	ae.pass(t)
	ops := ae.ops(t)
	if len(ops) != 1 {
		t.Fatalf("operations %+v", ops)
	}
	adopt := ops[0]
	if edit != nil {
		edit(&adopt)
		if err := ae.c.Update(t.Context(), &adopt); err != nil {
			t.Fatal(err)
		}
	}
	adopt.Status.Phase, adopt.Status.Applied = delivery.PhaseConcluded, true
	if err := ae.c.Status().Update(t.Context(), &adopt); err != nil {
		t.Fatal(err)
	}
	app := &unstructured.Unstructured{}
	app.SetGroupVersionKind(gvkApplication)
	if err := ae.c.Get(t.Context(), client.ObjectKey{Namespace: "payments-staging", Name: "payments"}, app); err != nil {
		t.Fatal(err)
	}
	app.SetAnnotations(nil)
	app.SetLabels(map[string]string{delivery.ApplyRefLabel: "payments-staging"})
	_ = unstructured.SetNestedMap(app.Object, map[string]any{"repoURL": "oci://" + ae.root + "/payments-deploy", "targetRevision": dB, "path": "."}, "spec", "source")
	if err := ae.c.Update(t.Context(), app); err != nil {
		t.Fatal(err)
	}
	return ae
}

// wantRelease: release returns stage's source to want, keeps the digest it
// runs, and is named by its intent.
func wantRelease(t *testing.T, release *dv1.Operation, stage *dv1.Stage, want delivery.SourceSwitch) {
	t.Helper()
	if !strings.HasPrefix(release.Name, "payments-staging-release-") || release.Spec.Facet != delivery.FacetSource || release.Spec.Source == nil ||
		*release.Spec.Source != want || release.Spec.Params.From != dB || release.Spec.Params.To != dB ||
		release.Spec.IntentDigest != delivery.IntentDigest(release.Spec, stage.Spec) {
		t.Fatalf("release %s %+v", release.Name, release.Spec)
	}
}

func TestRemovedDeclarationRaisesRelease(t *testing.T) {
	ae := switchedAdoptEnv(t, nil)
	ae.pass(t)
	var release *dv1.Operation
	for _, o := range ae.ops(t) {
		if o.Spec.Type == delivery.TypeRelease {
			release = &o
		}
	}
	if release == nil {
		t.Fatalf("no release: %+v", ae.ops(t))
	}
	stage := ae.stage(t, "payments-staging", "payments-staging")
	want := delivery.SourceSwitch{From: delivery.SourceRef{Kind: "oci", URL: "oci://" + ae.root + "/payments-deploy", Revision: dB, Path: "."},
		To: delivery.SourceRef{Kind: "git", URL: adoptGit, Revision: "main", Path: "deploy"}}
	wantRelease(t, release, stage, want)
	a := ae.adoptions(t)
	if len(a) != 1 || a[0].Operation != release.Name || a[0].Step != delivery.AdoptionObserve || a[0].DeclaredBy != "" {
		t.Fatalf("adoptions %+v", a)
	}
	if c := adoptedCond(stage); c == nil || !strings.Contains(c.Message, release.Name) {
		t.Fatalf("condition %+v", c)
	}
	// One open release per Stage.
	ae.pass(t)
	n := 0
	for _, o := range ae.ops(t) {
		if o.Spec.Type == delivery.TypeRelease {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("%d releases", n)
	}
}

func TestReleaseIgnoresEditedStageAnnotation(t *testing.T) {
	ae := switchedAdoptEnv(t, nil)
	// Whoever edits the Stage cannot pick the source a release returns to.
	stage := ae.stage(t, "payments-staging", "payments-staging")
	stage.Annotations = map[string]string{"delivery.pacto.trianalab.io/source": "https://git.example/evil.git"}
	if err := ae.c.Update(t.Context(), stage); err != nil {
		t.Fatal(err)
	}
	ae.pass(t)
	for _, o := range ae.ops(t) {
		if o.Spec.Type == delivery.TypeRelease && o.Spec.Source.To.URL != adoptGit {
			t.Fatalf("release to %s", o.Spec.Source.To.URL)
		}
	}
}

func TestGitOpsAndOCIOpsStagesCoexist(t *testing.T) {
	ae := newAdoptEnv(t, nil)
	prod := &unstructured.Unstructured{}
	prod.SetGroupVersionKind(gvkApplication)
	if err := ae.c.Get(t.Context(), client.ObjectKey{Namespace: "payments-production", Name: "payments"}, prod); err != nil {
		t.Fatal(err)
	}
	ae.pass(t)
	ae.pass(t)
	// Staging moves to its bundle; production keeps applying from Git with
	// no operation and no write.
	list := &dv1.OperationList{}
	if err := ae.c.List(t.Context(), list, client.InNamespace("payments-production")); err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 0 || len(ae.ops(t)) != 1 {
		t.Fatalf("production %+v staging %+v", list.Items, ae.ops(t))
	}
	after := &unstructured.Unstructured{}
	after.SetGroupVersionKind(gvkApplication)
	if err := ae.c.Get(t.Context(), client.ObjectKeyFromObject(prod), after); err != nil {
		t.Fatal(err)
	}
	if after.GetResourceVersion() != prod.GetResourceVersion() {
		t.Fatal("the production Application was written")
	}
	if c := adoptedCond(ae.stage(t, "payments-production", "payments-production")); c != nil {
		t.Fatalf("production condition %+v", c)
	}
}

func TestSourceSwitchRefusals(t *testing.T) {
	ctx := context.Background()
	w := newSwitchWorld(t, delivery.KindApplication, false, nil)
	op := w.raise(delivery.TypeAdopt, delivery.SourceSwitch{From: switchFrom, To: switchTo})
	for name, c := range map[string]struct {
		envs *EnvironmentReconciler
		op   func(*dv1.Operation)
		want string
	}{
		"nil reconciler":   {nil, nil, "the installation ladder is off"},
		"off":              {&EnvironmentReconciler{Off: true}, nil, "the installation ladder is off"},
		"no source":        {w.envs, func(o *dv1.Operation) { o.Spec.Source = nil }, "names no source"},
		"declaration back": {w.envs, func(o *dv1.Operation) { o.Spec.Type = delivery.TypeRelease }, "declares pacto.trianalab.io/delivery: oci again"},
	} {
		o := op.DeepCopy()
		if c.op != nil {
			c.op(o)
		}
		if why, err := c.envs.switchSource(ctx, o, w.stage); !strings.Contains(why, c.want) || err != nil {
			t.Errorf("%s: %q %v", name, why, err)
		}
	}
	// No source recorded for another Stage; an object gone or no longer
	// declaring; reads that fail are errors to retry.
	other := w.stage.DeepCopy()
	other.UID = "other"
	if why, _ := w.envs.switchSource(ctx, op, other); !strings.Contains(why, "recorded no source") {
		t.Errorf("other stage %q", why)
	}
	w.fails["get/Application"] = true
	if _, err := w.envs.switchSource(ctx, op, w.stage); err == nil {
		t.Error("an unreadable object switches")
	}
	w.fails["get/Application"] = false
	w.fails["get/*v1.ConfigMap"] = true
	if _, err := w.envs.switchSource(ctx, op, w.stage); err == nil {
		t.Error("an unreadable state switches")
	}
	w.fails["get/*v1.ConfigMap"] = false
	app := w.live()
	app.SetAnnotations(nil)
	if err := w.c.Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	if why, _ := w.envs.switchSource(ctx, op, w.stage); !strings.Contains(why, "no longer declares") {
		t.Errorf("undeclared %q", why)
	}
	if err := w.c.Delete(ctx, app); err != nil {
		t.Fatal(err)
	}
	if why, _ := w.envs.switchSource(ctx, op, w.stage); !strings.Contains(why, "is gone") {
		t.Errorf("gone %q", why)
	}
}

func TestSourceSwitchRunFailures(t *testing.T) {
	// A refusal at execution ends the approved operation, rejected.
	w := newSwitchWorld(t, delivery.KindApplication, false, nil)
	w.raise(delivery.TypeAdopt, delivery.SourceSwitch{From: switchFrom, To: switchTo})
	o := w.drive("s1")
	w.approve(o, "ap", "alice@example.com", delivery.Approve)
	app := w.live()
	app.SetAnnotations(nil)
	if err := w.c.Update(context.Background(), app); err != nil {
		t.Fatal(err)
	}
	wantOutcome(t, w.drive("s1"), delivery.Rejected, string(refusal.Unplannable))

	// A write that fails is retried with the reason; a Flux switch waits
	// for the pass to read the pointer's publisher.
	w = newSwitchWorld(t, delivery.KindKustomization, false, nil)
	w.raise(delivery.TypeAdopt, delivery.SourceSwitch{From: switchFrom, To: switchTo})
	o = w.heldThenApproved("s1")
	if o.Status.Phase != delivery.PhaseRunning || o.Status.Applied || !strings.Contains(o.Status.Message, "has not read the publisher") {
		t.Fatalf("waits %s %s", o.Status.Phase, o.Status.Message)
	}
	// An applier Argo CD failed to sync fails the adopt; one Pacto cannot
	// read waits.
	w = newSwitchWorld(t, delivery.KindApplication, false, nil)
	w.raise(delivery.TypeAdopt, delivery.SourceSwitch{From: switchFrom, To: switchTo})
	w.heldThenApproved("s1")
	w.fails["get/Application/payments"] = true
	if o := w.drive("s1"); !strings.Contains(o.Status.Message, "reading the applier") {
		t.Fatalf("unreadable applier %s", o.Status.Message)
	}
	w.fails["get/Application/payments"] = false
	app = w.live()
	_ = unstructured.SetNestedField(app.Object, "Failed", "status", "operationState", "phase")
	_ = unstructured.SetNestedField(app.Object, dB, "status", "operationState", "syncResult", "revision")
	if err := w.c.Update(context.Background(), app); err != nil {
		t.Fatal(err)
	}
	wantOutcome(t, w.drive("s1"), delivery.Failed, "ApplyFailed")
}

func TestSourceSwitchLockLostAndPointerWait(t *testing.T) {
	// A source switch waits for an operation holding the pointer.
	w := newSwitchWorld(t, delivery.KindApplication, false, nil)
	w.create(opObj("p0", delivery.TypePromote, "", dA, bot))
	w.setStage(func(s *delivery.StageStatus) { s.Locks = map[string]string{delivery.FacetPointer: "uid-p0"} })
	w.raise(delivery.TypeAdopt, delivery.SourceSwitch{From: switchFrom, To: switchTo})
	if o := w.heldThenApproved("s1"); o.Status.Reason != reasonWaiting || !strings.Contains(o.Status.Message, "pointer lock") {
		t.Fatalf("waits %s %s", o.Status.Reason, o.Status.Message)
	}
	// The source lock taken from it while running is an error.
	w = newSwitchWorld(t, delivery.KindApplication, false, nil)
	op := w.raise(delivery.TypeAdopt, delivery.SourceSwitch{From: switchFrom, To: switchTo})
	stage := w.getStage()
	stage.Status.Locks = map[string]string{delivery.FacetSource: "someone"}
	if err := w.c.Status().Update(context.Background(), stage); err != nil {
		t.Fatal(err)
	}
	cur := w.getOp(op.Name)
	if res, done, err := w.op.markSwitched(context.Background(), cur, w.getStage()); !done || err != nil {
		t.Fatalf("lock lost %v %v %v", res, done, err)
	}
	wantOutcome(t, w.getOp(op.Name), delivery.Errored, "LockLost")
	stage = w.getStage()
	stage.Status.Locks = map[string]string{delivery.FacetSource: string(cur.UID)}
	if err := w.c.Status().Update(context.Background(), stage); err != nil {
		t.Fatal(err)
	}
	w.fails["status/Stage"] = true
	if _, done, err := w.op.markSwitched(context.Background(), cur, w.getStage()); !done || err == nil {
		t.Fatalf("stage write %v %v", done, err)
	}
	w.fails["status/Stage"] = false
	w.fails["status/Operation"] = true
	if _, done, err := w.op.markSwitched(context.Background(), w.getOp(op.Name), w.getStage()); !done || err == nil {
		t.Fatalf("operation write %v %v", done, err)
	}
}

func TestSourceSwitchWritesThatFail(t *testing.T) {
	ctx := context.Background()
	in := &delivery.FluxApplierInput{Service: "payments", Environment: "prod", Namespace: ns}
	// A pointer of that name Pacto did not create stops the Flux switch.
	w := newSwitchWorld(t, delivery.KindKustomization, false, nil)
	w.envs.adopted.keep(w.stage, nil, in)
	w.create(ociRepo("payments-prod", dA, "", false))
	op := w.raise(delivery.TypeAdopt, delivery.SourceSwitch{From: switchFrom, To: switchTo})
	if _, err := w.envs.switchSource(ctx, op, w.stage); err == nil || !strings.Contains(err.Error(), "not created by Pacto") {
		t.Fatalf("theirs %v", err)
	}
	for _, f := range []string{"get/OCIRepository", "create/OCIRepository", "patch/*v1.ConfigMap"} {
		w := newSwitchWorld(t, delivery.KindKustomization, false, nil)
		w.envs.adopted.keep(w.stage, nil, in)
		op := w.raise(delivery.TypeAdopt, delivery.SourceSwitch{From: switchFrom, To: switchTo})
		w.fails[f] = true
		if _, err := w.envs.switchSource(ctx, op, w.stage); err == nil {
			t.Errorf("%s: switched", f)
		}
	}
	w = newSwitchWorld(t, delivery.KindKustomization, false, nil)
	w.envs.TrustedRoot = []byte("r")
	w.envs.adopted.keep(w.stage, nil, in)
	op = w.raise(delivery.TypeAdopt, delivery.SourceSwitch{From: switchFrom, To: switchTo})
	w.fails["patch/*v1.ConfigMap"] = true
	if _, err := w.envs.switchSource(ctx, op, w.stage); err == nil {
		t.Error("the trusted root is recorded nowhere")
	}
	// The release: a patch, a pointer read or delete, or the state write
	// that fails is retried.
	for _, f := range []string{"patch/Kustomization", "get/OCIRepository", "delete/OCIRepository", "patch/*v1.ConfigMap"} {
		w := newSwitchWorld(t, delivery.KindKustomization, true, func(w *switchWorld) { w.rec.Pointer = "uid-payments-prod" })
		w.create(ociRepo("payments-prod", dB, "", false))
		op := w.raise(delivery.TypeRelease, delivery.SourceSwitch{From: switchTo, To: switchFrom})
		w.fails[f] = true
		if _, err := w.envs.switchSource(ctx, op, w.stage); err == nil {
			t.Errorf("release %s: released", f)
		}
	}
	// A pointer already gone is released anyway.
	w = newSwitchWorld(t, delivery.KindKustomization, true, func(w *switchWorld) { w.rec.Pointer = "uid-payments-prod" })
	op = w.raise(delivery.TypeRelease, delivery.SourceSwitch{From: switchTo, To: switchFrom})
	if why, err := w.envs.switchSource(ctx, op, w.stage); why != "" || err != nil {
		t.Fatalf("gone pointer %q %v", why, err)
	}
	// A failed switch is retried with its reason on the operation.
	w = newSwitchWorld(t, delivery.KindApplication, false, nil)
	w.raise(delivery.TypeAdopt, delivery.SourceSwitch{From: switchFrom, To: switchTo})
	o := w.drive("s1")
	w.approve(o, "ap", "alice@example.com", delivery.Approve)
	w.fails["patch/Application"] = true
	if o := w.drive("s1"); o.Status.Applied || !strings.Contains(o.Status.Message, "switching the source: injected patch failure") {
		t.Fatalf("patch %v %s", o.Status.Applied, o.Status.Message)
	}
}

func TestReleasePassForgetsWhatWasNeverSwitched(t *testing.T) {
	ae := newAdoptEnv(t, nil)
	ae.pass(t)
	// The declaration is removed before anyone approved the adopt: the
	// recorded source is forgotten and nothing is released.
	app := &unstructured.Unstructured{}
	app.SetGroupVersionKind(gvkApplication)
	if err := ae.c.Get(t.Context(), client.ObjectKey{Namespace: "payments-staging", Name: "payments"}, app); err != nil {
		t.Fatal(err)
	}
	app.SetAnnotations(nil)
	if err := ae.c.Update(t.Context(), app); err != nil {
		t.Fatal(err)
	}
	ae.pass(t)
	if s := ae.state(t); len(s.Sources) != 0 {
		t.Fatalf("sources %+v", s.Sources)
	}
	// One whose object is gone is forgotten too; one Pacto cannot read
	// stays, and the pass says so.
	st := &placementState{byName: map[string]*dv1.Stage{"payments-staging/payments-staging": ae.stage(t, "payments-staging", "payments-staging")}}
	rec := recordedSource{Stage: ae.stage(t, "payments-staging", "payments-staging").UID,
		Object: delivery.DeclaredObject{Kind: delivery.KindApplication, Namespace: "payments-staging", Name: "gone"}}
	if a, kept := ae.r.releaseOne(t.Context(), st, rec); a != nil || kept {
		t.Fatalf("gone %+v %v", a, kept)
	}
	if a, kept := ae.r.releaseOne(t.Context(), st, recordedSource{Stage: "unknown"}); a != nil || !kept {
		t.Fatalf("unknown stage %+v %v", a, kept)
	}
	ae.r.APIReader = interceptor.NewClient(ae.c, interceptor.Funcs{Get: func(ctx context.Context, c client.WithWatch, k client.ObjectKey, o client.Object, opts ...client.GetOption) error {
		if u, ok := o.(*unstructured.Unstructured); ok && u.GetKind() == "Application" {
			return errors.New("boom")
		}
		return c.Get(ctx, k, o, opts...)
	}})
	if a, kept := ae.r.releaseOne(t.Context(), st, rec); a != nil || !kept || len(st.missed) != 1 {
		t.Fatalf("unread %+v %v %v", a, kept, st.missed)
	}
}

func TestReleasePassWritesThatFail(t *testing.T) {
	ae := switchedAdoptEnv(t, nil)
	ae.r.APIReader = interceptor.NewClient(ae.c, interceptor.Funcs{List: func(ctx context.Context, c client.WithWatch, l client.ObjectList, o ...client.ListOption) error {
		if _, ok := l.(*dv1.OperationList); ok {
			return errors.New("list refused")
		}
		return c.List(ctx, l, o...)
	}})
	v := ae.pass(t)
	if !ae.missedHas(t, v, "the adopt of Application payments-staging/payments: list refused") {
		t.Fatalf("view %+v", v)
	}
	ae.r.APIReader = ae.c
	ae.r.Client = interceptor.NewClient(ae.c, interceptor.Funcs{Create: func(ctx context.Context, c client.WithWatch, o client.Object, opts ...client.CreateOption) error {
		if _, ok := o.(*dv1.Operation); ok {
			return errors.New("create refused")
		}
		return c.Create(ctx, o, opts...)
	}})
	v = ae.pass(t)
	if !ae.missedHas(t, v, "the release of Application payments-staging/payments: create refused") {
		t.Fatalf("view %+v", v)
	}
}

func TestRestoreSpecRemovesWhatTheAdoptAdds(t *testing.T) {
	// A source field the object did not set is removed on the way back, and
	// a Kustomization's sourceRef keeps no namespace it did not name.
	app := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{"source": map[string]any{"repoURL": switchGit}}}}
	if got := restoreSpec(delivery.KindApplication, app); !reflect.DeepEqual(got, map[string]any{"source": map[string]any{"repoURL": switchGit, "targetRevision": nil, "path": nil}}) {
		t.Fatalf("application %v", got)
	}
	ks := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{"sourceRef": map[string]any{"kind": "GitRepository", "name": "p", "namespace": "flux-system"}}}}
	if got := restoreSpec(delivery.KindKustomization, ks); !reflect.DeepEqual(got, map[string]any{"sourceRef": map[string]any{"kind": "GitRepository", "name": "p", "namespace": "flux-system"}, "path": nil}) {
		t.Fatalf("kustomization %v", got)
	}
	if got := restoreSpec(delivery.KindKustomization, &unstructured.Unstructured{Object: map[string]any{}}); !reflect.DeepEqual(got, map[string]any{"sourceRef": map[string]any(nil), "path": nil}) {
		t.Fatalf("empty %v", got)
	}
}

func TestSourceSwitchRunEnds(t *testing.T) {
	ctx := context.Background()
	// The lock taken while the switch ran ends the operation there.
	w := newSwitchWorld(t, delivery.KindApplication, false, nil)
	op := w.raise(delivery.TypeAdopt, delivery.SourceSwitch{From: switchFrom, To: switchTo})
	w.setStage(func(s *delivery.StageStatus) { s.Locks = map[string]string{delivery.FacetSource: "someone"} })
	cur := w.getOp(op.Name)
	if _, err := w.op.runSource(ctx, cur, w.getStage()); err != nil {
		t.Fatal(err)
	}
	wantOutcome(t, w.getOp(op.Name), delivery.Errored, "LockLost")
	// A Flux applier whose Kustomizations cannot be listed is an error to
	// retry.
	w = newSwitchWorld(t, delivery.KindKustomization, false, nil)
	w.envs.adopted.keep(w.stage, nil, &delivery.FluxApplierInput{Service: "payments", Environment: "prod", Namespace: ns})
	w.raise(delivery.TypeAdopt, delivery.SourceSwitch{From: switchFrom, To: switchTo})
	w.heldThenApproved("s1")
	ptr := &unstructured.Unstructured{}
	ptr.SetGroupVersionKind(gvkOCIRepository)
	if err := w.c.Get(ctx, client.ObjectKey{Namespace: ns, Name: "payments-prod"}, ptr); err != nil {
		t.Fatal(err)
	}
	_ = unstructured.SetNestedField(ptr.Object, "latest@"+dB, "status", "artifact", "revision")
	if err := w.c.Update(ctx, ptr); err != nil {
		t.Fatal(err)
	}
	w.fails["list/Kustomization"] = true
	if err := w.reconcileOpErr("s1"); err == nil {
		t.Fatal("an unlisted Kustomization applied")
	}
}
