package block

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestNeedsPersonCodesArePersonInTheCatalog: every refusal code a planner
// of this package puts in a plan's needsPerson is marked person in the
// catalog, so pacto://refusals and the plan never disagree on who clears it
// (unified audit W25: AdapterNotConformant was person:false while every
// plan held it for a person). It reads the source: a code named on, or on
// the line before, a NeedsPerson append.
func TestNeedsPersonCodesArePersonInTheCatalog(t *testing.T) {
	// SecretInBlock is the author's to fix; only an exception a person
	// holds puts it in needsPerson.
	authorFixes := map[refusal.Code]bool{refusal.SecretInBlock: true}
	files, _ := filepath.Glob("*.go")
	code := regexp.MustCompile(`refusal\.([A-Z]\w+)`)
	seen := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(string(raw), "\n")
		for i, l := range lines {
			if !strings.Contains(l, "NeedsPerson = append(") {
				continue
			}
			for _, m := range code.FindAllStringSubmatch(lines[max(i-1, 0)]+l, -1) {
				c := refusal.Code(m[1])
				e, ok := refusal.Lookup(c)
				if !ok || e.Family == refusal.FamilyInfo || authorFixes[c] {
					continue
				}
				seen++
				if !e.Person {
					t.Errorf("%s:%d puts %s in needsPerson, but the catalog marks it person: false", f, i+1, c)
				}
			}
		}
	}
	if seen == 0 {
		t.Fatal("no needsPerson code read: the scan no longer matches the source")
	}
}

// TestUnpinnedNextNeverNamesADotRegistry: a bare name with no registry
// leaves the registry placeholder, never --registry . (unified audit W24).
func TestUnpinnedNextNeverNamesADotRegistry(t *testing.T) {
	for _, ref := range []string{"producer", "offering/postgresql", "postgresql"} {
		cli, _ := UnpinnedNext(ParseRef(ref))
		if strings.Contains(cli, "--registry .") || !strings.Contains(cli, "--registry "+refusal.RegistryPlaceholder) {
			t.Errorf("%s: %s", ref, cli)
		}
	}
}
