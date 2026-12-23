package block

import (
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/diff"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestAccountNotes (cold test r18 R18-14, unified audit V21): an
// allowedAccounts restriction that leaves out an account a producer runs
// as is ACCOUNT_EXCLUDED, naming the account, the member and the
// environment; one that keeps every account says nothing; no account read
// is ACCOUNTS_UNCHECKED.
func TestAccountNotes(t *testing.T) {
	doc := []byte(`kind: Producer
name: provider-aws
version: 1.0.0
spec:
  type: provider
  package: xpkg.example.io/provider-aws:v1@sha256:` + strings.Repeat("a", 64) + `
  identity:
    - {member: hub-eu-west, cloud: aws, source: IRSA, principal: "arn:aws:iam::123456789012:role/crossplane"}
    - {member: eu-prod, cloud: aws, source: IRSA, principal: "arn:aws:iam::210987654321:role/crossplane"}
`)
	reg := (&fakeRegistry{}).add(Block{Ref: Ref{Repo: "reg.io/acme/producers/provider-aws", Digest: "sha256:p"}, Kind: KindProducer, Name: "provider-aws",
		Files: map[string][]byte{producer.File: doc}})
	k := NewKernel(Options{Registry: reg})
	reqs := []Requirement{{Kind: RequirementProducer, Name: "production", Ref: "reg.io/acme/producers/provider-aws:1.0.0@sha256:p", Environments: []string{"production"}}}
	notes := k.accountNotes(t.Context(), producer.Binding{AllowedAccounts: []string{"123456789012"}}, reqs, "reg.io/acme")
	if len(notes) != 1 || notes[0].Code != refusal.AccountExcluded || !strings.Contains(notes[0].Message, "210987654321") ||
		!strings.Contains(notes[0].Message, "eu-prod") || !strings.Contains(notes[0].Message, "production") {
		t.Fatalf("%+v", notes)
	}
	if notes := k.accountNotes(t.Context(), producer.Binding{AllowedAccounts: []string{"123456789012", "210987654321"}}, reqs, "reg.io/acme"); len(notes) != 0 {
		t.Fatalf("every account kept: %+v", notes)
	}
	if notes := k.accountNotes(t.Context(), producer.Binding{AllowedAccounts: []string{"1"}}, nil, "reg.io/acme"); len(notes) != 1 || notes[0].Code != refusal.AccountsUnchecked ||
		notes[0].Command != "pacto block get producer/<name> --detail install --registry reg.io/acme" {
		t.Fatalf("none read: %+v", notes)
	}
}

// TestAdaptersFollowACoreChange (unified audit V21): an interface change of
// its core names the adapters the registry lists that implement it; one
// that leaves the core alone names none.
func TestAdaptersFollowACoreChange(t *testing.T) {
	reg := (&fakeRegistry{}).add(Block{Ref: Ref{Repo: "reg.io/acme/adapters/postgresql/aws-rds", Digest: "sha256:a"}, Kind: KindAdapter, Name: "postgresql-aws-rds", Version: "1.1.0",
		Requires: []Requirement{{Kind: string(KindInterface), Name: "postgresql"}}}).
		add(Block{Ref: Ref{Repo: "reg.io/acme/adapters/cache/valkey", Digest: "sha256:b"}, Kind: KindAdapter, Name: "cache-valkey", Version: "1.0.0",
			Requires: []Requirement{{Kind: string(KindInterface), Name: "cache"}}})
	k := NewKernel(Options{Registry: reg})
	p := Plan{Kind: KindInterface, Name: "postgresql", Diff: diffOf("schema.properties.maxConnections"),
		Change: Change{Kind: KindInterface, Name: "postgresql", Registry: "reg.io/acme", Edit: &Edit{Set: map[string]any{"core.properties.maxConnections": map[string]any{}}}}}
	k.adaptersFollow(t.Context(), &p)
	if len(p.Notes) != 1 || p.Notes[0].Code != refusal.AdaptersMustFollow || !strings.Contains(p.Notes[0].Message, "postgresql-aws-rds 1.1.0") || strings.Contains(p.Notes[0].Message, "valkey") ||
		!strings.HasPrefix(p.Notes[0].Command, "pacto block plan adapter/postgresql-aws-rds --set implements=") || !strings.HasSuffix(p.Notes[0].Command, "--registry reg.io/acme") {
		t.Fatalf("%+v", p.Notes)
	}
	p.Notes, p.Change.Edit.Set = nil, map[string]any{"service.summary": "x"}
	if k.adaptersFollow(t.Context(), &p); len(p.Notes) != 0 {
		t.Fatalf("no core change: %+v", p.Notes)
	}
}

// diffOf is a diff with one change at path.
func diffOf(path string) diff.Result {
	return diff.Result{Classification: diff.PotentialBreaking, Changes: []diff.Change{{Path: path, Type: diff.Added}}}
}
