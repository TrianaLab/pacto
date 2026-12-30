package main

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/door"
)

// TestDemoRecipeIsTheShippedRecipe: the demo's recipe copy is byte for byte
// the one Pacto ships, so it never drifts from it.
func TestDemoRecipeIsTheShippedRecipe(t *testing.T) {
	n := 0
	err := fs.WalkDir(embeddedRecipes, recipeDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		n++
		got, _ := fs.ReadFile(embeddedRecipes, p)
		want, err := os.ReadFile(filepath.Join("..", "..", "catalog", "starter", "adapters", "pacto", "k3s", filepath.FromSlash(strings.TrimPrefix(p, recipeDir+"/"))))
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("%s differs from the shipped recipe (%v): copy it again", p, err)
		}
		return nil
	})
	if err != nil || n < 10 {
		t.Fatalf("walked %d files: %v", n, err)
	}
}

// TestDemoDoorAnswersEveryStartingPoint (#706 4.1, 5.2): Home's first-run
// state reads Laptop, Free cloud and Credits on the demo, each with a door.
func TestDemoDoorAnswersEveryStartingPoint(t *testing.T) {
	out, err := door.Answers("", 0, door.Currency, func() ([]block.Block, error) { return demoRecipes(context.Background()) }, time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range out {
		if len(a.Doors) == 0 {
			t.Errorf("%s answers no door at a 0 budget", a.Where)
		}
	}
	if len(out) != 3 {
		t.Errorf("answers %d starting points, want 3", len(out))
	}
}
