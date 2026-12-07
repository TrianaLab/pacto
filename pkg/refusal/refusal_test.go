package refusal

import (
	"encoding/json"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func catalogCodes() []string {
	out := make([]string, len(catalog))
	for i, e := range catalog {
		out[i] = string(e.Code)
	}
	return out
}

func entry(t *testing.T, c Code) Entry {
	t.Helper()
	for _, e := range catalog {
		if e.Code == c {
			return e
		}
	}
	t.Fatalf("%s is not in the catalog", c)
	return Entry{}
}

// TestCodesAreAppendOnly pins the catalog to testdata/codes.txt: a removed,
// renamed or reordered code fails, and so does a catalog code the file lacks.
func TestCodesAreAppendOnly(t *testing.T) {
	raw, err := os.ReadFile("testdata/codes.txt")
	if err != nil {
		t.Fatal(err)
	}
	pinned := strings.Fields(string(raw))
	if got := catalogCodes(); !slices.Equal(got, pinned) {
		t.Fatalf("catalog codes differ from testdata/codes.txt (append only, same order):\ncatalog %v\npinned  %v", got, pinned)
	}
}

func TestCatalogCodesUnique(t *testing.T) {
	seen := map[Code]bool{}
	for _, e := range catalog {
		if seen[e.Code] {
			t.Errorf("%s appears twice", e.Code)
		}
		seen[e.Code] = true
	}
}

func TestCatalogGroupedByFamily(t *testing.T) {
	last := -1
	for _, e := range catalog {
		i := slices.Index(Families, e.Family)
		if i < 0 || i < last {
			t.Fatalf("%s: family %q out of order", e.Code, e.Family)
		}
		last = i
	}
}

func TestEveryEntryHasNext(t *testing.T) {
	mcpFamilies := []Family{FamilyWrite, FamilyPublish, FamilyApply, FamilyProvision, FamilyParameters, FamilyDelivery, FamilyMember, FamilyCall}
	for _, e := range catalog {
		if e.Next == "" || e.Meaning == "" {
			t.Errorf("%s has no next step or meaning", e.Code)
		}
		if slices.Contains(mcpFamilies, e.Family) && e.MCP == "" {
			t.Errorf("%s (family %s) names no MCP tool", e.Code, e.Family)
		}
	}
}

func TestCatalogWording(t *testing.T) {
	banned := regexp.MustCompile(`(?i)\b(impossible|proves?)\b`)
	for _, e := range catalog {
		for _, s := range []string{e.Meaning, e.Next, e.MCP} {
			if banned.MatchString(s) {
				t.Errorf("%s: %q", e.Code, s)
			}
		}
		if e.Family != FamilyCall && !strings.HasPrefix(e.Meaning, "Pacto checked") {
			t.Errorf("%s: a meaning names the check Pacto ran: %q", e.Code, e.Meaning)
		}
	}
}

// TestConsumableNextNamesConsumableTool: a next step that lists consumable
// offerings sends an agent to the tool that takes consumable, as the CLI
// flag does (surface parity: fleet offerings --consumable is
// pacto_fleet_entities.consumable).
func TestConsumableNextNamesConsumableTool(t *testing.T) {
	for _, e := range catalog {
		if strings.Contains(e.Next, "--consumable") && e.MCP != "pacto_fleet_entities" {
			t.Errorf("%s: next names --consumable but MCP is %q", e.Code, e.MCP)
		}
	}
}

// TestNamespaceNotOwnedClaimsOnlyTheGuard: the guard checks identity on the
// kinds the adapter may create and refuses when the authorizer fails, so the
// meaning names no accepted offering and says Pacto may not have told.
func TestNamespaceNotOwnedClaimsOnlyTheGuard(t *testing.T) {
	m := entry(t, NamespaceNotOwned).Meaning
	if strings.Contains(m, "accepted offering") || !strings.Contains(m, "the Crossplane adapter may create") || !strings.Contains(m, "could not tell") {
		t.Errorf("meaning = %q", m)
	}
}

func TestCatalogHoldsAmendmentCodes(t *testing.T) {
	for _, c := range []Code{OfferingNotAccepted, OfferingSchemaOpen, ParameterNotDeclared, ParameterOutOfRange,
		ClassNotOffered, TierNotTunable, RawInfraInArtifact, DestructiveNeedsPerson, ProviderCannotSatisfy, NamespaceNotOwned} {
		entry(t, c)
	}
}

func TestCodeSchemaEnumIsCatalog(t *testing.T) {
	s := CodeSchema()
	refusals := slices.DeleteFunc(catalogCodes(), func(c string) bool { return slices.Contains(CodesOf(FamilyInfo), Code(c)) })
	if s["type"] != "string" || !slices.Equal(s["enum"].([]string), refusals) ||
		!strings.Contains(s["description"].(string), CatalogVersion) {
		t.Fatalf("CodeSchema = %v", s)
	}
}

func TestCatalogIsACopy(t *testing.T) {
	c := Catalog()
	c[0].Code = "Changed"
	if catalog[0].Code == "Changed" || len(c) != len(catalog) {
		t.Fatal("Catalog returned the table itself")
	}
}

func TestNoClosestCodes(t *testing.T) {
	for _, c := range []Code{OutOfScope, NotFound, NotHeld, ClusterNotReviewable, RemoteClusterReadOnly, LoginRequired} {
		if !entry(t, c).NoClosest {
			t.Errorf("%s names scope and must carry NoClosest", c)
		}
	}
	for _, e := range catalog {
		if e.Family == FamilySignIn && !e.NoClosest {
			t.Errorf("sign-in code %s must carry NoClosest", e.Code)
		}
	}
}

func TestPersonCodesFlagged(t *testing.T) {
	for _, c := range []Code{AgentsMayNotApprove, ApproveFromCLI, OverrideFromCLI, FreshLoginRequired, OwnerSignerNotPerson,
		DestructiveNeedsPerson, NoPrincipal, SelfPrincipal, NotAPerson} {
		if !entry(t, c).Person {
			t.Errorf("%s is a person code", c)
		}
	}
}

// TestForeignWriterNamesTheHandover: the freeze a promote raises over a
// version field it did not write says how a person hands the field to Pacto.
func TestForeignWriterNamesTheHandover(t *testing.T) {
	e := entry(t, ForeignWriter)
	if e.Family != FamilyDelivery || !e.Person {
		t.Fatalf("ForeignWriter = %+v", e)
	}
	for _, want := range []string{"observe", "apply-ref", "--to advise", "--type unfreeze"} {
		if !strings.Contains(e.Next, want) {
			t.Errorf("next %q does not name %q", e.Next, want)
		}
	}
}

func TestRefusedJSONKeepsKeys(t *testing.T) {
	blob, err := json.Marshal(&Refusal{Code: PlanStale, Message: "the plan changed", CLI: "pacto block plan service --start workload:x"})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(blob), `{"code":"PlanStale","path":"","message":"the plan changed","cli":"pacto block plan service --start workload:x"}`; got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestError(t *testing.T) {
	if got := (&Refusal{Message: "m"}).Error(); got != "m" {
		t.Errorf("no path: %q", got)
	}
	if got := (&Refusal{Path: "--registry", Message: "m"}).Error(); got != "--registry: m" {
		t.Errorf("path: %q", got)
	}
}

func TestMeaningsDocumentCoversCatalog(t *testing.T) {
	doc := MeaningsDocument()
	codes := doc["codes"].([]map[string]any)
	if doc["$id"] != CatalogVersion || len(codes) != len(catalog) {
		t.Fatalf("%v %d", doc["$id"], len(codes))
	}
	for i, e := range catalog {
		c := codes[i]
		if c["code"] != e.Code || c["meaning"] != e.Meaning || c["next"] != e.Next || c["mcp"] != e.MCP ||
			c["family"] != e.Family || c["person"] != e.Person {
			t.Errorf("%v", c)
		}
	}
}

// TestInfoCodesNeverRefuse: a note of family info never builds a refusal
// and no refusal schema lists it.
func TestInfoCodesNeverRefuse(t *testing.T) {
	saved := catalog
	t.Cleanup(func() { catalog = saved })
	catalog = append(slices.Clone(saved), Entry{Code: "SOME_NOTE", Family: FamilyInfo, Meaning: "Pacto checked a list it could not read", Next: "read the list"})
	if slices.Contains(CodeSchema()["enum"].([]string), "SOME_NOTE") {
		t.Error("CodeSchema lists a note")
	}
	defer func() {
		if recover() == nil {
			t.Error("New built a refusal from a note")
		}
	}()
	_ = New("SOME_NOTE", "p", "m")
}

// TestNoRemovedCode: the codes one code per mistake removed (they were
// never released) appear nowhere in the tree, CHANGELOGs aside.
func TestNoRemovedCode(t *testing.T) {
	removed := []string{"Template" + "NameInvalid", "Template" + "NameTaken", "Offering" + "NotConsumable", "OFFERING_" + "NOT_CONSUMABLE", "Offering" + "Unknown", "Environment" + "NotFound", "DNSZone" + "NotAllowed"}
	args := []string{"-C", "../..", "grep", "-n", "-w"}
	for _, c := range removed {
		args = append(args, "-e", c)
	}
	args = append(args, "--", "pkg", "internal", "examples", "docs", "tests", ":!**/CHANGELOG.md")
	out, err := exec.Command("git", args...).CombinedOutput()
	if err == nil {
		t.Fatalf("removed codes are still used:\n%s", out)
	}
	if code := err.(*exec.ExitError).ExitCode(); code != 1 {
		t.Fatalf("git grep: %v\n%s", err, out)
	}
}

// TestCodesOf: a family's codes in catalog order, notes only under info.
func TestCodesOf(t *testing.T) {
	params := CodesOf(FamilyParameters)
	if !slices.Contains(params, PublicRouteWithoutTLS) || slices.Contains(params, AllowedListUnchecked) || params[0] != ParameterNotDeclared {
		t.Fatalf("parameters %v", params)
	}
	if got := CodesOf(FamilyInfo); !slices.Equal(got, []Code{AllowedListUnchecked, DependencyOfferingUnchecked, SecretValueUnchecked, AvailabilityUnchecked, LimitsUnchecked, ConnectionOutputsUndeclared,
		WavesMismatch, ExtensionNotPortable, AdapterPartialCoverage, ExtensionNotApplied, OfferingNotPortable, CompositesUnchecked}) {
		t.Fatalf("info %v", got)
	}
}

// TestPrincipalCodesAskThePerson: an agent refused for the person it acts
// for is told to ask that person who they are, then to plan again with
// on_behalf_of; it is never sent to read an Operation that does not exist.
func TestPrincipalCodesAskThePerson(t *testing.T) {
	for _, c := range []Code{NoPrincipal, SelfPrincipal, NotAPerson} {
		m := entry(t, c).MCP
		if !strings.HasPrefix(m, "ask the person you act for") ||
			!strings.Contains(m, "pacto_delivery_operation_plan with on_behalf_of") {
			t.Errorf("%s: %q", c, m)
		}
	}
}
