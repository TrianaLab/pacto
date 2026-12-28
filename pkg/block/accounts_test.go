package block

import (
	"errors"
	"fmt"
	"path"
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

// TestAccountNotesThroughAnAdapter (unified audit R16-13): an adapter the
// offering binds brings the producers the registry holds that pin the
// package it installs, for the adapter's environments; a configuration
// that runs as no account stands for the producers of the packages it
// depends on. An adapter that does not resolve, or installs no package,
// adds none; a package no producer pins is unchecked with the producer
// plan that pins it as the next step; a bound producer that does not read
// is unchecked by name.
func TestAccountNotesThroughAnAdapter(t *testing.T) {
	k := packageKernel()
	reqs := []Requirement{
		{Kind: string(KindAdapter), Name: "adapters.production", Ref: "oci://reg.io/acme/adapters/pg/aws:1.0.0@sha256:a", Environments: []string{"production"}},
		{Kind: string(KindAdapter), Name: "adapters.staging", Ref: "reg.io/acme/adapters/missing@sha256:z"},
		{Kind: string(KindAdapter), Name: "adapters.qa", Ref: "reg.io/acme/adapters/pg/nopkg@sha256:n"},
		{Kind: string(KindAdapter), Name: "adapters.edge", Ref: "reg.io/acme/adapters/pg/orphan@sha256:o"},
		{Kind: RequirementProducer, Name: "dev", Ref: "reg.io/acme/producers/missing:1.0.0@sha256:z"},
	}
	notes := k.accountNotes(t.Context(), &Plan{Change: Change{Registry: "reg.io/acme"}}, producer.Binding{AllowedAccounts: []string{"123456789012"}}, reqs)
	orphan := "reg.io/acme/crossplane/orphan:1.0.0@sha256:" + strings.Repeat("e", 64)
	plan := CallOf(Change{Kind: KindProducer, Name: "orphan", Registry: "reg.io/acme"}, map[string]any{"values.package": orphan})
	if len(notes) != 3 || notes[0].Code != refusal.AccountsUnchecked || !strings.Contains(notes[0].Message, orphan) || notes[0].Command != plan.CLI || notes[0].MCP != plan.MCP ||
		notes[1].Code != refusal.AccountExcluded || !strings.Contains(notes[1].Message, "producer provider-aws") || !strings.Contains(notes[1].Message, "production") ||
		notes[2].Code != refusal.AccountsUnchecked || !strings.Contains(notes[2].Message, "producer missing") {
		t.Fatalf("%+v", notes)
	}
}

// TestPackageProducersAndTheirListing: a package with no digest is pinned
// by no producer, a provider stands for itself, a configuration whose
// dependencies no producer pins stands for itself, and the held producers
// are read across every page of the listing (none when it does not read).
func TestPackageProducersAndTheirListing(t *testing.T) {
	if got := packageProducers(nil, "reg.io/acme/crossplane/pg-aws:1.0.0"); got != nil {
		t.Fatalf("a package named with no digest is pinned by none: %+v", got)
	}
	prov := heldProducer{doc: producer.Doc{Name: "p", Spec: producer.Spec{Package: "x.io/p@sha256:p",
		Identity: []producer.Identity{{Member: "m", Cloud: "aws", Source: "IRSA", Principal: "arn:aws:iam::210987654321:role/r"}}}}}
	lone := heldProducer{doc: producer.Doc{Name: "c", Spec: producer.Spec{Package: "x.io/c@sha256:c", Dependencies: []producer.Package{{Type: "provider", Package: "x.io/gone@sha256:g"}}}}}
	if got := packageProducers([]heldProducer{prov, lone}, "x.io/p@sha256:p"); len(got) != 1 || got[0].doc.Name != "p" {
		t.Fatalf("a provider pinned stands for itself: %+v", got)
	}
	if got := packageProducers([]heldProducer{prov, lone}, "oci://x.io/c@sha256:c"); len(got) != 1 || got[0].doc.Name != "c" {
		t.Fatalf("a configuration whose dependencies no producer pins stands for itself: %+v", got)
	}
	paged := &fakeRegistry{}
	for i := range MaxListPage + 1 {
		paged.add(Block{Ref: Ref{Repo: fmt.Sprintf("reg.io/acme/producers/p%d", i), Digest: "sha256:p"}, Kind: KindProducer,
			Files: map[string][]byte{producer.File: []byte(fmt.Sprintf("kind: Producer\nname: p%d\nversion: 1.0.0\nspec: {type: provider, package: x.io/p%d@sha256:p}\n", i, i))}})
	}
	if got := NewKernel(Options{Registry: paged}).heldProducers(t.Context(), "reg.io/acme"); len(got) != MaxListPage+1 {
		t.Fatalf("producers on the second page: %d", len(got))
	}
	if NewKernel(Options{Registry: &fakeRegistry{listErr: errors.New("down")}}).heldProducers(t.Context(), "r") != nil {
		t.Fatal("a listing that does not read holds producers")
	}
}

// packageKernel is a kernel whose registry holds provider-aws (pinning its
// provider package, running as 210987654321 on eu-prod), the configuration
// pg-aws-config pinning the pg-aws package and depending on provider-aws,
// the pg-aws adapter of the postgresql interface installing that package,
// an adapter that installs none and one whose package no producer pins.
func packageKernel() *Kernel {
	provider := "xpkg.example.io/provider-aws:v1@sha256:" + strings.Repeat("a", 64)
	pkg := "reg.io/acme/crossplane/pg-aws:1.0.0@sha256:" + strings.Repeat("c", 64)
	prov := []byte("kind: Producer\nname: provider-aws\nversion: 1.0.0\nspec:\n  type: provider\n  package: " + provider + "\n  identity:\n" +
		"    - {member: eu-prod, cloud: aws, source: IRSA, principal: \"arn:aws:iam::210987654321:role/crossplane\"}\n" +
		"    - {member: eu-dev, cloud: aws, source: IRSA, principal: \"not-an-arn\"}\n")
	conf := []byte("kind: Producer\nname: pg-aws-config\nversion: 1.0.0\nspec:\n  type: configuration\n  package: " + pkg + "\n  dependencies:\n    - {type: provider, package: " + provider + "}\n")
	adapter := func(repo, digest, producers string) Block {
		return Block{Ref: Ref{Repo: repo, Version: "1.0.0", Digest: digest}, Kind: KindAdapter, Name: path.Base(repo), Version: "1.0.0",
			Requires: []Requirement{{Kind: string(KindInterface), Name: "postgresql"}}, Files: map[string][]byte{ProducersFile: []byte(producers)}}
	}
	target := "target: {apiVersion: x.io/v1, kind: PostgreSQL}\n"
	reg := (&fakeRegistry{}).add(Block{Ref: Ref{Repo: "reg.io/acme/producers/provider-aws", Version: "1.0.0", Digest: "sha256:p"}, Kind: KindProducer, Name: "provider-aws",
		Files: map[string][]byte{producer.File: prov}}).
		add(Block{Ref: Ref{Repo: "reg.io/acme/producers/pg-aws-config", Version: "1.0.0", Digest: "sha256:k"}, Kind: KindProducer, Name: "pg-aws-config",
			Files: map[string][]byte{producer.File: conf}}).
		add(adapter("reg.io/acme/adapters/pg/aws", "sha256:a", "producer: oci://"+pkg+"\n"+target)).
		add(adapter("reg.io/acme/adapters/pg/nopkg", "sha256:n", target)).
		add(adapter("reg.io/acme/adapters/pg/orphan", "sha256:o", "producer: oci://reg.io/acme/crossplane/orphan:1.0.0@sha256:"+strings.Repeat("e", 64)+"\n"+target))
	return NewKernel(Options{Registry: reg})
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
			packageKernel().producersOf(t.Context(), p)
			notes := accountNotesOf(p)
			bind := CallOf(p.Change, map[string]any{"adapter": "oci://reg.io/acme/adapters/pg/aws:1.0.0@sha256:a"}) // the first pinned adapter listed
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

// TestAccountsBindStepConverges (unified audit R16-13): following the
// unchecked note's run line, which binds the adapter of the offering's
// interface, judges allowedAccounts against the producer that adapter
// brings: ACCOUNT_EXCLUDED naming provider-aws, never a second "binds
// none" with the same step.
func TestAccountsBindStepConverges(t *testing.T) {
	k := packageKernel()
	p := unboundOffering("")
	k.producersOf(t.Context(), p)
	first := accountNotesOf(p)
	if len(first) != 1 || first[0].Code != refusal.AccountsUnchecked {
		t.Fatalf("the first plan: %+v", first)
	}
	adapter := "oci://reg.io/acme/adapters/pg/aws:1.0.0@sha256:a"
	if first[0].Command != CallOf(p.Change, map[string]any{"adapter": adapter}).CLI {
		t.Fatalf("the run line binds another adapter: %s", first[0].Command)
	}
	next := unboundOffering("adapter: " + adapter + "\n")
	next.Change = withSet(p.Change, map[string]any{"adapter": adapter})
	k.producersOf(t.Context(), next)
	notes := accountNotesOf(next)
	if len(notes) != 1 || notes[0].Code != refusal.AccountExcluded || !strings.Contains(notes[0].Message, "producer provider-aws") || !strings.Contains(notes[0].Message, "210987654321") {
		t.Fatalf("following the run line does not converge: %+v", notes)
	}
}
