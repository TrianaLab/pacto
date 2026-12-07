/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package admission

import (
	"context"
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
	return mustCreate(t, admin, u)
}

func mergePatch(c client.Client, u *unstructured.Unstructured, patch string) error {
	return c.Patch(context.Background(), u, client.RawPatch("application/merge-patch+json", []byte(patch)))
}

const holdPatch = `{"spec":{"suspend":true},"metadata":{"annotations":{"pacto.trianalab.io/held":"blocked: GateFailed"}}}`

// TestFluxGateAdmissionNarrowsTheOperator: on a declared, unadopted Flux
// object the operator may hold and lift by spec.suspend and the held
// annotation, and nothing else; on an undeclared or adopted object it may
// change nothing. A person is not this policy's concern.
func TestFluxGateAdmissionNarrowsTheOperator(t *testing.T) {
	gate := map[string]string{"pacto.trianalab.io/gate": "impact"}
	op := as(operatorSA)
	for _, k := range [][2]string{{"kustomize.toolkit.fluxcd.io/v1", "Kustomization"}, {"helm.toolkit.fluxcd.io/v2", "HelmRelease"}} {
		u := fluxObject(t, k[0], k[1], gate, nil)
		allowed(t, mergePatch(op, u, holdPatch))
		allowed(t, mergePatch(op, u, `{"spec":{"suspend":null},"metadata":{"annotations":{"pacto.trianalab.io/held":null}}}`))
		denied(t, mergePatch(op, u, `{"spec":{"path":"./other"}}`), "the Flux gate may change only")
		denied(t, mergePatch(op, u, `{"metadata":{"annotations":{"pacto.trianalab.io/gate":null}}}`), "the Flux gate may change only")
		denied(t, mergePatch(op, u, `{"metadata":{"labels":{"delivery.pacto.trianalab.io/apply-ref":"payments"}}}`), "the Flux gate may change only")
		allowed(t, mergePatch(as("alice"), u, `{"spec":{"path":"./other"}}`))

		undeclared := fluxObject(t, k[0], k[1], nil, nil)
		denied(t, mergePatch(op, undeclared, holdPatch), "declares the gate and is not adopted")
		adopted := fluxObject(t, k[0], k[1], gate, map[string]string{applyRef: "payments"})
		// The delivery -applier policy refuses it too: either refusal will do.
		denied(t, mergePatch(op, adopted, holdPatch), "")
	}
	// A declaration removed while Pacto held the object: Pacto may lift it.
	held := fluxObject(t, "kustomize.toolkit.fluxcd.io/v1", "Kustomization", map[string]string{"pacto.trianalab.io/held": "unverified"}, nil)
	allowed(t, mergePatch(op, held, `{"spec":{"suspend":null},"metadata":{"annotations":{"pacto.trianalab.io/held":null}}}`))
}

// TestArgoRefreshAdmissionNarrowsTheOperator: on an Argo CD Application the
// operator may set and drop only the refresh annotation and its own mark of
// the gate value it refreshed for; a person is not this policy's concern.
func TestArgoRefreshAdmissionNarrowsTheOperator(t *testing.T) {
	u := obj("argoproj.io/v1alpha1", "Application", uniq("argo-refresh"), nil, map[string]any{"project": "default"})
	u.SetAnnotations(map[string]string{"pacto.trianalab.io/gate": "impact"})
	u = mustCreate(t, admin, u)
	op := as(operatorSA)
	allowed(t, mergePatch(op, u, `{"metadata":{"annotations":{"argocd.argoproj.io/refresh":"hard","pacto.trianalab.io/gate-refreshed":"impact"}}}`))
	allowed(t, mergePatch(op, u, `{"metadata":{"annotations":{"argocd.argoproj.io/refresh":"hard","pacto.trianalab.io/gate-refreshed":null}}}`))
	for _, p := range []string{`{"spec":{"project":"other"}}`, `{"operation":{"sync":{}}}`, `{"metadata":{"annotations":{"pacto.trianalab.io/gate":null}}}`,
		`{"metadata":{"labels":{"team":"payments"}}}`, `{"metadata":{"finalizers":["resources-finalizer.argocd.argoproj.io"]}}`} {
		denied(t, mergePatch(op, u, p), "the operator may change only")
	}
	allowed(t, mergePatch(as("alice"), u, `{"spec":{"project":"other"}}`))
}
