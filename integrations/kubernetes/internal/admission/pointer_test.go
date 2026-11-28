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
)

const fluxUser = "system:serviceaccount:flux-system:kustomize-controller"

var labelled = map[string]string{applyRef: "payments"}

func ociRepo(name string) *unstructured.Unstructured {
	return obj("source.toolkit.fluxcd.io/v1", "OCIRepository", name, labelled, map[string]any{
		"url": "oci://reg.example/apps/payments", "ref": map[string]any{"digest": digestA}})
}

func kustomization(name string) *unstructured.Unstructured {
	return obj("kustomize.toolkit.fluxcd.io/v1", "Kustomization", name, labelled, map[string]any{
		"sourceRef": map[string]any{"kind": "OCIRepository", "name": "payments"}, "path": "./",
		"serviceAccountName": "payments-deployer"})
}

func helmRelease(name string) *unstructured.Unstructured {
	return obj("helm.toolkit.fluxcd.io/v2", "HelmRelease", name, labelled, map[string]any{
		"chartRef":           map[string]any{"kind": "OCIRepository", "name": "payments", "namespace": ns},
		"serviceAccountName": "payments-deployer"})
}

func argoApp(name string) *unstructured.Unstructured {
	return obj("argoproj.io/v1alpha1", "Application", name, labelled, map[string]any{
		"project":     "payments",
		"destination": map[string]any{"server": "https://kubernetes.default.svc", "namespace": ns},
		"source":      map[string]any{"repoURL": "reg.example/apps/payments", "targetRevision": digestA}})
}

// A labelled pointer, applier or Application is created and deleted only by
// break-glass or the GitOps controller: delete and recreate is an edit too.
func TestPointerCreateAndDelete(t *testing.T) {
	ctx := context.Background()
	const msg = "only break-glass or the GitOps controller creates or deletes"
	for _, mk := range []func(string) *unstructured.Unstructured{ociRepo, kustomization, helmRelease, argoApp} {
		denied(t, as("alice").Create(ctx, mk(uniq("p"))), msg)
		mine := mustCreate(t, as(fluxUser), mk(uniq("p")))
		denied(t, as("alice").Delete(ctx, mine), msg)
		allowed(t, as(fluxUser).Delete(ctx, mine))
		allowed(t, as("root", breakGlass).Delete(ctx, mustCreate(t, as("root", breakGlass), mk(uniq("p")))))
	}
	// An object without the label is none of delivery's business.
	plain := ociRepo(uniq("plain"))
	plain.SetLabels(nil)
	allowed(t, as("alice").Create(ctx, plain))
	allowed(t, as("alice").Delete(ctx, plain))
}

// Every field that decides what runs is guarded on update: OCIRepository
// spec.ignore, the Kustomization's account, cluster, suspension and
// decryption, the HelmRelease's chart source and values, the Application's
// destination and project.
func TestPointerGuardsWhatRuns(t *testing.T) {
	ctx := context.Background()
	for name, c := range map[string]struct {
		mk   func(string) *unstructured.Unstructured
		edit func(spec map[string]any)
		msg  string
	}{
		"ignore":             {ociRepo, func(s map[string]any) { s["ignore"] = "*" }, "decide what the Pacto delivery pointer runs"},
		"serviceAccountName": {kustomization, func(s map[string]any) { delete(s, "serviceAccountName") }, "decide what the Pacto delivery pointer runs"},
		"kubeConfig":         {kustomization, func(s map[string]any) { s["kubeConfig"] = map[string]any{"secretRef": map[string]any{"name": "x"}} }, "decide what the Pacto delivery pointer runs"},
		"suspend":            {kustomization, func(s map[string]any) { s["suspend"] = true }, "decide what the Pacto delivery pointer runs"},
		"decryption":         {kustomization, func(s map[string]any) { s["decryption"] = map[string]any{"provider": "sops"} }, "decide what the Pacto delivery pointer runs"},
		"chartRef.namespace": {helmRelease, func(s map[string]any) { s["chartRef"].(map[string]any)["namespace"] = "tenant-b" }, "the Pacto delivery pointer runs"},
		"values":             {helmRelease, func(s map[string]any) { s["values"] = map[string]any{"replicas": 3} }, "decide what the Pacto delivery pointer runs"},
		"destination":        {argoApp, func(s map[string]any) { s["destination"] = map[string]any{"server": "https://elsewhere"} }, "decide what the Pacto delivery pointer runs"},
		"project":            {argoApp, func(s map[string]any) { s["project"] = "default" }, "decide what the Pacto delivery pointer runs"},
	} {
		t.Run(name, func(t *testing.T) {
			u := mustCreate(t, as(fluxUser), c.mk(uniq("g")))
			c.edit(u.Object["spec"].(map[string]any))
			denied(t, as("alice").Update(ctx, u), c.msg)
			allowed(t, as("root", breakGlass).Update(ctx, u))
		})
	}
}

// spec.verify decides whose signature a pointer accepts: only break-glass
// changes it, the GitOps controller included. The promoter sets or clears
// exactly spec.verify.trustedRootSecretRef, and only on a pointer it created.
func TestPointerGuardsVerify(t *testing.T) {
	ctx := context.Background()
	const msg = "decide what the Pacto delivery pointer runs and whose signature it accepts"
	mk := func(managed bool) *unstructured.Unstructured {
		u := ociRepo(uniq("v"))
		u.Object["spec"].(map[string]any)["verify"] = map[string]any{"provider": "cosign"}
		if managed {
			u.SetLabels(map[string]string{applyRef: "payments", "delivery.pacto.trianalab.io/managed-by": "pacto"})
		}
		return mustCreate(t, as(fluxUser), u)
	}
	edit := func(u *unstructured.Unstructured, f func(v map[string]any)) *unstructured.Unstructured {
		c := u.DeepCopy()
		f(c.Object["spec"].(map[string]any)["verify"].(map[string]any))
		return c
	}
	provider := func(v map[string]any) { v["provider"] = "notation" }
	root := func(v map[string]any) { v["trustedRootSecretRef"] = map[string]any{"name": "pacto-trusted-root"} }

	theirs := mk(false)
	denied(t, as("alice").Update(ctx, edit(theirs, provider)), msg)
	denied(t, as(fluxUser).Update(ctx, edit(theirs, provider)), msg)
	// promoter-writes refuses it too: either policy may answer first.
	denied(t, as(controller).Update(ctx, edit(theirs, root)), "is forbidden")

	mine := mk(true)
	denied(t, as(controller).Update(ctx, edit(mine, provider)), msg)
	denied(t, as("alice").Update(ctx, edit(mine, root)), msg)
	withRoot := edit(mine, root)
	allowed(t, as(controller).Update(ctx, withRoot))
	cleared := edit(withRoot, func(v map[string]any) { delete(v, "trustedRootSecretRef") })
	allowed(t, as(controller).Update(ctx, cleared))
	allowed(t, as("root", breakGlass).Update(ctx, edit(cleared, provider)))
}

// pacto-trusted-root is written only by the promoter or break-glass: a
// namespace editor cannot swap the root a pointer verifies against.
func TestTrustedRootSecretIsThePromoters(t *testing.T) {
	ctx := context.Background()
	const msg = "only the promoter or break-glass changes it"
	secret := func(name string) *unstructured.Unstructured {
		u := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "v1", "kind": "Secret",
			"stringData": map[string]any{"trusted_root.json": "{}"}}}
		u.SetNamespace(ns)
		u.SetName(name)
		return u
	}
	denied(t, as("alice").Create(ctx, secret("pacto-trusted-root")), msg)
	s := mustCreate(t, as(controller), secret("pacto-trusted-root"))
	s.Object["stringData"] = map[string]any{"trusted_root.json": `{"attacker":true}`}
	denied(t, as("alice").Update(ctx, s), msg)
	denied(t, as("alice").Delete(ctx, s), msg)
	allowed(t, as("root", breakGlass).Update(ctx, s))
	allowed(t, as(controller).Delete(ctx, s))
	// Deleting the namespace deletes it: the namespace controller and the
	// garbage collector may, though neither may write it.
	for _, lifecycle := range []string{nsCtrl, "system:serviceaccount:kube-system:generic-garbage-collector"} {
		denied(t, as(lifecycle).Create(ctx, secret("pacto-trusted-root")), msg)
		allowed(t, as(lifecycle).Delete(ctx, mustCreate(t, as(controller), secret("pacto-trusted-root"))))
	}
	// Any other Secret is none of delivery's business.
	other := secret(uniq("other"))
	allowed(t, as("alice").Create(ctx, other))
	allowed(t, as("alice").Delete(ctx, other))
}

// The promoter's one exception on a pointer it created: set
// spec.verify.trustedRootSecretRef to pacto-trusted-root, or remove it when it
// named that Secret, on a pointer that keeps spec.verify. Any other name, any
// other verify field, and adding or dropping spec.verify are refused: a
// break-glass drop of spec.verify is final for that pointer.
func TestPointerPromoterTrustedRootOnly(t *testing.T) {
	ctx := context.Background()
	const msg = "decide what the Pacto delivery pointer runs and whose signature it accepts"
	managed := map[string]string{applyRef: "payments", "delivery.pacto.trianalab.io/managed-by": "pacto"}
	mk := func(verify map[string]any) *unstructured.Unstructured {
		u := ociRepo(uniq("r"))
		if verify != nil {
			u.Object["spec"].(map[string]any)["verify"] = verify
		}
		u.SetLabels(managed)
		return mustCreate(t, as(fluxUser), u)
	}
	edit := func(u *unstructured.Unstructured, f func(spec map[string]any)) *unstructured.Unstructured {
		c := u.DeepCopy()
		f(c.Object["spec"].(map[string]any))
		return c
	}
	verifying := func() map[string]any {
		return map[string]any{"provider": "cosign",
			"matchOIDCIdentity": []any{map[string]any{"issuer": "^https://ci$", "subject": "^ci$"}}}
	}
	setRoot := func(name string) func(map[string]any) {
		return func(s map[string]any) {
			s["verify"].(map[string]any)["trustedRootSecretRef"] = map[string]any{"name": name}
		}
	}

	p := mk(verifying())
	withRoot := edit(p, setRoot("pacto-trusted-root"))
	allowed(t, as(controller).Update(ctx, withRoot))
	cleared := edit(withRoot, func(s map[string]any) { delete(s["verify"].(map[string]any), "trustedRootSecretRef") })
	allowed(t, as(controller).Update(ctx, cleared))

	denied(t, as(controller).Update(ctx, edit(cleared, setRoot("attacker-root"))), msg)
	denied(t, as(controller).Update(ctx, edit(cleared, func(s map[string]any) {
		s["verify"].(map[string]any)["matchOIDCIdentity"] = []any{map[string]any{"issuer": ".*", "subject": ".*"}}
	})), msg)
	denied(t, as(controller).Update(ctx, edit(cleared, func(s map[string]any) { delete(s, "verify") })), msg)

	// A pointer whose spec.verify is gone stays without one.
	bare := mk(nil)
	denied(t, as(controller).Update(ctx, edit(bare, func(s map[string]any) {
		s["verify"] = map[string]any{"provider": "cosign", "trustedRootSecretRef": map[string]any{"name": "pacto-trusted-root"}}
	})), msg)
}
