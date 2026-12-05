/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package crossplaneadapter

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	k8stesting "k8s.io/client-go/testing"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/evidence"
	"github.com/trianalab/pacto/v4/pkg/producer"
)

const (
	ifaceRef    = "oci://ghcr.io/trianalab/pacto/catalog/interfaces/postgresql@sha256:1111111111111111111111111111111111111111111111111111111111111111"
	adapterRepo = "ghcr.io/acme/adapters/postgresql/aws-rds"
	adapterDig  = "sha256:2222222222222222222222222222222222222222222222222222222222222222"
)

// pgTarget is the testdata v2 XRD's kind, which the adapters below target.
var pgTarget = &producer.AdapterTarget{APIVersion: "database.acme.io/v1beta1", Kind: "PostgreSQLInstance"}

// adapterChange is invoices' database change rendering through an adapter
// for the Composition (or class) class.
func adapterChange(class string) delivery.ProvisionChange {
	c := change(delivery.ProvisionCreate)
	c.Offering, c.Class, c.Adapter, c.AdapterDigest = "postgresql", class, adapterRepo, adapterDig
	return c
}

func renderThrough(t *testing.T, c delivery.ProvisionChange, values map[string]any, ad *producer.Binding, xs []unstructured.Unstructured) *unstructured.Unstructured {
	t.Helper()
	obj, err := Render(c, values, nil, ad, svc, "staging", 1, "r", xs)
	if err != nil {
		t.Fatal(err)
	}
	return obj
}

func field(t *testing.T, u *unstructured.Unstructured, path ...string) any {
	t.Helper()
	v, _, _ := unstructured.NestedFieldNoCopy(u.Object, path...)
	return v
}

// TestRenderThroughAdapterIdentity: an adapter with no fields map lands
// every core value at its own path under spec and its extensions at
// spec.extensions.<key>, writes the target's kind whatever the offering's
// slug, and picks the Composition its classes map names.
func TestRenderThroughAdapterIdentity(t *testing.T) {
	ad := &producer.Binding{Target: pgTarget, Classes: map[string]string{"small": "postgresql-aws-rds-small"}}
	values := map[string]any{"class": "small", "storageGB": float64(20),
		"extensions": map[string]any{"awsRds": map[string]any{"instanceClass": "db.r7g.large"}}}
	obj := renderThrough(t, adapterChange("postgresql-aws-rds-small"), values, ad, xrds(t))
	if obj.GetKind() != "PostgreSQLInstance" || obj.GetAPIVersion() != "database.acme.io/v1beta1" {
		t.Fatalf("gvk %s %s", obj.GetAPIVersion(), obj.GetKind())
	}
	if str(t, obj, xrCompositionRef...) != "postgresql-aws-rds-small" || field(t, obj, "spec", "storageGB") != float64(20) ||
		field(t, obj, "spec", "extensions", "awsRds", "instanceClass") != "db.r7g.large" || field(t, obj, "spec", "class") != nil {
		t.Fatalf("spec %v", obj.Object["spec"])
	}
	// The plan's class (not yet resolved to a Composition) resolves through classes too.
	if obj := renderThrough(t, adapterChange("small"), values, ad, xrds(t)); str(t, obj, xrCompositionRef...) != "postgresql-aws-rds-small" {
		t.Fatalf("class small picks %s", str(t, obj, xrCompositionRef...))
	}
	if _, err := Render(adapterChange("large"), values, nil, ad, svc, "staging", 1, "r", xrds(t)); !errors.Is(err, ErrClassNotOffered) {
		t.Fatalf("a class the adapter does not serve: %v", err)
	}
	other := &producer.Binding{Target: &producer.AdapterTarget{APIVersion: "database.acme.io/v1beta1", Kind: "MySQL"}, Classes: ad.Classes}
	if _, err := Render(adapterChange("small"), values, nil, other, svc, "staging", 1, "r", xrds(t)); !errors.Is(err, ErrNoXRD) {
		t.Fatalf("a target no XRD defines: %v", err)
	}
}

// TestRenderThroughAdapterRenamesAndFormats: fields entries land a core
// value, a nested core value and an extension field where they say, and a
// format writes the value through its template.
func TestRenderThroughAdapterRenamesAndFormats(t *testing.T) {
	ad := &producer.Binding{Target: pgTarget, Classes: map[string]string{"small": "xpostgres-dev"}, Fields: map[string]producer.AdapterField{
		"storageGB":                       {To: "spec.parameters.size", Format: "{}Gi"},
		"version":                         {To: "spec.parameters.pgVersion"},
		"restore.pointInTime":             {To: "spec.parameters.recoverTo"},
		"extensions.awsRds.instanceClass": {To: "spec.parameters.instanceType"},
	}}
	values := map[string]any{"class": "small", "storageGB": float64(50), "version": "17",
		"restore":    map[string]any{"pointInTime": "2026-12-01T00:00:00Z", "snapshot": "s1"},
		"extensions": map[string]any{"awsRds": map[string]any{"instanceClass": "db.r7g.large", "multiAz": true}}}
	obj := renderThrough(t, adapterChange("xpostgres-dev"), values, ad, xrds(t))
	want := map[string]any{
		"parameters": map[string]any{"size": "50Gi", "pgVersion": "17", "recoverTo": "2026-12-01T00:00:00Z", "instanceType": "db.r7g.large"},
		"restore":    map[string]any{"snapshot": "s1"},
		"extensions": map[string]any{"awsRds": map[string]any{"multiAz": true}},
		"crossplane": map[string]any{"compositionRef": map[string]any{"name": "xpostgres-dev"}},
	}
	if !jsonEqual(obj.Object["spec"], want) {
		t.Fatalf("spec %v", obj.Object["spec"])
	}
	bad := &producer.Binding{Target: pgTarget, Classes: ad.Classes, Fields: map[string]producer.AdapterField{"version": {To: "spec.storageGB.v"}}}
	if _, err := Render(adapterChange("small"), map[string]any{"storageGB": float64(1), "version": "17"}, nil, bad, svc, "staging", 1, "r", xrds(t)); err == nil {
		t.Fatal("a field mapped under a value that is no object rendered")
	}
}

// TestTwoAdaptersOnOneXRDPickTheirOwnCompositions: two adapters of one
// target each write their own Composition for the same class.
func TestTwoAdaptersOnOneXRDPickTheirOwnCompositions(t *testing.T) {
	cnpg := &producer.Binding{Target: pgTarget, Classes: map[string]string{"small": "postgresql-cloudnativepg-small"}}
	rds := &producer.Binding{Target: pgTarget, Classes: map[string]string{"small": "postgresql-aws-rds-small"}}
	a := renderThrough(t, adapterChange("small"), map[string]any{"class": "small"}, cnpg, xrds(t))
	b := renderThrough(t, adapterChange("small"), map[string]any{"class": "small"}, rds, xrds(t))
	if str(t, a, xrCompositionRef...) != "postgresql-cloudnativepg-small" || str(t, b, xrCompositionRef...) != "postgresql-aws-rds-small" || a.GetKind() != b.GetKind() {
		t.Fatalf("compositions %s %s", str(t, a, xrCompositionRef...), str(t, b, xrCompositionRef...))
	}
}

// TestClassLessQueueRendersThroughDefault: an interface with no class
// sends an absent class to the adapter's default Composition.
func TestClassLessQueueRendersThroughDefault(t *testing.T) {
	queue := unstructured.Unstructured{Object: map[string]any{"apiVersion": "apiextensions.crossplane.io/v2", "kind": "CompositeResourceDefinition",
		"metadata": map[string]any{"name": "queues.catalog.pacto.trianalab.io"},
		"spec": map[string]any{"scope": "Namespaced", "group": "catalog.pacto.trianalab.io", "names": map[string]any{"kind": "Queue", "plural": "queues"},
			"versions": []any{map[string]any{"name": "v1", "served": true, "referenceable": true}}}}}
	nats := &producer.Binding{Target: &producer.AdapterTarget{APIVersion: "catalog.pacto.trianalab.io/v1", Kind: "Queue"},
		Classes: map[string]string{producer.DefaultClass: "queue-nats-jetstream"}}
	c := adapterChange("")
	c.Offering = "queue"
	obj := renderThrough(t, c, map[string]any{"retentionHours": float64(168)}, nats, append(xrds(t), queue))
	if obj.GetKind() != "Queue" || str(t, obj, xrCompositionRef...) != "queue-nats-jetstream" || field(t, obj, "spec", "retentionHours") != float64(168) {
		t.Fatalf("queue %v", obj.Object)
	}
	gvr, kind, err := Resource("queue", nats.Target, append(xrds(t), queue))
	if err != nil || gvr.Resource != "queues" || gvr.Version != "v1" || kind != "Queue" {
		t.Fatalf("resource %v %s %v", gvr, kind, err)
	}
}

// TestMismatchesThroughAdapter: a renamed and formatted value compares
// where it lands; a writeOnly extension never appears, wherever it lands.
func TestMismatchesThroughAdapter(t *testing.T) {
	ad := &producer.Binding{Target: pgTarget, Fields: map[string]producer.AdapterField{
		"storageGB":                  {To: "spec.parameters.size", Format: "{}Gi"},
		"extensions.awsRds.password": {To: "spec.parameters.masterPassword"},
	}}
	declared := map[string]any{"class": "small", "storageGB": float64(50), "version": "17",
		"extensions": map[string]any{"awsRds": map[string]any{"password": "s3cret", "token": "t", "instanceClass": "db.r7g.large"}}}
	obs := observed(map[string]any{"parameters": map[string]any{"size": "50Gi"}, "version": "16",
		"extensions": map[string]any{"awsRds": map[string]any{"instanceClass": "db.r7g.large"}}})
	sensitive := map[string]bool{"extensions.awsRds.password": true, "extensions.awsRds.token": true}
	if got := Mismatches(declared, ad, obs, sensitive); !slices.Equal(got, []string{"version"}) {
		t.Fatalf("mismatches %v", got)
	}
}

// adapterYAML is an aws-rds adapter's producers file over the testdata XRD:
// it renames storageGB with a format, composes RDS instances and Secrets,
// and projects the platform's username as the canonical user.
const adapterYAML = `producer: oci://ghcr.io/acme/crossplane/postgresql-aws-rds@sha256:3333333333333333333333333333333333333333333333333333333333333333
target: {apiVersion: database.acme.io/v1beta1, kind: PostgreSQLInstance}
classes: {small: postgresql-aws-rds-small}
fields:
  storageGB: {to: spec.parameters.size, format: "{}Gi"}
creates: [{group: rds.aws.upbound.io, kind: Instance}]
outputs:
  keys: [host, user]
  keyMap: {user: username}
`

// extensionsJSON is the adapter's extensions: a writeOnly password.
const extensionsJSON = `{"type":"object","additionalProperties":false,"properties":{
  "instanceClass":{"type":"string"},"password":{"type":"string","writeOnly":true}}}`

func adapterBundle(implements string) *contract.Bundle {
	return &contract.Bundle{
		Contract: &contract.Contract{Service: contract.Service{Name: "postgresql-aws-rds", Version: "1.0.0",
			Implements: &contract.Implements{Ref: implements, Adapter: "awsRds"}},
			Configurations: []contract.Configuration{{Name: contract.ExtensionsConfiguration, Schema: "configuration/extensions.schema.json"}}},
		FS: fstest.MapFS{"configuration/extensions.schema.json": {Data: []byte(extensionsJSON)}, producer.OfferingFile: {Data: []byte(adapterYAML)}},
	}
}

// implementingBundle is the postgresql offering implementing the interface,
// binding the adapter.
func implementingBundle() *contract.Bundle {
	b := offeringBundle(offeringSchemaJSON)
	b.Contract.Service.Implements = &contract.Implements{Ref: ifaceRef}
	b.FS.(fstest.MapFS)[producer.OfferingFile] = &fstest.MapFile{Data: []byte("adapter: oci://" + adapterRepo + "@" + adapterDig + "\n")}
	return b
}

// throughAdapter points e's registry at the implementing offering and at
// adapter for the adapter ref, and returns invoices' create intent
// rendering through it.
func (e *adapterEnv) throughAdapter(adapter func() (*contract.Bundle, error)) delivery.ProvisionIntent {
	e.runner.Pull = func(_ context.Context, ref string) (*contract.Bundle, error) {
		switch ref {
		case offeringRepo + "@" + offeringDig:
			return implementingBundle(), nil
		case adapterRepo + "@" + adapterDig:
			return adapter()
		}
		return nil, errors.New("no such bundle " + ref)
	}
	p := intent(1, delivery.ProvisionCreate, map[string]any{"class": "small", "storageGB": 20,
		"extensions": map[string]any{"awsRds": map[string]any{"instanceClass": "db.r7g.large", "password": "s3cret"}}})
	c := &p.Changes[0]
	c.Class, c.Adapter, c.AdapterDigest, c.Creates = "postgresql-aws-rds-small", adapterRepo, adapterDig, []string{"rds.aws.upbound.io/Instance"}
	c.ConnectionSecret = c.Name
	p.PlanDigest = delivery.ProvisionPlanDigest([]delivery.ProvisionChange{c.ProvisionChange})
	return p
}

// TestRunnerRendersThroughThePulledAdapter: the runner pulls the adapter
// bundle by the digest the intent pins and renders through it; once Ready
// the report lists a drifted extension but never the writeOnly one, names
// a composed kind outside the adapter's creates, and names the Pacto-owned
// projection Secret, which holds the canonical keys and is owned by the XR.
func TestRunnerRendersThroughThePulledAdapter(t *testing.T) {
	name := change("").Name
	platform := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "v1", "kind": "Secret",
		"metadata": map[string]any{"name": "pg-platform-conn", "namespace": "team-billing"},
		"data":     map[string]any{"host": "aG9zdA==", "username": "dXNlcg==", "port": "NTQzMg=="}}}
	e := newAdapterEnv(t, platform)
	p := e.throughAdapter(func() (*contract.Bundle, error) { return adapterBundle(ifaceRef), nil })
	// The platform's Composition composes an instance and a ConfigMap, names
	// its Secret in status, keeps no password in spec and runs another class.
	e.dyn.PrependReactor("get", "postgresqlinstances", func(a k8stesting.Action) (bool, runtime.Object, error) {
		u, err := e.dyn.Tracker().Get(xrGVR, "team-billing", a.(k8stesting.GetAction).GetName())
		if err != nil {
			return true, nil, err
		}
		o := u.(*unstructured.Unstructured).DeepCopy()
		o.SetUID("xr-uid")
		_ = unstructured.SetNestedSlice(o.Object, []any{map[string]any{"apiVersion": "rds.aws.upbound.io/v1beta1", "kind": "Instance", "name": "db"},
			map[string]any{"apiVersion": "v1", "kind": "ConfigMap", "name": "c"}}, "spec", "crossplane", "resourceRefs")
		_ = unstructured.SetNestedField(o.Object, "pg-platform-conn", "status", "secretName")
		unstructured.RemoveNestedField(o.Object, "spec", "extensions", "awsRds", "password")
		_ = unstructured.SetNestedField(o.Object, "db.t4g.micro", "spec", "extensions", "awsRds", "instanceClass")
		return true, o, nil
	})
	e.push(e.key, p)
	e.tick()
	u := e.object()
	if u == nil || str(t, u, xrCompositionRef...) != "postgresql-aws-rds-small" || str(t, u, "spec", "parameters", "size") != "20Gi" {
		t.Fatalf("object %v", u)
	}
	got := provisioned(t, e.reports()[0])
	if !slices.Equal(got.Mismatches, []string{"extensions.awsRds.instanceClass", "resources.ConfigMap"}) || !e.logged("ProducerResourceNotAllowed") {
		t.Fatalf("report %+v", got)
	}
	if got.ConnectionSecret != name+projectionSuffix {
		t.Fatalf("connection Secret %q", got.ConnectionSecret)
	}
	sec, err := e.dyn.Resource(secretsGVR).Namespace("team-billing").Get(t.Context(), name+projectionSuffix, metav1.GetOptions{})
	must(t, err)
	data, _, _ := unstructured.NestedStringMap(sec.Object, "data")
	owners := sec.GetOwnerReferences()
	if len(data) != 2 || data["user"] != "dXNlcg==" || data["host"] != "aG9zdA==" ||
		len(owners) != 1 || owners[0].Kind != "PostgreSQLInstance" || owners[0].Name != name || owners[0].UID != "xr-uid" || !*owners[0].Controller {
		t.Fatalf("projection %v owners %v", data, owners)
	}
}

// TestProjectionRefusals: a missing platform Secret or key, or a Secret of
// the projection's name the XR does not own, is why nothing is written; an
// adapter with no keyMap projects nothing.
func TestProjectionRefusals(t *testing.T) {
	ad := &adapterSchema{binding: producer.Binding{Outputs: producer.Outputs{Keys: []string{"user"}, KeyMap: map[string]string{"user": "username"}}}}
	xr := &unstructured.Unstructured{Object: map[string]any{}}
	xr.SetName("db")
	xr.SetNamespace("team-billing")
	xr.SetUID("xr-uid")
	secret := func(name string, data map[string]any) *unstructured.Unstructured {
		return &unstructured.Unstructured{Object: map[string]any{"apiVersion": "v1", "kind": "Secret",
			"metadata": map[string]any{"name": name, "namespace": "team-billing"}, "data": data}}
	}
	for want, objs := range map[string][]runtime.Object{
		"does not exist":  nil,
		"holds no key":    {secret("db", map[string]any{"user": "eA=="})},
		"is not owned by": {secret("db", map[string]any{"username": "eA=="}), secret("db-conn", nil)},
	} {
		e := newAdapterEnv(t, objs...)
		if name, why, err := e.runner.project(t.Context(), xr, ad); name != "" || err != nil || !strings.Contains(why, want) {
			t.Errorf("%s: %q %q %v", want, name, why, err)
		}
	}
	e := newAdapterEnv(t, secret("db", map[string]any{"username": "eA=="}))
	if name, why, err := e.runner.project(t.Context(), xr, &adapterSchema{}); name != "" || why != "" || err != nil {
		t.Fatal("an adapter with no keyMap projected")
	}
	// A second Ready refreshes the projection it owns.
	for range 2 {
		if name, why, err := e.runner.project(t.Context(), xr, ad); name != "db-conn" || why != "" || err != nil {
			t.Fatalf("%q %q %v", name, why, err)
		}
	}
}

// TestRunnerRefusesUntrustedAdapterBundle: an adapter bundle that does not
// read at the pinned digest is retried and never written through; one that
// is no adapter, names no target or implements another interface than the
// offering is why the change is reported Insufficient.
func TestRunnerRefusesUntrustedAdapterBundle(t *testing.T) {
	e := newAdapterEnv(t)
	e.push(e.key, e.throughAdapter(func() (*contract.Bundle, error) { return nil, errors.New("digest mismatch") }))
	if err := e.runner.Tick(t.Context()); err == nil || !strings.Contains(err.Error(), "digest mismatch") || e.object() != nil || e.lastSeq() != "" {
		t.Fatalf("tick %v object %v", err, e.object())
	}
	noTarget := func() (*contract.Bundle, error) {
		b := adapterBundle(ifaceRef)
		b.FS.(fstest.MapFS)[producer.OfferingFile] = &fstest.MapFile{Data: []byte("classes: {small: x}\n")}
		return b, nil
	}
	for want, adapter := range map[string]func() (*contract.Bundle, error){
		"no service.implements.adapter": func() (*contract.Bundle, error) { return offeringBundle(offeringSchemaJSON), nil },
		"names no target":               noTarget,
		"AdapterInterfaceMismatch: the adapter implements": func() (*contract.Bundle, error) {
			return adapterBundle("oci://ghcr.io/trianalab/pacto/catalog/interfaces/mysql@sha256:9999999999999999999999999999999999999999999999999999999999999999"), nil
		},
	} {
		e := newAdapterEnv(t)
		e.push(e.key, e.throughAdapter(adapter))
		e.tick()
		if r := e.reports(); len(r) != 1 || r[0].Outcome != evidence.Insufficient || e.object() != nil || !e.logged(want) {
			t.Errorf("%s: reports %+v object %v", want, r, e.object())
		}
	}
}

// TestAdapterImplementsOf: an adapter renders only for an offering that
// implements its interface, by digest, else by slug.
func TestAdapterImplementsOf(t *testing.T) {
	a := adapterSchema{implements: ifaceRef}
	for iface, ok := range map[string]bool{
		ifaceRef: true,
		"oci://registry.acme.io/catalog/interfaces/postgresql@sha256:1111111111111111111111111111111111111111111111111111111111111111":        true,
		"oci://ghcr.io/trianalab/pacto/catalog/interfaces/postgresql":                                                                         true,
		"oci://ghcr.io/trianalab/pacto/catalog/interfaces/mysql":                                                                              false,
		"oci://ghcr.io/trianalab/pacto/catalog/interfaces/postgresql@sha256:9999999999999999999999999999999999999999999999999999999999999999": false,
		"": false,
	} {
		if got := a.implementsOf(iface) == ""; got != ok {
			t.Errorf("%q: %v", iface, got)
		}
	}
}

// TestRenderThroughAdapterRefusals: a target that is no API version, one
// whose XRD serves no namespaced kind, and a nested value mapped under a
// value that is no object are refused.
func TestRenderThroughAdapterRefusals(t *testing.T) {
	values := map[string]any{"class": "small"}
	for name, ad := range map[string]*producer.Binding{
		"no API version": {Target: &producer.AdapterTarget{APIVersion: "a/b/c", Kind: "PostgreSQLInstance"}, Classes: map[string]string{"small": "x"}},
		"cluster scope":  {Target: &producer.AdapterTarget{APIVersion: "database.acme.io/v1beta1", Kind: "PostgreSQLInstance"}, Classes: map[string]string{"small": "x"}},
	} {
		x := xrd(t, "xrd-v2.yaml")
		if name == "cluster scope" {
			_ = unstructured.SetNestedField(x.Object, "Cluster", "spec", "scope")
		}
		if _, err := Render(adapterChange("small"), values, nil, ad, svc, "staging", 1, "r", []unstructured.Unstructured{x}); err == nil {
			t.Errorf("%s: rendered", name)
		}
	}
	nested := &producer.Binding{Target: pgTarget, Classes: map[string]string{"small": "x"}, Fields: map[string]producer.AdapterField{
		"restore.pointInTime": {To: "spec.anchor.at"}}}
	v := map[string]any{"anchor": "17", "restore": map[string]any{"pointInTime": "t"}}
	if _, err := Render(adapterChange("small"), v, nil, nested, svc, "staging", 1, "r", xrds(t)); err == nil {
		t.Fatal("a nested value mapped under a value that is no object rendered")
	}
}

// TestProjectionReadErrors: a Secret read the API fails is an error to
// retry, never a why.
func TestProjectionReadErrors(t *testing.T) {
	ad := &adapterSchema{binding: producer.Binding{Outputs: producer.Outputs{KeyMap: map[string]string{"user": "username"}}}}
	xr := &unstructured.Unstructured{Object: map[string]any{}}
	xr.SetName("db")
	xr.SetNamespace("team-billing")
	platform := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "v1", "kind": "Secret",
		"metadata": map[string]any{"name": "db", "namespace": "team-billing"}, "data": map[string]any{"username": "eA=="}}}
	for _, failing := range []string{"db", "db-conn"} {
		e := newAdapterEnv(t, platform)
		e.dyn.PrependReactor("get", "secrets", func(a k8stesting.Action) (bool, runtime.Object, error) {
			if a.(k8stesting.GetAction).GetName() == failing {
				return true, nil, errors.New("apiserver down")
			}
			return false, nil, nil
		})
		if _, why, err := e.runner.project(t.Context(), xr, ad); err == nil || why != "" {
			t.Errorf("%s: %q %v", failing, why, err)
		}
	}
}

// TestRunnerAdapterChangesItCannotApply: an intent that pins no adapter
// digest, and a Ready XR whose platform Secret is missing, are reported
// Insufficient with why; an adapter's identity output binds the workload's
// ServiceAccount at its own field.
func TestRunnerAdapterChangesItCannotApply(t *testing.T) {
	e := newAdapterEnv(t)
	p := e.throughAdapter(func() (*contract.Bundle, error) { return adapterBundle(ifaceRef), nil })
	p.Changes[0].AdapterDigest = ""
	p.PlanDigest = delivery.ProvisionPlanDigest([]delivery.ProvisionChange{p.Changes[0].ProvisionChange})
	e.push(e.key, p)
	e.tick()
	if r := e.reports(); len(r) != 1 || r[0].Outcome != evidence.Insufficient || !e.logged("pins no digest of the adapter") {
		t.Fatalf("reports %+v", r)
	}

	e = newAdapterEnv(t)
	e.composing(map[string]any{"apiVersion": "rds.aws.upbound.io/v1beta1", "kind": "Instance", "name": "db"})
	e.push(e.key, e.throughAdapter(func() (*contract.Bundle, error) { return adapterBundle(ifaceRef), nil }))
	e.tick()
	if r := e.reports(); len(r) != 1 || r[0].Outcome != evidence.Insufficient || !e.logged("does not exist") || e.object() == nil {
		t.Fatalf("reports %+v", r)
	}

	e = newAdapterEnv(t)
	p = e.throughAdapter(func() (*contract.Bundle, error) {
		b := adapterBundle(ifaceRef)
		b.FS.(fstest.MapFS)[producer.OfferingFile] = &fstest.MapFile{Data: []byte(strings.Replace(adapterYAML,
			"outputs:\n", "outputs:\n  identity: {serviceAccountField: workload.serviceAccount}\n", 1))}
		return b, nil
	})
	p.Changes[0].ServiceAccount = "invoices"
	e.push(e.key, p)
	e.tick()
	if got := str(t, e.object(), "spec", "workload", "serviceAccount"); got != "invoices" {
		t.Fatalf("bound %q", got)
	}
}
