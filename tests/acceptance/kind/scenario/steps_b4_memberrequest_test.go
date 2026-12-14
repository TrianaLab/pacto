package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const memberVars = "vars: {JOINSIGN: /bin/joinsign, REG: zot:5000, CLUSTER: hub, PUSH_CFG: /push, PACTO_CHART: /chart, NS: ns}\nclusters: {member: /kc-member}\n"

func memberRequestRunner(t *testing.T, actions string, f *fake, roots ...string) *testRunner {
	t.Helper()
	tr := newRawRunner(t, strings.Replace(steps(actions), "steps:", memberVars+"steps:", 1), f, nil)
	for _, r := range roots {
		if err := os.WriteFile(filepath.Join(tr.vars.saved["WORK"], "root-"+r+".json"), []byte(`{"root":"`+r+`"}`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return tr
}

// upgrades are the helm upgrades a run made, with the kubeconfig each read.
func upgrades(f *fake) (out []string) {
	for _, c := range f.calls {
		if c.Argv[0] != "helm" {
			continue
		}
		kc := ""
		for _, e := range c.Env {
			if v, ok := strings.CutPrefix(e, "KUBECONFIG="); ok {
				kc = v
			}
		}
		out = append(out, kc+" "+c.Argv[len(c.Argv)-1]+" "+strings.TrimPrefix(c.Argv[8], "delivery.identities.signers="))
	}
	return out
}

func TestMemberRequest(t *testing.T) {
	f := &fake{}
	tr := memberRequestRunner(t, `      - memberRequest: {person: req, command: request, trust: both, args: [-digest, "sha256:${CLUSTER}"]}
      - memberRequest: {person: ok, command: approve-intent, trust: member}
      - memberRequest: {person: none, command: request, trust: none}
`, f, "req", "ok", "none")
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	work := tr.vars.saved["WORK"]
	c := f.call(t, "/bin/joinsign request -registry zot:5000/acme -context kind-hub -root "+work+"/root-req.json -ready "+work+"/ready-req -issuer https://idp-req.acme.test -digest sha256:hub")
	if !contains(c.Env, "DOCKER_CONFIG=/push") {
		t.Errorf("env %v", c.Env)
	}
	got := upgrades(f)
	if len(got) != 3 || !strings.HasPrefix(got[0], "/kc-member 300s ") || !strings.Contains(got[1], " 240s ") || !strings.HasPrefix(got[2], "/kc-member 300s ") {
		t.Fatalf("upgrades %q", got)
	}
	var member []map[string]string
	if err := json.Unmarshal([]byte(strings.SplitN(got[2], " ", 3)[2]), &member); err != nil || len(member) != 2 || member[1]["issuer"] != "https://idp-ok.acme.test" {
		t.Fatalf("member signers %v %v", member, err)
	}
	for _, r := range []string{"req", "ok", "none"} {
		if _, err := os.Stat(filepath.Join(work, "ready-"+r)); err != nil {
			t.Error(err)
		}
	}
}

func TestMemberRequestFailures(t *testing.T) {
	for name, tc := range map[string]struct {
		f       *fake
		actions string
		roots   []string
		want    string
	}{
		"no root":      {&fake{}, "      - memberRequest: {person: a, command: request, trust: none}\n", nil, "joinsign request (a) writes its trusted root"},
		"signs":        {(&fake{}).on("/bin/joinsign", bad("refused")), "      - memberRequest: {person: a, command: request, trust: none}\n", []string{"a"}, "joinsign request (a) signs"},
		"signer":       {(&fake{}).on("helm upgrade", bad("timed out")), "      - memberRequest: {person: a, command: request, trust: member}\n", []string{"a"}, "the member takes the signer of https://idp-a.acme.test"},
		"ready":        {&fake{}, "      - memberRequest: {person: a, command: request, trust: none}\n", []string{"a"}, "is a directory"},
		"field expand": {&fake{}, "      - memberRequest: {person: a, command: request, trust: none, bin: '${NOPE}'}\n", nil, "undefined variable NOPE"},
		"args expand":  {&fake{}, "      - memberRequest: {person: a, command: request, trust: none, args: ['${NOPE}']}\n", nil, "undefined variable NOPE"},
	} {
		t.Run(name, func(t *testing.T) {
			tr := memberRequestRunner(t, tc.actions, tc.f, tc.roots...)
			if name == "ready" {
				_ = os.Mkdir(filepath.Join(tr.vars.saved["WORK"], "ready-a"), 0o755)
			}
			if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("%v, want %q", fl, tc.want)
			}
		})
	}
}

func TestMemberRequestValidate(t *testing.T) {
	root := harnessFixture(t)
	p := writeScenario(t, root, "tests/acceptance/kind/scenarios/s.yaml", steps("      - memberRequest: {person: a, trust: all}\n"))
	_, err := Load(p)
	if err == nil || !strings.Contains(err.Error(), "needs person and command") || !strings.Contains(err.Error(), "trust is member, both or none") {
		t.Fatal(err)
	}
}

func TestJoinSignMember(t *testing.T) {
	f := &fake{}
	tr := memberRequestRunner(t, "      - joinSign: {person: join, member: true, hub: h, cluster: m}\n", f, "join")
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	if got := upgrades(f); len(got) != 2 || !strings.HasPrefix(got[1], "/kc-member 300s ") {
		t.Fatalf("upgrades %q", got)
	}
	f = (&fake{}).on("--timeout 300s", bad("timed out"))
	tr = memberRequestRunner(t, "      - joinSign: {person: join, member: true, hub: h, cluster: m}\n", f, "join")
	if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), "the member takes the signer") {
		t.Fatal(fl)
	}
}
