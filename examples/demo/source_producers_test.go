package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// demoInstall is what installing the demo producer at i takes, read through
// the demo's kernel as GET /api/block/get?detail=install reads it.
func demoInstall(t *testing.T, i int) block.InstallDetail {
	t.Helper()
	in, err := demoBlockKernel(nil, nil).Install(context.Background(), demoProducerBlocks()[i].Ref, "", time.Now())
	if err != nil || in.Completeness != "complete" || strings.Join(in.UsedBy, ",") != "postgresql" || in.Signer == "" {
		t.Fatalf("detail = %+v, %v", in, err)
	}
	return in
}

// TestDemoProducersState: cloudnative-pg is installed on the hub only;
// provider-aws is missing on eu-prod.
func TestDemoProducersState(t *testing.T) {
	cnpg, aws := demoInstall(t, 0), demoInstall(t, 1)
	if len(cnpg.Clusters) != 1 || cnpg.Clusters[0].State != block.InstallInstalled || cnpg.Clusters[0].Identity != nil {
		t.Errorf("cloudnative-pg = %+v", cnpg.Clusters)
	}
	eu := aws.Clusters[1]
	if eu.Member != "eu-prod" || eu.State != block.InstallMissing || eu.Code != "ProducerNotInstalled" ||
		!strings.Contains(eu.Next, "--detail install --cluster eu-prod") || aws.Clusters[0].State != block.InstallInstalled {
		t.Errorf("provider-aws = %+v", aws.Clusters)
	}
	if !strings.HasPrefix(cnpg.Producer, "demo.pacto.local/platform/producers/cloudnative-pg:0.23.0@sha256:") {
		t.Errorf("ref = %s", cnpg.Producer)
	}
}

// TestDemoProducersIdentity: provider-aws runs under one identity per member
// with a policy generated from postgresql's allowlist, and no credential.
func TestDemoProducersIdentity(t *testing.T) {
	aws := demoInstall(t, 1)
	for _, c := range aws.Clusters {
		if c.Identity == nil || !strings.Contains(string(c.Identity.Policy), "rds:CreateDBInstance") || len(c.Identity.Unknown) != 0 ||
			!strings.Contains(c.Identity.Check, "--attached-policy") {
			t.Errorf("identity on %s = %+v", c.Member, c.Identity)
		}
	}
	if string(aws.Clusters[0].Identity.Policy) == string(aws.Clusters[1].Identity.Policy) {
		t.Error("the policy names each member's account")
	}
	b, _ := json.Marshal(aws)
	if strings.Contains(strings.ToLower(string(b)), "secretaccesskey") || strings.Contains(string(b), "https://") {
		t.Errorf("a credential or an unpinned https ref: %s", b)
	}
}

// TestDemoProducersPerEnvironment: postgresql names a producer per
// environment and its claims render on the workload cluster.
func TestDemoProducersPerEnvironment(t *testing.T) {
	ps := demoProducerBlocks()
	o := demoPostgresOffering(ps)
	b, _, err := demoBlockKernel(nil, nil).Get(context.Background(), o.Ref)
	if err != nil || len(b.Requires) != 2 || b.Requires[0].Ref != ps[1].Ref.String() || b.Requires[0].Environments[0] != story.Prod ||
		b.Requires[1].Ref != ps[0].Ref.String() {
		t.Fatalf("postgresql = %+v, %v", b, err)
	}
	reg := producerBlocks(ps)
	if _, err := reg.Resolve(context.Background(), block.Ref{Repo: "gone"}); err == nil {
		t.Error("a missing block resolved")
	}
	if page, _ := reg.List(context.Background(), block.ListQuery{Kind: block.KindProducer}); len(page.Blocks) != 2 {
		t.Errorf("producers = %+v", page)
	}
	if h, _ := reg.Head(context.Background(), ps[0].Ref.Repo); h != ps[0].Ref.Digest {
		t.Errorf("head = %s", h)
	}
	if h, _ := reg.Head(context.Background(), "gone"); h != "" {
		t.Errorf("head of nothing = %s", h)
	}
	if p, _ := reg.Previous(context.Background(), ps[0].Ref); p.Repo != "" {
		t.Errorf("previous = %+v", p)
	}
}

// The tab plans a producer the way an installation does before it reads
// the package: pinned by digest, from a trusted publisher.
func TestDemoProducerPlannerRefusesUnpinnedAndUntrusted(t *testing.T) {
	pin := "@sha256:" + strings.Repeat("a", 64)
	for _, c := range []struct {
		pkg  string
		want refusal.Code
	}{
		{"", refusal.ParameterRequired},
		{"xpkg.upbound.io/upbound/provider-aws-ec2:v1.14.0", refusal.ParameterOutOfRange},
		{"xpkg.example.io/stranger/provider-x:v1" + pin, refusal.BlockPublisherNotTrusted},
		{"xpkg.upbound.io/upbound/provider-aws-ec2:v1.14.0" + pin, ""},
	} {
		p, err := demoProducerPlanner{}.Plan(context.Background(), block.Change{Kind: block.KindProducer, Name: "x", Edit: &block.Edit{Values: map[string]any{"package": c.pkg}}})
		if err != nil {
			t.Fatalf("%q: %v", c.pkg, err)
		}
		got := refusal.Code("")
		if len(p.Refusals) > 0 {
			got = p.Refusals[0].Code
		}
		if got != c.want || p.IntentDigest == "" {
			t.Errorf("%q: refused %q, want %q (intent %q)", c.pkg, got, c.want, p.IntentDigest)
		}
	}
}

// Round 9 B6: the cloud identity sends only the identity of a published
// producer, and the plan reads the package from its newest declaration
// instead of asking for a package the identity section has no field for.
func TestDemoProducerPlanKeepsItsPublishedPackage(t *testing.T) {
	p, err := demoProducerPlanner{}.Plan(context.Background(), block.Change{Kind: block.KindProducer, Name: "provider-aws",
		Edit: &block.Edit{Values: map[string]any{"identity": []any{map[string]any{"member": "eu-prod", "cloud": "aws", "source": "IRSA", "principal": "arn:aws:iam::999999999999:role/x"}}}}})
	if err != nil || len(p.Refusals) > 0 || !strings.Contains(string(p.Declarations), "xpkg.upbound.io/upbound/provider-aws@") || !strings.Contains(string(p.Declarations), "999999999999") {
		t.Fatalf("plan = %+v, %v", p, err)
	}
	if !strings.Contains(string(p.Declarations), "version: 1.14.0") {
		t.Errorf("a change that names no version keeps the newest declaration's: %s", p.Declarations)
	}
	if got, _ := demoProducerSpec("nobody"); len(got) != 0 {
		t.Errorf("an undeclared producer's spec = %v", got)
	}
}

// The Upgrade dialog plans the published package as it opens, before the
// person types anything: through the tab's kernel, that plan of every
// demo producer is refused for nothing (it once lost the version the
// producer schema requires).
func TestDemoProducerUpgradeAsItOpensPlansClean(t *testing.T) {
	k := demoBlockKernel(nil, nil)
	for _, b := range demoProducerBlocks() {
		spec, _ := demoProducerSpec(b.Name)
		p, err := k.PlanChange(t.Context(), block.Change{Kind: block.KindProducer, Name: b.Name, Edit: &block.Edit{Values: map[string]any{"package": spec["package"]}}})
		if err != nil || len(p.Refusals) > 0 {
			t.Errorf("%s: %+v %v", b.Name, p.Refusals, err)
		}
	}
}
