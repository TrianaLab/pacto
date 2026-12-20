package architecture

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// idpWord is "IDP" meaning a platform; "IdP", an identity provider, never
// matches.
var idpWord = regexp.MustCompile(`\bIDPs?\b`)

// idpProfile is the profile and values key platform had before chart 7:
// profile idp, a list holding it, --profile idp and the top-level idp key.
var idpProfile = regexp.MustCompile(`profile[=: ]+["'\[{]?idp\b|hardened,idp\b|\bidp\.(flux|crossplane|gateway|certManager|externalDNS|allowed|namespaceGuard|member|environments|compositionInstaller)\b|\.Values\.idp\b`)

// platformWordingOwnedElsewhere are the paths that record history or
// output: the migration guide, the built dashboard and the starter
// catalog's render goldens, which print the child chart values the pinned
// chart reads (the composition that maps platform to that chart's name is
// held like every other file); the changelogs are skipped by name; the
// detector suite's vocabulary rule names the word it forbids. The docs are
// held like every other file.
var platformWordingOwnedElsewhere = []string{"MIGRATION.md", "pkg/dashboard/ui/", "tests/catalog/testdata/render/",
	"pkg/dashboard/frontend/e2e-functional/domain-model.yaml"}

// TestPlatformNeverIDP: outside history and the two gates' own patterns
// (this file and the platform-not-idp rule of the vocabulary, whose catches
// spell the word), no tracked file says "IDP" for a platform or spells the
// platform profile and values key idp. A
// line that names idp beside platform (the chart's refusal, the readers
// that count an older operator's idp as platform) is the pointer to the new
// name, so it passes.
func TestPlatformNeverIDP(t *testing.T) {
	root := repoRoot(t)
	out, err := exec.Command("git", "-C", root, "ls-files", "-z").Output()
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}
	for _, file := range nulFields(out) {
		if strings.HasSuffix(file, "CHANGELOG.md") || strings.HasSuffix(file, "go.sum") || ownedElsewhere(file) ||
			file == "tests/architecture/platform_wording_test.go" || file == "tests/architecture/testdata/vocabulary.yaml" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(root, file)) //nolint:gosec // a tracked file under the repository root
		if err != nil || bytes.IndexByte(raw, 0) >= 0 {
			continue // a binary or a file the checkout lacks
		}
		for i, line := range strings.Split(string(raw), "\n") {
			if m := idpWord.FindString(line); m != "" {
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

func TestIDPPatternsSparesIdentityProviders(t *testing.T) {
	for line, want := range map[string]bool{"any IDP": true, "IDPs": true, "map IdP groups": false, "cognito-idp": false, "IDPVendor": false} {
		if idpWord.MatchString(line) != want {
			t.Errorf("idpWord(%q) != %v", line, want)
		}
	}
	for line, want := range map[string]bool{"--set profile=idp": true, "profile: idp": true, "--profile idp": true, "{hardened,idp}": true,
		"idp.flux.install": true, ".Values.idp": true, "acme-idp": false, "https://idp.acme.test": false, "$idp := dict": false} {
		if idpProfile.MatchString(line) != want {
			t.Errorf("idpProfile(%q) != %v", line, want)
		}
	}
}
