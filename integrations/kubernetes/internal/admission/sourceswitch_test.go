/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package admission

import (
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

const (
	declaresOCI = "pacto.trianalab.io/delivery"
	gitURL      = "https://git.example/payments.git"
	agentSA     = "system:serviceaccount:agents:bot"
)

// declaredApp creates, as admin, an Application applying from Git that
// declares the OCI switch, labelled when labelled is set.
func declaredApp(t *testing.T, declared, labelled bool) *unstructured.Unstructured {
	t.Helper()
	u := obj("argoproj.io/v1alpha1", "Application", uniq("adopt"), nil, map[string]any{
		"project":     "payments",
		"destination": map[string]any{"server": "https://kubernetes.default.svc", "namespace": ns},
		"source":      map[string]any{"repoURL": gitURL, "targetRevision": "main", "path": "deploy"}})
	if declared {
		u.SetAnnotations(map[string]string{declaresOCI: "oci"})
	}
	if labelled {
		u.SetLabels(map[string]string{applyRef: "payments-prod"})
		u.Object["spec"].(map[string]any)["source"] = map[string]any{"repoURL": "oci://reg.example/apps/payments-deploy", "targetRevision": digestA, "path": "."}
	}
	return mustCreate(t, admin, u)
}

const (
	adoptPatch   = `{"metadata":{"labels":{"delivery.pacto.trianalab.io/apply-ref":"payments-prod"}},"spec":{"source":{"repoURL":"oci://reg.example/apps/payments-deploy","targetRevision":"` + digestA + `","path":"."}}}`
	releasePatch = `{"metadata":{"labels":{"delivery.pacto.trianalab.io/apply-ref":null}},"spec":{"source":{"repoURL":"` + gitURL + `","targetRevision":"main","path":"deploy"}}}`
)

// TestAdoptAdmissionRefusesDestinationChange: the promoter's adopt moves
// spec.source to the signed bundle and labels the Application, and nothing
// else: never destination, project or sources, never a source that is not
// an oci:// repository at a digest.
func TestAdoptAdmissionRefusesDestinationChange(t *testing.T) {
	ctrl := as(controller)
	for name, extra := range map[string]string{
		"destination": `,"destination":{"server":"https://elsewhere","namespace":"prod"}`,
		"project":     `,"project":"default"`,
		"sources":     `,"sources":[{"repoURL":"oci://reg.example/other"}]`,
	} {
		t.Run(name, func(t *testing.T) {
			u := declaredApp(t, true, false)
			patch := `{"metadata":{"labels":{"delivery.pacto.trianalab.io/apply-ref":"payments-prod"}},"spec":{"source":{"repoURL":"oci://reg.example/apps/payments-deploy","targetRevision":"` + digestA + `","path":"."}` + extra + `}}`
			denied(t, mergePatch(ctrl, u, patch), "")
		})
	}
	denied(t, mergePatch(ctrl, declaredApp(t, true, false), `{"metadata":{"labels":{"delivery.pacto.trianalab.io/apply-ref":"payments-prod"}},"spec":{"source":{"repoURL":"https://git.example/other.git","targetRevision":"`+digestA+`"}}}`), "")
	denied(t, mergePatch(ctrl, declaredApp(t, true, false), `{"metadata":{"labels":{"delivery.pacto.trianalab.io/apply-ref":"payments-prod"}},"spec":{"source":{"repoURL":"oci://reg.example/apps/payments-deploy","targetRevision":"main"}}}`), "")
	denied(t, mergePatch(ctrl, declaredApp(t, true, false), `{"metadata":{"labels":{"delivery.pacto.trianalab.io/apply-ref":"payments-prod"}},"spec":{"source":{"repoURL":"oci://reg.example/apps/payments-deploy","targetRevision":"`+digestA+`","chart":"other"}}}`), "")
	allowed(t, mergePatch(ctrl, declaredApp(t, true, false), adoptPatch))
}

// TestAdoptAdmissionRefusesPersonAgentAndUndeclared: the same adopt patch
// from a person, from an agent, or from the promoter on an Application that
// does not declare the switch is refused.
func TestAdoptAdmissionRefusesPersonAgentAndUndeclared(t *testing.T) {
	denied(t, mergePatch(as("alice"), declaredApp(t, true, false), adoptPatch), "")
	denied(t, mergePatch(as(agentSA), declaredApp(t, true, false), adoptPatch), "")
	denied(t, mergePatch(as("alice", agents), declaredApp(t, true, false), adoptPatch), "")
	denied(t, mergePatch(as(controller), declaredApp(t, false, false), adoptPatch), "")
}

// TestReleaseAdmissionOnlyPromoterDropsLabel: only the promoter drops the
// apply-ref label, and only once the declaration is gone.
func TestReleaseAdmissionOnlyPromoterDropsLabel(t *testing.T) {
	denied(t, mergePatch(as("alice"), declaredApp(t, false, true), releasePatch), "")
	denied(t, mergePatch(as(agentSA), declaredApp(t, false, true), releasePatch), "")
	denied(t, mergePatch(as(controller), declaredApp(t, true, true), releasePatch), "")
	denied(t, mergePatch(as(controller), declaredApp(t, false, true), `{"metadata":{"labels":{"delivery.pacto.trianalab.io/apply-ref":null}},"spec":{"project":"default"}}`), "")
	allowed(t, mergePatch(as(controller), declaredApp(t, false, true), releasePatch))
}

// TestFluxSwitchAdmission: on a declared Kustomization the promoter moves
// sourceRef onto the pointer named after the label and path, and back once
// the declaration is gone; it creates and deletes only a managed pointer
// named after its label. Nobody else does any of it.
func TestFluxSwitchAdmission(t *testing.T) {
	ctrl := as(controller)
	ks := func(declared, labelled bool) *unstructured.Unstructured {
		u := obj("kustomize.toolkit.fluxcd.io/v1", "Kustomization", uniq("adopt"), nil, map[string]any{
			"sourceRef": map[string]any{"kind": "GitRepository", "name": "payments"}, "path": "./deploy", "interval": "1m"})
		if declared {
			u.SetAnnotations(map[string]string{declaresOCI: "oci"})
		}
		if labelled {
			u.SetLabels(map[string]string{applyRef: "payments-prod"})
			u.Object["spec"].(map[string]any)["sourceRef"] = map[string]any{"kind": "OCIRepository", "name": "payments-prod"}
		}
		return mustCreate(t, admin, u)
	}
	const adopt = `{"metadata":{"labels":{"delivery.pacto.trianalab.io/apply-ref":"payments-prod"}},"spec":{"sourceRef":{"kind":"OCIRepository","name":"payments-prod"},"path":"./"}}`
	const release = `{"metadata":{"labels":{"delivery.pacto.trianalab.io/apply-ref":null}},"spec":{"sourceRef":{"kind":"GitRepository","name":"payments"},"path":"./deploy"}}`
	allowed(t, mergePatch(ctrl, ks(true, false), adopt))
	denied(t, mergePatch(as("alice"), ks(true, false), adopt), "")
	denied(t, mergePatch(ctrl, ks(false, false), adopt), "")
	denied(t, mergePatch(ctrl, ks(true, false), `{"metadata":{"labels":{"delivery.pacto.trianalab.io/apply-ref":"payments-prod"}},"spec":{"sourceRef":{"kind":"OCIRepository","name":"other"}}}`), "")
	denied(t, mergePatch(ctrl, ks(true, false), `{"metadata":{"labels":{"delivery.pacto.trianalab.io/apply-ref":"payments-prod"}},"spec":{"sourceRef":{"kind":"OCIRepository","name":"payments-prod"},"suspend":true}}`), "")
	allowed(t, mergePatch(ctrl, ks(false, true), release))
	denied(t, mergePatch(ctrl, ks(true, true), release), "")
	denied(t, mergePatch(as("alice"), ks(false, true), release), "")

	pointer := func(name string) *unstructured.Unstructured {
		return obj("source.toolkit.fluxcd.io/v1", "OCIRepository", name,
			map[string]string{applyRef: "payments-prod", "delivery.pacto.trianalab.io/managed-by": "pacto"},
			map[string]any{"url": "oci://reg.example/apps/payments-deploy", "ref": map[string]any{"digest": digestA}})
	}
	mine := pointer("payments-prod")
	allowed(t, ctrl.Create(t.Context(), mine))
	denied(t, as("alice").Delete(t.Context(), mine), "only break-glass or the GitOps controller")
	allowed(t, ctrl.Delete(t.Context(), mine))
	denied(t, ctrl.Create(t.Context(), pointer("payments-other")), "only break-glass or the GitOps controller")
	unmanaged := pointer("payments-prod")
	unmanaged.SetLabels(map[string]string{applyRef: "payments-prod"})
	denied(t, ctrl.Create(t.Context(), unmanaged), "only break-glass or the GitOps controller")
}
