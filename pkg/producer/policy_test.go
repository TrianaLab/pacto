package producer

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

var (
	rdsInstance = GVK{Group: "rds.aws.upbound.io", Kind: "Instance"}
	s3Bucket    = GVK{Group: "s3.aws.upbound.io", Kind: "Bucket"}
)

func policyUses() []Use {
	return []Use{
		{Offering: "postgresql", Creates: []GVK{rdsInstance, {Group: "kubernetes.crossplane.io", Kind: "Object"}}},
		{Offering: "bucket", Creates: []GVK{s3Bucket, rdsInstance}},
	}
}

func TestGeneratedCloudPolicyMatchesAllowlist(t *testing.T) {
	doc, snip, unknown := Policy("aws", "eu-prod", "210987654321", policyUses())
	if unknown != nil {
		t.Fatalf("unknown %v", unknown)
	}
	got, err := actionsOf(doc)
	if err != nil {
		t.Fatal(err)
	}
	want := slices.Concat(actionTable()["rds.aws.upbound.io/Instance"].Actions, actionTable()["s3.aws.upbound.io/Bucket"].Actions)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("the policy's actions are the union of the allowlisted kinds' actions:\n got %v\nwant %v", got, want)
	}
	var p struct {
		Statement []struct {
			Sid       string
			Action    []string
			Condition map[string]map[string]string
		}
	}
	_ = json.Unmarshal(doc, &p)
	if len(p.Statement) != 2 || p.Statement[0].Sid != "PactoCreate" || p.Statement[0].Condition["StringEquals"]["aws:RequestTag/"+tagKey] != "pacto" ||
		p.Statement[1].Condition["StringEquals"]["aws:ResourceTag/"+tagKey] != "pacto" {
		t.Fatalf("creates carry the tag, the rest reach tagged resources only: %s", doc)
	}
	if !strings.Contains(snip.Terraform, "aws_iam_policy") || !strings.Contains(snip.CLI, "pacto-eu-prod") || !strings.Contains(snip.Export, "attached.json") {
		t.Fatalf("%+v", snip)
	}
}

func TestCloudPolicyPerClusterAccount(t *testing.T) {
	hub, _, _ := Policy("aws", "hub", "111111111111", policyUses())
	prod, snip, _ := Policy("aws", "eu-prod", "210987654321", policyUses())
	if !strings.Contains(string(hub), `"111111111111"`) || strings.Contains(string(hub), "210987654321") ||
		!strings.Contains(string(prod), `"210987654321"`) || !strings.Contains(snip.Export, "arn:aws:iam::210987654321:policy/pacto-eu-prod") {
		t.Fatalf("each member's policy is scoped to its own account:\n%s\n%s", hub, prod)
	}
}

func TestCloudPolicyUnknownKindIsUnknown(t *testing.T) {
	uses := append(policyUses(), Use{Offering: "cache", Creates: []GVK{{Group: "memorydb.aws.upbound.io", Kind: "Cluster"}, {Group: "memorydb.aws.upbound.io", Kind: "Cluster"}}})
	doc, snip, unknown := Policy("aws", "eu-prod", "1", uses)
	if doc != nil || snip != (Snippets{}) || !slices.Equal(unknown, []string{"memorydb.aws.upbound.io/Cluster"}) {
		t.Fatalf("a kind with no action row generates no policy: %s %v", doc, unknown)
	}
	if doc, _, unknown := Policy("oracle", "m", "1", nil); doc != nil || unknown[0] != "cloud oracle" {
		t.Fatal("a cloud with no policy form is unknown")
	}
	if _, _, unknown := Policy("gcp", "m", "1", []Use{{Creates: []GVK{{Group: "sql.gcp.upbound.io", Kind: "DatabaseInstance"}, rdsInstance}}}); unknown != nil {
		t.Fatalf("another cloud's kinds are not this provider's: %v", unknown)
	}
}

func TestCloudPolicyGCPAndAzure(t *testing.T) {
	gcp, snip, _ := Policy("gcp", "eu-prod", "acme-prod", []Use{{Creates: []GVK{{Group: "sql.gcp.upbound.io", Kind: "DatabaseInstance"}}}})
	if !strings.Contains(string(gcp), "cloudsql.instances.create") || !strings.Contains(snip.CLI, "--project acme-prod") || !strings.Contains(snip.Terraform, "google_project_iam_custom_role") {
		t.Fatalf("%s %+v", gcp, snip)
	}
	az, snip, _ := Policy("azure", "eu-prod", "sub-1", []Use{{Creates: []GVK{{Group: "dbforpostgresql.azure.upbound.io", Kind: "FlexibleServer"}}}})
	if !strings.Contains(string(az), "/subscriptions/sub-1") || !strings.Contains(snip.Export, "az role definition list") || !strings.Contains(snip.Terraform, "azurerm_role_definition") {
		t.Fatalf("%s %+v", az, snip)
	}
	if extra, missing := ComparePolicy(az, az); extra != nil || missing != nil {
		t.Fatal("a role definition compares equal to itself")
	}
	if p := awsPolicy("", "1", []string{"s3:GetBucketTagging"}).(map[string]any); len(p["Statement"].([]map[string]any)) != 1 {
		t.Fatal("a policy with no create action has one statement")
	}
}

func TestLiveCheckRefusesExtraAction(t *testing.T) {
	doc, _, _ := Policy("aws", "eu-prod", "1", policyUses())
	attached := `{"PolicyDocument":{"Statement":[{"Effect":"Allow","Action":["rds:CreateDBInstance","rds:DeleteDBInstance","iam:PassRole"]},
	  {"Effect":"Deny","Action":"s3:*"},{"Effect":"Allow","Action":"s3:CreateBucket"}]}}`
	extra, missing := ComparePolicy(doc, []byte(attached))
	if !slices.Equal(extra, []string{"iam:PassRole"}) || len(missing) == 0 || slices.Contains(missing, "s3:CreateBucket") {
		t.Fatalf("extra %v missing %v", extra, missing)
	}
	if extra, _ := ComparePolicy(doc, []byte("a: [")); len(extra) != 1 || !strings.Contains(extra[0], "attached policy does not read") {
		t.Fatalf("an attached policy that does not read fails: %v", extra)
	}
	if extra, _ := ComparePolicy([]byte("a: ["), doc); len(extra) != 1 || !strings.Contains(extra[0], "generated policy does not read") {
		t.Fatalf("%v", extra)
	}
	gcp := "includedPermissions:\n- cloudsql.instances.get\n- 7\n"
	if extra, _ := ComparePolicy([]byte(`{"includedPermissions":[]}`), []byte(gcp)); !slices.Equal(extra, []string{"cloudsql.instances.get"}) {
		t.Fatalf("a GCP role exported as YAML compares: %v", extra)
	}
}

func TestProviderConfigUsesWorkloadIdentity(t *testing.T) {
	for _, id := range []Identity{
		{Member: "eu-prod", Cloud: "aws", Source: "IRSA", Principal: "arn:aws:iam::210987654321:role/pacto-provider-aws-eu-prod"},
		{Member: "eu-prod", Cloud: "aws", Source: "PodIdentity"},
		{Member: "hub", Cloud: "gcp", Source: "InjectedIdentity"},
		{Member: "hub", Cloud: "azure", Source: "OIDCTokenFile"},
	} {
		got := string(ProviderConfig(id))
		if !strings.Contains(got, "source: "+id.Source) || !strings.Contains(got, "name: pacto-"+id.Member) || !strings.Contains(got, id.Cloud+".upbound.io/v1beta1") ||
			strings.Contains(got, "secretRef") || strings.Contains(got, "warning") || !strings.Contains(got, id.Principal) {
			t.Fatalf("%+v:\n%s", id, got)
		}
	}
}

func TestStaticProviderConfigWarnsAndReferencesSecretsStore(t *testing.T) {
	got := string(ProviderConfig(Identity{Member: "eu-prod", Cloud: "aws", Source: SourceSecret, SecretRef: "secrets-store/aws/eu-prod"}))
	if !strings.HasPrefix(got, "# warning: a static credential") || !strings.Contains(got, "secrets-store/aws/eu-prod") || !strings.Contains(got, "source: Secret") ||
		!strings.Contains(got, "secretRef:") {
		t.Fatalf("%s", got)
	}
}

func TestAccountOfPrincipal(t *testing.T) {
	for want, id := range map[string]Identity{
		"210987654321": {Cloud: "aws", Principal: "arn:aws:iam::210987654321:role/pacto-provider-aws-eu-prod"},
		"acme-prod":    {Cloud: "gcp", Principal: "provider@acme-prod.iam.gserviceaccount.com"},
		"sub-1":        {Cloud: "azure", Principal: "/subscriptions/sub-1/resourceGroups/rg/providers/Microsoft.ManagedIdentity/userAssignedIdentities/p"},
	} {
		if got := Account(id); got != want {
			t.Errorf("%+v: %q", id, got)
		}
	}
	for _, id := range []Identity{{Cloud: "aws", Principal: "role"}, {Cloud: "gcp", Principal: "p@example.com"}, {Cloud: "azure", Principal: "id"}, {Cloud: "oracle"}} {
		if got := Account(id); got != "" {
			t.Errorf("%+v names no account: %q", id, got)
		}
	}
}
