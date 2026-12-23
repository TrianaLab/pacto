package app

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestReadFailedTellsDecodeFromRegistry: a served artifact that does not
// decode is BlockUndecodable, any other failed read RegistryUnreadable,
// whose next step checks the registry address and credentials (W23).
func TestReadFailedTellsDecodeFromRegistry(t *testing.T) {
	bad := &oci.InvalidBundleError{Ref: "r/x@sha256:1", Err: errors.New("invalid tar header")}
	if r := readFailed(t.Context(), "ref", "r/x", bad); r.Code != refusal.BlockUndecodable || strings.Contains(r.CLI, "credentials") {
		t.Fatalf("%+v", r)
	}
	if r := readFailed(t.Context(), "ref", "h/acme/x@sha256:1", errors.New("dial tcp: refused")); r.Code != refusal.RegistryUnreadable ||
		strings.Contains(r.CLI+r.MCP, refusal.RegistryPlaceholder) || !strings.Contains(r.MCP, `"registry":"h/acme"`) {
		t.Fatalf("%+v", r)
	}
}

// TestNoBundleReadRaisesRegistryUnreadableByHand is the class detector of
// W23: a block or declare reader that pulls a bundle refuses its failure
// through readFailed, never RegistryUnreadable by hand on the Pull's error,
// which would call a decode failure a registry problem.
func TestNoBundleReadRaisesRegistryUnreadableByHand(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	pull := regexp.MustCompile(`\.Pull\(ctx, `)
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") || !strings.HasPrefix(f, "block_") && !strings.HasPrefix(f, "declare") {
			continue
		}
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(string(raw), "\n")
		for i, l := range lines {
			if !pull.MatchString(l) {
				continue
			}
			for _, next := range lines[i+1 : min(i+4, len(lines))] {
				if strings.Contains(next, "refusal.RegistryUnreadable") {
					t.Errorf("%s:%d refuses a bundle pull RegistryUnreadable by hand: use readFailed", f, i+1)
				}
			}
		}
	}
}
