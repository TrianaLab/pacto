/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package admission

import (
	"context"
	"encoding/json"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// operatorSA is the operator's account in the release setup renders.
const operatorSA = "system:serviceaccount:pacto-system:d-pacto-operator"

// fluxObject creates a Kustomization or HelmRelease as admin with annotations
// and labels.
func fluxObject(t *testing.T, apiVersion, kind string, annotations, labels map[string]string) *unstructured.Unstructured {
	t.Helper()
	u := obj(apiVersion, kind, uniq("flux-gate"), labels, map[string]any{"interval": "1m", "path": "./deploy"})
	u.SetAnnotations(annotations)
	return declare(t, u)
}

// declare creates u as admin and has the operator set its gate and
// delivery annotations, as it does from a published adoption step: the
// adoption-annotations policy refuses them from anyone else.
func declare(t *testing.T, u *unstructured.Unstructured) *unstructured.Unstructured {
	t.Helper()
	anns := u.GetAnnotations()
	set := map[string]string{}
	for _, k := range []string{"pacto.trianalab.io/gate", "pacto.trianalab.io/delivery"} {
		if v, ok := anns[k]; ok {
			set[k] = v
			delete(anns, k)
		}
	}
	u.SetAnnotations(anns)
	u = mustCreate(t, admin, u)
	if len(set) > 0 {
		patch, _ := json.Marshal(map[string]any{"metadata": map[string]any{"annotations": set}})
		allowed(t, mergePatch(as(operatorSA), u, string(patch)))
	}
	return u
}

func mergePatch(c client.Client, u *unstructured.Unstructured, patch string) error {
	return c.Patch(context.Background(), u, client.RawPatch("application/merge-patch+json", []byte(patch)))
}

// outOfBounds starts the refusal of either policy that narrows the
// operator's Flux writes: the Flux gate's or the adoption declarations'.
const outOfBounds = "ControllerOutOfBounds: the "

// declPatch is what applying a published adoption gate step patches.
const declPatch = `{"metadata":{"annotations":{"pacto.trianalab.io/gate":"impact","pacto.trianalab.io/adoption-tag":"kustomization.a.b-1"}}}`

const holdPatch = `{"spec":{"suspend":true},"metadata":{"annotations":{"pacto.trianalab.io/held":"blocked: GateFailed"}}}`

// TestFluxGateAdmissionNarrowsTheOperator: on a declared, unadopted Flux
// object the operator may hold and lift by spec.suspend and the held
// annotation, and set the annotations of a published adoption declaration,
// and nothing else; on an undeclared or adopted object it may hold nothing.
// A person is not this policy's concern.
func TestFluxGateAdmissionNarrowsTheOperator(t *testing.T) {
	gate := map[string]string{"pacto.trianalab.io/gate": "impact"}
	op := as(operatorSA)
	for _, k := range [][2]string{{"kustomize.toolkit.fluxcd.io/v1", "Kustomization"}, {"helm.toolkit.fluxcd.io/v2", "HelmRelease"}} {
		u := fluxObject(t, k[0], k[1], gate, nil)
		allowed(t, mergePatch(op, u, holdPatch))
		allowed(t, mergePatch(op, u, `{"spec":{"suspend":null},"metadata":{"annotations":{"pacto.trianalab.io/held":null}}}`))
		denied(t, mergePatch(op, u, `{"spec":{"path":"./other"}}`), outOfBounds)                                                  // the Flux gate or the adoption declarations policy
		denied(t, mergePatch(op, u, `{"metadata":{"annotations":{"team":"payments"}}}`), outOfBounds)                             // the Flux gate or the adoption declarations policy
		denied(t, mergePatch(op, u, `{"metadata":{"labels":{"delivery.pacto.trianalab.io/apply-ref":"payments"}}}`), outOfBounds) // the Flux gate or the adoption declarations policy
		allowed(t, mergePatch(as("alice"), u, `{"spec":{"path":"./other"}}`))

		undeclared := fluxObject(t, k[0], k[1], nil, nil)
		denied(t, mergePatch(op, undeclared, holdPatch), "declares the gate and is not adopted")
		// A published adoption declaration: the operator sets and removes its annotations, changing nothing else.
		allowed(t, mergePatch(op, undeclared, declPatch))
		allowed(t, mergePatch(op, undeclared, `{"metadata":{"annotations":{"pacto.trianalab.io/gate":null}}}`))
		adopted := fluxObject(t, k[0], k[1], gate, map[string]string{applyRef: "payments"})
		// The delivery -applier policy refuses it too: either refusal will do.
		denied(t, mergePatch(op, adopted, holdPatch), "")
	}
	// A declaration removed while Pacto held the object: Pacto may lift it.
	held := fluxObject(t, "kustomize.toolkit.fluxcd.io/v1", "Kustomization", map[string]string{"pacto.trianalab.io/held": "unverified"}, nil)
	allowed(t, mergePatch(op, held, `{"spec":{"suspend":null},"metadata":{"annotations":{"pacto.trianalab.io/held":null}}}`))
}

// TestArgoRefreshAdmissionNarrowsTheOperator: on an Argo CD Application the
// operator may set and drop only the refresh annotation, its own mark of the
// gate value it refreshed for and the annotations of a published adoption
// declaration; a person is not this policy's concern.
func TestArgoRefreshAdmissionNarrowsTheOperator(t *testing.T) {
	u := obj("argoproj.io/v1alpha1", "Application", uniq("argo-refresh"), nil, map[string]any{"project": "default"})
	u.SetAnnotations(map[string]string{"pacto.trianalab.io/gate": "impact"})
	u = declare(t, u)
	op := as(operatorSA)
	allowed(t, mergePatch(op, u, `{"metadata":{"annotations":{"argocd.argoproj.io/refresh":"hard","pacto.trianalab.io/gate-refreshed":"impact"}}}`))
	allowed(t, mergePatch(op, u, `{"metadata":{"annotations":{"argocd.argoproj.io/refresh":"hard","pacto.trianalab.io/gate-refreshed":null}}}`))
	allowed(t, mergePatch(op, u, declPatch))
	allowed(t, mergePatch(op, u, `{"metadata":{"annotations":{"pacto.trianalab.io/gate":null}}}`))
	for _, p := range []string{`{"spec":{"project":"other"}}`, `{"operation":{"sync":{}}}`, `{"metadata":{"annotations":{"team":"payments"}}}`,
		`{"metadata":{"labels":{"team":"payments"}}}`, `{"metadata":{"finalizers":["resources-finalizer.argocd.argoproj.io"]}}`} {
		denied(t, mergePatch(op, u, p), "the operator may change only")
	}
	allowed(t, mergePatch(as("alice"), u, `{"spec":{"project":"other"}}`))
}

// TestAdoptionDeclarationsAdmissionNarrowsTheOperator: without the Flux
// gate the operator changes a Kustomization or a HelmRelease only to apply
// a published adoption declaration's annotations.
func TestAdoptionDeclarationsAdmissionNarrowsTheOperator(t *testing.T) {
	op := as(operatorSA)
	for _, k := range [][2]string{{"kustomize.toolkit.fluxcd.io/v1", "Kustomization"}, {"helm.toolkit.fluxcd.io/v2", "HelmRelease"}} {
		u := fluxObject(t, k[0], k[1], nil, nil)
		u.SetNamespace("pacto-system") // outside the Flux gate's reach, so only this policy judges it
		u.SetName(uniq("adopt"))
		u.SetResourceVersion("")
		u = mustCreate(t, admin, u)
		allowed(t, mergePatch(op, u, declPatch))
		denied(t, mergePatch(op, u, `{"spec":{"path":"./other"}}`), "the operator may change only the adoption annotations")
		denied(t, mergePatch(op, u, `{"metadata":{"annotations":{"team":"payments"}}}`), "the operator may change only the adoption annotations")
	}
}

// TestAdoptionDeclarationsLeaveThePlatformInstalls: the operator's own
// platform installs, HelmReleases in its namespace labelled idp-installs,
// take their chart values from it; the label elsewhere, or added by the
// change, frees nothing.
func TestAdoptionDeclarationsLeaveThePlatformInstalls(t *testing.T) {
	op := as(operatorSA)
	install := map[string]string{"app.kubernetes.io/component": "idp-installs"}
	u := obj("helm.toolkit.fluxcd.io/v2", "HelmRelease", uniq("install"), install, map[string]any{"interval": "1m"})
	u.SetNamespace("pacto-system")
	u = mustCreate(t, admin, u)
	allowed(t, mergePatch(op, u, `{"spec":{"values":{"config":{"envoyGateway":{"extensionApis":{"enableBackend":true}}}}}}`))

	elsewhere := fluxObject(t, "helm.toolkit.fluxcd.io/v2", "HelmRelease", nil, install)
	denied(t, mergePatch(op, elsewhere, `{"spec":{"interval":"2m"}}`), outOfBounds)

	plain := obj("helm.toolkit.fluxcd.io/v2", "HelmRelease", uniq("install"), nil, map[string]any{"interval": "1m"})
	plain.SetNamespace("pacto-system")
	plain = mustCreate(t, admin, plain)
	denied(t, mergePatch(op, plain, `{"metadata":{"labels":{"app.kubernetes.io/component":"idp-installs"}},"spec":{"interval":"2m"}}`), outOfBounds)
}

// TestAdoptionAnnotationsOnlyFromTheOperator: a person, an agent or a
// GitOps tool applying Git never adds, changes or removes the gate or
// delivery annotation of an Application, Kustomization or HelmRelease; the
// operator applies them from the published adoption step. Any other write
// keeps the values it found.
func TestAdoptionAnnotationsOnlyFromTheOperator(t *testing.T) {
	const refused = "WrittenOutsideBlock: only the operator writes pacto.trianalab.io/gate"
	for _, k := range [][2]string{{"argoproj.io/v1alpha1", "Application"}, {"kustomize.toolkit.fluxcd.io/v1", "Kustomization"}, {"helm.toolkit.fluxcd.io/v2", "HelmRelease"}} {
		hand := obj(k[0], k[1], uniq("hand"), nil, map[string]any{"interval": "1m", "project": "default"})
		hand.SetAnnotations(map[string]string{"pacto.trianalab.io/delivery": "oci"})
		denied(t, as("alice").Create(t.Context(), hand), refused)
		denied(t, admin.Create(t.Context(), hand), refused)

		u := fluxObject(t, k[0], k[1], map[string]string{"pacto.trianalab.io/gate": "impact"}, nil)
		denied(t, mergePatch(as("alice"), u, `{"metadata":{"annotations":{"pacto.trianalab.io/delivery":"oci"}}}`), refused)
		denied(t, mergePatch(as("alice"), u, `{"metadata":{"annotations":{"pacto.trianalab.io/gate":null}}}`), refused)
		denied(t, mergePatch(as("kustomize-controller"), u, `{"metadata":{"annotations":{"pacto.trianalab.io/gate":"none"}}}`), refused)
		allowed(t, mergePatch(as("alice"), u, `{"metadata":{"annotations":{"team":"payments"}}}`))
		allowed(t, mergePatch(as(operatorSA), u, `{"metadata":{"annotations":{"pacto.trianalab.io/gate":null}}}`))
	}
}
