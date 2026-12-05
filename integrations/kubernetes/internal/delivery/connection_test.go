/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
)

const (
	pgOfferingRef = "oci://reg.example/offerings/postgresql@" + c3
	wiredDigest   = "sha256:" + "dd" + "dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"
)

// wiredBundles serves, at wiredDigest, a payments contract whose db
// configuration names the postgresql offering, which ships producers.
func wiredBundles(reg *fakeRegistry, producers string) {
	if reg.contracts == nil {
		reg.contracts = map[string]string{}
	}
	reg.contracts[wiredDigest] = contractRef(c1)
	c := bundle("1.0.0")
	c.Contract.Configurations = []contract.Configuration{{Name: "db", Ref: pgOfferingRef}}
	c.FS = fstest.MapFS{}
	reg.bundles[contractRef(c1)] = c
	files := fstest.MapFS{"schema.json": {Data: []byte(`{"type":"object"}`)}}
	if producers != "" {
		files["producers.yaml"] = &fstest.MapFile{Data: []byte(producers)}
	}
	reg.bundles[pgOfferingRef] = &contract.Bundle{FS: files, Contract: &contract.Contract{PactoVersion: "2.6",
		Service:        contract.Service{Name: "postgresql", Version: "1.0.0", Offering: "postgresql"},
		Configurations: []contract.Configuration{{Name: "default", Schema: "schema.json"}}}}
}

// paymentsSpec is the production Stage of payments.
var paymentsSpec = delivery.StageSpec{Service: delivery.ServiceRef{Name: "payments"}, Environment: "production"}

// wantPatch is the connection patch of payments' db in production.
func wantPatch() map[string]any {
	return delivery.ConnectionPatch(paymentsSpec.Service, paymentsSpec.WorkloadOf(),
		[]delivery.Connection{{Secret: delivery.ResourceName("", "payments", "db", "production")}})
}

// TestMediationAcceptsOnlyPactoConnectionPatch: a Kustomization whose only
// patch is the exact connection patch of the revision its pointer names is
// mediated; a second entry, a patch on another container, any patch when
// the revision gives no Secret or cannot be read, still overrides what runs.
func TestMediationAcceptsOnlyPactoConnectionPatch(t *testing.T) {
	exact := wantPatch()
	other := delivery.ConnectionPatch(delivery.ServiceRef{Name: "sidecar"}, paymentsSpec.WorkloadOf(), []delivery.Connection{{Secret: "x"}})
	for name, tc := range map[string]struct {
		patches  []any
		accepted map[string]any
		reason   string
	}{
		"exact":           {[]any{exact}, exact, "PointerOnly"},
		"second entry":    {[]any{exact, other}, exact, "ApplierOverrides"},
		"other container": {[]any{other}, exact, "ApplierOverrides"},
		"nothing to wire": {[]any{exact}, nil, "ApplierOverrides"},
	} {
		k := guardedKs("payments", ns, func(s map[string]any) { s["patches"] = tc.patches })
		if m := kustomizationMediated(k, tc.accepted); m.Reason != tc.reason {
			t.Errorf("%s: got %+v", name, m)
		}
	}
	// Through the Stage: the pointer names a revision that wires db.
	e := newEnv(t)
	wiredBundles(e.reg, "")
	a := fluxApplier{&source{obj: ociRepo("payments", wiredDigest, "", false), repo: "reg.example/apps/payments", digest: wiredDigest}}
	e.create(guardedKs("payments", ns, func(s map[string]any) { s["patches"] = []any{exact} }))
	if m, err := (Cluster{Client: e.c, Registry: e.op.Cluster.Registry}).mediated(t.Context(), ns, paymentsSpec, a); err != nil || m.Reason != "PointerOnly" {
		t.Fatalf("exact through the Stage: %+v %v", m, err)
	}
	a.digest = ""
	if m, _ := (Cluster{Client: e.c, Registry: e.op.Cluster.Registry}).mediated(t.Context(), ns, paymentsSpec, a); m.Reason != "ApplierOverrides" {
		t.Fatalf("a pointer naming nothing accepts no patch: %+v", m)
	}
}

// TestApplierEnvFromPatchInPlatform: once the pointer of a managed Stage
// names a revision, the Kustomization Pacto created carries exactly its
// connection patch, follows the next revision, and a hand-written one is
// never touched.
func TestApplierEnvFromPatchInPlatform(t *testing.T) {
	pe := idpEnv(t, contract.ArtifactManifests, interceptor.Funcs{}, namespace("staging"), namespace("production"))
	pe.pass(t)
	s := pe.stage(t, "staging", "payments-staging")
	wiredBundles(pe.bundles, "")
	src := func(d string) applier {
		return fluxApplier{&source{obj: pe.flux(t, "OCIRepository", "staging", "payments-staging"), repo: "reg.example/apps/payments", digest: d}}
	}
	must(t, pe.r.wireConnections(t.Context(), s, src(wiredDigest)))
	patches, _, _ := unstructured.NestedSlice(pe.flux(t, "Kustomization", "staging", "payments-staging").Object, "spec", "patches")
	secret := delivery.ResourceName(s.Spec.Service.Domain, "payments", "db", "staging")
	want := delivery.ConnectionPatch(s.Spec.Service, s.Spec.WorkloadOf(), []delivery.Connection{{Secret: secret}})
	if len(patches) != 1 || !reflect.DeepEqual(patches[0], want) || !strings.Contains(want["patch"].(string), `"envFrom":[{"secretRef":{"name":"`+secret+`"}}]`) {
		t.Fatalf("patches %v, want %v", patches, want)
	}
	must(t, pe.r.wireConnections(t.Context(), s, src(wiredDigest))) // the same revision writes nothing new
}

// TestConnectionPatchFollowsRunningRevision: a revision whose offering
// gives an identity output removes the patch; one that cannot be read
// removes it too; a Stage Pacto does not manage, or a Kustomization that is
// not the one it created, is never patched.
func TestConnectionPatchFollowsRunningRevision(t *testing.T) {
	pe := idpEnv(t, contract.ArtifactManifests, interceptor.Funcs{}, namespace("staging"), namespace("production"))
	pe.pass(t)
	s := pe.stage(t, "staging", "payments-staging")
	src := func(d string) applier {
		return fluxApplier{&source{obj: pe.flux(t, "OCIRepository", "staging", "payments-staging"), repo: "reg.example/apps/payments", digest: d}}
	}
	patches := func() []any {
		p, _, _ := unstructured.NestedSlice(pe.flux(t, "Kustomization", "staging", "payments-staging").Object, "spec", "patches")
		return p
	}
	wiredBundles(pe.bundles, "")
	must(t, pe.r.wireConnections(t.Context(), s, src(wiredDigest)))
	if len(patches()) != 1 {
		t.Fatal("not wired")
	}
	wiredBundles(pe.bundles, "producers: {staging: oci://reg.example/platform/producers/p:1.0.0@"+c1+"}\noutputs: {identity: {serviceAccountField: sa}}\n")
	must(t, pe.r.wireConnections(t.Context(), s, src(wiredDigest)))
	if len(patches()) != 0 {
		t.Fatalf("an identity output wires no Secret: %v", patches())
	}
	must(t, pe.r.wireConnections(t.Context(), s, src(""))) // nothing to remove
	unmanaged := s.DeepCopy()
	unmanaged.Labels = nil
	if err := pe.r.wireConnections(t.Context(), unmanaged, src(wiredDigest)); err != nil || (*EnvironmentReconciler)(nil).wireConnections(t.Context(), s, nil) != nil {
		t.Fatal("an unmanaged Stage is never wired")
	}
	other := s.DeepCopy()
	other.Name = "payments-elsewhere"
	must(t, pe.r.wireConnections(t.Context(), other, src(wiredDigest)))
	k := pe.flux(t, "Kustomization", "staging", "payments-staging")
	must(t, pe.c.Delete(t.Context(), k))
	k.SetResourceVersion("")
	k.SetUID("someone-else")
	must(t, pe.c.Create(t.Context(), k))
	if err := pe.r.wireConnections(t.Context(), s, src(wiredDigest)); err == nil || !strings.Contains(err.Error(), "could not be read as created") {
		t.Fatalf("a recreated Kustomization: %v", err)
	}
}

// TestWireConnectionsSurfacesFailures: an unreadable private state or a
// refused patch is an error the operation shows.
func TestWireConnectionsSurfacesFailures(t *testing.T) {
	pe := idpEnv(t, contract.ArtifactManifests, interceptor.Funcs{}, namespace("staging"), namespace("production"))
	pe.pass(t)
	s := pe.stage(t, "staging", "payments-staging")
	wiredBundles(pe.bundles, "")
	pe.r.Client = interceptor.NewClient(pe.c, interceptor.Funcs{
		Patch: func(context.Context, client.WithWatch, client.Object, client.Patch, ...client.PatchOption) error {
			return errors.New("refused")
		}})
	a := fluxApplier{&source{obj: pe.flux(t, "OCIRepository", "staging", "payments-staging"), repo: "reg.example/apps/payments", digest: wiredDigest}}
	if err := pe.r.wireConnections(t.Context(), s, a); err == nil {
		t.Fatal("a refused patch must surface")
	}
	pe.r.APIReader = interceptor.NewClient(pe.c, interceptor.Funcs{
		Get: func(context.Context, client.WithWatch, client.ObjectKey, client.Object, ...client.GetOption) error {
			return errors.New("unreadable")
		}})
	if err := pe.r.wireConnections(t.Context(), s, a); err == nil {
		t.Fatal("an unreadable private state must surface")
	}
}

// TestWorkloadServiceAccount: the ServiceAccount the Stage's workload runs
// as, default when its pod template names none, and none when the workload
// cannot be read.
func TestWorkloadServiceAccount(t *testing.T) {
	d := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "apps/v1", "kind": "Deployment",
		"metadata": map[string]any{"name": "payments", "namespace": ns},
		"spec":     map[string]any{"template": map[string]any{"spec": map[string]any{"serviceAccountName": "payments-sa"}}}}}
	bare := d.DeepCopy()
	bare.SetName("bare")
	unstructured.RemoveNestedField(bare.Object, "spec")
	c := fake.NewClientBuilder().WithObjects(d, bare).Build()
	stage := &dv1.Stage{}
	stage.Namespace, stage.Spec.Service.Name = ns, "payments"
	if got := workloadServiceAccount(t.Context(), c, stage); got != "payments-sa" {
		t.Fatalf("got %q", got)
	}
	stage.Spec.Workload = &delivery.WorkloadRef{Kind: "Deployment", Name: "bare"}
	if got := workloadServiceAccount(t.Context(), c, stage); got != "default" {
		t.Fatalf("no serviceAccountName: got %q", got)
	}
	stage.Spec.Workload.Name = "gone"
	if got := workloadServiceAccount(t.Context(), c, stage); got != "" {
		t.Fatalf("unreadable: got %q", got)
	}
}
