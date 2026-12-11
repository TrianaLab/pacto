package block

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// draftDecl is the pacto.yaml an inferred offering's accept would publish:
// one inline configuration, one interface and one check.
const draftDecl = `pactoVersion: "2.5"
service: {name: pg, version: 1.2.0, offering: pg}
interfaces:
  - {name: sql, type: grpc, ref: interfaces/sql.proto}
configurations:
  - {name: provisioning, schema: configuration/provisioning.schema.json}
`

// draftPlan is a plan whose declarations are draftDecl, with schema as its
// configuration schema file ("" for none) and no version on its change.
func draftPlan(schema string) Plan {
	files := map[string][]byte{"composition.yaml": []byte("patches:\n  - {fromFieldPath: spec.sa, toFieldPath: spec.forProvider.serviceAccountName}\n")}
	if schema != "" {
		files["configuration/provisioning.schema.json"] = []byte(schema)
	}
	return Plan{Kind: KindOffering, Name: "pg", Declarations: []byte(draftDecl), Files: files,
		Change: Change{Kind: KindOffering, Name: "pg", Registry: "reg.io/acme"}}
}

// TestDraftReadsItsDeclarations: a draft is read as a published block is,
// at the version its declarations declare when the change names none, its
// parameters from the configuration schema it drafts.
func TestDraftReadsItsDeclarations(t *testing.T) {
	b := draftOf(draftPlan(`{"type":"object","properties":{"sa":{"type":"string"}}}`))
	if b.Version != "1.2.0" || b.Ref.Version != "1.2.0" || b.Contract != "2.5" || b.Params == nil || b.ParamsUnread != "" ||
		len(b.Produces) != 1 || b.Ref.Repo != "reg.io/acme/pg" {
		t.Fatalf("%+v", b)
	}
	// A schema file the draft does not hold leaves the parameters unread.
	if b := draftOf(draftPlan("")); b.Params != nil || !strings.Contains(b.ParamsUnread, "does not hold") {
		t.Fatalf("%+v", b)
	}
	// Declarations that do not parse read nothing, at the change's version.
	p := draftPlan("")
	p.Declarations, p.Change.Version = []byte("service: ["), "2.0.0"
	if b := draftOf(p); b.Version != "2.0.0" || !strings.Contains(b.ParamsUnread, "do not parse") {
		t.Fatalf("%+v", b)
	}
}

// TestDraftedPrivilegedNeedsPerson: an offering whose planner drafts no
// parameter schema of its own (the inferred start) is still judged on the
// configuration schema its declarations name: a privileged field needs a
// person.
func TestDraftedPrivilegedNeedsPerson(t *testing.T) {
	p := draftPlan(`{"type":"object","additionalProperties":false,"properties":{"sa":{"type":"string","x-pacto-tier":"tunable","enum":["app","reader"]}}}`)
	if refused := NewKernel(Options{}).checkDraft(t.Context(), bindingSpec(nil), &p); len(refused) != 0 || !slices.Equal(p.NeedsPerson, []refusal.Code{refusal.ParameterPrivileged}) {
		t.Fatalf("%+v %v", refused, p.NeedsPerson)
	}
}

// TestTestPlanWithoutVersion: a change that names no version (a workload
// start) is tested at the version its declarations declare: check 1 never
// fails on an empty version.
func TestTestPlanWithoutVersion(t *testing.T) {
	pl := &declPlanner{}
	k := NewKernel(Options{Planners: map[Kind]Planner{KindService: pl}, Registry: &fakeRegistry{}})
	c := Change{Kind: KindService, Name: "invoices", Registry: "reg.io/acme"}
	rep := k.TestPlan(t.Context(), Plan{Kind: KindService, Name: "invoices", Change: c, IntentDigest: "sha256:decl"}, TestOptions{})
	if rep.Checks[0].Verdict == VerdictFailed || rep.Ref.Version != "1.0.0" {
		t.Fatalf("%+v", rep.Checks[0])
	}
}

// declPlanner plans a service whose declarations declare version 1.0.0.
type declPlanner struct{ fakePlanner }

func (d *declPlanner) Plan(_ context.Context, c Change) (Plan, error) {
	return Plan{Name: c.Name, Declarations: []byte("pactoVersion: \"2.5\"\nservice: {name: invoices, version: 1.0.0}\n"), IntentDigest: "sha256:decl"}, nil
}

// TestFromBundleKinds: a golden path, a service with configuration refs and
// an offering whose parameters are a ref or several configurations.
func TestFromBundleKinds(t *testing.T) {
	ref := contract.Configuration{Name: "db", Ref: "oci://reg.io/acme/db:1.0.0@sha256:a"}
	gp := FromBundle(Ref{}, &contract.Contract{Service: contract.Service{Name: "http", Template: &contract.Template{}}}, nil)
	svc := FromBundle(Ref{}, &contract.Contract{Service: contract.Service{Name: "api"}, Configurations: []contract.Configuration{ref}}, nil)
	byRef := FromBundle(Ref{}, &contract.Contract{Service: contract.Service{Offering: "pg"}, Configurations: []contract.Configuration{ref}}, nil)
	two := FromBundle(Ref{}, &contract.Contract{Service: contract.Service{Offering: "pg"}, Configurations: []contract.Configuration{ref, ref}}, nil)
	none := FromBundle(Ref{}, &contract.Contract{Service: contract.Service{Offering: "pg"}}, nil)
	if gp.Kind != KindGoldenPath || svc.Kind != KindService || len(svc.Requires) != 1 || !strings.Contains(byRef.ParamsUnread, "takes its schema") ||
		!strings.Contains(two.ParamsUnread, "2 configurations") || none.Params != nil || none.ParamsUnread != "" {
		t.Fatalf("%+v\n%+v\n%+v\n%+v\n%+v", gp, svc, byRef, two, none)
	}
}

// TestFromBundleRecordsWrapOrigin: an offering whose producers file adopts
// what runs (a wrap's draft) reads as wrapped, on every surface that shows
// a block's origin; any other offering records no origin of its own.
func TestFromBundleRecordsWrapOrigin(t *testing.T) {
	c := &contract.Contract{PactoVersion: "2.5", Service: contract.Service{Name: "web", Version: "0.1.0", Offering: "web"}}
	if b := FromBundle(Ref{Repo: "reg.io/acme/web"}, c, map[string][]byte{ProducersFile: []byte("adopts: true\n")}); b.Provenance.Origin != OriginWrapped {
		t.Fatalf("a wrap's draft: %+v", b.Provenance)
	}
	if b := FromBundle(Ref{Repo: "reg.io/acme/web"}, c, nil); b.Provenance.Origin != "" {
		t.Fatalf("no producers file: %+v", b.Provenance)
	}
}
