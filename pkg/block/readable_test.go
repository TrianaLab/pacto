package block

import (
	"strings"

	"github.com/trianalab/pacto/v5/pkg/refusal"
	"testing"
)

// TestReadable (cold test r14 C15): a pinned reference reads as its
// block's name and version, a CLI next step moves to Command, and words
// with neither stay as they are.
func TestReadable(t *testing.T) {
	n := Readable(Note{Message: "oci://reg.io:5000/acme/adapters/postgresql/aws-rds:1.1.0@sha256:" + strings.Repeat("a", 64) + ": its proofs could not be read",
		Next: "pacto block test adapter/aws-rds"})
	if n.Message != "aws-rds 1.1.0: its proofs could not be read" || n.Next != "" || n.Command != "pacto block test adapter/aws-rds" {
		t.Fatalf("%+v", n)
	}
	if n := Readable(Note{Message: "plain", Next: "ask the platform team"}); n.Message != "plain" || n.Next != "ask the platform team" || n.Command != "" {
		t.Fatalf("%+v", n)
	}
}

// TestNoteWarningIsServed (R15-fields): every rendered note carries the
// catalog's warning flag, so a verdict reads the code, never the words.
func TestNoteWarningIsServed(t *testing.T) {
	if !Readable(Note{Code: refusal.ConformanceUnknown}).Warning || Readable(Note{Code: refusal.AllowedListUnchecked}).Warning {
		t.Fatal("warning flag")
	}
	b, _ := Note{Code: refusal.VersionOutOfRange, Message: "m"}.MarshalJSON()
	if !strings.Contains(string(b), `"warning":true`) {
		t.Fatalf("%s", b)
	}
}

// TestEveryNonInfoNoteWarns (#706 B2): a rendered note warns for every code
// that is no info code (a write, a person or a code the catalog lacks), and
// an info note only when the catalog marks it a warning: Review and pacto
// block plan read this one flag, so a refusal-family note is never quiet.
func TestEveryNonInfoNoteWarns(t *testing.T) {
	codes := []refusal.Code{"NotInTheCatalog"}
	for _, e := range refusal.Catalog() {
		codes = append(codes, e.Code)
	}
	for _, c := range codes {
		e, ok := refusal.Lookup(c)
		want := !ok || e.Family != refusal.FamilyInfo || e.Warning
		if got := Readable(Note{Code: c}).Warning; got != want {
			t.Errorf("a note of %s warns %v, want %v", c, got, want)
		}
	}
	if !Readable(Note{Code: refusal.OwnerRequired}).Warning {
		t.Error("a missing owner is quiet")
	}
}

// TestPlanNotesOnceEach (#706 B2): a plan lists each (code, field) once.
func TestPlanNotesOnceEach(t *testing.T) {
	got := uniqueNotes([]Note{{Code: refusal.NoBackup, Path: "a"}, {Code: refusal.NoBackup, Path: "a", Message: "again"}, {Code: refusal.NoBackup, Path: "b"},
		{Message: "x"}, {Message: "y"}, {Message: "x"}})
	if len(got) != 4 || got[1].Path != "b" || got[3].Message != "y" {
		t.Fatalf("%+v", got)
	}
}

// TestTouches: a change touches the paths it sets, above and below them;
// one that sets none touches every path.
func TestTouches(t *testing.T) {
	c := Change{Edit: &Edit{Set: map[string]any{"adapters.prod.ref": "x", "allowedAccounts": []any{}}}}
	for at, want := range map[string]bool{"adapters.prod.ref": true, "adapters.prod": true, "adapters.prod.ref.x": true, "adapters.test.ref": false, "adapter": false, "": true} {
		if Touches(c, at) != want {
			t.Errorf("%q: %v", at, !want)
		}
	}
	if !Touches(Change{}, "adapter") || !Touches(Change{Edit: &Edit{}}, "adapter") {
		t.Error("a change that sets no path touches every path")
	}
}

// TestPersonSentenceReadsForAPerson (unified audit R18-11): every catalog
// code's person sentence starts with a capital, ends with a period and
// names no raw reference, digest, command or flag, and names the block by
// its short name; a code with none answers none, so its note is not doubled.
func TestPersonSentenceReadsForAPerson(t *testing.T) {
	raw := "oci://ghcr.io/acme/adapters/postgresql/aws-rds:1.1.0@sha256:" + strings.Repeat("7", 64)
	for _, e := range refusal.Catalog() {
		n := Readable(Note{Code: e.Code, Path: "adapter", Message: raw + ": this Pacto reads no conformance proofs", Next: "pacto block test " + raw})
		p := n.Person
		if e.Sentence == "" {
			if p != "" {
				t.Errorf("%s: a person sentence with no sentence of its own doubles the note: %q", e.Code, p)
			}
			continue
		}
		if strings.ToUpper(p[:1]) != p[:1] || !strings.HasSuffix(p, ".") ||
			strings.Contains(p, "oci://") || strings.Contains(p, "sha256:") || strings.Contains(p, "pacto ") || strings.Contains(p, " --") {
			t.Errorf("%s: %q", e.Code, p)
		}
		if e.Sentence != "" && strings.Contains(e.Sentence, "{subject}") && !strings.Contains(p, "aws-rds 1.1.0") {
			t.Errorf("%s: the sentence does not name the block by its short name: %q", e.Code, p)
		}
	}
}
