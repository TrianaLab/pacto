package block

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// docPlanner drafts the producer declaration doc.
type docPlanner struct {
	fakePlanner
	doc []byte
}

func (d *docPlanner) Plan(ctx context.Context, c Change) (Plan, error) {
	p, err := d.fakePlanner.Plan(ctx, c)
	p.Declarations = d.doc
	return p, err
}

// listing answers a registry's listing with a partial note, an error or a
// cursor that does not advance.
type listing struct {
	*fakeRegistry
	partial string
	err     error
	stuck   bool
}

func (l listing) List(ctx context.Context, q ListQuery) (ListPage, error) {
	if l.err != nil {
		return ListPage{}, l.err
	}
	p, _ := l.fakeRegistry.List(ctx, q)
	p.Partial = l.partial
	if l.stuck {
		p.Next = "1"
	}
	return p, nil
}

const awsRepo = "reg.io/acme/platform/producers/provider-aws"

// offeringNaming is an offering whose producers file names ref.
func offeringNaming(name, digest, ref string) Block {
	return Block{Ref: Ref{Repo: "reg.io/acme/" + name, Digest: digest}, Kind: KindOffering, Name: name,
		Requires: []Requirement{{Kind: RequirementProducer, Name: "p", Observed: "k8s:x"}, {Kind: RequirementProducer, Name: "p", Ref: ref}}}
}

func deleteAws(a Action) Change {
	return Change{Kind: KindProducer, Name: "provider-aws", Registry: "reg.io/acme", Action: a}
}

func TestProducerKindRegistered(t *testing.T) {
	s := specOf(KindProducer)
	if s.Pending != "" || s.Adapter != "producer-installer" || s.InUseCode != refusal.BlockInUse || s.SchemaSource != SchemaProducerCRD ||
		len(s.Writes) != 6 || s.Writes[0] != (GVK{"pkg.crossplane.io", "v1", "Provider"}) || s.AuditPredicate != predicateSigned ||
		string(s.Document) != string(producer.SchemaBytes()) || len(s.Suite) != 1 || repoOf(KindProducer, "reg.io/acme", "provider-aws") != awsRepo {
		t.Fatalf("%+v", s)
	}
}

func TestProducerDeleteInUseIsBlockInUse(t *testing.T) {
	reg := (&fakeRegistry{}).add(offeringNaming("pg", "sha256:1", awsRepo+":1.14.0@sha256:a")).
		add(offeringNaming("cache", "sha256:2", "reg.io/acme/platform/producers/provider-gcp@sha256:b")).
		add(Block{Ref: Ref{Repo: "reg.io/acme/orders", Digest: "sha256:3"}, Kind: KindService})
	pl := &fakePlanner{}
	k := NewKernel(Options{Planners: map[Kind]Planner{KindProducer: pl}, Registry: reg})
	_, err := k.PlanChange(t.Context(), deleteAws(ActionDelete))
	r, _ := refusal.As(err)
	if codeOf(err) != refusal.BlockInUse || r.Path != awsRepo || !strings.Contains(r.Message, "in use by offering pg") || strings.Contains(r.Message, "cache") || len(pl.changes) != 0 {
		t.Fatal(err)
	}
	// Paging: a listing of one block a page still reads every offering.
	uses, err := producerInUse(t.Context(), k, Ref{Repo: awsRepo})
	if err != nil || len(uses) != 1 {
		t.Fatal(uses, err)
	}
	// The offerings are listed under the registry the producer is published
	// under: a listing with no registry reads nothing.
	lq := &listQueries{fakeRegistry: *reg}
	if _, err := producerInUse(t.Context(), NewKernel(Options{Registry: lq}), Ref{Repo: awsRepo}); err != nil || len(lq.got) == 0 || lq.got[0].Registry != "reg.io/acme" {
		t.Fatal(lq.got, err)
	}
}

func TestProducerInUsePartialListingIsUnknown(t *testing.T) {
	reg := (&fakeRegistry{}).add(offeringNaming("pg", "sha256:1", awsRepo+"@sha256:a"))
	for want, l := range map[string]Resolver{
		"read partially: index stale": listing{fakeRegistry: reg, partial: "index stale"},
		"registry down":               listing{fakeRegistry: reg, err: errors.New("registry down")},
		"did not advance past 1":      listing{fakeRegistry: reg, stuck: true},
		"no registry is configured":   nil,
	} {
		k := NewKernel(Options{Planners: map[Kind]Planner{KindProducer: &fakePlanner{}}, Registry: l})
		code := refusal.BlockInUse
		if l == nil {
			code = refusal.RegistryUnreadable // the read's own code, never a finding about what was not read (cold test r11 M13)
		}
		if _, err := k.PlanChange(t.Context(), deleteAws(ActionRetire)); codeOf(err) != code || !strings.Contains(err.Error(), "could not be read") || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %s %v", want, codeOf(err), err)
		}
	}
}

func TestProducerDeleteNeedsPerson(t *testing.T) {
	pl := &fakePlanner{}
	k := NewKernel(Options{Planners: map[Kind]Planner{KindProducer: pl}, Registry: &fakeRegistry{}})
	p, err := k.PlanChange(t.Context(), deleteAws(ActionDelete))
	if err != nil || !slices.Equal(p.NeedsPerson, []refusal.Code{refusal.DestructiveNeedsPerson}) || len(pl.changes) != 1 {
		t.Fatalf("%+v %v", p, err)
	}
}

// TestProducerPlanChecksTheDeclaration: a producer plan runs the kind's own
// check on the declaration it drafts, so a tag-only package is refused at
// plan, and a declaration that does not parse is ContractInvalid.
func TestProducerPlanChecksTheDeclaration(t *testing.T) {
	for want, file := range map[string]string{"BlockRefNotPinned@spec.package": "tag-only.yaml", "": "provider.yaml"} {
		doc, err := os.ReadFile("../producer/testdata/" + file)
		if err != nil {
			t.Fatal(err)
		}
		k := NewKernel(Options{Planners: map[Kind]Planner{KindProducer: &docPlanner{doc: doc}}})
		p, err := k.PlanChange(t.Context(), Change{Kind: KindProducer, Name: "provider-aws", Version: "1.14.0"})
		var got string
		if len(p.Refusals) > 0 {
			got = string(p.Refusals[0].Code) + "@" + p.Refusals[0].Path
		}
		if got != want || (want == "") != (err == nil) {
			t.Errorf("%s: %v %v", file, p.Refusals, err)
		}
	}
	got := producerDocCheck(t.Context(), nil, Block{Files: map[string][]byte{producer.File: []byte("kind: x")}})
	if len(got) != 1 || got[0].Code != refusal.ContractInvalid || got[0].Path != producer.File {
		t.Fatal(got)
	}
}

// TestKindSuiteJudgeIsNotRunAtPlan: a kind's own check that needs a port
// (judge, no run) is left to the suite, never run at plan.
func TestKindSuiteJudgeIsNotRunAtPlan(t *testing.T) {
	p := Plan{Change: Change{Kind: KindProducer}}
	if got := NewKernel(Options{}).checkDraft(t.Context(), KindSpec{Suite: []SuiteCheck{{n: 99}}}, &p); got != nil {
		t.Fatal(got)
	}
}

// TestRepoOfAReference: a block named by its own oci:// reference is
// published at that reference's repository, whatever the registry.
func TestRepoOfAReference(t *testing.T) {
	if got := repoOf(KindInterface, "reg.io/acme", "oci://reg.io/acme/interfaces/postgresql"); got != "reg.io/acme/interfaces/postgresql" {
		t.Fatalf("repoOf = %q", got)
	}
	if got := repoOf(KindService, "reg.io/acme", "invoices"); got != "reg.io/acme/invoices" {
		t.Fatalf("repoOf = %q", got)
	}
}
