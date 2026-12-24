package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
)

// providerCLIs are the provider command lines a recipe runs: they live in
// the signed catalog recipes, never in the core that runs them.
var providerCLIs = []string{"oci ", "hcloud", "aws ", "gcloud", "az ", "cloudflared", "k3s"}

// providerLiterals is every string literal of src naming a provider CLI.
func providerLiterals(t *testing.T, name string, src any) []string {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), name, src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	ast.Inspect(f, func(n ast.Node) bool {
		lit, ok := n.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		s, _ := strconv.Unquote(lit.Value)
		for _, p := range providerCLIs {
			if strings.Contains(s, p) {
				out = append(out, name+": "+strconv.Quote(p)+" in "+lit.Value)
			}
		}
		return true
	})
	return out
}

// TestRecipeRunnerHoldsNoProviderCode: the recipe runner and pacto
// bootstrap hold no provider command (decision 2 of the C.1 spec).
func TestRecipeRunnerHoldsNoProviderCode(t *testing.T) {
	if got := providerLiterals(t, "probe.go", "package p\nvar _ = `hcloud server create`\n"); len(got) != 1 {
		t.Fatalf("the check misses a provider literal: %v", got)
	}
	root := repoRoot(t)
	var files []string
	for _, glob := range []string{"pkg/recipe/*.go", "internal/cli/bootstrap*.go"} {
		m, err := filepath.Glob(filepath.Join(root, glob))
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, m...)
	}
	checked := 0
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		checked++
		src, err := os.ReadFile(path) //nolint:gosec // a path under the repository root
		if err != nil {
			t.Fatal(err)
		}
		rel, _ := filepath.Rel(root, path)
		for _, hit := range providerLiterals(t, rel, src) {
			t.Errorf("provider code in the core: %s", hit)
		}
	}
	if checked == 0 {
		t.Fatal("pkg/recipe holds no Go file to check")
	}
}

// TestDoorNamesNoProvider: the door recommends from catalog data alone, so
// no setup provider is named, let alone favoured, in pkg/door's code.
func TestDoorNamesNoProvider(t *testing.T) {
	var names []string
	for _, p := range block.SetupProviders {
		if p != "generic" {
			names = append(names, p)
		}
	}
	named := regexp.MustCompile(`(?i)\b(` + strings.Join(names, "|") + `)\b`)
	files, err := filepath.Glob(filepath.Join(repoRoot(t), "pkg/door/*.go"))
	if err != nil || len(files) == 0 {
		t.Fatalf("pkg/door holds no Go file to check: %v", err)
	}
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		src, err := os.ReadFile(path) //nolint:gosec // a path under the repository root
		if err != nil {
			t.Fatal(err)
		}
		if m := named.Find(src); m != nil {
			t.Errorf("%s names the provider %q", filepath.Base(path), m)
		}
	}
}
