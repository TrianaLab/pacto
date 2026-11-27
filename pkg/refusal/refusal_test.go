package refusal

import (
	"encoding/json"
	"os"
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

func TestCatalogHoldsAmendmentCodes(t *testing.T) {
	for _, c := range []Code{OfferingNotAccepted, OfferingSchemaOpen, ParameterNotDeclared, ParameterOutOfRange,
		ClassNotOffered, TierNotTunable, RawInfraInArtifact, DestructiveNeedsPerson, ProviderCannotSatisfy} {
		entry(t, c)
	}
}

func TestCodeSchemaEnumIsCatalog(t *testing.T) {
	s := CodeSchema()
	if s["type"] != "string" || !slices.Equal(s["enum"].([]string), catalogCodes()) ||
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

func TestRefusedJSONKeepsKeys(t *testing.T) {
	blob, err := json.Marshal(&Refusal{Code: PlanStale, Message: "the plan changed", CLI: "pacto declare x --dry-run"})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(blob), `{"code":"PlanStale","path":"","message":"the plan changed","cli":"pacto declare x --dry-run"}`; got != want {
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
