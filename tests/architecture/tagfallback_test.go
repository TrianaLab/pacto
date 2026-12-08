package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestOnlyRunRecordsFallBackToTags keeps oras-go's referrers-tag fallback
// away from evidence: delivery, refusal and evidence records never use the
// shared referrers-tag index, and only run records (unsigned statistics) may
// share a mutable index. Where a registry serves no Referrers API they use
// write-once tags (ocireferrer.PushWriteOnce), a different thing: one
// write-once, content-addressed tag per record, never the shared sha256- index.
func TestOnlyRunRecordsFallBackToTags(t *testing.T) {
	root := repoRoot(t)
	allowed := []string{"pkg/ocireferrer/repository.go", "pkg/runrecord/registry/registry.go"}
	var found []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".claude", "vendor", "node_modules", ".git":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(data), "AllowTagFallback") {
			rel, _ := filepath.Rel(root, path)
			found = append(found, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range found {
		if !slices.Contains(allowed, f) {
			t.Errorf("%s sets AllowTagFallback: only run records may fall back to the referrers tag", f)
		}
	}
	if len(found) != len(allowed) {
		t.Errorf("AllowTagFallback found in %v, want exactly %v", found, allowed)
	}
}

// writeOnceCallers are the only non-test files that may call
// ocireferrer.PushWriteOnce, each with the repository it writes (a harness
// under tests/ is marked test-only). A story that
// adds a caller adds its row here, so no one tags a user's apply or contract
// repository through the primitive unnoticed (#452 decision 11).
var writeOnceCallers = []string{
	// writeAcceptance: acceptance records of a service's published version,
	// in its own bundle repository (#524 D8).
	"internal/app/acceptance.go",
	// writeAcceptanceDraft: acceptance drafts in the same bundle repository,
	// written beside the kernel's planners with the other block writes.
	"internal/app/block_write.go",
	// keepIndexEntry: one write-once entry per published version in the
	// organization index, <registry>/pacto-index (CLI only, #452 decision 11).
	"internal/app/index_write.go",
	// writeAnchor and writeRecord: the subject ledger and write-once evidence
	// records in <prefix>pacto-evidence, the Evidence Server's only tagged
	// repository (#572).
	"internal/evidenceoci/ledger.go",
	// Store.Put and Store.Close: pending agent drafts, their closures and
	// day anchors in the installation's own <registry>/pacto-drafts, never
	// a user's apply or contract repository (510-S10).
	"pkg/blockdraft/registry/registry.go",
	// PutRecord and Push: the delivery record streams repository (records,
	// approvals, intents and identity pins) and the approvals repository, and
	// cluster join records in <registry>/pacto-targets; the operator's
	// recordstore.go and recorder.go and the CLI write through it.
	"pkg/deliveryrecord/deliveryrecord.go",
	// The publisher's own artifact and bundle repositories (pacto-sig tags,
	// CLI only); sign.go and apply.go (SBOMs) write through writeReferrer.
	"pkg/publish/registry.go",
	// Test-only signer, never shipped: publishMap plays `pacto block publish`
	// for the ladder kind in the kind scenarios, writing ladder-<n> of
	// <registry>/pacto-ladder with a private Sigstore's keyless signer.
	"tests/acceptance/kind/laddersign/main.go",
}

// writeOnceTagWriters name each write-once tag literal and the only files
// that may name it, each with the repository it writes.
var writeOnceTagWriters = map[string][]string{
	"draft-": {
		// pkg/publish.ApplyDraft: draft-<n> contract bundles in the service's
		// own bundle repository; bundle manifests go through the publish
		// applier.
		"pkg/publish/apply.go",
		// The pending agent drafts store: draft-<id> tags through
		// PushWriteOnce in <registry>/pacto-drafts alone (510-S10).
		"pkg/blockdraft/registry/registry.go",
	},
}

// writeOnceTagSimulators name a write-once tag and write no registry: the
// WASM demo's declarer and creator keep their draft-<n> lists in the browser
// tab (513-S6, 515-S6), and the scale profile adds draft-<n> rows to that
// in-browser list (#600).
var writeOnceTagSimulators = []string{"examples/demo/source_declare.go", "examples/demo/source_create_service.go", "examples/demo/source_scale.go"}

// TestOnlyAllowedCallersWriteOnceTags keeps write-once tags where the
// operator may push. Tests and the primitive itself are exempt.
func TestOnlyAllowedCallersWriteOnceTags(t *testing.T) {
	root := repoRoot(t)
	checkWriteOnceTagWriters(t, root)
	var found []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".claude", "vendor", "node_modules", ".git":
				return filepath.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || rel == "pkg/ocireferrer/writeonce.go" {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(data), "PushWriteOnce(") {
			found = append(found, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range found {
		if !slices.Contains(writeOnceCallers, f) {
			t.Errorf("%s calls ocireferrer.PushWriteOnce: add it to writeOnceCallers with the repository it writes, if #452 decision 11 lets the operator push there", f)
		}
	}
	if !slices.Equal(found, writeOnceCallers) {
		t.Errorf("PushWriteOnce callers %v, want exactly %v", found, writeOnceCallers)
	}
}

// tagIndexBuilders are the only production files that may name a referrers
// tag index (a sha256-<hex> tag): oras-go's fallback for run records.
var tagIndexBuilders = []string{"pkg/ocireferrer/repository.go", "pkg/runrecord/registry/registry.go"}

// tagLiterals reports whether a Go source holds a string literal that starts
// with prefix: "sha256-" is the shared referrers tag index cosign and
// go-containerregistry write on a registry without the Referrers API.
func tagLiterals(name string, src []byte, prefix string) (bool, error) {
	f, err := parser.ParseFile(token.NewFileSet(), name, src, parser.SkipObjectResolution)
	if err != nil {
		return false, err
	}
	found := false
	ast.Inspect(f, func(n ast.Node) bool {
		if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
			v, _ := strconv.Unquote(lit.Value)
			found = found || strings.HasPrefix(v, prefix)
		}
		return !found
	})
	return found, nil
}

// TestNoPactoReaderBuildsTheReferrersTagIndex keeps the shared sha256-<hex>
// index out of evidence: anyone with push can rewrite it, so no Pacto reader
// builds its tag (publisher signatures use pacto-sig tags, records use
// write-once stream tags). Comments are not literals and stay free to name it.
func TestNoPactoReaderBuildsTheReferrersTagIndex(t *testing.T) {
	for src, want := range map[string]bool{
		`package p; var t = "sha256-" + hex`:                        true,
		"package p; var t = fmt.Sprintf(`sha256-%s`)":               true,
		`package p; var t = "pacto-sig-" + hex`:                     false,
		"package p\n// the sha256-<hex> index\nvar d = \"sha256:\"": false,
	} {
		if got, err := tagLiterals("x.go", []byte(src), "sha256-"); err != nil || got != want {
			t.Errorf("tagLiterals(%q) = %v, %v; want %v", src, got, err, want)
		}
	}
	root := repoRoot(t)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".claude", "vendor", "node_modules", ".git":
				return filepath.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if !strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, "_test.go") || slices.Contains(tagIndexBuilders, rel) {
			return nil
		}
		src, err := os.ReadFile(path) //nolint:gosec // a path under the repository root
		if err != nil {
			return err
		}
		found, err := tagLiterals(rel, src, "sha256-")
		if err != nil {
			return err
		}
		if found {
			t.Errorf("%s holds a \"sha256-\" literal: Pacto never reads the shared referrers tag index", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// productionGo lists the repository's production Go files, relative to root.
func productionGo(t *testing.T, root string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".claude", "vendor", "node_modules", ".git":
				return filepath.SkipDir
			}
			return nil
		}
		if rel, _ := filepath.Rel(root, path); strings.HasSuffix(rel, ".go") && !strings.HasSuffix(rel, "_test.go") {
			files = append(files, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// checkWriteOnceTagWriters fails every production file but its writer that
// names a writeOnceTagWriters tag literal.
func checkWriteOnceTagWriters(t *testing.T, root string) {
	t.Helper()
	for prefix, writers := range writeOnceTagWriters {
		for _, rel := range productionGo(t, root) {
			src, err := os.ReadFile(filepath.Join(root, rel)) //nolint:gosec // a path under the repository root
			if err != nil {
				t.Fatal(err)
			}
			if found, err := tagLiterals(rel, src, prefix); err != nil || found && !slices.Contains(writers, rel) && !slices.Contains(writeOnceTagSimulators, rel) {
				t.Errorf("%s names a %q tag (%v): only %v write those write-once tags", rel, prefix, err, writers)
			}
		}
	}
}
