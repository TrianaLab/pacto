package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	k8stesting "k8s.io/client-go/testing"

	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/detect"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

const envOfferingRef = "oci://reg.example/offerings/environment-vcluster:1.0.0@sha256:4b2a"

// envOfferingDir writes the vcluster environment offering bundle: it
// produces a cluster, and its target needs no ProviderConfig.
func envOfferingDir(t *testing.T) string {
	t.Helper()
	return envOfferingDirWith(t, `{"type":"object","additionalProperties":false,"properties":{
  "target":{"type":"string","enum":["in-cluster"],"default":"in-cluster","x-pacto-tier":"tunable"},
  "size":{"type":"integer","minimum":1,"maximum":10,"x-pacto-tier":"tunable"}}}`)
}

// envOfferingDirWith is the environment offering bundle with schema.
func envOfferingDirWith(t *testing.T, schema string) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"pacto.yaml": `pactoVersion: "2.6"
service:
  name: environment-vcluster
  version: 1.0.0
  offering: environment-vcluster
  summary: pacto-operator (member), flux, gateway, certificates
  owner: {team: team-platform}
capabilities:
  - {type: extension, ref: pacto.trianalab.io/cluster}
configurations:
  - {name: default, schema: schema.json, required: false}
`,
		"schema.json": schema,
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// envSnapshot is a fleet where payments' accepted revision declares
// preview pr-482 on the vcluster offering, also accepted.
func envSnapshot(values map[string]any, expires string) *fleet.FleetSnapshot {
	accepted := &fleet.BundleProvenance{Signature: fleet.BundleSignature{Status: fleet.SignatureVerified, Source: "rule", Signer: "ci@acme", SignerRepository: "https://github.com/acme/platform", SignerWorkflow: "https://github.com/acme/platform/.github/workflows/release.yml@refs/heads/main", SignerTrigger: "push", SignerRepositoryID: "491435723", SignerRepositoryOwnerID: "1001", SignerRef: "refs/heads/main"}}
	payments, vcluster := fleet.NewServiceKey("payments"), fleet.NewServiceKey("environment-vcluster")
	c := &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "payments", Version: "0.9.0", Owner: contract.Owner{Team: "team-payments"}},
		Environments: []contract.Environment{{Name: "pr-482", Lifetime: contract.EnvironmentTemporary, Expires: expires,
			Offering: &contract.EnvironmentOffering{Ref: envOfferingRef, Compatibility: "^1.0.0", Values: values}}}}
	return withSigners(&fleet.FleetSnapshot{Completeness: fleet.CompletenessComplete,
		Services: map[fleet.ServiceKey]*fleet.ServiceRecord{payments: {Key: payments, Name: "payments", Revisions: []fleet.RevisionKey{"p1", "p2"}}, vcluster: {Key: vcluster, Name: "environment-vcluster", Offering: "environment-vcluster", Revisions: []fleet.RevisionKey{"v1"}}},
		Revisions: map[fleet.RevisionKey]*fleet.ContractRevision{
			"p1": {Key: "p1", Service: "payments", ServiceKey: payments, Version: "0.9.0", ResolvedRef: "oci://reg.example/payments@sha256:p1", Digest: "sha256:p1", Contract: c, Provenance: accepted},
			"p2": {Key: "p2", Service: "payments", ServiceKey: payments, Version: "1.0.0", Digest: "sha256:p2", Contract: &contract.Contract{Service: contract.Service{Name: "payments", Version: "1.0.0"}}},
			"v1": {Key: "v1", Service: "environment-vcluster", ServiceKey: vcluster, Version: "1.0.0", ResolvedRef: "oci://reg.example/offerings/environment-vcluster@sha256:4b2a", Digest: "sha256:4b2a", Provenance: accepted,
				Contract: &contract.Contract{Service: contract.Service{Name: "environment-vcluster", Version: "1.0.0", Offering: "environment-vcluster"}}},
		}}, ciTeamOwnsAll())
}

// withSigners is snap, assembled by hand, judged under the installation
// signer policy p, as Build judges a snapshot it is given one for.
func withSigners(snap *fleet.FleetSnapshot, p *fleet.DeclarationSignerPolicy) *fleet.FleetSnapshot {
	out, err := fleet.Build(context.Background(), fleet.BuildOptions{DeclarationSigners: p})
	if err != nil {
		panic(err)
	}
	out.Services, out.Revisions, out.Completeness, out.Limitations, out.Sources = snap.Services, snap.Revisions, snap.Completeness, snap.Limitations, snap.Sources
	return out
}

// ciTeamOwnsAll is an installation signer policy whose owner policy gives
// every registry repository to team platform, whose CI publishes from the
// acme source repositories.
func ciTeamOwnsAll() *fleet.DeclarationSignerPolicy {
	return &fleet.DeclarationSignerPolicy{Teams: map[string][]fleet.TeamMember{},
		TeamRepositories:       map[string][]string{"platform": {"*/*", "*/*/*", "*/*/*/*"}},
		TeamSourceRepositories: map[string][]fleet.SourceRepository{"platform": {{Repository: "https://github.com/acme/pg", ID: "951199509", Ref: "refs/heads/main"}, {Repository: "https://github.com/acme/platform", ID: "491435723", Ref: "refs/heads/main"}}}, SourceOwnerID: "1001"}
}

const farFuture = "2099-01-01T00:00:00Z"

// envKernel is the service's kernel over the vcluster offering's registry.
func envKernel(t *testing.T) (*Service, *block.Kernel) {
	t.Helper()
	dir := envOfferingDir(t)
	s := NewService(&testutil.MockBundleStore{PullFn: func(context.Context, string) (*contract.Bundle, error) { return loadLocalBundle(dir) }}, nil)
	return s, s.BlockKernel()
}

// envCtx is a caller whose fleet view is snap, seen into seen.
func envCtx(t *testing.T, snap *fleet.FleetSnapshot, seen *BlockSeen, d *Delivery) context.Context {
	return WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Fleet: snap}, Seen: seen, Delivery: d})
}

// TestEnvironmentPlanIsBlockPlan: the kernel's plan of environment pr-482
// carries the intent digest of the Stage-less provision operation it
// proposes, and the plan proceeds with no person.
func TestEnvironmentPlanIsBlockPlan(t *testing.T) {
	_, k := envKernel(t)
	seen := &BlockSeen{}
	p, err := k.PlanChange(envCtx(t, envSnapshot(nil, farFuture), seen, nil), block.Change{Kind: block.KindEnvironmentOffering, Name: "pr-482"})
	if err != nil {
		t.Fatal(err)
	}
	ep := seen.Environment
	if ep == nil || p.IntentDigest == "" || p.IntentDigest != delivery.IntentDigest(ep.Spec, delivery.StageSpec{}) || ep.Spec.Stage != "" || ep.Spec.Environment != "pr-482" ||
		ep.Plan.Floor.Human || len(p.NeedsPerson) != 0 || ep.Owner.Service.Name != "payments" || ep.Target != "in-cluster (no ProviderConfig needed)" {
		t.Fatalf("%+v %+v", p, ep)
	}
	if len(p.Gates) != 4 || p.Gates[0].Gate != delivery.GateOffering || p.Gates[0].Verdict != string(delivery.Pass) {
		t.Fatalf("gates %+v", p.Gates)
	}
	again, _ := k.PlanChange(envCtx(t, envSnapshot(nil, farFuture), &BlockSeen{}, nil), block.Change{Kind: block.KindEnvironmentOffering, Name: "pr-482"})
	if again.IntentDigest != p.IntentDigest {
		t.Fatal("two plans of the same environment differ")
	}
}

// TestEnvironmentWhatIfHasNoIntent: values that differ from the
// declaration plan the change with no intent digest; the declared values
// plan the declaration.
func TestEnvironmentWhatIfHasNoIntent(t *testing.T) {
	_, k := envKernel(t)
	seen := &BlockSeen{}
	p, err := k.PlanChange(envCtx(t, envSnapshot(map[string]any{"size": 2}, farFuture), seen, nil),
		block.Change{Kind: block.KindEnvironmentOffering, Name: "pr-482", Edit: &block.Edit{Values: map[string]any{"size": 3}}})
	if err != nil || p.IntentDigest != "" || !seen.Environment.WhatIf {
		t.Fatalf("%+v %v", p, err)
	}
	p, err = k.PlanChange(envCtx(t, envSnapshot(map[string]any{"size": 2}, farFuture), &BlockSeen{}, nil),
		block.Change{Kind: block.KindEnvironmentOffering, Name: "pr-482", Edit: &block.Edit{Values: map[string]any{"size": 2}}})
	if err != nil || p.IntentDigest == "" {
		t.Fatalf("declared values: %+v %v", p, err)
	}
}

// TestEnvironmentValuesTypedNeverArgumentInvalid: a value outside the
// offering's parameters is its parameter code.
func TestEnvironmentValuesTypedNeverArgumentInvalid(t *testing.T) {
	_, k := envKernel(t)
	for values, code := range map[string]refusal.Code{"size": refusal.ParameterOutOfRange, "target": refusal.ParameterOutOfRange, "nope": refusal.ParameterNotDeclared} {
		v := map[string]any{values: 99}
		if values == "target" {
			v[values] = "elsewhere"
		}
		_, err := k.PlanChange(envCtx(t, envSnapshot(nil, farFuture), &BlockSeen{}, nil), block.Change{Kind: block.KindEnvironmentOffering, Name: "pr-482", Edit: &block.Edit{Values: v}})
		if r, ok := refusal.As(err); !ok || r.Code != code {
			t.Errorf("%s: %v", values, err)
		}
	}
}

// TestUnknownEnvironmentIsNotDeclared: an environment no accepted revision
// declares is EnvironmentNotDeclared; with no fleet and no registry the
// plan names the registry it needs.
func TestUnknownEnvironmentIsNotDeclared(t *testing.T) {
	s, k := envKernel(t)
	_, err := k.PlanChange(envCtx(t, envSnapshot(nil, farFuture), &BlockSeen{}, nil), block.Change{Kind: block.KindEnvironmentOffering, Name: "pr-9"})
	// its next step is a service plan any server serves, never the local-only pacto_edit (unified audit U21)
	if r, ok := refusal.As(err); !ok || r.Code != refusal.EnvironmentNotDeclared || !strings.HasPrefix(r.MCP, `pacto_block_plan {"kind":"service"`) || strings.Contains(r.Message, "pacto_edit") {
		t.Fatalf("%v", err)
	}
	if _, err := s.planEnvironment(t.Context(), block.Change{Kind: block.KindEnvironmentOffering, Name: "pr-9"}); err == nil || !strings.Contains(err.Error(), "--registry") {
		t.Fatalf("%v", err)
	}
}

// TestEnvironmentPlanUnknownsAndReports: a fleet read in part, or a
// report that names the environment's resource, leaves whether it exists
// unknown, so a person decides; an unreadable offering is unknown too.
func TestEnvironmentPlanUnknownsAndReports(t *testing.T) {
	s, _ := envKernel(t)
	partial := envSnapshot(nil, farFuture)
	partial.Completeness, partial.Limitations = fleet.CompletenessPartial, []fleet.Limitation{{Code: "SOURCE_UNAVAILABLE", Message: "oci down"}}
	reported := envSnapshot(nil, farFuture)
	reported.Provisioning = []fleet.ProvisioningRecord{{Verified: true, ExternalRef: "XEnvironment pacto-env-pr-482/" + delivery.ResourceName("", "pr-482", "environment", "pr-482")}}
	for name, snap := range map[string]*fleet.FleetSnapshot{"partial": partial, "reported": reported} {
		ep, err := s.planEnvironment(envCtx(t, snap, &BlockSeen{}, nil), block.Change{Name: "pr-482"})
		if err != nil || !ep.Plan.Floor.Human || len(ep.Reasons) == 0 {
			t.Errorf("%s: %+v %v", name, ep, err)
		}
	}
	broken := NewService(&testutil.MockBundleStore{PullFn: func(context.Context, string) (*contract.Bundle, error) { return nil, errors.New("down") }}, nil)
	ep, err := broken.planEnvironment(envCtx(t, envSnapshot(nil, farFuture), &BlockSeen{}, nil), block.Change{Name: "pr-482"})
	if err != nil || !ep.Plan.Floor.Human || ep.Target != "in-cluster (no ProviderConfig needed)" && ep.Target != "none (no ProviderConfig needed)" {
		t.Fatalf("%+v %v", ep, err)
	}
}

// TestEnvironmentPublishProposesStagelessOperation: publishing proposes one
// Operation with no Stage, labelled with the environment and bound to the
// plan's intent, as the caller; with no cluster, or a plan that moved, it
// proposes nothing.
func TestEnvironmentPublishProposesStagelessOperation(t *testing.T) {
	_, k := envKernel(t)
	d, c, _ := deliveryFixture(t, "dana", nil, nil)
	ctx := envCtx(t, envSnapshot(nil, farFuture), &BlockSeen{}, d)
	p, err := k.PlanChange(ctx, block.Change{Kind: block.KindEnvironmentOffering, Name: "pr-482"})
	if err != nil {
		t.Fatal(err)
	}
	ref, err := k.Publish(ctx, p, block.Approval{})
	if err != nil || !strings.HasPrefix(ref.Repo, "operations/"+delivery.PolicyNamespace+"/") {
		t.Fatalf("%+v %v", ref, err)
	}
	ops, _ := c.Resource(gvrOperations).Namespace(delivery.PolicyNamespace).List(t.Context(), metav1.ListOptions{})
	if len(ops.Items) != 1 {
		t.Fatalf("%d operations", len(ops.Items))
	}
	op := ops.Items[0]
	spec, _ := op.Object["spec"].(map[string]any)
	if spec["stage"] != nil || spec["environment"] != "pr-482" || spec["intentDigest"] != p.IntentDigest || op.GetLabels()[delivery.EnvironmentOperationLabel] != "pr-482" {
		t.Fatalf("%+v", op.Object)
	}
	if _, err := k.Publish(envCtx(t, envSnapshot(nil, farFuture), &BlockSeen{}, nil), p, block.Approval{}); err == nil {
		t.Fatal("no cluster: published")
	}
	moved := p
	moved.IntentDigest = "sha256:moved"
	if _, err := (environmentPlanner{NewService(nil, nil)}).Publish(ctx, moved, block.Approval{}); err == nil {
		t.Fatal("a plan that moved: published")
	}
	if _, err := (environmentPlanner{NewService(nil, nil)}).Publish(envCtx(t, &fleet.FleetSnapshot{Completeness: fleet.CompletenessComplete}, &BlockSeen{}, d), p, block.Approval{}); err == nil {
		t.Fatal("an undeclared environment: published")
	}
	whatIf := p
	whatIf.Change.Edit = &block.Edit{Values: map[string]any{"size": 5}}
	if _, err := (environmentPlanner{NewService(&testutil.MockBundleStore{PullFn: func(context.Context, string) (*contract.Bundle, error) {
		return loadLocalBundle(envOfferingDir(t))
	}}, nil)}).Publish(ctx, whatIf, block.Approval{}); err == nil || !strings.Contains(err.Error(), "what-if") {
		t.Fatalf("what-if: %v", err)
	}
}

// TestEnvironmentPlanReadsTargetsPolicyAndPerson: a marked target names its
// ProviderConfig state and, outside the unattended targets, needs a
// person; an unpinned offering needs one with its code; an agent's plan
// for a person carries the person; a cluster whose caller cannot be read
// plans with the default policy.
func TestEnvironmentPlanReadsTargetsPolicyAndPerson(t *testing.T) {
	dir := envOfferingDirWith(t, `{"type":"object","additionalProperties":false,"properties":{
  "target":{"type":"string","enum":["prod-eu"],"default":"prod-eu","x-pacto-tier":"tunable",
    "x-pacto-provider-config":{"apiVersion":"aws.upbound.io/v1beta1","kind":"ProviderConfig"}}}}`)
	s := NewService(&testutil.MockBundleStore{PullFn: func(context.Context, string) (*contract.Bundle, error) { return loadLocalBundle(dir) }}, nil)
	d, c, _ := deliveryFixture(t, "dana", nil, nil)
	c.PrependReactor("create", "selfsubjectreviews", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, errors.New("down") })
	ep, err := s.planEnvironment(envCtx(t, envSnapshot(nil, farFuture), &BlockSeen{}, d), block.Change{Name: "pr-482", OnBehalfOf: "dana"})
	if err != nil || !ep.Plan.Floor.Human || ep.Target != "prod-eu (ProviderConfig prod-eu, aws.upbound.io/v1beta1: unknown)" || ep.Spec.OnBehalfOf.User != "dana" {
		t.Fatalf("%+v %v", ep, err)
	}
	snap := envSnapshot(nil, farFuture)
	snap.Revisions["p1"].Contract.Environments[0].Offering.Ref = "oci://reg.example/offerings/environment-vcluster:1.0.0"
	_, k := envKernel(t)
	p, _ := k.PlanChange(envCtx(t, snap, &BlockSeen{}, nil), block.Change{Kind: block.KindEnvironmentOffering, Name: "pr-482"})
	if len(p.NeedsPerson) != 1 || p.NeedsPerson[0] != refusal.OfferingRefNotPinned || len(p.Notes) == 0 {
		t.Fatalf("%+v", p)
	}
	empty := &fleet.FleetSnapshot{Completeness: fleet.CompletenessPartial, Limitations: []fleet.Limitation{{Code: "SOURCE_UNAVAILABLE", Message: "oci down"}}}
	if ep, err := s.planEnvironment(envCtx(t, empty, &BlockSeen{}, nil), block.Change{Name: "pr-482"}); err != nil || ep.Target != "" || ep.Owner != nil {
		t.Fatalf("nothing read: %+v %v", ep, err)
	}
	what, err := s.planEnvironment(envCtx(t, envSnapshot(nil, farFuture), &BlockSeen{}, nil), block.Change{Name: "pr-482", Edit: &block.Edit{Values: map[string]any{}}})
	if err != nil || what.Target == "" {
		t.Fatalf("%+v %v", what, err)
	}
}

// TestEnvironmentFleetReadsDetected: the registry alone builds the fleet,
// and the detection judges the targets: a malformed one is refused, so it
// is read.
func TestEnvironmentFleetReadsDetected(t *testing.T) {
	s := NewService(&testutil.MockBundleStore{}, nil)
	if _, err := s.environmentFleet(t.Context(), "reg.example/acme", ""); err != nil && strings.Contains(err.Error(), "--registry") {
		t.Fatal(err)
	}
	if _, err := s.environmentFleet(t.Context(), "reg.example/acme", "k8s:no-name"); err == nil {
		t.Fatal("a malformed --detected was not read")
	}
}

// TestEnvironmentFleetOptionsJudgeAsTheHub: the plan reads the services of
// the organization index beside the offerings, and with a hub client judges
// each signature under the installation's trust and trusted root.
func TestEnvironmentFleetOptionsJudgeAsTheHub(t *testing.T) {
	o := environmentFleetOptions(nil, "oci://reg.example/acme/", "k8s:ns/d")
	if o.ReadIndex != "reg.example/acme/pacto-index" || len(o.Discover) != 1 || o.Discover[0] != "reg.example/acme" || o.Detected != "k8s:ns/d" || o.Provenance != nil {
		t.Fatalf("options without a hub: %+v", o)
	}
	o = environmentFleetOptions(&Delivery{TrustedRoot: "root.json"}, "reg.example/acme", "")
	if o.Provenance == nil || o.Provenance.Trust == nil || o.Provenance.TrustedRoot != "root.json" {
		t.Fatalf("a hub client judges no signature: %+v", o.Provenance)
	}
}

// TestProposeEnvironmentRefusesAgentForNobody: an agent's environment
// operation names the person it acts for; one that names nobody is
// refused before it reaches the cluster, and a caller the apiserver
// cannot name proposes nothing.
func TestProposeEnvironmentRefusesAgentForNobody(t *testing.T) {
	d, _, _ := deliveryFixture(t, agentUser, nil, nil)
	spec := delivery.OperationSpec{Type: delivery.TypeProvision, Environment: "pr-482", Facet: delivery.FacetProvision}
	var who *PrincipalError
	if _, err := d.ProposeEnvironment(t.Context(), spec); !errors.As(err, &who) || who.Code != refusal.NoPrincipal {
		t.Fatalf("%v", err)
	}
	spec.OnBehalfOf = &delivery.Principal{User: "dana"} // SEC-C2-AGENT-02: an agent grant that reaches only dev proposes no pr-482 operation
	if _, err := d.ProposeEnvironment(block.WithAgentEnvironments(t.Context(), []string{"dev"}), spec); func() bool { r, ok := refusal.As(err); return !ok || r.Code != refusal.NotPermitted }() {
		t.Fatalf("outside the grant's environments: %v", err)
	}
	spec.OnBehalfOf = nil
	broken, c, _ := deliveryFixture(t, "dana", nil, nil)
	c.PrependReactor("create", "selfsubjectreviews", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, errors.New("down") })
	if _, err := broken.ProposeEnvironment(t.Context(), spec); err == nil {
		t.Fatal("proposed with no caller")
	}
}

// TestTargetLineStatesAndAgentPublish: a target the fleet judged prints its
// state, and an agent publishing for nobody proposes nothing.
func TestTargetLineStatesAndAgentPublish(t *testing.T) {
	params := map[string]any{"properties": map[string]any{"target": map[string]any{"enum": []any{"prod-eu"}, "default": "prod-eu",
		"x-pacto-provider-config": map[string]any{"apiVersion": "aws.upbound.io/v1beta1", "kind": "ProviderConfig"}}}}
	in := delivery.EnvironmentInput{Declarations: []delivery.EnvironmentDeclaration{{}}, Offering: delivery.EnvironmentOfferingRevision{Block: block.Block{Params: params}},
		Targets: &fleet.OfferingTargets{Items: []fleet.EnvironmentTarget{{Parameter: "x"}, {Parameter: "target", Name: "prod-eu", State: fleet.TargetAvailable}}}}
	if got := targetLine(in); got != "prod-eu (ProviderConfig prod-eu, aws.upbound.io/v1beta1: available)" {
		t.Fatal(got)
	}
	_, k := envKernel(t)
	d, _, _ := deliveryFixture(t, agentUser, nil, nil)
	ctx := envCtx(t, envSnapshot(nil, farFuture), &BlockSeen{}, d)
	p, err := k.PlanChange(ctx, block.Change{Kind: block.KindEnvironmentOffering, Name: "pr-482"})
	if err != nil {
		t.Fatal(err)
	}
	var who *PrincipalError
	if _, err := k.Publish(ctx, p, block.Approval{Agent: true, OnBehalfOf: "dana"}); !errors.As(err, &who) {
		t.Fatalf("%v", err)
	}
}

// TestEnvironmentRefusedAtScopeNamespace: an installation that advertises
// scope namespace (or the older hardened) runs no promoter, so the plan is
// EnvironmentNeedsPlatform with its next step; at scope cluster it plans.
func TestEnvironmentRefusedAtScopeNamespace(t *testing.T) {
	_, k := envKernel(t)
	for profile, refused := range map[string]bool{"platform,namespace": true, "hardened,idp": true, "platform": false} {
		b, _ := json.Marshal(detect.Result{SchemaVersion: detect.SchemaVersion, AsOf: time.Now(), Cluster: "c1",
			Installation: &detect.Installation{Profile: strings.Split(profile, ","), Registry: "r"}})
		file := filepath.Join(t.TempDir(), "detected.json")
		if err := os.WriteFile(file, b, 0o600); err != nil {
			t.Fatal(err)
		}
		ctx := WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Fleet: envSnapshot(nil, farFuture), Detected: file}, Seen: &BlockSeen{}})
		_, err := k.PlanChange(ctx, block.Change{Kind: block.KindEnvironmentOffering, Name: "pr-482"})
		r, ok := refusal.As(err)
		switch {
		case refused && (!ok || r.Code != refusal.EnvironmentNeedsPlatform || !strings.Contains(r.CLI, "need profile platform")):
			t.Errorf("%s: %v", profile, err)
		case !refused && err != nil:
			t.Errorf("%s: %v", profile, err)
		}
	}
}

// TestEnvironmentExistenceIgnoresOwnerClaims: an owner claim of another
// service the owner rule could not check leaves the read partial, yet says
// nothing of whether pr-482 exists, so the plan still creates it with no
// person; a source the read lost still makes it Unknown.
func TestEnvironmentExistenceIgnoresOwnerClaims(t *testing.T) {
	s, _ := envKernel(t)
	owner := envSnapshot(nil, farFuture)
	owner.Completeness, owner.Limitations = fleet.CompletenessPartial, []fleet.Limitation{
		{Code: fleet.LimitationContributionSuperseded, Source: "fleet", Message: "superseded"},
		{Code: fleet.LimitationOwnerDeclarationUnverified, Source: "fleet", Message: "agent-sandbox-gvisor: 1 registry revision(s) set an owner the owner rule could not check"},
		{Code: fleet.LimitationOwnerDeclarationRefused, Source: "fleet", Message: "refused"}}
	ep, err := s.planEnvironment(envCtx(t, owner, &BlockSeen{}, nil), block.Change{Name: "pr-482"})
	if err != nil || ep.Plan.Floor.Human || ep.Plan.Provision == nil || len(ep.Plan.Provision.Changes) != 1 ||
		ep.Plan.Provision.Changes[0].Action != delivery.ProvisionCreate || len(ep.Plan.Provision.Unknown) != 0 {
		t.Fatalf("an unrelated owner claim: %+v %v", ep, err)
	}
	lost := envSnapshot(nil, farFuture)
	lost.Completeness, lost.Sources = fleet.CompletenessPartial, []fleet.SourceState{{ID: "registry", Status: fleet.SourceUnavailable}}
	lost.Limitations = append(slices.Clone(owner.Limitations), fleet.Limitation{Code: fleet.LimitationSourceUnavailable, Source: "registry", Message: "source registry is unavailable"})
	ep, err = s.planEnvironment(envCtx(t, lost, &BlockSeen{}, nil), block.Change{Name: "pr-482"})
	if err != nil || !ep.Plan.Floor.Human || len(ep.Plan.Provision.Changes) != 0 || len(ep.Plan.Provision.Unknown) != 1 ||
		!strings.Contains(ep.Plan.Provision.Unknown[0], "source registry is unavailable") {
		t.Fatalf("an unread registry: %+v %v", ep, err)
	}
}

// TestReadGapNamesOnlyWhatMakesItPartial: the gap is the first limitation
// that makes the read partial, never a descriptive one sorted before it;
// a read partial only for what the caller may not see has none, and one
// partial for no stated reason names its completeness. An owner claim is
// a gap of the read, never of an environment's existence.
func TestReadGapNamesOnlyWhatMakesItPartial(t *testing.T) {
	down := []fleet.SourceState{{ID: "registry", Status: fleet.SourceUnavailable}}
	superseded := fleet.Limitation{Code: fleet.LimitationContributionSuperseded, Source: "fleet", Message: "superseded"}
	lost := fleet.Limitation{Code: fleet.LimitationSourceUnavailable, Source: "registry", Message: "registry down"}
	owner := fleet.Limitation{Code: fleet.LimitationOwnerDeclarationUnverified, Source: "fleet", Message: "owner unchecked"}
	hidden := fleet.Limitation{Code: fleet.LimitationHiddenByPermissions, Message: "hidden"}
	for name, c := range map[string]struct {
		snap      fleet.FleetSnapshot
		read, env string
	}{
		"complete":    {fleet.FleetSnapshot{Completeness: fleet.CompletenessComplete, Limitations: []fleet.Limitation{superseded}}, "", ""},
		"source":      {fleet.FleetSnapshot{Completeness: fleet.CompletenessPartial, Sources: down, Limitations: []fleet.Limitation{superseded, lost}}, "registry down", "registry down"},
		"owner":       {fleet.FleetSnapshot{Completeness: fleet.CompletenessPartial, Limitations: []fleet.Limitation{superseded, owner}}, "", ""},
		"hidden":      {fleet.FleetSnapshot{Completeness: fleet.CompletenessPartial, Limitations: []fleet.Limitation{hidden, superseded}}, "", ""},
		"unexplained": {fleet.FleetSnapshot{Completeness: fleet.CompletenessPartial, Limitations: []fleet.Limitation{superseded}}, "partial", "partial"},
		"unset":       {fleet.FleetSnapshot{}, "unknown", "unknown"},
	} {
		if got, env := fleet.ReadGap(&c.snap), fleet.EnvironmentGap(&c.snap); got != c.read || env != c.env {
			t.Errorf("%s: read %q environment %q, want %q %q", name, got, env, c.read, c.env)
		}
	}
}

// TestEnvironmentRefusedPlanNeverProposes: a plan the re-plan at publish
// refuses proposes nothing, even under the reviewed intent digest; a plan
// that could not tell whether the environment exists judged no parameter,
// so its parameters gate is Unknown and a person approves it.
func TestEnvironmentRefusedPlanNeverProposes(t *testing.T) {
	_, k := envKernel(t)
	d, c, _ := deliveryFixture(t, "dana", nil, nil)
	ctx := envCtx(t, envSnapshot(nil, farFuture), &BlockSeen{}, d)
	p, err := k.PlanChange(ctx, block.Change{Kind: block.KindEnvironmentOffering, Name: "pr-482"})
	if err != nil {
		t.Fatal(err)
	}
	dir := envOfferingDir(t)
	body, _ := os.ReadFile(filepath.Join(dir, "pacto.yaml"))
	notCluster := strings.Replace(string(body), "  - {type: extension, ref: pacto.trianalab.io/cluster}\n", "", 1)
	if err := os.WriteFile(filepath.Join(dir, "pacto.yaml"), []byte(strings.Replace(notCluster, "capabilities:\n", "", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	refusing := environmentPlanner{NewService(&testutil.MockBundleStore{PullFn: func(context.Context, string) (*contract.Bundle, error) { return loadLocalBundle(dir) }}, nil)}
	var r *refusal.Refusal
	if _, err := refusing.Publish(ctx, p, block.Approval{}); !errors.As(err, &r) || r.Code != refusal.EnvironmentOfferingNotCluster {
		t.Fatalf("a refused plan: %v", err)
	}
	if ops, _ := c.Resource(gvrOperations).Namespace(delivery.PolicyNamespace).List(t.Context(), metav1.ListOptions{}); len(ops.Items) != 0 {
		t.Fatalf("a refused plan proposed %d operations", len(ops.Items))
	}
	partial := envSnapshot(nil, farFuture)
	partial.Completeness, partial.Sources = fleet.CompletenessPartial, []fleet.SourceState{{ID: "registry", Status: fleet.SourceUnavailable}}
	partial.Limitations = []fleet.Limitation{{Code: fleet.LimitationSourceUnavailable, Source: "registry", Message: "registry down"}}
	held, err := k.PlanChange(envCtx(t, partial, &BlockSeen{}, d), block.Change{Kind: block.KindEnvironmentOffering, Name: "pr-482"})
	if err != nil || len(held.Notes) == 0 || !slices.ContainsFunc(held.Gates, func(g block.GateResult) bool {
		return g.Gate == delivery.GateParameters && g.Verdict == string(delivery.Unknown)
	}) {
		t.Fatalf("an unread environment: %+v %v", held, err)
	}
}

// TestEnvironmentOfferingSignatureIsItsRepositorys: the environment gate
// takes the offering's signature check only from a revision read at the
// repository the environment pins, never from the same digest read at
// another repository, where it was judged as another service (attack: a
// bundle team B's rule accepted at reg.example/b/b-cluster is pushed again
// where the environment pins it).
func TestEnvironmentOfferingSignatureIsItsRepositorys(t *testing.T) {
	_, k := envKernel(t)
	snap := envSnapshot(nil, farFuture)
	snap.Revisions["v1"].ResolvedRef = "oci://reg.example/b/b-cluster@sha256:4b2a"
	p, err := k.PlanChange(envCtx(t, snap, &BlockSeen{}, nil), block.Change{Kind: block.KindEnvironmentOffering, Name: "pr-482"})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Gates) == 0 || p.Gates[0].Gate != delivery.GateOffering || p.Gates[0].Verdict == string(delivery.Pass) {
		t.Fatalf("gates %+v", p.Gates)
	}
}
