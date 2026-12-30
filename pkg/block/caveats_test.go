package block

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// TestA: a kind reads with its article (unified audit U53).
func TestA(t *testing.T) {
	if A(KindOffering) != "an offering" || A(KindInterface) != "an interface" || A(KindAdapter) != "an adapter" || A(KindService) != "a service" {
		t.Fatal(A(KindOffering), A(KindService))
	}
}

// TestBuildLevelsAreTheDashboards (unified audit R12-33, RC90): the level
// record the CLI help and the MCP index say is the dashboard's step down
// record (BUILD_LEVELS in its vocabulary), word for word, so "How is this
// made?" names the same next level on every surface.
func TestBuildLevelsAreTheDashboards(t *testing.T) {
	raw, err := os.ReadFile("../dashboard/frontend/src/app/kit/vocab.ts")
	if err != nil {
		t.Fatal(err)
	}
	body, ok := strings.CutPrefix(string(raw)[strings.Index(string(raw), "export const BUILD_LEVELS"):], "export const BUILD_LEVELS")
	if !ok {
		t.Fatal("vocab.ts holds no BUILD_LEVELS")
	}
	body, _, _ = strings.Cut(body, "];")
	rows := regexp.MustCompile(`\['([^']*)', '([^']*)'\]`).FindAllStringSubmatch(body, -1)
	if len(rows) != len(BuildLevels) {
		t.Fatalf("the dashboard says %d levels, the record %d", len(rows), len(BuildLevels))
	}
	for i, r := range rows {
		if (BuildLevel{r[1], r[2]}) != BuildLevels[i] {
			t.Errorf("level %d: the dashboard says %q %q, the record %+v", i+1, r[1], r[2], BuildLevels[i])
		}
	}
}

// TestLevelNameOutsideTheLevels: a level no builder level holds reads as the
// platform plane.
func TestLevelNameOutsideTheLevels(t *testing.T) {
	for _, l := range []int{0, len(BuildLevels) + 1} {
		if got := LevelName(l); got != "platform plane" {
			t.Errorf("LevelName(%d) = %q", l, got)
		}
	}
	if got := LevelName(1); !strings.HasPrefix(got, "level 1, ") {
		t.Errorf("LevelName(1) = %q", got)
	}
}
