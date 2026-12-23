package block

import (
	"errors"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

const rdsCreates = "creates:\n  - {group: rds.aws.upbound.io, version: v1beta1, kind: Instance}\n"

func policyRegistry(offerings ...Block) *fakeRegistry {
	reg := (&fakeRegistry{}).add(producerAt("sha256:old", producerDoc("provider", "1.14.0", pkgOld), nil))
	for _, o := range offerings {
		reg.add(o)
	}
	return reg
}

var awsOld = Ref{Repo: awsRepo, Digest: "sha256:old"}

func TestKernelCloudPolicyFromOfferings(t *testing.T) {
	k := NewKernel(Options{Registry: policyRegistry(bindingOffering("pg", awsRepo+"@sha256:old", rdsCreates))})
	cp, err := k.CloudPolicy(t.Context(), awsOld, "hub")
	if err != nil || cp.Account != "111111111111" || cp.Cloud != "aws" || !strings.Contains(string(cp.Policy), "rds:CreateDBInstance") ||
		!strings.Contains(cp.ProviderConfig, "source: IRSA") || cp.Unknown != nil || !strings.Contains(cp.Snippets.Export, "111111111111") {
		t.Fatalf("%+v %v", cp, err)
	}
	if _, err := k.CloudPolicy(t.Context(), awsOld, "eu-prod"); codeOf(err) != refusal.ParameterRequired {
		t.Fatalf("a member with no identity: %v", err)
	}
	if _, err := k.CloudPolicy(t.Context(), Ref{Repo: awsRepo, Digest: "sha256:none"}, "hub"); codeOf(err) != refusal.NotFound {
		t.Fatal(err)
	}
	if cp, err := k.CloudPolicy(t.Context(), Ref{Repo: awsRepo}, "hub"); err != nil || cp.Account == "" {
		t.Fatalf("no digest reads the newest: %+v %v", cp, err)
	}
	down := NewKernel(Options{Registry: &fakeRegistry{headErr: errors.New("down")}})
	if _, err := down.CloudPolicy(t.Context(), Ref{Repo: awsRepo}, "hub"); codeOf(err) != refusal.RegistryUnreadable {
		t.Fatal(err)
	}
	bad := NewKernel(Options{Registry: (&fakeRegistry{}).add(producerAt("sha256:old", []byte("kind: x"), nil))})
	if _, err := bad.CloudPolicy(t.Context(), awsOld, "hub"); codeOf(err) != refusal.ContractInvalid {
		t.Fatal(err)
	}
}

// TestKernelCloudPolicyAllowedAccounts: an offering that allows other
// cloud accounts only adds nothing to the policy and is named as excluded
// (builder round 10 B7); one that allows the identity's account adds its
// actions.
func TestKernelCloudPolicyAllowedAccounts(t *testing.T) {
	other := bindingOffering("pg", awsRepo+"@sha256:old", rdsCreates+"allowedAccounts: ['222222222222']\n")
	cp, err := NewKernel(Options{Registry: policyRegistry(other)}).CloudPolicy(t.Context(), awsOld, "hub")
	if err != nil || strings.Contains(string(cp.Policy), "rds:CreateDBInstance") || len(cp.Excluded) != 1 || cp.Excluded[0] != "pg" {
		t.Fatalf("%+v %v", cp, err)
	}
	mine := bindingOffering("pg", awsRepo+"@sha256:old", rdsCreates+"allowedAccounts: ['111111111111']\n")
	cp, err = NewKernel(Options{Registry: policyRegistry(mine)}).CloudPolicy(t.Context(), awsOld, "hub")
	if err != nil || !strings.Contains(string(cp.Policy), "rds:CreateDBInstance") || cp.Excluded != nil {
		t.Fatalf("%+v %v", cp, err)
	}
}

func TestKernelCloudPolicyUnknown(t *testing.T) {
	broken := bindingOffering("pg", awsRepo+"@sha256:old", "rendersOn: nowhere\n")
	for want, reg := range map[string]Resolver{
		"the offerings that use it":  listing{fakeRegistry: policyRegistry(), partial: "stale"},
		"what offering pg creates":   policyRegistry(broken),
		"memorydb.aws.upbound.io/Cl": policyRegistry(bindingOffering("pg", awsRepo+"@sha256:old", "creates:\n  - {group: memorydb.aws.upbound.io, version: v1, kind: Cluster}\n")),
	} {
		cp, err := NewKernel(Options{Registry: reg}).CloudPolicy(t.Context(), awsOld, "hub")
		if err != nil || cp.Policy != nil || len(cp.Unknown) == 0 || !strings.Contains(strings.Join(cp.Unknown, ";"), want) {
			t.Errorf("%s: %+v %v", want, cp, err)
		}
	}
	noAccount := (&fakeRegistry{}).add(producerAt("sha256:old", []byte(strings.Replace(string(producerDoc("provider", "1.14.0", pkgOld)),
		"arn:aws:iam::111111111111:role/p", "role-p", 1)), nil))
	if cp, _ := NewKernel(Options{Registry: noAccount}).CloudPolicy(t.Context(), awsOld, "hub"); len(cp.Unknown) != 1 || !strings.Contains(cp.Unknown[0], "account of principal role-p") {
		t.Fatalf("%+v", cp)
	}
}

func TestKernelTestPolicy(t *testing.T) {
	k := NewKernel(Options{Registry: policyRegistry(bindingOffering("pg", awsRepo+"@sha256:old", rdsCreates))})
	cp, _ := k.CloudPolicy(t.Context(), awsOld, "hub")
	rep, err := k.TestPolicy(t.Context(), awsOld, "hub", cp.Policy)
	if err != nil || rep.Verdict != VerdictPassed || rep.Checks[0].Name != "cloud policy" {
		t.Fatalf("%+v %v", rep, err)
	}
	extra := `{"Statement":[{"Effect":"Allow","Action":["rds:CreateDBInstance","iam:PassRole"]}]}`
	rep, _ = k.TestPolicy(t.Context(), awsOld, "hub", []byte(extra))
	c := rep.Checks[0]
	if rep.Verdict != VerdictFailed || len(c.Refusals) != 1 || c.Refusals[0].Code != refusal.ProducerResourceNotAllowed || !strings.Contains(c.Refusals[0].Message, "iam:PassRole") {
		t.Fatalf("%+v", rep)
	}
	rep, _ = k.TestPolicy(t.Context(), awsOld, "hub", []byte(`{"Statement":[{"Effect":"Allow","Action":["rds:CreateDBInstance"]}]}`))
	if rep.Verdict != VerdictPassed || !strings.Contains(rep.Checks[0].Why, "lacks rds:") {
		t.Fatalf("a missing action is said, and passes: %+v", rep)
	}
	unknown := NewKernel(Options{Registry: listing{fakeRegistry: policyRegistry(), partial: "stale"}})
	if rep, _ = unknown.TestPolicy(t.Context(), awsOld, "hub", []byte(extra)); rep.Verdict != VerdictIncomplete || rep.Checks[0].Verdict != VerdictNotRun {
		t.Fatalf("an unknown policy never passes: %+v", rep)
	}
	if _, err := k.TestPolicy(t.Context(), awsOld, "eu-prod", nil); codeOf(err) != refusal.ParameterRequired {
		t.Fatal(err)
	}
}
