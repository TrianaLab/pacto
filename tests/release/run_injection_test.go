package release

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// An expression GitHub expands inside a run: block is pasted into the shell
// script before the shell parses it, so a value someone else chose (a PR title,
// a branch name, a workflow_dispatch input) becomes shell code. Such values reach
// a script only through env:, where the shell reads them as data. This gate
// reads every workflow and action in the repository and fails on an
// ${{ inputs.* }}, ${{ github.event.* }}, ${{ github.head_ref }}, actor name,
// step or job output, secret or env value inside a run: block or a
// github-script script: (outputs carry what an earlier step read, secrets
// would be pasted into the script's text).

var untrustedInRun = regexp.MustCompile(`\$\{\{[^}]*\b(inputs\.|github\.event\.|github\.head_ref|github\.(triggering_)?actor|steps\.[^}]*\.outputs|needs\.[^}]*\.outputs|secrets\.|env\.)`)

// runInjections returns "path: run block" for every run: value in doc that
// expands an untrusted expression.
func runInjections(name string, doc []byte) ([]string, error) {
	var root any
	if err := yaml.Unmarshal(doc, &root); err != nil {
		return nil, err
	}
	var hits []string
	var walk func(any, string)
	walk = func(n any, at string) {
		switch v := n.(type) {
		case map[string]any:
			for k, c := range v {
				if s, ok := c.(string); ok && (k == "run" || k == "script") && untrustedInRun.MatchString(s) {
					hits = append(hits, name+at+": "+strings.TrimSpace(s))
				}
				walk(c, at+"."+k)
			}
		case []any:
			for _, c := range v {
				walk(c, at+"[]")
			}
		}
	}
	walk(root, "")
	return hits, nil
}

func TestNoUntrustedExpressionInRunBlocks(t *testing.T) {
	root := repoRoot(t)
	var files []string
	for _, g := range []string{".github/workflows/*.yml", ".github/workflows/*.yaml", ".github/actions/*/action.yml", "action.yml", "integrations/github-action/action.yml"} {
		m, _ := filepath.Glob(filepath.Join(root, g))
		files = append(files, m...)
	}
	if len(files) < 5 {
		t.Fatalf("found %d workflow files; the glob no longer reaches them", len(files))
	}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		rel, _ := filepath.Rel(root, f)
		hits, err := runInjections(rel, data)
		if err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
		for _, h := range hits {
			t.Errorf("an untrusted expression is expanded into shell; pass it through env: instead\n%s", h)
		}
	}
}

// The gate's own cases: what it must catch and what it must leave alone.
func TestRunInjectionsCases(t *testing.T) {
	for doc, want := range map[string]int{
		"jobs:\n  a:\n    steps:\n      - run: echo ${{ github.event.pull_request.title }}\n":                                    1,
		"runs:\n  steps:\n    - run: make ${{ inputs.target }}\n":                                                                1,
		"jobs:\n  a:\n    steps:\n      - run: echo ${{github.event.inputs.source_sha}}\n":                                       1,
		"jobs:\n  a:\n    steps:\n      - env:\n          X: ${{ inputs.x }}\n        run: echo \"$X\"\n":                        0,
		"jobs:\n  a:\n    steps:\n      - name: ${{ inputs.target }}\n        run: echo ${{ needs.d.result }} ${{ matrix.x }}\n": 0,
		"jobs:\n  a:\n    steps:\n      - run: echo ${{ needs.d.outputs.v }}\n":                                                  1,
		"jobs:\n  a:\n    steps:\n      - run: docker build ${{ steps.cache.outputs.flags }} .\n":                                1,
		"jobs:\n  a:\n    steps:\n      - run: git push origin ${{ github.head_ref }}\n":                                         1,
		"jobs:\n  a:\n    steps:\n      - run: echo ${{ secrets.GITHUB_TOKEN }} | helm registry login\n":                         1,
		"jobs:\n  a:\n    steps:\n      - run: login --username ${{ github.actor }}\n":                                           1,
		"jobs:\n  a:\n    steps:\n      - with:\n          script: core.info('${{ github.event.issue.title }}')\n":               1,
	} {
		hits, err := runInjections("w", []byte(doc))
		if err != nil || len(hits) != want {
			t.Errorf("%q: hits %v err %v, want %d", doc, hits, err, want)
		}
	}
	if _, err := runInjections("w", []byte("a: [")); err == nil {
		t.Error("a broken document parsed")
	}
}

// A recovery's source_sha is checked as a full commit SHA before the checkout
// that reads it.
func TestReleaseRecoveryValidatesSourceSHAFirst(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(repoRoot(t), ".github/workflows/release.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var wf struct {
		Jobs map[string]struct {
			Steps []struct {
				Uses string            `yaml:"uses"`
				Env  map[string]string `yaml:"env"`
				Run  string            `yaml:"run"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(data, &wf); err != nil {
		t.Fatal(err)
	}
	steps := wf.Jobs["detect"].Steps
	if len(steps) == 0 {
		t.Fatal("release.yml has no detect job")
	}
	first := steps[0]
	if !strings.Contains(first.Env["SOURCE_SHA"], "inputs.source_sha") || !strings.Contains(first.Run, `^[0-9a-f]{40}$`) || !strings.Contains(first.Run, "exit 1") {
		t.Errorf("the detect job's first step must refuse a source_sha that is not 40 hex characters; it is %+v", first)
	}
}

// TestCIActionPassesTargetWordsToMake runs the ci composite action's make step
// with a stand-in make: a target that carries a variable, such as
// "ci-engine ENGINE_SHARD=app", reaches make as two words, read as data and
// never as shell code.
func TestCIActionPassesTargetWordsToMake(t *testing.T) {
	doc, err := os.ReadFile(filepath.Join(repoRoot(t), ".github/actions/ci/action.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var action struct {
		Runs struct {
			Steps []struct {
				Run string            `yaml:"run"`
				Env map[string]string `yaml:"env"`
			} `yaml:"steps"`
		} `yaml:"runs"`
	}
	if err := yaml.Unmarshal(doc, &action); err != nil {
		t.Fatal(err)
	}
	script := ""
	for _, s := range action.Runs.Steps {
		if _, ok := s.Env["TARGET"]; ok {
			script = s.Run
		}
	}
	if script == "" {
		t.Fatal("the ci action has no make step that reads TARGET")
	}
	bin := t.TempDir()
	out := filepath.Join(t.TempDir(), "args")
	if err := os.WriteFile(filepath.Join(bin, "make"), []byte("#!/bin/bash\nprintf '%s\\n' \"$@\" > \""+out+"\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", "-c", script)
	cmd.Dir = t.TempDir()
	cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "TARGET=ci-engine ENGINE_SHARD=app $(touch pwned)")
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("make step: %v: %s", err, b)
	}
	got, _ := os.ReadFile(out)
	if want := "ci-engine\nENGINE_SHARD=app\n$(touch\npwned)\n"; string(got) != want {
		t.Fatalf("make got %q, want %q", got, want)
	}
	if _, err := os.Stat(filepath.Join(cmd.Dir, "pwned")); err == nil {
		t.Fatal("the target ran as shell code")
	}
}
