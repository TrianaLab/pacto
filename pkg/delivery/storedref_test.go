package delivery

import (
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/digest"
)

// TestEveryStoredReferenceIsADigest walks every GitOps source object Pacto
// writes or generates and checks each OCI reference it stores: an
// OCIRepository either has no ref (created suspended, until the promoter's
// first approved promote writes a digest admission checked, InvalidDigest)
// or a ref that is one digest. A tag survives only where a warning names it
// (the member chart under Argo CD, chartWarning), so a registry writer who
// moves a tag changes nothing Pacto stores. It counts the fields it checked.
func TestEveryStoredReferenceIsADigest(t *testing.T) {
	type object struct {
		from string
		obj  map[string]any
	}
	var objs []object
	for _, chart := range []bool{false, true} {
		for _, o := range FluxApplierObjects(FluxApplierInput{Service: "payments", Environment: "prod", Namespace: "payments",
			URL: "oci://ghcr.io/acme/deploy/payments", Chart: chart, Publisher: idpPublisher, TrustedRootSecret: TrustedRootSecretName}) {
			objs = append(objs, object{"FluxApplierObjects", o})
		}
	}
	flux := installOpts(InstallFlux)
	flux.Digest = testDigest
	for _, d := range docs(t, mustInstall(t, flux)) {
		objs = append(objs, object{"MemberInstall flux", d})
	}
	argo := mustInstall(t, installOpts(InstallArgoCD))
	for _, d := range docs(t, argo) {
		objs = append(objs, object{"MemberInstall argocd", d})
	}
	checked := 0
	for _, o := range objs {
		kind, _ := o.obj["kind"].(string)
		switch kind {
		case "OCIRepository":
			checked++
			ref, has := dig(o.obj, "spec").(map[string]any)["ref"]
			m, _ := ref.(map[string]any)
			if has && (len(m) != 1 || !digest.Valid(stringOf(m["digest"]))) {
				t.Errorf("%s: OCIRepository %v stores ref %v, not one digest", o.from, dig(o.obj, "metadata", "name"), ref)
			}
		case "ApplicationSet":
			checked++
			rev := stringOf(dig(o.obj, "spec", "template", "spec", "source", "targetRevision"))
			if !digest.Valid(rev) && !strings.Contains(strings.Join(argo.Warnings, " "), "by version "+rev) {
				t.Errorf("%s: the ApplicationSet follows %q and no warning names it", o.from, rev)
			}
		}
	}
	if checked != 6 {
		t.Fatalf("checked %d OCI reference fields, want 6 (2 applier pointers, 2 member chart sources, the bootstrap and the ApplicationSet): a new writer needs its case here", checked)
	}
}

func stringOf(v any) string { s, _ := v.(string); return s }
