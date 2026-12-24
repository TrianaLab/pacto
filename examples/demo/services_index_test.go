package main

import (
	"context"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
)

// TestDemoServiceListReadsTheFleet (R11-04, RC06): the services the block
// list names are the ones Resolve reads, the fleet's published bundles
// included, each once at its newest version, so a declare or a call never
// refuses a service whose page shows a published contract.
func TestDemoServiceListReadsTheFleet(t *testing.T) {
	_, byRef, err := buildDemoFleet(bundlesFS(t), mustPartners(t))
	if err != nil {
		t.Fatal(err)
	}
	r := tabBlocks{fleet: embedBlocks(byRef)}
	page, err := r.List(context.Background(), block.ListQuery{Kind: block.KindService})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]string{}
	for _, b := range page.Blocks {
		if _, dup := seen[b.Name]; dup {
			t.Errorf("%s listed twice", b.Name)
		}
		seen[b.Name] = b.Version
		if _, err := r.Resolve(context.Background(), b.Ref); err != nil {
			t.Errorf("listed %s does not resolve: %v", b.Ref, err)
		}
	}
	if seen["payments-service"] == "" {
		t.Fatalf("payments-service is not listed: %v", seen)
	}
}
