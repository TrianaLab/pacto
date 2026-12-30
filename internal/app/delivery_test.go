package app

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/trianalab/pacto/v5/internal/authn"
	"github.com/trianalab/pacto/v5/internal/k8sclient"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

const (
	dlA = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	dlB = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	dlC = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
	dlD = "sha256:2222222222222222222222222222222222222222222222222222222222222222"
	dlE = "sha256:eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee"
	dlF = "sha256:ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"
)

type fakeDeliveryRegistry struct {
	// mu guards hosts: describes run in parallel.
	mu         sync.Mutex
	hosts      []string
	resolveErr error
	// tag is the digest a tag resolves to; empty resolves to dlB.
	tag string
	// unbounded is set when a tag lookup came with no deadline: against a
	// registry that is down it would wait as long as the transport retries.
	unbounded bool
	// layer is every artifact's deploy layer, of media type layerType.
	layerType string
	layer     []byte
}

func (*fakeDeliveryRegistry) ListTags(context.Context, string) ([]string, error) {
	return nil, errors.New("no tags")
}

func (f *fakeDeliveryRegistry) Layer(context.Context, string, int64) (string, []byte, error) {
	if f.layer == nil {
		return "", nil, errors.New("no layer")
	}
	return f.layerType, f.layer, nil
}

func (f *fakeDeliveryRegistry) Annotations(_ context.Context, ref string) (map[string]string, error) {
	repo, d, _ := strings.Cut(ref, "@")
	m := map[string]string{dlA: "oci://reg/pactos/payments@" + dlC, dlB: "oci://reg/pactos/payments@" + dlD}
	// orders' artifact lives only in its own apply repository.
	if repo == "reg.example/apps/orders" {
		m[dlE] = "oci://reg/pactos/orders@" + dlF
	}
	return map[string]string{delivery.ContractAnnotation: m[d]}, nil
}

func (f *fakeDeliveryRegistry) Pull(_ context.Context, ref string) (*contract.Bundle, error) {
	if strings.HasSuffix(ref, dlF) {
		return &contract.Bundle{Contract: &contract.Contract{PactoVersion: "2.0", Service: contract.Service{Name: "orders", Version: "1.9.0"},
			Dependencies: []contract.Dependency{{Name: "payments", Ref: "oci://reg/pactos/payments", Compatibility: ">=1.0.0 <2.0.0"}}}}, nil
	}
	v := "1.0.0"
	if strings.HasSuffix(ref, dlD) {
		v = "1.1.0"
	}
	return &contract.Bundle{Contract: &contract.Contract{PactoVersion: "2.0", Service: contract.Service{Name: "payments", Version: v},
		Readiness: passingReadiness()}}, nil
}

// passingReadiness passes for a year after the fixture's clock, for promotes
// into a production Stage that are not about readiness.
func passingReadiness() *contract.Readiness {
	return &contract.Readiness{Expires: time.Unix(1_800_000_000, 0).AddDate(1, 0, 0).UTC().Format("2006-01-02"),
		Claims: []contract.ReadinessClaim{{ID: "runbook", Type: "url", Status: contract.StatusDone, Evidence: "https://runbooks.example/payments", Weight: 1}}}
}

func (f *fakeDeliveryRegistry) Resolve(ctx context.Context, _ string) (string, error) {
	if _, ok := ctx.Deadline(); !ok {
		f.unbounded = true
	}
	if f.tag != "" {
		return f.tag, f.resolveErr
	}
	return dlB, f.resolveErr
}

// heartbeat is the promoter's heartbeat Lease, renewed at renew for 90s.
func heartbeat(renew time.Time) *unstructured.Unstructured {
	return obj("coordination.k8s.io/v1", "Lease", delivery.PolicyNamespace, delivery.HeartbeatLease, map[string]any{
		"spec": map[string]any{"renewTime": renew.UTC().Format(time.RFC3339Nano), "leaseDurationSeconds": int64(90)}})
}

func obj(apiVersion, kind, ns, name string, fields map[string]any) *unstructured.Unstructured {
	u := &unstructured.Unstructured{Object: map[string]any{"apiVersion": apiVersion, "kind": kind,
		"metadata": map[string]any{"namespace": ns, "name": name, "uid": "uid-" + name}}}
	for k, v := range fields {
		u.Object[k] = v
	}
	return u
}

// The delivery resources at v1, the version a client addresses by default.
var (
	gvrStages     = schema.GroupVersionResource{Group: DeliveryGroup, Version: "v1", Resource: "stages"}
	gvrOperations = schema.GroupVersionResource{Group: DeliveryGroup, Version: "v1", Resource: "operations"}
	gvrApprovals  = schema.GroupVersionResource{Group: DeliveryGroup, Version: "v1", Resource: "approvals"}
)

func deliveryFixture(t *testing.T, user string, groups []string, extra map[string]any, objs ...runtime.Object) (*Delivery, *dynamicfake.FakeDynamicClient, *fakeDeliveryRegistry) {
	t.Helper()
	return deliveryFixtureAt(t, "v1", user, groups, extra, objs...)
}

// deliveryFixtureAt is deliveryFixture on a cluster that serves the Pacto
// and delivery groups at version only.
func deliveryFixtureAt(t *testing.T, version, user string, groups []string, extra map[string]any, objs ...runtime.Object) (*Delivery, *dynamicfake.FakeDynamicClient, *fakeDeliveryRegistry) {
	t.Helper()
	at := func(r schema.GroupVersionResource) schema.GroupVersionResource { r.Version = version; return r }
	stage := obj(DeliveryGroup+"/"+version, "Stage", "prod", "payments-prod", map[string]any{
		"spec": map[string]any{"service": map[string]any{"name": "payments"}, "environment": "prod", "applyRef": map[string]any{"name": "payments"},
			"candidates": map[string]any{"upstreamStage": map[string]any{"name": "payments-test", "namespace": "test"}}},
		"status": map[string]any{"level": "autonomous", "pointer": dlA, "verified": []any{dlA}},
	})
	// The upstream Stage offers B (it passed pacto.published there and
	// verified), so B passes the published gate here.
	upstream := obj(DeliveryGroup+"/"+version, "Stage", "test", "payments-test", map[string]any{
		"status": map[string]any{"verified": []any{dlB}, "offered": []any{dlB}},
	})
	repo := obj("source.toolkit.fluxcd.io/v1", "OCIRepository", "prod", "payments", map[string]any{
		"spec": map[string]any{"url": "oci://reg.example/apps/payments", "insecure": true},
	})
	all := append([]runtime.Object{stage, upstream, repo, heartbeat(time.Unix(1_800_000_000, 0))}, objs...)
	lists := map[schema.GroupVersionResource]string{at(gvrStages): "StageList", at(gvrOperations): "OperationList", at(gvrApprovals): "ApprovalList",
		at(k8sclient.PactosGVR): "PactoList", gvrOCIRepository: "OCIRepositoryList", gvrKustomization: "KustomizationList", gvrNamespaces: "NamespaceList"}
	c := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), lists, all...)
	// The caller may update every workload unless a test says otherwise.
	c.PrependReactor("create", "selfsubjectaccessreviews", func(a k8stesting.Action) (bool, runtime.Object, error) {
		attrs, _, _ := unstructured.NestedMap(a.(k8stesting.CreateAction).GetObject().(*unstructured.Unstructured).Object, "spec", "resourceAttributes")
		if attrs["verb"] != "update" {
			return false, nil, nil
		}
		return true, &unstructured.Unstructured{Object: map[string]any{"status": map[string]any{"allowed": true}}}, nil
	})
	c.PrependReactor("create", "subjectaccessreviews", func(a k8stesting.Action) (bool, runtime.Object, error) {
		attrs, _, _ := unstructured.NestedMap(a.(k8stesting.CreateAction).GetObject().(*unstructured.Unstructured).Object, "spec", "resourceAttributes")
		if attrs["verb"] != "update" {
			return false, nil, nil
		}
		return true, &unstructured.Unstructured{Object: map[string]any{"status": map[string]any{"allowed": true}}}, nil
	})
	c.PrependReactor("create", "selfsubjectreviews", func(k8stesting.Action) (bool, runtime.Object, error) {
		gs := make([]any, 0, len(groups))
		for _, g := range groups {
			gs = append(gs, g)
		}
		return true, &unstructured.Unstructured{Object: map[string]any{"status": map[string]any{"userInfo": map[string]any{
			"username": user, "groups": gs, "extra": extra}}}}, nil
	})
	reg := &fakeDeliveryRegistry{}
	d := &Delivery{Dynamic: c, Registry: func(hosts ...string) DeliveryRegistry {
		reg.mu.Lock()
		defer reg.mu.Unlock()
		reg.hosts = hosts
		return reg
	},
		Policy: delivery.ClassPolicy{AgentGroups: []string{"pacto:agents"}}, Now: func() time.Time { return time.Unix(1_800_000_000, 0) },
		Versions: map[string]string{DeliveryGroup: version, k8sclient.PactoGroup: version}}
	return d, c, reg
}

// TestDeliveryAddressesTheServedVersion: on a chart-6 cluster, which serves
// both groups at v1alpha1 only, a client given that version reads the Stages
// and the Pactos and creates its Operation there.
func TestDeliveryAddressesTheServedVersion(t *testing.T) {
	d, c, _ := deliveryFixtureAt(t, "v1alpha1", "alice", nil, nil)
	// The CLI resolves the version on first use rather than at construction.
	versions := d.Versions
	d.Versions, d.ServedVersions = nil, func() map[string]string { return versions }
	ctx := context.Background()
	if stages, err := d.Stages(ctx, ""); err != nil || len(stages) != 2 {
		t.Fatalf("stages %+v: %v", stages, err)
	}
	req := delivery.Request{Namespace: "prod", Stage: "payments-prod", To: dlB, Reason: "ship", Name: "p1"}
	plan, _, err := d.Plan(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	req.IntentDigest = plan.IntentDigest
	if _, _, err := d.Propose(ctx, req); err != nil {
		t.Fatal(err)
	}
	old := gvrOperations
	old.Version = "v1alpha1"
	op, err := c.Resource(old).Namespace("prod").Get(ctx, "p1", metav1.GetOptions{})
	if err != nil || op.GetAPIVersion() != DeliveryGroup+"/v1alpha1" {
		t.Fatalf("operation %v: %v", op, err)
	}
}

// wantErrContaining fails unless err says want.
func wantErrContaining(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("want an error containing %q, got %v", want, err)
	}
}

func TestDeliveryPlanAndPropose(t *testing.T) {
	t.Parallel()
	d, _, reg := deliveryFixture(t, "system:serviceaccount:agents:bot", []string{"system:authenticated"}, nil)
	ctx := context.Background()
	req := delivery.Request{Namespace: "prod", Stage: "payments-prod", To: dlB, Reason: "ship", OnBehalfOf: "alice"}
	plan, spec, err := d.Plan(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Predicted != delivery.PredictProceeds || spec.Params.From != dlA || spec.Actor.User != "system:serviceaccount:agents:bot" ||
		spec.OnBehalfOf.User != "alice" || reg.hosts[0] != "reg.example" {
		t.Fatalf("plan %+v spec %+v hosts %v", plan, spec, reg.hosts)
	}
	req.IntentDigest = "sha256:0"
	var stale *PlanStaleError
	if _, _, err := d.Propose(ctx, req); !errors.As(err, &stale) || stale.Plan.IntentDigest != plan.IntentDigest || !strings.Contains(err.Error(), "PlanStale") {
		t.Fatalf("want PlanStale with the fresh plan, got %v", err)
	}
}

func TestProposeStaleOnChangedCause(t *testing.T) {
	t.Parallel()
	d, _, _ := deliveryFixture(t, "system:serviceaccount:agents:bot", []string{"system:authenticated"}, nil)
	ctx := context.Background()
	req := delivery.Request{Namespace: "prod", Stage: "payments-prod", To: dlB, OnBehalfOf: "alice"}
	plan, _, err := d.Plan(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	req.IntentDigest = plan.IntentDigest
	req.Cause = &delivery.Cause{Verdict: &delivery.Verdict{Gate: "smoke", Phase: "verify", Result: "Fail"}}
	var stale *PlanStaleError
	if _, _, err := d.Propose(ctx, req); !errors.As(err, &stale) || stale.Differs != "cause" || !strings.Contains(err.Error(), "planned with no cause") {
		t.Fatalf("want PlanStale naming the cause, got %v", err)
	}
}

func TestDeliveryProposeGetCancel(t *testing.T) {
	t.Parallel()
	d, _, _ := deliveryFixture(t, "system:serviceaccount:agents:bot", []string{"system:authenticated"}, nil)
	ctx := context.Background()
	req := delivery.Request{Namespace: "prod", Stage: "payments-prod", To: dlB, Reason: "ship", OnBehalfOf: "alice"}
	plan, _, err := d.Plan(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	req.IntentDigest, req.Name = plan.IntentDigest, "p1"
	op, _, err := d.Propose(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if op.Metadata.Name != "p1" || op.Spec.IntentDigest != plan.IntentDigest || op.Metadata.Finalizers[0] != recordFinalizer ||
		op.Metadata.Labels["delivery.pacto.trianalab.io/stage"] != "payments-prod" {
		t.Fatalf("created %+v", op)
	}
	got, err := d.Get(ctx, "prod", "p1")
	if err != nil || got.Spec.Params.To != dlB {
		t.Fatalf("get: %+v %v", got, err)
	}
	if err := d.Cancel(ctx, "prod", "p1"); err != nil {
		t.Fatal(err)
	}
	if err := d.Cancel(ctx, "prod", "p1"); err == nil {
		t.Fatal("cancelling a missing operation must fail")
	}
}

// proposeFixture is alice's delivery with operation p0 to roll back, and the
// generateName of the last operation created.
func proposeFixture(t *testing.T) (*Delivery, *string) {
	t.Helper()
	cited := obj("delivery.pacto.trianalab.io/v1", "Operation", "prod", "p0", map[string]any{
		"status": map[string]any{"pointer": map[string]any{"before": dlB, "after": dlA}},
	})
	d, c, _ := deliveryFixture(t, "alice", nil, nil, cited)
	generated := new(string)
	c.PrependReactor("create", "operations", func(a k8stesting.Action) (bool, runtime.Object, error) {
		u := a.(k8stesting.CreateAction).GetObject().(*unstructured.Unstructured)
		*generated = u.GetGenerateName()
		u.SetName(*generated + "x")
		return true, u, nil
	})
	return d, generated
}

func TestDeliveryProposeGeneratesNameAndRollback(t *testing.T) {
	t.Parallel()
	d, gen := proposeFixture(t)
	op, plan, err := d.Propose(context.Background(), delivery.Request{Namespace: "prod", Stage: "payments-prod", Type: delivery.TypeRollback, Undoes: "p0"})
	if err != nil {
		t.Fatal(err)
	}
	if generated := *gen; generated != "payments-prod-rollback-" || op.Spec.Params.From != dlA || op.Spec.Params.To != dlB || op.Spec.Params.Undoes != "uid-p0" ||
		plan.Predicted != delivery.PredictProceeds {
		t.Fatalf("rollback: %q %+v %+v", *gen, op.Spec, plan)
	}
	if _, _, err := d.Plan(context.Background(), delivery.Request{Namespace: "prod", Stage: "payments-prod", Type: delivery.TypeRollback, Undoes: "gone"}); err == nil {
		t.Fatal("a rollback citing nothing must fail")
	}
}

func TestDeliveryProposeFreeze(t *testing.T) {
	t.Parallel()
	d, _ := proposeFixture(t)
	op, _, err := d.Propose(context.Background(), delivery.Request{Namespace: "prod", Stage: "payments-prod", Type: delivery.TypeUnfreeze})
	if err != nil || op.Spec.Facet != delivery.FacetFreeze {
		t.Fatalf("unfreeze: %+v %v", op, err)
	}
	op, _, err = d.Propose(context.Background(), delivery.Request{Namespace: "prod", Stage: "payments-prod", Type: delivery.TypeFreeze})
	if err != nil || op.Spec.Facet != delivery.FacetFreeze || op.Spec.Params.From == "" || op.Spec.Params.To != "" {
		t.Fatalf("freeze names the version it stays on: %+v %v", op, err)
	}
	// An acknowledge names the upstream stand-in; this Stage follows no
	// records, so the plan predicts the promoter's refusal.
	plan, spec, err := d.Plan(context.Background(), delivery.Request{Namespace: "prod", Stage: "payments-prod", Type: delivery.TypeAcknowledge,
		Record: "sha256:" + strings.Repeat("e", 64), Reason: "checked"})
	if err != nil || spec.Facet != delivery.FacetUpstream || spec.Params.Record == "" || plan.Predicted != delivery.PredictRejected ||
		!strings.HasPrefix(plan.Conflicts[0], "NoUpstreamRecords") {
		t.Fatalf("acknowledge: %+v %+v %v", plan, spec, err)
	}
}

func TestDeliveryProposeLevel(t *testing.T) {
	t.Parallel()
	d, _ := proposeFixture(t)
	op, _, err := d.Propose(context.Background(), delivery.Request{Namespace: "prod", Stage: "payments-prod", Type: delivery.TypeAutonomy, To: "advise"})
	if err != nil || op.Spec.Facet != delivery.FacetLevel || op.Spec.Params.To != "advise" || op.Spec.Params.From != string(delivery.LevelAutonomous) {
		t.Fatalf("a level change moves from the level the Stage is on: %+v %v", op, err)
	}
	op, _, err = d.Propose(context.Background(), delivery.Request{Namespace: "prod", Stage: "payments-prod", Type: delivery.TypeAutonomy, From: "advise", To: "observe"})
	if err != nil || !reflect.DeepEqual(op.Spec.Params, delivery.Params{From: "advise", To: "observe"}) {
		t.Fatalf("an explicit from is kept: %+v %v", op, err)
	}
}

func TestDeliveryRefusals(t *testing.T) {
	t.Parallel()
	d, _, reg := deliveryFixture(t, "alice", nil, nil)
	ctx := context.Background()
	base := delivery.Request{Namespace: "prod", Stage: "payments-prod"}
	if _, _, err := d.Plan(ctx, delivery.Request{Namespace: "prod", Stage: "missing", To: dlB}); err == nil {
		t.Fatal("missing stage")
	}
	r := base
	r.Type = "delivery.pacto.trianalab.io/scale"
	_, _, err := d.Plan(ctx, r)
	wantErrContaining(t, err, "Unknown operation type")
	_, _, err = d.Plan(ctx, base)
	wantErrContaining(t, err, "The argument to is required: name the version to move to")
	wantErrContaining(t, err, "the pacto_delivery_candidates tool")
	r = base
	r.To = "v2"
	// The tag points at B, which the upstream Stage offers: it is the one candidate.
	if _, spec, err := d.Plan(ctx, r); err != nil || spec.Params.To != dlB {
		t.Fatalf("a tag naming a candidate resolves to it: %+v %v", spec, err)
	}
	if reg.unbounded {
		t.Fatal("the tag lookup has no time limit")
	}
	reg.tag = dlA
	_, _, err = d.Plan(ctx, r)
	wantErrContaining(t, err, `The tag "v2" points at `+dlA+", which is not a version this Stage may take")
	reg.tag, reg.resolveErr = "", errors.New("no such tag")
	r.To = ":1.1.0"
	if _, spec, err := d.Plan(ctx, r); err != nil || spec.Params.To != dlB {
		t.Fatalf("a version names the candidate whose contract declares it: %+v %v", spec, err)
	}
	r.To = "9.9.9"
	_, _, err = d.Plan(ctx, r)
	wantErrContaining(t, err, `No version "9.9.9" was published for Stage prod/payments-prod. It may take 1.1.0 (`+dlB+")")
	r.From, r.To = dlB, dlA
	if p, spec, err := d.Plan(ctx, r); err != nil || spec.Params.From != dlB || p.Predicted != delivery.PredictRejected {
		t.Fatalf("explicit from: %+v %v", p, err)
	}
}

// A consumer running in prod that does not accept the new version holds it,
// and the plan names the verified version of that consumer to ship first,
// read through the consumer's own apply OCIRepository.
func TestDeliveryPlanSaysWhatMovesFirst(t *testing.T) {
	t.Parallel()
	orders := obj("pacto.trianalab.io/v1", "Pacto", "prod", "orders", map[string]any{"status": map[string]any{
		"contractStatus": "Compliant",
		"contract":       map[string]any{"serviceName": "orders", "version": "1.8.0", "resolvedRef": "oci://reg/pactos/orders@" + dlC},
		"dependencies":   []any{map[string]any{"name": "payments", "ref": "oci://reg/pactos/payments", "compatibility": "~1.0.0"}},
	}})
	ordersStage := obj("delivery.pacto.trianalab.io/v1", "Stage", "prod", "orders", map[string]any{
		"spec": map[string]any{"service": map[string]any{"name": "orders"}, "environment": "prod", "applyRef": map[string]any{"name": "orders"},
			"candidates": map[string]any{"upstreamStage": map[string]any{"name": "orders", "namespace": "test"}}},
	})
	ordersTest := obj("delivery.pacto.trianalab.io/v1", "Stage", "test", "orders", map[string]any{
		"spec":   map[string]any{"service": map[string]any{"name": "orders"}, "environment": "test", "applyRef": map[string]any{"name": "orders"}},
		"status": map[string]any{"verified": []any{dlE}, "offered": []any{dlE}},
	})
	ordersRepo := obj("source.toolkit.fluxcd.io/v1", "OCIRepository", "prod", "orders", map[string]any{
		"spec": map[string]any{"url": "oci://reg.example/apps/orders"},
	})
	d, _, _ := deliveryFixture(t, "system:serviceaccount:agents:bot", nil, nil, orders, ordersStage, ordersTest, ordersRepo)
	p, _, err := d.Plan(context.Background(), delivery.Request{Namespace: "prod", Stage: "payments-prod", To: dlB})
	if err != nil {
		t.Fatal(err)
	}
	if p.Predicted != delivery.PredictHeld || p.Order == nil || len(p.Order.MoveFirst) != 1 {
		t.Fatalf("plan %+v", p)
	}
	if m := p.Order.MoveFirst[0]; m.Service != "orders" || m.Version != "1.8.0" || m.Candidate == nil || m.Candidate.Digest != dlE ||
		m.Candidate.Version != "1.9.0" || m.Stage.Namespace != "prod" {
		t.Fatalf("move first %+v", m)
	}
}

// A consumer counts unless Pacto can place it in another environment from
// where it runs: a Kustomization applying a test Stage's version into its
// namespace. With the Kustomizations unreadable it counts again.
func TestDeliveryPlanPlacesConsumersByWhereTheyRun(t *testing.T) {
	t.Parallel()
	orders := obj("pacto.trianalab.io/v1", "Pacto", "orders-test", "orders", map[string]any{"status": map[string]any{
		"contractStatus": "Compliant",
		"contract":       map[string]any{"serviceName": "orders", "version": "1.8.0", "resolvedRef": "oci://reg/pactos/orders@" + dlC},
		"dependencies":   []any{map[string]any{"name": "payments", "ref": "oci://reg/pactos/payments", "compatibility": "~1.0.0"}},
	}})
	d, c, _ := deliveryFixture(t, "system:serviceaccount:agents:bot", nil, nil, orders)
	ctx := context.Background()
	r := delivery.Request{Namespace: "prod", Stage: "payments-prod", To: dlB}
	if p, _, err := d.Plan(ctx, r); err != nil || p.Predicted != delivery.PredictHeld {
		t.Fatalf("a consumer Pacto cannot place holds: %+v %v", p, err)
	}
	k := obj("kustomize.toolkit.fluxcd.io/v1", "Kustomization", "test", "payments", map[string]any{
		"spec": map[string]any{"targetNamespace": "orders-test", "sourceRef": map[string]any{"kind": "OCIRepository", "name": "payments"}},
	})
	if _, err := c.Resource(gvrKustomization).Namespace("test").Create(ctx, k, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	test := obj("delivery.pacto.trianalab.io/v1", "Stage", "test", "payments-t", map[string]any{
		"spec": map[string]any{"service": map[string]any{"name": "payments"}, "environment": "test", "applyRef": map[string]any{"name": "payments"}},
	})
	if _, err := c.Resource(gvrStages).Namespace("test").Create(ctx, test, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	if p, _, err := d.Plan(ctx, r); err != nil || p.Predicted != delivery.PredictProceeds {
		t.Fatalf("a consumer running in test does not hold prod: %+v %v", p, err)
	}
	c.PrependReactor("list", "kustomizations", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("forbidden")
	})
	if p, _, err := d.Plan(ctx, r); err != nil || p.Predicted != delivery.PredictHeld {
		t.Fatalf("with the Kustomizations unreadable every consumer counts: %+v %v", p, err)
	}
}

func TestDeliveryUnreadableClusterState(t *testing.T) {
	t.Parallel()
	d, c, _ := deliveryFixture(t, "alice", nil, nil)
	ctx := context.Background()
	c.PrependReactor("get", "ocirepositories", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("forbidden")
	})
	r := delivery.Request{Namespace: "prod", Stage: "payments-prod"}
	r.To = "v2"
	_, _, err := d.Plan(ctx, r)
	wantErrContaining(t, err, "forbidden")
	r.To = dlB
	if p, _, err := d.Plan(ctx, r); err != nil || p.Predicted != delivery.PredictHeld {
		t.Fatalf("an unreadable OCIRepository holds: %+v %v", p, err)
	}
	c.PrependReactor("list", "pactos", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("no CRD")
	})
	if p, _, err := d.Plan(ctx, r); err != nil || p.Predicted != delivery.PredictHeld {
		t.Fatalf("an unlistable Pacto set holds: %+v %v", p, err)
	}
	c.PrependReactor("create", "operations", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("denied by admission")
	})
	_, _, err = d.Propose(ctx, r)
	wantErrContaining(t, err, "denied by admission")
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, _, err := d.Plan(cctx, r); err == nil {
		t.Fatal("a cancelled snapshot build must fail")
	}
	if _, _, err := d.Propose(cctx, r); err == nil {
		t.Fatal("propose surfaces the plan failure")
	}
}

func TestDeliverySecureRegistry(t *testing.T) {
	t.Parallel()
	d, c, reg := deliveryFixture(t, "alice", nil, nil)
	ctx := context.Background()
	ri := c.Resource(gvrOCIRepository).Namespace("prod")
	u, _ := ri.Get(ctx, "payments", metav1.GetOptions{})
	_ = unstructured.SetNestedField(u.Object, false, "spec", "insecure")
	if _, err := ri.Update(ctx, u, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := d.Plan(ctx, delivery.Request{Namespace: "prod", Stage: "payments-prod", To: dlB}); err != nil || len(reg.hosts) != 0 {
		t.Fatalf("a secure OCIRepository asks for no plain-HTTP host: %v %v", reg.hosts, err)
	}
}

func TestDeliveryWhoAmIAndApprove(t *testing.T) {
	t.Parallel()
	op := obj("delivery.pacto.trianalab.io/v1", "Operation", "prod", "p1", map[string]any{
		"spec":   map[string]any{"intentDigest": "sha256:i", "stage": "payments-prod", "actor": map[string]any{"user": "bot"}},
		"status": map[string]any{"phase": "Held", "times": map[string]any{"held": "2027-01-15T07:00:00Z"}},
	})
	ctx := context.Background()
	d, c, _ := deliveryFixture(t, "alice", []string{"devs"}, map[string]any{authn.AuthTimeExtra: []any{"2027-01-15T07:55:00Z"}}, op)
	who, err := d.WhoAmI(ctx)
	if err != nil || who.User != "alice" || who.Class != delivery.ClassHuman || who.AuthTime != "2027-01-15T07:55:00Z" {
		t.Fatalf("whoami: %+v %v", who, err)
	}
	c.PrependReactor("create", "approvals", func(a k8stesting.Action) (bool, runtime.Object, error) {
		u := a.(k8stesting.CreateAction).GetObject().(*unstructured.Unstructured)
		spec := u.Object["spec"].(map[string]any)
		if spec["by"] != "alice" || spec["operationUID"] != "uid-p1" || spec["intentDigest"] != "sha256:i" || spec["authTime"] != "2027-01-15T07:55:00Z" ||
			fmt.Sprint(spec["groups"]) != "[devs]" {
			t.Errorf("approval spec %+v", spec)
		}
		u.SetName("p1-x")
		return true, u, nil
	})
	if name, err := d.Approve(ctx, "prod", "p1", delivery.Approve, "ok", nil); err != nil || name != "p1-x" {
		t.Fatalf("approve: %q %v", name, err)
	}
	if _, err := d.Approve(ctx, "prod", "gone", delivery.Approve, "", nil); err == nil {
		t.Fatal("approving a missing operation")
	}
}

// TestDeliveryApproveReadsTheStage: with no login freshness published, a
// login the cluster cannot date decides and the Approval carries no
// authTime; a Stage it cannot read refuses the decision.
func TestDeliveryApproveReadsTheStage(t *testing.T) {
	t.Parallel()
	op := obj("delivery.pacto.trianalab.io/v1", "Operation", "prod", "p1", map[string]any{
		"spec":   map[string]any{"intentDigest": "sha256:i", "stage": "payments-prod", "actor": map[string]any{"user": "bot"}},
		"status": map[string]any{"phase": "Held", "times": map[string]any{"held": "2027-01-15T07:00:00Z"}},
	})
	ctx := context.Background()
	d, c, _ := deliveryFixture(t, "alice", []string{"devs"}, nil, op)
	c.PrependReactor("create", "approvals", func(a k8stesting.Action) (bool, runtime.Object, error) {
		u := a.(k8stesting.CreateAction).GetObject().(*unstructured.Unstructured)
		if _, dated := u.Object["spec"].(map[string]any)["authTime"]; dated {
			t.Errorf("an undated login got an authTime: %+v", u.Object["spec"])
		}
		u.SetName("p1-y")
		return true, u, nil
	})
	if name, err := d.Approve(ctx, "prod", "p1", delivery.Approve, "", nil); err != nil || name != "p1-y" {
		t.Fatalf("approve without freshness: %q %v", name, err)
	}
	if f, err := d.Freshness(ctx, "prod", "p1"); err != nil || f != 0 {
		t.Fatalf("a Stage that publishes none: %s %v", f, err)
	}
	if _, err := d.Freshness(ctx, "prod", "gone"); err == nil {
		t.Fatal("freshness of a missing operation")
	}
	c.PrependReactor("get", "stages", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, errors.New("forbidden") })
	if _, err := d.Freshness(ctx, "prod", "p1"); err == nil {
		t.Fatal("freshness of an unreadable Stage")
	}
	if _, err := d.Approve(ctx, "prod", "p1", delivery.Approve, "", nil); err == nil || !strings.Contains(err.Error(), "forbidden") {
		t.Fatalf("an unreadable Stage leaves the login freshness unknown, so nothing is recorded: %v", err)
	}
}

// TestDeliveryApprovesAnEnvironmentOperation: a Stage-less environment
// operation reads no Stage: no freshness is published for it, and the
// caller is asked for update on the environment, as the promoter asks.
func TestDeliveryApprovesAnEnvironmentOperation(t *testing.T) {
	t.Parallel()
	op := obj("delivery.pacto.trianalab.io/v1", "Operation", "pacto-delivery", "qa-1-provision", map[string]any{
		"spec":   map[string]any{"intentDigest": "sha256:i", "type": "provision", "environment": "qa-1", "actor": map[string]any{"user": "bot"}},
		"status": map[string]any{"phase": "Held", "times": map[string]any{"held": "2027-01-15T07:00:00Z"}},
	})
	ctx := context.Background()
	d, c, _ := deliveryFixture(t, "carol", []string{"team-payments"}, nil, op)
	var asked map[string]any
	c.PrependReactor("create", "selfsubjectaccessreviews", func(a k8stesting.Action) (bool, runtime.Object, error) {
		asked, _, _ = unstructured.NestedMap(a.(k8stesting.CreateAction).GetObject().(*unstructured.Unstructured).Object, "spec", "resourceAttributes")
		return false, nil, nil
	})
	c.PrependReactor("create", "approvals", func(a k8stesting.Action) (bool, runtime.Object, error) {
		u := a.(k8stesting.CreateAction).GetObject().(*unstructured.Unstructured)
		u.SetName("qa-1-x")
		return true, u, nil
	})
	if f, err := d.Freshness(ctx, "pacto-delivery", "qa-1-provision"); err != nil || f != 0 {
		t.Fatalf("an environment operation's freshness: %s %v", f, err)
	}
	if name, err := d.Approve(ctx, "pacto-delivery", "qa-1-provision", delivery.Approve, "", nil); err != nil || name != "qa-1-x" {
		t.Fatalf("approve an environment operation: %q %v", name, err)
	}
	if asked["group"] != DeliveryGroup || asked["resource"] != "environments" || asked["name"] != "qa-1" || asked["namespace"] != "pacto-delivery" {
		t.Fatalf("asked %+v, want update on environments/qa-1", asked)
	}
}

// TestDeliveryReadsThePublishedPolicy: the caller is classified with the
// policy the chart's delivery section publishes, and a client without it falls back to
// the one it was given.
func TestDeliveryReadsThePublishedPolicy(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	cm := obj("v1", "ConfigMap", "pacto-delivery", delivery.PolicyConfigMap, map[string]any{
		"data": map[string]any{delivery.PolicyKey: `{"agentGroups":["acme:bots"],"teamGroupPrefix":"acme:","requireOwnerTeam":true,"gateProviders":{"evals":"eval"}}`},
	})
	d, _, _ := deliveryFixture(t, "carol", []string{"acme:bots"}, nil, cm)
	d.PolicyNamespace = "pacto-delivery"
	who, err := d.WhoAmI(ctx)
	if err != nil || who.Class != delivery.ClassAgent || who.Policy.TeamGroupPrefix != "acme:" || !who.Policy.RequireOwnerTeam ||
		who.Policy.GateProviders["evals"] != delivery.ProviderEval {
		t.Fatalf("the published agent group makes carol an agent: %+v %v", who, err)
	}
	for name, objs := range map[string][]runtime.Object{
		"missing": nil,
		"broken": {obj("v1", "ConfigMap", "pacto-delivery", delivery.PolicyConfigMap, map[string]any{
			"data": map[string]any{delivery.PolicyKey: "{"}})},
	} {
		d, _, _ := deliveryFixture(t, "carol", []string{"acme:bots"}, nil, objs...)
		d.PolicyNamespace = "pacto-delivery"
		if who, err := d.WhoAmI(ctx); err != nil || who.Class != delivery.ClassHuman || len(who.Policy.AgentGroups) != 1 || who.Policy.AgentGroups[0] != "pacto:agents" {
			t.Fatalf("%s: falls back to the given policy: %+v %v", name, who, err)
		}
	}
}

func TestDeliveryApproveRefusals(t *testing.T) {
	t.Parallel()
	op := obj("delivery.pacto.trianalab.io/v1", "Operation", "prod", "p1", map[string]any{
		"spec":   map[string]any{"intentDigest": "sha256:i", "stage": "payments-prod", "actor": map[string]any{"user": "bot"}},
		"status": map[string]any{"phase": "Held", "times": map[string]any{"held": "2027-01-15T07:00:00Z"}},
	})
	ctx := context.Background()
	// Every fixture below is a Stage that asks for a fresh login.
	fixture := func(user string, extra map[string]any, objs ...runtime.Object) (*Delivery, *dynamicfake.FakeDynamicClient) {
		d, c, _ := deliveryFixture(t, user, nil, extra, objs...)
		stages := c.Resource(gvrStages).Namespace("prod")
		s, _ := stages.Get(ctx, "payments-prod", metav1.GetOptions{})
		_ = unstructured.SetNestedField(s.Object, "15m0s", "status", "authFreshness")
		if _, err := stages.Update(ctx, s, metav1.UpdateOptions{}); err != nil {
			t.Fatal(err)
		}
		return d, c
	}
	d, _, _ := deliveryFixture(t, "system:serviceaccount:agents:bot", nil, nil, op)
	_, err := d.Approve(ctx, "prod", "p1", delivery.Approve, "", nil)
	wantErrContaining(t, err, "agents cannot approve")
	d, _ = fixture("bob", nil, op)
	if f, err := d.Freshness(ctx, "prod", "p1"); err != nil || f != 15*time.Minute {
		t.Fatalf("freshness: %s %v", f, err)
	}
	_, err = d.Approve(ctx, "prod", "p1", delivery.Approve, "", nil)
	wantErrContaining(t, err, "fresh interactive login")
	// The promoter's own rule decides before anything is created: a login
	// too old, the asker deciding their own change, an operation not held.
	d, _ = fixture("bob", map[string]any{authn.AuthTimeExtra: []any{"1"}}, op)
	_, err = d.Approve(ctx, "prod", "p1", delivery.Approve, "", nil)
	wantErrContaining(t, err, "would not count this decision, so none was recorded: bob's login was not within 15m0s")
	d, _, _ = deliveryFixture(t, "bot", nil, map[string]any{authn.AuthTimeExtra: []any{"1800000000"}}, op)
	_, err = d.Approve(ctx, "prod", "p1", delivery.Approve, "", nil)
	wantErrContaining(t, err, "bot asked for this change")
	running := op.DeepCopy()
	_ = unstructured.SetNestedField(running.Object, "Running", "status", "phase")
	d, _, _ = deliveryFixture(t, "bob", nil, map[string]any{authn.AuthTimeExtra: []any{"1800000000"}}, running)
	_, err = d.Approve(ctx, "prod", "p1", delivery.Approve, "", nil)
	wantErrContaining(t, err, "not waiting for a decision")
	d, c, _ := deliveryFixture(t, "bob", nil, map[string]any{authn.AuthTimeExtra: []any{"1800000000"}}, op)
	c.PrependReactor("create", "approvals", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("denied")
	})
	_, err = d.Approve(ctx, "prod", "p1", delivery.Approve, "", nil)
	wantErrContaining(t, err, "denied")
	c.PrependReactor("create", "selfsubjectreviews", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("unauthorized")
	})
	if _, err := d.WhoAmI(ctx); err == nil {
		t.Fatal("whoami failure")
	}
	if _, err := d.Approve(ctx, "prod", "p1", delivery.Approve, "", nil); err == nil {
		t.Fatal("approve surfaces whoami failure")
	}
	if _, _, err := d.Plan(ctx, delivery.Request{Namespace: "prod", Stage: "payments-prod", To: dlB}); err == nil {
		t.Fatal("plan surfaces whoami failure")
	}
}

// TestDeliveryUpstreamStage: the versions the upstream Stage offers are what
// the published gate admits; one in the Stage's own namespace when it names no
// namespace, and refused when it cannot be read.
func TestDeliveryUpstreamStage(t *testing.T) {
	t.Parallel()
	d, c, _ := deliveryFixture(t, "alice", nil, nil)
	ctx := context.Background()
	stage, err := d.Stage(ctx, "prod", "payments-prod")
	if err != nil {
		t.Fatal(err)
	}
	if up, _ := upstreamOf(ctx, d, stage); up == nil || up.Verified[0] != dlB {
		t.Fatalf("upstream: %+v", up)
	}
	stage.Spec.Candidates.UpstreamStage.Namespace = ""
	if up, _ := upstreamOf(ctx, d, stage); up != nil {
		t.Fatalf("an upstream in prod does not exist: %+v", up)
	}
	stage.Spec.Candidates = delivery.Candidates{}
	if up, _ := upstreamOf(ctx, d, stage); up != nil {
		t.Fatal("no upstream")
	}
	readErr := error(apierrors.NewForbidden(schema.GroupResource{Group: "delivery.pacto.trianalab.io", Resource: "stages"}, "payments-test", errors.New("no RBAC")))
	c.PrependReactor("get", "stages", func(a k8stesting.Action) (bool, runtime.Object, error) {
		if a.GetNamespace() == "test" {
			return true, nil, readErr
		}
		return false, nil, nil
	})
	p, _, err := d.Plan(ctx, delivery.Request{Namespace: "prod", Stage: "payments-prod", To: dlB})
	if err != nil || p.Verdicts[0].Gate != delivery.GatePublished || p.Verdicts[0].Result != delivery.Fail || !strings.Contains(p.Verdicts[0].Message, "cannot be read") {
		t.Fatalf("an unreadable upstream: %+v %v", p.Verdicts, err)
	}
	// Any other failed read stops the plan, as it stops the promoter's,
	// instead of predicting a refusal the promoter would not make.
	readErr = errors.New("connection reset")
	if _, _, err := d.Plan(ctx, delivery.Request{Namespace: "prod", Stage: "payments-prod", To: dlB}); err == nil || !strings.Contains(err.Error(), "connection reset") {
		t.Fatalf("a failed upstream read must fail the plan: %v", err)
	}
}

// upstreamOf is the upstream a plan reads for stage.
func upstreamOf(ctx context.Context, d *Delivery, stage *delivery.StageObject) (*delivery.StageStatus, string) {
	s, why, _ := planSources{d: d}.Upstream(ctx, *stage)
	return s, why
}

func TestDeliveryLists(t *testing.T) {
	t.Parallel()
	d, c, _ := deliveryFixture(t, "alice", nil, nil, obj("delivery.pacto.trianalab.io/v1", "Operation", "prod", "op1", nil))
	ctx := context.Background()
	all, err := d.Stages(ctx, "")
	if err != nil || len(all) != 2 {
		t.Fatalf("every namespace: %d %v", len(all), err)
	}
	prod, _ := d.Stages(ctx, "prod")
	if len(prod) != 1 || prod[0].Spec.Service.Name != "payments" {
		t.Fatalf("one namespace: %+v", prod)
	}
	if ops, err := d.OperationsNotSucceeded(ctx, "prod"); err != nil || len(ops) != 1 {
		t.Fatalf("operations: %+v %v", ops, err)
	}
	c.PrependReactor("list", "operations", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, errors.New("forbidden") })
	wantErrContaining(t, func() error { _, err := d.OperationsNotSucceeded(ctx, ""); return err }(), "every namespace")
}

func TestDeliveryDescribe(t *testing.T) {
	t.Parallel()
	d, _, _ := deliveryFixture(t, "alice", nil, nil)
	ctx := context.Background()
	prod, _ := d.Stages(ctx, "prod")
	if r := d.Describe(ctx, &prod[0], dlB); r.Bundle == nil || r.Bundle.Contract.Service.Version != "1.1.0" || r.ContractRef == "" {
		t.Fatalf("describe: %+v", r)
	}
	gone := prod[0]
	gone.Spec.ApplyRef.Name = "missing"
	if r := d.Describe(ctx, &gone, dlB); r.Err == "" || r.Bundle != nil {
		t.Fatalf("an unreadable OCIRepository: %+v", r)
	}
}

func TestDeliveryCanByNamespace(t *testing.T) {
	t.Parallel()
	d, c, _ := deliveryFixture(t, "carol", []string{"team-orders"}, nil)
	var asked map[string]any
	c.PrependReactor("create", "selfsubjectaccessreviews", func(a k8stesting.Action) (bool, runtime.Object, error) {
		asked = a.(k8stesting.CreateAction).GetObject().(*unstructured.Unstructured).Object
		attrs, _, _ := unstructured.NestedMap(asked, "spec", "resourceAttributes")
		return true, &unstructured.Unstructured{Object: map[string]any{"status": map[string]any{"allowed": attrs["namespace"] == "orders-prod"}}}, nil
	})
	if ok, err := d.Can(context.Background(), "delete", "operations", "orders-prod"); !ok || err != nil {
		t.Fatalf("orders-prod: %v %v", ok, err)
	}
	attrs, _, _ := unstructured.NestedStringMap(asked, "spec", "resourceAttributes")
	if attrs["verb"] != "delete" || attrs["resource"] != "operations" || attrs["group"] != "delivery.pacto.trianalab.io" {
		t.Fatalf("asked %v", attrs)
	}
	if ok, err := d.Can(context.Background(), "delete", "operations", "payments-prod"); ok || err != nil {
		t.Fatalf("payments-prod: %v %v", ok, err)
	}
	c.PrependReactor("create", "selfsubjectaccessreviews", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("boom")
	})
	if _, err := d.Can(context.Background(), "create", "operations", "x"); err == nil {
		t.Fatal("want the review's error")
	}
}

// TestDeliveryCan: the caller's own SelfSubjectAccessReview, asked about the
// delivery group, answers; a failed review is an error, never a yes.
func TestDeliveryCan(t *testing.T) {
	t.Parallel()
	d, c, _ := deliveryFixture(t, "alice", nil, nil)
	ctx := context.Background()
	var asked map[string]any
	c.PrependReactor("create", "selfsubjectaccessreviews", func(a k8stesting.Action) (bool, runtime.Object, error) {
		obj := a.(k8stesting.CreateAction).GetObject().(*unstructured.Unstructured)
		asked, _, _ = unstructured.NestedMap(obj.Object, "spec", "resourceAttributes")
		return true, &unstructured.Unstructured{Object: map[string]any{"status": map[string]any{"allowed": asked["verb"] == "delete"}}}, nil
	})
	if ok, err := d.Can(ctx, "delete", "operations", "prod"); err != nil || !ok {
		t.Fatalf("delete: %v %v", ok, err)
	}
	if asked["group"] != "delivery.pacto.trianalab.io" || asked["resource"] != "operations" || asked["namespace"] != "prod" {
		t.Fatalf("asked %v", asked)
	}
	if ok, _ := d.Can(ctx, "create", "operations", "prod"); ok {
		t.Fatal("create was refused")
	}
	c.PrependReactor("create", "selfsubjectaccessreviews", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("unauthorized")
	})
	if ok, err := d.Can(ctx, "delete", "operations", "prod"); err == nil || ok {
		t.Fatal("a failed review is an error")
	}
}

// Candidates lists what the upstream Stage offers, with each contract's
// version; an upstream that fails to read stops it, and a version cannot be
// matched while a candidate's artifact cannot be read.
func TestDeliveryCandidates(t *testing.T) {
	t.Parallel()
	d, c, _ := deliveryFixture(t, "alice", nil, nil)
	ctx := context.Background()
	got, err := d.Candidates(ctx, "prod", "payments-prod")
	if err != nil || got.Running != dlA || got.Source != "upstream Stage test/payments-test" || len(got.Versions) != 1 ||
		got.Versions[0] != (delivery.CandidateVersion{Digest: dlB, Version: "1.1.0", Contract: "oci://reg/pactos/payments@" + dlD}) {
		t.Fatalf("candidates: %+v %v", got, err)
	}
	if _, err := d.Candidates(ctx, "prod", "missing"); err == nil {
		t.Fatal("a missing Stage")
	}
	// The apply OCIRepository is gone: no artifact can be read, so a version
	// matches nothing for certain and is refused.
	if err := c.Resource(gvrOCIRepository).Namespace("prod").Delete(ctx, "payments", metav1.DeleteOptions{}); err != nil {
		t.Fatal(err)
	}
	_, _, err = d.Plan(ctx, delivery.Request{Namespace: "prod", Stage: "payments-prod", To: "1.1.0"})
	wantErrContaining(t, err, `"1.1.0" cannot be matched to exactly one published version, because Pacto could not read every candidate`)
	c.PrependReactor("get", "stages", func(a k8stesting.Action) (bool, runtime.Object, error) {
		if a.GetNamespace() == "test" {
			return true, nil, errors.New("etcd is down")
		}
		return false, nil, nil
	})
	if _, err := d.Candidates(ctx, "prod", "payments-prod"); err == nil || !strings.Contains(err.Error(), "etcd is down") {
		t.Fatalf("an upstream read that fails stops the list: %v", err)
	}
	_, _, err = d.Plan(ctx, delivery.Request{Namespace: "prod", Stage: "payments-prod", To: "1.1.0"})
	wantErrContaining(t, err, "etcd is down")
}

// A propose whose intent digest differs only by the reason it adds names the
// reason; any other difference lists what the digest binds.
func TestDeliveryPlanStaleNamesWhatDiffers(t *testing.T) {
	t.Parallel()
	d, _, _ := deliveryFixture(t, "system:serviceaccount:agents:bot", []string{"system:authenticated"}, nil)
	ctx := context.Background()
	req := delivery.Request{Namespace: "prod", Stage: "payments-prod", To: dlB, OnBehalfOf: "alice"}
	plan, _, err := d.Plan(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	req.IntentDigest, req.Reason = plan.IntentDigest, "ship"
	_, _, err = d.Propose(ctx, req)
	wantErrContaining(t, err, "PlanStale: you planned with no reason, and this propose passes one")
	req.IntentDigest, req.OnBehalfOf = "sha256:0", "alice"
	_, _, err = d.Propose(ctx, req)
	wantErrContaining(t, err, `This request passes reason "ship" and on-behalf-of "alice"`)
	req.OnBehalfOf = "bob"
	_, _, err = d.Propose(ctx, req)
	wantErrContaining(t, err, `This request passes reason "ship" and on-behalf-of "bob"`)
}

// TestWhoAmIPolicyNotFoundHint: a policy that could not be read is carried
// on the caller, and a missing one says which flag points at it.
func TestWhoAmIPolicyNotFoundHint(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	hint := "; the ConfigMap pacto-delivery-identities is not in pacto-delivery: pass --delivery-namespace with the namespace the chart's delivery.namespace names"
	d, _, _ := deliveryFixture(t, "carol", nil, nil)
	d.PolicyNamespace = "pacto-delivery"
	if who, err := d.WhoAmI(ctx); err != nil || !strings.HasPrefix(who.PolicyErr, `configmaps "pacto-delivery-identities" not found`) || !strings.HasSuffix(who.PolicyErr, hint) {
		t.Fatalf("missing policy: %q %v", who.PolicyErr, err)
	}
	d, _, _ = deliveryFixture(t, "carol", nil, nil, obj("v1", "ConfigMap", "pacto-delivery", delivery.PolicyConfigMap, map[string]any{
		"data": map[string]any{delivery.PolicyKey: "{"}}))
	d.PolicyNamespace = "pacto-delivery"
	if who, err := d.WhoAmI(ctx); err != nil || who.PolicyErr == "" || strings.Contains(who.PolicyErr, "--delivery-namespace") {
		t.Fatalf("broken policy: %q %v", who.PolicyErr, err)
	}
	d.PolicyNamespace = ""
	if who, err := d.WhoAmI(ctx); err != nil || who.PolicyErr != "" {
		t.Fatalf("a client given its policy: %q %v", who.PolicyErr, err)
	}
}

func TestSpecCopiesCorrelationID(t *testing.T) {
	t.Parallel()
	d, _, _ := deliveryFixture(t, "alice", []string{"system:authenticated"}, nil)
	req := delivery.Request{Namespace: "prod", Stage: "payments-prod", To: dlB, CorrelationID: "CHG-2041"}
	_, spec, err := d.Plan(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	req.CorrelationID = ""
	_, bare, _ := d.Plan(context.Background(), req)
	if spec.CorrelationID != "CHG-2041" || spec.IntentDigest != bare.IntentDigest {
		t.Fatalf("spec %+v, digest without the id %s", spec, bare.IntentDigest)
	}
}

func TestSpecRefusesLongCorrelationID(t *testing.T) {
	t.Parallel()
	d, _, _ := deliveryFixture(t, "alice", []string{"system:authenticated"}, nil)
	req := delivery.Request{Namespace: "prod", Stage: "payments-prod", To: dlB, CorrelationID: strings.Repeat("x", 129)}
	_, _, err := d.Plan(context.Background(), req)
	wantErrContaining(t, err, "at most 128 printable ASCII")
}

// TestDeliveryApplyRepoFollowsTheApplier: the client reads versions from the
// repository the Stage's applier fetches, as the promoter does, so a plan on
// an Argo CD or HelmRelease Stage reads the same artifacts.
func TestDeliveryApplyRepoFollowsTheApplier(t *testing.T) {
	t.Parallel()
	app := obj("argoproj.io/v1alpha1", "Application", "prod", "payments-app", map[string]any{
		"spec": map[string]any{"source": map[string]any{"repoURL": "oci://reg.example/apps/payments-argo"}},
	})
	hr := func(name string, chartRef map[string]any) *unstructured.Unstructured {
		return obj("helm.toolkit.fluxcd.io/v2", "HelmRelease", "prod", name, map[string]any{"spec": map[string]any{"chartRef": chartRef}})
	}
	chart := obj("source.toolkit.fluxcd.io/v1", "OCIRepository", "prod", "payments-chart", map[string]any{
		"spec": map[string]any{"url": "oci://reg.example/charts/payments", "insecure": true},
	})
	d, _, _ := deliveryFixture(t, "alice", nil, nil, app, chart,
		hr("payments", map[string]any{"kind": "OCIRepository", "name": "payments-chart"}),
		hr("lost", map[string]any{"kind": "OCIRepository", "name": "gone"}),
		hr("foreign", map[string]any{"kind": "OCIRepository", "name": "payments-chart", "namespace": "tenant-b"}),
		hr("bucket", map[string]any{"kind": "Bucket", "name": "payments-chart"}))
	ctx := context.Background()
	stage := func(kind, name string) *delivery.StageObject {
		s := &delivery.StageObject{}
		s.Metadata.Namespace, s.Spec.ApplyRef = "prod", delivery.ApplyRef{Kind: kind, Name: name}
		return s
	}
	if repo, hosts, err := d.applyRepo(ctx, stage(delivery.ApplierArgoCD, "payments-app")); err != nil || repo != "reg.example/apps/payments-argo" || hosts != nil {
		t.Errorf("Application: %q %v %v", repo, hosts, err)
	}
	if repo, hosts, err := d.applyRepo(ctx, stage(delivery.ApplierHelmRelease, "payments")); err != nil || repo != "reg.example/charts/payments" || len(hosts) != 1 || hosts[0] != "reg.example" {
		t.Errorf("HelmRelease: %q %v %v", repo, hosts, err)
	}
	for name, want := range map[string]string{
		"missing app": "reading the apply Application", "missing": "reading the apply HelmRelease", "lost": "reading the apply OCIRepository gone",
		"foreign": "names no OCIRepository in the Stage namespace", "bucket": "names no OCIRepository in the Stage namespace",
	} {
		kind := delivery.ApplierHelmRelease
		if name == "missing app" {
			kind = delivery.ApplierArgoCD
		}
		_, _, err := d.applyRepo(ctx, stage(kind, name))
		wantErrContaining(t, err, want)
	}
}

// TestDeliveryPlanPlaceIsTheClusterRead: a client plans where claims render
// on the cluster it reads, by its kube-system uid; it tells no hub and no
// producer inventory, saying the promoter reads it, and with no cluster
// client it tells nothing.
func TestDeliveryPlanPlaceIsTheClusterRead(t *testing.T) {
	d, _, _ := deliveryFixture(t, "alice", nil, nil, obj("v1", "Namespace", "", "kube-system", nil))
	if got := (planSources{d: d}).Place(t.Context()); got.Cluster != "uid-kube-system" || got.Hub != "" || got.Producers != nil || got.Unread != unreadByClient {
		t.Fatalf("got %+v", got)
	}
	if got := (planSources{d: &Delivery{}}).Place(t.Context()); got.Cluster != "" {
		t.Fatalf("no cluster client: got %+v", got)
	}
}

// TestDeliveryPlanPlaceReadsTheServersClusterID: a caller whose token may
// not read kube-system (an agent bound in one namespace) plans on the uid
// the server reads, the one the promoter binds into the plan digest; a
// server that cannot read it leaves the caller's read.
func TestDeliveryPlanPlaceReadsTheServersClusterID(t *testing.T) {
	d, _, _ := deliveryFixture(t, "agent", nil, nil)
	d.ClusterID = func(context.Context) (string, bool) { return "uid-server", true }
	if got := (planSources{d: d}).Place(t.Context()); got.Cluster != "uid-server" {
		t.Fatalf("got %+v", got)
	}
	d, _, _ = deliveryFixture(t, "alice", nil, nil, obj("v1", "Namespace", "", "kube-system", nil))
	d.ClusterID = func(context.Context) (string, bool) { return "", false }
	if got := (planSources{d: d}).Place(t.Context()); got.Cluster != "uid-kube-system" {
		t.Fatalf("server read none: got %+v", got)
	}
}

// TestDeliveryPlanPlaceReadsTheStagesCluster: the cluster the Stage's
// promoter publishes in its status comes first, before the server's read
// and the caller's; a Stage whose status names none leaves them.
func TestDeliveryPlanPlaceReadsTheStagesCluster(t *testing.T) {
	d, _, _ := deliveryFixture(t, "agent", nil, nil, obj("v1", "Namespace", "", "kube-system", nil))
	d.ClusterID = func(context.Context) (string, bool) { return "uid-server", true }
	var stage delivery.StageObject
	stage.Status.Cluster.ID = "uid-promoter"
	if got := (planSources{d: d, stage: &stage}).Place(t.Context()); got.Cluster != "uid-promoter" {
		t.Fatalf("got %+v", got)
	}
	if got := (planSources{d: d, stage: &delivery.StageObject{}}).Place(t.Context()); got.Cluster != "uid-server" {
		t.Fatalf("no status cluster: got %+v", got)
	}
}

// TestDeliveryDay2ParamsAreTheRequests: a day-2 operation takes the
// parameters its request names, and break-glass elevates only in the
// Stage's namespace unless the request names one.
func TestDeliveryDay2ParamsAreTheRequests(t *testing.T) {
	t.Parallel()
	d, _, _ := deliveryFixture(t, "alice", nil, nil)
	stage := &delivery.StageObject{}
	stage.Metadata.Namespace = "prod"
	p, err := d.params(context.Background(), delivery.Request{}, stage, delivery.OperationType{ID: delivery.TypeBreakGlass})
	if err != nil || p.Namespace != "prod" {
		t.Fatalf("break-glass with no params: %+v %v", p, err)
	}
	p, err = d.params(context.Background(), delivery.Request{Params: &delivery.Params{Namespace: "shop"}}, stage, delivery.OperationType{ID: delivery.TypeBreakGlass})
	if err != nil || p.Namespace != "shop" {
		t.Fatalf("break-glass naming a namespace: %+v %v", p, err)
	}
	if p, err = d.params(context.Background(), delivery.Request{Params: &delivery.Params{Key: "stuck"}}, stage, delivery.OperationType{ID: delivery.TypeRestart}); err != nil || p.Key != "stuck" {
		t.Fatalf("restart: %+v %v", p, err)
	}
}

// TestDeliveryWritesTheClusterRefusesAreTyped (sec-c p12 fixL): a create or
// delete of an Operation, or a list, the API server refuses (RBAC, admission) is a
// definite ClusterRefused naming the reason, never CallFailed, and the
// server's message, which names the identity it judged, is its cause, so a
// remote caller reads the reason and fixed words for the rest.
func TestDeliveryWritesTheClusterRefusesAreTyped(t *testing.T) {
	t.Parallel()
	d, _ := proposeFixture(t)
	gr := schema.GroupResource{Group: DeliveryGroup, Resource: "operations"}
	denied := apierrors.NewForbidden(gr, "x", errors.New(`User "system:serviceaccount:agents:a" cannot create resource "operations"`))
	cl := d.Dynamic.(*dynamicfake.FakeDynamicClient)
	cl.PrependReactor("create", "operations", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, denied })
	cl.PrependReactor("delete", "operations", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, denied })
	cl.PrependReactor("list", "stages", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, denied })
	_, err := d.createOperation(context.Background(), "prod", "x", "", nil, delivery.OperationSpec{Type: delivery.TypePromote})
	_, lerr := d.Stages(context.Background(), "finance")
	for name, err := range map[string]error{"create": err, "cancel": d.Cancel(context.Background(), "prod", "x"), "list": lerr} {
		r, ok := refusal.Of(err)
		if !ok || r.Code != refusal.ClusterRefused || !strings.Contains(r.Message, "forbidden") {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if s := r.Served().Message; strings.Contains(s, "agents:a") || !strings.Contains(s, "forbidden") {
			t.Errorf("%s: a remote caller reads %q", name, s)
		}
		if !strings.Contains(err.Error(), "agents:a") {
			t.Errorf("%s: the person running Pacto reads no cause: %v", name, err)
		}
		if api := apierrors.APIStatus(nil); !errors.As(err, &api) || api.Status().Code != 403 {
			t.Errorf("%s: a server answers no 403: %v", name, err)
		}
	}
}
