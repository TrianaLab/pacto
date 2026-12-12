/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"archive/tar"
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

const (
	pgOfferingRef = "oci://reg.example/offerings/postgresql@" + c3
	wiredDigest   = "sha256:" + "dd" + "dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"
)

// wiredBundles serves, at wiredDigest, a payments contract whose db
// configuration names the postgresql offering, whose producers file is
// producers (outputs declaring the Secret named like the resource when
// empty), and a
// deploy artifact whose payments Deployment has one container, app.
func wiredBundles(reg *fakeRegistry, producers string) {
	if reg.contracts == nil {
		reg.contracts = map[string]string{}
	}
	reg.contracts[wiredDigest] = contractRef(c1)
	reg.layers = map[string][]byte{wiredDigest: deployLayer("app")}
	c := bundle("1.0.0")
	c.Contract.Configurations = []contract.Configuration{{Name: "db", Ref: pgOfferingRef}}
	c.FS = fstest.MapFS{}
	reg.bundles[contractRef(c1)] = c
	files := fstest.MapFS{"schema.json": {Data: []byte(`{"type":"object"}`)},
		"producers.yaml": {Data: []byte(cmp.Or(producers, "outputs: {keys: [host], secret: '{name}'}\n"))}}
	reg.bundles[pgOfferingRef] = &contract.Bundle{FS: files, Contract: &contract.Contract{PactoVersion: "2.6",
		Service:        contract.Service{Name: "postgresql", Version: "1.0.0", Offering: "postgresql"},
		Configurations: []contract.Configuration{{Name: "default", Schema: "schema.json"}}}}
}

// deployLayer is a deploy artifact holding payments' Deployment with
// containers.
func deployLayer(containers ...string) []byte {
	list := make([]string, len(containers))
	for i, c := range containers {
		list[i] = "{name: " + c + ", image: i}"
	}
	doc := "apiVersion: apps/v1\nkind: Deployment\nmetadata: {name: payments}\nspec: {template: {spec: {containers: [" +
		strings.Join(list, ", ") + "]}}}\n"
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	_ = tw.WriteHeader(&tar.Header{Name: "deploy.yaml", Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(doc))})
	_, _ = tw.Write([]byte(doc))
	_ = tw.Close()
	_ = gz.Close()
	return buf.Bytes()
}

// paymentsSpec is the production Stage of payments.
var paymentsSpec = delivery.StageSpec{Service: delivery.ServiceRef{Name: "payments"}, Environment: "production"}

// dbConnection is the connection payments' db gives in secret: the key
// host its producers file declares (wiredBundles), in DB_HOST.
func dbConnection(secret string) delivery.Connection {
	return delivery.Connection{Secret: secret, Keys: []delivery.ConnectionKey{{Name: "host", Key: "host", Env: "DB_HOST"}}}
}

// wantPatch is the connection patch of payments' db in production, on its
// one container app.
func wantPatch() map[string]any {
	p, _ := delivery.ConnectionPatch(paymentsSpec.Service, paymentsSpec.WorkloadOf(), []string{"app"},
		[]delivery.Connection{dbConnection(delivery.ResourceName("", "payments", "db", "production"))})
	return p
}

// TestMediationAcceptsOnlyPactoConnectionPatch: a Kustomization whose only
// patch is the exact connection patch of the revision its pointer names is
// mediated; a second entry, a patch on another container, any patch when
// the revision gives no Secret or cannot be read, still overrides what runs.
func TestMediationAcceptsOnlyPactoConnectionPatch(t *testing.T) {
	exact := wantPatch()
	other, _ := delivery.ConnectionPatch(delivery.ServiceRef{Name: "sidecar"}, paymentsSpec.WorkloadOf(), []string{"sidecar", "app"}, []delivery.Connection{{Secret: "x"}})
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
	// A workload of several containers, none named payments, names no
	// container for the patch: the condition says so with the refusal code.
	e.reg.layers[wiredDigest] = deployLayer("app", "proxy")
	if m, _ := (Cluster{Client: e.c, Registry: e.op.Cluster.Registry}).mediated(t.Context(), ns, paymentsSpec, a); m.Reason != string(refusal.ConnectionContainerAmbiguous) ||
		!strings.Contains(m.Message, "Deployment payments has containers app, proxy and none is named payments") {
		t.Fatalf("an ambiguous container: %+v", m)
	}
	// A revision Pacto cannot read says so: the patch is neither accepted
	// nor read as no Secret.
	e.reg.annErr = errors.New("the registry did not answer")
	if m, _ := (Cluster{Client: e.c, Registry: e.op.Cluster.Registry}).mediated(t.Context(), ns, paymentsSpec, a); m.Reason != string(refusal.ConnectionContainersUnread) ||
		!strings.Contains(m.Message, "Pacto cannot tell the connection Secrets") || !strings.Contains(m.Message, "the registry did not answer") {
		t.Fatalf("an unreadable revision: %+v", m)
	}
	e.reg.annErr = nil
	delete(e.reg.layers, wiredDigest)
	if m, _ := (Cluster{Client: e.c, Registry: e.op.Cluster.Registry}).mediated(t.Context(), ns, paymentsSpec, a); m.Reason != string(refusal.ConnectionContainersUnread) ||
		!strings.Contains(m.Message, "Pacto cannot read the containers of Deployment payments") {
		t.Fatalf("containers Pacto cannot read: %+v", m)
	}
	a.digest = ""
	if m, _ := (Cluster{Client: e.c, Registry: e.op.Cluster.Registry}).mediated(t.Context(), ns, paymentsSpec, a); m.Reason != "ApplierOverrides" {
		t.Fatalf("a pointer naming nothing accepts no patch: %+v", m)
	}
}

// TestApplierConnectionPatchInPlatform: once the pointer of a managed Stage
// names a revision, the Kustomization Pacto created carries exactly its
// connection patch, follows the next revision, and a hand-written one is
// never touched.
func TestApplierConnectionPatchInPlatform(t *testing.T) {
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
	want, _ := delivery.ConnectionPatch(s.Spec.Service, s.Spec.WorkloadOf(), []string{"app"}, []delivery.Connection{dbConnection(secret)})
	if len(patches) != 1 || !reflect.DeepEqual(patches[0], want) ||
		!strings.Contains(want["patch"].(string), `"containers":[{"env":[{"name":"DB_HOST","valueFrom":{"secretKeyRef":{"key":"host","name":"`+secret+`"}}}],"name":"app"}]`) {
		t.Fatalf("the one container app takes the Secret: patches %v, want %v", patches, want)
	}
	must(t, pe.r.wireConnections(t.Context(), s, src(wiredDigest))) // the same revision writes nothing new
	// Several containers and one named payments: that one takes it.
	pe.bundles.layers[wiredDigest] = deployLayer("proxy", "payments")
	must(t, pe.r.wireConnections(t.Context(), s, src(wiredDigest)))
	patches, _, _ = unstructured.NestedSlice(pe.flux(t, "Kustomization", "staging", "payments-staging").Object, "spec", "patches")
	if want, _ = delivery.ConnectionPatch(s.Spec.Service, s.Spec.WorkloadOf(), []string{"payments"}, []delivery.Connection{dbConnection(secret)}); len(patches) != 1 ||
		!reflect.DeepEqual(patches[0], want) {
		t.Fatalf("the container named payments takes the Secret: patches %v, want %v", patches, want)
	}
	// Several and none named payments: refused, and the patch stays.
	pe.bundles.layers[wiredDigest] = deployLayer("app", "proxy")
	err := pe.r.wireConnections(t.Context(), s, src(wiredDigest))
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ConnectionContainerAmbiguous {
		t.Fatalf("an ambiguous container is refused: %v", err)
	}
	if kept, _, _ := unstructured.NestedSlice(pe.flux(t, "Kustomization", "staging", "payments-staging").Object, "spec", "patches"); !reflect.DeepEqual(kept, patches) {
		t.Fatalf("a refused wiring writes nothing: %v", kept)
	}
	// Containers Pacto cannot read: refused too, never the patch removed.
	delete(pe.bundles.layers, wiredDigest)
	err = pe.r.wireConnections(t.Context(), s, src(wiredDigest))
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ConnectionContainersUnread {
		t.Fatalf("unread containers are refused: %v", err)
	}
	if kept, _, _ := unstructured.NestedSlice(pe.flux(t, "Kustomization", "staging", "payments-staging").Object, "spec", "patches"); !reflect.DeepEqual(kept, patches) {
		t.Fatalf("unread containers keep the patch: %v", kept)
	}
}

// TestConnectionPatchFollowsRunningRevision: a revision Pacto cannot read
// keeps the patch and says why; one whose offering gives an identity output,
// and so positively no Secret, removes it; a Stage Pacto does not manage, or
// a Kustomization that is not the one it created, is never patched.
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
	wired := patches()
	pe.bundles.annErr = errors.New("the registry did not answer")
	err := pe.r.wireConnections(t.Context(), s, src(wiredDigest))
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ConnectionContainersUnread || !strings.Contains(r.Message, "the registry did not answer") ||
		!reflect.DeepEqual(patches(), wired) {
		t.Fatalf("an unreadable revision keeps the patch: %v %v", err, patches())
	}
	pe.bundles.annErr = nil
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

// TestPromoterRefusesAmbiguousConnectionContainer: with the inspector on,
// the promoter refuses, before it writes the pointer, a promote of a managed
// Stage to a version whose workload has several containers and none named
// like the service, and holds one whose workload it cannot read the
// containers of, neither writing the pointer; one container of another name
// goes on to the placement question.
func TestPromoterRefusesAmbiguousConnectionContainer(t *testing.T) {
	for _, tc := range []struct {
		layer   []byte
		code    refusal.Code
		outcome delivery.Outcome
	}{
		{deployLayer("app", "proxy"), refusal.ConnectionContainerAmbiguous, delivery.Rejected},
		{manifestLayer(t, "apiVersion: v1\nkind: ConfigMap\nmetadata: {name: c}\n"), refusal.ConnectionContainersUnread, ""},
		{deployLayer("app"), "", ""},
	} {
		e := managedStageWorld(t, false, inferredHere())
		e.op.Policy.ManifestInspector = true
		wiredBundles(e.reg, "")
		e.reg.contracts[dB], e.reg.layers[dB] = contractRef(c1), tc.layer
		must(t, e.reconcileStage("payments-prod"))
		i := slices.IndexFunc(e.ops(), func(o dv1.Operation) bool { return o.Spec.Type == delivery.TypePromote })
		if i < 0 {
			t.Fatal("no automatic promote")
		}
		e.drive(e.ops()[i].Name)
		o := e.drive(e.ops()[i].Name)
		j := slices.IndexFunc(o.Status.Verdicts, func(v delivery.Verdict) bool { return v.Gate == delivery.GateManifests })
		if j < 0 || refusal.Code(o.Status.Verdicts[j].Citation["code"]) != tc.code || o.Status.Outcome != tc.outcome ||
			tc.code != "" && e.ociDigest("payments-prod") != dA {
			t.Errorf("%s: %s %s %s %+v", tc.code, o.Status.Outcome, o.Status.Reason, o.Status.Message, o.Status.Verdicts)
		}
	}
}

// TestManagedKustomizationStampsTheEnvironment: the Kustomization Pacto
// creates for a managed Stage labels every object it applies, the workload's
// Pacto included, with the Stage's environment; one created before that, or
// whose label someone changed, gets it on the next wiring, with no patch to
// write.
func TestManagedKustomizationStampsTheEnvironment(t *testing.T) {
	pe := idpEnv(t, contract.ArtifactManifests, interceptor.Funcs{}, namespace("staging"), namespace("production"))
	pe.pass(t)
	s := pe.stage(t, "staging", "payments-staging")
	env := func() string {
		v, _, _ := unstructured.NestedString(pe.flux(t, "Kustomization", "staging", "payments-staging").Object,
			"spec", "commonMetadata", "labels", delivery.EnvironmentLabel)
		return v
	}
	if got := env(); got != "staging" {
		t.Fatalf("created with environment %q, want staging", got)
	}
	k := pe.flux(t, "Kustomization", "staging", "payments-staging")
	unstructured.RemoveNestedField(k.Object, "spec", "commonMetadata")
	must(t, pe.c.Update(t.Context(), k))
	ptr := pe.flux(t, "OCIRepository", "staging", "payments-staging")
	src := fluxApplier{&source{obj: ptr, repo: "reg.example/apps/payments"}}
	must(t, pe.r.wireConnections(t.Context(), s, src))
	if got := env(); got != "staging" {
		t.Fatalf("rewired with environment %q, want staging", got)
	}
}

// TestManagedHelmReleaseStampsTheEnvironment: the HelmRelease Pacto creates
// for a chart labels every object it renders with the Stage's environment;
// one created before that, or whose label someone changed, gets it on the
// next wiring, which leaves it alone once it names the environment, surfaces
// a refused write and refuses one that is not the HelmRelease it created.
func TestManagedHelmReleaseStampsTheEnvironment(t *testing.T) {
	pe := idpEnv(t, contract.ArtifactChart, interceptor.Funcs{}, namespace("staging"), namespace("production"))
	pe.pass(t)
	s := pe.stage(t, "staging", "payments-staging")
	env := func() string {
		v, _, _ := unstructured.NestedString(pe.flux(t, "HelmRelease", "staging", "payments-staging").Object,
			"spec", "commonMetadata", "labels", delivery.EnvironmentLabel)
		return v
	}
	if got := env(); got != "staging" {
		t.Fatalf("created with environment %q, want staging", got)
	}
	src := fluxApplier{&source{obj: pe.flux(t, "OCIRepository", "staging", "payments-staging"), repo: "reg.example/apps/payments"}}
	must(t, pe.r.wireConnections(t.Context(), s, src)) // already labelled: nothing to write
	h := pe.flux(t, "HelmRelease", "staging", "payments-staging")
	must(t, unstructured.SetNestedField(h.Object, "qa", "spec", "commonMetadata", "labels", delivery.EnvironmentLabel))
	must(t, pe.c.Update(t.Context(), h))
	must(t, pe.r.wireConnections(t.Context(), s, src))
	if got := env(); got != "staging" {
		t.Fatalf("rewired with environment %q, want staging", got)
	}
	h = pe.flux(t, "HelmRelease", "staging", "payments-staging")
	must(t, unstructured.SetNestedField(h.Object, "qa", "spec", "commonMetadata", "labels", delivery.EnvironmentLabel))
	must(t, pe.c.Update(t.Context(), h))
	plain := pe.r.Client
	pe.r.Client = interceptor.NewClient(pe.c, interceptor.Funcs{
		Patch: func(context.Context, client.WithWatch, client.Object, client.Patch, ...client.PatchOption) error {
			return errors.New("refused")
		}})
	if err := pe.r.wireConnections(t.Context(), s, src); err == nil || !strings.Contains(err.Error(), "refused") {
		t.Fatalf("a refused label write must surface: %v", err)
	}
	pe.r.Client = plain
	h = pe.flux(t, "HelmRelease", "staging", "payments-staging")
	must(t, pe.c.Delete(t.Context(), h))
	h.SetResourceVersion("")
	h.SetUID("")
	must(t, pe.c.Create(t.Context(), h))
	if err := pe.r.wireConnections(t.Context(), s, src); err == nil || !strings.Contains(err.Error(), "HelmRelease payments-staging") {
		t.Fatalf("a HelmRelease Pacto did not create is refused: %v", err)
	}
}
