package main

import (
	"time"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// The seeded half of the demo's refunds story: where payments-api and its
// consumers run and who calls whom. Two production clusters, each one
// Kubernetes source and one trace source. In prod-eu payments-api 4.2.0,
// checkout-api 2.7.1 and support-portal 1.4.0 run and the traces show both
// consumers calling payments-api. In prod-us ledger-sync 2.3.0 runs and the
// trace collector cannot be reached, so the cluster reads unavailable, the
// answer is partial and ledger-sync's verdict stays unknown, never safe.

// The kube-system UIDs of the story's clusters.
const (
	storyEUClusterID = "3d7a1f52-8c4e-4b09-a6d2-5e1f0c9b7a48"
	storyUSClusterID = "8b2e6c19-4f7a-4d3e-9c51-0a6d2f8e4b73"
)

// storySources are the story's cluster and trace sources over src. Each
// workload runs in a namespace named after it, which the hub never uses, so
// every 3-part target href still names one target.
func storySources(src *EmbedSource) []fleet.Source {
	eu := &fleet.Cluster{ID: storyEUClusterID, Name: "eu-central", NameSource: fleet.ClusterNameFromContext}
	us := &fleet.Cluster{ID: storyUSClusterID, Name: "us-east", NameSource: fleet.ClusterNameFromContext}
	seen := demoNow().Add(-3 * time.Minute)
	target := func(svc, version string) fleet.RawTarget {
		digest := demoDigest(src, svc, version)
		at := demoNow().Add(-10 * time.Minute)
		return fleet.RawTarget{Scope: svc, Kind: "Deployment", Name: svc, Service: svc, Digest: digest,
			ResolvedRef: demoRegistry + svc + "@" + digest, Compliance: fleet.StatusCompliant,
			Coverage: &fleet.Coverage{Evaluated: 3, Required: 3}, EvidenceAt: &at, ReconciledAt: &at,
			Labels: map[string]string{"env": story.Prod, "app.kubernetes.io/name": svc, "delivery.pacto.trianalab.io/environment": story.Prod}}
	}
	return []fleet.Source{
		fleet.NewMemorySource("k8s-prod-eu", fleet.SourceKindKubernetes, &fleet.Collection{Cluster: eu, Targets: []fleet.RawTarget{
			target("payments-api", "4.2.0"), target("checkout-api", "2.7.1"), target("support-portal", "1.4.0")}}),
		fleet.NewMemorySource("otel-prod-eu", fleet.SourceKindTraces, &fleet.Collection{Cluster: eu, Observed: []fleet.ObservedEdge{
			{From: "checkout-api", To: "payments-api", Count: 412, FirstSeen: demoNow().Add(-24 * time.Hour), LastSeen: seen},
			{From: "support-portal", To: "payments-api", Count: 37, FirstSeen: demoNow().Add(-24 * time.Hour), LastSeen: seen}}}),
		fleet.NewMemorySource("k8s-prod-us", fleet.SourceKindKubernetes, &fleet.Collection{Cluster: us, Targets: []fleet.RawTarget{
			target("ledger-sync", "2.3.0")}}),
		fleet.NewMemorySource("otel-prod-us", fleet.SourceKindTraces, &fleet.Collection{State: &fleet.SourceState{
			Status: fleet.SourceUnavailable, Cluster: us,
			Error: &fleet.SourceError{Code: fleet.LimitationSourceUnavailable, Message: "the trace collector in us-east is unreachable"}}}),
	}
}
