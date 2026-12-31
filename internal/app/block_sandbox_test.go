package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// sandboxDigest pins the postgresql offering a sandbox starts from.
const sandboxDigest = "sha256:5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a"

// sandboxRegistry answers the postgresql offering at sandboxDigest and
// everything else as the delivery fixture does.
type sandboxRegistry struct{ *fakeDeliveryRegistry }

func (r sandboxRegistry) Pull(ctx context.Context, ref string) (*contract.Bundle, error) {
	if !strings.HasSuffix(ref, sandboxDigest) {
		return r.fakeDeliveryRegistry.Pull(ctx, ref)
	}
	schema := `{"type":"object","additionalProperties":false,"properties":{"class":{"type":"string","enum":["small"],"default":"small","x-pacto-tier":"contract"}}}`
	return &contract.Bundle{Contract: &contract.Contract{PactoVersion: "2.4",
		Service:        contract.Service{Name: "postgresql", Version: "1.0.0", Offering: "postgresql"},
		Configurations: []contract.Configuration{{Name: "default", Schema: "configuration/schema.json"}}},
		FS: fstest.MapFS{"configuration/schema.json": {Data: []byte(schema)}}}, nil
}

// sandboxFixture is the delivery fixture with a staging Stage of payments
// beside its production one, the offering in the registry, and generated
// Operation names.
func sandboxFixture(t *testing.T) (*Delivery, func() []unstructured.Unstructured, *dynamicfake.FakeDynamicClient) {
	t.Helper()
	staging := obj(DeliveryGroup+"/v1", "Stage", "prod", "payments-staging", map[string]any{
		"spec":   map[string]any{"service": map[string]any{"name": "payments"}, "environment": "staging", "applyRef": map[string]any{"name": "payments"}},
		"status": map[string]any{"level": "autonomous"},
	})
	d, c, reg := deliveryFixture(t, "bob", nil, nil, []runtime.Object{staging}...)
	d.Registry = func(...string) DeliveryRegistry { return sandboxRegistry{reg} }
	n := 0
	c.PrependReactor("create", "operations", func(a k8stesting.Action) (bool, runtime.Object, error) {
		u := a.(k8stesting.CreateAction).GetObject().(*unstructured.Unstructured)
		if u.GetName() == "" {
			n++
			u.SetName(u.GetGenerateName() + string(rune('a'+n)))
		}
		return false, nil, nil
	})
	return d, func() []unstructured.Unstructured {
		list, err := c.Resource(gvrOperations).Namespace("prod").List(context.Background(), metav1.ListOptions{})
		if err != nil {
			t.Fatal(err)
		}
		return list.Items
	}, c
}

func sandboxBlock() block.Block {
	return block.Block{Kind: block.KindOffering, Name: "postgresql", Ref: block.Ref{Repo: "reg.example/offerings/postgresql", Version: "1.0.0", Digest: sandboxDigest}}
}

// TestBlockSandboxProposesOperation: a sandbox is a provision Operation on
// the Stage the caller names, proposed with the caller's identity, carrying
// the offering, the values and the expiry; in production it is refused
// and nothing is proposed.
func TestBlockSandboxProposesOperation(t *testing.T) {
	d, ops, _ := sandboxFixture(t)
	expires := d.Now().Add(block.SandboxTTL)
	ctx := WithBlockCaller(context.Background(), BlockCaller{Sandbox: BlockSandbox{Delivery: d, Namespace: "prod", Stage: "payments-staging"}})
	name, err := blockSandbox{}.Start(ctx, sandboxBlock(), map[string]any{"class": "small"}, expires)
	if err != nil {
		t.Fatal(err)
	}
	items := ops()
	if len(items) != 1 || items[0].GetName() != name || !strings.HasPrefix(name, "payments-staging-provision-") {
		t.Fatalf("operation %q, items %d", name, len(items))
	}
	spec := items[0].Object["spec"].(map[string]any)
	sb, _ := spec["params"].(map[string]any)["sandbox"].(map[string]any)
	actor, _ := spec["actor"].(map[string]any)
	if spec["type"] != delivery.TypeProvision || sb["expires"] != expires.UTC().Format(time.RFC3339) || sb["offeringDigest"] != sandboxDigest ||
		sb["values"].(map[string]any)["class"] != "small" || actor["user"] != "bob" {
		t.Fatalf("spec = %+v", spec)
	}

	prod := WithBlockCaller(context.Background(), BlockCaller{Sandbox: BlockSandbox{Delivery: d, Namespace: "prod", Stage: "payments-prod"}})
	var r *refusal.Refusal
	if _, err := (blockSandbox{}).Start(prod, sandboxBlock(), map[string]any{"class": "small"}, expires); !errors.As(err, &r) || r.Code != refusal.SandboxInProduction {
		t.Fatalf("production: %v", err)
	}
	if len(ops()) != 1 {
		t.Fatal("a refused sandbox proposed an Operation")
	}
}

// TestSandboxRequestIsAProvisionOfNoRevision: a sandbox goes only on a
// provision, and names neither from nor to.
func TestSandboxRequestIsAProvisionOfNoRevision(t *testing.T) {
	d, _, _ := sandboxFixture(t)
	sb := &delivery.SandboxParams{Offering: "postgresql"}
	for _, c := range []struct {
		req  delivery.Request
		want string
	}{
		{delivery.Request{Namespace: "prod", Stage: "payments-staging", Type: delivery.TypePromote, Sandbox: sb}, "A sandbox is a"},
		{delivery.Request{Namespace: "prod", Stage: "payments-staging", Type: delivery.TypeProvision, Sandbox: sb, To: "sha256:x"}, "no consumer revision"},
	} {
		if _, _, err := d.Plan(context.Background(), c.req); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", c.want, err)
		}
	}
}

// TestBlockSandboxNeedsOfferingAndStage: only a published offering has a
// sandbox, and it lands only on a Stage the caller names.
func TestBlockSandboxNeedsOfferingAndStage(t *testing.T) {
	d, _, c := sandboxFixture(t)
	ctx := WithBlockCaller(context.Background(), BlockCaller{Sandbox: BlockSandbox{Delivery: d, Namespace: "prod", Stage: "payments-staging"}})
	svc := sandboxBlock()
	svc.Kind = block.KindService
	draft := sandboxBlock()
	draft.Ref.Digest = ""
	for name, b := range map[string]block.Block{"service": svc, "draft": draft} {
		var r *refusal.Refusal
		if _, err := (blockSandbox{}).Start(ctx, b, nil, d.Now()); !errors.As(err, &r) || r.Code != refusal.ArgumentInvalid {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := (blockSandbox{}).Start(context.Background(), sandboxBlock(), nil, d.Now()); err == nil || !strings.Contains(err.Error(), "--stage") {
		t.Errorf("no Stage: %v", err)
	}
	// An offering with classes and no default, a Stage that is not there and
	// a create the apiserver refuses each stop the start.
	classes := sandboxBlock()
	classes.Params = map[string]any{"properties": map[string]any{"class": map[string]any{"enum": []any{"small"}}}}
	if _, err := (blockSandbox{}).Start(ctx, classes, nil, d.Now()); !strings.Contains(fmt.Sprint(err), "--class") {
		t.Errorf("no class: %v", err)
	}
	missing := WithBlockCaller(context.Background(), BlockCaller{Sandbox: BlockSandbox{Delivery: d, Namespace: "prod", Stage: "nope"}})
	if _, err := (blockSandbox{}).Start(missing, sandboxBlock(), nil, d.Now().Add(block.SandboxTTL)); err == nil {
		t.Error("a missing Stage started a sandbox")
	}
	c.PrependReactor("create", "operations", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("apiserver down")
	})
	if _, err := (blockSandbox{}).Start(ctx, sandboxBlock(), nil, d.Now().Add(block.SandboxTTL)); err == nil || !strings.Contains(err.Error(), "apiserver down") {
		t.Errorf("refused create: %v", err)
	}
}

// TestBlockSandboxRejectedWithoutGate: a plan refused before any gate ran
// is Refused with its conflicts.
func TestBlockSandboxRejectedWithoutGate(t *testing.T) {
	if r := rejected(delivery.Plan{Conflicts: []string{"a", "b"}}); r.Code != refusal.Refused || r.Message != "A; b." {
		t.Fatalf("%+v", r)
	}
}

// TestBlockSandboxClass: the class asked for is set over the values; an
// offering with classes and no default needs one named.
func TestBlockSandboxClass(t *testing.T) {
	b := sandboxBlock()
	b.Params = map[string]any{"properties": map[string]any{"class": map[string]any{"enum": []any{"large", "small"}}}}
	var r *refusal.Refusal
	if _, err := sandboxClass(b, map[string]any{"version": "17"}, ""); !errors.As(err, &r) || r.Path != "--class" || !strings.Contains(r.Message, "large, small") {
		t.Fatalf("no class: %v", err)
	}
	given := map[string]any{"version": "17"}
	got, err := sandboxClass(b, given, "small")
	if err != nil || got["class"] != "small" || got["version"] != "17" || given["class"] != nil {
		t.Fatalf("%v %v %v", got, given, err)
	}
	if got, err := sandboxClass(b, nil, "small"); err != nil || got["class"] != "small" {
		t.Fatalf("no values: %v %v", got, err)
	}
	if got, err := sandboxClass(b, map[string]any{"class": "large"}, ""); err != nil || got["class"] != "large" {
		t.Fatalf("a default class: %v %v", got, err)
	}
}

// TestPlanSourcesNamespace: a restore's target namespace is read with the
// caller's own client: a missing one is empty, an unreadable one or kind is
// unknown with why, and a readable one lists its restore kinds.
func TestPlanSourcesNamespace(t *testing.T) {
	lists := map[schema.GroupVersionResource]string{gvrNamespaces: "NamespaceList"}
	for _, k := range delivery.RestoreKinds {
		lists[schema.GroupVersionResource{Group: k.Group, Version: k.Version, Resource: k.Resource}] = k.Kind + "List"
	}
	c := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), lists,
		obj("v1", "Namespace", "", "restored", nil), obj("apps/v1", "Deployment", "restored", "api", nil))
	src := planSources{d: &Delivery{Dynamic: c}}
	if v := src.Namespace(t.Context(), "gone"); v.Exists || v.Why != "" || v.Objects != nil {
		t.Errorf("missing: %+v", v)
	}
	if v := src.Namespace(t.Context(), "restored"); !v.Exists || v.Why != "" || !slices.Equal(v.Objects, []string{"Deployment/api"}) {
		t.Errorf("readable: %+v", v)
	}
	c.PrependReactor("list", "statefulsets", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, errors.New("forbidden") })
	if v := src.Namespace(t.Context(), "restored"); !v.Exists || v.Why != "listing statefulsets: forbidden" || v.Objects != nil {
		t.Errorf("unlisted kind: %+v", v)
	}
	c.PrependReactor("get", "namespaces", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, errors.New("forbidden") })
	if v := src.Namespace(t.Context(), "restored"); v.Exists || v.Why != "forbidden" {
		t.Errorf("unreadable: %+v", v)
	}
}

// TestRestoreParams: a restore carries what it brings back beside the
// revision it restores.
func TestRestoreParams(t *testing.T) {
	d, _, _ := sandboxFixture(t)
	r := &delivery.RestoreParams{}
	p, err := d.params(t.Context(), delivery.Request{To: dlB, Restore: r}, &delivery.StageObject{}, delivery.OperationType{Facet: delivery.FacetRestore})
	if err != nil || p.To != dlB || p.Restore != r {
		t.Fatalf("%+v %v", p, err)
	}
}

// TestDeleteDataParams: a delete-data carries the configuration it names
// and no revision, whatever the request's to.
func TestDeleteDataParams(t *testing.T) {
	d, _, _ := sandboxFixture(t)
	dd := &delivery.DeleteDataParams{Configuration: "database"}
	p, err := d.params(t.Context(), delivery.Request{To: dlB, DeleteData: dd}, &delivery.StageObject{},
		delivery.OperationType{ID: delivery.TypeDeleteData, Facet: delivery.FacetRestore})
	if err != nil || p.To != "" || p.DeleteData != dd {
		t.Fatalf("%+v %v", p, err)
	}
}
