package architecture

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestInstallerPreCreatedObjectIsDocumented (sec-c p12 fixI): an object
// created ahead of a composition keeps it unready with
// InstallerAccountRefused until it is removed, and the composition
// installer's section of the Delivery settings reference and the
// troubleshooting page say so and how to get out.
func TestInstallerPreCreatedObjectIsDocumented(t *testing.T) {
	root := repoRoot(t)
	read := func(path string) string {
		b, err := os.ReadFile(filepath.Join(root, path))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	const anchor = "a-composition-stays-unready-with-installeraccountrefused"
	trouble := read("integrations/kubernetes/docs/troubleshooting.md")
	if !strings.Contains(trouble, "## A composition stays unready with `InstallerAccountRefused`") ||
		!strings.Contains(trouble, "Remove it and the composition creates its own") ||
		!strings.Contains(trouble, "delete the composite\nfirst") ||
		!strings.Contains(trouble, "set the values in the release's own\nspec") {
		t.Error("troubleshooting.md has no entry for a composition held by an object created ahead of it")
	}
	if page := read("integrations/kubernetes/docs/delivery-setup.md"); !strings.Contains(page, "troubleshooting.md#"+anchor) ||
		!strings.Contains(page, "keeps the composite unready until it is removed") {
		t.Error("delivery-setup.md (environment compositions) does not say a pre-created object holds the composite, nor link the troubleshooting entry")
	}
}
