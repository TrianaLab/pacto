package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRunWarnsOfARetiredKind: a source tree that still says kind template
// is read as golden-path, and run says so on stderr before it does
// anything else; a tree with no old name prints nothing.
func TestRunWarnsOfARetiredKind(t *testing.T) {
	for kind, want := range map[string]string{"template": "warning: catalog kind template is now golden-path\n", "golden-path": ""} {
		dir := t.TempDir()
		cat := "name: x\nentries:\n  - {name: a, kind: " + kind + ", path: golden-paths/a, version: 1.0.0}\n"
		if err := os.WriteFile(filepath.Join(dir, "catalog.yaml"), []byte(cat), 0o600); err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		stderr = &buf
		err := run(context.Background(), []string{"nope", "-dir", dir})
		stderr = os.Stderr
		if err == nil || !strings.Contains(err.Error(), "unknown subcommand") || buf.String() != want {
			t.Errorf("kind %s: stderr %q, err %v; want %q", kind, buf.String(), err, want)
		}
	}
}
