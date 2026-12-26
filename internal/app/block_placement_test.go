package app

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"
	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/signing"
)

// TestPlacementPlanReturnsTheLimitsAsCode: a placement is checked against
// the platform map the caller read; a namespace target's plan renders the
// namespace, quota and default deny its environment's limits set, judged
// against the target cluster's OpenAPI when it is read and unchecked
// otherwise; with no map the environment is unknown.
func TestPlacementPlanReturnsTheLimitsAsCode(t *testing.T) {
	m := &block.PlatformMap{Environments: []block.MapEnvironment{
		{Name: "staging", Limits: &block.EnvLimits{DefaultDeny: true}},
		{Name: "preview", Limits: &block.EnvLimits{Offering: map[string]any{"cpu": "2"}}}, {Name: "dev"}},
		Ladders: []block.MapLadder{{Name: "web", Path: []string{"dev", "staging"}}}}
	k := NewService(nil, nil).BlockKernel()
	plan := func(bc BlockCaller, values map[string]any) (block.Plan, error) {
		return k.PlanChange(WithBlockCaller(t.Context(), bc), block.Change{Kind: block.KindPlacement, Name: "staging-team-a", Edit: &block.Edit{Values: values}})
	}
	ns := map[string]any{"environment": "staging", "target": map[string]any{"cluster": "team-a", "namespace": "team-a-staging"}}
	if _, err := plan(BlockCaller{}, ns); codeOf(err) != refusal.NotFound {
		t.Fatalf("no map: %v", err)
	}
	p, err := plan(BlockCaller{Map: m}, ns)
	p.Notes = otherNotes(p)
	if err != nil || len(p.Render) != 3 || p.Render[1]["kind"] != "NetworkPolicy" || p.Render[2]["kind"] != "NetworkPolicy" || len(p.Notes) != 1 || p.Notes[0].Code != refusal.LimitsUnchecked ||
		len(p.NeedsPerson) == 0 {
		t.Fatalf("%+v %v", p, err)
	}
	served := func(context.Context, string) ([]byte, error) {
		return []byte(`{"components": {"schemas": {"np": {"type": "object", "x-kubernetes-group-version-kind": [{"group": "networking.k8s.io", "version": "v1", "kind": "NetworkPolicy"}]},` +
			`"ns": {"type": "object", "x-kubernetes-group-version-kind": [{"group": "", "version": "v1", "kind": "Namespace"}]}}}}`), nil
	}
	if p, err = plan(BlockCaller{Map: m, OpenAPI: served}, ns); err != nil || len(otherNotes(p)) != 0 {
		t.Fatalf("read: %+v %v", p.Notes, err)
	}
}

// TestPlacementPlanTargets: a system namespace is refused; an environment
// offering target's limits go to that offering's schema, and a target with
// no namespace renders nothing.
func TestPlacementPlanTargets(t *testing.T) {
	m := &block.PlatformMap{Environments: []block.MapEnvironment{
		{Name: "staging"}, {Name: "preview", Limits: &block.EnvLimits{Offering: map[string]any{"cpu": "2"}}}, {Name: "dev"}},
		Ladders: []block.MapLadder{{Name: "web", Path: []string{"dev", "staging"}}}}
	k := NewService(nil, nil).BlockKernel()
	plan := func(values map[string]any) (block.Plan, error) {
		return k.PlanChange(WithBlockCaller(t.Context(), BlockCaller{Map: m}), block.Change{Kind: block.KindPlacement, Name: "p", Edit: &block.Edit{Values: values}})
	}
	if _, err := plan(map[string]any{"environment": "staging", "target": map[string]any{"region": "eu"}}); codeOf(err) != refusal.ParameterNotDeclared {
		t.Fatalf("a field the document does not declare: %v", err)
	}
	_, err := plan(map[string]any{"environment": "staging", "target": map[string]any{"cluster": "team-a", "namespace": "kube-system"}})
	if codeOf(err) != refusal.NamespaceNotOwned {
		t.Fatalf("system namespace: %v", err)
	}
	vc := "reg.io/acme/vcluster@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	p, err := plan(map[string]any{"environment": "dev", "target": map[string]any{"offering": vc}})
	if err != nil || p.Render != nil {
		t.Fatalf("an offering target with no limits: %+v %v", p, err)
	}
	if p, _ = plan(map[string]any{"environment": "preview", "target": map[string]any{"offering": vc}}); len(p.Refusals) == 0 {
		t.Fatalf("the offering's limits are judged against its schema, unread here: %+v", p)
	}
	if p, err = plan(map[string]any{"environment": "dev", "target": map[string]any{"cluster": "team-a"}}); err != nil || p.Render != nil {
		t.Fatalf("a whole-cluster target writes no namespace: %+v %v", p, err)
	}
}

// TestPlacementPlanReportsDrift: with the target cluster read, each object
// the placement carries is missing, differs or same; unread, or a read
// that fails, the drift is unknown, never none.
func TestPlacementPlanReportsDrift(t *testing.T) {
	m := &block.PlatformMap{Environments: []block.MapEnvironment{{Name: "staging", Limits: &block.EnvLimits{DefaultDeny: true}}, {Name: "dev"}},
		Ladders: []block.MapLadder{{Name: "web", Path: []string{"dev", "staging"}}}}
	values := map[string]any{"environment": "staging", "target": map[string]any{"cluster": "team-a", "namespace": "team-a-staging"}}
	pl, _ := block.ParsePlacement(values)
	objs := block.EnvironmentObjects("p", *m, pl)
	plan := func(dyn dynamic.Interface) *ObjectsDrift {
		t.Helper()
		p, err := NewService(nil, nil).BlockKernel().PlanChange(WithBlockCaller(t.Context(), BlockCaller{Map: m, Objects: dyn}),
			block.Change{Kind: block.KindPlacement, Name: "p", Edit: &block.Edit{Values: values}})
		if err != nil {
			t.Fatal(err)
		}
		return p.Detail.(DocumentPlan).Objects
	}
	if d := plan(nil); d == nil || d.Objects != nil || d.Unknown == "" {
		t.Fatalf("unread: %+v", d)
	}
	ns := &unstructured.Unstructured{Object: objs[0]}
	np := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "networking.k8s.io/v1", "kind": "NetworkPolicy",
		"metadata": map[string]any{"name": "pacto-staging", "namespace": "team-a-staging", "labels": objs[1]["metadata"].(map[string]any)["labels"]},
		"spec":     map[string]any{"podSelector": map[string]any{}, "policyTypes": []any{"Egress"}}}}
	dyn := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme(), ns, np)
	d := plan(dyn)
	if d == nil || len(d.Objects) != 3 || d.Objects[0].State != "same" || d.Objects[1].State != "differs" || d.Objects[2].State != "missing" {
		t.Fatalf("read: %+v", d)
	}
	if d := plan(dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())); d.Objects[0].State != "missing" {
		t.Fatalf("none created: %+v", d)
	}
	ns.SetLabels(map[string]string{"other": "x"})
	if d := plan(dynamicfake.NewSimpleDynamicClient(runtime.NewScheme(), ns)); d.Objects[0].State != "differs" {
		t.Fatalf("labels moved: %+v", d)
	}
	failing := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())
	failing.PrependReactor("get", "namespaces", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, errors.New("forbidden") })
	if d := plan(failing); d.Objects != nil || !strings.Contains(d.Unknown, "forbidden") {
		t.Fatalf("unreadable: %+v", d)
	}
}

// TestPlacementPlanChecksTheIngressClass: an environment's ingress class is
// one the target cluster serves (NotFound otherwise); unread, or a read
// that fails, leaves it unchecked, never passed.
func TestPlacementPlanChecksTheIngressClass(t *testing.T) {
	m := &block.PlatformMap{Environments: []block.MapEnvironment{{Name: "staging", Limits: &block.EnvLimits{IngressClassName: "nginx"}}},
		Ladders: []block.MapLadder{{Name: "web", Path: []string{"staging"}}}}
	plan := func(dyn dynamic.Interface) block.Plan {
		t.Helper()
		p, _ := NewService(nil, nil).BlockKernel().PlanChange(WithBlockCaller(t.Context(), BlockCaller{Map: m, Objects: dyn}),
			block.Change{Kind: block.KindPlacement, Name: "p", Edit: &block.Edit{Values: map[string]any{"environment": "staging", "target": map[string]any{"cluster": "team-a"}}}})
		p.Notes = otherNotes(p)
		return p
	}
	unchecked := func(p block.Plan) bool {
		return len(p.Notes) == 1 && p.Notes[0].Code == refusal.LimitsUnchecked && p.Notes[0].Path == "environments.staging.limits.ingressClassName"
	}
	if p := plan(nil); !unchecked(p) || len(p.Refusals) != 0 {
		t.Fatalf("unread: %+v", p)
	}
	if p := plan(dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())); len(p.Refusals) != 1 || p.Refusals[0].Code != refusal.NotFound {
		t.Fatalf("not served: %+v", p.Refusals)
	}
	nginx := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "networking.k8s.io/v1", "kind": "IngressClass", "metadata": map[string]any{"name": "nginx"}}}
	if p := plan(dynamicfake.NewSimpleDynamicClient(runtime.NewScheme(), nginx)); len(p.Refusals) != 0 || len(p.Notes) != 0 {
		t.Fatalf("served: %+v %+v", p.Refusals, p.Notes)
	}
	failing := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())
	failing.PrependReactor("get", "ingressclasses", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, errors.New("forbidden") })
	if p := plan(failing); !unchecked(p) || !strings.Contains(p.Notes[0].Message, "forbidden") {
		t.Fatalf("unreadable: %+v", p)
	}
}

// TestPlacementPublishSignedForThePromoter: a person publishes a placement
// as the next <name>-<n> of <registry>/pacto-placements; an agent, a
// placement with no name and an unreadable newest declaration publish
// nothing.
func TestPlacementPublishSignedForThePromoter(t *testing.T) {
	e := newSettingsEnv(t)
	m := &block.PlatformMap{Environments: []block.MapEnvironment{{Name: "staging"}}, Ladders: []block.MapLadder{{Name: "web", Path: []string{"staging"}}}}
	k := e.svc.BlockKernel()
	publish := func(bc BlockCaller, name string) (block.Ref, error) {
		t.Helper()
		bc.Map = m
		ctx := WithBlockCaller(t.Context(), bc)
		p, err := k.PlanChange(ctx, block.Change{Kind: block.KindPlacement, Name: name, Registry: e.registry,
			Edit: &block.Edit{Values: map[string]any{"environment": "staging", "target": map[string]any{"cluster": "team-a", "namespace": "team-a-staging"}}}})
		if err != nil {
			return block.Ref{}, err
		}
		return k.Publish(ctx, p, block.Approval{OnBehalfOf: "dana"})
	}
	if r, err := publish(e.person, "staging-team-a"); err != nil || r.Version != "staging-team-a-1" || r.Repo != e.registry+"/"+oci.PlacementsRepository {
		t.Fatalf("%+v %v", r, err)
	}
	if r, err := publish(e.person, "staging-team-a"); err != nil || r.Version != "staging-team-a-2" {
		t.Fatalf("the next one: %+v %v", r, err)
	}
	if _, err := publish(e.agent, "staging-team-b"); codeOf(err) != refusal.SettingNeedsPerson {
		t.Fatalf("an agent: %v", err)
	}
	if _, err := publish(e.person, ""); codeOf(err) != refusal.ArgumentInvalid {
		t.Fatalf("no name: %v", err)
	}
	ctx := WithBlockCaller(t.Context(), BlockCaller{Map: m})
	stale, _ := k.PlanChange(ctx, block.Change{Kind: block.KindPlacement, Name: "p", Edit: &block.Edit{Values: map[string]any{"environment": "staging", "target": map[string]any{"cluster": "team-a"}}}})
	stale.IntentDigest = "sha256:moved"
	if _, err := (placementPlanner{documentPlanner{block.KindPlacement}, e.svc}).Publish(ctx, stale, block.Approval{}); codeOf(err) != refusal.PlanStale {
		t.Fatalf("stale: %v", err)
	}
	e.svc.sys.refusalRepo = func(string) (*remote.Repository, error) { return nil, errors.New("no credentials") }
	if _, err := publish(e.person, "staging-team-a"); codeOf(err) != refusal.RegistryUnreadable {
		t.Fatalf("unreadable: %v", err)
	}
}

// TestPlacementDeletePublishesTheEmptyDeclaration: removing where an
// environment runs is refused (EnvironmentInUse) while the platform map
// still lists the environment, and unknown with no map read; once the map
// drops it, a person publishes the empty declaration as the placement's
// next <name>-<n>, which the promoter reads as no placement.
func TestPlacementDeletePublishesTheEmptyDeclaration(t *testing.T) {
	e := newSettingsEnv(t)
	k := e.svc.BlockKernel()
	on := &block.PlatformMap{Environments: []block.MapEnvironment{{Name: "staging"}}, Ladders: []block.MapLadder{{Name: "web", Path: []string{"staging"}}}}
	bc := e.person
	bc.Map = on
	ctx := WithBlockCaller(t.Context(), bc)
	p, err := k.PlanChange(ctx, block.Change{Kind: block.KindPlacement, Name: "staging-team-a", Registry: e.registry,
		Edit: &block.Edit{Values: map[string]any{"environment": "staging", "target": map[string]any{"cluster": "team-a"}}}})
	if err == nil {
		_, err = k.Publish(ctx, p, block.Approval{})
	}
	if err != nil {
		t.Fatal(err)
	}
	del := block.Change{Kind: block.KindPlacement, Name: "staging-team-a", Registry: e.registry, Action: block.ActionDelete}
	if _, err := k.PlanChange(ctx, del); codeOf(err) != refusal.EnvironmentInUse || !strings.Contains(err.Error(), "staging-team-a") {
		t.Fatalf("in use: %v", err)
	}
	if _, err := k.PlanChange(WithBlockCaller(t.Context(), e.person), del); codeOf(err) != refusal.EnvironmentInUse || !strings.Contains(err.Error(), "platform map was not read") {
		t.Fatalf("no map: %v", err)
	}
	bc.Map = &block.PlatformMap{}
	ctx = WithBlockCaller(t.Context(), bc)
	never := del
	never.Name = "never-published"
	if p, _ := k.PlanChange(ctx, never); len(p.Refusals) == 0 || p.Refusals[0].Code != refusal.NotFound || p.IntentDigest != "" {
		t.Fatalf("never published: %+v", p)
	}
	p, err = k.PlanChange(ctx, del)
	if err != nil || p.IntentDigest == "" || len(p.Declarations) != 0 {
		t.Fatalf("plan: %+v %v", p, err)
	}
	if r, err := k.Publish(ctx, p, block.Approval{}); err != nil || r.Version != "staging-team-a-2" {
		t.Fatalf("publish: %+v %v", r, err)
	}
}

// placementPublished plans c and publishes the plan, failing t on either.
func placementPublished(t *testing.T, ctx context.Context, k *block.Kernel, c block.Change) {
	t.Helper()
	p, err := k.PlanChange(ctx, c)
	if err == nil {
		_, err = k.Publish(ctx, p, block.Approval{})
	}
	if err != nil {
		t.Fatal(err)
	}
}

// TestPlacementListReadsEachNewestDeclaration: listing placements answers
// each placement's newest declaration by name, a page at a time, so an
// edit starts from its environment offering target; a removed placement
// is not listed.
func TestPlacementListReadsEachNewestDeclaration(t *testing.T) {
	e := newSettingsEnv(t)
	k := e.svc.BlockKernel()
	m := &block.PlatformMap{Environments: []block.MapEnvironment{{Name: "preview"}, {Name: "staging"}}, Ladders: []block.MapLadder{{Name: "web", Path: []string{"staging", "preview"}}}}
	bc := e.person
	bc.Map = m
	ctx := WithBlockCaller(t.Context(), bc)
	off := "reg.io/offerings/vcluster@sha256:" + strings.Repeat("a", 64)
	for _, c := range []block.Change{
		{Name: "staging", Edit: &block.Edit{Values: map[string]any{"environment": "staging", "target": map[string]any{"cluster": "team-a"}}}},
		{Name: "preview", Edit: &block.Edit{Values: map[string]any{"environment": "preview", "target": map[string]any{"cluster": "team-a"}}}},
		{Name: "preview", Edit: &block.Edit{Values: map[string]any{"environment": "preview", "target": map[string]any{"offering": off}}}},
	} {
		c.Kind, c.Registry = block.KindPlacement, e.registry
		placementPublished(t, ctx, k, c)
	}
	page, err := k.List(ctx, block.ListQuery{Kind: block.KindPlacement, Registry: e.registry, Limit: 1})
	if err != nil || len(page.Blocks) != 1 || page.Blocks[0].Name != "preview" || page.Blocks[0].Version != "preview-2" || page.Next != "1" ||
		!strings.Contains(string(page.Blocks[0].Files["placement.yaml"]), off) {
		t.Fatalf("%+v %v", page, err)
	}
	if page, err = k.List(ctx, block.ListQuery{Kind: block.KindPlacement, Registry: e.registry, Cursor: page.Next}); err != nil || len(page.Blocks) != 1 || page.Blocks[0].Name != "staging" {
		t.Fatalf("%+v %v", page, err)
	}
	bc.Map = &block.PlatformMap{Environments: m.Environments[1:], Ladders: []block.MapLadder{{Name: "web", Path: []string{"staging"}}}}
	ctx = WithBlockCaller(t.Context(), bc)
	placementPublished(t, ctx, k, block.Change{Kind: block.KindPlacement, Name: "preview", Registry: e.registry, Action: block.ActionDelete})
	if page, err = k.List(ctx, block.ListQuery{Kind: block.KindPlacement, Registry: e.registry}); err != nil || len(page.Blocks) != 1 || page.Blocks[0].Name != "staging" {
		t.Fatalf("removed: %+v %v", page, err)
	}
	if _, err = k.List(ctx, block.ListQuery{Kind: block.KindPlacement, Registry: e.registry, Cursor: "9"}); codeOf(err) != refusal.ArgumentInvalid {
		t.Fatalf("a cursor past the list: %v", err)
	}
}

// TestPlacementListNeedsARegistry: a placement listing with no registry is
// NoRegistry.
func TestPlacementListNeedsARegistry(t *testing.T) {
	e := newSettingsEnv(t)
	if _, err := e.svc.BlockKernel().List(WithBlockCaller(t.Context(), e.person), block.ListQuery{Kind: block.KindPlacement}); codeOf(err) != refusal.NoRegistry {
		t.Fatalf("no registry: %v", err)
	}
}

// TestPlacementDeleteInUse: removing a placement whose environment the
// platform map still lists is EnvironmentInUse; with the environment gone
// from the map, or no map read, the in-use answer moves on.
func TestPlacementDeleteInUse(t *testing.T) {
	e := newSettingsEnv(t)
	listed := &block.PlatformMap{Environments: []block.MapEnvironment{{Name: "staging"}}, Ladders: []block.MapLadder{{Name: "web", Path: []string{"staging"}}}}
	if _, _, err := e.svc.writeDeclaration(t.Context(), signing.Keyed(newKeypair(t), ""), placementStore(e.registry, "staging-team-a"), "",
		delivery.SettingsDeclaration{Values: "environment: staging\n"}); err != nil {
		t.Fatal(err)
	}
	del := block.Change{Kind: block.KindPlacement, Name: "staging-team-a", Registry: e.registry, Action: block.ActionDelete}
	k := e.svc.BlockKernel()
	ctx := WithBlockCaller(t.Context(), BlockCaller{Map: listed})
	if _, err := k.PlanChange(ctx, del); codeOf(err) != refusal.EnvironmentInUse || !strings.Contains(err.Error(), "environments.staging") {
		t.Fatalf("listed: %v", err)
	}
	if _, err := k.PlanChange(WithBlockCaller(t.Context(), BlockCaller{}), del); codeOf(err) != refusal.EnvironmentInUse || !strings.Contains(err.Error(), "could not be read") {
		t.Fatalf("no map: %v", err)
	}
	uses, err := e.svc.placementUses(WithBlockCaller(t.Context(), BlockCaller{Map: &block.PlatformMap{}}), block.Ref{Repo: e.registry + "/staging-team-a"})
	if err != nil || len(uses) != 0 {
		t.Fatalf("dropped from the map: %v %v", uses, err)
	}
}

// TestPlacementPlanAdoptsAHandPushedPolicy: a placement policy pushed by
// hand at the tag placement is named by the plan with its digest
// (PLACEMENT_HAND_WRITTEN); a document whose adopts names that digest says
// publishing adopts it; a policy not read is said too, and no delivery
// client says nothing.
func TestPlacementPlanAdoptsAHandPushedPolicy(t *testing.T) {
	reg := provenanceTestRegistry(t)
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	d := signPlacement(t, reg, key, delivery.PlacementRule{Name: "all", Environments: []string{"*"}, Namespace: "{service}-{environment}"})
	hub := func(policy, signers string) *Delivery {
		pubs, _ := json.Marshal(delivery.PublisherConfig{Policy: policy, PolicySigners: signers})
		cm := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "v1", "kind": "ConfigMap",
			"metadata": map[string]any{"namespace": delivery.PolicyNamespace, "name": delivery.PolicyConfigMap},
			"data":     map[string]any{delivery.PublishersKey: string(pubs)}}}
		return &Delivery{Dynamic: dynamicfake.NewSimpleDynamicClient(runtime.NewScheme(), cm), PolicyNamespace: delivery.PolicyNamespace}
	}
	m := &block.PlatformMap{Environments: []block.MapEnvironment{{Name: "dev"}}, Ladders: []block.MapLadder{{Name: "web", Path: []string{"dev"}}}}
	k := NewService(nil, nil).BlockKernel()
	notes := func(dc *Delivery, adopts string) []block.Note {
		t.Helper()
		values := map[string]any{"environment": "dev", "target": map[string]any{"cluster": "team-a"}}
		if adopts != "" {
			values["adopts"] = adopts
		}
		p, err := k.PlanChange(WithBlockCaller(t.Context(), BlockCaller{Map: m, Delivery: dc}), block.Change{Kind: block.KindPlacement, Name: "dev-team-a", Edit: &block.Edit{Values: values}})
		if err != nil {
			t.Fatal(err)
		}
		return otherNotes(p)
	}
	signed := hub(reg.host+"/policy:v1", policySigners(t, pub))
	if n := notes(signed, ""); len(n) != 1 || n[0].Code != refusal.PlacementHandWritten || n[0].Next != "set adopts: "+d+" to adopt it into this block" {
		t.Fatalf("not adopted: %+v", n)
	}
	if n := notes(signed, d); len(n) != 1 || !strings.HasPrefix(n[0].Message, "publishing adopts the placement policy "+d) {
		t.Fatalf("adopted: %+v", n)
	}
	if n := notes(hub("127.0.0.1:1/policy:v1", ""), ""); len(n) != 1 || !strings.Contains(n[0].Message, "was not read") {
		t.Fatalf("unread: %+v", n)
	}
	if n := notes(nil, ""); len(n) != 0 {
		t.Fatalf("no hub: %+v", n)
	}
}
