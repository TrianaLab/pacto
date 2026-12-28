package architecture

import (
	"regexp"
	"strings"
	"testing"
)

// envtestPin is the one exact envtest Kubernetes release the operator Makefile
// names. A minor ("1.37") or a derived value makes setup-envtest list the
// release index for the newest patch on every run, and an index that answered
// 503 failed ci-perf-envtest on a tree nobody touched (Dependabot #709).
var envtestPin = regexp.MustCompile(`(?m)^ENVTEST_K8S_VERSION \?= (\d+)\.(\d+)\.(\d+)$`)

// envtestUse is a setup-envtest invocation: every one reads the pinned version.
var envtestUse = regexp.MustCompile(`\$\(ENVTEST\)"? use( -i)? (\S+)`)

// TestEnvtestVersionIsPinned: the operator Makefile names one exact envtest
// release whose minor matches k8s.io/api in its go.mod; every setup-envtest use
// reads it, and only the setup target downloads (the rest read the install,
// use -i); the CI action caches the binaries by that version.
func TestEnvtestVersionIsPinned(t *testing.T) {
	mk := readRepoFile(t, "integrations", "kubernetes", "Makefile")
	m := envtestPin.FindStringSubmatch(mk)
	if m == nil {
		t.Fatal("integrations/kubernetes/Makefile names no exact ENVTEST_K8S_VERSION (X.Y.Z); a minor or a derived value looks the newest patch up at runtime")
	}
	api := regexp.MustCompile(`(?m)^\s*k8s\.io/api v0\.(\d+)\.\d+`).FindStringSubmatch(readRepoFile(t, "integrations", "kubernetes", "go.mod"))
	if api == nil || api[1] != m[2] {
		t.Errorf("ENVTEST_K8S_VERSION %s.%s.%s is not the minor of k8s.io/api in integrations/kubernetes/go.mod (%v)", m[1], m[2], m[3], api)
	}
	downloads := 0
	for _, f := range [][]string{{"integrations", "kubernetes", "Makefile"}, {"integrations", "kubernetes", "ci.mk"}} {
		for _, u := range envtestUse.FindAllStringSubmatch(readRepoFile(t, f...), -1) {
			if u[2] != "$(ENVTEST_K8S_VERSION)" {
				t.Errorf("%s: setup-envtest use %s reads no pinned version", strings.Join(f, "/"), u[2])
			}
			if u[1] == "" {
				downloads++
			}
		}
	}
	if downloads != 1 {
		t.Errorf("%d setup-envtest uses may download; only the setup-envtest target does, the rest read its install (use -i)", downloads)
	}
	if action := readRepoFile(t, ".github", "actions", "ci", "action.yml"); !strings.Contains(action, "path: integrations/kubernetes/bin/k8s") ||
		!strings.Contains(action, "envtest-${{ steps.envtest.outputs.version }}") {
		t.Error(".github/actions/ci/action.yml caches no envtest binaries keyed by the pinned version")
	}
}

// TestEnvtestVersionIsPinnedDetects: the pattern refuses a minor and a derived
// value, and takes an exact release.
func TestEnvtestVersionIsPinnedDetects(t *testing.T) {
	for in, want := range map[string]bool{
		"ENVTEST_K8S_VERSION ?= 1.37.0\n":             true,
		"ENVTEST_K8S_VERSION ?= 1.37\n":               false,
		"ENVTEST_K8S_VERSION ?= $(shell echo 1.37)\n": false,
		"ENVTEST_K8S_VERSION ?= latest\n":             false,
	} {
		if got := envtestPin.MatchString(in); got != want {
			t.Errorf("%q: pinned %v, want %v", in, got, want)
		}
	}
}
