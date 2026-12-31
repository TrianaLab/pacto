package app

import (
	"bytes"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/internal/pactify"
	"github.com/trianalab/pacto/v5/pkg/block"
)

// TestPactifyEqualsInit (B13): over every folder of the discovery fixtures
// pacto init accepts, a scratch:<dir> block start carries the files pacto
// init --plan plans, byte for byte as applying the plan writes them; the
// one difference is the service.version init leaves to the first publish,
// which the start sets to the version pacto ci derives for it
// (withFirstVersion). A folder that already holds the files init appends
// to (AGENTS.md, .pactoignore) is compared too, so a start that drops an
// appended file differs.
func TestPactifyEqualsInit(t *testing.T) {
	s := NewService(nil, nil)
	var dirs []string
	for _, pattern := range []string{"../discover/testdata/*", "../discover/testdata/*/*"} {
		m, _ := filepath.Glob(pattern)
		dirs = append(dirs, m...)
	}
	appended := t.TempDir()
	if err := os.CopyFS(appended, os.DirFS("../discover/testdata/complete")); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"AGENTS.md": "# Agents\n\nRun the tests first.\n", ".pactoignore": "tmp/"} {
		if err := os.WriteFile(filepath.Join(appended, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	dirs = append(dirs, appended)
	n, appends := 0, 0
	for _, dir := range dirs {
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			continue
		}
		r, err := s.Init(t.Context(), InitOptions{Dir: dir, Name: "svc", Owner: "team", Plan: true})
		if err != nil {
			continue // a folder init refuses is no start either
		}
		want := map[string][]byte{}
		for _, f := range r.Files {
			if f.Action == pactify.Append {
				appends++
			}
			if data, err := r.Written(f); err != nil {
				t.Fatal(err)
			} else if data != nil {
				want[f.Path] = data
			}
		}
		if raw := want[DefaultContractPath]; raw != nil {
			want[DefaultContractPath] = withFirstVersion(raw)
		}
		p, err := draftScratch(t.Context(), s, block.Change{Kind: block.KindService, Name: "svc", Owner: "team",
			Start: &block.Start{Scratch: &block.Scratch{Dir: dir}}})
		if err != nil {
			t.Errorf("%s: init plans it, the scratch start refuses it: %v", dir, err)
			continue
		}
		n++
		paths := map[string]bool{}
		for k := range want {
			paths[k] = true
		}
		for k := range p.Files {
			paths[k] = true
		}
		for _, path := range slices.Sorted(maps.Keys(paths)) {
			if !bytes.Equal(want[path], p.Files[path]) {
				t.Errorf("%s: %s differs:\ninit:\n%s\nscratch:\n%s", dir, path, want[path], p.Files[path])
			}
		}
	}
	if n < 10 || appends == 0 {
		t.Fatalf("compared %d folders and %d appended files: the walk missed the fixtures", n, appends)
	}
}
