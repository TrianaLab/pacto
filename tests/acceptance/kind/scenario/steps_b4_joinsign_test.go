package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const joinVars = "vars: {JOINSIGN: /bin/joinsign, REG: zot:5000, H_UID: hub, M_UID: mem, PUSH_CFG: /push, PACTO_CHART: /chart, NS: ns}\n"

// joinRunner is a runner whose WORK holds the roots joinsign would write.
func joinRunner(t *testing.T, actions string, f *fake, roots ...string) *testRunner {
	t.Helper()
	tr := newRawRunner(t, strings.Replace(steps(actions), "steps:", joinVars+"steps:", 1), f, nil)
	for _, r := range roots {
		if err := os.WriteFile(filepath.Join(tr.vars.saved["WORK"], "root-"+r+".json"), []byte(`{"root":"`+r+`"}`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return tr
}

func TestJoinSign(t *testing.T) {
	f := &fake{}
	tr := joinRunner(t, `      - joinSign: {person: approve, args: [-approver, "oidc:alice@acme.test", -key, "sha256:${M_UID}"]}
      - joinSign: {person: map, args: [-map, ops-b=ops], dashboard: true, chart: /tgz}
`, f, "approve", "map")
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	work := tr.vars.saved["WORK"]
	c := f.call(t, "/bin/joinsign -root "+work+"/root-approve.json -registry zot:5000/acme -hub hub -cluster mem -issuer https://idp-approve.acme.test -approver oidc:alice@acme.test -key sha256:mem")
	if !contains(c.Env, "DOCKER_CONFIG=/push") {
		t.Errorf("env %v", c.Env)
	}
	var upgrades []Cmd
	for _, c := range f.calls {
		if c.Argv[0] == "helm" {
			upgrades = append(upgrades, c)
		}
	}
	if len(upgrades) != 2 || strings.Join(upgrades[1].Argv[:6], " ") != "helm upgrade pacto-operator /tgz -n ns" {
		t.Fatalf("upgrades %v", upgrades)
	}
	signers := strings.TrimPrefix(upgrades[1].Argv[8], "delivery.identities.signers=")
	var list []map[string]string
	if err := json.Unmarshal([]byte(signers), &list); err != nil || len(list) != 2 || list[0]["issuer"] != "https://idp-approve.acme.test" ||
		list[1]["trustedRoot"] != `{"root":"map"}` || list[1]["subjects"] != `[^@]+@acme\.test` || list[1]["usernamePrefix"] != "oidc:" {
		t.Fatalf("signers %s %v", signers, err)
	}
	if !f.ran("kubectl -n ns rollout status deployment/pacto-dashboard --timeout=150s") {
		t.Errorf("calls %v", f.calls)
	}
}

func TestJoinSignRefused(t *testing.T) {
	f := (&fake{}).on("/bin/joinsign", bad("ClusterKeyMismatch: the snapshot names sha256:other"))
	tr := joinRunner(t, "      - joinSign: {person: swap}\n        expect: {exit: failure, contains: [ClusterKeyMismatch]}\n", f)
	if fl := tr.failure(t); fl != nil || f.ran("helm") {
		t.Fatalf("%v %v", fl, f.calls)
	}
}

func TestJoinSignFailures(t *testing.T) {
	for name, tc := range map[string]struct {
		f       *fake
		actions string
		roots   []string
		want    string
	}{
		"fails":        {(&fake{}).on("/bin/joinsign", bad("no")), "      - joinSign: {person: a}\n", nil, "joinsign a signs"},
		"signed":       {&fake{}, "      - joinSign: {person: a}\n        expect: {exit: failure}\n", []string{"a"}, "a non-zero exit"},
		"no root":      {&fake{}, "      - joinSign: {person: a}\n", nil, "root-a.json: no such file"},
		"helm":         {(&fake{}).on("helm upgrade", bad("timed out")), "      - joinSign: {person: a}\n", []string{"a"}, "the hub takes the signer of https://idp-a.acme.test"},
		"dashboard":    {(&fake{}).on("rollout status", bad("timed out")), "      - joinSign: {person: a, dashboard: true}\n", []string{"a"}, "the hub dashboard is Ready"},
		"field expand": {&fake{}, "      - joinSign: {person: a, bin: '${NOPE}'}\n", nil, "undefined variable NOPE"},
		"args expand":  {&fake{}, "      - joinSign: {person: a, args: ['${NOPE}']}\n", nil, "undefined variable NOPE"},
	} {
		t.Run(name, func(t *testing.T) {
			tr := joinRunner(t, tc.actions, tc.f, tc.roots...)
			if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("%v, want %q", fl, tc.want)
			}
		})
	}
}

func TestJoinSignValidate(t *testing.T) {
	root := harnessFixture(t)
	p := writeScenario(t, root, "tests/acceptance/kind/scenarios/s.yaml", steps("      - joinSign: {args: [-x]}\n"))
	if _, err := Load(p); err == nil || !strings.Contains(err.Error(), "joinSign needs person") {
		t.Fatal(err)
	}
}
