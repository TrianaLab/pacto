package delivery_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/signing"
	"github.com/trianalab/pacto/v5/pkg/workloadmanager"
	"gopkg.in/yaml.v3"
)

var app = delivery.DeclaredObject{Kind: delivery.KindApplication, Namespace: "payments", Name: "payments"}

func TestParseDeclarationAcceptsOnlyKnownValues(t *testing.T) {
	cases := map[string]struct {
		anns     map[string]string
		step     delivery.AdoptionStep
		by       delivery.DeclaredBy
		refusal  bool
		closest  string
		pathPart string
	}{
		"none":              {nil, delivery.AdoptionObserve, "", false, "", ""},
		"gate":              {map[string]string{delivery.AnnotationGate: "impact"}, delivery.AdoptionGate, delivery.DeclaredByAnnotation, false, "", ""},
		"oci":               {map[string]string{delivery.AnnotationDelivery: "oci"}, delivery.AdoptionOCI, delivery.DeclaredByAnnotation, false, "", ""},
		"gate typo gates":   {map[string]string{delivery.AnnotationGate: "imapct"}, delivery.AdoptionGate, delivery.DeclaredByAnnotation, true, "impact", delivery.AnnotationGate},
		"delivery typo":     {map[string]string{delivery.AnnotationDelivery: "git"}, delivery.AdoptionGate, delivery.DeclaredByAnnotation, true, "oci", delivery.AnnotationDelivery},
		"other annotations": {map[string]string{"pacto.trianalab.io/other": "x"}, delivery.AdoptionObserve, "", false, "", ""},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			step, by, r := delivery.ParseDeclaration(app, c.anns, false, false)
			if step != c.step || by != c.by || (r != nil) != c.refusal {
				t.Fatalf("got %q %q %v", step, by, r)
			}
			if r != nil && (r.Code != refusal.AdoptionDeclarationInvalid || r.Closest != c.closest || !strings.Contains(r.Path, c.pathPart)) {
				t.Fatalf("refusal %+v", r)
			}
		})
	}
}

func TestParseDeclarationOCIWinsOverGate(t *testing.T) {
	step, by, r := delivery.ParseDeclaration(app, map[string]string{delivery.AnnotationGate: "impact", delivery.AnnotationDelivery: "oci"}, true, true)
	if step != delivery.AdoptionOCI || by != delivery.DeclaredByAnnotation || r != nil {
		t.Fatalf("got %q %q %v", step, by, r)
	}
}

func TestParseDeclarationSelectorDeclaresGateOnly(t *testing.T) {
	step, by, r := delivery.ParseDeclaration(app, nil, true, false)
	if step != delivery.AdoptionGate || by != delivery.DeclaredBySelector || r != nil {
		t.Fatalf("got %q %q %v", step, by, r)
	}
}

func TestParseDeclarationNamespaceSelectorIgnoresAnnotationRemoval(t *testing.T) {
	for _, anns := range []map[string]string{nil, {delivery.AnnotationGate: "impact"}} {
		step, by, r := delivery.ParseDeclaration(app, anns, true, true)
		if step != delivery.AdoptionGate || by != delivery.DeclaredByNamespace || r != nil {
			t.Fatalf("%v: got %q %q %v", anns, step, by, r)
		}
	}
}

func sampleAdoptions() delivery.TargetAdoptions {
	return delivery.TargetAdoptions{Cluster: snapCluster, AsOf: "2026-11-24T10:00:00Z",
		Adoptions: []delivery.Adoption{{Object: app, Step: delivery.AdoptionGate, DeclaredBy: delivery.DeclaredByAnnotation,
			Gate: delivery.GateVerdictUnverified, GateReason: "unverified: GateNotReachable", AsOf: "2026-11-24T10:00:00Z",
			Refusal: refusal.New(refusal.GateNotReachable, "spec.source", "rendered without the Pacto plugin")}},
		Sources: []delivery.SnapshotSource{{Kind: delivery.SourceKindKubernetesAdoptions, AsOf: "2026-11-24T10:00:00Z", Completeness: fleet.CompletenessComplete}}}
}

func TestTargetAdoptionsRoundTrip(t *testing.T) {
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	kp, _ := signing.FromPrivateKey(priv)
	in := sampleAdoptions()
	b, err := delivery.SignTargetAdoptions(t.Context(), signing.Keyed(kp, ""), delivery.NewTargetAdoptionsStatement(in))
	if err != nil {
		t.Fatal(err)
	}
	pub, _ := delivery.PublicKeyPEM(kp.GetPublicKey())
	trust := &delivery.TrustConfig{Keys: []delivery.TrustedKey{{Name: "op", PublicKey: pub, Streams: []string{snapCluster + "/*/*"}}}}
	st, v, err := delivery.OpenTargetAdoptions(b, trust, signing.OpenKey)
	if err != nil || !v.Verified || !v.Scoped || !reflect.DeepEqual(st.Predicate, in) {
		t.Fatalf("verdict %+v, %v\n%+v", v, err, st.Predicate)
	}
	if _, v, err := delivery.OpenTargetAdoptions(b, nil, signing.OpenKey); err != nil || v.Verified {
		t.Fatalf("no trust: %+v %v", v, err)
	}
	// A target snapshot bundle is not an adoptions statement, nor the reverse.
	snap, _ := signedSnapshot(t)
	if _, _, err := delivery.OpenTargetAdoptions(snap, nil, signing.OpenKey); err == nil {
		t.Fatal("a target snapshot opened as adoptions")
	}
	if _, _, err := delivery.OpenTargetSnapshot(b, nil, signing.OpenKey); err == nil {
		t.Fatal("adoptions opened as a target snapshot")
	}
	bad := in
	bad.Cluster = "a b"
	if bb, _ := delivery.SignTargetAdoptions(t.Context(), signing.Keyed(kp, ""), delivery.NewTargetAdoptionsStatement(bad)); bb != nil {
		if _, _, err := delivery.OpenTargetAdoptions(bb, nil, signing.OpenKey); err == nil {
			t.Fatal("a statement Check refuses opened")
		}
	}
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	okp, _ := signing.FromPrivateKey(other)
	opub, _ := delivery.PublicKeyPEM(okp.GetPublicKey())
	if _, _, err := delivery.OpenTargetAdoptions(b, &delivery.TrustConfig{Keys: []delivery.TrustedKey{{Name: "x", PublicKey: opub, Streams: []string{"*/*/*"}}}}, signing.OpenKey); err == nil {
		t.Fatal("another key verified")
	}
}

func TestTargetAdoptionsCheck(t *testing.T) {
	cases := map[string]func(*delivery.TargetAdoptions){
		"cluster":       func(a *delivery.TargetAdoptions) { a.Cluster = "a b" },
		"asOf":          func(a *delivery.TargetAdoptions) { a.AsOf = "now" },
		"no section":    func(a *delivery.TargetAdoptions) { a.Sources = nil },
		"other section": func(a *delivery.TargetAdoptions) { a.Sources[0].Kind = fleet.SourceKindKubernetes },
		"bad section":   func(a *delivery.TargetAdoptions) { a.Sources[0].Completeness = "maybe" },
		"kind":          func(a *delivery.TargetAdoptions) { a.Adoptions[0].Object.Kind = "Deployment" },
		"step":          func(a *delivery.TargetAdoptions) { a.Adoptions[0].Step = "switch" },
		"verdict":       func(a *delivery.TargetAdoptions) { a.Adoptions[0].Gate = "green" },
		"condition text": func(a *delivery.TargetAdoptions) {
			a.Adoptions[0].GateReason = "blocked: consumer orders breaks on cluster prod"
		},
		"uncatalogued":    func(a *delivery.TargetAdoptions) { a.Adoptions[0].GateReason = "unverified: Whatever" },
		"reason mismatch": func(a *delivery.TargetAdoptions) { a.Adoptions[0].GateReason = "clear" },
		"too many": func(a *delivery.TargetAdoptions) {
			a.Adoptions = slices.Repeat(a.Adoptions, delivery.MaxSnapshotAdoptions+1)
		},
	}
	if err := sampleAdoptions().Check(); err != nil {
		t.Fatal(err)
	}
	oci := sampleAdoptions()
	oci.Adoptions[0] = delivery.Adoption{Object: app, Step: delivery.AdoptionOCI, DeclaredBy: delivery.DeclaredByAnnotation, AsOf: oci.AsOf}
	if err := oci.Check(); err != nil {
		t.Fatalf("an entry with no gate verdict: %v", err)
	}
	for name, mut := range cases {
		a := sampleAdoptions()
		mut(&a)
		if a.Check() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// TestTargetAdoptionsBounded: the bound is 500, and Bound cuts a longer list
// to it and marks the section partial with a limitation.
func TestTargetAdoptionsBounded(t *testing.T) {
	a := sampleAdoptions()
	a.Adoptions = slices.Repeat(a.Adoptions, delivery.MaxSnapshotAdoptions+3)
	a.Bound()
	if len(a.Adoptions) != delivery.MaxSnapshotAdoptions || a.Sources[0].Completeness != fleet.CompletenessPartial ||
		len(a.Sources[0].Limitations) != 1 || a.Check() != nil {
		t.Fatalf("%d %+v", len(a.Adoptions), a.Sources[0])
	}
	b := sampleAdoptions()
	b.Bound()
	if b.Sources[0].Completeness != fleet.CompletenessComplete {
		t.Fatal("a list under the bound turned partial")
	}
}

func TestTargetAdoptionsTag(t *testing.T) {
	tag, err := delivery.TargetAdoptionsTag("c1")
	if err != nil || tag != "adoptions-c1" || strings.HasPrefix(tag, delivery.TargetSnapshotTagPrefix) {
		t.Fatalf("%q %v", tag, err)
	}
	if _, err := delivery.TargetAdoptionsTag("a b"); err == nil {
		t.Fatal("accepted")
	}
}

// TestTargetSnapshotBodyUnchangedByAdoptions pins the v1 snapshot body to the
// fields a 4.6 reader's strict decode knows, plus the installation ladder
// and the accepted marks (each omitted when delivery publishes none): adoptions travel in their own
// statement, never in it.
func TestTargetSnapshotBodyUnchangedByAdoptions(t *testing.T) {
	var got []string
	ty := reflect.TypeFor[delivery.TargetSnapshot]()
	for i := range ty.NumField() {
		name, _, _ := strings.Cut(ty.Field(i).Tag.Get("json"), ",")
		got = append(got, name)
	}
	want := []string{"cluster", "asOf", "completeness", "limitations", "registryMode", "publisher", "pactos", "workloads", "sources", "evidence", "ownerPolicy", "join", "ladder", "accepted"}
	if !slices.Equal(got, want) {
		t.Fatalf("target snapshot fields %v, want %v", got, want)
	}
	body, _ := json.Marshal(delivery.NewTargetSnapshotStatement(delivery.TargetSnapshot{Cluster: snapCluster}))
	if strings.Contains(string(body), "adoption") {
		t.Fatal(string(body))
	}
}

func TestDeclarationPatchRoundTrips(t *testing.T) {
	for _, step := range []delivery.AdoptionStep{delivery.AdoptionObserve, delivery.AdoptionGate, delivery.AdoptionOCI} {
		for _, o := range []delivery.DeclaredObject{app, {Kind: delivery.KindKustomization, Namespace: "p", Name: "k"}, {Kind: delivery.KindHelmRelease, Namespace: "p", Name: "h"}} {
			anns := mergedDeclaration(t, o, step)
			if adopted := anns[block.AnnotationRelation] == string(block.RelationAdopted); adopted != (step == delivery.AdoptionOCI) {
				t.Fatalf("%s %s: relation=adopted is %v", o.Kind, step, adopted)
			}
			if got, _, r := delivery.ParseDeclaration(o, anns, false, false); got != step || r != nil || anns["keep"] != "me" {
				t.Fatalf("%s %s: %v %v %v", o.Kind, step, got, r, anns)
			}
			// Nothing committed to Git asks Argo CD for a refresh: a parent
			// that self-heals would ask again after every one.
			if _, refresh := anns[delivery.AnnotationArgoRefresh]; refresh {
				t.Fatalf("%s %s: the patch asks for a refresh: %v", o.Kind, step, anns)
			}
		}
	}
}

// mergedDeclaration is the annotations o holds once the patch declaring step
// is applied as a merge patch over both keys set to other values.
func mergedDeclaration(t *testing.T, o delivery.DeclaredObject, step delivery.AdoptionStep) map[string]string {
	t.Helper()
	var patch struct {
		APIVersion string `yaml:"apiVersion"`
		Kind       string
		Metadata   struct {
			Name, Namespace string
			Annotations     map[string]*string
		}
	}
	if err := yaml.Unmarshal([]byte(delivery.DeclarationPatch(o, step)), &patch); err != nil {
		t.Fatal(err)
	}
	if patch.Kind != o.Kind || patch.Metadata.Name != o.Name || patch.Metadata.Namespace != o.Namespace || patch.APIVersion == "" {
		t.Fatalf("%s %s: %+v", o.Kind, step, patch)
	}
	anns := map[string]string{delivery.AnnotationGate: "x", delivery.AnnotationDelivery: "y", block.AnnotationRelation: "z", "keep": "me"}
	for k, v := range patch.Metadata.Annotations {
		if v == nil {
			delete(anns, k)
		} else {
			anns[k] = *v
		}
	}
	return anns
}

func TestParentOfArgoTrackingFluxLabelsAndApplicationSet(t *testing.T) {
	cases := map[string]struct {
		o    workloadmanager.Object
		kind string
		name string
	}{
		"argo tracking": {workloadmanager.Object{Annotations: map[string]string{"argocd.argoproj.io/tracking-id": "root:argoproj.io/Application:payments/payments"}}, "Application", "root"},
		"flux kustomization": {workloadmanager.Object{Labels: map[string]string{"kustomize.toolkit.fluxcd.io/name": "flux-system",
			"kustomize.toolkit.fluxcd.io/namespace": "flux-system"}}, "Kustomization", "flux-system"},
		"flux helmrelease": {workloadmanager.Object{Labels: map[string]string{"helm.toolkit.fluxcd.io/name": "apps",
			"helm.toolkit.fluxcd.io/namespace": "flux-system"}}, "HelmRelease", "apps"},
		"applicationset": {workloadmanager.Object{Controller: &workloadmanager.OwnerRef{Kind: "ApplicationSet", Name: "all"}}, "ApplicationSet", "all"},
	}
	for name, c := range cases {
		m, ok := delivery.ParentOf(c.o, app)
		if !ok || m.OwnerKind != c.kind || m.OwnerName != c.name {
			t.Errorf("%s: %+v %v", name, m, ok)
		}
	}
	two := workloadmanager.Object{Controller: &workloadmanager.OwnerRef{Kind: "ApplicationSet", Name: "all"},
		Labels: map[string]string{"kustomize.toolkit.fluxcd.io/name": "a", "kustomize.toolkit.fluxcd.io/namespace": "b"}}
	if m, ok := delivery.ParentOf(two, app); !ok || m.Name != workloadmanager.Ambiguous {
		t.Fatalf("two parents: %+v %v", m, ok)
	}
}

func TestParentOfIgnoresTheObjectItself(t *testing.T) {
	for _, id := range []string{"payments_payments:argoproj.io/Application:payments/payments", "payments:argoproj.io/Application:payments/payments"} {
		o := workloadmanager.Object{Annotations: map[string]string{"argocd.argoproj.io/tracking-id": id}}
		if m, ok := delivery.ParentOf(o, app); ok {
			t.Errorf("%s: %+v", id, m)
		}
	}
	k := delivery.DeclaredObject{Kind: delivery.KindKustomization, Namespace: "p", Name: "k"}
	o := workloadmanager.Object{Labels: map[string]string{"kustomize.toolkit.fluxcd.io/name": "k", "kustomize.toolkit.fluxcd.io/namespace": "p"}}
	if m, ok := delivery.ParentOf(o, k); ok {
		t.Fatalf("itself: %+v", m)
	}
	// Another controller, a malformed tracking id and the tracking id of
	// another object name no parent.
	for _, o := range []workloadmanager.Object{{Controller: &workloadmanager.OwnerRef{Kind: "Deployment", Name: "x"}},
		{Annotations: map[string]string{"argocd.argoproj.io/tracking-id": "garbage"}},
		{Annotations: map[string]string{"argocd.argoproj.io/tracking-id": "root:apps/Deployment:payments/api"}}} {
		if m, ok := delivery.ParentOf(o, app); ok {
			t.Errorf("%+v: %+v", o, m)
		}
	}
}

func TestParentOfIgnoresTheApplierOwnFieldManagers(t *testing.T) {
	o := workloadmanager.Object{Labels: map[string]string{"app.kubernetes.io/instance": "payments"},
		Managers: []workloadmanager.FieldManager{{Manager: "argocd-application-controller"}, {Manager: "kustomize-controller"}, {Manager: "helm-controller"}}}
	for _, self := range []delivery.DeclaredObject{app, {Kind: delivery.KindKustomization, Namespace: "p", Name: "k"}} {
		if m, ok := delivery.ParentOf(o, self); ok {
			t.Errorf("%s: %+v", self.Kind, m)
		}
	}
}

// TestGateRemovedNamesTheEditor: a gate's removal is a finding whose
// refusal names who last wrote the annotations, or says nobody is known,
// while its reason stays in the closed set.
func TestGateRemovedNamesTheEditor(t *testing.T) {
	a := delivery.GateRemoved(app, "kubectl-annotate", "2026-11-24T10:00:00Z")
	if a.Step != delivery.AdoptionObserve || a.Gate != delivery.GateVerdictUnverified || a.GateReason != "unverified: GateRemoved" ||
		a.Refusal.Code != refusal.GateRemoved || !strings.Contains(a.Refusal.Message, "kubectl-annotate") {
		t.Fatalf("%+v %+v", a, a.Refusal)
	}
	if a := delivery.GateRemoved(app, "", "x"); !strings.Contains(a.Refusal.Message, "an unknown manager") {
		t.Fatalf("%+v", a.Refusal)
	}
}

// TestEveryGateReasonOpens: every reason GateReasonCodes lists, the gate
// removal's included, signs and opens through OpenTargetAdoptions, and a
// code listed for another verdict does not.
func TestEveryGateReasonOpens(t *testing.T) {
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	kp, _ := signing.FromPrivateKey(priv)
	open := func(ad delivery.Adoption) error {
		in := sampleAdoptions()
		in.Adoptions[0] = ad
		b, err := delivery.SignTargetAdoptions(t.Context(), signing.Keyed(kp, ""), delivery.NewTargetAdoptionsStatement(in))
		if err != nil {
			t.Fatal(err)
		}
		_, _, err = delivery.OpenTargetAdoptions(b, nil, signing.OpenKey)
		return err
	}
	ads := []delivery.Adoption{delivery.GateRemoved(app, "kubectl-annotate", "2026-11-24T10:00:00Z")}
	for v, codes := range delivery.GateReasonCodes {
		for _, c := range append([]refusal.Code{""}, codes...) {
			ads = append(ads, delivery.Adoption{Object: app, Step: delivery.AdoptionGate, Gate: v, GateReason: delivery.GateReasonOf(v, c), AsOf: "2026-11-24T10:00:00Z"})
		}
	}
	for _, ad := range ads {
		if err := open(ad); err != nil {
			t.Errorf("%s %q: %v", ad.Gate, ad.GateReason, err)
		}
	}
	if err := open(delivery.Adoption{Object: app, Step: delivery.AdoptionGate, Gate: delivery.GateVerdictBlocked,
		GateReason: delivery.GateReasonOf(delivery.GateVerdictBlocked, refusal.GateRemoved), AsOf: "2026-11-24T10:00:00Z"}); err == nil {
		t.Fatal("a code listed for another verdict opened")
	}
}
