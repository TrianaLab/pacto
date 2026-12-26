package block

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// refPlanner drafts a contract that requires, as the interface it
// implements, the first string its change's edit sets: the draft a
// ref-bearing edit writes.
type refPlanner struct{ fakePlanner }

func (f *refPlanner) Plan(_ context.Context, c Change) (Plan, error) {
	ref := ""
	for _, v := range c.Edit.Set {
		ref = stringLeaves(v)[0]
	}
	decl := "pactoVersion: \"2.6\"\nservice:\n  name: " + c.Name + "\n  version: 1.1.0\n  owner:\n    team: platform\n  implements:\n    ref: " + ref + "\n    adapter: a\n"
	if c.Kind == KindOffering {
		decl = strings.Replace(strings.Replace(decl, "  version:", "  offering: "+c.Name+"\n  version:", 1), "    adapter: a\n", "", 1)
	}
	return Plan{Declarations: []byte(decl), Files: f.files, IntentDigest: "sha256:intent"}, nil
}

// refEditPaths are the edit paths of kind that write a block reference.
func refEditPaths(spec KindSpec) []string {
	var out []string
	for _, p := range spec.EditPaths {
		if p == "implements" || p == "adapter" || p == "producer" || strings.HasSuffix(p, ".ref") || strings.HasPrefix(p, "adapterByClass") || strings.HasPrefix(p, "dependencies.") {
			out = append(out, strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(p, "<env>", "dev"), "<class>", "small"), "<name>", "db"))
		}
	}
	return out
}

// TestPlanAndTestAgreeOnEditedRefs (unified audit RC95, R13-15): for every
// block kind and every edit path that writes a block reference, a bogus,
// an unpinned, an unpublished and a valid reference reach the same verdict
// and the same first refusal code at plan as the conformance suite's
// composition check reaches on the same draft. The CLI and MCP plan and
// test through these two kernel calls alone, so they agree on both
// surfaces. A service keeps its profile rule (UnpinnedOfferings).
func TestPlanAndTestAgreeOnEditedRefs(t *testing.T) {
	iface := pinned("reg.io/acme/interfaces/pg")
	iface.Version = "1.1.0"
	reg := (&fakeRegistry{}).add(Block{Ref: iface, Kind: KindInterface, Name: "pg", Version: "1.1.0"})
	refs := map[string]string{
		"bogus":       "bogus",
		"unpinned":    "oci://reg.io/acme/interfaces/pg:1.1.0",
		"unpublished": "oci://reg.io/acme/interfaces/pg:9.0.0@sha256:0000",
		"valid":       "oci://" + iface.String(),
	}
	checked := 0
	for _, spec := range Kinds() {
		if spec.Kind == KindService || slices.Contains(WholeDocumentKinds, spec.Kind) || spec.Pending != "" {
			continue
		}
		for _, path := range refEditPaths(spec) {
			for name, ref := range refs {
				fp := &refPlanner{fakePlanner{files: observed}} // an offering names what produces it
				k := NewKernel(Options{Planners: map[Kind]Planner{spec.Kind: fp}, Registry: reg})
				c := Change{Kind: spec.Kind, Name: "x", Registry: "reg.io/acme", Edit: &Edit{Set: map[string]any{path: ref}}}
				p, err := k.PlanChange(t.Context(), c)
				d, _ := fp.Plan(t.Context(), withOCIRefs(c))
				d.Kind, d.Name, d.Change = c.Kind, c.Name, c
				suite := compositionCheck(t.Context(), k, draftOf(d))
				planCode, testCode := refusal.Code(""), refusal.Code("")
				if r, ok := refusal.As(err); ok {
					planCode = r.Code
				}
				if len(suite) > 0 {
					testCode = suite[0].Code
				}
				if planCode != testCode {
					t.Errorf("%s %s=%s (%s): plan %q (%v), test %q (%v)", spec.Kind, path, ref, name, planCode, err, testCode, suite)
				}
				if name == "valid" && (err != nil || p.IntentDigest == "") {
					t.Errorf("%s %s valid: %v", spec.Kind, path, err)
				}
				checked++
			}
		}
	}
	if checked == 0 {
		t.Fatal("no kind has an edit path that writes a reference")
	}
}

// TestPlatformValueOnACoreFieldNamesTheInterface (unified audit R13-33,
// RC80): a platform value an offering sets on a field teams fill is
// refused at the level that owns it, the interface, and its next step is
// the interface's defaults edit with the caller's value, on the CLI and
// over MCP alike; never the offering's plan again with nothing set. A
// field the core does not declare keeps its refusal as it is.
func TestPlatformValueOnACoreFieldNamesTheInterface(t *testing.T) {
	oc := &contract.Contract{Service: contract.Service{Name: "postgresql", Offering: "postgresql",
		Implements: &contract.Implements{Ref: "oci://reg.io/acme/interfaces/postgresql:1.1.0@sha256:x"}},
		Configurations: []contract.Configuration{{Name: "provisioning", Schema: "core.json"}}}
	files := map[string][]byte{"core.json": []byte(`{"type":"object","properties":{"storageGi":{"type":"integer","default":10,"x-pacto-tier":"tunable"}}}`)}
	b := producer.Binding{AdapterValues: map[string]any{"storageGi": 20, "nope": 1}}
	got := atOwningLevel(oc, files, b, []refusal.Refusal{
		*refusal.New(refusal.ParameterNotDeclared, "adapterValues.storageGi", "no platform field"),
		*refusal.New(refusal.ParameterNotDeclared, "adapterValues.nope", "no platform field")})
	r := got[0]
	if !strings.HasPrefix(r.CLI, "pacto block plan interface/postgresql ") || !strings.Contains(r.CLI, "core.properties.storageGi") || !strings.Contains(r.CLI, `"default":20`) ||
		!strings.Contains(r.CLI, "--registry reg.io/acme") || !strings.Contains(r.Message, LevelName(3)) {
		t.Fatalf("the core field: %+v", r)
	}
	if !strings.HasPrefix(r.MCP, "pacto_block_plan ") || !strings.Contains(r.MCP, `"kind":"interface"`) || !strings.Contains(r.MCP, "core.properties.storageGi") {
		t.Fatalf("the MCP next: %s", r.MCP)
	}
	if got[1].Corrected || strings.Contains(got[1].CLI, "interface/") {
		t.Fatalf("a field the core does not declare: %+v", got[1])
	}
}

// TestBareNameSuggestsTheKindRef (unified audit R13-34, RC18): a bare name
// read under a known registry is refused with the kind-qualified ref as
// its next step, an offering first, the registry filled on the CLI and
// over MCP alike; a name the index does not list keeps the listing, still
// with the registry filled on both. Neither repeats the failing call.
func TestBareNameSuggestsTheKindRef(t *testing.T) {
	reg := (&fakeRegistry{}).add(Block{Ref: pinned("reg.io/acme/interfaces/postgresql"), Kind: KindInterface, Name: "postgresql"}).
		add(Block{Ref: pinned("reg.io/acme/postgresql"), Kind: KindOffering, Name: "postgresql"})
	k := NewKernel(Options{Registry: reg})
	_, err := k.RefOf(t.Context(), "reg.io/acme", "postgresql")
	r, ok := refusal.As(err)
	if !ok || r.CLI != "pacto block get offering/postgresql --registry reg.io/acme" || r.MCP != `pacto_block_get {"ref":"offering/postgresql","registry":"reg.io/acme"}` ||
		!strings.Contains(r.Message, "interface/postgresql") {
		t.Fatalf("a listed name: %+v", r)
	}
	_, err = k.RefOf(t.Context(), "reg.io/acme", "nothing")
	if r, ok = refusal.As(err); !ok || strings.Contains(r.CLI+r.MCP, refusal.RegistryPlaceholder) || !strings.Contains(r.MCP, `"registry":"reg.io/acme"`) || !strings.Contains(r.CLI, "--registry reg.io/acme") {
		t.Fatalf("a name the index does not list: %+v", r)
	}
	if got, err := k.RefOf(t.Context(), "reg.io/acme", "settings"); err != nil || got.Repo != "settings" {
		t.Fatalf("a whole document by name: %v %v", got, err)
	}
}
