package delivery_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/signing"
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
	st, v, err := delivery.OpenAdoptionsForTest(b, trust, signing.OpenKey)
	if err != nil || !v.Verified || !v.Scoped || !reflect.DeepEqual(st.Predicate, in) {
		t.Fatalf("verdict %+v, %v\n%+v", v, err, st.Predicate)
	}
	if _, v, err := delivery.OpenAdoptionsForTest(b, nil, signing.OpenKey); err != nil || v.Verified {
		t.Fatalf("no trust: %+v %v", v, err)
	}
	// A target snapshot bundle is not an adoptions statement, nor the reverse.
	snap, _ := signedSnapshot(t)
	if _, _, err := delivery.OpenAdoptionsForTest(snap, nil, signing.OpenKey); err == nil {
		t.Fatal("a target snapshot opened as adoptions")
	}
	if _, _, err := delivery.OpenTargetSnapshot(b, nil, signing.OpenKey); err == nil {
		t.Fatal("adoptions opened as a target snapshot")
	}
	bad := in
	bad.Cluster = "a b"
	if bb, _ := delivery.SignTargetAdoptions(t.Context(), signing.Keyed(kp, ""), delivery.NewTargetAdoptionsStatement(bad)); bb != nil {
		if _, _, err := delivery.OpenAdoptionsForTest(bb, nil, signing.OpenKey); err == nil {
			t.Fatal("a statement Check refuses opened")
		}
	}
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	okp, _ := signing.FromPrivateKey(other)
	opub, _ := delivery.PublicKeyPEM(okp.GetPublicKey())
	if _, _, err := delivery.OpenAdoptionsForTest(b, &delivery.TrustConfig{Keys: []delivery.TrustedKey{{Name: "x", PublicKey: opub, Streams: []string{"*/*/*"}}}}, signing.OpenKey); err == nil {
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
// fields a 4.6 reader's strict decode knows: adoptions travel in their own
// statement, never in it.
func TestTargetSnapshotBodyUnchangedByAdoptions(t *testing.T) {
	var got []string
	ty := reflect.TypeFor[delivery.TargetSnapshot]()
	for i := range ty.NumField() {
		name, _, _ := strings.Cut(ty.Field(i).Tag.Get("json"), ",")
		got = append(got, name)
	}
	want := []string{"cluster", "asOf", "completeness", "limitations", "registryMode", "publisher", "pactos", "workloads", "sources", "evidence", "ownerPolicy", "join"}
	if !slices.Equal(got, want) {
		t.Fatalf("target snapshot fields %v, want %v", got, want)
	}
	body, _ := json.Marshal(delivery.NewTargetSnapshotStatement(delivery.TargetSnapshot{Cluster: snapCluster}))
	if strings.Contains(string(body), "adoption") {
		t.Fatal(string(body))
	}
}
