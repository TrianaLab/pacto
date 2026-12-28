package main

import (
	"context"
	"errors"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// The Connect flow plans a data source on the tab: a host outside the demo's
// allowed hosts is refused with its code, an allowed one plans and Publish
// says nobody signs.
func TestDemoSourcePlanner(t *testing.T) {
	k := demoBlockKernel(nil, nil)
	plan := func(url string) (block.Plan, error) {
		return k.PlanChange(context.Background(), block.Change{Kind: block.KindSource, Name: "argocd",
			Edit: &block.Edit{Values: map[string]any{"type": "backstage", "url": url}}})
	}
	var r *refusal.Refusal
	if _, err := plan("https://catalog.evil.example"); !errors.As(err, &r) || r.Code != refusal.HostNotAllowed {
		t.Fatalf("a host outside the allowed hosts: %v, want HostNotAllowed", err)
	}
	p, err := plan("https://catalog.acme.example")
	if err != nil || p.IntentDigest == "" {
		t.Fatalf("an allowed host: %v, digest %q", err, p.IntentDigest)
	}
	if _, err := (demoSourcePlanner{}).Publish(context.Background(), p, block.Approval{}); !errors.As(err, &r) || r.Code != refusal.PersonSigningUnavailable {
		t.Fatalf("publish: %v, want PersonSigningUnavailable", err)
	}
}

// TestDemoSourcePlannerJudgesTheTabsInstances (R15-forms): the demo plans a
// source against the instances the tab lists, as an installation plans
// against its own: a new connection under a held name is NameTaken, a
// second applier on a scope another holds is ApplierOverlap, and the plan's
// scopes answer names the holder and the first free scope.
func TestDemoSourcePlannerJudgesTheTabsInstances(t *testing.T) {
	k := demoBlockKernel(nil, nil)
	plan := func(name string, values map[string]any, q *block.ScopeQuery) (block.Plan, *refusal.Refusal) {
		p, err := k.PlanChange(context.Background(), block.Change{Kind: block.KindSource, Name: name, Action: block.ActionCreate, Scopes: q, Edit: &block.Edit{Values: values}})
		var r *refusal.Refusal
		errors.As(err, &r)
		return p, r
	}
	if _, r := plan("registry-acme", map[string]any{"type": "registry", "ref": "ghcr.io/acme/more"}, nil); r == nil || r.Code != refusal.NameTaken || r.Path != "name" {
		t.Fatalf("a held name: %+v, want NameTaken", r)
	}
	flux := map[string]any{"type": "flux", "cluster": demoHubName, "namespace": "*"}
	p, r := plan("flux", flux, &block.ScopeQuery{Clusters: []string{demoHubName, "eu-prod"}, Namespaces: []string{"*", "payments", "shop"}})
	if r == nil || r.Code != refusal.ApplierOverlap {
		t.Fatalf("a scope argocd-payments holds: %+v, want ApplierOverlap", r)
	}
	// R16-08: the free scope offered is a free namespace of the cluster shown, before every namespace of another
	d, _ := p.Detail.(block.SourceDetail)
	if d.Scopes == nil || len(d.Scopes.Held) != 2 || d.Scopes.Held[0].By != "argocd-payments" || d.Scopes.Free == nil || *d.Scopes.Free != (block.SourceScope{Cluster: demoHubName, Namespace: "shop"}) {
		t.Fatalf("the scopes: %+v", d.Scopes)
	}
}
