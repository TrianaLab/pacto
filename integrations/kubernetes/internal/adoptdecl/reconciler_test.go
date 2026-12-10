/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package adoptdecl

import (
	"context"
	"errors"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	core "github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/signing"
	"github.com/trianalab/pacto/v4/pkg/signing/testutil"
)

const issuer = "https://accounts.google.com"

// app is the Argo CD Application payments/payments, with annotations.
func app(annotations map[string]string) *unstructured.Unstructured {
	u := &unstructured.Unstructured{}
	u.SetAPIVersion("argoproj.io/v1alpha1")
	u.SetKind("Application")
	u.SetNamespace("payments")
	u.SetName("payments")
	u.SetAnnotations(annotations)
	return u
}

// registry serves signed declarations by tag.
type registry struct {
	ss    *testutil.Sigstore
	decls map[string][]byte
	err   error
}

// publish signs the step for kind/namespace/name as email under tag.
func (g *registry) publish(t *testing.T, email, tag, kind, name, step string, agent bool) {
	t.Helper()
	tok := testutil.TokenWith(map[string]string{"sub": email, "email": email, "email_verified": "true", "iss": issuer})
	signer, err := signing.Keyless(g.ss.Fulcio, g.ss.TSA, "", func(context.Context) (string, error) { return tok, nil }, g.ss.Root)
	if err != nil {
		t.Fatal(err)
	}
	values := "kind: " + kind + "\nnamespace: payments\nname: " + name + "\nstep: " + step + "\n"
	b, err := core.SignSettings(t.Context(), signer, core.SettingsDeclaration{Values: values, Kind: core.AdoptionDeclarationKind, Tag: tag, Agent: agent})
	if err != nil {
		t.Fatal(err)
	}
	g.decls[tag] = b
}

func (g *registry) tags(context.Context) ([]string, error) {
	out := make([]string, 0, len(g.decls))
	for t := range g.decls {
		out = append(out, t)
	}
	return out, g.err
}

func (g *registry) fetch(_ context.Context, tag string) ([]byte, string, error) {
	return g.decls[tag], "sha256:" + tag, nil
}

func live(t *testing.T, c client.Client) map[string]string {
	t.Helper()
	u := app(nil)
	if err := c.Get(t.Context(), client.ObjectKeyFromObject(u), u); err != nil {
		t.Fatal(err)
	}
	return u.GetAnnotations()
}

func stateOf(t *testing.T, c client.Client) map[string]string {
	t.Helper()
	cm := &corev1.ConfigMap{}
	if err := c.Get(t.Context(), client.ObjectKey{Namespace: "pacto", Name: "pacto-operator-adoptions"}, cm); err != nil {
		t.Fatal(err)
	}
	return cm.Data
}

// TestAdoptionDeclarationsApplied: a person's published gate step lands as
// the gate annotation and the tag it was signed for, the OCI step adds the
// delivery annotation, and a revert removes them; an agent's step, one naming another object
// than its tag, one no approver signed and an older one change nothing; an
// object that does not exist waits; an unreadable registry says so.
func TestAdoptionDeclarationsApplied(t *testing.T) {
	ss := testutil.New(t)
	g := &registry{ss: ss, decls: map[string][]byte{}}
	c := fake.NewClientBuilder().WithScheme(scheme.Scheme).WithObjects(app(map[string]string{"keep": "me"})).Build()
	r := &Reconciler{Reader: c, Writer: c, Namespace: "pacto", Deployment: "pacto-operator", Tags: g.tags, Fetch: g.fetch,
		Policy: func(context.Context) (core.ClassPolicy, error) {
			return core.ClassPolicy{Signers: []core.PersonSigner{{Issuer: issuer, Subjects: `.*@acme\.com`, TrustedRoot: string(ss.RootJSON)}}}, nil
		}}
	const key = "application.payments.payments"
	sync := func() {
		t.Helper()
		if err := r.Sync(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	expect := func(name string, ok func(map[string]string) bool, stateHas string) {
		t.Helper()
		if a, st := live(t, c), stateOf(t, c)[key]; !ok(a) || !strings.Contains(st, stateHas) {
			t.Fatalf("%s: %v %q", name, a, st)
		}
	}
	g.publish(t, "ana@acme.com", key+"-1", "Application", "payments", "gate", false)
	sync()
	expect("gate", func(a map[string]string) bool {
		return a[core.AnnotationGate] == core.DeclaredGateImpact && a[core.AnnotationAdoptionTag] == key+"-1" && a["keep"] == "me"
	}, "applied sha256:"+key+"-1: gate")
	g.publish(t, "ana@acme.com", key+"-2", "Application", "payments", "oci", false)
	sync()
	isOCI := func(a map[string]string) bool { // the OCI step wins over the gate it keeps
		return a[core.AnnotationDelivery] == core.DeliveryOCI && a[core.AnnotationGate] == core.DeclaredGateImpact
	}
	expect("oci", isOCI, "applied")
	for want, publish := range map[string]func(){
		"SettingNeedsPerson":         func() { g.publish(t, "ana@acme.com", key+"-3", "Application", "payments", "observe", true) },
		"AdoptionDeclarationInvalid": func() { g.publish(t, "ana@acme.com", key+"-3", "Application", "orders", "observe", false) },
		"is no approver":             func() { g.publish(t, "eve@evil.io", key+"-3", "Application", "payments", "observe", false) },
	} {
		publish()
		sync()
		expect(want, isOCI, want)
	}
	g.publish(t, "ana@acme.com", key+"-3", "Application", "payments", "observe", false)
	sync()
	expect("revert", func(a map[string]string) bool {
		return a[core.AnnotationDelivery] == "" && a[core.AnnotationGate] == "" && a[core.AnnotationAdoptionTag] == key+"-3"
	}, "applied")
	// An older declaration reads as the newest once the newer tags are gone.
	delete(g.decls, key+"-3")
	delete(g.decls, key+"-2")
	sync()
	expect("older", func(a map[string]string) bool { return a[core.AnnotationGate] == "" }, "DeclarationReplayed")
	g.publish(t, "ana@acme.com", "kustomization.payments.missing-1", "Kustomization", "missing", "gate", false)
	sync()
	if s := stateOf(t, c)["kustomization.payments.missing"]; !strings.HasPrefix(s, "waiting") {
		t.Fatalf("missing: %q", s)
	}
	g.err = errors.New("registry down")
	sync()
	if s := stateOf(t, c)["registry"]; !strings.HasPrefix(s, "unknown:") {
		t.Fatalf("unreadable: %q", s)
	}
}

// TestObjectPrefixes: only <kind>.<namespace>.<name>-<n> tags name an object.
func TestObjectPrefixes(t *testing.T) {
	got := objectPrefixes([]string{"application.a.b-1", "application.a.b-2", "kustomization.x.y-z-3", "settings-1", "a.b-c", "-1", "x"})
	if strings.Join(got, ",") != "application.a.b-,kustomization.x.y-z-" {
		t.Fatalf("%v", got)
	}
}
