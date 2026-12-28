package architecture

import (
	"encoding/json"
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

// playwrightImage is a Playwright container image a workflow runs a browser
// job in, with the version its browsers belong to.
var playwrightImage = regexp.MustCompile(`mcr\.microsoft\.com/playwright:v(\d+\.\d+\.\d+)-`)

// TestPlaywrightImageMatchesTheInstalledVersion: every Playwright image a
// workflow pins carries the browsers of the @playwright/test version the
// dashboard's lockfile installs. A dependency bump that moves the package
// past the image left ui-goldens unable to launch its browser (the image
// shipped chromium build 1259, the package wanted 1260).
func TestPlaywrightImageMatchesTheInstalledVersion(t *testing.T) {
	var lock struct {
		Packages map[string]struct {
			Version string `json:"version"`
		} `json:"packages"`
	}
	if err := json.Unmarshal([]byte(readRepoFile(t, "pkg", "dashboard", "frontend", "package-lock.json")), &lock); err != nil {
		t.Fatal(err)
	}
	want := lock.Packages["node_modules/@playwright/test"].Version
	if want == "" {
		t.Fatal("package-lock.json installs no @playwright/test")
	}
	out, err := exec.Command("git", "-C", repoRoot(t), "ls-files", ".github").Output()
	if err != nil {
		t.Fatal(err)
	}
	pins := 0
	for _, rel := range strings.Fields(string(out)) {
		if !strings.HasSuffix(rel, ".yml") && !strings.HasSuffix(rel, ".yaml") {
			continue
		}
		for _, m := range playwrightImage.FindAllStringSubmatch(readRepoFile(t, strings.Split(rel, "/")...), -1) {
			pins++
			if m[1] != want {
				t.Errorf("%s pins the Playwright image v%s, but the dashboard installs @playwright/test %s: its browsers are not the ones the tests launch", rel, m[1], want)
			}
		}
	}
	if pins == 0 {
		t.Fatal("no workflow pins a Playwright image: this gate would have nothing to gate")
	}
}
