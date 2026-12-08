/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/go-logr/logr"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/declscope"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/tick"
)

// fluxGateKinds are the Flux kinds the gate holds, by list kind.
var fluxGateKinds = []struct {
	kind string
	list schema.GroupVersionKind
}{
	{delivery.KindKustomization, gvkKustomization},
	{delivery.KindHelmRelease, gvkHelmRelease.GroupVersion().WithKind("HelmReleaseList")},
}

// FluxGateReconciler is the Flux half of the declared impact gate. Flux cannot
// refuse an artifact for its content, so on each resync it judges the Pactos
// each declared Kustomization and HelmRelease applies and, while that reads
// blocked (or unverified, unless AllowUnverified), holds the object's next
// reconcile: spec.suspend true and delivery.AnnotationHeld with the reason.
// It lifts only a hold that carries its annotation, never a person's suspend,
// and writes nothing when a parent applier owns spec.suspend. An object
// labelled delivery.ApplyRefLabel is adopted: the promoter holds it instead.
// It writes with a merge patch and no field owner.
type FluxGateReconciler struct {
	Client client.Client
	// Scope declares the gate by object label or namespace label, as the
	// adoptions statement reads it.
	Scope declscope.Scope
	// AllowUnverified lifts the hold on an unverified verdict
	// (adoption.flux.allowUnverified).
	AllowUnverified bool
	Interval        time.Duration
	Now             func() time.Time
	Log             logr.Logger
	// Tick, when set, replaces the ticker (tests).
	Tick tick.Ticker

	mu   sync.Mutex
	last map[delivery.DeclaredObject]delivery.Adoption
}

// Start resyncs at once, then on every tick until ctx ends. The manager runs a
// plain Runnable only on the elected leader.
func (g *FluxGateReconciler) Start(ctx context.Context) error {
	g.Resync(ctx)
	tick.Every(ctx, g.Interval, g.Tick, nil, g.Resync)
	return nil
}

// Last is what the latest resync read and did for o; false when it did not
// judge o (undeclared, adopted or unread).
func (g *FluxGateReconciler) Last(o delivery.DeclaredObject) (delivery.Adoption, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	a, ok := g.last[o]
	return a, ok
}

// Resync judges and holds or lifts every declared Flux object once.
func (g *FluxGateReconciler) Resync(ctx context.Context) {
	now := g.Now().UTC()
	judge := ReadJudge(ctx, g.Client, now)
	selectedNS, err := g.selectedNamespaces(ctx)
	if err != nil {
		// An unread namespace list may hide a declaration: judge nothing
		// rather than lift a hold the namespace still declares.
		g.Log.Error(err, "flux gate: namespaces not read")
		return
	}
	last := map[delivery.DeclaredObject]delivery.Adoption{}
	for _, k := range fluxGateKinds {
		list := &unstructured.UnstructuredList{}
		list.SetGroupVersionKind(k.list)
		if err := g.Client.List(ctx, list); err != nil {
			if !meta.IsNoMatchError(err) {
				g.Log.Error(err, "flux gate: objects not read", "kind", k.kind)
			}
			continue
		}
		for i := range list.Items {
			if a, ok := g.gate(ctx, k.kind, &list.Items[i], judge, selectedNS, now); ok {
				last[a.Object] = a
			}
		}
	}
	g.mu.Lock()
	g.last = last
	g.mu.Unlock()
}

// selectedNamespaces is the set of namespaces the namespace selector matches,
// empty without one.
func (g *FluxGateReconciler) selectedNamespaces(ctx context.Context) (map[string]bool, error) {
	items, err := g.Scope.Namespaces(ctx, g.Client)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, ns := range items {
		out[ns.GetName()] = true
	}
	return out, nil
}

// gate judges u and holds or lifts it; false when u is not the gate's to
// judge: adopted, or declaring nothing and carrying no hold of Pacto's.
func (g *FluxGateReconciler) gate(ctx context.Context, kind string, u *unstructured.Unstructured, judge *delivery.GateJudge,
	selectedNS map[string]bool, now time.Time) (delivery.Adoption, bool) {
	if _, adopted := u.GetLabels()[delivery.ApplyRefLabel]; adopted {
		return delivery.Adoption{}, false
	}
	o := delivery.DeclaredObject{Kind: kind, Namespace: u.GetNamespace(), Name: u.GetName()}
	selected := g.Scope.Selected(u.GetLabels())
	step, by, r := delivery.ParseDeclaration(o, u.GetAnnotations(), selected, selectedNS[o.Namespace])
	held := u.GetAnnotations()[delivery.AnnotationHeld]
	if step == delivery.AdoptionObserve {
		// The declaration was removed: removing it reverts, so Pacto's own
		// hold is lifted and nothing else is touched.
		if held == "" {
			return delivery.Adoption{}, false
		}
		g.write(ctx, u, o, lift)
		// The removal lifted a hold: it is recorded, attributed to whoever
		// last wrote the object's annotations (SEC-C-019).
		return delivery.Adoption{Object: o, Step: step, AsOf: now.Format(time.RFC3339), Gate: delivery.GateVerdictUnverified,
			GateReason: delivery.GateRemovedReason(AnnotationsWriter(u.GetManagedFields()))}, true
	}
	a := delivery.Adoption{Object: o, Step: step, DeclaredBy: by, Refusal: r, AsOf: now.Format(time.RFC3339)}
	a.Gate = judge.Verdict(ctx, o)
	a.GateReason = string(a.Gate)
	if a.Gate == delivery.GateVerdictBlocked {
		a.GateReason += ": " + string(refusal.GateFailed)
	}
	suspended, _, _ := unstructured.NestedBool(u.Object, "spec", "suspend")
	patch := g.gatePatch(a, suspended, held)
	if patch == nil {
		return a, true
	}
	if owner := parentOfSuspend(u.GetManagedFields()); owner != "" {
		a.Refusal = refusal.New(refusal.SourceOwnedByParent, "spec.suspend",
			fmt.Sprintf("%s %s/%s: %s owns spec.suspend, so Pacto neither holds nor lifts it", kind, o.Namespace, o.Name, owner))
		return a, true
	}
	g.write(ctx, u, o, patch)
	return a, true
}

// gatePatch is the write that holds or lifts an object judged a, suspended
// or not and carrying Pacto's hold held, nil when it needs none.
func (g *FluxGateReconciler) gatePatch(a delivery.Adoption, suspended bool, held string) map[string]any {
	hold := a.Gate == delivery.GateVerdictBlocked || a.Gate == delivery.GateVerdictUnverified && !g.AllowUnverified
	switch {
	case hold && suspended && held == "":
		// A person suspended it: it is held already, and the hold stays theirs.
	case hold && (!suspended || held != a.GateReason):
		return holdPatch(a.GateReason)
	case !hold && held != "":
		return lift
	}
	return nil
}

// lift removes Pacto's hold: spec.suspend back to its default and the
// annotation gone.
var lift = map[string]any{"spec": map[string]any{"suspend": nil},
	"metadata": map[string]any{"annotations": map[string]any{delivery.AnnotationHeld: nil}}}

// holdPatch suspends the object with reason in delivery.AnnotationHeld.
func holdPatch(reason string) map[string]any {
	return map[string]any{"spec": map[string]any{"suspend": true},
		"metadata": map[string]any{"annotations": map[string]any{delivery.AnnotationHeld: reason}}}
}

// write merge-patches u, logging a failure: the next resync tries again.
func (g *FluxGateReconciler) write(ctx context.Context, u *unstructured.Unstructured, o delivery.DeclaredObject, patch map[string]any) {
	if err := mergePatch(ctx, g.Client, u, patch); err != nil {
		g.Log.Error(err, "flux gate: write refused", "kind", o.Kind, "namespace", o.Namespace, "name", o.Name)
		return
	}
	g.Log.Info("flux gate", "kind", o.Kind, "namespace", o.Namespace, "name", o.Name, "held", u.GetAnnotations()[delivery.AnnotationHeld])
}

// parentOfSuspend is the manager that applies spec.suspend from a parent
// (a server-side apply, or the Flux or Argo CD controller that applies the
// object from Git), "" when none: Pacto would fight it on every reconcile.
// A person's kubectl or flux edit is an update, not a parent.
func parentOfSuspend(entries []metav1.ManagedFieldsEntry) string {
	for _, e := range entries {
		if e.Subresource != "" || e.FieldsV1 == nil {
			continue
		}
		var fields map[string]any
		_ = json.Unmarshal(e.FieldsV1.GetRawBytes(), &fields) // an unreadable entry says nothing
		spec, _ := fields["f:spec"].(map[string]any)
		if _, ok := spec["f:suspend"]; !ok {
			continue
		}
		if e.Operation == metav1.ManagedFieldsOperationApply || e.Manager == "kustomize-controller" || e.Manager == "helm-controller" ||
			strings.HasPrefix(e.Manager, "argocd") {
			return e.Manager
		}
	}
	return ""
}

// ReadJudge lists every Pacto through r and builds the operator's impact read
// of the declared objects. A list that fails judges everything unverified.
func ReadJudge(ctx context.Context, r client.Reader, now time.Time) *delivery.GateJudge {
	list := &unstructured.UnstructuredList{}
	list.SetGroupVersionKind(gvkPactoList)
	err := r.List(ctx, list)
	var pactos []delivery.PactoView
	tracking := map[string]string{}
	if err == nil {
		b, _ := list.MarshalJSON()
		pactos, err = delivery.DecodePactos(b)
		for _, u := range list.Items {
			if id := u.GetAnnotations()[delivery.ArgoTrackingAnnotation]; id != "" {
				tracking[u.GetNamespace()+"/"+u.GetName()] = id
			}
		}
	}
	return delivery.NewGateJudge(ctx, pactos, tracking, err, now)
}

// AnnotationsWriter is the manager whose managedFields entry last wrote the
// object's metadata.annotations, "" when no entry says.
func AnnotationsWriter(entries []metav1.ManagedFieldsEntry) string {
	who, at := "", time.Time{}
	for _, e := range entries {
		if e.Time != nil && e.FieldsV1 != nil && e.Time.After(at) && strings.Contains(string(e.FieldsV1.GetRawBytes()), `"f:annotations"`) {
			who, at = e.Manager, e.Time.Time
		}
	}
	return who
}
