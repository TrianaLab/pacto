package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestScenarioFilesValidate: every committed scenario loads and validates,
// and a ci.mk target runs it through SCENARIO_RUN in a kind group of the
// selection map, so no scenario file exists that CI never runs.
func TestScenarioFilesValidate(t *testing.T) {
	files, err := filepath.Glob("../scenarios/*.yaml")
	if err != nil || len(files) == 0 {
		t.Fatalf("no scenario files: %v", err)
	}
	mk, err := os.ReadFile("../../../../ci.mk")
	if err != nil {
		t.Fatal(err)
	}
	selection, err := os.ReadFile("../../../../.github/ci-selection.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		sc, err := Load(f)
		if err != nil {
			t.Errorf("%s: %v", f, err)
			continue
		}
		recipe := "$(SCENARIO_RUN) tests/acceptance/kind/scenarios/" + filepath.Base(f)
		before, _, ok := strings.Cut(string(mk), recipe)
		if !ok {
			t.Errorf("no ci.mk recipe runs %s", recipe)
			continue
		}
		target := "test-acceptance-kind-" + sc.Name + ":"
		if !strings.HasSuffix(strings.TrimSpace(before), target) {
			t.Errorf("the ci.mk recipe running %s is not target %s", f, target)
		}
		if !strings.Contains(string(selection), `"`+sc.Name+`"`) {
			t.Errorf("%s is in no kind group of .github/ci-selection.json (tests/ciselect/gen.go)", sc.Name)
		}
	}
}

// TestNodeRequirePathsAreAbsolute: a `node -e "...require(process.argv[1])..."`
// run reads its file by an absolute path (${ROOT}/...): node's require takes
// a bare release/release-plan.json for a package name, which failed every
// profile's setup in run 49323487598.
func TestNodeRequirePathsAreAbsolute(t *testing.T) {
	files, _ := filepath.Glob("../scenarios/*.yaml")
	profiles, _ := filepath.Glob("../scenarios/profiles/*.yaml")
	arg := regexp.MustCompile(`require\(process\.argv\[1\]\)[^"]*",\s*"?([^",\]]+)`)
	for _, f := range append(files, profiles...) {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(b), "\n") {
			if !strings.Contains(line, "node") || !strings.Contains(line, "require(process.argv[1])") {
				continue
			}
			m := arg.FindStringSubmatch(line)
			if m == nil || !(strings.HasPrefix(m[1], "${ROOT}/") || strings.HasPrefix(m[1], "/")) {
				t.Errorf("%s:%d: node require reads %q: name it absolutely, ${ROOT}/...", f, i+1, m)
			}
		}
	}
}
