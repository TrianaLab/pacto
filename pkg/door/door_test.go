package door

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/recipe"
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
	if d.Start != FreeCloud || d.Target != "oracle" || d.Primary != "pacto bootstrap oracle --input region=<region> --input compartment=<compartment> --plan plan.json" || len(d.Risks) == 0 ||
		d.Recipe != "ghcr.io/trianalab/pacto/catalog/adapters/pacto/k3s:1.0.0@sha256:k3s" || d.Estimate.Monthly != 0 ||
		len(d.Estimate.Allowances) != 1 || d.Estimate.Allowances[0].Used != 8760 || d.Estimate.Allowances[0].Limit != 9000 {
		t.Fatalf("%+v", d)
	}
}

// TestFreeCloudOracleNeedsNoDomain: the 0 USD door asks for the region and
// the compartment, and no domain, no Cloudflare token and no backup key.
func TestFreeCloudOracleNeedsNoDomain(t *testing.T) {
	doors := Recommend(FreeCloud, 0, "USD", []block.Block{starterRecipe(t)}, today)
	if len(doors) != 1 || !slices.Equal(doors[0].Needs, []string{"region", "compartment"}) {
		t.Fatalf("%+v", doors)
	}
}

// valid is a value each starter recipe input's schema takes.
var valid = map[string]string{"domain": "pacto.example.com", "region": "eu-madrid-1", "compartment": "ocid1.compartment.oc1..aaaa",
	"sshPublicKey": "ssh-ed25519 AAAA", "backupS3Endpoint": "https://s3.example.com"}

// TestNeedsEqualsWhatParseAsks: for every target of the starter recipe, a
// plan given exactly the door's needs succeeds and asks for exactly its
// secrets, and a plan missing one need is refused naming it.
func TestNeedsEqualsWhatParseAsks(t *testing.T) {
	b := starterRecipe(t)
	for _, target := range block.SetupProviders {
		doc, err := block.Setup(b, target)
		if err != nil {
			continue
		}
		needs, err := recipe.Needs(doc, b.Files[recipe.SchemaFile])
		if err != nil {
			t.Fatalf("%s: %v", target, err)
		}
		given, secrets := map[string]string{}, []string{}
		for _, n := range needs {
			if strings.HasPrefix(n, "<") {
				secrets = append(secrets, n)
				continue
			}
			v, ok := valid[n]
			if !ok {
				t.Fatalf("%s needs %s: add a value its schema takes to valid", target, n)
			}
			given[n] = v
		}
		p, err := recipe.Parse(doc, b.Files[recipe.SchemaFile], given)
		if err != nil {
			t.Fatalf("%s with its needs %q: %v", target, needs, err)
		}
		var asked []string
		for _, v := range p.Inputs {
			if strings.HasPrefix(v, "<from env ") {
				asked = append(asked, v)
			}
		}
		slices.Sort(asked)
		slices.Sort(secrets)
		if !slices.Equal(asked, secrets) {
			t.Errorf("%s: the plan asks for secrets %q, the door names %q", target, asked, secrets)
		}
		for n := range given {
			less := maps.Clone(given)
			delete(less, n)
			if _, err := recipe.Parse(doc, b.Files[recipe.SchemaFile], less); !isArgumentInvalid(err) || !strings.Contains(err.Error(), n) {
				t.Errorf("%s without %s: %v", target, n, err)
			}
		}
	}
}

func TestRecommendOrdersByEstimateThenName(t *testing.T) {
	r := priced(map[string]string{"generic": "5", "aws": "5", "gcp": "1"})
	var got []string
	for _, d := range Recommend(Credits, 10, "USD", []block.Block{r}, today) {
		got = append(got, d.Target)
	}
	if !slices.Equal(got, []string{"gcp", "aws", "generic"}) {
		t.Fatalf("order %q", got)
	}
	if doors := Recommend(Credits, 4, "USD", []block.Block{r}, today); len(doors) != 1 || doors[0].Target != "gcp" {
		t.Fatalf("a target over the budget was offered: %+v", doors)
	}
}

// TestFreeCloudAndCreditsShareNoDoor: free-cloud holds the targets that
// cost nothing and credits those that cost money, at any budget, so the two
// never list the same door; graduating is the Credits answer's link, never
// a door with an unknown estimate under a budget it cannot fit.
func TestFreeCloudAndCreditsShareNoDoor(t *testing.T) {
	r := priced(map[string]string{"oracle": "0", "hetzner": "17"})
	for _, budget := range []float64{0, 20, 1000} {
		answers, err := Answers("", budget, "USD", func() ([]block.Block, error) { return []block.Block{r}, nil }, today)
		if err != nil {
			t.Fatal(err)
		}
		seen := map[string]Where{}
		for _, a := range answers {
			for _, d := range a.Doors {
				if prev, ok := seen[d.Primary]; ok {
					t.Errorf("budget %v: %q under %s and %s", budget, d.Primary, prev, a.Where)
				}
				seen[d.Primary] = a.Where
				if d.Estimate.Over(budget) {
					t.Errorf("budget %v: %q passes the budget", budget, d.Primary)
				}
			}
			if (a.Graduate != "") != (a.Where == Credits) {
				t.Errorf("%s graduate %q", a.Where, a.Graduate)
			}
		}
	}
	if doors := Recommend(Credits, 0, "USD", []block.Block{r}, today); len(doors) != 0 {
		t.Fatalf("credits at 0 USD: %+v", doors)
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
