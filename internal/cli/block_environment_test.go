package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"

	"github.com/trianalab/pacto/v5/internal/app"
	pactomcp "github.com/trianalab/pacto/v5/internal/mcp"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/detect"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// previewPlan is the plan of preview pr-482 on the vcluster offering, as
// the environment planner answers it.
func previewPlan() *app.EnvironmentPlan {
	return &app.EnvironmentPlan{Name: "pr-482",
		Owner: &delivery.EnvironmentDeclaration{Name: "pr-482", Source: delivery.DeclaredByContract, Service: &delivery.ServiceRef{Name: "payments"}, Version: "0.9.0",
			Lifetime: "temporary", Expires: "2026-11-30T18:00Z", Owner: "team-payments"},
		Offering: &contract.Contract{Service: contract.Service{Name: "environment-vcluster", Version: "1.0.0", Offering: "environment-vcluster",
			Summary: "pacto-operator (member), flux, gateway, certificates"}},
		Target: "in-cluster (no ProviderConfig needed)",
		Plan: delivery.Plan{Provision: &delivery.ProvisionPlan{Changes: []delivery.ProvisionChange{{Action: delivery.ProvisionCreate, Offering: "environment-vcluster",
			OfferingDigest: "sha256:4b2a7c9e", DeletionPolicy: delivery.DeletionOrphan}}},
			Verdicts: []delivery.Verdict{{Gate: delivery.GateOffering, Result: delivery.Pass}, {Gate: delivery.GateParameters, Result: delivery.Pass},
				{Gate: delivery.GateImpact, Result: delivery.Pass}, {Gate: delivery.GateDestructive, Result: delivery.Pass}}}}
}

// TestDeliveryPlanEnvironmentUX: pacto block plan environment-offering/pr-482
// prints the lines of the issue's first block.
func TestDeliveryPlanEnvironmentUX(t *testing.T) {
	var buf bytes.Buffer
	printPlanEnvironment(&buf, previewPlan())
	want := `operation   provision Environment pr-482 (offering environment-vcluster@1.0.0 sha256:4b2a...)
declared    by payments 0.9.0 (lifetime temporary, owner team-payments)
produces    cluster pr-482  identity: kubeconfig secret pacto-env-pr-482/pr-482-kubeconfig + OIDC issuer
target      in-cluster (no ProviderConfig needed)
baseline    pacto-operator (member), flux, gateway, certificates
join        automatic when ready, linked to Environment pr-482 and offering revision 1.0.0
gates       pacto.offering Pass; pacto.parameters Pass; pacto.impact Pass; pacto.destructive Pass
approval    none (temporary, non-production)
expires     2026-11-30T18:00Z, then retired (stateful resources: deletionPolicy Orphan)
`
	if buf.String() != want {
		t.Fatalf("got\n%s\nwant\n%s", buf.String(), want)
	}
}

// TestDeliveryPlanEnvironmentRefusal: a refused plan prints each refusal
// and its next step, as the issue's second block.
func TestDeliveryPlanEnvironmentRefusal(t *testing.T) {
	ep := previewPlan()
	ep.Refusals = []refusal.Refusal{*refusal.New(refusal.ProviderConfigMissing, "environments[eu-prod]",
		"offering environment-cloud needs ProviderConfig 'prod-eu' (aws.upbound.io/v1beta1), which does not exist").
		WithCLI("ask a platform admin to create ProviderConfig 'prod-eu' with federated identity (see docs: environment compositions)")}
	var buf bytes.Buffer
	printPlanEnvironment(&buf, ep)
	want := `refused     ProviderConfigMissing: Offering environment-cloud needs ProviderConfig 'prod-eu' (aws.upbound.io/v1beta1), which does not exist.
next        ask a platform admin to create ProviderConfig 'prod-eu' with federated identity (see docs: environment compositions)
`
	if buf.String() != want {
		t.Fatalf("got\n%s", buf.String())
	}
}

// TestDeliveryPlanEnvironmentPersonAndWhatIf: a plan a person decides
// names why; a what-if says it has no intent; a retire joins nothing; an
// environment as declared plans no operation.
func TestDeliveryPlanEnvironmentPersonAndWhatIf(t *testing.T) {
	ep := previewPlan()
	ep.Plan.Floor.Human, ep.Reasons, ep.WhatIf = true, []string{"target prod-eu is not listed in platform.environments.unattendedTargets"}, true
	ep.Owner.Service = nil
	ep.Plan.Provision.Changes[0].Action = delivery.ProvisionDelete
	var buf bytes.Buffer
	printPlanEnvironment(&buf, ep)
	out := buf.String()
	for _, want := range []string{"operation   retire Environment", "declared    by the installation ladder", "approval    a person: target prod-eu", "what-if     "} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	if strings.Contains(out, "join") {
		t.Errorf("a retire joins nothing:\n%s", out)
	}
	ep = previewPlan()
	ep.Plan.Provision.Changes, ep.Offering = nil, nil
	buf.Reset()
	printPlanEnvironment(&buf, ep)
	if !strings.HasPrefix(buf.String(), "operation   none: environment pr-482 is as declared\ngates") {
		t.Fatal(buf.String())
	}
	ep = previewPlan()
	ep.Offering, ep.Target, ep.Owner.Expires, ep.Plan.Provision.Changes[0].OfferingDigest = nil, "", "", ""
	buf.Reset()
	printPlanEnvironment(&buf, ep)
	if strings.Contains(buf.String(), "target") || strings.Contains(buf.String(), "expires") || !strings.Contains(buf.String(), "(offering environment-vcluster)") {
		t.Fatal(buf.String())
	}
	cmd := &cobra.Command{}
	cmd.SetOut(&buf)
	buf.Reset()
	if err := printBlockPlan(cmd, viper.New(), "text", block.Plan{Kind: block.KindEnvironmentOffering}, &app.BlockSeen{Environment: previewPlan()}, refusal.Next{}, nil); err != nil ||
		!strings.HasPrefix(buf.String(), "operation   provision") {
		t.Fatal(buf.String())
	}
}

// TestEnvironmentValuesNeedNoBlock: an environment's values fill the
// offering its declaration names, so they need no --block.
func TestEnvironmentValuesNeedNoBlock(t *testing.T) {
	a := blockArgs{valuesJSON: `{"size":3}`}
	c, err := a.change("environment-offering/pr-482")
	if err != nil || c.Edit == nil || c.Edit.Values["size"] != float64(3) {
		t.Fatalf("%+v %v", c, err)
	}
	if _, err := a.change("service/orders"); err == nil {
		t.Fatal("values with no block on a service")
	}
}

// TestEnvironmentCallerCarriesDelivery: with a cluster, an environment's
// caller carries the delivery client its plan reads the policy with and
// its publish proposes through; other kinds carry none.
func TestEnvironmentCallerCarriesDelivery(t *testing.T) {
	old := initDynamic
	t.Cleanup(func() { initDynamic = old })
	initDynamic = func() (dynamic.Interface, error) { return dynamicfake.NewSimpleDynamicClient(runtime.NewScheme()), nil }
	svc := app.NewService(nil, nil)
	bc, err := blockCallerFor(t.Context(), svc, app.DeclareRequest{Registry: "reg.example"}, block.Change{Kind: block.KindEnvironmentOffering, Name: "pr-482"}, app.RunTrust{}, io.Discard)
	if err != nil || bc.Delivery == nil || bc.Delivery.PolicyNamespace != delivery.PolicyNamespace {
		t.Fatalf("%+v %v", bc, err)
	}
	if bc, _ := blockCallerFor(t.Context(), svc, app.DeclareRequest{Registry: "reg.example"}, block.Change{Kind: block.KindService}, app.RunTrust{}, io.Discard); bc.Delivery != nil {
		t.Fatal("a service caller carries delivery")
	}
}

// TestBlockPlanEnvironmentAtScopeNamespace: pacto block plan of an
// environment offering against an installation that advertises scope
// namespace answers EnvironmentNeedsPlatform and its next step, from the
// planner pacto_block_plan and POST /api/block/plan share.
func TestBlockPlanEnvironmentAtScopeNamespace(t *testing.T) {
	noKube(t)
	b, _ := json.Marshal(detect.Result{SchemaVersion: detect.SchemaVersion, AsOf: time.Now(), Cluster: "c1",
		Installation: &detect.Installation{Profile: []string{"platform", "namespace"}, Registry: "reg.example/acme"}})
	file := writeFile(t, "detected.json", string(b))
	out, stderr, err := runRoot(t, defaultDeps(), nil, "block", "plan", "environment-offering/pr-482", "--registry", "reg.example/acme", "--detected", file, "-o", "json")
	if err == nil || !strings.Contains(out, string(refusal.EnvironmentNeedsPlatform)) || !strings.Contains(out, "need profile platform") {
		t.Fatalf("%v\n%s%s", err, out, stderr)
	}
}

// TestCatalogCallerCarriesTheCluster: a catalog plan reads the cluster its
// legacy-Composition guard (D21) checks the composites of on every surface
// that plans it: pacto block plan and the local dashboard through
// blockCallerFor, and pacto_block_plan over stdio through mcpBlocks.
func TestCatalogCallerCarriesTheCluster(t *testing.T) {
	old := initDynamic
	t.Cleanup(func() { initDynamic = old })
	initDynamic = func() (dynamic.Interface, error) { return dynamicfake.NewSimpleDynamicClient(runtime.NewScheme()), nil }
	svc := app.NewService(nil, nil)
	c := block.Change{Kind: block.KindOffering, Registry: "reg.example", Start: &block.Start{Catalog: &block.Ref{Repo: "vendor.io/catalog", Version: "1.0.0"}}}
	bc, err := blockCallerFor(t.Context(), svc, app.DeclareRequest{Registry: c.Registry}, c, app.RunTrust{}, io.Discard)
	if err != nil || bc.Declare.Dynamic == nil {
		t.Fatalf("pacto block plan and the dashboard: %+v %v", bc.Declare, err)
	}
	ctx, err := mcpBlocks(newMCPCommand(svc, "v", defaultDeps()), svc, defaultDeps(), nil).Caller(t.Context(), c, block.Approval{Agent: true})
	if err != nil || app.BlockCallerOf(ctx).Declare.Dynamic == nil {
		t.Fatalf("pacto_block_plan over stdio: %+v %v", app.BlockCallerOf(ctx).Declare, err)
	}
}

// TestMCPBlocksLiveLeg: pacto_block_test's live leg over stdio reads the
// cluster the kubeconfig reaches, and a kubeconfig that reaches none is
// ClusterUnreachable.
func TestMCPBlocksLiveLeg(t *testing.T) {
	svc := app.NewService(nil, nil)
	d := defaultDeps()
	d.newDynamic = func() (dynamic.Interface, error) { return dynamicfake.NewSimpleDynamicClient(runtime.NewScheme()), nil }
	ctx, err := mcpBlocks(newMCPCommand(svc, "v", d), svc, d, nil).Live(t.Context())
	if err != nil || app.BlockCallerOf(ctx).LiveCluster == nil {
		t.Fatalf("%+v %v", app.BlockCallerOf(ctx), err)
	}
	d.newDynamic = func() (dynamic.Interface, error) { return nil, errors.New("no kubeconfig") }
	if _, err := mcpBlocks(newMCPCommand(svc, "v", d), svc, d, nil).Live(t.Context()); !isCode(err, refusal.ClusterUnreachable) || !strings.Contains(err.Error(), "no kubeconfig") {
		t.Fatal(err)
	}
}

// TestMCPSignKey: pacto mcp --sign-key signs an agent's drafts with that
// key and records them in no transparency log, on stdio alone: over HTTP
// every caller would sign with this process's key, so it is refused.
func TestMCPSignKey(t *testing.T) {
	old := initDynamic
	t.Cleanup(func() { initDynamic = old })
	initDynamic = func() (dynamic.Interface, error) { return dynamicfake.NewSimpleDynamicClient(runtime.NewScheme()), nil }
	svc := app.NewService(nil, nil)
	cmd := newMCPCommand(svc, "v", defaultDeps())
	if err := cmd.Flags().Set("sign-key", "agent.key"); err != nil {
		t.Fatal(err)
	}
	c := block.Change{Kind: block.KindOffering, Registry: "reg.example", Start: &block.Start{Catalog: &block.Ref{Repo: "vendor.io/catalog", Version: "1.0.0"}}}
	ctx, err := mcpBlocks(cmd, svc, defaultDeps(), nil).Caller(t.Context(), c, block.Approval{Agent: true})
	if s := app.BlockCallerOf(ctx).Accept.Signing; err != nil || s.Key != "agent.key" || s.RekorURL != "" {
		t.Fatalf("signing = %+v %v", s, err)
	}
	over := newMCPCommand(svc, "v", defaultDeps())
	over.SetArgs([]string{"--sign-key", "agent.key", "-t", "http"})
	over.SetOut(io.Discard)
	over.SetErr(io.Discard)
	if err := over.Execute(); !errors.Is(err, errSignKeyOverHTTP) {
		t.Fatalf("--sign-key over HTTP: %v", err)
	}
}

// TestMCPBlocksReadTheFleet: over stdio with the fleet a plan reads the
// fleet's snapshot, so an edit's impact and impactUnknown come from the one
// snapshot pacto_capabilities reports as fleet (cold test r15 C19); a fleet
// that fails to read leaves it nil, and so the impact unknown.
func TestMCPBlocksReadTheFleet(t *testing.T) {
	old := initDynamic
	t.Cleanup(func() { initDynamic = old })
	initDynamic = func() (dynamic.Interface, error) { return dynamicfake.NewSimpleDynamicClient(runtime.NewScheme()), nil }
	svc := app.NewService(nil, nil)
	snap := &fleet.FleetSnapshot{Completeness: fleet.CompletenessComplete}
	f := &pactomcp.FleetMode{Src: func(context.Context) (*fleet.Query, error) { return fleet.NewQuery(snap), nil }}
	c := block.Change{Kind: block.KindOffering, Registry: "reg.example", Start: &block.Start{Catalog: &block.Ref{Repo: "vendor.io/catalog", Version: "1.0.0"}}}
	ctx, err := mcpBlocks(newMCPCommand(svc, "v", defaultDeps()), svc, defaultDeps(), f).Caller(t.Context(), c, block.Approval{Agent: true})
	if err != nil || app.BlockCallerOf(ctx).Declare.Fleet == nil {
		t.Fatalf("with the fleet: %+v %v", app.BlockCallerOf(ctx).Declare.Fleet, err)
	}
	f.Src = func(context.Context) (*fleet.Query, error) { return nil, errors.New("unread") }
	ctx, err = mcpBlocks(newMCPCommand(svc, "v", defaultDeps()), svc, defaultDeps(), f).Caller(t.Context(), c, block.Approval{Agent: true})
	if err != nil || app.BlockCallerOf(ctx).Declare.Fleet != nil {
		t.Fatalf("an unread fleet: %+v %v", app.BlockCallerOf(ctx).Declare.Fleet, err)
	}
}
