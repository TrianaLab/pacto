/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package crossplaneadapter

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"
	"sigs.k8s.io/yaml"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// composing makes every read of the XR name refs as its composed resources.
func (e *adapterEnv) composing(refs ...any) {
	e.dyn.PrependReactor("get", "postgresqlinstances", func(a k8stesting.Action) (bool, runtime.Object, error) {
		u, err := e.dyn.Tracker().Get(xrGVR, "team-billing", a.(k8stesting.GetAction).GetName())
		if err != nil {
			return true, nil, err
		}
		o := u.(*unstructured.Unstructured).DeepCopy()
		if refs != nil {
			_ = unstructured.SetNestedSlice(o.Object, refs, "spec", "crossplane", "resourceRefs")
		}
		return true, o, nil
	})
}

// allowing is invoices' create intent whose offering allows creates.
func allowing(creates ...string) delivery.ProvisionIntent {
	p := intent(1, delivery.ProvisionCreate, values(20))
	p.Changes[0].Creates = creates
	return p
}

// TestAdapterReportsComposedKindOutsideAllowlist: once Ready, a composed
// resource of a kind the offering's allowlist does not list, or one that
// grants access, is a resources. mismatch of the report; one inside it is
// none.
func TestAdapterReportsComposedKindOutsideAllowlist(t *testing.T) {
	e := newAdapterEnv(t)
	e.composing(map[string]any{"apiVersion": "rds.aws.upbound.io/v1beta1", "kind": "Instance", "name": "db"},
		map[string]any{"apiVersion": "rbac.authorization.k8s.io/v1", "kind": "Role", "name": "r"},
		map[string]any{"apiVersion": "v1", "kind": "ConfigMap", "name": "c"})
	e.push(e.key, allowing("rds.aws.upbound.io/Instance", "rbac.authorization.k8s.io/Role"))
	e.tick()
	p := provisioned(t, e.reports()[0])
	if !slices.Equal(p.Mismatches, []string{"resources.ConfigMap", "resources.rbac.authorization.k8s.io.Role"}) || !e.logged("ProducerResourceNotAllowed") {
		t.Fatalf("report %+v", p)
	}
	if extra, known := ComposedOutsideAllowlist(&unstructured.Unstructured{Object: map[string]any{}}, nil, ""); extra != nil || !known {
		t.Fatal("no allowlist compares nothing")
	}
	legacy := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{"resourceRefs": []any{
		map[string]any{"apiVersion": "s3.aws.upbound.io/v1beta1", "kind": "Bucket"}}}}}
	if extra, known := ComposedOutsideAllowlist(legacy, []string{"s3.aws.upbound.io/Bucket"}, ""); extra != nil || !known {
		t.Fatalf("a v1 XR inside its allowlist: %v %v", extra, known)
	}
}

// TestAdapterAllowsOnlyTheConnectionSecret: the oidc-auth shape, an adapter
// whose creates lists Secret beside SecurityPolicy and whose outputs.keys
// land in the connection Secret it composes, reads Ready with no mismatch;
// any other composed Secret is resources.Secret whatever creates lists, the
// rule of producer.Allowed.
func TestAdapterAllowsOnlyTheConnectionSecret(t *testing.T) {
	e := newAdapterEnv(t)
	e.composing(map[string]any{"apiVersion": "v1", "kind": "Secret", "name": "login-oidc-client"},
		map[string]any{"apiVersion": "gateway.envoyproxy.io/v1alpha1", "kind": "SecurityPolicy", "name": "login"})
	p := allowing("Secret", "gateway.envoyproxy.io/SecurityPolicy")
	p.Changes[0].ConnectionSecret = "login-oidc-client"
	e.push(e.key, p)
	e.tick()
	if got := provisioned(t, e.reports()[0]); got.Mismatches != nil {
		t.Fatalf("the connection Secret is a mismatch: %+v", got)
	}
	stray := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{"crossplane": map[string]any{"resourceRefs": []any{
		map[string]any{"apiVersion": "v1", "kind": "Secret", "name": "login-oidc-client"},
		map[string]any{"apiVersion": "v1", "kind": "Secret", "name": "other"}}}}}}
	for _, conn := range []string{"login-oidc-client", ""} {
		extra, known := ComposedOutsideAllowlist(stray, []string{"Secret"}, conn)
		if !known || !slices.Equal(extra, []string{"resources.Secret"}) {
			t.Fatalf("connection %q: a Secret other than the connection Secret: %v %v", conn, extra, known)
		}
	}
}

// TestAdapterAllowlistUnknownRefsIsUnknown: an XR whose composed resources
// cannot be read reports Insufficient, never Ready inside the allowlist.
func TestAdapterAllowlistUnknownRefsIsUnknown(t *testing.T) {
	e := newAdapterEnv(t)
	e.push(e.key, allowing("rds.aws.upbound.io/Instance"))
	e.tick()
	if r := e.reports(); len(r) != 1 || r[0].Outcome != evidence.Insufficient || !e.logged("cannot be read") {
		t.Fatalf("reports %+v", r)
	}
}

// TestIdentityOutputBindsServiceAccount: an offering whose producers file
// gives an identity output gets the workload's ServiceAccount at the bound
// field, and nothing else changes; an intent naming none writes nothing.
func TestIdentityOutputBindsServiceAccount(t *testing.T) {
	e := newAdapterEnv(t)
	e.runner.Pull = func(context.Context, string) (*contract.Bundle, error) {
		b := offeringBundle(offeringSchemaJSON)
		b.FS.(fstest.MapFS)["producers.yaml"] = &fstest.MapFile{Data: []byte("outputs: {identity: {serviceAccountField: workload.serviceAccount}}\n")}
		return b, nil
	}
	p := intent(1, delivery.ProvisionCreate, values(20))
	p.Changes[0].ServiceAccount = "invoices"
	e.push(e.key, p)
	e.tick()
	if got := str(t, e.object(), "spec", "workload", "serviceAccount"); got != "invoices" {
		t.Fatalf("bound %q", got)
	}
	if _, why := BindIdentity(map[string]any{}, "a.b", ""); !strings.Contains(why, "names none") {
		t.Fatal(why)
	}
	if _, why := BindIdentity(map[string]any{"a": "x"}, "a.b", "sa"); !strings.Contains(why, "no object") {
		t.Fatal(why)
	}
	if v, why := BindIdentity(map[string]any{"a": 1}, "", "sa"); why != "" || v["a"] != 1 {
		t.Fatal("no identity output binds nothing")
	}
	e2 := newAdapterEnv(t)
	e2.runner.Pull = e.runner.Pull
	e2.push(e2.key, intent(1, delivery.ProvisionCreate, values(20)))
	e2.tick()
	if e2.object() != nil || !e2.logged("names none") {
		t.Fatal("an identity output with no ServiceAccount wrote the object")
	}
	e3 := newAdapterEnv(t)
	e3.runner.Pull = func(context.Context, string) (*contract.Bundle, error) {
		b := offeringBundle(offeringSchemaJSON)
		b.FS.(fstest.MapFS)["producers.yaml"] = &fstest.MapFile{Data: []byte("rendersOn: elsewhere\n")}
		return b, nil
	}
	e3.push(e3.key, intent(1, delivery.ProvisionCreate, values(20)))
	e3.tick()
	if e3.object() != nil {
		t.Fatal("an unreadable producers file wrote the object")
	}
}

// TestConformanceAfterApplyComposed drives the after_apply cells of the
// core's conformance table that name ProducerResourceNotAllowed: once
// Ready, an XR composing a kind outside its offering's allowlist that
// grants access is reported at a resources. path.
func TestConformanceAfterApplyComposed(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "pkg", "block", "testdata", "conformance.yaml"))
	must(t, err)
	var doc struct {
		Rows []struct {
			Name       string `json:"name"`
			AfterApply string `json:"after_apply"`
		} `json:"rows"`
	}
	must(t, yaml.Unmarshal(raw, &doc))
	ran := 0
	for _, row := range doc.Rows {
		if row.AfterApply != string(refusal.ProducerResourceNotAllowed) {
			continue
		}
		xr := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{"crossplane": map[string]any{"resourceRefs": []any{
			map[string]any{"apiVersion": "kubernetes.m.crossplane.io/v1alpha1", "kind": "Object"},
			map[string]any{"apiVersion": "rbac.authorization.k8s.io/v1", "kind": "ClusterRole"}}}}}}
		extra, known := ComposedOutsideAllowlist(xr, []string{"kubernetes.m.crossplane.io/Object"}, "")
		if !known || !slices.Equal(extra, []string{"resources.rbac.authorization.k8s.io.ClusterRole"}) {
			t.Fatalf("%s: got %v %v", row.Name, extra, known)
		}
		ran++
	}
	if ran == 0 {
		t.Fatal("no conformance row names ProducerResourceNotAllowed after apply")
	}
}

// TestAllowlistSecretShapes: after apply a composed Secret is inside the
// allowlist only when it is the connection Secret the offering's outputs
// declare for the composite, the rule producer.Allowed and the conformance
// kit apply too: the seaweedfs connection and the vcluster kubeconfig
// pass; an undeclared Secret, the seaweedfs identities Secret and keys with
// no outputs.secret are resources.Secret.
func TestAllowlistSecretShapes(t *testing.T) {
	for _, c := range []struct {
		name            string
		outputs         producer.Outputs
		resource, check string
		allowed         bool
	}{
		{"connection", producer.Outputs{Keys: []string{"uri"}, Secret: "{name}-app"},
			"orders-db", "orders-db-app", true},
		{"undeclared", producer.Outputs{Keys: []string{"uri"}, Secret: "{name}-app"},
			"orders-db", "orders-db-admin", false},
		{"seaweedfs connection", producer.Outputs{Keys: []string{"BUCKET"}, Secret: "{name}-s3"},
			"backups", "backups-s3", true},
		{"seaweedfs identities", producer.Outputs{Keys: []string{"BUCKET"}, Secret: "{name}-s3"},
			"backups", "backups-s3-identities", false},
		{"vcluster kubeconfig", producer.Outputs{Keys: []string{"kubeconfig"}, Secret: "{name}-kubeconfig"},
			"preview", "preview-kubeconfig", true},
		{"keys, no secret", producer.Outputs{Keys: []string{"kubeconfig"}},
			"preview", "preview-kubeconfig", false},
	} {
		conn, _ := (&producer.Binding{Outputs: c.outputs}).WorkloadSecret(c.resource)
		refs := []any{map[string]any{"apiVersion": "v1", "kind": "Secret", "name": c.check},
			map[string]any{"apiVersion": "apps/v1", "kind": "Deployment", "name": c.resource}}
		spec := map[string]any{"crossplane": map[string]any{"resourceRefs": refs}}
		xr := &unstructured.Unstructured{Object: map[string]any{"spec": spec}}
		extra, known := ComposedOutsideAllowlist(xr, []string{"apps/Deployment"}, conn)
		if !known || (len(extra) == 0) != c.allowed || !c.allowed && !slices.Equal(extra, []string{"resources.Secret"}) {
			t.Errorf("%s: %v %v", c.name, extra, known)
		}
	}
}

// TestClaimAllowlistReadsItsComposite: a Claim names no composed resources
// itself, so the allowlist is judged on the cluster-scoped composite it is
// bound to (spec.resourceRef, resolved through the XRD), which may compose
// into another namespace (a Velero Schedule in velero); a v2 XR, an
// unbound Claim or a composite no XRD defines is read as it is, and a
// composite that is gone leaves the Claim, whose composed resources are
// unknown.
func TestClaimAllowlistReadsItsComposite(t *testing.T) {
	xrds := []unstructured.Unstructured{xrd(t, "xrd-v2.yaml"), xrd(t, "xrd-legacy.yaml")}
	claim := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{
		"resourceRef": map[string]any{"apiVersion": "storage.acme.io/v1", "kind": "XBucket", "name": "orders-x7k2p"}}}}
	claim.SetNamespace("team-billing")
	claim.SetName("orders")
	gvr, name, ok := ClaimComposite(claim, xrds)
	if !ok || gvr.String() != "storage.acme.io/v1, Resource=xbuckets" || name != "orders-x7k2p" {
		t.Fatalf("ClaimComposite = %v %q %v", gvr, name, ok)
	}
	stranger := claim.DeepCopy()
	_ = unstructured.SetNestedField(stranger.Object, "XQueue", "spec", "resourceRef", "kind")
	for what, o := range map[string]*unstructured.Unstructured{"a v2 XR": newXR(), "a composite no XRD defines": stranger,
		"an unbound Claim": {Object: map[string]any{"spec": map[string]any{}}}} {
		if _, _, ok := ClaimComposite(o, xrds); ok {
			t.Errorf("%s reads as a bound Claim", what)
		}
	}

	xr := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "storage.acme.io/v1", "kind": "XBucket",
		"metadata": map[string]any{"name": "orders-x7k2p"}, "spec": map[string]any{"resourceRefs": []any{
			map[string]any{"apiVersion": "velero.io/v1", "kind": "Schedule", "name": "team-billing-orders", "namespace": "velero"}}}}}
	dyn := dynfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{gvr: "XBucketList"}, xr)
	r := &Runner{Dynamic: dyn}
	got, err := r.composedBy(t.Context(), claim, xrds)
	if err != nil || got.GetName() != "orders-x7k2p" {
		t.Fatalf("composedBy = %v, %v", got, err)
	}
	if extra, known := ComposedOutsideAllowlist(got, []string{"velero.io/Schedule", "velero.io/Restore"}, ""); extra != nil || !known {
		t.Errorf("the composite's Schedule in velero: %v %v", extra, known)
	}
	if _, known := ComposedOutsideAllowlist(claim, []string{"velero.io/Schedule"}, ""); known {
		t.Error("a Claim's own refs read as known")
	}
	if got, err := r.composedBy(t.Context(), newXR(), xrds); err != nil || got.GetKind() != "PostgreSQLInstance" {
		t.Errorf("a v2 XR is not read as it is: %v %v", got, err)
	}

	gone := claim.DeepCopy()
	_ = unstructured.SetNestedField(gone.Object, "orders-gone", "spec", "resourceRef", "name")
	if got, err := r.composedBy(t.Context(), gone, xrds); err != nil || got != gone {
		t.Errorf("a composite that is gone: %v %v", got, err)
	}
	dyn.PrependReactor("get", "xbuckets", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("the API server is down")
	})
	if _, err := r.composedBy(t.Context(), claim, xrds); err == nil || !strings.Contains(err.Error(), "orders-x7k2p of team-billing/orders") {
		t.Errorf("a composite that cannot be read: %v", err)
	}
}

// TestAdapterRetriesAClaimWhoseCompositeCannotBeRead: a Ready Claim whose
// composite read fails reports nothing on that tick, which fails with the
// read, so the next one reads it again.
func TestAdapterRetriesAClaimWhoseCompositeCannotBeRead(t *testing.T) {
	legacy := xrd(t, "xrd-legacy.yaml")
	legacy.SetAPIVersion("apiextensions.crossplane.io/v2") // as the adapter lists it
	e := newAdapterEnv(t, &legacy)
	e.dyn.PrependReactor("get", "postgresqlinstances", func(a k8stesting.Action) (bool, runtime.Object, error) {
		u, err := e.dyn.Tracker().Get(xrGVR, "team-billing", a.(k8stesting.GetAction).GetName())
		if err != nil {
			return true, nil, err
		}
		o := u.(*unstructured.Unstructured).DeepCopy()
		_ = unstructured.SetNestedMap(o.Object, map[string]any{"apiVersion": "storage.acme.io/v1", "kind": "XBucket", "name": "invoices-x1"}, "spec", "resourceRef")
		return true, o, nil
	})
	e.dyn.PrependReactor("get", "xbuckets", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("the API server is down")
	})
	e.push(e.key, allowing("rds.aws.upbound.io/Instance"))
	if err := e.runner.Tick(t.Context()); err == nil || !strings.Contains(err.Error(), "read the composite invoices-x1") {
		t.Fatalf("tick: %v", err)
	}
	if r := e.reports(); len(r) != 0 {
		t.Fatalf("reports %+v", r)
	}
}
