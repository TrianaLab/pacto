package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestMember(t *testing.T) {
	f := (&fake{}).on("kind get kubeconfig", ok("member kubeconfig"))
	tr, msg := outcome(t, "      - member: {name: m, config: /kind.yaml}\n        save: KC\n      - pass: ${KC}\n", f)
	want := filepath.Join(tr.vars.saved["WORK"], "kubeconfig-m")
	if msg != "" || tr.vars.saved["KC"] != want || readOr(t, want) != "member kubeconfig" {
		t.Fatalf("%s %v", msg, tr.vars.saved)
	}
	if !f.ran("kind create cluster --name m --wait 90s --config /kind.yaml") || f.ran("kindCluster") {
		t.Errorf("calls %v", f.calls)
	}
}

func TestMemberExists(t *testing.T) {
	f := (&fake{}).on("kind get clusters", ok("other\nm\n"))
	if _, msg := outcome(t, "      - member: {name: m}\n", f); msg != "" || f.ran("kind create") {
		t.Fatalf("%s %v", msg, f.calls)
	}
}

func TestMemberFailures(t *testing.T) {
	for name, tc := range map[string]struct {
		f       *fake
		actions string
		want    string
	}{
		"create":     {(&fake{}).on("kind create", bad("no docker")), "      - member: {name: m}\n", "create kind cluster m works within 3 attempts"},
		"kubeconfig": {(&fake{}).on("kind get kubeconfig", bad("gone")), "      - member: {name: m}\n", "kind writes the kubeconfig of m"},
		"write":      {&fake{}, "      - member: {name: m}\n", "no such file"},
		"expand":     {&fake{}, "      - member: {name: '${NOPE}'}\n", "undefined variable NOPE"},
		"teardown":   {&fake{}, "      - member: {name: m, teardown: true, containers: ['${NOPE}']}\n", "undefined variable NOPE"},
	} {
		t.Run(name, func(t *testing.T) {
			tr := newRawRunner(t, steps(tc.actions), tc.f, nil)
			if name == "write" {
				tr.vars.saved["WORK"] = filepath.Join(tr.vars.saved["WORK"], "absent")
			}
			if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("%v, want %q", fl, tc.want)
			}
		})
	}
}

func TestMemberValidate(t *testing.T) {
	root := harnessFixture(t)
	p := writeScenario(t, root, "tests/acceptance/kind/scenarios/s.yaml", steps("      - member: {teardown: true}\n"))
	if _, err := Load(p); err == nil || !strings.Contains(err.Error(), "member needs the cluster's name") {
		t.Fatal(err)
	}
}

func TestMemberTeardown(t *testing.T) {
	const teardown = "  - member: {name: m, teardown: true, containers: [zot, dex]}\n"
	for name, tc := range map[string]struct {
		vars    map[string]string
		failing bool
		deleted bool
		say     string
	}{
		"deleted":          {nil, false, true, ""},
		"passed in CI":     {map[string]string{"CI": "true"}, false, true, ""},
		"failed in CI":     {map[string]string{"CI": "true"}, true, false, "failed in CI — leaving kind cluster 'm'"},
		"failed locally":   {nil, true, true, ""},
		"KEEP_E2E_CLUSTER": {map[string]string{"KEEP_E2E_CLUSTER": "1"}, false, false, "KEEP_E2E_CLUSTER set — leaving kind cluster 'm'"},
	} {
		t.Run(name, func(t *testing.T) {
			f := (&fake{}).on("failing", bad("no"))
			action := "      - pass: fine\n"
			if tc.failing {
				action = "      - run: [failing]\n"
			}
			tr := newTestRunner(t, withTeardown(action, teardown), f, nil)
			for k, v := range tc.vars {
				tr.vars.saved[k] = v
			}
			_ = tr.Run(t.Context())
			if f.ran("docker rm -f zot") != tc.deleted || f.ran("docker rm -f dex") != tc.deleted || f.ran("kind delete cluster --name m") != tc.deleted {
				t.Errorf("deleted %v: %v", tc.deleted, f.calls)
			}
			if tc.say != "" && !strings.Contains(tr.out.String(), tc.say) {
				t.Errorf("out %s", tr.out)
			}
		})
	}
}

const republishAction = `      - member:
          name: m
          republish:
            namespace: ns
            configmap: det
            until: {run: [probe], because: the hub reads the member}
`

func detected(at string) Result {
	return ok(`{"installation":{"lastPush":{"at":"` + at + `","ref":"zot/acme/pacto-targets:cluster-u"}}}`)
}

func TestMemberRepublish(t *testing.T) {
	// Round one's check never holds within its minute (21 reads); round two's does.
	probe := make([]Result, 21, 22)
	for i := range probe {
		probe[i] = bad("not yet")
	}
	f := (&fake{}).on("get configmap det", detected("1"), detected("1"), detected("2"), detected("2"), detected("3")).on("probe", append(probe, ok(""))...)
	tr, msg := outcome(t, republishAction, f)
	if msg != "" || !strings.Contains(tr.out.String(), "does not read the member yet (round 1)") {
		t.Fatalf("%s\n%s", msg, tr.out)
	}
	c := f.call(t, "kubectl -n ns rollout restart deploy/pacto-operator")
	if !contains(c.Env, "KUBECONFIG="+filepath.Join(tr.vars.saved["WORK"], "kubeconfig-m")) {
		t.Errorf("env %v", c.Env)
	}
}

func TestMemberRepublishFailures(t *testing.T) {
	for name, tc := range map[string]struct {
		f       *fake
		actions string
		want    string
	}{
		"rounds":  {(&fake{}).on("get configmap det", detected("1"), detected("2"), detected("2"), detected("3"), detected("3"), detected("4")).on("probe", bad("no")), republishAction, "the hub reads the member"},
		"rollout": {(&fake{}).on("rollout status", bad("timed out")), republishAction, "the member operator rolls out"},
		"pushed":  {(&fake{}).on("get configmap det", detected("1")), republishAction, "the member pushes its snapshot again"},
		"until":   {(&fake{}).on("get configmap det", detected("1"), detected("2")), strings.Replace(republishAction, "[probe]", "['${NOPE}']", 1), "undefined variable NOPE"},
		"expand":  {&fake{}, strings.Replace(republishAction, "namespace: ns", "namespace: '${NOPE}'", 1), "undefined variable NOPE"},
	} {
		t.Run(name, func(t *testing.T) {
			tr := newRawRunner(t, steps(tc.actions), tc.f, nil)
			if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("%v, want %q", fl, tc.want)
			}
		})
	}
}

func TestMemberRepublishValidate(t *testing.T) {
	root := harnessFixture(t)
	p := writeScenario(t, root, "tests/acceptance/kind/scenarios/s.yaml", steps("      - member: {name: m, republish: {namespace: ns, configmap: c, until: {}}}\n"))
	if _, err := Load(p); err == nil || !strings.Contains(err.Error(), "a check has exactly one source") {
		t.Fatal(err)
	}
}
