package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// registry serves tags and manifests: repo "acme/shop" has tags 0.2.0 and
// 0.1.0 and manifest 0.1.0 with a digest; everything else is 404.
func registry() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/v2/acme/shop/tags/list", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"tags":["0.2.0","0.1.0"]}`))
	})
	mux.HandleFunc("/v2/acme/shop/manifests/0.1.0", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") != "application/vnd.oci.image.manifest.v1+json" {
			w.WriteHeader(http.StatusNotAcceptable)
			return
		}
		w.Header().Set("Docker-Content-Digest", "sha256:abc")
	})
	mux.HandleFunc("/api/ping", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("X-Token") != "t" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"pong":true}`))
	})
	return mux
}

func TestCheckSources(t *testing.T) {
	f := (&fake{}).on("get operations -n team-a", ok(`{"items":[
		{"metadata":{"name":"p1"},"spec":{"stage":"shop-staging","type":"delivery.pacto.trianalab.io/provision","params":{"to":"oci://r/acme/shop@sha256:c1"}}},
		{"metadata":{"name":"p2"},"spec":{"stage":"shop-staging","type":"delivery.pacto.trianalab.io/promote","params":{"to":"sha256:c1"}}},
		{"metadata":{"name":"p3"},"spec":{"stage":"other","type":"delivery.pacto.trianalab.io/provision","params":{"to":"sha256:c1"}}}]}`))
	tr := newRawRunner(t, steps(`      - write: {path: "${WORK}/here", content: x}
      - check: {file: "${WORK}/here"}
      - check: {not: {file: "${WORK}/absent"}, because: nothing was written}
      - check: {tags: acme/shop, expect: {equals: '["0.1.0","0.2.0"]'}}
      - check: {tags: acme/none, expect: {equals: "[]"}}
      - check: {digest: "acme/shop:0.1.0", expect: {equals: "sha256:abc"}}
      - check: {digest: "acme/shop:9.9.9", expect: {equals: ""}}
      - check: {operations: {namespace: team-a, stage: shop-staging, type: provision, to: "oci://r/acme/shop@sha256:c1"}, expect: {equals: p1}}
      - check: {operations: {namespace: team-a, stage: shop-staging, type: delivery.pacto.trianalab.io/promote, to: "sha256:c1"}, expect: {lines: 1}}
      - check: {http: {method: POST, url: "http://${LREG}/api/ping", headers: {X-Token: t}}, expect: {json: [{path: "{.pong}", equals: "true"}]}}
      - check: {http: {url: "http://${LREG}/api/ping", status: 401}}
      - check: {http: {url: "http://${LREG}/api/ping"}, expect: {exit: failure, contains: ["HTTP 401, want 200"]}}
      - check: {http: {url: "http://127.0.0.1:1/x"}, expect: {exit: failure}}
      - check:
          any:
            - {file: /absent}
            - {tags: acme/shop}
      - check:
          all:
            - {tags: acme/shop}
            - {not: {tags: acme/shop, expect: {equals: "[]"}}}
`), f, registry())
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}

	for name, tc := range map[string]struct{ actions, want string }{
		"any":          {"      - check: {any: [{file: /a}, {file: /b}]}\n", "any of 2 checks holds: got exit 0: got exit 1: stat /a"},
		"all":          {"      - check: {all: [{file: /}, {file: /b}]}\n", "exit 0: got exit 1"},
		"not":          {"      - check: {not: {file: /}, because: root is absent}\n", "not: root is absent: got it held"},
		"not anon":     {"      - check: {not: {file: /}}\n", `not: {"Run":null`},
		"because":      {"      - check: {file: /absent, because: the file is there}\n", "the file is there (exit 0)"},
		"digest notag": {"      - check: {digest: acme/shop}\n", "acme/shop names no tag"},
		"tags var":     {"      - check: {tags: '${NOPE}'}\n", "undefined variable"},
		"digest var":   {"      - check: {digest: '${NOPE}'}\n", "undefined variable"},
		"file var":     {"      - check: {file: '${NOPE}'}\n", "undefined variable"},
		"ops var":      {"      - check: {operations: {namespace: '${NOPE}', stage: s, type: t, to: x}}\n", "undefined variable"},
		"ops kubectl":  {"      - check: {operations: {namespace: down, stage: s, type: t, to: x}}\n", "kubectl is gone"},
		"http var":     {"      - check: {http: {url: '${NOPE}'}}\n", "undefined variable"},
		"http header":  {"      - check: {http: {url: x, headers: {a: '${NOPE}'}}}\n", "undefined variable"},
		"http url":     {"      - check: {http: {url: ':bad'}}\n", "missing protocol scheme"},
		"any error":    {"      - check: {any: [{file: '${NOPE}'}]}\n", "undefined variable"},
		"not error":    {"      - check: {not: {file: '${NOPE}'}}\n", "undefined variable"},
		"lreg":         {"      - check: {tags: acme/shop}\n", "undefined variable LREG"},
	} {
		t.Run(name, func(t *testing.T) {
			f := (&fake{}).on("get operations -n down", Result{Exit: -1, Err: errors.New("kubectl is gone")})
			var tr *testRunner
			if name == "lreg" {
				tr = newRawRunner(t, steps(tc.actions), f, nil)
			} else {
				tr = newRawRunner(t, steps(tc.actions), f, registry())
			}
			fl := tr.failure(t)
			if fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("%v, want %q", fl, tc.want)
			}
		})
	}
	tr = newRawRunner(t, steps("      - check: {tags: acme/shop}\n"), &fake{}, nil)
	tr.vars.saved["LREG"] = "127.0.0.1:1"
	if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), "connection refused") {
		t.Fatalf("registry down: %v", fl)
	}
	tr = newRawRunner(t, steps("      - check: {digest: acme/shop:1}\n"), &fake{}, nil)
	tr.vars.saved["LREG"] = "127.0.0.1:1"
	if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), "connection refused") {
		t.Fatalf("registry down: %v", fl)
	}
}

func TestWaitAndAlways(t *testing.T) {
	timings := filepath.Join(t.TempDir(), "timings.tsv")
	f := (&fake{}).on("ready", bad("no"), bad("no"), ok("yes")).on("stays", ok("1"))
	tr := newTestRunner(t, header+`vars: {BUDGETS: budgets.tsv, SC_TIMINGS: "`+timings+`"}
steps:
  - name: a
    do:
      - wait: {budget: {offering: queue, environment: hub}, interval: 10s, check: {run: [ready]}}
      - always: {for: 9s, check: {run: [stays]}}
`, f, nil)
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	if len(tr.report.Timings) != 1 || tr.report.Timings[0].Seconds != 20 || tr.report.Timings[0].Budget != 60 {
		t.Errorf("timings %+v", tr.report.Timings)
	}
	if b, _ := os.ReadFile(timings); string(b) != "queue\thub\t20\t60\n" {
		t.Errorf("timings file %q", b)
	}
	if !strings.Contains(tr.out.String(), "time-to-Ready queue in hub: 20s (budget 60s)") || len(f.calls) != 3+3 {
		t.Errorf("out %s calls %d", tr.out.String(), len(f.calls))
	}

}

func TestWaitAndAlwaysFailures(t *testing.T) {
	for name, tc := range map[string]struct{ actions, want string }{
		"timeout":      {"      - wait: {timeout: 9s, check: {run: [never]}}\n", "within 9s, exit 0: got exit 1: no"},
		"over budget":  {"      - wait: {budget: {offering: queue, environment: hub}, check: {run: [never], because: q is Ready}}\n", "queue reads Ready in hub within its 60s budget (q is Ready (exit 0))"},
		"no budget":    {"      - wait: {budget: {offering: nope, environment: hub}, check: {run: [never]}}\n", "no time-to-Ready budget for nope in hub"},
		"bad budget":   {"      - wait: {budget: {offering: broken, environment: hub}, check: {run: [never]}}\n", "budget of broken in hub"},
		"budget var":   {"      - wait: {budget: {offering: '${NOPE}', environment: hub}, check: {run: [never]}}\n", "undefined variable"},
		"wait error":   {"      - wait: {timeout: 9s, check: {run: ['${NOPE}']}}\n", "undefined variable"},
		"always":       {"      - always: {for: 1m, check: {run: [flaky]}}\n", "for 1m0s, exit 0: got broke after 9s: exit 1: gone"},
		"always error": {"      - always: {for: 1m, check: {run: ['${NOPE}']}}\n", "undefined variable"},
	} {
		t.Run(name, func(t *testing.T) {
			f := (&fake{}).on("never", bad("no")).on("flaky", ok(""), ok(""), ok(""), bad("gone"))
			tr := newRawRunner(t, strings.Replace(steps(tc.actions), "steps:", "vars: {BUDGETS: budgets.tsv}\nsteps:", 1), f, nil)
			fl := tr.failure(t)
			if fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("%v, want %q", fl, tc.want)
			}
		})
	}
	tr := newRawRunner(t, steps("      - wait: {budget: {offering: queue, environment: hub}, check: {run: [x]}}\n"), &fake{}, nil)
	tr.vars.saved["BUDGETS"] = "/absent/budgets.tsv"
	if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), "no such file") {
		t.Fatalf("missing budgets: %v", fl)
	}
	for _, actions := range []string{"      - wait: {timeout: 1m, check: {run: [never]}}\n", "      - always: {for: 1m, check: {run: [x]}}\n"} {
		tr = newTestRunner(t, steps(actions), (&fake{}).on("never", bad("no")), nil)
		tr.sleep = func(context.Context, time.Duration) error { return context.Canceled }
		if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), "context canceled") {
			t.Fatalf("canceled sleep: %v", fl)
		}
	}
	// A timings file that cannot be written does not fail the wait.
	tr = newTestRunner(t, header+"vars: {BUDGETS: budgets.tsv, SC_TIMINGS: /absent/dir/t.tsv}\nsteps: [{name: a, do: [{wait: {budget: {offering: queue, environment: hub}, check: {run: [x]}}}]}]\n", &fake{}, nil)
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
}

func TestExpect(t *testing.T) {
	jsonOut := "log line\n{\"items\":[{\"n\":\"a\",\"l\":\"x y\"},{\"n\":\"b\",\"l\":\"z\"},{\"n\":\"a\",\"l\":\"w\"}]}\n"
	five := 5
	two := 2
	for name, tc := range []struct {
		e    *Expect
		res  Result
		want string
	}{
		{nil, ok(""), ""},
		{nil, bad("x"), "exit 0: got exit 1: x"},
		{&Expect{Exit: "failure"}, ok("y"), "a non-zero exit: got exit 0: y"},
		{&Expect{Exit: "failure"}, bad(""), ""},
		{&Expect{Exit: "any"}, bad(""), ""},
		{nil, Result{Exit: -1, Err: errors.New("killed")}, "killed"},
		{&Expect{Contains: []string{"miss"}}, ok("hit"), `the output contains "miss"`},
		{&Expect{NotContains: []string{"hit"}}, ok("hit"), `does not contain "hit"`},
		{&Expect{Matches: []string{"^z"}}, ok("hit"), "the output matches ^z"},
		{&Expect{Equals: ptr("x")}, ok(" y "), `the output is "x": got y`},
		{&Expect{Lines: &five}, ok("a\n\nb\n"), "the output has 5 lines"},
		{&Expect{Lines: &two}, ok("a\n\nb\n"), ""},
		{&Expect{JSON: []JSONExpect{{Path: "{.items[*].n}", Equals: ptr("a b a")}}}, ok(jsonOut), ""},
		{&Expect{JSON: []JSONExpect{{Path: "{.items[*].n}", Equals: ptr("a")}}}, ok(jsonOut), `{.items[*].n} is "a": got a b a`},
		{&Expect{JSON: []JSONExpect{{Path: "{.items[*].n}", Matches: "^b"}}}, ok(jsonOut), "matches ^b"},
		{&Expect{JSON: []JSONExpect{{Path: "{.missing}", Empty: ptr(true)}}}, ok(jsonOut), ""},
		{&Expect{JSON: []JSONExpect{{Path: "{.items}", Empty: ptr(true)}}}, ok(jsonOut), "is empty: true"},
		{&Expect{JSON: []JSONExpect{{Path: "{.items[*].n}", Count: &five}}}, ok(jsonOut), "holds 5 items"},
		{&Expect{JSON: []JSONExpect{{Path: "{.items[*].n}", Contains: []string{"c"}}}}, ok(jsonOut), `holds "c"`},
		{&Expect{JSON: []JSONExpect{{Path: "{.items[*].n}", NotContains: []string{"b"}}}}, ok(jsonOut), `does not hold "b"`},
		{&Expect{JSON: []JSONExpect{{Path: "{.items[*].n}", Distinct: true}}}, ok(jsonOut), `holds "a" once`},
		{&Expect{JSON: []JSONExpect{{Path: `{range .items[*]}{.l}{"\n"}{end}`, Lines: true, Contains: []string{"x y"}, Distinct: true}}}, ok(jsonOut), ""},
		{&Expect{JSON: []JSONExpect{{Path: "{.a}"}}}, ok("no json here"), "the output is JSON to read {.a} from"},
		{&Expect{JSON: []JSONExpect{{Path: "{.a}"}}}, ok("{broken"), "the output is JSON to read"},
		{&Expect{JSON: []JSONExpect{{Path: "{.a"}}}, ok("{}"), "unclosed action"},
		{&Expect{JSON: []JSONExpect{{Path: "{.a[?(@.x>'a')]}"}}}, ok(`{"a":[{"x":1}]}`), "the JSONPath {.a[?(@.x>'a')]} evaluates"},
	} {
		err := expect(tc.e, tc.res)
		switch {
		case tc.want == "" && err != nil:
			t.Errorf("%d: %v", name, err)
		case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
			t.Errorf("%d: %v, want %q", name, err, tc.want)
		}
	}
}

// TestExpectExpandsVars: an expectation and its because name vars, saved
// values and macro parameters (run 49149004774 compared against a literal
// ${OWN}).
func TestExpectExpandsVars(t *testing.T) {
	f := (&fake{}).on("digest-of", ok("sha256:own")).on("pub", ok("Published order-1\n{\"n\":\"order-1\",\"l\":[\"a b\"]}"))
	tr := newTestRunner(t, header+`vars: {WANT: order-1}
macros:
  probe:
    - run: [pub]
      expect:
        contains: ["${payload}"]
        notContains: ["${other}"]
        matches: ["${pattern}"]
        json: [{path: "{.n}", equals: "${payload}", matches: "^${payload}$", contains: ["${payload}"], notContains: ["${other}"]}]
      because: the message ${payload} is read back
steps:
  - name: a
    do:
      - run: [digest-of]
        save: OWN
      - check: {run: [digest-of], expect: {equals: "${OWN}"}, because: "${OWN} is kept"}
      - run: [digest-of]
        expect: {equals: "${OWN}"}
      - use: probe
        with: {payload: "${WANT}", other: order-2, pattern: "order-1|b3JkZXItMQ"}
`, f, nil)
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	tr = newTestRunner(t, steps("      - run: [digest-of]\n        expect: {equals: \"x${WORK}\"}\n        because: \"the digest is ${SCENARIO}'s\"\n"), f, nil)
	fl := tr.failure(t)
	if fl == nil || !strings.Contains(fl.Expectation, "the digest is t's (the output is \"x"+tr.vars.saved["WORK"]) {
		t.Fatalf("because and expectation not expanded: %v", fl)
	}
}

func TestExpectExpansionErrors(t *testing.T) {
	f := (&fake{}).on("x", ok("out")).on("gone", Result{Exit: -1, Err: errors.New("no kubectl")})
	for name, tc := range map[string]struct{ actions, want string }{
		"equals":      {"      - run: [x]\n        expect: {equals: '${NOPE}'}\n", "undefined variable NOPE"},
		"json":        {"      - run: [x]\n        expect: {json: [{path: '{.a}', notContains: ['${NOPE}']}]}\n", "undefined variable NOPE"},
		"regex":       {"      - run: [x]\n        expect: {matches: ['${P}']}\n", `the expanded regex "("`},
		"json regex":  {"      - run: [x]\n        expect: {json: [{path: '{.a}', matches: '${P}'}]}\n", `the expanded regex "("`},
		"because raw": {"      - run: [x]\n        expect: {equals: y}\n        because: the ${NOPE} claim\n", "the ${NOPE} claim (the output is"},
		"because err": {"      - check: {run: [gone], because: it answers}\n", "no kubectl"},
	} {
		t.Run(name, func(t *testing.T) {
			fl := newRawRunner(t, strings.Replace(steps(tc.actions), "steps:", "vars: {P: '('}\nsteps:", 1), f, nil).failure(t)
			if fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("%v, want %q", fl, tc.want)
			}
		})
	}
}

func TestParameterizedNumbers(t *testing.T) {
	macros := `macros:
  ping:
    - check: {http: {url: "http://${LREG}/api/ping", status: "${code}"}}
  settle:
    - wait: {timeout: "${t}", interval: "${i}", check: {run: [settled]}}
    - always: {for: "${f}", interval: "${i}", check: {run: [steady]}}
`
	f := (&fake{}).on("settled", bad("no"), bad("no"), ok(""))
	tr := runnerFor(t, harnessFixture(t), mustLoad(t, steps(`      - use: ping
        with: {code: "401"}
      - use: settle
        with: {t: 1m, i: 5s, f: 20s}
`)+macros+"vars: {LREG: set-by-the-runner}\n"), f, registry())
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	// Two failed polls 5s apart, then 20s of steady checks 5s apart.
	if d := tr.clock.t.Sub(time.Unix(1_000_000, 0)); d != 30*time.Second {
		t.Errorf("waited %s", d)
	}
	for name, tc := range map[string]struct{ with, want string }{
		"status":   {"ping\n        with: {code: teapot}", `status "teapot" is not an HTTP status code`},
		"timeout":  {"settle\n        with: {t: soon, i: 5s, f: 1s}", `timeout "soon" is not a positive duration`},
		"interval": {"settle\n        with: {t: 1m, i: -1s, f: 1s}", `interval "-1s" is not a positive duration`},
		"for":      {"settle\n        with: {t: 1m, i: 1s, f: 0s}", `for "0s" is not a positive duration`},
		"expand":   {"settle\n        with: {t: '${NOPE}', i: 1s, f: 1s}", "undefined variable NOPE"},
	} {
		t.Run(name, func(t *testing.T) {
			f := (&fake{}).on("settled", ok(""))
			fl := runnerFor(t, harnessFixture(t), mustDecode(t, steps("      - use: "+tc.with+"\n")+macros), f, registry()).failure(t)
			if fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("failure %v, want %q", fl, tc.want)
			}
		})
	}
}

func TestValidateLiteralNumbers(t *testing.T) {
	dir := t.TempDir()
	for name, tc := range map[string]struct{ action, want string }{
		"status":   {"check: {http: {url: u, status: 99}}", `status "99" is not an HTTP status code`},
		"timeout":  {"wait: {timeout: soon, check: {file: x}}", `timeout "soon" is not a positive duration`},
		"interval": {"wait: {timeout: 1m, interval: 0s, check: {file: x}}", `interval "0s" is not a positive duration`},
		"for":      {"always: {for: forever, check: {file: x}}", `for "forever" is not a positive duration`},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Load(writeScenario(t, dir, "s.yaml", steps("      - "+tc.action+"\n")))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Load: %v, want %q", err, tc.want)
			}
		})
	}
}

func mustLoad(t *testing.T, body string) *Scenario {
	t.Helper()
	sc, err := Load(writeScenario(t, t.TempDir(), "s.yaml", body))
	if err != nil {
		t.Fatal(err)
	}
	return sc
}

func mustDecode(t *testing.T, body string) *Scenario {
	t.Helper()
	sc, err := decode(writeScenario(t, t.TempDir(), "s.yaml", body))
	if err != nil {
		t.Fatal(err)
	}
	return sc
}

// A JSONPath that reads empty fails with the whole output, which says why
// (a refusal in place of the plan); a value that reads fails with the value.
func TestExpectJSONEmptyShowsTheOutput(t *testing.T) {
	want := "op-1"
	out := `{"refusal":{"code":"NothingToChange"}}`
	err := expectJSON(JSONExpect{Path: "{.detail.operation}", Equals: &want}, out)
	if err == nil || !strings.Contains(err.Error(), "NothingToChange") {
		t.Fatalf("an empty value hid the output: %v", err)
	}
	err = expectJSON(JSONExpect{Path: "{.detail.operation}", Equals: &want}, `{"detail":{"operation":"op-2"},"noise":"x"}`)
	if err == nil || !strings.HasSuffix(err.Error(), ": got op-2") {
		t.Fatalf("a value that reads: %v", err)
	}
}
