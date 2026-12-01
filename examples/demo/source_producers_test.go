package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/dashboard"
)

func demoProducerListOf(t *testing.T) dashboard.ProducerList {
	t.Helper()
	l, err := demoProducerList(context.Background())
	if err != nil || len(l.Producers) != 2 || len(l.Offerings) != 1 || len(l.Offerings[0].Producers) != 2 {
		t.Fatalf("list = %+v, %v", l, err)
	}
	return l
}

// TestDemoProducersState: cloudnative-pg is installed on the hub only;
// provider-aws is missing on eu-prod, where postgresql's prod needs it.
func TestDemoProducersState(t *testing.T) {
	l := demoProducerListOf(t)
	cnpg, aws := l.Producers[0], l.Producers[1]
	if len(cnpg.Clusters) != 1 || cnpg.Clusters[0].State != "installed" || cnpg.Clusters[0].Identity != nil || !cnpg.Clusters[0].Needed {
		t.Errorf("cloudnative-pg = %+v", cnpg.Clusters)
	}
	eu := aws.Clusters[1]
	if eu.Member != "eu-prod" || eu.State != "missing" || eu.Code != "ProducerNotInstalled" || !eu.Needed ||
		!strings.Contains(eu.Next, "--detail install --cluster eu-prod") {
		t.Errorf("provider-aws on eu-prod = %+v", eu)
	}
	if !strings.HasPrefix(cnpg.Ref, "oci://demo.pacto.local/platform/producers/cloudnative-pg:0.23.0@sha256:") {
		t.Errorf("ref = %s", cnpg.Ref)
	}
}

// TestDemoProducersIdentity: provider-aws runs under one identity per member
// with a policy generated from postgresql's allowlist, and no credential.
func TestDemoProducersIdentity(t *testing.T) {
	l := demoProducerListOf(t)
	aws := l.Producers[1]
	for _, c := range aws.Clusters {
		if c.Identity == nil || !strings.Contains(c.Identity.Policy, "rds:CreateDBInstance") || len(c.Identity.Unknown) != 0 ||
			!strings.Contains(c.Identity.Check, "--attached-policy") {
			t.Errorf("identity on %s = %+v", c.Member, c.Identity)
		}
	}
	if aws.Clusters[0].Identity.Policy == aws.Clusters[1].Identity.Policy {
		t.Error("the policy names each member's account")
	}
	b, _ := json.Marshal(l)
	if strings.Contains(strings.ToLower(string(b)), "secretaccesskey") || strings.Contains(string(b), "https://") {
		t.Errorf("a credential or an unpinned https ref: %s", b)
	}
}

// TestDemoProducersPerEnvironment: postgresql names a producer per environment.
func TestDemoProducersPerEnvironment(t *testing.T) {
	l := demoProducerListOf(t)
	if o := l.Offerings[0]; o.Producers[0].Producer != l.Producers[0].Ref || o.Producers[1].Producer != l.Producers[1].Ref || o.RendersOn != "workload" {
		t.Errorf("postgresql = %+v", o)
	}
}
