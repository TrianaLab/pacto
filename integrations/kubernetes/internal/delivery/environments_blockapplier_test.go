/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// blockStage is a Stage block's Stage of payments in staging applying
// through applyRef.
func blockStage(t *testing.T, pe *placeEnv, applyRef delivery.ApplyRef) {
	t.Helper()
	s := &dv1.Stage{ObjectMeta: metav1.ObjectMeta{Namespace: "staging", Name: "payments-staging", UID: "uid-block",
		Labels: map[string]string{block.LabelBlock: "payments-staging"}},
		Spec: delivery.StageSpec{Service: delivery.ServiceRef{Domain: pe.root, Name: "payments"}, Environment: "staging", ApplyRef: applyRef}}
	must(t, pe.c.Create(t.Context(), s))
	pe.writeState(t, managedState{StageBlocks: []stageBlock{{Block: s.Name, Namespace: s.Namespace, Name: s.Name, UID: s.UID}}})
}

// TestStageBlockApplierIsCreated: under profile platform the promoter
// creates the Flux objects a Stage block's applyRef names when they are the
// ones it derives from the service's accepted deploy artifact, so a Stage
// block needs no applier written by hand; the first promote unsuspends them
// and the block's retirement deletes them.
func TestStageBlockApplierIsCreated(t *testing.T) {
	pe := idpEnv(t, contract.ArtifactManifests, interceptor.Funcs{}, namespace("staging"), namespace("production"))
	blockStage(t, pe, delivery.ApplyRef{Kind: delivery.ApplierFlux, Name: "payments-staging"})
	pe.pass(t)
	if !suspended(pe.flux(t, "OCIRepository", "staging", "payments-staging")) || !suspended(pe.flux(t, "Kustomization", "staging", "payments-staging")) {
		t.Fatal("the applier the Stage block names is created suspended")
	}
	if r := rowOf(t, pe.rows(t), "payments", "staging"); r.Reason != "" || r.Stage != "staging/payments-staging" {
		t.Fatalf("staging %+v", r)
	}
	if err := pe.r.confirmPlacement(t.Context(), approved("staging", "payments-staging", "alice"), pe.stage(t, "staging", "payments-staging")); err != nil {
		t.Fatal(err)
	}
	if suspended(pe.flux(t, "OCIRepository", "staging", "payments-staging")) || suspended(pe.flux(t, "Kustomization", "staging", "payments-staging")) {
		t.Fatal("the first promote unsuspends the Stage block's applier")
	}
	// A block no longer published retires its Stage with the applier
	// (appliers off, so the placement makes none anew).
	pe.r.Stages = func(context.Context) (map[string]StageDeclaration, error) { return nil, nil }
	pe.r.CreateAppliers = false
	pe.pass(t)
	if pe.has(t, pe.fluxObj("OCIRepository"), "staging", "payments-staging") || pe.has(t, pe.fluxObj("Kustomization"), "staging", "payments-staging") {
		t.Fatal("the retired Stage block's applier is deleted with it")
	}
}

// TestStageBlockApplierOfAnotherKindSaysWhy: a Stage block naming the
// HelmRelease Pacto would create for a service that publishes manifests gets
// nothing, and its row says why.
func TestStageBlockApplierOfAnotherKindSaysWhy(t *testing.T) {
	pe := idpEnv(t, contract.ArtifactManifests, interceptor.Funcs{}, namespace("staging"), namespace("production"))
	blockStage(t, pe, delivery.ApplyRef{Kind: delivery.ApplierHelmRelease, Name: "payments-staging"})
	pe.pass(t)
	if pe.has(t, pe.fluxObj("OCIRepository"), "staging", "payments-staging") {
		t.Fatal("an applier of another kind was created")
	}
	if r := rowOf(t, pe.rows(t), "payments", "staging"); r.Reason == "" {
		t.Fatalf("staging %+v", r)
	}
}

// TestStageBlockNamingAnotherApplierCreatesNothing: a Stage block naming
// an applier Pacto does not derive (one a person or a GitOps tool runs)
// gets no Flux objects from the promoter.
func TestStageBlockNamingAnotherApplierCreatesNothing(t *testing.T) {
	pe := idpEnv(t, contract.ArtifactManifests, interceptor.Funcs{}, namespace("staging"), namespace("production"))
	blockStage(t, pe, delivery.ApplyRef{Kind: delivery.ApplierFlux, Name: "theirs"})
	pe.pass(t)
	for _, name := range []string{"theirs", "payments-staging"} {
		if pe.has(t, pe.fluxObj("OCIRepository"), "staging", name) {
			t.Fatalf("%s was created", name)
		}
	}
}
