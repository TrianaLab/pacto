package main

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/block"
)

// embeddedRecipes is the signed bootstrap recipe pacto bootstrap runs
// (catalog/starter/adapters/pacto/k3s), copied byte for byte apart from the
// demo's starter copy so the demo fleet stays as it is: Home's first-run
// state reads GET /api/door in the browser as it does on an installation,
// Laptop, Free cloud and Credits each with its estimate and its command.
//
//go:embed recipes
var embeddedRecipes embed.FS

const recipeDir = "recipes/pacto/k3s"

// demoRecipes is that recipe as the block the door reads, digested from its
// files so the reference is stable.
func demoRecipes(context.Context) ([]block.Block, error) {
	b := block.Block{Ref: block.Ref{Repo: strings.TrimPrefix(catalogRegistry, "oci://") + "adapters/pacto/k3s", Version: "1.1.0"},
		Name: "pacto-k3s", Kind: block.KindAdapter, Files: map[string][]byte{}}
	h := sha256.New()
	err := fs.WalkDir(embeddedRecipes, recipeDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := fs.ReadFile(embeddedRecipes, p)
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(p, recipeDir+"/")
		b.Files[rel] = raw
		h.Write([]byte(rel))
		h.Write(raw)
		return nil
	})
	if err != nil {
		return nil, err
	}
	b.Ref.Digest = "sha256:" + hex.EncodeToString(h.Sum(nil))
	return []block.Block{b}, nil
}
