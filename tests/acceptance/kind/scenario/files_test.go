package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// TestScenarioFilesValidate: every committed scenario loads and validates,
// and a ci.mk target runs it through SCENARIO_RUN in a kind group of the
// selection map or a workflow of its own (solo-fit.yml), so no scenario file
// exists that CI never runs.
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
		if !strings.Contains(string(selection), `"`+sc.Name+`"`) && !ownWorkflowRuns(t, sc.Name) {
			t.Errorf("%s is in no kind group of .github/ci-selection.json (tests/ciselect/gen.go) and no workflow runs it", sc.Name)
		}
	}
}

// TestLiveScenarioFilesValidate: every live-cloud scenario loads and
// validates on this runner, and .github/workflows/live-cloud.yml runs it.
func TestLiveScenarioFilesValidate(t *testing.T) {
	files, err := filepath.Glob("../../live/scenarios/*.yaml")
	if err != nil || len(files) == 0 {
		t.Fatalf("no live scenario files: %v", err)
	}
	wf, err := os.ReadFile("../../../../.github/workflows/live-cloud.yml")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if _, err := Load(f); err != nil {
			t.Errorf("%s: %v", f, err)
		}
		if !strings.Contains(string(wf), "tests/acceptance/live/scenarios/"+filepath.Base(f)) {
			t.Errorf("live-cloud.yml never runs %s", f)
		}
	}
}

// ownWorkflowRuns reports whether a workflow runs the scenario itself
// (scripts/ci/kind-scenario.sh NAME).
func ownWorkflowRuns(t *testing.T, name string) bool {
	t.Helper()
	files, _ := filepath.Glob("../../../../.github/workflows/*.yml")
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if regexp.MustCompile(`kind-scenario\.sh ` + regexp.QuoteMeta(name) + `\b`).Match(b) {
			return true
		}
	}
	return false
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
			if m == nil || !strings.HasPrefix(m[1], "${ROOT}/") && !strings.HasPrefix(m[1], "/") {
				t.Errorf("%s:%d: node require reads %q: name it absolutely, ${ROOT}/...", f, i+1, m)
			}
		}
	}
}

// TestPublishedMeansLanded: a check that the member published (a
// lastPush.ref expect) also expects lastPush.error empty. A failed attempt
// moves lastPush too and leaves the previous snapshot in the registry, so
// cluster-join approved against a stale key in run 51078868408.
func TestPublishedMeansLanded(t *testing.T) {
	files, _ := filepath.Glob("../scenarios/*.yaml")
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var doc yaml.Node
		if err := yaml.Unmarshal(b, &doc); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		walkSeqs(&doc, func(seq *yaml.Node) {
			var ref *yaml.Node
			landed := false
			for _, m := range seq.Content {
				switch path := mapValue(m, "path"); {
				case strings.Contains(path, ".installation.lastPush.ref") && mapValue(m, "matches") != "":
					ref = m
				case strings.Contains(path, ".installation.lastPush.error") && mapValue(m, "empty") == "true":
					landed = true
				}
			}
			if ref != nil && !landed {
				t.Errorf("%s:%d: a lastPush.ref expect without {path: '{.installation.lastPush.error}', empty: true}", f, ref.Line)
			}
		})
	}
}

// walkSeqs calls fn on every sequence node under n.
func walkSeqs(n *yaml.Node, fn func(*yaml.Node)) {
	if n.Kind == yaml.SequenceNode {
		fn(n)
	}
	for _, c := range n.Content {
		walkSeqs(c, fn)
	}
}

// mapValue is the scalar value of key in mapping m, empty otherwise.
func mapValue(m *yaml.Node, key string) string {
	if m.Kind != yaml.MappingNode {
		return ""
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1].Value
		}
	}
	return ""
}
