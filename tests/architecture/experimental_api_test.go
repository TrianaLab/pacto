package architecture

import (
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestExperimentalPackagesSayTheyAreExperimental: the packages delivery added
// to pkg/ that no wire format pins must tell an importer their API is outside
// semver before a rename forces a major bump. pkg/delivery and
// pkg/deliveryrecord are the exceptions: the delivery CRDs embed the first's
// wire types (TestDeliveryWireTypesAreStable) and followers verify the second's
// signed record format (TestDeliveryRecordIsStable).
func TestExperimentalPackagesSayTheyAreExperimental(t *testing.T) {
	root := repoRoot(t)
	for _, pkg := range []string{"publish", "signing", "signing/testutil", "ocireferrer", "runrecord", "runrecord/registry", "runrecord/stats"} {
		if doc := packageDoc(t, root, pkg); !strings.Contains(doc, "Experimental: not covered by semantic versioning") {
			t.Errorf("pkg/%s: its package doc must say \"Experimental: not covered by semantic versioning\"", pkg)
		}
	}
}

// TestDeliveryRecordIsStable: a follower verifies the signed record format
// pkg/deliveryrecord reads and writes, so the package is covered by semver.
func TestDeliveryRecordIsStable(t *testing.T) {
	doc := packageDoc(t, repoRoot(t), "deliveryrecord")
	if !strings.Contains(doc, "Stable: the signed record format followers verify is covered by semantic versioning") {
		t.Error("pkg/deliveryrecord's package doc must say its signed record format is covered by semantic versioning")
	}
	if strings.Contains(doc, "Experimental") {
		t.Error("pkg/deliveryrecord's package doc still says it is Experimental")
	}
}

// packageDoc joins the package doc comments of pkg/<pkg>'s non-test files,
// with whitespace folded so a sentence may wrap.
func packageDoc(t *testing.T, root, pkg string) string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(root, "pkg", pkg, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	doc := ""
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.PackageClauseOnly|parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		if f.Doc != nil {
			doc += f.Doc.Text()
		}
	}
	return strings.Join(strings.Fields(doc), " ")
}

// alphaCopyPaths are the user-facing places delivery copy lives.
var alphaCopyPaths = []string{
	"README.md", "docs", "integrations/kubernetes/docs",
	"integrations/kubernetes/charts/pacto-operator/values.yaml",
	"integrations/kubernetes/charts/pacto-operator/Chart.yaml",
	"integrations/kubernetes/charts/pacto-operator/README.md.gotmpl",
	"integrations/kubernetes/charts/pacto-operator/README.md",
	"integrations/kubernetes/README.md",
	"internal/mcp", "internal/cli", "pkg/dashboard/frontend/src",
	":!**/CHANGELOG.md", ":!MIGRATION.md", ":!**/generated/**", ":!docs/superpowers/**",
	":!*_test.go", ":!*.test.ts", ":!*.css",
	":!pkg/dashboard/frontend/src/lib/fleetMap/**", // canvas alpha (opacity), no copy
}

// alphaAllowed are words containing "alpha" that name something else.
var alphaAllowed = []string{"alpha.eksctl.io"}

var alphaWord = regexp.MustCompile(`(?i)\balpha\b`)

// TestNoAlphaInDeliveryCopy: delivery is out of Alpha, so no user-facing copy
// labels it Alpha. Release history (CHANGELOGs, MIGRATION.md), generated
// pages and test fixtures are outside the check.
func TestNoAlphaInDeliveryCopy(t *testing.T) {
	root := repoRoot(t)
	out, err := exec.Command("git", append([]string{"-C", root, "ls-files", "-z", "--"}, alphaCopyPaths...)...).Output()
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}
	for _, path := range strings.Split(strings.TrimRight(string(out), "\x00"), "\x00") {
		data, err := os.ReadFile(filepath.Join(root, path))
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(data), "\n") {
			for _, ok := range alphaAllowed {
				line = strings.ReplaceAll(line, ok, "")
			}
			if alphaWord.MatchString(line) {
				t.Errorf("%s:%d still says alpha: %s", path, i+1, strings.TrimSpace(line))
			}
		}
	}
}

// TestDeliveryExitPageKeepsVerification: Deliver a change tells a team leaving
// delivery how to keep Flux verifying Pacto's signatures, including a private
// Sigstore root, and the old exit page's address still lands on that section.
func TestDeliveryExitPageKeepsVerification(t *testing.T) {
	page := readRepoFile(t, "integrations", "kubernetes", "docs", "delivery-operations.md")
	for _, want := range []string{"trustedRootSecretRef", "spec.verify", "provider: cosign", "deleteNamespaces", "## Leave Pacto delivery"} {
		if !strings.Contains(page, want) {
			t.Errorf("delivery-operations.md does not mention %s", want)
		}
	}
	if !strings.Contains(readRepoFile(t, "mkdocs.yml"), "integrations/kubernetes/delivery-exit.md: integrations/kubernetes/delivery-operations.md#leave-pacto-delivery") {
		t.Error("mkdocs.yml does not redirect delivery-exit.md to its section")
	}
}
