package catalog

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/cmd/gencatalogpack/catalogsrc"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/catalogpack"
)

// TestGencatalogpackRunsRender: gencatalogpack check runs suite check 9 on
// every standalone offering through the crossplane render: with no
// golden it is not run, --update-golden writes them, a render equal to its
// golden passes, one that differs fails with RenderDiffers; a golden path
// and an interface have nothing to render (n/a) and an implementing
// offering renders through its adapters (not run). The adapters run the
// kit's render leg (TestStarterAdaptersPassTheKit).
func TestGencatalogpackRunsRender(t *testing.T) {
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(tree)); err != nil {
		t.Fatal(err)
	}
	standInPublishedBucket(t, dir)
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
	bucket := "registry.test/acme/catalog/bucket"
	if c := check9(false)[bucket]; c.Verdict != block.VerdictNotRun || !strings.Contains(c.Why, "--update-golden") {
		t.Fatalf("no golden: %+v", c)
	}
	check9(true)
	golden, err := os.ReadFile(filepath.Join(dir, catalogsrc.GoldenDir, "bucket", "composition-seaweedfs.yaml"))
	if err != nil || !strings.Contains(string(golden), "compositionRef:\n            name: seaweedfs") || !strings.Contains(string(golden), "kind: Bucket") {
		t.Fatalf("golden: %v\n%s", err, golden)
	}
	for repo, c := range check9(false) {
		want := block.VerdictPassed
		switch kind := entryKind(src, repo); {
		case kind == catalogpack.KindAdapter:
			continue // the kit's render leg, through the real renderer
		case kind == catalogpack.KindTemplate || kind == catalogpack.KindInterface:
			want = block.VerdictNotApplicable // no adapter renders it
		case implementing(t, dir, src, repo):
			want = block.VerdictNotRun
		}
		if c.Verdict != want {
			t.Errorf("%s: %+v, want %s", repo, c, want)
		}
	}
	extra = "\nchanged"
	reports, err := built.Test(t.Context(), src.Render(render, false))
	if err == nil || !strings.Contains(err.Error(), "bucket: check 9 (render) [RenderDiffers]") || len(reports) != len(src.Bundles()) {
		t.Fatalf("a changed render: %v", err)
	}
}

// entryKind is the kind of the tree's entry published at repo.
func entryKind(s *catalogsrc.Source, repo string) string {
	for _, e := range s.Bundles() {
		if strings.HasSuffix(repo, "/catalog/"+e.PackPath()) {
			return e.Kind
		}
	}
	return ""
}

// implementing reports whether the offering published at repo implements
// an interface.
func implementing(t *testing.T, dir string, s *catalogsrc.Source, repo string) bool {
	t.Helper()
	for _, e := range entries(s, catalogpack.KindOffering) {
		if strings.HasSuffix(repo, "/catalog/"+e.PackPath()) {
			return yamlDoc(t, filepath.Join(dir, e.Path, "pacto.yaml"))["service"].(map[string]any)["implements"] != nil
		}
	}
	return false
}

// standInPublishedBucket replaces the bucket offering of the tree copy dir
// with the published 1.0.0 one, standalone on the bucket package: every
// starter offering implements an interface, so it stands in for one that
// renders its own Compositions, and http-postgres sets its class.
func standInPublishedBucket(t *testing.T, dir string) {
	t.Helper()
	bucketDir := filepath.Join(dir, "offerings", "bucket")
	overview, err := os.ReadFile(filepath.Join(tree, "interfaces", "bucket", "docs", "overview.md"))
	if err != nil || os.RemoveAll(bucketDir) != nil || os.CopyFS(bucketDir, os.DirFS(filepath.Join(published, "bucket"))) != nil ||
		os.MkdirAll(filepath.Join(bucketDir, "docs"), 0o755) != nil || os.WriteFile(filepath.Join(bucketDir, "docs", "overview.md"), overview, 0o600) != nil {
		t.Fatal("cannot stand the published bucket in", err)
	}
	gp := filepath.Join(dir, "templates", "http-postgres", "pacto.yaml")
	raw, err := os.ReadFile(gp)
	if err != nil || os.WriteFile(gp, []byte(strings.Replace(string(raw), "      quotaGi: 10\n", "      class: seaweedfs\n", 1)), 0o600) != nil {
		t.Fatal("cannot point http-postgres at the published bucket", err)
	}
}
