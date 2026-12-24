package block

import (
	"fmt"
	"slices"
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
	k := accountsKernel()
	reqs := []Requirement{{Kind: RequirementProducer, Name: "production", Ref: "reg.io/acme/producers/provider-aws:1.0.0@sha256:p", Environments: []string{"production"}}}
	notes := k.accountNotes(t.Context(), producer.Binding{AllowedAccounts: []string{"123456789012"}}, reqs, "reg.io/acme")
	if len(notes) != 1 || notes[0].Code != refusal.AccountExcluded || !strings.Contains(notes[0].Message, "210987654321") ||
		!strings.Contains(notes[0].Message, "eu-prod") || !strings.Contains(notes[0].Message, "production") {
		t.Fatalf("%+v", notes)
	}
	if notes := k.accountNotes(t.Context(), producer.Binding{AllowedAccounts: []string{"123456789012", "210987654321"}}, reqs, "reg.io/acme"); len(notes) != 0 {
		t.Fatalf("every account kept: %+v", notes)
	}
}

// accountsKernel is a kernel whose registry holds provider-aws, running as
// one account on hub-eu-west and another on eu-prod.
func accountsKernel() *Kernel {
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
	return NewKernel(Options{Registry: reg})
}

// TestAccountNotesUnchecked: no producer identity read is ACCOUNTS_UNCHECKED,
// its command naming the listing or the producer to read, on CLI and MCP.
func TestAccountNotesUnchecked(t *testing.T) {
	k := accountsKernel()
	if notes := k.accountNotes(t.Context(), producer.Binding{AllowedAccounts: []string{"1"}}, nil, "reg.io/acme"); len(notes) != 1 || notes[0].Code != refusal.AccountsUnchecked ||
		notes[0].Command != "pacto block list --kind producer --registry reg.io/acme" || !strings.Contains(notes[0].Next, "list the producers with pacto block list --kind producer") { // a listing supplies the names (R6-37)
		t.Fatalf("none read: %+v", notes)
	}
	// a producer named but unread: the command names the producer, never the
	// environment its requirement is keyed by
	unread := []Requirement{{Kind: RequirementProducer, Name: "production", Ref: "oci://reg.io/acme/producers/provider-gcp:1.0.0@sha256:z"}}
	if notes := k.accountNotes(t.Context(), producer.Binding{AllowedAccounts: []string{"1"}}, unread, ""); len(notes) != 1 ||
		notes[0].Command != "pacto block get producer/provider-gcp --detail install --registry "+refusal.RegistryPlaceholder {
		t.Fatalf("one unread: %+v", notes)
	}
	observed := []Requirement{{Kind: RequirementProducer, Name: "provider-azure"}}
	if notes := k.accountNotes(t.Context(), producer.Binding{AllowedAccounts: []string{"1"}}, observed, "r"); len(notes) != 1 ||
		notes[0].Command != "pacto block get producer/provider-azure --detail install --registry r" {
		t.Fatalf("one observed: %+v", notes)
	} else if !strings.Contains(notes[0].Next, notes[0].Command) || strings.Contains(notes[0].Next, refusal.RegistryPlaceholder) {
		t.Fatalf("Next and Command name different steps (R9-32): %+v", notes[0])
	} else if m := ForMCP(notes)[0]; m.Command != "" || strings.Contains(m.Next, "pacto block") ||
		!strings.Contains(m.Next, `pacto_block_get {"ref":"producer/provider-azure","detail":"install","registry":"r"}`) {
		t.Fatalf("an MCP answer names a CLI command: %+v", m)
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

// TestAccountNotesThroughAnAdapter: the producers an adapter the offering
// binds requires are judged as its own, for the adapter's environments; an
// adapter or producer that does not read, and an identity naming no
// account, are skipped. An offering change that sets allowedAccounts gets
// the notes on its plan.
func TestAccountNotesThroughAnAdapter(t *testing.T) {
	doc := []byte(`kind: Producer
name: provider-aws
version: 1.0.0
spec:
  type: provider
  package: xpkg.example.io/provider-aws:v1@sha256:` + strings.Repeat("a", 64) + `
  identity:
    - {member: eu-prod, cloud: aws, source: IRSA, principal: "arn:aws:iam::210987654321:role/crossplane"}
    - {member: eu-dev, cloud: aws, source: IRSA, principal: "not-an-arn"}
`)
	prod := "reg.io/acme/producers/provider-aws:1.0.0@sha256:p"
	reg := (&fakeRegistry{}).add(Block{Ref: Ref{Repo: "reg.io/acme/producers/provider-aws", Digest: "sha256:p"}, Kind: KindProducer, Name: "provider-aws",
		Files: map[string][]byte{producer.File: doc}}).
		add(Block{Ref: Ref{Repo: "reg.io/acme/adapters/pg/aws", Digest: "sha256:a"}, Kind: KindAdapter, Name: "pg-aws",
			Requires: []Requirement{{Kind: RequirementProducer, Name: "aws", Ref: prod}, {Kind: string(KindInterface), Name: "postgresql"}}})
	k := NewKernel(Options{Registry: reg})
	reqs := []Requirement{
		{Kind: string(KindAdapter), Name: "adapters.production", Ref: "oci://reg.io/acme/adapters/pg/aws@sha256:a", Environments: []string{"production"}},
		{Kind: string(KindAdapter), Name: "adapters.staging", Ref: "reg.io/acme/adapters/missing@sha256:z"},
		{Kind: RequirementProducer, Name: "dev", Ref: "reg.io/acme/producers/missing:1.0.0@sha256:z"},
	}
	notes := k.accountNotes(t.Context(), producer.Binding{AllowedAccounts: []string{"123456789012"}}, reqs, "")
	if len(notes) != 1 || notes[0].Code != refusal.AccountExcluded || !strings.Contains(notes[0].Message, "210987654321") ||
		!strings.Contains(notes[0].Message, "production") || strings.Contains(notes[0].Message, "eu-dev") {
		t.Fatalf("%+v", notes)
	}
	p := &Plan{Name: "pg", Change: Change{Kind: KindOffering, Name: "pg", Edit: &Edit{Set: map[string]any{"allowedAccounts": []any{"123456789012"}}}},
		Files: map[string][]byte{ProducersFile: []byte("producers: {production: " + prod + "}\nallowedAccounts: [\"123456789012\"]\n")}}
	k.producersOf(t.Context(), p)
	if !slices.ContainsFunc(p.Notes, func(n Note) bool {
		return n.Code == refusal.AccountExcluded && strings.Contains(n.Message, "210987654321")
	}) {
		t.Fatalf("the plan's notes: %+v", p.Notes)
	}
}

// TestAdaptersFollowEveryPage: the implementers are read across every page
// of the listing; an interface no adapter implements gets no note, and a
// listing that does not read says which adapters must follow is unknown.
func TestAdaptersFollowEveryPage(t *testing.T) {
	reg := &fakeRegistry{}
	for i := range MaxListPage {
		reg.add(Block{Ref: Ref{Repo: fmt.Sprintf("reg.io/acme/adapters/cache/a%d", i), Digest: "sha256:c"}, Kind: KindAdapter, Name: fmt.Sprintf("a%d", i),
			Requires: []Requirement{{Kind: string(KindInterface), Name: "cache"}}})
	}
	reg.add(Block{Ref: Ref{Repo: "reg.io/acme/adapters/postgresql/aws-rds", Digest: "sha256:a"}, Kind: KindAdapter, Name: "postgresql-aws-rds", Version: "1.1.0",
		Requires: []Requirement{{Kind: string(KindInterface), Name: "postgresql"}}})
	plan := func(name string) Plan {
		return Plan{Kind: KindInterface, Name: name, Diff: diffOf("schema.properties.x"),
			Change: Change{Kind: KindInterface, Name: name, Registry: "reg.io/acme", Edit: &Edit{Set: map[string]any{"core.properties.x": map[string]any{}}}}}
	}
	p := plan("postgresql")
	if NewKernel(Options{Registry: reg}).adaptersFollow(t.Context(), &p); len(p.Notes) != 1 || !strings.Contains(p.Notes[0].Message, "postgresql-aws-rds 1.1.0") {
		t.Fatalf("on the second page: %+v", p.Notes)
	}
	p = plan("queue")
	if NewKernel(Options{Registry: reg}).adaptersFollow(t.Context(), &p); len(p.Notes) != 0 {
		t.Fatalf("no implementer: %+v", p.Notes)
	}
	p = plan("postgresql")
	if NewKernel(Options{}).adaptersFollow(t.Context(), &p); len(p.Notes) != 1 || p.Notes[0].Code != refusal.AdaptersMustFollow || !strings.Contains(p.Notes[0].Message, "could not be listed") {
		t.Fatalf("no listing: %+v", p.Notes)
	}
}
