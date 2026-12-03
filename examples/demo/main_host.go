//go:build !(js && wasm)

package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/trianalab/pacto/v4/examples/story"
)

// This binary is meant to be built for the browser (GOOS=js GOARCH=wasm). The
// host build exists so `go build ./...` and `go test ./...` work, and for one
// command the Compose and Kubernetes demos run from the checkout:
//
//	go run ./examples/demo export-fleet DIR
//
// writes the organization around the narrative (source_org.go), the very
// contracts the WebAssembly demo holds in memory, as bundle directories
// DIR/<service>/<version>, and DIR/fleet.tsv with one "<service>\t<version>"
// line per directory in publish order, so all three demos show one fleet.
func main() {
	if len(os.Args) == 3 && os.Args[1] == "export-fleet" {
		if err := exportFleet(os.Args[2], "examples/demo/bundles"); err != nil {
			fmt.Fprintln(os.Stderr, "export-fleet:", err)
			os.Exit(1)
		}
		return
	}
	fmt.Println("pacto dashboard demo: build with GOOS=js GOARCH=wasm (see Makefile), or run export-fleet DIR")
}

// exportFleet writes the organization's revisions under dir. bundles is the
// narrative's bundle directory, which holds the golden path half of them name
// as their origin. The clock is the story's, so the export is the same bytes
// on every run and a published bundle never moves.
func exportFleet(dir, bundles string) error {
	demoClock = story.Now
	src, err := NewEmbedSource(os.DirFS(bundles))
	if err != nil {
		return err
	}
	revs, _, err := orgRevisions(demoDigest(src, "http-service", "1.0.0"))
	if err != nil {
		return err
	}
	var index strings.Builder
	for _, r := range revs {
		c := r.Bundle.Contract.Service
		out := filepath.Join(dir, c.Name, c.Version)
		if err := fs.WalkDir(r.Bundle.FS, ".", func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			b, err := fs.ReadFile(r.Bundle.FS, p)
			if err != nil {
				return err
			}
			f := filepath.Join(out, filepath.FromSlash(p))
			if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
				return err
			}
			return os.WriteFile(f, b, 0o644)
		}); err != nil {
			return fmt.Errorf("%s %s: %w", c.Name, c.Version, err)
		}
		fmt.Fprintf(&index, "%s\t%s\n", c.Name, c.Version)
	}
	return os.WriteFile(filepath.Join(dir, "fleet.tsv"), []byte(index.String()), 0o644)
}
