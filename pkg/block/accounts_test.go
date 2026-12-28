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
	at := &Plan{Change: Change{Registry: "reg.io/acme"}}
	notes := k.accountNotes(t.Context(), at, producer.Binding{AllowedAccounts: []string{"123456789012"}}, reqs)
	if len(notes) != 1 || notes[0].Code != refusal.AccountExcluded || !strings.Contains(notes[0].Message, "210987654321") ||
		!strings.Contains(notes[0].Message, "eu-prod") || !strings.Contains(notes[0].Message, "production") {
		t.Fatalf("%+v", notes)
	}
	if notes := k.accountNotes(t.Context(), at, producer.Binding{AllowedAccounts: []string{"123456789012", "210987654321"}}, reqs); len(notes) != 0 {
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

// TestAccountNotesUnchecked: a bound producer whose identity Pacto does
// not read is ACCOUNTS_UNCHECKED naming that producer, never the
// environment its requirement is keyed by, its command reading the
// producer on CLI and MCP; an offering whose contract names no interface,
// or whose interface no adapter implements, names the adapter listing.
func TestAccountNotesUnchecked(t *testing.T) {
	k := accountsKernel()
	unread := []Requirement{{Kind: RequirementProducer, Name: "production", Ref: "oci://reg.io/acme/producers/provider-gcp:1.0.0@sha256:z"}}
	if notes := k.accountNotes(t.Context(), &Plan{}, producer.Binding{AllowedAccounts: []string{"1"}}, unread); len(notes) != 1 ||
		notes[0].Command != "pacto block get producer/provider-gcp --detail install --registry "+refusal.RegistryPlaceholder {
		t.Fatalf("one unread: %+v", notes)
	}
	notes := k.accountNotes(t.Context(), &Plan{Change: Change{Registry: "r"}}, producer.Binding{AllowedAccounts: []string{"1"}}, unread)
	if !strings.Contains(notes[0].Next, notes[0].Command) || strings.Contains(notes[0].Next, refusal.RegistryPlaceholder) {
		t.Fatalf("Next and Command name different steps (R9-32): %+v", notes[0])
	} else if m := ForMCP(notes)[0]; m.Command != "" || strings.Contains(m.Next, "pacto block") ||
		!strings.Contains(m.Next, `pacto_block_get {"ref":"producer/provider-gcp","detail":"install","registry":"r"}`) {
		t.Fatalf("an MCP answer names a CLI command: %+v", m)
	}
	for name, p := range map[string]*Plan{"no contract": {Change: Change{Registry: "reg.io/acme"}}, "no adapter listed": unboundOffering("")} {
		notes := k.accountNotes(t.Context(), p, producer.Binding{AllowedAccounts: []string{"1"}}, nil)
		if len(notes) != 1 || notes[0].Command != "pacto block list --kind adapter --registry reg.io/acme" || !strings.Contains(notes[0].Next, notes[0].Command) ||
			notes[0].MCP != `pacto_block_list {"kind":"adapter","registry":"reg.io/acme"}` {
			t.Fatalf("%s: %+v", name, notes)
		}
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
// adapter that does not resolve and an identity naming no account are
// skipped, and a bound producer that does not read is unchecked by name.
// An offering change that sets allowedAccounts gets the notes on its plan.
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
	notes := k.accountNotes(t.Context(), &Plan{}, producer.Binding{AllowedAccounts: []string{"123456789012"}}, reqs)
	if len(notes) != 2 || notes[0].Code != refusal.AccountExcluded || !strings.Contains(notes[0].Message, "210987654321") ||
		!strings.Contains(notes[0].Message, "production") || strings.Contains(notes[0].Message, "eu-dev") ||
		notes[1].Code != refusal.AccountsUnchecked || !strings.Contains(notes[1].Message, "producer missing") {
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

// boundOnlyKernel is a kernel whose registry holds provider-aws, running
// as 210987654321 on eu-prod, and the pg-aws adapter of the postgresql
// interface that requires it; the offering pg binds neither.
func boundOnlyKernel() *Kernel {
	doc := []byte(`kind: Producer
name: provider-aws
version: 1.0.0
spec:
  type: provider
  package: xpkg.example.io/provider-aws:v1@sha256:` + strings.Repeat("a", 64) + `
  identity:
    - {member: eu-prod, cloud: aws, source: IRSA, principal: "arn:aws:iam::210987654321:role/crossplane"}
`)
	reg := (&fakeRegistry{}).add(Block{Ref: Ref{Repo: "reg.io/acme/producers/provider-aws", Version: "1.0.0", Digest: "sha256:p"}, Kind: KindProducer, Name: "provider-aws",
		Files: map[string][]byte{producer.File: doc}}).
		add(Block{Ref: Ref{Repo: "reg.io/acme/adapters/pg/aws", Version: "1.0.0", Digest: "sha256:a"}, Kind: KindAdapter, Name: "pg-aws", Version: "1.0.0",
			Requires: []Requirement{{Kind: RequirementProducer, Name: "aws", Ref: "reg.io/acme/producers/provider-aws:1.0.0@sha256:p"}, {Kind: string(KindInterface), Name: "postgresql"}}})
	return NewKernel(Options{Registry: reg})
}

// unboundOffering is the plan of pg, implementing postgresql, that sets
// allowedAccounts over the producers file producers.
func unboundOffering(producers string) *Plan {
	return &Plan{Name: "pg", Change: Change{Kind: KindOffering, Name: "pg", Registry: "reg.io/acme", Edit: &Edit{Set: map[string]any{"allowedAccounts": []any{"123456789012"}}}},
		Files: map[string][]byte{ProducersFile: []byte(producers + "allowedAccounts: [\"123456789012\"]\n"),
			"pacto.yaml": []byte("pactoVersion: \"2.6\"\nservice: {name: pg, version: 1.0.0, offering: pg, implements: {ref: oci://reg.io/acme/interfaces/postgresql:1.0.0}}\n")}}
}

// accountNotesOf is the ACCOUNT_EXCLUDED and ACCOUNTS_UNCHECKED notes of p.
func accountNotesOf(p *Plan) []Note {
	return slices.DeleteFunc(slices.Clone(p.Notes), func(n Note) bool { return n.Code != refusal.AccountExcluded && n.Code != refusal.AccountsUnchecked })
}

// TestAccountsJudgedAgainstTheBoundProducerOnly (unified audit R16-13): an
// offering's allowedAccounts is judged against the producer bound to it
// and only that one. With none bound the note says in plain words that the
// accounts cannot be checked until a producer is bound, and its next step
// is the caller's own plan binding the adapter of the offering's interface
// that brings one, on the CLI and over MCP; a producer the registry holds
// but the offering does not bind, or a requirement that names no producer
// by ref, is never judged.
func TestAccountsJudgedAgainstTheBoundProducerOnly(t *testing.T) {
	for name, producers := range map[string]string{
		"none bound":           "",
		"an observed producer": "observed: {name: provider-aws, detection: crossplane.io/provider-aws}\n",
	} {
		t.Run(name, func(t *testing.T) {
			p := unboundOffering(producers)
			boundOnlyKernel().producersOf(t.Context(), p)
			notes := accountNotesOf(p)
			bind := CallOf(p.Change, map[string]any{"adapter": "oci://reg.io/acme/adapters/pg/aws:1.0.0@sha256:a"})
			if len(notes) != 1 || notes[0].Code != refusal.AccountsUnchecked ||
				!strings.Contains(notes[0].Message, "cannot be checked until a producer is bound to this offering") {
				t.Fatalf("an unbound producer is judged, or the note says otherwise: %+v", notes)
			}
			if n := notes[0]; n.Command != bind.CLI || n.MCP != bind.MCP || !strings.Contains(n.Next, bind.CLI) || strings.Contains(n.Command+n.MCP+n.Next, "<") {
				t.Fatalf("the next step is not the call that binds a producer:\n got %q | %q | %q\nwant %q | %q", n.Command, n.MCP, n.Next, bind.CLI, bind.MCP)
			}
		})
	}
}

// TestAccountsUncheckedNamesTheBoundProducer (unified audit R16-13): a
// producer bound to the offering that names no account Pacto reads gets
// the unchecked note about that producer, with the read of its identity
// as the next step; a bound producer that runs as an account the
// restriction leaves out is ACCOUNT_EXCLUDED naming it.
func TestAccountsUncheckedNamesTheBoundProducer(t *testing.T) {
	k := accountsKernel()
	p := unboundOffering("producers: {production: reg.io/acme/producers/provider-aws:1.0.0@sha256:p, dev: reg.io/acme/producers/provider-gcp:1.0.0@sha256:z}\n")
	k.producersOf(t.Context(), p)
	notes := accountNotesOf(p)
	slices.SortFunc(notes, func(a, b Note) int { return strings.Compare(string(b.Code), string(a.Code)) }) // excluded first
	if len(notes) != 2 || notes[0].Code != refusal.AccountExcluded || !strings.Contains(notes[0].Message, "producer provider-aws") ||
		notes[1].Code != refusal.AccountsUnchecked || !strings.Contains(notes[1].Message, "producer provider-gcp") ||
		notes[1].Command != "pacto block get producer/provider-gcp --detail install --registry reg.io/acme" || !strings.Contains(notes[1].Next, notes[1].Command) {
		t.Fatalf("%+v", notes)
	}
}
