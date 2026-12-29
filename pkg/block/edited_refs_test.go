package block

import (
	"context"
	"errors"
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

// TestImplementsRefusalPinsTheInterfaceNow (unified audit R13-15, RC95): an adapter edit whose implements names an
// interface revision that does not resolve is refused at edit.implements, and its next step is the same plan pinned to
// the newest published revision of the interface the adapter's published head implements now.
func TestImplementsRefusalPinsTheInterfaceNow(t *testing.T) {
	iface := Ref{Repo: "reg.io/acme/interfaces/pg", Version: "1.1.0", Digest: "sha256:pg11"}
	reg := (&fakeRegistry{}).add(Block{Ref: iface, Kind: KindInterface, Name: "pg", Version: "1.1.0"}).
		add(Block{Ref: Ref{Repo: "reg.io/acme/x", Version: "1.0.0", Digest: "sha256:x10"}, Kind: KindAdapter, Name: "x", Version: "1.0.0",
			Requires: []Requirement{{Kind: string(KindInterface), Name: "pg", Ref: "oci://reg.io/acme/interfaces/pg:1.0.0@sha256:pg10"}}})
	k := NewKernel(Options{Planners: map[Kind]Planner{KindAdapter: &refPlanner{fakePlanner{files: observed}}}, Registry: reg})
	c := Change{Kind: KindAdapter, Name: "x", Registry: "reg.io/acme", Edit: &Edit{Set: map[string]any{"implements": "oci://reg.io/acme/interfaces/pg:9.0.0@sha256:0000"}}}
	_, err := k.PlanChange(t.Context(), c)
	r, ok := refusal.As(err)
	now := "oci://reg.io/acme/interfaces/pg:1.1.0@sha256:pg11"
	if !ok || r.Path != "edit.implements" || !strings.HasSuffix(r.Message, "the newest revision of the interface x implements is "+now+".") || !strings.Contains(r.CLI, now) {
		t.Fatalf("refusal = %+v", r)
	}
}

// TestNewestPinnedReadsOrNothing: the newest pinned revision of a repository, and "" whenever any of it does not read
// (no registry, an unreadable head, nothing published, a head that does not resolve); an adapter whose published head
// does not read, or implements nothing, offers no pin.
func TestNewestPinnedReadsOrNothing(t *testing.T) {
	ctx := t.Context()
	iface := Ref{Repo: "reg.io/acme/interfaces/pg", Version: "1.1.0", Digest: "sha256:pg11"}
	reg := (&fakeRegistry{}).add(Block{Ref: iface, Kind: KindInterface, Name: "pg", Version: "1.1.0"})
	if got := NewKernel(Options{Registry: reg}).NewestPinned(ctx, "oci://reg.io/acme/interfaces/pg"); got != "oci://reg.io/acme/interfaces/pg:1.1.0@sha256:pg11" {
		t.Errorf("newest = %q", got)
	}
	for name, k := range map[string]*Kernel{
		"no registry":     NewKernel(Options{}),
		"unreadable head": NewKernel(Options{Registry: &fakeRegistry{headErr: errors.New("down")}}),
		"nothing there":   NewKernel(Options{Registry: &fakeRegistry{}}),
		"head unresolved": NewKernel(Options{Registry: &fakeRegistry{blocks: reg.blocks, order: reg.order, err: errors.New("down")}}),
	} {
		if got := k.NewestPinned(ctx, iface.Repo); got != "" {
			t.Errorf("%s: %q", name, got)
		}
	}
	x := Change{Kind: KindAdapter, Name: "x", Registry: "reg.io/acme"}
	bare := (&fakeRegistry{}).add(Block{Ref: Ref{Repo: "reg.io/acme/x", Digest: "sha256:x"}, Kind: KindAdapter, Name: "x"})
	for name, k := range map[string]*Kernel{
		"no head":           NewKernel(Options{Registry: &fakeRegistry{}}),
		"head unresolved":   NewKernel(Options{Registry: &fakeRegistry{blocks: bare.blocks, order: bare.order, err: errors.New("down")}}),
		"implements no one": NewKernel(Options{Registry: bare}),
	} {
		if got := k.implementedNow(ctx, x); got != "" {
			t.Errorf("%s: %q", name, got)
		}
	}
}

// TestStringLeavesAtAnyDepth: every string an edit's value holds, in a map (by sorted key) or a list.
func TestStringLeavesAtAnyDepth(t *testing.T) {
	got := stringLeaves(map[string]any{"b": []any{"y", 1, map[string]any{"z": "z"}}, "a": "x"})
	if !slices.Equal(got, []string{"x", "y", "z"}) {
		t.Fatalf("leaves = %v", got)
	}
}

// TestOfferingUnpinnedAdapterIsTheBindingsRefusal: an offering edit that sets an unpinned adapter reference is refused
// once, by the binding's own check (OfferingRefNotPinned), never a second time by the edited-reference resolver.
func TestOfferingUnpinnedAdapterIsTheBindingsRefusal(t *testing.T) {
	p := Plan{Kind: KindOffering, Name: "pg", Change: Change{Kind: KindOffering, Name: "pg", Edit: &Edit{Set: map[string]any{"adapter": "oci://reg.io/acme/adapters/pg/rds:1.0.0"}}},
		Declarations: []byte("pactoVersion: \"2.6\"\nservice:\n  name: pg\n  offering: pg\n  version: 1.0.0\n  owner:\n    team: platform\n"),
		Files:        map[string][]byte{ProducersFile: []byte("adapter: oci://reg.io/acme/adapters/pg/rds:1.0.0\n")}}
	reqs := draftOf(p).Requires
	if !slices.ContainsFunc(reqs, func(q Requirement) bool { return q.Kind == string(KindAdapter) && q.Ref != "" }) {
		t.Fatalf("the draft requires no adapter by reference: %+v", reqs)
	}
	if refs, iface := editedRequires(p); len(refs) != 0 || iface != "" {
		t.Fatalf("edited refs = %v %q", refs, iface)
	}
}

// TestEnvironmentValueOnACoreFieldNamesTheInterface: an environment's platform value on a field teams fill is refused at
// the interface the same way, with the value that environment set, and an interface published outside interfaces/ is
// planned under the registry it sits in.
func TestEnvironmentValueOnACoreFieldNamesTheInterface(t *testing.T) {
	oc := &contract.Contract{Service: contract.Service{Name: "postgresql", Offering: "postgresql",
		Implements: &contract.Implements{Ref: "oci://reg.io/acme/pg-core:1.1.0@sha256:x"}},
		Configurations: []contract.Configuration{{Name: "provisioning", Schema: "core.json"}}}
	files := map[string][]byte{"core.json": []byte(`{"type":"object","properties":{"storageGi":{"type":"integer","default":10}}}`)}
	b := producer.Binding{Adapters: map[string]producer.AdapterBinding{"dev": {Values: map[string]any{"storageGi": 30}}}}
	r := atOwningLevel(oc, files, b, []refusal.Refusal{*refusal.New(refusal.ParameterNotDeclared, "adapters.dev.values.storageGi", "no platform field")})[0]
	if !strings.HasPrefix(r.CLI, "pacto block plan interface/pg-core ") || !strings.Contains(r.CLI, `"default":30`) || !strings.Contains(r.CLI, "--registry reg.io/acme") {
		t.Fatalf("the environment's core field: %+v", r)
	}
}

// TestBareNameUnlistedWhenTheIndexDoesNotRead: a bare name whose index listing does not read keeps the unpinned
// reference's refusal and its listing as the next step.
func TestBareNameUnlistedWhenTheIndexDoesNotRead(t *testing.T) {
	k := NewKernel(Options{Registry: &fakeRegistry{listErr: errors.New("down")}})
	_, err := k.RefOf(t.Context(), "reg.io/acme", "postgresql")
	if r, ok := refusal.As(err); !ok || r.Code != refusal.BlockRefNotPinned || !strings.Contains(r.CLI, "--registry reg.io/acme") {
		t.Fatalf("refusal = %+v", r)
	}
}

// TestAdaptersFollowNamesTheInterfacesRegistry: an interface change named by its own reference, with no registry, says
// which adapters must follow under the registry its repository sits in.
func TestAdaptersFollowNamesTheInterfacesRegistry(t *testing.T) {
	name := "oci://reg.io/acme/interfaces/postgresql"
	p := Plan{Kind: KindInterface, Name: name, Diff: diffOf("schema.properties.x"),
		Change: Change{Kind: KindInterface, Name: name, Edit: &Edit{Set: map[string]any{"core.properties.x": map[string]any{}}}}}
	NewKernel(Options{}).adaptersFollow(t.Context(), &p)
	if len(p.Notes) != 1 || p.Notes[0].Command != "pacto block list --kind adapter --registry reg.io/acme" {
		t.Fatalf("notes = %+v", p.Notes)
	}
}
