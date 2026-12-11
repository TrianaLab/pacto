package main

import (
	"context"
	"errors"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/refusal"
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
