package refusal

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestNextFillsEveryCode (unified audit R8-32, RC18): for every catalog code
// whose next step names the person's publish, the caller's state fills it:
// a plan saved as plan1.json names plan1.json and never plan.json, and a
// plan a pending draft holds names that draft's command. A code added to the
// catalog is held to it with no change here.
func TestNextFillsEveryCode(t *testing.T) {
	const pending = "pacto block publish --pending 1765447200-ab --registry ghcr.io/acme"
	n := 0
	for _, e := range Catalog() {
		for _, text := range []string{e.Next, e.Agent} {
			if !strings.Contains(text, PersonPublishCommand) && !strings.Contains(text, "plan.json") {
				continue
			}
			n++
			if got := (Next{PlanFile: "plan1.json"}).Fill(text); strings.Contains(got, "plan.json") || !strings.Contains(got, "plan1.json") {
				t.Errorf("%s: --out plan1.json still reads %q", e.Code, got)
			}
			if strings.Contains(text, PersonPublishCommand) {
				if got := (Next{Pending: pending}).Fill(text); !strings.Contains(got, pending) || strings.Contains(got, PersonPublishCommand) {
					t.Errorf("%s: a pending draft's next reads %q", e.Code, got)
				}
			}
		}
	}
	if n == 0 {
		t.Fatal("no catalog code names the person's publish: the property holds nothing")
	}
	// the default state changes nothing
	if got := (Next{}).Fill(PersonPublishCommand); got != PersonPublishCommand {
		t.Errorf("the default state: %q", got)
	}
	if !(Next{Pending: pending}).Written() || (Next{}).Written() {
		t.Error("Written")
	}
}

// TestUnpinnedCodesShareOneNextStep: a block's and an offering's unpinned
// reference name one next step, on the CLI and over MCP (unified audit
// R9-32: pacto lock on one surface, block list on the other).
func TestUnpinnedCodesShareOneNextStep(t *testing.T) {
	b, _ := Lookup(BlockRefNotPinned)
	o, _ := Lookup(OfferingRefNotPinned)
	if b.Next != o.Next || b.MCP != o.MCP || !strings.Contains(b.Next, "pacto lock") || !strings.Contains(b.Next, "pacto block list") {
		t.Fatalf("%q / %q\n%q / %q", b.Next, o.Next, b.MCP, o.MCP)
	}
}

// TestOwnerNextIsOneRuleOnBothSurfaces: an ExtensionOwnerMismatch names
// where the field moves, as a CLI command and an MCP call alike, and the
// catalog states the one field-owner rule (unified audit R9-26, R9-32).
func TestOwnerNextIsOneRuleOnBothSurfaces(t *testing.T) {
	e, _ := Lookup(ExtensionOwnerMismatch)
	if !strings.Contains(e.Next, FieldOwnersRule) || !strings.Contains(e.MCP, FieldOwnersRule) || !strings.HasPrefix(e.MCP, "pacto_") {
		t.Fatalf("%+v", e)
	}
	cli, mcp := OwnerNext("platform", "postgresql", "instances")
	if !strings.Contains(cli, "pacto block plan offering/postgresql --set 'adapterValues.instances=<value>'") ||
		!strings.HasPrefix(mcp, `pacto_block_plan {"kind":"offering","name":"postgresql","edit":{"adapterValues.instances":"<value>"}`) {
		t.Fatalf("%q %q", cli, mcp)
	}
	if cli, mcp := OwnerNext("consumer", "", "size"); !strings.Contains(cli, "values.extensions") || !strings.HasPrefix(mcp, "pacto_block_plan") {
		t.Fatalf("%q %q", cli, mcp)
	}
}

// TestForCommandKeepsARunnableNext (unified audit R11-32, RC18): a check
// that named its own runnable next step (a whole-document plan's schema
// read) keeps it, never the generic --values '<ask the person>'; and a
// generic values next names --values-json, since --values reads a file.
func TestForCommandKeepsARunnableNext(t *testing.T) {
	takes := func(string) bool { return true }
	argv := []string{"block", "plan", "policy/newgate", "--registry", "r/acme"}
	own := "pacto block get policy --detail schema lists the fields its document takes; plan again with the whole document as --values-json"
	if r := New(ArgumentInvalid, "values", "x").WithCLI(own).ForCommand(argv, takes); r.CLI != own {
		t.Errorf("a runnable next was replaced: %q", r.CLI)
	}
	r := New(ArgumentInvalid, "values", "x").ForCommand(argv, takes)
	if !strings.Contains(r.CLI, "--values-json") || strings.Contains(r.CLI, "--values ") {
		t.Errorf("generic values next: %q", r.CLI)
	}
	if r := New(ArgumentInvalid, "values", "x").ForCommand(append(argv, "--values", "f.yaml"), takes); strings.Contains(r.CLI, "--values-json") {
		t.Errorf("the caller passed --values: %q", r.CLI)
	}
}

// TestParameterHintIsOneRecord (unified audit R11-32, RC18): every source
// that names where an offering's parameters are listed names ParamsHint,
// the offering's input schema; no source names pacto fleet get for it,
// which is ambiguous where an interface shares the name and lists none.
func TestParameterHintIsOneRecord(t *testing.T) {
	root := "../.."
	bad := regexp.MustCompile(`fleet get[^\n]{0,40}lists the parameters`)
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() && (d.Name() == "node_modules" || d.Name() == "testdata" || strings.HasPrefix(d.Name(), ".")) {
			if d != nil && d.IsDir() && p != root {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		b, _ := os.ReadFile(p)
		if bad.Match(b) {
			t.Errorf("%s names pacto fleet get for an offering's parameters: use refusal.ParamsHint", p)
		}
		return nil
	})
	if h := ParamsHint("postgresql"); !strings.Contains(h, "pacto block get offering/postgresql --detail input_schema") || !strings.Contains(h, `pacto_block_get {"ref":"offering/postgresql","detail":"input_schema"}`) {
		t.Error(h)
	}
}
