/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"errors"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	sigtest "github.com/trianalab/pacto/v4/pkg/signing/testutil"
)

// stageFail makes the verb ("get", "list", "create", "patch", "update", "delete") on
// objects of a kind ("Stage", "StageList", "ConfigMap", an unstructured
// object's kind) answer err; anything else reaches the fake API.
type stageFail map[string]error

func (f stageFail) err(verb string, o any) error {
	return f[verb+" "+typeName(o)]
}

// typeName is the kind f keys o by: an unstructured object's own kind.
func typeName(o any) string {
	switch o := o.(type) {
	case *unstructured.Unstructured:
		return o.GetKind()
	case *dv1.Stage:
		return "Stage"
	case *dv1.StageList:
		return "StageList"
	case *corev1.ConfigMap:
		return "ConfigMap"
	}
	return "other"
}

// stageEdgeEnv is a promoter over a fake API whose verbs fail as fail says,
// with Stage blocks signed as ana@acme.com.
type stageEdgeEnv struct {
	r     *EnvironmentReconciler
	c     client.Client
	ss    *sigtest.Sigstore
	fail  stageFail
	decls map[string]StageDeclaration
}

func newStageEdgeEnv(t *testing.T, objs ...client.Object) *stageEdgeEnv {
	t.Helper()
	e := &stageEdgeEnv{ss: sigtest.New(t), fail: stageFail{}, decls: map[string]StageDeclaration{}}
	base := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(objs...).Build()
	e.c = interceptor.NewClient(base, interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, o client.Object, opts ...client.GetOption) error {
			if err := e.fail.err("get", o); err != nil {
				return err
			}
			return c.Get(ctx, key, o, opts...)
		},
		List: func(ctx context.Context, c client.WithWatch, l client.ObjectList, opts ...client.ListOption) error {
			if err := e.fail.err("list", l); err != nil {
				return err
			}
			return c.List(ctx, l, opts...)
		},
		Create: func(ctx context.Context, c client.WithWatch, o client.Object, opts ...client.CreateOption) error {
			if err := e.fail.err("create", o); err != nil {
				return err
			}
			if o.GetUID() == "" { // the fake client sets none
				o.SetUID(types.UID("uid-" + o.GetNamespace() + "-" + o.GetName()))
			}
			return c.Create(ctx, o, opts...)
		},
		Patch: func(ctx context.Context, c client.WithWatch, o client.Object, p client.Patch, opts ...client.PatchOption) error {
			if err := e.fail.err("patch", o); err != nil {
				return err
			}
			return c.Patch(ctx, o, p, opts...)
		},
		Update: func(ctx context.Context, c client.WithWatch, o client.Object, opts ...client.UpdateOption) error {
			if err := e.fail.err("update", o); err != nil {
				return err
			}
			return c.Update(ctx, o, opts...)
		},
		Delete: func(ctx context.Context, c client.WithWatch, o client.Object, opts ...client.DeleteOption) error {
			if err := e.fail.err("delete", o); err != nil {
				return err
			}
			return c.Delete(ctx, o, opts...)
		},
	})
	e.r = &EnvironmentReconciler{Client: e.c, APIReader: e.c, Namespace: deliveryNS, Policy: withSigners(delivery.ClassPolicy{}, e.ss),
		Stages: func(context.Context) (map[string]StageDeclaration, error) { return e.decls, nil }}
	return e
}

// publish makes doc, signed for tag, the newest declaration of the block name.
func (e *stageEdgeEnv) publish(t *testing.T, name, tag, doc string) {
	t.Helper()
	e.decls[name] = StageDeclaration{Ref: "reg.example/acme/pacto-stages@sha256:" + tag,
		Bundle: signedDocAt(t, e.ss, delivery.SettingsDeclaration{Values: doc, Kind: string(block.KindStage), Tag: tag})}
}

// state is a placement state holding blocks, over the Stages named.
func edgeState(blocks []stageBlock, objects []managedObject, stages ...*dv1.Stage) *placementState {
	st := &placementState{byName: map[string]*dv1.Stage{}, state: managedState{StageBlocks: blocks, Objects: objects}}
	for _, s := range stages {
		st.byName[s.Namespace+"/"+s.Name] = s
	}
	return st
}

func edgeStage(ns, name string, uid types.UID) *dv1.Stage {
	return &dv1.Stage{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name, UID: uid}}
}

// TestStageBlockPassSaysWhatItCouldNotRead: an unreadable state or Stage
// list applies no block, and a state that cannot be written back is said.
func TestStageBlockPassSaysWhatItCouldNotRead(t *testing.T) {
	for verb, want := range map[string]string{
		"get ConfigMap":  "the private state could not be read",
		"list StageList": "the Stages could not be listed",
	} {
		e := newStageEdgeEnv(t)
		e.fail[verb] = errors.New("api down")
		if got := strings.Join(e.r.stageBlockPass(t.Context(), nil), "; "); !strings.Contains(got, want) {
			t.Errorf("%s: %q", verb, got)
		}
	}
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: deliveryNS, Name: delivery.PlacementsConfigMap}, Data: map[string]string{}}
	e := newStageEdgeEnv(t, cm)
	e.publish(t, "payments-production", "payments-production-1", stageDoc("payments", "high", ""))
	e.fail["patch ConfigMap"] = errors.New("patch refused")
	if got := strings.Join(e.r.stageBlockPass(t.Context(), nil), "; "); !strings.Contains(got, "the Stages the blocks own could not be recorded") {
		t.Fatalf("%q", got)
	}
}

// TestApplyStageBlocksRefusals: no reader applies nothing; an unreadable
// registry, no approver signer and promotion owned by another tool apply
// no declaration; a block no longer published whose Stage cannot be
// deleted says so.
func TestApplyStageBlocksRefusals(t *testing.T) {
	e := newStageEdgeEnv(t)
	e.publish(t, "payments-production", "payments-production-1", stageDoc("payments", "high", ""))
	reader := e.r.Stages
	e.r.Stages = nil
	st := edgeState(nil, nil)
	e.r.applyStageBlocks(t.Context(), st)
	if len(st.unread)+len(st.missed) != 0 {
		t.Fatalf("no reader: %v %v", st.unread, st.missed)
	}
	e.r.Stages = reader
	check := func(name, want string, edit func(*EnvironmentReconciler, *placementState)) {
		t.Helper()
		stages, policy := e.r.Stages, e.r.Policy
		defer func() { e.r.Stages, e.r.Policy = stages, policy }()
		st := edgeState(nil, nil)
		edit(e.r, st)
		e.r.applyStageBlocks(t.Context(), st)
		if got := strings.Join(append(st.unread, st.missed...), "; "); !strings.Contains(got, want) {
			t.Errorf("%s: %q", name, got)
		}
	}
	check("registry", "the published Stages could not be read", func(r *EnvironmentReconciler, _ *placementState) {
		r.Stages = func(context.Context) (map[string]StageDeclaration, error) { return nil, errors.New("down") }
	})
	check("signers", "no approver signer is configured", func(r *EnvironmentReconciler, _ *placementState) { r.Policy = delivery.ClassPolicy{} })
	check("gate only", "promotion is owned by another tool", func(_ *EnvironmentReconciler, st *placementState) { st.gateOnly = []string{"argocd"} })

	gone := newStageEdgeEnv(t, edgeStage("payments", "old", "u-old"))
	gone.fail["get Stage"] = errors.New("api down")
	st = edgeState([]stageBlock{{Block: "old", Namespace: "payments", Name: "old", UID: "u-old"}}, nil)
	gone.r.applyStageBlocks(t.Context(), st)
	if got := strings.Join(st.missed, "; "); !strings.Contains(got, "the Stage block old is no longer published: the Stage payments/old could not be deleted") {
		t.Fatalf("%q", got)
	}
}

// TestApplyStageBlockEdges: a block moved to another namespace deletes the
// Stage it created and creates the new one; the empty declaration of a
// block that owns nothing is no error; a spec field the Stage does not have
// is refused; a Stage Pacto placed, or one created again since, is never
// written over; a block whose Stage went away creates it again in its
// entry; a failed create or update says so.
func TestApplyStageBlockEdges(t *testing.T) {
	const name = "payments-production"
	e := newStageEdgeEnv(t, edgeStage("staging", name, "u-moved"))
	e.publish(t, name, name+"-1", stageDoc("payments", "high", ""))
	owned := []stageBlock{{Block: name, Namespace: "staging", Name: name, UID: "u-moved"}}
	st := edgeState(owned, nil)
	if why := e.r.applyStageBlock(t.Context(), st, name, e.decls[name]); why != "" || len(st.state.StageBlocks) != 1 || st.state.StageBlocks[0].Namespace != "payments" {
		t.Fatalf("moved: %q %+v", why, st.state.StageBlocks)
	}

	apply := func(tag, doc string, st *placementState) string {
		t.Helper()
		e.publish(t, name, tag, doc)
		return e.r.applyStageBlock(t.Context(), st, name, e.decls[name])
	}
	if why := apply(name+"-2", "", edgeState(nil, nil)); why != "" {
		t.Fatalf("the empty declaration of nothing: %q", why)
	}
	if why := apply(name+"-3", "namespace: payments\nspec: {nope: 1}\n", edgeState(nil, nil)); !strings.HasPrefix(why, "its spec cannot be read") {
		t.Fatalf("unknown spec field: %q", why)
	}
	doc := stageDoc("payments", "high", "")
	placed := edgeStage("payments", name, "u-placed")
	if why := apply(name+"-4", doc, edgeState(nil, []managedObject{{Kind: kindStage, Namespace: "payments", Name: name, UID: "u-placed"}}, placed)); !strings.Contains(why, "Pacto created from a placement") {
		t.Fatalf("placed: %q", why)
	}
	again := edgeStage("payments", name, "u-new")
	if why := apply(name+"-5", doc, edgeState([]stageBlock{{Block: name, Namespace: "payments", Name: name, UID: "u-old"}}, nil, again)); !strings.Contains(why, "no longer the one the block created") {
		t.Fatalf("created again: %q", why)
	}

	fresh := newStageEdgeEnv(t)
	fresh.publish(t, name, name+"-1", doc)
	st = edgeState([]stageBlock{{Block: name, Namespace: "payments", Name: name, UID: "u-gone"}}, nil)
	if why := fresh.r.applyStageBlock(t.Context(), st, name, fresh.decls[name]); why != "" || len(st.state.StageBlocks) != 1 || st.state.StageBlocks[0].UID == "u-gone" {
		t.Fatalf("recreated: %q %+v", why, st.state.StageBlocks)
	}

	refused := newStageEdgeEnv(t, edgeStage("payments", name, "u-mine"))
	refused.publish(t, name, name+"-1", doc)
	refused.fail["create Stage"] = errors.New("create refused")
	if why := refused.r.applyStageBlock(t.Context(), edgeState(nil, nil), name, refused.decls[name]); !strings.Contains(why, "could not be created") {
		t.Fatalf("create: %q", why)
	}
	refused.fail["patch Stage"] = errors.New("patch refused")
	mine := edgeStage("payments", name, "u-mine")
	if why := refused.r.applyStageBlock(t.Context(), edgeState([]stageBlock{{Block: name, Namespace: "payments", Name: name, UID: "u-mine"}}, nil, mine), name, refused.decls[name]); !strings.Contains(why, "could not be updated") {
		t.Fatalf("update: %q", why)
	}
}

// TestVerifiedStageRefusals: a bundle that does not verify and values that
// are no YAML map are refused; a spec no JSON holds is no spec.
func TestVerifiedStageRefusals(t *testing.T) {
	e := newStageEdgeEnv(t)
	if _, _, err := e.r.verifiedStage(t.Context(), "s", []byte("{}")); err == nil {
		t.Fatal("a bundle that does not verify was taken")
	}
	b := signedDocAt(t, e.ss, delivery.SettingsDeclaration{Values: "[1, 2]", Kind: string(block.KindStage), Tag: "s-1"})
	if _, _, err := e.r.verifiedStage(t.Context(), "s", b); err == nil {
		t.Fatal("values that are no map were taken")
	}
	if _, err := stageSpecOf(map[string]any{"x": make(chan int)}); err == nil {
		t.Fatal("a spec no JSON holds was read")
	}
}

// TestDeleteStageBlockSaysWhatStays: a Flux object the block's Stage
// carries that cannot be deleted keeps the entry.
func TestDeleteStageBlockSaysWhatStays(t *testing.T) {
	e := newStageEdgeEnv(t)
	e.fail["get Kustomization"] = errors.New("api down")
	st := edgeState([]stageBlock{{Block: "a", Namespace: "payments", Name: "a", UID: "ua"}},
		[]managedObject{{Kind: "Kustomization", Namespace: "payments", Name: "a", UID: "uk"}})
	if why := e.r.deleteStageBlock(t.Context(), st, 0); !strings.Contains(why, "the Kustomization payments/a could not be deleted") || len(st.state.StageBlocks) != 1 {
		t.Fatalf("%q %+v", why, st.state.StageBlocks)
	}
}

// TestEnsureBlockApplierEdges: a Stage block that names the applier Pacto
// creates under another name is told to take that name, and an applier that
// exists already is left as it is.
func TestEnsureBlockApplierEdges(t *testing.T) {
	src := &unstructured.Unstructured{}
	src.SetGroupVersionKind(gvkOCIRepository)
	src.SetNamespace("payments")
	src.SetName("invoices-staging")
	e := newStageEdgeEnv(t, src)
	e.r.CreateAppliers = true
	svc := delivery.ServiceRef{Name: "invoices"}
	env := placedEnv{row: &delivery.PlacementRow{Environment: "staging"}}
	other := edgeStage("payments", "other", "u1")
	other.Spec.ApplyRef.Name = "invoices-staging"
	named := edgeStage("payments", "invoices-staging", "u2")
	named.Spec.ApplyRef.Name = "invoices-staging"
	st := edgeState(nil, nil, other, named)
	if why := e.r.ensureBlockApplier(t.Context(), st, svc, env, &delivery.StageRef{Namespace: "payments", Name: "other"}); !strings.Contains(why, "must be named invoices-staging") {
		t.Fatalf("misnamed: %q", why)
	}
	if why := e.r.ensureBlockApplier(t.Context(), st, svc, env, &delivery.StageRef{Namespace: "payments", Name: "invoices-staging"}); why != "" {
		t.Fatalf("exists: %q", why)
	}
}
