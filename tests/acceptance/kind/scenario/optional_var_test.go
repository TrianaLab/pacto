package main

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

var (
	// optionalVar is a variable a harness file reads as optional: ${X:-...}.
	optionalVar = regexp.MustCompile(`\$\{([A-Z][A-Z0-9_]*):-`)
	// bareExpansion is any ${X...} that gives X no default: ${X}, ${X%%..},
	// ${X#..}, ${X/..}, ${#X} and the like, never ${X:-..}, ${X-..}, ${X:+..}
	// or ${X+..}.
	selfDefault   = regexp.MustCompile(`\b([A-Z][A-Z0-9_]*)="?\$\{([A-Z][A-Z0-9_]*):-`)
	bareExpansion = regexp.MustCompile(`\$\{#?([A-Z][A-Z0-9_]*)(\}|%|#|/|:[^-+=?])`)
)

// unsetUnsafe is each variable src reads as optional somewhere and expands
// bare elsewhere: under set -u that expansion exits the run when the caller
// leaves it unset (IDP_PERSON in idp-catalog-lib.sh exited every scenario
// that sets no person).
func unsetUnsafe(src string) []string {
	opt := map[string]bool{}
	for _, m := range optionalVar.FindAllStringSubmatch(src, -1) {
		opt[m[1]] = true
	}
	// X="${X:-...}" gives X its default once for the whole file
	for _, m := range selfDefault.FindAllStringSubmatch(src, -1) {
		if m[1] == m[2] {
			delete(opt, m[1])
		}
	}
	var out []string
	seen := map[string]bool{}
	for _, m := range bareExpansion.FindAllStringSubmatch(src, -1) {
		if opt[m[1]] && !seen[m[1]] {
			seen[m[1]] = true
			out = append(out, m[1])
		}
	}
	return out
}

// TestOptionalHarnessVariablesAreNeverExpandedBare: a kind harness file that
// reads a variable as optional (${X:-}) gives it a default at every
// expansion, so a scenario that leaves it unset never dies under set -u.
func TestOptionalHarnessVariablesAreNeverExpandedBare(t *testing.T) {
	if got := unsetUnsafe(`[ -z "${P:-}" ]; who="${P%%:*}"; ok="${Q:-}"; q="${Q:-x}"; R="${R:-a}"; r="${R%%a}"`); len(got) != 1 || got[0] != "P" {
		t.Fatalf("the rule reads %v", got)
	}
	files, _ := filepath.Glob("../*.sh")
	if len(files) == 0 {
		t.Fatal("no harness file read")
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range unsetUnsafe(string(b)) {
			t.Errorf("%s reads %s as optional and expands it with no default", f, v)
		}
	}
}
