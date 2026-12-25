package block

import (
	"strings"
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
