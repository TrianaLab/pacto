package catalog

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/cmd/gencatalogpack/catalogsrc"
	"github.com/trianalab/pacto/v4/pkg/block"
)

// TestGencatalogpackRunsRender: gencatalogpack check runs suite check 9 on
// every starter offering through the crossplane render: with no golden it
// is not run, --update-golden writes them, a render equal to its golden
// passes, one that differs fails with RenderDiffers; a golden path has
// nothing to render (n/a).
func TestGencatalogpackRunsRender(t *testing.T) {
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(tree)); err != nil {
		t.Fatal(err)
	}
	src, err := catalogsrc.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	built, err := src.Build(t.Context(), "registry.test/acme", "1.2.0", t.TempDir(), fakeXpkg)
	if err != nil {
		t.Fatal(err)
	}
	extra := ""
	render := func(_ context.Context, args ...string) ([]byte, error) {
		xr, err := os.ReadFile(args[1])
		return append(append(xr, filepath.Base(args[2])...), extra...), err
	}
	check9 := func(update bool) map[string]block.CheckResult {
		reports, _ := built.Test(t.Context(), src.Render(render, update))
		out := map[string]block.CheckResult{}
		for _, r := range reports {
			out[r.Ref.Repo] = r.Checks[8]
		}
		return out
	}
	pg := "registry.test/acme/catalog/postgresql"
	if c := check9(false)[pg]; c.Verdict != block.VerdictNotRun || !strings.Contains(c.Why, "--update-golden") {
		t.Fatalf("no golden: %+v", c)
	}
	check9(true)
	golden, err := os.ReadFile(filepath.Join(dir, catalogsrc.GoldenDir, "postgresql", "composition-small.yaml"))
	if err != nil || !strings.Contains(string(golden), "compositionRef:\n            name: small") || !strings.Contains(string(golden), "kind: PostgreSQL") {
		t.Fatalf("golden: %v\n%s", err, golden)
	}
	for repo, c := range check9(false) {
		want := block.VerdictPassed
		if strings.HasSuffix(repo, "http-postgres") || strings.HasSuffix(repo, "worker-queue") || strings.HasSuffix(repo, "agent-service") {
			want = block.VerdictNotApplicable
		}
		if c.Verdict != want {
			t.Errorf("%s: %+v, want %s", repo, c, want)
		}
	}
	extra = "\nchanged"
	reports, err := built.Test(t.Context(), src.Render(render, false))
	if err == nil || !strings.Contains(err.Error(), "postgresql: check 9 (render) [RenderDiffers]") || len(reports) != 18 {
		t.Fatalf("a changed render: %v", err)
	}
}
