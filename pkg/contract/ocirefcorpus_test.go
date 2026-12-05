package contract

import (
	"os"
	"strings"
	"testing"
)

// TestOCIRefCorpus pins how the OCI helpers read every ref the fixtures hold
// (catalog, examples, tests, operator testdata and Go test literals; invalid
// and partial ones included): repository, tag, digest and whether
// ParseOCIReference accepts it. The operator's and the CLI's former copies
// were checked against this corpus before they moved to these helpers. A
// change here is a change to every caller: review the diff, then rerun with
// -update.
func TestOCIRefCorpus(t *testing.T) {
	const path = "testdata/ocirefs.golden.tsv"
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	b.WriteString("# ref\trepository\ttag\tdigest\tparses\n")
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if strings.HasPrefix(line, "#") {
			continue
		}
		ref, _, _ := strings.Cut(line, "\t")
		_, tag, digest := SplitOCIRef(TrimOCIScheme(ref))
		_, perr := ParseOCIReference(TrimOCIScheme(ref))
		b.WriteString(strings.Join([]string{ref, OCIRepository(ref), tag, digest, map[bool]string{true: "ok", false: "refused"}[perr == nil]}, "\t") + "\n")
	}
	if *updateInferredGolden {
		if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	if got := b.String(); got != string(raw) {
		t.Errorf("%s drifted; rerun with -update and review the diff", path)
	}
}
