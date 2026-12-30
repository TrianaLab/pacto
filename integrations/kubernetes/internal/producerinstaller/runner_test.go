/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package producerinstaller

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-logr/logr/funcr"
	"github.com/google/go-containerregistry/pkg/registry"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	ggcrmutate "github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/static"
	ggcrtypes "github.com/google/go-containerregistry/pkg/v1/types"
	"github.com/sigstore/sigstore-go/pkg/root"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	dynfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

const (
	ns       = "pacto-system"
	accepted = "pacto-producer-accepted"
	ourID    = "key-hub"
	repoAWS  = "zot.local/acme/platform/producers/provider-aws"
	dgst     = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
	pkgAWS   = "xpkg.upbound.io/upbound/provider-aws:v1.14.0@sha256:4b2a000000000000000000000000000000000000000000000000000000000000"
	pkgFam   = "xpkg.upbound.io/upbound/provider-family-aws:v1.14.0@sha256:9c1e000000000000000000000000000000000000000000000000000000000000"
	pkgFn    = "xpkg.upbound.io/crossplane-contrib/function-patch-and-transform@sha256:7f00000000000000000000000000000000000000000000000000000000000000"
)

var person = delivery.PublisherIdentity{Issuer: "https://accounts.google.com", Subject: "ana@acme.io"}

var trusted = []delivery.SignerRule{{Issuer: person.Issuer, Subject: "^ana@acme\\.io$"}}

const providerYAML = `kind: Producer
name: provider-aws
version: 1.14.0
spec:
  type: provider
  package: ` + pkgAWS + `
  dependencies:
    - type: provider
      package: ` + pkgFam + `
    - type: function
      package: ` + pkgFn + `
  install:
    - member: hub
      identity: ` + ourID + `
`

// fakeRegistry serves one artifact per repo:tag.
type fakeRegistry struct {
	tags              map[string][]string
	mt                string
	files             map[string][]byte
	tagsErr, filesErr error
	headErr           error
	headNil           bool
}

func (f *fakeRegistry) Tags(_ context.Context, repo string) ([]string, error) {
	return f.tags[repo], f.tagsErr
}

func (f *fakeRegistry) Head(context.Context, string) (*publish.Remote, error) {
	if f.headNil || f.headErr != nil {
		return nil, f.headErr
	}
	return &publish.Remote{Digest: dgst}, nil
}

func (f *fakeRegistry) Files(context.Context, string, string, int64) (string, map[string][]byte, error) {
	return f.mt, f.files, f.filesErr
}

type env struct {
	t    *testing.T
	reg  *fakeRegistry
	dyn  *dynfake.FakeDynamicClient
	r    *Runner
	logs []string
}

func newEnv(t *testing.T, decl string, objs ...runtime.Object) *env {
	t.Helper()
	// The repository and version tag a declaration is read under are its
	// own: provider-aws's at 1.14.0, any other producer's at its version.
	repo, tags := repoAWS, []string{"1.13.0", "1.14.0", "latest"}
	if d, err := producer.Parse([]byte(decl)); err == nil && d.Name != "provider-aws" {
		repo, tags = "zot.local/acme/platform/producers/"+d.Name, []string{d.Version, "latest"}
	}
	e := &env{t: t, reg: &fakeRegistry{tags: map[string][]string{repo: tags}, mt: producer.MediaType,
		files: map[string][]byte{producer.File: []byte(decl)}}}
	e.dyn = fakeCluster(t, objs...)
	kube := fake.NewClientBuilder().WithObjects(&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: accepted},
		Data: map[string]string{IdentityKey: ourID}}).Build()
	e.r = &Runner{Registry: e.reg, List: func(context.Context) ([]string, error) { return []string{repo}, nil },
		Signers: func(context.Context, string, string) ([]delivery.PublisherIdentity, error) {
			return []delivery.PublisherIdentity{person}, nil
		},
		Publishers: trusted, Client: kube, Namespace: ns, Accepted: accepted, Dynamic: e.dyn,
		Log: funcr.New(func(_, args string) { e.logs = append(e.logs, args) }, funcr.Options{})}
	return e
}

// fakeCluster serves the six resources, records the field manager of a
// create and server-side applies as far as the installer needs.
func fakeCluster(t *testing.T, objs ...runtime.Object) *dynfake.FakeDynamicClient {
	t.Helper()
	kinds := map[schema.GroupVersionResource]string{pgComposites: "PostgreSQLList"}
	for k, gvr := range resources {
		kinds[gvr] = k + "List"
	}
	dyn := dynfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), kinds, objs...)
	dyn.PrependReactor("create", "*", func(a k8stesting.Action) (bool, runtime.Object, error) {
		ca := a.(k8stesting.CreateActionImpl)
		u := ca.GetObject().(*unstructured.Unstructured)
		u.SetManagedFields([]metav1.ManagedFieldsEntry{{Manager: ca.CreateOptions.FieldManager}})
		return false, nil, nil
	})
	dyn.PrependReactor("patch", "*", func(a k8stesting.Action) (bool, runtime.Object, error) {
		pa := a.(k8stesting.PatchActionImpl)
		if pa.GetPatchType() != types.ApplyPatchType {
			return false, nil, nil
		}
		old, err := dyn.Tracker().Get(pa.GetResource(), "", pa.GetName())
		if err != nil {
			return true, nil, err
		}
		u := &unstructured.Unstructured{}
		if err := json.Unmarshal(pa.GetPatch(), &u.Object); err != nil {
			return true, nil, err
		}
		u.SetManagedFields(old.(*unstructured.Unstructured).GetManagedFields())
		u.SetResourceVersion(old.(*unstructured.Unstructured).GetResourceVersion())
		return true, u, dyn.Tracker().Update(pa.GetResource(), u, "")
	})
	return dyn
}

func (e *env) get(kind, name string) *unstructured.Unstructured {
	e.t.Helper()
	u, err := e.dyn.Resource(resources[kind]).Get(e.t.Context(), name, metav1.GetOptions{})
	if err != nil {
		return nil
	}
	return u
}

func (e *env) writes() int {
	n := 0
	for _, a := range e.dyn.Actions() {
		if v := a.GetVerb(); v == "create" || v == "patch" || v == "update" || v == "delete" {
			n++
		}
	}
	return n
}

func (e *env) logged(s string) bool { return strings.Contains(strings.Join(e.logs, "\n"), s) }

func ours(kind, name, producerName, source string) *unstructured.Unstructured {
	u := object(kind, name, map[string]any{"package": "old"})
	u.SetLabels(map[string]string{block.LabelManagedBy: block.ManagedBy, block.LabelBlock: producerName})
	u.SetAnnotations(map[string]string{AnnotationSource: source})
	u.SetManagedFields([]metav1.ManagedFieldsEntry{{Manager: FieldManager}})
	return u
}

func TestInstallerAppliesOnlyOwnIdentity(t *testing.T) {
	e := newEnv(t, strings.Replace(providerYAML, ourID, "key-eu-prod", 1))
	if err := e.r.Tick(t.Context()); err != nil || e.writes() != 0 {
		t.Fatalf("tick %v wrote %d objects for another cluster's identity", err, e.writes())
	}
	e = newEnv(t, providerYAML)
	if err := e.r.Tick(t.Context()); err != nil || e.get("Provider", "provider-aws") == nil {
		t.Fatalf("tick %v; the provider naming this identity was not installed", err)
	}
}

func TestProducerInstallSkipsDependencyResolution(t *testing.T) {
	e := newEnv(t, providerYAML)
	if err := e.r.Tick(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, k := range [][2]string{{"Provider", "provider-aws"}, {"Provider", "provider-family-aws"}, {"Function", "function-patch-and-transform"}} {
		u := e.get(k[0], k[1])
		if skip, _, _ := unstructured.NestedBool(u.Object, "spec", "skipDependencyResolution"); !skip {
			t.Fatalf("%s %s resolves its dependencies: %v", k[0], k[1], u.Object)
		}
	}
}

func TestInstallerInstallsDependenciesAsPinnedObjects(t *testing.T) {
	e := newEnv(t, providerYAML)
	if err := e.r.Tick(t.Context()); err != nil {
		t.Fatal(err)
	}
	if p, _, _ := unstructured.NestedString(e.get("Provider", "provider-family-aws").Object, "spec", "package"); p != pkgFam {
		t.Fatalf("dependency package %q, want %s", p, pkgFam)
	}
	if p, _, _ := unstructured.NestedString(e.get("Function", "function-patch-and-transform").Object, "spec", "package"); p != pkgFn {
		t.Fatalf("function dependency package %q", p)
	}
	u := e.get("Provider", "provider-aws")
	if u.GetLabels()[block.LabelBlockVersion] != "1.14.0" || u.GetAnnotations()[AnnotationSource] != repoAWS+"@"+dgst {
		t.Fatalf("labels %v annotations %v", u.GetLabels(), u.GetAnnotations())
	}
}

// adapterYAML is an interface adapter's package: a configuration that
// depends on its interface's package, the provider it composes with and a
// function.
const adapterYAML = `kind: Producer
name: postgresql-aws-rds
version: 1.0.0
spec:
  type: configuration
  package: ghcr.io/trianalab/pacto/catalog/crossplane/postgresql-aws-rds@sha256:aa00000000000000000000000000000000000000000000000000000000000000
  dependencies:
    - type: configuration
      package: ghcr.io/trianalab/pacto/catalog/crossplane/postgresql@sha256:bb00000000000000000000000000000000000000000000000000000000000000
    - type: provider
      package: xpkg.upbound.io/upbound/provider-aws-rds@sha256:cc00000000000000000000000000000000000000000000000000000000000000
    - type: function
      package: ` + pkgFn + `
  install:
    - member: hub
      identity: ` + ourID + `
`

// pgComposites is the interface postgresql's composite resource.
var pgComposites = schema.GroupVersionResource{Group: "catalog.pacto.trianalab.io", Version: "v1", Resource: "postgresqls"}

// TestInstallerHoldsAConfigurationThatDropsACompositionInUse: an update of
// the postgresql Configuration whose package no longer ships a Composition
// an XR still names is held with BlockInUse (D21) while the rest installs;
// a package that keeps it is applied; a package not read is an error, so
// the update waits.
func TestInstallerHoldsAConfigurationThatDropsACompositionInUse(t *testing.T) {
	comp := object("Composition", "postgresql-large", map[string]any{"compositeTypeRef": map[string]any{"apiVersion": "catalog.pacto.trianalab.io/v1", "kind": "PostgreSQL"}})
	comp.SetOwnerReferences([]metav1.OwnerReference{{APIVersion: "pkg.crossplane.io/v1", Kind: "ConfigurationRevision", Name: "postgresql-0123456789ab", UID: "u"}})
	xrd := object("CompositeResourceDefinition", "postgresqls.catalog.pacto.trianalab.io",
		map[string]any{"group": "catalog.pacto.trianalab.io", "names": map[string]any{"kind": "PostgreSQL", "plural": "postgresqls"}})
	xr := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "catalog.pacto.trianalab.io/v1", "kind": "PostgreSQL",
		"metadata": map[string]any{"name": "orders-db", "namespace": "team-a"}, "spec": map[string]any{"compositionRef": map[string]any{"name": "postgresql-large"}}}}
	installed := func(kept func(context.Context, string) ([]string, error)) (*env, error) {
		e := newEnv(t, adapterYAML, ours("Configuration", "postgresql", "postgresql-aws-rds", repoAWS+"@sha256:old"), comp.DeepCopy(), xrd.DeepCopy(), xr.DeepCopy())
		e.r.Kept = kept
		return e, e.r.Tick(t.Context())
	}
	pkgOf := func(e *env) string {
		p, _, _ := unstructured.NestedString(e.get("Configuration", "postgresql").Object, "spec", "package")
		return p
	}
	e, err := installed(func(context.Context, string) ([]string, error) { return []string{"postgresql-small"}, nil })
	if err != nil || pkgOf(e) != "old" || !e.logged(string(refusal.BlockInUse)) || !e.logged("PostgreSQL team-a/orders-db uses Composition postgresql-large") ||
		e.get("Configuration", "postgresql-aws-rds") == nil {
		t.Fatalf("a dropped Composition in use: tick %v, package %q, logs %v", err, pkgOf(e), e.logs)
	}
	if e, err := installed(func(context.Context, string) ([]string, error) { return []string{"postgresql-large"}, nil }); err != nil || pkgOf(e) == "old" {
		t.Fatalf("a package that keeps it: tick %v, package %q", err, pkgOf(e))
	}
	if e, err := installed(func(context.Context, string) ([]string, error) { return nil, errors.New("pull down") }); err == nil || pkgOf(e) != "old" {
		t.Fatalf("a package not read: tick %v, package %q", err, pkgOf(e))
	}
	if e, err := installed(nil); err == nil || pkgOf(e) != "old" {
		t.Fatalf("no registry: tick %v, package %q", err, pkgOf(e))
	}
}

// TestInstallerInstallsAdapterDependenciesFirst: an adapter's declared
// interface package, provider and function install, under producer-kind
// trust, before the adapter's own package, so nothing waits on dependency
// resolution, which stays off; an untrusted declaration installs none.
func TestInstallerInstallsAdapterDependenciesFirst(t *testing.T) {
	e := newEnv(t, adapterYAML)
	if err := e.r.Tick(t.Context()); err != nil {
		t.Fatal(err)
	}
	var created []string
	for _, a := range e.dyn.Actions() {
		if c, ok := a.(k8stesting.CreateAction); ok {
			created = append(created, c.GetObject().(*unstructured.Unstructured).GetKind()+"/"+c.GetObject().(*unstructured.Unstructured).GetName())
		}
	}
	want := []string{"Configuration/postgresql", "DeploymentRuntimeConfig/" + producer.RuntimeConfigPrefix + "provider-aws-rds",
		"Provider/provider-aws-rds", "Function/function-patch-and-transform", "Configuration/postgresql-aws-rds"}
	if strings.Join(created, " ") != strings.Join(want, " ") {
		t.Fatalf("created %v", created)
	}
	if skip, _, _ := unstructured.NestedBool(e.get("Provider", "provider-aws-rds").Object, "spec", "skipDependencyResolution"); !skip {
		t.Fatal("the declared provider resolves its dependencies")
	}
	e = newEnv(t, adapterYAML)
	e.r.Publishers = nil
	if err := e.r.Tick(t.Context()); err != nil || e.writes() != 0 {
		t.Fatalf("an untrusted adapter declaration: tick %v wrote %d", err, e.writes())
	}
}

func TestInstallerSetsRuntimeConfigServiceAccount(t *testing.T) {
	e := newEnv(t, providerYAML)
	if err := e.r.Tick(t.Context()); err != nil {
		t.Fatal(err)
	}
	rc := e.get("DeploymentRuntimeConfig", "pacto-provider-aws")
	if sa, _, _ := unstructured.NestedString(rc.Object, "spec", "serviceAccountTemplate", "metadata", "name"); sa != "pacto-provider-aws" {
		t.Fatalf("runtime config %v", rc.Object)
	}
	if ref, _, _ := unstructured.NestedString(e.get("Provider", "provider-aws").Object, "spec", "runtimeConfigRef", "name"); ref != "pacto-provider-aws" {
		t.Fatalf("provider runtimeConfigRef %q", ref)
	}
	if e.get("DeploymentRuntimeConfig", "pacto-provider-family-aws") == nil {
		t.Fatal("a provider dependency runs under no pinned ServiceAccount")
	}
}

func TestInstallerRefusesUnverifiedDeclaration(t *testing.T) {
	for name, signers := range map[string]func(context.Context, string, string) ([]delivery.PublisherIdentity, error){
		"unsigned": func(context.Context, string, string) ([]delivery.PublisherIdentity, error) {
			return nil, publish.ErrNoSignature
		},
		"no error": func(context.Context, string, string) ([]delivery.PublisherIdentity, error) { return nil, nil },
	} {
		e := newEnv(t, providerYAML)
		e.r.Signers = signers
		_, held, err := e.r.Read(t.Context(), repoAWS)
		if err != nil || held == nil || held.Code != refusal.BlockSignatureUnverified {
			t.Fatalf("%s: held %+v, %v", name, held, err)
		}
		if err := e.r.Tick(t.Context()); err != nil || e.writes() != 0 || !e.logged("BlockSignatureUnverified") {
			t.Fatalf("%s: tick %v wrote %d; logs %v", name, err, e.writes(), e.logs)
		}
	}
}

func TestInstallerRefusesPublisherWithoutProducerKind(t *testing.T) {
	for name, rules := range map[string][]delivery.SignerRule{"none": nil, "other": {{Issuer: person.Issuer, Subject: "^bob@acme\\.io$"}}} {
		e := newEnv(t, providerYAML)
		e.r.Publishers = rules
		if _, held, _ := e.r.Read(t.Context(), repoAWS); held == nil || held.Code != refusal.BlockPublisherNotTrusted {
			t.Fatalf("%s: held %+v", name, held)
		}
	}
}

func TestInstallerHeldDeclarations(t *testing.T) {
	cases := map[string]struct {
		mutate func(*env)
		code   refusal.Code
	}{
		"no version":   {func(e *env) { e.reg.tags[repoAWS] = []string{"latest"} }, refusal.ProducerNotFound},
		"not producer": {func(e *env) { e.reg.files[producer.File] = []byte("kind: Other\n") }, refusal.ContractInvalid},
		"other type":   {func(e *env) { e.reg.mt = "application/vnd.oci.image.config.v1+json" }, refusal.ContractInvalid},
		"tag only": {func(e *env) {
			e.reg.files[producer.File] = []byte(strings.Replace(providerYAML, pkgAWS, "xpkg.upbound.io/upbound/provider-aws:v1.14.0", 1))
		}, refusal.BlockRefNotPinned},
	}
	for name, c := range cases {
		e := newEnv(t, providerYAML)
		c.mutate(e)
		_, held, err := e.r.Read(t.Context(), repoAWS)
		if err != nil || held == nil || held.Code != c.code {
			t.Fatalf("%s: held %+v, %v", name, held, err)
		}
		// The parse error is a cause the log reads; the refusal's own words are fixed.
		if c.code == refusal.ContractInvalid && (held.Served().Message == held.Message || !strings.HasSuffix(held.Served().Message, " holds no producer: "+refusal.CauseHidden+".")) {
			t.Fatalf("%s: %q served %q", name, held.Message, held.Served().Message)
		}
	}
}

func TestInstallerRegistryUnreadableIsAnError(t *testing.T) {
	boom := errors.New("boom")
	for name, mutate := range map[string]func(*env){
		"tags":     func(e *env) { e.reg.tagsErr = boom },
		"head":     func(e *env) { e.reg.headErr = boom },
		"head nil": func(e *env) { e.reg.headNil = true },
		"files":    func(e *env) { e.reg.filesErr = boom },
		"list":     func(e *env) { e.r.List = func(context.Context) ([]string, error) { return nil, boom } },
	} {
		e := newEnv(t, providerYAML)
		mutate(e)
		if err := e.r.Tick(t.Context()); err == nil || e.writes() != 0 {
			t.Fatalf("%s: tick %v wrote %d", name, err, e.writes())
		}
	}
}

func TestInstallerWaitsForIdentity(t *testing.T) {
	e := newEnv(t, providerYAML)
	e.r.Client = fake.NewClientBuilder().Build()
	if err := e.r.Tick(t.Context()); err != nil || e.writes() != 0 || !e.logged("waiting for the operator") {
		t.Fatalf("no ConfigMap: tick %v wrote %d", err, e.writes())
	}
	e.r.Client = fake.NewClientBuilder().WithObjects(&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: accepted}}).Build()
	if err := e.r.Tick(t.Context()); err != nil || e.writes() != 0 {
		t.Fatalf("no identity: tick %v wrote %d", err, e.writes())
	}
	e.r.Client = fake.NewClientBuilder().WithInterceptorFuncs(interceptor.Funcs{Get: func(context.Context, client.WithWatch, client.ObjectKey, client.Object, ...client.GetOption) error {
		return errors.New("boom")
	}}).Build()
	if err := e.r.Tick(t.Context()); err == nil {
		t.Fatal("an unreadable ConfigMap read as no identity")
	}
}

func TestInstallerNeverTouchesForeignPackage(t *testing.T) {
	foreign := object("Provider", "provider-aws", map[string]any{"package": "someone-else"})
	unmanaged := ours("Provider", "provider-family-aws", "provider-aws", "x")
	unmanaged.SetManagedFields(nil)
	e := newEnv(t, providerYAML, foreign, unmanaged)
	if err := e.r.Tick(t.Context()); err != nil {
		t.Fatal(err)
	}
	if p, _, _ := unstructured.NestedString(e.get("Provider", "provider-aws").Object, "spec", "package"); p != "someone-else" {
		t.Fatalf("the installer overwrote a Provider it did not install: %q", p)
	}
	if p, _, _ := unstructured.NestedString(e.get("Provider", "provider-family-aws").Object, "spec", "package"); p != "old" {
		t.Fatalf("the installer overwrote an object no managedFields entry of its own names: %q", p)
	}
	if !e.logged("left alone") {
		t.Fatalf("logs %v", e.logs)
	}
}

func TestInstallerUpdatesOwnObjectFromAnotherDeclaration(t *testing.T) {
	e := newEnv(t, providerYAML, ours("Provider", "provider-aws", "provider-aws", repoAWS+"@sha256:old"))
	if err := e.r.Tick(t.Context()); err != nil {
		t.Fatal(err)
	}
	if p, _, _ := unstructured.NestedString(e.get("Provider", "provider-aws").Object, "spec", "package"); p != pkgAWS {
		t.Fatalf("own provider not upgraded: %q", p)
	}
}

func TestInstallerIsIdempotent(t *testing.T) {
	e := newEnv(t, providerYAML)
	if err := e.r.Tick(t.Context()); err != nil {
		t.Fatal(err)
	}
	n := e.writes()
	if err := e.r.Tick(t.Context()); err != nil || e.writes() != n {
		t.Fatalf("the second tick wrote %d objects (%v)", e.writes()-n, err)
	}
}

func TestInstallerWriteErrors(t *testing.T) {
	boom := errors.New("boom")
	for _, verb := range []string{"get", "create"} {
		e := newEnv(t, providerYAML)
		e.dyn.PrependReactor(verb, "*", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, boom })
		if err := e.r.Tick(t.Context()); err == nil {
			t.Fatalf("a failed %s read as installed", verb)
		}
	}
}

// removalOf is provider-aws's action published at 1.15.0, the version
// after the installed 1.14.0, as pacto block publish does, tagged in e.
func removalOf(e *env, action string) map[string][]byte {
	e.reg.tags[repoAWS] = append(e.reg.tags[repoAWS], "1.15.0")
	return map[string][]byte{producer.File: []byte(strings.Replace(providerYAML, "version: 1.14.0", "version: 1.15.0", 1)), producer.RemovalFile: producer.RemovalYAML(action)}
}

func TestInstallerUninstallOnlyOwnLabelled(t *testing.T) {
	foreign := ours("Provider", "provider-family-aws", "provider-aws", "x")
	foreign.SetManagedFields([]metav1.ManagedFieldsEntry{{Manager: "kubectl"}})
	e := newEnv(t, providerYAML, ours("Provider", "provider-aws", "provider-aws", "x"), ours("DeploymentRuntimeConfig", "pacto-provider-aws", "provider-aws", "x"),
		foreign, ours("Provider", "provider-gcp", "provider-gcp", "x"))
	if err := e.r.Tick(t.Context()); err != nil || e.get("Provider", "provider-aws") == nil {
		t.Fatalf("a declaration with no removal removed the producer (%v)", err)
	}
	e.reg.files = removalOf(e, "delete")
	if err := e.r.Tick(t.Context()); err != nil {
		t.Fatal(err)
	}
	if e.get("Provider", "provider-aws") != nil || e.get("DeploymentRuntimeConfig", "pacto-provider-aws") != nil {
		t.Fatal("a published delete left the installer's own objects")
	}
	if e.get("Provider", "provider-family-aws") == nil || e.get("Provider", "provider-gcp") == nil {
		t.Fatal("a published delete removed an object another manager or producer owns")
	}
}

func TestInstallerUninstallErrors(t *testing.T) {
	for verb, err := range map[string]error{"list": errors.New("boom"), "delete": errors.New("boom")} {
		e := newEnv(t, providerYAML, ours("Provider", "provider-aws", "provider-aws", "x"))
		e.reg.files = removalOf(e, "retire")
		e.dyn.PrependReactor(verb, "*", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, err })
		if got := e.r.Tick(t.Context()); got == nil {
			t.Fatalf("a failed %s read as removed", verb)
		}
	}
	e := newEnv(t, providerYAML, ours("Provider", "provider-aws", "provider-aws", "x"))
	e.reg.files = removalOf(e, "retire")
	e.dyn.PrependReactor("delete", "*", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewNotFound(schema.GroupResource{}, "gone")
	})
	if err := e.r.Tick(t.Context()); err != nil {
		t.Fatalf("an object already gone is removed: %v", err)
	}
}

func TestInstallerHostedAppliesXRDAndComposition(t *testing.T) {
	hosted := `kind: Producer
name: team-queue
version: 0.1.0
spec:
  type: hosted
  hosted: {base: composition, files: [xrd.yaml, composition.yaml]}
  install: [{member: hub, identity: ` + ourID + `}]
`
	e := newEnv(t, hosted)
	e.reg.files["xrd.yaml"] = []byte("apiVersion: apiextensions.crossplane.io/v1\nkind: CompositeResourceDefinition\nmetadata: {name: xqueues.acme.io}\n")
	e.reg.files["composition.yaml"] = []byte("apiVersion: apiextensions.crossplane.io/v1\nkind: Composition\nmetadata: {name: queue}\n")
	if err := e.r.Tick(t.Context()); err != nil {
		t.Fatal(err)
	}
	if e.get("CompositeResourceDefinition", "xqueues.acme.io") == nil || e.get("Composition", "queue") == nil {
		t.Fatal("the hosted producer's XRD and Composition were not applied")
	}
	for name, file := range map[string]string{
		"not yaml":   "[",
		"empty":      "",
		"other kind": "apiVersion: rbac.authorization.k8s.io/v1\nkind: ClusterRole\nmetadata: {name: x}\n",
		"other grp":  "apiVersion: example.io/v1\nkind: Composition\nmetadata: {name: x}\n",
		"unnamed":    "apiVersion: apiextensions.crossplane.io/v1\nkind: Composition\n",
		"namespaced": "apiVersion: apiextensions.crossplane.io/v1\nkind: Composition\nmetadata: {name: x, namespace: team}\n",
	} {
		e := newEnv(t, hosted)
		e.reg.files["xrd.yaml"], e.reg.files["composition.yaml"] = []byte(file), []byte(file)
		if err := e.r.Tick(t.Context()); err != nil || e.writes() != 0 || !e.logged("producer held") {
			t.Fatalf("%s: tick %v wrote %d", name, err, e.writes())
		}
	}
}

func TestRenderChartInstallsNothing(t *testing.T) {
	for _, d := range []producer.Doc{
		{Name: "c", Spec: producer.Spec{Type: producer.TypeChart, Package: "oci://x@sha256:1"}},
		{Name: "h", Spec: producer.Spec{Type: producer.TypeHosted, Hosted: &producer.Hosted{Base: "chart", Files: []string{"Chart.yaml"}}}},
	} {
		if objs, err := Render(Declaration{Doc: d}); err != nil || len(objs) != 0 {
			t.Fatalf("%s rendered %d objects (%v)", d.Spec.Type, len(objs), err)
		}
	}
	objs, _ := Render(Declaration{Doc: producer.Doc{Name: "cfg", Spec: producer.Spec{Type: producer.TypeConfiguration, Package: "x/cfg@sha256:1"}}})
	if len(objs) != 1 || objs[0].GetKind() != "Configuration" {
		t.Fatalf("configuration rendered %v", objs)
	}
}

func TestResourcesAreTheSixTheChartGrants(t *testing.T) {
	got := make([]string, 0, len(resources))
	for _, r := range Resources() {
		got = append(got, r.Group+"/"+r.Resource)
	}
	want := "apiextensions.crossplane.io/compositeresourcedefinitions apiextensions.crossplane.io/compositions pkg.crossplane.io/configurations " +
		"pkg.crossplane.io/deploymentruntimeconfigs pkg.crossplane.io/functions pkg.crossplane.io/providers"
	if strings.Join(got, " ") != want {
		t.Fatalf("resources %v", got)
	}
}

func TestStartTicksUntilDone(t *testing.T) {
	e := newEnv(t, providerYAML)
	e.r.List = func(context.Context) ([]string, error) { return nil, errors.New("boom") }
	e.r.Interval = time.Millisecond
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if err := e.r.Start(ctx); err != nil || !e.logged("retrying on the next tick") {
		t.Fatalf("start %v; logs %v", err, e.logs)
	}
}

func TestPackagesFromVerifiedDeclarations(t *testing.T) {
	e := newEnv(t, providerYAML)
	got, err := e.r.Packages(t.Context(), ourID)
	if err != nil || strings.Join(got, " ") != pkgFn+" "+pkgAWS+" "+pkgFam {
		t.Fatalf("packages %v, %v", got, err)
	}
	if got, _ := e.r.Packages(t.Context(), "key-eu-prod"); len(got) != 0 {
		t.Fatalf("another cluster's identity accepts %v", got)
	}
	e.r.Signers = func(context.Context, string, string) ([]delivery.PublisherIdentity, error) { return nil, nil }
	if got, _ := e.r.Packages(t.Context(), ourID); len(got) != 0 {
		t.Fatalf("an unsigned declaration accepts %v", got)
	}
	e = newEnv(t, providerYAML)
	e.reg.files[producer.RemovalFile] = producer.RemovalYAML("delete")
	if got, _ := e.r.Packages(t.Context(), ourID); len(got) != 0 {
		t.Fatalf("a published delete accepts %v", got)
	}
	hosted := newEnv(t, "kind: Producer\nname: q\nversion: 0.1.0\nspec:\n  type: hosted\n  hosted: {base: composition, files: [x.yaml]}\n  install: [{member: hub, identity: "+ourID+"}]\n")
	if got, err := hosted.r.Packages(t.Context(), ourID); err != nil || len(got) != 0 {
		t.Fatalf("a hosted producer accepts %v, %v", got, err)
	}
	for name, mutate := range map[string]func(*env){
		"list": func(e *env) { e.r.List = func(context.Context) ([]string, error) { return nil, errors.New("boom") } },
		"read": func(e *env) { e.reg.tagsErr = errors.New("boom") },
	} {
		e := newEnv(t, providerYAML)
		mutate(e)
		if got, err := e.r.Packages(t.Context(), ourID); err == nil {
			t.Fatalf("%s: an unreadable registry accepts %v", name, got)
		}
	}
}

func TestUseRegistryReadsPublishedProducers(t *testing.T) {
	srv := httptest.NewServer(registry.New(registry.Logger(log.New(io.Discard, "", 0))))
	t.Cleanup(srv.Close)
	host := strings.TrimPrefix(srv.URL, "http://")
	reg := publish.NewClient(nil, host)
	repo := producer.Repository(host+"/acme", "provider-aws")
	img := publish.FilesArtifact(producer.MediaType, map[string][]byte{producer.File: []byte(providerYAML)}, func(string) string { return producer.MediaType })
	digest, err := reg.Write(t.Context(), repo, img)
	if err != nil {
		t.Fatal(err)
	}
	if err := reg.Tag(t.Context(), repo, digest, "1.14.0"); err != nil {
		t.Fatal(err)
	}
	r := &Runner{Log: funcr.New(func(string, string) {}, funcr.Options{})}
	if err := r.UseRegistry(host+"/acme", nil, []string{host}, root.TrustedMaterialCollection{}); err != nil {
		t.Fatal(err)
	}
	repos, err := r.List(t.Context())
	if err != nil || len(repos) != 1 || repos[0] != repo {
		t.Fatalf("listed %v, %v", repos, err)
	}
	d, held, err := r.Read(t.Context(), repo)
	if err != nil || held == nil || held.Code != refusal.BlockSignatureUnverified || d.Repo != "" {
		t.Fatalf("an unsigned published producer read %+v held %+v, %v", d, held, err)
	}
	pkg := host + "/acme/configuration@" + pushPackage(t, reg, host+"/acme/configuration",
		"kind: Composition\nmetadata: {name: xpostgres-dev}\n---\nkind: XRD\nmetadata: {name: xpostgres}\n")
	if kept, err := r.Kept(t.Context(), pkg); err != nil || len(kept) != 1 || kept[0] != "xpostgres-dev" {
		t.Fatalf("the package's Compositions read %v, %v", kept, err)
	}
	if err := r.UseRegistry("bad registry/acme", nil, nil, root.TrustedMaterialCollection{}); err == nil {
		t.Fatal("a malformed registry was accepted")
	}
}

// pushPackage writes a one-layer Crossplane package whose package.yaml is
// stream to repo and returns its digest.
func pushPackage(t *testing.T, reg *publish.Client, repo, stream string) string {
	t.Helper()
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	must(tw.WriteHeader(&tar.Header{Name: "package.yaml", Mode: 0o644, Size: int64(len(stream)), Typeflag: tar.TypeReg}))
	_, err := tw.Write([]byte(stream))
	must(err)
	must(tw.Close())
	must(gz.Close())
	img, err := ggcrmutate.AppendLayers(empty.Image, static.NewLayer(buf.Bytes(), ggcrtypes.DockerLayer))
	must(err)
	digest, err := reg.Write(t.Context(), repo, img)
	must(err)
	return digest
}

func TestParsePublishers(t *testing.T) {
	rules, err := ParsePublishers([]byte("- {issuer: https://accounts.google.com, subject: '^ana@acme\\.io$'}\n"))
	if err != nil || len(rules) != 1 || !rules[0].Matches(person) {
		t.Fatalf("rules %+v, %v", rules, err)
	}
	if rules, err := ParsePublishers(nil); err != nil || len(rules) != 0 {
		t.Fatalf("no bytes trust %+v, %v", rules, err)
	}
	if _, err := ParsePublishers([]byte("- {issuer: x, subjekt: y}\n")); err == nil {
		t.Fatal("an unknown field was accepted")
	}
}

// object is a cluster-scoped object of kind named name with spec.
func object(kind, name string, spec map[string]any) *unstructured.Unstructured {
	gvr := resources[kind]
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": gvr.GroupVersion().String(), "kind": kind,
		"metadata": map[string]any{"name": name}, "spec": spec}}
}

// TestInstallerRefusesReplayedDeclarations: the signature covers the digest
// only, so a signed declaration re-tagged as a higher version, copied from
// another producer's repository, older than the installed version, or a
// removal no newer than it, is held with DeclarationReplayed and changes
// nothing installed (sec-c p12 F6, F17).
func TestInstallerRefusesReplayedDeclarations(t *testing.T) {
	// An older signed 1.13.0 declaration re-tagged 9.9.9.
	e := newEnv(t, strings.Replace(providerYAML, "version: 1.14.0", "version: 1.13.0", 1))
	e.reg.tags[repoAWS] = []string{"1.14.0", "9.9.9"}
	if _, held, err := e.r.Read(t.Context(), repoAWS); err != nil || held == nil || held.Code != refusal.DeclarationReplayed {
		t.Fatalf("a re-tagged declaration: %v %+v", err, held)
	}
	if pkgs, err := e.r.Packages(t.Context(), ourID); err != nil || len(pkgs) != 0 {
		t.Fatalf("a re-tagged declaration's packages were accepted: %v %v", pkgs, err)
	}
	// Another producer's declaration copied into this repository.
	e = newEnv(t, strings.Replace(providerYAML, "name: provider-aws", "name: provider-gcp", 1))
	e.reg.tags = map[string][]string{repoAWS: {"1.14.0"}}
	e.r.List = func(context.Context) ([]string, error) { return []string{repoAWS}, nil }
	if _, held, _ := e.r.Read(t.Context(), repoAWS); held == nil || held.Code != refusal.DeclarationReplayed {
		t.Fatalf("a copied declaration: %+v", held)
	}
}

// TestInstallerRefusesDowngradesAndStaleRemovals: with 1.14.0 installed, a
// signed 1.13.0 read as the newest once the newer tags are deleted, and a
// removal published at 1.14.0, change nothing (sec-c p12 F6, F17).
func TestInstallerRefusesDowngradesAndStaleRemovals(t *testing.T) {
	installed := func() *env {
		e := newEnv(t, providerYAML)
		if err := e.r.Tick(t.Context()); err != nil || e.get("Provider", "provider-aws") == nil {
			t.Fatal(err)
		}
		return e
	}
	e := installed()
	e.reg.tags[repoAWS] = []string{"1.13.0"}
	e.reg.files = map[string][]byte{producer.File: []byte(strings.Replace(providerYAML, "version: 1.14.0", "version: 1.13.0", 1))}
	before := e.writes()
	if err := e.r.Tick(t.Context()); err != nil || e.writes() != before || !e.logged(string(refusal.DeclarationReplayed)) {
		t.Fatalf("a downgrade: tick %v, %d writes", err, e.writes()-before)
	}
	e = installed()
	e.reg.files = map[string][]byte{producer.File: []byte(providerYAML), producer.RemovalFile: producer.RemovalYAML("delete")}
	if err := e.r.Tick(t.Context()); err != nil || e.get("Provider", "provider-aws") == nil || !e.logged(string(refusal.DeclarationReplayed)) {
		t.Fatalf("a removal at the installed version: %v", err)
	}
	// The installed version that cannot be read is an error, read again.
	e = installed()
	e.dyn.PrependReactor("list", "*", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, errors.New("boom") })
	if err := e.r.Tick(t.Context()); err == nil {
		t.Fatal("an unread installation read as none")
	}
}
