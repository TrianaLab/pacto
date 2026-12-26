package refusal

import (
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

// TestFlagValue (unified audit R12-34): the value a CLI next step gives a
// flag, never a placeholder, is what the MCP next step carries there.
func TestFlagValue(t *testing.T) {
	r := New(RegistryUnreadable, "registry", "x").WithCLI("pacto block list --registry 127.0.0.1:5127/acme --kind offering, which reads the registry")
	if got := r.FlagValue("registry"); got != "127.0.0.1:5127/acme" {
		t.Fatal(got)
	}
	if got := r.FlagValue("kind"); got != "offering" {
		t.Fatal(got)
	}
	r.CLI = "pacto block list --registry " + RegistryPlaceholder
	if got := r.FlagValue("registry"); got != "" {
		t.Fatal(got)
	}
	r.CLI = "pacto block list --registry='reg.io/acme'"
	if got := r.FlagValue("registry"); got != "reg.io/acme" {
		t.Fatal(got)
	}
}

// TestFlagValueReadsOnlyACommand: prose that names a flag gives it no value.
func TestFlagValueReadsOnlyACommand(t *testing.T) {
	if got := New(BundleRepoMismatch, "--registry", "x").WithCLI("pass --registry the registry the bundle names").FlagValue("registry"); got != "" {
		t.Fatal(got)
	}
}
