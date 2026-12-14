package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeScenario(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadErrors(t *testing.T) {
	dir := t.TempDir()
	for name, tc := range map[string]struct{ body, want string }{
		"bad yaml":      {"name: [", "did not find"},
		"unknown field": {header + "nope: 1\nsteps: [{name: a, do: [{pass: x}]}]\n", "field nope not found"},
		"no profile":    {header + "profile: missing\nsteps: [{name: a, do: [{pass: x}]}]\n", "profile missing"},
		"bad profile":   {header + "profile: broken\nsteps: [{name: a, do: [{pass: x}]}]\n", "profile broken"},
		"vars not map":  {header + "vars: [a]\nsteps: [{name: a, do: [{pass: x}]}]\n", "vars is a mapping"},
		"var not str":   {header + "vars: {a: [1]}\nsteps: [{name: a, do: [{pass: x}]}]\n", "var a is not a string"},
		"bad duration":  {"name: t\nbudget: soon\nsteps: [{name: a, do: [{pass: x}]}]\n", "invalid duration"},
		"invalid":       {"name: T\nsteps: []\n", "lowercase dashed name"},
		"flow comma":    {header + "steps: [{name: a, do: [{run: [kubectl, delete, a,b, x, \"c,d\", e]}]}]\n", "line 3: a,b is two items"},
	} {
		t.Run(name, func(t *testing.T) {
			writeScenario(t, dir, "profiles/broken.yaml", "vars: [\n")
			_, err := Load(writeScenario(t, dir, "s.yaml", tc.body))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Load: %v, want %q", err, tc.want)
			}
		})
	}
	if _, err := Load(filepath.Join(dir, "absent.yaml")); err == nil {
		t.Fatal("Load of a missing file succeeded")
	}
}

func TestLoadMergesProfile(t *testing.T) {
	dir := t.TempDir()
	writeScenario(t, dir, "profiles/p.yaml", `vars: {A: profile, B: profile}
harness: {libs: [lib.sh], exports: [X]}
templates: {t1: profile, t2: profile}
macros: {m: [{pass: profile}]}
clusters: {hub: /hub}
setup: [{name: install, do: [{pass: install}]}]
diagnostics: [{pass: profile-diag}]
teardown: [{pass: profile-down}]
`)
	sc, err := Load(writeScenario(t, dir, "s.yaml", header+`profile: p
vars: {B: scenario, C: scenario}
harness: {libs: [lib.sh, own.sh], exports: [X, Y]}
templates: {t2: scenario}
setup: [{name: own, do: [{pass: own}]}]
steps: [{name: a, do: [{pass: x}]}]
diagnostics: [{pass: own-diag}]
teardown: [{pass: own-down}]
`))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(sc.Vars.Keys, ",") != "A,B,C" || sc.Vars.Values["B"] != "scenario" {
		t.Errorf("vars %v %v", sc.Vars.Keys, sc.Vars.Values)
	}
	if strings.Join(sc.Harness.Libs, ",") != "lib.sh,own.sh" || strings.Join(sc.Harness.Exports, ",") != "X,Y" {
		t.Errorf("harness %+v", sc.Harness)
	}
	if sc.Templates["t1"] != "profile" || sc.Templates["t2"] != "scenario" || sc.Clusters["hub"] != "/hub" || len(sc.Macros["m"]) != 1 {
		t.Errorf("templates %v clusters %v", sc.Templates, sc.Clusters)
	}
	if sc.Setup[0].Name != "install" || sc.Setup[1].Name != "own" {
		t.Errorf("setup order %+v", sc.Setup)
	}
	if sc.Diagnostics[0].Pass != "own-diag" || sc.Teardown[1].Pass != "profile-down" {
		t.Errorf("diagnostics %+v teardown %+v", sc.Diagnostics, sc.Teardown)
	}
}

func TestValidate(t *testing.T) {
	dir := t.TempDir()
	for name, tc := range map[string]struct{ body, want string }{
		"no budget":       {"name: t\nsteps: [{name: a, do: [{pass: x}]}]\n", "budget is required"},
		"no steps":        {header, "steps is empty"},
		"step name":       {header + "steps: [{name: '', do: [{pass: x}]}]\n", "a step needs a name"},
		"dup step":        {header + "steps: [{name: a, do: [{pass: x}]}, {name: a, do: [{pass: x}]}]\n", "two steps of steps are named a"},
		"empty do":        {header + "steps: [{name: a, do: []}]\n", "do is empty"},
		"two kinds":       {header + "steps: [{name: a, do: [{pass: x, run: [true]}]}]\n", "exactly one kind, this one has 2"},
		"no kind":         {header + "steps: [{name: a, do: [{because: x}]}]\n", "has 0"},
		"apply both":      {header + "templates: {t: x}\nsteps: [{name: a, do: [{apply: {manifest: x, template: t}}]}]\n", "apply takes a manifest or a template"},
		"apply template":  {header + "steps: [{name: a, do: [{apply: {template: missing}}]}]\n", "no template missing"},
		"write":           {header + "steps: [{name: a, do: [{write: {path: p}}]}]\n", "write takes a path"},
		"macro":           {header + "steps: [{name: a, do: [{use: missing}]}]\n", "no macro missing"},
		"macro body":      {header + "macros: {m: [{}]}\nsteps: [{name: a, do: [{use: m}]}]\n", "macro m action 0"},
		"wait":            {header + "steps: [{name: a, do: [{wait: {check: {file: x}}}]}]\n", "wait needs a timeout or a budget"},
		"always":          {header + "steps: [{name: a, do: [{always: {check: {file: x}}}]}]\n", "always needs for"},
		"check sources":   {header + "steps: [{name: a, do: [{check: {file: x, tags: y}}]}]\n", "exactly one source, this one has 2"},
		"nested check":    {header + "steps: [{name: a, do: [{check: {all: [{}]}}]}]\n", "has 0"},
		"not check":       {header + "steps: [{name: a, do: [{check: {not: {}}}]}]\n", "has 0"},
		"check identity":  {header + "steps: [{name: a, do: [{check: {file: x, as: root}}]}]\n", `as "root"`},
		"identity":        {header + "steps: [{name: a, do: [{run: [true], as: person:}]}]\n", `as "person:"`},
		"cluster":         {header + "steps: [{name: a, do: [{run: [true], cluster: member}]}]\n", "no cluster member"},
		"exit":            {header + "steps: [{name: a, do: [{run: [true], expect: {exit: maybe}}]}]\n", `exit "maybe"`},
		"matches":         {header + "steps: [{name: a, do: [{run: [true], expect: {matches: ['(']}}]}]\n", "missing closing )"},
		"json path":       {header + "steps: [{name: a, do: [{run: [true], expect: {json: [{path: '{.a'}]}}]}]\n", "json path"},
		"save regex":      {header + "steps: [{name: a, do: [{run: [true], save: {var: v, regex: '['}}]}]\n", "missing closing ]"},
		"undefined":       {header + "steps: [{name: a, do: [{pass: '${NOPE} ${OTHER}'}]}]\n", "undefined variables (no var, export, parameter or save names them): NOPE, OTHER"},
		"diagnostics":     {header + "steps: [{name: a, do: [{pass: x}]}]\ndiagnostics: [{}]\n", "diagnostics action 0"},
		"bare undefined":  {header + "steps: [{name: a, do: [{run: [jq, --arg, a, x, 'select(.n == $a)']}]}]\n", "names them): a"},
		"teardown":        {header + "steps: [{name: a, do: [{pass: x}]}]\nteardown: [{}]\n", "teardown action 0"},
		"cleanup":         {header + "steps: [{name: a, do: [{pass: x}]}]\ncleanup: [{name: c, do: []}]\n", "cleanup[0] c: do is empty"},
		"setup":           {header + "steps: [{name: a, do: [{pass: x}]}]\nsetup: [{name: s, do: [{}]}]\n", "setup[0] s action 0"},
		"always nested":   {header + "steps: [{name: a, do: [{always: {for: 1s, check: {}}}]}]\n", "exactly one source"},
		"wait budget ok?": {header + "steps: [{name: a, do: [{wait: {budget: {offering: q, environment: hub}, check: {file: '['}}}, {pass: x, run: [y]}]}]\n", "has 2"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Load(writeScenario(t, dir, "s.yaml", tc.body))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Load: %v, want %q", err, tc.want)
			}
		})
	}
}

func TestValidateAccepts(t *testing.T) {
	dir := t.TempDir()
	body := header + `vars: {A: a}
harness: {exports: [EXP]}
clusters: {member: /m}
templates: {t: x}
macros:
  m:
    - pass: ${p} ${A} ${EXP} ${C_x_1} ${SAVED} ${WORK} ${SCENARIO} ${rc} ${D:-default} ${ref:queue} $${LITERAL}
steps:
  - name: a_b
    do:
      - use: m
        with: {p: v}
      - run: [true]
        save: {var: "C_${A}_${A}"}
      - run: [true]
        save: SAVED
        as: person:carol:team-a
        cluster: member
      - apply: {template: t}
        as: break-glass
      - write: {path: p, content: c}
      - wait: {budget: {offering: q, environment: hub}, check: {not: {file: x}, as: hand}}
      - always: {for: 1s, check: {any: [{file: x}, {tags: r}]}}
`
	if _, err := Load(writeScenario(t, dir, "s.yaml", body)); err != nil {
		t.Fatal(err)
	}
}

func TestActionKind(t *testing.T) {
	if k := (Action{}).kind(); k != "invalid" {
		t.Errorf("kind of an empty action %q", k)
	}
	if k := (Action{Pass: "x"}).kind(); k != "pass" {
		t.Errorf("kind %q", k)
	}
}

func TestCheckRefsParameterSaveNames(t *testing.T) {
	dir := t.TempDir()
	macros := `macros:
  publish:
    - run: [true]
      save: ${var}
    - use: tag
      with: {svc: "${svc}", out: "${var}"}
  tag:
    - run: [true]
      save: {var: "C_${svc}_${out}"}
    - use: tag
      with: {svc: "${svc}", out: "${out}"}
`
	uses := `      - use: publish
        with: {var: G, svc: shop}
      - use: publish
        with: {var: "${H_NAME}", svc: "${RUNTIME}"}
`
	vars := "vars: {H_NAME: H, RUNTIME: x}\n"
	if _, err := Load(writeScenario(t, dir, "ok.yaml", header+vars+macros+steps(uses + "      - pass: ${G} ${C_shop_G} ${C_any_G}\n")[len(header):])); err != nil {
		t.Fatal(err)
	}
	for name, ref := range map[string]string{
		// save: ${var} is G or what a var gives: neither defines NOPE.
		"all parameter": "NOPE",
		// C_${svc}_${out} is C_shop_G, C_<anything>_G or C_<anything>_<anything>
		// from the runtime value: the literal C_ prefix is required.
		"pattern prefix": "D_shop_G",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Load(writeScenario(t, dir, "s.yaml", header+vars+macros+steps(uses + "      - pass: ${G} ${" + ref + "}\n")[len(header):]))
			if err == nil || !strings.HasSuffix(err.Error(), "save names them): "+ref) {
				t.Fatalf("Load: %v, want %s undefined", err, ref)
			}
		})
	}
}

func TestSavedNamesBounded(t *testing.T) {
	w := &refWalker{defined: map[string]bool{}, with: map[string][]string{}, memo: map[string][]string{}, seen: map[string]bool{}}
	for i := 0; i < 100; i++ {
		w.with["a"] = append(w.with["a"], fmt.Sprint(i))
	}
	w.savedNames("X${a}_${a}")
	// 10000 names: the first 4095 are defined, the rest define nothing.
	if !w.known("X0_0") || w.known("X99_99") || len(w.defined) != maxNames-1 || len(w.patterns) != 0 {
		t.Errorf("defined %d, patterns %d", len(w.defined), len(w.patterns))
	}
}
