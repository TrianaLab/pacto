package architecture

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/catalog/starter"
	"github.com/trianalab/pacto/v5/cmd/gencatalogpack/catalogsrc"
)

// TestShellCatalogReadersAgreeWithThePack: the shell readers of
// catalog/starter/catalog.yaml (verify-public.sh's entry_repos,
// idp-catalog-lib.sh's catalog_entries and entry_version) place and version
// every entry as catalogsrc and catalogpack.Entry.Path do, so a kind added
// to the catalog (a gate, a ladder) or renamed (golden-path) fails here,
// not in a release or a kind run.
func TestShellCatalogReadersAgreeWithThePack(t *testing.T) {
	root := repoRoot(t)
	src, err := catalogsrc.Load(filepath.Join(root, "catalog", "starter"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", filepath.Join(root, "release", "orchestrator", "verify-public.sh"), filepath.Join(root, "release", "units"))
	cmd.Env = append(os.Environ(), `UNITS=["starter-catalog"]`, "PACTO_VERIFY_PUBLIC_LIST_ONLY=1")
	public, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("verify-public.sh: %v\n%s", err, public)
	}
	lib := filepath.Join(root, "tests", "acceptance", "kind", "idp-catalog-lib.sh")
	shell := func(script string) string {
		c := exec.Command("bash", "-c", `source "$LIB"; `+script)
		c.Env = append(os.Environ(), "LIB="+lib, "_PACTO_ROOT="+root)
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", script, err, out)
		}
		return string(out)
	}
	entries := strings.Split(strings.TrimSpace(shell("catalog_entries")), "\n")
	publicLines := strings.Split(string(public), "\n")
	for _, e := range src.Entries {
		if want := "starter-catalog " + catalogsrc.Repo("trianalab/pacto", e); !slices.Contains(publicLines, want) {
			t.Errorf("verify-public.sh never checks %s %s at %s", e.Kind, e.Name, want)
		}
		if want := e.PackPath() + " " + e.Version; !slices.Contains(entries, want) {
			t.Errorf("catalog_entries lists no %q for %s %s", want, e.Kind, e.Name)
		}
		if got := strings.TrimSpace(shell("entry_version " + e.Kind + " " + e.Name)); !strings.Contains(got, e.Version) {
			t.Errorf("entry_version %s %s = %q, want %s", e.Kind, e.Name, got, e.Version)
		}
	}
}

// TestNoReaderOfARetiredCatalogKind: catalog kind template is golden-path
// and the folder templates/ is golden-paths/. catalogpack.Kind still reads
// the old kind of a published pack, but no tracked file may look an entry
// up by the old names, and every call of the shell's entry_version names
// a kind the starter catalog lists.
func TestNoReaderOfARetiredCatalogKind(t *testing.T) {
	root := repoRoot(t)
	kinds := map[string]bool{}
	for _, e := range starter.Entries() {
		kinds[e.Kind] = true
	}
	// each pattern spelled so it never matches itself
	retired := regexp.MustCompile(`kind: templat[e]\b|starter/template[s]\b|"starter", "template[s]"|entryVersion\("templat[e]"`)
	call := regexp.MustCompile(`entry_version ([a-z-]+) `)
	out, err := exec.Command("git", "-C", root, "ls-files", "-z").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range strings.Split(strings.TrimRight(string(out), "\x00"), "\x00") {
		data, err := os.ReadFile(filepath.Join(root, rel)) //nolint:gosec // a tracked path under the repository root
		if err != nil {
			continue // a tracked file deleted in the working tree
		}
		if m := retired.Find(data); m != nil {
			t.Errorf("%s looks a catalog entry up as %q: the kind is golden-path, its folder golden-paths/", rel, m)
		}
		for _, m := range call.FindAllSubmatch(data, -1) {
			if k := string(m[1]); !kinds[k] {
				t.Errorf("%s calls entry_version %s, a kind the starter catalog does not list", rel, k)
			}
		}
	}
}
