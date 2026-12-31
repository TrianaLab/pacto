package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"testing"
	"testing/fstest"
)

// treeFS is one of the demo's embedded trees (bundles, partners, story) as the tab holds it: in memory (main_wasm.go
// embeds them), read from disk once per test binary. A test that opened the tree on disk instead paid a file open per
// bundle file on every fleet build, which the tab never pays (TestPreviewNeverMovesLiveFacts: a third of its time in
// syscall.Open, folding the fleet again after each write; far more under -race).
func treeFS(dir string) fs.FS {
	v, _ := trees.LoadOrStore(dir, sync.OnceValue(func() fs.FS {
		m := fstest.MapFS{}
		root := os.DirFS(dir)
		if err := fs.WalkDir(root, ".", func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			b, err := fs.ReadFile(root, p)
			m[p] = &fstest.MapFile{Data: b, Mode: 0o444}
			return err
		}); err != nil {
			panic("reading the demo tree " + dir + ": " + err.Error())
		}
		return m
	}))
	return v.(func() fs.FS)()
}

var trees sync.Map

// TestTestsReadTheEmbeddedTreesFromMemory fails a test that opens bundles, partners or story on disk instead of
// through treeFS, the in-memory tree the tab embeds.
func TestTestsReadTheEmbeddedTreesFromMemory(t *testing.T) {
	disk := regexp.MustCompile(`os\.DirFS\("(bundles|partners|story)"\)`)
	files, _ := filepath.Glob("*_test.go")
	for _, f := range files {
		if f == "tree_fs_test.go" {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range disk.FindAll(src, -1) {
			t.Errorf("%s: %s opens the tree on disk: use treeFS", f, m)
		}
	}
}
