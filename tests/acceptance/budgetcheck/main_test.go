// testdata/zot-requests.log is the unedited log of the pinned zot image
// (lib.sh PACTO_REGISTRY_IMAGE, zot-minimal v2.1.20, log.level debug) after
// `oras push` to acme/pacto-targets:t1 and acme/other:t1, an `oras attach`
// referrer onto acme/other:t1 and `oras manifest delete` of acme/other:t1.
// Each request is one JSON line with message "HTTP API": "clientIP" carries
// the client as host:port, "method" the method, "path" the request path with
// its query and "statusCode" the status. The client is the Docker bridge
// gateway (172.17.0.1), which is how a pod's address looks; tests rewrite a
// copy to 127.0.0.1 to model the runner behind kubectl port-forward.
package main

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const regHost = "pacto-registry.pacto-system.svc.cluster.local:5000"

const (
	referrerDigest = "sha256:c233a1aa7c978f09f509bdb45be9fb9b53496ea0d5c2563799e0a69f9753d849"
	deletedDigest  = "sha256:339e2732e1cf20624375d2a46e62152594a7b733040a798a5ffb3bdc439afbff"
)

func captured(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("testdata/zot-requests.log")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func writesOf(t *testing.T, log string) []write {
	t.Helper()
	w, err := parseZot(strings.NewReader(log))
	if err != nil {
		t.Fatal(err)
	}
	return w
}

// zotReq is one request line in the captured format.
func zotReq(client, method, path string, status int) string {
	b, _ := json.Marshal(zotLine{ClientIP: client, Method: method, Path: path, StatusCode: status})
	return string(b) + "\n"
}

func writeFile(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestContractBudget(t *testing.T) {
	out, err := checkFile("pacto.yaml", writeFile(t, "service:\n\n   \n  owner: {team: payments}\n\t\n"), maxContractLines)
	if err != nil || out != "budget: pacto.yaml has 2 lines (at most 2)" {
		t.Fatalf("2 lines: %q %v", out, err)
	}
	_, err = checkFile("pacto.yaml", writeFile(t, "a\nb\nc\n"), maxContractLines)
	if err == nil || err.Error() != "budget exceeded: pacto.yaml has 3 lines (max 2)" {
		t.Fatalf("3 lines: %v", err)
	}
}

func TestCallerBudget(t *testing.T) {
	lines := func(n int) string { return strings.Repeat("x\n", n) }
	if out, err := checkFile("the CI caller", writeFile(t, lines(15)), maxCallerLines); err != nil || out != "budget: the CI caller has 15 lines (at most 15)" {
		t.Fatalf("15 lines: %q %v", out, err)
	}
	_, err := checkFile("the CI caller", writeFile(t, lines(16)), maxCallerLines)
	if err == nil || err.Error() != "budget exceeded: the CI caller has 16 lines (max 15)" {
		t.Fatalf("16 lines: %v", err)
	}
}

func TestCheckFileMissing(t *testing.T) {
	if _, err := checkFile("pacto.yaml", filepath.Join(t.TempDir(), "none"), 2); err == nil {
		t.Fatal("a missing file passed")
	}
}

func TestCountLinesReadError(t *testing.T) {
	if _, err := countLines(strings.NewReader(strings.Repeat("x", 70<<10))); err == nil {
		t.Fatal("a line past the scanner buffer read as counted")
	}
	if _, err := checkFile("pacto.yaml", writeFile(t, strings.Repeat("x", 70<<10)), 2); err == nil {
		t.Fatal("checkFile hid the read error")
	}
}

func values(t *testing.T, doc string) map[string]any {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal([]byte(doc), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func wantVerdict(t *testing.T, doc string, allow []string, want string) {
	t.Helper()
	got, err := checkValues(values(t, doc), allow)
	if err != nil || got != want {
		t.Fatalf("%s: got %q %v, want %q", doc, got, err, want)
	}
}

func wantRefused(t *testing.T, doc, key string) {
	t.Helper()
	_, err := checkValues(values(t, doc), nil)
	if err == nil || err.Error() != "budget exceeded: chart value "+key+" (max: registry)" {
		t.Fatalf("%s: %v", doc, err)
	}
}

func TestValuesBudgetZero(t *testing.T) {
	wantVerdict(t, `{}`, nil, "budget: observation values 0, delivery values 0")
	wantVerdict(t, `null`, nil, "budget: observation values 0, delivery values 0")
}

func TestValuesBudgetRegistry(t *testing.T) {
	wantVerdict(t, `{"registry":"r/acme","fullnameOverride":"pacto-operator","image":{"repository":"pacto","tag":"e2e","pullPolicy":"Never"},
		"insecureRegistries":["a","b"],"delivery":{"promoter":{"poll":"1s","resync":"5s"}}}`, nil,
		"budget: observation values 0, delivery values 1 (registry)")
}

func TestValuesBudgetIDPOptIn(t *testing.T) {
	wantVerdict(t, `{"registry":"r/acme","profile":"platform","platform":{"flux":{"install":true}}}`, nil,
		"budget: observation values 0, delivery values 1 (registry), opt-in profile=platform platform.flux.install=true")
	wantVerdict(t, `{"delivery":{"enabled":true}}`, nil,
		"budget: observation values 0, delivery values 0, opt-in delivery.enabled=true")
}

func TestValuesBudgetRefusesObservation(t *testing.T) {
	wantRefused(t, `{"registry":"r/acme","controller":{"probing":"on"}}`, "controller.probing")
	wantRefused(t, `{"nodeAgent":{"enabled":true}}`, "nodeAgent.enabled")
}

func TestValuesBudgetRefusesOptInWithOtherValue(t *testing.T) {
	wantRefused(t, `{"profile":"hardened"}`, "profile")
	wantRefused(t, `{"delivery":{"enabled":false}}`, "delivery.enabled")
}

func TestValuesBudgetRefusesUnknownKey(t *testing.T) {
	wantRefused(t, `{"delivery":{"recorder":{"enabled":true}}}`, "delivery.recorder.enabled")
}

func TestValuesBudgetPinnedHarnessValue(t *testing.T) {
	wantVerdict(t, `{"delivery":{"publishers":{"registry":"ghcr.io/acme"}}}`, nil, "budget: observation values 0, delivery values 0")
	wantRefused(t, `{"delivery":{"publishers":{"registry":"registry.example/acme"}}}`, "delivery.publishers.registry")
}

func TestValuesBudgetScenarioAllow(t *testing.T) {
	wantVerdict(t, `{"delivery":{"enabled":true,"createNamespace":true},"dashboard":{"enabled":false}}`,
		[]string{"dashboard.enabled", "delivery.createNamespace"},
		"budget: observation values 0, delivery values 0, opt-in delivery.enabled=true, scenario harness: dashboard.enabled, scenario harness: delivery.createNamespace")
	wantRefused(t, `{"dashboard":{"enabled":false}}`, "dashboard.enabled")
}

func TestHarnessAllowlistIsPinned(t *testing.T) {
	want := []string{
		"delivery.image.pullPolicy", "delivery.image.repository", "delivery.image.tag",
		"delivery.insecureRegistries", "delivery.promoter.poll", "delivery.promoter.resync",
		"delivery.publishers.registry", "delivery.publishers.trustedRoot", "delivery.publishers.trustedRootNamespaces",
		"fullnameOverride", "global.imageRegistry",
		"image.pullPolicy", "image.repository", "image.tag", "insecureRegistries",
	}
	if got := slices.Sorted(maps.Keys(harnessKeys)); !slices.Equal(got, want) {
		t.Fatalf("harness keys changed:\n got %q\nwant %q", got, want)
	}
	for k, reason := range harnessKeys {
		if strings.TrimSpace(reason) == "" {
			t.Errorf("%s has no reason", k)
		}
	}
	if !maps.Equal(harnessValues, map[string]string{"delivery.publishers.registry": "ghcr.io/acme"}) {
		t.Fatalf("pinned harness values changed: %v", harnessValues)
	}
	if !maps.Equal(optIn, map[string]string{"profile": "platform", "delivery.enabled": "true", "platform.flux.install": "true"}) {
		t.Fatalf("opt-in changed: %v", optIn)
	}
}

func TestPushesInsidePrefixes(t *testing.T) {
	log := zotReq("10.244.0.7:4000", "PUT", "/v2/acme/pacto-targets/manifests/latest", 201)
	loop, refs, errs := checkPushes(writesOf(t, log), regHost, []string{regHost + "/acme/pacto-targets"})
	if len(loop)+len(refs)+len(errs) != 0 {
		t.Fatalf("a write inside the prefixes was flagged: %v %v %v", loop, refs, errs)
	}
}

func TestPushesOutsidePrefixes(t *testing.T) {
	loop, refs, errs := checkPushes(writesOf(t, captured(t)), regHost, []string{regHost + "/acme/pacto-targets"})
	want := []string{
		"push outside prefixes: " + regHost + "/acme/other (PUT /v2/acme/other/manifests/t1 from 172.17.0.1)",
		"push outside prefixes: " + regHost + "/acme/other (DELETE /v2/acme/other/manifests/" + deletedDigest + " from 172.17.0.1)",
	}
	if !slices.Equal(errs, want) || len(loop) != 0 || !slices.Equal(refs, []string{"acme/other@" + referrerDigest}) {
		t.Fatalf("errs %q\nrefs %q\nloop %q", errs, refs, loop)
	}
}

func TestPushesHostQualified(t *testing.T) {
	writes := writesOf(t, zotReq("172.17.0.1:5", "PUT", "/v2/acme/pacto-targets/manifests/t1", 201))
	prefixes := []string{regHost + "/acme/pacto-targets"}
	if _, _, errs := checkPushes(writes, regHost, prefixes); len(errs) != 0 {
		t.Fatalf("host-qualified write refused: %v", errs)
	}
	if _, _, errs := checkPushes(writes, "", prefixes); len(errs) != 1 {
		t.Fatalf("without the host the write must miss the prefix: %v", errs)
	}
}

func TestPushesDigestPutOutsideIsReferrerCandidate(t *testing.T) {
	log := zotReq("10.0.0.1:1", "PUT", "/v2/acme/other/manifests/"+referrerDigest, 201)
	_, refs, errs := checkPushes(writesOf(t, log+log), regHost, nil)
	if len(errs) != 0 || !slices.Equal(refs, []string{"acme/other@" + referrerDigest}) {
		t.Fatalf("refs %q errs %q", refs, errs)
	}
}

func TestPushesTagPutOutsideFails(t *testing.T) {
	_, refs, errs := checkPushes(writesOf(t, zotReq("10.0.0.1:1", "PUT", "/v2/acme/other/manifests/v1", 201)), regHost, nil)
	if len(refs) != 0 || len(errs) != 1 {
		t.Fatalf("refs %q errs %q", refs, errs)
	}
}

func TestPushesLoopbackCollected(t *testing.T) {
	log := strings.ReplaceAll(captured(t), "172.17.0.1", "127.0.0.1") +
		zotReq("[::1]:9", "PUT", "/v2/acme/payments/manifests/1.0.0", 201)
	loop, refs, errs := checkPushes(writesOf(t, log), regHost, nil)
	if !slices.Equal(loop, []string{"acme/other", "acme/pacto-targets", "acme/payments"}) || len(refs)+len(errs) != 0 {
		t.Fatalf("loop %q refs %q errs %q", loop, refs, errs)
	}
}

func TestPushesDeleteOutsideFails(t *testing.T) {
	log := zotReq("10.0.0.1:1", "DELETE", "/v2/acme/other/blobs/sha256:aa", 202) +
		zotReq("10.0.0.1:1", "DELETE", "/v2/acme/other/manifests/sha256:bb", 202)
	_, refs, errs := checkPushes(writesOf(t, log), regHost, nil)
	if len(refs) != 0 || len(errs) != 2 {
		t.Fatalf("refs %q errs %q", refs, errs)
	}
}

func TestPushesIgnoresReadsUploadsAndFailures(t *testing.T) {
	log := "not json\n" + `{"message":"no request"}` + "\n" +
		zotReq("10.0.0.1:1", "GET", "/v2/acme/other/manifests/v1", 200) +
		zotReq("10.0.0.1:1", "PUT", "/v2/acme/other/manifests/v1", 400) +
		zotReq("10.0.0.1:1", "PUT", "/v2/acme/other/blobs/uploads/id?digest=sha256%3Aaa", 201) +
		zotReq("10.0.0.1:1", "PUT", "/v2/acme/other/blobs/sha256:aa", 201) +
		zotReq("10.0.0.1:1", "PUT", "/v2/acme/other/manifests/", 201) +
		zotReq("10.0.0.1:1", "PUT", "/v2/manifests/v1", 201) +
		zotReq("10.0.0.1:1", "DELETE", "/other/acme/manifests/v1", 202)
	if w := writesOf(t, log); len(w) != 0 {
		t.Fatalf("kept %v", w)
	}
}

func TestPushesClientWithoutPort(t *testing.T) {
	w := writesOf(t, zotReq("127.0.0.1", "PUT", "/v2/a/manifests/v1", 201))
	if len(w) != 1 || !w[0].loopback() {
		t.Fatalf("%v", w)
	}
}

func TestPushesEmptyLogFails(t *testing.T) {
	for _, log := range []string{"", "starting zot\n", `{"level":"info","message":"listening"}` + "\n"} {
		if _, err := parseZot(strings.NewReader(log)); err == nil || err.Error() != "no registry request lines: the log level or format changed" {
			t.Fatalf("%q: %v", log, err)
		}
	}
	if _, err := parseZot(strings.NewReader(strings.Repeat("x", 5<<20))); err == nil {
		t.Fatal("a line past the buffer read as a log")
	}
}

func runOut(args []string, stdin string) (int, string) {
	var out bytes.Buffer
	code := run(args, strings.NewReader(stdin), &out)
	return code, out.String()
}

func TestRunExitCodes(t *testing.T) {
	two := writeFile(t, "a\nb\n")
	three := writeFile(t, "a\nb\nc\n")
	prefixes := `["` + regHost + `/acme/pacto-targets"]`
	cases := []struct {
		name  string
		args  []string
		stdin string
		code  int
		want  string
	}{
		{"no args", nil, "", 2, "usage"},
		{"unknown", []string{"nope"}, "", 2, "unknown subcommand"},
		{"contract ok", []string{"contract", two}, "", 0, "budget: pacto.yaml has 2 lines (at most 2)\n"},
		{"contract over", []string{"contract", three}, "", 1, "budget exceeded: pacto.yaml has 3 lines (max 2)\n"},
		{"contract missing", []string{"contract", three + "x"}, "", 2, "no such file"},
		{"contract usage", []string{"contract"}, "", 2, "usage"},
		{"caller ok", []string{"caller", three}, "", 0, "the CI caller has 3 lines"},
		{"values ok", []string{"values", "--allow", "dashboard.enabled"}, `{"dashboard":{"enabled":false}}`, 0, "scenario harness: dashboard.enabled"},
		{"values over", []string{"values"}, `{"controller":{"probing":"on"}}`, 1, "chart value controller.probing"},
		{"values bad json", []string{"values"}, `{`, 2, "read chart values"},
		{"values bad flag", []string{"values", "--nope"}, `{}`, 2, ""},
		{"values extra arg", []string{"values", "x"}, `{}`, 2, ""},
		{"pushes ok", []string{"pushes", "--host", regHost, "--prefixes", prefixes},
			zotReq("10.0.0.1:1", "PUT", "/v2/acme/pacto-targets/manifests/t", 201) +
				zotReq("127.0.0.1:1", "PUT", "/v2/acme/payments/manifests/t", 201) +
				zotReq("10.0.0.1:1", "PUT", "/v2/acme/payments/manifests/"+referrerDigest, 201),
			0, "checked 2 cluster-side writes\nloopback acme/payments\nreferrer? acme/payments@" + referrerDigest + "\n"},
		{"pushes over", []string{"pushes", "--host", regHost, "--prefixes", prefixes}, captured(t), 1, "push outside prefixes: " + regHost + "/acme/other"},
		{"pushes empty log", []string{"pushes", "--host", regHost, "--prefixes", prefixes}, "", 2, "no registry request lines"},
		{"pushes no host", []string{"pushes", "--prefixes", prefixes}, "", 2, "usage"},
		{"pushes bad prefixes", []string{"pushes", "--host", regHost, "--prefixes", "nope"}, "", 2, "usage"},
	}
	for _, c := range cases {
		code, out := runOut(c.args, c.stdin)
		if code != c.code || !strings.Contains(out, c.want) {
			t.Errorf("%s: exit %d, want %d; output %q lacks %q", c.name, code, c.code, out, c.want)
		}
	}
}
