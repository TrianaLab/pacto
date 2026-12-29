package architecture

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/glossary"
)

// glossaryNames is the glossary's name table, the home of every retired word.
const glossaryNames = "pkg/glossary/names.yaml"

// idpWord is "IDP" meaning a platform; "IdP", an identity provider, never
// matches. Its one home is the platform row's retired word (pkg/glossary
// names.yaml platform/idp), whose catches and spares are its examples.
func idpWord(t *testing.T) *regexp.Regexp {
	t.Helper()
	for _, r := range glossary.Rows() {
		for _, w := range r.Retired {
			if r.ID+"/"+w.ID == "platform/idp" {
				return w.Regexp()
			}
		}
	}
	t.Fatal("pkg/glossary names.yaml retires no platform/idp word")
	return nil
}

// idpProfile is the profile and values key platform had before chart 7:
// profile idp, a list holding it, --profile idp and the top-level idp key.
var idpProfile = regexp.MustCompile(`profile[=: ]+["'\[{]?idp\b|hardened,idp\b|\bidp\.(flux|crossplane|gateway|certManager|externalDNS|allowed|namespaceGuard|member|environments|compositionInstaller)\b|\.Values\.idp\b`)

// platformWordingOwnedElsewhere are the paths that record history or
// output: the migration guide, the built dashboard and the starter
// catalog's render goldens, which print the child chart values the pinned
// chart reads (the composition that maps platform to that chart's name is
// held like every other file); the changelogs are skipped by name; the
// glossary row that retires the word spells it in its examples. The docs
// are held like every other file.
var platformWordingOwnedElsewhere = []string{"MIGRATION.md", "pkg/dashboard/ui/", "tests/catalog/testdata/render/",
	"pkg/dashboard/frontend/e2e-functional/domain-model.yaml"}

// TestPlatformNeverIDP: outside history and the two patterns' own homes
// (this file and the glossary's platform row, whose catches spell the
// word), no tracked file says "IDP" for a platform or spells the
// platform profile and values key idp. A
// line that names idp beside platform (the chart's refusal, the readers
// that count an older operator's idp as platform) is the pointer to the new
// name, so it passes.
func TestPlatformNeverIDP(t *testing.T) {
	root, idp := repoRoot(t), idpWord(t)
	out, err := exec.Command("git", "-C", root, "ls-files", "-z").Output()
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}
	for _, file := range nulFields(out) {
		if strings.HasSuffix(file, "CHANGELOG.md") || strings.HasSuffix(file, "go.sum") || ownedElsewhere(file) ||
			file == "tests/architecture/platform_wording_test.go" || file == glossaryNames {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(root, file)) //nolint:gosec // a tracked file under the repository root
		if err != nil || bytes.IndexByte(raw, 0) >= 0 {
			continue // a binary or a file the checkout lacks
		}
		for i, line := range strings.Split(string(raw), "\n") {
			if m := idp.FindString(line); m != "" {
				t.Errorf("%s:%d says %q: write platform (IdP is an identity provider)", file, i+1, m)
			}
			if m := idpProfile.FindString(line); m != "" && !strings.Contains(line, "platform") {
				t.Errorf("%s:%d spells %q: the profile and values key are platform", file, i+1, m)
			}
		}
	}
}

func ownedElsewhere(file string) bool {
	for _, p := range platformWordingOwnedElsewhere {
		if file == p || strings.HasPrefix(file, p) {
			return true
		}
	}
	return false
}

// TestIDPPatternsSparesIdentityProviders: the profile pattern's examples
// (the word's are the platform row's catches and spares, checked by
// TestRetiredNamesCatchTheirExamples).
func TestIDPPatternsSparesIdentityProviders(t *testing.T) {
	for line, want := range map[string]bool{"--set profile=idp": true, "profile: idp": true, "--profile idp": true, "{hardened,idp}": true,
		"idp.flux.install": true, ".Values.idp": true, "acme-idp": false, "https://idp.acme.test": false, "$idp := dict": false} {
		if idpProfile.MatchString(line) != want {
			t.Errorf("idpProfile(%q) != %v", line, want)
		}
	}
}
