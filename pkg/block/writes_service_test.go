package block

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestWritesService (product review B11): a service plan and a golden-path
// start write a service contract; another start of the golden-path kind
// and any other kind do not.
func TestWritesService(t *testing.T) {
	for name, tc := range map[string]struct {
		p    Plan
		want bool
	}{
		"service":            {Plan{Kind: KindService}, true},
		"golden-path start":  {Plan{Kind: KindGoldenPath, Change: Change{Start: &Start{GoldenPath: &Ref{Repo: "r/gp"}}}}, true},
		"golden-path edit":   {Plan{Kind: KindGoldenPath}, false},
		"golden-path import": {Plan{Kind: KindGoldenPath, Change: Change{Start: &Start{Import: &Ref{Repo: "r/gp"}}}}, false},
		"offering":           {Plan{Kind: KindOffering}, false},
	} {
		if got := writesService(tc.p); got != tc.want {
			t.Errorf("%s: writesService = %v, want %v", name, got, tc.want)
		}
	}
}

// kindGuard is a plan check that tells a service plan by its kind alone,
// which skips the golden-path start that creates a service.
var kindGuard = regexp.MustCompile(`\bp\.Kind [!=]= KindService\b`)

// TestServiceChecksUseWritesService (product review B11): every check of
// the package that runs on a service plan asks writesService, so a service
// a golden path creates gets every check an edited service gets.
func TestServiceChecksUseWritesService(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(raw), "\n") {
			if kindGuard.MatchString(line) && !strings.Contains(line, "KindGoldenPath") { // writesService itself
				t.Errorf("%s:%d tells a service plan by its kind: ask writesService(p)", f, i+1)
			}
		}
	}
}
