/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package crossplaneadapter

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	k8svalidation "k8s.io/apimachinery/pkg/util/validation"
	sigsyaml "sigs.k8s.io/yaml"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/xrdoffering"
	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/evidence"
)

var (
	svc     = delivery.ServiceRef{Domain: "billing", Name: "invoices"}
	classes = []string{"large", "small"}
)

// xrd reads one testdata XRD.
func xrd(t *testing.T, name string) unstructured.Unstructured {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	var u unstructured.Unstructured
	if err := sigsyaml.Unmarshal(data, &u.Object); err != nil {
		t.Fatal(err)
	}
	return u
}

func xrds(t *testing.T) []unstructured.Unstructured {
	return []unstructured.Unstructured{xrd(t, "xrd-v2.yaml"), xrd(t, "xrd-legacy.yaml")}
}

// change is a stateful update of invoices' database in staging.
func change(action string) delivery.ProvisionChange {
	return delivery.ProvisionChange{Action: action, Namespace: "team-billing",
		Name:          delivery.ResourceName(svc.Domain, svc.Name, "database", "staging"),
		Configuration: "database", Offering: "postgresqlinstance", Class: "small", Stateful: true,
		DeletionPolicy: delivery.DeletionOrphan}
}

func render(t *testing.T, c delivery.ProvisionChange, env string, seq int64) *unstructured.Unstructured {
	t.Helper()
	obj, err := Render(c, map[string]any{"storageGB": float64(20), "class": c.Class}, classes, nil, svc, env, seq, "rec-1", xrds(t))
	if err != nil {
		t.Fatal(err)
	}
	return obj
}

// own is the object the adapter wrote for change at seq.
func own(t *testing.T, seq int64) *unstructured.Unstructured {
	obj := render(t, change(delivery.ProvisionCreate), "staging", seq)
	obj.SetManagedFields([]metav1.ManagedFieldsEntry{{Manager: FieldManager}, {Manager: "apiextensions.crossplane.io/composite"}})
	return obj
}

func str(t *testing.T, u *unstructured.Unstructured, path ...string) string {
	t.Helper()
	s, _, _ := unstructured.NestedString(u.Object, path...)
	return s
}

func TestRenderV2XR(t *testing.T) {
	obj := render(t, change(delivery.ProvisionCreate), "staging", 7)
	if obj.GetAPIVersion() != "database.acme.io/v1beta1" || obj.GetKind() != "PostgreSQLInstance" {
		t.Fatalf("gvk = %s %s", obj.GetAPIVersion(), obj.GetKind())
	}
	if obj.GetNamespace() != "team-billing" || obj.GetName() != change("").Name {
		t.Fatalf("object = %s/%s", obj.GetNamespace(), obj.GetName())
	}
	if got := str(t, obj, xrCompositionRef...); got != "small" {
		t.Errorf("compositionRef = %q", got)
	}
	if v, _, _ := unstructured.NestedFieldNoCopy(obj.Object, "spec", "storageGB"); v != float64(20) {
		t.Errorf("storageGB = %v", v)
	}
	if _, found, _ := unstructured.NestedFieldNoCopy(obj.Object, "spec", "class"); found {
		t.Error("class reached spec")
	}
	if _, found, _ := unstructured.NestedFieldNoCopy(obj.Object, "spec", "compositionRef"); found {
		t.Error("a v2 XR carries the legacy compositionRef")
	}
	want := map[string]string{LabelDomain: "billing", LabelService: "invoices", LabelConfiguration: "database",
		LabelEnvironment: "staging", LabelOffering: "postgresqlinstance"}
	if fmt.Sprint(obj.GetLabels()) != fmt.Sprint(want) {
		t.Errorf("labels = %v", obj.GetLabels())
	}
	a := obj.GetAnnotations()
	if a[AnnotationDeletionPolicy] != "Orphan" || a[AnnotationIntentSeq] != "7" || a[AnnotationIntentRecord] != "rec-1" {
		t.Errorf("annotations = %v", a)
	}
}

func TestRenderLegacyClaim(t *testing.T) {
	c := change(delivery.ProvisionCreate)
	c.Offering = "bucket"
	obj := render(t, c, "staging", 1)
	if obj.GetAPIVersion() != "storage.acme.io/v1" || obj.GetKind() != "Bucket" {
		t.Fatalf("gvk = %s %s", obj.GetAPIVersion(), obj.GetKind())
	}
	if str(t, obj, claimCompositionRef...) != "small" || str(t, obj, claimSecretRef...) != c.Name {
		t.Errorf("claim refs = %v", obj.Object["spec"])
	}
	if _, found, _ := unstructured.NestedFieldNoCopy(obj.Object, "spec", "crossplane"); found {
		t.Error("a Claim carries spec.crossplane")
	}
}

// TestRenderXRNamesNoConnectionSecret: Crossplane v2's XR CRD has no
// spec.crossplane.writeConnectionSecretToRef (its Composition composes the
// Secret), so the apiserver would prune it; a Claim still names one.
func TestRenderXRNamesNoConnectionSecret(t *testing.T) {
	obj := render(t, change(delivery.ProvisionCreate), "staging", 1)
	if _, found, _ := unstructured.NestedFieldNoCopy(obj.Object, "spec", "crossplane", "writeConnectionSecretToRef"); found {
		t.Errorf("the v2 XR names a connection Secret: %v", obj.Object["spec"])
	}
}

func TestAdapterRefusesClassOutsideEnum(t *testing.T) {
	for _, class := range []string{"huge", ""} {
		c := change(delivery.ProvisionCreate)
		c.Class = class
		_, err := Render(c, map[string]any{"class": class}, classes, nil, svc, "staging", 1, "r", xrds(t))
		if !errors.Is(err, ErrClassNotOffered) {
			t.Errorf("class %q: err = %v", class, err)
		}
	}
}

func TestRenderAmbiguousSlug(t *testing.T) {
	two := append(xrds(t), xrd(t, "xrd-v2.yaml"))
	if _, err := Render(change(delivery.ProvisionCreate), nil, classes, nil, svc, "staging", 1, "r", two); !errors.Is(err, ErrAmbiguousSlug) {
		t.Errorf("err = %v", err)
	}
	c := change(delivery.ProvisionCreate)
	c.Offering = "redis"
	if _, err := Render(c, nil, classes, nil, svc, "staging", 1, "r", xrds(t)); !errors.Is(err, ErrNoXRD) {
		t.Errorf("err = %v", err)
	}
}

// TestRenderRefusesLegacyClusterXRD: a legacy cluster-scoped XR with no
// claim, of a v1 XRD or of a v2 one scoped LegacyCluster, is refused.
func TestRenderRefusesLegacyClusterXRD(t *testing.T) {
	legacyXR := xrd(t, "xrd-legacy.yaml")
	unstructured.RemoveNestedField(legacyXR.Object, "spec", "claimNames")
	legacyV2 := xrd(t, "xrd-v2.yaml")
	_ = unstructured.SetNestedField(legacyV2.Object, "LegacyCluster", "spec", "scope")
	for name, x := range map[string]unstructured.Unstructured{"xbucket": legacyXR, "postgresqlinstance": legacyV2} {
		c := change(delivery.ProvisionCreate)
		c.Offering = name
		if _, err := Render(c, nil, classes, nil, svc, "staging", 1, "r", []unstructured.Unstructured{x}); !errors.Is(err, ErrNotNamespaced) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

// TestRenderClusterScopedXR: the XR of a Cluster v2 XRD sits in no
// namespace, is named for the change's namespace and name
// (delivery.ClusterResourceName) and labels the namespace it serves.
func TestRenderClusterScopedXR(t *testing.T) {
	x := xrd(t, "xrd-v2.yaml")
	_ = unstructured.SetNestedField(x.Object, "Cluster", "spec", "scope")
	c := change(delivery.ProvisionCreate)
	obj, err := Render(c, map[string]any{"class": "small"}, classes, nil, svc, "staging", 1, "r", []unstructured.Unstructured{x})
	if err != nil || obj.GetNamespace() != "" || obj.GetName() != delivery.ClusterResourceName(c.Namespace, c.Name) ||
		obj.GetLabels()[adapterkit.LabelNamespace] != c.Namespace || obj.GetLabels()[LabelService] != "invoices" {
		t.Fatalf("Render = %v, %v", obj, err)
	}
	if obj, _ := Render(c, map[string]any{"class": "small"}, classes, nil, svc, "staging", 1, "r", xrds(t)); obj.GetLabels()[adapterkit.LabelNamespace] != "" {
		t.Errorf("a namespaced XR labels its namespace: %v", obj.GetLabels())
	}
}

func TestRenderRefusesXRDWithoutReferenceableVersion(t *testing.T) {
	x := xrd(t, "xrd-v2.yaml")
	_ = unstructured.SetNestedSlice(x.Object, []any{map[string]any{"name": "v1", "served": true}}, "spec", "versions")
	_, err := Render(change(delivery.ProvisionCreate), nil, classes, nil, svc, "staging", 1, "r", []unstructured.Unstructured{x})
	if !errors.Is(err, ErrNoVersion) {
		t.Errorf("err = %v", err)
	}
}

func TestRenderHashesDomainLabel(t *testing.T) {
	d := delivery.ServiceRef{Domain: "ghcr.io/acme", Name: "invoices"}
	obj, err := Render(change(delivery.ProvisionCreate), nil, classes, nil, d, "staging", 1, "r", xrds(t))
	if err != nil {
		t.Fatal(err)
	}
	v := obj.GetLabels()[LabelDomain]
	if len(v) != 16 || len(k8svalidation.IsValidLabelValue(v)) != 0 {
		t.Errorf("domain label = %q", v)
	}
}

func writable(t *testing.T, existing *unstructured.Unstructured, action string, seq int64) (bool, string) {
	t.Helper()
	return Writable(existing, action, change(action), svc, "staging", seq)
}

func refused(t *testing.T, existing *unstructured.Unstructured, action, want string) {
	t.Helper()
	if ok, why := writable(t, existing, action, 9); ok || !strings.Contains(why, want) {
		t.Errorf("%s: ok=%v why=%q, want %q", action, ok, why, want)
	}
}

// TestAdapterKeepsAGitOpsMarkedXR: an Argo CD tracking id or a Flux label
// on an XR the adapter owns takes nothing away from its block.
func TestAdapterKeepsAGitOpsMarkedXR(t *testing.T) {
	argo := own(t, 1)
	argo.SetAnnotations(map[string]string{"argocd.argoproj.io/tracking-id": "billing:database.acme.io/PostgreSQLInstance:team-billing/" + argo.GetName()})
	flux := own(t, 1)
	labels := flux.GetLabels()
	labels["kustomize.toolkit.fluxcd.io/name"], labels["kustomize.toolkit.fluxcd.io/namespace"] = "infra", "flux-system"
	flux.SetLabels(labels)
	for _, obj := range []*unstructured.Unstructured{argo, flux} {
		if ok, why := writable(t, obj, delivery.ProvisionUpdate, 9); !ok {
			t.Errorf("%v: %s", obj.GetLabels(), why)
		}
	}
}

func TestAdapterSkipsForeignFieldManager(t *testing.T) {
	obj := own(t, 1)
	obj.SetManagedFields([]metav1.ManagedFieldsEntry{{Manager: "kubectl-client-side-apply"}})
	refused(t, obj, delivery.ProvisionUpdate, notOurs)
}

func TestAdapterRefusesUnlabelledExistingXR(t *testing.T) {
	obj := own(t, 1)
	obj.SetLabels(nil)
	refused(t, obj, delivery.ProvisionUpdate, notOurs)
}

func TestAdapterRefusesXROfOtherService(t *testing.T) {
	obj := own(t, 1)
	labels := obj.GetLabels()
	labels[LabelDomain] = "payments"
	obj.SetLabels(labels)
	refused(t, obj, delivery.ProvisionUpdate, notOurs)
}

func TestAdapterCreateOnExistingRefused(t *testing.T) {
	refused(t, own(t, 1), delivery.ProvisionCreate, notOurs)
}

func TestAdapterRefusesOlderSeq(t *testing.T) {
	refused(t, own(t, 9), delivery.ProvisionUpdate, "superseded")
	refused(t, own(t, 12), delivery.ProvisionUpdate, "superseded: intent 12")
	obj := own(t, 1)
	obj.SetAnnotations(map[string]string{AnnotationIntentSeq: "x"})
	refused(t, obj, delivery.ProvisionUpdate, "unreadable")
}

func TestAdapterWritesOwnObject(t *testing.T) {
	for _, action := range []string{delivery.ProvisionUpdate, delivery.ProvisionReplace, delivery.ProvisionDelete} {
		if ok, why := writable(t, own(t, 3), action, 9); !ok {
			t.Errorf("%s: %s", action, why)
		}
	}
	obj := own(t, 3)
	obj.SetAnnotations(nil) // no seq stamped: nothing newer wrote it
	if ok, why := writable(t, obj, delivery.ProvisionUpdate, 9); !ok {
		t.Errorf("unstamped: %s", why)
	}
	if ok, _ := writable(t, nil, delivery.ProvisionCreate, 9); !ok {
		t.Error("create of an absent object refused")
	}
	refused(t, nil, delivery.ProvisionUpdate, "does not exist")
}

func TestAdapterDeleteSkipsForeignObject(t *testing.T) {
	obj := own(t, 1)
	obj.SetManagedFields(nil)
	refused(t, obj, delivery.ProvisionDelete, notOurs)
	ctl := true
	obj = own(t, 1)
	obj.SetOwnerReferences([]metav1.OwnerReference{{Kind: "Release", Name: "db", Controller: &ctl}, {Kind: "Other", Name: "x"}})
	refused(t, obj, delivery.ProvisionDelete, "managed by Operator")
}

func TestStatefulV2DeleteOrphans(t *testing.T) {
	obj := own(t, 1)
	opts, why := DeleteOptions(obj, change(delivery.ProvisionDelete))
	if why != "" || *opts.PropagationPolicy != metav1.DeletePropagationOrphan {
		t.Errorf("opts = %v, why = %q", opts, why)
	}
	stateless := change(delivery.ProvisionDelete)
	stateless.Stateful, stateless.DeletionPolicy = false, delivery.DeletionDelete
	if opts, _ := DeleteOptions(obj, stateless); *opts.PropagationPolicy != metav1.DeletePropagationBackground {
		t.Errorf("stateless opts = %v", opts)
	}
}

func TestAdapterLegacyClaimStatefulDeleteRefused(t *testing.T) {
	c := change(delivery.ProvisionDelete)
	c.Offering = "bucket"
	claim := render(t, c, "staging", 1)
	if _, why := DeleteOptions(claim, c); !strings.Contains(why, "cannot keep its resources") {
		t.Errorf("why = %q", why)
	}
	c.DeletionPolicy = delivery.DeletionDelete
	if opts, why := DeleteOptions(claim, c); why != "" || *opts.PropagationPolicy != metav1.DeletePropagationBackground {
		t.Errorf("stateless claim: %v %q", opts, why)
	}
}

func observed(spec map[string]any) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{"spec": spec}}
}

func TestMismatchesBounded(t *testing.T) {
	declared := map[string]any{}
	for i := range 25 {
		declared[fmt.Sprintf("k%02d", i)] = int64(i)
	}
	got := Mismatches(declared, nil, observed(map[string]any{}), nil)
	if len(got) != evidence.MaxProvisionMismatches || !slices.IsSorted(got) || got[0] != "k00" {
		t.Errorf("got %v", got)
	}
}

func TestMismatchesSkipWriteOnlyAndPassword(t *testing.T) {
	declared := map[string]any{"password": "hunter2", "auth": map[string]any{"token": "t"}, "size": int64(2)}
	got := Mismatches(declared, nil, observed(map[string]any{"size": int64(2)}), map[string]bool{"password": true, "auth": true})
	if len(got) != 0 {
		t.Errorf("got %v", got)
	}
}

func TestMismatchesArePathsOnly(t *testing.T) {
	declared := map[string]any{
		"class":   "small",
		"storage": map[string]any{"gb": float64(20), "tier": "fast-secret-value"},
		"same":    float64(3),
		"list":    []any{"a", "b"},
		"bad key": "v",
		"deep":    map[string]any{strings.Repeat("x", 300): "v"},
	}
	obs := observed(map[string]any{
		"storage": map[string]any{"gb": int64(10), "tier": "slow"},
		"same":    int64(3),
		"list":    []any{"a", "b"},
	})
	got := Mismatches(declared, nil, obs, nil)
	want := []string{"bad_key", ("deep." + strings.Repeat("x", 300))[:maxPath], "storage.gb", "storage.tier"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	grammar := regexp.MustCompile(`^[A-Za-z0-9_.\[\]-]{1,253}$`)
	for _, p := range got {
		if !grammar.MatchString(p) || strings.Contains(p, "secret-value") {
			t.Errorf("path %q", p)
		}
	}
}

func TestPhaseFromConditions(t *testing.T) {
	cond := func(kv ...string) *unstructured.Unstructured {
		var list []any
		for i := 0; i < len(kv); i += 2 {
			list = append(list, map[string]any{"type": kv[i], "status": kv[i+1]})
		}
		return &unstructured.Unstructured{Object: map[string]any{"status": map[string]any{"conditions": list}}}
	}
	behind := cond("Synced", "True", "Ready", "True")
	behind.SetGeneration(4)
	for _, c := range behind.Object["status"].(map[string]any)["conditions"].([]any) {
		c.(map[string]any)["observedGeneration"] = int64(3)
	}
	deleting := cond("Ready", "True")
	now := metav1.Now()
	deleting.SetDeletionTimestamp(&now)
	for name, tc := range map[string]struct {
		obj  *unstructured.Unstructured
		want evidence.ProvisionPhase
	}{
		"ready":                           {cond("Synced", "True", "Ready", "True"), evidence.PhaseReady},
		"synced false":                    {cond("Synced", "False", "Ready", "False"), evidence.PhaseFailed},
		"absent":                          {cond(), evidence.PhaseRequested},
		"ready, synced false":             {cond("Synced", "False", "Ready", "True"), evidence.PhaseFailed},
		"ready for an earlier generation": {behind, evidence.PhaseProvisioning},
		"creating":                        {cond("Synced", "True", "Ready", "False"), evidence.PhaseProvisioning},
		"being deleted":                   {deleting, evidence.PhaseDeleting},
	} {
		if got := Phase(tc.obj); got != tc.want {
			t.Errorf("%s: %s, want %s", name, got, tc.want)
		}
	}
}

// TestAdapterWritesBlockLabels: what the adapter writes carries the kernel's
// labelling contract (managed-by, block, block-version, service,
// environment) and the source annotation, beside the labels of this use; an
// offering with no version leaves the object unlabelled and unwritten.
func TestAdapterWritesBlockLabels(t *testing.T) {
	c := change(delivery.ProvisionCreate)
	c.OfferingRepository, c.OfferingDigest = "ghcr.io/acme/offerings/postgresqlinstance", "sha256:abc"
	obj := render(t, c, "staging", 1)
	if why := labelBlock(obj, c, svc, "staging", "1.2.0"); why != "" {
		t.Fatal(why)
	}
	l := obj.GetLabels()
	if l["app.kubernetes.io/managed-by"] != "pacto" || l["pacto.trianalab.io/block"] != "postgresqlinstance" || l["pacto.trianalab.io/block-version"] != "1.2.0" ||
		l[LabelService] != "invoices" || l[LabelEnvironment] != "staging" || l[LabelOffering] != "postgresqlinstance" {
		t.Errorf("labels = %v", l)
	}
	if a := obj.GetAnnotations(); a["pacto.trianalab.io/source"] != "ghcr.io/acme/offerings/postgresqlinstance@sha256:abc" || a[AnnotationIntentSeq] != "1" {
		t.Errorf("annotations = %v", a)
	}
	if why := labelBlock(render(t, c, "staging", 1), c, svc, "staging", ""); !strings.Contains(why, "ObjectNotLabeled") && !strings.Contains(why, "block-version") {
		t.Errorf("why = %q", why)
	}
	// A Stage-less environment intent names no service: its object is
	// labelled whole without one.
	if why := labelBlock(render(t, c, "pr-482", 1), c, delivery.ServiceRef{}, "pr-482", "1.2.0"); why != "" {
		t.Errorf("an environment's object was refused: %s", why)
	}
}

// TestRenderResolvesAnnotatedOffering pins that the adapter and the mapper
// resolve an offering slug with one rule: the annotation names http-route and
// oidc-auth, and postgresql keeps its kind.
func TestRenderResolvesAnnotatedOffering(t *testing.T) {
	named := func(kind, plural, annotation string) unstructured.Unstructured {
		x := xrd(t, "xrd-v2.yaml")
		x.SetName(plural + ".catalog.pacto.trianalab.io")
		_ = unstructured.SetNestedField(x.Object, kind, "spec", "names", "kind")
		_ = unstructured.SetNestedField(x.Object, plural, "spec", "names", "plural")
		if annotation != "" {
			x.SetAnnotations(map[string]string{xrdoffering.SlugAnnotation: annotation})
		}
		return x
	}
	all := []unstructured.Unstructured{named("Route", "routes", "http-route"),
		named("OIDCAuth", "oidcauths", "oidc-auth"), named("PostgreSQL", "postgresqls", "")}
	for i, offering := range []string{"http-route", "oidc-auth", "postgresql"} {
		o, err := xrdoffering.Map(&all[i], nil, nil, "6.5.0")
		if err != nil || o.Slug != offering {
			t.Fatalf("mapper slug %q, err %v, want %q", o.Slug, err, offering)
		}
		c := change(delivery.ProvisionCreate)
		c.Offering = offering
		obj, err := Render(c, nil, classes, nil, svc, "staging", 1, "r", all)
		if err != nil {
			t.Fatalf("%s: %v", offering, err)
		}
		if obj.GetKind() != all[i].Object["spec"].(map[string]any)["names"].(map[string]any)["kind"] {
			t.Errorf("%s rendered kind %s", offering, obj.GetKind())
		}
	}
}

// TestRenderRestoreOntoTheClaim: a restore change renders spec.restore,
// which the offering's Composition composes the restore from; every other
// change renders none.
func TestRenderRestoreOntoTheClaim(t *testing.T) {
	c := change(delivery.ProvisionRestore)
	c.Restore = &delivery.RestoreParams{Configuration: "database", PointInTime: "2026-11-30T10:00:00Z", TargetNamespace: "team-billing"}
	obj := render(t, c, "staging", 3)
	if str(t, obj, "spec", "restore", "pointInTime") != "2026-11-30T10:00:00Z" || str(t, obj, "spec", "restore", "targetNamespace") != "team-billing" {
		t.Fatalf("spec.restore = %v", obj.Object["spec"])
	}
	if _, ok, _ := unstructured.NestedMap(obj.Object, "spec", "restore", "snapshot"); ok {
		t.Fatal("a point-in-time restore renders a snapshot")
	}
	if _, ok, _ := unstructured.NestedMap(render(t, change(delivery.ProvisionUpdate), "staging", 4).Object, "spec", "restore"); ok {
		t.Fatal("an update renders spec.restore")
	}
}
