package door

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

var today = time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)

// starterRecipe is the starter catalog's pacto-k3s recipe as a block (C3).
func starterRecipe(t *testing.T) block.Block {
	t.Helper()
	const dir = "../../catalog/starter/adapters/pacto/k3s"
	b := block.Block{Ref: block.Ref{Repo: "ghcr.io/trianalab/pacto/catalog/adapters/pacto/k3s", Version: "1.0.0", Digest: "sha256:k3s"},
		Name: "pacto-k3s", Kind: block.KindAdapter, Files: map[string][]byte{}}
	err := fs.WalkDir(os.DirFS(dir), ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b.Files[p], err = os.ReadFile(filepath.Join(dir, p))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// priced is a recipe whose targets a, b and c cost what prices says, in USD.
func priced(prices map[string]string) block.Block {
	b := block.Block{Ref: block.Ref{Repo: "reg.io/acme/adapters/recipe", Version: "1.0.0", Digest: "sha256:abc"}, Name: "recipe", Kind: block.KindAdapter,
		Files: map[string][]byte{}}
	cost := "cost:\n  targets:\n"
	for target, monthly := range prices {
		b.Files["docs/setup/"+target+".md"] = []byte("1. Launch\n\n   ```bash\n   launch\n   ```\n\n## Risks\n\n- " + target + " risk.\n")
		cost += "    " + target + ": {monthly: " + monthly + ", currency: USD, source: https://example.com/price, checked: \"2026-12-20\"}\n"
	}
	b.Files["producers.yaml"] = []byte("producer: oci://reg.io/acme/crossplane/recipe:1.0.0\ntarget: {apiVersion: x.io/v1, kind: X}\nclasses:\n  default: recipe\n" + cost)
	return b
}

func TestRecommendLaptopIsItsOwnStart(t *testing.T) {
	doors := Recommend(Laptop, 0, "USD", []block.Block{starterRecipe(t)}, today)
	if len(doors) != 1 || doors[0].Start != Laptop || doors[0].Target != "" || doors[0].Recipe != "" ||
		doors[0].Primary != "pacto init my-service --from http-postgres --owner my-team" || doors[0].Estimate.Over(0) {
		t.Fatalf("%+v", doors)
	}
}

// TestRecommendUnknownWhereHasNoDoor: a Where that is none of Wheres
// (a typo past the caller's check) opens no door rather than a guessed one.
func TestRecommendUnknownWhereHasNoDoor(t *testing.T) {
	if doors := Recommend("moon", 100, "USD", []block.Block{priced(map[string]string{"a": "0"})}, today); doors != nil {
		t.Fatalf("%+v", doors)
	}
}

func TestRecommendFreeCloudAtZeroOffersOnlyZeroCostTargets(t *testing.T) {
	doors := Recommend(FreeCloud, 0, "USD", []block.Block{starterRecipe(t)}, today)
	if len(doors) != 1 {
		t.Fatalf("%+v", doors)
	}
	d := doors[0]
	if d.Start != FreeCloud || d.Target != "oracle" || d.Primary != "pacto bootstrap oracle --plan plan.json" || len(d.Risks) == 0 ||
		d.Recipe != "ghcr.io/trianalab/pacto/catalog/adapters/pacto/k3s:1.0.0@sha256:k3s" || d.Estimate.Monthly != 0 ||
		len(d.Estimate.Allowances) != 1 || d.Estimate.Allowances[0].Used != 8760 || d.Estimate.Allowances[0].Limit != 9000 {
		t.Fatalf("%+v", d)
	}
}

func TestRecommendOrdersByEstimateThenName(t *testing.T) {
	r := priced(map[string]string{"generic": "5", "aws": "5", "gcp": "1"})
	var got []string
	for _, d := range Recommend(Credits, 10, "USD", []block.Block{r}, today) {
		got = append(got, d.Target)
	}
	if want := []string{"gcp", "aws", "generic", ""}; len(got) != len(want) || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] || got[3] != want[3] {
		t.Fatalf("order %q, want %q", got, want)
	}
	if doors := Recommend(FreeCloud, 4, "USD", []block.Block{r}, today); len(doors) != 1 || doors[0].Target != "gcp" {
		t.Fatalf("a target over the budget was offered: %+v", doors)
	}
}

func TestRecommendCreditsEndsWithGraduating(t *testing.T) {
	doors := Recommend(Credits, 0, "USD", []block.Block{starterRecipe(t)}, today)
	last := doors[len(doors)-1]
	if len(doors) != 2 || doors[0].Target != "oracle" || last.Start != Credits || last.Primary != "pacto export helm -o pacto-installation" || !last.Estimate.Over(0) {
		t.Fatalf("%+v", doors)
	}
}

func TestRecommendSkipsATargetWhoseStepsDoNotRead(t *testing.T) {
	r := priced(map[string]string{"gcp": "0"})
	r.Files["docs/setup/gcp.md"] = []byte("1. Launch\n\n   ```sh\n   launch\n   ```\n")
	if doors := Recommend(FreeCloud, 0, "USD", []block.Block{r}, today); len(doors) != 0 {
		t.Fatalf("%+v", doors)
	}
}

func TestAnswersEveryWhereAndOnlyReadsRecipesWhenNeeded(t *testing.T) {
	reads := 0
	recipes := func() ([]block.Block, error) { reads++; return []block.Block{starterRecipe(t)}, nil }
	all, err := Answers("", 0, "USD", recipes, today)
	if err != nil || len(all) != 3 || all[0].Where != Laptop || all[1].Where != FreeCloud || all[2].Where != Credits || reads != 1 {
		t.Fatalf("%v %+v reads %d", err, all, reads)
	}
	if one, err := Answers(Laptop, 0, "USD", recipes, today); err != nil || len(one) != 1 || reads != 1 {
		t.Fatalf("laptop read the recipes: %v %+v reads %d", err, one, reads)
	}
	for _, tc := range []struct {
		where  Where
		budget float64
	}{{"moon", 0}, {Laptop, -1}} {
		if _, err := Answers(tc.where, tc.budget, "USD", recipes, today); !isArgumentInvalid(err) {
			t.Errorf("%q %v: %v", tc.where, tc.budget, err)
		}
	}
	boom := errors.New("no registry")
	if _, err := Answers(FreeCloud, 0, "USD", func() ([]block.Block, error) { return nil, boom }, today); !errors.Is(err, boom) {
		t.Fatalf("%v", err)
	}
}

func isArgumentInvalid(err error) bool {
	rf, ok := refusal.As(err)
	return ok && rf.Code == refusal.ArgumentInvalid
}
