package main

import (
	"bytes"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/refusal"
)

func TestRefusalReferenceListsEveryCode(t *testing.T) {
	var b bytes.Buffer
	if err := writeRefusalReference(&b); err != nil {
		t.Fatal(err)
	}
	page := b.String()
	raw, err := os.ReadFile("../../pkg/refusal/testdata/codes.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range strings.Fields(string(raw)) {
		if !strings.Contains(page, "| `"+c+"` |") {
			t.Errorf("the reference lacks %s", c)
		}
	}
	calls := page[strings.Index(page, "## Call failures"):]
	if !strings.Contains(page, "refusal-catalog/v1") || !strings.Contains(calls, "`CallFailed`") || !strings.Contains(calls, "read back before you retry") {
		t.Fatal("the page names no catalog version or no Call failures section with CallFailed")
	}
	committed, err := os.ReadFile("../../" + refusalReferencePath)
	if err != nil || string(committed) != page {
		t.Fatalf("%s is stale: run make gen-cli-docs (%v)", refusalReferencePath, err)
	}
}

func TestCodeCell(t *testing.T) {
	if code("") != "-" || code("pacto a|b") != "`pacto a\\|b`" || code("pass <url>") != "pass &lt;url&gt;" {
		t.Fatal(code("pacto a|b"))
	}
}

// TestRefusalReferenceListsNotes: the info family holds the notes a value
// check reports beside its refusals, so it has its own section.
func TestRefusalReferenceListsNotes(t *testing.T) {
	var b bytes.Buffer
	_ = writeRefusalReference(&b)
	if !strings.Contains(b.String(), "## Notes Pacto reports") {
		t.Fatal("the info family has no section")
	}
}

// TestRefusalReferenceSkipsEmptyFamilies: only a family that holds a code
// gets a section.
func TestRefusalReferenceSkipsEmptyFamilies(t *testing.T) {
	var b bytes.Buffer
	_ = writeRefusalReference(&b)
	for _, f := range refusal.Families {
		held := slices.ContainsFunc(refusal.Catalog(), func(e refusal.Entry) bool { return e.Family == f })
		if strings.Contains(b.String(), "## "+familyTitles[f]+"\n") != held {
			t.Errorf("family %s holds a code: %v, has a section: %v", f, held, !held)
		}
	}
}

// TestRefusalMessagesAreCurrent: the committed chart template renders the
// codes the admission policies cite from the catalog, and a code outside the
// catalog fails the run.
func TestRefusalMessagesAreCurrent(t *testing.T) {
	admission, err := readAdmission("../../")
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	if err := writeRefusalMessages(&b, admission); err != nil {
		t.Fatal(err)
	}
	committed, err := os.ReadFile("../../" + refusalMessagesPath)
	if err != nil || string(committed) != b.String() {
		t.Fatalf("%s is stale: run make gen-cli-docs (%v)", refusalMessagesPath, err)
	}
	if !strings.Contains(b.String(), "PointerGuarded: {{ . }}. Next: ") || !strings.Contains(b.String(), "NamespaceNotOwned: {{ . }}. Next: ") {
		t.Fatal("the template lacks the pointer guard or the namespace guard")
	}
	if _, err := readAdmission("/nonexistent/"); err == nil {
		t.Fatal("a missing policy file read")
	}
	if err := writeRefusalMessages(&b, []byte(`include "pacto-operator.refusal.NoSuchCode"`)); err == nil {
		t.Fatal("an uncatalogued code rendered")
	}
}
